package middleware

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

// AUTH-07: X-Forwarded-For solo se acepta de un proxy de confianza, y se
// lee de derecha a izquierda para que el cliente no pueda inventar su IP.
func TestClientIP(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("::1/128")}
	cases := []struct {
		name    string
		trusted []netip.Prefix
		remote  string
		xff     []string
		want    string
	}{
		{"sin proxies: ignora XFF", nil, "203.0.113.5:4000", []string{"1.1.1.1"}, "203.0.113.5"},
		{"conexión no confiable: ignora XFF", trusted, "203.0.113.5:4000", []string{"1.1.1.1"}, "203.0.113.5"},
		{"proxy de confianza", trusted, "10.0.0.2:4000", []string{"198.51.100.7"}, "198.51.100.7"},
		{"cliente falsifica la izquierda", trusted, "10.0.0.2:4000", []string{"1.1.1.1, 198.51.100.7"}, "198.51.100.7"},
		{"varios proxies de confianza", trusted, "10.0.0.2:4000", []string{"1.1.1.1, 198.51.100.7, 10.0.0.9"}, "198.51.100.7"},
		{"varias cabeceras", trusted, "10.0.0.2:4000", []string{"1.1.1.1", "198.51.100.7"}, "198.51.100.7"},
		{"proxy sin XFF", trusted, "10.0.0.2:4000", nil, "10.0.0.2"},
		{"XFF malformado", trusted, "10.0.0.2:4000", []string{"basura"}, "10.0.0.2"},
		{"XFF con puerto", trusted, "10.0.0.2:4000", []string{"198.51.100.7:5555"}, "198.51.100.7"},
		{"IPv6 local de confianza", trusted, "[::1]:4000", []string{"2001:db8::1"}, "2001:db8::1"},
		{"IPv4 en IPv6", trusted, "[::ffff:10.0.0.2]:4000", []string{"198.51.100.7"}, "198.51.100.7"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got string
			h := ClientIP(c.trusted, 0)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = r.RemoteAddr }))
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = c.remote
			for _, v := range c.xff {
				req.Header.Add("X-Forwarded-For", v)
			}
			h.ServeHTTP(httptest.NewRecorder(), req)
			if got != c.want {
				t.Errorf("RemoteAddr = %q, esperaba %q", got, c.want)
			}
		})
	}
}

// DEPLOY-02: con TRUSTED_PROXY_HOPS la IP del cliente es la entrada hops de
// X-Forwarded-For contando desde la derecha, venga de donde venga la
// conexión (el router de Heroku no tiene IP fijas).
func TestClientIPByHops(t *testing.T) {
	cases := []struct {
		name   string
		hops   int
		remote string
		xff    []string
		want   string
	}{
		{"un proxy (Heroku)", 1, "10.1.2.3:4000", []string{"198.51.100.7"}, "198.51.100.7"},
		{"cliente falsifica la izquierda", 1, "10.1.2.3:4000", []string{"1.1.1.1, 198.51.100.7"}, "198.51.100.7"},
		{"conexión desde IP pública", 1, "203.0.113.9:4000", []string{"198.51.100.7"}, "198.51.100.7"},
		{"dos proxies", 2, "10.1.2.3:4000", []string{"1.1.1.1, 198.51.100.7, 172.16.0.4"}, "198.51.100.7"},
		{"varias cabeceras", 1, "10.1.2.3:4000", []string{"1.1.1.1", "198.51.100.7"}, "198.51.100.7"},
		{"sin XFF", 1, "10.1.2.3:4000", nil, "10.1.2.3"},
		{"faltan entradas", 2, "10.1.2.3:4000", []string{"198.51.100.7"}, "10.1.2.3"},
		{"entrada malformada", 1, "10.1.2.3:4000", []string{"198.51.100.7, basura"}, "10.1.2.3"},
		{"entrada vacía", 1, "10.1.2.3:4000", []string{"198.51.100.7,"}, "10.1.2.3"},
		{"XFF con puerto", 1, "10.1.2.3:4000", []string{"198.51.100.7:5555"}, "198.51.100.7"},
		{"IPv6", 1, "10.1.2.3:4000", []string{"2001:db8::1"}, "2001:db8::1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got string
			h := ClientIP(nil, c.hops)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = r.RemoteAddr }))
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = c.remote
			for _, v := range c.xff {
				req.Header.Add("X-Forwarded-For", v)
			}
			h.ServeHTTP(httptest.NewRecorder(), req)
			if got != c.want {
				t.Errorf("RemoteAddr = %q, esperaba %q", got, c.want)
			}
		})
	}
}
