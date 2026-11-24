# Pantallas y módulos del frontend

La interfaz se encuentra en `frontend/` y consume la API que permanece en `backend/`. Las pantallas se habilitan según el rol y los permisos de la sesión.

## Sitio público

- Inicio con eventos y proyectos destacados.
- Catálogo de eventos con detalle, fechas, convocatoria, bases y proyectos asociados.
- Catálogo de proyectos con detalle, equipo, ODS, estado y puntaje.
- Catálogo ODS y consulta de proyectos asociados a cada objetivo.
- Resultados publicados, seleccionables por evento.
- Inicio de sesión, recuperación y restablecimiento de contraseña.
- Canje automático o manual del enlace temporal de evaluación.

## Administración

- Resumen de actividad.
- Eventos: alta, edición, eliminación, cambio de estado, convocatoria y preselección simulada o aplicada.
- Proyectos: alta, edición, eliminación, consulta del historial, equipo, ODS, evidencias y estado.
- Personas: altas de estudiantes, evaluadores y cuentas institucionales; edición, activación, permisos adicionales y contraseña temporal.
- Catálogos: edición de carreras y grupos; consulta ODS y configuración de permisos por rol.
- Rúbricas: alta, criterios y niveles, publicación, retiro, edición y eliminación.
- Evaluadores: asignaciones, generación y revocación de enlaces temporales.
- Resultados: ranking, borrador, edición de lugares y menciones, estadísticas, publicación y retiro.
- Auditoría: filtros por categoría, usuario, acción, entidad y periodo.

## Evaluación y estudiante

- Evaluador: bandeja de proyectos asignados, captura por criterio, observaciones, guardado, finalización y reapertura con motivo.
- Estudiante: proyectos propios, detalle del equipo y evidencias, estado, puntaje y reconocimiento publicado.
- Todos los perfiles: datos personales, cambio de contraseña, cierre de otras sesiones y permisos visibles.
- Las cuentas con contraseña temporal reciben una pantalla obligatoria para actualizarla antes de continuar.

## Ejecución

Consulta [README.md](README.md) para iniciar la aplicación y conectarla a la API local.
