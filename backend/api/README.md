# API REST de PEI

La API ofrece las operaciones del sistema por HTTP/JSON. El contrato completo de parámetros, esquemas, permisos y respuestas vive en [openapi.yaml](openapi.yaml), servido por el backend en /openapi.yaml y Swagger UI en /docs.

## Convenciones

- Base local: http://localhost:8080; rutas funcionales bajo /api/v1.
- REST con net/http ServeMux; payload JSON salvo carga y descarga de evidencias.
- Respuestas correctas varían por operación: objeto, colección items, sesión o 204 sin contenido.
- Identificadores de ruta {id}, {numero}; filtros de lista como q, estado, evento, carrera, orden, page/limit según operación. OpenAPI define los nombres, rangos y formatos exactos.
- GET /health informa dependencias y Outbox; GET /health/live solo confirma que el proceso vive.
- Ejemplos de filtros: /eventos acepta q, estado, carrera_id y orden; /proyectos acepta q, evento_id, carrera_id, estatus y orden; /auditoria filtra por entidad/acción/usuario/periodo. page inicia en 1 y limit es 1–200 (default 50) donde se declara.
- Las listas paginadas usan items/total/page/limit en esquemas como UsuarioPage y AuditResult; otras rutas tienen sus propios wrappers. La descarga de evidencia responde application/octet-stream; la carga es multipart/form-data.

## Endpoints implementados

Los paths de esta tabla bajo /api/v1 omiten ese prefijo para legibilidad. Cada combinación método/path se registra en módulos Go y OpenAPI.

| Dominio | Métodos y rutas |
|---|---|
| Sistema | GET /health; GET /health/live |
| Sesión | POST /auth/login; POST /auth/refresh; POST /auth/logout; POST /auth/logout-all; GET/PATCH /auth/me; PUT /auth/password; GET /auth/permisos; POST /auth/recuperar; POST /auth/restablecer; POST /auth/enlace |
| Auditoría | GET /auditoria; GET /proyectos/{id}/historial |
| Usuarios | GET/POST /usuarios; GET/PATCH /usuarios/{id}; PATCH /usuarios/{id}/estado; POST /usuarios/{id}/password-temporal; PUT /usuarios/{id}/permisos; GET /roles; PUT /roles/{id}/permisos |
| Personas | GET/POST /estudiantes; GET/PATCH /estudiantes/{id}; GET/POST /evaluadores; GET/PATCH /evaluadores/{id} |
| Catálogos | GET/POST /carreras; GET/PATCH /carreras/{id}; GET/POST /grupos; GET/PATCH /grupos/{id}; GET /ods; GET /ods/{numero}/proyectos |
| Eventos | GET/POST /eventos; GET/PATCH/DELETE /eventos/{id}; PATCH /eventos/{id}/estado; GET/PUT /eventos/{id}/convocatoria; POST /eventos/{id}/convocatoria/publicar; POST /eventos/{id}/convocatoria/despublicar; POST /eventos/{id}/proyectos; POST /eventos/{id}/preseleccion |
| Proyectos/evidencias | GET/POST /proyectos; GET/PATCH/DELETE /proyectos/{id}; PUT /proyectos/{id}/integrantes; PUT /proyectos/{id}/ods; PATCH /proyectos/{id}/estatus; GET/POST /proyectos/{id}/evidencias; GET /evidencias/{id}/archivo; DELETE /evidencias/{id} |
| Rúbricas | GET/POST /eventos/{id}/rubricas; GET/PATCH/DELETE /rubricas/{id}; PUT /rubricas/{id}/criterios; POST /rubricas/{id}/publicar; POST /rubricas/{id}/despublicar |
| Evaluaciones | GET/POST /eventos/{id}/asignaciones; DELETE /asignaciones/{id}; GET /mis-evaluaciones; GET/POST /proyectos/{id}/evaluaciones; GET /evaluaciones/{id}; PUT /evaluaciones/{id}/detalles; POST /evaluaciones/{id}/completar; POST /evaluaciones/{id}/reabrir |
| Enlaces de evaluador | GET/POST /eventos/{id}/enlaces; DELETE /enlaces/{id} |
| Resultados | GET /eventos/{id}/ranking; GET/PUT /eventos/{id}/resultados; POST /eventos/{id}/resultados/desde-ranking; POST /eventos/{id}/resultados/publicar; POST /eventos/{id}/resultados/despublicar; GET /eventos/{id}/estadisticas |

## Autenticación y autorización

Enviar Authorization: Bearer <access_token> en rutas protegidas. Login devuelve access y refresh; refresh rota el refresh token. Login/refresh/logout, recuperación/restablecimiento y canje de enlace tienen política pública o limitada específica. El backend verifica permisos independientemente del cliente.

Roles: administrador, coordinador, docente, estudiante. Permisos: usuarios.gestionar, catalogos.gestionar, eventos.gestionar, rubricas.gestionar, evaluadores.asignar, proyectos.registrar, proyectos.ver_todos, proyectos.cambiar_estatus, evaluaciones.capturar, resultados.publicar y reportes.ver. También hay concesiones adicionales por usuario. La matriz efectiva está descrita en backend/README.md y aplicada por middleware.

Según la matriz del README backend y esquema v4: administrador recibe los 11 permisos; coordinador recibe gestión de eventos/rúbricas, asignación de evaluadores, registro/consulta global/cambio de estado de proyectos, publicación de resultados y reportes; docente recibe captura de evaluaciones; estudiante no recibe permisos de gestión (sus consultas están sujetas a visibilidad). Concesiones por usuario pueden ampliar permisos.

## Parámetros, respuestas y errores

OpenAPI define cuerpo/obligatoriedad/campos para login, CRUD, estados, filtros, upload multipart y respuestas. Ejemplo: POST /api/v1/auth/login con JSON que contenga email y password. Perfil/sesión devuelven access_token, tipo, expiración y usuario/rol/permisos. Los filtros y resultados exactos dependen de cada operación; no asumir que todas las colecciones usan la misma forma.

Los errores usan objeto error con codigo, mensaje, detalles y request_id; detalles/request_id pueden omitirse. HTTP documentado incluye 200, 201, 202, 204, 400, 401, 403, 404, 405, 409, 413, 422, 429, 500 y 503. Los códigos de aplicación incluyen validacion, no_encontrado, conflicto, regla_de_negocio, no_autenticado, sin_permiso, solicitud_invalida, solicitud_demasiado_grande, metodo_no_permitido, servicio_no_disponible, error_interno, demasiados_intentos y cambio_password_requerido. Se envía X-Request-ID.

Ejemplo PowerShell, con cuenta local propia:

    $base = 'http://localhost:8080/api/v1'
    $body = @{ email = 'usuario@ejemplo.test'; password = '<contraseña>' } | ConvertTo-Json
    $session = Invoke-RestMethod -Method Post -Uri "$base/auth/login" -ContentType 'application/json' -Body $body
    $headers = @{ Authorization = ('Bearer ' + $session.access_token) }
    Invoke-RestMethod -Uri "$base/auth/me" -Headers $headers

## Documentación y pendientes

Contrato OpenAPI 3.0.3, info.version 0.8.0. TestRBACMatrixCoversOpenAPI compara operaciones y matriz; existe en código, no se ejecutó durante esta documentación. No se encontró endpoint etiquetado TODO en el contrato. Los huecos de UI o requisitos institucionales se deben cotejar antes de proponer rutas nuevas.
