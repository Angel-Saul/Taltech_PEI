package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"sei-api/api"
	"sei-api/internal/config"
	"sei-api/internal/health"
	"sei-api/internal/httpx"
)

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

func testRouter(checks ...health.Check) http.Handler {
	cfg := config.Config{CORSOrigins: []string{"http://localhost:5173"}}
	hs := health.New("0.1.0-test", "test", time.Second, false, checks...)
	return NewRouter(Deps{Config: cfg, Log: discard, Health: hs})
}

func fakeCheck(name string, critical bool, err error) health.Check {
	return health.Check{Name: name, Critical: critical, Run: func(context.Context) (map[string]any, error) {
		return nil, err
	}}
}

func TestRoutes(t *testing.T) {
	h := testRouter(fakeCheck("mysql", true, nil), fakeCheck("mongodb", false, errors.New("caído")))

	cases := []struct {
		method, path string
		status       int
		contains     string
	}{
		{http.MethodGet, "/health", http.StatusOK, `"estado":"degradado"`},
		{http.MethodGet, "/health/live", http.StatusOK, `"estado":"ok"`},
		{http.MethodGet, "/", http.StatusOK, `"servicio":"sei-api"`},
		{http.MethodGet, "/openapi.yaml", http.StatusOK, "openapi: 3.0.3"},
		{http.MethodGet, "/docs", http.StatusOK, "swagger-ui"},
		{http.MethodGet, "/docs/swagger-init.js", http.StatusOK, "SwaggerUIBundle"},
		{http.MethodGet, "/api/v1/no-existe", http.StatusNotFound, `"codigo":"no_encontrado"`},
		{http.MethodPost, "/health", http.StatusMethodNotAllowed, `"codigo":"metodo_no_permitido"`},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(c.method, c.path, nil))
		if rec.Code != c.status {
			t.Errorf("%s %s: estado %d, se esperaba %d", c.method, c.path, rec.Code, c.status)
		}
		if !strings.Contains(rec.Body.String(), c.contains) {
			t.Errorf("%s %s: el cuerpo no contiene %q:\n%s", c.method, c.path, c.contains, rec.Body.String())
		}
		if rec.Header().Get("X-Request-ID") == "" {
			t.Errorf("%s %s: falta X-Request-ID", c.method, c.path)
		}
		if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s %s: faltan cabeceras de seguridad", c.method, c.path)
		}
	}
}

func TestHealth503WhenMySQLDown(t *testing.T) {
	h := testRouter(fakeCheck("mysql", true, errors.New("sin conexión")), fakeCheck("mongodb", false, nil))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("estado %d, se esperaba 503", rec.Code)
	}
	var rep health.Report
	if err := json.Unmarshal(rec.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.Status != health.StatusDown || rep.Checks["mysql"].Error == "" {
		t.Errorf("reporte = %+v", rep)
	}
}

// TestGracefulShutdown comprueba que al cancelar el contexto (Ctrl+C) el servidor
// deja terminar la petición en curso antes de detenerse.
func TestGracefulShutdown(t *testing.T) {
	started := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("GET /lenta", func(w http.ResponseWriter, r *http.Request) {
		close(started)
		time.Sleep(300 * time.Millisecond)
		_, _ = io.WriteString(w, "terminada")
	})

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := New(config.Config{ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, IdleTimeout: time.Second}, mux, discard)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, srv, ln, 3*time.Second, discard) }()

	type result struct {
		body string
		err  error
	}
	resp := make(chan result, 1)
	go func() {
		r, err := http.Get("http://" + ln.Addr().String() + "/lenta")
		if err != nil {
			resp <- result{err: err}
			return
		}
		defer r.Body.Close()
		b, err := io.ReadAll(r.Body)
		resp <- result{string(b), err}
	}()

	<-started
	cancel() // equivalente a Ctrl+C mientras la petición sigue en curso

	r := <-resp
	if r.err != nil || r.body != "terminada" {
		t.Fatalf("la petición en curso no terminó: body=%q err=%v", r.body, r.err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Serve devolvió error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("el servidor no se detuvo")
	}

	// Ya no acepta conexiones
	if _, err := http.Get("http://" + ln.Addr().String() + "/lenta"); err == nil {
		t.Error("el servidor sigue aceptando conexiones después del apagado")
	}
}

func TestRunFailsWhenPortBusy(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	srv := New(config.Config{HTTPAddr: ln.Addr().String()}, http.NewServeMux(), discard)
	srv.Addr = ln.Addr().String()
	err = Run(context.Background(), srv, time.Second, discard)
	if err == nil || !strings.Contains(err.Error(), "no se pudo escuchar") {
		t.Fatalf("se esperaba error de puerto ocupado, se obtuvo %v", err)
	}
}

// TestContentSecurityPolicy comprueba la CSP: la API (JSON) no permite ningún recurso y
// la página de Swagger solo permite scripts propios y del CDN, sin scripts en línea.
func TestContentSecurityPolicy(t *testing.T) {
	h := testRouter(fakeCheck("mysql", true, nil))
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}
	for _, path := range []string{"/", "/health", "/openapi.yaml", "/api/v1/no-existe"} {
		if got := get(path).Header().Get("Content-Security-Policy"); got != httpx.APICSP {
			t.Errorf("GET %s: CSP = %q, se esperaba la de la API", path, got)
		}
	}
	docs := get("/docs")
	csp := docs.Header().Get("Content-Security-Policy")
	if csp != api.DocsCSP {
		t.Fatalf("GET /docs: CSP = %q", csp)
	}
	for _, prohibido := range []string{"'unsafe-eval'", "script-src 'self' https://unpkg.com 'unsafe-inline'", "*"} {
		if strings.Contains(csp, prohibido) {
			t.Errorf("la CSP de /docs no debe incluir %s", prohibido)
		}
	}
	// Ningún <script> sin src: la CSP los bloquearía y Swagger no arrancaría.
	body := docs.Body.String()
	for i := 0; ; {
		j := strings.Index(body[i:], "<script")
		if j < 0 {
			break
		}
		tag := body[i+j : i+j+strings.Index(body[i+j:], ">")]
		if !strings.Contains(tag, "src=") {
			t.Errorf("swagger.html tiene un script en línea: %s", tag)
		}
		i += j + len(tag)
	}
	if ct := get("/docs/swagger-init.js").Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/javascript") {
		t.Errorf("swagger-init.js: Content-Type = %q", ct)
	}
}
