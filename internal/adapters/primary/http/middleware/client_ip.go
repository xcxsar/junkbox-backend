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
// Hay dos modos, excluyentes (config.Load lo garantiza):
//
//   - trusted: X-Forwarded-For solo se lee si la conexión viene de un proxy
//     de confianza. Se recorre de derecha a izquierda, saltando los proxies
//     de confianza: la primera IP que no lo es es la del cliente, porque lo
//     que queda a su izquierda lo pudo escribir el propio cliente.
//   - hops > 0 (DEPLOY-02): hay exactamente hops proxies delante y cada uno
//     añade a X-Forwarded-For la IP que vio, así que la del cliente es la
//     entrada hops contando desde la derecha. No se mira la IP de la
//     conexión: sirve para proxies cuyas IP no se conocen, como el router de
//     Heroku. Si faltan entradas o esa está malformada, se usa la IP de la
//     conexión.
//
// Sin ninguno de los dos se usa siempre la IP de la conexión.
func ClientIP(trusted []netip.Prefix, hops int) func(http.Handler) http.Handler {
	var warnNoProxies, warnShortXFF sync.Once
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if len(trusted) == 0 && hops == 0 && r.Header.Get("X-Forwarded-For") != "" {
				warnNoProxies.Do(func() {
					log.Printf("aviso: llegan peticiones con X-Forwarded-For, pero TRUSTED_PROXIES y TRUSTED_PROXY_HOPS están vacías: se usa la IP de la conexión (%s). Si hay un proxy delante, configura una de las dos o el límite de intentos de login por IP será el mismo para todos los usuarios", r.RemoteAddr)
				})
			}
			var ip netip.Addr
			var ok bool
			if hops > 0 {
				var fromXFF bool
				ip, ok, fromXFF = clientIPByHops(r, hops)
				if ok && !fromXFF {
					warnShortXFF.Do(func() {
						log.Printf("aviso: TRUSTED_PROXY_HOPS=%d, pero llegó una petición cuyo X-Forwarded-For no tiene una IP válida en esa posición: se usa la IP de la conexión (%s). Revisa cuántos proxies hay delante", hops, r.RemoteAddr)
					})
				}
			} else {
				ip, ok = clientIP(r, trusted)
			}
			if ok {
				r.RemoteAddr = ip.String()
			}
			next.ServeHTTP(w, r)
		})
	}
}

// clientIPByHops toma la entrada hops de X-Forwarded-For contando desde la
// derecha. ok es false si RemoteAddr no es una IP; fromXFF es false si se
// usó RemoteAddr porque faltaban entradas o la entrada estaba malformada.
func clientIPByHops(r *http.Request, hops int) (ip netip.Addr, ok, fromXFF bool) {
	remote, ok := parseIP(r.RemoteAddr)
	if !ok {
		return netip.Addr{}, false, false
	}
	var entries []string
	for _, v := range r.Header.Values("X-Forwarded-For") {
		entries = append(entries, strings.Split(v, ",")...)
	}
	if len(entries) < hops {
		return remote, true, false
	}
	hop, ok := parseIP(strings.TrimSpace(entries[len(entries)-hops]))
	if !ok {
		return remote, true, false
	}
	return hop, true, true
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
