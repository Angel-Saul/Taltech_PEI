// Package evaluaciones administra la asignación de evaluadores y la captura de
// evaluaciones con rúbricas (Manual 9 y 12.3, RN-02, RN-06).
//
// Reglas que ya garantiza MySQL (triggers de v3 y v4) y que aquí se validan antes para dar
// mensajes claros:
//   - trg_evaluaciones_bi: rúbrica no en borrador, proyecto no eliminado, fase final solo
//     para proyectos preseleccionados (D3), evaluador asignado, se crea en_proceso.
//   - trg_evaluaciones_ai: la primera evaluación bloquea la rúbrica.
//   - trg_evaluaciones_bu: para completar se deben calificar todos los criterios.
//   - trg_detalles_*: calculan puntaje_criterio y puntaje_obtenido; nada cambia ya completada.
//
// Lo que hace el backend: el puntaje final del proyecto es el promedio de sus evaluaciones
// finales completadas (decisión del usuario: "Promedio") y el proyecto pasa a evaluado.
package evaluaciones

import "math"

// Estados de una evaluación.
const (
	EstEnProceso  = "en_proceso"
	EstCompletada = "completada"
)

// cents convierte un DECIMAL(5,2) leído como float64 a centésimas enteras.
func cents(v float64) int64 { return int64(math.Round(v * 100)) }

// Promedio calcula el promedio de puntajes (con dos decimales) redondeando la mitad hacia
// arriba, igual que ROUND() de MySQL con DECIMAL. Se calcula en centésimas enteras para no
// arrastrar errores de punto flotante. Devuelve nil si no hay puntajes.
func Promedio(puntajes []float64) *float64 {
	if len(puntajes) == 0 {
		return nil
	}
	var suma int64
	for _, p := range puntajes {
		suma += cents(p)
	}
	n := int64(len(puntajes))
	c := (2*suma + n) / (2 * n) // round half up para valores no negativos
	v := float64(c) / 100
	return &v
}
