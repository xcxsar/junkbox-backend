// Package domain define las entidades y errores del núcleo de negocio,
// independientes de HTTP, de la base de datos y de la librería JWT.
package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// Errores del caso de uso de autenticación. Los handlers los traducen a HTTP.
var (
	// ErrInvalidCredentials: usuario inexistente o contraseña incorrecta.
	// Deliberadamente único para no revelar cuál de los dos falló.
	ErrInvalidCredentials = errors.New("auth: credenciales inválidas")
	// ErrUserAlreadyExists: el email o el username ya están registrados.
	ErrUserAlreadyExists = errors.New("auth: el usuario ya existe")
	// ErrInvalidRefresh: el refresh token no existe o expiró.
	ErrInvalidRefresh = errors.New("auth: refresh token inválido")
	// ErrRefreshReuse: se detectó reutilización de un refresh token ya
	// revocado; toda la familia de tokens fue revocada.
	ErrRefreshReuse = errors.New("auth: refresh token reutilizado; familia revocada")
	// ErrInvalidEmailToken: el token enviado por correo (recuperación o
	// verificación) no existe, ya se usó o expiró.
	ErrInvalidEmailToken = errors.New("auth: token de correo inválido o expirado")
	// ErrUsernameTaken: el username nuevo ya pertenece a otra cuenta
	// (USER-01).
	ErrUsernameTaken = errors.New("perfil: el username ya está registrado")
	// ErrEmailTaken: el correo nuevo ya pertenece a otra cuenta (USER-01).
	ErrEmailTaken = errors.New("perfil: el email ya está registrado")
	// ErrWrongPassword: la contraseña actual no coincide al cambiarla con
	// sesión iniciada (USER-02). Es distinto de ErrInvalidCredentials para
	// que el cliente no lo confunda con una sesión expirada.
	ErrWrongPassword = errors.New("auth: la contraseña actual es incorrecta")
	// ErrAvatarUploadDisabled: falta PUBLIC_BASE_URL, así que no se pueden
	// armar las URL de las fotos subidas (USER-06). Se responde 503.
	ErrAvatarUploadDisabled = errors.New("perfil: la subida de fotos no está configurada")
)

// ValidationError indica datos de entrada inválidos. Su mensaje es apto
// para mostrarse al cliente (400).
type ValidationError struct {
	Msg string
}

func (e *ValidationError) Error() string { return e.Msg }

// NewValidationError crea un ValidationError con el mensaje dado.
func NewValidationError(msg string) error { return &ValidationError{Msg: msg} }

// RateLimitError indica que la acción se repitió demasiado pronto (429).
// RetryAt es cuándo vuelve a estar permitida; Msg es apto para el cliente.
type RateLimitError struct {
	Msg     string
	RetryAt time.Time
}

func (e *RateLimitError) Error() string { return e.Msg }

// LoginAccountKey es la clave con la que se cuentan los intentos de inicio
// de sesión de una cuenta existente (AUTH-07). El email y el username de la
// misma cuenta comparten contador.
func LoginAccountKey(userID uuid.UUID) string { return "user:" + userID.String() }

// LoginIdentifierKey es la clave de un identificador sin cuenta (AUTH-07).
// El prefijo impide que un identificador con forma de UUID cuente contra la
// cuenta con ese ID.
func LoginIdentifierKey(identifier string) string { return "id:" + identifier }

// UserProfile es el perfil público del usuario devuelto por register/login/me.
type UserProfile struct {
	ID            uuid.UUID `json:"id"`
	Username      string    `json:"username"`
	Email         string    `json:"email"`
	DisplayName   string    `json:"display_name"`
	AvatarURL     string    `json:"avatar_url"`
	EmailVerified bool      `json:"email_verified"`
	CreatedAt     time.Time `json:"created_at"`
	// Spotify es la cuenta de Spotify vinculada (SPOT-01); null si no hay.
	Spotify *SpotifyProfile `json:"spotify"`
}

// TokenPair es la respuesta de register/login/refresh.
type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresInSec int64  `json:"expires_in"` // vigencia del access token en segundos
}

// AccessClaims son los datos del Access Token que consume el núcleo
// (sub, username, jti, iat, exp). El adaptador JWT los serializa.
type AccessClaims struct {
	UserID    uuid.UUID
	Username  string
	JTI       string
	IssuedAt  time.Time
	ExpiresAt time.Time
}

// ConsentDocument identifica un documento legal que el usuario acepta.
type ConsentDocument string

const (
	ConsentTerms   ConsentDocument = "terms"
	ConsentPrivacy ConsentDocument = "privacy"
)

// RegistrationConsents son los documentos que se aceptan al registrarse.
var RegistrationConsents = []ConsentDocument{ConsentTerms, ConsentPrivacy}
