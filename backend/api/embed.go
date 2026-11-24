// Package api contiene el contrato OpenAPI y la página de documentación.
package api

import _ "embed"

// OpenAPI es el contrato de la API (api/openapi.yaml), incrustado en el binario.
//
//go:embed openapi.yaml
var OpenAPI []byte

// SwaggerHTML es la página que muestra el contrato con Swagger UI.
//
//go:embed swagger.html
var SwaggerHTML []byte
