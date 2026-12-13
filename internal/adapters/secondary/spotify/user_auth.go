package spotify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/core/ports"
)

// UserScopes son los permisos que se piden al vincular la cuenta (SPOT-01):
// streaming, user-read-email y user-read-private, que el Web Playback SDK
// exige (sin cualquiera de ellos rechaza el token con "Invalid token
// scopes.", SPOT-02), y los de playback para reproducir en el dispositivo
// del SDK.
//
// user-read-email está solo porque el SDK lo exige: el backend nunca pide
// ni guarda el correo de la cuenta de Spotify.
//
// Al añadir uno, las vinculaciones anteriores quedan sin él: el callback y
// GET /spotify/token comparan los permisos concedidos con esta lista
// (RequiredScopes) y, si falta alguno, no se guarda la vinculación o se
// borra para que el usuario vuelva a vincular.
var UserScopes = []string{"streaming", "user-read-email", "user-read-private", "user-modify-playback-state", "user-read-playback-state"}

// UserAuthConfig configura UserAuthClient. AccountsURL, APIURL y HTTPClient
// son opcionales (se sobreescriben en tests).
type UserAuthConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURI  string
	AccountsURL  string
	APIURL       string
	HTTPClient   *http.Client
}

// UserAuthClient implementa ports.SpotifyUserAuth: Authorization Code con
// PKCE (S256) y, además, el secreto de la app en el canje y la renovación.
type UserAuthClient struct {
	cfg  UserAuthConfig
	http *http.Client
}

var _ ports.SpotifyUserAuth = (*UserAuthClient)(nil)

// NewUserAuth crea el cliente.
func NewUserAuth(cfg UserAuthConfig) *UserAuthClient {
	if cfg.AccountsURL == "" {
		cfg.AccountsURL = defaultAccountsURL
	}
	if cfg.APIURL == "" {
		cfg.APIURL = defaultAPIURL
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	return &UserAuthClient{cfg: cfg, http: httpClient}
}

// RequiredScopes devuelve una copia de UserScopes.
func (c *UserAuthClient) RequiredScopes() []string {
	return append([]string(nil), UserScopes...)
}

// AuthorizeURL arma la URL de consentimiento. show_dialog=true obliga a
// Spotify a mostrar el diálogo aunque el usuario ya hubiera autorizado,
// para que pueda elegir otra cuenta al volver a vincular.
func (c *UserAuthClient) AuthorizeURL(state, codeChallenge string) string {
	params := url.Values{
		"client_id":             {c.cfg.ClientID},
		"response_type":         {"code"},
		"redirect_uri":          {c.cfg.RedirectURI},
		"scope":                 {strings.Join(UserScopes, " ")},
		"state":                 {state},
		"code_challenge_method": {"S256"},
		"code_challenge":        {codeChallenge},
		"show_dialog":           {"true"},
	}
	return c.cfg.AccountsURL + "/authorize?" + params.Encode()
}

// ExchangeCode canjea el código del callback por el par de tokens.
func (c *UserAuthClient) ExchangeCode(ctx context.Context, code, codeVerifier string) (domain.SpotifyTokens, error) {
	tokens, err := c.token(ctx, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {c.cfg.RedirectURI},
		"code_verifier": {codeVerifier},
	})
	if err != nil {
		return domain.SpotifyTokens{}, fmt.Errorf("spotify: canjear código: %w", err)
	}
	if tokens.RefreshToken == "" {
		return domain.SpotifyTokens{}, errors.New("spotify: canjear código: la respuesta no trae refresh_token")
	}
	return tokens, nil
}

// RefreshToken renueva el access token. Spotify puede devolver un refresh
// token nuevo (rotación) o ninguno (se conserva el anterior).
func (c *UserAuthClient) RefreshToken(ctx context.Context, refreshToken string) (domain.SpotifyTokens, error) {
	tokens, err := c.token(ctx, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
	})
	if err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) && apiErr.Status == http.StatusBadRequest && strings.HasPrefix(apiErr.Message, "invalid_grant") {
			return domain.SpotifyTokens{}, domain.ErrSpotifyGrantRevoked
		}
		return domain.SpotifyTokens{}, fmt.Errorf("spotify: renovar token: %w", err)
	}
	return tokens, nil
}

// CurrentUser lee GET /v1/me con el token del usuario.
func (c *UserAuthClient) CurrentUser(ctx context.Context, accessToken string) (domain.SpotifyAccount, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.APIURL+"/v1/me", nil)
	if err != nil {
		return domain.SpotifyAccount{}, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	body, err := doRequest(c.http, req)
	if err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) && apiErr.Status == http.StatusForbidden {
			return domain.SpotifyAccount{}, domain.ErrSpotifyUserNotAllowed
		}
		return domain.SpotifyAccount{}, fmt.Errorf("spotify: leer /v1/me: %w", unavailable(err))
	}
	var me struct {
		ID          string  `json:"id"`
		DisplayName *string `json:"display_name"`
		Product     *string `json:"product"`
	}
	if err := json.Unmarshal(body, &me); err != nil || me.ID == "" {
		return domain.SpotifyAccount{}, errors.New("spotify: respuesta de /v1/me inválida")
	}
	return domain.SpotifyAccount{ID: me.ID, DisplayName: nonEmpty(me.DisplayName), Product: nonEmpty(me.Product)}, nil
}

// token llama a POST /api/token con el secreto de la app (Basic) y el
// client_id en el formulario.
func (c *UserAuthClient) token(ctx context.Context, form url.Values) (domain.SpotifyTokens, error) {
	form.Set("client_id", c.cfg.ClientID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.AccountsURL+"/api/token", strings.NewReader(form.Encode()))
	if err != nil {
		return domain.SpotifyTokens{}, err
	}
	req.SetBasicAuth(c.cfg.ClientID, c.cfg.ClientSecret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	body, err := doRequest(c.http, req)
	if err != nil {
		return domain.SpotifyTokens{}, unavailable(err)
	}
	var resp struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int    `json:"expires_in"`
		Scope        string `json:"scope"`
	}
	if err := json.Unmarshal(body, &resp); err != nil || resp.AccessToken == "" || resp.ExpiresIn <= 0 {
		return domain.SpotifyTokens{}, errors.New("respuesta de token inválida")
	}
	return domain.SpotifyTokens{
		AccessToken:  resp.AccessToken,
		RefreshToken: resp.RefreshToken,
		ExpiresIn:    time.Duration(resp.ExpiresIn) * time.Second,
		Scope:        resp.Scope,
	}, nil
}

// unavailable envuelve en *domain.SpotifyUnavailableError los errores
// temporales: red, timeout, 429 y 5xx. El resto se devuelve igual.
func unavailable(err error) error {
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return &domain.SpotifyUnavailableError{Err: err}
	}
	if apiErr.Status == http.StatusTooManyRequests || apiErr.Status >= 500 {
		return &domain.SpotifyUnavailableError{RetryAfter: apiErr.RetryAfter(), Err: err}
	}
	return err
}

func nonEmpty(s *string) *string {
	if s == nil || *s == "" {
		return nil
	}
	return s
}
