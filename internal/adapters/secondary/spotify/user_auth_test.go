package spotify

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
)

// fakeAccounts simula /api/token (Authorization Code con PKCE y refresh) y
// /v1/me. challenge es el code_challenge que recibió /authorize.
func fakeAccounts(t *testing.T, challenge string, token func(w http.ResponseWriter, r *http.Request), me func(w http.ResponseWriter, r *http.Request)) *UserAuthClient {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/token", func(w http.ResponseWriter, r *http.Request) {
		id, secret, ok := r.BasicAuth()
		if !ok || id != "link-client" || secret != "link-secret" || r.FormValue("client_id") != "link-client" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_client"}`))
			return
		}
		if r.FormValue("grant_type") == "authorization_code" {
			sum := sha256.Sum256([]byte(r.FormValue("code_verifier")))
			if base64.RawURLEncoding.EncodeToString(sum[:]) != challenge || r.FormValue("redirect_uri") != "http://127.0.0.1:8080/cb" {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"code_verifier was incorrect"}`))
				return
			}
		}
		token(w, r)
	})
	if me != nil {
		mux.HandleFunc("GET /v1/me", me)
	}
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return NewUserAuth(UserAuthConfig{ClientID: "link-client", ClientSecret: "link-secret", RedirectURI: "http://127.0.0.1:8080/cb", AccountsURL: srv.URL, APIURL: srv.URL})
}

func pkce(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func TestAuthorizeURL(t *testing.T) {
	c := NewUserAuth(UserAuthConfig{ClientID: "link-client", RedirectURI: "http://127.0.0.1:8080/cb"})
	u, err := url.Parse(c.AuthorizeURL("st", "ch"))
	if err != nil || u.Host != "accounts.spotify.com" || u.Path != "/authorize" {
		t.Fatalf("url: %v %v", u, err)
	}
	q := u.Query()
	want := map[string]string{
		"client_id": "link-client", "response_type": "code", "redirect_uri": "http://127.0.0.1:8080/cb",
		"scope": "streaming user-read-email user-read-private user-modify-playback-state user-read-playback-state",
		"state": "st", "code_challenge_method": "S256", "code_challenge": "ch", "show_dialog": "true",
	}
	for k, v := range want {
		if q.Get(k) != v {
			t.Errorf("%s = %q, esperaba %q", k, q.Get(k), v)
		}
	}
}

func TestExchangeCodeYRefresh(t *testing.T) {
	const verifier = "verificador-de-prueba-con-mas-de-cuarenta-y-tres-caracteres-xx"
	c := fakeAccounts(t, pkce(verifier), func(w http.ResponseWriter, r *http.Request) {
		switch r.FormValue("grant_type") {
		case "authorization_code":
			_, _ = w.Write([]byte(`{"access_token":"a1","refresh_token":"r1","expires_in":3600,"scope":"streaming user-read-private","token_type":"Bearer"}`))
		case "refresh_token":
			if r.FormValue("refresh_token") == "revocado" {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"Refresh token revoked"}`))
				return
			}
			// Sin refresh_token: el anterior sigue valiendo.
			_, _ = w.Write([]byte(`{"access_token":"a2","expires_in":3600,"scope":"streaming"}`))
		}
	}, nil)
	ctx := context.Background()

	got, err := c.ExchangeCode(ctx, "code", verifier)
	if err != nil || got.AccessToken != "a1" || got.RefreshToken != "r1" || got.ExpiresIn != time.Hour || got.Scope != "streaming user-read-private" {
		t.Fatalf("ExchangeCode = %+v, %v", got, err)
	}
	if _, err := c.ExchangeCode(ctx, "code", "otro-verificador"); err == nil || errors.Is(err, domain.ErrSpotifyGrantRevoked) {
		t.Errorf("un verifier incorrecto debe fallar sin confundirse con revocación: %v", err)
	}

	got, err = c.RefreshToken(ctx, "r1")
	if err != nil || got.AccessToken != "a2" || got.RefreshToken != "" {
		t.Fatalf("RefreshToken = %+v, %v", got, err)
	}
	if _, err := c.RefreshToken(ctx, "revocado"); !errors.Is(err, domain.ErrSpotifyGrantRevoked) {
		t.Errorf("invalid_grant al renovar: %v", err)
	}
}

func TestTokenErroresTemporales(t *testing.T) {
	c := fakeAccounts(t, "", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "7")
		w.WriteHeader(http.StatusServiceUnavailable)
	}, nil)
	_, err := c.RefreshToken(context.Background(), "r1")
	var unavail *domain.SpotifyUnavailableError
	if !errors.As(err, &unavail) || unavail.RetryAfter != 7*time.Second {
		t.Fatalf("un 503 debe ser SpotifyUnavailableError con Retry-After: %v", err)
	}

	down := NewUserAuth(UserAuthConfig{ClientID: "x", ClientSecret: "y", AccountsURL: "http://127.0.0.1:1"})
	if _, err := down.RefreshToken(context.Background(), "r1"); !errors.As(err, &unavail) {
		t.Errorf("un error de red debe ser SpotifyUnavailableError: %v", err)
	}
}

func TestCurrentUser(t *testing.T) {
	c := fakeAccounts(t, "", func(http.ResponseWriter, *http.Request) {}, func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("Authorization") {
		case "Bearer premium":
			_, _ = w.Write([]byte(`{"id":"spoti","display_name":"Lily","product":"premium"}`))
		case "Bearer sin-datos":
			_, _ = w.Write([]byte(`{"id":"spoti2","display_name":null}`))
		case "Bearer no-autorizado":
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":{"status":403,"message":"User not registered in the Developer Dashboard"}}`))
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	})
	ctx := context.Background()

	acc, err := c.CurrentUser(ctx, "premium")
	if err != nil || acc.ID != "spoti" || *acc.DisplayName != "Lily" || *acc.Product != "premium" {
		t.Fatalf("CurrentUser = %+v, %v", acc, err)
	}
	acc, err = c.CurrentUser(ctx, "sin-datos")
	if err != nil || acc.DisplayName != nil || acc.Product != nil {
		t.Fatalf("campos ausentes deben quedar nil: %+v, %v", acc, err)
	}
	if _, err := c.CurrentUser(ctx, "no-autorizado"); !errors.Is(err, domain.ErrSpotifyUserNotAllowed) {
		t.Errorf("403: %v", err)
	}
	var unavail *domain.SpotifyUnavailableError
	if _, err := c.CurrentUser(ctx, "otro"); !errors.As(err, &unavail) {
		t.Errorf("500: %v", err)
	}
}

// SPOT-02: el Web Playback SDK exige streaming, user-read-email y
// user-read-private; RequiredScopes devuelve UserScopes sin exponer el
// slice.
func TestRequiredScopes(t *testing.T) {
	c := NewUserAuth(UserAuthConfig{})
	got := c.RequiredScopes()
	for _, s := range []string{"streaming", "user-read-email", "user-read-private"} {
		if !slices.Contains(got, s) {
			t.Errorf("RequiredScopes = %v, falta %q", got, s)
		}
	}
	if !slices.Equal(got, UserScopes) {
		t.Errorf("RequiredScopes = %v, esperaba UserScopes %v", got, UserScopes)
	}
	got[0] = "modificado"
	if UserScopes[0] == "modificado" {
		t.Error("RequiredScopes debe devolver una copia")
	}
}
