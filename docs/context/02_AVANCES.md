# Avances y evidencia reciente

## Funciones de backend presentes

Auth/sesiones/RBAC; usuarios, roles, estudiantes/evaluadores; carreras/grupos/ODS; eventos/convocatorias; proyectos, equipo, evidencias y preselección; rúbricas; asignaciones y evaluaciones/reapertura; acceso evaluador por enlace; ranking/estadísticas/publicación de resultados; recuperación por correo; auditoría Outbox/historial/replay.

Referencias principales: backend/internal/{auth,usuarios,catalogos,eventos,proyectos,rubricas,evaluaciones,enlaces,resultados,recuperacion,audit}. API lista en backend/api/README.md. No se probó la ejecución de estos flujos en este corte.

## UI presente en código de main

Público: inicio, eventos, proyectos, ODS, ranking/resultados, login/recuperación. Privado: dashboard y gestión de eventos/proyectos/personas/catálogos/rúbricas/asignaciones/evaluaciones/resultados/auditoría/perfil. Incluye formularios, modales, filtros y roles distintos según frontend/COBERTURA.md. App.vue consume rutas API reales; cobertura no es evidencia de prueba E2E.

## Integración de ramas de esta tarea

- Fetch actualizó refs: origin/main decc9c8; origin/Luis seguía en df8fdc6.
- main: fast-forward b121afb → decc9c8, sin conflictos.
- README inicial recuperado de c019d18 y usado como referencia de propósito, problema, objetivos, equipo.
- Commit de guardado main: 0c80df2, mensaje solicitado; corrección posterior de enlaces a documentos disponibles: 4d07a68.
- main se integró en Luis con fast-forward df8fdc6 → 4d07a68. Luis quedó 16 commits por delante de origin/Luis antes del commit de documentación especializada.
- Los cambios traídos de main agregaron frontend App.vue/API/styles, README y COBERTURA, lockfile, configuración Vite y material visual. Se conservaron los avances backend anteriores de Luis.
- Sin push.

## Cambios de documentación creados/actualizados

API: backend/api/README.md. Backend: backend/README.md actualizado con estado UI/link API (resto conserva guía existente). Frontend: frontend/README.md, frontend/DESIGN_SYSTEM.md, frontend/PALETA_COLORES.html. Contexto: CLAUDE.md y docs/context/00–06. README general se guardó en main y llegó a Luis.

El contexto previo de 23-nov sigue útil para reglas de negocio históricas, pero su afirmación de UI inexistente y sus pendientes de enlaces/resultados/reapertura ya no aplican. El detalle de reglas necesita cotejo de requisitos oficiales.

## Frontend · auditoría e implementación (2026-11-24, rama Luis)

Detalle y evidencia: frontend/AUDITORIA_FRONTEND.md y docs/evidencias/frontend-2026-11-24/.

- **P0 corregidos:**
  - Renovación de sesión única ante 401 en paralelo. Antes, el backend revocaba todas las sesiones al vencer el token.
  - Carga inicial después de `router.isReady()`. Antes aparecía un error falso en /login.
- **Reglas de negocio:**
  - RN-10: menú por permisos específicos y guardia de secciones.
  - RN-06: suma de ponderaciones en vivo.
  - RN-08: puntaje en vivo con la fórmula del trigger.
  - RN-18: manifest, iconos y service worker que solo guarda la interfaz estática.
  - RN-02: la preselección maneja errores y pide confirmación.
- **Experiencia de uso:**
  - Avisos y diálogos centralizados, sin confirm/prompt nativos.
  - Mensajes por código HTTP, sin detalles internos en 5xx.
  - Debounce en buscadores y descarte de respuestas obsoletas.
  - La portada distingue el estado vacío del error de conexión.
  - Contraste AA en --muted y --amber-ink.
- **Marca:** identidad PEI («P» con hito) con todas sus variantes, favicon, ICO, PNG, WebP, maskable y BrandLogo.vue. Ver frontend/BRAND_GUIDELINES.md.
- **Verificado:**
  - `npm test`: 4/4.
  - Compilación SFC + esbuild.
  - Chrome headless: diálogos 14/14, navegación 6/6 y PWA 5/5.
  - Sin desbordamiento a 390, 768, 1280 y 1440 px.
- **No verificado:** `npm run build` con Vite y flujos contra la API real (bloqueados en el entorno de Claude).
