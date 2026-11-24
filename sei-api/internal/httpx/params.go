package httpx

import (
	"net/http"
	"strconv"
	"strings"

	"sei-api/internal/apperr"
)

// Paginación por defecto de los listados.
const (
	DefaultPageSize = 50
	MaxPageSize     = 200
)

// Page es la respuesta estándar de un listado.
type Page[T any] struct {
	Items []T   `json:"items"`
	Total int64 `json:"total"`
	Page  int   `json:"page"`
	Limit int   `json:"limit"`
}

// NewPage arma la respuesta; una lista vacía se serializa como [] y no como null.
func NewPage[T any](items []T, total int64, p Paging) Page[T] {
	if items == nil {
		items = []T{}
	}
	return Page[T]{Items: items, Total: total, Page: p.Page, Limit: p.Limit}
}

// Paging son page y limit ya validados.
type Paging struct {
	Page  int
	Limit int
}

// Offset calcula cuántos registros saltar.
func (p Paging) Offset() int { return (p.Page - 1) * p.Limit }

// ParsePaging lee ?page y ?limit (por defecto 1 y 50; máximo 200).
func ParsePaging(r *http.Request) (Paging, error) {
	p := Paging{Page: 1, Limit: DefaultPageSize}
	fields := map[string]string{}
	q := r.URL.Query()
	if s := q.Get("page"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 100000 {
			fields["page"] = "Debe ser un entero mayor que 0."
		} else {
			p.Page = n
		}
	}
	if s := q.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > MaxPageSize {
			fields["limit"] = "Debe estar entre 1 y " + strconv.Itoa(MaxPageSize) + "."
		} else {
			p.Limit = n
		}
	}
	if len(fields) > 0 {
		return p, apperr.Validation("Revisa los parámetros de la consulta.").WithDetails(fields)
	}
	return p, nil
}

// PathID lee un parámetro de ruta numérico positivo, p. ej. /usuarios/{id}.
func PathID(r *http.Request, name string) (int64, error) {
	n, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || n < 1 {
		return 0, apperr.NotFound("El recurso solicitado no existe.")
	}
	return n, nil
}

// QueryInt64 lee un filtro numérico opcional (?carrera_id=3).
func QueryInt64(r *http.Request, name string, fields map[string]string) *int64 {
	s := strings.TrimSpace(r.URL.Query().Get(name))
	if s == "" {
		return nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 1 {
		fields[name] = "Debe ser un número entero positivo."
		return nil
	}
	return &n
}

// QueryBool lee un filtro booleano opcional (?activo=true).
func QueryBool(r *http.Request, name string, fields map[string]string) *bool {
	s := strings.TrimSpace(r.URL.Query().Get(name))
	if s == "" {
		return nil
	}
	b, err := strconv.ParseBool(s)
	if err != nil {
		fields[name] = "Debe ser true o false."
		return nil
	}
	return &b
}

// LikePattern escapa % y _ para usar texto del usuario en un LIKE de forma segura.
func LikePattern(s string) string {
	s = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.TrimSpace(s))
	return "%" + s + "%"
}
