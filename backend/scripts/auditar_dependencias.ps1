<#
.SYNOPSIS
  Revisa las dependencias de PEI contra bases de vulnerabilidades (CVE / GHSA / GO-) y
  guarda un reporte fechado en docs\seguridad\reportes\.

.DESCRIPTION
  Backend (Go):    govulncheck ./...  (base oficial vuln.go.dev; solo reporta lo que el código
                   realmente llama, no cada módulo presente) + go list -m -u all (actualizaciones).
  Frontend (npm):  npm audit (base GitHub Advisory) + npm outdated.
  El reporte incluye las versiones de Go, Node y npm, y la salida completa de cada herramienta.
  No cambia ninguna dependencia: las correcciones se aplican a mano y se anotan en
  docs\seguridad\BITACORA_PARCHES.md.

.EXAMPLE
  # Desde Taltech_PEI\backend
  .\scripts\auditar_dependencias.ps1
#>
[CmdletBinding()]
param(
    [string]$Repo = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path,
    [switch]$SinInstalar
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

$backend = Join-Path $Repo 'backend'
$frontend = Join-Path $Repo 'frontend'
$salida = Join-Path $Repo 'docs\seguridad\reportes'
New-Item -ItemType Directory -Force -Path $salida | Out-Null
$stamp = Get-Date -Format 'yyyyMMdd_HHmm'
$reporte = Join-Path $salida "CVE_$stamp.md"
$sb = New-Object System.Text.StringBuilder

function Add-Line([string]$t = '') { [void]$sb.AppendLine($t) }

# Ejecuta un comando en una carpeta y devuelve su salida y su código de salida.
function Invoke-Herramienta([string]$dir, [string]$exe, [string[]]$argumentos) {
    Push-Location $dir
    try {
        $prev = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
        $out = & $exe @argumentos 2>&1 | ForEach-Object { "$_" } | Out-String
        $code = $LASTEXITCODE
        $ErrorActionPreference = $prev
        return @{ Salida = $out.TrimEnd(); Codigo = $code }
    } finally { Pop-Location }
}

function Add-Bloque([string]$titulo, [string]$comando, $r) {
    Add-Line "### $titulo"
    Add-Line ''
    Add-Line "Comando: ``$comando`` · código de salida: $($r.Codigo)"
    Add-Line ''
    Add-Line '```text'
    Add-Line $r.Salida
    Add-Line '```'
    Add-Line ''
}

Add-Line "# Revisión de vulnerabilidades de dependencias · $(Get-Date -Format 'yyyy-MM-dd HH:mm')"
Add-Line ''
Add-Line "Equipo: $env:COMPUTERNAME · Usuario: $env:USERNAME · Repositorio: $Repo"
$commit = (Invoke-Herramienta $Repo 'git' @('rev-parse', '--short', 'HEAD')).Salida
$rama = (Invoke-Herramienta $Repo 'git' @('rev-parse', '--abbrev-ref', 'HEAD')).Salida
Add-Line "Commit revisado: ``$commit`` (rama ``$rama``)"
Add-Line ''
$resumen = @()

# ---------------------------------------------------------------- Backend (Go)
Add-Line '## Backend (Go)'
Add-Line ''
$go = Get-Command go -ErrorAction SilentlyContinue
if (-not $go) {
    Add-Line '> Go no está instalado o no está en el PATH; se omitió el backend.'
    $resumen += 'Go: omitido'
} else {
    Add-Bloque 'Versión de Go' 'go version' (Invoke-Herramienta $backend 'go' @('version'))
    $gv = Get-Command govulncheck -ErrorAction SilentlyContinue
    $gvPath = if ($gv) { $gv.Source } else { Join-Path (& go env GOPATH) 'bin\govulncheck.exe' }
    if (-not (Test-Path -LiteralPath $gvPath) -and -not $SinInstalar) {
        Write-Host 'Instalando govulncheck (herramienta oficial del equipo de Go)...'
        $inst = Invoke-Herramienta $backend 'go' @('install', 'golang.org/x/vuln/cmd/govulncheck@latest')
        if ($inst.Codigo -ne 0) { Write-Warning "No se pudo instalar govulncheck: $($inst.Salida)" }
    }
    if (Test-Path -LiteralPath $gvPath) {
        Write-Host 'Ejecutando govulncheck...'
        $r = Invoke-Herramienta $backend $gvPath @('-show', 'verbose', './...')
        Add-Bloque 'govulncheck (vulnerabilidades alcanzables desde el código)' 'govulncheck -show verbose ./...' $r
        # govulncheck: 0 = sin vulnerabilidades alcanzables, 3 = encontró alguna
        $resumen += switch ($r.Codigo) { 0 { 'Go: sin vulnerabilidades alcanzables' } 3 { 'Go: SE ENCONTRARON vulnerabilidades (ver detalle)' } default { "Go: govulncheck falló (código $($r.Codigo))" } }
    } else {
        Add-Line '> govulncheck no está disponible.'
        $resumen += 'Go: govulncheck no disponible'
    }
    Write-Host 'Buscando actualizaciones de módulos...'
    $r = Invoke-Herramienta $backend 'go' @('list', '-m', '-u', '-f', '{{if not .Indirect}}{{.Path}} {{.Version}}{{if .Update}} -> {{.Update.Version}}{{end}}{{end}}', 'all')
    Add-Bloque 'Módulos directos y actualizaciones disponibles' 'go list -m -u all (solo directos)' $r
}

# ---------------------------------------------------------------- Frontend (npm)
Add-Line '## Frontend (npm)'
Add-Line ''
$npm = Get-Command npm -ErrorAction SilentlyContinue
if (-not $npm -or -not (Test-Path -LiteralPath (Join-Path $frontend 'package-lock.json'))) {
    Add-Line '> npm no está instalado o falta frontend\package-lock.json; se omitió el frontend.'
    $resumen += 'npm: omitido'
} else {
    Add-Bloque 'Versiones de Node y npm' 'node --version; npm --version' @{
        Salida = "node $((Invoke-Herramienta $frontend 'node' @('--version')).Salida)`nnpm $((Invoke-Herramienta $frontend 'npm' @('--version')).Salida)"; Codigo = 0 }
    Write-Host 'Ejecutando npm audit...'
    $r = Invoke-Herramienta $frontend 'npm' @('audit')
    Add-Bloque 'npm audit (todas las dependencias)' 'npm audit' $r
    $resumen += if ($r.Codigo -eq 0) { 'npm: 0 vulnerabilidades' } else { 'npm: SE ENCONTRARON vulnerabilidades (ver detalle)' }
    $r = Invoke-Herramienta $frontend 'npm' @('audit', '--omit=dev')
    Add-Bloque 'npm audit solo de producción (lo que llega al navegador)' 'npm audit --omit=dev' $r
    $r = Invoke-Herramienta $frontend 'npm' @('outdated')
    if (-not $r.Salida) { $r.Salida = '(todas las dependencias están en su última versión compatible)' }
    Add-Bloque 'Dependencias desactualizadas' 'npm outdated' $r
}

# ---------------------------------------------------------------- Resumen
$sbResumen = "## Resumen`r`n`r`n" + (($resumen | ForEach-Object { "- $_" }) -join "`r`n") + "`r`n`r`n" +
    "Siguiente paso: anotar cada hallazgo y su corrección en docs/seguridad/BITACORA_PARCHES.md.`r`n`r`n"
$texto = $sb.ToString()
$i = $texto.IndexOf('## Backend (Go)')
$texto = $texto.Substring(0, $i) + $sbResumen + $texto.Substring($i)
[IO.File]::WriteAllText($reporte, $texto, (New-Object Text.UTF8Encoding $false))

Write-Host ''
$resumen | ForEach-Object { Write-Host "  $_" }
Write-Host ''
Write-Host "Reporte guardado en $reporte"
