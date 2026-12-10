# Reporte post-incidente · PEI

Rúbrica: **Unidad IV · Análisis, defensa y reporteo** (plantilla o ejemplo de reporte post-ataque basado en la arquitectura real).

Este archivo tiene dos partes:

- **A. Ejemplo real:** el reporte del ataque controlado del 2026-12-08 contra la API de PEI (`INC-2026-001`), con los datos de `reportes/PENTEST_20261208_2035.md` y `PENTEST_20261208_2037.md`.
- **B. Plantilla en blanco** para incidentes futuros.

Se llena en los 5 días hábiles siguientes al cierre, según la fase 4.6 de `RESPUESTA_INCIDENTES.md`.

---

## A. Ejemplo: INC-2026-001 · Ataque automatizado OWASP contra la API (ejercicio controlado)

### 1. Resumen ejecutivo

El 8 de diciembre de 2026, entre las 20:35 y las 20:37, se ejecutó un ataque automatizado contra la API de PEI en el equipo de desarrollo (`backend/scripts/pentest_owasp.ps1`). Incluyó 27 técnicas del OWASP Top 10: inyección SQL, XSS, CSRF, falsificación de JWT, IDOR y acceso sin permisos.

- **23 ataques fueron bloqueados** por los controles existentes.
- **3 pruebas detectaron una debilidad:** la API en ejecución **no enviaba la cabecera Content-Security-Policy**. La causa: el servidor se arrancó antes de desplegar el cambio que la agrega.
- Se reinició la API con la versión corregida y, a las 20:37, el mismo ataque dio **26 bloqueados y 0 vulnerables**.

**No hubo acceso a datos, alteración de calificaciones ni interrupción del servicio.**

### 2. Datos del incidente

| Campo | Valor |
|---|---|
| ID | INC-2026-001 |
| Tipo | Ejercicio controlado (prueba de penetración autorizada) |
| Severidad | S3 · Media: debilidad de configuración sin explotación |
| Estado | **Cerrado** |
| Detectado por | `pentest_owasp.ps1` (pruebas #11, #13 y #14) |
| Sistemas | API `sei-api` (`http://localhost:8080`), MySQL `pei_db` |
| Origen del ataque | `127.0.0.1` (equipo XLUISCM) |
| Cuentas usadas | `admin@pei.demo`, `estudiante1@pei.demo` (demo) |
| Coordinador / técnico | Luis Felipe Cázarez Márquez |
| Fecha del reporte | 2026-12-08 |

### 3. Línea de tiempo (hora de México)

| Hora | Evento | Fuente |
|---|---|---|
| 20:27 | Se escriben en el equipo los cambios de la Unidad III: `APICSP` en `httpx/middleware.go` y `DocsCSP` en `api/embed.go`. Se confirman después en el commit `d2e5a94` | Fecha de modificación de los archivos |
| 20:35 | **Inicio del ataque.** 3 inyecciones SQL en `/auth/login`, 3 en `?q=` de proyectos, `UNION` en usuarios, `DROP TABLE` en eventos, `ORDER BY` y ruta → **bloqueadas** | `PENTEST_20261208_2035.md` #1–#10 |
| 20:35 | XSS almacenado: el nombre de `estudiante1` cambia a `<img src=x onerror=…>` y luego se restaura. La API responde JSON con `nosniff` **pero sin CSP** → **hallazgo #11** | #11; `bitacora` (`actualizar_perfil` ×2) |
| 20:35 | `/docs` sin cabecera CSP propia → **hallazgo #13**. Cabeceras de la API: falta `Content-Security-Policy` → **hallazgo #14** | #13, #14 |
| 20:35 | CSRF (formulario de otro origen, CORS), acceso sin permisos, IDOR, JWT `alg:none` y token alterado → **bloqueados** | #15–#26 |
| 20:35 | **Detección:** el reporte marca 23 mitigados, 3 vulnerables y 1 omitido | Consola del script |
| 20:36 | **Análisis:** `middleware.go` sí contiene `APICSP` (línea 167), pero `curl` no recibe la cabecera y no hay proceso en `:8080`. **Causa:** el proceso que respondió en el ataque era la compilación anterior | Revisión del código y de `Get-NetTCPConnection` |
| 20:36 | **Contención y erradicación:** se arranca `go run ./cmd/sei-api` con el código actual | Terminal de la API |
| 20:37 | **Verificación:** el mismo ataque da **26 mitigados y 0 vulnerables**. Swagger carga con su CSP | `PENTEST_20261208_2037.md` |
| 20:38 | **Cierre** y registro de los commits de la corrección (`d2e5a94` a `bd75278`) | `git log` |

### 4. Análisis técnico

**Qué funcionó (controles que bloquearon el ataque):**

| Ataque | Control | Archivo |
|---|---|---|
| Inyección SQL (10 variantes) | Consultas parametrizadas, `MultiStatements=false`, `orden` con lista cerrada, `PathID` numérico | `internal/*/service.go`, `platform/mysqldb/mysqldb.go`, `proyectos/handler.go` |
| `foto_url=javascript:` | Validación de URL http(s) | `auth/service.go` (`validatePhotoURL`) |
| CSRF | Sesión en `Authorization: Bearer`, sin cookies; CORS con lista fija | `auth/handler.go`, `httpx/middleware.go` (`CORS`) |
| Acceso sin permisos e IDOR | `Guard` + permisos por bits; 404 para proyectos ajenos | `auth/middleware.go`, `proyectos/service.go` |
| JWT `alg:none` y token alterado | Solo HS256 y `hmac.Equal` | `auth/jwt.go` |

**Qué falló:**

- **Debilidad:** sin CSP, si una respuesta de la API se abriera como documento, o si apareciera un XSS en Swagger, el navegador no tendría una segunda barrera.
- **Causa raíz:**
  - **Técnica:** la CSP no formaba parte de las cabeceras originales; se agregó en la Unidad III.
  - **De proceso:** después de cambiar el código, la API en ejecución no se reinició antes de probar. No había un paso de «reiniciar y comprobar la versión» en el procedimiento de despliegue.

**Evidencia preservada:** los dos reportes en `docs/seguridad/reportes/` y los commits `d2e5a94` a `bd75278`.

**Consulta de la bitácora para este intervalo** (20:35 a 20:38 en México equivale a 02:35 a 02:38 en UTC del 9 de diciembre):

```sql
SELECT accion, ip, COUNT(*) AS n
FROM bitacora
WHERE creado_en BETWEEN '2026-12-09 02:35:00' AND '2026-12-09 02:38:59'
GROUP BY accion, ip ORDER BY n DESC;
```

| accion | ip | n |
|---|---|---|
| `login` | `::1` | 6 |
| `login_fallido` | `::1` | 6 |
| `actualizar_perfil` | `::1` | 4 |

Resultado de la consulta ejecutada el 2026-12-10 contra `pei_db`. Las 6 `login_fallido` son las inyecciones SQL en el login, que no abrieron sesión. `::1` es `localhost` en IPv6: el ataque se lanzó desde el mismo equipo.

### 5. Impacto

| Dimensión | Impacto |
|---|---|
| Confidencialidad | Ninguno: ningún ataque obtuvo datos ni hashes |
| Integridad | Ninguno permanente: el nombre de `estudiante1@pei.demo` se modificó y se restauró (registrado en la bitácora) |
| Disponibilidad | Ninguno: la API respondió todo el tiempo; el reinicio duró menos de 1 minuto |
| Usuarios afectados | 0 reales (solo cuentas demo) |

### 6. Acciones correctivas

| # | Acción | Tipo | Responsable | Estado |
|---|---|---|---|---|
| 1 | CSP en todas las respuestas de la API y política propia para `/docs`, sin scripts en línea | Técnica | Luis F. Cázarez | ✅ `d2e5a94` |
| 2 | CSP en el frontend (`frontend/csp.js`) | Técnica | Luis F. Cázarez | ✅ `c5a7fdf` |
| 3 | Pruebas automáticas que fallan si falta la CSP (`TestContentSecurityPolicy`, `tests/csp.test.mjs`) | Prevención | Luis F. Cázarez | ✅ `aa386c8`, `92a9836` |
| 4 | Paso de despliegue: después de cambiar el backend, **reiniciar la API y comprobar las cabeceras** (`curl.exe -s -D - -o NUL http://localhost:8080/health`) antes de probar | Proceso | Equipo | ✅ Agregado en `MONITOREO.md` §3 y aquí |
| 5 | Correr `monitor.ps1` durante cada prueba de penetración, para comprobar que los ataques generan alertas | Detección | Equipo | ⏳ Próximo simulacro |

### 7. Lecciones aprendidas

- **Lo que salió bien:** la defensa en profundidad funcionó, porque los ataques de inyección y de sesión se bloquearon en varias capas. El script de pruebas dio un antes y un después objetivos en dos minutos.
- **Lo que hay que mejorar:** comprobar que el binario en ejecución corresponde al código revisado. Una prueba en verde en el repositorio no garantiza que el servidor esté protegido.
- **Cambio en los documentos:** `ANALISIS_RIESGOS.md` (R05 bajó de medio a bajo) y `BITACORA_PARCHES.md`.

| Elaboró | Revisó | Fecha |
|---|---|---|
| Luis Felipe Cázarez Márquez | Por definir | 2026-12-08 |

---

## B. Plantilla

```markdown
# Reporte post-incidente · INC-AAAA-NNN · <título breve>

## 1. Resumen ejecutivo
<3 a 5 líneas: qué pasó, cuándo, impacto y estado actual.>

## 2. Datos del incidente
| Campo | Valor |
|---|---|
| ID | INC-AAAA-NNN |
| Tipo | Fuerza bruta / Cuenta comprometida / Alteración de calificaciones / Secreto filtrado / Caída / Pérdida de datos / Vulnerabilidad / Otro |
| Severidad | S1 / S2 / S3 / S4 (ver RESPUESTA_INCIDENTES.md §3) |
| Estado | Abierto / Contenido / Cerrado |
| Detectado por | monitor.ps1 (alerta …) / usuario / revisión |
| Inicio, detección y cierre | AAAA-MM-DD HH:MM / … / … |
| Sistemas afectados | API · MySQL pei_db · MongoDB pei_docs · frontend · equipo servidor |
| Origen | IP(s), cuenta(s) |
| Coordinador / técnico | |

## 3. Línea de tiempo (hora de México)
| Hora | Evento | Fuente (alerta, bitácora id, request_id, log) |
|---|---|---|

## 4. Análisis técnico
- Vector de ataque:
- Controles que funcionaron (archivo):
- Controles que fallaron o faltaron:
- Causa raíz (técnica y de proceso):
- Consultas usadas (RESPUESTA_INCIDENTES.md §6) y resultados:
- Evidencia preservada (ruta y hashes):

## 5. Impacto
| Dimensión | Impacto |
|---|---|
| Confidencialidad (datos expuestos) | |
| Integridad (datos o calificaciones alterados) | |
| Disponibilidad (tiempo fuera de servicio) | |
| Usuarios afectados y notificados | |

## 6. Acciones (contención, erradicación, recuperación y prevención)
| # | Acción | Tipo | Responsable | Fecha | Estado / commit |
|---|---|---|---|---|---|

## 7. Lecciones aprendidas
- Qué salió bien:
- Qué mejorar:
- Cambios en ANALISIS_RIESGOS.md, MONITOREO.md (reglas nuevas) y pentest_owasp.ps1 (pruebas nuevas):

| Elaboró | Revisó | Fecha |
|---|---|---|
```

## Evidencias para la bitácora

> 📸 **Evidencia 1:** este reporte (sección A) exportado a PDF.
>
> 📸 **Evidencia 2:** el resultado de la consulta de la sección 4, pegado en la tabla.
>
> 🔗 **Enlace GitHub:** `docs/seguridad/REPORTE_POST_INCIDENTE.md` y `docs/seguridad/reportes/`.
