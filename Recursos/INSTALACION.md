# Instalación local de PEI

Esta guía instala la API Go y la interfaz web Vue para desarrollo local. Los comandos detectan la ruta del repositorio con Git, por lo que funcionan aunque la carpeta se llame distinto o esté en otra ubicación.

> La instalación requiere tener Git, Go, Node.js con npm y MySQL instalados. MongoDB es opcional para iniciar la aplicación; se necesita para consultar y almacenar la auditoría. Esta guía no es una instalación de producción.

## Instalación automática en Windows

En la carpeta del repositorio, da doble clic en **`instalar.cmd`**. Hace lo mismo que los pasos 1 a 8 de esta guía, preguntando en cada punto:

La carpeta del proyecto puede estar en otra unidad o contener espacios: los scripts obtienen su ubicación a partir de sus propios archivos. Si MySQL está instalado en una ubicación no habitual y no está en `PATH`, el instalador solicita la ruta completa de `mysql.exe`. Go, Node.js y npm deben estar disponibles en el `PATH` del equipo; el instalador ofrece instalar Go y Node.js con `winget` si no los encuentra.

1. Revisa Go 1.26+, Node.js 20+ y MySQL, y ofrece instalar con `winget` lo que falte. MySQL Server se instala a mano (MySQL Installer, opción *Server only*), porque pide una contraseña de `root` y un puerto.
2. Crea `pei_db` con los scripts 0003 y 0004 **solo si no existe**.
3. Inicializa MongoDB si está instalado (opcional).
4. Crea `backend/.env` con un secreto JWT aleatorio y, si aceptas, el usuario `sei_app` con privilegios mínimos y una contraseña aleatoria.
5. Activa HTTPS local con mkcert (opcional, recomendado).
6. Descarga las dependencias, compila la API y corre las pruebas del frontend.

No borra datos: si `pei_db` ya existe, comprueba su versión; conserva `backend/.env` y puede agregarle las variables TLS si activas HTTPS. Se puede volver a ejecutar; lo que ya está hecho se omite. Las contraseñas se piden ocultas y se pasan a `mysql` por un archivo temporal que se borra al terminar.

Después, para usar la aplicación, da doble clic en **`iniciar.cmd`**: abre la API y la interfaz en dos ventanas y el navegador en `http://127.0.0.1:5173`. Para detenerla, cierra esas dos ventanas.

Los scripts están en `scripts/instalar.ps1` y `scripts/iniciar.ps1`; los `.cmd` solo los abren con `-ExecutionPolicy Bypass` para ese proceso. Si prefieres hacerlo a mano, sigue los pasos de abajo.

### Recuperar una instalación de base de datos interrumpida

Si un script SQL falla después de crear `pei_db`, el instalador se detiene al volver a ejecutarse para proteger los datos existentes. Revisa primero el error de MySQL y corrige su causa. Si la base contiene información que necesitas conservar, haz un respaldo y revisa su estado antes de continuar; no ejecutes de nuevo las migraciones a ciegas, pues pueden haber quedado parcialmente aplicadas.

Si confirmas que `pei_db` fue creada únicamente por la instalación fallida y no contiene datos que quieras conservar, elimínala manualmente con un administrador de MySQL (`DROP DATABASE pei_db;`) y vuelve a ejecutar `instalar.cmd`. Esta operación elimina todos los datos de esa base.

## 1. Requisitos

| Programa | Versión | Uso |
| --- | --- | --- |
| Git | 2 o superior | Descargar el repositorio |
| Go | 1.26 o superior | Ejecutar la API |
| Node.js y npm | Node.js 20 LTS o superior | Ejecutar la interfaz |
| MySQL Server | 8.0.19 o superior | Datos de la aplicación |
| MongoDB Server y `mongosh` | MongoDB 7 o superior; opcional | Auditoría |

Comprueba que las herramientas estén disponibles desde una terminal nueva:

```text
git --version
go version
node --version
npm --version
mysql --version
```

Si `mysql` no se reconoce, agrega la carpeta de ejecutables al `PATH` o usa MySQL Workbench para los archivos SQL. Instala `mongosh` solo si vas a inicializar MongoDB.

## 2. Descargar el repositorio

Abre PowerShell en la carpeta donde quieras guardar el proyecto. Puedes cambiar `Taltech_PEI` por cualquier nombre, incluso uno con espacios:

```powershell
$Carpeta = 'Taltech_PEI'
git clone https://github.com/Angel-Saul/Taltech_PEI.git $Carpeta
Set-Location -LiteralPath $Carpeta
$Raiz = (git rev-parse --show-toplevel).Trim()
```

Mantén esta terminal abierta. Los bloques siguientes se ejecutan desde la raíz del repositorio. Si abres otra terminal, ábrela en esa misma carpeta; no copies una ruta fija de otro equipo.

## 3. Crear la base MySQL

Este paso es solo para una instalación nueva. **No ejecutes los scripts si `pei_db` ya existe**: no son una reinstalación y no deben aplicarse sobre una base con información. Si ya existe, verifica su versión y continúa al paso 4:

```powershell
$PuertoMySQL = 3306
mysql -u root -p -P $PuertoMySQL -e "SELECT version FROM pei_db.schema_migraciones;"
```

Si la consulta muestra `0003_v3` y `0004_v4`, la base ya está lista. Si la base todavía no existe, crea el esquema desde la raíz del repositorio. Al cambiar el puerto, modifica el valor de `$PuertoMySQL` y úsalo también en el paso 4:

```powershell
$PuertoMySQL = 3306
Get-Content -LiteralPath (Join-Path $Raiz 'backend/db/mysql/0003_v3_base.sql') -Raw -Encoding UTF8 | mysql -u root -p -P $PuertoMySQL --default-character-set=utf8mb4
Get-Content -LiteralPath (Join-Path $Raiz 'backend/db/mysql/0004_v4.sql') -Raw -Encoding UTF8 | mysql -u root -p -P $PuertoMySQL --default-character-set=utf8mb4
mysql -u root -p -P $PuertoMySQL -e "SELECT version FROM pei_db.schema_migraciones;"
```

Ingresa la contraseña de MySQL cuando el cliente la solicite. Los resultados deben incluir `0003_v3` y `0004_v4`. Los scripts crean datos de demostración para desarrollo.

### Inicializar MongoDB (opcional)

Si instalaste MongoDB localmente, ejecuta:

```powershell
mongosh 'mongodb://localhost:27017' (Join-Path $Raiz 'backend/db/mongo/init.js')
```

Si no instalaste MongoDB, continúa: la configuración de desarrollo permite que la API arranque sin él y `/health` indicará `degradado`.

## 4. Crear la configuración local

Este bloque copia el ejemplo, pone el puerto elegido, genera un secreto JWT aleatorio y abre el archivo para que agregues la contraseña de MySQL. No modifica el ejemplo ni ningún archivo versionado:

```powershell
$PuertoMySQL = 3306
$ArchivoEnv = Join-Path $Raiz 'backend/.env'
Copy-Item -LiteralPath (Join-Path $Raiz 'backend/.env.example') -Destination $ArchivoEnv
$BytesSecreto = New-Object byte[] 48
$Generador = [Security.Cryptography.RandomNumberGenerator]::Create()
$Generador.GetBytes($BytesSecreto)
$Generador.Dispose()
$Secreto = [Convert]::ToBase64String($BytesSecreto)
$ContenidoEnv = [IO.File]::ReadAllText($ArchivoEnv, [Text.Encoding]::UTF8)
$ContenidoEnv = [regex]::Replace($ContenidoEnv, '(?m)^MYSQL_PORT=.*$', "MYSQL_PORT=$PuertoMySQL")
$ContenidoEnv = [regex]::Replace($ContenidoEnv, '(?m)^MYSQL_USER=.*$', 'MYSQL_USER=root')
$ContenidoEnv = [regex]::Replace($ContenidoEnv, '(?m)^SEI_JWT_SECRET=.*$', "SEI_JWT_SECRET=$Secreto")
[IO.File]::WriteAllText($ArchivoEnv, $ContenidoEnv, [Text.UTF8Encoding]::new($false))
notepad $ArchivoEnv
```

En el Bloc de notas, reemplaza `cambia_esto` en `MYSQL_PASSWORD` por la contraseña de MySQL y guarda. Si tu instalación usa otro usuario, cambia también `MYSQL_USER`; el ejemplo utiliza `root` para desarrollo local. No uses esa cuenta en producción. El archivo `backend/.env` es privado y Git lo ignora. Si tu contraseña contiene `#` o espacios, escríbela entre comillas.

## 5. Iniciar la API

Desde la raíz del repositorio, abre una terminal y ejecuta:

```powershell
$Raiz = (git rev-parse --show-toplevel).Trim()
Set-Location -LiteralPath (Join-Path $Raiz 'backend')
go mod download
go run ./cmd/sei-api
```

Deja abierta esta terminal. La API escucha en `http://localhost:8080`; para detenerla, pulsa `Ctrl+C`.

## 6. Iniciar la interfaz web

Abre una segunda terminal en la raíz del repositorio y ejecuta:

```powershell
$Raiz = (git rev-parse --show-toplevel).Trim()
Set-Location -LiteralPath (Join-Path $Raiz 'frontend')
npm ci
npm run dev
```

Abre `http://localhost:5173`. Sin archivo `.env` en `frontend`, la interfaz llama a la API en `http://localhost:8080`, que acepta ese origen por CORS (`SEI_CORS_ORIGINS`). Para que Vite reenvíe las solicitudes por su proxy, copia `frontend/.env.example` a `frontend/.env.development.local` y deja `VITE_API_URL` vacío.

## 7. Comprobar la instalación

Con las dos terminales anteriores todavía abiertas:

1. Abre `http://localhost:8080/health`. `ok` indica que MySQL está conectado. `degradado` suele indicar que MongoDB no está iniciado; la API puede seguir funcionando.
2. Abre `http://localhost:8080/docs` para ver la documentación de la API.
3. En la interfaz, inicia sesión con una cuenta de demostración, por ejemplo `admin@pei.demo`, contraseña `Demo2026!`. Estas cuentas solo sirven para desarrollo local.

## 8. Seguridad recomendada (opcional)

La instalación anterior es la mínima. Para trabajar como en el evento, aplica también:

1. **Usuario de MySQL con privilegios mínimos.** Abre `backend/db/mysql/usuario_app_opcional.sql`, cambia `CAMBIA_ESTA_CONTRASEÑA`, ejecútalo como `root` y pon `MYSQL_USER=sei_app` y su contraseña en `backend/.env`. La API deja de usar `root` y solo puede leer y escribir datos (sin `DROP`, `ALTER` ni `GRANT`).
2. **HTTPS local con mkcert.** Sigue [docs/seguridad/CIFRADO.md](../docs/seguridad/CIFRADO.md): `winget install FiloSottile.mkcert`, abre una terminal nueva, crea el certificado en `backend/certs/` (Git lo ignora) y agrega `SEI_TLS_CERT` y `SEI_TLS_KEY` a `backend/.env`. Con HTTPS:
   - la API ya no responde por `http://` (400);
   - en `frontend/.env.development.local` deja `VITE_API_URL` vacío y agrega `SEI_API_PROXY=https://localhost:8080`;
   - antes de `npm run dev`, en la misma terminal: `$env:NODE_EXTRA_CA_CERTS = "$(mkcert -CAROOT)\rootCA.pem"`;
   - abre la interfaz en `http://127.0.0.1:5173` (ver HSTS en Problemas comunes).
3. **Respaldos 3-2-1.** Ver [docs/seguridad/RESPALDOS_3-2-1.md](../docs/seguridad/RESPALDOS_3-2-1.md); usan el usuario de solo lectura de `backend/db/mysql/usuario_respaldo_opcional.sql`.

## Linux y macOS

Instala los mismos programas indicados en **Requisitos**. Abre una terminal en la carpeta donde quieras guardar el repositorio. Si prefieres otro nombre o ubicación, cambia únicamente `REPO_DIR`:

```bash
REPO_DIR='Taltech_PEI'
git clone https://github.com/Angel-Saul/Taltech_PEI.git "$REPO_DIR"
cd "$REPO_DIR"
REPO_ROOT="$(git rev-parse --show-toplevel)"
```

Para inicializar una base nueva, cambia `MYSQL_PORT` si tu servidor usa otro puerto y ejecuta los scripts en orden. No los ejecutes si `pei_db` ya tiene datos:

```bash
MYSQL_PORT=3306
mysql -u root -p -P "$MYSQL_PORT" --default-character-set=utf8mb4 < "$REPO_ROOT/backend/db/mysql/0003_v3_base.sql"
mysql -u root -p -P "$MYSQL_PORT" --default-character-set=utf8mb4 < "$REPO_ROOT/backend/db/mysql/0004_v4.sql"
mysql -u root -p -P "$MYSQL_PORT" -e 'SELECT version FROM pei_db.schema_migraciones;'
```

Crea `.env`, cambia `MYSQL_PORT` y `MYSQL_PASSWORD`, y genera un secreto propio:

```bash
cp "$REPO_ROOT/backend/.env.example" "$REPO_ROOT/backend/.env"
openssl rand -base64 48
```

Abre `backend/.env` con el editor de texto disponible en tu sistema y guarda los valores. Para MongoDB, si está instalado, inicializa la auditoría con:

```bash
mongosh 'mongodb://localhost:27017' "$REPO_ROOT/backend/db/mongo/init.js"
```

En una terminal para la API y otra para la interfaz, ambas abiertas en la raíz del repositorio:

```bash
REPO_ROOT="$(git rev-parse --show-toplevel)"
cd "$REPO_ROOT/backend"
go mod download
go run ./cmd/sei-api
```

```bash
REPO_ROOT="$(git rev-parse --show-toplevel)"
cd "$REPO_ROOT/frontend"
npm ci
npm run dev
```

Abre `http://localhost:5173`.

## Problemas comunes

| Síntoma | Qué revisar |
| --- | --- |
| `mysql` o `mongosh` no se reconoce | Instala el cliente correspondiente o agrega su carpeta de ejecutables al `PATH`; también puedes usar Workbench para los scripts SQL. |
| `Access denied` de MySQL | Comprueba `MYSQL_USER`, `MYSQL_PASSWORD` y `MYSQL_PORT` en `backend/.env`. |
| `Table already exists` al ejecutar `0003_v3_base.sql` | `pei_db` ya existe. No vuelvas a ejecutar los scripts; verifica `schema_migraciones`. |
| El esquema requerido no es `0004_v4` | Aplica la migración solo si la base es una instalación nueva basada en estos scripts. No la ejecutes sobre una base con datos sin respaldo y revisión del administrador. |
| `/health` indica `degradado` | MySQL responde, pero MongoDB no está disponible. Inicia MongoDB o continúa si solo necesitas la API y la interfaz. |
| El puerto 8080 está ocupado | Cierra la otra instancia de la API antes de iniciar esta. |
| La interfaz no conecta con la API | Mantén corriendo ambas terminales y confirma que la API escucha en el puerto 8080 y Vite en el 5173. |
| `go.mod requires go >= 1.26.0` | Instala Go 1.26 o superior y abre una terminal nueva. |
| `mkcert` no se reconoce justo después de instalarlo | Cierra y abre la terminal, o recarga el `PATH`: `$env:Path = [Environment]::GetEnvironmentVariable("Path","Machine") + ";" + [Environment]::GetEnvironmentVariable("Path","User")`. |
| La API arranca y se detiene sola, o se queda antes de `servidor escuchando` | No cierres ni des clic dentro de su terminal: en Windows, seleccionar texto pausa el programa. Pulsa `Esc` o `Enter` para continuar. |
| `curl.exe` da `CRYPT_E_NO_REVOCATION_CHECK` con HTTPS | Es Schannel de Windows revisando la revocación, que la autoridad de mkcert no publica. Usa `curl.exe --ssl-no-revoke`; el certificado se sigue validando. |
| Vite muestra `self-signed certificate` o `unable to verify` al reenviar a la API | Falta `NODE_EXTRA_CA_CERTS` en la terminal de la interfaz (ver paso 8). |
| Tras abrir `https://localhost:8080`, `http://localhost:5173` ya no carga | El navegador aplica HSTS a `localhost` y fuerza HTTPS. Abre la interfaz en `http://127.0.0.1:5173`. |

Más información sobre rutas y permisos está en [backend/README.md](../backend/README.md); el contrato se puede consultar en `http://localhost:8080/docs`.
