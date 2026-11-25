const STORAGE_KEY = 'pei.session.v1'
// VITE_API_URL vacío = mismo origen (proxy de Vite en desarrollo); sin definir = http://localhost:8080.
const API_URL = (import.meta.env.VITE_API_URL ?? 'http://localhost:8080').replace(/\/$/, '')

export function readSession() {
  try { return JSON.parse(localStorage.getItem(STORAGE_KEY) || 'null') } catch { return null }
}

export function saveSession(session) {
  if (session) localStorage.setItem(STORAGE_KEY, JSON.stringify(session))
  else localStorage.removeItem(STORAGE_KEY)
}

export function apiUrl(path) { return `${API_URL}${path}` }

const STATUS_MESSAGES = {
  400: 'La solicitud no es válida. Revisa los datos e intenta de nuevo.',
  401: 'Tu sesión no es válida o terminó. Inicia sesión nuevamente.',
  403: 'No tienes permiso para realizar esta acción.',
  404: 'El recurso solicitado no existe o no tienes acceso a él.',
  409: 'La operación entra en conflicto con el estado actual de la información.',
  413: 'El archivo supera el tamaño máximo permitido.',
  422: 'Hay datos con formato o valores no válidos.',
  429: 'Demasiados intentos. Espera un momento antes de volver a intentarlo.',
  503: 'El servicio no está disponible temporalmente. Intenta de nuevo en unos segundos.',
}

// Una sola renovación a la vez: el backend revoca todas las sesiones si un
// refresh token se reutiliza, y varias peticiones en paralelo pueden recibir 401.
let refreshing = null
function renewSession(refreshToken) {
  refreshing ||= request('/api/v1/auth/refresh', { method: 'POST', body: JSON.stringify({ refresh_token: refreshToken }) }, true)
    .then(renewed => { saveSession(renewed); return renewed })
    .finally(() => { refreshing = null })
  return refreshing
}

const PUBLIC_AUTH = /\/auth\/(login|refresh|logout|enlace|recuperar|restablecer)$/

let expiredNotified = false
function notifyExpired() {
  saveSession(null)
  if (expiredNotified) return
  expiredNotified = true
  window.dispatchEvent(new CustomEvent('pei:session-expired'))
  setTimeout(() => { expiredNotified = false }, 2000)
}

async function request(path, options = {}, retried = false) {
  const session = readSession()
  const headers = new Headers(options.headers || {})
  if (session?.access_token) headers.set('Authorization', `Bearer ${session.access_token}`)
  if (options.body && !(options.body instanceof FormData) && !headers.has('Content-Type')) headers.set('Content-Type', 'application/json')
  let response
  try {
    response = await fetch(apiUrl(path), { ...options, headers, cache: 'no-store' })
  } catch (err) {
    if (err?.name === 'AbortError') throw err
    const error = new Error('No se pudo conectar con el servidor. Verifica tu conexión o que la API esté activa.')
    error.status = 0
    error.network = true
    throw error
  }
  if (response.status === 401 && session?.refresh_token && !retried && !PUBLIC_AUTH.test(path)) {
    const current = readSession()
    // Otra petición ya renovó la sesión mientras esta esperaba.
    if (current?.access_token && current.access_token !== session.access_token) return request(path, options, true)
    try {
      await renewSession(session.refresh_token)
    } catch {
      notifyExpired()
      const error = new Error(STATUS_MESSAGES[401])
      error.status = 401
      throw error
    }
    return request(path, options, true)
  }
  if (response.status === 401 && session?.access_token && !PUBLIC_AUTH.test(path)) notifyExpired()
  if (response.status === 204) return null
  const body = await response.json().catch(() => null)
  if (!response.ok) {
    const apiMessage = body?.error?.mensaje || body?.error?.message || body?.mensaje || body?.message
    const fallback = STATUS_MESSAGES[response.status] || (response.status >= 500 ? 'El servidor no pudo completar la solicitud. Intenta de nuevo más tarde.' : 'No se pudo completar la solicitud.')
    // Los 5xx pueden traer detalle interno: se muestra un mensaje genérico.
    const error = new Error(response.status >= 500 && response.status !== 503 ? fallback : apiMessage || fallback)
    error.status = response.status
    error.code = body?.error?.codigo || null
    error.details = body?.error?.detalles || body?.error?.details || body?.detalles || body?.details || null
    throw error
  }
  return body
}

export const api = {
  get: (path, options) => request(path, options),
  post: (path, data) => request(path, { method: 'POST', body: JSON.stringify(data ?? {}) }),
  put: (path, data) => request(path, { method: 'PUT', body: JSON.stringify(data ?? {}) }),
  patch: (path, data) => request(path, { method: 'PATCH', body: JSON.stringify(data ?? {}) }),
  delete: (path) => request(path, { method: 'DELETE' }),
  upload: (path, formData) => request(path, { method: 'POST', body: formData }),
}

export function listOf(response) {
  if (Array.isArray(response)) return response
  return response?.items || response?.data || response?.ods || response?.roles || []
}

export function query(params = {}) {
  const search = new URLSearchParams()
  Object.entries(params).forEach(([key, value]) => {
    if (value !== undefined && value !== null && value !== '') search.set(key, String(value))
  })
  const text = search.toString()
  return text ? `?${text}` : ''
}
