package mysqlerr

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"sei-api/internal/apperr"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		name       string
		number     uint16
		state      string
		msg        string
		wantStatus int
		wantCode   string
		wantMsg    string // vacío = no se comprueba
		wantDetail string // restricción esperada en detalles
	}{
		{
			name: "trigger SIGNAL 45000 conserva el mensaje", number: 1644, state: "45000",
			msg:        "La rubrica no esta en borrador: no se pueden modificar criterios",
			wantStatus: http.StatusConflict, wantCode: apperr.CodeBusinessRule,
			wantMsg: "La rubrica no esta en borrador: no se pueden modificar criterios",
		},
		{
			name: "duplicado informa la restricción", number: 1062, state: "23000",
			msg:        "Duplicate entry '7-3-1' for key 'evaluaciones.uq_evaluaciones_proyecto_evaluador'",
			wantStatus: http.StatusConflict, wantCode: apperr.CodeConflict,
			wantDetail: "uq_evaluaciones_proyecto_evaluador",
		},
		{
			name: "CHECK informa la restricción", number: 3819, state: "HY000",
			msg:        "Check constraint 'chk_eventos_fechas' is violated.",
			wantStatus: http.StatusUnprocessableEntity, wantCode: apperr.CodeValidation,
			wantDetail: "chk_eventos_fechas",
		},
		{
			name: "FK inexistente", number: 1452, state: "23000", msg: "Cannot add or update a child row",
			wantStatus: http.StatusUnprocessableEntity, wantCode: apperr.CodeValidation,
		},
		{
			name: "FK en uso al borrar", number: 1451, state: "23000", msg: "Cannot delete or update a parent row",
			wantStatus: http.StatusConflict, wantCode: apperr.CodeConflict,
		},
		{
			name: "deadlock se puede reintentar", number: 1213, state: "40001", msg: "Deadlock found",
			wantStatus: http.StatusServiceUnavailable, wantCode: apperr.CodeUnavailable,
		},
		{
			name: "desconocido no filtra detalles", number: 1146, state: "42S02",
			msg:        "Table 'pei_db.secreta' doesn't exist",
			wantStatus: http.StatusInternalServerError, wantCode: apperr.CodeInternal,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := Classify(c.number, c.state, c.msg)
			if e.Status != c.wantStatus || e.Code != c.wantCode {
				t.Fatalf("Classify = %d %s, se esperaba %d %s", e.Status, e.Code, c.wantStatus, c.wantCode)
			}
			if c.wantMsg != "" && e.Message != c.wantMsg {
				t.Errorf("mensaje = %q, se esperaba %q", e.Message, c.wantMsg)
			}
			if c.wantDetail != "" {
				d, _ := e.Details.(map[string]string)
				if d["restriccion"] != c.wantDetail {
					t.Errorf("restriccion = %q, se esperaba %q", d["restriccion"], c.wantDetail)
				}
			}
			if c.wantStatus >= 500 && strings.Contains(e.Message, "pei_db") {
				t.Errorf("un error 500 no debe exponer detalles técnicos: %q", e.Message)
			}
			var raw *Raw
			if !errors.As(e, &raw) || raw.Number != c.number {
				t.Errorf("la causa original debe conservarse para el log")
			}
		})
	}
}

func TestRawError(t *testing.T) {
	r := &Raw{Number: 1062, SQLState: "23000", Message: "dup"}
	if got := r.Error(); got != "mysql 1062 (23000): dup" {
		t.Errorf("Raw.Error() = %q", got)
	}
}
