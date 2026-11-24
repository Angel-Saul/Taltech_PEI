package evaluaciones

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"sei-api/internal/apperr"
	"sei-api/internal/audit"
	"sei-api/internal/auth"
	"sei-api/internal/eventos"
	"sei-api/internal/platform/mysqldb"
	"sei-api/internal/validate"
)

// Asignacion relaciona un evaluador con un evento completo (ProyectoID nil) o con un
// proyecto del evento (Manual 12.3).
type Asignacion struct {
	ID           int64     `json:"id"`
	EventoID     int64     `json:"evento_id"`
	EvaluadorID  int64     `json:"evaluador_id"`
	Evaluador    string    `json:"evaluador"`
	Email        string    `json:"email"`
	Tipo         *string   `json:"tipo"` // interno | externo (perfil de evaluador), si lo tiene
	Alcance      string    `json:"alcance"`
	ProyectoID   *int64    `json:"proyecto_id"`
	Proyecto     *string   `json:"proyecto"`
	AsignadoPor  *int64    `json:"asignado_por"`
	AsignadoEn   time.Time `json:"asignado_en"`
	Evaluaciones int       `json:"evaluaciones"` // evaluaciones del evaluador en lo que cubre
}

// Alcances de una asignación.
const (
	AlcanceEvento   = "evento"
	AlcanceProyecto = "proyecto"
)

// AsignacionInput son los datos para asignar.
type AsignacionInput struct {
	EvaluadorID int64  `json:"evaluador_id"`
	ProyectoID  *int64 `json:"proyecto_id"`
}

const asignacionCols = `a.id, a.evento_id, a.evaluador_id, CONCAT(u.nombre, ' ', u.apellido), u.email, ev.tipo,
	a.proyecto_id, p.nombre, a.asignado_por, a.asignado_en,
	(SELECT COUNT(*) FROM evaluaciones x WHERE x.evaluador_id = a.evaluador_id AND x.evento_id = a.evento_id
		AND (a.proyecto_id IS NULL OR x.proyecto_id = a.proyecto_id))`

const asignacionFrom = ` FROM evaluador_asignaciones a
	JOIN usuarios u ON u.id = a.evaluador_id
	LEFT JOIN evaluadores ev ON ev.usuario_id = a.evaluador_id
	LEFT JOIN proyectos p ON p.id = a.proyecto_id`

func scanAsignacion(row interface{ Scan(...any) error }) (*Asignacion, error) {
	var a Asignacion
	var tipo, proyecto sql.NullString
	var proyectoID, por sql.NullInt64
	if err := row.Scan(&a.ID, &a.EventoID, &a.EvaluadorID, &a.Evaluador, &a.Email, &tipo,
		&proyectoID, &proyecto, &por, &a.AsignadoEn, &a.Evaluaciones); err != nil {
		return nil, err
	}
	a.Alcance = AlcanceEvento
	if proyectoID.Valid {
		a.Alcance = AlcanceProyecto
		a.ProyectoID = &proyectoID.Int64
	}
	if proyecto.Valid {
		a.Proyecto = &proyecto.String
	}
	if tipo.Valid {
		a.Tipo = &tipo.String
	}
	if por.Valid {
		a.AsignadoPor = &por.Int64
	}
	a.AsignadoEn = a.AsignadoEn.UTC()
	return &a, nil
}

func (s Service) loadAsignacion(ctx context.Context, q querier, id int64, lock bool) (*Asignacion, error) {
	sqlq := `SELECT ` + asignacionCols + asignacionFrom + ` WHERE a.id = ?`
	if lock {
		sqlq += ` FOR UPDATE OF a`
	}
	a, err := scanAsignacion(q.QueryRowContext(ctx, sqlq, id))
	if err == sql.ErrNoRows {
		return nil, apperr.NotFound("La asignación no existe.")
	}
	if err != nil {
		return nil, mysqldb.Translate(err)
	}
	return a, nil
}

// ListAsignaciones devuelve las asignaciones de un evento.
func (s Service) ListAsignaciones(ctx context.Context, eventoID int64) ([]*Asignacion, error) {
	if _, err := eventoEstado(ctx, s.DB, eventoID, false); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+asignacionCols+asignacionFrom+`
		WHERE a.evento_id = ? ORDER BY u.apellido, u.nombre, a.proyecto_id IS NOT NULL, p.nombre, a.id`, eventoID)
	if err != nil {
		return nil, mysqldb.Translate(err)
	}
	defer rows.Close()
	out := []*Asignacion{}
	for rows.Next() {
		a, err := scanAsignacion(rows)
		if err != nil {
			return nil, mysqldb.Translate(err)
		}
		out = append(out, a)
	}
	return out, mysqldb.Translate(rows.Err())
}

// CreateAsignacion asigna un evaluador a todo el evento o a un proyecto.
//   - El evaluador debe ser un usuario activo con el permiso evaluaciones.capturar (por su
//     rol o como permiso adicional).
//   - El proyecto debe ser del evento y no estar eliminado ni descartado.
//   - No se duplica: si ya cubre todo el evento, no se asigna además a un proyecto.
func (s Service) CreateAsignacion(ctx context.Context, p auth.Principal, eventoID int64, in AsignacionInput, meta audit.Meta) (*Asignacion, error) {
	v := validate.New()
	v.Positive("evaluador_id", in.EvaluadorID)
	if in.ProyectoID != nil && *in.ProyectoID < 1 {
		v.Add("proyecto_id", "Debe ser un id de proyecto válido, o null para todo el evento.")
	}
	if err := v.Err(); err != nil {
		return nil, err
	}
	var out *Asignacion
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		estado, err := eventoEstado(ctx, tx, eventoID, true)
		if err != nil {
			return err
		}
		if estado != eventos.EstBorrador && estado != eventos.EstEnCurso {
			return apperr.BusinessRule("El evento está " + estado + ": ya no se asignan evaluadores.")
		}
		if err := checkEvaluador(ctx, tx, in.EvaluadorID); err != nil {
			return err
		}
		if in.ProyectoID != nil {
			if err := checkProyectoDelEvento(ctx, tx, *in.ProyectoID, eventoID); err != nil {
				return err
			}
			var total int
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM evaluador_asignaciones
				WHERE evento_id = ? AND evaluador_id = ? AND proyecto_id IS NULL`, eventoID, in.EvaluadorID).Scan(&total); err != nil {
				return err
			}
			if total > 0 {
				return apperr.Conflict("El evaluador ya está asignado a todo el evento: ya cubre este proyecto.").
					WithDetails(map[string]string{"proyecto_id": "El evaluador ya cubre todo el evento."})
			}
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO evaluador_asignaciones (evento_id, evaluador_id, proyecto_id, asignado_por)
			VALUES (?, ?, ?, ?)`, eventoID, in.EvaluadorID, in.ProyectoID, p.UserID)
		if err != nil {
			return validate.Conflict(mysqldb.Translate(err), map[string][2]string{
				"uq_asignacion": {"evaluador_id", "El evaluador ya tiene esa asignación."},
			})
		}
		id, _ := res.LastInsertId()
		if out, err = s.loadAsignacion(ctx, tx, id, false); err != nil {
			return err
		}
		return recordAsignacion(ctx, tx, p, meta, "asignar", out, nil, asignacionAudit(out))
	})
	return out, err
}

// DeleteAsignacion quita una asignación. No se permite si el evaluador ya tiene
// evaluaciones que solo esta asignación respalda (el historial debe seguir siendo válido).
func (s Service) DeleteAsignacion(ctx context.Context, p auth.Principal, id int64, meta audit.Meta) error {
	return mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		a, err := s.loadAsignacion(ctx, tx, id, true)
		if err != nil {
			return err
		}
		var huerfanas int
		err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM evaluaciones x
			WHERE x.evaluador_id = ? AND x.evento_id = ? AND (? IS NULL OR x.proyecto_id = ?)
			AND NOT EXISTS (SELECT 1 FROM evaluador_asignaciones b WHERE b.id <> ? AND b.evaluador_id = x.evaluador_id
				AND b.evento_id = x.evento_id AND (b.proyecto_id IS NULL OR b.proyecto_id = x.proyecto_id))`,
			a.EvaluadorID, a.EventoID, a.ProyectoID, a.ProyectoID, a.ID).Scan(&huerfanas)
		if err != nil {
			return err
		}
		if huerfanas > 0 {
			return apperr.BusinessRule(fmt.Sprintf("El evaluador ya registró %d evaluación(es) con esta asignación: no se puede quitar.", huerfanas))
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM evaluador_asignaciones WHERE id = ?`, id); err != nil {
			return err
		}
		return recordAsignacion(ctx, tx, p, meta, "quitar_asignacion", a, asignacionAudit(a), nil)
	})
}

// checkEvaluador exige un usuario activo con el permiso evaluaciones.capturar.
func checkEvaluador(ctx context.Context, tx *sql.Tx, userID int64) error {
	var activo bool
	var mask uint64
	err := tx.QueryRowContext(ctx, `SELECT u.activo, COALESCE((SELECT BIT_OR(pm.bit_mask) FROM permisos pm
		WHERE pm.id IN (SELECT permiso_id FROM rol_permisos WHERE rol_id = u.rol_id)
		   OR pm.id IN (SELECT permiso_id FROM usuario_permisos WHERE usuario_id = u.id)), 0)
		FROM usuarios u WHERE u.id = ?`, userID).Scan(&activo, &mask)
	field := func(msg string) error {
		return apperr.Validation("Revisa los campos marcados.").WithDetails(map[string]string{"evaluador_id": msg})
	}
	switch {
	case err == sql.ErrNoRows:
		return field("El usuario no existe.")
	case err != nil:
		return err
	case !activo:
		return field("La cuenta del evaluador está desactivada.")
	case !auth.Grants(mask).Has(auth.PermEvaluacionesCapturar):
		return field("El usuario no puede evaluar (le falta el permiso evaluaciones.capturar).")
	}
	return nil
}

func checkProyectoDelEvento(ctx context.Context, tx *sql.Tx, proyectoID, eventoID int64) error {
	var ev int64
	var estatus string
	err := tx.QueryRowContext(ctx, `SELECT evento_id, estatus FROM proyectos WHERE id = ? AND eliminado_en IS NULL`, proyectoID).
		Scan(&ev, &estatus)
	field := func(msg string) error {
		return apperr.Validation("Revisa los campos marcados.").WithDetails(map[string]string{"proyecto_id": msg})
	}
	switch {
	case err == sql.ErrNoRows:
		return field("El proyecto no existe.")
	case err != nil:
		return err
	case ev != eventoID:
		return field("El proyecto no pertenece a este evento.")
	case estatus == "descartado":
		return field("El proyecto está descartado.")
	}
	return nil
}

func asignacionAudit(a *Asignacion) map[string]any {
	return map[string]any{"evaluador_id": a.EvaluadorID, "evaluador": a.Evaluador, "alcance": a.Alcance, "proyecto_id": a.ProyectoID}
}

func recordAsignacion(ctx context.Context, tx *sql.Tx, p auth.Principal, meta audit.Meta, action string, a *Asignacion, before, after any) error {
	extra := map[string]any{"evento_id": a.EventoID, "evaluador_id": a.EvaluadorID}
	if a.ProyectoID != nil {
		extra["proyecto_id"] = *a.ProyectoID
	}
	e := audit.Event{Category: audit.CatEvaluacion, Action: action, Entity: "evaluador_asignaciones",
		EntityID: audit.Int64(a.ID), Actor: p.Actor(), Meta: meta, Extra: extra}
	if before != nil {
		e.Before = before
	}
	if after != nil {
		e.After = after
	}
	_, err := audit.Insert(ctx, tx, e)
	return err
}
