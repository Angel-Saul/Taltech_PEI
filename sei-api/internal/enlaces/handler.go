package enlaces

import (
	"log/slog"
	"net/http"

	"sei-api/internal/auth"
	"sei-api/internal/httpx"
)

const maxBody = 16 << 10

// Handler expone los enlaces de evaluador.
type Handler struct {
	svc     Service
	guard   *auth.Guard
	limiter *httpx.RateLimiter
	log     *slog.Logger
}

// NewHandler crea el manejador. limiter protege el canje contra intentos por fuerza bruta.
func NewHandler(svc Service, guard *auth.Guard, limiter *httpx.RateLimiter, log *slog.Logger) *Handler {
	return &Handler{svc: svc, guard: guard, limiter: limiter, log: log}
}

// Register registra las rutas.
//   - Generar, listar y revocar: evaluadores.asignar (coordinador y administrador).
//   - Canjear: público, con límite de peticiones por IP (como el login).
func (h *Handler) Register(mux *http.ServeMux) {
	assign := func(f http.HandlerFunc) http.Handler {
		return httpx.Chain(f, h.guard.Authenticate(false), h.guard.Require(auth.PermEvaluadoresAsignar))
	}
	mux.Handle("GET /api/v1/eventos/{id}/enlaces", assign(h.list))
	mux.Handle("POST /api/v1/eventos/{id}/enlaces", assign(h.create))
	mux.Handle("DELETE /api/v1/enlaces/{id}", assign(h.revoke))
	mux.Handle("POST /api/v1/auth/enlace", h.limiter.Middleware(h.log)(http.HandlerFunc(h.canjear)))
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	httpx.Error(w, r, h.log, err)
}

func noStore(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	items, err := h.svc.List(r.Context(), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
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
	out, err := h.svc.Create(r.Context(), p, id, in, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	noStore(w) // la respuesta lleva el token: que ningún caché la guarde
	httpx.JSON(w, http.StatusCreated, out)
}

func (h *Handler) revoke(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	if err := h.svc.Revoke(r.Context(), p, id, httpx.AuditMeta(r)); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) canjear(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string `json:"token"`
	}
	if err := httpx.DecodeJSON(w, r, &in, maxBody); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.Canjear(r.Context(), in.Token, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	noStore(w)
	httpx.JSON(w, http.StatusOK, out)
}
