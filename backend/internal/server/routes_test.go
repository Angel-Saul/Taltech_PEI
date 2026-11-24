package server_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"sei-api/internal/audit"
	"sei-api/internal/auditapi"
	"sei-api/internal/auth"
	"sei-api/internal/catalogos"
	"sei-api/internal/config"
	"sei-api/internal/enlaces"
	"sei-api/internal/evaluaciones"
	"sei-api/internal/eventos"
	"sei-api/internal/health"
	"sei-api/internal/httpx"
	"sei-api/internal/proyectos"
	"sei-api/internal/recuperacion"
	"sei-api/internal/resultados"
	"sei-api/internal/rubricas"
	"sei-api/internal/server"
	"sei-api/internal/usuarios"
)

// TestAllModulesRegister arma el enrutador con todos los módulos. http.ServeMux entra en
// pánico al registrar dos rutas en conflicto: esta prueba lo detecta antes de arrancar.
func TestAllModulesRegister(t *testing.T) {
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	tm := auth.NewTokenManager("0123456789abcdef0123456789abcdef-secreto", "sei-api", "pei", time.Hour)
	guard := auth.NewGuard(tm, quiet)
	defer func() {
		if p := recover(); p != nil {
			t.Fatalf("conflicto de rutas: %v", p)
		}
	}()
	h := server.NewRouter(server.Deps{
		Config: config.Config{}, Log: quiet, Health: health.New("t", "test", time.Second, false),
		Modules: []server.Module{
			auth.NewHandler(nil, guard, httpx.NewRateLimiter(10), quiet),
			auditapi.NewHandler(audit.NewQueryService(nil, nil, nil, quiet), guard, quiet),
			catalogos.NewHandler(catalogos.Service{}, guard, quiet),
			usuarios.NewHandler(usuarios.Service{}, guard, quiet),
			eventos.NewHandler(eventos.Service{}, guard, quiet),
			proyectos.NewHandler(proyectos.Service{}, guard, quiet),
			rubricas.NewHandler(rubricas.Service{}, guard, quiet),
			evaluaciones.NewHandler(evaluaciones.Service{}, guard, quiet),
			enlaces.NewHandler(enlaces.Service{Tokens: tm}, guard, httpx.NewRateLimiter(10), quiet),
			resultados.NewHandler(resultados.Service{}, guard, quiet),
			recuperacion.NewHandler(recuperacion.Service{}, httpx.NewRateLimiter(10), quiet),
		},
	})

	// Cada ruta protegida responde 401 sin sesión (y no 404/405): está registrada.
	for _, path := range []string{
		"/api/v1/auth/me", "/api/v1/auditoria", "/api/v1/proyectos/1/historial",
		"/api/v1/carreras", "/api/v1/grupos", "/api/v1/usuarios", "/api/v1/roles",
		"/api/v1/estudiantes", "/api/v1/evaluadores",
		"/api/v1/proyectos", "/api/v1/proyectos/1", "/api/v1/proyectos/1/evidencias", "/api/v1/evidencias/1/archivo",
		"/api/v1/eventos/1/rubricas", "/api/v1/rubricas/1", "/api/v1/eventos/1/asignaciones",
		"/api/v1/mis-evaluaciones", "/api/v1/proyectos/1/evaluaciones", "/api/v1/evaluaciones/1",
		"/api/v1/eventos/1/enlaces", "/api/v1/eventos/1/ranking", "/api/v1/eventos/1/estadisticas",
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("GET %s: %d, se esperaba 401", path, rec.Code)
		}
	}
}
