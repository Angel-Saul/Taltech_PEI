<#
.SYNOPSIS
  Respaldo 3-2-1 de PEI: MySQL (pei_db), MongoDB (pei_docs) y evidencias (uploads).

.DESCRIPTION
  Regla 3-2-1 (docs/seguridad/RESPALDOS_3-2-1.md):
    3 copias de los datos: la base viva + copia 1 (-Destino) + copia 2 (-DestinoSecundario).
    2 medios distintos:    el disco del servidor y otro disco o USB (-DestinoSecundario).
    1 copia fuera del sitio: -DestinoNube, una carpeta sincronizada con OneDrive o Google Drive.
                           Esa copia se cifra con AES-256 (7-Zip) antes de salir del equipo.

  Las credenciales se leen de backend\.env (SEI_BACKUP_MYSQL_USER / SEI_BACKUP_MYSQL_PASSWORD, o
  MYSQL_USER / MYSQL_PASSWORD si no hay usuario de respaldo). La contraseña de MySQL se pasa a
  mysqldump en un archivo temporal que se borra al terminar, nunca en la línea de comandos.
  Cada respaldo lleva SHA256SUMS.txt; las copias se verifican contra esos hashes.

.EXAMPLE
  # Desde Taltech_PEI\backend
  .\scripts\respaldo.ps1 -DestinoSecundario E:\PEI_respaldos -DestinoNube "$env:OneDrive\PEI_respaldos"

.EXAMPLE
  # Programarlo todos los días a las 23:30 (PowerShell como administrador)
  $a = New-ScheduledTaskAction -Execute 'powershell.exe' -Argument '-NoProfile -ExecutionPolicy Bypass -File "C:\Users\xidon\Documents\Taltech_PEI\backend\scripts\respaldo.ps1" -DestinoSecundario E:\PEI_respaldos -DestinoNube "C:\Users\xidon\OneDrive\PEI_respaldos"'
  Register-ScheduledTask -TaskName 'PEI respaldo diario' -Action $a -Trigger (New-ScheduledTaskTrigger -Daily -At 23:30)
#>
[CmdletBinding()]
param(
    [string]$Destino = (Join-Path $env:USERPROFILE 'PEI_respaldos'),
    [string]$DestinoSecundario,
    [string]$DestinoNube,
    [ValidateRange(1, 365)][int]$Conservar = 14,
    [string]$EnvFile = (Join-Path $PSScriptRoot '..\.env'),
    [string]$UploadsDir = (Join-Path $PSScriptRoot '..\uploads'),
    [string]$MySqlDump,
    [string]$MongoDump,
    [string]$SieteZip,
    # Sin 7-Zip, permite copiar a la nube sin cifrar. No se recomienda.
    [switch]$NubeSinCifrar
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

function Write-Paso([string]$msg) { Write-Host ("[{0}] {1}" -f (Get-Date -Format 'HH:mm:ss'), $msg) }

# Lee backend\.env con las mismas reglas que internal/config/dotenv.go.
function Read-DotEnv([string]$path) {
    if (-not (Test-Path -LiteralPath $path)) { throw "No se encontró $path (copia .env.example como .env)." }
    $vars = @{}
    foreach ($line in [IO.File]::ReadAllLines((Resolve-Path -LiteralPath $path).Path)) {
        $t = $line.TrimStart([char]0xFEFF).Trim()
        if ($t -eq '' -or $t.StartsWith('#')) { continue }
        if ($t.StartsWith('export ')) { $t = $t.Substring(7) }
        $i = $t.IndexOf('=')
        if ($i -lt 1) { continue }
        $k = $t.Substring(0, $i).Trim()
        $v = $t.Substring($i + 1).Trim()
        if ($v.Length -ge 2 -and $v.StartsWith('"') -and $v.EndsWith('"')) {
            $v = $v.Substring(1, $v.Length - 2).Replace('\"', '"').Replace('\\', '\')
        } elseif ($v.Length -ge 2 -and $v.StartsWith("'") -and $v.EndsWith("'")) {
            $v = $v.Substring(1, $v.Length - 2)
        } else {
            $c = $v.IndexOf(' #'); if ($c -ge 0) { $v = $v.Substring(0, $c).Trim() }
        }
        $vars[$k] = $v
    }
    return $vars
}

function Find-Tool([string]$given, [string]$name, [string[]]$patterns) {
    if ($given) {
        if (Test-Path -LiteralPath $given) { return (Resolve-Path -LiteralPath $given).Path }
        throw "No existe $given"
    }
    $cmd = Get-Command $name -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    foreach ($p in $patterns) {
        $f = Get-ChildItem -Path $p -ErrorAction SilentlyContinue | Sort-Object FullName -Descending | Select-Object -First 1
        if ($f) { return $f.FullName }
    }
    return $null
}

function Write-Sums([string]$dir) {
    $lines = Get-ChildItem -LiteralPath $dir -File | Where-Object Name -ne 'SHA256SUMS.txt' | Sort-Object Name | ForEach-Object {
        '{0}  {1}' -f (Get-FileHash -LiteralPath $_.FullName -Algorithm SHA256).Hash.ToLower(), $_.Name
    }
    [IO.File]::WriteAllLines((Join-Path $dir 'SHA256SUMS.txt'), [string[]]$lines)
}

function Test-Sums([string]$dir) {
    foreach ($line in [IO.File]::ReadAllLines((Join-Path $dir 'SHA256SUMS.txt'))) {
        $hash, $name = $line -split '  ', 2
        $actual = (Get-FileHash -LiteralPath (Join-Path $dir $name) -Algorithm SHA256).Hash.ToLower()
        if ($actual -ne $hash) { throw "Hash distinto en $dir\$name" }
    }
}

function Remove-Old([string]$dir, [string]$pattern) {
    Get-ChildItem -LiteralPath $dir -Filter $pattern -ErrorAction SilentlyContinue |
        Sort-Object Name -Descending | Select-Object -Skip $Conservar |
        ForEach-Object { Remove-Item -LiteralPath $_.FullName -Recurse -Force; Write-Paso "Se eliminó el respaldo antiguo $($_.Name)" }
}

$stamp = Get-Date -Format 'yyyyMMdd_HHmmss'
$nombre = "PEI_$stamp"
$work = Join-Path $Destino $nombre
$log = Join-Path $Destino 'respaldos.log'
New-Item -ItemType Directory -Force -Path $work | Out-Null
$cnf = $null
$resumen = @()
$codigo = 1

try {
    $envVars = Read-DotEnv $EnvFile
    function Get-Var([string]$k, [string]$def) { if ($envVars.ContainsKey($k) -and $envVars[$k]) { return $envVars[$k] } return $def }

    # ---- 1. MySQL -------------------------------------------------------------
    $mysqldump = Find-Tool $MySqlDump 'mysqldump' @('C:\Program Files\MySQL\MySQL Server *\bin\mysqldump.exe')
    if (-not $mysqldump) { throw 'No se encontró mysqldump. Indica su ruta con -MySqlDump.' }
    $db = Get-Var 'MYSQL_DATABASE' 'pei_db'
    if ($envVars.ContainsKey('SEI_BACKUP_MYSQL_USER') -and $envVars['SEI_BACKUP_MYSQL_USER']) {
        $user = $envVars['SEI_BACKUP_MYSQL_USER']; $pass = Get-Var 'SEI_BACKUP_MYSQL_PASSWORD' ''
    } else {
        $user = Get-Var 'MYSQL_USER' ''; $pass = Get-Var 'MYSQL_PASSWORD' ''
    }
    if (-not $user) { throw 'Falta SEI_BACKUP_MYSQL_USER (o MYSQL_USER) en el .env.' }

    # --set-gtid-purged=OFF: el respaldo no arrastra los GTID del servidor, así se puede
    # restaurar en otra base o en otro servidor sin el error "GTID_PURGED can only be set...".
    # Archivo de opciones temporal: la contraseña no aparece en la lista de procesos.
    $cnf = Join-Path $env:TEMP ("pei_{0}.cnf" -f [guid]::NewGuid().ToString('N'))
    $escaped = $pass.Replace('\', '\\').Replace('"', '\"')
    $opts = @('[client]', "user=$user", "password=`"$escaped`"", "host=$(Get-Var 'MYSQL_HOST' '127.0.0.1')", "port=$(Get-Var 'MYSQL_PORT' '3306')")
    [IO.File]::WriteAllLines($cnf, [string[]]$opts, (New-Object Text.UTF8Encoding $false))

    $sql = Join-Path $work "pei_db_$stamp.sql"
    Write-Paso "Respaldando MySQL ($db) con $user..."
    try {
        & $mysqldump "--defaults-extra-file=$cnf" --single-transaction --routines --triggers --events `
            --hex-blob --no-tablespaces --set-gtid-purged=OFF --default-character-set=utf8mb4 "--result-file=$sql" $db
    } finally {
        Remove-Item -LiteralPath $cnf -Force -ErrorAction SilentlyContinue
    }
    if ($LASTEXITCODE -ne 0) {
        throw "mysqldump terminó con código $LASTEXITCODE. Si dice 'Access denied ... TRIGGER' crea el usuario de respaldo (db/mysql/usuario_respaldo_opcional.sql)."
    }
    if ((Get-Item -LiteralPath $sql).Length -lt 1024) { throw 'El respaldo de MySQL está vacío.' }
    $resumen += "mysql=$((Get-Item -LiteralPath $sql).Length) bytes"

    # ---- 2. MongoDB (auditoría) -----------------------------------------------
    $mongodump = Find-Tool $MongoDump 'mongodump' @('C:\Program Files\MongoDB\Tools\*\bin\mongodump.exe', 'C:\Program Files\MongoDB\Server\*\bin\mongodump.exe')
    if ($mongodump) {
        $arch = Join-Path $work "pei_docs_$stamp.archive.gz"
        Write-Paso 'Respaldando MongoDB (auditoría)...'
        & $mongodump "--uri=$(Get-Var 'MONGO_URI' 'mongodb://localhost:27017')" "--db=$(Get-Var 'MONGO_DATABASE' 'pei_docs')" "--archive=$arch" --gzip --quiet
        if ($LASTEXITCODE -ne 0) { throw "mongodump terminó con código $LASTEXITCODE" }
        $resumen += "mongo=$((Get-Item -LiteralPath $arch).Length) bytes"
    } else {
        Write-Warning 'mongodump no está instalado (MongoDB Database Tools). La auditoría también está en la tabla bitacora de MySQL y se reconstruye con: go run ./cmd/sei-api audit replay'
        $resumen += 'mongo=omitido'
    }

    # ---- 3. Evidencias --------------------------------------------------------
    if ((Test-Path -LiteralPath $UploadsDir) -and (Get-ChildItem -LiteralPath $UploadsDir -Recurse -File | Select-Object -First 1)) {
        Write-Paso 'Comprimiendo evidencias...'
        Compress-Archive -Path (Join-Path $UploadsDir '*') -DestinationPath (Join-Path $work "evidencias_$stamp.zip")
        $resumen += 'evidencias=si'
    } else {
        $resumen += 'evidencias=sin archivos'
    }

    Write-Sums $work
    Test-Sums $work
    Write-Paso "Copia 1 lista en $work"

    # ---- Copia 2: otro disco --------------------------------------------------
    if ($DestinoSecundario) {
        New-Item -ItemType Directory -Force -Path $DestinoSecundario | Out-Null
        Copy-Item -LiteralPath $work -Destination $DestinoSecundario -Recurse -Force
        Test-Sums (Join-Path $DestinoSecundario $nombre)
        Remove-Old $DestinoSecundario 'PEI_*'
        Write-Paso "Copia 2 verificada en $DestinoSecundario"
        $resumen += 'copia2=ok'
    } else {
        Write-Warning 'Sin -DestinoSecundario no se cumple el "2" de 3-2-1 (otro disco o USB).'
    }

    # ---- Copia 3: fuera del sitio, cifrada ------------------------------------
    if ($DestinoNube) {
        New-Item -ItemType Directory -Force -Path $DestinoNube | Out-Null
        $sevenZip = Find-Tool $SieteZip '7z' @('C:\Program Files\7-Zip\7z.exe', 'C:\Program Files (x86)\7-Zip\7z.exe')
        if ($sevenZip) {
            $frase = $env:SEI_BACKUP_PASSPHRASE
            if (-not $frase) { $frase = Get-Var 'SEI_BACKUP_PASSPHRASE' '' }
            if (-not $frase) { throw 'Define SEI_BACKUP_PASSPHRASE (frase de al menos 16 caracteres) para cifrar la copia de la nube.' }
            if ($frase.Length -lt 16) { throw 'SEI_BACKUP_PASSPHRASE debe tener al menos 16 caracteres.' }
            $paquete = Join-Path $DestinoNube "$nombre.7z"
            Write-Paso 'Cifrando la copia para la nube (AES-256, nombres de archivo ocultos)...'
            & $sevenZip a -t7z -mhe=on "-p$frase" -bso0 -bsp0 $paquete (Join-Path $work '*') | Out-Null
            if ($LASTEXITCODE -ne 0) { throw "7-Zip terminó con código $LASTEXITCODE" }
            & $sevenZip t "-p$frase" -bso0 -bsp0 $paquete | Out-Null
            if ($LASTEXITCODE -ne 0) { throw 'La prueba del archivo cifrado falló.' }
            $h = (Get-FileHash -LiteralPath $paquete -Algorithm SHA256).Hash.ToLower()
            [IO.File]::WriteAllText("$paquete.sha256", "$h  $nombre.7z`r`n")
            Remove-Old $DestinoNube 'PEI_*.7z'
            Get-ChildItem -LiteralPath $DestinoNube -Filter 'PEI_*.7z.sha256' | Where-Object { -not (Test-Path -LiteralPath ($_.FullName -replace '\.sha256$', '')) } | Remove-Item -Force
            $resumen += 'copia3=cifrada'
        } elseif ($NubeSinCifrar) {
            Write-Warning 'Copiando a la nube SIN cifrar (-NubeSinCifrar).'
            Copy-Item -LiteralPath $work -Destination $DestinoNube -Recurse -Force
            Test-Sums (Join-Path $DestinoNube $nombre)
            Remove-Old $DestinoNube 'PEI_*'
            $resumen += 'copia3=SIN CIFRAR'
        } else {
            throw 'No se encontró 7-Zip para cifrar la copia de la nube. Instálalo (https://www.7-zip.org) o indica -SieteZip.'
        }
        Write-Paso "Copia 3 lista en $DestinoNube"
    } else {
        Write-Warning 'Sin -DestinoNube no se cumple el "1" de 3-2-1 (copia fuera del sitio).'
    }

    Remove-Old $Destino 'PEI_*'
    $msg = "{0} OK {1} {2}" -f (Get-Date -Format s), $nombre, ($resumen -join ' ')
    Add-Content -LiteralPath $log -Value $msg
    Write-Paso "Respaldo terminado: $($resumen -join ', ')"
    $codigo = 0
} catch {
    $msg = "{0} ERROR {1} {2}" -f (Get-Date -Format s), $nombre, $_.Exception.Message
    Add-Content -LiteralPath $log -Value $msg
    Write-Error $_.Exception.Message -ErrorAction Continue
    $codigo = 1
} finally {
    if ($cnf -and (Test-Path -LiteralPath $cnf)) { Remove-Item -LiteralPath $cnf -Force }
}
exit $codigo
