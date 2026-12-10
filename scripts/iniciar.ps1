<#
.SYNOPSIS
    Arranca PEI para desarrollo: la API y la interfaz, cada una en su ventana, y abre el navegador.
    Se abre con doble clic en iniciar.cmd. Antes hay que ejecutar instalar.cmd una vez.

.NOTES
    Para detener PEI, cierra las dos ventanas (o pulsa Ctrl+C en cada una).
    No des clic dentro de esas ventanas: en Windows, seleccionar texto pausa el programa.
#>
$ErrorActionPreference = 'Stop'
$Raiz     = Split-Path -Parent $PSScriptRoot
$Backend  = Join-Path $Raiz 'backend'
$Frontend = Join-Path $Raiz 'frontend'
$EnvApi   = Join-Path $Backend '.env'

function Update-Path {
    $env:Path = (@($env:Path, [Environment]::GetEnvironmentVariable('Path', 'Machine'),
                [Environment]::GetEnvironmentVariable('Path', 'User')) | Where-Object { $_ }) -join ';'
}

function Test-Puerto([int]$puerto) {
    $c = New-Object Net.Sockets.TcpClient
    try {
        $intento = $c.BeginConnect('127.0.0.1', $puerto, $null, $null)
        return ($intento.AsyncWaitHandle.WaitOne(300) -and $c.Connected)
    } catch { return $false } finally { $c.Close() }
}

function Wait-Puerto([int]$puerto, [int]$segundos) {
    $fin = (Get-Date).AddSeconds($segundos)
    while ((Get-Date) -lt $fin) {
        if (Test-Puerto $puerto) { return $true }
        Start-Sleep -Milliseconds 500
    }
    return $false
}

# Abre una ventana de PowerShell con el comando dado. -EncodedCommand evita problemas con comillas y espacios.
function Start-Ventana([string]$titulo, [string]$carpeta, [string]$comando) {
    $c = $carpeta.Replace("'", "''")
    $codigo = "`$Host.UI.RawUI.WindowTitle = '$titulo'; Set-Location -LiteralPath '$c'; $comando"
    $codificado = [Convert]::ToBase64String([Text.Encoding]::Unicode.GetBytes($codigo))
    Start-Process -FilePath 'powershell.exe' -WorkingDirectory $carpeta `
        -ArgumentList @('-NoExit', '-NoProfile', '-ExecutionPolicy', 'Bypass', '-EncodedCommand', $codificado) | Out-Null
}

try {
    if (-not (Test-Path -LiteralPath $EnvApi)) { throw 'No existe backend\.env. Ejecuta primero instalar.cmd.' }
    if (-not (Test-Path -LiteralPath (Join-Path $Frontend 'node_modules'))) { throw 'Faltan las dependencias del frontend. Ejecuta primero instalar.cmd.' }
    Update-Path

    $https = Select-String -LiteralPath $EnvApi -Pattern '^\s*SEI_TLS_CERT=\S' -Quiet
    $urlApi = if ($https) { 'https://localhost:8080' } else { 'http://localhost:8080' }

    if (Test-Puerto 8080) {
        throw 'El puerto 8080 ya está ocupado. Cierra el servicio que lo usa antes de iniciar PEI.'
    }
    if (Test-Puerto 5173) {
        throw 'El puerto 5173 ya está ocupado. Cierra el servicio que lo usa antes de iniciar PEI.'
    }
    Write-Host 'Abriendo la API (la primera vez tarda en compilar)...'
    Start-Ventana 'PEI · API' $Backend 'go run ./cmd/sei-api'
    if (-not (Wait-Puerto 8080 180)) { throw 'La API no respondió en 3 minutos. Revisa el error en su ventana.' }
    Write-Host "API lista: $urlApi/docs"

    if (-not (Test-Puerto 5173)) {
        $comandoFront = 'npm.cmd run dev'
        if ($https) {
            $mkcert = Get-Command mkcert -ErrorAction SilentlyContinue
            if (-not $mkcert -and $env:LOCALAPPDATA) {
                $rutaMkcert = Join-Path $env:LOCALAPPDATA 'Microsoft\WinGet\Links\mkcert.exe'
                if (Test-Path -LiteralPath $rutaMkcert -PathType Leaf) { $mkcert = Get-Item -LiteralPath $rutaMkcert }
            }
            if ($mkcert) {
                $rutaMkcert = if ($mkcert.Source) { $mkcert.Source } else { $mkcert.FullName }
                $ca = Join-Path ((& $rutaMkcert -CAROOT) | Select-Object -First 1) 'rootCA.pem'
                $comandoFront = "`$env:NODE_EXTRA_CA_CERTS = '" + $ca.Replace("'", "''") + "'; npm.cmd run dev"
            } else {
                Write-Host 'Aviso: no se encontró mkcert; Vite podría rechazar el certificado de la API.' -ForegroundColor Yellow
            }
        }
        Write-Host 'Abriendo la interfaz...'
        Start-Ventana 'PEI · Interfaz' $Frontend $comandoFront
        if (-not (Wait-Puerto 5173 60)) { throw 'La interfaz no respondió en 1 minuto. Revisa el error en su ventana.' }
    } else {
        throw 'El puerto 5173 fue ocupado durante el arranque. Revisa el servicio que lo usa.'
    }

    Start-Process 'http://127.0.0.1:5173'
    Write-Host ''
    Write-Host 'PEI está corriendo en http://127.0.0.1:5173' -ForegroundColor Green
    Write-Host 'Para detenerlo, cierra las ventanas "PEI · API" y "PEI · Interfaz".'
    Write-Host 'No des clic dentro de ellas: en Windows, seleccionar texto pausa el programa.'
} catch {
    Write-Host ('ERROR: ' + $_.Exception.Message) -ForegroundColor Red
    exit 1
}
