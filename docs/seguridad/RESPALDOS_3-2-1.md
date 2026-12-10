# Estrategia de respaldos 3-2-1 · PEI

Rúbrica: **Unidad I · Fundamentos de seguridad** (estrategia o scripts de respaldos 3-2-1).

## 1. Qué se respalda

| Origen | Contenido | Herramienta | Archivo en el respaldo |
|---|---|---|---|
| MySQL `pei_db` (fuente de verdad) | 28 tablas, 19 triggers, rutinas y eventos, incluida la tabla `bitacora` (auditoría) | `mysqldump --single-transaction` (copia consistente sin bloquear la API) | `pei_db_AAAAMMDD_HHMMSS.sql` |
| MongoDB `pei_docs` | Colección `audit_events` | `mongodump --gzip` | `pei_docs_….archive.gz` |
| Carpeta `backend/uploads` | Evidencias de los proyectos (PDF, imágenes, video, Office) | `Compress-Archive` | `evidencias_….zip` |
| Integridad | SHA-256 de cada archivo | `Get-FileHash` | `SHA256SUMS.txt` |

**No se respaldan** el `.env` ni los certificados, porque son secretos. Se guardan aparte, en un gestor de contraseñas del equipo.

MongoDB es un respaldo de segundo nivel: si se pierde, `go run ./cmd/sei-api audit replay` reconstruye `audit_events` desde la tabla `bitacora` de MySQL (patrón *outbox*, `internal/audit`).

## 2. Regla 3-2-1 aplicada a PEI

| Regla | Cómo se cumple | Parámetro de `respaldo.ps1` |
|---|---|---|
| **3** copias | 1) la base en uso, 2) la copia local, 3) la copia en otro disco y la de la nube | — |
| **2** medios distintos | Disco interno del equipo + **USB o disco externo** | `-Destino` (por defecto `%USERPROFILE%\PEI_respaldos`) y `-DestinoSecundario E:\PEI_respaldos` |
| **1** copia fuera del sitio | Carpeta sincronizada con **OneDrive o Google Drive**, **cifrada con AES-256** antes de salir del equipo | `-DestinoNube "$env:OneDrive\PEI_respaldos"` |

| Medida | Valor |
|---|---|
| Frecuencia | Diaria a las 23:30 (Programador de tareas de Windows) y además **antes de cada migración o despliegue** |
| Retención | Los últimos 14 respaldos en cada destino (`-Conservar 14`) |
| RPO (pérdida máxima aceptada) | 24 horas |
| RTO (tiempo para restaurar) | Menos de 30 minutos (ver la prueba en la sección 5) |

## 3. Archivos implementados

| Archivo | Función |
|---|---|
| `backend/scripts/respaldo.ps1` | Hace el respaldo, calcula los SHA-256, copia a los 3 destinos, verifica cada copia, cifra la de la nube, aplica la retención y registra el resultado en `respaldos.log` |
| `backend/scripts/restaurar.ps1` | Descifra, verifica los hashes y restaura en `pei_db_restaurada` y `pei_docs_restaurada` (no toca los datos en uso); al final muestra conteos para comparar |
| `backend/db/mysql/usuario_respaldo_opcional.sql` | Usuario `pei_respaldo` de **solo lectura** (SELECT, SHOW VIEW, TRIGGER, EVENT, LOCK TABLES y SHOW_ROUTINE). La API usa `sei_app`, que no tiene esos permisos |
| `backend/.env.example` | Variables `SEI_BACKUP_MYSQL_USER`, `SEI_BACKUP_MYSQL_PASSWORD` y `SEI_BACKUP_PASSPHRASE` |

### Seguridad de los scripts

- La contraseña de MySQL se pasa a `mysqldump` en un archivo de opciones temporal (`--defaults-extra-file`) que se borra al terminar. No aparece en la línea de comandos ni en la lista de procesos.
- La copia de la nube **no sale sin cifrar**. Si 7-Zip no está instalado, el script se detiene, salvo que se use `-NubeSinCifrar` a propósito.
- La frase de cifrado (`SEI_BACKUP_PASSPHRASE`, de 16 caracteres o más) se guarda también fuera del equipo. **Sin ella, la copia cifrada no se puede abrir.**
- `restaurar.ps1` no sobrescribe `pei_db` sin `-SobrescribirProduccion` y sin que se escriba el nombre de la base para confirmar.

## 4. Puesta en marcha (una sola vez)

```powershell
# 1. Usuario de respaldo: edita la contraseña en el archivo y ejecútalo como root
mysql -u root -p -P 40343 < db\mysql\usuario_respaldo_opcional.sql

# 2. Agrega a backend\.env
#    SEI_BACKUP_MYSQL_USER=pei_respaldo
#    SEI_BACKUP_MYSQL_PASSWORD=...
#    SEI_BACKUP_PASSPHRASE=...

# 3. Herramientas: 7-Zip y, opcionalmente, MongoDB Database Tools
winget install 7zip.7zip
winget install MongoDB.DatabaseTools

# 4. Primer respaldo manual, desde Taltech_PEI\backend
.\scripts\respaldo.ps1 -DestinoSecundario E:\PEI_respaldos -DestinoNube "$env:OneDrive\PEI_respaldos"

# 5. Programarlo (PowerShell como administrador)
$a = New-ScheduledTaskAction -Execute 'powershell.exe' -Argument '-NoProfile -ExecutionPolicy Bypass -File "C:\Users\xidon\Documents\Taltech_PEI\backend\scripts\respaldo.ps1" -DestinoSecundario E:\PEI_respaldos -DestinoNube "C:\Users\xidon\OneDrive\PEI_respaldos"'
Register-ScheduledTask -TaskName 'PEI respaldo diario' -Action $a -Trigger (New-ScheduledTaskTrigger -Daily -At 23:30)
```

## 5. Prueba de restauración (mensual)

Un respaldo que nunca se restauró no está comprobado.

```powershell
.\scripts\restaurar.ps1 -Respaldo "$env:OneDrive\PEI_respaldos\PEI_AAAAMMDD_HHMMSS.7z"
```

Compara los conteos que imprime (usuarios, eventos, proyectos, evaluaciones, bitácora y triggers) con los de `pei_db`. Después borra las bases de prueba: `DROP DATABASE pei_db_restaurada;`.

| Fecha | Respaldo usado | Copia (local, USB o nube) | ¿Hashes OK? | Conteos iguales | Tiempo | Responsable |
|---|---|---|---|---|---|---|
| 2026-12-08 | `PEI_20261208_191108` | Nube (OneDrive, `.7z` cifrado con AES-256) | Sí | Sí: usuarios 9, eventos 2, proyectos 3, evaluaciones 3, bitácora 1065; 19 triggers | 2 s de importación (19:12:31 → 19:12:33) | Luis Felipe Cázarez Márquez |
| _(siguiente prueba)_ | | | | | | |

## 6. Evidencias para la bitácora

> 📸 **Evidencia 1:** salida de `respaldo.ps1` con «Copia 1… Copia 2 verificada… Copia 3 lista».
>
> 📸 **Evidencia 2:** el Explorador mostrando la carpeta `PEI_…` en el disco local y en la USB, y el `.7z` en OneDrive.
>
> 📸 **Evidencia 3:** al abrir el `.7z` con 7-Zip, la petición de contraseña (prueba de que está cifrado).
>
> 📸 **Evidencia 4:** contenido de `respaldos.log`.
>
> 📸 **Evidencia 5:** la tarea «PEI respaldo diario» en el Programador de tareas.
>
> 📸 **Evidencia 6:** salida de `restaurar.ps1` con los conteos, junto a los mismos conteos en `pei_db`.
>
> 🔗 **Enlace GitHub:** `backend/scripts/respaldo.ps1`.
