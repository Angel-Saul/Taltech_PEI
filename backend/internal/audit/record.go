package audit

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"
)

// Record es una fila de la tabla bitacora (el outbox).
type Record struct {
	ID        int64
	UUID      string
	UsuarioID *int64
	Categoria string
	Entidad   string
	EntidadID *int64
	Accion    string
	Antes     []byte // JSON o nil
	Despues   []byte // JSON o nil
	Contexto  []byte // JSON o nil
	IP        string
	CreadoEn  time.Time
}

// Doc es el documento de la colección audit_events en MongoDB.
// Las etiquetas bson deben respetar el validador de db/mongo/init.js.
type Doc struct {
	EventID    string         `bson:"event_id"    json:"event_id"`
	MySQLID    int64          `bson:"mysql_id"    json:"-"`
	OcurridoEn time.Time      `bson:"ocurrido_en" json:"ocurrido_en"`
	Categoria  string         `bson:"categoria"   json:"categoria"`
	Accion     string         `bson:"accion"      json:"accion"`
	Actor      *DocActor      `bson:"actor"       json:"actor"`
	Entidad    DocEntity      `bson:"entidad"     json:"entidad"`
	Contexto   map[string]any `bson:"contexto"    json:"contexto,omitempty"`
	Cambios    *DocChanges    `bson:"cambios"     json:"cambios,omitempty"`
	Request    map[string]any `bson:"request"     json:"request,omitempty"`
}

// DocActor es quien hizo la acción.
type DocActor struct {
	UsuarioID *int64 `bson:"usuario_id"      json:"usuario_id"`
	Email     string `bson:"email,omitempty" json:"email,omitempty"`
	Rol       string `bson:"rol,omitempty"   json:"rol,omitempty"`
}

// DocEntity es el registro de MySQL afectado.
type DocEntity struct {
	Tipo string `bson:"tipo" json:"tipo"`
	ID   *int64 `bson:"id"   json:"id"`
}

// DocChanges guarda el estado anterior y el nuevo.
type DocChanges struct {
	Antes   any `bson:"antes"   json:"antes"`
	Despues any `bson:"despues" json:"despues"`
}

// ToDoc convierte una fila de bitacora en el documento de MongoDB.
//
// Nunca falla: si un JSON guardado estuviera dañado, se conserva como texto en "_raw"
// para que una sola fila no bloquee la publicación de todas las demás.
func ToDoc(r Record) Doc {
	d := Doc{
		EventID:    r.UUID,
		MySQLID:    r.ID,
		OcurridoEn: r.CreadoEn.UTC(),
		Categoria:  r.Categoria,
		Accion:     r.Accion,
		Entidad:    DocEntity{Tipo: r.Entidad, ID: r.EntidadID},
	}

	ctx, _ := parseJSON(r.Contexto).(map[string]any)

	// Actor: lo que guardó Insert en contexto.actor; si no hay, la columna usuario_id.
	if a, ok := ctx["actor"].(map[string]any); ok {
		actor := &DocActor{UsuarioID: r.UsuarioID}
		if v, ok := a["usuario_id"].(int64); ok && actor.UsuarioID == nil {
			actor.UsuarioID = &v
		}
		actor.Email, _ = a["email"].(string)
		actor.Rol, _ = a["rol"].(string)
		d.Actor = actor
	} else if r.UsuarioID != nil {
		d.Actor = &DocActor{UsuarioID: r.UsuarioID}
	}

	// Datos de la petición
	if req, ok := ctx["request"].(map[string]any); ok && len(req) > 0 {
		d.Request = req
	}
	if r.IP != "" {
		if d.Request == nil {
			d.Request = map[string]any{}
		}
		if _, has := d.Request["ip"]; !has {
			d.Request["ip"] = r.IP
		}
	}

	// El resto del contexto: referencias para filtrar (evento_id, proyecto_id, motivo...)
	if ctx != nil {
		rest := map[string]any{}
		for k, v := range ctx {
			if k != "actor" && k != "request" {
				rest[k] = v
			}
		}
		if len(rest) > 0 {
			d.Contexto = rest
		}
	} else if len(bytes.TrimSpace(r.Contexto)) > 0 && string(bytes.TrimSpace(r.Contexto)) != "null" {
		d.Contexto = map[string]any{"_raw": string(r.Contexto)}
	}

	antes, despues := parseJSON(r.Antes), parseJSON(r.Despues)
	if antes != nil || despues != nil {
		d.Cambios = &DocChanges{Antes: antes, Despues: despues}
	}
	return d
}

// parseJSON decodifica JSON convirtiendo los números enteros a int64 (MongoDB los guarda
// como long, que es lo que exige el validador para los IDs). nil si está vacío.
func parseJSON(b []byte) any {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return map[string]any{"_raw": string(b)}
	}
	return normalize(v)
}

func normalize(v any) any {
	switch t := v.(type) {
	case json.Number:
		if !strings.ContainsAny(t.String(), ".eE") {
			if i, err := t.Int64(); err == nil {
				return i
			}
		}
		f, _ := t.Float64()
		return f
	case map[string]any:
		for k, x := range t {
			t[k] = normalize(x)
		}
		return t
	case []any:
		for i, x := range t {
			t[i] = normalize(x)
		}
		return t
	default:
		return v
	}
}
