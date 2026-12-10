<#
.SYNOPSIS
  Restaura (o prueba) un respaldo de PEI hecho con respaldo.ps1.

.DESCRIPTION
  Por defecto restaura en bases NUEVAS (pei_db_restaurada y pei_docs_restaurada) para probar el
  respaldo sin tocar los datos en uso. Restaurar sobre pei_db exige -SobrescribirProduccion y
  escribir el nombre de la base para confirmar.

  Pasos: descifra el .7z si hace falta, comprueba SHA256SUMS.txt, crea la base, importa el .sql,
  restaura MongoDB con mongorestore (si está instalado) y extrae las evidencias.
  Al final muestra conteos de tablas clave para compararlos con la base original.

.EXAMPLE
  # Prueba mensual de restauración desde la copia local
  .\scripts\restaurar.ps1 -Respaldo "$env:USERPROFILE\PEI_respaldos\PEI_20261208_233000"

.EXAMPLE
  # Desde la copia cifrada de la nube
  .\scripts\restaurar.ps1 -Respaldo "$env:OneDrive\PEI_respaldos\PEI_20261208_233000.7z"
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)][string]$Respaldo,
    [string]$BaseDestino = 'pei_db_restaurada',
    [string]$MongoDestino = 'pei_docs_restaurada',
    [string]$EvidenciasDestino = (Join-Path $env:TEMP 'pei_evidencias_restauradas'),
    [string]$MySqlUsuario = 'root',
    [string]$MySqlHost = '127.0.0.1',
    [int]$MySqlPuerto = 40343,
    [string]$MongoUri = 'mongodb://localhost:27017',
    [string]$MySql,
    [string]$MongoRestore,
    [string]$SieteZip,
    [switch]$SobrescribirProduccion
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

function Write-Paso([string]$msg) { Write-Host ("[{0}] {1}" -f (Get-Date -Format 'HH:mm:ss'), $msg) }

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

function ConvertTo-Plain([Security.SecureString]$s) {
    $b = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($s)
    try { return [Runtime.InteropServices.Marshal]::PtrToStringBSTR($b) } finally { [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($b) }
}

if ($BaseDestino -notmatch '^[A-Za-z0-9_]{1,64}$') { throw 'BaseDestino solo admite letras, números y _.' }
if ($MongoDestino -notmatch '^[A-Za-z0-9_]{1,64}$') { throw 'MongoDestino solo admite letras, números y _.' }
if ($BaseDestino -eq 'pei_db' -or $MongoDestino -eq 'pei_docs') {
    if (-not $SobrescribirProduccion) { throw 'Para restaurar sobre pei_db o pei_docs usa -SobrescribirProduccion.' }
    $ok = Read-Host "Esto REEMPLAZA los datos actuales. Escribe el nombre de la base ($BaseDestino) para continuar"
    if ($ok -ne $BaseDestino) { throw 'Restauración cancelada.' }
}

$temp = $null
$cnf = $null
$codigo = 1
try {
    # ---- 1. Descifrar si es la copia de la nube -------------------------------
    $dir = $Respaldo
    if ($Respaldo -like '*.7z') {
        $sevenZip = Find-Tool $SieteZip '7z' @('C:\Program Files\7-Zip\7z.exe', 'C:\Program Files (x86)\7-Zip\7z.exe')
        if (-not $sevenZip) { throw 'Se necesita 7-Zip para abrir el respaldo cifrado.' }
        if (Test-Path -LiteralPath "$Respaldo.sha256") {
            $esperado = ((Get-Content -LiteralPath "$Respaldo.sha256" -TotalCount 1) -split '  ')[0]
            if ((Get-FileHash -LiteralPath $Respaldo -Algorithm SHA256).Hash.ToLower() -ne $esperado) { throw 'El .7z no coincide con su .sha256.' }
        }
        $frase = $env:SEI_BACKUP_PASSPHRASE
        if (-not $frase) { $frase = ConvertTo-Plain (Read-Host 'Frase del respaldo cifrado' -AsSecureString) }
        $temp = Join-Path $env:TEMP ("pei_restaurar_{0}" -f [guid]::NewGuid().ToString('N'))
        & $sevenZip x "-p$frase" "-o$temp" -bso0 -bsp0 $Respaldo | Out-Null
        if ($LASTEXITCODE -ne 0) { throw 'No se pudo descifrar (¿frase incorrecta?).' }
        $dir = $temp
    }
    if (-not (Test-Path -LiteralPath (Join-Path $dir 'SHA256SUMS.txt'))) { throw "No es un respaldo de PEI: falta SHA256SUMS.txt en $dir" }

    # ---- 2. Integridad --------------------------------------------------------
    foreach ($line in [IO.File]::ReadAllLines((Join-Path $dir 'SHA256SUMS.txt'))) {
        $hash, $name = $line -split '  ', 2
        if ((Get-FileHash -LiteralPath (Join-Path $dir $name) -Algorithm SHA256).Hash.ToLower() -ne $hash) { throw "Archivo alterado o dañado: $name" }
    }
    Write-Paso 'Integridad verificada (SHA-256).'

    # ---- 3. MySQL -------------------------------------------------------------
    $mysql = Find-Tool $MySql 'mysql' @('C:\Program Files\MySQL\MySQL Server *\bin\mysql.exe')
    if (-not $mysql) { throw 'No se encontró mysql.exe. Indica su ruta con -MySql.' }
    $sql = Get-ChildItem -LiteralPath $dir -Filter 'pei_db_*.sql' | Select-Object -First 1
    if (-not $sql) { throw 'El respaldo no tiene el archivo .sql de MySQL.' }
    $pass = ConvertTo-Plain (Read-Host "Contraseña de MySQL para $MySqlUsuario" -AsSecureString)
    $cnf = Join-Path $env:TEMP ("pei_{0}.cnf" -f [guid]::NewGuid().ToString('N'))
    $escaped = $pass.Replace('\', '\\').Replace('"', '\"')
    [IO.File]::WriteAllLines($cnf, [string[]]@('[client]', "user=$MySqlUsuario", "password=`"$escaped`"", "host=$MySqlHost", "port=$MySqlPuerto"), (New-Object Text.UTF8Encoding $false))

    Write-Paso "Restaurando MySQL en $BaseDestino..."
    & $mysql "--defaults-extra-file=$cnf" -e "CREATE DATABASE IF NOT EXISTS ``$BaseDestino`` CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci"
    if ($LASTEXITCODE -ne 0) { throw 'No se pudo crear la base de destino.' }
    # El .sql se pasa por la entrada estándar del proceso (equivale a "mysql < archivo.sql").
    # No se usa el comando "source" porque algunas versiones del cliente lo envían al servidor,
    # ni una tubería de PowerShell, que cambiaría la codificación del archivo.
    $import = Start-Process -FilePath $mysql -NoNewWindow -Wait -PassThru `
        -ArgumentList @("--defaults-extra-file=`"$cnf`"", '--default-character-set=utf8mb4', $BaseDestino) `
        -RedirectStandardInput $sql.FullName
    if ($import.ExitCode -ne 0) { throw "La importación del .sql falló (código $($import.ExitCode))." }

    Write-Paso 'Conteos en la base restaurada (compáralos con la original):'
    & $mysql "--defaults-extra-file=$cnf" --table $BaseDestino -e @"
SELECT 'usuarios' AS tabla, COUNT(*) AS filas FROM usuarios UNION ALL
SELECT 'eventos', COUNT(*) FROM eventos UNION ALL
SELECT 'proyectos', COUNT(*) FROM proyectos UNION ALL
SELECT 'evaluaciones', COUNT(*) FROM evaluaciones UNION ALL
SELECT 'bitacora', COUNT(*) FROM bitacora;
SELECT COUNT(*) AS triggers FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA = DATABASE();
"@
    Remove-Item -LiteralPath $cnf -Force; $cnf = $null

    # ---- 4. MongoDB -----------------------------------------------------------
    $arch = Get-ChildItem -LiteralPath $dir -Filter 'pei_docs_*.archive.gz' | Select-Object -First 1
    if ($arch) {
        $mongorestore = Find-Tool $MongoRestore 'mongorestore' @('C:\Program Files\MongoDB\Tools\*\bin\mongorestore.exe', 'C:\Program Files\MongoDB\Server\*\bin\mongorestore.exe')
        if ($mongorestore) {
            Write-Paso "Restaurando MongoDB en $MongoDestino..."
            & $mongorestore "--uri=$MongoUri" "--archive=$($arch.FullName)" --gzip '--nsFrom=pei_docs.*' "--nsTo=$MongoDestino.*" --drop --quiet
            if ($LASTEXITCODE -ne 0) { throw 'mongorestore falló.' }
        } else {
            Write-Warning 'mongorestore no está instalado; se omitió MongoDB (se puede reconstruir con "sei-api audit replay").'
        }
    }

    # ---- 5. Evidencias --------------------------------------------------------
    $zip = Get-ChildItem -LiteralPath $dir -Filter 'evidencias_*.zip' | Select-Object -First 1
    if ($zip) {
        Expand-Archive -LiteralPath $zip.FullName -DestinationPath $EvidenciasDestino -Force
        Write-Paso "Evidencias extraídas en $EvidenciasDestino"
    }

    Write-Paso 'Restauración terminada.'
    $codigo = 0
} catch {
    Write-Error $_.Exception.Message -ErrorAction Continue
} finally {
    if ($cnf -and (Test-Path -LiteralPath $cnf)) { Remove-Item -LiteralPath $cnf -Force }
    if ($temp -and (Test-Path -LiteralPath $temp)) { Remove-Item -LiteralPath $temp -Recurse -Force }
}
exit $codigo
