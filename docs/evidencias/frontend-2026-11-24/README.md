# Evidencias · frontend 2026-11-24

Capturas reales en Chrome headless (WebP). Las que dicen «sin_api» se tomaron con el backend apagado y muestran el manejo de error real, no datos simulados. `antes_*` corresponde a `4ea62e8`.

`scripts/`: compilación de verificación (`build.mjs`: `@vue/compiler-sfc` + esbuild) y pruebas headless (`dialog-test`, `nav-test`, `pwa-test`, `shots`). Requieren puppeteer y Google Chrome, que no son dependencias del proyecto, y tienen rutas del entorno de ejecución que hay que ajustar. Los resultados están en `frontend/AUDITORIA_FRONTEND.md` §5.
