// Package eventos administra los eventos académicos y sus convocatorias (Manual 7 y 12.2).
package eventos

import "time"

// Estados guardados en la base.
const (
	EstBorrador  = "borrador"
	EstEnCurso   = "en_curso"
	EstConcluido = "concluido"
	EstCancelado = "cancelado"
)

// Estados visibles para el usuario (Manual 7.2, RN-15): se calculan con el estado y las fechas.
const (
	VisProximo    = "proximo"
	VisActivo     = "activo"
	VisFinalizado = "finalizado"
)

// DateLayout es el formato de las fechas de los eventos (columnas DATE).
const DateLayout = "2006-01-02"

// Today devuelve la fecha de hoy en la zona horaria indicada, como AAAA-MM-DD.
// Las fechas de los eventos son de calendario: el 30 de noviembre termina a las 23:59 en Xicotepec, no en UTC.
func Today(now time.Time, loc *time.Location) string { return now.In(loc).Format(DateLayout) }

// VisibleState calcula el estado que ve el usuario. Las fechas van como AAAA-MM-DD,
// que se comparan bien como texto.
func VisibleState(estado, fechaInicio, fechaCierre, today string) string {
	switch estado {
	case EstEnCurso:
		switch {
		case today < fechaInicio:
			return VisProximo
		case today > fechaCierre:
			return VisFinalizado
		default:
			return VisActivo
		}
	case EstConcluido:
		return VisFinalizado
	default:
		return estado // borrador, cancelado
	}
}

// RegistrationOpen indica si hoy se pueden registrar proyectos en el evento (RN-15).
func RegistrationOpen(estado, inicioRegistro, limiteRegistro, today string) bool {
	return estado == EstEnCurso && today >= inicioRegistro && today <= limiteRegistro
}

// transitions son los cambios de estado permitidos.
//   - borrador  → en_curso (publicar el evento) o cancelado
//   - en_curso  → concluido o cancelado
//   - concluido y cancelado son finales (se conserva el historial)
var transitions = map[string][]string{
	EstBorrador: {EstEnCurso, EstCancelado},
	EstEnCurso:  {EstConcluido, EstCancelado},
}

// CanTransition indica si se permite pasar de un estado a otro.
func CanTransition(from, to string) bool {
	for _, t := range transitions[from] {
		if t == to {
			return true
		}
	}
	return false
}
