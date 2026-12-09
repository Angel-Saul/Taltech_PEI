# Backend y API sei-api

API REST de PEI (Plataforma de Evaluación de Proyectos Integradores), UTXJ. Servicio Go que integra MySQL como fuente de verdad y MongoDB como destino de auditoría.

El backend implementa infraestructura/health, JWT y RBAC, recuperación de contraseña, auditoría Outbox, usuarios/catálogos, eventos, proyectos/evidencias/preselección, rúbricas/evaluaciones/reapertura, acceso evaluador por enlace, ranking/estadísticas/resultados. La interfaz Vue está separada en ../frontend/.

Contrato REST y operaciones por módulo: [api/README.md](api/README.md). Contrato normativo: [api/openapi.yaml](api/openapi.yaml). Hay suites unitarias, de integración y matriz RBAC en el repositorio; su mera presencia no indica que se hayan ejecutado en esta sesión.

---

## Requisitos

| Herramienta | Versión | Comprobar |
| --- | --- | --- |
| Go | 1.26 o superior (lo exige `go.mod`) | `go version` |
| MySQL | 8.0.19 o superior, con `pei_db` migrada a **0004_v4** | `SELECT version FROM schema_migraciones;` |
| MongoDB | 7 o superior, con `pei_docs` inicializada (`db/mongo/init.js`) | `mongosh --eval "db.runCommand({ping:1})"` |

## Crear las bases de datos desde cero

Solo para un servidor **sin** la base `pei_db` (por ejemplo, otro equipo del proyecto).
Si ya tienes `pei_db` en la versión 0004_v4, **no ejecutes estos scripts**.

Ejecuta en este orden, desde `backend/` (usa el puerto de tu MySQL; aquí, 40343):

| Paso | Script | Qué hace |
| --- | --- | --- |
| 1 | `db/mysql/0003_v3_base.sql` | Crea `pei_db` con el esquema base v3 (26 tablas, 19 triggers, evento de limpieza) y los datos de demostración |
| 2 | `db/mysql/0004_v4.sql` | Migra a v4: roles, permisos por usuario, auditoría *outbox*; registra `0003_v3` y `0004_v4` en `schema_migraciones` |
| 3 | `db/mongo/init.js` | Crea la colección `audit_events` de `pei_docs` con su validación e índices |
| 4 | `db/mysql/usuario_app_opcional.sql` | (Opcional) Usuario `sei_app` sin permisos sobre el esquema; antes cambia su contraseña |

```powershell
Get-Content db\mysql\0003_v3_base.sql -Raw -Encoding UTF8 | mysql -u root -p -P 40343 --default-character-set=utf8mb4
Get-Content db\mysql\0004_v4.sql      -Raw -Encoding UTF8 | mysql -u root -p -P 40343 --default-character-set=utf8mb4
mongosh "mongodb://localhost:27017" db/mongo/init.js
```

También puedes abrir cada `.sql` en Workbench (*File → Open SQL Script*) y ejecutarlo completo.

- `0003_v3_base.sql` no borra nada: si `pei_db` ya tiene tablas, se detiene en el primer `CREATE TABLE`.
- `0004_v4.sql` se detiene al inicio si la migración ya estaba aplicada.
- Comprobación: `SELECT version FROM pei_db.schema_migraciones;` debe mostrar `0003_v3` y `0004_v4`.
- Las cuentas de demostración (`admin@pei.demo`, `organizador@pei.demo`, …) usan la contraseña `Demo2026!`.
  Son solo para desarrollo.

## Primera vez

En PowerShell, desde la carpeta del proyecto:

```powershell
cd $HOME\Documents\Taltech_PEI\backend

# 1. Descargar las dependencias (crea go.sum)
go mod tidy

# 2. Crear tu archivo de configuración
Copy-Item .env.example .env
notepad .env        # completa MYSQL_USER, MYSQL_PASSWORD y SEI_JWT_SECRET
```

`SEI_JWT_SECRET` firma las sesiones. Genera uno aleatorio y pégalo en `.env`:

```powershell
$b = New-Object byte[] 48; [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($b); [Convert]::ToBase64String($b)
```

`.env` contiene tus credenciales y **está en `.gitignore`**: nunca lo subas al repositorio.
Si la contraseña contiene `#` o espacios, escríbela entre comillas: `MYSQL_PASSWORD="ab#c d"`.

**Recomendado:** no uses `root` desde la aplicación. `db/mysql/usuario_app_opcional.sql`
crea un usuario `sei_app` que solo puede leer y escribir datos en `pei_db`, sin
modificar el esquema.

## Ejecutar el servidor

```powershell
go run ./cmd/sei-api
```

Salida esperada (resumida):

```text
level=INFO msg="variables cargadas desde archivo" archivo=.env
level=INFO msg="iniciando sei-api" version=0.1.0-dev config.entorno=development ...
level=INFO msg="MySQL conectado" direccion=127.0.0.1:40343 base=pei_db esquema=0004_v4
level=INFO msg="servidor escuchando" direccion=[::]:8080
```

Para detenerlo presiona **Ctrl+C**. El servidor deja de aceptar conexiones, espera a que
terminen las peticiones en curso (hasta `SEI_SHUTDOWN_TIMEOUT`) y cierra MongoDB y MySQL:

```text
level=INFO msg="apagando servidor: se esperan las peticiones en curso" limite=15s
level=INFO msg="servidor HTTP detenido"
level=INFO msg="conexiones de MongoDB cerradas"
level=INFO msg="conexiones de MySQL cerradas"
level=INFO msg="sei-api detenido correctamente"
```

Otras opciones:

```powershell
go run ./cmd/sei-api -version          # muestra la versión
go run ./cmd/sei-api audit replay      # reconstruye audit_events desde bitacora
go run ./cmd/sei-api -env otro.env     # usa otro archivo de variables
go build -o bin/sei-api.exe ./cmd/sei-api; .\bin\sei-api.exe   # compilar y ejecutar
```

## Comprobar `/health`

Con el servidor corriendo, en otra terminal:

```powershell
Invoke-RestMethod http://localhost:8080/health | ConvertTo-Json -Depth 5
# o
curl.exe -s http://localhost:8080/health
```

Respuesta esperada con todo funcionando (HTTP 200):

```json
{
  "estado": "ok",
  "servicio": "sei-api",
  "version": "0.1.0-dev",
  "entorno": "development",
  "dependencias": {
    "mysql":            { "estado": "ok", "critica": true,  "detalles": { "esquema": "0004_v4", "esquema_esperado": "0004_v4" } },
    "mongodb":          { "estado": "ok", "critica": false, "detalles": { "base": "pei_docs", "coleccion_auditoria": true } },
    "outbox_auditoria": { "estado": "ok", "critica": false, "detalles": { "pendientes": 1, "umbral": 1000 } }
  }
}
```

| `estado` | HTTP | Significado |
| --- | --- | --- |
| `ok` | 200 | Todo funciona |
| `degradado` | 200 | Falla MongoDB (o la cola de auditoría supera el umbral). La API sigue operando; la auditoría se acumula en MySQL |
| `error` | 503 | Falla MySQL o el esquema está desactualizado. La API no puede operar |

Otras rutas disponibles:

| Ruta | Para qué |
| --- | --- |
| `GET /health/live` | Indica solo que el proceso está vivo (no consulta las bases) |
| `GET /docs` | Documentación interactiva (Swagger UI; requiere internet en el navegador) |
| `GET /openapi.yaml` | Contrato OpenAPI |
| `GET /` | Nombre y versión del servicio |

**Prueba rápida del modo degradado:** detén el servicio de MongoDB
(`net stop MongoDB` en PowerShell como administrador) y vuelve a llamar a `/health`:
debe responder 200 con `"estado": "degradado"`. Al iniciarlo de nuevo (`net start MongoDB`)
vuelve a `ok` sin reiniciar la API.

## Autenticación y permisos

| Ruta | Sesión | Qué hace |
| --- | --- | --- |
| `POST /api/v1/auth/login` | No | Correo y contraseña → `access_token` (1 h) + `refresh_token` (7 días) |
| `POST /api/v1/auth/refresh` | No | Cambia el refresh token por uno nuevo (el anterior deja de servir) |
| `POST /api/v1/auth/logout` | No | Cierra la sesión de ese refresh token |
| `POST /api/v1/auth/logout-all` | Sí | Cierra todas las sesiones del usuario |
| `GET /api/v1/auth/me` | Sí | Perfil, rol y permisos vigentes |
| `PATCH /api/v1/auth/me` | Sí | Edita nombre, apellido o foto |
| `PUT /api/v1/auth/password` | Sí | Cambia la contraseña y cierra las demás sesiones |
| `GET /api/v1/auth/permisos` | Sí | Catálogo nombre ↔ bit de los 11 permisos |

**Reglas de seguridad aplicadas:**

- Contraseñas con bcrypt; los refresh tokens se guardan solo como hash SHA-256.
- JWT HS256: rechaza `alg: none`, otros algoritmos, firmas alteradas y tokens vencidos.
- Correo inexistente y contraseña incorrecta responden igual (no revela qué correos existen).
- 5 intentos fallidos bloquean la cuenta 15 minutos; además, 20 peticiones por minuto por IP en login y refresh.
- Rotación de refresh tokens: si alguien reutiliza uno ya usado (posible robo), se cierran todas las sesiones del usuario.
- Si `debe_cambiar_password = 1`, el usuario solo puede ver su perfil, cambiar la contraseña y cerrar sesión.
- Los permisos se comprueban en el backend con la máscara de bits del JWT, sin depender del frontend (RN-10).
- Cada inicio de sesión, intento fallido, bloqueo, cierre de sesión y cambio de contraseña queda en la auditoría (`bitacora`), sin tokens ni contraseñas.

**Permisos por rol** (tras la migración 0004):

| Rol | Permisos |
| --- | --- |
| administrador | Los 11 |
| coordinador | eventos, rúbricas, asignar evaluadores, registrar proyectos, ver todos los proyectos, cambiar estatus, publicar resultados, reportes |
| docente | capturar evaluaciones |
| estudiante | ninguno de gestión (solo consulta) |

### Probar la autenticación (PowerShell)

Con el servidor corriendo y los datos de demostración cargados (contraseña `Demo2026!`):

```powershell
$api = "http://localhost:8080/api/v1"

# Iniciar sesión
$s = Invoke-RestMethod -Method Post "$api/auth/login" -ContentType "application/json" `
     -Body '{"email":"organizador@pei.demo","password":"Demo2026!"}'
$s.usuario | Format-List nombre, rol, permisos

# Usar el access token
$h = @{ Authorization = "Bearer $($s.access_token)" }
Invoke-RestMethod "$api/auth/me" -Headers $h

# Renovar la sesión
$s2 = Invoke-RestMethod -Method Post "$api/auth/refresh" -ContentType "application/json" `
      -Body (@{ refresh_token = $s.refresh_token } | ConvertTo-Json)

# Cerrar sesión
Invoke-RestMethod -Method Post "$api/auth/logout" -ContentType "application/json" `
  -Body (@{ refresh_token = $s2.refresh_token } | ConvertTo-Json)
```

También puedes probar todo desde `http://localhost:8080/docs` con el botón **Authorize**.

## Usuarios y catálogos

| Rutas | Quién | Notas |
| --- | --- | --- |
| `/api/v1/usuarios`, `/usuarios/{id}` | Administrador | Crear (admin, coordinador o docente), editar, `PATCH /estado`, `POST /password-temporal`, `PUT /permisos` |
| `/api/v1/estudiantes`, `/estudiantes/{id}` | Administrador (alta y edición); consulta también con `proyectos.registrar` | Usuario + matrícula + grupo en una sola operación |
| `/api/v1/evaluadores`, `/evaluadores/{id}` | Administrador (ver: también coordinador) | Docentes y evaluadores externos (RN-16) |
| `GET /api/v1/roles`, `PUT /roles/{id}/permisos` | Ver: cualquiera; cambiar: administrador | El administrador no puede perder `usuarios.gestionar` |
| `/api/v1/carreras`, `/grupos` | Ver: cualquiera con sesión; cambiar: `catalogos.gestionar` | Sin borrado: se desactivan (`activa` / `activo`) |
| `GET /api/v1/ods`, `/ods/{numero}/proyectos` | Público | Los 17 ODS y los proyectos alineados (Manual 10) |

**Reglas aplicadas:**

- Al crear un usuario se genera una **contraseña temporal** (o se usa la que mandes). Se devuelve **una sola vez**
  y el usuario debe cambiarla en su primer acceso; mientras tanto la API solo le permite ver su perfil y cambiarla.
- Nadie puede desactivarse ni quitarse a sí mismo el rol de administrador, y siempre queda al menos un administrador activo.
- Desactivar a un usuario, cambiarle el rol o reiniciar su contraseña **cierra sus sesiones**. Activarlo también lo desbloquea.
- No se puede pasar a un usuario hacia o desde el rol estudiante (su perfil académico depende del rol).
- Un estudiante que participa en un proyecto no puede cambiar de grupo (los integrantes deben ser del grupo del proyecto).
- Un grupo con estudiantes no puede cambiar de carrera.
- Correo, matrícula, siglas y nombre de grupo duplicados responden **409** indicando el campo.
- Cada alta, cambio, activación o cambio de permisos queda en la auditoría con el **antes y el después**, sin contraseñas ni hashes.

```powershell
# Sesión de administrador
$s = Invoke-RestMethod -Method Post "$api/auth/login" -ContentType "application/json" `
     -Body '{"email":"admin@pei.demo","password":"Demo2026!"}'
$h = @{ Authorization = "Bearer $($s.access_token)" }

# Registrar un estudiante (se genera su contraseña temporal)
$grupo = (Invoke-RestMethod "$api/grupos?limit=1" -Headers $h).items[0].id
$nuevo = Invoke-RestMethod -Method Post "$api/estudiantes" -Headers $h -ContentType "application/json" `
  -Body (@{ nombre="Luis"; apellido="Ramírez"; email="luis.ramirez@utxj.edu.mx"; matricula="ITI2026010"; grupo_id=$grupo } | ConvertTo-Json)
$nuevo.password_temporal     # entrégasela al estudiante: no se vuelve a mostrar
```

## Eventos, proyectos y evidencias

| Rutas | Quién | Notas |
| --- | --- | --- |
| `GET /api/v1/eventos`, `/eventos/{id}` | Público (con `eventos.gestionar` también se ven borradores) | Filtros `q`, `estado` (`activo`, `proximo`, `finalizado`, `cancelado`), `carrera_id`, `orden` |
| `POST /eventos`, `PATCH /eventos/{id}`, `PATCH /eventos/{id}/estado`, `DELETE /eventos/{id}` | `eventos.gestionar` | Nace en borrador; `borrador → en_curso / cancelado`, `en_curso → concluido / cancelado` |
| `GET/PUT /eventos/{id}/convocatoria`, `POST …/publicar`, `POST …/despublicar` | Ver publicada: público; cambiar: `eventos.gestionar` | Solo se publica la convocatoria de un evento en curso |
| `GET /api/v1/proyectos`, `/proyectos/{id}` | Cualquier sesión | Con `proyectos.ver_todos`, todos; sin él, solo aquellos donde el usuario es integrante o evaluador asignado. Filtros `q` (nombre, integrante o matrícula), `evento_id`, `carrera_id`, `estatus`, `orden` (`puntaje`, `fecha_registro`, `nombre`) |
| `POST /eventos/{id}/proyectos`, `PATCH /proyectos/{id}`, `PUT /proyectos/{id}/integrantes`, `PUT /proyectos/{id}/ods`, `DELETE /proyectos/{id}` | `proyectos.registrar` | Ver reglas abajo |
| `GET /proyectos/{id}/evidencias`, `GET /evidencias/{id}/archivo` | Cualquier sesión que vea el proyecto | Descarga con `nosniff`; PDF, imágenes y MP4 se muestran en el navegador |
| `POST /proyectos/{id}/evidencias` (multipart, campo `archivo`), `DELETE /evidencias/{id}` | `proyectos.registrar` | PDF, PNG, JPG, WEBP, MP4, DOCX, PPTX o XLSX; máximo `SEI_UPLOAD_MAX_MB` |
| `PATCH /proyectos/{id}/estatus` | `proyectos.cambiar_estatus` | `motivo` obligatorio para descartar |
| `POST /eventos/{id}/preseleccion[?simular=true]` | `proyectos.cambiar_estatus` | Filtro automático RN-02 |

**Reglas aplicadas:**

- El estado que ve el usuario (*Próximo*, *Activo*, *Finalizado*) se calcula con la fecha de **hoy en
  `SEI_TIMEZONE`**, no en UTC: a las 9 de la noche en México ya es "mañana" en UTC.
- Solo se registran o modifican proyectos con el evento **en curso** y **dentro del periodo de registro**,
  y solo mientras el proyecto sigue *registrado*. Tras la preselección su contenido queda congelado.
- El equipo tiene de 1 a 10 integrantes y **exactamente un líder**; todos deben ser estudiantes activos
  del grupo del proyecto. La carrera del proyecto se toma del grupo.
- Un estudiante participa en **un solo proyecto por evento** (409 indicando el campo `integrantes`).
- Eliminar un proyecto es un **borrado lógico**: deja de verse, sus integrantes quedan libres y quiénes eran
  queda en la auditoría. No se puede si ya tiene evaluaciones.
- Las evidencias se guardan en `SEI_UPLOAD_DIR/proyectos/{id}/` con un nombre aleatorio. El tipo se detecta
  por el **contenido**, no por la extensión; se calcula su SHA-256 y un archivo repetido en el mismo proyecto
  responde 409. Si el registro en la base falla, el archivo se borra.
- **Preselección automática (RN-02):** revisa los proyectos *registrados* del evento. Pasan a *preseleccionado*
  los que tienen descripción de al menos `SEI_PRESEL_MIN_DESCRIPCION` caracteres, un líder, al menos un ODS,
  al menos una evidencia (`SEI_PRESEL_REQUIERE_EVIDENCIA`) y fecha de registro dentro del periodo; los demás
  pasan a *descartado* con la lista de motivos. Con `?simular=true` solo informa. Si el registro sigue
  abierto, la respuesta lo advierte.
- El coordinador puede corregir el estatus a mano; para preseleccionar se exigen los mismos requisitos.
  *Evaluado* solo lo asigna el módulo de evaluaciones.

```powershell
# Subir una evidencia (PowerShell 7+)
Invoke-RestMethod -Method Post "$api/proyectos/1/evidencias" -Headers $h -Form @{ archivo = Get-Item .\informe.pdf }

# Simular la preselección del evento 1
Invoke-RestMethod -Method Post "$api/eventos/1/preseleccion?simular=true" -Headers $h
```

## Rúbricas y evaluaciones

| Rutas | Quién | Notas |
| --- | --- | --- |
| `GET /api/v1/eventos/{id}/rubricas`, `GET /rubricas/{id}` | `rubricas.gestionar` o `evaluaciones.capturar` | Sin `rubricas.gestionar` no se ven los borradores |
| `POST /eventos/{id}/rubricas`, `PATCH /rubricas/{id}`, `PUT /rubricas/{id}/criterios`, `DELETE /rubricas/{id}` | `rubricas.gestionar` | Criterios y niveles se envían completos; el orden es el de la lista |
| `POST /rubricas/{id}/publicar`, `POST /rubricas/{id}/despublicar` | `rubricas.gestionar` | Publicar exige que las ponderaciones sumen 100 |
| `GET/POST /eventos/{id}/asignaciones`, `DELETE /asignaciones/{id}` | `evaluadores.asignar` | Sin `proyecto_id` la asignación cubre todo el evento |
| `GET /mis-evaluaciones` | `evaluaciones.capturar` | Proyectos asignados al evaluador con el estado de sus evaluaciones. Filtros `evento_id`, `estatus` |
| `POST /proyectos/{id}/evaluaciones` | `evaluaciones.capturar` | Inicia (201) o retoma (200) la evaluación propia; `fase` por defecto `final` |
| `PUT /evaluaciones/{id}/detalles`, `POST /evaluaciones/{id}/completar` | `evaluaciones.capturar` | Solo el evaluador de esa evaluación |
| `GET /proyectos/{id}/evaluaciones`, `GET /evaluaciones/{id}` | `proyectos.ver_todos` (todas) o `evaluaciones.capturar` (las propias) | |
| `POST /evaluaciones/{id}/reabrir` | Su evaluador o el coordinador (`evaluadores.asignar`) | Con `motivo`; evento en curso y resultados sin publicar |

**Reglas aplicadas:**

- Una rúbrica por evento y fase (`preseleccion` o `final`). Ciclo **borrador → publicada → bloqueada**:
  en borrador se editan criterios y niveles; publicada ya no (lo impiden también los triggers) y puede
  regresar a borrador mientras no tenga evaluaciones; la primera evaluación la **bloquea** para siempre
  (trigger `trg_evaluaciones_ai`).
- Cada criterio tiene ponderación mayor que 0 y hasta 100, con dos decimales, y de 2 a 10 niveles con su
  porcentaje (0 a 100). Para publicar, las ponderaciones deben sumar **exactamente 100** (RN-06); si no, la
  respuesta da 409 con `detalles.pendientes`. La vista de un borrador incluye `lista_para_publicar` y
  `pendientes`. Las sumas se hacen en centésimas enteras para evitar errores de redondeo.
- Las rúbricas se crean y modifican con el evento en borrador o en curso; las evaluaciones se capturan solo
  con el evento **en curso**.
- El evaluador asignado debe ser un usuario activo con `evaluaciones.capturar`. No se repite una
  asignación, ni se asigna a un proyecto a quien ya cubre todo el evento. No se quita una asignación con la
  que el evaluador ya evaluó.
- **Solo el evaluador asignado evalúa**, y solo él modifica su evaluación. Un evaluador sin asignación
  recibe 404 (no se revela el proyecto).
- La **fase final solo admite proyectos preseleccionados** (RN-02, decisión D3; también *evaluado*, para
  que los demás evaluadores puedan terminar). La fase de preselección admite proyectos *registrados* o
  *preseleccionados* y no cambia su estatus ni su puntaje.
- La captura se puede hacer por partes. Los triggers calculan `puntaje_criterio`
  (ponderación × porcentaje / 100) y `puntaje_obtenido`. Para completar se deben calificar todos los
  criterios (409 con `detalles.faltan`). Completada, la evaluación ya no cambia.
- **Puntaje final:** al completar una evaluación final, el proyecto pasa a *evaluado* y su `puntaje_final`
  es el **promedio** de sus evaluaciones finales completadas (dos decimales, redondeo hacia arriba en la
  mitad). Queda en la auditoría como acción `calificar` del proyecto.
- **Reabrir:** una evaluación completada vuelve a *en proceso* para corregirla (con `motivo`, que queda en la
  auditoría). Si es de la fase final, el puntaje del proyecto se recalcula sin ella; si era la única, el proyecto
  vuelve a *preseleccionado* sin puntaje (`descalificar` en la auditoría). No se reabre con los resultados del
  evento publicados, y no se publican resultados con proyectos que dejaron de estar evaluados.

```powershell
# Evaluador: proyectos asignados, iniciar, calificar y completar
$e = Invoke-RestMethod "$api/mis-evaluaciones?evento_id=1" -Headers $h
$ev = Invoke-RestMethod -Method Post "$api/proyectos/1/evaluaciones" -Headers $h -ContentType "application/json" -Body '{"fase":"final"}'
$body = @{ detalles = @(@{ criterio_id = 1; nivel_id = 4 }) } | ConvertTo-Json -Depth 4
Invoke-RestMethod -Method Put "$api/evaluaciones/$($ev.id)/detalles" -Headers $h -ContentType "application/json" -Body $body
Invoke-RestMethod -Method Post "$api/evaluaciones/$($ev.id)/completar" -Headers $h
```

## Recuperación de contraseña

| Rutas | Quién | Notas |
| --- | --- | --- |
| `POST /api/v1/auth/recuperar` | Público (límite por IP) | `{"email": "..."}`. Siempre 202 con el mismo mensaje |
| `POST /api/v1/auth/restablecer` | Público (límite por IP) | `{"token": "...", "password": "..."}`. 204 si se cambió |

- Si la cuenta existe y está activa, se envía un correo con el enlace `SEI_FRONTEND_URL/restablecer#token=...`.
  El token (256 bits) solo se guarda como SHA-256 en `tokens_recuperacion`, sirve **una vez** y vence en
  `SEI_RESET_TTL` (1 hora). Pedir otro invalida el anterior; dentro del mismo minuto no se manda otro correo.
- La respuesta es idéntica exista o no el correo, para no revelar qué cuentas hay. La causa queda en la auditoría.
- Al restablecer: contraseña nueva (misma política que el cambio normal), sin contraseña temporal pendiente, sin
  bloqueo, correo marcado como verificado (`email_verificado_en`) y **todas las sesiones cerradas**.
- Correo: SMTP con `SEI_SMTP_*` (587 con STARTTLS o 465 con TLS; no envía credenciales sin cifrar). Sin
  `SEI_SMTP_HOST`, en desarrollo el correo se **escribe en el log** del servidor (copia de ahí el enlace); en
  producción la recuperación responde 503 y se usa la contraseña temporal que asigna el administrador.

## Acceso del evaluador por enlace o QR

| Rutas | Quién | Notas |
| --- | --- | --- |
| `GET/POST /api/v1/eventos/{id}/enlaces`, `DELETE /enlaces/{id}` | `evaluadores.asignar` | El token solo se entrega al generar el enlace |
| `POST /api/v1/auth/enlace` | Público (límite por IP, como el login) | Canjea `{"token": "..."}` por una sesión de evaluador |

- El coordinador genera un enlace para un evaluador **asignado** al evento (evento en curso). La respuesta trae
  `token` y `ruta` (`/evaluar#token=...`), que el frontend convierte en URL o código QR. El token va en el
  fragmento `#` para que el navegador no lo envíe a ningún servidor ni lo deje en registros.
- Vale hasta el final del último día del evento (en `SEI_TIMEZONE`) o las `horas` que se indiquen (1 a 720),
  lo que ocurra antes. Generar uno nuevo **revoca el anterior** del mismo evaluador en el evento.
- En la base solo se guarda el SHA-256 del token (`sesiones_evaluador.token_hash`).
- El canje entrega un **access token restringido**: solo `evaluaciones.capturar` (aunque la cuenta tenga más
  permisos), **sin refresh token** y sin exigir el cambio de contraseña temporal. Cuando expira
  (`SEI_ACCESS_TOKEN_TTL`), se vuelve a abrir el enlace.
- Se rechaza (401, siempre con el mismo mensaje) si el enlace no existe, está revocado o vencido, la cuenta
  está desactivada, el evento ya no está en curso o el evaluador perdió su asignación o su permiso. La causa
  queda en la auditoría (`login_enlace_rechazado`).

## Resultados y reportes

| Rutas | Quién | Notas |
| --- | --- | --- |
| `GET /api/v1/eventos/{id}/ranking` | `reportes.ver` o `resultados.publicar` | Proyectos evaluados por puntaje final; empates comparten lugar (1, 2, 2, 4) |
| `GET /eventos/{id}/resultados` | Público si están publicados; el borrador, `resultados.publicar` | |
| `PUT /eventos/{id}/resultados`, `POST …/resultados/desde-ranking` | `resultados.publicar` | Guardar el borrador a mano o con los primeros `lugares` del ranking (3 por defecto) |
| `POST …/resultados/publicar`, `POST …/resultados/despublicar` | `resultados.publicar` | |
| `GET /eventos/{id}/estadisticas` | `reportes.ver` | Totales, puntajes y desglose por carrera y por ODS |

**Reglas aplicadas:**

- Solo los proyectos **evaluados** del evento reciben lugar o mención. Cada renglón lleva lugar, mención o ambos;
  no se repiten proyectos ni lugares (la tabla no admite dos proyectos en el mismo lugar).
- Si los lugares no siguen el orden del puntaje, la respuesta trae `advertencias`, pero se guardan: el comité
  puede desempatar o decidir a mano.
- Generar desde el ranking no decide empates: si dos proyectos empatan dentro de los lugares pedidos, responde
  409 y hay que asignarlos a mano.
- Se publica con el evento en curso o concluido, y **no mientras haya evaluaciones finales en proceso**, porque el
  puntaje todavía puede cambiar. Publicados, ya no se modifican: hay que despublicarlos antes.
- Las estadísticas cuentan los proyectos no eliminados. Un proyecto cuenta en **cada uno de sus ODS**. Los
  promedios usan solo proyectos evaluados y se redondean en MySQL a dos decimales.

## Auditoría (RN-05)

Cada acción importante se guarda primero en la tabla `bitacora` de MySQL, **en la misma
transacción** que el cambio. Un proceso del servidor la copia cada 2 segundos a la colección
`audit_events` de MongoDB (patrón *outbox*). Así:

- nunca queda un cambio sin su registro, ni un registro sin su cambio;
- si MongoDB se cae, la API sigue funcionando y los eventos esperan en MySQL;
- reenviar un evento no lo duplica (índice único por `event_id`).

Si MongoDB falla, el publicador espera cada vez más entre reintentos (2 s, 4 s, 8 s... hasta
5 min) y retoma solo cuando vuelve. `/health` muestra el estado en `outbox_auditoria`:

```json
"outbox_auditoria": { "estado": "ok", "detalles": { "pendientes": 0, "umbral": 1000,
  "publicador": { "publicados_desde_arranque": 9, "fallos_seguidos": 0, "ultima_publicacion": "..." } } }
```

**Consultar** (requiere el permiso `reportes.ver`: administrador o coordinador):

| Ruta | Filtros |
| --- | --- |
| `GET /api/v1/auditoria` | `usuario_id`, `entidad`, `entidad_id`, `evento_id`, `proyecto_id`, `categoria`, `accion`, `desde`, `hasta`, `page`, `limit` |
| `GET /api/v1/proyectos/{id}/historial` | Línea de tiempo de un proyecto; acepta `desde`, `hasta`, `page`, `limit` |

La respuesta indica la `fuente`: `mongodb` normalmente, o `mysql` si MongoDB no responde.

```powershell
$h = @{ Authorization = "Bearer $($s.access_token)" }   # sesión de admin o coordinador
Invoke-RestMethod "$api/auditoria?categoria=autenticacion&limit=5" -Headers $h |
  Select-Object -ExpandProperty items | Format-Table ocurrido_en, accion, @{n='usuario';e={$_.actor.email}}
```

**Reconstruir MongoDB** si se borró la colección (no crea duplicados):

```powershell
go run ./cmd/sei-api audit replay
```

**Probar la caída de MongoDB** (PowerShell como administrador):

1. Con el servidor corriendo: `net stop MongoDB`.
2. Inicia sesión un par de veces. El login funciona igual; en el log aparece una sola
   advertencia de que la auditoría sigue segura en MySQL.
3. `/health` responde `degradado` y `pendientes` crece. `GET /auditoria` responde con `fuente: mysql`.
4. `net start MongoDB`. En segundos el log dice que se reanudó la publicación, `pendientes`
   vuelve a 0 y `/health` a `ok`.

## Pruebas

```powershell
# Unitarias: no necesitan bases de datos
go test ./...

# Integración: usan tu MySQL y tu MongoDB reales (leen .env).
go test -tags=integration -count=1 -v ./internal/integration/
```

Las pruebas de infraestructura no modifican datos: lo que escriben ocurre en transacciones
que se revierten. Las de autenticación usan los usuarios de demostración y dejan el rastro
normal de uso: sesiones en `tokens_refresh` (revocadas al terminar) y eventos en `bitacora`.
Las de auditoría publican en MongoDB los eventos pendientes, igual que lo haría el servidor.
Las de catálogos, eventos, proyectos, evaluaciones y resultados crean registros de prueba con un sufijo aleatorio y **los borran al terminar**
(aunque fallen); solo quedan sus eventos de auditoría.

La prueba unitaria `TestRBACMatrix` (en `internal/server`) recorre **las 93 operaciones** de la API sin sesión,
con cada rol (administrador, coordinador, docente, estudiante) y con una contraseña temporal pendiente, y comprueba
que solo se rechace a quien le falta el permiso. `TestRBACMatrixCoversOpenAPI` exige que cada operación de
`openapi.yaml` tenga su regla en esa matriz: una ruta nueva sin regla hace fallar las pruebas.

Las pruebas de integración comprueban:

- La versión del esquema, y que haya 28 tablas y 19 triggers.
- Que la sesión de MySQL use UTC y `utf8mb4_unicode_ci`.
- La traducción de errores de MySQL a HTTP:
  - un trigger con `SQLSTATE 45000` se convierte en 409 `regla_de_negocio`;
  - un duplicado, en 409 `conflicto`;
  - un `CHECK` violado, en 422 `validacion`;
  - un registro inexistente, en 404.
- Que MongoDB responda y exista la colección `audit_events`.
- `/health` de punta a punta, contra las dependencias reales.
- Que los permisos del código coincidan con la tabla `permisos`, y los de cada rol con la migración 0004.
- El flujo completo de autenticación con bcrypt real: login, `/auth/me`, rotación del refresh token,
  detección de reutilización y registro en la auditoría sin secretos.
- La publicación de la auditoría a MongoDB (en lotes), que `audit replay` no duplica, el respaldo
  en MySQL cuando MongoDB no responde y `GET /auditoria` con permisos reales.
- El flujo de catálogos: crear carrera, grupo, estudiante y evaluador; duplicados; contraseña temporal
  obligatoria; desactivación; permisos extra; protecciones del administrador; roles y ODS.
- El flujo de eventos y proyectos: evento en borrador y publicado, convocatoria, registro con integrantes
  y ODS, estudiante repetido, subida y descarga de evidencias (tipo, tamaño y duplicados), visibilidad para
  un docente sin asignación, preselección simulada y aplicada, borrado lógico y su historial. Las
  evidencias de esta prueba van a una carpeta temporal, no a `uploads/`.
- El flujo de rúbricas y evaluaciones: rúbrica en borrador con suma incompleta, corrección, publicación,
  regreso a borrador y bloqueo con la primera evaluación; asignaciones al evento y a un proyecto (repetidas,
  redundantes y a un estudiante); visibilidad para el evaluador; RN-02 en la fase final; captura por partes,
  niveles de otro criterio, criterios pendientes, evaluación de otro docente; puntaje final como promedio
  de dos evaluaciones (90 y 70 → 80) y su auditoría.
- Los enlaces de evaluador: sin asignación, canje con sesión restringida (no administra usuarios), token
  inventado, un enlace nuevo revoca el anterior, revocación y rechazos auditados.
- Los resultados: ranking con empate, borrador invisible al público, generación con y sin empate, bloqueo de la
  publicación con una evaluación abierta, advertencias, publicación, despublicación y estadísticas por carrera y
  por ODS con sus promedios.
- La recuperación de contraseña: misma respuesta exista o no el correo, un solo correo por minuto, token de un uso,
  sesiones cerradas, la contraseña temporal deja de servir y el correo queda verificado.
- La reapertura de evaluaciones: permisos, motivo, el proyecto vuelve a preseleccionado y se recalifica, bloqueo con
  resultados publicados; y que **toda** la auditoría del evento de prueba llegue a MongoDB.

## Estructura

```text
backend/
├── cmd/sei-api/main.go            # arranque, señales y apagado controlado
├── api/                           # openapi.yaml + página de Swagger (incrustados en el binario)
├── db/
│   ├── mysql/                     # esquema base 0003_v3, migración 0004_v4 y usuario opcional
│   └── mongo/init.js              # colección audit_events e índices
└── internal/
    ├── config/                    # variables de entorno, .env y validación
    ├── apperr/                    # error de aplicación (estado HTTP + código + mensaje)
    ├── httpx/                     # respuestas JSON, errores centralizados y middleware
    ├── auth/                      # login, JWT, refresh tokens, contraseñas, RBAC
    ├── audit/                     # outbox en bitacora, publicador a MongoDB, consulta y replay
    ├── auditapi/                  # GET /auditoria y /proyectos/{id}/historial
    ├── catalogos/                 # carreras, grupos y ODS
    ├── usuarios/                  # usuarios, roles, estudiantes y evaluadores
    ├── eventos/                   # eventos, estado visible y convocatorias
    ├── proyectos/                 # proyectos, integrantes, ODS, evidencias y preselección (RN-02)
    ├── rubricas/                  # rúbricas, criterios y niveles; publicación (RN-06)
    ├── evaluaciones/              # asignación de evaluadores, captura y puntaje final
    ├── enlaces/                   # acceso del evaluador por enlace o QR (sesiones_evaluador)
    ├── resultados/                # ranking, resultados publicados y estadísticas
    ├── recuperacion/              # recuperación de contraseña por correo (tokens_recuperacion)
    ├── validate/                  # validación por campo (errores 422 con detalle)
    ├── health/                    # comprobaciones de estado
    ├── platform/
    │   ├── mysqldb/               # pool, transacciones y traducción de errores de MySQL
    │   │   └── mysqlerr/          # tabla de errores MySQL → HTTP (sin dependencias)
    │   ├── mongodb/               # cliente de MongoDB
    │   └── mail/                  # envío de correos (SMTP o log en desarrollo)
    ├── server/                    # rutas, comprobaciones y ciclo de vida del servidor HTTP
    └── integration/               # pruebas contra bases reales (-tags=integration)
```

## Manejo de errores

Todas las respuestas de error tienen el mismo formato:

```json
{ "error": { "codigo": "regla_de_negocio",
             "mensaje": "La rubrica no esta en borrador: no se pueden modificar criterios",
             "request_id": "3f9a1c..." } }
```

| Origen | HTTP | `codigo` |
| --- | --- | --- |
| Trigger de MySQL (`SQLSTATE 45000`) | 409 | `regla_de_negocio` (con el mensaje del trigger) |
| Duplicado (1062) | 409 | `conflicto` (`detalles.restriccion` indica cuál) |
| Clave foránea inexistente (1452) / `CHECK` (3819) | 422 | `validacion` |
| Borrar algo en uso (1451) | 409 | `conflicto` |
| Bloqueo o *deadlock* (1205, 1213) | 503 | `servicio_no_disponible` |
| Ruta inexistente / método no permitido | 404 / 405 | `no_encontrado` / `metodo_no_permitido` |
| Cualquier otro error | 500 | `error_interno` (el detalle técnico solo va al log) |

Cada respuesta incluye la cabecera `X-Request-ID`, que también aparece en el log para
rastrear una petición.

## Variables de entorno

Todas están documentadas en `.env.example`. Las más importantes:

| Variable | Por defecto | Descripción |
| --- | --- | --- |
| `SEI_HTTP_ADDR` | `:8080` | Dirección del servidor (el frontend usa `VITE_API_URL=http://localhost:8080`) |
| `SEI_CORS_ORIGINS` | `http://localhost:5173` | Orígenes permitidos, separados por comas |
| `MYSQL_HOST` / `MYSQL_PORT` | `127.0.0.1` / `3306` | En este equipo: puerto **40343** |
| `MYSQL_USER` / `MYSQL_PASSWORD` | (obligatorio) / vacío | Credenciales; solo en `.env` o en el sistema |
| `MYSQL_SCHEMA_VERSION` | `0004_v4` | Versión mínima del esquema; si es menor, el servidor no arranca |
| `MONGO_URI` / `MONGO_DATABASE` | `mongodb://localhost:27017` / `pei_docs` | Conexión a MongoDB |
| `MONGO_REQUIRED` | `false` | Si es `true`, el servidor no arranca sin MongoDB |
| `SEI_JWT_SECRET` | (obligatorio) | Secreto de firma de los JWT, 32+ caracteres |
| `SEI_ACCESS_TOKEN_TTL` / `SEI_REFRESH_TOKEN_TTL` | `1h` / `168h` | Duración de las sesiones (RN-11) |
| `SEI_MAX_FAILED_LOGINS` / `SEI_LOCKOUT_DURATION` | `5` / `15m` | Bloqueo por intentos fallidos |
| `SEI_TIMEZONE` | `America/Mexico_City` | Zona horaria para "hoy" (periodos de registro y estado visible) |
| `SEI_UPLOAD_DIR` / `SEI_UPLOAD_MAX_MB` | `uploads` / `10` | Carpeta y tamaño máximo de las evidencias |
| `SEI_PRESEL_MIN_DESCRIPCION` / `SEI_PRESEL_REQUIERE_EVIDENCIA` | `100` / `true` | Requisitos de la preselección automática (RN-02) |
| `SEI_SMTP_HOST` / `SEI_SMTP_PORT` | vacío / `587` | Servidor de correo; vacío = correos al log (desarrollo) o recuperación desactivada (producción) |
| `SEI_SMTP_USER` / `SEI_SMTP_PASSWORD` / `SEI_SMTP_FROM` | vacío | Credenciales y remitente (el remitente es obligatorio con `SEI_SMTP_HOST`) |
| `SEI_FRONTEND_URL` | `http://localhost:5173` | Base del enlace de recuperación; https obligatorio en producción |
| `SEI_RESET_TTL` | `1h` | Vigencia del enlace de recuperación (10m a 24h) |
| `SEI_OUTBOX_INTERVAL` / `SEI_OUTBOX_MAX_BACKOFF` | `2s` / `5m` | Frecuencia de publicación a MongoDB y espera máxima entre reintentos |

## Problemas comunes

| Mensaje | Causa | Solución |
| --- | --- | --- |
| `MYSQL_USER: es obligatorio` | No existe `.env` o está vacío | `Copy-Item .env.example .env` y complétalo |
| `SEI_JWT_SECRET: es obligatorio` o `valor de ejemplo` | Falta el secreto de JWT | Genera uno (ver "Primera vez") y ponlo en `.env` |
| Login responde 429 `demasiados_intentos` | 5 contraseñas incorrectas seguidas | Espera 15 minutos, o que un administrador haga `PATCH /api/v1/usuarios/{id}/estado` con `{"activo": true}` |
| `403 cambio_password_requerido` | El usuario tiene contraseña temporal | `PUT /api/v1/auth/password` con la temporal y una nueva |
| `MySQL rechazó la conexión ... Access denied` | Usuario o contraseña incorrectos | Revisa `MYSQL_USER` y `MYSQL_PASSWORD` |
| `MySQL no respondió en 127.0.0.1:40343` | El servicio de MySQL está detenido o usa otro puerto | Inicia MySQL y revisa `MYSQL_PORT` |
| `el esquema de MySQL es 0003_v3 y el backend requiere 0004_v4` | Falta la migración | Aplica `db/mysql/0004_v4.sql` |
| `no se pudo escuchar en :8080` | Otro programa usa el puerto | Cierra ese programa o cambia `SEI_HTTP_ADDR` |
| `/health` responde `degradado` con `mongodb` en error | MongoDB está detenido | `net start MongoDB` |
| `falta la colección audit_events` | No se ejecutó `init.js` | `mongosh "mongodb://localhost:27017" db/mongo/init.js` |
