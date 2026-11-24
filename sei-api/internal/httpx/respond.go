// Package httpx contiene utilidades HTTP comunes: respuestas JSON, errores
// centralizados y middleware.
package httpx

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"sei-api/internal/apperr"
)

// ErrorBody es el formato único de error de toda la API.
//
//	{"error": {"codigo": "...", "mensaje": "...", "detalles": ..., "request_id": "..."}}
type ErrorBody struct {
	Error ErrorPayload `json:"error"`
}

// ErrorPayload es el contenido de ErrorBody.
type ErrorPayload struct {
	Code      string `json:"codigo"`
	Message   string `json:"mensaje"`
	Details   any    `json:"detalles,omitempty"`
	RequestID string `json:"request_id,omitempty"`
}

// JSON escribe v como JSON con el estado indicado.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v == nil || status == http.StatusNoContent {
		return
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

// Error es el único punto donde un error se convierte en respuesta HTTP.
// Los errores 5xx se registran con su causa técnica; al cliente solo llega el mensaje.
func Error(w http.ResponseWriter, r *http.Request, log *slog.Logger, err error) {
	ae := apperr.From(err)
	reqID := RequestIDFrom(r.Context())

	if ae.Status >= 500 {
		log.Error("error en la petición",
			"request_id", reqID, "metodo", r.Method, "ruta", r.URL.Path,
			"codigo", ae.Code, "causa", errText(ae.Cause))
	} else if ae.Cause != nil {
		log.Debug("petición rechazada",
			"request_id", reqID, "codigo", ae.Code, "causa", errText(ae.Cause))
	}

	JSON(w, ae.Status, ErrorBody{Error: ErrorPayload{
		Code: ae.Code, Message: ae.Message, Details: ae.Details, RequestID: reqID,
	}})
}

// DecodeJSON lee el cuerpo como JSON en dst, rechazando campos desconocidos y
// cuerpos mayores a maxBytes.
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return &apperr.Error{Status: http.StatusRequestEntityTooLarge, Code: apperr.CodeTooLarge,
				Message: "El cuerpo de la petición es demasiado grande."}
		}
		return apperr.BadRequest("El cuerpo de la petición no es un JSON válido.").WithCause(err)
	}
	if dec.More() {
		return apperr.BadRequest("El cuerpo debe contener un solo objeto JSON.")
	}
	return nil
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
