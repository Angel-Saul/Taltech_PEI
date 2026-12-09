# Registro de accesos y protección contra fuerza bruta · PEI

Rúbrica: **Unidad II · Gestión de amenazas**. Cubre dos subpuntos:

- registro de logs de accesos, exitosos y fallidos, con fecha, usuario e IP;
- mecanismo de detección y mitigación de fuerza bruta.

## 1. Registro de accesos

PEI guarda los accesos en **tres lugares**, cada uno con un propósito:

| Registro | Dónde | Qué guarda | Código |
|---|---|---|---|
| **Bitácora de auditoría** (fuente de verdad) | MySQL, tabla `bitacora` | Un evento por cada intento de acceso y por cada cambio de datos, escrito **en la misma transacción** que la operación (no se puede perder un evento si la operación se guardó) | `internal/audit/outbox.go` → `Insert` |
| **Copia centralizada** | MongoDB, colección `pei_docs.audit_events` | Los mismos eventos, publicados por lotes y con reintentos; se reconstruye con `sei-api audit replay` | `internal/audit/publisher.go`, `internal/platform/mongodb/audit.go` |
| **Log de peticiones HTTP** | Salida del proceso `sei-api` (texto o JSON, `SEI_LOG_FORMAT`) | Una línea por petición: método, ruta, estado, bytes, duración, `request_id` e IP. Las respuestas 4xx se registran como `WARN` y las 5xx como `ERROR` | `internal/httpx/middleware.go` → `AccessLog` |

### 1.1 Eventos de autenticación registrados

Categoría `autenticacion`, generados en `internal/auth/service.go`, `internal/enlaces` e `internal/recuperacion`:

| Acción | Cuándo ocurre | Usuario registrado |
|---|---|---|
| `login` | Inicio de sesión correcto | id, correo y rol |
| `login_fallido` | Contraseña incorrecta (con `intentos`) o correo inexistente (con `email_intentado`) | id si existe; si no, el correo que se intentó |
| `cuenta_bloqueada` | Quinto intento fallido: la cuenta se bloquea | id, correo y rol |
| `login_bloqueado` | Intento de entrar mientras la cuenta sigue bloqueada | id, correo y rol |
| `login_rechazado` | Cuenta desactivada | id, correo y rol |
| `refresh_reutilizado` | Alguien reutilizó un refresh token ya usado (posible robo): se revocan todas las sesiones | id |
| `logout`, `logout_todos` | Cierre de sesión | id |
| `cambio_password`, `password_restablecida` | Cambio o restablecimiento de contraseña | id |
| `recuperacion_solicitada`, `restablecer_rechazado` | Flujo de recuperación por correo | id o correo |
| `login_enlace`, `login_enlace_rechazado` | Acceso del evaluador por enlace o QR | id del evaluador |

### 1.2 Campos de cada evento

| Campo | Columna en `bitacora` | Ejemplo |
|---|---|---|
| Fecha y hora | `creado_en` (UTC) | `2026-12-08 19:05:44` |
| Usuario | `usuario_id`, más `contexto.actor` (correo y rol) | `7`, `evaluador1@pei.demo`, `docente` |
| IP de origen | `ip` | `127.0.0.1` |
| Navegador | `contexto.user_agent` | `Mozilla/5.0 …` |
| Correlación | `contexto.request_id` (también en la cabecera `X-Request-ID` y en el log HTTP) | `9f2c…` |
| Ruta | `contexto.metodo`, `contexto.ruta` | `POST /api/v1/auth/login` |
| Detalle | `contexto` (`motivo`, `intentos`, `email_intentado`) | `{"motivo":"password_incorrecta","intentos":3}` |

Las fechas se guardan en UTC. Para verlas en hora de México se usa `CONVERT_TZ(creado_en,'+00:00','-06:00')`.

La IP es la de la conexión TCP. PEI **no confía** en `X-Forwarded-For`, porque un atacante podría falsificarla (`clientIP` en `httpx/middleware.go`). Nunca se registra la contraseña intentada.

### 1.3 Cómo consultarlos

**En la API.** Requiere el permiso `reportes.ver` y está disponible en Swagger:

```
GET /api/v1/auditoria?categoria=autenticacion&accion=login_fallido&desde=2026-12-01&hasta=2026-12-31
```

**En MySQL:**

```sql
-- Accesos exitosos y fallidos de las últimas 24 horas, en hora de México
SELECT CONVERT_TZ(creado_en,'+00:00','-06:00') AS fecha,
       accion,
       COALESCE(JSON_UNQUOTE(JSON_EXTRACT(contexto,'$.actor.email')),
                JSON_UNQUOTE(JSON_EXTRACT(contexto,'$.email_intentado'))) AS usuario,
       ip,
       JSON_UNQUOTE(JSON_EXTRACT(contexto,'$.motivo')) AS motivo
FROM bitacora
WHERE categoria = 'autenticacion' AND creado_en >= UTC_TIMESTAMP() - INTERVAL 1 DAY
ORDER BY id DESC LIMIT 50;

-- IPs con más fallos en la última hora (posible fuerza bruta)
SELECT ip, COUNT(*) AS fallos, COUNT(DISTINCT JSON_EXTRACT(contexto,'$.email_intentado')) AS correos_distintos
FROM bitacora
WHERE accion IN ('login_fallido','cuenta_bloqueada','login_bloqueado') AND creado_en >= UTC_TIMESTAMP() - INTERVAL 1 HOUR
GROUP BY ip ORDER BY fallos DESC;
```

**En MongoDB** (Compass o `mongosh`):

```js
db.getSiblingDB('pei_docs').audit_events
  .find({ categoria: 'autenticacion', accion: { $in: ['login', 'login_fallido', 'cuenta_bloqueada'] } },
        { ocurrido_en: 1, accion: 1, 'actor.email': 1, 'request.ip': 1, 'contexto.motivo': 1 })
  .sort({ ocurrido_en: -1 }).limit(20)
```

La IP está en `request.ip`; `ToDoc` en `internal/audit/record.go` la copia ahí desde la columna `ip`.

## 2. Protección contra fuerza bruta

Son cuatro capas independientes:

| Capa | Qué hace | Valor (variable) | Código | Respuesta |
|---|---|---|---|---|
| 1. Límite por IP | Cuenta las peticiones por IP en ventanas de 1 minuto en `/auth/login`, `/auth/refresh`, `/auth/enlace`, `/auth/recuperar` y `/auth/restablecer` | 20 por minuto (`SEI_LOGIN_RATE_PER_MINUTE`) | `internal/httpx/ratelimit.go`, conectado en `cmd/sei-api/main.go` | **429** `demasiados_intentos` con `Retry-After` |
| 2. Bloqueo de la cuenta | Cuenta los fallos por usuario en la base (`usuarios.intentos_fallidos`); al quinto bloquea la cuenta | 5 intentos (`SEI_MAX_FAILED_LOGINS`) y 15 minutos (`SEI_LOCKOUT_DURATION`) | `internal/auth/service.go` → `Login`, `SetLoginFailure` | **429** «La cuenta está bloqueada; intenta de nuevo en N minuto(s)» |
| 3. Costo de cada intento | bcrypt con costo 12 tarda unos 250 ms por comparación, también para correos inexistentes (`dummyHash`) | `SEI_BCRYPT_COST=12` | `internal/auth/password.go` | Hace inviable un ataque fuera de línea aun si se filtran los hashes |
| 4. Contraseñas fuertes | Mínimo 10 caracteres con complejidad, sin palabras comunes | — | `ValidatePassword` | Reduce el éxito de los ataques de diccionario |

Además, el bloqueo **se guarda en MySQL y no en memoria**, así que reiniciar la API no lo borra. Un login correcto reinicia el contador. Mientras la cuenta está bloqueada, ni siquiera la contraseña correcta entra (prueba `TestLockoutAfterMaxAttempts`).

### 2.1 Pruebas automáticas

| Prueba | Archivo | Qué comprueba |
|---|---|---|
| `TestLockoutAfterMaxAttempts` | `internal/auth/service_test.go` | Tras 5 fallos responde 429 y la contraseña correcta tampoco entra |
| `TestLoginRateLimit` | `internal/auth/handler_test.go` | Pasado el límite por IP responde 429 con `Retry-After` |
| Pruebas de `ratelimit` | `internal/httpx/ratelimit_test.go` | Ventana de 1 minuto y separación por IP |
| Login fallido en la base real | `internal/integration/auth_integration_test.go` | 401 y registro `login_fallido` en la bitácora |

```powershell
cd $HOME\Documents\Taltech_PEI\backend
go test ./internal/auth/ -run "Lockout|RateLimit" -v
```

### 2.2 Prueba manual (antes, ataque y mitigación)

Con la API corriendo (`go run ./cmd/sei-api`), simula un ataque de diccionario contra una cuenta demo:

```powershell
$url = 'http://localhost:8080/api/v1/auth/login'
$claves = 'Clave2026!','Password1!','Admin2026!','Qwerty2026!','Pei2026!!','Utxj2026!','Demo2026!'
foreach ($c in $claves) {
  $body = @{ email = 'estudiante3@pei.demo'; password = $c } | ConvertTo-Json
  try {
    Invoke-RestMethod -Uri $url -Method Post -ContentType 'application/json' -Body $body | Out-Null
    "$c -> 200 (entró)"
  } catch {
    $r = $_.Exception.Response
    "$c -> $([int]$r.StatusCode) $($_.ErrorDetails.Message)"
  }
}
```

Resultado esperado:

| Intento | Respuesta |
|---|---|
| 1 a 4 | **401** «Correo o contraseña incorrectos» |
| 5 | **429** «La cuenta está bloqueada…» (evento `cuenta_bloqueada`) |
| 6 y 7 | **429**, incluso el 7, que es la contraseña correcta `Demo2026!` (evento `login_bloqueado`) |

Para la capa 1, repite el ciclo con 25 correos distintos en menos de un minuto: al pasar de 20 peticiones en el mismo minuto, la IP recibe **429** con `Retry-After`.

Para desbloquear la cuenta demo antes de 15 minutos, como administrador:

```sql
UPDATE usuarios SET bloqueado_hasta = NULL, intentos_fallidos = 0 WHERE email = 'estudiante3@pei.demo';
```

Son las mismas columnas que lee la API (`internal/auth/store_mysql.go`).

## 3. Evidencias para la bitácora

> 📸 **Evidencia 1:** salida de la prueba manual de la sección 2.2, con los 401 y luego los 429.
>
> 📸 **Evidencia 2:** la primera consulta SQL de la sección 1.3, mostrando `login`, `login_fallido` y `cuenta_bloqueada` con fecha, usuario e IP.
>
> 📸 **Evidencia 3:** la segunda consulta SQL (IPs con más fallos).
>
> 📸 **Evidencia 4:** Swagger → `GET /api/v1/auditoria?categoria=autenticacion` con la respuesta.
>
> 📸 **Evidencia 5:** MongoDB Compass mostrando un documento `cuenta_bloqueada` en `audit_events`.
>
> 📸 **Evidencia 6:** la consola de `sei-api` con las líneas `WARN http … estado=401` y `estado=429`.
>
> 📸 **Evidencia 7:** `go test ./internal/auth/ -run "Lockout|RateLimit" -v` con `PASS`.
>
> 🔗 **Enlace GitHub:** `backend/internal/auth/service.go` (función `Login`) y `backend/internal/httpx/ratelimit.go`.
