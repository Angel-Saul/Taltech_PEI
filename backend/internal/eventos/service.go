package eventos

import (
	"context"
	"database/sql"
	"net/url"
	"strings"
	"time"

	"sei-api/internal/apperr"
	"sei-api/internal/audit"
	"sei-api/internal/auth"
	"sei-api/internal/httpx"
	"sei-api/internal/platform/mysqldb"
	"sei-api/internal/validate"
)

// Service implementa los casos de uso de eventos y convocatorias.
type Service struct {
	DB  *sql.DB
	Loc *time.Location
	Now func() time.Time
}

func (s Service) today() string {
	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	return Today(now(), s.Loc)
}

// Evento es la vista de un evento.
type Evento struct {
	ID                    int64   `json:"id"`
	Nombre                string  `json:"nombre"`
	Descripcion           *string `json:"descripcion"`
	FechaInicio           string  `json:"fecha_inicio"`
	FechaCierre           string  `json:"fecha_cierre"`
	InicioRegistro        string  `json:"inicio_registro"`
	LimiteRegistro        string  `json:"limite_registro"`
	Estado                string  `json:"estado"`
	EstadoVisible         string  `json:"estado_visible"`
	RegistroAbierto       bool    `json:"registro_abierto"`
	Organizador           string  `json:"organizador"`
	CarreraID             int64   `json:"carrera_id"`
	CarreraSiglas         string  `json:"carrera_siglas"`
	CreadoPor             *int64  `json:"creado_por"`
	Proyectos             int64   `json:"proyectos"`
	ConvocatoriaPublicada bool    `json:"convocatoria_publicada"`
}

// Input son los datos para crear o editar un evento (nil = no cambia).
type Input struct {
	Nombre         *string `json:"nombre"`
	Descripcion    *string `json:"descripcion"`
	FechaInicio    *string `json:"fecha_inicio"`
	FechaCierre    *string `json:"fecha_cierre"`
	InicioRegistro *string `json:"inicio_registro"`
	LimiteRegistro *string `json:"limite_registro"`
	Organizador    *string `json:"organizador"`
	CarreraID      *int64  `json:"carrera_id"`
}

// Filtro del listado (Manual 7.2).
type Filtro struct {
	Q             string
	EstadoVisible string
	CarreraID     *int64
	Orden         string // fecha_inicio | fecha_cierre | nombre, con prefijo "-" para descendente
	VerBorradores bool   // solo quien gestiona eventos
}

const eventoCols = `e.id, e.nombre, e.descripcion,
	DATE_FORMAT(e.fecha_inicio, '%Y-%m-%d'), DATE_FORMAT(e.fecha_cierre, '%Y-%m-%d'),
	DATE_FORMAT(e.inicio_registro, '%Y-%m-%d'), DATE_FORMAT(e.limite_registro, '%Y-%m-%d'),
	e.estado, e.organizador, e.carrera_id, c.siglas, e.creado_por,
	(SELECT COUNT(*) FROM proyectos p WHERE p.evento_id = e.id AND p.eliminado_en IS NULL),
	EXISTS(SELECT 1 FROM convocatorias cv WHERE cv.evento_id = e.id AND cv.estado = 'publicada')`

const eventoFrom = ` FROM eventos e JOIN carreras c ON c.id = e.carrera_id`

// visibleExpr reproduce VisibleState en SQL para poder filtrar y paginar en la base.
const visibleExpr = `(CASE
	WHEN e.estado = 'en_curso' AND ? < e.fecha_inicio THEN 'proximo'
	WHEN e.estado = 'en_curso' AND ? > e.fecha_cierre THEN 'finalizado'
	WHEN e.estado = 'en_curso' THEN 'activo'
	WHEN e.estado = 'concluido' THEN 'finalizado'
	ELSE e.estado END)`

func (s Service) scan(row interface{ Scan(...any) error }) (*Evento, error) {
	var e Evento
	var desc sql.NullString
	var creado sql.NullInt64
	err := row.Scan(&e.ID, &e.Nombre, &desc, &e.FechaInicio, &e.FechaCierre, &e.InicioRegistro, &e.LimiteRegistro,
		&e.Estado, &e.Organizador, &e.CarreraID, &e.CarreraSiglas, &creado, &e.Proyectos, &e.ConvocatoriaPublicada)
	if err != nil {
		return nil, err
	}
	if desc.Valid {
		e.Descripcion = &desc.String
	}
	if creado.Valid {
		e.CreadoPor = &creado.Int64
	}
	today := s.today()
	e.EstadoVisible = VisibleState(e.Estado, e.FechaInicio, e.FechaCierre, today)
	e.RegistroAbierto = RegistrationOpen(e.Estado, e.InicioRegistro, e.LimiteRegistro, today)
	return &e, nil
}

type querier interface {
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
}

func (s Service) get(ctx context.Context, q querier, id int64, lock bool) (*Evento, error) {
	sqlq := `SELECT ` + eventoCols + eventoFrom + ` WHERE e.id = ? AND e.eliminado_en IS NULL`
	if lock {
		sqlq += ` FOR UPDATE`
	}
	e, err := s.scan(q.QueryRowContext(ctx, sqlq, id))
	if err == sql.ErrNoRows {
		return nil, apperr.NotFound("El evento no existe.")
	}
	if err != nil {
		return nil, mysqldb.Translate(err)
	}
	return e, nil
}

// Get devuelve un evento. Los borradores solo los ve quien gestiona eventos.
func (s Service) Get(ctx context.Context, id int64, verBorradores bool) (*Evento, error) {
	e, err := s.get(ctx, s.DB, id, false)
	if err != nil {
		return nil, err
	}
	if e.Estado == EstBorrador && !verBorradores {
		return nil, apperr.NotFound("El evento no existe.")
	}
	return e, nil
}

// List lista eventos con filtros, búsqueda y orden (Manual 7.2).
func (s Service) List(ctx context.Context, f Filtro, pg httpx.Paging) ([]*Evento, int64, error) {
	today := s.today()
	where := []string{"e.eliminado_en IS NULL"}
	args := []any{}
	if !f.VerBorradores {
		where = append(where, "e.estado <> 'borrador'")
	}
	if q := strings.TrimSpace(f.Q); q != "" {
		where, args = append(where, "e.nombre LIKE ?"), append(args, httpx.LikePattern(q))
	}
	if f.CarreraID != nil {
		where, args = append(where, "e.carrera_id = ?"), append(args, *f.CarreraID)
	}
	if f.EstadoVisible != "" {
		where, args = append(where, visibleExpr+" = ?"), append(args, today, today, f.EstadoVisible)
	}
	w := " WHERE " + strings.Join(where, " AND ")

	order := map[string]string{
		"fecha_inicio": "e.fecha_inicio ASC", "-fecha_inicio": "e.fecha_inicio DESC",
		"fecha_cierre": "e.fecha_cierre ASC", "-fecha_cierre": "e.fecha_cierre DESC",
		"nombre": "e.nombre ASC", "-nombre": "e.nombre DESC",
	}[f.Orden]
	if order == "" {
		order = "e.fecha_inicio DESC"
	}

	var total int64
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*)`+eventoFrom+w, args...).Scan(&total); err != nil {
		return nil, 0, mysqldb.Translate(err)
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+eventoCols+eventoFrom+w+` ORDER BY `+order+`, e.id DESC LIMIT ? OFFSET ?`,
		append(args, pg.Limit, pg.Offset())...)
	if err != nil {
		return nil, 0, mysqldb.Translate(err)
	}
	defer rows.Close()
	var out []*Evento
	for rows.Next() {
		e, err := s.scan(rows)
		if err != nil {
			return nil, 0, mysqldb.Translate(err)
		}
		out = append(out, e)
	}
	return out, total, mysqldb.Translate(rows.Err())
}

// merged son los valores resultantes de aplicar Input sobre el evento actual.
type merged struct {
	nombre, organizador                                 string
	descripcion                                         *string
	fechaInicio, fechaCierre, inicioRegistro, limiteReg string
	carreraID                                           int64
}

func validateInput(in Input, cur *Evento) (merged, error) {
	v := validate.New()
	var m merged
	if cur != nil {
		m = merged{cur.Nombre, cur.Organizador, cur.Descripcion, cur.FechaInicio, cur.FechaCierre,
			cur.InicioRegistro, cur.LimiteRegistro, cur.CarreraID}
	} else {
		for field, missing := range map[string]bool{
			"nombre": in.Nombre == nil, "organizador": in.Organizador == nil, "carrera_id": in.CarreraID == nil,
			"fecha_inicio": in.FechaInicio == nil, "fecha_cierre": in.FechaCierre == nil,
			"inicio_registro": in.InicioRegistro == nil, "limite_registro": in.LimiteRegistro == nil,
		} {
			if missing {
				v.Add(field, "Es obligatorio.")
			}
		}
	}
	if in.Nombre != nil {
		m.nombre = v.Text("nombre", *in.Nombre, true, 3, 150)
	}
	if in.Organizador != nil {
		m.organizador = v.Text("organizador", *in.Organizador, true, 2, 100)
	}
	if in.Descripcion != nil {
		d := v.Text("descripcion", *in.Descripcion, false, 0, 5000)
		m.descripcion = &d
		if d == "" {
			m.descripcion = nil
		}
	}
	date := func(field string, val *string, dst *string) {
		if val == nil {
			return
		}
		t, err := time.Parse(DateLayout, strings.TrimSpace(*val))
		if err != nil {
			v.Add(field, "Usa el formato AAAA-MM-DD.")
			return
		}
		*dst = t.Format(DateLayout)
	}
	date("fecha_inicio", in.FechaInicio, &m.fechaInicio)
	date("fecha_cierre", in.FechaCierre, &m.fechaCierre)
	date("inicio_registro", in.InicioRegistro, &m.inicioRegistro)
	date("limite_registro", in.LimiteRegistro, &m.limiteReg)
	if in.CarreraID != nil {
		v.Positive("carrera_id", *in.CarreraID)
		m.carreraID = *in.CarreraID
	}

	// Mismas reglas que chk_eventos_fechas, con mensajes por campo.
	if len(v) == 0 {
		if m.fechaCierre < m.fechaInicio {
			v.Add("fecha_cierre", "No puede ser anterior a la fecha de inicio.")
		}
		if m.limiteReg < m.inicioRegistro {
			v.Add("limite_registro", "No puede ser anterior al inicio del registro.")
		}
		if m.limiteReg > m.fechaCierre {
			v.Add("limite_registro", "El registro debe cerrar a más tardar el día de cierre del evento.")
		}
	}
	if cur != nil && in == (Input{}) {
		v.Add("_", "No se envió ningún campo para actualizar.")
	}
	return m, v.Err()
}

// Create crea un evento en borrador; se publica cambiando su estado a en_curso.
func (s Service) Create(ctx context.Context, p auth.Principal, in Input, meta audit.Meta) (*Evento, error) {
	m, err := validateInput(in, nil)
	if err != nil {
		return nil, err
	}
	var out *Evento
	err = mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		if err := requireActiveCarrera(ctx, tx, m.carreraID); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO eventos (nombre, descripcion, fecha_inicio, fecha_cierre,
			inicio_registro, limite_registro, estado, organizador, carrera_id, creado_por)
			VALUES (?, ?, ?, ?, ?, ?, 'borrador', ?, ?, ?)`,
			m.nombre, m.descripcion, m.fechaInicio, m.fechaCierre, m.inicioRegistro, m.limiteReg,
			m.organizador, m.carreraID, p.UserID)
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		if out, err = s.get(ctx, tx, id, false); err != nil {
			return err
		}
		return s.record(ctx, tx, p, meta, "crear", id, nil, out)
	})
	return out, err
}

// Update edita un evento en borrador o en curso.
func (s Service) Update(ctx context.Context, p auth.Principal, id int64, in Input, meta audit.Meta) (*Evento, error) {
	var out *Evento
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		before, err := s.get(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if before.Estado == EstConcluido || before.Estado == EstCancelado {
			return apperr.BusinessRule("El evento está " + before.Estado + " y ya no se puede modificar.")
		}
		m, err := validateInput(in, before)
		if err != nil {
			return err
		}
		if m.carreraID != before.CarreraID {
			if err := requireActiveCarrera(ctx, tx, m.carreraID); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE eventos SET nombre = ?, descripcion = ?, fecha_inicio = ?,
			fecha_cierre = ?, inicio_registro = ?, limite_registro = ?, organizador = ?, carrera_id = ? WHERE id = ?`,
			m.nombre, m.descripcion, m.fechaInicio, m.fechaCierre, m.inicioRegistro, m.limiteReg,
			m.organizador, m.carreraID, id); err != nil {
			return err
		}
		if out, err = s.get(ctx, tx, id, false); err != nil {
			return err
		}
		return s.record(ctx, tx, p, meta, "actualizar", id, before, out)
	})
	return out, err
}

// SetEstado cambia el estado del evento según las transiciones permitidas.
func (s Service) SetEstado(ctx context.Context, p auth.Principal, id int64, estado string, meta audit.Meta) (*Evento, error) {
	estado = strings.TrimSpace(estado)
	v := validate.New()
	v.OneOf("estado", estado, EstEnCurso, EstConcluido, EstCancelado)
	if err := v.Err(); err != nil {
		return nil, err
	}
	var out *Evento
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		before, err := s.get(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if !CanTransition(before.Estado, estado) {
			return apperr.BusinessRule("No se puede pasar el evento de " + before.Estado + " a " + estado + ".")
		}
		if _, err := tx.ExecContext(ctx, `UPDATE eventos SET estado = ? WHERE id = ?`, estado, id); err != nil {
			return err
		}
		if out, err = s.get(ctx, tx, id, false); err != nil {
			return err
		}
		return s.record(ctx, tx, p, meta, "cambiar_estado", id,
			map[string]string{"estado": before.Estado}, map[string]string{"estado": estado})
	})
	return out, err
}

// Delete elimina (borrado lógico) un evento en borrador sin proyectos.
func (s Service) Delete(ctx context.Context, p auth.Principal, id int64, meta audit.Meta) error {
	return mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		before, err := s.get(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if before.Estado != EstBorrador || before.Proyectos > 0 {
			return apperr.BusinessRule("Solo se puede eliminar un evento en borrador y sin proyectos; los demás se cancelan.")
		}
		if _, err := tx.ExecContext(ctx, `UPDATE eventos SET eliminado_en = UTC_TIMESTAMP() WHERE id = ?`, id); err != nil {
			return err
		}
		return s.record(ctx, tx, p, meta, "eliminar", id, before, nil)
	})
}

// ---------------------------------------------------------------- Convocatorias

// Convocatoria es la convocatoria de un evento (RN-13: siempre ligada a un evento).
type Convocatoria struct {
	ID               int64      `json:"id"`
	EventoID         int64      `json:"evento_id"`
	Titulo           string     `json:"titulo"`
	Descripcion      string     `json:"descripcion"`
	URLBases         *string    `json:"url_bases"`
	Estado           string     `json:"estado"`
	FechaPublicacion *time.Time `json:"fecha_publicacion"`
}

// ConvocatoriaInput son los datos de la convocatoria.
type ConvocatoriaInput struct {
	Titulo      string  `json:"titulo"`
	Descripcion string  `json:"descripcion"`
	URLBases    *string `json:"url_bases"`
}

func getConvocatoria(ctx context.Context, q querier, eventoID int64) (*Convocatoria, error) {
	var c Convocatoria
	var urlb sql.NullString
	var pub sql.NullTime
	err := q.QueryRowContext(ctx, `SELECT id, evento_id, titulo, descripcion, url_bases, estado, fecha_publicacion
		FROM convocatorias WHERE evento_id = ?`, eventoID).
		Scan(&c.ID, &c.EventoID, &c.Titulo, &c.Descripcion, &urlb, &c.Estado, &pub)
	if err == sql.ErrNoRows {
		return nil, apperr.NotFound("El evento no tiene convocatoria.")
	}
	if err != nil {
		return nil, mysqldb.Translate(err)
	}
	if urlb.Valid {
		c.URLBases = &urlb.String
	}
	if pub.Valid {
		t := pub.Time.UTC()
		c.FechaPublicacion = &t
	}
	return &c, nil
}

// GetConvocatoria devuelve la convocatoria; sin permisos solo si está publicada.
func (s Service) GetConvocatoria(ctx context.Context, eventoID int64, gestiona bool) (*Convocatoria, error) {
	if _, err := s.Get(ctx, eventoID, gestiona); err != nil {
		return nil, err
	}
	c, err := getConvocatoria(ctx, s.DB, eventoID)
	if err != nil {
		return nil, err
	}
	if c.Estado != "publicada" && !gestiona {
		return nil, apperr.NotFound("La convocatoria no está publicada.")
	}
	return c, nil
}

// SaveConvocatoria crea o actualiza la convocatoria del evento.
func (s Service) SaveConvocatoria(ctx context.Context, p auth.Principal, eventoID int64, in ConvocatoriaInput, meta audit.Meta) (*Convocatoria, error) {
	v := validate.New()
	in.Titulo = v.Text("titulo", in.Titulo, true, 3, 150)
	in.Descripcion = v.Text("descripcion", in.Descripcion, true, 10, 20000)
	if in.URLBases != nil {
		u := strings.TrimSpace(*in.URLBases)
		if u == "" {
			in.URLBases = nil
		} else if pu, err := url.Parse(u); err != nil || (pu.Scheme != "https" && pu.Scheme != "http") || pu.Host == "" || len(u) > 500 {
			v.Add("url_bases", "Debe ser una URL http(s) de hasta 500 caracteres.")
		} else {
			in.URLBases = &u
		}
	}
	if err := v.Err(); err != nil {
		return nil, err
	}
	var out *Convocatoria
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		ev, err := s.get(ctx, tx, eventoID, true)
		if err != nil {
			return err
		}
		if ev.Estado == EstConcluido || ev.Estado == EstCancelado {
			return apperr.BusinessRule("El evento está " + ev.Estado + ": su convocatoria ya no se puede modificar.")
		}
		before, err := getConvocatoria(ctx, tx, eventoID)
		if err != nil && apperr.From(err).Status != 404 {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO convocatorias (evento_id, titulo, descripcion, url_bases)
			VALUES (?, ?, ?, ?) ON DUPLICATE KEY UPDATE titulo = VALUES(titulo), descripcion = VALUES(descripcion),
			url_bases = VALUES(url_bases)`, eventoID, in.Titulo, in.Descripcion, in.URLBases); err != nil {
			return err
		}
		if out, err = getConvocatoria(ctx, tx, eventoID); err != nil {
			return err
		}
		action := "crear"
		var b any
		if before != nil {
			action, b = "actualizar", before
		}
		return s.recordConv(ctx, tx, p, meta, action, out, b)
	})
	return out, err
}

// PublishConvocatoria publica o despublica la convocatoria (Manual 12.2).
// Solo se publica la de un evento en curso: un borrador aún no es visible.
func (s Service) PublishConvocatoria(ctx context.Context, p auth.Principal, eventoID int64, publicar bool, meta audit.Meta) (*Convocatoria, error) {
	var out *Convocatoria
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		ev, err := s.get(ctx, tx, eventoID, true)
		if err != nil {
			return err
		}
		before, err := getConvocatoria(ctx, tx, eventoID)
		if err != nil {
			return err
		}
		if publicar {
			if ev.Estado != EstEnCurso {
				return apperr.BusinessRule("Solo se puede publicar la convocatoria de un evento en curso (el evento está " + ev.Estado + ").")
			}
			_, err = tx.ExecContext(ctx, `UPDATE convocatorias SET estado = 'publicada', fecha_publicacion = UTC_TIMESTAMP() WHERE id = ?`, before.ID)
		} else {
			_, err = tx.ExecContext(ctx, `UPDATE convocatorias SET estado = 'despublicada' WHERE id = ?`, before.ID)
		}
		if err != nil {
			return err
		}
		if out, err = getConvocatoria(ctx, tx, eventoID); err != nil {
			return err
		}
		action := map[bool]string{true: "publicar", false: "despublicar"}[publicar]
		return s.recordConv(ctx, tx, p, meta, action, out, map[string]string{"estado": before.Estado})
	})
	return out, err
}

// ---------------------------------------------------------------- utilidades

func requireActiveCarrera(ctx context.Context, tx *sql.Tx, id int64) error {
	var activa bool
	err := tx.QueryRowContext(ctx, `SELECT activa FROM carreras WHERE id = ?`, id).Scan(&activa)
	if err == sql.ErrNoRows || (err == nil && !activa) {
		msg := "La carrera no existe."
		if err == nil {
			msg = "La carrera está desactivada."
		}
		return apperr.Validation("Revisa los campos marcados.").WithDetails(map[string]string{"carrera_id": msg})
	}
	return err
}

func (s Service) record(ctx context.Context, tx *sql.Tx, p auth.Principal, meta audit.Meta, action string, id int64, before, after any) error {
	e := audit.Event{Category: audit.CatEvento, Action: action, Entity: "eventos", EntityID: audit.Int64(id),
		Actor: p.Actor(), Meta: meta, Extra: map[string]any{"evento_id": id}}
	if before != nil {
		e.Before = before
	}
	if after != nil {
		e.After = after
	}
	_, err := audit.Insert(ctx, tx, e)
	return err
}

func (s Service) recordConv(ctx context.Context, tx *sql.Tx, p auth.Principal, meta audit.Meta, action string, c *Convocatoria, before any) error {
	e := audit.Event{Category: audit.CatEvento, Action: action, Entity: "convocatorias", EntityID: audit.Int64(c.ID),
		Actor: p.Actor(), Meta: meta, After: c, Extra: map[string]any{"evento_id": c.EventoID}}
	if before != nil {
		e.Before = before
	}
	_, err := audit.Insert(ctx, tx, e)
	return err
}
