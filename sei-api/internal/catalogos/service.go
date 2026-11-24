// Package catalogos administra carreras, grupos y la consulta de los ODS.
package catalogos

import (
	"context"
	"database/sql"
	"regexp"
	"strings"

	"sei-api/internal/apperr"
	"sei-api/internal/audit"
	"sei-api/internal/auth"
	"sei-api/internal/httpx"
	"sei-api/internal/platform/mysqldb"
	"sei-api/internal/validate"
)

// Service implementa los casos de uso de catálogos sobre MySQL.
type Service struct{ DB *sql.DB }

// ---------------------------------------------------------------- Carreras

// Carrera es una carrera de la universidad.
type Carrera struct {
	ID     int64  `json:"id"`
	Nombre string `json:"nombre"`
	Siglas string `json:"siglas"`
	Activa bool   `json:"activa"`
	Grupos int64  `json:"grupos"`
}

// CarreraInput son los datos para crear o editar (nil = no cambia, en edición).
type CarreraInput struct {
	Nombre *string `json:"nombre"`
	Siglas *string `json:"siglas"`
	Activa *bool   `json:"activa"`
}

var siglasRe = regexp.MustCompile(`^[A-Z0-9][A-Z0-9-]{0,19}$`)

var carreraDup = map[string][2]string{
	"uq_carreras_nombre": {"nombre", "Ya existe una carrera con ese nombre."},
	"uq_carreras_siglas": {"siglas", "Ya existe una carrera con esas siglas."},
}

func validateCarrera(in CarreraInput, creating bool) (CarreraInput, error) {
	v := validate.New()
	if creating {
		if in.Nombre == nil {
			v.Add("nombre", "Es obligatorio.")
		}
		if in.Siglas == nil {
			v.Add("siglas", "Es obligatorio.")
		}
	}
	in.Nombre = v.OptText("nombre", in.Nombre, 3, 150)
	if in.Siglas != nil {
		s := strings.ToUpper(strings.TrimSpace(*in.Siglas))
		v.Text("siglas", s, true, 2, 20)
		v.Match("siglas", s, siglasRe, "Solo letras mayúsculas, números y guiones (p. ej. ITI).")
		in.Siglas = &s
	}
	if !creating && in.Nombre == nil && in.Siglas == nil && in.Activa == nil {
		v.Add("_", "No se envió ningún campo para actualizar.")
	}
	return in, v.Err()
}

const carreraSelect = `SELECT c.id, c.nombre, c.siglas, c.activa,
	(SELECT COUNT(*) FROM grupos g WHERE g.carrera_id = c.id) FROM carreras c`

func scanCarrera(s interface{ Scan(...any) error }) (Carrera, error) {
	var c Carrera
	err := s.Scan(&c.ID, &c.Nombre, &c.Siglas, &c.Activa, &c.Grupos)
	return c, err
}

// ListCarreras lista las carreras; activa filtra si no es nil.
func (s Service) ListCarreras(ctx context.Context, activa *bool) ([]Carrera, error) {
	q, args := carreraSelect, []any{}
	if activa != nil {
		q += " WHERE c.activa = ?"
		args = append(args, *activa)
	}
	rows, err := s.DB.QueryContext(ctx, q+" ORDER BY c.nombre", args...)
	if err != nil {
		return nil, mysqldb.Translate(err)
	}
	defer rows.Close()
	out := []Carrera{}
	for rows.Next() {
		c, err := scanCarrera(rows)
		if err != nil {
			return nil, mysqldb.Translate(err)
		}
		out = append(out, c)
	}
	return out, mysqldb.Translate(rows.Err())
}

// GetCarrera devuelve una carrera.
func (s Service) GetCarrera(ctx context.Context, id int64) (*Carrera, error) {
	return getCarrera(ctx, s.DB, id)
}

func getCarrera(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id int64) (*Carrera, error) {
	c, err := scanCarrera(q.QueryRowContext(ctx, carreraSelect+" WHERE c.id = ?", id))
	if err == sql.ErrNoRows {
		return nil, apperr.NotFound("La carrera no existe.")
	}
	if err != nil {
		return nil, mysqldb.Translate(err)
	}
	return &c, nil
}

// CreateCarrera crea una carrera activa.
func (s Service) CreateCarrera(ctx context.Context, p auth.Principal, in CarreraInput, meta audit.Meta) (*Carrera, error) {
	in, err := validateCarrera(in, true)
	if err != nil {
		return nil, err
	}
	var out *Carrera
	err = mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO carreras (nombre, siglas) VALUES (?, ?)`, *in.Nombre, *in.Siglas)
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		if out, err = getCarrera(ctx, tx, id); err != nil {
			return err
		}
		return record(ctx, tx, p, meta, audit.CatCatalogo, "crear", "carreras", id, nil, out)
	})
	return out, validate.Conflict(err, carreraDup)
}

// UpdateCarrera edita una carrera. Desactivarla no borra nada: solo la oculta de los formularios.
func (s Service) UpdateCarrera(ctx context.Context, p auth.Principal, id int64, in CarreraInput, meta audit.Meta) (*Carrera, error) {
	in, err := validateCarrera(in, false)
	if err != nil {
		return nil, err
	}
	var out *Carrera
	err = mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		before, err := getCarrera(ctx, tx, id)
		if err != nil {
			return err
		}
		set, args := sets{}, []any{}
		set.add(&args, "nombre", in.Nombre)
		set.add(&args, "siglas", in.Siglas)
		set.add(&args, "activa", in.Activa)
		if _, err := tx.ExecContext(ctx, `UPDATE carreras SET `+set.sql()+` WHERE id = ?`, append(args, id)...); err != nil {
			return err
		}
		if out, err = getCarrera(ctx, tx, id); err != nil {
			return err
		}
		action := "actualizar"
		if in.Activa != nil && *in.Activa != before.Activa {
			action = map[bool]string{true: "activar", false: "desactivar"}[*in.Activa]
		}
		return record(ctx, tx, p, meta, audit.CatCatalogo, action, "carreras", id, before, out)
	})
	return out, validate.Conflict(err, carreraDup)
}

// ---------------------------------------------------------------- Grupos

// Grupo es un grupo de una carrera en un periodo.
type Grupo struct {
	ID            int64  `json:"id"`
	Nombre        string `json:"nombre"`
	Cuatrimestre  int    `json:"cuatrimestre"`
	Periodo       string `json:"periodo"`
	CarreraID     int64  `json:"carrera_id"`
	CarreraSiglas string `json:"carrera_siglas"`
	Activo        bool   `json:"activo"`
	Estudiantes   int64  `json:"estudiantes"`
}

// GrupoInput son los datos para crear o editar.
type GrupoInput struct {
	Nombre       *string `json:"nombre"`
	Cuatrimestre *int    `json:"cuatrimestre"`
	Periodo      *string `json:"periodo"`
	CarreraID    *int64  `json:"carrera_id"`
	Activo       *bool   `json:"activo"`
}

// GrupoFilter filtra el listado de grupos.
type GrupoFilter struct {
	CarreraID *int64
	Periodo   string
	Activo    *bool
}

// periodoRe: año y cuatrimestre del calendario (1 ene-abr, 2 may-ago, 3 sep-dic).
var periodoRe = regexp.MustCompile(`^20[0-9]{2}-[1-3]$`)

var grupoDup = map[string][2]string{
	"uq_grupos_nombre_periodo": {"nombre", "Ya existe un grupo con ese nombre en la carrera y periodo."},
}

func validateGrupo(in GrupoInput, creating bool) (GrupoInput, error) {
	v := validate.New()
	if creating {
		for field, missing := range map[string]bool{
			"nombre": in.Nombre == nil, "cuatrimestre": in.Cuatrimestre == nil,
			"periodo": in.Periodo == nil, "carrera_id": in.CarreraID == nil,
		} {
			if missing {
				v.Add(field, "Es obligatorio.")
			}
		}
	}
	if in.Nombre != nil {
		n := strings.ToUpper(strings.TrimSpace(*in.Nombre))
		v.Text("nombre", n, true, 1, 50)
		in.Nombre = &n
	}
	if in.Cuatrimestre != nil {
		v.IntRange("cuatrimestre", *in.Cuatrimestre, 1, 12)
	}
	if in.Periodo != nil {
		pd := strings.TrimSpace(*in.Periodo)
		v.Text("periodo", pd, true, 6, 20)
		v.Match("periodo", pd, periodoRe, "Usa el formato AAAA-N, donde N es el cuatrimestre del año (1, 2 o 3). Ej.: 2026-3.")
		in.Periodo = &pd
	}
	if in.CarreraID != nil {
		v.Positive("carrera_id", *in.CarreraID)
	}
	if !creating && in.Nombre == nil && in.Cuatrimestre == nil && in.Periodo == nil && in.CarreraID == nil && in.Activo == nil {
		v.Add("_", "No se envió ningún campo para actualizar.")
	}
	return in, v.Err()
}

const grupoSelect = `SELECT g.id, g.nombre, g.cuatrimestre, g.periodo, g.carrera_id, c.siglas, g.activo,
	(SELECT COUNT(*) FROM estudiantes e WHERE e.grupo_id = g.id)
	FROM grupos g JOIN carreras c ON c.id = g.carrera_id`

func scanGrupo(s interface{ Scan(...any) error }) (Grupo, error) {
	var g Grupo
	err := s.Scan(&g.ID, &g.Nombre, &g.Cuatrimestre, &g.Periodo, &g.CarreraID, &g.CarreraSiglas, &g.Activo, &g.Estudiantes)
	return g, err
}

// ListGrupos lista grupos con filtros opcionales.
func (s Service) ListGrupos(ctx context.Context, f GrupoFilter, pg httpx.Paging) ([]Grupo, int64, error) {
	var where []string
	var args []any
	if f.CarreraID != nil {
		where, args = append(where, "g.carrera_id = ?"), append(args, *f.CarreraID)
	}
	if f.Periodo != "" {
		where, args = append(where, "g.periodo = ?"), append(args, f.Periodo)
	}
	if f.Activo != nil {
		where, args = append(where, "g.activo = ?"), append(args, *f.Activo)
	}
	w := ""
	if len(where) > 0 {
		w = " WHERE " + strings.Join(where, " AND ")
	}
	var total int64
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM grupos g`+w, args...).Scan(&total); err != nil {
		return nil, 0, mysqldb.Translate(err)
	}
	rows, err := s.DB.QueryContext(ctx, grupoSelect+w+` ORDER BY g.periodo DESC, c.siglas, g.nombre LIMIT ? OFFSET ?`,
		append(args, pg.Limit, pg.Offset())...)
	if err != nil {
		return nil, 0, mysqldb.Translate(err)
	}
	defer rows.Close()
	var out []Grupo
	for rows.Next() {
		g, err := scanGrupo(rows)
		if err != nil {
			return nil, 0, mysqldb.Translate(err)
		}
		out = append(out, g)
	}
	return out, total, mysqldb.Translate(rows.Err())
}

func getGrupo(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id int64) (*Grupo, error) {
	g, err := scanGrupo(q.QueryRowContext(ctx, grupoSelect+" WHERE g.id = ?", id))
	if err == sql.ErrNoRows {
		return nil, apperr.NotFound("El grupo no existe.")
	}
	if err != nil {
		return nil, mysqldb.Translate(err)
	}
	return &g, nil
}

// GetGrupo devuelve un grupo.
func (s Service) GetGrupo(ctx context.Context, id int64) (*Grupo, error) {
	return getGrupo(ctx, s.DB, id)
}

// CreateGrupo crea un grupo en una carrera activa.
func (s Service) CreateGrupo(ctx context.Context, p auth.Principal, in GrupoInput, meta audit.Meta) (*Grupo, error) {
	in, err := validateGrupo(in, true)
	if err != nil {
		return nil, err
	}
	var out *Grupo
	err = mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		if err := requireActiveCarrera(ctx, tx, *in.CarreraID); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO grupos (nombre, cuatrimestre, periodo, carrera_id) VALUES (?, ?, ?, ?)`,
			*in.Nombre, *in.Cuatrimestre, *in.Periodo, *in.CarreraID)
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		if out, err = getGrupo(ctx, tx, id); err != nil {
			return err
		}
		return record(ctx, tx, p, meta, audit.CatCatalogo, "crear", "grupos", id, nil, out)
	})
	return out, validate.Conflict(err, grupoDup)
}

// UpdateGrupo edita un grupo. Cambiar de carrera un grupo con proyectos lo impide MySQL
// (clave foránea compuesta grupo-carrera) y se informa como conflicto.
func (s Service) UpdateGrupo(ctx context.Context, p auth.Principal, id int64, in GrupoInput, meta audit.Meta) (*Grupo, error) {
	in, err := validateGrupo(in, false)
	if err != nil {
		return nil, err
	}
	var out *Grupo
	err = mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		before, err := getGrupo(ctx, tx, id)
		if err != nil {
			return err
		}
		if in.CarreraID != nil && *in.CarreraID != before.CarreraID {
			if err := requireActiveCarrera(ctx, tx, *in.CarreraID); err != nil {
				return err
			}
			if before.Estudiantes > 0 {
				return apperr.Conflict("El grupo tiene estudiantes: no se puede cambiar de carrera.")
			}
		}
		set, args := sets{}, []any{}
		set.add(&args, "nombre", in.Nombre)
		set.add(&args, "cuatrimestre", in.Cuatrimestre)
		set.add(&args, "periodo", in.Periodo)
		set.add(&args, "carrera_id", in.CarreraID)
		set.add(&args, "activo", in.Activo)
		if _, err := tx.ExecContext(ctx, `UPDATE grupos SET `+set.sql()+` WHERE id = ?`, append(args, id)...); err != nil {
			return err
		}
		if out, err = getGrupo(ctx, tx, id); err != nil {
			return err
		}
		return record(ctx, tx, p, meta, audit.CatCatalogo, "actualizar", "grupos", id, before, out)
	})
	return out, validate.Conflict(err, grupoDup)
}

func requireActiveCarrera(ctx context.Context, tx *sql.Tx, id int64) error {
	var activa bool
	err := tx.QueryRowContext(ctx, `SELECT activa FROM carreras WHERE id = ?`, id).Scan(&activa)
	if err == sql.ErrNoRows {
		return apperr.Validation("Revisa los campos marcados.").WithDetails(map[string]string{"carrera_id": "La carrera no existe."})
	}
	if err != nil {
		return err
	}
	if !activa {
		return apperr.Validation("Revisa los campos marcados.").WithDetails(map[string]string{"carrera_id": "La carrera está desactivada."})
	}
	return nil
}

// ---------------------------------------------------------------- ODS

// ODS es un Objetivo de Desarrollo Sostenible (Manual 10).
type ODS struct {
	ID          int64   `json:"id"`
	Numero      int     `json:"numero"`
	Nombre      string  `json:"nombre"`
	Descripcion *string `json:"descripcion"`
	Proyectos   int64   `json:"proyectos"`
}

// ProyectoODS es un proyecto alineado a un ODS (Manual 10.2).
type ProyectoODS struct {
	ID            int64    `json:"id"`
	Nombre        string   `json:"nombre"`
	Estatus       string   `json:"estatus"`
	PuntajeFinal  *float64 `json:"puntaje_final"`
	EventoID      int64    `json:"evento_id"`
	Evento        string   `json:"evento"`
	CarreraSiglas string   `json:"carrera_siglas"`
}

// ListODS devuelve los 17 ODS con cuántos proyectos (no eliminados) tiene cada uno.
func (s Service) ListODS(ctx context.Context) ([]ODS, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT o.id, o.numero, o.nombre, o.descripcion,
		       (SELECT COUNT(*) FROM proyecto_ods po JOIN proyectos p ON p.id = po.proyecto_id
		        WHERE po.ods_id = o.id AND p.eliminado_en IS NULL)
		FROM ods o ORDER BY o.numero`)
	if err != nil {
		return nil, mysqldb.Translate(err)
	}
	defer rows.Close()
	out := []ODS{}
	for rows.Next() {
		var o ODS
		var d sql.NullString
		if err := rows.Scan(&o.ID, &o.Numero, &o.Nombre, &d, &o.Proyectos); err != nil {
			return nil, mysqldb.Translate(err)
		}
		if d.Valid {
			o.Descripcion = &d.String
		}
		out = append(out, o)
	}
	return out, mysqldb.Translate(rows.Err())
}

// ProyectosPorODS devuelve los proyectos alineados al ODS número n.
func (s Service) ProyectosPorODS(ctx context.Context, numero int, pg httpx.Paging) ([]ProyectoODS, int64, error) {
	if numero < 1 || numero > 17 {
		return nil, 0, apperr.NotFound("El ODS no existe: los números van del 1 al 17.")
	}
	const from = ` FROM proyecto_ods po
		JOIN ods o ON o.id = po.ods_id
		JOIN proyectos p ON p.id = po.proyecto_id
		JOIN eventos e ON e.id = p.evento_id
		JOIN carreras c ON c.id = p.carrera_id
		WHERE o.numero = ? AND p.eliminado_en IS NULL`
	var total int64
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*)`+from, numero).Scan(&total); err != nil {
		return nil, 0, mysqldb.Translate(err)
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT p.id, p.nombre, p.estatus, p.puntaje_final, e.id, e.nombre, c.siglas`+from+
		` ORDER BY e.fecha_inicio DESC, p.nombre LIMIT ? OFFSET ?`, numero, pg.Limit, pg.Offset())
	if err != nil {
		return nil, 0, mysqldb.Translate(err)
	}
	defer rows.Close()
	var out []ProyectoODS
	for rows.Next() {
		var x ProyectoODS
		var pf sql.NullFloat64
		if err := rows.Scan(&x.ID, &x.Nombre, &x.Estatus, &pf, &x.EventoID, &x.Evento, &x.CarreraSiglas); err != nil {
			return nil, 0, mysqldb.Translate(err)
		}
		if pf.Valid {
			x.PuntajeFinal = &pf.Float64
		}
		out = append(out, x)
	}
	return out, total, mysqldb.Translate(rows.Err())
}

// ---------------------------------------------------------------- utilidades

// sets arma "col = ?, col2 = ?" solo con los campos enviados. Los nombres de columna
// son constantes del código, nunca vienen del cliente.
type sets []string

func (s *sets) add(args *[]any, col string, v any) {
	switch x := v.(type) {
	case *string:
		if x == nil {
			return
		}
		*args = append(*args, *x)
	case *int:
		if x == nil {
			return
		}
		*args = append(*args, *x)
	case *int64:
		if x == nil {
			return
		}
		*args = append(*args, *x)
	case *bool:
		if x == nil {
			return
		}
		*args = append(*args, *x)
	default:
		return
	}
	*s = append(*s, col+" = ?")
}

func (s sets) sql() string { return strings.Join(s, ", ") }

func record(ctx context.Context, tx *sql.Tx, p auth.Principal, meta audit.Meta,
	cat, action, entity string, id int64, before, after any) error {
	e := audit.Event{Category: cat, Action: action, Entity: entity, EntityID: audit.Int64(id),
		Actor: p.Actor(), Meta: meta, After: after}
	if before != nil {
		e.Before = before
	}
	_, err := audit.Insert(ctx, tx, e)
	return err
}
