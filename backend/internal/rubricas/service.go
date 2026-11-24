package rubricas

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"sei-api/internal/apperr"
	"sei-api/internal/audit"
	"sei-api/internal/auth"
	"sei-api/internal/eventos"
	"sei-api/internal/platform/mysqldb"
	"sei-api/internal/validate"
)

// Service implementa los casos de uso de rúbricas.
type Service struct {
	DB *sql.DB
}

type querier interface {
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
}

// ---------------------------------------------------------------- Lectura

func (s Service) load(ctx context.Context, q querier, id int64, lock bool) (*Rubrica, error) {
	sqlq := `SELECT r.id, r.evento_id, r.fase, r.nombre, r.descripcion, r.estado, r.total_ponderacion,
		(SELECT COUNT(*) FROM evaluaciones ev WHERE ev.rubrica_id = r.id)
		FROM rubricas r JOIN eventos e ON e.id = r.evento_id
		WHERE r.id = ? AND e.eliminado_en IS NULL`
	if lock {
		sqlq += ` FOR UPDATE`
	}
	var r Rubrica
	var desc sql.NullString
	err := q.QueryRowContext(ctx, sqlq, id).Scan(&r.ID, &r.EventoID, &r.Fase, &r.Nombre, &desc, &r.Estado,
		&r.TotalPonderacion, &r.Evaluaciones)
	if err == sql.ErrNoRows {
		return nil, apperr.NotFound("La rúbrica no existe.")
	}
	if err != nil {
		return nil, mysqldb.Translate(err)
	}
	if desc.Valid {
		r.Descripcion = &desc.String
	}
	if err := s.loadCriterios(ctx, q, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

func (s Service) loadCriterios(ctx context.Context, q querier, r *Rubrica) error {
	r.Criterios = []Criterio{}
	rows, err := q.QueryContext(ctx, `SELECT id, orden, nombre, descripcion, ponderacion
		FROM criterios_evaluacion WHERE rubrica_id = ? ORDER BY orden, id`, r.ID)
	if err != nil {
		return mysqldb.Translate(err)
	}
	idx := map[int64]int{}
	for rows.Next() {
		var c Criterio
		var desc sql.NullString
		if err := rows.Scan(&c.ID, &c.Orden, &c.Nombre, &desc, &c.Ponderacion); err != nil {
			rows.Close()
			return mysqldb.Translate(err)
		}
		if desc.Valid {
			c.Descripcion = &desc.String
		}
		c.Niveles = []Nivel{}
		idx[c.ID] = len(r.Criterios)
		r.Criterios = append(r.Criterios, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return mysqldb.Translate(err)
	}

	// Niveles de mayor a menor porcentaje (Excelente → Insuficiente).
	rows, err = q.QueryContext(ctx, `SELECT n.id, n.criterio_id, n.nivel, n.descripcion, n.porcentaje_nivel
		FROM niveles_desempeno n JOIN criterios_evaluacion c ON c.id = n.criterio_id
		WHERE c.rubrica_id = ? ORDER BY n.criterio_id, n.porcentaje_nivel DESC, n.id`, r.ID)
	if err != nil {
		return mysqldb.Translate(err)
	}
	defer rows.Close()
	for rows.Next() {
		var n Nivel
		var crit int64
		if err := rows.Scan(&n.ID, &crit, &n.Nivel, &n.Descripcion, &n.Porcentaje); err != nil {
			return mysqldb.Translate(err)
		}
		if i, ok := idx[crit]; ok {
			c := &r.Criterios[i]
			n.Puntaje = PuntajeNivel(c.Ponderacion, n.Porcentaje)
			c.Niveles = append(c.Niveles, n)
		}
	}
	if err := rows.Err(); err != nil {
		return mysqldb.Translate(err)
	}
	r.finish()
	return nil
}

// finish calcula los campos derivados de la vista.
func (r *Rubrica) finish() {
	var suma int64
	for _, c := range r.Criterios {
		suma += Cents(c.Ponderacion)
	}
	r.SumaPonderacion = FromCents(suma)
	r.Pendientes = nil
	if r.Estado == EstBorrador {
		r.Pendientes = pendientes(r)
		r.ListaParaPublicar = len(r.Pendientes) == 0
	}
}

// visible indica si quien consulta puede ver la rúbrica: los borradores solo los ve quien
// gestiona rúbricas; los evaluadores ven las publicadas y bloqueadas para poder evaluar.
func visible(r *Rubrica, gestiona bool) bool { return gestiona || r.Estado != EstBorrador }

// Get devuelve una rúbrica con sus criterios y niveles.
func (s Service) Get(ctx context.Context, id int64, gestiona bool) (*Rubrica, error) {
	r, err := s.load(ctx, s.DB, id, false)
	if err != nil {
		return nil, err
	}
	if !visible(r, gestiona) {
		return nil, apperr.NotFound("La rúbrica no existe.")
	}
	return r, nil
}

// ListByEvento devuelve las rúbricas de un evento (como máximo una por fase).
func (s Service) ListByEvento(ctx context.Context, eventoID int64, gestiona bool) ([]*Rubrica, error) {
	if _, err := eventoEstado(ctx, s.DB, eventoID, false); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM rubricas WHERE evento_id = ? ORDER BY FIELD(fase, 'preseleccion', 'final'), id`, eventoID)
	if err != nil {
		return nil, mysqldb.Translate(err)
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, mysqldb.Translate(err)
		}
		ids = append(ids, id)
	}
	rows.Close()
	out := []*Rubrica{}
	for _, id := range ids {
		r, err := s.load(ctx, s.DB, id, false)
		if err != nil {
			return nil, err
		}
		if visible(r, gestiona) {
			out = append(out, r)
		}
	}
	return out, nil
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

// requireEventoEditable exige un evento en borrador o en curso: las rúbricas de eventos
// concluidos o cancelados quedan como historial.
func requireEventoEditable(ctx context.Context, tx *sql.Tx, eventoID int64) error {
	estado, err := eventoEstado(ctx, tx, eventoID, false)
	if err != nil {
		return err
	}
	if estado != eventos.EstBorrador && estado != eventos.EstEnCurso {
		return apperr.BusinessRule("El evento está " + estado + ": sus rúbricas ya no se pueden modificar.")
	}
	return nil
}

func requireBorrador(r *Rubrica, accion string) error {
	if r.Estado != EstBorrador {
		msg := "La rúbrica está " + r.Estado + ": " + accion + " solo se puede hacer en borrador."
		if r.Estado == EstPublicada {
			msg += " Regrésala a borrador primero."
		}
		return apperr.BusinessRule(msg)
	}
	return nil
}

// ---------------------------------------------------------------- Escritura

var conflictos = map[string][2]string{
	"uq_rubricas_evento_fase": {"fase", "El evento ya tiene una rúbrica para esa fase."},
}

// Create crea una rúbrica en borrador, con sus criterios si se envían.
func (s Service) Create(ctx context.Context, p auth.Principal, eventoID int64, in CreateInput, meta audit.Meta) (*Rubrica, error) {
	v := validate.New()
	in.Fase = strings.TrimSpace(in.Fase)
	if in.Fase == "" {
		in.Fase = FaseFinal
	}
	v.OneOf("fase", in.Fase, FasePreseleccion, FaseFinal)
	in.Nombre = v.Text("nombre", in.Nombre, true, 3, 150)
	in.Descripcion = optDescripcion(v, "descripcion", in.Descripcion, 5000)
	in.Criterios = ValidateCriterios(v, in.Criterios)
	if err := v.Err(); err != nil {
		return nil, err
	}

	var out *Rubrica
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		if err := requireEventoEditable(ctx, tx, eventoID); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO rubricas (evento_id, fase, nombre, descripcion, total_ponderacion, estado)
			VALUES (?, ?, ?, ?, 100.00, 'borrador')`, eventoID, in.Fase, in.Nombre, in.Descripcion)
		if err != nil {
			return validate.Conflict(mysqldb.Translate(err), conflictos)
		}
		id, _ := res.LastInsertId()
		if err := insertCriterios(ctx, tx, id, in.Criterios); err != nil {
			return err
		}
		if out, err = s.load(ctx, tx, id, false); err != nil {
			return err
		}
		return record(ctx, tx, p, meta, "crear", out, nil, summary(out))
	})
	return out, err
}

func insertCriterios(ctx context.Context, tx *sql.Tx, rubricaID int64, cs []CriterioInput) error {
	for i, c := range cs {
		res, err := tx.ExecContext(ctx, `INSERT INTO criterios_evaluacion (rubrica_id, nombre, descripcion, ponderacion, orden)
			VALUES (?, ?, ?, ?, ?)`, rubricaID, c.Nombre, c.Descripcion, FromCents(Cents(c.Ponderacion)), i+1)
		if err != nil {
			return err
		}
		critID, _ := res.LastInsertId()
		for _, n := range c.Niveles {
			if _, err := tx.ExecContext(ctx, `INSERT INTO niveles_desempeno (criterio_id, nivel, descripcion, porcentaje_nivel)
				VALUES (?, ?, ?, ?)`, critID, n.Nivel, n.Descripcion, FromCents(Cents(n.Porcentaje))); err != nil {
				return err
			}
		}
	}
	return nil
}

// Update cambia nombre o descripción. Se permite en borrador y publicada (no afecta las
// calificaciones); una rúbrica bloqueada ya forma parte del historial de evaluaciones.
func (s Service) Update(ctx context.Context, p auth.Principal, id int64, in UpdateInput, meta audit.Meta) (*Rubrica, error) {
	v := validate.New()
	in.Nombre = v.OptText("nombre", in.Nombre, 3, 150)
	desc := in.Descripcion
	if desc != nil {
		t := v.Text("descripcion", *desc, false, 0, 5000)
		desc = &t
	}
	if in.Nombre == nil && in.Descripcion == nil {
		v.Add("_", "No se envió ningún campo para actualizar.")
	}
	if err := v.Err(); err != nil {
		return nil, err
	}
	var out *Rubrica
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		before, err := s.load(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if err := requireEventoEditable(ctx, tx, before.EventoID); err != nil {
			return err
		}
		if before.Estado == EstBloqueada {
			return apperr.BusinessRule("La rúbrica ya tiene evaluaciones: no se puede modificar.")
		}
		set, args := []string{}, []any{}
		if in.Nombre != nil {
			set, args = append(set, "nombre = ?"), append(args, *in.Nombre)
		}
		if desc != nil {
			var d any
			if *desc != "" {
				d = *desc
			}
			set, args = append(set, "descripcion = ?"), append(args, d)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE rubricas SET `+strings.Join(set, ", ")+` WHERE id = ?`, append(args, id)...); err != nil {
			return err
		}
		if out, err = s.load(ctx, tx, id, false); err != nil {
			return err
		}
		return record(ctx, tx, p, meta, "actualizar", out,
			map[string]any{"nombre": before.Nombre, "descripcion": before.Descripcion},
			map[string]any{"nombre": out.Nombre, "descripcion": out.Descripcion})
	})
	return out, err
}

// SetCriterios reemplaza todos los criterios y niveles de una rúbrica en borrador.
func (s Service) SetCriterios(ctx context.Context, p auth.Principal, id int64, cs []CriterioInput, meta audit.Meta) (*Rubrica, error) {
	v := validate.New()
	cs = ValidateCriterios(v, cs)
	if err := v.Err(); err != nil {
		return nil, err
	}
	var out *Rubrica
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		before, err := s.load(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if err := requireEventoEditable(ctx, tx, before.EventoID); err != nil {
			return err
		}
		if err := requireBorrador(before, "cambiar los criterios"); err != nil {
			return err
		}
		// Los niveles se borran en cascada con su criterio.
		if _, err := tx.ExecContext(ctx, `DELETE FROM criterios_evaluacion WHERE rubrica_id = ?`, id); err != nil {
			return err
		}
		if err := insertCriterios(ctx, tx, id, cs); err != nil {
			return err
		}
		if out, err = s.load(ctx, tx, id, false); err != nil {
			return err
		}
		return record(ctx, tx, p, meta, "cambiar_criterios", out,
			map[string]any{"criterios": criteriosAudit(before)}, map[string]any{"criterios": criteriosAudit(out)})
	})
	return out, err
}

// Publish pasa la rúbrica de borrador a publicada (lista para evaluar). Exige criterios con
// niveles y ponderaciones que sumen exactamente 100 (RN-06). El trigger trg_rubricas_bu
// vuelve a comprobar la suma.
func (s Service) Publish(ctx context.Context, p auth.Principal, id int64, meta audit.Meta) (*Rubrica, error) {
	var out *Rubrica
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		before, err := s.load(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if err := requireEventoEditable(ctx, tx, before.EventoID); err != nil {
			return err
		}
		if before.Estado != EstBorrador {
			return apperr.BusinessRule("La rúbrica ya está " + before.Estado + ".")
		}
		if len(before.Pendientes) > 0 {
			return apperr.BusinessRule("La rúbrica no se puede publicar todavía.").
				WithDetails(map[string]any{"pendientes": before.Pendientes})
		}
		if _, err := tx.ExecContext(ctx, `UPDATE rubricas SET estado = 'publicada' WHERE id = ?`, id); err != nil {
			return err
		}
		if out, err = s.load(ctx, tx, id, false); err != nil {
			return err
		}
		return record(ctx, tx, p, meta, "publicar", out, map[string]any{"estado": before.Estado}, map[string]any{"estado": out.Estado})
	})
	return out, err
}

// Unpublish regresa una rúbrica publicada a borrador, mientras no tenga evaluaciones.
func (s Service) Unpublish(ctx context.Context, p auth.Principal, id int64, meta audit.Meta) (*Rubrica, error) {
	var out *Rubrica
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		before, err := s.load(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if err := requireEventoEditable(ctx, tx, before.EventoID); err != nil {
			return err
		}
		switch {
		case before.Estado == EstBloqueada || before.Evaluaciones > 0:
			return apperr.BusinessRule("La rúbrica ya tiene evaluaciones: no puede regresar a borrador.")
		case before.Estado != EstPublicada:
			return apperr.BusinessRule("La rúbrica no está publicada.")
		}
		if _, err := tx.ExecContext(ctx, `UPDATE rubricas SET estado = 'borrador' WHERE id = ?`, id); err != nil {
			return err
		}
		if out, err = s.load(ctx, tx, id, false); err != nil {
			return err
		}
		return record(ctx, tx, p, meta, "despublicar", out, map[string]any{"estado": before.Estado}, map[string]any{"estado": out.Estado})
	})
	return out, err
}

// Delete elimina una rúbrica sin evaluaciones (sus criterios y niveles se borran en cascada).
func (s Service) Delete(ctx context.Context, p auth.Principal, id int64, meta audit.Meta) error {
	return mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		before, err := s.load(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if err := requireEventoEditable(ctx, tx, before.EventoID); err != nil {
			return err
		}
		if before.Estado == EstBloqueada || before.Evaluaciones > 0 {
			return apperr.BusinessRule(fmt.Sprintf("La rúbrica tiene %d evaluación(es): no se puede eliminar.", before.Evaluaciones))
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM rubricas WHERE id = ?`, id); err != nil {
			return err
		}
		return record(ctx, tx, p, meta, "eliminar", before, summary(before), nil)
	})
}

// ---------------------------------------------------------------- Auditoría

func summary(r *Rubrica) map[string]any {
	return map[string]any{"fase": r.Fase, "nombre": r.Nombre, "estado": r.Estado,
		"suma_ponderacion": r.SumaPonderacion, "criterios": criteriosAudit(r)}
}

func criteriosAudit(r *Rubrica) []map[string]any {
	out := make([]map[string]any, 0, len(r.Criterios))
	for _, c := range r.Criterios {
		niveles := make([]map[string]any, 0, len(c.Niveles))
		for _, n := range c.Niveles {
			niveles = append(niveles, map[string]any{"nivel": n.Nivel, "porcentaje": n.Porcentaje})
		}
		out = append(out, map[string]any{"nombre": c.Nombre, "ponderacion": c.Ponderacion, "niveles": niveles})
	}
	return out
}

func record(ctx context.Context, tx *sql.Tx, p auth.Principal, meta audit.Meta, action string, r *Rubrica, before, after any) error {
	e := audit.Event{Category: audit.CatRubrica, Action: action, Entity: "rubricas", EntityID: audit.Int64(r.ID),
		Actor: p.Actor(), Meta: meta, Extra: map[string]any{"evento_id": r.EventoID, "fase": r.Fase}}
	if before != nil {
		e.Before = before
	}
	if after != nil {
		e.After = after
	}
	_, err := audit.Insert(ctx, tx, e)
	return err
}
