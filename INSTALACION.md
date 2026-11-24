# Instalación del backend de PEI (sei-api)

Guía para poner a funcionar el backend en un equipo nuevo, después de clonar el repositorio.
Está escrita para **Windows 10/11 con PowerShell**; al final hay notas para Linux y macOS.

El backend es una API REST en Go que usa **MySQL** (datos oficiales) y **MongoDB** (auditoría).
El frontend no forma parte de este repositorio por ahora.

---

## 1. Programas necesarios

Instálalos antes de empezar y comprueba cada uno en una terminal **nueva** (para que lea el PATH actualizado).

| Programa | Versión mínima | Comprobar | Notas |
| --- | --- | --- | --- |
| Git | 2.x | `git --version` | |
| Go | **1.25** | `go version` | `go.mod` exige 1.25; con una versión anterior no compila |
| MySQL Server | 8.0.19 (probado con 9.5) | `mysql --version` | Durante la instalación anota el **puerto** y la contraseña de `root` |
| MongoDB Community Server | 7 | `mongod --version` | Instálalo como servicio de Windows |
| MongoDB Shell (`mongosh`) | 2.x | `mongosh --version` | Se descarga **aparte** del servidor |

Si `mysql` no se reconoce, agrega a la variable PATH la carpeta `bin` de MySQL
(por ejemplo `C:\Program Files\MySQL\MySQL Server 9.5\bin`) o usa MySQL Workbench en el paso 3.

---

## 2. Clonar el repositorio

```powershell
cd $HOME\Documents
git clone https://github.com/Angel-Saul/Taltech_PEI.git
cd Taltech_PEI\backend
```

Todos los comandos siguientes se ejecutan **dentro de `Taltech_PEI\backend`**.

---

## 3. Crear las bases de datos (solo la primera vez)

Los scripts crean la base `pei_db` con su esquema y **datos de demostración**, y preparan MongoDB.
Si ese equipo ya tiene `pei_db` en la versión `0004_v4`, **sáltate este paso**.

Sustituye `3306` por el puerto de tu MySQL (en el equipo de Luis es `40343`). Te pedirá la contraseña de `root`.

```powershell
Get-Content db\mysql\0003_v3_base.sql -Raw -Encoding UTF8 | mysql -u root -p -P 3306 --default-character-set=utf8mb4
Get-Content db\mysql\0004_v4.sql      -Raw -Encoding UTF8 | mysql -u root -p -P 3306 --default-character-set=utf8mb4
mongosh "mongodb://localhost:27017" db/mongo/init.js
```

- Ejecuta los dos `.sql` **en ese orden**. Con Workbench: *File → Open SQL Script*, abre cada archivo y ejecútalo completo (rayo).
- Usa siempre `-Encoding UTF8` y `--default-character-set=utf8mb4`; sin ellos, los acentos quedan mal guardados.
- Los scripts no borran nada: si `pei_db` ya tiene tablas, `0003` se detiene en el primer `CREATE TABLE`
  y `0004` se detiene si la migración ya está aplicada.

**Comprobar:**

```powershell
mysql -u root -p -P 3306 -e "SELECT version FROM pei_db.schema_migraciones;"
```

Debe mostrar `0003_v3` y `0004_v4`.

### Usuario de la aplicación (recomendado)

Para no conectar la API con `root`, crea el usuario `sei_app`, que solo lee y escribe datos:

1. Abre `db\mysql\usuario_app_opcional.sql` y cambia `CAMBIA_ESTA_CONTRASEÑA` (aparece dos veces) por una contraseña tuya.
   **No guardes ese cambio en git.**
2. Ejecútalo igual que los anteriores:
   ```powershell
   Get-Content db\mysql\usuario_app_opcional.sql -Raw -Encoding UTF8 | mysql -u root -p -P 3306 --default-character-set=utf8mb4
   ```
3. Deshaz el cambio del archivo: `git checkout -- db/mysql/usuario_app_opcional.sql`.

Si prefieres no crearlo, en el paso 4 usa `MYSQL_USER=root` (solo en desarrollo).

---

## 4. Crear el archivo `.env`

El `.env` guarda contraseñas, por eso **no está en el repositorio**: cada equipo crea el suyo.

```powershell
Copy-Item .env.example .env
notepad .env
```

Cambia como mínimo estas líneas:

| Variable | Qué poner |
| --- | --- |
| `MYSQL_PORT` | El puerto de tu MySQL (`3306` si no lo cambiaste al instalar) |
| `MYSQL_USER` / `MYSQL_PASSWORD` | `sei_app` y la contraseña que elegiste, o `root` y su contraseña |
| `SEI_JWT_SECRET` | Un secreto aleatorio propio (ver abajo) |
| `MONGO_URI` | Déjalo en `mongodb://localhost:27017` si MongoDB está en el mismo equipo |

Genera el secreto y pégalo en `SEI_JWT_SECRET`:

```powershell
$b = New-Object byte[] 48; [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($b); [Convert]::ToBase64String($b)
```

- Si una contraseña tiene `#` o espacios, escríbela entre comillas: `MYSQL_PASSWORD="ab#c d"`.
- Deja `SEI_CORS_ORIGINS=http://localhost:5173,http://127.0.0.1:5173`: son las direcciones locales permitidas para el frontend.
- La recuperación de contraseña por correo es opcional. Sin `SEI_SMTP_HOST`, en desarrollo el enlace aparece en la terminal del servidor.

---

## 5. Descargar dependencias y arrancar

```powershell
go mod download
go run ./cmd/sei-api
```

La primera vez tarda un poco porque descarga y compila. Debe terminar en algo como:

```text
level=INFO msg="MySQL conectado" direccion=127.0.0.1:3306 base=pei_db esquema=0004_v4
level=INFO msg="servidor escuchando" direccion=[::]:8080
```

Deja esa terminal abierta: si la cierras, se apaga la API. Para detenerla, **Ctrl+C**.

---

## 6. Comprobar que funciona

Con el servidor corriendo:

1. Abre **http://localhost:8080/health**. Debe responder `"estado": "ok"`.
   `"degradado"` significa que MySQL funciona pero MongoDB no (la API sigue operando; revisa el servicio de MongoDB).
2. Abre **http://localhost:8080/docs** (Swagger). Prueba `POST /api/v1/auth/login` con:
   ```json
   { "email": "admin@pei.demo", "password": "Demo2026!" }
   ```
   Debe responder 200 con un `access_token`. Pulsa **Authorize**, pega el token y prueba otras rutas.

Cuentas de demostración (contraseña `Demo2026!`, solo para desarrollo):

| Correo | Rol |
| --- | --- |
| `admin@pei.demo` | Administrador |
| `organizador@pei.demo` | Coordinador |
| `evaluador1@pei.demo`, `evaluador2@pei.demo` | Docente (evaluador) |
| `estudiante1@pei.demo` a `estudiante3@pei.demo` | Estudiante |

---

## 7. Correr las pruebas (opcional)

```powershell
go vet ./...
go test ./...                                                   # unitarias, no necesitan bases de datos
go test -tags=integration -count=1 -v ./internal/integration/   # usan tu MySQL y tu MongoDB (leen .env)
```

Las de integración crean datos de prueba con un sufijo aleatorio y los borran al terminar.

---

## 8. Problemas comunes

| Mensaje o síntoma | Causa | Solución |
| --- | --- | --- |
| Mensaje con `go.mod requires go >= 1.25.0` | Go anterior a 1.25 | Instala Go 1.25 o superior y abre una terminal nueva |
| `'mysql' no se reconoce como un comando…` | La carpeta `bin` de MySQL no está en PATH | Agrégala al PATH o ejecuta los scripts en Workbench |
| `'mongosh' no se reconoce…` | MongoDB Shell no está instalado | Instálalo aparte desde mongodb.com |
| `SEI_JWT_SECRET … todavía tiene el valor de ejemplo` | No se cambió el secreto en `.env` | Genera uno (paso 4) y pégalo |
| `SEI_JWT_SECRET … debe tener al menos 32 caracteres` | Secreto demasiado corto | Usa el comando del paso 4 |
| `Access denied for user …` | Usuario, contraseña o puerto de MySQL incorrectos en `.env` | Revisa `MYSQL_USER`, `MYSQL_PASSWORD` y `MYSQL_PORT` |
| `connection refused` / `No connection could be made` hacia MySQL | MySQL apagado o puerto equivocado | Inicia el servicio de MySQL (`services.msc`) y revisa `MYSQL_PORT` |
| `no se pudo leer la versión del esquema (¿se aplicó 0004_v4.sql?)` o `el esquema de MySQL es … y el backend requiere 0004_v4` | Falta aplicar `0004_v4.sql`, o `MYSQL_DATABASE` apunta a otra base | Revisa el paso 3 y la comprobación de `schema_migraciones` |
| `Table '…' already exists` al correr `0003` | `pei_db` ya existía | No hace falta volver a crearla; continúa con el paso 4 |
| `/health` responde `degradado` | MongoDB apagado | `net start MongoDB` (como administrador) |
| `listen tcp :8080: bind: … only one usage of each socket address` | El puerto 8080 está ocupado (quizá otra copia de la API) | Cierra la otra terminal o cambia `SEI_HTTP_ADDR` (y avisa al frontend) |
| Acentos raros (`Ã©`) en los datos | Los scripts se ejecutaron sin UTF-8 | Vuelve a crear la base con `-Encoding UTF8` y `--default-character-set=utf8mb4` |
| El frontend dice que no puede conectar | La API no está corriendo, o el front no está en `http://localhost:5173` | Arranca la API (paso 5) y abre el front en esa dirección exacta |

---

## Notas para Linux y macOS

Los pasos son los mismos; cambian algunos comandos:

```bash
mysql -u root -p -P 3306 --default-character-set=utf8mb4 < db/mysql/0003_v3_base.sql
mysql -u root -p -P 3306 --default-character-set=utf8mb4 < db/mysql/0004_v4.sql
mongosh "mongodb://localhost:27017" db/mongo/init.js
cp .env.example .env
openssl rand -base64 48        # secreto para SEI_JWT_SECRET
go run ./cmd/sei-api
```

Más detalles de la API (rutas, permisos, auditoría y ejemplos) en [`backend/README.md`](backend/README.md)
y en Swagger (`http://localhost:8080/docs`).
