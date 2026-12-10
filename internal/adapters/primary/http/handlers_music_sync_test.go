package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/core/services"
)

// CAT-01: POST /music/artists/{id}/sync exige Bearer y, sin Spotify
// configurado, responde 503.
func TestSyncArtistHTTP(t *testing.T) {
	music := services.NewMusicService(nil, nil, nil, nil, 0, services.SearchEnrichment{})
	h := NewRouter(RouterOptions{Auth: &AuthHandler{}, Music: NewMusicHandler(music), JWT: staticJWT{userID: uuid.New()}})
	path := "/api/v1/music/artists/" + uuid.NewString() + "/sync"

	if rec := spotifyRequest(h, http.MethodPost, path, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("sin Bearer: %d", rec.Code)
	}
	if rec := spotifyRequest(h, http.MethodPost, path, "valid"); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("sin Spotify: %d %s", rec.Code, rec.Body)
	}
}

func TestErroresDeSincronizacion(t *testing.T) {
	cases := []struct {
		err        error
		code       int
		retryAfter string
	}{
		{domain.ErrArtistNotOnSpotify, http.StatusConflict, ""},
		{domain.ErrCatalogSyncUnavailable, http.StatusServiceUnavailable, ""},
		{&domain.SyncQueueFullError{RetryAfter: time.Minute}, http.StatusServiceUnavailable, "60"},
		{&domain.RateLimitError{Msg: "límite", RetryAt: time.Now().Add(time.Hour)}, http.StatusTooManyRequests, "3600"},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		writeServiceError(rec, c.err)
		if rec.Code != c.code || rec.Header().Get("Retry-After") != c.retryAfter {
			t.Errorf("%v: %d %q, esperaba %d %q", c.err, rec.Code, rec.Header().Get("Retry-After"), c.code, c.retryAfter)
		}
	}
}
