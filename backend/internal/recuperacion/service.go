// Package recuperacion implementa "olvidé mi contraseña" con la tabla tokens_recuperacion
// (Manual 11.4).
//
//  1. POST /api/v1/auth/recuperar {email}: si la cuenta existe y está activa, se guarda el
//     SHA-256 de un token aleatorio de 256 bits y se envía por correo un enlace al frontend
//     (SEI_FRONTEND_URL + "/restablecer#token=..."). La respuesta es SIEMPRE la misma, exista
//     o no el correo, para no revelar qué cuentas hay.
//  2. POST /api/v1/auth/restablecer {token, password}: el token sirve una sola vez y vence
//     en SEI_RESET_TTL. Cambia la contraseña, quita el bloqueo y la contraseña temporal,
//     marca el correo como verificado y cierra todas las sesiones de la cuenta.
package recuperacion

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"strings"
	"time"

	"sei-api/internal/apperr"
	"sei-api/internal/audit"
	"sei-api/internal/auth"
	pmail "sei-api/internal/platform/mail"
	"sei-api/internal/platform/mysqldb"
	"sei-api/internal/validate"
)

// Espera mínima entre dos correos de recuperación para la misma cuenta (evita usar la API
// para llenar el buzón de alguien).
const MinIntervalo = time.Minute

// Service implementa la recuperación de contraseña.
type Service struct {
	DB     *sql.DB
	Hasher auth.Hasher
	// Mailer nil = recuperación desactivada (producción sin SMTP): responde 503.
	Mailer      pmail.Sender
	FrontendURL string
	TTL         time.Duration
	Log         *slog.Logger
	Now         func() time.Time
}

func (s Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// Aceptada es la respuesta (idéntica) de una solicitud.
type Aceptada struct {
	Mensaje string `json:"mensaje"`
}

var respuesta = &Aceptada{Mensaje: "Si el correo está registrado y activo, recibirás un enlace para restablecer tu contraseña. Revisa también la carpeta de spam."}

// Enlace arma el enlace del correo. El token va en el fragmento (#) para que el navegador
// no lo envíe al servidor del frontend ni lo deje en registros.
func Enlace(frontend, token string) string {
	return strings.TrimRight(frontend, "/") + "/restablecer#token=" + token
}

// Cuerpo es el texto del correo.
func Cuerpo(nombre, enlace string, ttl time.Duration) string {
	return fmt.Sprintf(`Hola, %s:

Recibimos una solicitud para restablecer tu contraseña de la Plataforma de Evaluación de Integradoras (PEI).

Abre este enlace para elegir una contraseña nueva:
%s

El enlace sirve una sola vez y vence en %s. Al usarlo se cerrarán todas tus sesiones abiertas.

Si no lo pediste, ignora este correo: tu contraseña no cambiará.

— PEI · Universidad Tecnológica de Xicotepec de Juárez
`, nombre, enlace, duracion(ttl))
}

func duracion(d time.Duration) string {
	if d%time.Hour == 0 {
		h := int(d / time.Hour)
		if h == 1 {
			return "1 hora"
		}
		return fmt.Sprintf("%d horas", h)
	}
	return fmt.Sprintf("%d minutos", int(d/time.Minute))
}

// Solicitar registra la solicitud y envía el correo. El correo se envía después de
// confirmar la transacción; si falla, se registra en el log (al usuario se le responde igual).
func (s Service) Solicitar(ctx context.Context, email string, meta audit.Meta) (*Aceptada, error) {
	if s.Mailer == nil {
		return nil, apperr.Unavailable("La recuperación por correo no está configurada. Pide al administrador una contraseña temporal.")
	}
	email = auth.NormalizeEmail(email)
	if a, err := mail.ParseAddress(email); email == "" || err != nil || a.Address != email {
		return nil, apperr.Validation("Revisa los campos marcados.").WithDetails(map[string]string{"email": "Escribe un correo válido."})
	}

	var envio *pmail.Message
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		now := s.now()
		var uid int64
		var nombre, rol string
		var activo bool
		err := tx.QueryRowContext(ctx, `SELECT u.id, u.nombre, u.activo, r.nombre FROM usuarios u JOIN roles r ON r.id = u.rol_id
			WHERE u.email = ? FOR UPDATE OF u`, email).Scan(&uid, &nombre, &activo, &rol)
		ev := audit.Event{Category: audit.CatAutenticacion, Action: "recuperacion_solicitada", Entity: "usuarios", Meta: meta}
		if errors.Is(err, sql.ErrNoRows) {
			ev.Extra = map[string]any{"email_intentado": email, "motivo": "correo_inexistente"}
			_, err = audit.Insert(ctx, tx, ev)
			return err
		}
		if err != nil {
			return err
		}
		ev.EntityID, ev.Actor = audit.Int64(uid), audit.Actor{UserID: uid, Email: email, Rol: rol}
		if !activo {
			ev.Extra = map[string]any{"motivo": "cuenta_inactiva"}
			_, err = audit.Insert(ctx, tx, ev)
			return err
		}
		var recientes int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM tokens_recuperacion WHERE usuario_id = ? AND creado_en > ?`,
			uid, now.Add(-MinIntervalo)).Scan(&recientes); err != nil {
			return err
		}
		if recientes > 0 {
			ev.Extra = map[string]any{"motivo": "solicitud_repetida"}
			_, err = audit.Insert(ctx, tx, ev)
			return err
		}
		// Solo un enlace vigente por cuenta: los anteriores se invalidan.
		if _, err := tx.ExecContext(ctx, `UPDATE tokens_recuperacion SET usado_en = ? WHERE usuario_id = ? AND usado_en IS NULL AND expira_en > ?`,
			now.Truncate(time.Second), uid, now); err != nil {
			return err
		}
		token, hash, err := auth.NewRefreshToken() // 256 bits aleatorios + SHA-256
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO tokens_recuperacion (usuario_id, token_hash, expira_en, creado_en) VALUES (?, ?, ?, ?)`,
			uid, hash, now.Add(s.TTL).Truncate(time.Second), now.Truncate(time.Second)); err != nil {
			return err
		}
		envio = &pmail.Message{To: email, Subject: "Restablece tu contraseña de PEI",
			Body: Cuerpo(nombre, Enlace(s.FrontendURL, token), s.TTL)}
		ev.Extra = map[string]any{"enviado": true}
		_, err = audit.Insert(ctx, tx, ev)
		return err
	})
	if err != nil {
		return nil, err
	}
	if envio != nil {
		sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
		defer cancel()
		if err := s.Mailer.Send(sctx, *envio); err != nil && s.Log != nil {
			s.Log.Error("no se pudo enviar el correo de recuperación", "para", envio.To, "error", err)
		}
	}
	return respuesta, nil
}

var errToken = apperr.Validation("El enlace no es válido o ya venció. Pide uno nuevo.").
	WithDetails(map[string]string{"token": "El enlace no es válido o ya venció."})

// Restablecer cambia la contraseña con un token vigente.
func (s Service) Restablecer(ctx context.Context, token, password string, meta audit.Meta) error {
	v := validate.New()
	if strings.TrimSpace(token) == "" || len(token) > 200 {
		v.Add("token", "Es obligatorio.")
	}
	if msg := auth.ValidatePassword(password); msg != "" {
		v.Add("password", msg)
	}
	if err := v.Err(); err != nil {
		return err
	}
	hash, err := s.Hasher.Hash(password) // fuera de la transacción: bcrypt tarda
	if err != nil {
		return err
	}
	var outcome error
	err = mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		now := s.now()
		var id, uid int64
		var exp time.Time
		var usado sql.NullTime
		var activo bool
		var email, rol string
		err := tx.QueryRowContext(ctx, `SELECT t.id, t.usuario_id, t.expira_en, t.usado_en, u.activo, u.email, r.nombre
			FROM tokens_recuperacion t JOIN usuarios u ON u.id = t.usuario_id JOIN roles r ON r.id = u.rol_id
			WHERE t.token_hash = ? FOR UPDATE OF t, u`, auth.HashRefreshToken(token)).
			Scan(&id, &uid, &exp, &usado, &activo, &email, &rol)
		if errors.Is(err, sql.ErrNoRows) {
			outcome = errToken
			return nil
		}
		if err != nil {
			return err
		}
		actor := audit.Actor{UserID: uid, Email: email, Rol: rol}
		motivo := ""
		switch {
		case usado.Valid:
			motivo = "token_usado"
		case !now.Before(exp.UTC()):
			motivo = "token_vencido"
		case !activo:
			motivo = "cuenta_inactiva"
		}
		if motivo != "" {
			outcome = errToken
			_, err := audit.Insert(ctx, tx, audit.Event{Category: audit.CatAutenticacion, Action: "restablecer_rechazado",
				Entity: "usuarios", EntityID: audit.Int64(uid), Actor: actor, Meta: meta, Extra: map[string]any{"motivo": motivo}})
			return err
		}
		ts := now.Truncate(time.Second)
		if _, err := tx.ExecContext(ctx, `UPDATE usuarios SET password_hash = ?, debe_cambiar_password = 0,
			intentos_fallidos = 0, bloqueado_hasta = NULL, email_verificado_en = COALESCE(email_verificado_en, ?)
			WHERE id = ?`, hash, ts, uid); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE tokens_recuperacion SET usado_en = ? WHERE id = ?`, ts, id); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE tokens_refresh SET revocado = 1 WHERE usuario_id = ? AND revocado = 0`, uid)
		if err != nil {
			return err
		}
		cerradas, _ := res.RowsAffected()
		_, err = audit.Insert(ctx, tx, audit.Event{Category: audit.CatAutenticacion, Action: "password_restablecida",
			Entity: "usuarios", EntityID: audit.Int64(uid), Actor: actor, Meta: meta,
			Extra: map[string]any{"sesiones_cerradas": cerradas}})
		return err
	})
	if err != nil {
		return err
	}
	return outcome
}
