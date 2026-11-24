package recuperacion

import (
	"log/slog"
	"net/http"

	"sei-api/internal/httpx"
)

const maxBody = 16 << 10

// Handler expone las rutas públicas de recuperación de contraseña.
type Handler struct {
	svc     Service
	limiter *httpx.RateLimiter
	log     *slog.Logger
}

// NewHandler crea el manejador. limiter limita las peticiones por IP, como el login.
func NewHandler(svc Service, limiter *httpx.RateLimiter, log *slog.Logger) *Handler {
	return &Handler{svc: svc, limiter: limiter, log: log}
}

// Register registra las rutas (públicas, con límite por IP).
func (h *Handler) Register(mux *http.ServeMux) {
	limited := h.limiter.Middleware(h.log)
	mux.Handle("POST /api/v1/auth/recuperar", limited(http.HandlerFunc(h.solicitar)))
	mux.Handle("POST /api/v1/auth/restablecer", limited(http.HandlerFunc(h.restablecer)))
}

func (h *Handler) solicitar(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
	}
	if err := httpx.DecodeJSON(w, r, &in, maxBody); err != nil {
		httpx.Error(w, r, h.log, err)
		return
	}
	out, err := h.svc.Solicitar(r.Context(), in.Email, httpx.AuditMeta(r))
	if err != nil {
		httpx.Error(w, r, h.log, err)
		return
	}
	httpx.JSON(w, http.StatusAccepted, out)
}

func (h *Handler) restablecer(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if err := httpx.DecodeJSON(w, r, &in, maxBody); err != nil {
		httpx.Error(w, r, h.log, err)
		return
	}
	if err := h.svc.Restablecer(r.Context(), in.Token, in.Password, httpx.AuditMeta(r)); err != nil {
		httpx.Error(w, r, h.log, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}
