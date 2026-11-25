# Arquitectura real

## Vista general

Navegador Vue 3 → HTTP/JSON + Bearer JWT → Go API net/http /api/v1 → MySQL (negocio y bitacora/Outbox) + MongoDB (colección audit_events).

No hay transacción ACID distribuida. Outbox escribe con operación MySQL y replica eventual a Mongo. La UI no conecta a DB.

## Backend/API

- Módulo Go sei-api, go 1.25.0; mysql driver 1.10.2, mongo-driver/v2 2.10.1, x/crypto 0.54.0.
- Entrada backend/cmd/sei-api/main.go, módulo raíz backend/. Carga configuración, conexiones, módulos, shutdown y comando audit replay.
- Paquetes por dominio registran rutas net/http en internal/server. Capas handler/service/store SQL; database/sql sin ORM.
- Contrato OpenAPI 3.0.3 v0.8.0 en backend/api/openapi.yaml, incrustado/servido como /openapi.yaml y /docs.
- Health consulta MySQL (requerido), Mongo opcional según configuración y cola Outbox.

## Frontend

Vite monta Vue y Router en frontend/src/main.js. La SPA activa está en App.vue, el cliente en api.js y componentes inline SVG/HomeEventShowcase. No hay store global en la versión activa versionada. Estado con Composition API; sesión JWT en localStorage. Tema CSS claro importado desde style.css + design-system.css. README de frontend y DESIGN_SYSTEM describen vistas y tokens.

Archivos antiguos bajo frontend/src/views, stores, api/client.js y styles/base.css existen localmente pero son excluidos por .git/info/exclude, no están rastreados ni se importan desde main.js actual; conservarlos sin tratarlos como fuente activa.

## Datos y esquemas

- Scripts SQL: backend/db/mysql/0003_v3_base.sql y 0004_v4.sql; el segundo registra schema_migraciones. La app comprueba versión mínima (default 0004_v4); no migra al iniciar.
- MySQL es fuente de verdad, driver UTC/utf8mb4, restricciones y triggers aplican reglas.
- MongoDB recibe auditoría en pei_docs.audit_events; backend/db/mongo/init.js inicializa colección/índices.
- Evidencias en filesystem local configurable, no en Mongo.
- Variables ejemplo: backend/.env.example y frontend/.env.example. Nunca usar .env en contexto.

## Seguridad

JWT HS256; access/refresh rotatorio; hashes de refresh/reset; bcrypt. Middleware backend verifica permisos (roles y permisos extra), rate limits, cambio obligatorio de clave y bloqueo. CORS configurable; SMTP para recuperación; upload con límite y validación de contenido. Detalle en backend/README.md y OpenAPI.

## Auditoría Outbox

Los cambios se anotan en MySQL dentro de transacción. Publicador copia lotes de eventos a Mongo idempotentemente con reintentos; Mongo caído degrada health y mantiene eventos pendientes. Auditoría puede consultarse desde MySQL como respaldo; audit replay reconstruye destino. Véase backend/internal/audit y platform/mongodb.

## Límites técnicos

No se verificaron runtime, DB desplegada, TLS, SMTP, build ni findings de dependencias. go.sum y package-lock aseguran resoluciones, no son auditoría de vulnerabilidades. No hay modo oscuro configurado.
