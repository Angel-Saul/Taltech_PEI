package proyectos

import (
	"sei-api/internal/validate"
	"strings"
	"testing"
)

func okSnapshot() Snapshot {
	return Snapshot{
		Descripcion: strings.Repeat("a", 100), Integrantes: 3, TieneLider: true, ODS: 2, Evidencias: 1,
		FechaRegistro: "2026-11-15", InicioRegistro: "2026-11-10", LimiteRegistro: "2026-11-30",
	}
}

func TestRequisitosCumple(t *testing.T) {
	r := Requisitos{MinDescripcion: 100, RequireEvidence: true}
	if f := r.Check(okSnapshot()); len(f) != 0 {
		t.Fatalf("debería pasar, faltan: %v", f)
	}
}

func TestRequisitosFaltantes(t *testing.T) {
	r := Requisitos{MinDescripcion: 100, RequireEvidence: true}
	cases := map[string]func(*Snapshot){
		"descripción":  func(s *Snapshot) { s.Descripcion = strings.Repeat("ñ", 99) },
		"integrantes":  func(s *Snapshot) { s.Integrantes, s.TieneLider = 0, false },
		"líder":        func(s *Snapshot) { s.TieneLider = false },
		"ODS":          func(s *Snapshot) { s.ODS = 0 },
		"evidencias":   func(s *Snapshot) { s.Evidencias = 0 },
		"fuera":        func(s *Snapshot) { s.FechaRegistro = "2026-12-01" },
		"antes":        func(s *Snapshot) { s.FechaRegistro = "2026-11-09" },
		"solo espacio": func(s *Snapshot) { s.Descripcion = strings.Repeat(" ", 120) + "abc" },
	}
	for name, mut := range cases {
		s := okSnapshot()
		mut(&s)
		if f := r.Check(s); len(f) != 1 {
			t.Errorf("%s: se esperaba 1 motivo, hay %d: %v", name, len(f), f)
		}
	}
}

func TestRequisitosSinEvidenciaObligatoria(t *testing.T) {
	s := okSnapshot()
	s.Evidencias = 0
	if f := (Requisitos{MinDescripcion: 100}).Check(s); len(f) != 0 {
		t.Fatalf("sin evidencia obligatoria debería pasar: %v", f)
	}
}

func TestCanSetStatus(t *testing.T) {
	ok := [][2]string{
		{StRegistrado, StPreseleccionado}, {StRegistrado, StDescartado},
		{StPreseleccionado, StDescartado}, {StPreseleccionado, StRegistrado},
		{StDescartado, StPreseleccionado}, {StDescartado, StRegistrado},
	}
	bad := [][2]string{
		{StRegistrado, StEvaluado}, {StPreseleccionado, StEvaluado}, {StEvaluado, StRegistrado},
		{StEvaluado, StDescartado}, {StRegistrado, StRegistrado},
	}
	for _, c := range ok {
		if !CanSetStatus(c[0], c[1]) {
			t.Errorf("%s → %s debería permitirse", c[0], c[1])
		}
	}
	for _, c := range bad {
		if CanSetStatus(c[0], c[1]) {
			t.Errorf("%s → %s no debería permitirse", c[0], c[1])
		}
	}
}

func TestValidateTeamAndODS(t *testing.T) {
	type tc struct {
		team []IntegranteInput
		ok   bool
	}
	ten := make([]IntegranteInput, 11)
	for i := range ten {
		ten[i] = IntegranteInput{EstudianteID: int64(i + 1), EsLider: i == 0}
	}
	cases := []tc{
		{[]IntegranteInput{{1, true}}, true},
		{[]IntegranteInput{{1, true}, {2, false}}, true},
		{nil, false},
		{[]IntegranteInput{{1, false}}, false},            // sin líder
		{[]IntegranteInput{{1, true}, {2, true}}, false},  // dos líderes
		{[]IntegranteInput{{1, true}, {1, false}}, false}, // repetido
		{[]IntegranteInput{{0, true}}, false},             // id inválido
		{ten, false},                                      // más de 10
	}
	for i, c := range cases {
		v := newErrs()
		validateTeam(v, c.team)
		if (v.Err() == nil) != c.ok {
			t.Errorf("caso %d: ok=%v, errores=%v", i, c.ok, v)
		}
	}
	v := newErrs()
	got := validateODS(v, []int{6, 3, 6})
	if v.Err() != nil || len(got) != 2 || got[0] != 3 || got[1] != 6 {
		t.Fatalf("validateODS = %v, %v", got, v)
	}
	v = newErrs()
	validateODS(v, []int{0, 18})
	if v.Err() == nil {
		t.Fatal("ODS 0 y 18 deberían rechazarse")
	}
}

func newErrs() validate.Errors { return validate.New() }
