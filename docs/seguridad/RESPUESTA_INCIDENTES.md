# Plan de respuesta a incidentes · PEI

Rúbrica: **Unidad IV · Análisis, defensa y reporteo** (estrategia o plan de respuesta a incidentes adaptado al sistema).

| Dato | Valor |
|---|---|
| Sistema | PEI · API `sei-api` (Go, :8080), MySQL `pei_db`, MongoDB `pei_docs`, frontend Vue, equipo servidor Windows 11 |
| Marco | NIST SP 800-61 r2: preparación → detección y análisis → contención, erradicación y recuperación → actividad post-incidente |
| Versión | 1.0 · 2026-12-08 |
| Relacionado | `ANALISIS_RIESGOS.md`, `MONITOREO.md`, `RESPALDOS_3-2-1.md`, `REPORTE_POST_INCIDENTE.md` |

## 1. Qué es un incidente en PEI

Es un evento que compromete, o podría comprometer, la **confidencialidad** de los datos personales, la **integridad** de evaluaciones y resultados, o la **disponibilidad** de la plataforma durante un evento.

Ejemplos: una alerta ALTA o CRÍTICA de `monitor.ps1`, un `refresh_reutilizado`, calificaciones cambiadas sin explicación, el `.env` publicado por error, la API caída el día de la evaluación, o la pérdida de datos.

## 2. Equipo de respuesta (TALTECH)

| Rol | Responsable | Funciones |
|---|---|---|
| **Coordinador del incidente** | Por definir | Declara el incidente, asigna tareas, decide la contención y lleva la línea de tiempo |
| **Responsable técnico (backend y BD)** | Luis Felipe Cázarez Márquez | Analiza la bitácora y los logs, aplica la contención técnica, restaura respaldos y corrige el código |
| **Responsable de frontend** | Por definir | Revisa la interfaz y los flujos afectados y publica avisos en la app |
| **Enlace institucional** | Por definir (docente o coordinador de la UTXJ) | Comunica a los organizadores del evento, a los estudiantes y a los evaluadores; decide si se pausa la evaluación |
| **Escriba** | Por definir | Registra cada acción con hora en el reporte (`REPORTE_POST_INCIDENTE.md`) |

| Contacto | Medio |
|---|---|
| Equipo | Por definir (grupo de WhatsApp o Teams) |
| Administrador · Luis Felipe Cázarez Márquez | 240343@utxicotepec.edu.mx |
| Organizador del evento | Por definir |
| Soporte de TI de la UTXJ | Por definir |

## 3. Clasificación y tiempos

| Severidad | Criterio | Ejemplos en PEI | Atender en | Avisar a |
|---|---|---|---|---|
| **S1 · Crítica** | Datos expuestos o alterados, o servicio caído durante un evento | `SEI_JWT_SECRET` o `.env` filtrados; calificaciones alteradas; ransomware; API o MySQL caídos en el evento | **15 min** | Todo el equipo + enlace institucional |
| **S2 · Alta** | Ataque en curso o cuenta comprometida, sin daño confirmado | Fuerza bruta sostenida; `refresh_reutilizado`; permisos cambiados sin autorización | **1 h** | Coordinador + responsable técnico |
| **S3 · Media** | Anomalía que requiere revisión | Reapertura de una evaluación sin motivo claro; MongoDB caído (la API sigue); errores 5xx aislados | **1 día hábil** | Responsable técnico |
| **S4 · Baja** | Evento informativo | Cuenta bloqueada una vez por error del usuario; CVE no alcanzable | Revisión semanal | — |

## 4. Fases

### 4.1 Preparación (ya implementada)

| Elemento | Dónde |
|---|---|
| Monitoreo con alertas | `backend/scripts/monitor.ps1` (`MONITOREO.md`) |
| Auditoría completa e inalterable desde la API | `bitacora` (MySQL) + `audit_events` (MongoDB) |
| Log de la API en archivo | `SEI_LOG_FILE=logs/sei-api.log` |
| Respaldos 3-2-1 probados | `scripts/respaldo.ps1` y `restaurar.ps1` |
| Revisión de vulnerabilidades | `scripts/auditar_dependencias.ps1` |
| Pruebas de ataque | `scripts/pentest_owasp.ps1` |
| Controles automáticos | Bloqueo de cuentas, límite por IP, revocación de sesiones ante un refresh reutilizado |

Antes de cada evento:

- [ ] Respaldo completo con las 3 copias.
- [ ] Revisión de CVE.
- [ ] Monitor programado.
- [ ] **No correr las pruebas de integración contra la base del evento:** crean y borran datos de prueba y disparan alertas (reaperturas, `refresh_reutilizado`, cambios de permisos).
- [ ] HTTPS activo.
- [x] La API usa `sei_app` y no `root` (2026-12-08).
- [ ] Contactos actualizados.

### 4.2 Detección y análisis

1. **Fuente de la alerta:** `monitor.ps1` (consola, notificación o webhook), `logs/alertas.log`, el reporte de un usuario o `/health`.
2. **Confirmar** que es real y no un falso positivo, con las consultas de la sección 6.
3. **Clasificar** con la tabla de severidad y **declarar el incidente**: número `INC-AAAA-NNN`, hora de inicio y coordinador.
4. **Preservar evidencia antes de cambiar nada:**

   ```powershell
   $inc = 'INC-2026-001'; $d = "$HOME\PEI_incidentes\$inc"; New-Item -ItemType Directory -Force $d | Out-Null
   Copy-Item .\logs\sei-api.log, .\logs\alertas.log $d
   .\scripts\respaldo.ps1 -Destino $d          # copia de la base TAL COMO ESTÁ (con la bitácora)
   Get-FileHash "$d\*" -Recurse | Out-File "$d\hashes.txt"
   ```

5. **Delimitar el alcance:** qué usuarios, IPs, eventos y proyectos, y desde cuándo. La bitácora tiene usuario, IP, `request_id` y el antes y después de cada cambio.

### 4.3 Contención

| Medida | Cómo | Efecto |
|---|---|---|
| Cerrar las sesiones de una cuenta | Swagger o la app como admin: `POST /api/v1/usuarios/{id}/password-temporal` (genera contraseña temporal y **revoca sus refresh tokens**) o `PATCH /api/v1/usuarios/{id}/estado` `{"activo":false}` | La cuenta no puede renovar la sesión; el access token vigente dura hasta 1 hora |
| Cortar **todas** las sesiones de inmediato | Cambiar `SEI_JWT_SECRET` en el `.env` y reiniciar la API; además `UPDATE tokens_refresh SET revocado = 1 WHERE revocado = 0;` | Invalida todos los access tokens y refresh tokens; todos vuelven a iniciar sesión |
| Bloquear una IP atacante | `New-NetFirewallRule -DisplayName "PEI bloqueo $ip" -Direction Inbound -RemoteAddress $ip -Action Block` | El firewall de Windows descarta su tráfico |
| Endurecer el límite temporalmente | `SEI_LOGIN_RATE_PER_MINUTE=5` y reiniciar | Menos intentos por IP |
| Revocar un enlace de evaluador | `DELETE /api/v1/enlaces/{id}` | El QR o enlace deja de funcionar |
| Congelar resultados | `POST /api/v1/eventos/{id}/resultados/despublicar` | Retira los resultados públicos mientras se investiga |
| Aislar el equipo (ransomware) | Desconectar la red; **no apagar** hasta copiar la evidencia | Evita que se cifren las copias en red, como OneDrive |

### 4.4 Erradicación

- Eliminar la causa: corregir el código con un commit `fix:`, actualizar la dependencia vulnerable, retirar el secreto filtrado del repositorio y rotarlo, o quitar los permisos indebidos.
- Verificar con `pentest_owasp.ps1`, `auditar_dependencias.ps1` y `go test ./...`.

### 4.5 Recuperación

- Restaurar datos si hace falta: `restaurar.ps1`, primero en `pei_db_restaurada`; se comparan los conteos y la bitácora, y luego se reemplaza con `-SobrescribirProduccion`.
- Reconstruir la copia en MongoDB: `go run ./cmd/sei-api audit replay`.
- Reactivar cuentas y volver a publicar resultados después de validarlos con el enlace institucional.
- Vigilancia reforzada durante 48 horas: `monitor.ps1 -UmbralFallosIP 5`.

### 4.6 Post-incidente

- En los **5 días hábiles** siguientes, llenar `REPORTE_POST_INCIDENTE.md` (línea de tiempo, causa raíz, impacto y lecciones).
- Actualizar `ANALISIS_RIESGOS.md` y `BITACORA_PARCHES.md`.
- Agregar una regla al monitor o una prueba al pentest para que el mismo incidente se detecte antes.

## 5. Guías específicas (playbooks)

### G1 · Fuerza bruta o *credential stuffing* (S2)

- **Señales:** alertas `fuerza_bruta` o `cuenta_bloqueada`; muchos `login_fallido` desde una IP.
- **Pasos:**
  1. Consulta 6.1: qué IP, cuántos correos distintos y si hubo algún `login` exitoso desde esa IP después de los fallos.
  2. **Si no hubo login exitoso:** el ataque se contuvo solo (bloqueo de 15 minutos y límite por IP). Se bloquea la IP en el firewall si persiste. S4 si no se repite.
  3. **Si hubo login exitoso desde la IP atacante:** tratar como **G2** para esa cuenta.
  4. Avisar a los dueños de las cuentas atacadas y sugerirles cambiar la contraseña.

### G2 · Cuenta comprometida o robo de sesión (S2, o S1 si es administrador o coordinador)

- **Señales:** `refresh_reutilizado`; un usuario reporta acciones que no hizo; login desde una IP o un navegador inusual.
- **Pasos:**
  1. Contener: `POST /usuarios/{id}/password-temporal`. Si es administrador, además rotar `SEI_JWT_SECRET`.
  2. Consulta 6.2: todo lo que hizo esa cuenta desde la primera señal.
  3. Revertir los cambios con los valores `antes` de la bitácora: reabrir evaluaciones con motivo, restaurar permisos o volver a cargar datos.
  4. Entregar la contraseña temporal al usuario por un canal verificado (en persona); al entrar, el sistema le obliga a cambiarla.

### G3 · Calificaciones o resultados alterados (S1)

- **Señales:** alertas `reabrir`, `descalificar` o `despublicar_resultados` no esperadas; un evaluador desconoce un puntaje.
- **Pasos:**
  1. `POST /eventos/{id}/resultados/despublicar` si ya estaban publicados.
  2. Consulta 6.3: historial de las evaluaciones del proyecto (`GET /api/v1/proyectos/{id}/historial` o la bitácora), con quién, cuándo, desde qué IP y el antes y después de cada criterio.
  3. Si el cambio no fue legítimo: G2 para la cuenta que lo hizo; corregir con `POST /evaluaciones/{id}/reabrir` (motivo: «Incidente INC-…») y recapturar con el evaluador.
  4. Volver a publicar después de que el enlace institucional valide el ranking.

### G4 · Secreto filtrado: `.env`, `SEI_JWT_SECRET` o contraseñas de BD o SMTP (S1)

- **Señales:** el `.env` aparece en GitHub, en una captura compartida o en un chat.
- **Pasos:**
  1. Rotar de inmediato:
     - Un nuevo `SEI_JWT_SECRET` (`$b = New-Object byte[] 48; [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($b); [Convert]::ToBase64String($b)`).
     - Nuevas contraseñas de `sei_app` y `pei_respaldo` (`ALTER USER … IDENTIFIED BY …`).
     - La contraseña SMTP.
  2. Revocar todos los refresh tokens y reiniciar la API.
  3. Si se subió a Git: borrar el archivo, reescribir el historial (`git filter-repo --path backend/.env --invert-paths`) y hacer `push --force` coordinado con el equipo. **El secreto se considera comprometido aunque se borre.**
  4. Revisar la bitácora desde la hora de la filtración por accesos inusuales (consulta 6.1).

### G5 · API o base de datos caídas durante el evento (S1 en evento, S3 fuera)

- **Señales:** `CRITICA api_caida` o `salud=error`.
- **Pasos:**
  1. `GET /health` para ver qué dependencia falla. Revisar `Get-Service *mysql*` y `Get-Service MongoDB`.
  2. Reiniciar el servicio caído y luego la API. Revisar el final de `logs/sei-api.log`.
  3. Si es MongoDB: la API sigue funcionando y la auditoría se acumula en MySQL (`degradado`); al volver, el publicador la copia sola.
  4. Si hay corrupción de datos: G6.
  5. Avisar a los evaluadores (por el enlace institucional) que las evaluaciones en proceso se conservan: se guardan en MySQL.

### G6 · Ransomware o pérdida de datos (S1)

- **Pasos:**
  1. Aislar el equipo de la red.
  2. Preservar evidencia: no pagar, no borrar.
  3. En un equipo limpio, instalar PEI (`Recursos/INSTALACION.md`) y restaurar desde la **copia cifrada de OneDrive** o desde la USB, con `restaurar.ps1`. Se verifican los SHA-256.
  4. Comparar los conteos y la última fecha de la bitácora restaurada para conocer la pérdida (RPO: 24 h).
  5. Reconstruir MongoDB con `audit replay`.
  6. Reformatear el equipo afectado antes de reutilizarlo.

### G7 · Vulnerabilidad crítica en una dependencia (S2 o S3)

- **Pasos:**
  1. `auditar_dependencias.ps1`.
  2. Si es alcanzable o está en producción: actualizar en 48 horas (procedimiento de `BITACORA_PARCHES.md`).
  3. Probar y registrar.

## 6. Consultas de análisis

```sql
-- 6.1 Actividad de autenticación por IP en un intervalo (ajusta las fechas, en UTC)
SELECT ip, accion, COUNT(*) AS n, MIN(creado_en) AS desde, MAX(creado_en) AS hasta,
       GROUP_CONCAT(DISTINCT COALESCE(JSON_UNQUOTE(JSON_EXTRACT(contexto,'$.actor.email')),
                                      JSON_UNQUOTE(JSON_EXTRACT(contexto,'$.email_intentado')))) AS cuentas
FROM bitacora
WHERE categoria = 'autenticacion' AND creado_en BETWEEN '2026-12-09 02:00:00' AND '2026-12-09 03:00:00'
GROUP BY ip, accion ORDER BY ip, n DESC;

-- 6.2 Todo lo que hizo un usuario desde una fecha
SELECT id, CONVERT_TZ(creado_en,'+00:00','-06:00') AS fecha, categoria, accion, entidad, entidad_id, ip,
       JSON_UNQUOTE(JSON_EXTRACT(contexto,'$.request_id')) AS request_id
FROM bitacora WHERE usuario_id = 7 AND creado_en >= '2026-12-09 00:00:00' ORDER BY id;

-- 6.3 Historial de las evaluaciones de un proyecto, con valores antes y después
SELECT b.id, CONVERT_TZ(b.creado_en,'+00:00','-06:00') AS fecha, b.accion, b.usuario_id, b.ip,
       b.valores_anteriores, b.valores_nuevos
FROM bitacora b
WHERE (b.entidad = 'proyectos' AND b.entidad_id = 12)
   OR (b.entidad = 'evaluaciones' AND b.entidad_id IN (SELECT id FROM evaluaciones WHERE proyecto_id = 12))
ORDER BY b.id;
```

## 7. Comunicación (plantilla)

> **Asunto:** [PEI] Aviso de incidente INC-2026-___ · _(breve)_
>
> Detectamos _(qué)_ el _(fecha y hora)_. Afecta a _(quién o qué)_. Ya _(contención aplicada)_. **No** se requiere acción de su parte / Por favor _(acción: cambiar su contraseña, volver a iniciar sesión…)_.
> Próxima actualización: _(hora)_. Contacto: _(responsable)_.

No se publican detalles técnicos del ataque (IPs, consultas ni fallas) fuera del equipo hasta cerrar el incidente.

## 8. Simulacros

| Fecha | Escenario | Herramienta | Resultado | Reporte |
|---|---|---|---|---|
| 2026-12-08 | Ataque automatizado OWASP (inyección SQL, XSS, CSRF, JWT, IDOR) | `pentest_owasp.ps1` | Antes de la CSP: 3 hallazgos. Después: 0 | `REPORTE_POST_INCIDENTE.md` (INC-2026-001) |
| 2026-12-08 20:57–21:01 | Fuerza bruta + detección del monitor + caída de la API | `pentest_owasp.ps1 -FuerzaBruta` + `monitor.ps1 -UmbralFallosIP 5 -Intervalo 20` | ✅ `ALTA cuenta_bloqueada` (estudiante3, desde `::1`), `ALTA fuerza_bruta` (9 intentos contra 4 cuentas); al detener la API, `CRITICA api_caida` en el primer ciclo y `salud=ok` al reiniciarla | `backend/logs/alertas.log` |
| _(antes del evento)_ | Pérdida del equipo: restaurar desde OneDrive en otro equipo | `restaurar.ps1` | | |

## 9. Evidencias para la bitácora

> 📸 **Evidencia 1:** la tabla del equipo de respuesta con los nombres llenos.
>
> 📸 **Evidencia 2:** un simulacro: la alerta del monitor, la consulta 6.1 con la IP atacante y la contención aplicada (por ejemplo, la regla del firewall).
>
> 🔗 **Enlace GitHub:** `docs/seguridad/RESPUESTA_INCIDENTES.md`.
