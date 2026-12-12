// Package services implementa los casos de uso del núcleo de negocio.
package services

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/core/ports"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// Límites de validación del registro (alineados con el esquema de users).
const (
	minPasswordChars   = 8
	maxPasswordBytes   = 72 // bcrypt ignora lo que pasa de 72 bytes
	maxEmailLen        = 255
	maxDisplayNameLen  = 100
	maxAvatarURLLength = 2048
)

// usernamePattern: handle (@username) en minúsculas, 3 a 50 caracteres.
var usernamePattern = regexp.MustCompile(`^[a-z0-9_.]{3,50}$`)

// tldPattern: TLD final del dominio del correo, de 2 o más letras (o IDN
// en punycode, p. ej. xn--p1ai). El email ya llega en minúsculas.
var tldPattern = regexp.MustCompile(`^([a-z]{2,63}|xn--[a-z0-9-]{1,59})$`)

// dummyHash es un hash bcrypt (coste 12) válido contra el que se compara la
// contraseña cuando el usuario no existe, para que login tarde lo mismo en
// ambos casos y no revele qué usuarios están registrados.
const dummyHash = "$2a$12$DwPSk67AN5gwogfqGQ7LPOtig2kS80tsp4.w5eP6ERF30881lLJ.G"

// AuthService implementa registro, login, rotación de refresh tokens,
// logout y perfil.
type AuthService struct {
	users ports.UserStore
	// registration crea el usuario junto con sus consentimientos.
	registration ports.RegistrationTx
	tokens       ports.TokenStore
	revocation   ports.RevocationStore
	hasher       ports.PasswordHasher
	jwt          ports.TokenManager
	refreshTTL   time.Duration
	// termsVersion es la versión de los Términos y la Política de Privacidad
	// que se registra como aceptada en cada alta (TERMS_VERSION).
	termsVersion string
	// verification envía el correo de verificación tras el registro. Es
	// opcional (nil en tests que no lo usan).
	verification VerificationSender
	// passwordChange y passwordAttempts habilitan ChangePassword (USER-02);
	// se configuran con SetPasswordChange.
	passwordChange   ports.PasswordChangeTx
	passwordAttempts ports.PasswordAttemptStore
	// accountDeletion habilita DeleteAccount (USER-05), que comparte
	// passwordAttempts; se configura con SetAccountDeletion.
	accountDeletion ports.AccountDeletionTx
	// loginAttempts limita los intentos de Login (AUTH-07); se configura
	// con SetLoginAttempts. nil = sin límite.
	loginAttempts ports.LoginAttemptStore
	// spotifyLinks completa UserProfile.spotify (SPOT-01); nil = siempre null.
	spotifyLinks ports.SpotifyLinkSummaryStore
	// now y sleep se sustituyen en los tests de ChangePassword.
	now   func() time.Time
	sleep func(time.Duration)
}

// VerificationSender envía el enlace de verificación a un usuario recién
// registrado. Lo implementa *AccountEmailService.
type VerificationSender interface {
	SendVerification(ctx context.Context, user sqlc.User) error
}

// SetVerificationSender activa el envío del correo de verificación en
// Register.
func (s *AuthService) SetVerificationSender(v VerificationSender) {
	s.verification = v
}

// SetSpotifyLinks hace que los perfiles de login y /auth/me incluyan la
// cuenta de Spotify vinculada (SPOT-01).
func (s *AuthService) SetSpotifyLinks(store ports.SpotifyLinkSummaryStore) {
	s.spotifyLinks = store
}

// profile arma el perfil del usuario con su cuenta de Spotify vinculada.
func (s *AuthService) profile(ctx context.Context, user sqlc.User) (domain.UserProfile, error) {
	profile := profileFromUser(user)
	spotify, err := SpotifyProfileFor(ctx, s.spotifyLinks, user.ID)
	if err != nil {
		return domain.UserProfile{}, err
	}
	profile.Spotify = spotify
	return profile, nil
}

// NewAuthService crea el servicio. refreshTTL es la vigencia de los
// refresh tokens (típicamente 168h, desde config) y termsVersion la versión
// de los documentos legales que se registra al aceptar en el alta.
func NewAuthService(users ports.UserStore, registration ports.RegistrationTx, tokens ports.TokenStore, revocation ports.RevocationStore, hasher ports.PasswordHasher, jwt ports.TokenManager, refreshTTL time.Duration, termsVersion string) *AuthService {
	return &AuthService{users: users, registration: registration, tokens: tokens, revocation: revocation, hasher: hasher, jwt: jwt, refreshTTL: refreshTTL, termsVersion: termsVersion, now: time.Now, sleep: time.Sleep}
}

// RegisterInput son los datos de alta de un usuario. DisplayName es
// obligatorio (USER-01) y AvatarURL opcional: vacío = el robot por defecto
// (USER-03).
// TermsAccepted es obligatorio: sin aceptar los Términos y la Política de
// Privacidad no hay alta.
type RegisterInput struct {
	Username      string
	Email         string
	Password      string
	DisplayName   string
	AvatarURL     string
	TermsAccepted bool
}

// Register valida los datos, crea el usuario y emite el par de tokens inicial.
func (s *AuthService) Register(ctx context.Context, in RegisterInput) (*domain.TokenPair, *domain.UserProfile, error) {
	in.Username = strings.ToLower(strings.TrimSpace(in.Username))
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	in.AvatarURL = strings.TrimSpace(in.AvatarURL)
	if err := validateRegister(in); err != nil {
		return nil, nil, err
	}
	if in.AvatarURL == "" {
		in.AvatarURL = defaultAvatarURL(in.Username)
	}

	exists, err := s.users.ExistsUserByEmailOrUsername(ctx, sqlc.ExistsUserByEmailOrUsernameParams{
		Email:    in.Email,
		Username: in.Username,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("auth: comprobar unicidad: %w", err)
	}
	if exists {
		return nil, nil, domain.ErrUserAlreadyExists
	}

	hash, err := s.hasher.Hash([]byte(in.Password))
	if err != nil {
		return nil, nil, fmt.Errorf("auth: hashear contraseña: %w", err)
	}
	created, err := s.registration.CreateUser(ctx, sqlc.CreateUserParams{
		Username:       in.Username,
		Email:          in.Email,
		HashedPassword: hash,
		DisplayName:    in.DisplayName,
		AvatarUrl:      in.AvatarURL,
	}, s.termsVersion)
	if err != nil {
		// Carrera: otro registro con el mismo email/username entró entre
		// la comprobación de unicidad y el INSERT.
		if isUniqueViolation(err) {
			return nil, nil, domain.ErrUserAlreadyExists
		}
		return nil, nil, fmt.Errorf("auth: crear usuario: %w", err)
	}

	user := sqlc.User{
		ID:              created.ID,
		Username:        created.Username,
		Email:           created.Email,
		DisplayName:     created.DisplayName,
		AvatarUrl:       created.AvatarUrl,
		CreatedAt:       created.CreatedAt,
		UpdatedAt:       created.UpdatedAt,
		EmailVerifiedAt: created.EmailVerifiedAt,
	}
	pair, err := s.issuePair(ctx, user, uuid.New() /* family nueva */)
	if err != nil {
		return nil, nil, err
	}
	// Un fallo al encolar la verificación no invalida el registro: el
	// usuario puede pedir el reenvío desde /auth/email/verify/resend.
	if s.verification != nil {
		if err := s.verification.SendVerification(ctx, user); err != nil {
			log.Printf("auth: encolar verificación de %s: %v", user.ID, err)
		}
	}
	profile := profileFromUser(user)
	return &pair.TokenPair, &profile, nil
}

// Login valida credenciales y emite el par de tokens inicial. identifier
// puede ser el email (si contiene "@") o el username; ip es la IP del
// cliente, para el límite de intentos (AUTH-07).
//
// Con el límite activo, el intento se cuenta antes de comparar la
// contraseña. Si la cuenta, la pareja cuenta+IP o la IP agotaron sus
// fallos, devuelve *domain.RateLimitError sin comparar: ni la contraseña
// correcta pasa, y un identificador inexistente recibe la misma respuesta.
// Un inicio de sesión correcto reinicia los fallos de la cuenta.
func (s *AuthService) Login(ctx context.Context, identifier, password, ip string) (*domain.TokenPair, *domain.UserProfile, error) {
	identifier = strings.ToLower(strings.TrimSpace(identifier))

	var (
		user sqlc.User
		err  error
	)
	if strings.Contains(identifier, "@") {
		user, err = s.users.GetUserByEmail(ctx, identifier)
	} else {
		user, err = s.users.GetUserByUsername(ctx, identifier)
	}
	exists := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, nil, fmt.Errorf("auth: buscar usuario: %w", err)
	}

	accountKey := domain.LoginIdentifierKey(identifier)
	if exists {
		accountKey = domain.LoginAccountKey(user.ID)
	}
	var attempt uuid.UUID
	if s.loginAttempts != nil {
		if attempt, err = s.reserveLoginAttempt(ctx, accountKey, loginIPKey(ip)); err != nil {
			return nil, nil, err
		}
	}

	if !exists {
		// Usuario inexistente: comparar igualmente para no filtrar por tiempo.
		_ = s.hasher.Compare(dummyHash, []byte(password))
		return nil, nil, domain.ErrInvalidCredentials
	}
	if err := s.hasher.Compare(user.HashedPassword, []byte(password)); err != nil {
		return nil, nil, domain.ErrInvalidCredentials
	}
	if s.loginAttempts != nil {
		s.clearLoginFailures(ctx, attempt, accountKey)
	}

	profile, err := s.profile(ctx, user)
	if err != nil {
		return nil, nil, err
	}
	pair, err := s.issuePair(ctx, user, uuid.New() /* family nueva */)
	if err != nil {
		return nil, nil, err
	}
	return &pair.TokenPair, &profile, nil
}

// Refresh rota un refresh token vigente a cambio del access token anterior
// (claims, con firma verificada aunque haya expirado): no se entrega una
// llave nueva sin recoger la vieja, que queda revocada en la denylist. Si
// el refresh token ya estaba revocado (posible robo), revoca la familia
// completa y devuelve ErrRefreshReuse.
func (s *AuthService) Refresh(ctx context.Context, refreshToken string, claims *domain.AccessClaims) (*domain.TokenPair, error) {
	if claims == nil {
		return nil, domain.ErrInvalidRefresh
	}
	stored, err := s.tokens.GetRefreshTokenByHash(ctx, hashToken(refreshToken))
	if err != nil {
		return nil, domain.ErrInvalidRefresh
	}
	if claims.UserID != stored.UserID {
		// El access entregado no es de este usuario: no se gasta el refresh.
		return nil, domain.ErrInvalidRefresh
	}
	if stored.Revoked {
		// Reutilización de un token ya rotado/revocado: señal de robo.
		if err := s.tokens.RevokeRefreshTokenFamily(ctx, stored.FamilyID); err != nil {
			return nil, fmt.Errorf("auth: revocar familia: %w", err)
		}
		return nil, domain.ErrRefreshReuse
	}
	if !stored.ExpiresAt.After(time.Now()) {
		return nil, domain.ErrInvalidRefresh
	}

	rows, err := s.tokens.RevokeRefreshToken(ctx, hashToken(refreshToken))
	if err != nil {
		return nil, fmt.Errorf("auth: revocar refresh: %w", err)
	}
	if rows == 0 {
		// Carrera: otra petición rotó este mismo token entre la lectura y
		// la revocación. Tratar como reutilización y abortar la familia.
		if err := s.tokens.RevokeRefreshTokenFamily(ctx, stored.FamilyID); err != nil {
			return nil, fmt.Errorf("auth: revocar familia: %w", err)
		}
		return nil, domain.ErrRefreshReuse
	}

	// Recoger la llave vieja. Si ya expiró no hace falta la denylist.
	if claims.ExpiresAt.After(time.Now()) {
		if err := s.revokeCurrentAccess(ctx, claims); err != nil {
			return nil, err
		}
	}

	// Los claims se releen del usuario: el username del access token nuevo
	// refleja el estado actual, no el del login.
	user, err := s.users.GetUserByID(ctx, stored.UserID)
	if err != nil {
		return nil, fmt.Errorf("auth: usuario del refresh token inexistente: %w", err)
	}
	pair, err := s.issuePair(ctx, user, stored.FamilyID)
	if err != nil {
		return nil, err
	}
	// Enlazar el token nuevo con el anterior (audit trail en replaced_by).
	if err := s.tokens.SetRefreshTokenReplacedBy(ctx, sqlc.SetRefreshTokenReplacedByParams{
		ID:         stored.ID,
		ReplacedBy: &pair.refreshID,
	}); err != nil {
		return nil, fmt.Errorf("auth: enlazar replaced_by: %w", err)
	}
	return &pair.TokenPair, nil
}

// Logout cierra la sesión de verdad:
//  1. Revoca el refresh token enviado (idempotente).
//  2. Revoca el access token de la petición insertando su jti en la
//     denylist (revoked_access_tokens), con su exp para poder purgarlo.
//  3. Si allSessions es true, marca un corte global del usuario
//     (user_access_revocations) y revoca todos sus refresh tokens: quedan
//     invalidadas todas las sesiones previas.
//
// Repetir el logout no falla.
func (s *AuthService) Logout(ctx context.Context, claims *domain.AccessClaims, refreshToken string, allSessions bool) error {
	if _, err := s.tokens.RevokeRefreshToken(ctx, hashToken(refreshToken)); err != nil {
		return fmt.Errorf("auth: logout: %w", err)
	}
	if err := s.revokeCurrentAccess(ctx, claims); err != nil {
		return err
	}
	if allSessions {
		if err := s.revocation.RevokeAllUserAccessTokens(ctx, claims.UserID); err != nil {
			return fmt.Errorf("auth: corte global de access tokens: %w", err)
		}
		if err := s.tokens.RevokeAllRefreshTokensByUser(ctx, claims.UserID); err != nil {
			return fmt.Errorf("auth: revocar refresh tokens del usuario: %w", err)
		}
	}
	return nil
}

// revokeCurrentAccess mete el jti del access token actual en la denylist.
func (s *AuthService) revokeCurrentAccess(ctx context.Context, claims *domain.AccessClaims) error {
	jti, err := uuid.Parse(claims.JTI)
	if err != nil {
		return fmt.Errorf("auth: jti inválido %q: %w", claims.JTI, err)
	}
	expires := claims.ExpiresAt
	if expires.IsZero() {
		expires = time.Now().Add(s.jwt.TTL())
	}
	if err := s.revocation.RevokeAccessToken(ctx, sqlc.RevokeAccessTokenParams{
		Jti:       jti,
		UserID:    claims.UserID,
		ExpiresAt: expires,
	}); err != nil {
		return fmt.Errorf("auth: revocar access token: %w", err)
	}
	return nil
}

// Me retorna el perfil del usuario autenticado.
func (s *AuthService) Me(ctx context.Context, claims *domain.AccessClaims) (*domain.UserProfile, error) {
	user, err := s.users.GetUserByID(ctx, claims.UserID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// Usuario borrado con un access token aún vigente.
			return nil, domain.ErrInvalidCredentials
		}
		return nil, fmt.Errorf("auth: buscar usuario: %w", err)
	}
	profile, err := s.profile(ctx, user)
	if err != nil {
		return nil, err
	}
	return &profile, nil
}

// issuedPair incluye el id interno del refresh token para el enlace
// replaced_by (no se expone al cliente).
type issuedPair struct {
	domain.TokenPair
	refreshID uuid.UUID
}

// issuePair genera un refresh token opaco, lo persiste hash-eado con la
// familia dada y emite el access token con los claims del usuario.
func (s *AuthService) issuePair(ctx context.Context, user sqlc.User, familyID uuid.UUID) (*issuedPair, error) {
	refresh, err := newRefreshToken()
	if err != nil {
		return nil, err
	}
	stored, err := s.tokens.InsertRefreshToken(ctx, sqlc.InsertRefreshTokenParams{
		UserID:    user.ID,
		TokenHash: hashToken(refresh),
		FamilyID:  familyID,
		ExpiresAt: time.Now().Add(s.refreshTTL),
	})
	if err != nil {
		return nil, fmt.Errorf("auth: persistir refresh token: %w", err)
	}

	access, err := s.jwt.GenerateAccess(user.ID, user.Username)
	if err != nil {
		return nil, err
	}
	return &issuedPair{
		TokenPair: domain.TokenPair{
			AccessToken:  access,
			RefreshToken: refresh,
			ExpiresInSec: int64(s.jwt.TTL().Seconds()),
		},
		refreshID: stored.ID,
	}, nil
}

func validateRegister(in RegisterInput) error {
	if !in.TermsAccepted {
		return domain.NewValidationError("debes aceptar los Términos de Servicio y la Política de Privacidad")
	}
	if err := validateUsername(in.Username); err != nil {
		return err
	}
	if err := validateEmail(in.Email); err != nil {
		return err
	}
	if err := validatePassword(in.Password); err != nil {
		return err
	}
	if err := validateDisplayName(in.DisplayName); err != nil {
		return err
	}
	if in.AvatarURL != "" {
		return validateAvatarURL(in.AvatarURL)
	}
	return nil
}

// defaultAvatarBase es la URL del avatar por defecto (USER-03), el robot
// "bottts" de DiceBear como el de los usuarios del seed, sin la semilla. La
// migración 20261205000018_default_avatar.sql la repite para el relleno.
const defaultAvatarBase = "https://api.dicebear.com/7.x/bottts/svg?seed="

// defaultAvatarURL devuelve el robot por defecto de un username. No hace
// falta escaparlo: validateUsername solo admite [a-z0-9_.].
func defaultAvatarURL(username string) string {
	return defaultAvatarBase + username
}

// reservedUsernames son los usernames que chocan con rutas fijas de
// /users/{id}: chi prefiere la ruta fija, así que su perfil solo sería
// accesible por UUID. Se rechazan en el registro y al cambiar el username.
var reservedUsernames = map[string]bool{"search": true, "suggestions": true}

// validateUsername espera el username ya recortado y en minúsculas.
func validateUsername(username string) error {
	if !usernamePattern.MatchString(username) {
		return domain.NewValidationError("username inválido: 3 a 50 caracteres (letras, números, '_' o '.')")
	}
	if reservedUsernames[username] {
		return domain.NewValidationError(fmt.Sprintf("el username %q está reservado", username))
	}
	return nil
}

// validateEmail espera el email ya recortado y en minúsculas.
func validateEmail(email string) error {
	if len(email) > maxEmailLen {
		return domain.NewValidationError("email inválido")
	}
	if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email || !validEmailDomain(email) {
		return domain.NewValidationError("email inválido")
	}
	return nil
}

// validateDisplayName exige un nombre visible (ya recortado) no vacío
// (USER-01) y de como máximo maxDisplayNameLen caracteres.
func validateDisplayName(name string) error {
	if name == "" {
		return domain.NewValidationError("display_name es requerido")
	}
	if utf8.RuneCountInString(name) > maxDisplayNameLen {
		return domain.NewValidationError(fmt.Sprintf("display_name no puede superar %d caracteres", maxDisplayNameLen))
	}
	return nil
}

// validateAvatarURL exige una URL http(s) con host.
func validateAvatarURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || len(raw) > maxAvatarURLLength {
		return domain.NewValidationError("avatar_url debe ser una URL http(s) válida")
	}
	return nil
}

// validatePassword exige al menos minPasswordChars caracteres, como máximo
// maxPasswordBytes bytes y al menos una letra, un número y un carácter
// especial (puntuación o símbolo).
func validatePassword(pw string) error {
	if utf8.RuneCountInString(pw) < minPasswordChars {
		return domain.NewValidationError(fmt.Sprintf("la contraseña debe tener al menos %d caracteres", minPasswordChars))
	}
	if len(pw) > maxPasswordBytes {
		return domain.NewValidationError(fmt.Sprintf("la contraseña no puede superar %d bytes", maxPasswordBytes))
	}
	var hasLetter, hasDigit, hasSpecial bool
	for _, r := range pw {
		switch {
		case unicode.IsLetter(r):
			hasLetter = true
		case unicode.IsDigit(r):
			hasDigit = true
		case unicode.IsPunct(r) || unicode.IsSymbol(r):
			hasSpecial = true
		}
	}
	if !hasLetter || !hasDigit || !hasSpecial {
		return domain.NewValidationError("la contraseña debe incluir letras, números y caracteres especiales")
	}
	return nil
}

// validEmailDomain exige un dominio con al menos un punto y un TLD válido
// (tldPattern). net/mail acepta "usuario@dominio" y literales IP; aquí no.
func validEmailDomain(email string) bool {
	host := email[strings.LastIndex(email, "@")+1:]
	dot := strings.LastIndex(host, ".")
	return dot > 0 && tldPattern.MatchString(host[dot+1:])
}

// isUniqueViolation detecta el SQLSTATE 23505 (unique_violation) sin
// acoplar el núcleo al driver: *pgconn.PgError expone SQLState().
func isUniqueViolation(err error) bool {
	var pgErr interface{ SQLState() string }
	return errors.As(err, &pgErr) && pgErr.SQLState() == "23505"
}

// newRefreshToken genera un token opaco de 64 bytes aleatorios en base64url.
func newRefreshToken() (string, error) {
	buf := make([]byte, 64)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("auth: generar refresh token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// hashToken devuelve el hash SHA-256 en hex (64 chars) del token opaco.
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func nullString(s string) sql.NullString {
	return sql.NullString{String: s, Valid: s != ""}
}

func stringPtr(ns sql.NullString) *string {
	if !ns.Valid {
		return nil
	}
	return &ns.String
}

func profileFromUser(u sqlc.User) domain.UserProfile {
	return domain.UserProfile{
		ID:            u.ID,
		Username:      u.Username,
		Email:         u.Email,
		DisplayName:   u.DisplayName,
		AvatarURL:     u.AvatarUrl,
		EmailVerified: u.EmailVerifiedAt.Valid,
		CreatedAt:     u.CreatedAt,
	}
}
