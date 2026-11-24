package resultados

import (
	"context"
	"database/sql"

	"sei-api/internal/platform/mysqldb"
)

// Puntajes resume los puntajes finales de un grupo de proyectos (nil si no hay evaluados).
type Puntajes struct {
	Promedio *float64 `json:"promedio"`
	Maximo   *float64 `json:"maximo"`
	Minimo   *float64 `json:"minimo"`
}

// PorCarrera son los números de una carrera en el evento.
type PorCarrera struct {
	CarreraID int64    `json:"carrera_id"`
	Siglas    string   `json:"siglas"`
	Nombre    string   `json:"nombre"`
	Proyectos int      `json:"proyectos"`
	Evaluados int      `json:"evaluados"`
	Promedio  *float64 `json:"promedio"`
	Maximo    *float64 `json:"maximo"`
}

// PorODS son los números de un ODS en el evento. Un proyecto cuenta en cada uno de sus ODS.
type PorODS struct {
	Numero    int      `json:"numero"`
	Nombre    string   `json:"nombre"`
	Proyectos int      `json:"proyectos"`
	Evaluados int      `json:"evaluados"`
	Promedio  *float64 `json:"promedio"`
}

// Estadisticas son los indicadores de un evento (Manual 12.5, reportes.ver).
type Estadisticas struct {
	EventoID     int64          `json:"evento_id"`
	Evento       string         `json:"evento"`
	Estado       string         `json:"estado"`
	Proyectos    map[string]int `json:"proyectos"` // total y por estatus
	Estudiantes  int            `json:"estudiantes"`
	Evaluadores  int            `json:"evaluadores"`
	Evaluaciones map[string]int `json:"evaluaciones"` // completadas y en_proceso (todas las fases)
	Puntajes     Puntajes       `json:"puntajes"`
	PorCarrera   []PorCarrera   `json:"por_carrera"`
	PorODS       []PorODS       `json:"por_ods"`
}

func nf(v sql.NullFloat64) *float64 {
	if !v.Valid {
		return nil
	}
	return &v.Float64
}

// Los promedios se redondean en MySQL (ROUND sobre DECIMAL, mitad hacia arriba) para que
// coincidan con lo que se vería consultando la base.
const scoreAgg = `ROUND(AVG(CASE WHEN p.estatus = 'evaluado' THEN p.puntaje_final END), 2)`

// Estadisticas calcula los indicadores del evento.
func (s Service) Estadisticas(ctx context.Context, eventoID int64) (*Estadisticas, error) {
	nombre, estado, err := evento(ctx, s.DB, eventoID, false)
	if err != nil {
		return nil, err
	}
	out := &Estadisticas{EventoID: eventoID, Evento: nombre, Estado: estado,
		Proyectos:    map[string]int{"total": 0, "registrado": 0, "preseleccionado": 0, "evaluado": 0, "descartado": 0},
		Evaluaciones: map[string]int{"completadas": 0, "en_proceso": 0},
		PorCarrera:   []PorCarrera{}, PorODS: []PorODS{}}

	rows, err := s.DB.QueryContext(ctx, `SELECT estatus, COUNT(*) FROM proyectos
		WHERE evento_id = ? AND eliminado_en IS NULL GROUP BY estatus`, eventoID)
	if err != nil {
		return nil, mysqldb.Translate(err)
	}
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			rows.Close()
			return nil, mysqldb.Translate(err)
		}
		out.Proyectos[st] = n
		out.Proyectos["total"] += n
	}
	rows.Close()

	var prom, max, min sql.NullFloat64
	err = s.DB.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(DISTINCT pe.estudiante_id) FROM proyecto_estudiantes pe JOIN proyectos p ON p.id = pe.proyecto_id
			WHERE p.evento_id = ? AND p.eliminado_en IS NULL),
		(SELECT COUNT(DISTINCT evaluador_id) FROM evaluador_asignaciones WHERE evento_id = ?),
		(SELECT `+scoreAgg+` FROM proyectos p WHERE p.evento_id = ? AND p.eliminado_en IS NULL),
		(SELECT MAX(p.puntaje_final) FROM proyectos p WHERE p.evento_id = ? AND p.eliminado_en IS NULL AND p.estatus = 'evaluado'),
		(SELECT MIN(p.puntaje_final) FROM proyectos p WHERE p.evento_id = ? AND p.eliminado_en IS NULL AND p.estatus = 'evaluado')`,
		eventoID, eventoID, eventoID, eventoID, eventoID).
		Scan(&out.Estudiantes, &out.Evaluadores, &prom, &max, &min)
	if err != nil {
		return nil, mysqldb.Translate(err)
	}
	var comp, abiertas int
	if err := s.DB.QueryRowContext(ctx, `SELECT
		COALESCE(SUM(x.estado = 'completada'), 0), COALESCE(SUM(x.estado = 'en_proceso'), 0)
		FROM evaluaciones x JOIN proyectos p ON p.id = x.proyecto_id
		WHERE x.evento_id = ? AND p.eliminado_en IS NULL`, eventoID).Scan(&comp, &abiertas); err != nil {
		return nil, mysqldb.Translate(err)
	}
	out.Evaluaciones["completadas"], out.Evaluaciones["en_proceso"] = comp, abiertas
	out.Puntajes = Puntajes{Promedio: nf(prom), Maximo: nf(max), Minimo: nf(min)}

	rows, err = s.DB.QueryContext(ctx, `SELECT c.id, c.siglas, c.nombre, COUNT(*), SUM(p.estatus = 'evaluado'),
		`+scoreAgg+`, MAX(CASE WHEN p.estatus = 'evaluado' THEN p.puntaje_final END)
		FROM proyectos p JOIN carreras c ON c.id = p.carrera_id
		WHERE p.evento_id = ? AND p.eliminado_en IS NULL
		GROUP BY c.id, c.siglas, c.nombre ORDER BY COUNT(*) DESC, c.siglas`, eventoID)
	if err != nil {
		return nil, mysqldb.Translate(err)
	}
	for rows.Next() {
		var c PorCarrera
		var avg, mx sql.NullFloat64
		if err := rows.Scan(&c.CarreraID, &c.Siglas, &c.Nombre, &c.Proyectos, &c.Evaluados, &avg, &mx); err != nil {
			rows.Close()
			return nil, mysqldb.Translate(err)
		}
		c.Promedio, c.Maximo = nf(avg), nf(mx)
		out.PorCarrera = append(out.PorCarrera, c)
	}
	rows.Close()

	rows, err = s.DB.QueryContext(ctx, `SELECT o.numero, o.nombre, COUNT(*), SUM(p.estatus = 'evaluado'), `+scoreAgg+`
		FROM proyecto_ods po JOIN ods o ON o.id = po.ods_id JOIN proyectos p ON p.id = po.proyecto_id
		WHERE p.evento_id = ? AND p.eliminado_en IS NULL
		GROUP BY o.numero, o.nombre ORDER BY COUNT(*) DESC, o.numero`, eventoID)
	if err != nil {
		return nil, mysqldb.Translate(err)
	}
	defer rows.Close()
	for rows.Next() {
		var o PorODS
		var avg sql.NullFloat64
		if err := rows.Scan(&o.Numero, &o.Nombre, &o.Proyectos, &o.Evaluados, &avg); err != nil {
			return nil, mysqldb.Translate(err)
		}
		o.Promedio = nf(avg)
		out.PorODS = append(out.PorODS, o)
	}
	return out, mysqldb.Translate(rows.Err())
}
