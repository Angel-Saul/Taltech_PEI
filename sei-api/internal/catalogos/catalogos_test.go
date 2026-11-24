package catalogos

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"sei-api/internal/apperr"
	"sei-api/internal/auth"
	"sei-api/internal/httpx"
)

func ptr[T any](v T) *T { return &v }

func TestValidateCarrera(t *testing.T) {
	in, err := validateCarrera(CarreraInput{Nombre: ptr("  Ingeniería en TI "), Siglas: ptr(" iti ")}, true)
	if err != nil || *in.Nombre != "Ingeniería en TI" || *in.Siglas != "ITI" {
		t.Fatalf("válida: %+v %v", in, err)
	}
	cases := []struct {
		in       CarreraInput
		creating bool
		field    string
	}{
		{CarreraInput{Siglas: ptr("ITI")}, true, "nombre"},
		{CarreraInput{Nombre: ptr("Ingeniería")}, true, "siglas"},
		{CarreraInput{Nombre: ptr("TI"), Siglas: ptr("ITI")}, true, "nombre"},
		{CarreraInput{Nombre: ptr("Ingeniería"), Siglas: ptr("I T I")}, true, "siglas"},
		{CarreraInput{}, false, "_"},
	}
	for _, c := range cases {
		_, err := validateCarrera(c.in, c.creating)
		ae := apperr.From(err)
		if ae == nil || ae.Details.(map[string]string)[c.field] == "" {
			t.Errorf("%+v: se esperaba error en %s, se obtuvo %v", c.in, c.field, err)
		}
	}
}

func TestValidateGrupo(t *testing.T) {
	in, err := validateGrupo(GrupoInput{Nombre: ptr(" iti-7a "), Cuatrimestre: ptr(7), Periodo: ptr("2026-3"), CarreraID: ptr(int64(1))}, true)
	if err != nil || *in.Nombre != "ITI-7A" {
		t.Fatalf("válido: %+v %v", in, err)
	}
	_, err = validateGrupo(GrupoInput{Nombre: ptr("A"), Cuatrimestre: ptr(15), Periodo: ptr("2026-4"), CarreraID: ptr(int64(0))}, true)
	d := apperr.From(err).Details.(map[string]string)
	for _, f := range []string{"cuatrimestre", "periodo", "carrera_id"} {
		if d[f] == "" {
			t.Errorf("falta error en %s: %v", f, d)
		}
	}
	_, err = validateGrupo(GrupoInput{}, true)
	if d := apperr.From(err).Details.(map[string]string); len(d) != 4 {
		t.Errorf("al crear se exigen 4 campos: %v", d)
	}
	if _, err := validateGrupo(GrupoInput{Activo: ptr(false)}, false); err != nil {
		t.Errorf("solo desactivar es una edición válida: %v", err)
	}
}

func TestSetsBuildsOnlySentFields(t *testing.T) {
	s, args := sets{}, []any{}
	s.add(&args, "nombre", ptr("X"))
	s.add(&args, "siglas", (*string)(nil))
	s.add(&args, "activa", ptr(false))
	if s.sql() != "nombre = ?, activa = ?" || len(args) != 2 || args[1] != false {
		t.Errorf("sql=%q args=%v", s.sql(), args)
	}
}

func TestPermissions(t *testing.T) {
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	tm := auth.NewTokenManager("0123456789abcdef0123456789abcdef-secreto", "sei-api", "pei", time.Hour)
	mux := http.NewServeMux()
	NewHandler(Service{}, auth.NewGuard(tm, quiet), quiet).Register(mux)
	h := httpx.Chain(mux, httpx.RequestID(), httpx.JSONFallback(quiet))

	docente, _, _ := tm.Issue(3, "d@pei.demo", auth.RolDocente, auth.Grants(auth.PermEvaluacionesCapturar), false)
	admin, _, _ := tm.Issue(1, "a@pei.demo", auth.RolAdministrador, auth.Grants(2047), false)

	cases := []struct {
		name, method, path, token, body string
		want                            int
	}{
		{"leer carreras sin sesión", "GET", "/api/v1/carreras", "", "", 401},
		{"crear carrera sin permiso", "POST", "/api/v1/carreras", docente, `{"nombre":"Ingeniería","siglas":"ING"}`, 403},
		{"crear carrera inválida (pasa permisos, falla validación)", "POST", "/api/v1/carreras", admin, `{"nombre":"X"}`, 422},
		{"editar grupo sin permiso", "PATCH", "/api/v1/grupos/1", docente, `{"activo":false}`, 403},
		{"filtro de grupos inválido", "GET", "/api/v1/grupos?periodo=2026", docente, "", 422},
		{"ODS inexistente (público)", "GET", "/api/v1/ods/18/proyectos", "", "", 404},
		{"ODS no numérico", "GET", "/api/v1/ods/abc/proyectos", "", "", 404},
	}
	for _, c := range cases {
		req := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
		if c.token != "" {
			req.Header.Set("Authorization", "Bearer "+c.token)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s: %d, se esperaba %d (%s)", c.name, rec.Code, c.want, rec.Body.String())
		}
	}
}
