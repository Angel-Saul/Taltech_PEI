"""Genera frontend/BRAND_PREVIEW.html autónomo a partir de out/*.svg (ejecuta antes generar_marca.py)."""
import os, re
D = os.path.dirname(__file__)
read = lambda n: re.sub(r'\s(width|height)="\d+"', '', open(os.path.join(D, 'out', n), encoding='utf8').read().strip(), count=2)

prop_b = ('<svg viewBox="0 0 64 64"><rect width="64" height="64" rx="15" fill="#6242D4"/>'
          '<path d="M20 44 32 20l12 24z" fill="none" stroke="#fff" stroke-width="3.5" stroke-linejoin="round" opacity=".55"/>'
          '<circle cx="32" cy="20" r="6.5" fill="#fff"/><circle cx="20" cy="44" r="6.5" fill="#fff"/><circle cx="44" cy="44" r="6.5" fill="#7BE3C0"/></svg>')
prop_c = ('<svg viewBox="0 0 64 64"><rect width="64" height="64" rx="15" fill="#6242D4"/>'
          '<rect x="15" y="36" width="9" height="14" rx="3" fill="#fff"/><rect x="27.5" y="27" width="9" height="23" rx="3" fill="#fff"/>'
          '<rect x="40" y="20" width="9" height="30" rx="3" fill="#fff"/><circle cx="44.5" cy="12.5" r="4.5" fill="#7BE3C0"/></svg>')
prop_a = read('pei-isotipo.svg')

variants = [
    ('Imagotipo horizontal', 'pei-imagotipo-horizontal', 'wide'), ('Imagotipo compacto', 'pei-imagotipo-compacto', ''),
    ('Imagotipo vertical', 'pei-imagotipo-vertical', ''), ('Isotipo', 'pei-isotipo', 'iso'), ('Logotipo', 'pei-logotipo', ''),
]
cards = ''
for title, base, cls in variants:
    for suffix, bg, label in [('', 'light', 'Positiva · fondo claro'), ('-negativo', 'dark', 'Negativa · fondo oscuro'), ('-mono', 'light', 'Monocromática'), ('-mono-negativo', 'dark', 'Monocromática negativa')]:
        cards += f'<figure class="tile {bg} {cls}"><div class="art">{read(base + suffix + ".svg")}</div><figcaption><b>{title}</b><span>{label} · public/brand/{base}{suffix}.svg</span></figcaption></figure>\n'

sizes = ''.join(f'<div class="size"><div style="width:{s}px;height:{s}px">{prop_a}</div><small>{s}px</small></div>' for s in (16, 24, 32, 48, 64, 128))
swatches = [('Violeta PEI', '#6242D4', '98, 66, 212', 'Isotipo, acciones primarias'), ('Violeta profundo', '#4E30BE', '78, 48, 190', 'Hover / énfasis'),
            ('Tinta', '#171526', '23, 21, 38', 'Logotipo, texto, fondos oscuros'), ('Menta hito', '#7BE3C0', '123, 227, 192', 'Punto sobre violeta o tinta'),
            ('Menta acento', '#18A57A', '24, 165, 122', 'Punto del logotipo en fondo claro'), ('Lavanda', '#EBE6FF', '235, 230, 255', 'Superficies suaves'), ('Canvas', '#F5F2FF', '245, 242, 255', 'Fondo de la aplicación')]
sw = ''.join(f'<div class="swatch"><i style="background:{h}"></i><b>{n}</b><code>{h}</code><small>RGB {r}</small><small>{u}</small></div>' for n, h, r, u in swatches)

def prop(svg, name, idea, score, chosen=False):
    return (f'<article class="prop{" chosen" if chosen else ""}"><div class="prop-art">{svg}</div><h3>{name}{" · seleccionada" if chosen else ""}</h3><p>{idea}</p>'
            f'<table>{"".join(f"<tr><td>{k}</td><td>{v}/5</td></tr>" for k, v in score.items())}<tr><th>Total</th><th>{sum(score.values())}/40</th></tr></table></article>')

crit = ['Originalidad', 'Legibilidad', 'Escalabilidad', 'Simplicidad', 'Reconocimiento', 'Coherencia cromática', 'Adaptabilidad', 'Identidad académica y tecnológica']
A = dict(zip(crit, [4, 5, 5, 5, 5, 5, 5, 4])); B = dict(zip(crit, [3, 3, 3, 4, 3, 5, 4, 4])); C = dict(zip(crit, [3, 4, 4, 4, 3, 5, 4, 4]))
props = (prop(prop_a, 'A · «P» con hito', 'La inicial del sistema trazada de un solo gesto y un punto menta: el proyecto que llega a su resultado. Une nombre, evaluación y cierre de ciclo.', A, True)
         + prop(prop_b, 'B · Nodos integradores', 'Tres nodos —estudiante, docente y proyecto— conectados. Expresa colaboración, pero a 16 px los nodos se funden y no remite al nombre PEI.', B)
         + prop(prop_c, 'C · Escalones de avance', 'Barras ascendentes con el punto en la cima: crecimiento y puntaje. Funciona, pero se confunde con un icono genérico de estadísticas.', C))

html = f'''<!doctype html>
<html lang="es-MX"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>PEI · Vista previa de identidad visual</title>
<style>
:root{{--ink:#171526;--muted:#6e6b7d;--line:#e5e1ef;--canvas:#f5f2ff;--violet:#6242d4;font-family:"Segoe UI",Aptos,system-ui,sans-serif;color:var(--ink);background:var(--canvas)}}
body{{margin:0}}main{{max-width:1180px;margin:auto;padding:40px 24px 80px}}h1{{font-size:clamp(28px,4vw,40px);margin:8px 0}}h2{{margin:56px 0 6px;font-size:24px}}p.lead,.sub{{color:var(--muted);max-width:760px;line-height:1.6}}
.eyebrow{{color:var(--violet);font-weight:800;font-size:12px;letter-spacing:.12em}}
.props{{display:grid;grid-template-columns:repeat(auto-fit,minmax(280px,1fr));gap:18px;margin-top:18px}}.prop{{background:#fff;border:1px solid var(--line);border-radius:16px;padding:20px}}.prop.chosen{{border:2px solid var(--violet)}}
.prop-art{{width:88px;height:88px}}.prop h3{{margin:14px 0 6px}}.prop p{{color:var(--muted);line-height:1.5;font-size:14px;min-height:84px}}table{{width:100%;border-collapse:collapse;font-size:13px}}td,th{{padding:5px 0;border-top:1px solid var(--line);text-align:left}}td+td,th+th{{text-align:right}}
.grid{{display:grid;grid-template-columns:repeat(auto-fit,minmax(250px,1fr));gap:14px;margin-top:18px}}.tile{{margin:0;border:1px solid var(--line);border-radius:14px;overflow:hidden;background:#fff}}.tile.dark{{background:#171526;border-color:#171526}}.tile.dark figcaption{{background:#fff}}
.tile.wide{{grid-column:span 2}}.art{{height:150px;display:grid;place-items:center;padding:20px}}.art svg{{width:100%;height:auto;max-height:110px}}.tile.iso .art svg{{max-height:84px}}
figcaption{{padding:10px 14px;border-top:1px solid var(--line);display:grid;gap:2px;font-size:13px}}figcaption span{{color:var(--muted);font-size:12px;word-break:break-all}}
.sizes{{display:flex;flex-wrap:wrap;align-items:flex-end;gap:28px;background:#fff;border:1px solid var(--line);border-radius:14px;padding:24px;margin-top:18px}}.size{{display:grid;justify-items:center;gap:8px}}.size svg{{width:100%;height:100%}}small{{color:var(--muted)}}
.swatches{{display:grid;grid-template-columns:repeat(auto-fit,minmax(150px,1fr));gap:12px;margin-top:18px}}.swatch{{background:#fff;border:1px solid var(--line);border-radius:12px;padding:12px;display:grid;gap:3px;font-size:13px}}.swatch i{{height:56px;border-radius:8px;border:1px solid #0001;margin-bottom:6px}}
.apps{{display:grid;grid-template-columns:repeat(auto-fit,minmax(300px,1fr));gap:14px;margin-top:18px}}.app{{background:#fff;border:1px solid var(--line);border-radius:14px;padding:18px}}
.bar{{display:flex;align-items:center;justify-content:space-between;gap:12px;border-bottom:1px solid var(--line);padding-bottom:12px}}.bar svg{{height:40px;width:auto}}.btn{{background:var(--ink);color:#fff;border-radius:10px;padding:9px 14px;font-weight:700;font-size:13px}}
.side{{background:#171526;border-radius:12px;padding:16px;display:flex;gap:18px;align-items:center}}.side svg{{height:40px;width:auto}}.tab{{display:flex;align-items:center;gap:8px;background:#e9e6f1;border-radius:10px 10px 0 0;padding:8px 12px;width:max-content;font-size:13px}}.tab svg{{width:16px;height:16px}}
.dont{{display:grid;grid-template-columns:repeat(auto-fit,minmax(200px,1fr));gap:12px;margin-top:18px}}.dont div{{background:#fff;border:1px solid var(--line);border-radius:12px;padding:14px;font-size:13px}}.dont svg{{height:56px;width:auto;display:block;margin-bottom:8px}}
@media (max-width:640px){{.tile.wide{{grid-column:auto}}}}
</style></head><body><main>
<span class="eyebrow">IDENTIDAD VISUAL · PEI</span><h1>Plataforma de Evaluación de Proyectos Integradores</h1>
<p class="lead">Identidad del sistema PEI (UTXJ). Es distinta de la marca del equipo desarrollador (TALTECH) y no sustituye ni modifica los logotipos oficiales de la universidad. Todos los archivos son SVG vectoriales sin imágenes incrustadas; generados con <code>frontend/scripts/brand/generar_marca.py</code>.</p>

<h2>1 · Propuestas conceptuales</h2><p class="sub">Evaluación con 8 criterios (1–5). Se desarrolla la propuesta A.</p>
<div class="props">{props}</div>

<h2>2 · Variantes de la identidad seleccionada</h2><p class="sub">Positiva, negativa y monocromática de cada versión. El descriptor usa la fuente del sistema; el logotipo y el isotipo son trazos geométricos.</p>
<div class="grid">{cards}</div>

<h2>3 · Escala y legibilidad</h2><p class="sub">El isotipo conserva la «P» y el punto desde 16 px (favicon). Tamaño mínimo del imagotipo: 120 px de ancho en pantalla.</p>
<div class="sizes">{sizes}</div>

<h2>4 · Paleta cromática</h2><p class="sub">Tomada de los tokens reales de <code>src/design-system.css</code>. Contraste blanco sobre violeta 6.46:1; tinta sobre blanco 17.92:1.</p>
<div class="swatches">{sw}</div>

<h2>5 · Ejemplos de aplicación</h2>
<div class="apps">
<div class="app"><div class="bar">{read("pei-imagotipo-compacto.svg")}<span class="btn">Iniciar sesión</span></div><p class="sub">Encabezado público y pantalla de acceso: imagotipo compacto.</p></div>
<div class="app"><div class="side">{read("pei-imagotipo-compacto-negativo.svg")}</div><p class="sub">Sobre fondo oscuro: versión negativa.</p></div>
<div class="app"><div class="tab">{read("favicon.svg")} PEI · Proyectos Integradores</div><p class="sub">Favicon y pestaña del navegador: isotipo.</p></div>
</div>

<h2>6 · Usos incorrectos</h2>
<div class="dont">
<div><svg viewBox="0 0 64 64" style="transform:scaleX(1.5)">{prop_a[prop_a.index(">")+1:-6]}</svg>No deformar ni cambiar proporciones.</div>
<div><svg viewBox="0 0 64 64"><rect width="64" height="64" rx="15" fill="#E5243B"/><path d="M23 49V17.5h10.5a9.5 9.5 0 0 1 0 19H23" fill="none" stroke="#fff" stroke-width="8.5" stroke-linejoin="round"/><circle cx="45.5" cy="46.5" r="4.6" fill="#7BE3C0"/></svg>No cambiar los colores fuera de la paleta.</div>
<div><svg viewBox="0 0 64 64" style="transform:rotate(-12deg)">{prop_a[prop_a.index(">")+1:-6]}</svg>No rotar ni añadir efectos o sombras.</div>
<div><svg viewBox="0 0 64 64"><rect width="64" height="64" rx="15" fill="#6242D4"/><path d="M23 49V17.5h10.5a9.5 9.5 0 0 1 0 19H23" fill="none" stroke="#fff" stroke-width="8.5" stroke-linejoin="round"/></svg>No eliminar el punto ni separar sus elementos.</div>
</div>
</main></body></html>
'''
open(os.path.join(D, '..', '..', 'BRAND_PREVIEW.html'), 'w', encoding='utf8').write(html)
print(len(html))
