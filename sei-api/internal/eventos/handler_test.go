package eventos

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

// Sin base de datos: cada caso se resuelve en sesión, permisos o validación.
func TestPermissions(t *testing.T) {
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	tm := auth.NewTokenManager("0123456789abcdef0123456789abcdef-secreto", "sei-api", "pei", time.Hour)
	mux := http.NewServeMux()
	NewHandler(Service{Loc: time.UTC}, auth.NewGuard(tm, quiet), quiet).Register(mux)
	h := httpx.Chain(mux, httpx.RequestID(), httpx.JSONFallback(quiet))

	docente, _, _ := tm.Issue(3, "d@pei.demo", auth.RolDocente, auth.Grants(auth.PermEvaluacionesCapturar), false)
	coord, _, _ := tm.Issue(2, "c@pei.demo", auth.RolCoordinador, auth.Grants(auth.PermEventosGestionar), false)

	cases := []struct {
		name, method, path, token, body string
		want                            int
	}{
		{"crear sin sesión", "POST", "/api/v1/eventos", "", `{}`, 401},
		{"crear sin permiso", "POST", "/api/v1/eventos", docente, `{}`, 403},
		{"cambiar estado sin permiso", "PATCH", "/api/v1/eventos/1/estado", docente, `{"estado":"en_curso"}`, 403},
		{"publicar convocatoria sin permiso", "POST", "/api/v1/eventos/1/convocatoria/publicar", docente, "", 403},
		{"borrar sin permiso", "DELETE", "/api/v1/eventos/1", docente, "", 403},
		{"crear inválido (pasa permisos)", "POST", "/api/v1/eventos", coord, `{"nombre":"X"}`, 422},
		{"estado borrador oculto al público", "GET", "/api/v1/eventos?estado=borrador", "", "", 422},
		{"orden inválido", "GET", "/api/v1/eventos?orden=fecha", "", "", 422},
	}
	for _, c := range cases {
		req := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
		if c.token != "" {
			req.Header.Set("Authorization", "Bearer "+c.token)
		}
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s: %d, se esperaba %d (%s)", c.name, rec.Code, c.want, rec.Body.String())
		}
	}
}
