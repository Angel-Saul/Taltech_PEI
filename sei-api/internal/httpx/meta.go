package httpx

import (
	"net/http"

	"sei-api/internal/audit"
)

// AuditMeta extrae de la petición los datos que se guardan en la auditoría.
func AuditMeta(r *http.Request) audit.Meta {
	ua := r.UserAgent()
	if len(ua) > 300 {
		ua = ua[:300]
	}
	return audit.Meta{
		RequestID: RequestIDFrom(r.Context()),
		IP:        clientIP(r),
		UserAgent: ua,
		Method:    r.Method,
		Path:      r.URL.Path,
	}
}

// ClientIP devuelve la IP del cliente (sin puerto).
func ClientIP(r *http.Request) string { return clientIP(r) }
