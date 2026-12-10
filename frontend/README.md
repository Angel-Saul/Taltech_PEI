# Frontend PEI

SPA con Vue 3 y Vite 6, JavaScript. Consume la API separada en ../backend/ por HTTP y no accede a MySQL/MongoDB.

## Ejecución

Requiere Node/npm según package.json. Inicia backend con ../Recursos/INSTALACION.md; copia .env.example a .env y configura VITE_API_URL (por defecto http://localhost:8080). Desde frontend: npm install y npm run dev; abre http://localhost:5173. Para compilar: npm run build; para servir el resultado: npm run preview. Para las pruebas del cliente HTTP: npm test (node --test, sin dependencias). En el corte del 2026-11-24, `npm run build` no se ejecutó con Vite (estaba bloqueado en el entorno de Claude); la compilación se verificó con @vue/compiler-sfc y esbuild. Ver AUDITORIA_FRONTEND.md.

## Arquitectura activa

- src/main.js monta Vue y Router e importa las hojas CSS.
- src/App.vue contiene rutas públicas/privadas, navegación, formularios, vistas, modales, carga de datos y acciones.
- src/api.js centraliza fetch, JSON/FormData, Bearer, una renovación única compartida ante 401 (evita que el backend revoque las sesiones por reutilizar el refresh token), mensajes por código HTTP, URL/query y no-store.
- src/composables/useFeedback.js y src/components/FeedbackHost.vue: avisos (toasts) y diálogos de confirmación accesibles. Sustituyen alert/confirm/prompt.
- src/components/BrandLogo.vue: marca PEI en SVG en línea (ver BRAND_GUIDELINES.md).
- public/manifest.webmanifest, public/sw.js, public/icons y public/brand: PWA (RN-18). El service worker solo guarda la interfaz estática, nunca la API. Se registra únicamente en producción.
- tests/api.test.mjs: pruebas del cliente HTTP.
- src/components/AppIcon.vue dibuja iconos SVG inline; HomeEventShowcase.vue presenta eventos.
- src/style.css conserva estilos base heredados minificados; src/design-system.css define tokens y sobrescrituras visuales actuales.
- package.json, package-lock.json y vite.config.js describen toolchain/configuración.

En esta versión funcional no hay Pinia ni biblioteca de formularios; el estado usa Composition API y App.vue es un componente grande. Hay archivos Vue legacy presentes localmente, excluidos por .git/info/exclude; no pertenecen al árbol Git ni al arranque actual y deben preservarse.

## Vistas y rutas

Públicas: / (inicio), /eventos, /proyectos, /ods, /ranking, /login, /recuperar y /restablecer. Privadas: /app y /app/eventos, /proyectos, /usuarios, /catalogos, /rubricas, /asignaciones, /evaluaciones, /resultados, /auditoria y /perfil. Son rutas history fallback atendidas por App.vue.

La UI diferencia administrador/coordinador, docente/evaluador y estudiante. visibleNav combina el menú del rol con las secciones que dan los permisos específicos del usuario (RN-10). Si alguien abre una sección privada sin permiso, se le redirige a /app. La API vuelve a autorizar cada operación. Consulta [COBERTURA.md](COBERTURA.md) para operaciones descritas.

## Estado, formularios y API

Estado local con ref, computed, reactive y watch. Formularios usan controles HTML (required, email/password, minlength en algunos flujos), reglas API y feedback de error/toast; no hay validación central con esquema. api.js agrega Bearer, renueva una vez con /auth/refresh, usa cache no-store y trata 204, JSON y multipart.

Sesión persistida en localStorage bajo pei.session.v1. VITE_API_URL se incorpora al bundle, no guardar secretos allí. La UI incluye gestión de cuenta temporal, cambio/recuperación y canje de enlace evaluador.

## Responsive e identidad visual

CSS responsive con puntos 1080/760/420px en design-system.css y 1050/760/380px en style.css, navegación móvil, tablas horizontales y prefers-reduced-motion. Tema claro únicamente; no se encontró Tailwind ni SCSS. Botones, tarjetas, status pills, formularios, tablas, toasts, modales e iconos son reutilizables. La UI usa la marca PEI (BrandLogo) y su favicon. El logo blanco de TALTECH está en `../Recursos/logos/taltech-logo-blanco.png` para materiales del equipo; la aplicación no lo muestra.

Inventario visual y auditoría: [DESIGN_SYSTEM.md](DESIGN_SYSTEM.md) y [PALETA_COLORES.html](PALETA_COLORES.html).

## Pendientes observados

Dividir App.vue en vistas/componentes; añadir pruebas automatizadas/build de CI; unificar validación de formularios; revisar accesibilidad en navegador y cotejar cobertura descrita contra cada ruta/API. La cobertura está documentada, no comprobada end-to-end aquí.
