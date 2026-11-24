package validate

import (
	"net/http"
	"regexp"
	"testing"

	"sei-api/internal/apperr"
)

func TestErrors(t *testing.T) {
	v := New()
	if v.Err() != nil {
		t.Fatal("sin errores Err debe ser nil")
	}
	nombre := v.Text("nombre", "  Ana  ", true, 1, 10)
	v.Text("apellido", "", true, 1, 10)
	v.Text("nota", "", false, 3, 10) // opcional vacío: válido
	v.Text("corto", "ab", true, 3, 10)
	v.Text("largo", "ñññññññññññ", true, 1, 10) // 11 runas
	email := v.Email("email", "  Ana@UTXJ.edu.MX ")
	v.Email("malo", "ana@")
	v.Email("sin_dominio", "ana@localhost")
	v.IntRange("cuatrimestre", 13, 1, 12)
	v.OneOf("rol", "rector", "docente", "estudiante")
	v.Match("siglas", "iti", regexp.MustCompile(`^[A-Z]+$`), "mayúsculas")

	if nombre != "Ana" || email != "ana@utxj.edu.mx" {
		t.Errorf("normalización: %q %q", nombre, email)
	}
	want := []string{"apellido", "corto", "largo", "malo", "sin_dominio", "cuatrimestre", "rol", "siglas"}
	for _, f := range want {
		if !v.Has(f) {
			t.Errorf("falta error en %s", f)
		}
	}
	for _, f := range []string{"nombre", "nota", "email"} {
		if v.Has(f) {
			t.Errorf("%s no debía tener error: %s", f, v[f])
		}
	}
	ae := apperr.From(v.Err())
	if ae.Status != http.StatusUnprocessableEntity || len(ae.Details.(map[string]string)) != len(want) {
		t.Errorf("Err = %+v", ae)
	}
}

func TestConflict(t *testing.T) {
	dup := apperr.Conflict("Ya existe").WithDetails(map[string]string{"restriccion": "uq_usuarios_email"})
	err := Conflict(dup, map[string][2]string{"uq_usuarios_email": {"email", "Ya existe un usuario con ese correo."}})
	ae := apperr.From(err)
	if ae.Status != http.StatusConflict || ae.Details.(map[string]string)["email"] == "" {
		t.Errorf("debe traducirse al campo email: %+v", ae)
	}
	other := apperr.Conflict("x").WithDetails(map[string]string{"restriccion": "otra"})
	if Conflict(other, nil) != error(other) {
		t.Error("una restricción desconocida debe pasar sin cambios")
	}
	if Conflict(nil, nil) != nil {
		t.Error("nil debe seguir siendo nil")
	}
}
