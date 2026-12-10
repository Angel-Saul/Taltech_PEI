# Revisión de vulnerabilidades (CVE) de las dependencias · PEI

Rúbrica: **Unidad II · Gestión de amenazas** (revisión de vulnerabilidades CVE de las dependencias actuales).

## 1. Inventario de dependencias (2026-12-08)

### Backend: `backend/go.mod`

| Módulo | Versión | Uso en PEI | Tipo |
|---|---|---|---|
| Go (compilador y biblioteca estándar) | 1.27.4 (equipo); `go.mod` pide 1.25.0 | `net/http`, `crypto/tls`, `crypto/rand`, `database/sql`, JWT propio | Lenguaje |
| `github.com/go-sql-driver/mysql` | v1.10.2 | Driver de MySQL | Directa |
| `go.mongodb.org/mongo-driver/v2` | v2.10.1 | Auditoría en MongoDB | Directa |
| `golang.org/x/crypto` | v0.54.0 | bcrypt | Directa |
| `filippo.io/edwards25519`, `github.com/klauspost/compress`, `github.com/xdg-go/scram`, `github.com/xdg-go/stringprep`, `github.com/youmark/pkcs8`, `golang.org/x/sync`, `golang.org/x/text` | ver `go.mod` | Las arrastran los drivers | Indirectas |

El backend tiene **3 dependencias directas**. JWT, CORS, límite de peticiones, validación y router usan la biblioteca estándar, a propósito, para reducir la superficie de ataque.

### Frontend: `frontend/package-lock.json` (87 paquetes en total)

| Paquete | Versión instalada | Uso |
|---|---|---|
| `vue` | 3.5.46 | Interfaz (llega al navegador) |
| `vue-router` | 4.6.5 | Rutas (llega al navegador) |
| `vite` | 6.4.6 | Servidor de desarrollo y compilación (no llega al navegador) |
| `@vitejs/plugin-vue` | 5.2.4 | Compilación |
| `esbuild` | 0.25.12 | Compilación |
| `rollup` | 4.68.8 | Compilación |
| `postcss` | 8.5.33 | Compilación |

### Infraestructura

| Componente | Versión | Cómo revisarla |
|---|---|---|
| MySQL Server | 9.5.0 | [Oracle Critical Patch Updates](https://www.oracle.com/security-alerts/) |
| MongoDB | _(anotar `mongod --version`)_ | [MongoDB Security Alerts](https://www.mongodb.com/resources/products/mongodb-security-alerts) |
| Node.js / npm | 22.23.2 / 11.9.0 | [Node.js security releases](https://nodejs.org/en/blog/vulnerability) |
| Windows 11 | _(anotar `winver`)_ | Windows Update |

## 2. Herramientas y método

| Herramienta | Base de datos | Por qué esta |
|---|---|---|
| `govulncheck` (oficial del equipo de Go) | [vuln.go.dev](https://vuln.go.dev), con CVE y GHSA | Analiza el código y reporta solo las vulnerabilidades en funciones que **PEI realmente llama**, así evita falsos positivos |
| `npm audit` | [GitHub Advisory Database](https://github.com/advisories) | Viene con npm y revisa todo el árbol de `package-lock.json` |
| `go list -m -u all`, `npm outdated` | Registros de Go y npm | Muestran qué actualizaciones existen aunque no tengan CVE |

**Script:** `backend/scripts/auditar_dependencias.ps1`. Ejecuta todo lo anterior, instala `govulncheck` si falta y guarda un reporte fechado en `docs/seguridad/reportes/CVE_AAAAMMDD_HHMM.md`. No cambia ninguna dependencia.

```powershell
cd $HOME\Documents\Taltech_PEI\backend
.\scripts\auditar_dependencias.ps1
```

**Frecuencia:** cada mes, antes de cada evento y cada vez que se agregue o actualice una dependencia.

**Criterio de atención:**

| Severidad (CVSS) | ¿Afecta código que PEI usa? | Plazo |
|---|---|---|
| Crítica o alta (7.0 o más) | Sí (govulncheck la marca como alcanzable, o es dependencia de producción en npm) | Actualizar en **48 horas** |
| Media | Sí | Próxima revisión mensual |
| Cualquiera | No (solo de desarrollo o no alcanzable) | Registrar y actualizar en la siguiente versión |

Cada hallazgo y su corrección se anotan en `BITACORA_PARCHES.md`.

## 3. Resultados

### Revisión 1: 2026-12-08 20:00 (commit `b602707`, rama `Luis`)

Reporte completo: `docs/seguridad/reportes/CVE_20261208_2000.md`.

| Herramienta | Resultado |
|---|---|
| govulncheck (backend, Go 1.27.4, 11 módulos y la biblioteca estándar) | **0 vulnerabilidades alcanzables.** 0 en los paquetes importados. 4 en un módulo requerido, pero en paquetes que PEI no usa |
| npm audit (frontend, todas las dependencias) | **0 vulnerabilidades** |
| npm audit `--omit=dev` (lo que llega al navegador) | **0 vulnerabilidades** |

**Hallazgos a nivel de módulo (no alcanzables).** Todos están en `golang.org/x/crypto` v0.54.0, en los paquetes `ssh` y `openpgp`. PEI solo importa `golang.org/x/crypto/bcrypt` (`internal/auth/password.go`), por eso govulncheck no encuentra llamadas a las funciones afectadas.

| ID | Paquete afectado | Descripción | Corregido en | ¿Alcanzable? | Acción |
|---|---|---|---|---|---|
| [GO-2026-6355](https://pkg.go.dev/vuln/GO-2026-6355) | `x/crypto/ssh` | DoS por canal establecido bloqueado | v0.56.0 | No | Actualizar a v0.60.0 |
| [GO-2026-6354](https://pkg.go.dev/vuln/GO-2026-6354) | `x/crypto/ssh` | DoS por canal no decidido bloqueado | v0.56.0 | No | Actualizar a v0.60.0 |
| [GO-2026-6303](https://pkg.go.dev/vuln/GO-2026-6303) | `x/crypto/ssh` | No se aplica la opción `source-address` en autenticación sin llave pública | v0.55.0 | No | Actualizar a v0.60.0 |
| [GO-2026-5932](https://pkg.go.dev/vuln/GO-2026-5932) | `x/crypto/openpgp` | Paquete sin mantenimiento e inseguro por diseño | posterior a v0.58.1 | No | Actualizar a v0.60.0 |

Según el criterio de la sección 2, son hallazgos **no alcanzables**: no son urgentes y se corrigen en la siguiente actualización. Aun así, se aplica la actualización a `golang.org/x/crypto` v0.60.0, porque elimina los 4 avisos del módulo y es un cambio menor (v0.x, misma API de `bcrypt`).

**Actualizaciones disponibles sin CVE:**

| Paquete | Actual | Disponible | Decisión |
|---|---|---|---|
| `golang.org/x/crypto` | v0.54.0 | v0.60.0 | **Actualizar** (corrige los 4 avisos anteriores) |
| `github.com/go-sql-driver/mysql` | v1.10.2 | v1.11.0 | Actualizar (versión menor; correr las pruebas de integración) |
| `vue` | 3.5.46 | 3.5.47 | Actualizar (parche, rango `^3.5`) |
| `vite` | 6.4.6 | 8.4.2 | **No por ahora:** cambio de versión mayor; se planea aparte con pruebas del frontend |
| `@vitejs/plugin-vue` | 5.2.4 | 6.1.1 | No por ahora (va junto con vite) |
| `vue-router` | 4.6.5 | 5.6.1 | No por ahora (versión mayor) |

### Revisión 2: 2026-12-08 20:02, después de aplicar los parches 9 y 10

Reporte: `docs/seguridad/reportes/CVE_20261208_2002.md`.

| Cambio aplicado | Resultado |
|---|---|
| `golang.org/x/crypto` v0.54.0 → v0.60.0 y `go-sql-driver/mysql` v1.10.2 → v1.11.0 (`go get` + `go mod tidy`) | govulncheck: **«No vulnerabilities found»**. Desaparecieron los 4 avisos de módulo |
| Pruebas | `go vet`, `go test ./...` y las 25 pruebas de integración pasan |
| npm audit | **0 vulnerabilidades** |

Nota: `go mod tidy` subió la directiva de `go.mod` de `go 1.25.0` a `go 1.26.0`, porque `x/crypto` v0.60.0 la requiere. Para compilar el backend ahora se necesita **Go 1.26 o superior**; actualiza ese requisito en `INSTALACION.md` y en `backend/README.md`.

## 4. Evidencias para la bitácora

> 📸 **Evidencia 1:** la consola al terminar `auditar_dependencias.ps1`, con el resumen.
>
> 📸 **Evidencia 2:** el reporte `docs/seguridad/reportes/CVE_….md` abierto (sección de govulncheck).
>
> 📸 **Evidencia 3:** la sección de `npm audit` del reporte.
>
> 📸 **Evidencia 4:** si hubo hallazgos, el `go.mod` o `package-lock.json` antes y después de actualizar, y una nueva corrida del script sin hallazgos.
>
> 🔗 **Enlace GitHub:** `backend/scripts/auditar_dependencias.ps1` y la carpeta `docs/seguridad/reportes/`.
