package middleware

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestIPRateLimit(t *testing.T) {
	h := IPRateLimit(3)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	do := func(ip string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = ip
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	for i := range 3 {
		if rec := do("203.0.113.1"); rec.Code != http.StatusNoContent {
			t.Fatalf("petición %d: código %d", i+1, rec.Code)
		}
	}
	rec := do("203.0.113.1")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("la cuarta debía ser 429, fue %d", rec.Code)
	}
	if secs, err := strconv.Atoi(rec.Header().Get("Retry-After")); err != nil || secs < 1 || secs > 20 {
		t.Errorf("Retry-After = %q", rec.Header().Get("Retry-After"))
	}
	// Otra IP tiene su propio contador.
	if rec := do("203.0.113.2"); rec.Code != http.StatusNoContent {
		t.Errorf("otra IP: código %d", rec.Code)
	}
}

func TestIPRateLimitRecuperaTurnos(t *testing.T) {
	now := time.Unix(0, 0)
	l := &ipLimiter{limit: 1, burst: 1, clients: map[string]*ipClient{}, now: func() time.Time { return now }}
	if l.allow("a") != 0 {
		t.Fatal("la primera debía pasar")
	}
	if l.allow("a") == 0 {
		t.Fatal("la segunda debía esperar")
	}
	now = now.Add(time.Second)
	if l.allow("a") != 0 {
		t.Fatal("tras un segundo debía pasar")
	}
	// Las IP inactivas se olvidan.
	now = now.Add(ipIdleTTL + time.Second)
	l.allow("b")
	if _, ok := l.clients["a"]; ok {
		t.Error("la IP inactiva debía borrarse")
	}
}

func TestIPRateLimitDesactivado(t *testing.T) {
	h := IPRateLimit(0)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	for range 100 {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusNoContent {
			t.Fatalf("código %d", rec.Code)
		}
	}
}
