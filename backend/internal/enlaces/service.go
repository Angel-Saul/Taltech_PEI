// Package enlaces da acceso a los evaluadores por enlace o código QR (tabla
// sesiones_evaluador, Manual 9.1).
//
// El coordinador genera un enlace para un evaluador asignado a un evento. El enlace lleva un
// token aleatorio de 256 bits; en la base solo se guarda su SHA-256. Al abrirlo, el frontend
// canjea el token en POST /api/v1/auth/enlace por un access token RESTRINGIDO:
//   - solo con el permiso evaluaciones.capturar (aunque el usuario tenga más permisos);
//   - sin refresh token: cuando expira (como máximo SEI_ACCESS_TOKEN_TTL), se vuelve a abrir el enlace;
//   - el enlace sirve mientras no expire ni se revoque, y mientras el evaluador siga activo,
//     asignado al evento y el evento esté en curso.
//
// Así un evaluador externo puede calificar desde su teléfono sin escribir contraseña,
// sin que el enlace abra el resto de su cuenta.
package enlaces

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"sei-api/internal/apperr"
	"sei-api/internal/audit"
	"sei-api/internal/auth"
	"sei-api/internal/eventos"
	"sei-api/internal/platform/mysqldb"
	"sei-api/internal/validate"
)

// MaxHoras es la vigencia máxima que se puede pedir para un enlace (30 días).
const MaxHoras = 720

// Service implementa los casos de uso de los enlaces.
type Service struct {
	DB     *sql.DB
	Tokens *auth.TokenManager
	Loc    *time.Location
	Now    func() time.Time
}

func (s Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// Enlace es un enlace de evaluador. Token y Ruta solo vienen al crearlo.
type Enlace struct {
	ID          int64     `json:"id"`
	EventoID    int64     `json:"evento_id"`
	EvaluadorID int64     `json:"evaluador_id"`
	Evaluador   string    `json:"evaluador"`
	Email       string    `json:"email"`
	ExpiraEn    time.Time `json:"expira_en"`
	Revocado    bool      `json:"revocado"`
	Vigente     bool      `json:"vigente"`
	CreadoEn    time.Time `json:"creado_en"`
	Token       string    `json:"token,omitempty"`
	Ruta        string    `json:"ruta,omitempty"`
}

// CreateInput son los datos para generar un enlace. Horas es opcional: sin ella, el enlace
// vale hasta el final del último día del evento.
type CreateInput struct {
	EvaluadorID int64 `json:"evaluador_id"`
	Horas       *int  `json:"horas"`
}

// FinDelEvento es el último instante del día de cierre del evento en la zona horaria de la
// universidad, en UTC (las fechas del evento son de calendario local).
func FinDelEvento(fechaCierre string, loc *time.Location) (time.Time, error) {
	d, err := time.ParseInLocation(eventos.DateLayout, fechaCierre, loc)
	if err != nil {
		return time.Time{}, err
	}
	return d.AddDate(0, 0, 1).Add(-time.Second).UTC(), nil
}

// Expiracion calcula cuándo vence un enlace: el fin del evento, o now + horas si es antes.
// Se trunca al segundo porque la columna es DATETIME.
func Expiracion(now, finEvento time.Time, horas *int) time.Time {
	exp := finEvento
	if horas != nil {
		if t := now.Add(time.Duration(*horas) * time.Hour); t.Before(exp) {
			exp = t
		}
	}
	return exp.Truncate(time.Second)
}

const enlaceCols = `s.id, s.evento_id, s.usuario_id, CONCAT(u.nombre, ' ', u.apellido), u.email, s.expira_en, s.revocado, s.creado_en`
const enlaceFrom = ` FROM sesiones_evaluador s JOIN usuarios u ON u.id = s.usuario_id`

func (s Service) scan(row interface{ Scan(...any) error }) (*Enlace, error) {
	var e Enlace
	if err := row.Scan(&e.ID, &e.EventoID, &e.EvaluadorID, &e.Evaluador, &e.Email, &e.ExpiraEn, &e.Revocado, &e.CreadoEn); err != nil {
		return nil, err
	}
	e.ExpiraEn, e.CreadoEn = e.ExpiraEn.UTC(), e.CreadoEn.UTC()
	e.Vigente = !e.Revocado && s.now().Before(e.ExpiraEn)
	return &e, nil
}

type eventoInfo struct {
	nombre, estado, fechaCierre string
}

func eventoDe(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id int64) (*eventoInfo, error) {
	var ev eventoInfo
	err := q.QueryRowContext(ctx, `SELECT nombre, estado, DATE_FORMAT(fecha_cierre, '%Y-%m-%d') FROM eventos
		WHERE id = ? AND eliminado_en IS NULL`, id).Scan(&ev.nombre, &ev.estado, &ev.fechaCierre)
	if err == sql.ErrNoRows {
		return nil, apperr.NotFound("El evento no existe.")
	}
	if err != nil {
		return nil, mysqldb.Translate(err)
	}
	return &ev, nil
}

// List devuelve los enlaces de un evento (sin los tokens, que no se guardan).
func (s Service) List(ctx context.Context, eventoID int64) ([]*Enlace, error) {
	if _, err := eventoDe(ctx, s.DB, eventoID); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+enlaceCols+enlaceFrom+` WHERE s.evento_id = ? ORDER BY s.creado_en DESC, s.id DESC`, eventoID)
	if err != nil {
		return nil, mysqldb.Translate(err)
	}
	defer rows.Close()
	out := []*Enlace{}
	for rows.Next() {
		e, err := s.scan(rows)
		if err != nil {
			return nil, mysqldb.Translate(err)
		}
		out = append(out, e)
	}
	return out, mysqldb.Translate(rows.Err())
}

// Create genera un enlace para un evaluador asignado al evento. Revoca los enlaces vigentes
// anteriores del mismo evaluador en el evento: solo hay uno activo a la vez.
func (s Service) Create(ctx context.Context, p auth.Principal, eventoID int64, in CreateInput, meta audit.Meta) (*Enlace, error) {
	v := validate.New()
	v.Positive("evaluador_id", in.EvaluadorID)
	if in.Horas != nil {
		v.IntRange("horas", *in.Horas, 1, MaxHoras)
	}
	if err := v.Err(); err != nil {
		return nil, err
	}
	var out *Enlace
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		ev, err := eventoDe(ctx, tx, eventoID)
		if err != nil {
			return err
		}
		if ev.estado != eventos.EstEnCurso {
			return apperr.BusinessRule("El evento está " + ev.estado + ": solo se generan enlaces para eventos en curso.")
		}
		fin, err := FinDelEvento(ev.fechaCierre, s.Loc)
		if err != nil {
			return err
		}
		now := s.now()
		if !now.Before(fin) {
			return apperr.BusinessRule("El evento ya terminó (cerró el " + ev.fechaCierre + "): no se generan enlaces.")
		}
		if err := checkEvaluadorAsignado(ctx, tx, in.EvaluadorID, eventoID); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE sesiones_evaluador SET revocado = 1
			WHERE usuario_id = ? AND evento_id = ? AND revocado = 0 AND expira_en > ?`, in.EvaluadorID, eventoID, now)
		if err != nil {
			return err
		}
		revocados, _ := res.RowsAffected()

		token, hash, err := auth.NewRefreshToken() // 256 bits aleatorios + SHA-256
		if err != nil {
			return err
		}
		exp := Expiracion(now, fin, in.Horas)
		res, err = tx.ExecContext(ctx, `INSERT INTO sesiones_evaluador (usuario_id, evento_id, token_hash, expira_en, creado_en)
			VALUES (?, ?, ?, ?, ?)`, in.EvaluadorID, eventoID, hash, exp, now.Truncate(time.Second))
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		out, err = s.scan(tx.QueryRowContext(ctx, `SELECT `+enlaceCols+enlaceFrom+` WHERE s.id = ?`, id))
		if err != nil {
			return err
		}
		out.Token = token
		// El token va en el fragmento (#): el navegador no lo envía a ningún servidor ni
		// lo deja en registros de acceso o en la cabecera Referer.
		out.Ruta = "/evaluar#token=" + token
		_, err = audit.Insert(ctx, tx, audit.Event{
			Category: audit.CatEvaluacion, Action: "crear_enlace", Entity: "sesiones_evaluador", EntityID: audit.Int64(id),
			Actor: p.Actor(), Meta: meta,
			Extra: map[string]any{"evento_id": eventoID, "evaluador_id": in.EvaluadorID, "enlaces_revocados": revocados},
			After: map[string]any{"evaluador": out.Evaluador, "expira_en": out.ExpiraEn},
		})
		return err
	})
	return out, err
}

// checkEvaluadorAsignado exige un usuario activo con evaluaciones.capturar y al menos una
// asignación en el evento.
func checkEvaluadorAsignado(ctx context.Context, tx *sql.Tx, userID, eventoID int64) error {
	var activo bool
	var mask uint64
	var asignaciones int
	err := tx.QueryRowContext(ctx, `SELECT u.activo,
		COALESCE((SELECT BIT_OR(pm.bit_mask) FROM permisos pm
			WHERE pm.id IN (SELECT permiso_id FROM rol_permisos WHERE rol_id = u.rol_id)
			   OR pm.id IN (SELECT permiso_id FROM usuario_permisos WHERE usuario_id = u.id)), 0),
		(SELECT COUNT(*) FROM evaluador_asignaciones a WHERE a.evaluador_id = u.id AND a.evento_id = ?)
		FROM usuarios u WHERE u.id = ?`, eventoID, userID).Scan(&activo, &mask, &asignaciones)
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
	case asignaciones == 0:
		return field("El evaluador no está asignado a este evento: asígnalo primero.")
	}
	return nil
}

// Revoke anula un enlace. Es idempotente.
func (s Service) Revoke(ctx context.Context, p auth.Principal, id int64, meta audit.Meta) error {
	return mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		e, err := s.scan(tx.QueryRowContext(ctx, `SELECT `+enlaceCols+enlaceFrom+` WHERE s.id = ? FOR UPDATE OF s`, id))
		if err == sql.ErrNoRows {
			return apperr.NotFound("El enlace no existe.")
		}
		if err != nil {
			return err
		}
		if e.Revocado {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE sesiones_evaluador SET revocado = 1 WHERE id = ?`, id); err != nil {
			return err
		}
		_, err = audit.Insert(ctx, tx, audit.Event{
			Category: audit.CatEvaluacion, Action: "revocar_enlace", Entity: "sesiones_evaluador", EntityID: audit.Int64(id),
			Actor: p.Actor(), Meta: meta, Extra: map[string]any{"evento_id": e.EventoID, "evaluador_id": e.EvaluadorID},
		})
		return err
	})
}

// ---------------------------------------------------------------- Canje

// Usuario es el evaluador de la sesión abierta con un enlace.
type Usuario struct {
	ID       int64    `json:"id"`
	Nombre   string   `json:"nombre"`
	Apellido string   `json:"apellido"`
	Email    string   `json:"email"`
	Rol      string   `json:"rol"`
	Permisos []string `json:"permisos"`
}

// Sesion es la respuesta del canje: un access token sin refresh token.
type Sesion struct {
	AccessToken  string    `json:"access_token"`
	TokenType    string    `json:"token_type"`
	ExpiresIn    int64     `json:"expires_in"`
	ExpiraEn     time.Time `json:"expira_en"`
	EnlaceExpira time.Time `json:"enlace_expira_en"`
	EventoID     int64     `json:"evento_id"`
	Evento       string    `json:"evento"`
	Usuario      Usuario   `json:"usuario"`
	Restringida  bool      `json:"restringida"`
}

var errEnlace = apperr.Unauthorized("El enlace no es válido o ya expiró. Pide uno nuevo al coordinador.")

// Canjear cambia el token de un enlace por una sesión restringida a evaluar.
// Todas las causas de rechazo dan el mismo mensaje; la causa queda en la auditoría.
func (s Service) Canjear(ctx context.Context, token string, meta audit.Meta) (*Sesion, error) {
	if token == "" || len(token) > 200 {
		return nil, apperr.Validation("Revisa los campos marcados.").WithDetails(map[string]string{"token": "Es obligatorio."})
	}
	var out *Sesion
	var outcome error
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		now := s.now()
		var id, uid, eventoID int64
		var exp time.Time
		var revocado, activo bool
		var mask uint64
		var nombre, apellido, email, rol, evNombre, evEstado string
		var evEliminado sql.NullTime
		var asignaciones int
		err := tx.QueryRowContext(ctx, `SELECT s.id, s.usuario_id, s.evento_id, s.expira_en, s.revocado,
			u.activo, u.nombre, u.apellido, u.email, r.nombre, e.nombre, e.estado, e.eliminado_en,
			COALESCE((SELECT BIT_OR(pm.bit_mask) FROM permisos pm
				WHERE pm.id IN (SELECT permiso_id FROM rol_permisos WHERE rol_id = u.rol_id)
				   OR pm.id IN (SELECT permiso_id FROM usuario_permisos WHERE usuario_id = u.id)), 0),
			(SELECT COUNT(*) FROM evaluador_asignaciones a WHERE a.evaluador_id = s.usuario_id AND a.evento_id = s.evento_id)
			FROM sesiones_evaluador s
			JOIN usuarios u ON u.id = s.usuario_id
			JOIN roles r ON r.id = u.rol_id
			JOIN eventos e ON e.id = s.evento_id
			WHERE s.token_hash = ?`, auth.HashRefreshToken(token)).
			Scan(&id, &uid, &eventoID, &exp, &revocado, &activo, &nombre, &apellido, &email, &rol,
				&evNombre, &evEstado, &evEliminado, &mask, &asignaciones)
		if errors.Is(err, sql.ErrNoRows) {
			outcome = errEnlace
			return nil
		}
		if err != nil {
			return err
		}
		grants := auth.Grants(mask)
		motivo := ""
		switch {
		case revocado:
			motivo = "revocado"
		case !now.Before(exp.UTC()):
			motivo = "expirado"
		case !activo:
			motivo = "cuenta_inactiva"
		case evEliminado.Valid || evEstado != eventos.EstEnCurso:
			motivo = "evento_no_en_curso"
		case !grants.Has(auth.PermEvaluacionesCapturar):
			motivo = "sin_permiso"
		case asignaciones == 0:
			motivo = "sin_asignacion"
		}
		actor := audit.Actor{UserID: uid, Email: email, Rol: rol}
		if motivo != "" {
			outcome = errEnlace
			return insertAudit(ctx, tx, "login_enlace_rechazado", id, uid, eventoID, actor, meta, map[string]any{"motivo": motivo})
		}

		restringidos := auth.Grants(auth.PermEvaluacionesCapturar)
		access, accessExp, err := s.Tokens.Issue(uid, email, rol, restringidos, false)
		if err != nil {
			return err
		}
		out = &Sesion{
			AccessToken: access, TokenType: "Bearer", ExpiresIn: int64(accessExp.Sub(now).Seconds()), ExpiraEn: accessExp,
			EnlaceExpira: exp.UTC(), EventoID: eventoID, Evento: evNombre, Restringida: true,
			Usuario: Usuario{ID: uid, Nombre: nombre, Apellido: apellido, Email: email, Rol: rol, Permisos: restringidos.Names()},
		}
		if _, err := tx.ExecContext(ctx, `UPDATE usuarios SET ultimo_acceso = ? WHERE id = ?`, now.Truncate(time.Second), uid); err != nil {
			return err
		}
		return insertAudit(ctx, tx, "login_enlace", id, uid, eventoID, actor, meta, nil)
	})
	if err != nil {
		return nil, err
	}
	if outcome != nil {
		return nil, outcome
	}
	return out, nil
}

func insertAudit(ctx context.Context, tx *sql.Tx, action string, enlaceID, uid, eventoID int64, actor audit.Actor, meta audit.Meta, extra map[string]any) error {
	x := map[string]any{"evento_id": eventoID, "enlace_id": enlaceID}
	for k, v := range extra {
		x[k] = v
	}
	_, err := audit.Insert(ctx, tx, audit.Event{
		Category: audit.CatAutenticacion, Action: action, Entity: "usuarios", EntityID: audit.Int64(uid),
		Actor: actor, Meta: meta, Extra: x,
	})
	return err
}
