// Package resultados arma el ranking de cada evento, administra la publicación de
// resultados (tabla resultados) y calcula las estadísticas por carrera y por ODS
// (Manual 10 y 12.5).
package resultados

import (
	"context"
	"database/sql"
	"math"

	"sei-api/internal/apperr"
	"sei-api/internal/platform/mysqldb"
)

// Service implementa los casos de uso de resultados y reportes.
type Service struct {
	DB *sql.DB
}

type querier interface {
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
}

// Posiciones asigna el lugar de cada puntaje ya ordenado de mayor a menor, con empates
// ("1, 2, 2, 4"): los puntajes iguales comparten lugar y el siguiente salta.
func Posiciones(puntajes []float64) []int {
	out := make([]int, len(puntajes))
	for i, p := range puntajes {
		if i > 0 && cents(p) == cents(puntajes[i-1]) {
			out[i] = out[i-1]
		} else {
			out[i] = i + 1
		}
	}
	return out
}

func cents(v float64) int64 { return int64(math.Round(v * 100)) }

// Lugar es un proyecto evaluado en el ranking.
type Lugar struct {
	Posicion      int     `json:"posicion"`
	Empate        bool    `json:"empate"`
	ProyectoID    int64   `json:"proyecto_id"`
	Nombre        string  `json:"nombre"`
	CarreraID     int64   `json:"carrera_id"`
	CarreraSiglas string  `json:"carrera_siglas"`
	Grupo         string  `json:"grupo"`
	Lider         *string `json:"lider"`
	PuntajeFinal  float64 `json:"puntaje_final"`
	Completadas   int     `json:"evaluaciones_completadas"`
	EnProceso     int     `json:"evaluaciones_en_proceso"`
}

// Pendiente es un proyecto preseleccionado que aún no tiene puntaje final.
type Pendiente struct {
	ProyectoID int64  `json:"proyecto_id"`
	Nombre     string `json:"nombre"`
	EnProceso  int    `json:"evaluaciones_en_proceso"`
}

// Ranking es la clasificación de un evento por puntaje final.
type Ranking struct {
	EventoID   int64       `json:"evento_id"`
	Evento     string      `json:"evento"`
	Estado     string      `json:"estado"`
	Evaluados  []Lugar     `json:"evaluados"`
	Pendientes []Pendiente `json:"pendientes"`
	// EnProceso cuenta las evaluaciones finales abiertas: mientras haya, el ranking puede cambiar.
	EnProceso int `json:"evaluaciones_en_proceso"`
}

// evento devuelve nombre y estado (404 si no existe o se eliminó).
func evento(ctx context.Context, q querier, id int64, lock bool) (nombre, estado string, err error) {
	sqlq := `SELECT nombre, estado FROM eventos WHERE id = ? AND eliminado_en IS NULL`
	if lock {
		sqlq += ` FOR UPDATE`
	}
	err = q.QueryRowContext(ctx, sqlq, id).Scan(&nombre, &estado)
	if err == sql.ErrNoRows {
		return "", "", apperr.NotFound("El evento no existe.")
	}
	return nombre, estado, mysqldb.Translate(err)
}

// Ranking ordena los proyectos evaluados del evento por puntaje final (Manual 10.1).
func (s Service) Ranking(ctx context.Context, eventoID int64) (*Ranking, error) {
	return s.ranking(ctx, s.DB, eventoID)
}

func (s Service) ranking(ctx context.Context, q querier, eventoID int64) (*Ranking, error) {
	nombre, estado, err := evento(ctx, q, eventoID, false)
	if err != nil {
		return nil, err
	}
	r := &Ranking{EventoID: eventoID, Evento: nombre, Estado: estado, Evaluados: []Lugar{}, Pendientes: []Pendiente{}}
	rows, err := q.QueryContext(ctx, `SELECT p.id, p.nombre, p.estatus, p.carrera_id, c.siglas, g.nombre, p.puntaje_final,
		(SELECT CONCAT(u.nombre, ' ', u.apellido) FROM proyecto_estudiantes pe JOIN usuarios u ON u.id = pe.estudiante_id
			WHERE pe.proyecto_id = p.id AND pe.es_lider = 1 LIMIT 1),
		(SELECT COUNT(*) FROM evaluaciones x JOIN rubricas rb ON rb.id = x.rubrica_id
			WHERE x.proyecto_id = p.id AND rb.fase = 'final' AND x.estado = 'completada'),
		(SELECT COUNT(*) FROM evaluaciones x JOIN rubricas rb ON rb.id = x.rubrica_id
			WHERE x.proyecto_id = p.id AND rb.fase = 'final' AND x.estado = 'en_proceso')
		FROM proyectos p JOIN carreras c ON c.id = p.carrera_id JOIN grupos g ON g.id = p.grupo_id
		WHERE p.evento_id = ? AND p.eliminado_en IS NULL AND p.estatus IN ('preseleccionado', 'evaluado')
		ORDER BY p.puntaje_final IS NULL, p.puntaje_final DESC, p.nombre, p.id`, eventoID)
	if err != nil {
		return nil, mysqldb.Translate(err)
	}
	defer rows.Close()
	var puntajes []float64
	for rows.Next() {
		var l Lugar
		var estatus string
		var pf sql.NullFloat64
		var lider sql.NullString
		if err := rows.Scan(&l.ProyectoID, &l.Nombre, &estatus, &l.CarreraID, &l.CarreraSiglas, &l.Grupo, &pf, &lider,
			&l.Completadas, &l.EnProceso); err != nil {
			return nil, mysqldb.Translate(err)
		}
		r.EnProceso += l.EnProceso
		if estatus != "evaluado" || !pf.Valid {
			r.Pendientes = append(r.Pendientes, Pendiente{ProyectoID: l.ProyectoID, Nombre: l.Nombre, EnProceso: l.EnProceso})
			continue
		}
		if lider.Valid {
			l.Lider = &lider.String
		}
		l.PuntajeFinal = pf.Float64
		puntajes = append(puntajes, pf.Float64)
		r.Evaluados = append(r.Evaluados, l)
	}
	if err := rows.Err(); err != nil {
		return nil, mysqldb.Translate(err)
	}
	pos := Posiciones(puntajes)
	for i := range r.Evaluados {
		r.Evaluados[i].Posicion = pos[i]
		r.Evaluados[i].Empate = (i > 0 && pos[i-1] == pos[i]) || (i+1 < len(pos) && pos[i+1] == pos[i])
	}
	return r, nil
}
