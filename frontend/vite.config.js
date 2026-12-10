import { defineConfig, loadEnv } from 'vite'
import vue from '@vitejs/plugin-vue'
import { cspPlugin } from './csp.js'

// cspPlugin agrega la Content-Security-Policy a index.html (en desarrollo y al compilar).
// Usa VITE_API_URL para permitir peticiones solo a esta app y a la API (csp.js).
// SEI_API_PROXY (sin prefijo VITE_, no llega al navegador) indica a qué API reenvía el proxy de Vite.
// Con la API en HTTPS: SEI_API_PROXY=https://localhost:8080. Node valida el certificado; con mkcert,
// definir NODE_EXTRA_CA_CERTS con el rootCA.pem de `mkcert -CAROOT` antes de `npm run dev`.
export default defineConfig(({ mode }) => {
  const apiProxy = loadEnv(mode, process.cwd(), 'SEI_').SEI_API_PROXY || 'http://localhost:8080'
  return {
    plugins: [vue(), cspPlugin(loadEnv(mode, process.cwd(), 'VITE_'))],
    server: {
      host: '127.0.0.1',
      port: 5173,
      // Opcional: con VITE_API_URL vacío, la app llama a /api en su mismo origen y Vite lo reenvía al backend (sin CORS).
      proxy: { '/api': apiProxy, '/health': apiProxy },
    },
  }
})
