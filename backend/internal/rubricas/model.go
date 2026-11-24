// Package rubricas administra las rúbricas de evaluación de cada evento: sus criterios,
// niveles de desempeño y su ciclo de vida (Manual 12.3, RN-06).
//
// Estados (columna rubricas.estado):
//   - borrador:  se editan nombre, criterios y niveles.
//   - publicada: lista para evaluar; ya no se tocan criterios ni niveles (triggers
//     trg_criterios_* y trg_niveles_*). Se puede regresar a borrador mientras no tenga evaluaciones.
//   - bloqueada: ya tiene evaluaciones. La pone el trigger trg_evaluaciones_ai y es definitiva.
package rubricas

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"sei-api/internal/validate"
)

// Estados y fases guardados en la base.
const (
	EstBorrador  = "borrador"
	EstPublicada = "publicada"
	EstBloqueada = "bloqueada"

	FasePreseleccion = "preseleccion"
	FaseFinal        = "final"
)

// Límites de una rúbrica.
const (
	MaxCriterios = 20
	MinNiveles   = 2
	MaxNiveles   = 10
	// TotalCentesimas es la ponderación total obligatoria: 100.00 (RN-06, decisión D4).
	TotalCentesimas = 10000
)

// Cents convierte un valor con dos decimales (DECIMAL(5,2)) a centésimas enteras, para
// sumar y comparar sin errores de redondeo de punto flotante.
func Cents(v float64) int64 { return int64(math.Round(v * 100)) }

// FromCents convierte centésimas a valor decimal.
func FromCents(c int64) float64 { return float64(c) / 100 }

// hasMoreThanTwoDecimals indica si v tiene más de dos decimales (p. ej. 33.333).
func hasMoreThanTwoDecimals(v float64) bool {
	return math.Abs(v*100-math.Round(v*100)) > 1e-6
}

// ---------------------------------------------------------------- Entradas

// NivelInput es un nivel de desempeño de un criterio.
type NivelInput struct {
	Nivel       string  `json:"nivel"`
	Descripcion string  `json:"descripcion"`
	Porcentaje  float64 `json:"porcentaje"`
}

// CriterioInput es un criterio con sus niveles. El orden lo da su posición en la lista.
type CriterioInput struct {
	Nombre      string       `json:"nombre"`
	Descripcion *string      `json:"descripcion"`
	Ponderacion float64      `json:"ponderacion"`
	Niveles     []NivelInput `json:"niveles"`
}

// CreateInput son los datos para crear una rúbrica (en borrador).
type CreateInput struct {
	Fase        string          `json:"fase"`
	Nombre      string          `json:"nombre"`
	Descripcion *string         `json:"descripcion"`
	Criterios   []CriterioInput `json:"criterios"`
}

// UpdateInput son los cambios de nombre o descripción (nil = no cambia).
type UpdateInput struct {
	Nombre      *string `json:"nombre"`
	Descripcion *string `json:"descripcion"`
}

// optDescripcion limpia una descripción opcional: vacía se guarda como NULL.
func optDescripcion(v validate.Errors, field string, s *string, max int) *string {
	if s == nil {
		return nil
	}
	t := v.Text(field, *s, false, 0, max)
	if t == "" {
		return nil
	}
	return &t
}

// ValidateCriterios revisa la estructura de criterios y niveles y la deja limpia.
// No exige que la suma sea 100: un borrador puede estar incompleto; eso se exige al publicar.
func ValidateCriterios(v validate.Errors, in []CriterioInput) []CriterioInput {
	if len(in) > MaxCriterios {
		v.Add("criterios", fmt.Sprintf("Una rúbrica no puede tener más de %d criterios.", MaxCriterios))
		return in
	}
	out := make([]CriterioInput, len(in))
	nombres := map[string]int{}
	for i, c := range in {
		f := fmt.Sprintf("criterios[%d]", i)
		c.Nombre = v.Text(f+".nombre", c.Nombre, true, 2, 150)
		c.Descripcion = optDescripcion(v, f+".descripcion", c.Descripcion, 2000)
		key := strings.ToLower(c.Nombre)
		if j, dup := nombres[key]; dup && key != "" {
			v.Add(f+".nombre", fmt.Sprintf("Se repite el nombre del criterio %d.", j+1))
		}
		nombres[key] = i
		switch {
		case c.Ponderacion <= 0 || c.Ponderacion > 100:
			v.Add(f+".ponderacion", "Debe ser mayor que 0 y como máximo 100.")
		case hasMoreThanTwoDecimals(c.Ponderacion):
			v.Add(f+".ponderacion", "Usa como máximo dos decimales.")
		}
		c.Niveles = validateNiveles(v, f, c.Niveles)
		out[i] = c
	}
	return out
}

func validateNiveles(v validate.Errors, f string, in []NivelInput) []NivelInput {
	if len(in) < MinNiveles || len(in) > MaxNiveles {
		v.Add(f+".niveles", fmt.Sprintf("Cada criterio necesita de %d a %d niveles de desempeño.", MinNiveles, MaxNiveles))
		return in
	}
	out := make([]NivelInput, len(in))
	nombres := map[string]bool{}
	for j, n := range in {
		g := fmt.Sprintf("%s.niveles[%d]", f, j)
		n.Nivel = v.Text(g+".nivel", n.Nivel, true, 1, 50)
		n.Descripcion = v.Text(g+".descripcion", n.Descripcion, true, 1, 2000)
		key := strings.ToLower(n.Nivel)
		if nombres[key] && key != "" {
			v.Add(g+".nivel", "Hay niveles repetidos en el criterio.")
		}
		nombres[key] = true
		switch {
		case n.Porcentaje < 0 || n.Porcentaje > 100:
			v.Add(g+".porcentaje", "Debe estar entre 0 y 100.")
		case hasMoreThanTwoDecimals(n.Porcentaje):
			v.Add(g+".porcentaje", "Usa como máximo dos decimales.")
		}
		out[j] = n
	}
	return out
}

// SumaCentesimas suma las ponderaciones en centésimas.
func SumaCentesimas(cs []CriterioInput) int64 {
	var s int64
	for _, c := range cs {
		s += Cents(c.Ponderacion)
	}
	return s
}

// ---------------------------------------------------------------- Vistas

// Nivel es un nivel de desempeño. Puntaje es lo que aporta al total si se elige
// (ponderación del criterio × porcentaje / 100, como lo calcula trg_detalles_bi).
type Nivel struct {
	ID          int64   `json:"id"`
	Nivel       string  `json:"nivel"`
	Descripcion string  `json:"descripcion"`
	Porcentaje  float64 `json:"porcentaje"`
	Puntaje     float64 `json:"puntaje"`
}

// Criterio es un criterio de evaluación con sus niveles.
type Criterio struct {
	ID          int64   `json:"id"`
	Orden       int     `json:"orden"`
	Nombre      string  `json:"nombre"`
	Descripcion *string `json:"descripcion"`
	Ponderacion float64 `json:"ponderacion"`
	Niveles     []Nivel `json:"niveles"`
}

// Rubrica es la vista completa de una rúbrica.
type Rubrica struct {
	ID                int64      `json:"id"`
	EventoID          int64      `json:"evento_id"`
	Fase              string     `json:"fase"`
	Nombre            string     `json:"nombre"`
	Descripcion       *string    `json:"descripcion"`
	Estado            string     `json:"estado"`
	TotalPonderacion  float64    `json:"total_ponderacion"`
	SumaPonderacion   float64    `json:"suma_ponderacion"`
	ListaParaPublicar bool       `json:"lista_para_publicar"`
	Pendientes        []string   `json:"pendientes,omitempty"`
	Evaluaciones      int        `json:"evaluaciones"`
	Criterios         []Criterio `json:"criterios"`
}

// PuntajeNivel calcula el puntaje de un nivel con el mismo redondeo que MySQL
// (ROUND(ponderacion × porcentaje / 100, 2), mitad hacia arriba).
func PuntajeNivel(ponderacion, porcentaje float64) float64 {
	// Centésimas × centésimas: p = ponderación × porcentaje × 10⁴.
	// El puntaje en centésimas es ponderación × porcentaje = p / 10⁴ (con redondeo).
	p := Cents(ponderacion) * Cents(porcentaje)
	return FromCents((p + 5000) / 10000)
}

// Pendientes lista lo que falta para poder publicar (vacía = lista).
func pendientes(r *Rubrica) []string {
	var out []string
	if len(r.Criterios) == 0 {
		out = append(out, "La rúbrica no tiene criterios.")
	}
	var suma int64
	for _, c := range r.Criterios {
		suma += Cents(c.Ponderacion)
		if len(c.Niveles) < MinNiveles {
			out = append(out, fmt.Sprintf("El criterio \"%s\" necesita al menos %d niveles.", c.Nombre, MinNiveles))
		}
	}
	if suma != TotalCentesimas {
		out = append(out, fmt.Sprintf("Las ponderaciones suman %s; deben sumar exactamente 100 (RN-06).", formatCents(suma)))
	}
	return out
}

func formatCents(c int64) string {
	s := fmt.Sprintf("%.2f", FromCents(c))
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if utf8.RuneCountInString(s) == 0 {
		return "0"
	}
	return s
}
