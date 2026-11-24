// Package mysqlerr traduce errores de MySQL a errores de aplicación.
// No depende del driver para poder probarse sin una base de datos.
package mysqlerr

import (
	"strings"

	"sei-api/internal/apperr"
)

// Números de error de MySQL que el backend trata de forma especial.
const (
	ErSignalException    = 1644 // SIGNAL SQLSTATE '45000' desde un trigger
	ErDupEntry           = 1062 // UNIQUE / PRIMARY KEY duplicada
	ErNoReferencedRow2   = 1452 // FK: el registro referenciado no existe
	ErRowIsReferenced2   = 1451 // FK: no se puede borrar porque otro registro lo usa
	ErCheckViolated      = 3819 // CHECK constraint
	ErBadNull            = 1048 // columna NOT NULL recibió NULL
	ErDataTooLong        = 1406 // texto más largo que la columna
	ErTruncatedWrongVal  = 1366 // valor incorrecto para el tipo de columna
	ErLockWaitTimeout    = 1205
	ErLockDeadlock       = 1213
	ErServerShutdown     = 1053
	ErAccessDenied       = 1045
	ErBadDB              = 1049
	ErTooManyConnections = 1040
)

// Classify convierte un error de MySQL (número, SQLSTATE y mensaje) en un *apperr.Error.
//
//   - 45000 (triggers): 409 regla_de_negocio con el mensaje del trigger, que ya está
//     redactado para el usuario.
//   - Duplicados: 409 conflicto.
//   - FK y CHECK: 422 validación (o 409 si se intenta borrar algo en uso).
//   - Bloqueos: 503, el cliente puede reintentar.
//   - Cualquier otro: 500, sin exponer el mensaje técnico.
func Classify(number uint16, sqlState, message string) *apperr.Error {
	cause := &Raw{Number: number, SQLState: sqlState, Message: message}

	if sqlState == "45000" || number == ErSignalException {
		return apperr.BusinessRule(message).WithCause(cause)
	}

	switch number {
	case ErDupEntry:
		return apperr.Conflict("Ya existe un registro con esos datos.").
			WithDetails(map[string]string{"restriccion": duplicateKeyName(message)}).
			WithCause(cause)
	case ErNoReferencedRow2:
		return apperr.Validation("Uno de los registros relacionados no existe.").WithCause(cause)
	case ErRowIsReferenced2:
		return apperr.Conflict("No se puede eliminar: otros registros dependen de este.").WithCause(cause)
	case ErCheckViolated:
		return apperr.Validation("Los datos no cumplen las reglas de validación.").
			WithDetails(map[string]string{"restriccion": quotedName(message)}).
			WithCause(cause)
	case ErBadNull, ErDataTooLong, ErTruncatedWrongVal:
		return apperr.Validation("Uno de los campos tiene un valor inválido.").WithCause(cause)
	case ErLockWaitTimeout, ErLockDeadlock:
		return apperr.Unavailable("La base de datos está ocupada. Intenta de nuevo.").WithCause(cause)
	case ErServerShutdown, ErTooManyConnections:
		return apperr.Unavailable("La base de datos no está disponible.").WithCause(cause)
	default:
		return apperr.Internal(cause)
	}
}

// Raw conserva el error original de MySQL para los logs.
type Raw struct {
	Number   uint16
	SQLState string
	Message  string
}

func (r *Raw) Error() string {
	return "mysql " + itoa(r.Number) + " (" + r.SQLState + "): " + r.Message
}

// duplicateKeyName extrae el nombre del índice de "Duplicate entry 'x' for key 'tabla.uq_nombre'".
func duplicateKeyName(msg string) string {
	i := strings.LastIndex(msg, "for key ")
	if i < 0 {
		return ""
	}
	name := strings.Trim(msg[i+len("for key "):], "' ")
	if j := strings.LastIndex(name, "."); j >= 0 {
		name = name[j+1:]
	}
	return name
}

// quotedName extrae el primer nombre entre comillas simples: "Check constraint 'chk_x' is violated."
func quotedName(msg string) string {
	start := strings.IndexByte(msg, '\'')
	if start < 0 {
		return ""
	}
	end := strings.IndexByte(msg[start+1:], '\'')
	if end < 0 {
		return ""
	}
	return msg[start+1 : start+1+end]
}

func itoa(n uint16) string {
	if n == 0 {
		return "0"
	}
	var b [5]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
