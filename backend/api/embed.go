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

// SwaggerInitJS arranca Swagger UI desde un archivo propio (la CSP de /docs no permite
// scripts en línea).
//
//go:embed swagger-init.js
var SwaggerInitJS []byte

// DocsCSP es la Content-Security-Policy de la página /docs: scripts y estilos solo de este
// servidor y del CDN de Swagger UI (unpkg), peticiones solo al mismo origen y sin iframes.
// 'unsafe-inline' en estilos lo requiere Swagger UI (usa atributos style); no aplica a scripts.
const DocsCSP = "default-src 'none'; script-src 'self' https://unpkg.com; " +
	"style-src 'self' 'unsafe-inline' https://unpkg.com; img-src 'self' data: https:; " +
	"font-src 'self' data: https://unpkg.com; connect-src 'self'; " +
	"frame-ancestors 'none'; base-uri 'none'; form-action 'self'; object-src 'none'"
