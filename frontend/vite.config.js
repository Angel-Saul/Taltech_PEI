import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  plugins: [vue()],
  server: {
    host: '127.0.0.1',
    port: 5173,
    // Opcional: con VITE_API_URL vacío, la app llama a /api en su mismo origen y Vite lo reenvía al backend (sin CORS).
    proxy: { '/api': 'http://localhost:8080', '/health': 'http://localhost:8080' },
  },
})
