# Análisis de riesgos · PEI

Rúbrica: **Unidad II · Gestión de amenazas** (análisis de riesgos del sistema documentado).

| Dato | Valor |
|---|---|
| Sistema | PEI · Plataforma de Evaluación de Integradoras (UTXJ, equipo TALTECH) |
| Alcance | API `sei-api` (Go), MySQL `pei_db`, MongoDB `pei_docs`, frontend Vue 3, respaldos y el equipo donde corren |
| Fecha | 2026-12-08 |
| Elaboró | _(nombre)_ |
| Metodología | ISO/IEC 27005 y NIST SP 800-30, simplificadas: riesgo = probabilidad × impacto |

## 1. Arquitectura que se analiza

```text
Navegador (Vue 3, :5173) ──HTTPS opcional──► sei-api (Go, :8080) ──► MySQL 9.5 (:40343, pei_db, fuente de verdad)
                                                 │                    └─ tabla bitacora (auditoría, outbox)
                                                 ├──► MongoDB (:27017, pei_docs.audit_events, copia de auditoría)
                                                 ├──► carpeta uploads/ (evidencias)
                                                 └──► servidor SMTP (recuperación de contraseña)
Respaldos: respaldo.ps1 ──► C:\Users\…\PEI_respaldos  +  USB  +  OneDrive (cifrado AES-256)
```

Todo corre en un solo equipo con Windows 11 (prototipo). El frontend nunca se conecta directamente a las bases de datos.

## 2. Activos

| ID | Activo | Dónde vive | C | I | D | Valor |
|---|---|---|---|---|---|---|
| A1 | Datos personales: nombres, correos, matrículas de estudiantes y evaluadores | `usuarios`, `estudiantes`, `evaluadores` | Alta | Media | Media | **Alto** |
| A2 | Credenciales: hashes bcrypt, refresh tokens, tokens de recuperación y de enlace | `usuarios.password_hash`, `tokens_refresh`, `tokens_recuperacion`, `sesiones_evaluador` | Alta | Alta | Baja | **Alto** |
| A3 | Evaluaciones y puntajes | `evaluaciones`, `evaluacion_detalles`, `proyectos.puntaje_final` | Media | **Muy alta** | Alta | **Muy alto** |
| A4 | Resultados publicados (ranking y lugares) | `resultados` | Baja (son públicos) | **Muy alta** | Alta | **Alto** |
| A5 | Evidencias de los proyectos (archivos) | `backend/uploads/` + `evidencias` | Media | Alta | Media | Medio |
| A6 | Auditoría | `bitacora` (MySQL) y `audit_events` (MongoDB) | Media | **Muy alta** | Media | **Alto** |
| A7 | Secretos de configuración: `SEI_JWT_SECRET`, contraseñas de BD y SMTP | `backend/.env` | **Muy alta** | Alta | Baja | **Muy alto** |
| A8 | Disponibilidad del servicio durante el evento (días de evaluación) | Equipo servidor | Baja | Baja | **Muy alta** | Alto |
| A9 | Respaldos | Disco local, USB y OneDrive | Alta | Alta | Alta | Alto |

C = confidencialidad, I = integridad, D = disponibilidad.

## 3. Escalas

| Nivel | Probabilidad | Impacto |
|---|---|---|
| 1 | Rara: requiere conocimientos y acceso poco comunes | Mínimo: sin efecto en datos ni en el evento |
| 2 | Improbable | Bajo: molestia, se corrige en minutos |
| 3 | Posible | Moderado: afecta a algunos usuarios o datos; se recupera con esfuerzo |
| 4 | Probable | Alto: expone datos personales o altera calificaciones |
| 5 | Casi segura: ataque automatizado común | Crítico: resultados del evento comprometidos o pérdida total de datos |

**Nivel de riesgo = P × I:** 1–6 **Bajo** · 8–12 **Medio** · 15–25 **Alto**.

- **Riesgo inherente:** el que habría sin controles.
- **Riesgo residual:** el que queda con los controles **ya implementados** en PEI.

## 4. Matriz de riesgos

| ID | Amenaza / escenario | Activos | P | I | Inherente | Controles implementados (archivo) | P' | I' | Residual | Tratamiento |
|---|---|---|---|---|---|---|---|---|---|---|
| R01 | Fuerza bruta o *credential stuffing* contra `/auth/login` | A2, A1 | 5 | 4 | **20 Alto** | Bloqueo de 15 minutos tras 5 fallos (`auth/service.go` → `Login`); 20 peticiones por minuto por IP (`httpx/ratelimit.go`); bcrypt costo 12 (`auth/password.go`); política de 10 o más caracteres con complejidad | 2 | 3 | **6 Bajo** | Aceptar |
| R02 | Bloqueo intencional de cuentas ajenas, enviando 5 contraseñas falsas a la cuenta de un evaluador | A8 | 3 | 3 | **9 Medio** | Bloqueo temporal, no permanente; límite por IP; el administrador puede reiniciar la contraseña; queda en auditoría (`cuenta_bloqueada`) | 3 | 2 | **6 Bajo** | Aceptar; vigilar en el monitoreo (Unidad IV) |
| R03 | Inyección SQL | A1–A4, A6 | 4 | 5 | **20 Alto** | Solo `database/sql` con parámetros `?`; los `WHERE` y `SET` dinámicos usan columnas fijas del código (`usuarios/service.go:831`); `MultiStatements=false` (`platform/mysqldb/mysqldb.go`) | 1 | 5 | **5 Bajo** | Aceptar; probar en la Unidad III |
| R04 | La API se conectaba a MySQL como `root` (hallazgo del 2026-12-08 en `backend/.env`): un fallo en la API habría dado control total del servidor MySQL | A1–A7 | 2 | 5 | **10 Medio** | **Resuelto el 2026-12-08:** la API usa `sei_app` (solo SELECT, INSERT, UPDATE y DELETE sobre `pei_db`); los respaldos y el monitor usan `pei_respaldo` (solo lectura). La prueba `TestMySQLMinimoPrivilegio` falla si la API recibe permisos peligrosos | 1 | 3 | **3 Bajo** | Aceptar |
| R05 | XSS que roba los tokens guardados en `localStorage` (`frontend/src/api.js`) | A2 | 3 | 4 | **12 Medio** | Vue escapa `{{ }}` por defecto; el único `v-html` pinta iconos fijos (`AppIcon.vue`); **CSP del frontend** (`frontend/csp.js`: `script-src 'self'`, `connect-src` solo la app y la API) y **CSP de la API** (`httpx/middleware.go`, `APICSP`); `nosniff`; las evidencias se sirven con CSP `sandbox` (`proyectos/handler.go:388`) | 1 | 4 | **4 Bajo** | Aceptar; probado en `PRUEBAS_OWASP.md` (P4 y P5) |
| R06 | CSRF: acciones hechas desde otro sitio con la sesión de la víctima | A3, A4 | 3 | 4 | **12 Medio** | La sesión viaja en `Authorization: Bearer`, no en cookies; CORS con lista fija de orígenes (`httpx/middleware.go`) | 1 | 4 | **4 Bajo** | Aceptar; documentar en la Unidad III |
| R07 | Acceso indebido: un estudiante ve proyectos ajenos o un docente evalúa sin asignación (IDOR o escalada) | A1, A3 | 4 | 4 | **16 Alto** | Permisos por bits en cada ruta (`auth/permissions.go`, `Guard`); matriz de 93 operaciones × roles (`server/rbac_test.go`); sin `proyectos.ver_todos` se responde 404; el evaluador debe estar asignado (`evaluaciones/asignaciones.go`); los triggers `trg_evaluaciones_*` y `trg_detalles_*` impiden cambios inválidos en la BD | 1 | 4 | **4 Bajo** | Aceptar |
| R08 | Alteración de calificaciones por un evaluador o administrador después de evaluar | A3, A4 | 3 | 5 | **15 Alto** | Una evaluación completada no se edita (trigger `trg_detalles_*`); reabrirla exige `motivo` y que los resultados no estén publicados; todo queda en la bitácora con valores antes y después; la rúbrica se bloquea al primer uso (`trg_evaluaciones_ai`) | 2 | 4 | **8 Medio** | Aceptar; revisar la bitácora antes de publicar resultados (Unidad IV) |
| R09 | Robo de sesión: copiar el access o el refresh token | A2 | 3 | 4 | **12 Medio** | El access token dura 1 hora; el refresh rota y, si se reutiliza, se revocan todas las sesiones (`refresh_reutilizado`); se guarda como SHA-256; HTTPS opcional | 2 | 3 | **6 Bajo** | Aceptar con HTTPS activo |
| R10 | Intercepción en la red local (Wi-Fi del evento) si no hay HTTPS | A2, A1 | 4 | 4 | **16 Alto** | HTTPS con TLS 1.2 o superior y HSTS (`server/server.go`); producción no arranca sin TLS (`config/config.go`) | 1 | 4 | **4 Bajo** si se activa · **16 Alto** si el evento usa HTTP | **Mitigar:** activar `SEI_TLS_CERT` y `SEI_TLS_KEY` antes del evento |
| R11 | Subida de archivo malicioso (ejecutable disfrazado, HTML con script) | A5, A8 | 3 | 3 | **9 Medio** | El tipo se detecta por el contenido, no por la extensión (`proyectos/storage.go`); lista blanca (PDF, imágenes, MP4, Office); límite `SEI_UPLOAD_MAX_MB`; SHA-256; la descarga va con CSP `sandbox` y `nosniff` | 1 | 3 | **3 Bajo** | Aceptar |
| R12 | Filtración de secretos (`.env` subido a GitHub o escrito en los logs) | A7 | 3 | 5 | **15 Alto** | `.env` en `.gitignore` (verificado con `git check-ignore`); el log oculta contraseñas (`Config.LogValue`, `RedactURI`); la API exige un `SEI_JWT_SECRET` de 32 caracteres o más y rechaza el valor de ejemplo | 1 | 5 | **5 Bajo** | Aceptar |
| R13 | Pérdida de datos por falla de disco, borrado accidental o ransomware | A1–A6, A9 | 3 | 5 | **15 Alto** | Respaldo 3-2-1 con verificación SHA-256 y copia cifrada en OneDrive (`scripts/respaldo.ps1`); restauración probada el 2026-12-08 (`RESPALDOS_3-2-1.md`) | 2 | 2 | **4 Bajo** | Completar la copia en USB |
| R14 | Dependencias con vulnerabilidades conocidas (CVE) | Todos | 3 | 4 | **12 Medio** | Revisión con `govulncheck` y `npm audit` (`scripts/auditar_dependencias.ps1`); bitácora de parches | 2 | 3 | **6 Bajo** | Revisar cada mes y antes del evento |
| R15 | Denegación de servicio por saturación de peticiones | A8 | 3 | 4 | **12 Medio** | Timeouts de lectura y escritura, `MaxHeaderBytes`, límite de subida, límite por IP en las rutas de autenticación | 3 | 3 | **9 Medio** | Aceptar en el prototipo; en producción, proxy con límite global |
| R16 | Enumeración de usuarios (saber qué correos existen) | A1 | 4 | 2 | **8 Medio** | El login responde igual exista o no el correo y compara contra un hash falso para igualar el tiempo (`dummyHash`); `POST /auth/recuperar` siempre responde 202 | 1 | 2 | **2 Bajo** | Aceptar |
| R17 | Enlace o QR de un evaluador reenviado a otra persona | A3 | 3 | 4 | **12 Medio** | Token en el fragmento `#token=` (no llega a servidores ni logs); sesión limitada a evaluar; vence al terminar el evento; uno nuevo revoca el anterior; se guarda como SHA-256 (`enlaces/service.go`) | 2 | 3 | **6 Bajo** | Aceptar |
| R18 | Repudio: alguien niega haber hecho un cambio | A3, A6 | 3 | 3 | **9 Medio** | Cada cambio escribe en `bitacora` dentro de la misma transacción, con usuario, IP, user-agent y `request_id`; copia en MongoDB (`internal/audit`) | 1 | 3 | **3 Bajo** | Aceptar |
| R19 | Robo o acceso físico al equipo servidor | A1–A9 | 2 | 5 | **10 Medio** | Contraseñas e hashes no reversibles; copia de la nube cifrada | 2 | 4 | **8 Medio** | **Mitigar:** BitLocker (`CIFRADO.md`) |
| R20 | Toma de cuenta por el enlace de recuperación | A2 | 3 | 4 | **12 Medio** | Token de 256 bits, un solo uso, vigencia de 1 hora, guardado como SHA-256; máximo uno por minuto por cuenta; al restablecer se cierran todas las sesiones; enlace https obligatorio en producción | 1 | 4 | **4 Bajo** | Aceptar |

## 5. Mapa de calor del riesgo residual

| Probabilidad ↓ / Impacto → | 1 | 2 | 3 | 4 | 5 |
|---|---|---|---|---|---|
| **5** | | | | | |
| **4** | | | | | |
| **3** | | R02 | R15 | | |
| **2** | | R13 | R01, R09, R14, R17 | R08, R19 | |
| **1** | | R16 | R04, R11, R18 | R05, R06, R07, R10\*, R20 | R03, R12 |

\* R10 queda en P1 solo si se activa HTTPS.

## 6. Plan de tratamiento

| Prioridad | Riesgo | Acción | Responsable | Fecha límite | Estado |
|---|---|---|---|---|---|
| 1 | R04 | Crear el usuario `sei_app` con `db/mysql/usuario_app_opcional.sql` y cambiar `MYSQL_USER` y `MYSQL_PASSWORD` en el `.env` | _(nombre)_ | Antes del evento | ✅ 2026-12-08: `sei_app` y `pei_respaldo`; 26 pruebas de integración en verde |
| 2 | R10 | Activar HTTPS con certificado (`CIFRADO.md`) en el equipo del evento | _(nombre)_ | Antes del evento | ✅ 2026-12-08: certificado de mkcert en el equipo de desarrollo; `/health` responde por HTTPS con HSTS y HTTP sin cifrar da 400. Repetir en el equipo del evento |
| 3 | R05 | CSP global y revisión del almacenamiento de tokens | Equipo | Unidad III | ✅ CSP en el frontend y la API (2026-12-08); los tokens en `localStorage` quedan como riesgo aceptado (`PRUEBAS_OWASP.md` §1.2) |
| 4 | R13 | Completar la copia en USB (`-DestinoSecundario`) y programar la tarea diaria | _(nombre)_ | 1 semana | ⏳ Pendiente |
| 5 | R14 | Ejecutar `auditar_dependencias.ps1` y anotar los hallazgos en `BITACORA_PARCHES.md` | _(nombre)_ | Mensual | ✅ Revisión 1 (2026-12-08): 0 vulnerabilidades alcanzables y 0 en npm; actualizar `x/crypto` a v0.60.0 |
| 6 | R19 | Activar BitLocker en el equipo servidor | _(nombre)_ | Antes del evento | ⏳ Pendiente |
| 7 | R02, R08 | Alertas por cuentas bloqueadas y por reaperturas de evaluaciones | Equipo | Unidad IV | ⏳ Pendiente |

Cuando una acción se termine, se actualiza su fila y se registra en `BITACORA_PARCHES.md`.

## 7. Riesgos aceptados

Los riesgos residuales **Bajos** se aceptan porque el costo de reducirlos más supera su impacto en un prototipo académico de un solo servidor. R15 (Medio) se acepta para el prototipo; en producción se pondría un proxy inverso con límite global de peticiones.

| Aprobó | Cargo | Fecha | Firma |
|---|---|---|---|
| | | | |

## 8. Evidencias para la bitácora

> 📸 **Evidencia 1:** esta matriz exportada a PDF o con captura, con la tabla de la sección 4.
>
> 📸 **Evidencia 2 (R04 antes):** `backend\.env` mostrando `MYSQL_USER=root` (**tapa la contraseña**). **Después:** `MYSQL_USER=sei_app` y `SHOW GRANTS FOR 'sei_app'@'127.0.0.1';`.
>
> 📸 **Evidencia 3 (R12):** `git check-ignore -v backend/.env` mostrando que está ignorado.
>
> 🔗 **Enlace GitHub:** `docs/seguridad/ANALISIS_RIESGOS.md`.
