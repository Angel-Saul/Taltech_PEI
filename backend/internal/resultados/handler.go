package resultados

import (
	"log/slog"
	"net/http"

	"sei-api/internal/auth"
	"sei-api/internal/httpx"
)

const maxBody = 64 << 10

// Handler expone ranking, resultados y estadísticas.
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
//   - Resultados publicados: públicos (Manual 10.2). El borrador lo ve resultados.publicar.
//   - Guardar, generar, publicar y despublicar: resultados.publicar.
//   - Ranking: reportes.ver o resultados.publicar. Estadísticas: reportes.ver.
func (h *Handler) Register(mux *http.ServeMux) {
	public := func(f http.HandlerFunc) http.Handler { return httpx.Chain(f, h.guard.Optional()) }
	publish := func(f http.HandlerFunc) http.Handler {
		return httpx.Chain(f, h.guard.Authenticate(false), h.guard.Require(auth.PermResultadosPublicar))
	}
	reports := func(f http.HandlerFunc) http.Handler {
		return httpx.Chain(f, h.guard.Authenticate(false), h.guard.Require(auth.PermReportesVer))
	}
	ranking := func(f http.HandlerFunc) http.Handler {
		return httpx.Chain(f, h.guard.Authenticate(false), h.guard.RequireAny(auth.PermReportesVer, auth.PermResultadosPublicar))
	}
	mux.Handle("GET /api/v1/eventos/{id}/ranking", ranking(h.ranking))
	mux.Handle("GET /api/v1/eventos/{id}/resultados", public(h.get))
	mux.Handle("PUT /api/v1/eventos/{id}/resultados", publish(h.save))
	mux.Handle("POST /api/v1/eventos/{id}/resultados/desde-ranking", publish(h.desdeRanking))
	mux.Handle("POST /api/v1/eventos/{id}/resultados/publicar", publish(h.publish))
	mux.Handle("POST /api/v1/eventos/{id}/resultados/despublicar", publish(h.unpublish))
	mux.Handle("GET /api/v1/eventos/{id}/estadisticas", reports(h.estadisticas))
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	httpx.Error(w, r, h.log, err)
}

func (h *Handler) ranking(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.Ranking(r.Context(), id)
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
	p, ok := auth.PrincipalFrom(r.Context())
	out, err := h.svc.Get(r.Context(), id, ok && p.Grants.Has(auth.PermResultadosPublicar))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) save(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var in struct {
		Resultados []ResultadoInput `json:"resultados"`
	}
	if err := httpx.DecodeJSON(w, r, &in, maxBody); err != nil {
		h.fail(w, r, err)
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	out, err := h.svc.Save(r.Context(), p, id, in.Resultados, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) desdeRanking(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	in := struct {
		Lugares int `json:"lugares"`
	}{Lugares: 3}
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &in, maxBody); err != nil {
			h.fail(w, r, err)
			return
		}
	}
	p, _ := auth.PrincipalFrom(r.Context())
	out, err := h.svc.DesdeRanking(r.Context(), p, id, in.Lugares, httpx.AuditMeta(r))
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

func (h *Handler) estadisticas(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.Estadisticas(r.Context(), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}
