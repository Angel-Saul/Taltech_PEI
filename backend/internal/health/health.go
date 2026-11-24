// Package health ejecuta las comprobaciones de estado del backend y sus dependencias.
package health

import (
	"context"
	"log/slog"
	"net/http"
	"sort"
	"sync"
	"time"

	"sei-api/internal/httpx"
)

// Estados posibles.
const (
	StatusOK       = "ok"
	StatusDegraded = "degradado" // una dependencia no crítica falla; la API sigue operando
	StatusDown     = "error"     // una dependencia crítica falla; la API no puede operar
)

// Check es una comprobación individual.
//   - Critical: si falla, el estado global es "error" y /health responde 503.
//   - Run devuelve detalles opcionales (se muestran aunque falle) y un error.
type Check struct {
	Name     string
	Critical bool
	Run      func(ctx context.Context) (map[string]any, error)
}

// CheckResult es el resultado de una comprobación.
type CheckResult struct {
	Status    string         `json:"estado"`
	Critical  bool           `json:"critica"`
	LatencyMS int64          `json:"latencia_ms"`
	Details   map[string]any `json:"detalles,omitempty"`
	Error     string         `json:"error,omitempty"`
}

// Report es la respuesta de GET /health.
type Report struct {
	Status     string                 `json:"estado"`
	Service    string                 `json:"servicio"`
	Version    string                 `json:"version"`
	Env        string                 `json:"entorno"`
	StartedAt  time.Time              `json:"iniciado_en"`
	UptimeSecs int64                  `json:"activo_segundos"`
	CheckedAt  time.Time              `json:"comprobado_en"`
	Checks     map[string]CheckResult `json:"dependencias"`
}

// Service agrupa las comprobaciones.
type Service struct {
	Version    string
	Env        string
	Timeout    time.Duration // tiempo máximo por comprobación
	HideErrors bool          // en producción no se muestran mensajes técnicos
	checks     []Check
	started    time.Time
	now        func() time.Time
}

// New crea el servicio de salud.
func New(version, env string, timeout time.Duration, hideErrors bool, checks ...Check) *Service {
	return &Service{
		Version: version, Env: env, Timeout: timeout, HideErrors: hideErrors,
		checks: checks, started: time.Now().UTC(), now: func() time.Time { return time.Now().UTC() },
	}
}

// Run ejecuta todas las comprobaciones en paralelo, cada una con su propio timeout.
func (s *Service) Run(ctx context.Context) Report {
	results := make(map[string]CheckResult, len(s.checks))
	var mu sync.Mutex
	var wg sync.WaitGroup

	for _, c := range s.checks {
		wg.Add(1)
		go func(c Check) {
			defer wg.Done()
			cctx, cancel := context.WithTimeout(ctx, s.Timeout)
			defer cancel()

			start := time.Now()
			details, err := runSafely(cctx, c)
			res := CheckResult{
				Status:    StatusOK,
				Critical:  c.Critical,
				LatencyMS: time.Since(start).Milliseconds(),
				Details:   details,
			}
			if err != nil {
				res.Status = StatusDown
				res.Error = err.Error()
				if s.HideErrors {
					res.Error = "no disponible"
				}
			}
			mu.Lock()
			results[c.Name] = res
			mu.Unlock()
		}(c)
	}
	wg.Wait()

	now := s.now()
	return Report{
		Status:     overall(results),
		Service:    "sei-api",
		Version:    s.Version,
		Env:        s.Env,
		StartedAt:  s.started,
		UptimeSecs: int64(now.Sub(s.started).Seconds()),
		CheckedAt:  now,
		Checks:     results,
	}
}

// overall calcula el estado global a partir de los resultados.
func overall(results map[string]CheckResult) string {
	status := StatusOK
	names := make([]string, 0, len(results))
	for n := range results {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		r := results[n]
		if r.Status == StatusOK {
			continue
		}
		if r.Critical {
			return StatusDown
		}
		status = StatusDegraded
	}
	return status
}

// runSafely evita que un pánico en una comprobación tumbe el endpoint.
func runSafely(ctx context.Context, c Check) (details map[string]any, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = panicError{p}
		}
	}()
	return c.Run(ctx)
}

type panicError struct{ v any }

func (p panicError) Error() string { return "la comprobación falló inesperadamente" }

// Handler responde GET /health: 200 si el estado es ok o degradado, 503 si es error.
func (s *Service) Handler(log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rep := s.Run(r.Context())
		status := http.StatusOK
		if rep.Status == StatusDown {
			status = http.StatusServiceUnavailable
			log.Warn("health: dependencia crítica caída", "request_id", httpx.RequestIDFrom(r.Context()))
		}
		w.Header().Set("Cache-Control", "no-store")
		httpx.JSON(w, status, rep)
	}
}

// LiveHandler responde GET /health/live: indica solo que el proceso está vivo,
// sin consultar dependencias (útil para supervisores de procesos).
func LiveHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		httpx.JSON(w, http.StatusOK, map[string]string{"estado": StatusOK})
	}
}
