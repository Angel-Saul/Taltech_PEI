package auth

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"sei-api/internal/httpx"
)

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

// testAPI arma un mux con las rutas de auth y dos rutas protegidas de ejemplo.
func testAPI(t *testing.T, loginRate int) (*env, http.Handler) {
	t.Helper()
	e := newEnv(t)
	guard := NewGuard(e.tm, discard)
	h := NewHandler(e.svc, guard, httpx.NewRateLimiter(loginRate), discard)

	mux := http.NewServeMux()
	h.Register(mux)
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, _ := PrincipalFrom(r.Context())
		httpx.JSON(w, http.StatusOK, map[string]any{"usuario": p.UserID})
	})
	mux.Handle("POST /api/v1/eventos", httpx.Chain(ok, guard.Authenticate(false), guard.Require(PermEventosGestionar)))
	mux.Handle("GET /api/v1/mis-asignaciones",
		httpx.Chain(ok, guard.Authenticate(false), guard.RequireAny(PermEvaluacionesCapturar, PermEvaluadoresAsignar)))

	return e, httpx.Chain(mux, httpx.RequestID(), httpx.JSONFallback(discard))
}

func do(t *testing.T, h http.Handler, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, rd)
	req.RemoteAddr = "10.0.0.7:5555"
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func login(t *testing.T, h http.Handler, email string) Session {
	t.Helper()
	rec := do(t, h, http.MethodPost, "/api/v1/auth/login", "", map[string]string{"email": email, "password": "Demo2026!"})
	if rec.Code != http.StatusOK {
		t.Fatalf("login %s: %d %s", email, rec.Code, rec.Body.String())
	}
	var s Session
	if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil {
		t.Fatal(err)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Error("la respuesta con tokens no debe cachearse")
	}
	return s
}

func TestRBACEndToEnd(t *testing.T) {
	_, h := testAPI(t, 100)
	admin := login(t, h, "admin@pei.demo")
	docente := login(t, h, "evaluador1@pei.demo")

	cases := []struct {
		name, method, path, token string
		want                      int
	}{
		{"sin token", http.MethodPost, "/api/v1/eventos", "", http.StatusUnauthorized},
		{"token basura", http.MethodPost, "/api/v1/eventos", "abc.def.ghi", http.StatusUnauthorized},
		{"admin con permiso", http.MethodPost, "/api/v1/eventos", admin.AccessToken, http.StatusOK},
		{"docente sin permiso", http.MethodPost, "/api/v1/eventos", docente.AccessToken, http.StatusForbidden},
		{"docente con uno de los permisos", http.MethodGet, "/api/v1/mis-asignaciones", docente.AccessToken, http.StatusOK},
		{"me", http.MethodGet, "/api/v1/auth/me", docente.AccessToken, http.StatusOK},
		{"catálogo de permisos", http.MethodGet, "/api/v1/auth/permisos", docente.AccessToken, http.StatusOK},
	}
	for _, c := range cases {
		rec := do(t, h, c.method, c.path, c.token, nil)
		if rec.Code != c.want {
			t.Errorf("%s: %d, se esperaba %d (%s)", c.name, rec.Code, c.want, rec.Body.String())
		}
		if c.want == http.StatusUnauthorized && !strings.HasPrefix(rec.Header().Get("WWW-Authenticate"), "Bearer") {
			t.Errorf("%s: falta WWW-Authenticate", c.name)
		}
	}
}

func TestExpiredAccessTokenThenRefresh(t *testing.T) {
	e, h := testAPI(t, 100)
	s := login(t, h, "admin@pei.demo")

	e.advance(61 * time.Minute)
	rec := do(t, h, http.MethodGet, "/api/v1/auth/me", s.AccessToken, nil)
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "expiró") {
		t.Fatalf("token vencido: %d %s", rec.Code, rec.Body.String())
	}

	rec = do(t, h, http.MethodPost, "/api/v1/auth/refresh", "", map[string]string{"refresh_token": s.RefreshToken})
	if rec.Code != http.StatusOK {
		t.Fatalf("refresh: %d %s", rec.Code, rec.Body.String())
	}
	var s2 Session
	_ = json.Unmarshal(rec.Body.Bytes(), &s2)
	if rec := do(t, h, http.MethodGet, "/api/v1/auth/me", s2.AccessToken, nil); rec.Code != http.StatusOK {
		t.Errorf("el nuevo access token no funciona: %d", rec.Code)
	}
}

func TestMustChangePasswordBlocksOtherRoutes(t *testing.T) {
	e, h := testAPI(t, 100)
	e.store.users[adminID].MustChangePass = true
	s := login(t, h, "admin@pei.demo")

	if rec := do(t, h, http.MethodPost, "/api/v1/eventos", s.AccessToken, nil); rec.Code != http.StatusForbidden ||
		!strings.Contains(rec.Body.String(), "cambio_password_requerido") {
		t.Errorf("debe bloquear rutas normales: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(t, h, http.MethodGet, "/api/v1/auth/me", s.AccessToken, nil); rec.Code != http.StatusOK {
		t.Errorf("/auth/me debe permitirse: %d", rec.Code)
	}
	rec := do(t, h, http.MethodPut, "/api/v1/auth/password", s.AccessToken,
		map[string]string{"password_actual": "Demo2026!", "password_nueva": "NuevaClave2026!"})
	if rec.Code != http.StatusOK {
		t.Fatalf("cambio de contraseña: %d %s", rec.Code, rec.Body.String())
	}
	var s2 Session
	_ = json.Unmarshal(rec.Body.Bytes(), &s2)
	if rec := do(t, h, http.MethodPost, "/api/v1/eventos", s2.AccessToken, nil); rec.Code != http.StatusOK {
		t.Errorf("con la contraseña cambiada debe poder continuar: %d", rec.Code)
	}
}

func TestLoginRateLimit(t *testing.T) {
	_, h := testAPI(t, 3)
	var last *httptest.ResponseRecorder
	for i := 0; i < 4; i++ {
		last = do(t, h, http.MethodPost, "/api/v1/auth/login", "", map[string]string{"email": "x@y.z", "password": "malamala1"})
	}
	if last.Code != http.StatusTooManyRequests || last.Header().Get("Retry-After") == "" {
		t.Errorf("4.º intento: %d, Retry-After=%q", last.Code, last.Header().Get("Retry-After"))
	}
}

func TestLoginRejectsUnknownFields(t *testing.T) {
	_, h := testAPI(t, 100)
	rec := do(t, h, http.MethodPost, "/api/v1/auth/login", "",
		map[string]any{"email": "admin@pei.demo", "password": "Demo2026!", "rol": "administrador"})
	if rec.Code != http.StatusBadRequest {
		t.Errorf("campos desconocidos deben rechazarse: %d", rec.Code)
	}
}

func TestLogoutEndpoint(t *testing.T) {
	_, h := testAPI(t, 100)
	s := login(t, h, "admin@pei.demo")
	if rec := do(t, h, http.MethodPost, "/api/v1/auth/logout", "", map[string]string{"refresh_token": s.RefreshToken}); rec.Code != http.StatusNoContent {
		t.Fatalf("logout: %d", rec.Code)
	}
	if rec := do(t, h, http.MethodPost, "/api/v1/auth/refresh", "", map[string]string{"refresh_token": s.RefreshToken}); rec.Code != http.StatusUnauthorized {
		t.Errorf("tras logout el refresh debe fallar: %d", rec.Code)
	}
}
