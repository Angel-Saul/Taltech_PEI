package rubricas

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
	"sei-api/internal/validate"
)

func niveles() []NivelInput {
	return []NivelInput{
		{Nivel: "Excelente", Descripcion: "Sobresaliente.", Porcentaje: 100},
		{Nivel: "Suficiente", Descripcion: "Básico.", Porcentaje: 50},
	}
}

func TestValidateCriterios(t *testing.T) {
	ok := []CriterioInput{
		{Nombre: " Innovación ", Ponderacion: 30, Niveles: niveles()},
		{Nombre: "Impacto", Ponderacion: 70, Niveles: niveles()},
	}
	v := validate.New()
	out := ValidateCriterios(v, ok)
	if len(v) != 0 {
		t.Fatalf("criterios válidos rechazados: %v", v)
	}
	if out[0].Nombre != "Innovación" {
		t.Errorf("no se recortaron espacios: %q", out[0].Nombre)
	}
	if SumaCentesimas(out) != TotalCentesimas {
		t.Errorf("suma = %d", SumaCentesimas(out))
	}

	cases := []struct {
		name  string
		in    []CriterioInput
		field string
	}{
		{"ponderación cero", []CriterioInput{{Nombre: "A1", Ponderacion: 0, Niveles: niveles()}}, "criterios[0].ponderacion"},
		{"ponderación mayor a 100", []CriterioInput{{Nombre: "A1", Ponderacion: 100.5, Niveles: niveles()}}, "criterios[0].ponderacion"},
		{"tres decimales", []CriterioInput{{Nombre: "A1", Ponderacion: 33.333, Niveles: niveles()}}, "criterios[0].ponderacion"},
		{"sin nombre", []CriterioInput{{Nombre: " ", Ponderacion: 10, Niveles: niveles()}}, "criterios[0].nombre"},
		{"nombre repetido", []CriterioInput{{Nombre: "Uno", Ponderacion: 50, Niveles: niveles()}, {Nombre: "uno", Ponderacion: 50, Niveles: niveles()}}, "criterios[1].nombre"},
		{"un solo nivel", []CriterioInput{{Nombre: "A1", Ponderacion: 10, Niveles: niveles()[:1]}}, "criterios[0].niveles"},
		{"porcentaje fuera de rango", []CriterioInput{{Nombre: "A1", Ponderacion: 10, Niveles: []NivelInput{
			{Nivel: "Alto", Descripcion: "x", Porcentaje: 120}, {Nivel: "Bajo", Descripcion: "x", Porcentaje: 0}}}}, "criterios[0].niveles[0].porcentaje"},
		{"nivel repetido", []CriterioInput{{Nombre: "A1", Ponderacion: 10, Niveles: []NivelInput{
			{Nivel: "Alto", Descripcion: "x", Porcentaje: 100}, {Nivel: "alto", Descripcion: "x", Porcentaje: 50}}}}, "criterios[0].niveles[1].nivel"},
		{"nivel sin descripción", []CriterioInput{{Nombre: "A1", Ponderacion: 10, Niveles: []NivelInput{
			{Nivel: "Alto", Descripcion: "", Porcentaje: 100}, {Nivel: "Bajo", Descripcion: "x", Porcentaje: 0}}}}, "criterios[0].niveles[0].descripcion"},
	}
	for _, c := range cases {
		v := validate.New()
		ValidateCriterios(v, c.in)
		if !v.Has(c.field) {
			t.Errorf("%s: se esperaba error en %s, hubo %v", c.name, c.field, v)
		}
	}

	v = validate.New()
	ValidateCriterios(v, make([]CriterioInput, MaxCriterios+1))
	if !v.Has("criterios") {
		t.Errorf("más de %d criterios aceptados", MaxCriterios)
	}
}

// La suma en centésimas evita errores de punto flotante (0.1 + 0.2 ≠ 0.3).
func TestSumaSinErroresDeRedondeo(t *testing.T) {
	cs := []CriterioInput{{Ponderacion: 33.33}, {Ponderacion: 33.33}, {Ponderacion: 33.34}}
	if got := SumaCentesimas(cs); got != TotalCentesimas {
		t.Errorf("33.33 + 33.33 + 33.34 = %d centésimas", got)
	}
}

// Debe coincidir con ROUND(c.ponderacion * n.porcentaje_nivel / 100, 2) de trg_detalles_bi.
// Los casos salen de los datos de demostración (evaluacion_detalles).
func TestPuntajeNivel(t *testing.T) {
	cases := []struct{ pond, porc, want float64 }{
		{30, 100, 30}, {25, 75, 18.75}, {30, 75, 22.5}, {20, 75, 15}, {25, 50, 12.5},
		{33.33, 50, 16.67}, // 16.665 → 16.67 (mitad hacia arriba, como MySQL con DECIMAL)
		{10, 0, 0},
	}
	for _, c := range cases {
		if got := PuntajeNivel(c.pond, c.porc); got != c.want {
			t.Errorf("PuntajeNivel(%v, %v) = %v, se esperaba %v", c.pond, c.porc, got, c.want)
		}
	}
}

func TestPendientes(t *testing.T) {
	r := &Rubrica{Estado: EstBorrador}
	r.finish()
	if r.ListaParaPublicar || len(r.Pendientes) != 2 {
		t.Errorf("rúbrica vacía: lista=%v pendientes=%v", r.ListaParaPublicar, r.Pendientes)
	}
	r.Criterios = []Criterio{
		{Nombre: "A", Ponderacion: 60, Niveles: make([]Nivel, 2)},
		{Nombre: "B", Ponderacion: 40, Niveles: make([]Nivel, 3)},
	}
	r.finish()
	if !r.ListaParaPublicar || r.SumaPonderacion != 100 {
		t.Errorf("rúbrica completa: lista=%v suma=%v pendientes=%v", r.ListaParaPublicar, r.SumaPonderacion, r.Pendientes)
	}
	r.Criterios[1].Ponderacion = 39.5
	r.finish()
	if r.ListaParaPublicar || !strings.Contains(strings.Join(r.Pendientes, " "), "99.5") {
		t.Errorf("suma 99.5: lista=%v pendientes=%v", r.ListaParaPublicar, r.Pendientes)
	}
	// Una rúbrica publicada no informa pendientes.
	r.Estado = EstPublicada
	r.finish()
	if r.Pendientes != nil || r.ListaParaPublicar {
		t.Errorf("publicada con pendientes: %v", r.Pendientes)
	}
}

// Las pruebas no tocan la base: cada caso se resuelve antes (sesión, permiso o validación).
func TestPermissions(t *testing.T) {
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	tm := auth.NewTokenManager("0123456789abcdef0123456789abcdef-secreto", "sei-api", "pei", time.Hour)
	mux := http.NewServeMux()
	NewHandler(Service{}, auth.NewGuard(tm, quiet), quiet).Register(mux)
	h := httpx.Chain(mux, httpx.RequestID(), httpx.JSONFallback(quiet))

	docente, _, _ := tm.Issue(3, "d@pei.demo", auth.RolDocente, auth.Grants(auth.PermEvaluacionesCapturar), false)
	estudiante, _, _ := tm.Issue(5, "e@pei.demo", auth.RolEstudiante, 0, false)
	coord, _, _ := tm.Issue(2, "c@pei.demo", auth.RolCoordinador, auth.Grants(auth.PermRubricasGestionar), false)

	cases := []struct {
		name, method, path, token, body string
		want                            int
	}{
		{"listar sin sesión", "GET", "/api/v1/eventos/1/rubricas", "", "", 401},
		{"listar como estudiante", "GET", "/api/v1/eventos/1/rubricas", estudiante, "", 403},
		{"detalle como estudiante", "GET", "/api/v1/rubricas/1", estudiante, "", 403},
		{"crear como docente", "POST", "/api/v1/eventos/1/rubricas", docente, `{}`, 403},
		{"editar como docente", "PATCH", "/api/v1/rubricas/1", docente, `{"nombre":"X"}`, 403},
		{"criterios como docente", "PUT", "/api/v1/rubricas/1/criterios", docente, `{"criterios":[]}`, 403},
		{"publicar como docente", "POST", "/api/v1/rubricas/1/publicar", docente, "", 403},
		{"despublicar como docente", "POST", "/api/v1/rubricas/1/despublicar", docente, "", 403},
		{"eliminar como docente", "DELETE", "/api/v1/rubricas/1", docente, "", 403},
		{"crear inválida (pasa permisos)", "POST", "/api/v1/eventos/1/rubricas", coord,
			`{"fase":"otra","nombre":"X","criterios":[{"nombre":"A","ponderacion":0,"niveles":[]}]}`, 422},
		{"campo desconocido", "POST", "/api/v1/eventos/1/rubricas", coord, `{"nombre":"Rubrica","estado":"bloqueada"}`, 400},
		{"editar sin campos", "PATCH", "/api/v1/rubricas/1", coord, `{}`, 422},
		{"criterios inválidos", "PUT", "/api/v1/rubricas/1/criterios", coord, `{"criterios":[{"nombre":"A","ponderacion":50,"niveles":[{"nivel":"x","descripcion":"y","porcentaje":100}]}]}`, 422},
		{"id no numérico", "GET", "/api/v1/rubricas/abc", coord, "", 404},
	}
	for _, c := range cases {
		req := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
		if c.token != "" {
			req.Header.Set("Authorization", "Bearer "+c.token)
		}
		if c.body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s: %d, se esperaba %d (%s)", c.name, rec.Code, c.want, rec.Body.String())
		}
	}
}
