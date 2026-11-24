package audit

import (
	"context"
	"log/slog"
	"time"
)

// Query son los filtros de la consulta de auditoría (RN-05). Todos son opcionales.
type Query struct {
	UsuarioID  *int64
	Entidad    string
	EntidadID  *int64
	EventoID   *int64
	ProyectoID *int64 // eventos del proyecto: entidad proyectos con ese id, o contexto.proyecto_id
	Categoria  string
	Accion     string
	Desde      *time.Time // incluido
	Hasta      *time.Time // excluido
	Page       int        // desde 1
	Limit      int
}

// Offset calcula cuántos registros saltar.
func (q Query) Offset() int64 { return int64((q.Page - 1) * q.Limit) }

// Reader consulta eventos ya convertidos a Doc, del más reciente al más antiguo.
type Reader interface {
	Find(ctx context.Context, q Query) ([]Doc, int64, error)
}

// Result es la respuesta de la consulta.
type Result struct {
	Items []Doc `json:"items"`
	Total int64 `json:"total"`
	Page  int   `json:"page"`
	Limit int   `json:"limit"`
	// Fuente indica de dónde salieron los datos: "mongodb" o "mysql" (respaldo).
	Fuente string `json:"fuente"`
	// PendientesDePublicar: eventos que aún no llegan a MongoDB (consistencia eventual).
	PendientesDePublicar *int64 `json:"pendientes_de_publicar,omitempty"`
	Aviso                string `json:"aviso,omitempty"`
}

// QueryService consulta MongoDB y, si no está disponible, MySQL.
type QueryService struct {
	primary  Reader // MongoDB; puede ser nil
	fallback Reader // MySQL (bitacora)
	outbox   Outbox
	log      *slog.Logger
}

// NewQueryService crea el servicio de consulta.
func NewQueryService(primary, fallback Reader, outbox Outbox, log *slog.Logger) *QueryService {
	return &QueryService{primary: primary, fallback: fallback, outbox: outbox, log: log}
}

// Find ejecuta la consulta. MongoDB es la fuente normal; si falla, responde MySQL
// con los mismos filtros, para que la consulta nunca deje de funcionar.
func (s *QueryService) Find(ctx context.Context, q Query) (*Result, error) {
	res := &Result{Page: q.Page, Limit: q.Limit}

	if s.primary != nil {
		items, total, err := s.primary.Find(ctx, q)
		if err == nil {
			res.Items, res.Total, res.Fuente = items, total, "mongodb"
			if n, err := s.outbox.Pending(ctx); err == nil && n > 0 {
				res.PendientesDePublicar = &n
				res.Aviso = "Hay eventos recientes que todavía se están copiando a MongoDB."
			}
			return res.normalize(), nil
		}
		s.log.Warn("consulta de auditoría en MongoDB falló; se usa MySQL", "error", err)
		res.Aviso = "MongoDB no está disponible: los datos vienen de MySQL."
	}

	items, total, err := s.fallback.Find(ctx, q)
	if err != nil {
		return nil, err
	}
	res.Items, res.Total, res.Fuente = items, total, "mysql"
	return res.normalize(), nil
}

func (r *Result) normalize() *Result {
	if r.Items == nil {
		r.Items = []Doc{}
	}
	return r
}
