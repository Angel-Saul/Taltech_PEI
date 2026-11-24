package auth

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"sei-api/internal/apperr"
	"sei-api/internal/httpx"
)

const maxAuthBody = 16 << 10 // 16 KB

// Handler expone los endpoints /api/v1/auth/*.
type Handler struct {
	svc     *Service
	guard   *Guard
	limiter *httpx.RateLimiter
	log     *slog.Logger
}

// NewHandler crea el manejador. limiter protege login y refresh contra abuso por IP.
func NewHandler(svc *Service, guard *Guard, limiter *httpx.RateLimiter, log *slog.Logger) *Handler {
	return &Handler{svc: svc, guard: guard, limiter: limiter, log: log}
}

// Register registra las rutas en el mux.
func (h *Handler) Register(mux *http.ServeMux) {
	limited := h.limiter.Middleware(h.log)
	authed := h.guard.Authenticate(false)
	authedPending := h.guard.Authenticate(true) // permitidas aunque deba cambiar la contraseña

	mux.Handle("POST /api/v1/auth/login", limited(http.HandlerFunc(h.login)))
	mux.Handle("POST /api/v1/auth/refresh", limited(http.HandlerFunc(h.refresh)))
	mux.Handle("POST /api/v1/auth/logout", http.HandlerFunc(h.logout))
	mux.Handle("POST /api/v1/auth/logout-all", authedPending(http.HandlerFunc(h.logoutAll)))
	mux.Handle("GET /api/v1/auth/me", authedPending(http.HandlerFunc(h.me)))
	mux.Handle("PATCH /api/v1/auth/me", authed(http.HandlerFunc(h.updateMe)))
	mux.Handle("PUT /api/v1/auth/password", authedPending(http.HandlerFunc(h.changePassword)))
	mux.Handle("GET /api/v1/auth/permisos", authedPending(http.HandlerFunc(h.permissions)))
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	httpx.Error(w, r, h.log, err)
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := httpx.DecodeJSON(w, r, &in, maxAuthBody); err != nil {
		h.fail(w, r, err)
		return
	}
	s, err := h.svc.Login(r.Context(), in.Email, in.Password, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	noStore(w)
	httpx.JSON(w, http.StatusOK, s)
}

func (h *Handler) refresh(w http.ResponseWriter, r *http.Request) {
	var in struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := httpx.DecodeJSON(w, r, &in, maxAuthBody); err != nil {
		h.fail(w, r, err)
		return
	}
	s, err := h.svc.Refresh(r.Context(), in.RefreshToken, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	noStore(w)
	httpx.JSON(w, http.StatusOK, s)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	var in struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := httpx.DecodeJSON(w, r, &in, maxAuthBody); err != nil {
		h.fail(w, r, err)
		return
	}
	if err := h.svc.Logout(r.Context(), in.RefreshToken, httpx.AuditMeta(r)); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) logoutAll(w http.ResponseWriter, r *http.Request) {
	p, err := MustPrincipal(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	n, err := h.svc.LogoutAll(r.Context(), p, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]int64{"sesiones_cerradas": n})
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	p, err := MustPrincipal(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	prof, err := h.svc.Me(r.Context(), p.UserID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	noStore(w)
	httpx.JSON(w, http.StatusOK, prof)
}

func (h *Handler) updateMe(w http.ResponseWriter, r *http.Request) {
	p, err := MustPrincipal(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var in struct {
		Nombre   *string         `json:"nombre"`
		Apellido *string         `json:"apellido"`
		FotoURL  json.RawMessage `json:"foto_url"`
	}
	if err := httpx.DecodeJSON(w, r, &in, maxAuthBody); err != nil {
		h.fail(w, r, err)
		return
	}
	pin := ProfileInput{Nombre: in.Nombre, Apellido: in.Apellido}
	if len(in.FotoURL) > 0 {
		pin.FotoURLSet = true
		if string(in.FotoURL) != "null" {
			var s string
			if err := json.Unmarshal(in.FotoURL, &s); err != nil {
				h.fail(w, r, apperr.Validation("Revisa los campos marcados.").
					WithDetails(map[string]string{"foto_url": "Debe ser texto o null."}))
				return
			}
			pin.FotoURL = &s
		}
	}
	prof, err := h.svc.UpdateProfile(r.Context(), p, pin, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, prof)
}

func (h *Handler) changePassword(w http.ResponseWriter, r *http.Request) {
	p, err := MustPrincipal(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var in struct {
		Actual string `json:"password_actual"`
		Nueva  string `json:"password_nueva"`
	}
	if err := httpx.DecodeJSON(w, r, &in, maxAuthBody); err != nil {
		h.fail(w, r, err)
		return
	}
	s, err := h.svc.ChangePassword(r.Context(), p, in.Actual, in.Nueva, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	noStore(w)
	httpx.JSON(w, http.StatusOK, s)
}

func (h *Handler) permissions(w http.ResponseWriter, r *http.Request) {
	httpx.JSON(w, http.StatusOK, map[string]any{"permisos": Catalog()})
}

// noStore evita que el navegador o el service worker de la PWA guarden tokens en caché.
func noStore(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
}
