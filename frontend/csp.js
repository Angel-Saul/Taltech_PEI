// Content-Security-Policy del frontend (docs/seguridad/PRUEBAS_OWASP.md, A03 · XSS).
//
// Se inyecta como <meta http-equiv="Content-Security-Policy"> en index.html, en desarrollo
// y en la compilación (vite.config.js). Aunque un atacante lograra meter HTML en la página,
// el navegador no ejecutaría scripts en línea ni de otros dominios, y no podría enviar
// datos (por ejemplo los tokens de localStorage) a un servidor ajeno: connect-src solo
// permite este origen y la API.
//
// Sin dependencias, para probarlo con `npm test` (tests/csp.test.mjs).

// apiOrigin devuelve el origen de la API a partir de VITE_API_URL, con la misma regla que
// src/api.js: vacío = mismo origen (proxy de Vite); sin definir = http://localhost:8080.
export function apiOrigin(apiUrl) {
  if (apiUrl === '') return ''
  try {
    return new URL(apiUrl ?? 'http://localhost:8080').origin
  } catch {
    return ''
  }
}

export function buildCsp({ apiUrl, dev = false } = {}) {
  const api = apiOrigin(apiUrl)
  const join = (...xs) => xs.filter(Boolean).join(' ')
  const directives = {
    'default-src': "'self'",
    'script-src': "'self'", // sin 'unsafe-inline' ni 'unsafe-eval': solo los archivos de la app
    'style-src': "'self' 'unsafe-inline'", // Vite y los estilos de componentes insertan <style>
    'img-src': join("'self'", 'data:', 'blob:', 'https:', api), // foto de perfil (URL https) y evidencias
    'media-src': "'self' blob:", // videos de evidencias (se abren como blob)
    'font-src': "'self' data:",
    'connect-src': join("'self'", api, dev && 'ws: wss:'), // la API; en desarrollo, la recarga de Vite
    'object-src': "'self' blob:", // visor de PDF de las evidencias
    'frame-src': "'self' blob:",
    'worker-src': "'self'", // public/sw.js
    'manifest-src': "'self'",
    'base-uri': "'self'",
    'form-action': "'self'",
  }
  return Object.entries(directives).map(([k, v]) => `${k} ${v}`).join('; ')
}

// cspPlugin agrega la meta etiqueta al principio de <head>.
export function cspPlugin(env = {}) {
  return {
    name: 'pei-csp',
    transformIndexHtml: {
      order: 'pre',
      handler(_html, ctx) {
        const content = buildCsp({ apiUrl: env.VITE_API_URL, dev: Boolean(ctx && ctx.server) })
        return [{ tag: 'meta', attrs: { 'http-equiv': 'Content-Security-Policy', content }, injectTo: 'head-prepend' }]
      },
    },
  }
}
