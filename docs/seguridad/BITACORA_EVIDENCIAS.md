# Bitácora de evidencias de seguridad · PEI

Rúbrica: **Unidad 4 y Proyecto Integrador**. Cubre el criterio 6 (bitácora con evidencias) y es el índice de los criterios 1 a 5.

| Dato | Valor |
|---|---|
| Proyecto | PEI · Plataforma de Evaluación de Integradoras · UTXJ |
| Equipo | TALTECH |
| Repositorio | https://github.com/Angel-Saul/Taltech_PEI (ramas `main` y `Luis`) |
| Responsable de la bitácora | Luis Felipe Cázarez Márquez |
| Fecha | 2026-12-08 |

**Cómo llenarla:**

- Guarda cada captura en `docs/evidencias/seguridad/` con su número (`E-01.png`, `E-02.png`…). El enlace `![E-01](../evidencias/seguridad/E-01.png)` de cada fila se mostrará solo.
- Para los enlaces de GitHub, usa la ruta del archivo sobre la rama publicada: `https://github.com/Angel-Saul/Taltech_PEI/blob/main/<ruta>`.
- Cada subpunto describe la **implementación real en PEI** (archivo, función, configuración). El detalle está en el documento indicado.

---

## Criterio 1 · Sistema web funcional (2.0 pts)

| Subpunto | Implementación en PEI | Documento |
|---|---|---|
| Sistema completo y conectado a su base de datos | API Go `sei-api` (93 operaciones) → MySQL 9.5 `pei_db` (28 tablas, 19 triggers) + MongoDB `pei_docs`; frontend Vue 3. Salud en `GET /health` (`internal/health`) | `Recursos/INSTALACION.md`, `docs/ARQUITECTURA.md` |
| Login, gestión de roles y CRUD | Login JWT (`internal/auth`); 4 roles con permisos por bits y permisos extra por usuario (`internal/usuarios`); CRUD de eventos, convocatorias, proyectos, evidencias, rúbricas, evaluaciones y resultados (`internal/*`) | `backend/README.md`, Swagger `/docs` |
| Pruebas | Unitarias (`go test ./...`), 25 de integración contra MySQL y MongoDB reales (`internal/integration`), matriz de permisos de 93 operaciones (`server/rbac_test.go`), frontend (`npm test`) | — |
| Corrección 2026-12-08 | La vista de evaluación quedaba en blanco al guardar o completar (`resetDraft` borraba `draft.levels`); corregido en `frontend/src/App.vue` | `BITACORA_PARCHES.md` |

| # | Evidencia | Captura o enlace |
|---|---|---|
| E-01 | Inicio de sesión en la app y perfil mostrando el rol y los permisos | ![E-01](../evidencias/seguridad/E-01.png) |
| E-02 | Menú distinto para administrador y estudiante (dos capturas lado a lado) | ![E-02](../evidencias/seguridad/E-02.png) |
| E-03 | CRUD: crear un evento y verlo en la lista; editarlo | ![E-03](../evidencias/seguridad/E-03.png) |
| E-04 | CRUD: registrar un proyecto con integrantes, ODS y evidencia | ![E-04](../evidencias/seguridad/E-04.png) |
| E-05 | Evaluación: guardar avance y completar **sin que la vista quede en blanco**; ranking del evento | ![E-05](../evidencias/seguridad/E-05.png) |
| E-06 | `go test ./...` y `go test -tags=integration -count=1 -v ./internal/integration/` en verde | ![E-06](../evidencias/seguridad/E-06.png) |
| E-07 | `GET /health` con `"estado":"ok"` y MySQL y MongoDB conectados | ![E-07](../evidencias/seguridad/E-07.png) |
| E-08 | Swagger en `http://localhost:8080/docs` | ![E-08](../evidencias/seguridad/E-08.png) |

---

## Criterio 2 · Unidad I · Fundamentos de seguridad (1.5 pts)

| Subpunto | Implementación en PEI | Documento |
|---|---|---|
| Hash + sal de contraseñas | bcrypt costo 12, con sal por contraseña (`auth/password.go`, `BcryptHasher`); refresh y tokens de recuperación como SHA-256 | `POLITICA_CONTRASENAS.md` |
| HTTPS y cifrado en tránsito y en reposo | TLS 1.2+ con suites ECDHE/AEAD y HSTS (`server/server.go` `LoadTLS`, `SEI_TLS_CERT/KEY`); producción no arranca sin TLS (`config.go`); SMTP con STARTTLS obligatorio; respaldo en la nube con AES-256; BitLocker | `CIFRADO.md` |
| Respaldos 3-2-1 | `scripts/respaldo.ps1` (local + USB + OneDrive cifrado, SHA-256, retención de 14); `restaurar.ps1`; usuario de solo lectura `pei_respaldo`; restauración probada el 2026-12-08 | `RESPALDOS_3-2-1.md` |
| RBAC en backend y rutas | 11 permisos en máscara de bits (`auth/permissions.go`), `Guard` en cada ruta (`auth/middleware.go`), matriz de 93 operaciones × 4 roles (`server/rbac_test.go`) | `docs/ARQUITECTURA.md`, `PRUEBAS_OWASP.md` P8 |
| Política de contraseñas | 10 a 72 caracteres, mayúscula, minúscula, número y símbolo, sin palabras comunes ni datos personales (`ValidatePassword`); contraseña temporal obligatoria de cambiar | `POLITICA_CONTRASENAS.md` |

| # | Evidencia | Captura o enlace |
|---|---|---|
| E-09 | `SELECT email, LEFT(password_hash,7), LENGTH(password_hash) FROM usuarios LIMIT 5;` mostrando `$2a$12$` y 60 caracteres | ![E-09](../evidencias/seguridad/E-09.png) |
| E-10 | `go test ./internal/auth/ -run "Password|Temp" -v` en verde | ![E-10](../evidencias/seguridad/E-10.png) |
| E-11 | Swagger `PUT /auth/password` con `password123` → 422 con el mensaje de la política | ![E-11](../evidencias/seguridad/E-11.png) |
| E-12 | API con HTTPS: log `protocolo=https` y candado del navegador en `https://localhost:8080/docs` | ![E-12](../evidencias/seguridad/E-12.png) |
| E-13 | `curl.exe -I https://localhost:8080/health` con `Strict-Transport-Security`, y TLS 1.1 rechazado | ![E-13](../evidencias/seguridad/E-13.png) |
| E-14 | `respaldo.ps1` con copia 1, copia 2 (USB) y copia 3 (nube cifrada) | ![E-14](../evidencias/seguridad/E-14.png) |
| E-15 | El `.7z` en OneDrive pidiendo contraseña al abrirlo | ![E-15](../evidencias/seguridad/E-15.png) |
| E-16 | `restaurar.ps1` con los conteos (9, 2, 3, 3, 1065; 19 triggers) junto a los de `pei_db` | ![E-16](../evidencias/seguridad/E-16.png) |
| E-17 | La tarea «PEI respaldo diario» en el Programador de tareas | ![E-17](../evidencias/seguridad/E-17.png) |
| E-18 | `go test ./internal/server/ -run RBAC -v` (matriz de 93 operaciones) | ![E-18](../evidencias/seguridad/E-18.png) |
| E-19 | `manage-bde -status` (BitLocker), opcional | ![E-19](../evidencias/seguridad/E-19.png) |
| 🔗 | `backend/internal/auth/password.go`, `backend/internal/server/server.go`, `backend/scripts/respaldo.ps1` | _(pegar enlaces)_ |

---

## Criterio 3 · Unidad II · Gestión de amenazas (1.5 pts)

| Subpunto | Implementación en PEI | Documento |
|---|---|---|
| Análisis de riesgos | 9 activos, 20 riesgos con probabilidad e impacto inherente y residual, mapa de calor y plan de tratamiento | `ANALISIS_RIESGOS.md` |
| Logs de accesos (éxito y fallo, fecha, usuario, IP) | `bitacora` (MySQL, misma transacción) + `audit_events` (MongoDB) con `login`, `login_fallido`, `cuenta_bloqueada`…; IP, navegador y `request_id`; log HTTP por petición (`AccessLog`), también en archivo con `SEI_LOG_FILE` | `REGISTRO_ACCESOS_Y_FUERZA_BRUTA.md` §1 |
| Detección y mitigación de fuerza bruta | 20 peticiones por minuto por IP (`httpx/ratelimit.go`) + bloqueo de 15 minutos tras 5 fallos guardado en MySQL (`auth/service.go`) + bcrypt + alerta `fuerza_bruta` en el monitor | `REGISTRO_ACCESOS_Y_FUERZA_BRUTA.md` §2 |
| Revisión de CVE | `scripts/auditar_dependencias.ps1` (govulncheck + npm audit): revisión 1 con 4 avisos no alcanzables en `x/crypto`; revisión 2 sin avisos | `REVISION_CVE.md`, `reportes/CVE_*.md` |
| Bitácora de parches | 11 registros: HTTPS, política, respaldos, `x/crypto` v0.54.0 → v0.60.0, driver de MySQL… | `BITACORA_PARCHES.md` |

| # | Evidencia | Captura o enlace |
|---|---|---|
| E-20 | La matriz de riesgos (sección 4) y el mapa de calor | ![E-20](../evidencias/seguridad/E-20.png) |
| E-21 | R04 corregido: `go test -tags=integration -v -run "SchemaVersion|MinimoPrivilegio" ./internal/integration/` mostrando los permisos de `sei_app` | ![E-21](../evidencias/seguridad/E-21.png) |
| E-22 | Consulta de accesos (sección 1.3) con fecha, acción, usuario e IP | ![E-22](../evidencias/seguridad/E-22.png) |
| E-23 | Un documento `cuenta_bloqueada` en MongoDB Compass (`audit_events`) | ![E-23](../evidencias/seguridad/E-23.png) |
| E-24 | Prueba manual de fuerza bruta: 401 ×4 → 429 | ![E-24](../evidencias/seguridad/E-24.png) |
| E-25 | `auditar_dependencias.ps1` y los reportes `CVE_20261208_2000.md` (4 avisos) y `CVE_20261208_2002.md` (0) | ![E-25](../evidencias/seguridad/E-25.png) |
| E-26 | `git show 2b4f87d -- backend/go.mod` (x/crypto v0.54.0 → v0.60.0) | ![E-26](../evidencias/seguridad/E-26.png) |
| 🔗 | `docs/seguridad/ANALISIS_RIESGOS.md`, `backend/internal/auth/service.go` (`Login`), `docs/seguridad/reportes/` | _(pegar enlaces)_ |

---

## Criterio 4 · Unidad III · Hacking ético y vulnerabilidades (1.5 pts)

| Subpunto | Implementación en PEI | Documento |
|---|---|---|
| Inyección SQL | `database/sql` con `?` en todo el backend; `WHERE` y `SET` dinámicos con columnas fijas; `ORDER BY` con lista cerrada; `MultiStatements=false`; errores sin detalle | `PRUEBAS_OWASP.md` §1.1 |
| XSS | Escape de Vue; sin `v-html` con datos; **CSP del frontend** (`frontend/csp.js`) y **de la API** (`APICSP`, `DocsCSP`); `nosniff`; URLs validadas; evidencias con CSP `sandbox` | `PRUEBAS_OWASP.md` §1.2 |
| CSRF | Sesión en `Authorization: Bearer`, sin cookies (por eso no hace falta token CSRF ni `SameSite`); CORS con lista fija | `PRUEBAS_OWASP.md` §1.3 |
| Guía de pentest (antes, prueba y mitigación) | 11 casos (P1–P11); `scripts/pentest_owasp.ps1` con 27 ataques; `pruebas/csrf_atacante.html`; antes: 23/3, después: 26/0 | `PRUEBAS_OWASP.md` §2–3, `reportes/PENTEST_*.md` |

| # | Evidencia | Captura o enlace |
|---|---|---|
| E-27 | `pentest_owasp.ps1` **antes**: 23 mitigados y 3 vulnerables (`PENTEST_20261208_2035.md`) | ![E-27](../evidencias/seguridad/E-27.png) |
| E-28 | `pentest_owasp.ps1` **después**: 26 mitigados y 0 vulnerables (`PENTEST_20261208_2037.md`) | ![E-28](../evidencias/seguridad/E-28.png) |
| E-29 | P4: nombre `<img src=x onerror=…>` mostrado como texto en la app | ![E-29](../evidencias/seguridad/E-29.png) |
| E-30 | P5: DevTools → Consola con «Refused to execute…» y «Refused to connect…» | ![E-30](../evidencias/seguridad/E-30.png) |
| E-31 | P6: `curl.exe -I` con la cabecera `Content-Security-Policy` | ![E-31](../evidencias/seguridad/E-31.png) |
| E-32 | P7: `csrf_atacante.html` con 401 en el iframe y el bloqueo de CORS | ![E-32](../evidencias/seguridad/E-32.png) |
| E-33 | P11: archivo HTML renombrado a `.pdf` → 422 «Tipo de archivo no permitido» | ![E-33](../evidencias/seguridad/E-33.png) |
| E-34 | `go test ./internal/server/ -run ContentSecurityPolicy -v` y `npm test` (8/8) | ![E-34](../evidencias/seguridad/E-34.png) |
| 🔗 | `backend/internal/httpx/middleware.go`, `frontend/csp.js`, `backend/scripts/pentest_owasp.ps1` | _(pegar enlaces)_ |

---

## Criterio 5 · Unidad IV · Análisis, defensa y reporteo (1.0 pt)

| Subpunto | Implementación en PEI | Documento |
|---|---|---|
| Monitoreo continuo | `scripts/monitor.ps1`: salud, 12 reglas sobre la bitácora (fuerza bruta por IP, `refresh_reutilizado`, permisos, reaperturas…), outbox y errores del log; alertas en consola, `logs/alertas.log`, notificación de Windows y webhook. Log de la API en archivo (`SEI_LOG_FILE`) | `MONITOREO.md` |
| Plan de respuesta a incidentes | Roles TALTECH, severidades S1–S4 con tiempos, fases NIST 800-61, 7 guías (fuerza bruta, cuenta comprometida, calificaciones alteradas, secreto filtrado, caída, ransomware, CVE), consultas SQL y comunicación | `RESPUESTA_INCIDENTES.md` |
| Reporte post-ataque | Ejemplo real INC-2026-001 (pentest del 2026-12-08: línea de tiempo, causa raíz, impacto y acciones con sus commits) y plantilla | `REPORTE_POST_INCIDENTE.md` |

| # | Evidencia | Captura o enlace |
|---|---|---|
| E-35 | `monitor.ps1` en ciclos normales (`salud=ok … alertas=0`) | ![E-35](../evidencias/seguridad/E-35.png) |
| E-36 | Simulacro: `pentest_owasp.ps1 -FuerzaBruta` y el monitor con `ALTA cuenta_bloqueada` y `ALTA fuerza_bruta` + la notificación de Windows | ![E-36](../evidencias/seguridad/E-36.png) |
| E-37 | API detenida → `CRITICA api_caida` | ![E-37](../evidencias/seguridad/E-37.png) |
| E-38 | `logs/alertas.log` y `logs/sei-api.log` (líneas JSON) | ![E-38](../evidencias/seguridad/E-38.png) |
| E-39 | Plan de respuesta con el equipo y los contactos llenos (sección 2) | ![E-39](../evidencias/seguridad/E-39.png) |
| E-40 | Reporte INC-2026-001 con el resultado de la consulta de la bitácora pegado (sección 4) | ![E-40](../evidencias/seguridad/E-40.png) |
| 🔗 | `backend/scripts/monitor.ps1`, `docs/seguridad/RESPUESTA_INCIDENTES.md`, `docs/seguridad/REPORTE_POST_INCIDENTE.md` | _(pegar enlaces)_ |

---

## Estado de la rúbrica (2026-12-08)

| Criterio | Subpuntos | Implementación | Evidencias pendientes |
|---|---|---|---|
| 1 · Sistema funcional | 2 | ✅ Backend probado (25 de integración) y fallo de la vista de evaluación corregido | E-01 a E-08 |
| 2 · Unidad I | 5 | ✅ Todos. HTTPS con mkcert activo (2026-12-08). Pendiente en el equipo: copia en USB | E-09 a E-19 |
| 3 · Unidad II | 5 | ✅ Todos; R04 resuelto (`sei_app`) | E-20 a E-26 |
| 4 · Unidad III | 2 | ✅ Todos, con pentest de antes y después | E-27 y E-28 ya generados; E-29 a E-34 |
| 5 · Unidad IV | 3 | ✅ Todos | E-35 a E-40 |
| 6 · Bitácora | 1 | ✅ Este documento | Llenar las capturas y los enlaces |

## Documentos de seguridad

Todos en `docs/seguridad/`:

| Documento | Criterio |
|---|---|
| `POLITICA_CONTRASENAS.md`, `CIFRADO.md`, `RESPALDOS_3-2-1.md` | 2 |
| `ANALISIS_RIESGOS.md`, `REGISTRO_ACCESOS_Y_FUERZA_BRUTA.md`, `REVISION_CVE.md`, `BITACORA_PARCHES.md` | 3 |
| `PRUEBAS_OWASP.md`, `pruebas/csrf_atacante.html` | 4 |
| `MONITOREO.md`, `RESPUESTA_INCIDENTES.md`, `REPORTE_POST_INCIDENTE.md` | 5 |
| `reportes/` (CVE y PENTEST generados por los scripts) | 3 y 4 |
