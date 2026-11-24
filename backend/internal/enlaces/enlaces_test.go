package enlaces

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
)

func TestFinDelEvento(t *testing.T) {
	mx, err := time.LoadLocation("America/Mexico_City")
	if err != nil {
		t.Skip("sin base de zonas horarias:", err)
	}
	fin, err := FinDelEvento("2026-12-05", mx)
	if err != nil {
		t.Fatal(err)
	}
	// 23:59:59 del 5 de diciembre en México (UTC-6) = 05:59:59 UTC del 6.
	if want := time.Date(2026, 12, 6, 5, 59, 59, 0, time.UTC); !fin.Equal(want) {
		t.Errorf("fin = %s, se esperaba %s", fin, want)
	}
	if _, err := FinDelEvento("05/12/2026", mx); err == nil {
		t.Error("fecha inválida aceptada")
	}
}

func TestExpiracion(t *testing.T) {
	now := time.Date(2026, 12, 1, 15, 0, 0, 500, time.UTC)
	fin := time.Date(2026, 12, 6, 5, 59, 59, 0, time.UTC)
	h := func(n int) *int { return &n }
	if got := Expiracion(now, fin, nil); !got.Equal(fin) {
		t.Errorf("sin horas: %s", got)
	}
	if got := Expiracion(now, fin, h(4)); !got.Equal(time.Date(2026, 12, 1, 19, 0, 0, 0, time.UTC)) {
		t.Errorf("4 horas: %s (debe truncarse al segundo)", got)
	}
	if got := Expiracion(now, fin, h(MaxHoras)); !got.Equal(fin) {
		t.Errorf("más allá del evento: %s, se esperaba el fin del evento", got)
	}
}

// Las pruebas no tocan la base: cada caso se resuelve antes (sesión, permiso o validación).
func TestPermissions(t *testing.T) {
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	tm := auth.NewTokenManager("0123456789abcdef0123456789abcdef-secreto", "sei-api", "pei", time.Hour)
	mux := http.NewServeMux()
	NewHandler(Service{Tokens: tm}, auth.NewGuard(tm, quiet), httpx.NewRateLimiter(100), quiet).Register(mux)
	h := httpx.Chain(mux, httpx.RequestID(), httpx.JSONFallback(quiet))

	docente, _, _ := tm.Issue(3, "d@pei.demo", auth.RolDocente, auth.Grants(auth.PermEvaluacionesCapturar), false)
	coord, _, _ := tm.Issue(2, "c@pei.demo", auth.RolCoordinador, auth.Grants(auth.PermEvaluadoresAsignar), false)

	cases := []struct {
		name, method, path, token, body string
		want                            int
	}{
		{"listar sin sesión", "GET", "/api/v1/eventos/1/enlaces", "", "", 401},
		{"listar como docente", "GET", "/api/v1/eventos/1/enlaces", docente, "", 403},
		{"generar como docente", "POST", "/api/v1/eventos/1/enlaces", docente, `{"evaluador_id":3}`, 403},
		{"revocar como docente", "DELETE", "/api/v1/enlaces/1", docente, "", 403},
		{"generar sin evaluador", "POST", "/api/v1/eventos/1/enlaces", coord, `{}`, 422},
		{"generar con horas inválidas", "POST", "/api/v1/eventos/1/enlaces", coord, `{"evaluador_id":3,"horas":0}`, 422},
		{"generar más de 30 días", "POST", "/api/v1/eventos/1/enlaces", coord, `{"evaluador_id":3,"horas":721}`, 422},
		{"canjear sin token", "POST", "/api/v1/auth/enlace", "", `{"token":""}`, 422},
		{"canjear campo desconocido", "POST", "/api/v1/auth/enlace", "", `{"token":"x","email":"a@b.c"}`, 400},
	}
	for _, c := range cases {
		req := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
		if c.token != "" {
			req.Header.Set("Authorization", "Bearer "+c.token)
		}
		if c.body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s: %d, se esperaba %d (%s)", c.name, rec.Code, c.want, rec.Body.String())
		}
	}
}
