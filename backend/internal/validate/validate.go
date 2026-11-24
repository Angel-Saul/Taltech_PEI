// Package validate acumula errores de validación por campo para devolverlos
// todos juntos (RNF-U-04: retroalimentación clara en formularios).
package validate

import (
	"fmt"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"sei-api/internal/apperr"
)

// Errors relaciona cada campo con su mensaje.
type Errors map[string]string

// New crea un acumulador vacío.
func New() Errors { return Errors{} }

// Add registra un error si el campo aún no tiene uno.
func (e Errors) Add(field, msg string) {
	if _, exists := e[field]; !exists {
		e[field] = msg
	}
}

// Has indica si el campo ya tiene un error.
func (e Errors) Has(field string) bool { _, ok := e[field]; return ok }

// Err devuelve un 422 con los detalles, o nil si no hay errores.
func (e Errors) Err() error {
	if len(e) == 0 {
		return nil
	}
	return apperr.Validation("Revisa los campos marcados.").WithDetails(map[string]string(e))
}

// Text limpia espacios y comprueba longitud. required=false permite vacío.
func (e Errors) Text(field, value string, required bool, min, max int) string {
	v := strings.TrimSpace(value)
	n := utf8.RuneCountInString(v)
	switch {
	case v == "" && required:
		e.Add(field, "Es obligatorio.")
	case v == "":
	case n < min:
		e.Add(field, fmt.Sprintf("Debe tener al menos %d caracteres.", min))
	case n > max:
		e.Add(field, fmt.Sprintf("No puede tener más de %d caracteres.", max))
	}
	return v
}

// OptText valida un campo opcional de un PATCH: nil significa "no cambia".
func (e Errors) OptText(field string, value *string, min, max int) *string {
	if value == nil {
		return nil
	}
	v := e.Text(field, *value, true, min, max)
	return &v
}

// Email normaliza (minúsculas) y valida el formato (RN-12).
func (e Errors) Email(field, value string) string {
	v := strings.ToLower(strings.TrimSpace(value))
	if v == "" {
		e.Add(field, "Es obligatorio.")
		return v
	}
	addr, err := mail.ParseAddress(v)
	if err != nil || addr.Address != v || !strings.Contains(v[strings.LastIndex(v, "@"):], ".") || len(v) > 150 {
		e.Add(field, "No es un correo válido.")
	}
	return v
}

// IntRange comprueba que n esté entre min y max.
func (e Errors) IntRange(field string, n, min, max int) {
	if n < min || n > max {
		e.Add(field, fmt.Sprintf("Debe estar entre %d y %d.", min, max))
	}
}

// Positive comprueba que un ID sea mayor que cero.
func (e Errors) Positive(field string, n int64) {
	if n < 1 {
		e.Add(field, "Es obligatorio.")
	}
}

// OneOf comprueba que el valor esté en la lista.
func (e Errors) OneOf(field, value string, allowed ...string) {
	if !slices.Contains(allowed, value) {
		e.Add(field, "Debe ser uno de: "+strings.Join(allowed, ", ")+".")
	}
}

// Match comprueba una expresión regular.
func (e Errors) Match(field, value string, re *regexp.Regexp, msg string) {
	if value != "" && !re.MatchString(value) {
		e.Add(field, msg)
	}
}

// Conflict convierte un 409 de duplicado de MySQL en un error del campo correspondiente,
// según el nombre de la restricción única. Si no corresponde, devuelve err sin cambios.
func Conflict(err error, byConstraint map[string][2]string) error {
	ae := apperr.From(err)
	if ae == nil || ae.Code != apperr.CodeConflict {
		return err
	}
	d, _ := ae.Details.(map[string]string)
	if fm, ok := byConstraint[d["restriccion"]]; ok {
		return apperr.Conflict(fm[1]).WithDetails(map[string]string{fm[0]: fm[1]}).WithCause(err)
	}
	return err
}
