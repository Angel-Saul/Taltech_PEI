// Package audit registra eventos de auditoría (RN-05).
//
// Los eventos se escriben en la tabla bitacora de MySQL, dentro de la MISMA
// transacción que el cambio de negocio (patrón outbox). Un proceso aparte los
// copiará a MongoDB (fase 3.4). Así nunca queda un cambio sin su registro.
package audit

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

// Categorías válidas (coinciden con el validador de db/mongo/init.js).
const (
	CatAutenticacion = "autenticacion"
	CatUsuario       = "usuario"
	CatCatalogo      = "catalogo"
	CatEvento        = "evento"
	CatProyecto      = "proyecto"
	CatRubrica       = "rubrica"
	CatEvaluacion    = "evaluacion"
	CatResultado     = "resultado"
)

// Meta describe la petición que originó el evento.
type Meta struct {
	RequestID string `json:"request_id,omitempty"`
	IP        string `json:"ip,omitempty"`
	UserAgent string `json:"user_agent,omitempty"`
	Method    string `json:"metodo,omitempty"`
	Path      string `json:"ruta,omitempty"`
}

// Actor es quien realizó la acción (vacío si no se conoce, p. ej. login fallido).
type Actor struct {
	UserID int64  `json:"usuario_id,omitempty"`
	Email  string `json:"email,omitempty"`
	Rol    string `json:"rol,omitempty"`
}

// Event es un evento de auditoría.
//
// NUNCA se deben incluir contraseñas, hashes ni tokens en Before, After o Extra.
type Event struct {
	Category string         // CatAutenticacion, CatProyecto, ...
	Action   string         // login, login_fallido, crear, publicar, completar...
	Entity   string         // tabla afectada: usuarios, proyectos, evaluaciones...
	EntityID *int64         // nil si no aplica
	Actor    Actor          //
	Before   any            // estado anterior (opcional)
	After    any            // estado nuevo (opcional)
	Extra    map[string]any // referencias para filtrar: evento_id, proyecto_id...
	Meta     Meta
}

// Execer es lo que necesita Insert: lo cumplen *sql.DB y *sql.Tx.
type Execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// Insert escribe el evento en bitacora. Debe llamarse con la misma *sql.Tx del cambio.
// Devuelve el UUID del evento.
func Insert(ctx context.Context, ex Execer, e Event) (string, error) {
	if e.Category == "" || e.Action == "" || e.Entity == "" {
		return "", fmt.Errorf("audit: categoría, acción y entidad son obligatorias")
	}
	id, err := NewUUID()
	if err != nil {
		return "", err
	}

	contexto := map[string]any{"request": e.Meta}
	if e.Actor != (Actor{}) {
		contexto["actor"] = e.Actor
	}
	for k, v := range e.Extra {
		contexto[k] = v
	}

	before, err := jsonOrNull(e.Before)
	if err != nil {
		return "", err
	}
	after, err := jsonOrNull(e.After)
	if err != nil {
		return "", err
	}
	ctxJSON, err := json.Marshal(contexto)
	if err != nil {
		return "", fmt.Errorf("audit: contexto: %w", err)
	}

	var userID any
	if e.Actor.UserID > 0 {
		userID = e.Actor.UserID
	}
	var entityID any
	if e.EntityID != nil {
		entityID = *e.EntityID
	}
	var ip any
	if e.Meta.IP != "" {
		ip = truncate(e.Meta.IP, 45)
	}

	_, err = ex.ExecContext(ctx, `
		INSERT INTO bitacora
			(evento_uuid, usuario_id, categoria, entidad, entidad_id, accion,
			 valores_anteriores, valores_nuevos, contexto, ip)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, userID, e.Category, truncate(e.Entity, 50), entityID, truncate(e.Action, 40),
		before, after, string(ctxJSON), ip)
	if err != nil {
		return "", fmt.Errorf("audit: insertar en bitacora: %w", err)
	}
	return id, nil
}

// NewUUID genera un UUID versión 4 con crypto/rand.
func NewUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("audit: generar uuid: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40 // versión 4
	b[8] = (b[8] & 0x3f) | 0x80 // variante RFC 4122
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32], nil
}

func jsonOrNull(v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("audit: serializar valores: %w", err)
	}
	return string(b), nil
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// Int64 es un atajo para pasar IDs a Event.EntityID.
func Int64(v int64) *int64 { return &v }
