package proyectos

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"sei-api/internal/auth"
	"sei-api/internal/httpx"
)

// Las pruebas no tocan la base: cada caso debe resolverse antes (sesión, permiso o validación).
func TestPermissions(t *testing.T) {
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	tm := auth.NewTokenManager("0123456789abcdef0123456789abcdef-secreto", "sei-api", "pei", time.Hour)
	mux := httptestMux(t, tm, quiet)

	docente, _, _ := tm.Issue(3, "d@pei.demo", auth.RolDocente, auth.Grants(auth.PermEvaluacionesCapturar), false)
	estudiante, _, _ := tm.Issue(5, "e@pei.demo", auth.RolEstudiante, 0, false)
	coord, _, _ := tm.Issue(2, "c@pei.demo", auth.RolCoordinador, auth.Grants(auth.PermProyectosRegistrar|auth.PermProyectosVerTodos|auth.PermProyectosCambiarEstatus), false)

	cases := []struct {
		name, method, path, token, ctype, body string
		want                                   int
	}{
		{"listar sin sesión", "GET", "/api/v1/proyectos", "", "", "", 401},
		{"detalle sin sesión", "GET", "/api/v1/proyectos/1", "", "", "", 401},
		{"descargar sin sesión", "GET", "/api/v1/evidencias/1/archivo", "", "", "", 401},
		{"registrar sin permiso (estudiante)", "POST", "/api/v1/eventos/1/proyectos", estudiante, "application/json", `{}`, 403},
		{"registrar sin permiso (docente)", "POST", "/api/v1/eventos/1/proyectos", docente, "application/json", `{}`, 403},
		{"editar sin permiso", "PATCH", "/api/v1/proyectos/1", docente, "application/json", `{"nombre":"X"}`, 403},
		{"integrantes sin permiso", "PUT", "/api/v1/proyectos/1/integrantes", estudiante, "application/json", `{}`, 403},
		{"subir evidencia sin permiso", "POST", "/api/v1/proyectos/1/evidencias", estudiante, "multipart/form-data; boundary=x", "", 403},
		{"borrar evidencia sin permiso", "DELETE", "/api/v1/evidencias/1", docente, "", "", 403},
		{"estatus sin permiso", "PATCH", "/api/v1/proyectos/1/estatus", docente, "application/json", `{"estatus":"descartado"}`, 403},
		{"preselección sin permiso", "POST", "/api/v1/eventos/1/preseleccion", estudiante, "", "", 403},
		{"registrar inválido (pasa permisos)", "POST", "/api/v1/eventos/1/proyectos", coord, "application/json",
			`{"nombre":"X","descripcion":"corta","grupo_id":0,"integrantes":[{"estudiante_id":5}],"ods":[18]}`, 422},
		{"descartar sin motivo", "PATCH", "/api/v1/proyectos/1/estatus", coord, "application/json", `{"estatus":"descartado"}`, 422},
		{"estatus evaluado a mano", "PATCH", "/api/v1/proyectos/1/estatus", coord, "application/json", `{"estatus":"evaluado"}`, 422},
		{"ODS fuera de rango", "PUT", "/api/v1/proyectos/1/ods", coord, "application/json", `{"ods":[0]}`, 422},
		{"equipo sin líder", "PUT", "/api/v1/proyectos/1/integrantes", coord, "application/json", `{"integrantes":[{"estudiante_id":5}]}`, 422},
		{"subida sin multipart", "POST", "/api/v1/proyectos/1/evidencias", coord, "application/json", `{}`, 400},
		{"filtro inválido", "GET", "/api/v1/proyectos?estatus=x&orden=y", docente, "", "", 422},
		{"simular inválido", "POST", "/api/v1/eventos/1/preseleccion?simular=quiza", coord, "", "", 422},
		{"id no numérico", "GET", "/api/v1/proyectos/abc", docente, "", "", 404},
	}
	for _, c := range cases {
		req := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
		if c.token != "" {
			req.Header.Set("Authorization", "Bearer "+c.token)
		}
		if c.ctype != "" {
			req.Header.Set("Content-Type", c.ctype)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s: %d, se esperaba %d (%s)", c.name, rec.Code, c.want, rec.Body.String())
		}
	}
}

func httptestMux(t *testing.T, tm *auth.TokenManager, log *slog.Logger) http.Handler {
	t.Helper()
	mux := http.NewServeMux()
	NewHandler(Service{Storage: Storage{MaxBytes: 1 << 20}}, auth.NewGuard(tm, log), log).Register(mux)
	return httpx.Chain(mux, httpx.RequestID(), httpx.JSONFallback(log))
}
