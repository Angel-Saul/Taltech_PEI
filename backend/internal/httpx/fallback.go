package httpx

import (
	"log/slog"
	"net/http"
	"strings"

	"sei-api/internal/apperr"
)

// JSONFallback convierte las respuestas 404 y 405 en texto plano que genera
// http.ServeMux (ruta inexistente o método no permitido) al formato JSON estándar.
// Las respuestas que ya son JSON (escritas por los manejadores) no se tocan.
func JSONFallback(log *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(&fallbackWriter{ResponseWriter: w, r: r, log: log}, r)
		})
	}
}

type fallbackWriter struct {
	http.ResponseWriter
	r         *http.Request
	log       *slog.Logger
	wroteJSON bool // ya se reemplazó la respuesta: se descarta lo que escriba ServeMux
	started   bool
}

func (f *fallbackWriter) WriteHeader(code int) {
	if f.started {
		return
	}
	f.started = true
	if (code == http.StatusNotFound || code == http.StatusMethodNotAllowed) &&
		!strings.HasPrefix(f.Header().Get("Content-Type"), "application/json") {
		f.wroteJSON = true
		var e *apperr.Error
		if code == http.StatusNotFound {
			e = apperr.NotFound("La ruta solicitada no existe.")
		} else {
			e = &apperr.Error{Status: http.StatusMethodNotAllowed, Code: apperr.CodeMethod,
				Message: "Método no permitido para esta ruta."}
		}
		Error(f.ResponseWriter, f.r, f.log, e)
		return
	}
	f.ResponseWriter.WriteHeader(code)
}

func (f *fallbackWriter) Write(b []byte) (int, error) {
	if !f.started {
		f.WriteHeader(http.StatusOK)
	}
	if f.wroteJSON {
		return len(b), nil
	}
	return f.ResponseWriter.Write(b)
}

func (f *fallbackWriter) Unwrap() http.ResponseWriter { return f.ResponseWriter }
