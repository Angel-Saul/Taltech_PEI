package eventos

import (
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"sei-api/internal/apperr"
	"sei-api/internal/auth"
	"sei-api/internal/httpx"
)

const maxBody = 64 << 10

// Handler expone /api/v1/eventos y su convocatoria.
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
//   - Consulta: pública (Manual 7.1). Con el permiso eventos.gestionar también se ven borradores.
//   - Cambios: eventos.gestionar (coordinador y administrador, Manual 7.3).
func (h *Handler) Register(mux *http.ServeMux) {
	public := func(f http.HandlerFunc) http.Handler { return httpx.Chain(f, h.guard.Optional()) }
	manage := func(f http.HandlerFunc) http.Handler {
		return httpx.Chain(f, h.guard.Authenticate(false), h.guard.Require(auth.PermEventosGestionar))
	}
	mux.Handle("GET /api/v1/eventos", public(h.list))
	mux.Handle("GET /api/v1/eventos/{id}", public(h.get))
	mux.Handle("POST /api/v1/eventos", manage(h.create))
	mux.Handle("PATCH /api/v1/eventos/{id}", manage(h.update))
	mux.Handle("PATCH /api/v1/eventos/{id}/estado", manage(h.setEstado))
	mux.Handle("DELETE /api/v1/eventos/{id}", manage(h.delete))

	mux.Handle("GET /api/v1/eventos/{id}/convocatoria", public(h.getConvocatoria))
	mux.Handle("PUT /api/v1/eventos/{id}/convocatoria", manage(h.saveConvocatoria))
	mux.Handle("POST /api/v1/eventos/{id}/convocatoria/publicar", manage(h.publish(true)))
	mux.Handle("POST /api/v1/eventos/{id}/convocatoria/despublicar", manage(h.publish(false)))
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	httpx.Error(w, r, h.log, err)
}

// gestiona indica si quien llama puede ver borradores.
func gestiona(r *http.Request) bool {
	p, ok := auth.PrincipalFrom(r.Context())
	return ok && p.Grants.Has(auth.PermEventosGestionar)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	pg, err := httpx.ParsePaging(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	q := r.URL.Query()
	fields := map[string]string{}
	f := Filtro{
		Q:             q.Get("q"),
		EstadoVisible: strings.TrimSpace(q.Get("estado")),
		CarreraID:     httpx.QueryInt64(r, "carrera_id", fields),
		Orden:         strings.TrimSpace(q.Get("orden")),
		VerBorradores: gestiona(r),
	}
	validStates := []string{VisActivo, VisProximo, VisFinalizado, EstCancelado}
	if f.VerBorradores {
		validStates = append(validStates, EstBorrador)
	}
	if f.EstadoVisible != "" && !slices.Contains(validStates, f.EstadoVisible) {
		fields["estado"] = "Debe ser uno de: " + strings.Join(validStates, ", ") + "."
	}
	if f.Orden != "" && !slices.Contains([]string{"fecha_inicio", "-fecha_inicio", "fecha_cierre", "-fecha_cierre", "nombre", "-nombre"}, f.Orden) {
		fields["orden"] = "Debe ser fecha_inicio, fecha_cierre o nombre (con - para descendente)."
	}
	if len([]rune(f.Q)) > 100 {
		fields["q"] = "La búsqueda no puede tener más de 100 caracteres."
	}
	if len(fields) > 0 {
		h.fail(w, r, apperr.Validation("Revisa los filtros.").WithDetails(fields))
		return
	}
	items, total, err := h.svc.List(r.Context(), f, pg)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.NewPage(items, total, pg))
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	e, err := h.svc.Get(r.Context(), id, gestiona(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, e)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in Input
	if err := httpx.DecodeJSON(w, r, &in, maxBody); err != nil {
		h.fail(w, r, err)
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	e, err := h.svc.Create(r.Context(), p, in, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Location", "/api/v1/eventos/"+strconv.FormatInt(e.ID, 10))
	httpx.JSON(w, http.StatusCreated, e)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var in Input
	if err := httpx.DecodeJSON(w, r, &in, maxBody); err != nil {
		h.fail(w, r, err)
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	e, err := h.svc.Update(r.Context(), p, id, in, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, e)
}

func (h *Handler) setEstado(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var in struct {
		Estado string `json:"estado"`
	}
	if err := httpx.DecodeJSON(w, r, &in, maxBody); err != nil {
		h.fail(w, r, err)
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	e, err := h.svc.SetEstado(r.Context(), p, id, in.Estado, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, e)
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

func (h *Handler) getConvocatoria(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	c, err := h.svc.GetConvocatoria(r.Context(), id, gestiona(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, c)
}

func (h *Handler) saveConvocatoria(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var in ConvocatoriaInput
	if err := httpx.DecodeJSON(w, r, &in, maxBody); err != nil {
		h.fail(w, r, err)
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	c, err := h.svc.SaveConvocatoria(r.Context(), p, id, in, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, c)
}

func (h *Handler) publish(publicar bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			h.fail(w, r, err)
			return
		}
		p, _ := auth.PrincipalFrom(r.Context())
		c, err := h.svc.PublishConvocatoria(r.Context(), p, id, publicar, httpx.AuditMeta(r))
		if err != nil {
			h.fail(w, r, err)
			return
		}
		httpx.JSON(w, http.StatusOK, c)
	}
}
