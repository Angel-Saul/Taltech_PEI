const STORAGE_KEY = 'pei.session.v1'
const API_URL = (import.meta.env.VITE_API_URL || 'http://localhost:8080').replace(/\/$/, '')

export function readSession() {
  try { return JSON.parse(localStorage.getItem(STORAGE_KEY) || 'null') } catch { return null }
}

export function saveSession(session) {
  if (session) localStorage.setItem(STORAGE_KEY, JSON.stringify(session))
  else localStorage.removeItem(STORAGE_KEY)
}

export function apiUrl(path) { return `${API_URL}${path}` }

async function request(path, options = {}, retried = false) {
  const session = readSession()
  const headers = new Headers(options.headers || {})
  if (session?.access_token) headers.set('Authorization', `Bearer ${session.access_token}`)
  if (options.body && !(options.body instanceof FormData) && !headers.has('Content-Type')) headers.set('Content-Type', 'application/json')
  let response
  try {
    response = await fetch(apiUrl(path), { ...options, headers, cache: 'no-store' })
  } catch {
    throw new Error('No se pudo conectar con la API. Revisa que el backend esté activo en ' + API_URL)
  }
  if (response.status === 401 && session?.refresh_token && !retried && !path.includes('/auth/refresh')) {
    try {
      const renewed = await request('/api/v1/auth/refresh', { method: 'POST', body: JSON.stringify({ refresh_token: session.refresh_token }) }, true)
      saveSession(renewed)
      return request(path, options, true)
    } catch {
      saveSession(null)
      window.dispatchEvent(new CustomEvent('pei:session-expired'))
    }
  }
  if (response.status === 204) return null
  const body = await response.json().catch(() => null)
  if (!response.ok) {
    const message = body?.error?.mensaje || body?.error?.message || body?.mensaje || body?.message || `Error ${response.status}: no se pudo completar la solicitud.`
    const error = new Error(message)
    error.status = response.status
    error.details = body?.error?.detalles || body?.error?.details || body?.detalles || body?.details || null
    throw error
  }
  return body
}

export const api = {
  get: (path) => request(path),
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
