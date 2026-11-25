// Pruebas del cliente HTTP sin dependencias: `npm test` (node --test).
import { test, beforeEach } from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'

const here = path.dirname(fileURLToPath(import.meta.url))
const source = fs.readFileSync(path.join(here, '../src/api.js'), 'utf8').replace(/import\.meta\.env\.VITE_API_URL/g, 'undefined')
const tmp = path.join(fs.mkdtempSync(path.join(os.tmpdir(), 'pei-api-')), 'api.mjs')
fs.writeFileSync(tmp, source)

const store = {}
const events = []
globalThis.localStorage = { getItem: k => store[k] ?? null, setItem: (k, v) => { store[k] = v }, removeItem: k => { delete store[k] } }
globalThis.window = { dispatchEvent: e => events.push(e.type) }
globalThis.CustomEvent = class { constructor(type) { this.type = type } }
const { api, saveSession, readSession } = await import(pathToFileURL(tmp))

const json = (body, status = 200) => new Response(JSON.stringify(body), { status })
let refreshCalls = 0
beforeEach(() => { refreshCalls = 0; events.length = 0 })

function fakeBackend({ refreshOk = true } = {}) {
  globalThis.fetch = async (url, options) => {
    if (url.endsWith('/auth/refresh')) {
      refreshCalls++
      await new Promise(r => setTimeout(r, 10))
      return refreshOk ? json({ access_token: 'A2', refresh_token: 'R2' }) : json({ error: { mensaje: 'x' } }, 401)
    }
    if (url.endsWith('/boom')) return json({ error: { mensaje: 'Error 1062 en tabla usuarios' } }, 500)
    if (options.headers.get('Authorization') === 'Bearer A2') return json({ items: [1] })
    return json({ error: { mensaje: 'token vencido' } }, 401)
  }
}

test('varias peticiones con 401 comparten una sola renovación', async () => {
  fakeBackend(); saveSession({ access_token: 'A1', refresh_token: 'R1' })
  const results = await Promise.all(['/a', '/b', '/c'].map(p => api.get('/api/v1' + p)))
  assert.equal(refreshCalls, 1)
  assert.ok(results.every(r => r.items[0] === 1))
  assert.equal(readSession().refresh_token, 'R2')
})

test('si la renovación falla se cierra la sesión y se avisa una vez', async () => {
  fakeBackend({ refreshOk: false }); saveSession({ access_token: 'A1', refresh_token: 'R1' })
  const settled = await Promise.allSettled([api.get('/api/v1/a'), api.get('/api/v1/b')])
  assert.ok(settled.every(r => r.status === 'rejected' && r.reason.status === 401))
  assert.equal(refreshCalls, 1)
  assert.deepEqual(events, ['pei:session-expired'])
  assert.equal(readSession(), null)
})

test('los errores 5xx no exponen detalles internos', async () => {
  fakeBackend(); saveSession({ access_token: 'A2', refresh_token: 'R2' })
  await assert.rejects(api.get('/api/v1/boom'), e => e.status === 500 && !e.message.includes('1062'))
})

test('un fallo de red se distingue de un error HTTP', async () => {
  globalThis.fetch = async () => { throw new TypeError('Failed to fetch') }
  await assert.rejects(api.get('/api/v1/x'), e => e.network === true && e.status === 0)
})
