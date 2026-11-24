package recuperacion

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"sei-api/internal/auth"
	"sei-api/internal/httpx"
	pmail "sei-api/internal/platform/mail"
)

func TestEnlaceYCuerpo(t *testing.T) {
	if got := Enlace("https://pei.utxj.edu.mx/", "abc"); got != "https://pei.utxj.edu.mx/restablecer#token=abc" {
		t.Errorf("enlace: %s", got)
	}
	body := Cuerpo("Ana", "https://x/restablecer#token=abc", time.Hour)
	for _, want := range []string{"Hola, Ana", "https://x/restablecer#token=abc", "vence en 1 hora", "cerrarán todas tus sesiones"} {
		if !strings.Contains(body, want) {
			t.Errorf("falta %q en el correo:\n%s", want, body)
		}
	}
	if got := duracion(30 * time.Minute); got != "30 minutos" {
		t.Errorf("duración: %s", got)
	}
}

// Las pruebas no tocan la base: cada caso se resuelve antes (configuración o validación).
func TestValidacion(t *testing.T) {
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	serve := func(svc Service) http.Handler {
		mux := http.NewServeMux()
		NewHandler(svc, httpx.NewRateLimiter(100), quiet).Register(mux)
		return httpx.Chain(mux, httpx.RequestID(), httpx.JSONFallback(quiet))
	}
	activo := serve(Service{Mailer: pmail.LogSender{Log: quiet}, Hasher: auth.BcryptHasher{Cost: 10}, TTL: time.Hour})
	sinCorreo := serve(Service{})

	cases := []struct {
		name string
		h    http.Handler
		path string
		body string
		want int
	}{
		{"sin SMTP en producción", sinCorreo, "/api/v1/auth/recuperar", `{"email":"a@b.mx"}`, 503},
		{"correo vacío", activo, "/api/v1/auth/recuperar", `{"email":""}`, 422},
		{"correo inválido", activo, "/api/v1/auth/recuperar", `{"email":"no-es-correo"}`, 422},
		{"campo desconocido", activo, "/api/v1/auth/recuperar", `{"email":"a@b.mx","rol":"admin"}`, 400},
		{"restablecer sin token", activo, "/api/v1/auth/restablecer", `{"token":"","password":"Nueva2026!"}`, 422},
		{"restablecer contraseña débil", activo, "/api/v1/auth/restablecer", `{"token":"abc","password":"corta"}`, 422},
	}
	for _, c := range cases {
		req := httptest.NewRequest("POST", c.path, strings.NewReader(c.body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		c.h.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s: %d, se esperaba %d (%s)", c.name, rec.Code, c.want, rec.Body.String())
		}
	}
}
