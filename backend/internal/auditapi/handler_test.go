package auditapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"sei-api/internal/apperr"
	"sei-api/internal/audit"
	"sei-api/internal/auth"
	"sei-api/internal/httpx"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

const secret = "0123456789abcdef0123456789abcdef-secreto"

// reader de prueba que recuerda la última consulta recibida.
type spyReader struct{ last audit.Query }

func (s *spyReader) Find(_ context.Context, q audit.Query) ([]audit.Doc, int64, error) {
	s.last = q
	return []audit.Doc{{EventID: "e1", Categoria: "autenticacion", Accion: "login"}}, 1, nil
}

type noPending struct{ audit.Outbox }

func (noPending) Pending(context.Context) (int64, error) { return 0, nil }

func setup(t *testing.T) (http.Handler, *spyReader, *auth.TokenManager) {
	t.Helper()
	tm := auth.NewTokenManager(secret, "sei-api", "pei", time.Hour)
	spy := &spyReader{}
	h := NewHandler(audit.NewQueryService(spy, spy, noPending{}, quiet), auth.NewGuard(tm, quiet), quiet)
	mux := http.NewServeMux()
	h.Register(mux)
	return httpx.Chain(mux, httpx.RequestID(), httpx.JSONFallback(quiet)), spy, tm
}

func get(t *testing.T, h http.Handler, path, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestPermissions(t *testing.T) {
	h, _, tm := setup(t)
	coord, _, _ := tm.Issue(2, "organizador@pei.demo", auth.RolCoordinador, auth.Grants(auth.PermReportesVer|auth.PermEventosGestionar), false)
	docente, _, _ := tm.Issue(3, "evaluador1@pei.demo", auth.RolDocente, auth.Grants(auth.PermEvaluacionesCapturar), false)

	cases := []struct {
		name, path, token string
		want              int
	}{
		{"sin sesión", "/api/v1/auditoria", "", http.StatusUnauthorized},
		{"docente sin reportes.ver", "/api/v1/auditoria", docente, http.StatusForbidden},
		{"coordinador con reportes.ver", "/api/v1/auditoria", coord, http.StatusOK},
		{"historial de proyecto", "/api/v1/proyectos/7/historial", coord, http.StatusOK},
		{"historial con id inválido", "/api/v1/proyectos/abc/historial", coord, http.StatusUnprocessableEntity},
	}
	for _, c := range cases {
		if rec := get(t, h, c.path, c.token); rec.Code != c.want {
			t.Errorf("%s: %d, se esperaba %d (%s)", c.name, rec.Code, c.want, rec.Body.String())
		}
	}
}

func TestResponseAndFilters(t *testing.T) {
	h, spy, tm := setup(t)
	tok, _, _ := tm.Issue(1, "admin@pei.demo", auth.RolAdministrador, auth.Grants(2047), false)

	rec := get(t, h, "/api/v1/auditoria?categoria=autenticacion&usuario_id=2&evento_id=1&desde=2026-12-01&hasta=2026-12-02&page=2&limit=10", tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	var res audit.Result
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.Fuente != "mongodb" || res.Total != 1 || len(res.Items) != 1 || res.Page != 2 || res.Limit != 10 {
		t.Errorf("respuesta = %+v", res)
	}
	q := spy.last
	if q.Categoria != "autenticacion" || *q.UsuarioID != 2 || *q.EventoID != 1 || q.Offset() != 10 {
		t.Errorf("consulta = %+v", q)
	}
	// "hasta" con solo la fecha incluye todo ese día
	if !q.Hasta.Equal(time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("hasta = %v", q.Hasta)
	}

	get(t, h, "/api/v1/proyectos/7/historial", tok)
	if spy.last.ProyectoID == nil || *spy.last.ProyectoID != 7 {
		t.Errorf("historial debe filtrar por proyecto 7: %+v", spy.last)
	}
}

func TestParseQueryValidation(t *testing.T) {
	cases := map[string][]string{
		"/x?limit=500":                         {"limit"},
		"/x?page=0":                            {"page"},
		"/x?usuario_id=-3&evento_id=abc":       {"usuario_id", "evento_id"},
		"/x?categoria=hackeo":                  {"categoria"},
		"/x?entidad=usuarios.$where":           {"entidad"},
		"/x?desde=ayer":                        {"desde"},
		"/x?desde=2026-12-05&hasta=2026-12-01": {"hasta"},
		"/x?accion={\"$ne\":null}":             {"accion"},
	}
	for path, want := range cases {
		_, err := ParseQuery(httptest.NewRequest(http.MethodGet, path, nil))
		ae := apperr.From(err)
		if ae == nil || ae.Status != http.StatusUnprocessableEntity {
			t.Errorf("%s: se esperaba 422, se obtuvo %v", path, err)
			continue
		}
		d := ae.Details.(map[string]string)
		for _, f := range want {
			if d[f] == "" {
				t.Errorf("%s: falta el error del campo %s (%v)", path, f, d)
			}
		}
	}

	q, err := ParseQuery(httptest.NewRequest(http.MethodGet, "/x", nil))
	if err != nil || q.Page != 1 || q.Limit != DefaultLimit {
		t.Errorf("valores por defecto: %+v %v", q, err)
	}
}
