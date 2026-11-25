# Auditoría del frontend · PEI

Corte: 2026-11-24, rama `Luis`, sobre `4ea62e8`. Este documento reúne en un solo archivo la auditoría, el inventario de pantallas, la matriz de trazabilidad, la integración con la API, las pruebas, el rendimiento y la accesibilidad, para no duplicar información.

**Cómo leer los estados:**

- **Verificado** · Probado en este corte con Chrome headless o `node --test`.
- **Estático** · Comprobado en el código y en OpenAPI, sin ejecutarlo.
- **Bloqueado** · No se pudo probar. Ver §6.

## 1. Estado inicial

- La SPA usa Vue 3.5 + Vite 6 + Vue Router 4 y no tiene Pinia. Casi toda la UI está en `src/App.vue`, de unos 106 KB y con líneas muy largas.
- Los 91 llamados de la UI coinciden con rutas y métodos de `backend/api/openapi.yaml`. Las 93 operaciones del contrato tienen interfaz, salvo `/health` y `/health/live`. Los contratos JSON revisados coinciden con los handlers de Go:

  | Operación | Campos |
  |---|---|
  | Contraseña | `password_actual`, `password_nueva` |
  | Restablecer | `token`, `password` |
  | Resultados | `resultados` |
  | Estatus | `estatus`, `motivo` |

- No había pruebas de frontend, manifest, service worker ni favicon. La marca era una «P» tipográfica.

### Defectos encontrados y corregidos

| Prioridad | Defecto | Causa | Corrección |
|---|---|---|---|
| P0 | Expulsión de todas las sesiones al vencer el access token (1 h) | `api.js` renovaba una vez por cada 401. El dashboard lanza 3 peticiones en paralelo; el 2.º refresh reutiliza el token y el backend revoca todas las sesiones del usuario. | Renovación *single-flight* compartida. Aviso de expiración único. |
| P0 | Error falso «No se pudo conectar» en `/login`, y peticiones públicas en `/app` | `onMounted` corría antes de que el router resolviera la ruta y cargaba la portada. | `await router.isReady()` |
| P1 | RN-10: los permisos por usuario no se reflejaban en el menú | La navegación dependía solo del rol. | El menú une las secciones del rol con las secciones de los permisos extra. |
| P1 | Una URL privada sin permiso mostraba la vista hasta el 403 | Sin guardia en el cliente | Redirige a `/app` y muestra una advertencia. La API sigue autorizando cada operación. |
| P1 | RN-06: la suma de ponderaciones no se veía mientras se editaba | Solo se mostraba `suma_ponderacion` guardada. | Indicador en vivo (OK / faltan / sobran). |
| P1 | RN-08: el puntaje no se actualizaba durante la captura | Solo se mostraba el puntaje guardado. | Cálculo en vivo con la fórmula del trigger `trg_detalles_bi`: `ROUND(ponderacion·porcentaje/100, 2)` por criterio. |
| P1 | RN-18: no había PWA | — | Manifest, iconos y `sw.js`, que solo guarda la interfaz estática. |
| P1 | Preselección sin manejo de errores | Una promesa sin `catch` | `try/catch`, estado de carga y confirmación al aplicar. |
| P2 | Uso de `confirm()` y `prompt()` nativos (12 sitios) | — | `confirmDialog()` accesible, con campo de motivo validado. |
| P2 | Mensajes que podían filtrar detalles internos en 5xx | El mensaje del servidor se mostraba tal cual. | Mensajes por código HTTP. En 5xx se muestra un texto genérico. |
| P2 | Una petición por tecla en los buscadores | `watch` sin pausa | Debounce de 300 ms y descarte de respuestas obsoletas en `load()`. |
| P2 | La portada mostraba «aparecerán aquí» con la API caída | El estado vacío y el error no se distinguían. | Estado «no disponible» propio. |
| P2 | Contraste por debajo de AA | `--muted` sobre canvas daba 4.11:1 y `--amber-ink` sobre amber 4.40:1. | `#6e6b7d` (≥4.68:1) y `#96620f` (4.61:1). |

## 2. Inventario de pantallas

Todas las vistas viven en `App.vue`, salvo `HomeEventShowcase`. Ninguna pantalla es redundante ni obsoleta. Las funciones faltantes corresponden a mejoras, no a pantallas ausentes.

**Pantallas públicas**

| Ruta | Pantalla | Rol | Endpoints principales | Estado |
|---|---|---|---|---|
| `/` | Inicio | Visitante | `GET /eventos`, `GET /proyectos` | Verificado sin API (estado de error); con datos, estático |
| `/eventos`, `?id=` | Catálogo y detalle de evento | Visitante | `GET /eventos/{id}`, `/convocatoria`, `/proyectos` | Estático |
| `/proyectos`, `?id=` | Proyectos públicos | Visitante | `GET /proyectos/{id}` | Estático |
| `/ods` | ODS y proyectos por ODS | Visitante | `GET /ods` | Estático |
| `/ranking` | Resultados publicados | Visitante | `GET /eventos/{id}/resultados` | Estático |

**Acceso y cuenta**

| Ruta | Pantalla | Rol | Endpoints principales | Estado |
|---|---|---|---|---|
| `/login` | Inicio de sesión y canje de enlace | Todos | `POST /auth/login`, `POST /auth/enlace` | Verificado (render y sin peticiones al cargar) |
| `/recuperar`, `/restablecer` | Recuperación de contraseña | Todos | `POST /auth/recuperar`, `POST /auth/restablecer` | Verificado (render) |
| `/evaluar#token=` | Acceso del evaluador por enlace o QR | Evaluador | `POST /auth/enlace` | Estático |

**Área de trabajo**

| Ruta | Pantalla | Rol (permiso) | Endpoints principales | Estado |
|---|---|---|---|---|
| `/app` | Resumen por rol | Todos | `eventos`, `proyectos`, `usuarios`, `mis-evaluaciones` | Navegación verificada; datos, estático |
| `/app/eventos` | Eventos y convocatorias | `eventos.gestionar` | CRUD de eventos, `estado`, `convocatoria`, `publicar` / `despublicar`, `preseleccion` | Estático |
| `/app/proyectos` | Proyectos: equipo, ODS, evidencias, estatus, historial | `proyectos.registrar` / `ver_todos` / `cambiar_estatus`, integrantes | `proyectos/*`, `evidencias/*`, `historial` | Estático |
| `/app/usuarios` | Personas: usuarios, estudiantes y evaluadores, permisos | `usuarios.gestionar` | `usuarios`, `estudiantes`, `evaluadores`, `roles/*/permisos`, `usuarios/*/permisos`, `password-temporal` | Estático |
| `/app/catalogos` | Carreras, grupos, ODS y roles | `catalogos.gestionar` | `carreras`, `grupos`, `ods`, `roles` | Estático |
| `/app/rubricas` | Rúbricas y criterios (RN-06) | `rubricas.gestionar` | `eventos/*/rubricas`, `rubricas/*` | Estático |
| `/app/asignaciones` | Evaluadores y enlaces | `evaluadores.asignar` | `asignaciones`, `enlaces` | Estático |
| `/app/evaluaciones` | Captura de evaluaciones (RN-08) | `evaluaciones.capturar` | `mis-evaluaciones`, `evaluaciones/*` (detalles, completar, reabrir) | Sección verificada; captura, estática |
| `/app/resultados` | Ranking, estadísticas y publicación | `reportes.ver` / `resultados.publicar` | `ranking`, `estadisticas`, `resultados/*` | Estático |
| `/app/auditoria` | Bitácora (RN-05) | `reportes.ver` | `GET /auditoria` | Estático |
| `/app/perfil` | Perfil, seguridad y cambio obligatorio de contraseña | Todos | `auth/me`, `auth/password`, `auth/permisos` | Verificado (render) |

## 3. Matriz de trazabilidad (reglas de negocio)

Fuente: `Documentacion/Reglas de Negocio.pdf` v1.0. La columna «Backend» resume `backend/README.md` y las pruebas de integración registradas el 2026-11-23, que no se volvieron a ejecutar aquí.

| RN | Regla | Rol / permiso | Pantalla | Endpoint | Frontend | Evidencia |
|---|---|---|---|---|---|---|
| 01 | Evaluación por proyectos | — | Proyectos y evaluaciones | — | Conceptual | — |
| 02 | Preselección automática | `proyectos.cambiar_estatus` | Eventos (simular / aplicar) | `POST /eventos/{id}/preseleccion?simular=` | Estático; manejo de errores corregido | `App.vue` `doPreselection` |
| 03 | Rúbrica digital única por evento | `rubricas.gestionar` | Rúbricas | `/eventos/{id}/rubricas` | Estático | — |
| 04 | Puntaje automático | — | Evaluaciones | Triggers y `completar` | Estático | Backend: promedio final |
| 05 | Trazabilidad | `reportes.ver` | Auditoría e historial | `/auditoria`, `/proyectos/{id}/historial` | Estático | Outbox → Mongo |
| 06 | Ponderación 100 % | `rubricas.gestionar` | Rúbricas | `PUT /rubricas/{id}/criterios`, `publicar` | Indicador en vivo; la API valida | `draftWeight` |
| 07 | Rúbricas por evento | `rubricas.gestionar` | Rúbricas (selector de evento) | `/eventos/{id}/rubricas` | Estático | — |
| 08 | Puntaje dinámico | `evaluaciones.capturar` | Evaluaciones | — (cálculo en el cliente) | Implementado, sin E2E | `liveScore` |
| 09 | Cuatro roles | — | Menú por rol | `/auth/me` | **Verificado** | `nav-test`: 6/6 |
| 10 | RBAC + permisos por usuario | Todos | Menú y guardia de sección | Toda la API | **Verificado en UI**; la API autoriza | `nav-test` |
| 11 | JWT 1 h / refresh 7 d | — | Sesión | `/auth/refresh` | **Verificado** (single-flight) | `tests/api.test.mjs`: 4/4 |
| 12 | Correo único | `usuarios.gestionar` | Personas | 409 `conflicto` | Se muestra como advertencia | — |
| 13 | Convocatoria ligada a evento | `eventos.gestionar` | Eventos | `/eventos/{id}/convocatoria` | Estático | — |
| 14 | Carrera y estatus del proyecto | — | Proyectos | — | Estático | — |
| 15 | Fechas y estados del evento | `eventos.gestionar` | Eventos | `PATCH /eventos/{id}/estado` | Estático | — |
| 16 | Mobile first | Evaluador | Todas | — | Sin desbordamiento a 390, 768, 1280 y 1440 px; avisos abajo en móvil | Capturas |
| 17 | Captura en menos de 2 min | Evaluador | Evaluaciones | — | No medido | — |
| 18 | PWA con caché | — | Todas | — | **Verificado** (carga sin conexión) | `pwa-test`: 5/5 |

## 4. Integración con la API

| Tema | Comportamiento |
|---|---|
| Configuración | `VITE_API_URL` (por defecto `http://localhost:8080`). CORS acepta `http://localhost:5173` y `vite.config.js` usa `127.0.0.1:5173`: comprueba que el origen coincida. |
| Cliente único | `src/api.js` agrega Bearer y `cache: no-store`, maneja 204 y JSON/FormData, y acepta `AbortSignal` en `get`. |
| Errores | Se normalizan a `{status, code, details, network}`. Los mensajes 400–503 están en español. En 5xx no se muestra el mensaje del servidor. |
| Respuestas en la UI | 409/422 aparecen como advertencia, con hasta 3 detalles de campo. Un fallo de red ofrece «Reintentar». |
| Sesión | Se guarda en `localStorage` (`pei.session.v1`). Al expirar se avisa una vez, se cierran los modales y se redirige a `/login`. |
| Endpoints de autenticación públicos | `login`, `refresh`, `logout`, `enlace`, `recuperar` y `restablecer` nunca disparan una renovación. |
| Riesgo pendiente | El token en `localStorage` queda expuesto ante XSS. No hay `v-html` con datos de la API, solo los iconos estáticos de `AppIcon`. Mover la sesión a una cookie `HttpOnly` requiere cambiar el backend. |

## 5. Pruebas ejecutadas

| Prueba | Herramienta | Resultado |
|---|---|---|
| Cliente HTTP: refresh *single-flight*, expiración única, 5xx sin detalle, red caída | `npm test` (`node --test tests/api.test.mjs`) | **4/4 aprobadas** |
| Compilación de SFC y bundle | `@vue/compiler-sfc` del proyecto + esbuild (Linux) | **Aprobada**, sin errores ni advertencias |
| Diálogo y avisos (rol, foco, Tab atrapado, Escape, devolución de foco, motivo ≥5, duplicados, `aria-live`) | Chrome headless (puppeteer) | **14/14 aprobadas** |
| Navegación por rol y permisos, y guardia de secciones | Chrome headless con sesiones sintéticas, sin backend | **6/6 aprobadas** |
| PWA: SW activo, manifest e iconos, favicon, interfaz sin conexión, caché sin `/api` | Chrome headless | **5/5 aprobadas** |
| Desbordamiento horizontal a 390, 768, 1280 y 1440 px (inicio, eventos, ODS, login, recuperar) | Chrome headless | **Aprobada** (0 px) |
| `npm run build` (Vite) | — | **Bloqueada**: los binarios de Rollup y esbuild en `node_modules` son de Windows |
| Flujos contra la API real (login, CRUD, preselección, rúbricas, evaluación, resultados) | — | **Bloqueada**: no había Go, MySQL ni MongoDB accesibles desde la sesión |

Las capturas están en `docs/evidencias/frontend-2026-11-24/`. Las que dicen «sin API» muestran el comportamiento real con el backend apagado.

Las pruebas headless se ejecutaron sobre el bundle de esbuild, no sobre el de Vite. Los scripts están en `docs/evidencias/frontend-2026-11-24/scripts/`; requieren puppeteer y Chrome, que no son dependencias del proyecto.

## 6. Pendiente de verificar en el equipo del usuario

```powershell
cd frontend
npm test
npm run build
npm run dev   # con el backend en marcha: go run ./cmd/sei-api
```

Recorrido mínimo, con los datos de demostración, en una base de prueba:

1. Iniciar sesión con cada rol.
2. Dejar vencer el access token, o forzar un 401, con el dashboard abierto: no debe cerrarse la sesión.
3. Simular y aplicar la preselección.
4. Editar criterios hasta que sumen 100 y publicar la rúbrica.
5. Capturar una evaluación y comprobar que el puntaje en vivo coincide con el guardado.
6. Completar y reabrir una evaluación.
7. Publicar resultados.

## 7. Rendimiento

Medido con esbuild y minificación. No es idéntico a Vite, pero la comparación entre ambos cortes es válida.

| Recurso | Antes (min / gzip) | Después (min / gzip) |
|---|---|---|
| JS | 213.7 KiB / 65.8 KiB | 233.0 KiB / 73.1 KiB |
| CSS | 64.5 KiB / 14.6 KiB | 68.8 KiB / 15.4 KiB |

El aumento de unos 7 KiB gzip viene de los avisos, las transiciones, la marca en línea y las reglas en vivo. Los iconos PWA pesan en total menos de 60 KB y el favicon SVG unos 0.4 KB.

- **Peticiones:** se eliminaron las solicitudes públicas que se lanzaban al abrir `/login` y `/app`, y las peticiones por tecla en los buscadores.
- **No medido:** LCP, INP y CLS no se midieron con datos reales porque requieren el backend; no se reportan cifras.
- **Pendiente:** dividir `App.vue` en vistas con carga diferida por ruta, que es la mayor oportunidad de reducir la carga inicial.

## 8. Accesibilidad (WCAG 2.2 AA como referencia; evaluación parcial)

**Corregido y verificado:**

- Diálogos con `role=alertdialog` y `aria-modal`, foco inicial en la acción segura, Tab atrapado, Escape y devolución del foco.
- Avisos con `aria-live` (`role=alert` solo en errores), icono y título además del color, y botón de cierre etiquetado.
- Contraste de `--muted` y `--amber-ink`.
- El puntaje en vivo usa `aria-live`.
- Se respeta `prefers-reduced-motion` en avisos y skeletons.

**Pendiente:**

- Auditoría con lector de pantalla y con zoom al 200 %.
- Textos auxiliares de 10–11 px en `style.css`.
- Las etiquetas de algunos `select` dependen de su `placeholder`.
- El indicador «API local» siempre está en verde, aunque la API no esté disponible.
- La métrica fija «En línea» en la portada.

## 9. Revisión de espaciado y maquetación (2026-11-24, navegador integrado en Windows)

Se recorrieron las 6 pantallas públicas, las 3 de acceso y las 11 secciones privadas a 375, 768 y 1280 px. Se usó un script que detecta solapes entre elementos, contenido fuera del viewport, texto recortado, botones a menos de 6 px y áreas táctiles pequeñas.

Las pantallas privadas se dibujaron con **respuestas de la API simuladas en la pestaña** (fetch reemplazado temporalmente), porque el backend no estaba en marcha. Esto valida la maquetación, no el funcionamiento. El cálculo del puntaje en vivo (RN-08) dio 45 = 30 + 25 × 0.60.

| Pantalla | Problema | Corrección (`design-system.css` / `App.vue`) |
|---|---|---|
| Tablas de Proyectos y Evaluadores | Botones de ícono apilados y pegados (0 px) | `td > .icon-button + .icon-button` con 6 px y `nowrap` |
| Auditoría | Filtros «Hasta» y «Aplicar» fuera del ancho a 1280 px | `.app-toolbar` con salto de línea |
| Personas | El avatar se encogía y se cortaba con nombres largos | `flex: none` en avatares e íconos |
| Barra lateral | Con 10 secciones, la tarjeta de ayuda chocaba con el menú | Scroll interno delgado, `nowrap` y separación |
| Resultados | Las tablas de estadísticas se forzaban a 680 px y su scroll chocaba con el título siguiente | Las tablas de 4 columnas o menos se adaptan; margen entre tabla y título |
| Resumen (móvil) | Las filas de actividad medían 474 px en una tarjeta de 320 y se cortaba la insignia de estado | `minmax(0, 1fr)` en `.activity-list` |
| Eventos (768 px) | Los botones de la tarjeta se salían por la derecha | `.event-card-actions` con salto de línea |
| Títulos (`h3`, cifras, avatares) | Se veían en serif: `style.css` usa Manrope y DM Sans sin cargarlas | `@font-face` local con Trebuchet MS y Segoe UI, sin descargas |
| Login (móvil) | Los beneficios en 3 columnas pasaban el texto por debajo de la palomita | Una columna con el ícono alineado |
| Encabezado (móvil) | Botón de menú de 34×22 px; «Volver al inicio» de 14 px de alto | 44×44 px y 32 px de alto; cerrar aviso a 32 px |
| Portada, Eventos y Proyectos públicos | «No hay eventos» o «Sin resultados» aparecían con la API caída | Mensaje de «no disponible» cuando hay error de conexión |
| Navegación | El título «Proyectos asignados» aparecía al administrador; la guardia bloqueaba `/app/evaluaciones` aunque tuviera el permiso | `isEvaluator` excluye al rol administrativo; sección «Mis evaluaciones» por permiso |
| Accesibilidad | 15 botones de solo ícono sin `aria-label` | `aria-label` agregado |

**Resultado:** 0 solapes, 0 contenido fuera del viewport y 0 desbordamiento horizontal de página en todas las pantallas y anchos revisados. Las tablas anchas (5 columnas o más) conservan el scroll horizontal dentro de su contenedor, a propósito.

**Pendiente:**

- En móvil, la tabla de Proyectos obliga a desplazarse para llegar a las acciones. Una vista de tarjetas sería mejor para RN-16.
- Los campos del editor de criterios solo tienen placeholder, sin etiqueta visible.
- La revisión con datos reales queda para cuando el backend esté en marcha.

## 10. Prueba con el backend real por rol (2026-11-24)

Backend `sei-api` 0.8.0-dev con MySQL (`0004_v4`), MongoDB y Outbox en estado `ok`. Usuarios de demostración: administrador, coordinador (organizador), docente (evaluador) y estudiante.

Primero se probaron las peticiones de cada sección directamente contra la API. Después se recorrió la interfaz en el navegador integrado: login con el formulario, cada sección del menú, primer detalle o modal de solo lectura, perfil y cierre de sesión. No se crearon, editaron ni borraron datos.

Para que el navegador integrado alcanzara la API se agregó un proxy de Vite (`/api` → `localhost:8080`). Ese navegador bloquea las peticiones entre orígenes locales.

**Defectos encontrados y corregidos:**

| Rol | Defecto | Corrección |
|---|---|---|
| Coordinador | **Alerta de permiso al entrar:** el Resumen pedía `/usuarios` (403, sin `usuarios.gestionar`) y el `Promise.all` vaciaba el panel | Solo se pide con ese permiso; el indicador cambia a «Eventos en el catálogo» |
| Evaluador | Indicadores y tabla «Mis evaluaciones» leían `estado` y `evaluaciones_completadas`, que la API no envía; las evaluaciones completadas salían como «0 completas · En proceso» | Se calculan desde `evaluaciones[]` (`completedCount`, `evaluationState`, `evaluationDone`) |
| Todos | «Roles disponibles: 3» fijo | 4 roles (RN-09) |
| Evaluador y estudiante | El detalle del proyecto pedía `/estudiantes` (403 silencioso) | Solo con `usuarios.gestionar` o `proyectos.registrar` |
| Visitante | **Datos privados tras cerrar sesión:** `/proyectos` exige sesión (401) y la página pública mostraba los proyectos cargados por la sesión anterior | `clearPrivateData()` al cerrar o expirar la sesión; los visitantes ven «Inicia sesión para consultar proyectos» sin llamar a la API |
| Visitante | «Inicio» marcado como activo en todas las páginas públicas | Solo se marca en la ruta exacta `/` |

**Resultado en la interfaz:** 0 alertas y 0 peticiones fallidas en todas las secciones de los 4 roles. El cierre de sesión borra la sesión y los datos en memoria. Las páginas públicas (inicio, eventos y su detalle, ODS, resultados) cargan datos reales.

**Cambio de backend, aprobado por el usuario y pendiente de compilar:** consultar estudiantes (`GET /estudiantes` y `GET /estudiantes/{id}`) ahora permite `usuarios.gestionar` **o** `proyectos.registrar`. Así el coordinador puede armar equipos al registrar proyectos. Crear y editar estudiantes sigue siendo solo del administrador.

Archivos modificados: `internal/usuarios/handler.go`, la matriz RBAC (`internal/server/rbac_test.go`), `api/openapi.yaml` y `backend/README.md`. Falta ejecutar `go vet ./...` y `go test ./...` en el equipo del usuario.

## 11. Rediseño de la portada (2026-11-24)

La portada pasó al componente `src/components/PublicHome.vue`; `HomeEventShowcase.vue` se eliminó porque ya no se usaba. Todo el contenido sale de endpoints públicos: `GET /eventos`, `GET /ods` y `GET /eventos/{id}/resultados`. La portada ya no llama a `/proyectos`, que da 401 a los visitantes.

- **Héroe:** muestra las etapas reales del evento destacado (registro, preselección, evaluación y resultados) con sus fechas, y marca la etapa de hoy con el punto menta de la marca. El estado se calcula con las fechas en la zona local, por ejemplo «Registro abierto hasta el 30 nov».
- **Cifras:** el texto fijo «En línea» se sustituyó por el estado real del registro. Se agregó «ODS con proyectos». Si no hay conexión, las cifras muestran «—».
- **Qué puedes hacer en PEI:** acciones concretas para estudiantes, evaluadores y visitantes. Reemplaza la lista «01/02/03», que no era una secuencia.
- **Resultados:** podio con los resultados publicados más recientes.
- **ODS:** mosaico de los 17 con sus colores oficiales, sin íconos, y el número de proyectos de cada uno. En cada cuadro se usa la tinta de mayor contraste. Un cuadro 18 enlaza a /ods, de modo que la cuadrícula queda completa en 6, 3 y 2 columnas.

**Verificación:** con datos reales en el navegador integrado a 1280, 768 y 375 px, sin solapes, contenido fuera de pantalla ni desbordamiento. Sin API, el estado de error se ve correcto. El único movimiento es el llenado de la línea de etapas al cargar, y respeta `prefers-reduced-motion`.

**Pendiente:** queda CSS sin uso de la portada anterior (`.hero`, `.feature-section`, `.home-showcase`) en `style.css` y `design-system.css`.
