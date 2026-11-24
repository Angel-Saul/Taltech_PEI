package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"sei-api/internal/apperr"
	"sei-api/internal/audit"
	"sei-api/internal/httpx"
)

// Principal es el usuario autenticado de la petición, tomado del access token.
type Principal struct {
	UserID         int64
	Email          string
	Rol            string
	Grants         Grants
	TokenID        string
	MustChangePass bool
}

// Actor convierte el principal en el actor de auditoría.
func (p Principal) Actor() audit.Actor {
	return audit.Actor{UserID: p.UserID, Email: p.Email, Rol: p.Rol}
}

type principalKey struct{}

// WithPrincipal guarda el principal en el contexto.
func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

// PrincipalFrom devuelve el principal de la petición.
func PrincipalFrom(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok
}

// MustPrincipal devuelve el principal o un error 401 (para usar en manejadores protegidos).
func MustPrincipal(ctx context.Context) (Principal, error) {
	p, ok := PrincipalFrom(ctx)
	if !ok {
		return Principal{}, apperr.Unauthorized("Inicia sesión para continuar.")
	}
	return p, nil
}

// Guard contiene el middleware de autenticación y autorización.
// El backend comprueba los permisos por su cuenta, sin confiar en el frontend (RN-10).
type Guard struct {
	tokens *TokenManager
	log    *slog.Logger
}

// NewGuard crea el guardián.
func NewGuard(tokens *TokenManager, log *slog.Logger) *Guard {
	return &Guard{tokens: tokens, log: log}
}

// Authenticate exige un access token válido en "Authorization: Bearer <token>".
//
// Si el usuario debe cambiar su contraseña (debe_cambiar_password), solo se permiten
// las rutas registradas con allowPendingPassword=true (perfil, cambio de contraseña, logout).
func (g *Guard) Authenticate(allowPendingPassword bool) httpx.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, ok := bearerToken(r)
			if !ok {
				g.deny(w, r, apperr.Unauthorized("Inicia sesión para continuar."), "")
				return
			}
			c, err := g.tokens.Parse(raw)
			if err != nil {
				msg := "La sesión no es válida. Inicia sesión de nuevo."
				if errors.Is(err, ErrTokenExpired) {
					msg = "La sesión expiró. Renueva el token o inicia sesión de nuevo."
				}
				g.deny(w, r, apperr.Unauthorized(msg).WithCause(err), `error="invalid_token"`)
				return
			}
			uid, _ := c.UserID()
			p := Principal{
				UserID: uid, Email: c.Email, Rol: c.Rol, Grants: c.Grants,
				TokenID: c.ID, MustChangePass: c.MustChangePass,
			}
			if p.MustChangePass && !allowPendingPassword {
				httpx.Error(w, r, g.log, &apperr.Error{
					Status: http.StatusForbidden, Code: apperr.CodePasswordChg,
					Message: "Debes cambiar tu contraseña antes de continuar.",
				})
				return
			}
			next.ServeHTTP(w, r.WithContext(WithPrincipal(r.Context(), p)))
		})
	}
}

// Optional identifica al usuario si envía un token, sin exigirlo: sirve para rutas
// públicas que muestran más información a quien tiene permisos (p. ej. eventos en borrador).
// Un token presente pero inválido sí se rechaza, para que el cliente sepa que debe renovarlo.
func (g *Guard) Optional() httpx.Middleware {
	strict := g.Authenticate(true)
	return func(next http.Handler) http.Handler {
		withAuth := strict(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") == "" {
				next.ServeHTTP(w, r)
				return
			}
			withAuth.ServeHTTP(w, r)
		})
	}
}

// Require exige TODOS los permisos indicados. Debe ir después de Authenticate.
func (g *Guard) Require(perms ...Permission) httpx.Middleware {
	return g.check(func(gr Grants) bool { return gr.Has(perms...) })
}

// RequireAny exige AL MENOS uno de los permisos indicados.
func (g *Guard) RequireAny(perms ...Permission) httpx.Middleware {
	return g.check(func(gr Grants) bool { return gr.HasAny(perms...) })
}

func (g *Guard) check(ok func(Grants) bool) httpx.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, found := PrincipalFrom(r.Context())
			if !found {
				g.deny(w, r, apperr.Unauthorized("Inicia sesión para continuar."), "")
				return
			}
			if !ok(p.Grants) {
				httpx.Error(w, r, g.log, apperr.Forbidden("No tienes permiso para realizar esta acción."))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (g *Guard) deny(w http.ResponseWriter, r *http.Request, e *apperr.Error, detail string) {
	v := "Bearer"
	if detail != "" {
		v += " " + detail
	}
	w.Header().Set("WWW-Authenticate", v)
	httpx.Error(w, r, g.log, e)
}

func bearerToken(r *http.Request) (string, bool) {
	h := r.Header.Get("Authorization")
	scheme, token, ok := strings.Cut(h, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	token = strings.TrimSpace(token)
	return token, token != ""
}
