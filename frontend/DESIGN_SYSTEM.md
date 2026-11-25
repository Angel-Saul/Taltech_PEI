# Sistema de diseño PEI

Auditoría de los estilos versionados actuales; no modifica ni propone aplicar cambios a la apariencia. El punto de entrada importa style.css y después design-system.css. La segunda hoja define el tema vigente y sobrescribe parte de las reglas anteriores. Está inspirada en los materiales Figma que se añadieron al repositorio.

## Paleta del tema actual

| Token semántico | HEX | RGB | Aplicación observada |
|---|---|---|---|
| Tinta principal, --ink | #171526 | 23, 21, 38 | Texto, encabezados y acción oscura |
| Tinta suave, --ink-soft | #3F3B50 | 63, 59, 80 | Texto enfatizado |
| Texto secundario, --muted | #6E6B7D | 110, 107, 125 | Descripciones/ayuda |
| Texto secundario fuerte, --muted-strong | #5D596E | 93, 89, 110 | Navegación |
| Borde, --line | #E5E1EF | 229, 225, 239 | Divisores/contornos |
| Borde fuerte, --line-strong | #D5CFE4 | 213, 207, 228 | Controles |
| Fondo, --canvas | #F5F2FF | 245, 242, 255 | Lienzo principal |
| Fondo suave, --canvas-soft | #FBFAFF | 251, 250, 255 | Variación de fondo |
| Superficie, --surface | #FFFFFF | 255, 255, 255 | Tarjetas, formularios, modales |
| Superficie tintada, --surface-tint | #F7F5FC | 247, 245, 252 | Paneles secundarios |
| Primario, --primary | #6242D4 | 98, 66, 212 | Acción/enlace/selección |
| Primario fuerte, --primary-strong | #4E30BE | 78, 48, 190 | Hover |
| Primario suave, --primary-soft | #EBE6FF | 235, 230, 255 | Fondo activo/iconos |
| Éxito, --mint / --mint-ink | #DFF5EC / #18745F | 223,245,236 / 24,116,95 | Estado positivo |
| Advertencia, --amber / --amber-ink | #FFF0D4 / #96620F | 255,240,212 / 150,98,15 | Atención |
| Error, --rose / --rose-ink | #FFE6E8 / #B34353 | 255,230,232 / 179,67,83 | Error/destructivo |
| Informativo, --sky / --sky-ink | #E5F2FF / #2864A7 | 229,242,255 / 40,100,167 | Mensajes informativos |

Origen de estos tokens: frontend/src/design-system.css, líneas 4–32. Colores adicionales activos: neutral #EFEDF4 (239,237,244)/#625E6E (98,94,110); error alert #FFF0F1 (255,240,241)/#973B48 (151,59,72); success alert #EDFAF4 (237,250,244)/#286F5C (40,111,92); warning alert #FFF8E9 (255,248,233)/#845B12 (132,91,18) (misma hoja, reglas 196–204). La página PALETA_COLORES.html genera los valores RGB directamente desde los HEX.

## Identidad del sistema (2026-11-24)

La marca PEI («P» con hito: violeta `#6242D4`, tinta `#171526`, menta `#7BE3C0` y `#18A57A`) está en `public/brand/` y la dibuja `src/components/BrandLogo.vue`. Concepto, variantes, área de protección y usos: [BRAND_GUIDELINES.md](BRAND_GUIDELINES.md); vista previa: [BRAND_PREVIEW.html](BRAND_PREVIEW.html). Favicon, iconos PWA y maskable están en `public/`.

## Componentes de retroalimentación (2026-11-24)

- `src/composables/useFeedback.js`
  - `toast.success|error|warning|info(msg, {title, action, duration})`: no repite el mismo mensaje y muestra como máximo 4 avisos.
  - `confirmDialog({title, message, tone, confirmLabel, input:{label, minLength}})`: resuelve `false`, `true` o el texto escrito.
- `src/components/FeedbackHost.vue`, montado una sola vez en `App.vue`: región `aria-live`, `role=alert` para errores y diálogo accesible (foco, Tab, Escape).
- Clases en `design-system.css`:
  - `.toast-item` y `.toast-{tipo}`
  - `.confirm-card`
  - `.button-danger`
  - `.field-error`
  - `.skeleton`
  - `.weight-live` (RN-06)
  - `.brand-logo*`
- No se usan `alert()`, `confirm()` ni `prompt()` nativos.

## Identidad institucional en SVG

Los SVG versionados en Recursos/logos usan azul marino #12325A (18,50,90), azul #2561A7 (37,97,167), azul claro #7EA9D4 (126,169,212) y blanco #FFFFFF. Son colores observados en activos existentes, separados del tema violeta de la aplicación. La interfaz ya no usa la «P» tipográfica: usa la marca del sistema descrita arriba. Los SVG de Recursos/logos no se modificaron. frontend/public/logos solo existe como archivos locales ignorados. No se infiere una paleta institucional normativa a partir del logo.

## Tipografía y medidas

- Body: Segoe UI, Aptos, sans-serif. Display: Trebuchet MS, Segoe UI, sans-serif. Declarados en tokens --font-body / --font-display.
- No se cargan fuentes web. La hoja heredada style.css referencia DM Sans/Manrope, sin carga local o remota en index.html; la hoja nueva reemplaza la base y encabezados, aunque algunas reglas específicas antiguas pueden seguir activas.
- La hoja no define escala formal de tamaños/pesos: se observan pesos 400, 600–700 y 750–800 en jerarquía/títulos; metadatos y ayudas llegan a 8–10px.
- Encabezado hero responsivo 44–62px; cuerpo común 12–16px; tabla/ayuda puede bajar a 8–10px.
- No hay tokens de espaciado. Reglas existentes usan gaps/paddings frecuentes de 8, 10, 12, 16, 20 y 24px, con contenedores de ancho máximo 1240px.
- Radios: 10px, 16px, 24px y pill 999px. Sombras token card 0 8px 26px rgba(39,29,81,.055), float 0 20px 56px rgba(44,30,105,.13).
- Campos: blanco, borde tenue, radio 10px, mínimo 43px; foco agrega borde/halo violeta. Botón: primario violeta, dark tinta, soft lila, radio aproximado 11px y peso 700.
- Tarjetas/superficies blancas, borde claro, radio 15–16px; modal con radio hasta 24px.
- CSS incluye breakpoints 1080/760/420px en design-system.css y 1050/760/380px en style.css, tablas con scroll horizontal y prefers-reduced-motion.
- Iconografía SVG inline por AppIcon.vue y componente HomeEventShowcase.vue; también se usan símbolos Unicode/emoji. La UI activa usa una marca tipográfica y SVG inline; no importa los logos de Recursos.

## Accesibilidad y contraste

El tema no declara tokens separados de color secundario/acento; usa variaciones suaves de primario y colores de estado. Ratios WCAG calculados sobre tokens sólidos: primario/blanco 6.46:1; primario fuerte/blanco 8.43:1; muted/blanco 4.53:1; mint ink/mint 4.97:1; amber ink/amber 4.40:1 (corregido el 2026-11-24 a #96620f: 4.61:1; --muted pasó de #777487 a #6e6b7d, ≥4.68:1 sobre canvas); rose ink/rose 4.61:1; sky ink/sky 5.32:1. El texto ámbar queda por debajo de 4.5:1 para texto normal. El halo legacy de foco en botones/enlaces rgba(104,72,220,.28) sobre blanco, al componerse sobre el fondo, tiene contraste reducido. Los inputs tienen otro borde y halo definidos en design-system.css. Hay texto de 8–10px en metadatos/ayuda. Los estados llevan etiquetas, pero deben verificarse en navegador y con zoom/teclado antes de declarar conformidad completa.

## Inconsistencias y recomendaciones futuras

- style.css es una sola línea y conserva tokens antiguos --ink #201D2D, --muted #858294, --line #EAE8F0, --violet #6848DC, --mint #DAF5ED, --green #21856F. design-system.css redefine algunos compartidos y utiliza además --primary; existen tonos paralelos/hardcodeados.
- Hay varias sombras, bordes y tonos lila cercanos; estilos base y posteriores pueden dar resultados distintos según selector.
- Recomendar para una tarea visual futura: consolidar y documentar tokens, hacer legible CSS, reemplazar HEX repetidos, aumentar texto auxiliar, oscurecer el ámbar de texto, mejorar contraste del foco y probar WCAG en interfaz real.

Estas recomendaciones no se han aplicado y no representan colores aprobados institucionalmente.
