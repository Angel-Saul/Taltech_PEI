// Capturas con Chrome headless. Uso: node shots.mjs <dirEstatico> <dirSalida> <ruta:ancho[,ruta:ancho...]>
import http from 'node:http'
import fs from 'node:fs'
import path from 'node:path'
import { createRequire } from 'node:module'
const puppeteer = createRequire('/opt/npm-tools/node_modules/')('puppeteer')
const [dir, outDir, list] = process.argv.slice(2)
const types = { '.js': 'text/javascript', '.css': 'text/css', '.svg': 'image/svg+xml', '.png': 'image/png', '.ico': 'image/x-icon', '.webmanifest': 'application/manifest+json', '.html': 'text/html', '.webp': 'image/webp' }
const server = http.createServer((req, res) => {
  let p = path.join(dir, decodeURIComponent(req.url.split('?')[0]))
  if (!fs.existsSync(p) || fs.statSync(p).isDirectory()) p = fs.existsSync(path.join(p, 'index.html')) ? path.join(p, 'index.html') : path.join(dir, 'index.html')
  res.writeHead(200, { 'Content-Type': types[path.extname(p)] || 'application/octet-stream' }); fs.createReadStream(p).pipe(res)
}).listen(5173, '127.0.0.1')
fs.mkdirSync(outDir, { recursive: true })
const browser = await puppeteer.launch({ executablePath: '/usr/bin/google-chrome', args: ['--no-sandbox'] })
const report = []
for (const item of list.split(',')) {
  const [route, w] = item.split(':'); const width = Number(w || 1280)
  const page = await browser.newPage(); const logs = []
  page.on('console', m => { if (['error', 'warning'].includes(m.type())) logs.push(m.type() + ': ' + m.text()) })
  page.on('pageerror', e => logs.push('pageerror: ' + e.message))
  await page.setViewport({ width, height: width < 800 ? 780 : 860 })
  await page.goto('http://127.0.0.1:5173' + route, { waitUntil: 'networkidle0', timeout: 20000 }).catch(e => logs.push('goto: ' + e.message))
  await new Promise(r => setTimeout(r, 600))
  if (process.env.ACTION) await page.evaluate(process.env.ACTION).catch(e => logs.push('action: ' + e.message)), await new Promise(r => setTimeout(r, 500))
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)
  const name = (route.replace(/[^a-z0-9]+/gi, '_') || 'home') + `_${width}.png`
  await page.screenshot({ path: path.join(outDir, name), fullPage: !process.env.VIEWPORT_ONLY })
  report.push({ route, width, overflowPx: overflow, logs: logs.slice(0, 6) }); await page.close()
}
await browser.close(); server.close(); console.log(JSON.stringify(report, null, 1))
