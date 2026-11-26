# PEI · Estado del proyecto y siguientes pasos

Resumen para continuar el desarrollo en un chat nuevo. Actualizado: 2026-11-23 (fase 3.7 probada en el equipo del usuario).

## 1. Qué es

**PEI (Plataforma de Evaluación de Integradoras)**, UTXJ, equipo TALTECH. Gestiona eventos, convocatorias, proyectos integradores, preselección, evaluación con rúbricas y resultados.

- **Backend:** Go, API REST `sei-api` en el puerto 8080. Es la prioridad.
- **Datos:** MySQL es la fuente de verdad. MongoDB se usa solo para la auditoría.
- **Frontend:** Vue 3. Todavía no se empieza.

## 2. Reglas que pidió el usuario (obligatorias)

- No poner credenciales reales en el código ni en el repositorio. No subir `.env`.
- No modificar el esquema de las bases ni hacer cambios destructivos en MySQL o MongoDB.
- No eliminar ni sobrescribir archivos existentes sin autorización.
- No inventar resultados de pruebas. No decir que algo está implementado si solo está propuesto.
- El frontend nunca se conecta directo a MySQL ni a MongoDB.
- No suponer transacciones ACID compartidas entre MySQL y MongoDB (por eso se usa el patrón *outbox*).
- Trabajar en fases, verificando con pruebas reales en el equipo del usuario.
- Responder en español.

## 3. Entorno del usuario

| Elemento | Valor |
| --- | --- |
| Sistema | Windows 11, PowerShell |
| Go | 1.27.4. `go.mod` usa `go 1.25.0`, `go-sql-driver/mysql v1.10.2`, `mongo-driver/v2 v2.10.1` y `golang.org/x/crypto v0.54.0` |
| MySQL | 9.5.0 en `127.0.0.1:40343`, base `pei_db`, esquema `0004_v4` (28 tablas, 19 triggers) |
| MongoDB | `mongodb://localhost:27017`, base `pei_docs`, colección `audit_events` (7 índices) |
| Código | `C:\Users\xidon\Documents\PEI\sei-api` |
| Repositorio git | `C:\Users\xidon\Documents\Taltech_PEI`, rama `Luis` (remoto `github.com/Angel-Saul/Taltech_PEI`) |
| Otro equipo (sesión del 2026-11-23) | Repositorio en `C:\Users\carlo\OneDrive\Desktop\Taltech_PEI` (incluye `sei-api/`), rama `Luis`. `main` ya tiene fusionada la rama `Luis` hasta `52b6f78` |

## 4. Arquitectura del backend

- **Capas:** handler → service → SQL, con `database/sql` y parámetros (sin ORM). Las rutas usan los patrones de `http.ServeMux` de Go 1.22.
- **Errores centralizados (`internal/apperr`).** Los errores de MySQL se traducen así:

  | Error de MySQL | HTTP | Código |
  | --- | --- | --- |
  | SIGNAL 45000 / 1644 (trigger) | 409 | `regla_de_negocio` |
  | 1062 (duplicado) | 409 | `conflicto`, con `detalles.restriccion` |
  | 1452 / 3819 (llave foránea / CHECK) | 422 | `validacion` |
  | 1451 (borrar algo en uso) | 409 | `conflicto` |
  | 1205 / 1213 (bloqueo / deadlock) | 503 | `servicio_no_disponible` |

- **Validación por campo:** `internal/validate` devuelve 422 con el detalle de cada campo. `validate.Conflict` traduce el nombre de una restricción a un campo.
- **Auditoría (outbox):**
  - Cada cambio escribe en la tabla `bitacora` dentro de la misma transacción.
  - Un publicador copia los eventos a Mongo `audit_events` con *upsert* por `event_id` y reintentos con espera creciente.
  - Si MongoDB falla, la consulta usa MySQL como respaldo.
  - El comando `sei-api audit replay` reconstruye la colección completa.
- **Autenticación:**
  - JWT HS256 hecho con la biblioteca estándar. Rechaza `alg:none` y otros algoritmos.
  - El access token dura 1 hora. El refresh token dura 7 días, se guarda como SHA-256 y rota en cada uso; si se reutiliza, se revocan todas las sesiones del usuario.
  - Contraseñas con bcrypt.
  - Bloqueo de la cuenta tras 5 intentos fallidos, por 15 minutos. Límite de 20 peticiones de login por minuto por IP.
- **Permisos (máscara de bits):**
  - Bits:

    | Bit | Permiso |
    | --- | --- |
    | 1 | `usuarios.gestionar` |
    | 2 | `catalogos.gestionar` |
    | 4 | `eventos.gestionar` |
    | 8 | `rubricas.gestionar` |
    | 16 | `evaluadores.asignar` |
    | 32 | `proyectos.registrar` |
    | 64 | `proyectos.ver_todos` |
    | 128 | `proyectos.cambiar_estatus` |
    | 256 | `evaluaciones.capturar` |
    | 512 | `resultados.publicar` |
    | 1024 | `reportes.ver` |

  - Roles:

    | Rol | Permisos |
    | --- | --- |
    | 1 administrador | todos |
    | 2 coordinador | 4, 8, 16, 32, 64, 128, 512, 1024 |
    | 3 docente | 256 |
    | 4 estudiante | ninguno |

  - Además hay permisos extra por usuario en la tabla `usuario_permisos`.
- **Regla de negocio que debe guardar efectos:** cuando un error de negocio necesita confirmar cambios (intentos fallidos, reutilización de refresh), se guarda en `outcome`, la transacción devuelve nil y el error se regresa después del commit.
- **"Hoy":** se calcula en `SEI_TIMEZONE` (America/Mexico_City). MySQL trabaja en UTC (`time_zone='+00:00'`, `loc=UTC`).

## 5. Lo que ya está hecho y probado en el equipo del usuario

Todas las pruebas unitarias pasan. Las 21 pruebas de integración pasan contra MySQL y MongoDB reales (2026-11-23, con la fase 3.7).

| Fase | Contenido |
| --- | --- |
| 3.1 | Base de datos restaurada (v3) y migrada a v4 |
| 3.2 | Estructura del backend, configuración por variables de entorno y `.env`, conexiones, `/health` y `/health/live`, apagado controlado |
| 3.3 | Autenticación, sesiones, roles y permisos |
| 3.4 | Auditoría con outbox, publicador, `audit replay`, `GET /api/v1/auditoria`, `GET /api/v1/proyectos/{id}/historial` |
| 3.5 | Catálogos (carreras, grupos, ODS público) y usuarios, roles, estudiantes y evaluadores, con contraseña temporal de un solo uso |
| 3.6 | Eventos (estado visible *proximo*, *activo* o *finalizado*), convocatorias, proyectos con integrantes y ODS, evidencias (subida y descarga) y preselección automática RN-02 |
| 3.7 | Rúbricas (borrador → publicada → bloqueada, suma 100), asignación de evaluadores, captura de evaluaciones y puntaje final por promedio (sin el acceso por enlace o QR) |

**Reglas de la fase 3.6:**
- Solo se registra o edita un proyecto con el evento `en_curso`, dentro del periodo de registro y con el proyecto en `registrado`.
- El equipo tiene de 1 a 10 integrantes, exactamente un líder, todos del mismo grupo; la carrera se toma del grupo.
- Un estudiante puede estar en un solo proyecto por evento.
- El borrado de proyectos es lógico. No se permite si el proyecto tiene evaluaciones.
- Visibilidad: sin `proyectos.ver_todos`, el usuario solo ve los proyectos donde es integrante o evaluador asignado; para los demás la API responde 404.
- RN-02 exige:
  - descripción de al menos 100 caracteres;
  - un líder;
  - al menos un ODS;
  - al menos una evidencia;
  - fecha de registro dentro del periodo.
- La preselección acepta `?simular=true`. Las transiciones manuales de estatus son: registrado→preseleccionado o descartado; preseleccionado→descartado o registrado; descartado→preseleccionado o registrado.
- *Evaluado* solo lo asigna el módulo de evaluaciones.
- Evidencias permitidas: PDF, PNG, JPG, WEBP, MP4, DOCX, PPTX y XLSX, detectadas por el contenido del archivo. Se calcula su SHA-256; un archivo repetido en el mismo proyecto da 409, y uno de más de `SEI_UPLOAD_MAX_MB` da 413.

### Fase 3.7 · probada en el equipo del usuario

Se entregó como parche `fase-3.7.patch` y se aplicó con `git am` en `C:\Users\xidon\Documents\Taltech_PEI`,
rama `Luis` (commits `19b20cd` a `4a35b0b`, sin publicar). En ese equipo pasan `go vet`, `go test ./...` y las
21 pruebas de integración, incluida `TestRubricasYEvaluacionesFlow` (puntaje final 80 = promedio de 90 y 70).

Ojo: los mismos 5 commits también se aplicaron en la copia `C:\Users\carlo\OneDrive\Desktop\Taltech_PEI`
(identificadores distintos, sin publicar). El `push` se hace solo desde la copia de `xidon`; después, la de
`carlo` se alinea con `git fetch` y `git reset --hard origin/Luis`.

Commits: `add: Se agregaron las rúbricas con criterios y niveles`, `add: Se agregaron las asignaciones y
las evaluaciones`, `update: Se conectaron rúbricas y evaluaciones al servidor`, `test: Se probaron rúbricas y
evaluaciones`, `docx: Se documentaron rúbricas y evaluaciones`. Versión `0.6.0-dev`; OpenAPI 0.6.0
(56 rutas, 79 operaciones).

Paquetes nuevos: `internal/rubricas` e `internal/evaluaciones`.

Rutas:
- Rúbricas: `GET/POST /eventos/{id}/rubricas`, `GET/PATCH/DELETE /rubricas/{id}`, `PUT /rubricas/{id}/criterios`,
  `POST /rubricas/{id}/publicar`, `POST /rubricas/{id}/despublicar`.
- Asignaciones: `GET/POST /eventos/{id}/asignaciones`, `DELETE /asignaciones/{id}`.
- Evaluaciones: `GET /mis-evaluaciones`, `GET/POST /proyectos/{id}/evaluaciones`, `GET /evaluaciones/{id}`,
  `PUT /evaluaciones/{id}/detalles`, `POST /evaluaciones/{id}/completar`.

Decisiones tomadas en la implementación (revisables):
- Estados reales de la rúbrica: `borrador → publicada → bloqueada`. Se puede regresar de publicada a borrador
  si no tiene evaluaciones. La bloquea el trigger `trg_evaluaciones_ai`.
- Cada criterio necesita de 2 a 10 niveles; ponderaciones y porcentajes con dos decimales; sumas en centésimas.
- Rúbricas editables con el evento en borrador o en curso; evaluaciones solo con el evento en curso (sin
  restringir por las fechas del evento).
- Evaluador asignable: usuario activo con `evaluaciones.capturar`. No se asigna a un proyecto a quien ya cubre
  todo el evento. No se quita una asignación con la que ya se evaluó.
- Fase final: proyectos `preseleccionado` o `evaluado`. Fase de preselección: `registrado` o `preseleccionado`,
  sin efecto en estatus ni puntaje.
- `POST /proyectos/{id}/evaluaciones` inicia (201) o retoma (200) la evaluación propia.
- Puntaje final = promedio de las evaluaciones **finales** completadas, redondeo a 2 decimales (mitad hacia
  arriba), calculado en centésimas con lectura `FOR SHARE`. Se audita como `calificar` del proyecto.
- Auditoría: categoría `rubrica` (crear, actualizar, cambiar_criterios, publicar, despublicar, eliminar) y
  `evaluacion` (asignar, quitar_asignacion, iniciar, capturar, completar).

Pendiente de la 3.7:
- **Acceso por enlace o QR (`sesiones_evaluador`)**: no se implementó. Requiere emitir sesiones desde el
  módulo `auth` (cambia su interfaz `TxStore` y su doble de pruebas); conviene hacerlo como 3.7b.
- Reabrir una evaluación completada (el trigger lo permite): no hay ruta todavía.

**Datos de demostración:**
- Usuarios, todos con contraseña `Demo2026!`:
  - `admin@pei.demo`
  - `organizador@pei.demo` (Laura Méndez, coordinador)
  - `evaluador1@pei.demo` (Roberto) y `evaluador2@pei.demo`
  - `estudiante1@pei.demo` a `estudiante3@pei.demo`
- Evento "Expo PEI 2026": del 2026-12-01 al 2026-12-05, con registro del 2026-11-10 al 2026-11-30.
- Proyectos: AguaViva (ODS 3 y 6) y EcoRuta.

## 6. Estructura de `sei-api`

```text
cmd/sei-api/main.go        arranque, subcomando "audit replay", conexión de los módulos (versión 0.6.0-dev con la 3.7)
api/                       openapi.yaml (v0.6.0, 56 rutas, 79 operaciones con la 3.7) + Swagger incrustado
db/mysql/                  0003_v3_base.sql, 0004_v4.sql, usuario_app_opcional.sql
db/mongo/init.js           colección audit_events
internal/
  apperr, validate, config, httpx (respond, middleware, params, ratelimit, meta)
  platform/mysqldb (+ mysqlerr), platform/mongodb
  audit, auditapi, auth, catalogos, usuarios, eventos, proyectos
  rubricas, evaluaciones   (fase 3.7)
  health, server (router, módulos con Register(*http.ServeMux), routes_test.go)
  integration/             pruebas con -tags=integration
```

- Un módulo nuevo se agrega en `main.go` y en `internal/server/routes_test.go` (esa prueba detecta rutas en conflicto).
- Variables nuevas de la fase 3.6:
  - `SEI_TIMEZONE`
  - `SEI_UPLOAD_DIR` (por defecto `uploads`) y `SEI_UPLOAD_MAX_MB` (10)
  - `SEI_PRESEL_MIN_DESCRIPCION` (100) y `SEI_PRESEL_REQUIERE_EVIDENCIA` (true)

## 7. Cómo prueba el usuario

```powershell
cd $HOME\Documents\PEI\sei-api
go vet ./...
go test ./...
go test -tags=integration -count=1 -v ./internal/integration/
go run ./cmd/sei-api          # servidor; Swagger en http://localhost:8080/docs
```

Las pruebas de integración crean datos con un sufijo aleatorio y los borran al terminar.

## 8. Git

- Hasta `52b6f78` los commits están en `origin/Luis` y fusionados en `main`. Los 5 commits de la 3.7 están en `Luis` en la copia de `xidon`, pendientes de `push` (lo hace el usuario).
- Formato obligatorio de dos líneas seguidas, sin línea en blanco: `PEI`, y debajo `prefijo: descripción`.
- Prefijos: `add:`, `db:`, `fix:`, `update:`, `config:`, `test:`, `refactor:`, `docx:`.
- Autor: Luis Felipe Cázarez Márquez <240343@utxicotepec.edu.mx>.
- Un commit por cambio lógico. No modificar otras ramas ni las fechas.
- Fuera del repositorio (y del `.gitignore`): `.env`, respaldos `.sql`, videos, audios, subtítulos y guiones. Solo se suben los logos SVG en `Recursos/logos/`.
- El `0004_v4.sql` del repositorio es idéntico al `0004_v4_corregida.sql` del usuario, que es el que se aplicó en MySQL.

## 9. Lo que falta

### Fase 3.7: rúbricas, asignaciones y evaluaciones (probada; falta la 3.7b de enlace/QR)

Plan original, para referencia:

Tablas: `rubricas`, `criterios_evaluacion`, `niveles_desempeno`, `evaluador_asignaciones`, `sesiones_evaluador`, `evaluaciones` y `evaluacion_detalles`.

- **Rúbricas** (`rubricas.gestionar`):
  - Una rúbrica por evento y fase (`preseleccion` o `final`).
  - Ciclo borrador → bloqueada. Los triggers impiden modificar criterios y niveles fuera de borrador.
  - La ponderación total debe ser exactamente 100 (RN-06, decisión D4).
- **Asignación de evaluadores** (`evaluadores.asignar`):
  - Una asignación con `proyecto_id` NULL cubre todo el evento.
  - El acceso por enlace o QR usa `sesiones_evaluador`.
- **Captura** (`evaluaciones.capturar`):
  - Solo el evaluador asignado puede evaluar.
  - La fase final solo admite proyectos preseleccionados (D3; el trigger `trg_evaluaciones_bi` fue redefinido en v4).
  - Estados `en_proceso` → `completada`.
  - Los triggers calculan `puntaje_obtenido` a partir de `evaluacion_detalles`.
- **Puntaje final:** promedio de las evaluaciones completadas (decisión del usuario: "Promedio"). Se guarda en `proyectos.puntaje_final` y el proyecto pasa a `evaluado`.
- Antes de escribir la lógica, revisar los triggers reales de v4 (`0003_v3_base.sql` y `0004_v4.sql`) para no duplicarlos ni contradecirlos.

### Fase 3.8: resultados y reportes

Tabla `resultados`; permisos `resultados.publicar` y `reportes.ver`.
- Ranking por evento.
- Publicación de resultados.
- Estadísticas por carrera y por ODS.

### Fase 4: pruebas finales del backend completo

### Fase 5: frontend en Vue 3 (`VITE_API_URL=http://localhost:8080`, CORS `http://localhost:5173`)

- Inicio de sesión y panel por rol.
- Pantallas de eventos, proyectos, evaluación y resultados.
- Se necesita acceso al repositorio o a la carpeta del frontend.

### Fase 6: validación final del prototipo

Avance estimado: el backend va en unos dos tercios; el proyecto completo, en un 40 %.

## 10. Notas

- El coordinador no puede crear estudiantes; solo el administrador (decisión 5).
- El documento de arquitectura en Claude Docs tiene notas de avance hasta la fase 3.5; falta agregar la 3.6.
- Si la base `pei_db` ya existe, no se vuelven a ejecutar las migraciones.
