import http from 'node:http'; import fs from 'node:fs'; import path from 'node:path'; import { createRequire } from 'node:module'
const puppeteer = createRequire('/opt/npm-tools/node_modules/')('puppeteer')
const dir = '/home/claude/out1'
const server = http.createServer((q, r) => { let p = path.join(dir, q.url.split('?')[0]); if (!fs.existsSync(p) || fs.statSync(p).isDirectory()) p = path.join(dir, 'index.html'); r.writeHead(200, { 'Content-Type': p.endsWith('.js') ? 'text/javascript' : p.endsWith('.css') ? 'text/css' : p.endsWith('.svg') ? 'image/svg+xml' : 'text/html' }); fs.createReadStream(p).pipe(r) }).listen(5176)
const b = await puppeteer.launch({ executablePath: '/usr/bin/google-chrome', args: ['--no-sandbox'] })
const ok = (n, c, x = '') => console.log(`${c ? 'APROBADA' : 'FALLIDA '} · ${n}${x ? ' · ' + x : ''}`)
async function as(usuario, route) {
  const ctx = await b.createBrowserContext(); const page = await ctx.newPage(); const errs = []; page.on('pageerror', e => errs.push(e.message))
  await page.setViewport({ width: 1280, height: 800 })
  await page.goto('http://127.0.0.1:5176/login', { waitUntil: 'domcontentloaded' })
  await page.evaluate(u => localStorage.setItem('pei.session.v1', JSON.stringify({ access_token: 'x', refresh_token: 'y', usuario: u })), usuario)
  await page.goto('http://127.0.0.1:5176' + route, { waitUntil: 'networkidle0' }); await new Promise(r => setTimeout(r, 500))
  const out = await page.evaluate(() => ({ path: location.pathname, nav: [...document.querySelectorAll('.side-nav button')].map(x => x.textContent.trim()), toasts: [...document.querySelectorAll('.toast-item .toast-body span')].map(x => x.textContent) }))
  out.errs = errs; out.page = page; return out
}
let r = await as({ nombre: 'Ana', rol: 'estudiante', permisos: [] }, '/app')
ok('estudiante sin permisos extra: menú base', r.nav.join('|') === 'Resumen|Mis proyectos|Resultados|Mi perfil', r.nav.join('|'))
r = await as({ nombre: 'Ana', rol: 'estudiante', permisos: ['eventos.gestionar'] }, '/app')
ok('estudiante con permiso extra eventos.gestionar ve «Eventos» (RN-10)', r.nav.includes('Eventos'), r.nav.join('|'))
r = await as({ nombre: 'Ana', rol: 'estudiante', permisos: [] }, '/app/usuarios')
ok('URL privada sin permiso redirige a /app con advertencia', r.path === '/app' && r.toasts.includes('No tienes acceso a esa sección.'), r.path)
r = await as({ nombre: 'Laura', rol: 'coordinador', permisos: ['eventos.gestionar', 'rubricas.gestionar', 'evaluadores.asignar', 'proyectos.registrar', 'proyectos.ver_todos', 'proyectos.cambiar_estatus', 'resultados.publicar', 'reportes.ver'] }, '/app/perfil')
ok('coordinador: /app/perfil permitido y sin «Personas» ni «Catálogos»', r.path === '/app/perfil' && !r.nav.includes('Personas') && !r.nav.includes('Catálogos'), r.nav.join('|'))
await r.page.screenshot({ path: '/home/claude/shots/despues/workspace_coordinador_sin_api.png' })
r = await as({ nombre: 'Roberto', rol: 'docente', permisos: ['evaluaciones.capturar'] }, '/app/evaluaciones')
ok('docente: menú de evaluador y sección accesible', r.path === '/app/evaluaciones' && r.nav.includes('Mis evaluaciones'), r.nav.join('|'))
ok('sin errores de JavaScript', !r.errs.length, r.errs.join('|'))
await b.close(); server.close()
