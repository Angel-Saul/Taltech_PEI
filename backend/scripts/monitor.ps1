<#
.SYNOPSIS
  Monitoreo continuo de PEI: salud de la API, eventos de seguridad de la bitácora y
  errores del log. Genera alertas en consola, en logs\alertas.log, en una notificación
  de Windows y, opcionalmente, en un webhook (Teams, Slack o Discord).

.DESCRIPTION
  Cada ciclo (por defecto cada 60 s):
    1. GET /health           → API caída (CRÍTICA), estado "error" (CRÍTICA), "degradado" (ALTA).
    2. Bitácora (MySQL)      → eventos nuevos de seguridad: cuenta_bloqueada, refresh_reutilizado,
                               cambios de permisos, reaperturas de evaluaciones, publicación de
                               resultados… (solo los nuevos desde el último ciclo, por id).
    3. Fuerza bruta por IP   → N o más fallos de login desde una IP en la ventana (ALTA).
    4. Outbox de auditoría   → eventos sin copiar a MongoDB por más de 5 minutos (MEDIA).
    5. Log de la API         → líneas nuevas con nivel ERROR (respuestas 5xx o pánicos) en
                               SEI_LOG_FILE (ALTA).

  Lee MySQL con el usuario de solo lectura SEI_BACKUP_MYSQL_USER (o MYSQL_USER) del .env.
  La contraseña va en un archivo temporal que se borra al salir; nunca en la línea de comandos.
  Documentación: docs/seguridad/MONITOREO.md

.EXAMPLE
  .\scripts\monitor.ps1                      # vigila hasta Ctrl+C
  .\scripts\monitor.ps1 -UnaVez              # un solo ciclo (para el Programador de tareas)
  .\scripts\monitor.ps1 -UmbralFallosIP 5    # más sensible (simulacros)
#>
[CmdletBinding()]
param(
    [string]$Base = 'http://localhost:8080',
    [ValidateRange(10, 3600)][int]$Intervalo = 60,
    [switch]$UnaVez,
    [ValidateRange(1, 1000)][int]$UmbralFallosIP = 10,
    [ValidateRange(1, 1440)][int]$VentanaMin = 10,
    # En la primera ejecución (sin logs\monitor_estado.json), revisa también los eventos de los
    # últimos N minutos en lugar de empezar desde ahora (útil después de un simulacro).
    [ValidateRange(0, 1440)][int]$RevisarUltimosMin = 0,
    [string]$EnvFile = (Join-Path $PSScriptRoot '..\.env'),
    [string]$Carpeta = (Join-Path $PSScriptRoot '..\logs'),
    [string]$MySql,
    [switch]$SinNotificacion
)

$ErrorActionPreference = 'Stop'
$backend = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
New-Item -ItemType Directory -Force -Path $Carpeta | Out-Null
$alertasLog = Join-Path $Carpeta 'alertas.log'
$estadoPath = Join-Path $Carpeta 'monitor_estado.json'
$utf8 = New-Object Text.UTF8Encoding $false

# ------------------------------------------------------------------ Utilidades
function Read-DotEnv([string]$path) {
    $vars = @{}
    if (-not (Test-Path -LiteralPath $path)) { return $vars }
    foreach ($line in [IO.File]::ReadAllLines((Resolve-Path -LiteralPath $path).Path)) {
        $t = $line.TrimStart([char]0xFEFF).Trim()
        if ($t -eq '' -or $t.StartsWith('#')) { continue }
        if ($t.StartsWith('export ')) { $t = $t.Substring(7) }
        $i = $t.IndexOf('='); if ($i -lt 1) { continue }
        $k = $t.Substring(0, $i).Trim(); $v = $t.Substring($i + 1).Trim()
        if ($v.Length -ge 2 -and $v.StartsWith('"') -and $v.EndsWith('"')) { $v = $v.Substring(1, $v.Length - 2).Replace('\"', '"').Replace('\\', '\') }
        elseif ($v.Length -ge 2 -and $v.StartsWith("'") -and $v.EndsWith("'")) { $v = $v.Substring(1, $v.Length - 2) }
        else { $c = $v.IndexOf(' #'); if ($c -ge 0) { $v = $v.Substring(0, $c).Trim() } }
        $vars[$k] = $v
    }
    return $vars
}
$envVars = Read-DotEnv $EnvFile
function Get-Var([string]$k, [string]$def) { if ($envVars.ContainsKey($k) -and $envVars[$k]) { return $envVars[$k] } return $def }
$webhook = if ($env:SEI_ALERT_WEBHOOK) { $env:SEI_ALERT_WEBHOOK } else { Get-Var 'SEI_ALERT_WEBHOOK' '' }

function Read-Estado {
    if (Test-Path -LiteralPath $estadoPath) {
        try {
            $o = [IO.File]::ReadAllText($estadoPath) | ConvertFrom-Json
            $al = @{}; if ($o.alertadas) { $o.alertadas.PSObject.Properties | ForEach-Object { $al[$_.Name] = [datetime]$_.Value } }
            return @{ ultimo_id = [int64]$o.ultimo_id; log_offset = [int64]$o.log_offset; alertadas = $al }
        } catch { }
    }
    return @{ ultimo_id = -1; log_offset = -1; alertadas = @{} }
}
function Save-Estado($e) {
    $al = @{}; foreach ($k in $e.alertadas.Keys) { $al[$k] = $e.alertadas[$k].ToString('o') }
    [IO.File]::WriteAllText($estadoPath, (@{ ultimo_id = $e.ultimo_id; log_offset = $e.log_offset; alertadas = $al } | ConvertTo-Json -Compress), $utf8)
}

Add-Type -AssemblyName System.Net.Http
$http = New-Object System.Net.Http.HttpClient
$http.Timeout = [TimeSpan]::FromSeconds(10)

$notifier = $null
function Send-Notificacion([string]$titulo, [string]$texto) {
    if ($SinNotificacion) { return }
    try {
        if (-not $script:notifier) {
            Add-Type -AssemblyName System.Windows.Forms, System.Drawing
            $script:notifier = New-Object System.Windows.Forms.NotifyIcon
            $script:notifier.Icon = [System.Drawing.SystemIcons]::Warning
            $script:notifier.Visible = $true
        }
        $script:notifier.ShowBalloonTip(10000, $titulo, $texto, [System.Windows.Forms.ToolTipIcon]::Warning)
    } catch { }
}

# Registra una alerta. Con $Clave, no repite la misma alerta antes de $VentanaMin minutos.
function Add-Alerta([string]$Severidad, [string]$Tipo, [string]$Mensaje, $Detalle = $null, [string]$Clave = '') {
    if ($Clave) {
        if ($estado.alertadas.ContainsKey($Clave) -and ((Get-Date) - $estado.alertadas[$Clave]).TotalMinutes -lt $VentanaMin) { return }
        $estado.alertadas[$Clave] = Get-Date
    }
    $script:alertasCiclo++
    $linea = [ordered]@{ fecha = (Get-Date).ToString('yyyy-MM-dd HH:mm:ss'); severidad = $Severidad; tipo = $Tipo; mensaje = $Mensaje; detalle = $Detalle }
    [IO.File]::AppendAllText($alertasLog, (($linea | ConvertTo-Json -Compress -Depth 4) + "`r`n"), $utf8)
    $color = @{ CRITICA = 'Red'; ALTA = 'Magenta'; MEDIA = 'Yellow'; INFO = 'Cyan' }[$Severidad]
    Write-Host ("[{0}] {1,-7} {2}: {3}" -f $linea.fecha.Substring(11), $Severidad, $Tipo, $Mensaje) -ForegroundColor $color
    if ($Severidad -in 'CRITICA', 'ALTA') {
        Send-Notificacion "PEI · $Severidad · $Tipo" $Mensaje
        if ($webhook) {
            $txt = "PEI · $Severidad · ${Tipo}: $Mensaje"
            try { Invoke-RestMethod -Uri $webhook -Method Post -ContentType 'application/json; charset=utf-8' -Body ([Text.Encoding]::UTF8.GetBytes((@{ text = $txt; content = $txt } | ConvertTo-Json -Compress))) | Out-Null }
            catch { Write-Warning "No se pudo enviar al webhook: $($_.Exception.Message)" }
        }
    }
}

# ------------------------------------------------------------------ MySQL (solo lectura)
$mysqlExe = $MySql
if (-not $mysqlExe) {
    $cmd = Get-Command mysql -ErrorAction SilentlyContinue
    $mysqlExe = if ($cmd) { $cmd.Source } else { (Get-ChildItem 'C:\Program Files\MySQL\MySQL Server *\bin\mysql.exe' -ErrorAction SilentlyContinue | Sort-Object FullName | Select-Object -Last 1).FullName }
}
$db = Get-Var 'MYSQL_DATABASE' 'pei_db'
if ($envVars.ContainsKey('SEI_BACKUP_MYSQL_USER') -and $envVars['SEI_BACKUP_MYSQL_USER']) { $dbUser = $envVars['SEI_BACKUP_MYSQL_USER']; $dbPass = Get-Var 'SEI_BACKUP_MYSQL_PASSWORD' '' }
else { $dbUser = Get-Var 'MYSQL_USER' ''; $dbPass = Get-Var 'MYSQL_PASSWORD' '' }
$cnf = $null
if ($mysqlExe -and $dbUser) {
    $cnf = Join-Path $env:TEMP ("pei_mon_{0}.cnf" -f [guid]::NewGuid().ToString('N'))
    $esc = $dbPass.Replace('\', '\\').Replace('"', '\"')
    [IO.File]::WriteAllLines($cnf, [string[]]@('[client]', "user=$dbUser", "password=`"$esc`"", "host=$(Get-Var 'MYSQL_HOST' '127.0.0.1')", "port=$(Get-Var 'MYSQL_PORT' '3306')"), $utf8)
} else {
    Write-Warning 'Sin mysql.exe o sin usuario en el .env: se omiten las comprobaciones de la bitácora.'
}
function Invoke-Sql([string]$sql) {
    $prev = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
    $out = & $mysqlExe "--defaults-extra-file=$cnf" --batch --skip-column-names --default-character-set=utf8mb4 -e $sql $db 2>&1
    $code = $LASTEXITCODE; $ErrorActionPreference = $prev
    if ($code -ne 0) { throw "MySQL: $($out -join ' ')" }
    # Siempre una lista de filas, y cada fila un arreglo de columnas (aunque sea una sola fila
    # de una sola columna: sin esto PowerShell "desarma" el arreglo y [0][0] sería un carácter).
    $filas = New-Object System.Collections.Generic.List[object]
    foreach ($l in $out) { if ($l -is [string] -and $l -ne '') { $filas.Add([string[]]($l -split "`t")) } }
    return , $filas.ToArray()
}

# Acciones de la bitácora que se vigilan y su severidad.
$vigiladas = [ordered]@{
    refresh_reutilizado    = @('ALTA', 'Reutilizaron un refresh token: posible robo de sesión; se cerraron todas las sesiones del usuario')
    cuenta_bloqueada       = @('ALTA', 'Cuenta bloqueada por intentos fallidos')
    cambiar_permisos       = @('ALTA', 'Cambiaron los permisos extra de un usuario')
    cambiar_permisos_rol   = @('ALTA', 'Cambiaron los permisos de un rol')
    login_enlace_rechazado = @('MEDIA', 'Intento de acceso con un enlace de evaluador inválido o vencido')
    reiniciar_password     = @('MEDIA', 'Un administrador reinició una contraseña')
    reabrir                = @('MEDIA', 'Se reabrió una evaluación completada')
    descalificar           = @('MEDIA', 'Un proyecto perdió su puntaje final')
    despublicar_resultados = @('MEDIA', 'Se despublicaron los resultados de un evento')
    publicar_resultados    = @('INFO', 'Se publicaron los resultados de un evento')
    desactivar             = @('INFO', 'Se desactivó un usuario o un catálogo')
}

# ------------------------------------------------------------------ Ciclo
function Invoke-Ciclo {
    $script:alertasCiclo = 0
    $resumen = @()

    # 1. Salud de la API
    # HttpClient no lanza error con 503, así se lee el detalle de /health (PowerShell 5.1 y 7).
    $h = $null
    try {
        $resp = $http.GetAsync("$Base/health").GetAwaiter().GetResult()
        $h = $resp.Content.ReadAsStringAsync().GetAwaiter().GetResult() | ConvertFrom-Json
        $resumen += "salud=$($h.estado)"
    } catch {
        $err = if ($_.Exception.InnerException) { $_.Exception.InnerException.Message } else { $_.Exception.Message }
        Add-Alerta 'CRITICA' 'api_caida' "La API no responde en $Base/health" $err 'salud:caida'
        $resumen += 'salud=SIN RESPUESTA'
    }
    if ($h -and $h.estado -ne 'ok') {
        $mal = @($h.dependencias.PSObject.Properties | Where-Object { $_.Value.estado -ne 'ok' } | ForEach-Object { "$($_.Name): $($_.Value.error)" })
        $sev = if ($h.estado -eq 'error') { 'CRITICA' } else { 'ALTA' }
        Add-Alerta $sev 'salud' "La API está en estado '$($h.estado)'" ($mal -join '; ') "salud:$($h.estado)"
    }

    # 2-4. Bitácora
    if ($cnf) {
        try {
            $max = [int64]((Invoke-Sql 'SELECT IFNULL(MAX(id),0) FROM bitacora')[0][0])
            if ($estado.ultimo_id -lt 0) {
                $estado.ultimo_id = $max
                if ($RevisarUltimosMin -gt 0) {
                    $estado.ultimo_id = [int64]((Invoke-Sql "SELECT IFNULL(MAX(id),0) FROM bitacora WHERE creado_en < UTC_TIMESTAMP() - INTERVAL $RevisarUltimosMin MINUTE")[0][0])
                }
                Write-Host "Primera ejecución: se vigilan los eventos con id mayor que $($estado.ultimo_id) (último: $max)."
            }
            $lista = ($vigiladas.Keys | ForEach-Object { "'$_'" }) -join ','
            $filas = Invoke-Sql @"
SELECT id, DATE_FORMAT(CONVERT_TZ(creado_en,'+00:00','-06:00'),'%Y-%m-%d %H:%i:%s'), accion, IFNULL(ip,''),
       IFNULL(JSON_UNQUOTE(JSON_EXTRACT(contexto,'$.actor.email')), IFNULL(CONCAT('usuario ', usuario_id), '')), entidad, IFNULL(entidad_id,'')
FROM bitacora WHERE id > $($estado.ultimo_id) AND id <= $max AND accion IN ($lista) ORDER BY id LIMIT 500
"@
            foreach ($f in $filas) {
                $v = $vigiladas[$f[2]]
                Add-Alerta $v[0] $f[2] "$($v[1]) · $($f[4]) desde $($f[3]) ($($f[5]) #$($f[6]), $($f[1]))" @{ bitacora_id = [int64]$f[0]; fecha = $f[1]; ip = $f[3]; usuario = $f[4] }
            }
            $resumen += "eventos nuevos=$($max - $estado.ultimo_id)"
            $estado.ultimo_id = $max

            $ips = Invoke-Sql @"
SELECT IFNULL(ip,'?'), COUNT(*), COUNT(DISTINCT IFNULL(usuario_id, JSON_EXTRACT(contexto,'$.email_intentado')))
FROM bitacora WHERE accion IN ('login_fallido','cuenta_bloqueada','login_bloqueado')
  AND creado_en >= UTC_TIMESTAMP() - INTERVAL $VentanaMin MINUTE
GROUP BY ip HAVING COUNT(*) >= $UmbralFallosIP
"@
            foreach ($f in $ips) {
                Add-Alerta 'ALTA' 'fuerza_bruta' "$($f[1]) intentos fallidos de inicio de sesión desde $($f[0]) contra $($f[2]) cuenta(s) en $VentanaMin min" @{ ip = $f[0]; intentos = [int]$f[1]; cuentas = [int]$f[2] } "fb:$($f[0])"
            }

            $pend = [int]((Invoke-Sql 'SELECT COUNT(*) FROM bitacora WHERE publicado_en IS NULL AND creado_en < UTC_TIMESTAMP() - INTERVAL 5 MINUTE')[0][0])
            if ($pend -gt 0) { Add-Alerta 'MEDIA' 'auditoria_sin_copiar' "$pend eventos de auditoría llevan más de 5 min sin copiarse a MongoDB" $null 'outbox' }
        } catch {
            Add-Alerta 'MEDIA' 'monitor_mysql' 'No se pudo consultar la bitácora' $_.Exception.Message 'mysql:error'
        }
    }

    # 5. Log de la API (SEI_LOG_FILE)
    $logApi = Get-Var 'SEI_LOG_FILE' ''
    if ($logApi) {
        if (-not [IO.Path]::IsPathRooted($logApi)) { $logApi = Join-Path $backend $logApi }
        if (Test-Path -LiteralPath $logApi) {
            $len = (Get-Item -LiteralPath $logApi).Length
            if ($estado.log_offset -lt 0 -or $estado.log_offset -gt $len) { $estado.log_offset = $len }  # primera vez o archivo nuevo
            if ($len -gt $estado.log_offset) {
                $fs = [IO.File]::Open($logApi, 'Open', 'Read', 'ReadWrite')
                try {
                    [void]$fs.Seek($estado.log_offset, 'Begin')
                    $nuevo = (New-Object IO.StreamReader($fs, $utf8)).ReadToEnd()
                } finally { $fs.Close() }
                $resumen += "log=+$([math]::Round(($len - $estado.log_offset) / 1KB, 1)) KB"
                $estado.log_offset = $len
                $errores = @($nuevo -split "`n" | Where-Object { $_ -match '"level":"ERROR"|level=ERROR' })
                if ($errores.Count) {
                    Add-Alerta 'ALTA' 'errores_api' "$($errores.Count) errores nuevos en el log de la API (respuestas 5xx o pánicos)" ($errores | Select-Object -First 3 | ForEach-Object { $_.Trim() }) 'log:errores'
                }
            }
        }
    }

    Save-Estado $estado
    Write-Host ("[{0}] ciclo: {1}; alertas={2}" -f (Get-Date -Format 'HH:mm:ss'), ($resumen -join ', '), $script:alertasCiclo) -ForegroundColor DarkGray
}

# ------------------------------------------------------------------ Principal
$estado = Read-Estado
Write-Host "Monitor de PEI · API $Base · cada $Intervalo s · alertas en $alertasLog" -ForegroundColor Green
if ($webhook) { Write-Host 'Las alertas ALTA y CRÍTICA también se envían al webhook configurado.' }
try {
    do {
        Invoke-Ciclo
        if (-not $UnaVez) { Start-Sleep -Seconds $Intervalo }
    } while (-not $UnaVez)
} finally {
    if ($cnf -and (Test-Path -LiteralPath $cnf)) { Remove-Item -LiteralPath $cnf -Force }
    if ($notifier) { Start-Sleep -Seconds 2; $notifier.Dispose() }
}
