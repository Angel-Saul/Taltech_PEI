# Mapa del repositorio

## Raíz

| Ruta | Propósito |
|---|---|
| README.md | Presentación institucional, arquitectura general y referencias |
| INSTALACION.md | Instalación local de servicios |
| backend/ | API Go, contrato, SQL/Mongo, pruebas |
| frontend/ | SPA Vue/Vite, CSS y documentos UI |
| Documentacion/ | Requisitos y material académico PDF/DOCX |
| Recursos/logos/ | Activos de identidad |
| docs/context/ | Diagnóstico y handoff |
| PEI_estado_y_siguientes_pasos.md | Documento histórico preexistente, conservado sin modificar |

## Backend

- cmd/sei-api/main.go: arranque, módulos, audit replay.
- api/openapi.yaml, embed.go, swagger.html: contrato/OpenAPI y Swagger.
- api/README.md: referencia REST especializada.
- db/mysql/0003_v3_base.sql y 0004_v4.sql: esquemas/migración existente.
- db/mongo/init.js: colección/índices de auditoría.
- internal/server: router y matriz RBAC.
- internal/auth, usuarios, catalogos, eventos, proyectos, rubricas, evaluaciones, enlaces, resultados, recuperacion: dominios.
- internal/audit, auditapi, platform/mongodb, platform/mail, platform/mysqldb: infraestructura/auditoría.
- internal/integration: pruebas con build tag integration.
- go.mod/go.sum/.env.example: módulo/dependencias/config de muestra.

## Frontend versionado

- index.html, vite.config.js, package.json/package-lock.json.
- src/main.js: montaje/router.
- src/App.vue: SPA, rutas, pantallas, handlers y formularios.
- src/api.js: cliente HTTP/sesión/errores.
- src/components/AppIcon.vue y HomeEventShowcase.vue.
- src/style.css y design-system.css.
- README.md, COBERTURA.md, DESIGN_SYSTEM.md, PALETA_COLORES.html.

En el workspace también aparecen archivos antiguos en frontend/src/views, stores, api/client.js y styles/base.css excluidos por .git/info/exclude. No están versionados/importados por main.js actual. Se dejaron intactos; al inventariar producto, usar archivos seguidos por Git.

Ignorar artefactos y secretos: node_modules, dist, uploads, .env, cachés y binarios.
