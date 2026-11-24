// Package proyectos administra los proyectos integradores, sus integrantes, ODS y
// evidencias, y la preselección automática (Manual 8 y 12.4, RN-02, RN-14).
package proyectos

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Estatus de un proyecto (RN-14).
const (
	StRegistrado      = "registrado"
	StPreseleccionado = "preseleccionado"
	StEvaluado        = "evaluado"
	StDescartado      = "descartado"
)

// Requisitos son los requisitos mínimos del filtro automático (RN-02, decisión 4).
type Requisitos struct {
	MinDescripcion  int
	RequireEvidence bool
}

// Snapshot son los datos de un proyecto que revisa el filtro.
type Snapshot struct {
	Descripcion    string
	Integrantes    int
	TieneLider     bool
	ODS            int
	Evidencias     int
	FechaRegistro  string // AAAA-MM-DD en la zona horaria de la universidad
	InicioRegistro string
	LimiteRegistro string
}

// Check devuelve la lista de requisitos que NO se cumplen. Lista vacía = pasa el filtro.
// Los mensajes se guardan en la auditoría y se muestran al coordinador.
func (r Requisitos) Check(s Snapshot) []string {
	var faltan []string
	if n := utf8.RuneCountInString(strings.TrimSpace(s.Descripcion)); n < r.MinDescripcion {
		faltan = append(faltan, fmt.Sprintf("La descripción tiene %d caracteres; se requieren al menos %d.", n, r.MinDescripcion))
	}
	if s.Integrantes == 0 {
		faltan = append(faltan, "No tiene integrantes.")
	} else if !s.TieneLider {
		faltan = append(faltan, "No tiene un líder de equipo.")
	}
	if s.ODS == 0 {
		faltan = append(faltan, "No está alineado a ningún ODS.")
	}
	if r.RequireEvidence && s.Evidencias == 0 {
		faltan = append(faltan, "No tiene evidencias.")
	}
	if s.FechaRegistro != "" && (s.FechaRegistro < s.InicioRegistro || s.FechaRegistro > s.LimiteRegistro) {
		faltan = append(faltan, fmt.Sprintf("Se registró el %s, fuera del periodo de registro (%s a %s).",
			s.FechaRegistro, s.InicioRegistro, s.LimiteRegistro))
	}
	return faltan
}

// manualTransitions son los cambios de estatus que puede hacer el coordinador a mano.
// "evaluado" solo lo asigna el módulo de evaluaciones.
var manualTransitions = map[string][]string{
	StRegistrado:      {StPreseleccionado, StDescartado},
	StPreseleccionado: {StDescartado, StRegistrado},
	StDescartado:      {StPreseleccionado, StRegistrado},
}

// CanSetStatus indica si se permite el cambio manual de estatus.
func CanSetStatus(from, to string) bool {
	for _, t := range manualTransitions[from] {
		if t == to {
			return true
		}
	}
	return false
}
