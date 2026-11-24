package evaluaciones

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"sei-api/internal/apperr"
	"sei-api/internal/audit"
	"sei-api/internal/auth"
	"sei-api/internal/eventos"
	"sei-api/internal/httpx"
	"sei-api/internal/platform/mysqldb"
	"sei-api/internal/proyectos"
	"sei-api/internal/rubricas"
	"sei-api/internal/validate"
)

// Service implementa los casos de uso de asignaciones y evaluaciones.
type Service struct {
	DB *sql.DB
}

type querier interface {
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
}

// eventoEstado devuelve el estado del evento (404 si no existe o se eliminó).
func eventoEstado(ctx context.Context, q querier, eventoID int64, lock bool) (string, error) {
	sqlq := `SELECT estado FROM eventos WHERE id = ? AND eliminado_en IS NULL`
	if lock {
		sqlq += ` FOR UPDATE`
	}
	var estado string
	err := q.QueryRowContext(ctx, sqlq, eventoID).Scan(&estado)
	if err == sql.ErrNoRows {
		return "", apperr.NotFound("El evento no existe.")
	}
	return estado, mysqldb.Translate(err)
}

// coveredSQL indica si el evaluador (primer parámetro) tiene una asignación que cubre el
// proyecto p (al proyecto o a todo su evento).
const coveredSQL = `EXISTS (SELECT 1 FROM evaluador_asignaciones va WHERE va.evaluador_id = ?
	AND va.evento_id = p.evento_id AND (va.proyecto_id IS NULL OR va.proyecto_id = p.id))`

// ---------------------------------------------------------------- Vistas

// Detalle es la calificación de un criterio.
type Detalle struct {
	CriterioID  int64   `json:"criterio_id"`
	Criterio    string  `json:"criterio"`
	Orden       int     `json:"orden"`
	Ponderacion float64 `json:"ponderacion"`
	NivelID     int64   `json:"nivel_id"`
	Nivel       string  `json:"nivel"`
	Porcentaje  float64 `json:"porcentaje"`
	Puntaje     float64 `json:"puntaje"`
	Observacion *string `json:"observacion"`
}

// Evaluacion es la vista de una evaluación.
type Evaluacion struct {
	ID                   int64      `json:"id"`
	ProyectoID           int64      `json:"proyecto_id"`
	Proyecto             string     `json:"proyecto"`
	EventoID             int64      `json:"evento_id"`
	EvaluadorID          int64      `json:"evaluador_id"`
	Evaluador            string     `json:"evaluador"`
	RubricaID            int64      `json:"rubrica_id"`
	Fase                 string     `json:"fase"`
	Estado               string     `json:"estado"`
	PuntajeObtenido      float64    `json:"puntaje_obtenido"`
	Observaciones        *string    `json:"observaciones"`
	FechaEvaluacion      time.Time  `json:"fecha_evaluacion"`
	FechaCompletada      *time.Time `json:"fecha_completada"`
	CriteriosTotal       int        `json:"criterios_total"`
	CriteriosCalificados int        `json:"criterios_calificados"`
	Detalles             []Detalle  `json:"detalles,omitempty"`
}

const evaluacionCols = `x.id, x.proyecto_id, p.nombre, x.evento_id, x.evaluador_id, CONCAT(u.nombre, ' ', u.apellido),
	x.rubrica_id, r.fase, x.estado, x.puntaje_obtenido, x.observaciones, x.fecha_evaluacion, x.fecha_completada,
	(SELECT COUNT(*) FROM criterios_evaluacion c WHERE c.rubrica_id = x.rubrica_id),
	(SELECT COUNT(*) FROM evaluacion_detalles d WHERE d.evaluacion_id = x.id)`

const evaluacionFrom = ` FROM evaluaciones x
	JOIN proyectos p ON p.id = x.proyecto_id
	JOIN usuarios u ON u.id = x.evaluador_id
	JOIN rubricas r ON r.id = x.rubrica_id`

func scanEvaluacion(row interface{ Scan(...any) error }) (*Evaluacion, error) {
	var e Evaluacion
	var obs sql.NullString
	var completada sql.NullTime
	if err := row.Scan(&e.ID, &e.ProyectoID, &e.Proyecto, &e.EventoID, &e.EvaluadorID, &e.Evaluador,
		&e.RubricaID, &e.Fase, &e.Estado, &e.PuntajeObtenido, &obs, &e.FechaEvaluacion, &completada,
		&e.CriteriosTotal, &e.CriteriosCalificados); err != nil {
		return nil, err
	}
	if obs.Valid {
		e.Observaciones = &obs.String
	}
	e.FechaEvaluacion = e.FechaEvaluacion.UTC()
	if completada.Valid {
		t := completada.Time.UTC()
		e.FechaCompletada = &t
	}
	return &e, nil
}

func (s Service) load(ctx context.Context, q querier, id int64, lock bool) (*Evaluacion, error) {
	sqlq := `SELECT ` + evaluacionCols + evaluacionFrom + ` WHERE x.id = ? AND p.eliminado_en IS NULL`
	if lock {
		sqlq += ` FOR UPDATE OF x`
	}
	e, err := scanEvaluacion(q.QueryRowContext(ctx, sqlq, id))
	if err == sql.ErrNoRows {
		return nil, apperr.NotFound("La evaluación no existe.")
	}
	if err != nil {
		return nil, mysqldb.Translate(err)
	}
	return e, s.loadDetalles(ctx, q, e)
}

func (s Service) loadDetalles(ctx context.Context, q querier, e *Evaluacion) error {
	rows, err := q.QueryContext(ctx, `SELECT c.id, c.nombre, c.orden, c.ponderacion, n.id, n.nivel, n.porcentaje_nivel,
		d.puntaje_criterio, d.observacion
		FROM evaluacion_detalles d
		JOIN criterios_evaluacion c ON c.id = d.criterio_id
		JOIN niveles_desempeno n ON n.id = d.nivel_desempeno_id
		WHERE d.evaluacion_id = ? ORDER BY c.orden, c.id`, e.ID)
	if err != nil {
		return mysqldb.Translate(err)
	}
	defer rows.Close()
	e.Detalles = []Detalle{}
	for rows.Next() {
		var d Detalle
		var obs sql.NullString
		if err := rows.Scan(&d.CriterioID, &d.Criterio, &d.Orden, &d.Ponderacion, &d.NivelID, &d.Nivel,
			&d.Porcentaje, &d.Puntaje, &obs); err != nil {
			return mysqldb.Translate(err)
		}
		if obs.Valid {
			d.Observacion = &obs.String
		}
		e.Detalles = append(e.Detalles, d)
	}
	return mysqldb.Translate(rows.Err())
}

// canRead: quien ve todos los proyectos puede ver cualquier evaluación; el evaluador, las suyas.
func canRead(e *Evaluacion, p auth.Principal) bool {
	return p.Grants.Has(auth.PermProyectosVerTodos) || e.EvaluadorID == p.UserID
}

// Get devuelve una evaluación con sus detalles. 404 si no es visible para quien consulta.
func (s Service) Get(ctx context.Context, p auth.Principal, id int64) (*Evaluacion, error) {
	e, err := s.load(ctx, s.DB, id, false)
	if err != nil {
		return nil, err
	}
	if !canRead(e, p) {
		return nil, apperr.NotFound("La evaluación no existe.")
	}
	return e, nil
}

// ResumenProyecto son las evaluaciones de un proyecto y su puntaje.
type ResumenProyecto struct {
	ProyectoID   int64         `json:"proyecto_id"`
	Estatus      string        `json:"estatus"`
	PuntajeFinal *float64      `json:"puntaje_final"`
	Completadas  int           `json:"completadas"`
	EnProceso    int           `json:"en_proceso"`
	Items        []*Evaluacion `json:"items"`
}

// ListByProyecto devuelve las evaluaciones de un proyecto: todas para quien ve todos los
// proyectos; para un evaluador, solo las suyas y solo si tiene el proyecto asignado.
func (s Service) ListByProyecto(ctx context.Context, p auth.Principal, proyectoID int64) (*ResumenProyecto, error) {
	verTodos := p.Grants.Has(auth.PermProyectosVerTodos)
	var res ResumenProyecto
	var pf sql.NullFloat64
	q := `SELECT p.id, p.estatus, p.puntaje_final FROM proyectos p WHERE p.id = ? AND p.eliminado_en IS NULL`
	args := []any{proyectoID}
	if !verTodos {
		q += ` AND ` + coveredSQL
		args = append(args, p.UserID)
	}
	err := s.DB.QueryRowContext(ctx, q, args...).Scan(&res.ProyectoID, &res.Estatus, &pf)
	if err == sql.ErrNoRows {
		return nil, apperr.NotFound("El proyecto no existe.")
	}
	if err != nil {
		return nil, mysqldb.Translate(err)
	}
	if pf.Valid {
		res.PuntajeFinal = &pf.Float64
	}
	lq := `SELECT ` + evaluacionCols + evaluacionFrom + ` WHERE x.proyecto_id = ?`
	largs := []any{proyectoID}
	if !verTodos {
		lq += ` AND x.evaluador_id = ?`
		largs = append(largs, p.UserID)
	}
	rows, err := s.DB.QueryContext(ctx, lq+` ORDER BY FIELD(r.fase, 'preseleccion', 'final'), x.fecha_evaluacion, x.id`, largs...)
	if err != nil {
		return nil, mysqldb.Translate(err)
	}
	defer rows.Close()
	res.Items = []*Evaluacion{}
	for rows.Next() {
		e, err := scanEvaluacion(rows)
		if err != nil {
			return nil, mysqldb.Translate(err)
		}
		if e.Estado == EstCompletada {
			res.Completadas++
		} else {
			res.EnProceso++
		}
		res.Items = append(res.Items, e)
	}
	return &res, mysqldb.Translate(rows.Err())
}

// ProyectoAsignado es un proyecto que el evaluador tiene que evaluar, con sus evaluaciones.
type ProyectoAsignado struct {
	ProyectoID    int64         `json:"proyecto_id"`
	Nombre        string        `json:"nombre"`
	Estatus       string        `json:"estatus"`
	EventoID      int64         `json:"evento_id"`
	Evento        string        `json:"evento"`
	EventoEstado  string        `json:"evento_estado"`
	CarreraSiglas string        `json:"carrera_siglas"`
	Grupo         string        `json:"grupo"`
	Evaluaciones  []*Evaluacion `json:"evaluaciones"`
}

// FiltroAsignados filtra los proyectos asignados al evaluador.
type FiltroAsignados struct {
	EventoID *int64
	Estatus  string
}

// MisProyectos lista los proyectos que cubre alguna asignación del evaluador, con el estado
// de sus evaluaciones (Manual 9.1: "Proyectos asignados").
func (s Service) MisProyectos(ctx context.Context, p auth.Principal, f FiltroAsignados, pg httpx.Paging) ([]*ProyectoAsignado, int64, error) {
	where := []string{"p.eliminado_en IS NULL", "e.eliminado_en IS NULL", coveredSQL}
	args := []any{p.UserID}
	if f.EventoID != nil {
		where, args = append(where, "p.evento_id = ?"), append(args, *f.EventoID)
	}
	if f.Estatus != "" {
		where, args = append(where, "p.estatus = ?"), append(args, f.Estatus)
	}
	from := ` FROM proyectos p JOIN eventos e ON e.id = p.evento_id JOIN carreras c ON c.id = p.carrera_id
		JOIN grupos g ON g.id = p.grupo_id WHERE ` + strings.Join(where, " AND ")
	var total int64
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*)`+from, args...).Scan(&total); err != nil {
		return nil, 0, mysqldb.Translate(err)
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT p.id, p.nombre, p.estatus, p.evento_id, e.nombre, e.estado, c.siglas, g.nombre`+from+
		` ORDER BY e.fecha_inicio DESC, p.nombre, p.id LIMIT ? OFFSET ?`, append(args, pg.Limit, pg.Offset())...)
	if err != nil {
		return nil, 0, mysqldb.Translate(err)
	}
	var out []*ProyectoAsignado
	byID := map[int64]*ProyectoAsignado{}
	for rows.Next() {
		var a ProyectoAsignado
		if err := rows.Scan(&a.ProyectoID, &a.Nombre, &a.Estatus, &a.EventoID, &a.Evento, &a.EventoEstado,
			&a.CarreraSiglas, &a.Grupo); err != nil {
			rows.Close()
			return nil, 0, mysqldb.Translate(err)
		}
		a.Evaluaciones = []*Evaluacion{}
		out = append(out, &a)
		byID[a.ProyectoID] = &a
	}
	rows.Close()
	if len(out) == 0 {
		return out, total, nil
	}
	ids := make([]any, 0, len(out)+1)
	ids = append(ids, p.UserID)
	marks := make([]string, 0, len(out))
	for _, a := range out {
		ids = append(ids, a.ProyectoID)
		marks = append(marks, "?")
	}
	rows, err = s.DB.QueryContext(ctx, `SELECT `+evaluacionCols+evaluacionFrom+` WHERE x.evaluador_id = ? AND x.proyecto_id IN (`+
		strings.Join(marks, ",")+`) ORDER BY x.id`, ids...)
	if err != nil {
		return nil, 0, mysqldb.Translate(err)
	}
	defer rows.Close()
	for rows.Next() {
		e, err := scanEvaluacion(rows)
		if err != nil {
			return nil, 0, mysqldb.Translate(err)
		}
		if a := byID[e.ProyectoID]; a != nil {
			a.Evaluaciones = append(a.Evaluaciones, e)
		}
	}
	return out, total, mysqldb.Translate(rows.Err())
}

// ---------------------------------------------------------------- Captura

// IniciarInput elige la fase a evaluar (por defecto final).
type IniciarInput struct {
	Fase string `json:"fase"`
}

// proyectoInfo son los datos del proyecto que importan para evaluar.
type proyectoInfo struct {
	id, eventoID      int64
	nombre, estatus   string
	eventoEstado      string
	puntajeFinal      *float64
	asignado, visible bool
}

func loadProyecto(ctx context.Context, tx *sql.Tx, p auth.Principal, id int64) (*proyectoInfo, error) {
	var pi proyectoInfo
	var pf sql.NullFloat64
	err := tx.QueryRowContext(ctx, `SELECT p.id, p.evento_id, p.nombre, p.estatus, p.puntaje_final, e.estado, `+coveredSQL+`
		FROM proyectos p JOIN eventos e ON e.id = p.evento_id
		WHERE p.id = ? AND p.eliminado_en IS NULL AND e.eliminado_en IS NULL FOR UPDATE OF p`, p.UserID, id).
		Scan(&pi.id, &pi.eventoID, &pi.nombre, &pi.estatus, &pf, &pi.eventoEstado, &pi.asignado)
	if err == sql.ErrNoRows {
		return nil, apperr.NotFound("El proyecto no existe.")
	}
	if err != nil {
		return nil, err
	}
	if pf.Valid {
		pi.puntajeFinal = &pf.Float64
	}
	pi.visible = pi.asignado || p.Grants.Has(auth.PermProyectosVerTodos)
	return &pi, nil
}

func requireEventoEnCurso(estado string) error {
	if estado != eventos.EstEnCurso {
		return apperr.BusinessRule("El evento está " + estado + ": no se pueden capturar evaluaciones.")
	}
	return nil
}

// Iniciar abre (o retoma) la evaluación del evaluador para el proyecto en la fase indicada.
// Devuelve creada=false si ya existía.
func (s Service) Iniciar(ctx context.Context, p auth.Principal, proyectoID int64, in IniciarInput, meta audit.Meta) (*Evaluacion, bool, error) {
	v := validate.New()
	fase := strings.TrimSpace(in.Fase)
	if fase == "" {
		fase = rubricas.FaseFinal
	}
	v.OneOf("fase", fase, rubricas.FasePreseleccion, rubricas.FaseFinal)
	if err := v.Err(); err != nil {
		return nil, false, err
	}
	var out *Evaluacion
	creada := false
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		pi, err := loadProyecto(ctx, tx, p, proyectoID)
		if err != nil {
			return err
		}
		if !pi.visible {
			return apperr.NotFound("El proyecto no existe.")
		}
		if !pi.asignado {
			return apperr.Forbidden("No estás asignado como evaluador de este proyecto.")
		}
		if err := requireEventoEnCurso(pi.eventoEstado); err != nil {
			return err
		}
		var rubricaID int64
		var rubricaEstado string
		err = tx.QueryRowContext(ctx, `SELECT id, estado FROM rubricas WHERE evento_id = ? AND fase = ?`, pi.eventoID, fase).
			Scan(&rubricaID, &rubricaEstado)
		if err == sql.ErrNoRows || (err == nil && rubricaEstado == rubricas.EstBorrador) {
			return apperr.BusinessRule("El evento todavía no tiene una rúbrica publicada para la fase " + fase + ".")
		}
		if err != nil {
			return err
		}
		switch {
		case fase == rubricas.FaseFinal && pi.estatus != proyectos.StPreseleccionado && pi.estatus != proyectos.StEvaluado:
			return apperr.BusinessRule("El proyecto está " + pi.estatus + ": la evaluación final es solo para proyectos preseleccionados (RN-02).")
		case fase == rubricas.FasePreseleccion && pi.estatus != proyectos.StRegistrado && pi.estatus != proyectos.StPreseleccionado:
			return apperr.BusinessRule("El proyecto está " + pi.estatus + ": ya no se evalúa en la fase de preselección.")
		}

		var existente int64
		err = tx.QueryRowContext(ctx, `SELECT id FROM evaluaciones WHERE proyecto_id = ? AND evaluador_id = ? AND rubrica_id = ?`,
			proyectoID, p.UserID, rubricaID).Scan(&existente)
		switch {
		case err == nil:
			out, err = s.load(ctx, tx, existente, false)
			return err
		case err != sql.ErrNoRows:
			return err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO evaluaciones (proyecto_id, evento_id, evaluador_id, rubrica_id, estado)
			VALUES (?, ?, ?, ?, 'en_proceso')`, proyectoID, pi.eventoID, p.UserID, rubricaID)
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		creada = true
		if out, err = s.load(ctx, tx, id, false); err != nil {
			return err
		}
		return recordEvaluacion(ctx, tx, p, meta, "iniciar", out, nil, map[string]any{"fase": out.Fase, "estado": out.Estado})
	})
	return out, creada, err
}

// DetalleInput es la calificación de un criterio.
type DetalleInput struct {
	CriterioID  int64   `json:"criterio_id"`
	NivelID     int64   `json:"nivel_id"`
	Observacion *string `json:"observacion"`
}

// CapturaInput son las calificaciones a guardar. Se puede guardar por partes: solo cambian
// los criterios enviados. Observaciones (nil = no cambia) es el comentario general.
type CapturaInput struct {
	Detalles      []DetalleInput `json:"detalles"`
	Observaciones *string        `json:"observaciones"`
}

func validateCaptura(in CapturaInput) (CapturaInput, error) {
	v := validate.New()
	if len(in.Detalles) == 0 && in.Observaciones == nil {
		v.Add("detalles", "Envía al menos un criterio calificado o las observaciones.")
	}
	if len(in.Detalles) > rubricas.MaxCriterios {
		v.Add("detalles", fmt.Sprintf("Una rúbrica tiene como máximo %d criterios.", rubricas.MaxCriterios))
	}
	seen := map[int64]bool{}
	for i, d := range in.Detalles {
		f := fmt.Sprintf("detalles[%d]", i)
		v.Positive(f+".criterio_id", d.CriterioID)
		v.Positive(f+".nivel_id", d.NivelID)
		if seen[d.CriterioID] {
			v.Add(f+".criterio_id", "El criterio está repetido.")
		}
		seen[d.CriterioID] = true
		if d.Observacion != nil {
			t := v.Text(f+".observacion", *d.Observacion, false, 0, 2000)
			if t == "" {
				in.Detalles[i].Observacion = nil
			} else {
				in.Detalles[i].Observacion = &t
			}
		}
	}
	if in.Observaciones != nil {
		t := v.Text("observaciones", *in.Observaciones, false, 0, 5000)
		in.Observaciones = &t
	}
	return in, v.Err()
}

// requireOwnOpen exige que la evaluación sea del evaluador y siga en proceso.
func requireOwnOpen(e *Evaluacion, p auth.Principal) error {
	if e.EvaluadorID != p.UserID {
		if canRead(e, p) {
			return apperr.Forbidden("Solo el evaluador que la abrió puede modificar esta evaluación.")
		}
		return apperr.NotFound("La evaluación no existe.")
	}
	if e.Estado != EstEnProceso {
		return apperr.BusinessRule("La evaluación ya está completada: no se puede modificar.")
	}
	return nil
}

// Capturar guarda (o cambia) la calificación de uno o varios criterios. Los triggers
// calculan el puntaje de cada criterio y el total.
func (s Service) Capturar(ctx context.Context, p auth.Principal, id int64, in CapturaInput, meta audit.Meta) (*Evaluacion, error) {
	in, err := validateCaptura(in)
	if err != nil {
		return nil, err
	}
	var out *Evaluacion
	err = mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		before, err := s.load(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if err := requireOwnOpen(before, p); err != nil {
			return err
		}
		estado, err := eventoEstado(ctx, tx, before.EventoID, false)
		if err != nil {
			return err
		}
		if err := requireEventoEnCurso(estado); err != nil {
			return err
		}
		if err := checkNiveles(ctx, tx, before.RubricaID, in.Detalles); err != nil {
			return err
		}
		prev := map[int64]bool{}
		for _, d := range before.Detalles {
			prev[d.CriterioID] = true
		}
		for _, d := range in.Detalles {
			q := `INSERT INTO evaluacion_detalles (evaluacion_id, rubrica_id, criterio_id, nivel_desempeno_id, observacion)
				VALUES (?, ?, ?, ?, ?)`
			args := []any{id, before.RubricaID, d.CriterioID, d.NivelID, d.Observacion}
			if prev[d.CriterioID] {
				q = `UPDATE evaluacion_detalles SET nivel_desempeno_id = ?, observacion = ? WHERE evaluacion_id = ? AND criterio_id = ?`
				args = []any{d.NivelID, d.Observacion, id, d.CriterioID}
			}
			if _, err := tx.ExecContext(ctx, q, args...); err != nil {
				return err
			}
		}
		if in.Observaciones != nil {
			var obs any
			if *in.Observaciones != "" {
				obs = *in.Observaciones
			}
			if _, err := tx.ExecContext(ctx, `UPDATE evaluaciones SET observaciones = ? WHERE id = ?`, obs, id); err != nil {
				return err
			}
		}
		if out, err = s.load(ctx, tx, id, false); err != nil {
			return err
		}
		return recordEvaluacion(ctx, tx, p, meta, "capturar", out,
			map[string]any{"puntaje_obtenido": before.PuntajeObtenido, "detalles": detallesAudit(before.Detalles)},
			map[string]any{"puntaje_obtenido": out.PuntajeObtenido, "detalles": detallesAudit(out.Detalles)})
	})
	return out, err
}

// checkNiveles comprueba que cada criterio sea de la rúbrica y cada nivel de su criterio,
// con un mensaje por campo (trg_detalles_bi lo garantiza de todos modos).
func checkNiveles(ctx context.Context, tx *sql.Tx, rubricaID int64, ds []DetalleInput) error {
	if len(ds) == 0 {
		return nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT c.id, n.id FROM criterios_evaluacion c
		JOIN niveles_desempeno n ON n.criterio_id = c.id WHERE c.rubrica_id = ?`, rubricaID)
	if err != nil {
		return err
	}
	niveles := map[int64]map[int64]bool{}
	for rows.Next() {
		var c, n int64
		if err := rows.Scan(&c, &n); err != nil {
			rows.Close()
			return err
		}
		if niveles[c] == nil {
			niveles[c] = map[int64]bool{}
		}
		niveles[c][n] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	v := validate.New()
	for i, d := range ds {
		f := fmt.Sprintf("detalles[%d]", i)
		switch {
		case niveles[d.CriterioID] == nil:
			v.Add(f+".criterio_id", "El criterio no pertenece a la rúbrica de esta evaluación.")
		case !niveles[d.CriterioID][d.NivelID]:
			v.Add(f+".nivel_id", "El nivel no corresponde a ese criterio.")
		}
	}
	return v.Err()
}

// Completar cierra la evaluación (exige todos los criterios calificados). Si es de la fase
// final, recalcula el puntaje final del proyecto (promedio de sus evaluaciones finales
// completadas) y lo marca como evaluado.
func (s Service) Completar(ctx context.Context, p auth.Principal, id int64, meta audit.Meta) (*Evaluacion, error) {
	var out *Evaluacion
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		before, err := s.load(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if err := requireOwnOpen(before, p); err != nil {
			return err
		}
		estado, err := eventoEstado(ctx, tx, before.EventoID, false)
		if err != nil {
			return err
		}
		if err := requireEventoEnCurso(estado); err != nil {
			return err
		}
		if faltan, err := criteriosFaltantes(ctx, tx, before); err != nil {
			return err
		} else if len(faltan) > 0 {
			return apperr.BusinessRule(fmt.Sprintf("Faltan %d criterio(s) por calificar.", len(faltan))).
				WithDetails(map[string]any{"faltan": faltan})
		}
		if _, err := tx.ExecContext(ctx, `UPDATE evaluaciones SET estado = 'completada' WHERE id = ?`, id); err != nil {
			return err
		}
		if out, err = s.load(ctx, tx, id, false); err != nil {
			return err
		}
		if err := recordEvaluacion(ctx, tx, p, meta, "completar", out,
			map[string]any{"estado": before.Estado},
			map[string]any{"estado": out.Estado, "puntaje_obtenido": out.PuntajeObtenido}); err != nil {
			return err
		}
		if out.Fase == rubricas.FaseFinal {
			return s.recalcular(ctx, tx, p, meta, out.ProyectoID, out.RubricaID)
		}
		return nil
	})
	return out, err
}

func criteriosFaltantes(ctx context.Context, tx *sql.Tx, e *Evaluacion) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT c.nombre FROM criterios_evaluacion c
		WHERE c.rubrica_id = ? AND NOT EXISTS (SELECT 1 FROM evaluacion_detalles d WHERE d.evaluacion_id = ? AND d.criterio_id = c.id)
		ORDER BY c.orden`, e.RubricaID, e.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// recalcular guarda en el proyecto el promedio de sus evaluaciones finales completadas y lo
// pasa a evaluado. Las lecturas son con bloqueo (FOR SHARE) para ver lo último confirmado
// aunque otro evaluador haya completado su evaluación al mismo tiempo.
func (s Service) recalcular(ctx context.Context, tx *sql.Tx, p auth.Principal, meta audit.Meta, proyectoID, rubricaID int64) error {
	var estatus, eventoID = "", int64(0)
	var pf sql.NullFloat64
	if err := tx.QueryRowContext(ctx, `SELECT estatus, puntaje_final, evento_id FROM proyectos WHERE id = ? FOR UPDATE`, proyectoID).
		Scan(&estatus, &pf, &eventoID); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT puntaje_obtenido FROM evaluaciones
		WHERE proyecto_id = ? AND rubrica_id = ? AND estado = 'completada' FOR SHARE`, proyectoID, rubricaID)
	if err != nil {
		return err
	}
	var puntajes []float64
	for rows.Next() {
		var v float64
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return err
		}
		puntajes = append(puntajes, v)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	prom := Promedio(puntajes)
	before := map[string]any{"estatus": estatus, "puntaje_final": nil}
	if pf.Valid {
		before["puntaje_final"] = pf.Float64
	}
	action, after := "calificar", map[string]any{}
	if prom == nil {
		// Ya no queda ninguna evaluación final completada (se reabrió la única): el proyecto
		// vuelve a preseleccionado y sin puntaje, hasta que se complete de nuevo.
		if estatus != proyectos.StEvaluado {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE proyectos SET puntaje_final = NULL, estatus = 'preseleccionado' WHERE id = ?`, proyectoID); err != nil {
			return err
		}
		action = "descalificar"
		after = map[string]any{"estatus": proyectos.StPreseleccionado, "puntaje_final": nil, "evaluaciones_promediadas": 0}
	} else {
		if _, err := tx.ExecContext(ctx, `UPDATE proyectos SET puntaje_final = ?, estatus = 'evaluado' WHERE id = ?`, *prom, proyectoID); err != nil {
			return err
		}
		after = map[string]any{"estatus": proyectos.StEvaluado, "puntaje_final": *prom, "evaluaciones_promediadas": len(puntajes)}
	}
	_, err = audit.Insert(ctx, tx, audit.Event{
		Category: audit.CatProyecto, Action: action, Entity: "proyectos", EntityID: audit.Int64(proyectoID),
		Actor: p.Actor(), Meta: meta, Extra: map[string]any{"evento_id": eventoID, "proyecto_id": proyectoID},
		Before: before, After: after,
	})
	return err
}

// ReabrirInput explica por qué se reabre una evaluación (queda en la auditoría).
type ReabrirInput struct {
	Motivo string `json:"motivo"`
}

// Reabrir regresa una evaluación completada a en_proceso para corregirla. Lo puede hacer su
// evaluador o quien asigna evaluadores (coordinador). No se permite con los resultados del
// evento publicados. Si es de la fase final, el puntaje del proyecto se recalcula sin ella.
func (s Service) Reabrir(ctx context.Context, p auth.Principal, id int64, in ReabrirInput, meta audit.Meta) (*Evaluacion, error) {
	v := validate.New()
	motivo := v.Text("motivo", in.Motivo, true, 5, 500)
	if err := v.Err(); err != nil {
		return nil, err
	}
	var out *Evaluacion
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		before, err := s.load(ctx, tx, id, true)
		if err != nil {
			return err
		}
		propia := before.EvaluadorID == p.UserID
		if !propia && !p.Grants.Has(auth.PermEvaluadoresAsignar) {
			if canRead(before, p) {
				return apperr.Forbidden("Solo su evaluador o el coordinador pueden reabrir esta evaluación.")
			}
			return apperr.NotFound("La evaluación no existe.")
		}
		if before.Estado != EstCompletada {
			return apperr.BusinessRule("La evaluación no está completada.")
		}
		estado, err := eventoEstado(ctx, tx, before.EventoID, true)
		if err != nil {
			return err
		}
		if err := requireEventoEnCurso(estado); err != nil {
			return err
		}
		var publicados int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM resultados WHERE evento_id = ? AND publicado_en IS NOT NULL`,
			before.EventoID).Scan(&publicados); err != nil {
			return err
		}
		if publicados > 0 {
			return apperr.BusinessRule("Los resultados del evento ya están publicados: despublícalos antes de reabrir una evaluación.")
		}
		if _, err := tx.ExecContext(ctx, `UPDATE evaluaciones SET estado = 'en_proceso' WHERE id = ?`, id); err != nil {
			return err
		}
		if out, err = s.load(ctx, tx, id, false); err != nil {
			return err
		}
		if err := recordEvaluacion(ctx, tx, p, meta, "reabrir", out,
			map[string]any{"estado": before.Estado, "puntaje_obtenido": before.PuntajeObtenido},
			map[string]any{"estado": out.Estado, "motivo": motivo}); err != nil {
			return err
		}
		if out.Fase == rubricas.FaseFinal {
			return s.recalcular(ctx, tx, p, meta, out.ProyectoID, out.RubricaID)
		}
		return nil
	})
	return out, err
}

// ---------------------------------------------------------------- Auditoría

func detallesAudit(ds []Detalle) []map[string]any {
	out := make([]map[string]any, 0, len(ds))
	for _, d := range ds {
		out = append(out, map[string]any{"criterio_id": d.CriterioID, "nivel": d.Nivel, "puntaje": d.Puntaje})
	}
	return out
}

func recordEvaluacion(ctx context.Context, tx *sql.Tx, p auth.Principal, meta audit.Meta, action string, e *Evaluacion, before, after any) error {
	ev := audit.Event{Category: audit.CatEvaluacion, Action: action, Entity: "evaluaciones", EntityID: audit.Int64(e.ID),
		Actor: p.Actor(), Meta: meta,
		Extra: map[string]any{"evento_id": e.EventoID, "proyecto_id": e.ProyectoID, "rubrica_id": e.RubricaID, "fase": e.Fase}}
	if before != nil {
		ev.Before = before
	}
	if after != nil {
		ev.After = after
	}
	_, err := audit.Insert(ctx, tx, ev)
	return err
}
