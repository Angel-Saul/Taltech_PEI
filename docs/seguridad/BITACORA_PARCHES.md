# Bitácora de parches y actualizaciones · PEI

Rúbrica: **Unidad II · Gestión de amenazas** (bitácora de parches y actualizaciones aplicadas).

Aquí se registra **cada cambio que corrige una vulnerabilidad o reduce un riesgo**: actualizaciones de dependencias, del lenguaje, de las bases de datos o del sistema operativo, y correcciones de seguridad en el código o en la configuración.

## 1. Procedimiento

1. **Detectar.** Ejecuta `backend/scripts/auditar_dependencias.ps1`, revisa los avisos de MySQL, MongoDB y Node, y consulta el análisis de riesgos (`ANALISIS_RIESGOS.md`).
2. **Evaluar.** Revisa la severidad y si afecta código que PEI usa, con el criterio de `REVISION_CVE.md`.
3. **Respaldar.** Ejecuta `backend/scripts/respaldo.ps1` antes de tocar dependencias o bases de datos.
4. **Aplicar** en la rama `Luis`, con un commit por cambio:
   - Go: `go get modulo@version` y luego `go mod tidy`.
   - npm: `npm install paquete@version` o `npm audit fix`. No uses `--force` sin revisar.
   - Go mismo, MySQL o MongoDB: el instalador oficial.
5. **Probar:**

   ```powershell
   go vet ./...
   go test ./...
   go test -tags=integration -count=1 ./internal/integration/
   ```

   Después corre de nuevo `auditar_dependencias.ps1`.
6. **Registrar** el cambio en la tabla de la sección 3 y fusionarlo a `main`.
7. **Si falla,** revierte el commit (`git revert`) y, si hace falta, restaura con `restaurar.ps1`.

## 2. Línea base (versiones al 2026-12-08)

| Componente | Versión |
|---|---|
| Go | 1.27.4 (`go.mod`: `go 1.25.0`; `go 1.26.0` desde el parche 9, porque `x/crypto` v0.60.0 lo exige) |
| go-sql-driver/mysql | v1.10.2 (v1.11.0 desde el parche 10) |
| mongo-driver/v2 | v2.10.1 |
| golang.org/x/crypto | v0.54.0 (v0.60.0 desde el parche 9) |
| vue / vue-router / vite | 3.5.46 / 4.6.5 / 6.4.6 |
| Node.js / npm | 22.23.2 / 11.9.0 |
| MySQL Server | 9.5.0 |
| MongoDB | _(anotar)_ |
| Windows 11 | _(anotar compilación de `winver`)_ |

## 3. Registro

| # | Fecha | Tipo | Componente | Antes → Después | Motivo (CVE / riesgo) | Commit / evidencia | Pruebas | Responsable |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-12-08 | Código | API: transporte | HTTP sin cifrar → HTTPS opcional con TLS 1.2+, solo suites ECDHE con AEAD, HSTS; producción no arranca sin TLS | Riesgo R10 (intercepción) | `b8ac032` `add: Se agregó HTTPS con TLS 1.2 y HSTS` | `TestServeTLS`, `TestTLSConfig`, `TestSecurityHeadersHSTS` | Luis F. Cázarez |
| 2 | 2026-12-08 | Código | Política de contraseñas | 8 caracteres con letra y número → 10 a 72 caracteres con mayúscula, minúscula, número y símbolo; sin palabras comunes ni datos personales | Riesgo R01 (fuerza bruta y diccionario) | `e9c9ec7` `update: Se reforzó la política de contraseñas` | `TestValidatePassword`, `TestChangePassword`, `TestTempPassword`, 25 pruebas de integración ✅ | Luis F. Cázarez |
| 3 | 2026-12-08 | Configuración | `.gitignore` | — → ignora certificados (`*.pem`, `*.key`, `certs/`) y respaldos (`*.7z`, `*.archive.gz`) | Riesgo R12 (filtración de llaves y datos) | `84193bd` | `git check-ignore` | Luis F. Cázarez |
| 4 | 2026-12-08 | Procedimiento | Respaldos | Sin respaldos automatizados → 3-2-1 con SHA-256 y copia en la nube cifrada con AES-256 | Riesgo R13 (pérdida de datos) | `5e32796` | Respaldo y restauración reales del 2026-12-08: conteos idénticos | Luis F. Cázarez |
| 5 | 2026-12-08 | Código | `respaldo.ps1` | El respaldo incluía los GTID del servidor → `--set-gtid-purged=OFF` | Fallo de restauración en otra base | `48e72d0` | Restauración correcta | Luis F. Cázarez |
| 6 | 2026-12-08 | Código | `restaurar.ps1` | Importación con `source` (fallaba con ERROR 1064) → entrada estándar | Fallo de restauración | `a025b80` | Restauración correcta (19 triggers) | Luis F. Cázarez |
| 7 | 2026-12-08 | Configuración | Usuario de MySQL de la API | `root` → **`sei_app`** (solo SELECT, INSERT, UPDATE y DELETE); respaldos y monitor con **`pei_respaldo`** (solo lectura) | **Riesgo R04** (mínimo privilegio) | `.env` (no se versiona; copia anterior en `respaldo.env`); `TestMySQLMinimoPrivilegio`, y `TestMySQLSchemaVersion` cuenta los triggers con `pei_respaldo` | 26 pruebas de integración ✅; respaldo con `pei_respaldo` ✅ | Luis F. Cázarez |
| 8 | 2026-12-08 | Revisión | Dependencias Go y npm | — | Revisión 1 de CVE: govulncheck con **0 vulnerabilidades alcanzables** (4 avisos de módulo en `x/crypto/ssh` y `openpgp`, que PEI no usa); npm audit con **0 vulnerabilidades** | `reportes/CVE_20261208_2000.md` | — | Luis F. Cázarez |
| 9 | 2026-12-08 | Dependencias | `golang.org/x/crypto` (y sus indirectas `x/sync` v0.22.0 → v0.25.0, `x/text` v0.41.0 → v0.44.0) | v0.54.0 → **v0.60.0** | GO-2026-6355, GO-2026-6354, GO-2026-6303, GO-2026-5932 (no alcanzables) | `backend/go.mod`, `go.sum`; reporte después: `reportes/CVE_20261208_2002.md` («No vulnerabilities found») | `go vet`, `go test ./...` e integración ✅ | Luis F. Cázarez |
| 10 | 2026-12-08 | Dependencias | `github.com/go-sql-driver/mysql` | v1.10.2 → **v1.11.0** | Mantenimiento (sin CVE) | `backend/go.mod`, `go.sum` | 25 pruebas de integración contra MySQL ✅ | Luis F. Cázarez |
| 10b | _(pendiente)_ | Dependencias | `vue` | 3.5.46 → 3.5.47 | Mantenimiento (sin CVE) | `frontend/package-lock.json` | `npm run build` | |
| 11 | _(pendiente)_ | Sistema operativo | BitLocker | Disco sin cifrar → XTS-AES 256 | Riesgo R19 | `manage-bde -status` | | |
| 12 | 2026-12-08 | Código | Frontend: vista de evaluación | Al guardar o completar, `resetDraft()` borraba `draft.levels` y la vista quedaba en blanco → el borrador conserva `levels` y `comments` y la evaluación se recarga | Disponibilidad e integridad de la captura (criterio 1) | `frontend/src/App.vue` | Compila con `@vue/compiler-sfc`; prueba manual E-05 | Luis F. Cázarez |
| 13 | 2026-12-08 | Código | CSP de la API, de Swagger y del frontend | Sin CSP → `APICSP`, `DocsCSP` y `frontend/csp.js` | Riesgo R05 (XSS); hallazgos #11, #13 y #14 del pentest | `d2e5a94`, `c5a7fdf`; reportes `PENTEST_20261208_2035/2037` | `TestContentSecurityPolicy`, `npm test`, pentest 26/0 | Luis F. Cázarez |
| 14 | 2026-12-08 | Configuración | Log de la API en archivo | Solo consola → `SEI_LOG_FILE` (consola + archivo) | Monitoreo e investigación de incidentes (Unidad IV) | `cmd/sei-api/main.go`, `config.go` | `TestLogFile` | Luis F. Cázarez |

Los commits 1 a 6 están en la rama `Luis`. Si se reescriben antes de publicarse, actualiza aquí sus identificadores con `git log --oneline Luis`.

## 4. Evidencias para la bitácora

> 📸 **Evidencia 1:** esta tabla con al menos una actualización de dependencia aplicada (fila 8), con el reporte de antes y el de después.
>
> 📸 **Evidencia 2:** `git log --oneline` con los commits citados en la tabla.
>
> 📸 **Evidencia 3:** la salida de las pruebas después de aplicar los cambios.
>
> 🔗 **Enlace GitHub:** el historial de commits de la rama `Luis`.
