<#
.SYNOPSIS
    Instala PEI para desarrollo local en Windows. Se abre con doble clic en instalar.cmd.

.DESCRIPTION
    1. Revisa Go 1.26+, Node.js 20+ y MySQL; ofrece instalar con winget lo que falte.
    2. Crea la base pei_db (scripts 0003 y 0004, con datos de demostración) solo si no existe.
    3. Inicializa MongoDB para la auditoría (opcional).
    4. Crea backend\.env con un secreto JWT aleatorio y, si se acepta, el usuario de MySQL
       sei_app con privilegios mínimos y contraseña aleatoria.
    5. Activa HTTPS local con mkcert (opcional, recomendado).
    6. Descarga las dependencias, compila la API y corre las pruebas del frontend.

    No borra ni reemplaza datos: si pei_db o backend\.env ya existen, los deja como están.
    Las contraseñas se piden ocultas y nunca van en la línea de comandos de mysql.
    Se puede volver a ejecutar: lo que ya está hecho se omite.

.EXAMPLE
    instalar.cmd
.EXAMPLE
    powershell -ExecutionPolicy Bypass -File scripts\instalar.ps1 -ConHttps -SinMongo
#>
[CmdletBinding()]
param(
    [switch]$ConHttps,
    [switch]$SinHttps,
    [switch]$SinMongo
)

$ErrorActionPreference = 'Stop'
$Raiz     = Split-Path -Parent $PSScriptRoot
$Backend  = Join-Path $Raiz 'backend'
$Frontend = Join-Path $Raiz 'frontend'
$EnvApi   = Join-Path $Backend '.env'
$EnvFront = Join-Path $Frontend '.env.development.local'
$temporales = New-Object 'System.Collections.Generic.List[string]'

# ------------------------------------------------------------------ utilidades
function Write-Paso([string]$m)  { Write-Host ''; Write-Host "==> $m" -ForegroundColor Cyan }
function Write-Ok([string]$m)    { Write-Host "    [OK] $m" -ForegroundColor Green }
function Write-Aviso([string]$m) { Write-Host "    [!]  $m" -ForegroundColor Yellow }

function Read-SiNo([string]$pregunta, [bool]$porDefecto = $true) {
    $opciones = if ($porDefecto) { '[S/n]' } else { '[s/N]' }
    while ($true) {
        $r = (Read-Host "    $pregunta $opciones").Trim().ToLowerInvariant()
        if ($r -eq '') { return $porDefecto }
        if (@('s', 'si', 'sí', 'y', 'yes') -contains $r) { return $true }
        if (@('n', 'no') -contains $r) { return $false }
    }
}

function Update-Path {
    $env:Path = (@($env:Path, [Environment]::GetEnvironmentVariable('Path', 'Machine'),
                [Environment]::GetEnvironmentVariable('Path', 'User')) | Where-Object { $_ }) -join ';'
}

function Find-Tool([string]$nombre, [string[]]$patrones) {
    $cmd = Get-Command $nombre -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    foreach ($p in $patrones) {
        $f = Get-ChildItem -Path $p -ErrorAction SilentlyContinue | Sort-Object FullName -Descending | Select-Object -First 1
        if ($f) { return $f.FullName }
    }
    return $null
}

function ConvertTo-Plain([Security.SecureString]$s) {
    $b = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($s)
    try { return [Runtime.InteropServices.Marshal]::PtrToStringBSTR($b) }
    finally { [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($b) }
}

function New-Secreto([int]$bytes = 48) {
    $b = New-Object byte[] $bytes
    $rng = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $rng.GetBytes($b) } finally { $rng.Dispose() }
    return [Convert]::ToBase64String($b)
}

# Contraseña aleatoria con mayúscula, minúscula, número y símbolo. Sin comillas, $, #, \
# ni espacios, para que sea segura dentro de SQL y de .env.
function New-Password([int]$largo = 24) {
    $alfabeto = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789-_.!'
    $limite = 256 - (256 % $alfabeto.Length)   # descarta los bytes que darían sesgo
    $rng = [Security.Cryptography.RandomNumberGenerator]::Create()
    $byte = New-Object byte[] 1
    try {
        do {
            $sb = New-Object Text.StringBuilder
            while ($sb.Length -lt $largo) {
                $rng.GetBytes($byte)
                if ($byte[0] -lt $limite) { [void]$sb.Append($alfabeto[$byte[0] % $alfabeto.Length]) }
            }
            $p = $sb.ToString()
        } until ($p -cmatch '[A-Z]' -and $p -cmatch '[a-z]' -and $p -match '[0-9]' -and $p -match '[-_.!]')
        return $p
    } finally { $rng.Dispose() }
}

function Get-Version([string]$comando, [string[]]$argumentos, [string]$patron) {
    $ErrorActionPreference = 'Continue'
    if (-not (Get-Command $comando -ErrorAction SilentlyContinue)) { return $null }
    $salida = (& $comando @argumentos 2>$null) -join ' '
    if ($salida -match $patron) { return [version]('{0}.{1}' -f $Matches[1], $Matches[2]) }
    return $null
}

function Invoke-Winget([string]$id, [bool]$actualizar) {
    if (-not (Get-Command winget -ErrorAction SilentlyContinue)) {
        throw 'No se encontró winget. Instala "Instalador de aplicación" (App Installer) desde Microsoft Store, o instala el programa a mano.'
    }
    $accion = if ($actualizar) { 'upgrade' } else { 'install' }
    $ErrorActionPreference = 'Continue'
    & winget $accion --id $id -e --source winget --accept-package-agreements --accept-source-agreements
    Update-Path
}

function Confirm-Herramienta([string]$Nombre, [string]$IdWinget, [version]$Minima, [scriptblock]$Version) {
    $v = & $Version
    if ($v -and $v -ge $Minima) { Write-Ok "$Nombre $v"; return }
    if ($v) { Write-Aviso "$Nombre $v es anterior a la $Minima que necesita PEI." }
    else    { Write-Aviso "No se encontró $Nombre." }
    if (-not (Read-SiNo "¿Instalar $Nombre con winget?")) { throw "PEI necesita $Nombre $Minima o superior." }
    Invoke-Winget $IdWinget ($null -ne $v)
    $v = & $Version
    if (-not $v -or $v -lt $Minima) {
        throw "$Nombre sigue sin aparecer. Cierra esta ventana y vuelve a abrir instalar.cmd; si continúa, instálalo a mano."
    }
    Write-Ok "$Nombre $v"
}

function Invoke-Externo([string]$comando, [string[]]$argumentos, [string]$que) {
    Write-Host "    $que..."
    $ErrorActionPreference = 'Continue'
    & $comando @argumentos
    if ($LASTEXITCODE -ne 0) { throw "$que falló (código $LASTEXITCODE)." }
}

# Archivo de opciones temporal para mysql: la contraseña no aparece en la línea de comandos.
function New-Cnf([string]$usuario, [string]$clave, [string]$puerto) {
    $cnf = Join-Path $env:TEMP ('pei_{0}.cnf' -f [guid]::NewGuid().ToString('N'))
    $esc = $clave.Replace('\', '\\').Replace('"', '\"')
    $lineas = [string[]]@('[client]', "user=$usuario", "password=`"$esc`"", 'host=127.0.0.1', "port=$puerto")
    [IO.File]::WriteAllLines($cnf, $lineas, (New-Object Text.UTF8Encoding $false))
    $temporales.Add($cnf)
    return $cnf
}

function Invoke-MySql([string]$cnf, [string]$sql) {
    $ErrorActionPreference = 'Continue'
    $salida = & $script:MySql "--defaults-extra-file=$cnf" -N -B --default-character-set=utf8mb4 -e $sql 2>&1
    $lineas = @($salida | ForEach-Object { "$_" })
    if ($LASTEXITCODE -ne 0) { throw ('MySQL: ' + ($lineas -join ' ')) }
    return $lineas
}

# Ejecuta un .sql por la entrada estándar (sin tubería de PowerShell, que cambiaría la codificación).
function Invoke-MySqlArchivo([string]$cnf, [string]$archivo) {
    $err = Join-Path $env:TEMP ('pei_{0}.err' -f [guid]::NewGuid().ToString('N'))
    $temporales.Add($err)
    $p = Start-Process -FilePath $script:MySql -NoNewWindow -Wait -PassThru `
        -ArgumentList @("--defaults-extra-file=`"$cnf`"", '--default-character-set=utf8mb4') `
        -RedirectStandardInput $archivo -RedirectStandardError $err
    if ($p.ExitCode -ne 0) {
        $detalle = Get-Content -LiteralPath $err -Raw -ErrorAction SilentlyContinue
        throw "MySQL no pudo ejecutar $(Split-Path -Leaf $archivo): $detalle"
    }
}

# Pone CLAVE=valor en el texto de un .env (o quita el # de la línea si se pide).
function Set-EnvVar([string]$texto, [string]$clave, [string]$valor, [switch]$Descomentar) {
    $prefijo = if ($Descomentar) { '#\s*' } else { '' }
    $re = New-Object Text.RegularExpressions.Regex ('(?m)^' + $prefijo + [regex]::Escape($clave) + '=[^\r\n]*')
    $linea = "$clave=$valor"
    if ($re.IsMatch($texto)) {
        $ev = { param($m) $linea }.GetNewClosure()
        return $re.Replace($texto, [Text.RegularExpressions.MatchEvaluator]$ev, 1)
    }
    return $texto.TrimEnd() + "`r`n$linea`r`n"
}

function Add-Linea([string]$archivo, [string]$linea) {
    $texto = [IO.File]::ReadAllText($archivo)
    if ($texto.Length -gt 0 -and -not $texto.EndsWith("`n")) { $texto += "`r`n" }
    [IO.File]::WriteAllText($archivo, $texto + $linea + "`r`n", (New-Object Text.UTF8Encoding $false))
}

# ------------------------------------------------------------------ instalación
Write-Host ''
Write-Host 'PEI · Instalación para desarrollo local' -ForegroundColor White
Write-Host "Carpeta del proyecto: $Raiz"

$claveAdmin = $null
$claveApp = $null
try {
    if (-not (Test-Path -LiteralPath (Join-Path $Backend 'go.mod'))) {
        throw "No se encontró backend\go.mod en $Raiz. Ejecuta instalar.cmd desde la carpeta del repositorio."
    }

    # 1 ---------------------------------------------------------------------
    Write-Paso '1/7 Programas necesarios'
    Update-Path
    Confirm-Herramienta -Nombre 'Go' -IdWinget 'GoLang.Go' -Minima '1.26' `
        -Version { Get-Version 'go' @('env', 'GOVERSION') 'go(\d+)\.(\d+)' }
    Confirm-Herramienta -Nombre 'Node.js' -IdWinget 'OpenJS.NodeJS.LTS' -Minima '20.0' `
        -Version { Get-Version 'node' @('--version') 'v(\d+)\.(\d+)' }

    $programas = @(${env:ProgramFiles}, ${env:ProgramFiles(x86)}) | Where-Object { $_ } | Select-Object -Unique
    $patronesMysql = @($programas | ForEach-Object { Join-Path $_ 'MySQL\MySQL Server *\bin\mysql.exe' })
    $script:MySql = Find-Tool 'mysql.exe' $patronesMysql
    if (-not $MySql) {
        Write-Aviso 'No se encontró mysql.exe en PATH ni en las carpetas habituales.'
        $rutaMysql = (Read-Host '    Ruta completa de mysql.exe (Enter si todavía no está instalado)').Trim().Trim('"')
        if ($rutaMysql) {
            if (-not (Test-Path -LiteralPath $rutaMysql -PathType Leaf)) { throw 'No existe el archivo indicado para mysql.exe.' }
            $script:MySql = (Resolve-Path -LiteralPath $rutaMysql).ProviderPath
        }
    }
    if (-not $MySql) {
        Write-Host '    Instálalo con MySQL Installer (opción "Server only"), anota la contraseña de root y el'
        Write-Host '    puerto, y vuelve a abrir instalar.cmd.'
        if (Read-SiNo '¿Abrir la página de descarga?') { Start-Process 'https://dev.mysql.com/downloads/installer/' }
        throw 'Falta MySQL Server 8.0.19 o superior.'
    }
    Write-Ok "Cliente de MySQL: $MySql"

    $usarMongo = $false
    $mongosh = $null
    $servicioMongo = $null
    if (-not $SinMongo) {
        $patronesMongosh = @($programas | ForEach-Object { Join-Path $_ 'mongosh\mongosh.exe' })
        if ($env:LOCALAPPDATA) { $patronesMongosh += Join-Path $env:LOCALAPPDATA 'Programs\mongosh\mongosh.exe' }
        $mongosh = Find-Tool 'mongosh' $patronesMongosh
        $servicioMongo = Get-Service -Name 'MongoDB' -ErrorAction SilentlyContinue
        if ($mongosh -and $servicioMongo) {
            Write-Ok 'MongoDB y mongosh'
            $usarMongo = $true
        } else {
            Write-Aviso 'MongoDB es opcional: guarda la auditoría. Sin él la API funciona y /health dice "degradado".'
            if (Read-SiNo '¿Instalar MongoDB Server y mongosh con winget?' $false) {
                if (-not $servicioMongo) { Invoke-Winget 'MongoDB.Server' $false }
                if (-not $mongosh) { Invoke-Winget 'MongoDB.Shell' $false }
                $mongosh = Find-Tool 'mongosh' $patronesMongosh
                $servicioMongo = Get-Service -Name 'MongoDB' -ErrorAction SilentlyContinue
                $usarMongo = [bool]($mongosh -and $servicioMongo)
                if ($usarMongo) { Write-Ok 'MongoDB y mongosh' } else { Write-Aviso 'MongoDB no quedó listo; se continúa sin él.' }
            }
        }
    }

    if ($ConHttps) { $usarHttps = $true }
    elseif ($SinHttps) { $usarHttps = $false }
    else {
        Write-Host '    HTTPS local cifra contraseñas y tokens entre el navegador y la API (recomendado).'
        $usarHttps = Read-SiNo '¿Activar HTTPS local con mkcert?'
    }
    $mkcert = $null
    if ($usarHttps) {
        $patronesMkcert = @("$env:LOCALAPPDATA\Microsoft\WinGet\Links\mkcert.exe")
        $mkcert = Find-Tool 'mkcert' $patronesMkcert
        if (-not $mkcert) {
            Invoke-Winget 'FiloSottile.mkcert' $false
            $mkcert = Find-Tool 'mkcert' $patronesMkcert
        }
        if (-not $mkcert) { throw 'No se pudo instalar mkcert. Cierra esta ventana y vuelve a abrir instalar.cmd.' }
        Write-Ok 'mkcert'
    }

    # 2 ---------------------------------------------------------------------
    Write-Paso '2/7 Conexión a MySQL'
    $puerto = (Read-Host '    Puerto de MySQL [3306]').Trim()
    if (-not $puerto) { $puerto = '3306' }
    if ($puerto -notmatch '^\d{1,5}$') { throw 'El puerto debe ser un número.' }
    $admin = (Read-Host '    Usuario administrador de MySQL [root]').Trim()
    if (-not $admin) { $admin = 'root' }
    if ($admin -notmatch '^[A-Za-z0-9_.-]{1,32}$') { throw 'Usuario de MySQL no válido.' }

    $cnfAdmin = $null
    $verServidor = $null
    for ($i = 1; $i -le 3 -and -not $cnfAdmin; $i++) {
        $claveAdmin = ConvertTo-Plain (Read-Host "    Contraseña de $admin" -AsSecureString)
        $cnf = New-Cnf $admin $claveAdmin $puerto
        try {
            $verServidor = (Invoke-MySql $cnf 'SELECT VERSION()')[0]
            $cnfAdmin = $cnf
        } catch {
            Write-Aviso ('No se pudo conectar: ' + $_.Exception.Message)
        }
    }
    if (-not $cnfAdmin) { throw 'No se pudo conectar a MySQL. Revisa que el servicio esté iniciado, el puerto y la contraseña.' }
    if ($verServidor -match '^(\d+)\.(\d+)\.(\d+)') {
        if ([version]('{0}.{1}.{2}' -f $Matches[1], $Matches[2], $Matches[3]) -lt [version]'8.0.19') {
            throw "MySQL $verServidor es anterior a 8.0.19."
        }
    }
    Write-Ok "MySQL $verServidor en 127.0.0.1:$puerto"

    # 3 ---------------------------------------------------------------------
    Write-Paso '3/7 Base de datos pei_db'
    $existe = (Invoke-MySql $cnfAdmin "SELECT COUNT(*) FROM information_schema.schemata WHERE schema_name = 'pei_db'")[0] -eq '1'
    if ($existe) {
        $versiones = @()
        try { $versiones = Invoke-MySql $cnfAdmin 'SELECT version FROM pei_db.schema_migraciones' } catch { }
        if ($versiones -contains '0004_v4') {
            Write-Ok 'pei_db ya existe con el esquema 0004_v4: no se modifica.'
        } else {
            throw 'pei_db existe pero no tiene la versión 0004_v4. No se modifica. Consulta la recuperación de una instalación interrumpida en Recursos\INSTALACION.md.'
        }
    } else {
        Write-Host '    Se creará pei_db con los scripts 0003 y 0004 (incluyen datos de demostración).'
        if (-not (Read-SiNo '¿Crear la base?')) { throw 'Instalación cancelada: la API necesita pei_db.' }
        foreach ($f in @('0003_v3_base.sql', '0004_v4.sql')) {
            Write-Host "    Ejecutando $f..."
            Invoke-MySqlArchivo $cnfAdmin (Join-Path $Backend "db\mysql\$f")
        }
        $versiones = Invoke-MySql $cnfAdmin 'SELECT version FROM pei_db.schema_migraciones'
        if ($versiones -notcontains '0004_v4') { throw 'Los scripts terminaron, pero schema_migraciones no tiene 0004_v4.' }
        Write-Ok ('pei_db creada (' + ($versiones -join ', ') + ').')
    }

    # 4 ---------------------------------------------------------------------
    Write-Paso '4/7 MongoDB (auditoría)'
    if ($usarMongo) {
        if ($servicioMongo.Status -ne 'Running') {
            try { Start-Service -Name 'MongoDB' } catch { Write-Aviso 'El servicio MongoDB está detenido y no se pudo iniciar (requiere administrador).' }
        }
        & {
            $ErrorActionPreference = 'Continue'
            & $mongosh 'mongodb://localhost:27017' (Join-Path $Backend 'db\mongo\init.js') --quiet
        }
        if ($LASTEXITCODE -eq 0) { Write-Ok 'Colección pei_docs.audit_events lista.' }
        else { Write-Aviso 'No se pudo inicializar MongoDB; la API arranca igual y la auditoría queda en MySQL.' }
    } else {
        Write-Aviso 'Se omite MongoDB.'
    }

    # 5 ---------------------------------------------------------------------
    Write-Paso '5/7 Configuración de la API (backend\.env)'
    if (Test-Path -LiteralPath $EnvApi) {
        Write-Ok 'backend\.env ya existe: no se reemplaza ni se cambia el usuario de MySQL.'
        if ($usarHttps) {
            $certExistente = Select-String -LiteralPath $EnvApi -Pattern '^\s*SEI_TLS_CERT=\s*\S' -Quiet
            $keyExistente = Select-String -LiteralPath $EnvApi -Pattern '^\s*SEI_TLS_KEY=\s*\S' -Quiet
            if ($certExistente -xor $keyExistente) {
                throw 'backend\.env tiene solo una variable TLS. Configura SEI_TLS_CERT y SEI_TLS_KEY juntas y vuelve a ejecutar el instalador.'
            }
            if (-not $certExistente) {
                $actual = [IO.File]::ReadAllText($EnvApi, [Text.Encoding]::UTF8)
                $actual = Set-EnvVar $actual 'SEI_TLS_CERT' 'certs/localhost.pem'
                $actual = Set-EnvVar $actual 'SEI_TLS_KEY' 'certs/localhost-key.pem'
                [IO.File]::WriteAllText($EnvApi, $actual, (New-Object Text.UTF8Encoding $false))
                Write-Ok 'Se configuraron SEI_TLS_CERT y SEI_TLS_KEY.'
            }
        }
    } else {
        $usuarioApp = $admin
        $claveApp = $claveAdmin
        if (Read-SiNo '¿Crear el usuario sei_app con privilegios mínimos para la API? (recomendado)') {
            $claveApp = $null
            $yaExiste = [int]((Invoke-MySql $cnfAdmin "SELECT COUNT(*) FROM mysql.user WHERE user = 'sei_app'")[0]) -gt 0
            if ($yaExiste) {
                Write-Aviso 'El usuario sei_app ya existe en este MySQL.'
                $escrita = ConvertTo-Plain (Read-Host '    Su contraseña actual (Enter = generar una nueva y cambiarla)' -AsSecureString)
                if ($escrita) {
                    $cnfApp = New-Cnf 'sei_app' $escrita $puerto
                    try { [void](Invoke-MySql $cnfApp 'SELECT COUNT(*) FROM pei_db.schema_migraciones') }
                    catch { throw 'La contraseña de sei_app no es correcta. Vuelve a ejecutar instalar.cmd.' }
                    $claveApp = $escrita
                    Write-Ok 'Se usará el usuario sei_app existente.'
                } elseif (-not (Read-SiNo 'Otras copias de PEI que usen sei_app dejarán de conectar. ¿Cambiar su contraseña?' $false)) {
                    throw 'Instalación cancelada.'
                }
            }
            if (-not $claveApp) {
                $claveApp = New-Password
                $sqlUsuario = Join-Path $env:TEMP ('pei_{0}.sql' -f [guid]::NewGuid().ToString('N'))
                $temporales.Add($sqlUsuario)
                $lineas = foreach ($h in @('localhost', '127.0.0.1')) {
                    "CREATE USER IF NOT EXISTS 'sei_app'@'$h' IDENTIFIED BY '$claveApp';"
                    "ALTER USER 'sei_app'@'$h' IDENTIFIED BY '$claveApp';"
                    "GRANT SELECT, INSERT, UPDATE, DELETE ON pei_db.* TO 'sei_app'@'$h';"
                }
                [IO.File]::WriteAllLines($sqlUsuario, [string[]]$lineas, (New-Object Text.UTF8Encoding $false))
                Invoke-MySqlArchivo $cnfAdmin $sqlUsuario
                $cnfApp = New-Cnf 'sei_app' $claveApp $puerto
                [void](Invoke-MySql $cnfApp 'SELECT COUNT(*) FROM pei_db.schema_migraciones')
                Write-Ok 'Usuario sei_app listo: solo SELECT, INSERT, UPDATE y DELETE sobre pei_db.'
            }
            $usuarioApp = 'sei_app'
        } else {
            Write-Aviso "La API usará $admin. Úsalo solo en desarrollo."
        }

        $texto = [IO.File]::ReadAllText((Join-Path $Backend '.env.example'), [Text.Encoding]::UTF8)
        $texto = Set-EnvVar $texto 'MYSQL_HOST' '127.0.0.1'
        $texto = Set-EnvVar $texto 'MYSQL_PORT' $puerto
        $texto = Set-EnvVar $texto 'MYSQL_USER' $usuarioApp
        $claveEnv = $claveApp.Replace('\', '\\').Replace('"', '\"').Replace("`n", '\n')
        $texto = Set-EnvVar $texto 'MYSQL_PASSWORD' ('"' + $claveEnv + '"')
        $texto = Set-EnvVar $texto 'SEI_JWT_SECRET' (New-Secreto)
        if ($usarHttps) {
            $texto = Set-EnvVar $texto 'SEI_TLS_CERT' 'certs/localhost.pem' -Descomentar
            $texto = Set-EnvVar $texto 'SEI_TLS_KEY' 'certs/localhost-key.pem' -Descomentar
        }
        [IO.File]::WriteAllText($EnvApi, $texto, (New-Object Text.UTF8Encoding $false))
        Write-Ok 'backend\.env creado con un secreto JWT aleatorio (Git lo ignora; no lo compartas).'
    }

    # 6 ---------------------------------------------------------------------
    Write-Paso '6/7 HTTPS local'
    if ($usarHttps) {
        & { $ErrorActionPreference = 'Continue'; & $mkcert -install }
        if ($LASTEXITCODE -ne 0) { throw 'mkcert -install falló.' }
        $certs = Join-Path $Backend 'certs'
        $cert  = Join-Path $certs 'localhost.pem'
        $llave = Join-Path $certs 'localhost-key.pem'
        if ((Test-Path -LiteralPath $cert) -and (Test-Path -LiteralPath $llave)) {
            Write-Ok 'El certificado ya existe.'
        } else {
            New-Item -ItemType Directory -Force -Path $certs | Out-Null
            & { $ErrorActionPreference = 'Continue'; & $mkcert -cert-file $cert -key-file $llave localhost 127.0.0.1 }
            if ($LASTEXITCODE -ne 0) { throw 'mkcert no pudo crear el certificado.' }
            Write-Ok 'Certificado creado en backend\certs (Git lo ignora).'
        }
        if (-not (Test-Path -LiteralPath $EnvFront)) {
            [IO.File]::WriteAllText($EnvFront, "VITE_API_URL=`r`nSEI_API_PROXY=https://localhost:8080`r`n", (New-Object Text.UTF8Encoding $false))
            Write-Ok 'frontend\.env.development.local creado: Vite reenvía /api a la API con HTTPS.'
        } else {
            if (-not (Select-String -LiteralPath $EnvFront -Pattern '^\s*SEI_API_PROXY=' -Quiet)) {
                Add-Linea $EnvFront 'SEI_API_PROXY=https://localhost:8080'
                Write-Ok 'Se agregó SEI_API_PROXY a frontend\.env.development.local.'
            }
            if (Select-String -LiteralPath $EnvFront -Pattern '^\s*VITE_API_URL=\S' -Quiet) {
                Write-Aviso 'frontend\.env.development.local tiene VITE_API_URL con valor: déjalo vacío para usar el proxy.'
            }
        }
    } else {
        Write-Aviso 'Sin HTTPS: la API usa http://localhost:8080 (solo para desarrollo).'
    }

    # 7 ---------------------------------------------------------------------
    Write-Paso '7/7 Dependencias y comprobación'
    $exePrueba = Join-Path $env:TEMP ('pei-sei-api-{0}.exe' -f [guid]::NewGuid().ToString('N'))
    $temporales.Add($exePrueba)
    Push-Location -LiteralPath $Backend
    try {
        Invoke-Externo 'go' @('mod', 'download') 'Descargando módulos de Go'
        Invoke-Externo 'go' @('build', '-o', $exePrueba, './cmd/sei-api') 'Compilando la API'
        Write-Ok 'La API compila.'
    } finally { Pop-Location }
    Push-Location -LiteralPath $Frontend
    try {
        Invoke-Externo 'npm.cmd' @('ci', '--no-audit', '--no-fund') 'Instalando dependencias del frontend (cierra npm run dev si está abierto)'
        Invoke-Externo 'npm.cmd' @('test') 'Pruebas del frontend'
        Write-Ok 'Frontend listo y pruebas en verde.'
    } finally { Pop-Location }

    $urlApi = if ($usarHttps) { 'https://localhost:8080' } else { 'http://localhost:8080' }
    Write-Host ''
    Write-Host 'Instalación terminada.' -ForegroundColor Green
    Write-Host '  Para arrancar: doble clic en iniciar.cmd (abre la API y la interfaz).'
    Write-Host "  API: $urlApi/health   Documentación: $urlApi/docs"
    Write-Host '  Interfaz: http://127.0.0.1:5173'
    Write-Host '  Cuentas de demostración de los scripts (solo desarrollo): admin@pei.demo / Demo2026!'
} catch {
    Write-Host ''
    Write-Host ('ERROR: ' + $_.Exception.Message) -ForegroundColor Red
    Write-Host 'Corrige lo indicado y vuelve a abrir instalar.cmd: lo que ya quedó hecho se omite.'
    exit 1
} finally {
    foreach ($t in $temporales) {
        if (Test-Path -LiteralPath $t) { Remove-Item -LiteralPath $t -Force -ErrorAction SilentlyContinue }
    }
    $claveAdmin = $null
    $claveApp = $null
}
