package ports

import (
	"context"
	"database/sql"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// TokenCipher cifra secretos para guardarlos (SPOT-01). aad liga el valor
// cifrado a su contexto (p. ej. el user_id): Open falla con otro aad.
type TokenCipher interface {
	Seal(plaintext, aad string) (string, error)
	Open(value, aad string) (string, error)
}

// SpotifyUserAuth es el flujo OAuth Authorization Code con PKCE de Spotify
// para la cuenta del usuario (SPOT-01). Los errores temporales de Spotify
// llegan como *domain.SpotifyUnavailableError.
type SpotifyUserAuth interface {
	// AuthorizeURL es la URL de consentimiento de Spotify.
	AuthorizeURL(state, codeChallenge string) string
	// RequiredScopes son los permisos que pide AuthorizeURL y que toda
	// vinculación debe tener (SPOT-02).
	RequiredScopes() []string
	// ExchangeCode canjea el código del callback por tokens.
	ExchangeCode(ctx context.Context, code, codeVerifier string) (domain.SpotifyTokens, error)
	// RefreshToken renueva el access token. Devuelve
	// domain.ErrSpotifyGrantRevoked si Spotify rechaza el refresh token.
	RefreshToken(ctx context.Context, refreshToken string) (domain.SpotifyTokens, error)
	// CurrentUser lee GET /v1/me. Devuelve domain.ErrSpotifyUserNotAllowed
	// si la cuenta no está autorizada en la app (Development Mode).
	CurrentUser(ctx context.Context, accessToken string) (domain.SpotifyAccount, error)
}

// SpotifyLinkStore son las queries de la vinculación (SPOT-01).
type SpotifyLinkStore interface {
	PruneSpotifyOAuthStates(ctx context.Context, arg sqlc.PruneSpotifyOAuthStatesParams) error
	InsertSpotifyOAuthState(ctx context.Context, arg sqlc.InsertSpotifyOAuthStateParams) error
	ConsumeSpotifyOAuthState(ctx context.Context, stateHash string) (sqlc.ConsumeSpotifyOAuthStateRow, error)
	UpsertSpotifyLink(ctx context.Context, arg sqlc.UpsertSpotifyLinkParams) error
	GetSpotifyLink(ctx context.Context, userID uuid.UUID) (sqlc.SpotifyLink, error)
	DeleteSpotifyLink(ctx context.Context, userID uuid.UUID) error
}

// SpotifyLinkSummaryStore lee la cuenta vinculada para el perfil (su
// display_name). Devuelve sql.ErrNoRows si el usuario no tiene cuenta
// vinculada.
type SpotifyLinkSummaryStore interface {
	GetSpotifyLinkSummary(ctx context.Context, userID uuid.UUID) (sql.NullString, error)
}

// SpotifyLinkWriter son las escrituras posibles con la fila bloqueada.
type SpotifyLinkWriter interface {
	UpdateSpotifyLinkTokens(ctx context.Context, arg sqlc.UpdateSpotifyLinkTokensParams) error
	DeleteSpotifyLink(ctx context.Context, userID uuid.UUID) error
}

// SpotifyLinkTx renueva tokens sin carreras: WithLockedLink abre una
// transacción, bloquea la vinculación del usuario (SELECT … FOR UPDATE) y
// llama a fn con ella. Confirma si fn devuelve nil y revierte si no.
// Devuelve sql.ErrNoRows si el usuario no tiene cuenta vinculada.
type SpotifyLinkTx interface {
	WithLockedLink(ctx context.Context, userID uuid.UUID, fn func(link sqlc.SpotifyLink, w SpotifyLinkWriter) error) error
}
