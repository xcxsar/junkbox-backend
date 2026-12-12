// Package ports define las interfaces (puertos) que el núcleo necesita de
// los adaptadores secundarios. *sqlc.Queries implementa los stores.
package ports

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// UserStore son las queries de usuarios usadas por auth.
type UserStore interface {
	GetUserByEmail(ctx context.Context, email string) (sqlc.User, error)
	GetUserByUsername(ctx context.Context, username string) (sqlc.User, error)
	GetUserByID(ctx context.Context, id uuid.UUID) (sqlc.User, error)
	ExistsUserByEmailOrUsername(ctx context.Context, arg sqlc.ExistsUserByEmailOrUsernameParams) (bool, error)
}

// ProfileStore son las queries de la edición del perfil (USER-01).
// UpdateUserProfile no devuelve filas (sql.ErrNoRows) si el usuario no
// existe o si el cambio de username llega antes del cooldown.
type ProfileStore interface {
	GetUserByID(ctx context.Context, id uuid.UUID) (sqlc.User, error)
	UpdateUserProfile(ctx context.Context, arg sqlc.UpdateUserProfileParams) (sqlc.UpdateUserProfileRow, error)
}

// PreferencesStore son las queries de las preferencias del usuario
// (PREF-01). GetUserPreferences devuelve sql.ErrNoRows si nunca las guardó.
type PreferencesStore interface {
	GetUserPreferences(ctx context.Context, userID uuid.UUID) (sqlc.UserPreference, error)
	UpsertUserPreferences(ctx context.Context, arg sqlc.UpsertUserPreferencesParams) (sqlc.UserPreference, error)
}

// PasswordAttemptStore registra las contraseñas actuales incorrectas al
// cambiar la contraseña con sesión iniciada (USER-02).
type PasswordAttemptStore interface {
	CountRecentPasswordAttempts(ctx context.Context, userID uuid.UUID) (sqlc.CountRecentPasswordAttemptsRow, error)
	InsertPasswordAttempt(ctx context.Context, userID uuid.UUID) error
}

// LoginAttemptStore registra los intentos de inicio de sesión (AUTH-07).
// InsertLoginAttempt reserva el intento antes de comparar la contraseña;
// DeleteLoginAttempt lo retira si no fue un fallo; ClearLoginAttempts
// marca los fallos de una cuenta para que dejen de contar para ella.
type LoginAttemptStore interface {
	InsertLoginAttempt(ctx context.Context, arg sqlc.InsertLoginAttemptParams) (uuid.UUID, error)
	CountRecentLoginAttempts(ctx context.Context, arg sqlc.CountRecentLoginAttemptsParams) (sqlc.CountRecentLoginAttemptsRow, error)
	DeleteLoginAttempt(ctx context.Context, id uuid.UUID) error
	ClearLoginAttempts(ctx context.Context, accountKey string) error
}

// PasswordChangeTx cambia la contraseña con sesión iniciada (USER-02) en
// una transacción: guarda el hash nuevo, cierra todas las sesiones (refresh
// tokens y corte global de access tokens), invalida los enlaces de
// recuperación pendientes, borra los intentos fallidos y encola el aviso que
// construye notify. Devuelve el instante del corte global, para no emitir un
// access token que nazca revocado por él.
type PasswordChangeTx interface {
	ChangePassword(ctx context.Context, userID uuid.UUID, newHash string, notify func(sqlc.User) (domain.Email, error)) (time.Time, error)
}

// AccountDeletionTx elimina la cuenta (USER-05) en una transacción: bloquea
// al usuario, deja como "comentario eliminado" (sin autor) sus raíces con
// respuestas de otras personas y borra el resto de sus comentarios, quita
// de la cola los correos pendientes a su dirección, borra al usuario (la
// cascada se lleva todo lo suyo, incluidos refresh tokens y el vínculo con
// Spotify, y los triggers recalculan promedios y contadores) y encola el
// aviso que construye notify (spotifyLinked: tenía Spotify vinculado).
// Devuelve domain.ErrNotFound si el usuario ya no existe.
type AccountDeletionTx interface {
	DeleteAccount(ctx context.Context, userID uuid.UUID, notify func(u sqlc.User, spotifyLinked bool) (domain.Email, error)) error
}

// RegistrationTx crea el usuario y registra sus consentimientos
// (domain.RegistrationConsents con la versión dada) en una sola transacción:
// no queda una cuenta sin consentimiento guardado.
type RegistrationTx interface {
	CreateUser(ctx context.Context, arg sqlc.CreateUserParams, termsVersion string) (sqlc.CreateUserRow, error)
}

// TokenStore son las operaciones sobre refresh_tokens. RevokeRefreshToken
// devuelve filas afectadas para detectar la carrera de rotación doble.
type TokenStore interface {
	InsertRefreshToken(ctx context.Context, arg sqlc.InsertRefreshTokenParams) (sqlc.RefreshToken, error)
	GetRefreshTokenByHash(ctx context.Context, tokenHash string) (sqlc.RefreshToken, error)
	RevokeRefreshToken(ctx context.Context, tokenHash string) (int64, error)
	SetRefreshTokenReplacedBy(ctx context.Context, arg sqlc.SetRefreshTokenReplacedByParams) error
	RevokeRefreshTokenFamily(ctx context.Context, familyID uuid.UUID) error
	RevokeAllRefreshTokensByUser(ctx context.Context, userID uuid.UUID) error
}

// RevocationStore son las operaciones de revocación de access tokens
// (denylist por jti y corte global por usuario).
type RevocationStore interface {
	RevokeAccessToken(ctx context.Context, arg sqlc.RevokeAccessTokenParams) error
	IsAccessTokenRevoked(ctx context.Context, jti uuid.UUID) (bool, error)
	RevokeAllUserAccessTokens(ctx context.Context, userID uuid.UUID) error
	GetUserAccessRevocation(ctx context.Context, userID uuid.UUID) (time.Time, error)
}

// PasswordHasher hashea y verifica contraseñas.
type PasswordHasher interface {
	Hash(plain []byte) (string, error)
	Compare(hash string, plain []byte) error
}

// TokenManager emite y valida Access Tokens.
type TokenManager interface {
	GenerateAccess(userID uuid.UUID, username string) (string, error)
	ParseAccess(token string) (*domain.AccessClaims, error)
	TTL() time.Duration
}

// AvatarStore lee las fotos de perfil subidas (USER-06). GetAvatar
// devuelve sql.ErrNoRows si el id no existe (o se reemplazó).
type AvatarStore interface {
	GetAvatar(ctx context.Context, id uuid.UUID) (sqlc.GetAvatarRow, error)
}

// AvatarTx guarda una foto subida (USER-06) en una transacción: reemplaza
// la anterior del usuario y apunta users.avatar_url a la nueva. Devuelve
// domain.ErrNotFound si el usuario ya no existe.
type AvatarTx interface {
	ReplaceAvatar(ctx context.Context, arg sqlc.ReplaceUserAvatarParams, avatarURL string) (sqlc.User, error)
}
