package proyectos

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"sei-api/internal/apperr"
	"sei-api/internal/audit"
	"sei-api/internal/auth"
	"sei-api/internal/eventos"
	"sei-api/internal/httpx"
	"sei-api/internal/platform/mysqldb"
	"sei-api/internal/validate"
)

// Límites de un equipo.
const (
	MaxIntegrantes = 10
	MaxODS         = 17
)

// Service implementa los casos de uso de proyectos.
type Service struct {
	DB         *sql.DB
	Loc        *time.Location
	Now        func() time.Time
	Storage    Storage
	Requisitos Requisitos
}

func (s Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s Service) today() string { return eventos.Today(s.now(), s.Loc) }

// ---------------------------------------------------------------- Vistas

// Integrante es un miembro del equipo.
type Integrante struct {
	UsuarioID int64  `json:"usuario_id"`
	Nombre    string `json:"nombre"`
	Apellido  string `json:"apellido"`
	Matricula string `json:"matricula"`
	EsLider   bool   `json:"es_lider"`
}

// ODSRef es un ODS asociado.
type ODSRef struct {
	Numero int    `json:"numero"`
	Nombre string `json:"nombre"`
}

// Evidencia es un archivo del proyecto.
type Evidencia struct {
	ID          int64     `json:"id"`
	Nombre      string    `json:"nombre_archivo"`
	TipoMime    string    `json:"tipo_mime"`
	TamanoBytes *int64    `json:"tamano_bytes"`
	SHA256      *string   `json:"sha256"`
	FechaCarga  time.Time `json:"fecha_carga"`
	URL         string    `json:"url"` // ruta de descarga en la API
	relPath     string
}

// Proyecto es la vista completa de un proyecto (Manual 8.3).
type Proyecto struct {
	ID             int64        `json:"id"`
	Nombre         string       `json:"nombre"`
	Descripcion    string       `json:"descripcion"`
	Estatus        string       `json:"estatus"`
	PuntajeFinal   *float64     `json:"puntaje_final"`
	EventoID       int64        `json:"evento_id"`
	Evento         string       `json:"evento"`
	CarreraID      int64        `json:"carrera_id"`
	CarreraSiglas  string       `json:"carrera_siglas"`
	GrupoID        int64        `json:"grupo_id"`
	Grupo          string       `json:"grupo"`
	FechaRegistro  time.Time    `json:"fecha_registro"`
	Integrantes    []Integrante `json:"integrantes"`
	ODS            []ODSRef     `json:"ods"`
	Evidencias     []Evidencia  `json:"evidencias,omitempty"`
	Lider          *string      `json:"lider,omitempty"`
	NumIntegrantes int          `json:"num_integrantes"`
}

// Filtro del listado (Manual 8.2).
type Filtro struct {
	Q         string
	EventoID  *int64
	CarreraID *int64
	Estatus   string
	Orden     string // puntaje | fecha_registro | nombre (con "-" descendente)
	// Viewer limita el listado a los proyectos que puede ver ese usuario (sin el permiso
	// proyectos.ver_todos). nil = sin límite.
	Viewer *int64
}

// visibleSQL limita a los proyectos donde el usuario es integrante o evaluador asignado
// (al proyecto o a todo el evento). Recibe dos veces el id del usuario.
const visibleSQL = `(EXISTS (SELECT 1 FROM proyecto_estudiantes vx WHERE vx.proyecto_id = p.id AND vx.estudiante_id = ?)
	OR EXISTS (SELECT 1 FROM evaluador_asignaciones va WHERE va.evaluador_id = ? AND va.evento_id = p.evento_id
		AND (va.proyecto_id IS NULL OR va.proyecto_id = p.id)))`

// canView comprueba la visibilidad de un proyecto. Si no es visible responde 404, para no
// revelar que existe.
func (s Service) canView(ctx context.Context, projectID int64, viewer *int64) error {
	if viewer == nil {
		return nil
	}
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM proyectos p WHERE p.id = ? AND `+visibleSQL,
		projectID, *viewer, *viewer).Scan(&n)
	if err != nil {
		return mysqldb.Translate(err)
	}
	if n == 0 {
		return apperr.NotFound("El proyecto no existe.")
	}
	return nil
}

const proyectoCols = `p.id, p.nombre, p.descripcion, p.estatus, p.puntaje_final, p.evento_id, e.nombre,
	p.carrera_id, c.siglas, p.grupo_id, g.nombre, p.fecha_registro`

const proyectoFrom = ` FROM proyectos p
	JOIN eventos e ON e.id = p.evento_id
	JOIN carreras c ON c.id = p.carrera_id
	JOIN grupos g ON g.id = p.grupo_id`

func scanProyecto(row interface{ Scan(...any) error }) (*Proyecto, error) {
	var p Proyecto
	var pf sql.NullFloat64
	if err := row.Scan(&p.ID, &p.Nombre, &p.Descripcion, &p.Estatus, &pf, &p.EventoID, &p.Evento,
		&p.CarreraID, &p.CarreraSiglas, &p.GrupoID, &p.Grupo, &p.FechaRegistro); err != nil {
		return nil, err
	}
	if pf.Valid {
		p.PuntajeFinal = &pf.Float64
	}
	p.FechaRegistro = p.FechaRegistro.UTC()
	p.Integrantes, p.ODS = []Integrante{}, []ODSRef{}
	return &p, nil
}

type querier interface {
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
}

func (s Service) load(ctx context.Context, q querier, id int64, lock bool) (*Proyecto, error) {
	sqlq := `SELECT ` + proyectoCols + proyectoFrom + ` WHERE p.id = ? AND p.eliminado_en IS NULL`
	if lock {
		sqlq += ` FOR UPDATE`
	}
	p, err := scanProyecto(q.QueryRowContext(ctx, sqlq, id))
	if err == sql.ErrNoRows {
		return nil, apperr.NotFound("El proyecto no existe.")
	}
	if err != nil {
		return nil, mysqldb.Translate(err)
	}
	if err := s.loadDetails(ctx, q, p); err != nil {
		return nil, err
	}
	return p, nil
}

func (s Service) loadDetails(ctx context.Context, q querier, p *Proyecto) error {
	rows, err := q.QueryContext(ctx, `SELECT u.id, u.nombre, u.apellido, es.matricula, pe.es_lider
		FROM proyecto_estudiantes pe JOIN usuarios u ON u.id = pe.estudiante_id
		JOIN estudiantes es ON es.usuario_id = pe.estudiante_id
		WHERE pe.proyecto_id = ? ORDER BY pe.es_lider DESC, u.apellido, u.nombre`, p.ID)
	if err != nil {
		return mysqldb.Translate(err)
	}
	for rows.Next() {
		var i Integrante
		if err := rows.Scan(&i.UsuarioID, &i.Nombre, &i.Apellido, &i.Matricula, &i.EsLider); err != nil {
			rows.Close()
			return mysqldb.Translate(err)
		}
		p.Integrantes = append(p.Integrantes, i)
		if i.EsLider {
			n := i.Nombre + " " + i.Apellido
			p.Lider = &n
		}
	}
	rows.Close()
	p.NumIntegrantes = len(p.Integrantes)

	rows, err = q.QueryContext(ctx, `SELECT o.numero, o.nombre FROM proyecto_ods po JOIN ods o ON o.id = po.ods_id
		WHERE po.proyecto_id = ? ORDER BY o.numero`, p.ID)
	if err != nil {
		return mysqldb.Translate(err)
	}
	for rows.Next() {
		var o ODSRef
		if err := rows.Scan(&o.Numero, &o.Nombre); err != nil {
			rows.Close()
			return mysqldb.Translate(err)
		}
		p.ODS = append(p.ODS, o)
	}
	rows.Close()

	ev, err := s.listEvidencias(ctx, q, p.ID)
	if err != nil {
		return err
	}
	p.Evidencias = ev
	return nil
}

func (s Service) listEvidencias(ctx context.Context, q querier, projectID int64) ([]Evidencia, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, nombre_archivo, url_archivo, tipo_mime, tamano_bytes, sha256, fecha_carga
		FROM proyecto_evidencias WHERE proyecto_id = ? ORDER BY fecha_carga, id`, projectID)
	if err != nil {
		return nil, mysqldb.Translate(err)
	}
	defer rows.Close()
	out := []Evidencia{}
	for rows.Next() {
		var e Evidencia
		var size sql.NullInt64
		var sha sql.NullString
		if err := rows.Scan(&e.ID, &e.Nombre, &e.relPath, &e.TipoMime, &size, &sha, &e.FechaCarga); err != nil {
			return nil, mysqldb.Translate(err)
		}
		if size.Valid {
			e.TamanoBytes = &size.Int64
		}
		if sha.Valid {
			e.SHA256 = &sha.String
		}
		e.FechaCarga = e.FechaCarga.UTC()
		e.URL = fmt.Sprintf("/api/v1/evidencias/%d/archivo", e.ID)
		out = append(out, e)
	}
	return out, mysqldb.Translate(rows.Err())
}

// Get devuelve el detalle de un proyecto. viewer != nil limita a los proyectos visibles.
func (s Service) Get(ctx context.Context, id int64, viewer *int64) (*Proyecto, error) {
	if err := s.canView(ctx, id, viewer); err != nil {
		return nil, err
	}
	return s.load(ctx, s.DB, id, false)
}

// List lista proyectos con filtros y orden (Manual 8.2). La búsqueda también encuentra
// proyectos por el nombre o la matrícula de sus integrantes.
func (s Service) List(ctx context.Context, f Filtro, pg httpx.Paging) ([]*Proyecto, int64, error) {
	where := []string{"p.eliminado_en IS NULL", "e.eliminado_en IS NULL"}
	var args []any
	if q := strings.TrimSpace(f.Q); q != "" {
		like := httpx.LikePattern(q)
		where = append(where, `(p.nombre LIKE ? OR EXISTS (SELECT 1 FROM proyecto_estudiantes pe
			JOIN usuarios u ON u.id = pe.estudiante_id JOIN estudiantes es ON es.usuario_id = u.id
			WHERE pe.proyecto_id = p.id AND (CONCAT(u.nombre, ' ', u.apellido) LIKE ? OR es.matricula LIKE ?)))`)
		args = append(args, like, like, like)
	}
	if f.EventoID != nil {
		where, args = append(where, "p.evento_id = ?"), append(args, *f.EventoID)
	}
	if f.CarreraID != nil {
		where, args = append(where, "p.carrera_id = ?"), append(args, *f.CarreraID)
	}
	if f.Estatus != "" {
		where, args = append(where, "p.estatus = ?"), append(args, f.Estatus)
	}
	if f.Viewer != nil {
		where, args = append(where, visibleSQL), append(args, *f.Viewer, *f.Viewer)
	}
	w := " WHERE " + strings.Join(where, " AND ")
	order := map[string]string{
		"puntaje": "p.puntaje_final IS NULL, p.puntaje_final ASC", "-puntaje": "p.puntaje_final IS NULL, p.puntaje_final DESC",
		"fecha_registro": "p.fecha_registro ASC", "-fecha_registro": "p.fecha_registro DESC",
		"nombre": "p.nombre ASC", "-nombre": "p.nombre DESC",
	}[f.Orden]
	if order == "" {
		order = "p.fecha_registro DESC"
	}

	var total int64
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*)`+proyectoFrom+w, args...).Scan(&total); err != nil {
		return nil, 0, mysqldb.Translate(err)
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+proyectoCols+proyectoFrom+w+` ORDER BY `+order+`, p.id DESC LIMIT ? OFFSET ?`,
		append(args, pg.Limit, pg.Offset())...)
	if err != nil {
		return nil, 0, mysqldb.Translate(err)
	}
	var out []*Proyecto
	for rows.Next() {
		p, err := scanProyecto(rows)
		if err != nil {
			rows.Close()
			return nil, 0, mysqldb.Translate(err)
		}
		out = append(out, p)
	}
	rows.Close()
	// Detalle ligero por proyecto (integrantes y ODS) para las tarjetas del listado.
	for _, p := range out {
		if err := s.loadDetails(ctx, s.DB, p); err != nil {
			return nil, 0, err
		}
		p.Evidencias = nil
	}
	return out, total, nil
}

// ---------------------------------------------------------------- Registro y edición

// IntegranteInput es un miembro al registrar o reemplazar el equipo.
type IntegranteInput struct {
	EstudianteID int64 `json:"estudiante_id"`
	EsLider      bool  `json:"es_lider"`
}

// CreateInput son los datos de registro (Manual 8.4).
type CreateInput struct {
	Nombre      string            `json:"nombre"`
	Descripcion string            `json:"descripcion"`
	GrupoID     int64             `json:"grupo_id"`
	Integrantes []IntegranteInput `json:"integrantes"`
	ODS         []int             `json:"ods"`
}

// UpdateInput son los cambios de datos generales.
type UpdateInput struct {
	Nombre      *string `json:"nombre"`
	Descripcion *string `json:"descripcion"`
	GrupoID     *int64  `json:"grupo_id"`
}

func validateTeam(v validate.Errors, team []IntegranteInput) {
	if len(team) == 0 {
		v.Add("integrantes", "El equipo debe tener al menos un integrante.")
		return
	}
	if len(team) > MaxIntegrantes {
		v.Add("integrantes", fmt.Sprintf("El equipo no puede tener más de %d integrantes.", MaxIntegrantes))
	}
	seen, leaders := map[int64]bool{}, 0
	for _, m := range team {
		if m.EstudianteID < 1 {
			v.Add("integrantes", "Cada integrante necesita un estudiante_id válido.")
		}
		if seen[m.EstudianteID] {
			v.Add("integrantes", "Hay estudiantes repetidos.")
		}
		seen[m.EstudianteID] = true
		if m.EsLider {
			leaders++
		}
	}
	if leaders != 1 {
		v.Add("integrantes", "Debe haber exactamente un líder de equipo.")
	}
}

func validateODS(v validate.Errors, ods []int) []int {
	out := []int{}
	for _, n := range ods {
		if n < 1 || n > 17 {
			v.Add("ods", "Los ODS van del 1 al 17.")
			continue
		}
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

// eventInfo son los datos del evento que importan para registrar.
type eventInfo struct {
	estado, inicioRegistro, limiteRegistro string
}

func (s Service) eventForRegistration(ctx context.Context, tx *sql.Tx, eventoID int64) (eventInfo, error) {
	var ev eventInfo
	err := tx.QueryRowContext(ctx, `SELECT estado, DATE_FORMAT(inicio_registro, '%Y-%m-%d'), DATE_FORMAT(limite_registro, '%Y-%m-%d')
		FROM eventos WHERE id = ? AND eliminado_en IS NULL FOR UPDATE`, eventoID).
		Scan(&ev.estado, &ev.inicioRegistro, &ev.limiteRegistro)
	if err == sql.ErrNoRows {
		return ev, apperr.NotFound("El evento no existe.")
	}
	return ev, err
}

// requireEventActive exige que el evento del proyecto esté en curso (los proyectos de
// eventos concluidos o cancelados quedan congelados como historial).
func (s Service) requireEventActive(ctx context.Context, tx *sql.Tx, eventoID int64) error {
	ev, err := s.eventForRegistration(ctx, tx, eventoID)
	if err != nil {
		return err
	}
	if ev.estado != eventos.EstEnCurso {
		return apperr.BusinessRule("El evento está " + ev.estado + ": sus proyectos ya no se pueden modificar.")
	}
	return nil
}

// requireOpen exige que el registro del evento esté abierto hoy (RN-15).
func (s Service) requireOpen(ev eventInfo) error {
	if !eventos.RegistrationOpen(ev.estado, ev.inicioRegistro, ev.limiteRegistro, s.today()) {
		if ev.estado != eventos.EstEnCurso {
			return apperr.BusinessRule("El evento no está en curso (está " + ev.estado + "): no admite registros ni cambios de proyectos.")
		}
		return apperr.BusinessRule(fmt.Sprintf("El periodo de registro es del %s al %s: fuera de esas fechas no se pueden registrar ni modificar proyectos.",
			ev.inicioRegistro, ev.limiteRegistro))
	}
	return nil
}

// requireEditable exige que el proyecto siga en "registrado" y que el registro esté abierto.
func (s Service) requireEditable(ctx context.Context, tx *sql.Tx, p *Proyecto) error {
	if p.Estatus != StRegistrado {
		return apperr.BusinessRule("El proyecto ya está " + p.Estatus + ": su contenido no se puede modificar.")
	}
	ev, err := s.eventForRegistration(ctx, tx, p.EventoID)
	if err != nil {
		return err
	}
	return s.requireOpen(ev)
}

// checkStudents comprueba que todos sean estudiantes activos del grupo, con mensajes claros
// (el trigger de MySQL lo garantiza de todos modos).
func checkStudents(ctx context.Context, tx *sql.Tx, grupoID int64, team []IntegranteInput) error {
	for _, m := range team {
		var g int64
		var activo bool
		var nombre string
		err := tx.QueryRowContext(ctx, `SELECT es.grupo_id, u.activo, CONCAT(u.nombre, ' ', u.apellido)
			FROM estudiantes es JOIN usuarios u ON u.id = es.usuario_id WHERE es.usuario_id = ?`, m.EstudianteID).
			Scan(&g, &activo, &nombre)
		if err == sql.ErrNoRows {
			return apperr.Validation("Revisa los integrantes.").WithDetails(map[string]string{
				"integrantes": fmt.Sprintf("El usuario %d no es un estudiante registrado.", m.EstudianteID)})
		}
		if err != nil {
			return err
		}
		if !activo {
			return apperr.Validation("Revisa los integrantes.").WithDetails(map[string]string{
				"integrantes": nombre + " tiene la cuenta desactivada."})
		}
		if g != grupoID {
			return apperr.Validation("Revisa los integrantes.").WithDetails(map[string]string{
				"integrantes": nombre + " no pertenece al grupo del proyecto."})
		}
	}
	return nil
}

// insertTeam agrega los integrantes. evento_id también lo copia el trigger
// trg_proyecto_estudiantes_bi; se envía explícito porque la columna es NOT NULL.
func insertTeam(ctx context.Context, tx *sql.Tx, projectID, eventoID int64, team []IntegranteInput) error {
	for _, m := range team {
		if _, err := tx.ExecContext(ctx, `INSERT INTO proyecto_estudiantes (proyecto_id, evento_id, estudiante_id, es_lider) VALUES (?, ?, ?, ?)`,
			projectID, eventoID, m.EstudianteID, m.EsLider); err != nil {
			return validate.Conflict(mysqldb.Translate(err), map[string][2]string{
				"uq_estudiante_evento": {"integrantes", "Uno de los estudiantes ya participa en otro proyecto de este evento."},
			})
		}
	}
	return nil
}

func insertODS(ctx context.Context, tx *sql.Tx, projectID int64, ods []int) error {
	for _, n := range ods {
		if _, err := tx.ExecContext(ctx, `INSERT INTO proyecto_ods (proyecto_id, ods_id) SELECT ?, id FROM ods WHERE numero = ?`,
			projectID, n); err != nil {
			return err
		}
	}
	return nil
}

// grupoCarrera devuelve la carrera del grupo (el proyecto la toma del grupo, D4).
func grupoCarrera(ctx context.Context, tx *sql.Tx, grupoID int64) (int64, error) {
	var carrera int64
	var activo bool
	err := tx.QueryRowContext(ctx, `SELECT carrera_id, activo FROM grupos WHERE id = ?`, grupoID).Scan(&carrera, &activo)
	if err == sql.ErrNoRows || (err == nil && !activo) {
		msg := "El grupo no existe."
		if err == nil {
			msg = "El grupo está desactivado."
		}
		return 0, apperr.Validation("Revisa los campos marcados.").WithDetails(map[string]string{"grupo_id": msg})
	}
	return carrera, err
}

// Create registra un proyecto con su equipo y sus ODS en una sola transacción (Manual 8.4).
func (s Service) Create(ctx context.Context, p auth.Principal, eventoID int64, in CreateInput, meta audit.Meta) (*Proyecto, error) {
	v := validate.New()
	in.Nombre = v.Text("nombre", in.Nombre, true, 3, 150)
	in.Descripcion = v.Text("descripcion", in.Descripcion, true, 10, 10000)
	v.Positive("grupo_id", in.GrupoID)
	validateTeam(v, in.Integrantes)
	in.ODS = validateODS(v, in.ODS)
	if err := v.Err(); err != nil {
		return nil, err
	}

	var out *Proyecto
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		ev, err := s.eventForRegistration(ctx, tx, eventoID)
		if err != nil {
			return err
		}
		if err := s.requireOpen(ev); err != nil {
			return err
		}
		carrera, err := grupoCarrera(ctx, tx, in.GrupoID)
		if err != nil {
			return err
		}
		if err := checkStudents(ctx, tx, in.GrupoID, in.Integrantes); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO proyectos (nombre, descripcion, carrera_id, grupo_id, evento_id)
			VALUES (?, ?, ?, ?, ?)`, in.Nombre, in.Descripcion, carrera, in.GrupoID, eventoID)
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		if err := insertTeam(ctx, tx, id, eventoID, in.Integrantes); err != nil {
			return err
		}
		if err := insertODS(ctx, tx, id, in.ODS); err != nil {
			return err
		}
		if out, err = s.load(ctx, tx, id, false); err != nil {
			return err
		}
		return s.record(ctx, tx, p, meta, "registrar", out, nil, out)
	})
	return out, err
}

// Update edita nombre, descripción o grupo. Cambiar de grupo exige quitar antes a los
// integrantes (deben ser del grupo del proyecto; lo impide también un trigger).
func (s Service) Update(ctx context.Context, p auth.Principal, id int64, in UpdateInput, meta audit.Meta) (*Proyecto, error) {
	v := validate.New()
	in.Nombre = v.OptText("nombre", in.Nombre, 3, 150)
	in.Descripcion = v.OptText("descripcion", in.Descripcion, 10, 10000)
	if in.GrupoID != nil {
		v.Positive("grupo_id", *in.GrupoID)
	}
	if in == (UpdateInput{}) {
		v.Add("_", "No se envió ningún campo para actualizar.")
	}
	if err := v.Err(); err != nil {
		return nil, err
	}
	var out *Proyecto
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		before, err := s.load(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if err := s.requireEditable(ctx, tx, before); err != nil {
			return err
		}
		set, args := []string{}, []any{}
		if in.Nombre != nil {
			set, args = append(set, "nombre = ?"), append(args, *in.Nombre)
		}
		if in.Descripcion != nil {
			set, args = append(set, "descripcion = ?"), append(args, *in.Descripcion)
		}
		if in.GrupoID != nil && *in.GrupoID != before.GrupoID {
			if len(before.Integrantes) > 0 {
				return apperr.BusinessRule("El proyecto tiene integrantes: quítalos antes de cambiar de grupo.")
			}
			carrera, err := grupoCarrera(ctx, tx, *in.GrupoID)
			if err != nil {
				return err
			}
			set, args = append(set, "grupo_id = ?", "carrera_id = ?"), append(args, *in.GrupoID, carrera)
		}
		if len(set) > 0 {
			if _, err := tx.ExecContext(ctx, `UPDATE proyectos SET `+strings.Join(set, ", ")+` WHERE id = ?`, append(args, id)...); err != nil {
				return err
			}
		}
		if out, err = s.load(ctx, tx, id, false); err != nil {
			return err
		}
		return s.record(ctx, tx, p, meta, "actualizar", out, summary(before), summary(out))
	})
	return out, err
}

// SetIntegrantes reemplaza el equipo completo.
func (s Service) SetIntegrantes(ctx context.Context, p auth.Principal, id int64, team []IntegranteInput, meta audit.Meta) (*Proyecto, error) {
	v := validate.New()
	validateTeam(v, team)
	if err := v.Err(); err != nil {
		return nil, err
	}
	var out *Proyecto
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		before, err := s.load(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if err := s.requireEditable(ctx, tx, before); err != nil {
			return err
		}
		if err := checkStudents(ctx, tx, before.GrupoID, team); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM proyecto_estudiantes WHERE proyecto_id = ?`, id); err != nil {
			return err
		}
		if err := insertTeam(ctx, tx, id, before.EventoID, team); err != nil {
			return err
		}
		if out, err = s.load(ctx, tx, id, false); err != nil {
			return err
		}
		return s.record(ctx, tx, p, meta, "cambiar_integrantes", out,
			map[string]any{"integrantes": before.Integrantes}, map[string]any{"integrantes": out.Integrantes})
	})
	return out, err
}

// SetODS reemplaza los ODS del proyecto.
func (s Service) SetODS(ctx context.Context, p auth.Principal, id int64, ods []int, meta audit.Meta) (*Proyecto, error) {
	v := validate.New()
	ods = validateODS(v, ods)
	if err := v.Err(); err != nil {
		return nil, err
	}
	var out *Proyecto
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		before, err := s.load(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if err := s.requireEditable(ctx, tx, before); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM proyecto_ods WHERE proyecto_id = ?`, id); err != nil {
			return err
		}
		if err := insertODS(ctx, tx, id, ods); err != nil {
			return err
		}
		if out, err = s.load(ctx, tx, id, false); err != nil {
			return err
		}
		return s.record(ctx, tx, p, meta, "cambiar_ods", out, map[string]any{"ods": before.ODS}, map[string]any{"ods": out.ODS})
	})
	return out, err
}

// Delete elimina un proyecto (borrado lógico, Manual 12.4). No se puede si ya tiene
// evaluaciones. Sus integrantes quedan libres para otro proyecto del evento; quiénes
// eran queda en la auditoría.
func (s Service) Delete(ctx context.Context, p auth.Principal, id int64, meta audit.Meta) error {
	return mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		before, err := s.load(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if err := s.requireEventActive(ctx, tx, before.EventoID); err != nil {
			return err
		}
		var evals int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM evaluaciones WHERE proyecto_id = ?`, id).Scan(&evals); err != nil {
			return err
		}
		if evals > 0 {
			return apperr.BusinessRule(fmt.Sprintf("El proyecto tiene %d evaluación(es): no se puede eliminar.", evals))
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM proyecto_estudiantes WHERE proyecto_id = ?`, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE proyectos SET eliminado_en = UTC_TIMESTAMP() WHERE id = ?`, id); err != nil {
			return err
		}
		return s.record(ctx, tx, p, meta, "eliminar", before, before, nil)
	})
}

// ---------------------------------------------------------------- Estatus y preselección

// SetEstatus cambia el estatus a mano (Manual 12.4). Para preseleccionar se exigen los
// requisitos mínimos (RN-02); para descartar, un motivo.
func (s Service) SetEstatus(ctx context.Context, p auth.Principal, id int64, estatus, motivo string, meta audit.Meta) (*Proyecto, error) {
	v := validate.New()
	estatus = strings.TrimSpace(estatus)
	v.OneOf("estatus", estatus, StRegistrado, StPreseleccionado, StDescartado)
	motivo = v.Text("motivo", motivo, estatus == StDescartado, 5, 500)
	if err := v.Err(); err != nil {
		return nil, err
	}
	var out *Proyecto
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		before, err := s.load(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if err := s.requireEventActive(ctx, tx, before.EventoID); err != nil {
			return err
		}
		if !CanSetStatus(before.Estatus, estatus) {
			return apperr.BusinessRule("No se puede cambiar el estatus de " + before.Estatus + " a " + estatus + ".")
		}
		var evals int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM evaluaciones WHERE proyecto_id = ?`, id).Scan(&evals); err != nil {
			return err
		}
		if evals > 0 {
			return apperr.BusinessRule("El proyecto ya tiene evaluaciones: su estatus no se puede cambiar a mano.")
		}
		if estatus == StPreseleccionado {
			snap, err := s.snapshot(ctx, tx, before)
			if err != nil {
				return err
			}
			if faltan := s.Requisitos.Check(snap); len(faltan) > 0 {
				return apperr.BusinessRule("El proyecto no cumple los requisitos mínimos para preseleccionarse (RN-02).").
					WithDetails(map[string]any{"faltan": faltan})
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE proyectos SET estatus = ? WHERE id = ?`, estatus, id); err != nil {
			return err
		}
		if out, err = s.load(ctx, tx, id, false); err != nil {
			return err
		}
		after := map[string]any{"estatus": estatus}
		if motivo != "" {
			after["motivo"] = motivo
		}
		return s.record(ctx, tx, p, meta, "cambiar_estatus", out, map[string]any{"estatus": before.Estatus}, after)
	})
	return out, err
}

// ResultadoPreseleccion es el resultado del filtro para un proyecto.
type ResultadoPreseleccion struct {
	ID      int64    `json:"id"`
	Nombre  string   `json:"nombre"`
	Estatus string   `json:"estatus"`
	Faltan  []string `json:"faltan,omitempty"`
}

// Preseleccion es la respuesta del filtro automático.
type Preseleccion struct {
	EventoID         int64                   `json:"evento_id"`
	Simulacion       bool                    `json:"simulacion"`
	Revisados        int                     `json:"revisados"`
	Preseleccionados []ResultadoPreseleccion `json:"preseleccionados"`
	Descartados      []ResultadoPreseleccion `json:"descartados"`
	Requisitos       map[string]any          `json:"requisitos"`
	Aviso            string                  `json:"aviso,omitempty"`
}

// Preseleccionar aplica el filtro automático de requisitos mínimos (RN-02) a los proyectos
// "registrado" del evento: los que cumplen pasan a preseleccionado; los demás se descartan
// con el motivo. Con simular=true solo informa, sin cambiar nada.
func (s Service) Preseleccionar(ctx context.Context, p auth.Principal, eventoID int64, simular bool, meta audit.Meta) (*Preseleccion, error) {
	res := &Preseleccion{EventoID: eventoID, Simulacion: simular,
		Preseleccionados: []ResultadoPreseleccion{}, Descartados: []ResultadoPreseleccion{},
		Requisitos: map[string]any{
			"descripcion_minima": s.Requisitos.MinDescripcion, "requiere_lider": true,
			"requiere_ods": true, "requiere_evidencia": s.Requisitos.RequireEvidence,
			"registro_en_periodo": true,
		}}
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		ev, err := s.eventForRegistration(ctx, tx, eventoID)
		if err != nil {
			return err
		}
		if ev.estado != eventos.EstEnCurso {
			return apperr.BusinessRule("La preselección solo se hace en eventos en curso (el evento está " + ev.estado + ").")
		}
		if eventos.RegistrationOpen(ev.estado, ev.inicioRegistro, ev.limiteRegistro, s.today()) {
			res.Aviso = "El registro sigue abierto hasta el " + ev.limiteRegistro +
				": los proyectos que se registren después quedarán pendientes de preselección."
		}
		rows, err := tx.QueryContext(ctx, `SELECT p.id FROM proyectos p WHERE p.evento_id = ? AND p.estatus = 'registrado'
			AND p.eliminado_en IS NULL ORDER BY p.id FOR UPDATE`, eventoID)
		if err != nil {
			return err
		}
		var ids []int64
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, id)
		}
		rows.Close()

		for _, id := range ids {
			pr, err := s.load(ctx, tx, id, false)
			if err != nil {
				return err
			}
			snap, err := s.snapshot(ctx, tx, pr)
			if err != nil {
				return err
			}
			r := ResultadoPreseleccion{ID: pr.ID, Nombre: pr.Nombre, Faltan: s.Requisitos.Check(snap)}
			if len(r.Faltan) == 0 {
				r.Estatus = StPreseleccionado
				res.Preseleccionados = append(res.Preseleccionados, r)
			} else {
				r.Estatus = StDescartado
				res.Descartados = append(res.Descartados, r)
			}
			if simular {
				continue
			}
			if _, err := tx.ExecContext(ctx, `UPDATE proyectos SET estatus = ? WHERE id = ?`, r.Estatus, id); err != nil {
				return err
			}
			after := map[string]any{"estatus": r.Estatus, "motivo": "Preselección automática (RN-02)"}
			if len(r.Faltan) > 0 {
				after["faltan"] = r.Faltan
			}
			if err := s.record(ctx, tx, p, meta, "preseleccion_automatica", pr, map[string]any{"estatus": StRegistrado}, after); err != nil {
				return err
			}
		}
		res.Revisados = len(ids)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

func (s Service) snapshot(ctx context.Context, tx *sql.Tx, p *Proyecto) (Snapshot, error) {
	var ini, lim string
	if err := tx.QueryRowContext(ctx, `SELECT DATE_FORMAT(inicio_registro, '%Y-%m-%d'), DATE_FORMAT(limite_registro, '%Y-%m-%d')
		FROM eventos WHERE id = ?`, p.EventoID).Scan(&ini, &lim); err != nil {
		return Snapshot{}, err
	}
	return Snapshot{
		Descripcion: p.Descripcion, Integrantes: len(p.Integrantes), TieneLider: p.Lider != nil,
		ODS: len(p.ODS), Evidencias: len(p.Evidencias),
		FechaRegistro:  p.FechaRegistro.In(s.Loc).Format(eventos.DateLayout),
		InicioRegistro: ini, LimiteRegistro: lim,
	}, nil
}

// ---------------------------------------------------------------- Evidencias

// AddEvidencia guarda un archivo y lo registra. Si el registro en la base falla, el archivo
// se borra: nunca queda un archivo sin registro ni un registro sin archivo.
func (s Service) AddEvidencia(ctx context.Context, p auth.Principal, projectID int64, fileName string, r io.Reader, meta audit.Meta) (*Evidencia, error) {
	// Verificación previa barata, para no guardar archivos de proyectos que no los aceptan.
	if err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		pr, err := s.load(ctx, tx, projectID, false)
		if err != nil {
			return err
		}
		return s.requireEditable(ctx, tx, pr)
	}); err != nil {
		return nil, err
	}

	saved, err := s.Storage.Save(projectID, fileName, r)
	if err != nil {
		return nil, err
	}
	var out *Evidencia
	err = mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		pr, err := s.load(ctx, tx, projectID, true)
		if err != nil {
			return err
		}
		if err := s.requireEditable(ctx, tx, pr); err != nil {
			return err
		}
		for _, e := range pr.Evidencias {
			if e.SHA256 != nil && *e.SHA256 == saved.SHA256 {
				return apperr.Conflict("Ese archivo ya está entre las evidencias del proyecto (" + e.Nombre + ").")
			}
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO proyecto_evidencias
			(proyecto_id, nombre_archivo, url_archivo, tipo_mime, tamano_bytes, sha256, subido_por)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, projectID, CleanFileName(fileName), saved.RelPath, saved.Mime,
			saved.Size, saved.SHA256, p.UserID)
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		list, err := s.listEvidencias(ctx, tx, projectID)
		if err != nil {
			return err
		}
		for i := range list {
			if list[i].ID == id {
				out = &list[i]
			}
		}
		return s.record(ctx, tx, p, meta, "agregar_evidencia", pr, nil, out)
	})
	if err != nil {
		_ = s.Storage.Remove(saved.RelPath)
		return nil, err
	}
	return out, nil
}

// EvidenciaFile devuelve los datos y la ruta del archivo de una evidencia.
func (s Service) EvidenciaFile(ctx context.Context, id int64, viewer *int64) (*Evidencia, error) {
	var e Evidencia
	var projectID int64
	err := s.DB.QueryRowContext(ctx, `SELECT ev.id, ev.proyecto_id, ev.nombre_archivo, ev.url_archivo, ev.tipo_mime, ev.fecha_carga
		FROM proyecto_evidencias ev JOIN proyectos p ON p.id = ev.proyecto_id
		WHERE ev.id = ? AND p.eliminado_en IS NULL`, id).
		Scan(&e.ID, &projectID, &e.Nombre, &e.relPath, &e.TipoMime, &e.FechaCarga)
	if err == sql.ErrNoRows {
		return nil, apperr.NotFound("La evidencia no existe.")
	}
	if err != nil {
		return nil, mysqldb.Translate(err)
	}
	if err := s.canView(ctx, projectID, viewer); err != nil {
		return nil, apperr.NotFound("La evidencia no existe.")
	}
	return &e, nil
}

// RelPath expone la ruta relativa para la descarga.
func (e *Evidencia) RelPath() string { return e.relPath }

// DeleteEvidencia borra una evidencia (registro y archivo).
func (s Service) DeleteEvidencia(ctx context.Context, p auth.Principal, id int64, meta audit.Meta) error {
	var rel string
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		var projectID int64
		err := tx.QueryRowContext(ctx, `SELECT proyecto_id, url_archivo FROM proyecto_evidencias WHERE id = ? FOR UPDATE`, id).
			Scan(&projectID, &rel)
		if err == sql.ErrNoRows {
			return apperr.NotFound("La evidencia no existe.")
		}
		if err != nil {
			return err
		}
		pr, err := s.load(ctx, tx, projectID, true)
		if err != nil {
			return err
		}
		if err := s.requireEditable(ctx, tx, pr); err != nil {
			return err
		}
		var before *Evidencia
		for i := range pr.Evidencias {
			if pr.Evidencias[i].ID == id {
				before = &pr.Evidencias[i]
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM proyecto_evidencias WHERE id = ?`, id); err != nil {
			return err
		}
		return s.record(ctx, tx, p, meta, "eliminar_evidencia", pr, before, nil)
	})
	if err != nil {
		return err
	}
	_ = s.Storage.Remove(rel) // el registro ya no existe; si el archivo no se pudo borrar solo ocupa espacio
	return nil
}

// ---------------------------------------------------------------- utilidades

func summary(p *Proyecto) map[string]any {
	return map[string]any{"nombre": p.Nombre, "descripcion": p.Descripcion, "grupo_id": p.GrupoID, "estatus": p.Estatus}
}

func (s Service) record(ctx context.Context, tx *sql.Tx, p auth.Principal, meta audit.Meta, action string, pr *Proyecto, before, after any) error {
	e := audit.Event{Category: audit.CatProyecto, Action: action, Entity: "proyectos", EntityID: audit.Int64(pr.ID),
		Actor: p.Actor(), Meta: meta, Extra: map[string]any{"evento_id": pr.EventoID, "proyecto_id": pr.ID}}
	if before != nil {
		e.Before = before
	}
	if after != nil {
		e.After = after
	}
	_, err := audit.Insert(ctx, tx, e)
	return err
}
