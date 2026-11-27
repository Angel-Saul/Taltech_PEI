# Manual de identidad visual · PEI

Identidad del sistema **PEI · Plataforma de Evaluación de Proyectos Integradores** (UTXJ). Es la marca del producto, no la del equipo desarrollador (TALTECH), y no sustituye ni modifica los logotipos oficiales de la universidad. Vista previa: [BRAND_PREVIEW.html](BRAND_PREVIEW.html) (se abre sin servidor).

## Concepto

**«P» con hito.** La inicial del sistema se traza con un solo gesto continuo (asta y bucle) y se completa con un punto menta. El trazo representa el recorrido del proyecto (registro, preselección y evaluación) y el punto representa el resultado. El punto se repite en el logotipo («PEI.»), así que las piezas se reconocen como una sola familia.

Se evaluaron tres propuestas con 8 criterios (originalidad, legibilidad, escalabilidad, simplicidad, reconocimiento, coherencia cromática, adaptabilidad e identidad académica y tecnológica), con 5 puntos máximos por criterio:

| Propuesta | Idea | Total |
|---|---|---|
| **A · «P» con hito** (seleccionada) | La inicial del nombre más un punto de logro. Es legible a 16 px. | **38/40** |
| B · Nodos integradores | Tres nodos (estudiante, docente, proyecto). A 16 px los nodos se funden y la figura no remite a «PEI». | 29/40 |
| C · Escalones de avance | Barras ascendentes con un punto. Se confunde con un icono genérico de estadísticas. | 31/40 |

## Elementos

| Elemento | Archivo base (`public/brand/`) | Uso |
|---|---|---|
| Isotipo | `pei-isotipo.svg` | Favicon, iconos de la app, avatar y navegación contraída |
| Logotipo | `pei-logotipo.svg` | Solo cuando el isotipo ya está presente cerca |
| Imagotipo compacto | `pei-imagotipo-compacto.svg` | **Representación principal en la interfaz** (encabezados, sidebar, login) |
| Imagotipo horizontal | `pei-imagotipo-horizontal.svg` (+ `.png` y `.webp`) | Documentos, portadas y reportes |
| Imagotipo vertical | `pei-imagotipo-vertical.svg` | Pantallas de carga, espacios cuadrados y carteles |

Cada versión tiene las variantes `-negativo` (para fondo oscuro), `-mono` (una tinta) y `-mono-negativo`. No se usa isologo, porque el nombre no va dentro del símbolo: a tamaños pequeños el texto no sería legible.

El isotipo y el logotipo son trazos geométricos y no dependen de ninguna fuente. El descriptor de las versiones horizontal y vertical usa la fuente del sistema (`Segoe UI`, `Aptos`, `Helvetica Neue` o `Arial`); para impresión, conviértelo a curvas.

## Paleta

| Color | HEX | RGB | Uso |
|---|---|---|---|
| Violeta PEI | `#6242D4` | 98, 66, 212 | Fondo del isotipo y acción primaria (`--primary`) |
| Violeta profundo | `#4E30BE` | 78, 48, 190 | Hover y énfasis (`--primary-strong`) |
| Tinta | `#171526` | 23, 21, 38 | Logotipo, texto y fondos oscuros (`--ink`) |
| Menta hito | `#7BE3C0` | 123, 227, 192 | Punto sobre violeta o tinta |
| Menta acento | `#18A57A` | 24, 165, 122 | Punto del logotipo sobre fondo claro |
| Lavanda | `#EBE6FF` | 235, 230, 255 | Superficies suaves (`--primary-soft`) |
| Canvas | `#F5F2FF` | 245, 242, 255 | Fondo de la aplicación (`--canvas`) |

Contrastes medidos (WCAG 2.x):

| Combinación | Contraste |
|---|---|
| «P» blanca sobre violeta | 6.46:1 |
| Tinta sobre blanco | 17.92:1 |
| Descriptor `#CFC8F5` sobre tinta | 11.29:1 |
| Punto menta sobre violeta | 4.18:1 |
| Punto `#18A57A` sobre blanco | 3.13:1 |

Los dos puntos menta son gráficos, no texto, y superan el mínimo de 3:1 para elementos no textuales.

## Tipografía

- **Interfaz:** se conservan los tokens existentes, `--font-body` ("Segoe UI", "Aptos") y `--font-display` ("Trebuchet MS", "Segoe UI").
- **Logotipo:** geometría propia de trazo 9/40 con remates rectos. No se debe reemplazar por texto tipográfico.

## Área de protección y tamaños mínimos

- **Área de protección:** se deja libre alrededor de la marca un espacio igual al diámetro del punto ×2 (aproximadamente el 15 % de la altura del isotipo).
- **Isotipo:** mínimo 16 px (favicon); 24 px en la interfaz.
- **Imagotipo compacto:** mínimo 96 px de ancho.
- **Imagotipo horizontal:** mínimo 120 px de ancho en pantalla y 35 mm en impresión.

## Usos incorrectos

- Deformar, rotar o cambiar las proporciones.
- Cambiar los colores fuera de la paleta, o aplicar degradados, sombras o contornos.
- Quitar el punto o separarlo de la «P».
- Colocar la versión positiva sobre fondos oscuros o con poco contraste (en esos casos se usa `-negativo`).
- Combinarlo con el escudo de la UTXJ dentro de una misma pieza sin autorización institucional.

## Integración en el frontend

```vue
<BrandLogo />                                <!-- compacto, fondo claro, 40 px -->
<BrandLogo :size="38" subtitle="Área de trabajo" />
<BrandLogo variant="isotipo" :size="24" />
<BrandLogo variant="horizontal" theme="dark" />
<BrandLogo variant="vertical" mono />        <!-- una tinta: hereda currentColor -->
```

| Prop | Valores |
|---|---|
| `variant` | `compact` \| `horizontal` \| `vertical` \| `isotipo` \| `logotipo` |
| `theme` | `light` \| `dark` |
| `mono` | `boolean` |
| `size` | Altura del isotipo en px |
| `subtitle` | Texto opcional bajo el logotipo |

El componente dibuja la marca como SVG en línea, sin peticiones adicionales.

**Dónde está integrada:**

- Encabezado público, panel de acceso, sidebar y pie de página, en `App.vue`.
- Favicon (`/favicon.svg` y `/favicon.ico`) y `apple-touch-icon`, en `index.html`.
- Iconos `any` y `maskable` del archivo `public/manifest.webmanifest`.

## Archivos y regeneración

```text
public/brand/           variantes SVG, fuentes de iconos, horizontal PNG/WebP
public/icons/           pei-icon-{16,32,48,64,128,192,256,512}.png, 512.webp, maskable 192/512, apple-touch-icon
public/favicon.svg|ico  ICO con 16, 32 y 48 px
scripts/brand/generar_marca.py    genera los SVG (Python 3, sin dependencias)
scripts/brand/generar_preview.py  genera BRAND_PREVIEW.html
```

PNG, ICO y WebP se exportaron con `rsvg-convert` e ImageMagick:

```bash
rsvg-convert -w 512 -h 512 public/brand/icon-source.svg -o public/icons/pei-icon-512.png
convert pei-icon-16.png pei-icon-32.png pei-icon-48.png favicon.ico
```

Los activos PEI vigentes se encuentran en `frontend/public/brand/`; el logo blanco de TALTECH para materiales del equipo está en `Recursos/logos/taltech-logo-blanco.png`. Este logo de equipo no forma parte de la interfaz web.
