package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/core/ports"
	"github.com/xcxsar/junkbox-backend/internal/core/services"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// spotifyFakes implementa el store, la transacción, el cifrado (identidad)
// y Spotify (siempre la misma cuenta y tokens) en memoria.
type spotifyFakes struct {
	mu     sync.Mutex
	states map[string]sqlc.InsertSpotifyOAuthStateParams
	links  map[uuid.UUID]sqlc.SpotifyLink
	// refreshErr es lo que devuelve la renovación.
	refreshErr error
	// granted son los permisos que concede ExchangeCode (default
	// fakeScopes, los que exige RequiredScopes).
	granted string
}

const fakeScopes = "streaming user-read-email"

func newSpotifyFakes() *spotifyFakes {
	return &spotifyFakes{states: map[string]sqlc.InsertSpotifyOAuthStateParams{}, links: map[uuid.UUID]sqlc.SpotifyLink{}, granted: fakeScopes}
}

func (f *spotifyFakes) PruneSpotifyOAuthStates(context.Context, sqlc.PruneSpotifyOAuthStatesParams) error {
	return nil
}
func (f *spotifyFakes) InsertSpotifyOAuthState(_ context.Context, a sqlc.InsertSpotifyOAuthStateParams) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.states[a.StateHash] = a
	return nil
}
func (f *spotifyFakes) ConsumeSpotifyOAuthState(_ context.Context, h string) (sqlc.ConsumeSpotifyOAuthStateRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	st, ok := f.states[h]
	if !ok {
		return sqlc.ConsumeSpotifyOAuthStateRow{}, sql.ErrNoRows
	}
	delete(f.states, h)
	return sqlc.ConsumeSpotifyOAuthStateRow{UserID: st.UserID, CodeVerifierEnc: st.CodeVerifierEnc, ExpiresAt: st.ExpiresAt}, nil
}
func (f *spotifyFakes) UpsertSpotifyLink(_ context.Context, a sqlc.UpsertSpotifyLinkParams) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.links[a.UserID] = sqlc.SpotifyLink{UserID: a.UserID, Scopes: a.Scopes, AccessTokenEnc: a.AccessTokenEnc, RefreshTokenEnc: a.RefreshTokenEnc, ExpiresAt: a.ExpiresAt}
	return nil
}
func (f *spotifyFakes) GetSpotifyLink(_ context.Context, id uuid.UUID) (sqlc.SpotifyLink, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	l, ok := f.links[id]
	if !ok {
		return l, sql.ErrNoRows
	}
	return l, nil
}
func (f *spotifyFakes) DeleteSpotifyLink(_ context.Context, id uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.links, id)
	return nil
}
func (f *spotifyFakes) UpdateSpotifyLinkTokens(context.Context, sqlc.UpdateSpotifyLinkTokensParams) error {
	return nil
}
func (f *spotifyFakes) WithLockedLink(ctx context.Context, id uuid.UUID, fn func(sqlc.SpotifyLink, ports.SpotifyLinkWriter) error) error {
	l, err := f.GetSpotifyLink(ctx, id)
	if err != nil {
		return err
	}
	return fn(l, f)
}

func (f *spotifyFakes) Seal(p, _ string) (string, error) { return p, nil }
func (f *spotifyFakes) Open(v, _ string) (string, error) { return v, nil }

func (f *spotifyFakes) AuthorizeURL(state, challenge string) string {
	return "https://accounts.spotify.com/authorize?" + url.Values{"state": {state}, "code_challenge": {challenge}}.Encode()
}
func (f *spotifyFakes) RequiredScopes() []string { return strings.Fields(fakeScopes) }
func (f *spotifyFakes) ExchangeCode(context.Context, string, string) (domain.SpotifyTokens, error) {
	return domain.SpotifyTokens{AccessToken: "acc", RefreshToken: "ref", ExpiresIn: time.Hour, Scope: f.granted}, nil
}
func (f *spotifyFakes) RefreshToken(context.Context, string) (domain.SpotifyTokens, error) {
	return domain.SpotifyTokens{}, f.refreshErr
}
func (f *spotifyFakes) CurrentUser(context.Context, string) (domain.SpotifyAccount, error) {
	return domain.SpotifyAccount{ID: "spoti"}, nil
}

const settingsURL = frontendOrigin + "/configuracion"

func newSpotifyRouter(svc *services.SpotifyLinkService, userID uuid.UUID) http.Handler {
	return NewRouter(RouterOptions{
		Auth:    &AuthHandler{},
		Spotify: NewSpotifyHandler(svc, frontendOrigin),
		JWT:     staticJWT{userID: userID},
	})
}

func spotifyRequest(h http.Handler, method, path, bearer string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestSpotifyHTTPFlujoCompleto(t *testing.T) {
	userID := uuid.New()
	f := newSpotifyFakes()
	h := newSpotifyRouter(services.NewSpotifyLinkService(f, f, f, f), userID)

	for _, r := range [][2]string{{http.MethodGet, "/api/v1/spotify/link"}, {http.MethodDelete, "/api/v1/spotify/link"}, {http.MethodGet, "/api/v1/spotify/token"}} {
		if rec := spotifyRequest(h, r[0], r[1], ""); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s sin Bearer: %d", r[0], r[1], rec.Code)
		}
	}

	if rec := spotifyRequest(h, http.MethodGet, "/api/v1/spotify/token", "valid"); rec.Code != http.StatusNotFound {
		t.Fatalf("token sin vincular: %d %s", rec.Code, rec.Body)
	}

	rec := spotifyRequest(h, http.MethodGet, "/api/v1/spotify/link", "valid")
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" || !strings.Contains(rec.Body.String(), `"authorize_url":"https://accounts.spotify.com/authorize?`) {
		t.Fatalf("link: %d %v %s", rec.Code, rec.Header(), rec.Body)
	}
	var body struct {
		AuthorizeURL string `json:"authorize_url"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	authorize, _ := url.Parse(body.AuthorizeURL)
	state := authorize.Query().Get("state")

	// El callback es público (sin Bearer).
	rec = spotifyRequest(h, http.MethodGet, "/api/v1/spotify/callback?code=abc&state="+state, "")
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != settingsURL+"?spotify=linked" {
		t.Fatalf("callback: %d %q", rec.Code, rec.Header().Get("Location"))
	}

	rec = spotifyRequest(h, http.MethodGet, "/api/v1/spotify/token", "valid")
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" || !strings.HasPrefix(rec.Body.String(), `{"access_token":"acc","expires_in":`) {
		t.Fatalf("token: %d %s", rec.Code, rec.Body)
	}

	for range 2 {
		if rec := spotifyRequest(h, http.MethodDelete, "/api/v1/spotify/link", "valid"); rec.Code != http.StatusNoContent {
			t.Fatalf("delete: %d", rec.Code)
		}
	}
	if rec := spotifyRequest(h, http.MethodGet, "/api/v1/spotify/token", "valid"); rec.Code != http.StatusNotFound {
		t.Errorf("token tras desvincular: %d", rec.Code)
	}
}

func TestSpotifyHTTPSpotifyCaido(t *testing.T) {
	userID := uuid.New()
	f := newSpotifyFakes()
	f.links[userID] = sqlc.SpotifyLink{UserID: userID, Scopes: fakeScopes, AccessTokenEnc: "a", RefreshTokenEnc: "r", ExpiresAt: time.Now()}
	f.refreshErr = &domain.SpotifyUnavailableError{RetryAfter: 7 * time.Second, Err: errors.New("503")}
	h := newSpotifyRouter(services.NewSpotifyLinkService(f, f, f, f), userID)

	rec := spotifyRequest(h, http.MethodGet, "/api/v1/spotify/token", "valid")
	if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") != "7" {
		t.Fatalf("Spotify caído: %d %q", rec.Code, rec.Header().Get("Retry-After"))
	}

	f.refreshErr = &domain.SpotifyUnavailableError{Err: errors.New("timeout")}
	if rec := spotifyRequest(h, http.MethodGet, "/api/v1/spotify/token", "valid"); rec.Header().Get("Retry-After") != "5" {
		t.Errorf("sin Retry-After de Spotify se sugieren 5 s: %q", rec.Header().Get("Retry-After"))
	}
}

// SPOT-02: un callback sin todos los permisos redirige con reason=failed y
// no vincula; una vinculación vieja sin ellos da 404 en /token y se borra.
func TestSpotifyHTTPPermisosIncompletos(t *testing.T) {
	userID := uuid.New()
	f := newSpotifyFakes()
	f.granted = "streaming"
	h := newSpotifyRouter(services.NewSpotifyLinkService(f, f, f, f), userID)

	rec := spotifyRequest(h, http.MethodGet, "/api/v1/spotify/link", "valid")
	var body struct {
		AuthorizeURL string `json:"authorize_url"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	authorize, _ := url.Parse(body.AuthorizeURL)
	rec = spotifyRequest(h, http.MethodGet, "/api/v1/spotify/callback?code=abc&state="+authorize.Query().Get("state"), "")
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != settingsURL+"?reason=failed&spotify=error" {
		t.Fatalf("callback sin permisos: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	if len(f.links) != 0 {
		t.Fatal("no debe guardarse una vinculación sin todos los permisos")
	}

	f.links[userID] = sqlc.SpotifyLink{UserID: userID, Scopes: "streaming", AccessTokenEnc: "a", RefreshTokenEnc: "r", ExpiresAt: time.Now().Add(time.Hour)}
	if rec := spotifyRequest(h, http.MethodGet, "/api/v1/spotify/token", "valid"); rec.Code != http.StatusNotFound {
		t.Fatalf("token con vinculación vieja: %d %s", rec.Code, rec.Body)
	}
	if _, ok := f.links[userID]; ok {
		t.Error("la vinculación vieja debe borrarse")
	}
}

func TestSpotifyHTTPDesactivada(t *testing.T) {
	h := newSpotifyRouter(nil, uuid.New())
	for _, r := range [][2]string{{http.MethodGet, "/api/v1/spotify/link"}, {http.MethodDelete, "/api/v1/spotify/link"}, {http.MethodGet, "/api/v1/spotify/token"}} {
		if rec := spotifyRequest(h, r[0], r[1], "valid"); rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s %s desactivada: %d", r[0], r[1], rec.Code)
		}
	}
	rec := spotifyRequest(h, http.MethodGet, "/api/v1/spotify/callback?code=x&state=y", "")
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != settingsURL+"?reason=failed&spotify=error" {
		t.Errorf("callback desactivada: %d %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestSpotifyHTTPCallbackErrores(t *testing.T) {
	h := newSpotifyRouter(services.NewSpotifyLinkService(newSpotifyFakes(), nil, nil, nil), uuid.New())
	rec := spotifyRequest(h, http.MethodGet, "/api/v1/spotify/callback?error=access_denied&state=desconocido", "")
	if rec.Header().Get("Location") != settingsURL+"?reason=expired&spotify=error" {
		t.Errorf("state desconocido: %q", rec.Header().Get("Location"))
	}

	for err, reason := range map[error]string{
		domain.ErrSpotifyAuthDenied:                           "denied",
		domain.ErrSpotifyStateInvalid:                         "expired",
		domain.ErrSpotifyAccountTaken:                         "already_linked",
		domain.ErrSpotifyUserNotAllowed:                       "not_allowed",
		errors.New("cualquier otro"):                          "failed",
		&domain.SpotifyUnavailableError{Err: errors.New("x")}: "failed",
	} {
		if got := callbackReason(err); got != reason {
			t.Errorf("%v: %q, esperaba %q", err, got, reason)
		}
	}
	if callbackReason(nil) != "" {
		t.Error("sin error no hay reason")
	}
}
