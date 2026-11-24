package evaluaciones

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

func TestPromedio(t *testing.T) {
	cases := []struct {
		in   []float64
		want float64
	}{
		{[]float64{88.75, 86.25}, 87.5},  // AguaViva en los datos de demostración
		{[]float64{61.25}, 61.25},        // EcoRuta
		{[]float64{90, 85, 80.01}, 85},   // 255.01 / 3 = 85.0033 → 85.00
		{[]float64{70.01, 70.02}, 70.02}, // 70.015 → 70.02 (mitad hacia arriba)
		{[]float64{0.1, 0.2}, 0.15},      // sin errores de punto flotante
		{[]float64{100, 100, 100}, 100},
	}
	for _, c := range cases {
		got := Promedio(c.in)
		if got == nil || *got != c.want {
			t.Errorf("Promedio(%v) = %v, se esperaba %v", c.in, got, c.want)
		}
	}
	if Promedio(nil) != nil {
		t.Error("sin evaluaciones el promedio debe ser nil (puntaje_final NULL)")
	}
}

func str(s string) *string { return &s }

func TestValidateCaptura(t *testing.T) {
	if _, err := validateCaptura(CapturaInput{}); err == nil {
		t.Error("captura vacía aceptada")
	}
	in, err := validateCaptura(CapturaInput{Detalles: []DetalleInput{{CriterioID: 1, NivelID: 4, Observacion: str("  ")}},
		Observaciones: str("  Buen trabajo  ")})
	if err != nil {
		t.Fatalf("captura válida rechazada: %v", err)
	}
	if in.Detalles[0].Observacion != nil || *in.Observaciones != "Buen trabajo" {
		t.Errorf("no se limpiaron las observaciones: %+v %q", in.Detalles[0], *in.Observaciones)
	}
	// Solo observaciones generales: válido (guardar el comentario sin calificar aún).
	if _, err := validateCaptura(CapturaInput{Observaciones: str("Nota")}); err != nil {
		t.Errorf("solo observaciones: %v", err)
	}

	_, err = validateCaptura(CapturaInput{Detalles: []DetalleInput{{CriterioID: 1, NivelID: 4}, {CriterioID: 1, NivelID: 8}, {CriterioID: 0, NivelID: 0}}})
	ae := apperr.From(err)
	d, _ := ae.Details.(map[string]string)
	for _, f := range []string{"detalles[1].criterio_id", "detalles[2].criterio_id", "detalles[2].nivel_id"} {
		if _, ok := d[f]; !ok {
			t.Errorf("falta el error de %s: %v", f, d)
		}
	}
	_, err = validateCaptura(CapturaInput{Observaciones: str(strings.Repeat("x", 5001))})
	if d, _ := apperr.From(err).Details.(map[string]string); d["observaciones"] == "" {
		t.Errorf("observaciones demasiado largas aceptadas: %v", err)
	}
}

func TestRequireOwnOpen(t *testing.T) {
	e := &Evaluacion{EvaluadorID: 3, Estado: EstEnProceso}
	duenio := auth.Principal{UserID: 3, Grants: auth.Grants(auth.PermEvaluacionesCapturar)}
	otro := auth.Principal{UserID: 4, Grants: auth.Grants(auth.PermEvaluacionesCapturar)}
	admin := auth.Principal{UserID: 1, Grants: auth.Grants(auth.PermEvaluacionesCapturar | auth.PermProyectosVerTodos)}

	if err := requireOwnOpen(e, duenio); err != nil {
		t.Errorf("el dueño no puede capturar: %v", err)
	}
	if ae := apperr.From(requireOwnOpen(e, otro)); ae == nil || ae.Status != http.StatusNotFound {
		t.Errorf("otro evaluador: se esperaba 404 (no debe saber que existe), se obtuvo %v", ae)
	}
	if ae := apperr.From(requireOwnOpen(e, admin)); ae == nil || ae.Status != http.StatusForbidden {
		t.Errorf("admin que la ve: se esperaba 403, se obtuvo %v", ae)
	}
	e.Estado = EstCompletada
	if ae := apperr.From(requireOwnOpen(e, duenio)); ae == nil || ae.Code != apperr.CodeBusinessRule {
		t.Errorf("completada: se esperaba 409 regla_de_negocio, se obtuvo %v", ae)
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
	coord, _, _ := tm.Issue(2, "c@pei.demo", auth.RolCoordinador,
		auth.Grants(auth.PermEvaluadoresAsignar|auth.PermProyectosVerTodos|auth.PermRubricasGestionar), false)

	cases := []struct {
		name, method, path, token, body string
		want                            int
	}{
		{"asignaciones sin sesión", "GET", "/api/v1/eventos/1/asignaciones", "", "", 401},
		{"asignaciones como docente", "GET", "/api/v1/eventos/1/asignaciones", docente, "", 403},
		{"asignar como docente", "POST", "/api/v1/eventos/1/asignaciones", docente, `{"evaluador_id":3}`, 403},
		{"quitar asignación como docente", "DELETE", "/api/v1/asignaciones/1", docente, "", 403},
		{"asignar sin evaluador", "POST", "/api/v1/eventos/1/asignaciones", coord, `{"proyecto_id":0}`, 422},
		{"mis evaluaciones como coordinador", "GET", "/api/v1/mis-evaluaciones", coord, "", 403},
		{"mis evaluaciones como estudiante", "GET", "/api/v1/mis-evaluaciones", estudiante, "", 403},
		{"mis evaluaciones filtro inválido", "GET", "/api/v1/mis-evaluaciones?estatus=x&evento_id=-1", docente, "", 422},
		{"iniciar como coordinador", "POST", "/api/v1/proyectos/1/evaluaciones", coord, `{}`, 403},
		{"iniciar fase inválida", "POST", "/api/v1/proyectos/1/evaluaciones", docente, `{"fase":"otra"}`, 422},
		{"evaluaciones del proyecto como estudiante", "GET", "/api/v1/proyectos/1/evaluaciones", estudiante, "", 403},
		{"detalle como estudiante", "GET", "/api/v1/evaluaciones/1", estudiante, "", 403},
		{"capturar como coordinador", "PUT", "/api/v1/evaluaciones/1/detalles", coord, `{"detalles":[]}`, 403},
		{"capturar vacío", "PUT", "/api/v1/evaluaciones/1/detalles", docente, `{"detalles":[]}`, 422},
		{"capturar campo desconocido", "PUT", "/api/v1/evaluaciones/1/detalles", docente, `{"puntaje_obtenido":100}`, 400},
		{"completar como coordinador", "POST", "/api/v1/evaluaciones/1/completar", coord, "", 403},
		{"reabrir como estudiante", "POST", "/api/v1/evaluaciones/1/reabrir", estudiante, `{"motivo":"Corrección"}`, 403},
		{"reabrir sin motivo", "POST", "/api/v1/evaluaciones/1/reabrir", docente, `{"motivo":""}`, 422},
		{"reabrir con motivo corto (coordinador)", "POST", "/api/v1/evaluaciones/1/reabrir", coord, `{"motivo":"x"}`, 422},
		{"id no numérico", "GET", "/api/v1/evaluaciones/abc", docente, "", 404},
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
