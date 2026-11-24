# Frontend PEI

Aplicación web en Vue 3 y Vite. La API se mantiene separada en `../backend`.

## Ejecución local

1. Inicia el backend siguiendo las instrucciones de [`../INSTALACION.md`](../INSTALACION.md). La API debe estar disponible en `http://localhost:8080`.
2. En una terminal, entra a `frontend/` e instala las dependencias:

   ```powershell
   npm install
   Copy-Item .env.example .env
   npm run dev
   ```

3. Abre `http://localhost:5173`.

Para apuntar a otra API local, cambia `VITE_API_URL` en el archivo `.env` y reinicia Vite. La API permite CORS desde `http://localhost:5173` y `http://127.0.0.1:5173`.

## Compilar

```powershell
npm run build
npm run preview
```

La salida estática se genera en `frontend/dist/`. Esta aplicación no incluye ni modifica el servicio de backend.
