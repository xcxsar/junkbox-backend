package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/core/services"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// previewStore guarda una sola canción (id 7) con el estado dado.
type previewStore struct{ row sqlc.GetTrackPreviewRow }

func (s *previewStore) GetTrackPreview(_ context.Context, arg sqlc.GetTrackPreviewParams) (sqlc.GetTrackPreviewRow, error) {
	if arg.ID != s.row.ID {
		return sqlc.GetTrackPreviewRow{}, sql.ErrNoRows
	}
	return s.row, nil
}
func (s *previewStore) SaveTrackPreview(context.Context, sqlc.SaveTrackPreviewParams) error {
	return nil
}
func (s *previewStore) MarkTrackPreviewNotFound(context.Context, int32) error { return nil }

type previewProvider struct {
	preview domain.Preview
	err     error
}

func (p previewProvider) PreviewByISRC(context.Context, string) (domain.Preview, error) {
	return p.preview, p.err
}
func (p previewProvider) PreviewByID(context.Context, int64) (domain.Preview, error) {
	return p.preview, p.err
}

type previewRetryErr struct{}

func (previewRetryErr) Error() string             { return "cuota" }
func (previewRetryErr) RetryAfter() time.Duration { return 9 * time.Second }

func previewRouter(isrc bool, provider previewProvider, ipLimit int) http.Handler {
	row := sqlc.GetTrackPreviewRow{ID: 7, PreviewStatus: "unknown", Isrc: sql.NullString{String: "GBAYE0601498", Valid: isrc}}
	svc := services.NewPreviewService(&previewStore{row: row}, provider)
	return NewRouter(RouterOptions{Auth: &AuthHandler{}, Previews: NewPreviewHandler(svc), PreviewIPLimit: ipLimit})
}

func doPreview(h http.Handler, method, id string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api/v1/music/tracks/"+id+"/preview", nil)
	req.RemoteAddr = "203.0.113.9:1234"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestPreviewRedirigeSinAutenticacion(t *testing.T) {
	const mp3 = "https://cdnt-preview.dzcdn.net/x.mp3?hdnea=exp=1~hmac=1"
	h := previewRouter(true, previewProvider{preview: domain.Preview{DeezerID: 1, URL: mp3}}, 0)
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		rec := doPreview(h, method, "7")
		if rec.Code != http.StatusFound {
			t.Fatalf("%s: código %d, esperaba 302: %s", method, rec.Code, rec.Body)
		}
		if got := rec.Header().Get("Location"); got != mp3 {
			t.Errorf("%s: Location = %q", method, got)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s: Cache-Control = %q", method, got)
		}
	}
}

func TestPreviewErrores(t *testing.T) {
	cases := []struct {
		name      string
		isrc      bool
		provider  previewProvider
		id        string
		wantCode  int
		wantMsg   string
		wantRetry string
	}{
		{name: "sin ISRC", isrc: false, id: "7", wantCode: 404, wantMsg: "esta canción no tiene vista previa"},
		{name: "Deezer no la tiene", isrc: true, provider: previewProvider{err: domain.ErrPreviewNotFound}, id: "7", wantCode: 404, wantMsg: "esta canción no tiene vista previa"},
		{name: "canción inexistente", isrc: true, id: "8", wantCode: 404, wantMsg: "no encontrado"},
		{name: "Deezer no responde", isrc: true, provider: previewProvider{err: previewRetryErr{}}, id: "7", wantCode: 503, wantRetry: "9"},
		{name: "id inválido", isrc: true, id: "abc", wantCode: 400},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := doPreview(previewRouter(tc.isrc, tc.provider, 0), http.MethodGet, tc.id)
			if rec.Code != tc.wantCode {
				t.Fatalf("código %d, esperaba %d: %s", rec.Code, tc.wantCode, rec.Body)
			}
			var body struct {
				Error string `json:"error"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("cuerpo no es JSON: %q", rec.Body)
			}
			if tc.wantMsg != "" && body.Error != tc.wantMsg {
				t.Errorf("error = %q, esperaba %q", body.Error, tc.wantMsg)
			}
			if got := rec.Header().Get("Retry-After"); got != tc.wantRetry {
				t.Errorf("Retry-After = %q, esperaba %q", got, tc.wantRetry)
			}
		})
	}
}

func TestPreviewLimitePorIPCompartidoEntreGETyHEAD(t *testing.T) {
	h := previewRouter(false, previewProvider{}, 2)
	doPreview(h, http.MethodGet, "7")
	doPreview(h, http.MethodHead, "7")
	if rec := doPreview(h, http.MethodGet, "7"); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("la tercera debía ser 429, fue %d", rec.Code)
	}
}

func TestPreviewRutaNoMontadaSinHandler(t *testing.T) {
	h := NewRouter(RouterOptions{Auth: &AuthHandler{}})
	if rec := doPreview(h, http.MethodGet, "7"); rec.Code != http.StatusNotFound && rec.Code != http.StatusUnauthorized {
		t.Fatalf("código %d", rec.Code)
	}
}
