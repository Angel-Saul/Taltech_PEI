"""Genera la familia de marca PEI (SVG) en ./out. Geometría pura, sin fuentes ni imágenes."""
import os

# Salida de trabajo; tras revisar, copia los archivos a public/brand y public/icons.
OUT = os.path.join(os.path.dirname(__file__), 'out')
os.makedirs(OUT, exist_ok=True)

VIOLET, VIOLET_DARK, INK, WHITE = '#6242D4', '#4E30BE', '#171526', '#FFFFFF'
MINT, MINT_LIGHT, LAVENDER = '#18A57A', '#7BE3C0', '#EBE6FF'

# Isotipo en rejilla 64×64: «P» de trazo continuo + punto (hito alcanzado).
P_GLYPH = 'M23 49V17.5h10.5a9.5 9.5 0 0 1 0 19H23'
DOT = (45.5, 46.5, 4.6)


def isotipo(bg=VIOLET, fg=WHITE, dot=MINT_LIGHT, radius=15, size=64, x=0, y=0, scale=1.0, title=True):
    s = scale
    cx, cy, r = DOT
    t = '<title>PEI</title>' if title else ''
    return (f'<g transform="translate({x} {y}) scale({s})">{t}'
            f'<rect width="64" height="64" rx="{radius}" fill="{bg}"/>'
            f'<path d="{P_GLYPH}" fill="none" stroke="{fg}" stroke-width="8.5" stroke-linejoin="round"/>'
            f'<circle cx="{cx}" cy="{cy}" r="{r}" fill="{dot}"/></g>')


# Logotipo «PEI.» con altura de mayúscula 40 y trazo 9 (ancho total ≈ 100).
def wordmark(color=INK, dot=MINT, x=0, y=0, scale=1.0):
    return (f'<g transform="translate({x} {y}) scale({scale})" fill="none" stroke="{color}" stroke-width="9" stroke-linejoin="round">'
            f'<path d="M4.5 40V4.5H18a11 11 0 0 1 0 22H4.5"/>'
            f'<path d="M70 4.5H46.5v31H70M46.5 20H66"/>'
            f'<path d="M82.5 0v40"/>'
            f'<circle cx="96" cy="35.5" r="4.5" fill="{dot}" stroke="none"/></g>')


FONT = "font-family=\"'Segoe UI', Aptos, 'Helvetica Neue', Arial, sans-serif\""


def descriptor(color, x, y, anchor='start', size=11.5):
    return (f'<text x="{x}" y="{y}" {FONT} font-size="{size}" font-weight="600" fill="{color}" text-anchor="{anchor}" letter-spacing="0.2">'
            f'<tspan x="{x}">Plataforma de Evaluación de</tspan><tspan x="{x}" dy="{size * 1.3:.1f}">Proyectos Integradores</tspan></text>')


def svg(w, h, body, label):
    return (f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {w} {h}" width="{w}" height="{h}" role="img" aria-label="{label}">'
            f'{body}</svg>\n')


def write(name, content):
    with open(os.path.join(OUT, name), 'w', encoding='utf8') as f:
        f.write(content)


themes = {
    '': dict(word=INK, dot=MINT, sub='#5D596E', rule='#D5CFE4', iso=dict()),
    '-negativo': dict(word=WHITE, dot=MINT_LIGHT, sub='#CFC8F5', rule='#4A4364', iso=dict()),
    '-mono': dict(word=INK, dot=INK, sub=INK, rule=INK, iso=dict(bg=INK, fg=WHITE, dot=WHITE)),
    '-mono-negativo': dict(word=WHITE, dot=WHITE, sub=WHITE, rule=WHITE, iso=dict(bg=WHITE, fg=INK, dot=INK)),
}

for suffix, t in themes.items():
    write(f'pei-isotipo{suffix}.svg', svg(64, 64, isotipo(**t['iso'], title=False), 'PEI'))
    write(f'pei-logotipo{suffix}.svg', svg(101, 40, wordmark(t['word'], t['dot']), 'PEI'))
    # Horizontal: isotipo + logotipo + descriptor
    body = (isotipo(**t['iso'], scale=0.875, title=False) + wordmark(t['word'], t['dot'], x=72, y=8)
            + f'<rect x="186" y="10" width="1.5" height="36" fill="{t["rule"]}"/>' + descriptor(t['sub'], 200, 25))
    write(f'pei-imagotipo-horizontal{suffix}.svg', svg(384, 56, body, 'PEI · Plataforma de Evaluación de Proyectos Integradores'))
    # Compacta: isotipo + logotipo
    write(f'pei-imagotipo-compacto{suffix}.svg', svg(176, 56, isotipo(**t['iso'], scale=0.875, title=False) + wordmark(t['word'], t['dot'], x=72, y=8), 'PEI'))
    # Vertical: isotipo arriba, logotipo y descriptor centrados
    body = (isotipo(**t['iso'], x=52, y=0, scale=1.0, title=False) + wordmark(t['word'], t['dot'], x=34.5, y=82, scale=1.0)
            + descriptor(t['sub'], 84, 144, anchor='middle', size=11))
    write(f'pei-imagotipo-vertical{suffix}.svg', svg(168, 168, body, 'PEI · Plataforma de Evaluación de Proyectos Integradores'))

# Favicon y fuentes para iconos de aplicación
write('favicon.svg', svg(64, 64, isotipo(title=False), 'PEI'))
write('icon-source.svg', svg(512, 512, isotipo(scale=8, radius=15, title=False), 'PEI'))
# Maskable: fondo a sangre y glifo dentro de la zona segura (círculo del 80 %).
mask = (f'<rect width="512" height="512" fill="{VIOLET}"/>'
        f'<g transform="translate(96 96) scale(5)"><path d="{P_GLYPH}" fill="none" stroke="{WHITE}" stroke-width="8.5" stroke-linejoin="round"/>'
        f'<circle cx="{DOT[0]}" cy="{DOT[1]}" r="{DOT[2]}" fill="{MINT_LIGHT}"/></g>')
write('icon-maskable-source.svg', svg(512, 512, mask, 'PEI'))
print('\n'.join(sorted(os.listdir(OUT))))
