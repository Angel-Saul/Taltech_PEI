package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"sei-api/internal/apperr"
)

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

func decodeError(t *testing.T, rec *httptest.ResponseRecorder) ErrorPayload {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("Content-Type = %q, se esperaba JSON", ct)
	}
	var body ErrorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("respuesta no es el JSON de error estándar: %v\n%s", err, rec.Body.String())
	}
	return body.Error
}

func TestErrorWritesStandardFormat(t *testing.T) {
	h := Chain(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		Error(w, r, discard, apperr.BusinessRule("La rubrica debe estar publicada antes de evaluar"))
	}), RequestID())

	req := httptest.NewRequest(http.MethodPost, "/x", nil)
	req.Header.Set(RequestIDHeader, "abc-123")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("estado = %d, se esperaba 409", rec.Code)
	}
	e := decodeError(t, rec)
	if e.Code != apperr.CodeBusinessRule || e.Message != "La rubrica debe estar publicada antes de evaluar" {
		t.Errorf("error = %+v", e)
	}
	if e.RequestID != "abc-123" || rec.Header().Get(RequestIDHeader) != "abc-123" {
		t.Errorf("request_id no se propagó: cuerpo=%q cabecera=%q", e.RequestID, rec.Header().Get(RequestIDHeader))
	}
}

func TestInternalErrorDoesNotLeakCause(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		Error(w, r, discard, errors.New("dial tcp 127.0.0.1:40343: contraseña de root incorrecta"))
	})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("estado = %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "40343") || strings.Contains(rec.Body.String(), "root") {
		t.Errorf("la respuesta expone detalles técnicos: %s", rec.Body.String())
	}
}

func TestRequestIDGeneratedWhenMissingOrUnsafe(t *testing.T) {
	var seen string
	h := Chain(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = RequestIDFrom(r.Context())
	}), RequestID())

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set(RequestIDHeader, "<script>alert(1)</script>")
	h.ServeHTTP(httptest.NewRecorder(), req)

	if seen == "" || strings.ContainsAny(seen, "<>") {
		t.Errorf("request id inseguro o vacío: %q", seen)
	}
}

func TestRecoverReturnsJSON500(t *testing.T) {
	h := Chain(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("algo salió mal")
	}), RequestID(), Recover(discard))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("estado = %d", rec.Code)
	}
	if e := decodeError(t, rec); e.Code != apperr.CodeInternal {
		t.Errorf("codigo = %q", e.Code)
	}
}

func TestJSONFallbackFor404And405(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /existe", func(w http.ResponseWriter, r *http.Request) {
		JSON(w, http.StatusOK, map[string]string{"ok": "si"})
	})
	mux.HandleFunc("GET /recurso", func(w http.ResponseWriter, r *http.Request) {
		Error(w, r, discard, apperr.NotFound("El proyecto no existe."))
	})
	h := Chain(mux, RequestID(), JSONFallback(discard))

	cases := []struct {
		method, path string
		status       int
		code         string
		msg          string
	}{
		{http.MethodGet, "/no-existe", http.StatusNotFound, apperr.CodeNotFound, "La ruta solicitada no existe."},
		{http.MethodDelete, "/existe", http.StatusMethodNotAllowed, apperr.CodeMethod, ""},
		// Un 404 propio del manejador conserva su mensaje
		{http.MethodGet, "/recurso", http.StatusNotFound, apperr.CodeNotFound, "El proyecto no existe."},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(c.method, c.path, nil))
		if rec.Code != c.status {
			t.Errorf("%s %s: estado = %d, se esperaba %d", c.method, c.path, rec.Code, c.status)
			continue
		}
		e := decodeError(t, rec)
		if e.Code != c.code || (c.msg != "" && e.Message != c.msg) {
			t.Errorf("%s %s: error = %+v", c.method, c.path, e)
		}
	}

	// Una respuesta 200 no se altera
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/existe", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok":"si"`) {
		t.Errorf("respuesta 200 alterada: %d %s", rec.Code, rec.Body.String())
	}
}

func TestCORS(t *testing.T) {
	h := Chain(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}), CORS([]string{"http://localhost:5173"}))

	// Preflight desde el frontend permitido
	req := httptest.NewRequest(http.MethodOptions, "/api/v1/x", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	req.Header.Set("Access-Control-Request-Method", "POST")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || rec.Header().Get("Access-Control-Allow-Origin") != "http://localhost:5173" {
		t.Errorf("preflight permitido: %d %q", rec.Code, rec.Header().Get("Access-Control-Allow-Origin"))
	}

	// Origen no permitido: sin cabeceras CORS
	req = httptest.NewRequest(http.MethodGet, "/api/v1/x", nil)
	req.Header.Set("Origin", "http://malicioso.example")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("origen no permitido recibió CORS")
	}
}

func TestDecodeJSON(t *testing.T) {
	type in struct {
		Nombre string `json:"nombre"`
	}
	cases := []struct {
		body       string
		max        int64
		wantStatus int
	}{
		{`{"nombre":"PEI"}`, 1024, 0},
		{`{"nombre":"PEI","extra":1}`, 1024, http.StatusBadRequest},
		{`{"nombre":`, 1024, http.StatusBadRequest},
		{`{"nombre":"PEI"}{"nombre":"x"}`, 1024, http.StatusBadRequest},
		{`{"nombre":"` + strings.Repeat("a", 200) + `"}`, 50, http.StatusRequestEntityTooLarge},
	}
	for _, c := range cases {
		var v in
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(c.body))
		err := DecodeJSON(httptest.NewRecorder(), req, &v, c.max)
		if c.wantStatus == 0 {
			if err != nil || v.Nombre != "PEI" {
				t.Errorf("body %q: err=%v v=%+v", c.body, err, v)
			}
			continue
		}
		if ae := apperr.From(err); ae == nil || ae.Status != c.wantStatus {
			t.Errorf("body %q: se esperaba %d, se obtuvo %v", c.body, c.wantStatus, err)
		}
	}
}

func TestSecurityHeadersHSTS(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
	for _, hsts := range []bool{false, true} {
		rec := httptest.NewRecorder()
		SecurityHeaders(hsts)(ok).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		h := rec.Header()
		if h.Get("X-Content-Type-Options") != "nosniff" || h.Get("X-Frame-Options") != "DENY" || h.Get("Referrer-Policy") != "no-referrer" ||
			h.Get("Content-Security-Policy") != APICSP {
			t.Errorf("hsts=%v: faltan cabeceras básicas: %v", hsts, h)
		}
		if got := h.Get("Strict-Transport-Security"); (got == HSTSValue) != hsts {
			t.Errorf("hsts=%v: Strict-Transport-Security = %q", hsts, got)
		}
	}
}
