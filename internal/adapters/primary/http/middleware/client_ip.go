package middleware

import (
	"log"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
)

// ClientIP deja en r.RemoteAddr la IP del cliente, sin puerto (AUTH-07).
// Sustituye a chi middleware.RealIP, que acepta X-Forwarded-For de
// cualquiera y permitiría esquivar el límite de intentos por IP.
//
// X-Forwarded-For solo se lee si la conexión viene de un proxy de
// confianza (trusted). Se recorre de derecha a izquierda, saltando los
// proxies de confianza: la primera IP que no lo es es la del cliente, porque
// lo que queda a su izquierda lo pudo escribir el propio cliente. Sin
// proxies de confianza se usa siempre la IP de la conexión.
func ClientIP(trusted []netip.Prefix) func(http.Handler) http.Handler {
	var warnOnce sync.Once
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if len(trusted) == 0 && r.Header.Get("X-Forwarded-For") != "" {
				warnOnce.Do(func() {
					log.Printf("aviso: llegan peticiones con X-Forwarded-For, pero TRUSTED_PROXIES está vacía: se usa la IP de la conexión (%s). Si hay un proxy delante, configúralo o el límite de intentos de login por IP será el mismo para todos los usuarios", r.RemoteAddr)
				})
			}
			if ip, ok := clientIP(r, trusted); ok {
				r.RemoteAddr = ip.String()
			}
			next.ServeHTTP(w, r)
		})
	}
}

// clientIP calcula la IP del cliente; ok es false si RemoteAddr no es una IP.
func clientIP(r *http.Request, trusted []netip.Prefix) (netip.Addr, bool) {
	remote, ok := parseIP(r.RemoteAddr)
	if !ok {
		return netip.Addr{}, false
	}
	if !isTrusted(remote, trusted) {
		return remote, true
	}
	client := remote
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		hop, ok := parseIP(strings.TrimSpace(hops[i]))
		if !ok {
			// Entrada vacía o malformada: no se confía en lo que hay detrás.
			break
		}
		client = hop
		if !isTrusted(hop, trusted) {
			break
		}
	}
	return client, true
}

// parseIP acepta "ip", "ip:puerto" y "[ipv6]:puerto".
func parseIP(s string) (netip.Addr, bool) {
	if host, _, err := net.SplitHostPort(s); err == nil {
		s = host
	}
	addr, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Addr{}, false
	}
	return addr.Unmap().WithZone(""), true
}

func isTrusted(addr netip.Addr, trusted []netip.Prefix) bool {
	for _, p := range trusted {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}
