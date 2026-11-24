package rubricas

import (
	"log/slog"
	"net/http"
	"strconv"

	"sei-api/internal/auth"
	"sei-api/internal/httpx"
)

const maxBody = 256 << 10 // una rúbrica completa con 20 criterios y sus niveles cabe de sobra

// Handler expone las rúbricas.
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
//   - Consulta: rubricas.gestionar (ve también borradores) o evaluaciones.capturar (solo
//     publicadas y bloqueadas, para saber con qué se evalúa).
//   - Cambios: rubricas.gestionar (coordinador y administrador, Manual 12.3).
func (h *Handler) Register(mux *http.ServeMux) {
	read := func(f http.HandlerFunc) http.Handler {
		return httpx.Chain(f, h.guard.Authenticate(false),
			h.guard.RequireAny(auth.PermRubricasGestionar, auth.PermEvaluacionesCapturar))
	}
	manage := func(f http.HandlerFunc) http.Handler {
		return httpx.Chain(f, h.guard.Authenticate(false), h.guard.Require(auth.PermRubricasGestionar))
	}
	mux.Handle("GET /api/v1/eventos/{id}/rubricas", read(h.list))
	mux.Handle("POST /api/v1/eventos/{id}/rubricas", manage(h.create))
	mux.Handle("GET /api/v1/rubricas/{id}", read(h.get))
	mux.Handle("PATCH /api/v1/rubricas/{id}", manage(h.update))
	mux.Handle("PUT /api/v1/rubricas/{id}/criterios", manage(h.setCriterios))
	mux.Handle("POST /api/v1/rubricas/{id}/publicar", manage(h.publish))
	mux.Handle("POST /api/v1/rubricas/{id}/despublicar", manage(h.unpublish))
	mux.Handle("DELETE /api/v1/rubricas/{id}", manage(h.delete))
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	httpx.Error(w, r, h.log, err)
}

func gestiona(r *http.Request) bool {
	p, ok := auth.PrincipalFrom(r.Context())
	return ok && p.Grants.Has(auth.PermRubricasGestionar)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	items, err := h.svc.ListByEvento(r.Context(), id, gestiona(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.Get(r.Context(), id, gestiona(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	eventoID, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var in CreateInput
	if err := httpx.DecodeJSON(w, r, &in, maxBody); err != nil {
		h.fail(w, r, err)
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	out, err := h.svc.Create(r.Context(), p, eventoID, in, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Location", "/api/v1/rubricas/"+strconv.FormatInt(out.ID, 10))
	httpx.JSON(w, http.StatusCreated, out)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var in UpdateInput
	if err := httpx.DecodeJSON(w, r, &in, maxBody); err != nil {
		h.fail(w, r, err)
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	out, err := h.svc.Update(r.Context(), p, id, in, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) setCriterios(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var in struct {
		Criterios []CriterioInput `json:"criterios"`
	}
	if err := httpx.DecodeJSON(w, r, &in, maxBody); err != nil {
		h.fail(w, r, err)
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	out, err := h.svc.SetCriterios(r.Context(), p, id, in.Criterios, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) publish(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	out, err := h.svc.Publish(r.Context(), p, id, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) unpublish(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	out, err := h.svc.Unpublish(r.Context(), p, id, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	if err := h.svc.Delete(r.Context(), p, id, httpx.AuditMeta(r)); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
