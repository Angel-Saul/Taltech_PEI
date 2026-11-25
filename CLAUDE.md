# Taltech_PEI · guía para Claude Code

Lee [docs/context/00_CONTEXTO_ACTUAL.md](docs/context/00_CONTEXTO_ACTUAL.md) primero. Luego consulta solo lo relevante:

- API y contratos: [backend/api/README.md](backend/api/README.md) y backend/api/openapi.yaml.
- Servicios, DB, auth y Outbox: [backend/README.md](backend/README.md), docs/context/01_ARQUITECTURA.md.
- UI y cobertura: [frontend/README.md](frontend/README.md), frontend/COBERTURA.md.
- Tokens visuales: [frontend/DESIGN_SYSTEM.md](frontend/DESIGN_SYSTEM.md), frontend/PALETA_COLORES.html.
- Auditoría del frontend y trazabilidad RN: frontend/AUDITORIA_FRONTEND.md. Marca: frontend/BRAND_GUIDELINES.md.
- Estado, avances, pendientes, mapa y reglas: docs/context/02_AVANCES.md a 05_REGLAS_NEGOCIO.md.
- Retomar trabajo: docs/context/06_HANDOFF_CLAUDE.md.

## Reglas

- Responde en español. No cambies la lógica si la tarea es documental.
- No leas ni publiques archivos .env; usa .env.example como referencia.
- MySQL contiene datos de negocio; MongoDB recibe auditoría. El navegador solo consume la API.
- Distingue código presente de pruebas realmente ejecutadas.
- No ejecutes migraciones ni alteres bases sin solicitud expresa.
- Mantén OpenAPI, matriz RBAC y README sincronizados con cambios.
- El frontend versionado usa src/App.vue, src/api.js, src/composables, src/components y src/design-system.css. Archivos nuevos bajo frontend/ requieren git add -f (regla local en .git/info/exclude). No confundas archivos legacy locales excluidos por .git/info/exclude con fuentes activas.
- Los módulos están separados: backend/ y frontend/; consulta sus README antes de actuar.
