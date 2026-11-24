package evaluaciones

import (
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"sei-api/internal/apperr"
	"sei-api/internal/auth"
	"sei-api/internal/httpx"
	"sei-api/internal/proyectos"
)

const maxBody = 128 << 10

// Handler expone las asignaciones de evaluadores y las evaluaciones.
type Handler struct {
	svc   Service
	guard *auth.Guard
	log   *slog.Logger
}

// NewHandler crea el manejador.
func NewHandler(svc Service, guard *auth.Guard, log *slog.Logger) *Handler {
	return &Handler{svc: svc, guard: guard, log: log}
}

// Register registra las rutas.
//   - Asignaciones: evaluadores.asignar (coordinador y administrador, Manual 12.3).
//   - Captura: evaluaciones.capturar, y solo sobre lo asignado al propio evaluador (Manual 9).
//   - Reabrir una completada: su evaluador (evaluaciones.capturar) o el coordinador (evaluadores.asignar).
//   - Consulta de evaluaciones de un proyecto: proyectos.ver_todos (todas) o
//     evaluaciones.capturar (solo las propias).
func (h *Handler) Register(mux *http.ServeMux) {
	with := func(f http.HandlerFunc, check func(...auth.Permission) httpx.Middleware, perms ...auth.Permission) http.Handler {
		return httpx.Chain(f, h.guard.Authenticate(false), check(perms...))
	}
	assign := func(f http.HandlerFunc) http.Handler { return with(f, h.guard.Require, auth.PermEvaluadoresAsignar) }
	capture := func(f http.HandlerFunc) http.Handler { return with(f, h.guard.Require, auth.PermEvaluacionesCapturar) }
	read := func(f http.HandlerFunc) http.Handler {
		return with(f, h.guard.RequireAny, auth.PermProyectosVerTodos, auth.PermEvaluacionesCapturar)
	}

	mux.Handle("GET /api/v1/eventos/{id}/asignaciones", assign(h.listAsignaciones))
	mux.Handle("POST /api/v1/eventos/{id}/asignaciones", assign(h.createAsignacion))
	mux.Handle("DELETE /api/v1/asignaciones/{id}", assign(h.deleteAsignacion))

	mux.Handle("GET /api/v1/mis-evaluaciones", capture(h.misProyectos))
	mux.Handle("POST /api/v1/proyectos/{id}/evaluaciones", capture(h.iniciar))
	mux.Handle("GET /api/v1/proyectos/{id}/evaluaciones", read(h.listByProyecto))
	mux.Handle("GET /api/v1/evaluaciones/{id}", read(h.get))
	mux.Handle("PUT /api/v1/evaluaciones/{id}/detalles", capture(h.capturar))
	mux.Handle("POST /api/v1/evaluaciones/{id}/completar", capture(h.completar))
	mux.Handle("POST /api/v1/evaluaciones/{id}/reabrir",
		with(h.reabrir, h.guard.RequireAny, auth.PermEvaluacionesCapturar, auth.PermEvaluadoresAsignar))
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	httpx.Error(w, r, h.log, err)
}

// ---------------------------------------------------------------- Asignaciones

func (h *Handler) listAsignaciones(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	items, err := h.svc.ListAsignaciones(r.Context(), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createAsignacion(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var in AsignacionInput
	if err := httpx.DecodeJSON(w, r, &in, maxBody); err != nil {
		h.fail(w, r, err)
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	out, err := h.svc.CreateAsignacion(r.Context(), p, id, in, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, out)
}

func (h *Handler) deleteAsignacion(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	if err := h.svc.DeleteAsignacion(r.Context(), p, id, httpx.AuditMeta(r)); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------------------------------------------------------------- Evaluaciones

var estatusValidos = []string{proyectos.StRegistrado, proyectos.StPreseleccionado, proyectos.StEvaluado, proyectos.StDescartado}

func (h *Handler) misProyectos(w http.ResponseWriter, r *http.Request) {
	pg, err := httpx.ParsePaging(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	fields := map[string]string{}
	f := FiltroAsignados{
		EventoID: httpx.QueryInt64(r, "evento_id", fields),
		Estatus:  strings.TrimSpace(r.URL.Query().Get("estatus")),
	}
	if f.Estatus != "" && !slices.Contains(estatusValidos, f.Estatus) {
		fields["estatus"] = "Debe ser uno de: " + strings.Join(estatusValidos, ", ") + "."
	}
	if len(fields) > 0 {
		h.fail(w, r, apperr.Validation("Revisa los filtros.").WithDetails(fields))
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	items, total, err := h.svc.MisProyectos(r.Context(), p, f, pg)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.NewPage(items, total, pg))
}

func (h *Handler) iniciar(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var in IniciarInput
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &in, maxBody); err != nil {
			h.fail(w, r, err)
			return
		}
	}
	p, _ := auth.PrincipalFrom(r.Context())
	out, creada, err := h.svc.Iniciar(r.Context(), p, id, in, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	status := http.StatusOK
	if creada {
		status = http.StatusCreated
	}
	w.Header().Set("Location", "/api/v1/evaluaciones/"+strconv.FormatInt(out.ID, 10))
	httpx.JSON(w, status, out)
}

func (h *Handler) listByProyecto(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	out, err := h.svc.ListByProyecto(r.Context(), p, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	out, err := h.svc.Get(r.Context(), p, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) capturar(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var in CapturaInput
	if err := httpx.DecodeJSON(w, r, &in, maxBody); err != nil {
		h.fail(w, r, err)
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	out, err := h.svc.Capturar(r.Context(), p, id, in, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) completar(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	out, err := h.svc.Completar(r.Context(), p, id, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) reabrir(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var in ReabrirInput
	if err := httpx.DecodeJSON(w, r, &in, maxBody); err != nil {
		h.fail(w, r, err)
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	out, err := h.svc.Reabrir(r.Context(), p, id, in, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}
