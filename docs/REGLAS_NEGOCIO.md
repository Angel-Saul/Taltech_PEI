# Reglas de negocio y estado

Resumen de código/README backend; las reglas institucionales completas aún requieren cotejo con Documentacion/.

| Dominio | Regla y estado |
|---|---|
| Roles | Administrador, coordinador, docente, estudiante. Permisos bitmask y grants por usuario. API impone seguridad; UI filtra navegación. Código en internal/auth y guards server. |
| Sesión | Access JWT HS256 y refresh rotatorio; contraseña bcrypt; cuenta temporal limitada a flujos de actualización. |
| Eventos | Estados de dominio con transiciones limitadas; etiqueta visible próximo/activo/finalizado según fechas/zona horaria. |
| Registro de proyecto | Evento/periodo válido; equipo 1–10, un líder, grupo consistente; estudiante no duplicado en otro proyecto del evento. |
| Preselección RN-02 | Descripción mínima configurable (default 100), líder, ODS, evidencia y registro dentro del periodo. |
| Visibilidad | Sin proyectos.ver_todos, el usuario solo accede a proyectos relacionados según integrante/asignación; respuestas pueden ocultar existencia. |
| Evidencias | Formatos permitidos por contenido, SHA-256, límite configurable (default 10 MB); archivo repetido en el proyecto da conflicto. |
| Rúbrica | Borrador/publicada/bloqueada; ponderación total 100 y niveles por criterio; trigger/servicio restringen cambios según evaluaciones. |
| Evaluación | Evaluador debe estar asignado; finalización exige criterios; fase final sobre proyectos elegibles; puntaje es promedio final. Hay endpoint de reapertura. |
| Enlaces | Link de evaluación limitado/expirable/canjeable, rate limit y permisos acotados. |
| Resultados | Ranking por puntaje con empates; publicación controlada por permiso, resultados públicos según contrato. |
| Recuperación | Respuesta pública uniforme; token de un uso almacenado como hash; SMTP configurable. |
| Auditoría | Escribe bitácora/outbox en MySQL en la transacción del cambio; publicación eventual idempotente a Mongo; no existe ACID entre DB. |

Evidencia: backend/internal/{auth,eventos,proyectos,rubricas,evaluaciones,enlaces,resultados,recuperacion,audit}, db/mysql y backend/README.md. Los detalles y códigos por ruta están en backend/api/openapi.yaml.

No asumir que el esquema de una instalación coincide, que todos los requisitos PDF/DOCX se cumplen ni que pruebas escritas pasaron. Ninguna prueba ni DB se ejecutó en este corte.
