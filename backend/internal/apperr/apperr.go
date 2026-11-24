// Package apperr define el error de aplicación que viaja desde los repositorios
// y servicios hasta la capa HTTP, donde se convierte en una respuesta JSON.
package apperr

import (
	"errors"
	"fmt"
	"net/http"
)

// Códigos estables que el frontend puede usar para decidir qué mostrar.
const (
	CodeValidation   = "validacion"
	CodeNotFound     = "no_encontrado"
	CodeConflict     = "conflicto"
	CodeBusinessRule = "regla_de_negocio"
	CodeUnauthorized = "no_autenticado"
	CodeForbidden    = "sin_permiso"
	CodeBadRequest   = "solicitud_invalida"
	CodeTooLarge     = "solicitud_demasiado_grande"
	CodeMethod       = "metodo_no_permitido"
	CodeUnavailable  = "servicio_no_disponible"
	CodeInternal     = "error_interno"
	CodeTooMany      = "demasiados_intentos"
	CodePasswordChg  = "cambio_password_requerido"
)

// Error es un error con estado HTTP, código estable y mensaje para el usuario.
// Cause guarda el error técnico original: se registra en el log, nunca se envía al cliente.
type Error struct {
	Status  int
	Code    string
	Message string
	Details any
	Cause   error
}

func (e *Error) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.Cause)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *Error) Unwrap() error { return e.Cause }

// WithCause devuelve una copia con el error técnico adjunto.
func (e *Error) WithCause(err error) *Error {
	c := *e
	c.Cause = err
	return &c
}

// WithDetails devuelve una copia con detalles (p. ej. errores por campo).
func (e *Error) WithDetails(d any) *Error {
	c := *e
	c.Details = d
	return &c
}

func newErr(status int, code, msg string) *Error {
	return &Error{Status: status, Code: code, Message: msg}
}

// Constructores de uso común.
func Validation(msg string) *Error {
	return newErr(http.StatusUnprocessableEntity, CodeValidation, msg)
}
func NotFound(msg string) *Error     { return newErr(http.StatusNotFound, CodeNotFound, msg) }
func Conflict(msg string) *Error     { return newErr(http.StatusConflict, CodeConflict, msg) }
func BusinessRule(msg string) *Error { return newErr(http.StatusConflict, CodeBusinessRule, msg) }
func Unauthorized(msg string) *Error { return newErr(http.StatusUnauthorized, CodeUnauthorized, msg) }
func Forbidden(msg string) *Error    { return newErr(http.StatusForbidden, CodeForbidden, msg) }
func BadRequest(msg string) *Error   { return newErr(http.StatusBadRequest, CodeBadRequest, msg) }
func Unavailable(msg string) *Error {
	return newErr(http.StatusServiceUnavailable, CodeUnavailable, msg)
}
func TooManyRequests(msg string) *Error {
	return newErr(http.StatusTooManyRequests, CodeTooMany, msg)
}
func Internal(cause error) *Error {
	return &Error{Status: http.StatusInternalServerError, Code: CodeInternal,
		Message: "Ocurrió un error interno. Intenta de nuevo más tarde.", Cause: cause}
}

// From convierte cualquier error en *Error. Lo que no sea un *Error se trata
// como error interno, para no filtrar detalles técnicos al cliente.
func From(err error) *Error {
	if err == nil {
		return nil
	}
	var ae *Error
	if errors.As(err, &ae) {
		return ae
	}
	return Internal(err)
}
