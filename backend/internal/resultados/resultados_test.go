package resultados

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"sei-api/internal/apperr"
	"sei-api/internal/auth"
	"sei-api/internal/httpx"
	"sei-api/internal/validate"
)

func TestPosiciones(t *testing.T) {
	cases := []struct {
		in   []float64
		want []int
	}{
		{[]float64{90, 80, 80, 70}, []int{1, 2, 2, 4}},
		{[]float64{100, 100}, []int{1, 1}},
		{[]float64{87.5, 61.25}, []int{1, 2}},
		{nil, []int{}},
	}
	for _, c := range cases {
		if got := Posiciones(c.in); !slices.Equal(got, c.want) {
			t.Errorf("Posiciones(%v) = %v, se esperaba %v", c.in, got, c.want)
		}
	}
}

func ip(n int) *int         { return &n }
func sp(s string) *string   { return &s }
func fp(v float64) *float64 { return &v }

func TestValidateResultados(t *testing.T) {
	v := validate.New()
	out := ValidateResultados(v, []ResultadoInput{
		{ProyectoID: 1, Lugar: ip(1)},
		{ProyectoID: 2, Lugar: ip(2), Mencion: sp("  Mejor impacto social  ")},
		{ProyectoID: 3, Mencion: sp("Innovación")},
	})
	if len(v) != 0 {
		t.Fatalf("válidos rechazados: %v", v)
	}
	if *out[1].Mencion != "Mejor impacto social" {
		t.Errorf("no se recortó la mención: %q", *out[1].Mencion)
	}

	v = validate.New()
	ValidateResultados(v, []ResultadoInput{
		{ProyectoID: 1, Lugar: ip(1)},
		{ProyectoID: 1, Mencion: sp("Otra")}, // proyecto repetido
		{ProyectoID: 2, Lugar: ip(1)},        // lugar repetido
		{ProyectoID: 3},                      // sin lugar ni mención
		{ProyectoID: 4, Lugar: ip(0)},        // lugar fuera de rango
		{ProyectoID: 5, Mencion: sp("  ")},   // mención vacía = sin mención
	})
	for _, f := range []string{"resultados[1].proyecto_id", "resultados[2].lugar", "resultados[3]", "resultados[4].lugar", "resultados[5]"} {
		if !v.Has(f) {
			t.Errorf("falta el error de %s: %v", f, v)
		}
	}
}

func TestAdvertencias(t *testing.T) {
	ok := []Resultado{
		{Proyecto: "A", Lugar: ip(1), PuntajeFinal: fp(90)},
		{Proyecto: "B", Lugar: ip(2), PuntajeFinal: fp(90)}, // empate desempatado a mano: sin aviso
		{Proyecto: "C", Lugar: ip(3), PuntajeFinal: fp(70)},
		{Proyecto: "D", Mencion: sp("Mención"), PuntajeFinal: fp(99)}, // sin lugar: no cuenta
	}
	if a := Advertencias(ok); len(a) != 0 {
		t.Errorf("advertencias de más: %v", a)
	}
	mal := []Resultado{
		{Proyecto: "A", Lugar: ip(2), PuntajeFinal: fp(90)},
		{Proyecto: "B", Lugar: ip(1), PuntajeFinal: fp(80)},
	}
	if a := Advertencias(mal); len(a) != 1 || !strings.Contains(a[0], "\"B\"") {
		t.Errorf("no se detectó el orden invertido: %v", a)
	}
}

func TestTopN(t *testing.T) {
	rk := []Lugar{
		{Posicion: 1, ProyectoID: 10, Nombre: "A"},
		{Posicion: 2, ProyectoID: 20, Nombre: "B"},
		{Posicion: 3, ProyectoID: 30, Nombre: "C", Empate: true},
		{Posicion: 3, ProyectoID: 40, Nombre: "D", Empate: true},
		{Posicion: 5, ProyectoID: 50, Nombre: "E"},
	}
	got, err := TopN(rk, 2)
	if err != nil || len(got) != 2 || *got[1].Lugar != 2 || got[1].ProyectoID != 20 {
		t.Errorf("TopN(2) = %+v, %v", got, err)
	}
	_, err = TopN(rk, 3)
	ae := apperr.From(err)
	if ae == nil || ae.Code != apperr.CodeBusinessRule || !strings.Contains(ae.Message, "\"C\" y \"D\"") {
		t.Errorf("empate en el lugar 3: %v", err)
	}
	if got, err := TopN(rk[:2], 10); err != nil || len(got) != 2 {
		t.Errorf("menos proyectos que lugares: %+v, %v", got, err)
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
	coord, _, _ := tm.Issue(2, "c@pei.demo", auth.RolCoordinador, auth.Grants(auth.PermResultadosPublicar|auth.PermReportesVer), false)
	soloReportes, _, _ := tm.Issue(9, "r@pei.demo", auth.RolDocente, auth.Grants(auth.PermReportesVer), false)

	cases := []struct {
		name, method, path, token, body string
		want                            int
	}{
		{"ranking sin sesión", "GET", "/api/v1/eventos/1/ranking", "", "", 401},
		{"ranking como docente", "GET", "/api/v1/eventos/1/ranking", docente, "", 403},
		{"estadísticas como docente", "GET", "/api/v1/eventos/1/estadisticas", docente, "", 403},
		{"guardar como docente", "PUT", "/api/v1/eventos/1/resultados", docente, `{"resultados":[]}`, 403},
		{"guardar solo con reportes.ver", "PUT", "/api/v1/eventos/1/resultados", soloReportes, `{"resultados":[]}`, 403},
		{"generar como docente", "POST", "/api/v1/eventos/1/resultados/desde-ranking", docente, "", 403},
		{"publicar como docente", "POST", "/api/v1/eventos/1/resultados/publicar", docente, "", 403},
		{"despublicar como docente", "POST", "/api/v1/eventos/1/resultados/despublicar", docente, "", 403},
		{"guardar inválido", "PUT", "/api/v1/eventos/1/resultados", coord, `{"resultados":[{"proyecto_id":1}]}`, 422},
		{"generar con 0 lugares", "POST", "/api/v1/eventos/1/resultados/desde-ranking", coord, `{"lugares":0}`, 422},
		{"generar con 11 lugares", "POST", "/api/v1/eventos/1/resultados/desde-ranking", coord, `{"lugares":11}`, 422},
		{"token inválido en ruta pública", "GET", "/api/v1/eventos/1/resultados", "x.y.z", "", 401},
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
