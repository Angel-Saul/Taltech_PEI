# Monitoreo continuo · PEI

Rúbrica: **Unidad IV · Análisis, defensa y reporteo** (mecanismo de monitoreo continuo: alertas, logs centralizados o métricas).

## 1. Qué se vigila y dónde está implementado

| Fuente | Qué contiene | Implementación |
|---|---|---|
| **Salud del servicio** `GET /health` | Estado global (`ok`, `degradado` o `error`), latencia de MySQL y MongoDB, eventos de auditoría pendientes (`outbox_auditoria`), versión y tiempo activo. Responde **503** si falla una dependencia crítica | `internal/health/health.go`, `internal/server/checks.go` |
| **Bitácora de auditoría centralizada** | Cada acción y cada intento de acceso, con usuario, IP, navegador y `request_id`, en MySQL (`bitacora`) y copiada a MongoDB (`audit_events`) | `internal/audit` (outbox y publicador) |
| **Log de la API** | Una línea por petición (método, ruta, estado, duración, IP, `request_id`): 4xx como `WARN` y 5xx o pánicos como `ERROR`. Con `SEI_LOG_FILE` se guarda **también en un archivo** | `internal/httpx/middleware.go` (`AccessLog`, `Recover`), `cmd/sei-api/main.go` |
| **Monitor con alertas** | Revisa las tres fuentes cada minuto y genera alertas | `backend/scripts/monitor.ps1` |

El `request_id` une las tres fuentes: aparece en la cabecera `X-Request-ID` de la respuesta, en el log y en `bitacora.contexto.request_id`. Con él se sigue una petición de punta a punta durante un incidente.

## 2. Reglas de alerta (`monitor.ps1`)

| # | Regla | Fuente | Severidad | Acción esperada (ver `RESPUESTA_INCIDENTES.md`) |
|---|---|---|---|---|
| 1 | La API no responde | `/health` | **CRÍTICA** | Guía G5: API caída |
| 2 | `/health` en `error` (MySQL caído) | `/health` | **CRÍTICA** | Guía G5 |
| 3 | `/health` en `degradado` (MongoDB caído u outbox atrasado) | `/health` | ALTA | Revisar MongoDB; la API sigue funcionando |
| 4 | 10 o más fallos de login desde una IP en 10 minutos | `bitacora` | ALTA | Guía G1: fuerza bruta |
| 5 | `cuenta_bloqueada` | `bitacora` | ALTA | Guía G1 |
| 6 | `refresh_reutilizado` (posible robo de sesión) | `bitacora` | ALTA | Guía G2: cuenta comprometida |
| 7 | `cambiar_permisos`, `cambiar_permisos_rol` | `bitacora` | ALTA | Confirmar con el administrador que fue intencional |
| 8 | `reabrir`, `descalificar`, `despublicar_resultados` | `bitacora` | MEDIA | Guía G3: calificaciones alteradas |
| 9 | `reiniciar_password`, `login_enlace_rechazado` | `bitacora` | MEDIA | Revisar quién y desde dónde |
| 10 | Eventos sin copiar a MongoDB por más de 5 minutos | `bitacora.publicado_en` | MEDIA | Revisar MongoDB; luego `sei-api audit replay` si hace falta |
| 11 | Líneas `ERROR` nuevas en el log (5xx o pánicos) | `SEI_LOG_FILE` | ALTA | Buscar el `request_id` en el log |
| 12 | `publicar_resultados`, `desactivar` | `bitacora` | INFO | Solo registro |

- **Umbral y ventana:** se ajustan con `-UmbralFallosIP` y `-VentanaMin`. En el evento, la red Wi-Fi puede hacer que muchos usuarios salgan con la misma IP; por eso el umbral por defecto es 10 y no 5.
- **Sin repeticiones:** una alerta con la misma clave (la misma IP o el mismo estado de salud) no se repite dentro de la ventana.
- **Solo eventos nuevos:** el monitor recuerda el último `id` de `bitacora` revisado (`logs/monitor_estado.json`). Las alertas de bitácora se emiten una sola vez.

**Canales de alerta:**

| Canal | Severidades | Configuración |
|---|---|---|
| Consola (con color) | Todas | — |
| `backend/logs/alertas.log`, una línea JSON por alerta (sirve para el reporte post-incidente) | Todas | — |
| Notificación de Windows | ALTA y CRÍTICA | Se desactiva con `-SinNotificacion` |
| Webhook de Teams, Slack o Discord | ALTA y CRÍTICA | `SEI_ALERT_WEBHOOK=<url>` en `backend\.env` |

**Seguridad del monitor:** usa el usuario de MySQL **de solo lectura** `pei_respaldo` (`SEI_BACKUP_MYSQL_USER`), así que el monitor no puede modificar datos. La contraseña va en un archivo temporal que se borra al terminar.

## 3. Puesta en marcha

1. Agrega a `backend\.env`:

   ```
   SEI_LOG_FORMAT=json
   SEI_LOG_FILE=logs/sei-api.log
   # SEI_ALERT_WEBHOOK=https://…   (opcional)
   ```

   La carpeta `logs/` está en `.gitignore`.

2. Reinicia la API (`go run ./cmd/sei-api`). El log de arranque muestra `archivo_log=logs/sei-api.log`.

3. En otra terminal, ejecuta el monitor:

   ```powershell
   cd $HOME\Documents\Taltech_PEI\backend
   .\scripts\monitor.ps1
   ```

4. Para el evento, prográmalo cada 5 minutos aunque nadie tenga la terminal abierta (PowerShell como administrador):

   ```powershell
   $a = New-ScheduledTaskAction -Execute 'powershell.exe' -Argument '-NoProfile -ExecutionPolicy Bypass -File "C:\Users\xidon\Documents\Taltech_PEI\backend\scripts\monitor.ps1" -UnaVez'
   $t = New-ScheduledTaskTrigger -Once -At (Get-Date) -RepetitionInterval (New-TimeSpan -Minutes 5)
   Register-ScheduledTask -TaskName 'PEI monitor' -Action $a -Trigger $t
   ```

## 4. Prueba del monitoreo (simulacro)

Con la API y el monitor corriendo, en una tercera terminal:

```powershell
.\scripts\monitor.ps1 -UmbralFallosIP 5        # en la terminal del monitor (más sensible para el simulacro)
.\scripts\pentest_owasp.ps1 -FuerzaBruta       # en otra terminal: ataca la API
```

Resultado esperado en el monitor, en el siguiente ciclo:

- `ALTA cuenta_bloqueada: Cuenta bloqueada por intentos fallidos · estudiante3@pei.demo desde 127.0.0.1 …`
- `ALTA fuerza_bruta: N intentos fallidos de inicio de sesión desde 127.0.0.1 contra M cuenta(s) en 10 min`
- Una notificación de Windows y nuevas líneas en `logs/alertas.log`.

Para la alerta CRÍTICA, detén la API con `Ctrl+C` y espera un ciclo: aparece `CRITICA api_caida`.

**Resultado del simulacro del 2026-12-08:**

| Hora | Alerta | Detalle |
|---|---|---|
| 20:59:29 | `ALTA cuenta_bloqueada` | `estudiante3@pei.demo` desde `::1`, bloqueada a las 20:57:34 |
| 20:59:29 | `ALTA fuerza_bruta` | 9 intentos fallidos desde `::1` contra 4 cuentas en 10 minutos |
| 21:00:58 | `CRITICA api_caida` | API detenida; en el siguiente ciclo (21:01:19), `salud=ok` |

En el mismo arranque, con `-RevisarUltimosMin 15`, también aparecieron alertas `refresh_reutilizado`, `cambiar_permisos`, `reabrir` y `publicar_resultados`. Las generaron las pruebas de integración de las 20:50 a 20:55, que ejercitan esos flujos a propósito. Eso confirma que cada regla se activa con su evento real.

## 5. Consultas de apoyo

```sql
-- Actividad por hora (últimas 24 h): picos inusuales
SELECT DATE_FORMAT(CONVERT_TZ(creado_en,'+00:00','-06:00'),'%Y-%m-%d %H:00') AS hora,
       SUM(accion='login') AS logins, SUM(accion IN ('login_fallido','cuenta_bloqueada','login_bloqueado')) AS fallidos,
       COUNT(*) AS eventos
FROM bitacora WHERE creado_en >= UTC_TIMESTAMP() - INTERVAL 1 DAY GROUP BY hora ORDER BY hora;
```

```powershell
# Errores del log de la API con su request_id
Select-String -Path .\logs\sei-api.log -Pattern '"level":"ERROR"' | Select-Object -Last 20
# Alertas del día
Get-Content .\logs\alertas.log | ConvertFrom-Json | Where-Object fecha -like "$(Get-Date -Format yyyy-MM-dd)*" | Format-Table fecha, severidad, tipo, mensaje
```

## 6. Evidencias para la bitácora

> 📸 **Evidencia 1:** la terminal del monitor con ciclos normales (`salud=ok, eventos nuevos=…, alertas=0`).
>
> 📸 **Evidencia 2:** el simulacro: el monitor mostrando `cuenta_bloqueada` y `fuerza_bruta` tras `pentest_owasp.ps1 -FuerzaBruta`.
>
> 📸 **Evidencia 3:** la notificación de Windows de la alerta.
>
> 📸 **Evidencia 4:** `CRITICA api_caida` al detener la API.
>
> 📸 **Evidencia 5:** el contenido de `logs/alertas.log` y de `logs/sei-api.log` (líneas JSON).
>
> 📸 **Evidencia 6:** `GET /health` en el navegador con el detalle de las dependencias.
>
> 🔗 **Enlace GitHub:** `backend/scripts/monitor.ps1`.
