package deezer

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"golang.org/x/time/rate"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
)

// signedPreview imita el enlace firmado real de Deezer.
const signedPreview = "https://cdnt-preview.dzcdn.net/api/1/1/3/6/9/0/3693fe7f.mp3?hdnea=exp=1797120987~acl=/api/1/1/3/6/9/0/3693fe7f.mp3*~data=user_id=0,application_id=42~hmac=d416"

func newTestClient(t *testing.T, handler http.HandlerFunc) (*Client, *[]string) {
	t.Helper()
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.EscapedPath())
		handler(w, r)
	}))
	t.Cleanup(srv.Close)
	return New(Config{BaseURL: srv.URL, Limiter: rate.NewLimiter(rate.Inf, 1)}), &paths
}

func TestPreviewByISRCEncontrada(t *testing.T) {
	c, paths := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"id":116348190,"readable":true,"isrc":"GBAYE0601498","preview":"` + signedPreview + `"}`))
	})
	p, err := c.PreviewByISRC(context.Background(), "GBAYE0601498")
	if err != nil {
		t.Fatalf("PreviewByISRC: %v", err)
	}
	if (*paths)[0] != "/track/isrc:GBAYE0601498" {
		t.Errorf("ruta = %q", (*paths)[0])
	}
	if p.DeezerID != 116348190 || p.URL != signedPreview {
		t.Errorf("preview = %+v", p)
	}
	if want := time.Unix(1797120987, 0); !p.ExpiresAt.Equal(want) {
		t.Errorf("ExpiresAt = %v, esperaba %v", p.ExpiresAt, want)
	}
}

func TestPreviewByIDRuta(t *testing.T) {
	c, paths := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"id":42,"preview":"` + signedPreview + `"}`))
	})
	if _, err := c.PreviewByID(context.Background(), 42); err != nil {
		t.Fatalf("PreviewByID: %v", err)
	}
	if (*paths)[0] != "/track/42" {
		t.Errorf("ruta = %q", (*paths)[0])
	}
}

func TestPreviewNoEncontrada(t *testing.T) {
	cases := map[string]string{
		// Deezer responde 200 con el error en el cuerpo.
		"código 800": `{"error":{"type":"DataException","message":"no data","code":800}}`,
		// Existe pero no se puede escuchar.
		"preview vacío": `{"id":10043333,"readable":false,"preview":""}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			c, _ := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) })
			if _, err := c.PreviewByISRC(context.Background(), "QZZZZ9999999"); !errors.Is(err, domain.ErrPreviewNotFound) {
				t.Fatalf("err = %v, esperaba ErrPreviewNotFound", err)
			}
		})
	}
}

func TestPreviewErroresTemporales(t *testing.T) {
	cases := []struct {
		name      string
		status    int
		header    string
		body      string
		wantRetry time.Duration
	}{
		{name: "cuota", status: 200, body: `{"error":{"type":"Exception","message":"Quota limit exceeded","code":4}}`, wantRetry: 5 * time.Second},
		{name: "ocupado", status: 200, body: `{"error":{"type":"Exception","message":"busy","code":700}}`, wantRetry: 5 * time.Second},
		{name: "HTTP 503 con Retry-After", status: 503, header: "7", wantRetry: 7 * time.Second},
		{name: "HTTP 500", status: 500},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				if tc.header != "" {
					w.Header().Set("Retry-After", tc.header)
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			})
			_, err := c.PreviewByISRC(context.Background(), "GBAYE0601498")
			var apiErr *APIError
			if !errors.As(err, &apiErr) || errors.Is(err, domain.ErrPreviewNotFound) {
				t.Fatalf("err = %v, esperaba *APIError temporal", err)
			}
			if apiErr.RetryAfter() != tc.wantRetry {
				t.Errorf("RetryAfter = %v, esperaba %v", apiErr.RetryAfter(), tc.wantRetry)
			}
		})
	}
}

func TestExpirySinFirma(t *testing.T) {
	for _, u := range []string{"https://cdn/x.mp3", "https://cdn/x.mp3?hdnea=acl=/x~hmac=1", "%%%"} {
		if got := expiry(u); !got.IsZero() {
			t.Errorf("expiry(%q) = %v, esperaba cero", u, got)
		}
	}
}
