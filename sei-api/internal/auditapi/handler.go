// Package auditapi expone la consulta de auditoría (RN-05: trazabilidad consultable
// por los actores autorizados).
package auditapi

import (
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"sei-api/internal/apperr"
	"sei-api/internal/audit"
	"sei-api/internal/auth"
	"sei-api/internal/httpx"
)

// Límites de paginación.
const (
	DefaultLimit = 50
	MaxLimit     = 200
)

var categories = []string{
	audit.CatAutenticacion, audit.CatUsuario, audit.CatCatalogo, audit.CatEvento,
	audit.CatProyecto, audit.CatRubrica, audit.CatEvaluacion, audit.CatResultado, "general",
}

// Handler expone GET /api/v1/auditoria y GET /api/v1/proyectos/{id}/historial.
type Handler struct {
	svc   *audit.QueryService
	guard *auth.Guard
	log   *slog.Logger
}

// NewHandler crea el manejador.
func NewHandler(svc *audit.QueryService, guard *auth.Guard, log *slog.Logger) *Handler {
	return &Handler{svc: svc, guard: guard, log: log}
}

// Register registra las rutas. Ambas exigen el permiso reportes.ver.
func (h *Handler) Register(mux *http.ServeMux) {
	protect := func(f http.HandlerFunc) http.Handler {
		return httpx.Chain(f, h.guard.Authenticate(false), h.guard.Require(auth.PermReportesVer))
	}
	mux.Handle("GET /api/v1/auditoria", protect(h.list))
	mux.Handle("GET /api/v1/proyectos/{id}/historial", protect(h.projectHistory))
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	q, err := ParseQuery(r)
	if err != nil {
		httpx.Error(w, r, h.log, err)
		return
	}
	h.respond(w, r, q)
}

func (h *Handler) projectHistory(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		httpx.Error(w, r, h.log, apperr.Validation("El id del proyecto no es válido."))
		return
	}
	q, perr := ParseQuery(r)
	if perr != nil {
		httpx.Error(w, r, h.log, perr)
		return
	}
	q.ProyectoID = &id
	h.respond(w, r, q)
}

func (h *Handler) respond(w http.ResponseWriter, r *http.Request, q audit.Query) {
	res, err := h.svc.Find(r.Context(), q)
	if err != nil {
		httpx.Error(w, r, h.log, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, res)
}

// ParseQuery lee y valida los filtros de la URL. Los errores se devuelven juntos, por campo.
func ParseQuery(r *http.Request) (audit.Query, error) {
	v := r.URL.Query()
	fields := map[string]string{}
	q := audit.Query{Page: 1, Limit: DefaultLimit}

	id := func(name string) *int64 {
		s := strings.TrimSpace(v.Get(name))
		if s == "" {
			return nil
		}
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil || n < 1 {
			fields[name] = "Debe ser un número entero positivo."
			return nil
		}
		return &n
	}
	q.UsuarioID = id("usuario_id")
	q.EntidadID = id("entidad_id")
	q.EventoID = id("evento_id")
	q.ProyectoID = id("proyecto_id")

	if e := strings.TrimSpace(v.Get("entidad")); e != "" {
		if len(e) > 50 || strings.ContainsAny(e, " $.{}") {
			fields["entidad"] = "Nombre de entidad inválido."
		} else {
			q.Entidad = e
		}
	}
	if c := strings.TrimSpace(v.Get("categoria")); c != "" {
		if !slices.Contains(categories, c) {
			fields["categoria"] = "Debe ser una de: " + strings.Join(categories, ", ") + "."
		} else {
			q.Categoria = c
		}
	}
	if a := strings.TrimSpace(v.Get("accion")); a != "" {
		if len(a) > 40 || strings.ContainsAny(a, " $.{}") {
			fields["accion"] = "Acción inválida."
		} else {
			q.Accion = a
		}
	}

	q.Desde = parseDate(v.Get("desde"), false, "desde", fields)
	q.Hasta = parseDate(v.Get("hasta"), true, "hasta", fields)
	if q.Desde != nil && q.Hasta != nil && !q.Desde.Before(*q.Hasta) {
		fields["hasta"] = "Debe ser posterior a 'desde'."
	}

	if s := v.Get("page"); s != "" {
		if n, err := strconv.Atoi(s); err != nil || n < 1 || n > 100000 {
			fields["page"] = "Debe ser un entero mayor que 0."
		} else {
			q.Page = n
		}
	}
	if s := v.Get("limit"); s != "" {
		if n, err := strconv.Atoi(s); err != nil || n < 1 || n > MaxLimit {
			fields["limit"] = "Debe estar entre 1 y " + strconv.Itoa(MaxLimit) + "."
		} else {
			q.Limit = n
		}
	}

	if len(fields) > 0 {
		return q, apperr.Validation("Revisa los filtros de la consulta.").WithDetails(fields)
	}
	return q, nil
}

// parseDate acepta RFC 3339 (2026-12-02T10:00:00Z) o solo la fecha (2026-12-02).
// Con solo la fecha, "hasta" incluye ese día completo (se toma el día siguiente como límite).
func parseDate(s string, endOfDay bool, name string, fields map[string]string) *time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		t = t.UTC()
		return &t
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		if endOfDay {
			t = t.AddDate(0, 0, 1)
		}
		return &t
	}
	fields[name] = "Usa el formato AAAA-MM-DD o una fecha RFC 3339."
	return nil
}
