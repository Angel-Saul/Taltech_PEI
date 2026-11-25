# Contexto técnico actual

Corte: 2026-11-24 · Rama de trabajo Luis · main local con punto de guardado 0c80df2.

> Actualización 2026-11-24 (frontend): auditoría, correcciones P0, RN-06/08/10/18, sistema de avisos, nueva marca PEI y PWA. Ver frontend/AUDITORIA_FRONTEND.md y 06_HANDOFF_CLAUDE.md.

## Estado y flujo Git

- Raíz del repo: Taltech_PEI. Se ejecutó git fetch origin con éxito.
- Antes de integrar: main local b121afb estaba 10 commits detrás de origin/main decc9c8; Luis df8fdc6 coincidía con origin/Luis. Luis era ancestro de origin/main.
- main avanzó por fast-forward a decc9c8 y recibió el commit documental 0c80df2.
- Una corrección de enlaces del README se guardó en main como 4d07a68 y también se integró en Luis.
- Luis avanzó por fast-forward de df8fdc6 a 4d07a68: main → Luis. No hubo conflictos; la historia de Luis y commits de main se conservan.
- Tras la integración Luis quedó 16 commits por delante de origin/Luis. No se publicaron ramas.
- El archivo preexistente PEI_estado_y_siguientes_pasos.md permanece sin seguimiento y sin cambios. Se conservaron archivos locales excluidos por .git/info/exclude; no se incorporan al producto.

## Estado funcional verificado estáticamente

Backend Go 1.25 con API REST OpenAPI 3.0.3 (v0.8.0), rutas para identidad, catálogos, eventos, proyectos/evidencias, rúbricas, evaluación, enlaces, resultados y auditoría. Esquema SQL versionado por scripts 0003/0004; MySQL persiste negocio y Outbox, MongoDB almacena proyección de auditoría.

El frontend versionado actual llegó en origin/main: Vue 3 + Vite 6 con vistas públicas y privadas de administrador/coordinador, evaluador y estudiante. Su implementación está principalmente en frontend/src/App.vue, con cliente API y dos componentes. Ver frontend/COBERTURA.md. La hoja design-system.css define tema claro violeta/lavanda; los SVG incluyen identidad azul.

La documentación anterior de noviembre 23 decía que la UI no existía; quedó obsoleta por los commits de main. El README general ya está actualizado desde el propósito original documentado en c019d18.

## Calidad de evidencia y límites

Esta revisión es de código versionado y Git. No se ejecutaron pruebas, build, migraciones ni consultas de DB. No se leyó .env ni se mostró ninguna credencial. No se hizo análisis dinámico, de vulnerabilidades o cotejo íntegro de PDFs/DOCX. El estado local de origin/Luis es comparación de refs luego de fetch; no hubo push.

## Fuentes

- Git: c019d18 (README inicial), df8fdc6 (rename a backend), decc9c8 (origin/main actualizado), 0c80df2 (punto de guardado README), 4d07a68 (corrección de enlaces).
- General: README.md; API: backend/api/README.md y openapi.yaml.
- Implementación: backend/internal, frontend/src/App.vue, frontend/src/api.js, frontend/src/design-system.css.
- Especializados: backend/README.md, frontend/README.md, frontend/DESIGN_SYSTEM.md y docs/context/01–06.
