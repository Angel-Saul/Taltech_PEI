# Política de contraseñas · PEI

Rúbrica: **Unidad I · Fundamentos de seguridad** (almacenamiento con hash y sal, política de contraseñas seguras).

## 1. Cómo se guardan

| Dato | Cómo se guarda | Dónde está el código |
|---|---|---|
| Contraseña de usuario | **bcrypt** con costo 12 (`SEI_BCRYPT_COST`, de 10 a 14). bcrypt genera una **sal aleatoria de 128 bits por contraseña** y la guarda dentro del propio hash (`$2a$12$<sal><hash>`) | `backend/internal/auth/password.go` → `BcryptHasher.Hash` |
| Comparación al iniciar sesión | `bcrypt.CompareHashAndPassword`, en tiempo constante | `password.go` → `BcryptHasher.Compare` |
| Refresh token (7 días) | SHA-256 del token aleatorio de 256 bits; el token en claro solo lo tiene el cliente | `password.go` → `NewRefreshToken`, `HashRefreshToken` |
| Token de recuperación de contraseña | SHA-256, un solo uso, vence en 1 hora | `backend/internal/recuperacion/service.go` |
| Enlace del evaluador | SHA-256 | `backend/internal/enlaces/service.go` |

- Nunca se guarda la contraseña en texto plano, Base64, MD5 ni SHA-1.
- La API nunca devuelve el hash. El tipo `Usuario` de `internal/usuarios/model.go` no tiene ese campo.
- La única vez que una contraseña viaja de vuelta es la **contraseña temporal generada**, que se muestra una sola vez al administrador. Esa contraseña obliga a cambiarla en el primer inicio de sesión (`debe_cambiar_password`).
- Para los tokens se usa SHA-256 y no bcrypt porque ya son aleatorios de 256 bits: no se pueden adivinar con un diccionario, y así se pueden buscar por índice.

## 2. Reglas para una contraseña nueva

Están implementadas en `ValidatePassword` (`backend/internal/auth/password.go`).

| Regla | Valor | Motivo |
|---|---|---|
| Longitud mínima | 10 caracteres | Cada carácter extra multiplica el costo de un ataque de fuerza bruta |
| Longitud máxima | 72 bytes | bcrypt ignora lo que pase de 72 bytes; se rechaza para que no haya una falsa sensación de seguridad |
| Complejidad | Al menos 1 mayúscula, 1 minúscula, 1 número y 1 símbolo | Amplía el alfabeto de búsqueda |
| Sin repeticiones | Máximo 3 caracteres iguales seguidos (`aaaa` no se acepta) | Evita patrones triviales |
| Sin palabras comunes | Se rechaza si contiene `password`, `contraseña`, `qwerty`, `123456`, `abc123`, `admin`, `utxj`, `taltech` y otras (`weakFragments`) | Son lo primero que prueban los diccionarios de ataque |
| Sin datos personales | Se rechaza si contiene la parte local del correo, el nombre o el apellido (fragmentos de 4 letras o más) | Son datos públicos de la persona |
| Sin caracteres de control | Tabuladores, saltos de línea, etc. | Evitan problemas al capturar y copiar |
| Distinta de la actual | Al cambiarla | `ChangePassword` en `internal/auth/service.go` |

### Dónde se aplica

| Operación | Endpoint | Función |
|---|---|---|
| Crear usuario, estudiante o evaluador con contraseña temporal | `POST /api/v1/usuarios`, `/estudiantes`, `/evaluadores` | `CreateInput.validate` (`internal/usuarios/service.go`), que también compara con el correo, el nombre y el apellido |
| Cambiar la contraseña propia | `PUT /api/v1/auth/password` | `Service.ChangePassword`, que compara con el correo de la sesión |
| Restablecerla con el enlace del correo | `POST /api/v1/auth/restablecer` | `recuperacion.Service.Restablecer` |
| Contraseña temporal generada por el sistema | (automática) | `TempPassword` (`internal/usuarios/model.go`): 12 caracteres al azar con `crypto/rand` que cumplen todas las reglas |

Si una contraseña no cumple, la API responde **422** con el detalle por campo:

```json
{"error":{"codigo":"validacion","mensaje":"Revisa los campos marcados.",
 "detalles":{"password_nueva":"Debe incluir al menos una mayúscula, una minúscula, un número y un símbolo (por ejemplo ! # $ % * ?)."}}}
```

**Cuentas existentes.** La política se aplica al **crear, cambiar o restablecer** una contraseña. Las contraseñas ya guardadas siguen sirviendo para entrar. Por ejemplo, las cuentas demo con `Demo2026!` (9 caracteres) inician sesión, pero ya no se puede elegir esa contraseña de nuevo.

## 3. Controles complementarios

| Control | Valor | Código |
|---|---|---|
| Bloqueo de la cuenta | 5 intentos fallidos → 15 minutos (`SEI_MAX_FAILED_LOGINS`, `SEI_LOCKOUT_DURATION`) | `internal/auth/service.go` → `Login` |
| Límite por IP | 20 peticiones por minuto a login, enlace y recuperación (`SEI_LOGIN_RATE_PER_MINUTE`) | `internal/httpx/ratelimit.go` |
| Cambio obligatorio | Toda contraseña temporal obliga a cambiarla antes de usar el sistema | `internal/auth/middleware.go` |
| Cierre de sesiones | Al cambiar o restablecer la contraseña se revocan todas las demás sesiones | `ChangePassword`, `Restablecer` |
| Mensaje genérico | El login no revela si el correo existe | `Login` |

## 4. Pruebas

| Prueba | Archivo | Qué comprueba |
|---|---|---|
| `TestValidatePassword` | `internal/auth/jwt_test.go` | 15 casos válidos e inválidos, datos personales y acentos |
| `TestChangePassword` | `internal/auth/service_test.go` | 422 si es corta, si es igual a la actual o si contiene el correo; cambio correcto y cierre de sesiones |
| `TestTempPassword` | `internal/usuarios/usuarios_test.go` | 500 contraseñas generadas, todas válidas y sin repetirse |
| `TestRecuperacionPassword` | `internal/integration/fase4_integration_test.go` | Contra la base real: rechaza `corta` y acepta `Nueva2026!` |

```powershell
cd $HOME\Documents\Taltech_PEI\backend
go test ./internal/auth/ ./internal/usuarios/ -run "Password|Temp" -v
```

## 5. Evidencias para la bitácora

> 📸 **Evidencia 1:** captura de `go test ./internal/auth/ -run TestValidatePassword -v` con `PASS`.
>
> 📸 **Evidencia 2:** Swagger (`http://localhost:8080/docs`) → `PUT /api/v1/auth/password` con `password_nueva: "password123"` y la respuesta 422.
>
> 📸 **Evidencia 3:** en MySQL, `SELECT id, email, LEFT(password_hash, 7) AS algoritmo, LENGTH(password_hash) AS largo FROM usuarios LIMIT 5;`. Debe mostrar `$2a$12$` o `$2b$12$` y 60 caracteres, sin ninguna contraseña legible.
>
> 🔗 **Enlace GitHub:** `backend/internal/auth/password.go` en la rama `main`.
