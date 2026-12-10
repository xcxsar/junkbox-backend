package domain

import (
	"errors"
	"time"
)

// Errores de la vinculación de la cuenta de Spotify (SPOT-01). Si no hay
// vinculación se usa ErrNotFound.
var (
	// ErrSpotifyLinkDisabled: el servidor no tiene configurada la
	// vinculación (SPOTIFY_LINK_*). Se responde 503.
	ErrSpotifyLinkDisabled = errors.New("spotify: la vinculación de cuentas no está configurada")
	// ErrSpotifyStateInvalid: el state del callback no existe, ya se usó o
	// venció (el usuario tardó más de 10 minutos en autorizar).
	ErrSpotifyStateInvalid = errors.New("spotify: state de OAuth inválido o vencido")
	// ErrSpotifyAuthDenied: el usuario canceló la autorización en Spotify.
	ErrSpotifyAuthDenied = errors.New("spotify: el usuario no autorizó el acceso")
	// ErrSpotifyAccountTaken: la cuenta de Spotify ya está vinculada a otro
	// usuario de Junkbox.
	ErrSpotifyAccountTaken = errors.New("spotify: la cuenta ya está vinculada a otro usuario")
	// ErrSpotifyUserNotAllowed: la app de Spotify está en Development Mode y
	// la cuenta no está entre los usuarios autorizados del panel (403).
	ErrSpotifyUserNotAllowed = errors.New("spotify: la cuenta no está autorizada en la app de Spotify")
	// ErrSpotifyGrantRevoked: Spotify rechazó el refresh token
	// (invalid_grant), normalmente porque el usuario quitó el acceso desde
	// su cuenta de Spotify.
	ErrSpotifyGrantRevoked = errors.New("spotify: el acceso fue revocado")
)

// SpotifyUnavailableError indica que Spotify no respondió o respondió con
// un error temporal (5xx, 429, red). Se responde 503 con Retry-After.
type SpotifyUnavailableError struct {
	// RetryAfter es la espera que indicó Spotify (0 si no indicó ninguna).
	RetryAfter time.Duration
	Err        error
}

func (e *SpotifyUnavailableError) Error() string {
	return "spotify: no disponible: " + e.Err.Error()
}

func (e *SpotifyUnavailableError) Unwrap() error { return e.Err }

// SpotifyTokens es la respuesta del endpoint de tokens de Spotify.
// RefreshToken puede venir vacío al renovar: se conserva el anterior.
type SpotifyTokens struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    time.Duration
	Scope        string
}

// SpotifyAccount son los datos de GET /v1/me que se guardan. DisplayName y
// Product pueden faltar; en Development Mode Product siempre falta.
type SpotifyAccount struct {
	ID          string
	DisplayName *string
	Product     *string
}

// SpotifyProfile es la cuenta de Spotify vinculada tal como se expone en
// UserProfile.spotify. No incluye el producto (Premium o Free): con la app
// en Development Mode Spotify no lo devuelve, así que lo comprueba el Web
// Playback SDK (evento account_error).
type SpotifyProfile struct {
	DisplayName *string `json:"display_name"`
}

// SpotifyAccessToken es la respuesta de GET /api/v1/spotify/token.
type SpotifyAccessToken struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int64  `json:"expires_in"` // segundos
}
