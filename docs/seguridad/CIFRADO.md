# Cifrado en tránsito y en reposo · PEI

Rúbrica: **Unidad I · Fundamentos de seguridad** (HTTPS y cifrado en tránsito y en reposo, donde aplique).

## 1. En tránsito

### 1.1 Navegador o cliente ↔ API (HTTPS)

| Elemento | Implementación | Código |
|---|---|---|
| Activación | Variables `SEI_TLS_CERT` y `SEI_TLS_KEY` en `backend\.env`. Con ellas, la API atiende **solo por HTTPS** | `internal/config/config.go` (`TLSConfig`) y `cmd/sei-api/main.go` |
| Versión mínima | **TLS 1.2**. TLS 1.0 y 1.1 se rechazan porque están obsoletos (RFC 8996) | `internal/server/server.go` → `LoadTLS` |
| Suites TLS 1.2 | Solo ECDHE (secreto hacia adelante) con AES-GCM o ChaCha20-Poly1305. TLS 1.3 usa siempre suites seguras | `LoadTLS` |
| HTTP/2 | Automático con HTTPS (`ServeTLS`) | `server.go` → `Serve` |
| HSTS | `Strict-Transport-Security: max-age=31536000; includeSubDomains` cuando hay HTTPS | `internal/httpx/middleware.go` → `SecurityHeaders` |
| Producción | `SEI_ENV=production` **no arranca** sin certificado, salvo `SEI_TLS_PROXY=true` (un proxy inverso termina el cifrado) | `config.go` → `Load` |
| Enlaces de correo | En producción, `SEI_FRONTEND_URL` debe empezar con `https://` | `config.go` |
| Desarrollo sin HTTPS | La API arranca, pero escribe una advertencia en el log | `main.go` |

#### Activar HTTPS en el equipo de desarrollo

1. Instala mkcert, que crea una autoridad certificadora local de confianza: `winget install FiloSottile.mkcert`.
2. Crea el certificado desde `Taltech_PEI\backend`. La carpeta `certs/` está en `.gitignore`, así que la llave nunca se sube.

   ```powershell
   mkcert -install
   mkdir certs
   mkcert -cert-file certs\localhost.pem -key-file certs\localhost-key.pem localhost 127.0.0.1
   ```
3. Agrega a `backend\.env`:

   ```
   SEI_TLS_CERT=certs/localhost.pem
   SEI_TLS_KEY=certs/localhost-key.pem
   ```
4. Ejecuta `go run ./cmd/sei-api`. El log dice `protocolo=https` y `https="activo (TLS 1.2+, HSTS)"`.
5. Comprueba:

   ```powershell
   curl.exe -I --ssl-no-revoke https://localhost:8080/health # 200 y Strict-Transport-Security
   curl.exe -I --ssl-no-revoke --tlsv1.1 --tls-max 1.1 https://localhost:8080/health   # falla: versión no soportada
   curl.exe -I http://localhost:8080/health                  # HTTP sin cifrar: 400 "Client sent an HTTP request to an HTTPS server"
   ```

   `--ssl-no-revoke` es necesario en Windows: `curl.exe` usa Schannel, que intenta revisar la revocación del certificado y la autoridad local de mkcert no publica lista de revocación (error `CRYPT_E_NO_REVOCATION_CHECK`). El certificado se sigue validando contra la autoridad instalada.
6. En el frontend, deja `VITE_API_URL` vacío y agrega `SEI_API_PROXY=https://localhost:8080` a `frontend\.env.development.local` (el proxy de Vite reenvía `/api` a la API). Antes de `npm run dev`, en la misma ventana: `$env:NODE_EXTRA_CA_CERTS = "$(mkcert -CAROOT)\rootCA.pem"`, para que Node confíe en la autoridad de mkcert. Abre la app en `http://127.0.0.1:5173`: tras visitar `https://localhost:8080`, el navegador aplica HSTS a `localhost` y ya no abriría `http://localhost:5173`.

#### Pruebas automáticas

| Prueba | Archivo | Qué comprueba |
|---|---|---|
| `TestServeTLS` | `internal/server/tls_test.go` | Genera un certificado y responde por TLS 1.2 o superior; rechaza TLS 1.1 y HTTP sin cifrar |
| `TestLoadTLSInvalidFiles` | `internal/server/tls_test.go` | Si el certificado no existe, falla con error |
| `TestTLSConfig` | `internal/config/config_test.go` | Certificado y llave van juntos, los archivos deben existir, producción exige HTTPS |
| `TestSecurityHeadersHSTS` | `internal/httpx/httpx_test.go` | HSTS solo con HTTPS; `nosniff`, `X-Frame-Options` y `Referrer-Policy` siempre |

### 1.2 API ↔ servidor de correo

- Usa STARTTLS en el puerto 587 o TLS directo en el 465, con TLS 1.2 como mínimo.
- Si el servidor no ofrece STARTTLS, la API **se niega a enviar** las credenciales (`internal/platform/mail/mail.go`).

### 1.3 API ↔ MySQL y MongoDB

En el prototipo, las tres piezas corren en el mismo equipo y se conectan por `127.0.0.1`, así que el tráfico no sale de la máquina.

Si las bases se mueven a otro servidor, hay que activar TLS en la conexión. Esto **no está implementado** y queda como recomendación:

- **MySQL:** `require_secure_transport=ON` en el servidor y `tls=true` en el DSN (`internal/platform/mysqldb`).
- **MongoDB:** `?tls=true` en `MONGO_URI`.

## 2. En reposo

| Dato | Protección | Estado |
|---|---|---|
| Contraseñas | bcrypt con sal (no reversible) | ✅ Implementado (`POLITICA_CONTRASENAS.md`) |
| Refresh tokens, tokens de recuperación y de enlace | SHA-256 (no reversible) | ✅ Implementado |
| Secretos (`SEI_JWT_SECRET`, contraseñas de BD y SMTP) | Solo en `backend\.env`, fuera de git (`.gitignore`); el log los oculta (`Config.LogValue`, `RedactURI`) | ✅ Implementado |
| Copia de respaldo fuera del sitio | 7-Zip **AES-256**, con nombres de archivo cifrados (`-mhe=on`) | ✅ Implementado (`backend/scripts/respaldo.ps1`) |
| Disco del servidor y USB de respaldos | BitLocker (Windows 11 Pro o Education) y BitLocker To Go para la USB | ⚙️ Configuración del equipo (ver abajo) |
| Tablas de MySQL | Cifrado de InnoDB (`ENCRYPTION='Y'`), que requiere el componente *keyring* | ⏳ Recomendado para producción; no se activó porque implica cambiar el esquema |

### Activar BitLocker (PowerShell como administrador)

```powershell
manage-bde -status C:                           # estado actual
Enable-BitLocker -MountPoint "C:" -EncryptionMethod XtsAes256 -RecoveryPasswordProtector
manage-bde -protectors -get C:                  # anota la clave de recuperación fuera del equipo
Enable-BitLocker -MountPoint "E:" -EncryptionMethod XtsAes256 -PasswordProtector   # USB de respaldos
```

## 3. Evidencias para la bitácora

> 📸 **Evidencia 1:** log de `go run ./cmd/sei-api` con `protocolo=https`.
>
> 📸 **Evidencia 2:** `curl.exe -I https://localhost:8080/health` mostrando `Strict-Transport-Security`.
>
> 📸 **Evidencia 3:** el intento con `--tls-max 1.1` rechazado.
>
> 📸 **Evidencia 4:** el candado del navegador en `https://localhost:8080/docs`, con el detalle del certificado.
>
> 📸 **Evidencia 5:** `go test ./internal/server/ -run TLS -v` con `PASS`.
>
> 📸 **Evidencia 6:** `manage-bde -status` con el cifrado activo, o una nota de que el equipo no tiene BitLocker.
>
> 🔗 **Enlace GitHub:** `backend/internal/server/server.go` y `backend/internal/config/config.go`.
