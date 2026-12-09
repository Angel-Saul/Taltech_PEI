import { defineConfig, loadEnv } from 'vite'
import vue from '@vitejs/plugin-vue'
import { cspPlugin } from './csp.js'

// cspPlugin agrega la Content-Security-Policy a index.html (en desarrollo y al compilar).
// Usa VITE_API_URL para permitir peticiones solo a esta app y a la API (csp.js).
export default defineConfig(({ mode }) => ({
  plugins: [vue(), cspPlugin(loadEnv(mode, process.cwd(), 'VITE_'))],
  server: {
    host: '127.0.0.1',
    port: 5173,
    // Opcional: con VITE_API_URL vacío, la app llama a /api en su mismo origen y Vite lo reenvía al backend (sin CORS).
    proxy: { '/api': 'http://localhost:8080', '/health': 'http://localhost:8080' },
  },
}))
