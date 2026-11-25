# Handoff de desarrollo

## Punto de partida

Repo Taltech_PEI, rama Luis. Fetch realizado. main avanzó a decc9c8, guardó README en 0c80df2 y corrigió sus referencias en 4d07a68; Luis integró main por fast-forward hasta 4d07a68, 16 commits ahead de origin/Luis antes del commit documental especializado. No hubo conflictos ni push. Revisa git status antes de iniciar: PEI_estado_y_siguientes_pasos.md es untracked preexistente y debe conservarse.

## Qué leer

- Global: docs/context/00_CONTEXTO_ACTUAL.md.
- API rutas/ejemplos: backend/api/README.md; detalles autoritativos backend/api/openapi.yaml.
- Backend: backend/README.md.
- UI: frontend/README.md y frontend/COBERTURA.md.
- Sistema visual: frontend/DESIGN_SYSTEM.md y frontend/PALETA_COLORES.html.
- Prioridades/reglas: docs/context/03_PENDIENTES.md y 05_REGLAS_NEGOCIO.md.

## Arquitectura y código activo

Backend Go en backend/, MySQL negocio + Outbox y MongoDB auditoría. No ejecutar SQL. Frontend versionado está en frontend/src/App.vue, api.js, components y hojas CSS. Router captura rutas en App.vue. No hay Pinia ni tests frontend. Archivos anteriores bajo views/stores/api/client.js son locales excluidos por .git/info/exclude; no borrarlos ni asumirlos como fuente activa.

La interfaz cubre muchos recorridos según COBERTURA.md, pero falta prueba E2E verificable. No declarar funcionalidad probada por aparecer en README.

## Continuación sugerida

1. Verificar git status/branch y no sobrescribir cambios ajenos.
2. Ejecutar build frontend y pruebas backend en entorno seguro, si autorizado por la tarea.
3. Hacer recorrido funcional en DB aislada de visitante, admin, docente y estudiante.
4. Documentar diferencias UI/OpenAPI/API como issues concretas antes de refactor.
5. Para desarrollo visual, mantener tokens y revisar contraste/teclado; no cambiar marca por inferencia.

## Guardas

- No leer/versionar .env ni revelar credenciales.
- No correr migraciones contra datos reales.
- Browser consume API; nunca MySQL/Mongo.
- Al cambiar endpoints, actualizar OpenAPI, matriz RBAC, ejemplo frontend y README API.
- Separar código presente, pruebas existentes y resultados ejecutados.
- No hacer push; main y Luis no se han publicado con estos commits nuevos.

## Comandos

Desde backend: go test ./... (unitarias); integraciones usan -tags=integration y DB de prueba. Desde frontend: npm run build; npm run dev para Vite. No se ejecutaron durante esta auditoría.
