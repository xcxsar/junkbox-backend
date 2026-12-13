package services

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"golang.org/x/sync/singleflight"
	"golang.org/x/time/rate"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/core/ports"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// Parámetros de la vinculación de Spotify (SPOT-01).
const (
	// spotifyStateTTL es lo que tiene el usuario para autorizar en Spotify.
	spotifyStateTTL = 10 * time.Minute
	// maxSpotifyStates es el máximo de states vigentes por usuario: al
	// pedir uno más se descarta el más antiguo.
	maxSpotifyStates = 5
	// spotifyRefreshMargin: el access token se renueva si le queda menos
	// que esto, para que el SDK no reciba un expires_in mínimo.
	spotifyRefreshMargin = 5 * time.Minute
	// spotifyStaleFallback: si Spotify falla al renovar, se entrega el
	// token actual mientras le quede al menos esto de vida.
	spotifyStaleFallback = 30 * time.Second
	// spotifyTokenRate y spotifyTokenBurst limitan GET /spotify/token a 30
	// peticiones por minuto por usuario.
	spotifyTokenRate  = rate.Limit(30.0 / 60.0)
	spotifyTokenBurst = 30
	// spotifyRefreshTimeout acota la renovación compartida por singleflight,
	// que no depende de la petición que la inició.
	spotifyRefreshTimeout = 20 * time.Second
)

// SpotifyLinkService vincula la cuenta de Spotify del usuario (SPOT-01) con
// Authorization Code y PKCE, guarda sus tokens cifrados y entrega access
// tokens vigentes al Web Playback SDK.
type SpotifyLinkService struct {
	store  ports.SpotifyLinkStore
	tx     ports.SpotifyLinkTx
	oauth  ports.SpotifyUserAuth
	cipher ports.TokenCipher

	refresh singleflight.Group
	limiter *userLimiter
	now     func() time.Time
}

// NewSpotifyLinkService crea el servicio.
func NewSpotifyLinkService(store ports.SpotifyLinkStore, tx ports.SpotifyLinkTx, oauth ports.SpotifyUserAuth, cipher ports.TokenCipher) *SpotifyLinkService {
	return &SpotifyLinkService{
		store:   store,
		tx:      tx,
		oauth:   oauth,
		cipher:  cipher,
		limiter: newUserLimiter(spotifyTokenRate, spotifyTokenBurst),
		now:     time.Now,
	}
}

// StartLink genera un state y un code_verifier de un solo uso y devuelve la
// URL de consentimiento de Spotify.
func (s *SpotifyLinkService) StartLink(ctx context.Context, userID uuid.UUID) (string, error) {
	state, err := randomToken(32)
	if err != nil {
		return "", err
	}
	verifier, err := randomToken(64) // 86 caracteres; PKCE admite de 43 a 128
	if err != nil {
		return "", err
	}
	stateHash := hashToken(state)
	verifierEnc, err := s.cipher.Seal(verifier, stateHash)
	if err != nil {
		return "", fmt.Errorf("spotify: cifrar code_verifier: %w", err)
	}
	if err := s.store.PruneSpotifyOAuthStates(ctx, sqlc.PruneSpotifyOAuthStatesParams{UserID: userID, Keep: maxSpotifyStates - 1}); err != nil {
		return "", fmt.Errorf("spotify: limpiar states: %w", err)
	}
	if err := s.store.InsertSpotifyOAuthState(ctx, sqlc.InsertSpotifyOAuthStateParams{
		StateHash:       stateHash,
		UserID:          userID,
		CodeVerifierEnc: verifierEnc,
		ExpiresAt:       s.now().Add(spotifyStateTTL),
	}); err != nil {
		return "", fmt.Errorf("spotify: guardar state: %w", err)
	}
	sum := sha256.Sum256([]byte(verifier))
	return s.oauth.AuthorizeURL(state, base64.RawURLEncoding.EncodeToString(sum[:])), nil
}

// CallbackInput son los parámetros con los que Spotify vuelve al callback.
type CallbackInput struct {
	State string
	Code  string
	// Error es el error de Spotify (p. ej. "access_denied" si el usuario
	// canceló); con él no hay Code.
	Error string
}

// CompleteLink consume el state, canjea el código y guarda la vinculación
// del usuario que lo pidió (reemplaza la que tuviera). Errores:
// ErrSpotifyStateInvalid, ErrSpotifyAuthDenied, ErrSpotifyAccountTaken,
// ErrSpotifyUserNotAllowed o cualquier otro (fallo genérico).
func (s *SpotifyLinkService) CompleteLink(ctx context.Context, in CallbackInput) error {
	if in.State == "" {
		return domain.ErrSpotifyStateInvalid
	}
	stateHash := hashToken(in.State)
	// Se consume antes de mirar el resultado: un state sirve una sola vez.
	pending, err := s.store.ConsumeSpotifyOAuthState(ctx, stateHash)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrSpotifyStateInvalid
	}
	if err != nil {
		return fmt.Errorf("spotify: consumir state: %w", err)
	}
	if !pending.ExpiresAt.After(s.now()) {
		return domain.ErrSpotifyStateInvalid
	}
	if in.Error == "access_denied" {
		return domain.ErrSpotifyAuthDenied
	}
	if in.Error != "" || in.Code == "" {
		return fmt.Errorf("spotify: autorización fallida: %q", in.Error)
	}

	verifier, err := s.cipher.Open(pending.CodeVerifierEnc, stateHash)
	if err != nil {
		return fmt.Errorf("spotify: descifrar code_verifier: %w", err)
	}
	tokens, err := s.oauth.ExchangeCode(ctx, in.Code, verifier)
	if err != nil {
		return err
	}
	// SPOT-02: sin todos los permisos el Web Playback SDK rechazaría el
	// token; no se guarda. Llega al callback como reason=failed.
	if missing := missingScopes(tokens.Scope, s.oauth.RequiredScopes()); len(missing) > 0 {
		return fmt.Errorf("spotify: no se concedieron los permisos %v (concedidos: %q)", missing, tokens.Scope)
	}
	account, err := s.oauth.CurrentUser(ctx, tokens.AccessToken)
	if err != nil {
		return err
	}

	userID := pending.UserID
	accessEnc, refreshEnc, err := s.sealTokens(userID, tokens.AccessToken, tokens.RefreshToken)
	if err != nil {
		return err
	}
	err = s.store.UpsertSpotifyLink(ctx, sqlc.UpsertSpotifyLinkParams{
		UserID:          userID,
		SpotifyUserID:   account.ID,
		DisplayName:     nullStringPtr(account.DisplayName),
		Product:         nullStringPtr(account.Product),
		Scopes:          tokens.Scope,
		AccessTokenEnc:  accessEnc,
		RefreshTokenEnc: refreshEnc,
		ExpiresAt:       s.now().Add(tokens.ExpiresIn),
	})
	if isUniqueViolation(err) {
		// La única UNIQUE que puede romperse es la de spotify_user_id: el
		// conflicto por user_id es el upsert.
		return domain.ErrSpotifyAccountTaken
	}
	if err != nil {
		return fmt.Errorf("spotify: guardar vinculación: %w", err)
	}
	return nil
}

// Token devuelve un access token del usuario con al menos
// spotifyRefreshMargin de vida, renovándolo si hace falta. ErrNotFound si
// no hay cuenta vinculada (o Spotify revocó el acceso, o a la vinculación
// le falta un permiso de RequiredScopes; en los dos casos se borra),
// *RateLimitError si se pasa del límite y *SpotifyUnavailableError si
// Spotify no responde.
func (s *SpotifyLinkService) Token(ctx context.Context, userID uuid.UUID) (*domain.SpotifyAccessToken, error) {
	if retryAt, ok := s.limiter.allow(userID, s.now()); !ok {
		return nil, &domain.RateLimitError{Msg: "demasiadas solicitudes del token de Spotify; vuelve a intentarlo en unos segundos", RetryAt: retryAt}
	}

	link, err := s.store.GetSpotifyLink(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("spotify: leer vinculación: %w", err)
	}
	if len(missingScopes(link.Scopes, s.oauth.RequiredScopes())) > 0 {
		dropped, err := s.dropOutdatedLink(ctx, userID)
		if err != nil {
			return nil, err
		}
		if dropped {
			return nil, domain.ErrNotFound
		}
		// Un callback la reemplazó mientras tanto: se sigue con la nueva.
		if link, err = s.store.GetSpotifyLink(ctx, userID); errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		} else if err != nil {
			return nil, fmt.Errorf("spotify: leer vinculación: %w", err)
		}
	}
	if link.ExpiresAt.Sub(s.now()) > spotifyRefreshMargin {
		return s.currentToken(link)
	}

	// Las peticiones simultáneas del mismo usuario comparten una sola
	// renovación; el FOR UPDATE cubre además cualquier otra vía.
	ch := s.refresh.DoChan(userID.String(), func() (any, error) {
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), spotifyRefreshTimeout)
		defer cancel()
		return s.refreshLocked(rctx, userID)
	})
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case res := <-ch:
		if res.Err != nil {
			return nil, res.Err
		}
		return res.Val.(*domain.SpotifyAccessToken), nil
	}
}

// dropOutdatedLink borra la vinculación a la que le falta un permiso de
// RequiredScopes (SPOT-02: hecha antes de añadirlo), con la fila bloqueada
// y volviendo a comprobar los permisos, para no borrar una vinculación
// nueva que un callback acabe de guardar. dropped es true si se borró o ya
// no existía: Token responde ErrNotFound, que para el frontend es como no
// tener cuenta vinculada y le muestra "Vincular".
func (s *SpotifyLinkService) dropOutdatedLink(ctx context.Context, userID uuid.UUID) (dropped bool, err error) {
	err = s.tx.WithLockedLink(ctx, userID, func(link sqlc.SpotifyLink, w ports.SpotifyLinkWriter) error {
		missing := missingScopes(link.Scopes, s.oauth.RequiredScopes())
		if len(missing) == 0 {
			return nil
		}
		log.Printf("spotify: a la vinculación de %s le faltan los permisos %v; se borra para que vuelva a vincular", userID, missing)
		dropped = true
		return w.DeleteSpotifyLink(ctx, userID)
	})
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("spotify: borrar vinculación sin permisos: %w", err)
	}
	return dropped, nil
}

// missingScopes devuelve los permisos de required que no están en granted
// (separados por espacios, como los devuelve Spotify; el orden no importa).
func missingScopes(granted string, required []string) []string {
	have := make(map[string]bool)
	for _, s := range strings.Fields(granted) {
		have[s] = true
	}
	var missing []string
	for _, s := range required {
		if !have[s] {
			missing = append(missing, s)
		}
	}
	return missing
}

// refreshLocked renueva el token con la fila bloqueada.
func (s *SpotifyLinkService) refreshLocked(ctx context.Context, userID uuid.UUID) (*domain.SpotifyAccessToken, error) {
	var (
		token   *domain.SpotifyAccessToken
		revoked bool
	)
	err := s.tx.WithLockedLink(ctx, userID, func(link sqlc.SpotifyLink, w ports.SpotifyLinkWriter) error {
		// Otra petición pudo renovarlo mientras esperábamos el bloqueo.
		if link.ExpiresAt.Sub(s.now()) > spotifyRefreshMargin {
			var err error
			token, err = s.currentToken(link)
			return err
		}
		refreshToken, err := s.cipher.Open(link.RefreshTokenEnc, tokenAAD(userID, "refresh"))
		if err != nil {
			return fmt.Errorf("spotify: descifrar refresh token: %w", err)
		}
		tokens, err := s.oauth.RefreshToken(ctx, refreshToken)
		if errors.Is(err, domain.ErrSpotifyGrantRevoked) {
			// El usuario quitó el acceso desde Spotify: la vinculación ya
			// no sirve. Se borra y se confirma (fn devuelve nil).
			revoked = true
			return w.DeleteSpotifyLink(ctx, userID)
		}
		if err != nil {
			var unavailable *domain.SpotifyUnavailableError
			if errors.As(err, &unavailable) && link.ExpiresAt.Sub(s.now()) > spotifyStaleFallback {
				log.Printf("spotify: renovar token de %s: %v; se entrega el actual", userID, err)
				token, err = s.currentToken(link)
			}
			return err
		}

		if tokens.RefreshToken == "" {
			tokens.RefreshToken = refreshToken
		}
		if tokens.Scope == "" {
			tokens.Scope = link.Scopes
		}
		// Se aprovecha la renovación para actualizar el nombre y el
		// producto (p. ej. si pasó de Premium a Free). Si /v1/me falla se
		// conservan los anteriores: no impide entregar el token.
		displayName, product := link.DisplayName, link.Product
		if account, err := s.oauth.CurrentUser(ctx, tokens.AccessToken); err == nil {
			displayName, product = nullStringPtr(account.DisplayName), nullStringPtr(account.Product)
		} else {
			log.Printf("spotify: actualizar cuenta de %s: %v", userID, err)
		}

		accessEnc, refreshEnc, err := s.sealTokens(userID, tokens.AccessToken, tokens.RefreshToken)
		if err != nil {
			return err
		}
		expiresAt := s.now().Add(tokens.ExpiresIn)
		if err := w.UpdateSpotifyLinkTokens(ctx, sqlc.UpdateSpotifyLinkTokensParams{
			UserID:          userID,
			AccessTokenEnc:  accessEnc,
			RefreshTokenEnc: refreshEnc,
			ExpiresAt:       expiresAt,
			DisplayName:     displayName,
			Product:         product,
			Scopes:          tokens.Scope,
		}); err != nil {
			return fmt.Errorf("spotify: guardar tokens: %w", err)
		}
		token = &domain.SpotifyAccessToken{AccessToken: tokens.AccessToken, ExpiresIn: int64(tokens.ExpiresIn.Seconds())}
		return nil
	})
	switch {
	case errors.Is(err, sql.ErrNoRows), err == nil && revoked:
		return nil, domain.ErrNotFound
	case err != nil:
		return nil, err
	}
	return token, nil
}

// Unlink borra la vinculación del usuario. Es idempotente. Spotify no
// tiene un endpoint para revocar tokens: el acceso se retira del todo en
// spotify.com/account/apps.
func (s *SpotifyLinkService) Unlink(ctx context.Context, userID uuid.UUID) error {
	if err := s.store.DeleteSpotifyLink(ctx, userID); err != nil {
		return fmt.Errorf("spotify: desvincular: %w", err)
	}
	return nil
}

func (s *SpotifyLinkService) currentToken(link sqlc.SpotifyLink) (*domain.SpotifyAccessToken, error) {
	access, err := s.cipher.Open(link.AccessTokenEnc, tokenAAD(link.UserID, "access"))
	if err != nil {
		return nil, fmt.Errorf("spotify: descifrar access token: %w", err)
	}
	secs := int64(link.ExpiresAt.Sub(s.now()).Seconds())
	return &domain.SpotifyAccessToken{AccessToken: access, ExpiresIn: max(secs, 0)}, nil
}

func (s *SpotifyLinkService) sealTokens(userID uuid.UUID, access, refresh string) (string, string, error) {
	accessEnc, err := s.cipher.Seal(access, tokenAAD(userID, "access"))
	if err != nil {
		return "", "", fmt.Errorf("spotify: cifrar access token: %w", err)
	}
	refreshEnc, err := s.cipher.Seal(refresh, tokenAAD(userID, "refresh"))
	if err != nil {
		return "", "", fmt.Errorf("spotify: cifrar refresh token: %w", err)
	}
	return accessEnc, refreshEnc, nil
}

// tokenAAD liga cada token cifrado a su usuario y a su columna: un valor
// copiado a otra fila o columna no se descifra.
func tokenAAD(userID uuid.UUID, kind string) string {
	return "spotify_links:" + userID.String() + ":" + kind
}

// SpotifyProfileFor devuelve la cuenta vinculada para UserProfile.spotify
// (nil si no hay). store puede ser nil (sin vinculación configurada).
func SpotifyProfileFor(ctx context.Context, store ports.SpotifyLinkSummaryStore, userID uuid.UUID) (*domain.SpotifyProfile, error) {
	if store == nil {
		return nil, nil
	}
	displayName, err := store.GetSpotifyLinkSummary(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("spotify: leer cuenta vinculada: %w", err)
	}
	return &domain.SpotifyProfile{DisplayName: stringPtr(displayName)}, nil
}

// randomToken devuelve n bytes aleatorios en base64url.
func randomToken(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("spotify: generar valor aleatorio: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func nullStringPtr(s *string) sql.NullString {
	if s == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: *s, Valid: true}
}

// userLimiter es un token bucket por usuario en memoria (hay una sola
// instancia del backend). Los limitadores inactivos se descartan cuando el
// mapa crece.
type userLimiter struct {
	mu      sync.Mutex
	limit   rate.Limit
	burst   int
	entries map[uuid.UUID]*limiterEntry
}

type limiterEntry struct {
	lim      *rate.Limiter
	lastSeen time.Time
}

const (
	userLimiterSweepAt = 1024
	userLimiterIdle    = 10 * time.Minute
)

func newUserLimiter(limit rate.Limit, burst int) *userLimiter {
	return &userLimiter{limit: limit, burst: burst, entries: map[uuid.UUID]*limiterEntry{}}
}

// allow consume una petición del usuario. Si no hay cupo devuelve cuándo
// lo habrá.
func (l *userLimiter) allow(userID uuid.UUID, now time.Time) (time.Time, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.entries) >= userLimiterSweepAt {
		for id, e := range l.entries {
			if now.Sub(e.lastSeen) > userLimiterIdle {
				delete(l.entries, id)
			}
		}
	}
	e, ok := l.entries[userID]
	if !ok {
		e = &limiterEntry{lim: rate.NewLimiter(l.limit, l.burst)}
		l.entries[userID] = e
	}
	e.lastSeen = now
	r := e.lim.ReserveN(now, 1)
	if delay := r.DelayFrom(now); delay > 0 {
		r.CancelAt(now)
		return now.Add(delay), false
	}
	return time.Time{}, true
}
