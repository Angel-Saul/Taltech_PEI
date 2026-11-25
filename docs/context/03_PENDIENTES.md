# Pendientes priorizados

Prioridad basada en hallazgos estáticos, no en un plan aprobado.

| Prioridad | Tarea | Dependencia / evidencia |
|---|---|---|
| P0 | Ejecutar validación de backend unitario, frontend build y flujos integrados en entorno controlado. | Suites/build existen; nada se ejecutó en esta sesión. Integración requiere DB de prueba. |
| P0 | Probar manualmente los recorridos de UI contra API: visitante, admin/coordinador, docente, estudiante, recovery, upload/evaluación/resultados. | App.vue y COBERTURA describen flujos; no existe evidencia E2E de este corte. |
| P1 | Dividir el monolito frontend/src/App.vue en componentes/vistas y concentrar validación de formularios. | Reduce complejidad; requerirá tests/regresión antes de cambios grandes. |
| P1 | Auditar accesibilidad de foco, contraste, tamaños auxiliares, teclado, zoom y lector de pantalla. | DESIGN_SYSTEM identifica halo de bajo contraste posible, ámbar 4.40:1 y texto 8–10 px. Medir UI real. |
| P1 | Sincronizar CSS heredado y tokens del sistema visual; validar uso correcto de activos de marca. | style.css y design-system.css contienen tokens/HEX paralelos. No cambiar apariencia sin especificación. |
| P1 | Cotejar frontend/COBERTURA.md y OpenAPI contra comportamiento real y errores/casos límite. | Revisión estática actual no prueba interacción ni contrato ejecutado. |
| P2 | Extraer y mapear Requerimientos Funcionales/No Funcionales y reglas institucionales PDF/DOCX al sistema real. | Fuentes disponibles, no cotejadas aquí. |
| P2 | Revisar dependencias y seguridad operativa (TLS, CORS, SMTP, localStorage, uploads, retención/backups). | Lockfiles presentes; falta SCA/deployment review. |
| P2 | Definir siguiente versión del esquema y proceso controlado de migración. | Solo 0003/0004 y verificación al arrancar; no hay migrador automático identificado. |

## Orden recomendado

1. Build frontend y suites backend en entorno seguro.
2. Recorrido manual guiado sobre DB de prueba, registrando brechas entre UI, contrato y backend.
3. Arreglar bugs funcionales comprobados; añadir pruebas.
4. Refactor visual/arquitectónico solo con regresión y requisitos claros.
5. Validar requisitos institucionales y seguridad operacional antes de despliegue.

No se identificó operación API marcada TODO ni se confirmó que toda funcionalidad de COBERTURA opere end-to-end.
