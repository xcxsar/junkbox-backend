package middleware

import (
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// ipIdleTTL es cuánto se recuerda a una IP sin peticiones.
const ipIdleTTL = 10 * time.Minute

// IPRateLimit limita las peticiones de cada IP del cliente a perMinute por
// minuto (con ráfagas de hasta perMinute). Va después de ClientIP, que deja
// la IP en r.RemoteAddr. Responde 429 con Retry-After. Los contadores
// viven en memoria: el backend corre en una sola instancia. perMinute <= 0
// no limita.
func IPRateLimit(perMinute int) func(http.Handler) http.Handler {
	if perMinute <= 0 {
		return func(next http.Handler) http.Handler { return next }
	}
	l := &ipLimiter{
		limit:   rate.Every(time.Minute / time.Duration(perMinute)),
		burst:   perMinute,
		clients: map[string]*ipClient{},
		now:     time.Now,
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if wait := l.allow(r.RemoteAddr); wait > 0 {
				w.Header().Set("Retry-After", strconv.Itoa(max(int(math.Ceil(wait.Seconds())), 1)))
				writeJSONError(w, http.StatusTooManyRequests, "demasiadas solicitudes; vuelve a intentarlo en unos segundos")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

type ipClient struct {
	limiter *rate.Limiter
	seen    time.Time
}

type ipLimiter struct {
	mu        sync.Mutex
	limit     rate.Limit
	burst     int
	clients   map[string]*ipClient
	lastSweep time.Time
	now       func() time.Time
}

// allow consume un turno de ip; devuelve 0 si pasa o cuánto falta para el
// siguiente turno.
func (l *ipLimiter) allow(ip string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Sub(l.lastSweep) > ipIdleTTL {
		for k, c := range l.clients {
			if now.Sub(c.seen) > ipIdleTTL {
				delete(l.clients, k)
			}
		}
		l.lastSweep = now
	}
	c, ok := l.clients[ip]
	if !ok {
		c = &ipClient{limiter: rate.NewLimiter(l.limit, l.burst)}
		l.clients[ip] = c
	}
	c.seen = now
	res := c.limiter.ReserveN(now, 1)
	if delay := res.DelayFrom(now); delay > 0 {
		res.CancelAt(now)
		return delay
	}
	return 0
}
