// Pruebas de la Content-Security-Policy del frontend: `npm test`.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { apiOrigin, buildCsp, cspPlugin } from '../csp.js'

const directive = (csp, name) => csp.split('; ').find(d => d.startsWith(name + ' ')) ?? ''

test('origen de la API con la misma regla que src/api.js', () => {
  assert.equal(apiOrigin(undefined), 'http://localhost:8080')
  assert.equal(apiOrigin(''), '')
  assert.equal(apiOrigin('https://api.pei.utxj.edu.mx/v1/'), 'https://api.pei.utxj.edu.mx')
  assert.equal(apiOrigin('no es url'), '')
})

test('los scripts solo pueden venir de la propia app', () => {
  const csp = buildCsp({ apiUrl: 'http://localhost:8080' })
  assert.equal(directive(csp, 'script-src'), "script-src 'self'")
  assert.ok(!csp.includes("'unsafe-eval'"))
  assert.ok(!directive(csp, 'script-src').includes("'unsafe-inline'"))
  assert.ok(!csp.includes(' * ') && !csp.endsWith(' *'), 'sin comodines')
})

test('las peticiones solo van a la app y a la API (no se pueden exfiltrar tokens)', () => {
  assert.equal(directive(buildCsp({ apiUrl: 'http://localhost:8080' }), 'connect-src'), "connect-src 'self' http://localhost:8080")
  assert.equal(directive(buildCsp({ apiUrl: '' }), 'connect-src'), "connect-src 'self'")
  assert.equal(directive(buildCsp({ apiUrl: '', dev: true }), 'connect-src'), "connect-src 'self' ws: wss:")
})

test('el plugin inyecta la meta etiqueta al inicio de <head>', () => {
  const p = cspPlugin({ VITE_API_URL: 'https://api.ejemplo.mx' })
  const [tag] = p.transformIndexHtml.handler('<html></html>', {})
  assert.equal(tag.tag, 'meta')
  assert.equal(tag.attrs['http-equiv'], 'Content-Security-Policy')
  assert.equal(tag.injectTo, 'head-prepend')
  assert.ok(tag.attrs.content.includes('connect-src \'self\' https://api.ejemplo.mx'))
  assert.ok(!tag.attrs.content.includes('ws:'), 'ws: solo en desarrollo')
})
