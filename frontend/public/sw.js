// PEI · service worker (RN-18). Solo guarda la interfaz estática del mismo origen.
// Nunca guarda respuestas de la API, peticiones con Authorization ni otros orígenes,
// para no exponer datos de sesión ni servir información desactualizada.
const CACHE = 'pei-shell-v1'
const SHELL = ['/', '/index.html', '/manifest.webmanifest', '/favicon.svg', '/favicon.ico', '/icons/pei-icon-192.png']

self.addEventListener('install', event => {
  event.waitUntil(caches.open(CACHE).then(cache => cache.addAll(SHELL)).then(() => self.skipWaiting()))
})

self.addEventListener('activate', event => {
  event.waitUntil(caches.keys()
    .then(keys => Promise.all(keys.filter(key => key.startsWith('pei-') && key !== CACHE).map(key => caches.delete(key))))
    .then(() => self.clients.claim()))
})

self.addEventListener('fetch', event => {
  const request = event.request
  const url = new URL(request.url)
  if (request.method !== 'GET' || url.origin !== self.location.origin) return
  if (url.pathname.startsWith('/api/') || request.headers.has('Authorization')) return

  // Navegación: red primero; sin conexión, la interfaz guardada.
  if (request.mode === 'navigate') {
    event.respondWith(fetch(request).catch(() => caches.match('/index.html')))
    return
  }
  // Recursos estáticos: caché y actualización en segundo plano.
  if (/^\/(assets|icons|brand)\/|\.(svg|ico|png|webp|css|js|webmanifest)$/.test(url.pathname)) {
    event.respondWith(caches.open(CACHE).then(async cache => {
      const cached = await cache.match(request)
      const network = fetch(request).then(response => {
        if (response.ok && response.type === 'basic') cache.put(request, response.clone())
        return response
      }).catch(() => cached)
      return cached || network
    }))
  }
})
