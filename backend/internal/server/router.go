// Package server arma el enrutador HTTP y controla el ciclo de vida del servidor.
package server

import (
	"log/slog"
	"net/http"

	"sei-api/api"
	"sei-api/internal/config"
	"sei-api/internal/health"
	"sei-api/internal/httpx"
)

// Module es un módulo de la API que registra sus propias rutas (auth, usuarios, eventos...).
type Module interface {
	Register(mux *http.ServeMux)
}

// Deps son las dependencias que necesita el enrutador.
type Deps struct {
	Config  config.Config
	Log     *slog.Logger
	Health  *health.Service
	Modules []Module
}

// NewRouter registra las rutas y aplica el middleware común.
// Los módulos de negocio (auth, usuarios, eventos...) se agregarán bajo /api/v1.
func NewRouter(d Deps) http.Handler {
	mux := http.NewServeMux()

	// Sistema
	mux.Handle("GET /health", d.Health.Handler(d.Log))
	mux.Handle("GET /health/live", health.LiveHandler())

	// Documentación de la API
	mux.HandleFunc("GET /openapi.yaml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
		_, _ = w.Write(api.OpenAPI)
	})
	mux.HandleFunc("GET /docs", func(w http.ResponseWriter, r *http.Request) {
		// Swagger UI carga sus scripts desde un CDN (requiere internet en el navegador).
		// Esta página es HTML: reemplaza la CSP de la API por la suya (api.DocsCSP).
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", api.DocsCSP)
		_, _ = w.Write(api.SwaggerHTML)
	})
	mux.HandleFunc("GET /docs/swagger-init.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = w.Write(api.SwaggerInitJS)
	})

	// Módulos de negocio bajo /api/v1
	for _, m := range d.Modules {
		m.Register(mux)
	}

	// Raíz: información mínima del servicio (exacta, no captura otras rutas).
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, http.StatusOK, map[string]string{
			"servicio": "sei-api",
			"version":  d.Health.Version,
			"docs":     "/docs",
			"salud":    "/health",
		})
	})

	return httpx.Chain(mux,
		httpx.RequestID(),
		httpx.AccessLog(d.Log),
		httpx.Recover(d.Log),
		httpx.SecurityHeaders(d.Config.TLS.Secure()),
		httpx.CORS(d.Config.CORSOrigins),
		httpx.JSONFallback(d.Log),
	)
}
