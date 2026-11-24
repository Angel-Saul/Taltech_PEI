package catalogos

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"sei-api/internal/apperr"
	"sei-api/internal/auth"
	"sei-api/internal/httpx"
)

const maxBody = 16 << 10

// Handler expone /api/v1/carreras, /grupos y /ods.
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
//   - Lectura de carreras y grupos: cualquier usuario con sesión.
//   - Escritura: permiso catalogos.gestionar.
//   - ODS: público (Manual 10).
func (h *Handler) Register(mux *http.ServeMux) {
	read := func(f http.HandlerFunc) http.Handler { return httpx.Chain(f, h.guard.Authenticate(false)) }
	write := func(f http.HandlerFunc) http.Handler {
		return httpx.Chain(f, h.guard.Authenticate(false), h.guard.Require(auth.PermCatalogosGestionar))
	}

	mux.Handle("GET /api/v1/carreras", read(h.listCarreras))
	mux.Handle("GET /api/v1/carreras/{id}", read(h.getCarrera))
	mux.Handle("POST /api/v1/carreras", write(h.createCarrera))
	mux.Handle("PATCH /api/v1/carreras/{id}", write(h.updateCarrera))

	mux.Handle("GET /api/v1/grupos", read(h.listGrupos))
	mux.Handle("GET /api/v1/grupos/{id}", read(h.getGrupo))
	mux.Handle("POST /api/v1/grupos", write(h.createGrupo))
	mux.Handle("PATCH /api/v1/grupos/{id}", write(h.updateGrupo))

	mux.HandleFunc("GET /api/v1/ods", h.listODS)
	mux.HandleFunc("GET /api/v1/ods/{numero}/proyectos", h.proyectosODS)
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	httpx.Error(w, r, h.log, err)
}

func (h *Handler) listCarreras(w http.ResponseWriter, r *http.Request) {
	fields := map[string]string{}
	activa := httpx.QueryBool(r, "activa", fields)
	if len(fields) > 0 {
		h.fail(w, r, apperr.Validation("Revisa los filtros.").WithDetails(fields))
		return
	}
	out, err := h.svc.ListCarreras(r.Context(), activa)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": out})
}

func (h *Handler) getCarrera(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	c, err := h.svc.GetCarrera(r.Context(), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, c)
}

func (h *Handler) createCarrera(w http.ResponseWriter, r *http.Request) {
	var in CarreraInput
	if err := httpx.DecodeJSON(w, r, &in, maxBody); err != nil {
		h.fail(w, r, err)
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	c, err := h.svc.CreateCarrera(r.Context(), p, in, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Location", "/api/v1/carreras/"+strconv.FormatInt(c.ID, 10))
	httpx.JSON(w, http.StatusCreated, c)
}

func (h *Handler) updateCarrera(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var in CarreraInput
	if err := httpx.DecodeJSON(w, r, &in, maxBody); err != nil {
		h.fail(w, r, err)
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	c, err := h.svc.UpdateCarrera(r.Context(), p, id, in, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, c)
}

func (h *Handler) listGrupos(w http.ResponseWriter, r *http.Request) {
	pg, err := httpx.ParsePaging(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	fields := map[string]string{}
	f := GrupoFilter{
		CarreraID: httpx.QueryInt64(r, "carrera_id", fields),
		Periodo:   strings.TrimSpace(r.URL.Query().Get("periodo")),
		Activo:    httpx.QueryBool(r, "activo", fields),
	}
	if f.Periodo != "" && !periodoRe.MatchString(f.Periodo) {
		fields["periodo"] = "Usa el formato AAAA-N (ej. 2026-3)."
	}
	if len(fields) > 0 {
		h.fail(w, r, apperr.Validation("Revisa los filtros.").WithDetails(fields))
		return
	}
	items, total, err := h.svc.ListGrupos(r.Context(), f, pg)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.NewPage(items, total, pg))
}

func (h *Handler) getGrupo(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	g, err := h.svc.GetGrupo(r.Context(), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, g)
}

func (h *Handler) createGrupo(w http.ResponseWriter, r *http.Request) {
	var in GrupoInput
	if err := httpx.DecodeJSON(w, r, &in, maxBody); err != nil {
		h.fail(w, r, err)
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	g, err := h.svc.CreateGrupo(r.Context(), p, in, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Location", "/api/v1/grupos/"+strconv.FormatInt(g.ID, 10))
	httpx.JSON(w, http.StatusCreated, g)
}

func (h *Handler) updateGrupo(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var in GrupoInput
	if err := httpx.DecodeJSON(w, r, &in, maxBody); err != nil {
		h.fail(w, r, err)
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	g, err := h.svc.UpdateGrupo(r.Context(), p, id, in, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, g)
}

func (h *Handler) listODS(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListODS(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	// Catálogo fijo: el service worker de la PWA puede guardarlo (RN-18).
	w.Header().Set("Cache-Control", "public, max-age=300")
	httpx.JSON(w, http.StatusOK, map[string]any{"items": out})
}

func (h *Handler) proyectosODS(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.PathValue("numero"))
	if err != nil {
		h.fail(w, r, apperr.NotFound("El ODS no existe: los números van del 1 al 17."))
		return
	}
	pg, err := httpx.ParsePaging(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	items, total, err := h.svc.ProyectosPorODS(r.Context(), n, pg)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.NewPage(items, total, pg))
}
