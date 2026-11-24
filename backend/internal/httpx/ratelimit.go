package httpx

import (
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"

	"sei-api/internal/apperr"
)

// RateLimiter limita las peticiones por clave (la IP) en ventanas fijas de un minuto.
// Es en memoria y por proceso: suficiente para un prototipo con un solo servidor.
type RateLimiter struct {
	limit  int
	window time.Duration
	now    func() time.Time

	mu      sync.Mutex
	buckets map[string]*bucket
	sweep   time.Time
}

type bucket struct {
	start time.Time
	count int
}

// NewRateLimiter crea un limitador de `limit` peticiones por minuto.
func NewRateLimiter(limit int) *RateLimiter {
	return &RateLimiter{limit: limit, window: time.Minute, now: time.Now, buckets: map[string]*bucket{}}
}

// Allow registra una petición y devuelve si está permitida y cuántos segundos faltan para reintentar.
func (l *RateLimiter) Allow(key string) (bool, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()

	// Limpieza periódica para que el mapa no crezca sin límite.
	if now.Sub(l.sweep) > l.window {
		for k, b := range l.buckets {
			if now.Sub(b.start) >= l.window {
				delete(l.buckets, k)
			}
		}
		l.sweep = now
	}

	b, ok := l.buckets[key]
	if !ok || now.Sub(b.start) >= l.window {
		l.buckets[key] = &bucket{start: now, count: 1}
		return true, 0
	}
	if b.count >= l.limit {
		retry := int(l.window.Seconds() - now.Sub(b.start).Seconds())
		if retry < 1 {
			retry = 1
		}
		return false, retry
	}
	b.count++
	return true, 0
}

// Middleware aplica el límite por IP y responde 429 con Retry-After.
func (l *RateLimiter) Middleware(log *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ok, retry := l.Allow(clientIP(r))
			if !ok {
				w.Header().Set("Retry-After", strconv.Itoa(retry))
				Error(w, r, log, apperr.TooManyRequests("Demasiadas solicitudes. Espera un momento e intenta de nuevo."))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
