<div align="center">

# 🎓 Plataforma de Evaluación de Integradoras

### **PEI · Universidad Tecnológica de Xicotepec de Juárez**

**Gestión, seguimiento y evaluación de proyectos integradores**

![Estado](https://img.shields.io/badge/Estado-En%20desarrollo-blue)
![Frontend](https://img.shields.io/badge/Frontend-Vue%203-42B883)
![Backend](https://img.shields.io/badge/Backend-Go-00ADD8)
![Base de datos](https://img.shields.io/badge/BD-MySQL%20%7C%20MongoDB-4479A1)
![PWA](https://img.shields.io/badge/PWA-Responsiva-6C63FF)

</div>

> **Proyecto integrador** · Ingeniería en Tecnologías de la Información e Innovación Digital  
> **Institución:** Universidad Tecnológica de Xicotepec de Juárez (UTXJ)  
> **Equipo:** TALTECH · **Documento académico de referencia:** septiembre de 2026

La **Plataforma de Evaluación de Integradoras (PEI)** es una solución web orientada a centralizar y organizar el ciclo de gestión de eventos, convocatorias, proyectos integradores, rúbricas, evaluaciones, usuarios y resultados académicos.

Este repositorio contiene la aplicación web, la API REST, los scripts de base de datos y la documentación académica y técnica del proyecto.

**Diseño de interfaces:** [Consultar el proyecto PEI en Figma](https://www.figma.com/design/dYZJLrSisN2Oy1lPB3KKYS/PEI-%E2%80%94-Plataforma-de-Evaluaci%C3%B3n-de-Integradores?node-id=68-1439&p=f&t=gcQcroyH1Prr0ut8-0).


La **Plataforma de Evaluación de Integradoras (PEI)** se plantea como
una aplicación web progresiva y responsiva para centralizar la gestión
de eventos, convocatorias, proyectos integradores, rúbricas,
evaluaciones, usuarios y resultados académicos de la Universidad
Tecnológica de Xicotepec de Juárez.

------------------------------------------------------------------------

## Contenido

1.  [Identidad del proyecto](#1-identidad-del-proyecto)
2.  [Descripción general](#2-descripción-general)
3.  [Problemática](#3-problemática)
4.  [Justificación](#4-justificación)
5.  [Objetivos](#5-objetivos)
6.  [Público objetivo](#6-público-objetivo)
7.  [Propuesta de valor](#7-propuesta-de-valor)
8.  [Solución propuesta y
    funcionamiento](#8-solución-propuesta-y-funcionamiento)
9.  [Alcance de la primera versión](#9-alcance-de-la-primera-versión)
10. [Arquitectura del sistema](#10-arquitectura-del-sistema)
11. [Gestión y planificación del
    proyecto](#11-gestión-y-planificación-del-proyecto)
    -   [Diagrama de Workflow](#111-diagrama-de-workflow)
    -   [Diagrama de Gantt](#112-diagrama-de-gantt)
12. [Tecnologías propuestas](#12-tecnologías-propuestas)
13. [Roles de usuario](#13-roles-de-usuario)
14. [Productos y diseño de
    interfaces](#14-productos-y-diseño-de-interfaces)
    -   [Diagrama general](#141-diagrama-general)
    -   [Sketches](#142-sketches)
    -   [Wireframes](#143-wireframes)
    -   [Diseño en Figma](#144-diseño-en-figma)
15. [Business Model Canvas](#15-business-model-canvas)
    -   [Presupuesto del proyecto](#151-presupuesto-del-proyecto)
16. [Evaluación del proyecto](#16-evaluación-del-proyecto)
17. [Relación con el ODS 4](#17-relación-con-el-ods-4)
18. [Estado del proyecto](#18-estado-del-proyecto)
19. [Integrantes del equipo](#19-integrantes-del-equipo)

20. [Instalación y ejecución](#20-instalación-y-ejecución)
21. [Estructura del repositorio](#21-estructura-del-repositorio)
22. [Pruebas y calidad](#22-pruebas-y-calidad)
23. [Seguridad y privacidad](#23-seguridad-y-privacidad)
24. [Contribución y flujo de trabajo](#24-contribución-y-flujo-de-trabajo)
25. [Licencia](#25-licencia)
26. [Contacto y seguimiento](#26-contacto-y-seguimiento)
27. [Formulación académica y diagnóstico](#27-formulación-académica-y-diagnóstico)
28. [Requisitos del sistema (SRS)](#28-requisitos-del-sistema-srs)
29. [Planeación, EDT y entregables por hito](#29-planeación-edt-y-entregables-por-hito)
30. [Impacto, evaluación financiera y riesgos](#30-impacto-evaluación-financiera-y-riesgos)

---

### 1. Identidad del proyecto

| Elemento | Información |
|---|---|
| Nombre | Plataforma de Evaluación de Integradoras |
| Acrónimo | PEI |
| Institución | Universidad Tecnológica de Xicotepec de Juárez |
| Programa educativo | Ingeniería en Tecnologías de la Información e Innovación Digital |
| Asignatura / contexto | Formulación de proyectos de tecnología |
| Tipo de solución | Aplicación web progresiva (PWA), responsiva |
| Metodología de gestión | Scrum |
| Periodo de planeación documentado | 15 semanas / 600 horas |

---

## 2. Descripción general

PEI propone un entorno digital para apoyar el ciclo académico de los
proyectos integradores, desde su registro y consulta hasta la
preselección, evaluación y visualización de resultados.

La plataforma organiza los siguientes módulos:

-   Eventos y convocatorias.
-   Registro, consulta y administración de proyectos integradores.
-   Preselección mediante requisitos mínimos.
-   Rúbricas digitales con criterios y ponderaciones.
-   Evaluación de proyectos.
-   Consulta de resultados y rankings.
-   Administración de usuarios y roles.
-   Dashboard y estadísticas generales, conforme a los servicios
    disponibles.

La aplicación cuenta con un frontend SPA desarrollado con Vue 3 y Vite, una API REST independiente desarrollada en Go y una capa de persistencia con MySQL y MongoDB para auditoría. La interfaz consume la API mediante HTTP y tokens Bearer; el frontend no se conecta directamente a las bases de datos.

---

## 3. Problemática

El proceso de registro, consulta, preselección, evaluación y
administración de proyectos integradores puede apoyarse en herramientas
separadas, hojas de cálculo, formatos impresos y correo electrónico.

Esta dispersión dificulta mantener una fuente única de información y
puede ocasionar:

-   Duplicidad en la captura de datos.
-   Uso de archivos o versiones diferentes.
-   Errores manuales en registros y cálculos.
-   Demoras al consolidar calificaciones.
-   Variaciones en la aplicación de criterios de evaluación.
-   Dificultad para dar seguimiento a cada proyecto y consultar
    resultados oportunamente.
-   Menor trazabilidad entre el registro, la revisión y la evaluación.

**Problema central:** la falta de una plataforma centralizada y
estandarizada para administrar el ciclo de evaluación de proyectos
integradores dificulta la coordinación académica, la consistencia de las
evaluaciones y la consulta oportuna de resultados.

---

## 4. Justificación

PEI se plantea como una alternativa para organizar la información
académica y facilitar el seguimiento de los proyectos integradores
mediante procesos y criterios definidos.

Su desarrollo se justifica por la necesidad de:

1.  Centralizar la información de eventos, convocatorias, proyectos,
    rúbricas y resultados.
2.  Estandarizar los criterios y ponderaciones utilizados durante la
    evaluación.
3.  Reducir la captura repetida y los errores asociados a procesos
    manuales.
4.  Facilitar la consulta de información según el rol de cada usuario.
5.  Mejorar la trazabilidad de registros, revisiones y evaluaciones.
6.  Ofrecer una interfaz responsiva que pueda utilizarse desde distintos
    dispositivos.

La alternativa seleccionada en la documentación es el desarrollo
interno, debido a que permite adaptar la solución al flujo académico de
la UTXJ y mantener control sobre sus reglas y evolución. La viabilidad
como sistema productivo requiere completar y validar las dependencias
técnicas, de seguridad, infraestructura y operación institucional.

---

## 5. Objetivos

### Objetivo general

Desarrollar, durante un periodo de referencia de 15 semanas, un
prototipo funcional de plataforma web progresiva y responsiva que
centralice la administración de usuarios, eventos, convocatorias,
rúbricas y proyectos integradores, y facilite la consulta, preselección,
evaluación y visualización de resultados conforme a las reglas de
negocio.

### Objetivos específicos

-   Organizar los requerimientos funcionales y no funcionales de los
    módulos.
-   Construir una interfaz modular y responsiva para computadoras,
    tabletas y teléfonos.
-   Implementar navegación, manejo de estado y consumo de servicios
    mediante las tecnologías definidas.
-   Aplicar validaciones, criterios de preselección, ponderaciones y
    permisos de interfaz.
-   Integrar el frontend con servicios REST o Mock API para probar los
    flujos.
-   Realizar pruebas funcionales y registrar defectos, limitaciones y
    evidencias.
-   Entregar manuales y documentación para instalar, probar y comprender
    el prototipo.

---

## 6. Público objetivo

| Público objetivo | Necesidad / participación |
|---|---|
| Estudiantes | Consultar eventos y proyectos, registrar o consultar información permitida y visualizar resultados. |
| Docentes evaluadores | Acceder a proyectos asignados y capturar evaluaciones mediante rúbricas. |
| Coordinadores | Gestionar eventos, convocatorias, preselección, proyectos y evaluaciones autorizadas. |
| Administradores | Administrar usuarios, configuración y permisos. |
| Product Owner / representante | Validar prioridades, reglas institucionales, funcionales y criterios de aceptación. |

---

## 7. Propuesta de valor

PEI busca ofrecer a la comunidad universitaria un entorno unificado para
gestionar y evaluar proyectos integradores.

Su propuesta de valor se basa en:

-   **Centralización:** reunir información que actualmente puede
    encontrarse en diferentes formatos y herramientas.
-   **Estandarización:** utilizar rúbricas digitales y criterios de
    evaluación comunes.
-   **Agilidad:** facilitar la consulta, captura y consolidación de
    evaluaciones.
-   **Trazabilidad:** dar seguimiento a registros, revisiones,
    calificaciones y acciones relevantes, de acuerdo con la persistencia
    que se implemente.
-   **Accesibilidad de uso:** ofrecer una interfaz responsiva y
    orientada a distintos dispositivos.
-   **Organización por roles:** mostrar funciones y acciones según los
    permisos correspondientes.

Los beneficios descritos son objetivos y resultados esperados; su
impacto real deberá comprobarse mediante pruebas y mediciones con
usuarios.

---

## 8. Solución propuesta y funcionamiento

La solución consiste en una aplicación web progresiva que organiza el
flujo de trabajo de los proyectos integradores.

### Flujo general de funcionamiento

1.  El usuario ingresa a la plataforma mediante el módulo de
    autenticación.
2.  La interfaz presenta las opciones disponibles de acuerdo con el rol
    asignado.
3.  Los usuarios autorizados consultan o administran eventos y
    convocatorias.
4.  Se registran y consultan los proyectos participantes.
5.  Los proyectos pasan por una revisión de requisitos mínimos para su
    preselección.
6.  Los docentes evaluadores aplican las rúbricas correspondientes.
7.  El sistema calcula los puntajes a partir de los criterios y
    ponderaciones configurados.
8.  Los resultados y rankings se presentan conforme a los datos
    disponibles y los permisos.
9.  Los administradores gestionan usuarios, roles y configuraciones
    autorizadas.

### Módulos principales

| Módulo | Función |
|---|---|
| Autenticación | Permitir el acceso mediante credenciales, de acuerdo con el servicio disponible. |
| Inicio / Dashboard | Presentar un resumen de eventos, proyectos, evaluaciones y estadísticas disponibles. |
| Eventos y convocatorias | Consultar y administrar eventos, fechas, estados y convocatorias relacionadas. |
| Proyectos | Registrar, listar, buscar, filtrar y consultar proyectos integradores. |
| Preselección | Revisar requisitos mínimos y determinar qué proyectos pueden avanzar. |
| Rúbricas | Crear, consultar y editar criterios, niveles y ponderaciones. |
| Evaluación | Capturar resultados y comentarios conforme a la rúbrica asignada. |
| Resultados / Ranking | Consultar puntajes y resultados según evento y permisos. |
| Administración | Gestionar usuarios, roles, proyectos, eventos y rúbricas autorizadas. |

---

## 9. Alcance de la primera versión

El repositorio actual contiene una aplicación web y una API separada. El alcance debe entenderse en dos niveles: el alcance académico planteado inicialmente y el estado técnico que se observa en el código versionado.

### Funcionalidades contempladas en el producto

- Consulta y administración de eventos y convocatorias.
- Registro, consulta y administración de proyectos integradores.
- Gestión de usuarios, estudiantes, docentes, evaluadores y catálogos.
- Preselección de proyectos mediante reglas de negocio.
- Administración de rúbricas y asignación de evaluadores.
- Captura de evaluaciones, cálculo de puntajes y reapertura controlada.
- Consulta y publicación de resultados, rankings y estadísticas.
- Gestión de evidencias asociadas a proyectos.
- Autenticación, sesiones y permisos por rol.
- Auditoría de operaciones y capacidades PWA para la interfaz estática.

### Límites y consideraciones

- El repositorio contiene código de frontend y backend, pero su presencia no demuestra por sí sola que el sistema esté desplegado o validado en un entorno institucional.
- La instalación local requiere configurar las bases de datos y las variables de entorno.
- MongoDB se utiliza para el destino de auditoría; MySQL es la fuente principal de datos de negocio.
- El service worker de la interfaz almacena recursos estáticos; no debe interpretarse como sincronización offline de operaciones de negocio.
- La puesta en producción requiere validar infraestructura, dominio, HTTPS, correo institucional, respaldos, monitoreo, privacidad y soporte.

> **Estado de alcance:** las funciones descritas en este README se documentan a partir del código y los archivos versionados. La disponibilidad real de cada flujo debe confirmarse mediante ejecución y pruebas en el ambiente correspondiente.

---

## 10. Arquitectura del sistema

PEI utiliza una arquitectura cliente-servidor con frontend y backend separados.

### Vista general

```text
┌───────────────────────────────────────────────┐
│                  Usuarios                     │
│ Estudiante · Docente · Coordinador · Admin    │
└───────────────────────┬───────────────────────┘
                        │ Navegador
                        ▼
┌───────────────────────────────────────────────┐
│             Frontend: Vue 3 + Vite            │
│ SPA · Vue Router · componentes · PWA          │
└───────────────────────┬───────────────────────┘
                        │ HTTP / JSON
                        │ Authorization: Bearer JWT
                        ▼
┌───────────────────────────────────────────────┐
│              Backend: API REST Go             │
│ net/http · servicios · validaciones · RBAC    │
└───────────────────┬───────────────────┬───────┘
                    │                   │
                    ▼                   ▼
          ┌─────────────────┐  ┌─────────────────────┐
          │ MySQL           │  │ MongoDB             │
          │ Datos de negocio│  │ Eventos de auditoría│
          │ y bitácora      │  │ audit_events        │
          └─────────────────┘  └─────────────────────┘
```

### Componentes principales

| Capa | Tecnología | Responsabilidad |
|---|---|---|
| Interfaz | Vue 3 | Vistas, formularios, navegación y experiencia de usuario. |
| Herramienta frontend | Vite 6 | Servidor de desarrollo y compilación. |
| Enrutamiento | Vue Router 4 | Navegación de la SPA. |
| Cliente HTTP | Fetch API, centralizado en `frontend/src/api.js` | Comunicación con la API, Bearer token y renovación de sesión. |
| Backend | Go 1.25, `net/http` | API REST, reglas de negocio, autenticación y autorización. |
| Persistencia principal | MySQL 8 | Datos académicos, usuarios, proyectos, evaluaciones y bitácora. |
| Auditoría | MongoDB 7 | Almacenamiento de eventos publicados desde la Outbox de MySQL. |
| PWA | Web App Manifest y Service Worker | Instalabilidad y caché de recursos estáticos. |
| Contrato API | OpenAPI 3.0.3 | Descripción de endpoints y documentación Swagger. |

### Decisiones técnicas relevantes

- MySQL funciona como fuente de verdad para los datos de negocio.
- MongoDB recibe eventos de auditoría mediante un patrón Outbox; la publicación es eventual y no constituye una transacción distribuida ACID.
- El frontend no accede directamente a MySQL ni a MongoDB.
- La API verifica permisos en el servidor; ocultar opciones en la interfaz no sustituye la autorización del backend.
- Los archivos de evidencia se almacenan en el sistema de archivos local configurable, no en MongoDB.

Documentación ampliada: [Arquitectura](docs/ARQUITECTURA.md), [Mapa del repositorio](docs/MAPA_PROYECTO.md) y [Reglas de negocio](docs/REGLAS_NEGOCIO.md).

---

## 11. Gestión y planificación del proyecto

La gestión se plantea mediante **Scrum**, con entregas incrementales,
revisión continua, integración frecuente y control del alcance. La
propuesta de referencia considera un equipo de dos programadores y
sprints de dos semanas.

### Roles de Scrum

| Rol | Responsabilidad |
|---|---|
| Product Owner | Representar las necesidades institucionales, priorizar el Product Backlog y validar criterios. |
| Scrum Master | Facilitar los eventos Scrum y apoyar la eliminación de impedimentos. |
| Developers | Diseñar, desarrollar, integrar, probar y documentar los incrementos. |

### Flujo de trabajo

1.  Refinar y priorizar el Product Backlog.
2.  Seleccionar el objetivo y las tareas del Sprint.
3.  Desarrollar por módulos con interfaces acordadas.
4.  Integrar cambios frecuentemente en Git/GitHub y realizar revisiones.
5.  Probar criterios funcionales, permisos y responsividad.
6.  Presentar el incremento y recopilar observaciones.
7.  Registrar aprendizajes y ajustar el siguiente ciclo.

### Hitos de entrega

| Hito | Resultado verificable | Evidencia |
|---|---|---|
| H1. Requisitos | Alcance, actores, reglas, historias y criterios. | Backlog, acuerdos y matriz de requisitos. |
| H2. Base técnica | Repositorio, dependencias, navegación y estructura modular. | Commits, estructura y manual de instalación. |
| H3. Módulos | Vistas priorizadas de eventos, proyectos, usuarios, rúbricas y evaluación. | Demostración y capturas de prueba. |
| H4. Integración | Servicios API / Mock API conectados y errores documentados. | Configuración, rutas y pruebas. |
| H5. Calidad | Validaciones, permisos de interfaz y pruebas ejecutadas. | Matriz de pruebas y defectos. |
| H6. Entrega | Prototipo, manuales, reporte y presentación. | Versionado, manuales y limitaciones. |

---
### 11.1 Diagrama de Workflow

El flujo de trabajo del equipo se organiza desde la priorización de
requisitos hasta la revisión del incremento. El diagrama visual
correspondiente puede agregarse en este apartado.

**Archivo / recurso:**
`<!-- Agregar aquí la ruta o enlace al diagrama de Workflow -->`

---

### 11.2 Diagrama de Gantt

La planeación de referencia considera 15 semanas y 600 horas:

| Fase | Semanas | Horas orientativas | Resultado |
|---|---|---:|---|
| Planeación y análisis | 1–2 | 80 | Requisitos, historias, arquitectura inicial y plan. |
| Diseño / base técnica | 2–3 | 80 | Frontend, navegación, diseño y repositorio. |
| Desarrollo de módulos | 4–9 | 240 | Implementación incremental de módulos priorizados. |
| Integración | 9–11 | 80 | API / Mock API, contratos y manejo de errores. |
| Pruebas / corrección | 12–13 | 60 | Pruebas funcionales, responsividad y correcciones. |
| Documentación / entrega | 14–15 | 60 | Manuales, evidencias, validación y presentación. |

**Archivo / recurso:**
`<!-- Agregar aquí la ruta o enlace al diagrama de Gantt -->`

Las semanas y horas son una distribución de planeación documentada;
deben contrastarse con el registro real de trabajo.

---

## 12. Tecnologías utilizadas

La siguiente tabla se basa en los archivos de configuración versionados del repositorio.

| Tecnología | Versión / referencia | Uso |
|---|---|---|
| Vue.js | 3.5.x | Construcción de la interfaz. |
| Vite | 6.3.x | Desarrollo y compilación del frontend. |
| Vue Router | 4.5.x | Navegación de la aplicación. |
| JavaScript | ES Modules | Lógica del frontend. |
| Go | 1.25.0 | Desarrollo de la API REST. |
| MySQL | 8.0.19 o superior | Base de datos principal. |
| MongoDB | 7 o superior | Colección de auditoría. |
| OpenAPI | 3.0.3 | Contrato de la API. |
| Git y GitHub | — | Control de versiones y colaboración. |
| Figma | — | Diseño de interfaces y recursos visuales. |

**Aclaración:** el frontend activo no utiliza Pinia, Axios ni Tailwind en su configuración versionada. La comunicación HTTP se centraliza en `frontend/src/api.js`, usando Fetch API; el estado se administra con Composition API de Vue. JSON Server no aparece como dependencia del frontend activo.

---

### 13. Roles de usuario

| Rol | Funciones generales |
|---|---|
| Estudiante | Consultar eventos y proyectos, registrar o consultar información permitida y visualizar resultados. |
| Docente Evaluador | Consultar proyectos asignados y capturar evaluaciones mediante rúbricas. |
| Coordinador | Gestionar eventos, convocatorias, preselección, proyectos y evaluaciones autorizadas. |
| Administrador | Administrar usuarios, roles, configuración y permisos. |

La interfaz debe mostrar las opciones correspondientes al rol. La
autorización definitiva de las operaciones debe validarse en el backend
antes de una implementación productiva.

---

## 14. Productos y diseño de interfaces

El diseño de interfaces busca facilitar las tareas frecuentes, utilizar etiquetas claras en español, mantener controles adecuados para dispositivos táctiles y proporcionar mensajes de validación comprensibles.

Las pantallas y módulos documentados incluyen inicio de sesión, inicio público, eventos, proyectos, ODS, ranking, panel privado, usuarios, catálogos, rúbricas, asignaciones, evaluaciones, resultados, auditoría y perfil.

---

### 14.1 Diagrama general

La arquitectura técnica se describe en [docs/ARQUITECTURA.md](docs/ARQUITECTURA.md). El diagrama de navegación o módulos funcionales debe agregarse como imagen cuando se seleccione su versión definitiva.

---

### 14.2 Sketches

Los sketches deben mostrar la organización inicial de las pantallas antes de definir los componentes visuales. Se recomienda incorporar las imágenes originales en una carpeta `docs/imagenes/` y enlazarlas desde aquí.

---

### 14.3 Wireframes

Los wireframes deben detallar la estructura de pantallas, formularios, tablas, filtros, botones y navegación. Actualmente el repositorio incluye documentación del sistema de diseño en [frontend/DESIGN_SYSTEM.md](frontend/DESIGN_SYSTEM.md).

---

### 14.4 Diseño en Figma

El diseño de la plataforma se encuentra documentado en el archivo de Figma del proyecto:

- **Archivo de diseño:** [PEI — Plataforma de Evaluación de Integradores](https://www.figma.com/design/dYZJLrSisN2Oy1lPB3KKYS/PEI-%E2%80%94-Plataforma-de-Evaluaci%C3%B3n-de-Integradores?node-id=68-1439&p=f&t=gcQcroyH1Prr0ut8-0)
- **Herramienta:** Figma.
- **Uso dentro del proyecto:** consulta del diseño de interfaces, organización visual y referencia para el desarrollo de la plataforma.

El repositorio también contiene lineamientos de marca y sistema visual en `frontend/BRAND_GUIDELINES.md` y `frontend/DESIGN_SYSTEM.md`.

---

## 15. Business Model Canvas

El Business Model Canvas permite organizar la propuesta de valor, los
usuarios o segmentos atendidos, los canales, la relación con los
usuarios, los recursos, las actividades, los aliados y la estructura de
costos.

| Bloque | Aplicación al proyecto |
|---|---|
| Segmentos de usuarios | Estudiantes, docentes evaluadores, coordinadores y administradores de la UTXJ. |
| Propuesta de valor | Centralización del ciclo de proyectos integradores y estandarización de su evaluación. |
| Canales | Plataforma web responsiva y PWA. |
| Relación con usuarios | Capacitación, manuales, acompañamiento y retroalimentación. |
| Fuentes de recursos / sostenimiento | Recursos institucionales y asignación de recursos para desarrollo y operación; el modelo financiero definitivo requiere validación. |
| Recursos clave | Equipo de desarrollo, reglas de negocio, infraestructura, repositorio, tecnologías y participación institucional. |
| Actividades clave | Desarrollo, integración, pruebas, mantenimiento, capacitación y administración. |
| Aliados clave | Áreas académicas, coordinación, administración técnica y actores institucionales que validen el proceso. |
| Estructura de costos | Desarrollo, pruebas, infraestructura, hosting, dominio, respaldos, mantenimiento, soporte y capacitación. |

Este Canvas es una síntesis de trabajo basada en el contexto del
proyecto. Los acuerdos institucionales, responsables de operación y
fuentes presupuestales deberán confirmarse.

---

### 15.1 Presupuesto del proyecto

La documentación académica maneja una inversión estimada o valor
comercial de referencia de **\$189,750 MXN**. Esta cifra no debe
interpretarse automáticamente como dinero desembolsado por la
universidad; sus componentes requieren validación.

También se documenta un beneficio monetizado potencial de **\$220,000
MXN**, sujeto a la validación de supuestos y mediciones reales.

| Concepto | Importe / tratamiento |
|---|---|
| Inversión de referencia | \$189,750 MXN |
| Beneficio monetizado estimado | \$220,000 MXN |
| Diferencia estimada | \$30,250 MXN |

Los costos recurrentes de producción ---hosting, dominio, monitoreo,
respaldos, soporte y mantenimiento--- requieren una estimación
independiente.

---

## 16. Evaluación del proyecto

La evaluación considera la factibilidad técnica, operativa, temporal,
económica y legal.

| Dimensión | Evaluación documentada | Condiciones / limitaciones |
|---|---|---|
| Técnica | Factible como prototipo con las tecnologías descritas. | Confirmar API, autenticación, persistencia, manejo de errores, compatibilidad y despliegue. |
| Operativa | Responde a la necesidad de centralización y estandarización. | Validar flujos, roles, adopción, capacitación y soporte. |
| Temporal | Planeación de 15 semanas / 600 horas. | Priorizar el MVP y controlar cambios. |
| Económica | Referencia de inversión de \$189,750 MXN y beneficios estimados de \$220,000 MXN. | Validar supuestos, operación recurrente y ausencia de doble conteo. |
| Legal / privacidad | La plataforma contempla datos personales de usuarios y resultados académicos. | Revisión institucional, retención, permisos y aviso de privacidad. |

### Indicadores de seguimiento

-   Cumplimiento de hitos.
-   Requisitos aceptados.
-   Defectos críticos abiertos.
-   Validación de rúbricas.
-   Tiempo de evaluación.
-   Tasa de errores.
-   Satisfacción de usuarios.
-   Reducción de impresiones, cuando exista una línea base comparable.

Las metas deben validarse con pruebas y mediciones. No se consideran
resultados alcanzados hasta contar con evidencia.

---

## 17. Relación con el ODS 4

PEI se relaciona con el **Objetivo de Desarrollo Sostenible 4 (ODS 4):
Educación de calidad**, debido a que busca apoyar procesos académicos
más organizados, transparentes y consistentes en la evaluación de
proyectos integradores.

La relación se plantea mediante los siguientes aportes esperados:

-   Facilitar el acceso a información académica relacionada con eventos
    y proyectos.
-   Promover criterios de evaluación más homogéneos mediante rúbricas
    digitales.
-   Mejorar la consulta y seguimiento de resultados.
-   Apoyar el trabajo de estudiantes, docentes evaluadores y
    coordinadores.
-   Favorecer el uso de herramientas digitales en procesos de gestión
    académica.

La contribución al ODS 4 es una alineación del propósito del proyecto.
Su impacto deberá evaluarse mediante indicadores y evidencia obtenida
durante su uso.

---

## 18. Estado del proyecto

En el repositorio se encuentra versionada una solución compuesta por frontend Vue 3, API REST Go, scripts de MySQL y MongoDB, documentación OpenAPI, manuales y pruebas automatizadas.

### Estado técnico observado en el repositorio

- Frontend SPA con Vue 3, Vite y Vue Router.
- API REST Go organizada por dominios funcionales.
- Persistencia de negocio en MySQL y auditoría en MongoDB.
- Autenticación JWT y control de permisos en backend.
- Contrato OpenAPI y documentación Swagger disponibles.
- Pruebas unitarias y de integración presentes en el código.
- Manual de instalación local y manual de usuario incluidos en `Documentacion/`.

### Aspectos que requieren validación antes de declarar una versión productiva

- Ejecución completa de pruebas unitarias, de integración y de extremo a extremo.
- Compilación de producción del frontend y construcción del backend en un entorno limpio.
- Despliegue en infraestructura institucional con HTTPS y dominio definitivo.
- Configuración de SMTP, respaldos, monitoreo y políticas operativas.
- Revisión institucional del aviso de privacidad, retención y tratamiento de datos personales.
- Pruebas de aceptación con estudiantes, docentes y personal coordinador.

**Estado resumido:** repositorio con implementación de frontend y backend en desarrollo. La disponibilidad productiva y la aceptación institucional no se dan por confirmadas únicamente por el contenido del repositorio.

---

### 19. Integrantes del equipo

| Integrante | Participación |
|---|---|
| Aylin Esteban Luna | Integrante del equipo |
| Angel Saúl Barrios Martínez | Integrante del equipo |
| Luis Felipe Cázarez Márquez | Integrante del equipo |
| Jonhy Neri Hernández | Integrante del equipo |
| Erick Uriel Pérez Valenzuela | Integrante del equipo |
| Juan Pablo Reyes Cruz | Integrante del equipo |
| Carlos René Morales Santos | Integrante del equipo |

**Docente:** M.T.I Marco Antonio Ramirez\
**Institución:** Universidad Tecnológica de Xicotepec de Juárez

------------------------------------------------------------------------


## Documentación relacionada

El repositorio incluye documentación técnica y académica. Los siguientes enlaces apuntan a archivos presentes en el proyecto:

### Guías técnicas

- [Instalación local](INSTALACION.md)
- [README del frontend](frontend/README.md)
- [README del backend y API](backend/README.md)
- [Documentación de endpoints](backend/api/README.md)
- [Contrato OpenAPI](backend/api/openapi.yaml)
- [Arquitectura](docs/ARQUITECTURA.md)
- [Mapa del repositorio](docs/MAPA_PROYECTO.md)
- [Reglas de negocio](docs/REGLAS_NEGOCIO.md)
- [Cobertura funcional del frontend](frontend/COBERTURA.md)
- [Auditoría del frontend](frontend/AUDITORIA_FRONTEND.md)
- [Sistema de diseño](frontend/DESIGN_SYSTEM.md)

### Documentación académica

- [Manual de Usuario PEI](Documentacion/Manual%20de%20Usuario%20PEI.pdf)
- [Manual de Instalación y Configuración de desarrollo](Documentacion/Manual%20Instalacion%20y%20Configuracion%20de%20desarrollo.pdf)
- [Reglas de Negocio](Documentacion/Reglas%20de%20Negocio.pdf)
- [Requerimientos Funcionales](Documentacion/Requerimientos%20Funcionales.pdf)
- [Requerimientos No Funcionales](Documentacion/Requerimientos%20No%20Funcionales.pdf)
- [Propuesta de Gestión Scrum](Documentacion/Propuesta_Gestion_Proyecto_SCRUM%20%28PEI%29.pdf)
- [Modelo, Justificación y Matriz de decisión](Documentacion/Modelo%2CJustificacion%2CMatriz%20%28PEI%29-1.pdf)
- [Proyecto Integrador](Documentacion/Proyecto%20Integrador-1.pdf)

---

## 20. Instalación y ejecución

La guía completa, incluidos los scripts SQL y la configuración de variables de entorno, se encuentra en [INSTALACION.md](INSTALACION.md). A continuación se resumen los comandos principales.

### Requisitos

| Herramienta | Versión mínima documentada | Necesidad |
|---|---|---|
| Git | 2 o superior | Obtener el repositorio. |
| Go | 1.25 o superior | Ejecutar la API. |
| Node.js y npm | Node.js 20 LTS o superior | Ejecutar el frontend. |
| MySQL Server | 8.0.19 o superior | Persistencia principal. |
| MongoDB y `mongosh` | MongoDB 7 o superior | Opcional para iniciar; necesario para auditoría completa. |

### Obtener el proyecto

```bash
git clone https://github.com/Angel-Saul/Taltech_PEI.git
cd Taltech_PEI
```

### Configurar e iniciar el backend

Sigue primero [INSTALACION.md](INSTALACION.md) para crear/verificar `pei_db`, aplicar las migraciones `0003_v3_base.sql` y `0004_v4.sql` cuando corresponda, y configurar `backend/.env`.

```powershell
cd backend
go mod tidy
Copy-Item .env.example .env
# Completar backend/.env con la configuración local
go run ./cmd/sei-api
```

La API escucha por defecto en `http://localhost:8080`.

### Configurar e iniciar el frontend

En otra terminal, desde la raíz del repositorio:

```powershell
cd frontend
Copy-Item .env.example .env
npm install
npm run dev
```

El frontend se sirve por defecto en `http://localhost:5173`. La variable `VITE_API_URL` debe apuntar a la dirección de la API, por defecto `http://localhost:8080`.

### Compilar y ejecutar pruebas del frontend

```bash
cd frontend
npm test
npm run build
npm run preview
```

### Ejecutar pruebas del backend

Desde `backend/`:

```bash
go test ./...
```

Las pruebas de integración pueden requerir servicios y configuración adicionales. Consulta el README del backend antes de ejecutarlas.

> **Precaución con la base de datos:** los scripts de creación y migración no deben ejecutarse sobre una base que ya contenga información sin verificar primero su estado y versión. Consulta la guía de instalación.

---

## 21. Estructura del repositorio

```text
Taltech_PEI/
├── backend/
│   ├── api/                 # OpenAPI, Swagger y documentación REST
│   ├── cmd/sei-api/         # Punto de entrada de la API
│   ├── db/mysql/            # Esquema y migraciones MySQL
│   ├── db/mongo/            # Inicialización de MongoDB
│   └── internal/            # Dominios, servicios, seguridad y auditoría
├── frontend/
│   ├── public/              # Manifest, service worker, iconos y marca
│   ├── src/                 # Aplicación Vue, API y componentes
│   ├── tests/               # Pruebas del cliente HTTP
│   └── package.json
├── docs/                    # Arquitectura, mapa y reglas de negocio
├── Documentacion/           # Manuales, requisitos y documentos académicos
├── Recursos/                # Logotipos y videos del proyecto
├── INSTALACION.md
└── README.md
```

---

## 22. Pruebas y calidad

El repositorio contiene pruebas automatizadas en el frontend y en el backend. La existencia de los archivos de prueba no significa que todas las pruebas hayan sido ejecutadas ni aprobadas en cada entorno.

| Área | Ubicación / comando | Qué documentar |
|---|---|---|
| Cliente HTTP frontend | `frontend/tests/` · `npm test` | Resultado de cada prueba y errores detectados. |
| Compilación frontend | `npm run build` | Resultado de compilación y advertencias. |
| Pruebas unitarias backend | `backend/` · `go test ./...` | Paquetes probados y resultado. |
| Integración backend | `backend/internal/integration/` | Servicios requeridos, casos ejecutados y resultados. |
| Pruebas manuales | Manual de pruebas por módulo | Capturas, datos utilizados y defectos corregidos. |

Se recomienda agregar una matriz de pruebas que identifique el módulo, caso, resultado esperado, resultado obtenido, estado y evidencia.

---

## 23. Seguridad y privacidad

El código del backend incluye mecanismos de seguridad que deben configurarse y verificarse en cada ambiente:

- Autenticación mediante JWT HS256.
- Contraseñas protegidas con bcrypt.
- Refresh tokens almacenados como hash y con rotación.
- Autorización por roles y permisos comprobada en el backend.
- Limitación de intentos de acceso y bloqueo temporal.
- Validación de archivos de evidencia y límites de carga configurables.
- Variables de entorno para credenciales y secretos.
- Registro de operaciones relevantes en bitácora y auditoría.

Para producción también se requiere HTTPS, gestión segura de secretos, respaldos, monitoreo, revisión de dependencias, políticas de retención y validación institucional del aviso de privacidad. No se deben subir archivos `.env`, contraseñas, tokens ni datos personales reales al repositorio.

---

## 24. Contribución y flujo de trabajo

El equipo trabaja con control de versiones mediante Git y GitHub. Para mantener trazabilidad:

1. Revisar la tarea o incidencia asignada.
2. Crear una rama de trabajo con un nombre descriptivo.
3. Realizar cambios acotados y mantener el código relacionado con la tarea.
4. Ejecutar las pruebas aplicables.
5. Registrar los cambios mediante commits claros.
6. Abrir un Pull Request y describir el objetivo, los archivos modificados y las evidencias.
7. Solicitar revisión antes de integrar los cambios.

Los nombres de ramas y las reglas de aprobación deben ajustarse al flujo vigente del equipo.

---

## 25. Licencia

No se identifica una licencia de distribución en los archivos revisados. El equipo y la institución deben definir si el repositorio será privado, académico o de código abierto y agregar el archivo `LICENSE` correspondiente antes de declarar una licencia.

---

## 26. Contacto y seguimiento

| Elemento | Información |
|---|---|
| Proyecto | Plataforma de Evaluación de Integradoras (PEI) |
| Equipo | TALTECH |
| Institución | Universidad Tecnológica de Xicotepec de Juárez |
| Repositorio | [Angel-Saul/Taltech_PEI](https://github.com/Angel-Saul/Taltech_PEI) |
| Responsable de contacto | Definir correo o responsable institucional autorizado |

---

## 27. Formulación académica y diagnóstico

La formulación académica identifica como problema central la **gestión fragmentada del registro, preselección y evaluación de proyectos integradores**. Antes de PEI, la información de eventos, convocatorias, rúbricas y proyectos se administra mediante hojas de cálculo, documentos, formatos impresos y correo electrónico. Esto dificulta la consulta, el seguimiento y la aplicación homogénea de criterios.

### Causa raíz

La causa raíz establecida mediante el análisis de los cinco porqués es la ausencia de un proceso de evaluación digital, estandarizado y centralizado, con criterios, roles y trazabilidad definidos.

El análisis de causa-raíz agrupa los factores en:
- Herramientas dispersas y ausencia de un repositorio único.
- Rúbricas y ponderaciones aplicadas manualmente.
- Falta de control de acceso por perfil.
- Conectividad variable durante eventos y ferias.
- Dificultad para consolidar y comparar resultados.

La respuesta propuesta es centralizar los registros, digitalizar las rúbricas, validar automáticamente las ponderaciones, aplicar permisos por rol y facilitar la consulta de resultados.

### Alternativa tecnológica seleccionada en la formulación

La evaluación de alternativas asignó la mayor puntuación a una **PWA a la medida con Vue.js y API REST (4.15/5)**. La alternativa de aplicación web responsiva sin PWA obtuvo 3.90/5 y se consideró como plan alternativo. La selección se justificó por el ajuste al proceso de la UTXJ, el uso desde teléfonos y tabletas y la conectividad variable en auditorios y ferias.

La documentación desarrolla PESTEL y VRIO como herramientas de análisis estratégico. Sus resultados deben leerse como evaluación académica de la propuesta, no como certificación externa.

---

## 28. Requisitos del sistema (SRS)

El documento de formulación establece **17 requisitos funcionales**: 8 del módulo de Procesos (RFP) y 9 del módulo de Registros (RFR). De ellos, 14 se clasifican como Must y 3 como Should.

### Requisitos funcionales

| ID | Funcionalidad | Prioridad |
|---|---|---|
| RFP-01 | Consultar proyectos candidatos con búsqueda, filtros y tarjetas responsivas. | Must |
| RFP-02 | Preseleccionar proyectos y validar requisitos mínimos. | Must |
| RFP-03 | Capturar calificaciones mediante rúbricas digitales ponderadas. | Must |
| RFP-04 | Calcular automáticamente las calificaciones finales. | Must |
| RFP-05 | Consultar resultados, indicadores y ranking por puntuación. | Must |
| RFP-06 | Consultar y filtrar eventos académicos. | Must |
| RFP-07 | Mostrar dashboard con estadísticas generales. | Should |
| RFP-08 | Validar requisitos documentales y detectar proyectos incompletos. | Must |
| RFR-01 | Administrar usuarios (CRUD), búsqueda y validación de correo y rol. | Must |
| RFR-02 | Administrar eventos y convocatorias (CRUD). | Must |
| RFR-03 | Administrar rúbricas, criterios, ponderaciones y niveles. | Must |
| RFR-04 | Administrar proyectos y sus relaciones con estudiantes, docentes y evaluadores. | Must |
| RFR-05 | Ofrecer tablas con búsqueda, filtros, ordenamiento y paginación. | Must |
| RFR-06 | Validar campos y asegurar que las ponderaciones de cada rúbrica sumen 100%. | Must |
| RFR-07 | Mostrar confirmaciones y errores mediante notificaciones visuales. | Must |
| RFR-08 | Permitir al administrador gestionar sus datos de perfil y seguridad. | Should |
| RFR-09 | Mostrar una página informativa “Acerca de”. | Should |

### Requisitos no funcionales

La formulación registra **25 requisitos no funcionales** distribuidos en seis categorías:

| Categoría | Enfoque |
|---|---|
| Seguridad (RNFS) | Autenticación, control de acceso, protección de rutas y gestión de sesión. |
| Rendimiento (RNFP) | PWA, caché, carga eficiente y reducción del tiempo de evaluación. |
| Usabilidad (RNFU) | Diseño responsivo Mobile First, controles táctiles y mensajes claros. |
| Mantenibilidad (RNFM) | Arquitectura modular, Git, revisión de código, convenciones y documentación. |
| Calidad (RNFQ) | Referencia a ISO 25010, heurísticas de Nielsen y medición con Lighthouse. |
| Restricciones (RNFC) | Dependencia de API y UX/UI, límite de 15 semanas y alcance de prototipo. |

Entre las metas propuestas en el SRS se encuentran: validar el 100% de las ponderaciones, permitir la captura de una evaluación en menos de dos minutos, alcanzar una puntuación Lighthouse superior a 90 y reducir el tiempo de consolidación de resultados. Son objetivos de verificación, no resultados que deban darse por alcanzados sin evidencias.

---

## 29. Planeación, EDT y entregables por hito

La línea base académica contempla **15 semanas y 600 horas-persona**, organizadas en una semana de preparación (Sprint 0) y siete sprints de dos semanas. El documento establece ocho hitos de aceptación.

| Hito | Entregable / resultado esperado |
|---|---|
| H1 | Acta, repositorio base, arquitectura inicial y backlog. |
| H2 | Acceso, autenticación y control de roles. |
| H3 | Administración de usuarios y tablas dinámicas. |
| H4 | Eventos y rúbricas con validación de ponderaciones al 100%. |
| H5 | Registro de proyectos y preselección documental. |
| H6 | Interfaz táctil y cálculo automático de evaluación. |
| H7 | Dashboard, ranking e integración con API. |
| H8 | PWA estabilizada, pruebas, manuales y entrega final. |

La EDT divide el trabajo en arquitectura y gobernanza, seguridad y navegación, gestión administrativa y académica, evaluación y resultados, y estabilización, QA y cierre. El documento incluye estimaciones paramétricas y PERT, así como una red de actividades CPM. La ruta crítica se estima en 13 semanas, más dos semanas de reserva de contingencia.

### Control de cambios

Toda solicitud que modifique el alcance debe registrarse en el Product Backlog, analizar su impacto en tiempo, costo y calidad, y ser aceptada, diferida o rechazada por el Product Owner. Con tiempo y costo fijos, una nueva funcionalidad debe desplazar trabajo de prioridad equivalente o implicar una renegociación formal.

---

## 30. Impacto, evaluación financiera y riesgos

### Beneficios esperados

**Tangibles estimados:** reducción del tiempo de evaluación y consolidación, menos reprocesos por errores de captura y menor consumo de papel e impresiones.

**Intangibles esperados:** criterios homogéneos, trazabilidad, transparencia, historial centralizado, mejor experiencia de evaluación en dispositivos móviles y fortalecimiento de competencias del equipo.

### Supuestos del caso financiero base

| Supuesto | Valor utilizado |
|---|---:|
| Eventos de integradores por año | 3 |
| Proyectos por evento | 60 |
| Evaluadores por proyecto | 3 |
| Evaluaciones por año | 540 |
| Tiempo liberado por evaluación | 0.2 horas |
| Costo estimado por hora | $200 MXN |
| Adopción | 50% en año 1; 100% en años 2 y 3 |
| Tasa de descuento | 10% anual |
| Horizonte | 3 años |

### Indicadores financieros del documento

| Indicador | Lectura A: costo total de referencia | Lectura B: desembolso de la UTXJ |
|---|---:|---:|
| Inversión inicial | $189,750 | $0 |
| TCO a 3 años | $238,000 | $48,250 |
| Beneficios tangibles a 3 años | $93,450 | $93,450 |
| ROI | −60.7% | 93.7% |
| VAN al 10% | −$153,907 | +$35,843 |
| Payback | 9.6 años | Flujo positivo desde el año 1 |
| SROI a 3 años | 0.54 | No reportado |

La Lectura B solo aplica si se confirma que la UTXJ no paga el desarrollo. El documento estima el SROI del caso base en 0.54 a tres años y 0.79 a cinco años; los escenarios conservador y optimista se estiman en 0.28 y 0.81 a tres años, respectivamente. Los cálculos utilizan proxies y supuestos que deben validarse; no representan ahorros medidos.

### Métricas de impacto social propuestas

- Reducir 60% el tiempo de consolidación de resultados frente a una línea base que debe medirse.
- Mantener menos de un error de captura o recálculo por cada 100 evaluaciones.
- Lograr que el 100% de las rúbricas tenga ponderaciones válidas.
- Alcanzar al menos 80% de consulta de resultados por participantes.
- Lograr que 90% de evaluadores complete la evaluación desde celular o tableta sin apoyo.
- Obtener satisfacción de 4.0/5 o superior.
- Gestionar en PEI el 100% de los eventos del periodo.
- Obtener aceptación documentada de los ocho hitos.

### Matriz cualitativa de probabilidad e impacto

La formulación utiliza tres niveles (bajo, medio y alto). La matriz orienta la priorización y no constituye una medición estadística.

| Probabilidad ↓ / Impacto → | Bajo | Medio | Alto |
|---|---|---|---|
| Alta | Medio | Alto | Alto |
| Media | Bajo | Medio | Alto |
| Baja | Bajo | Bajo | Medio |

### Riesgos principales identificados

| ID | Riesgo | Probabilidad | Impacto | Respuesta de mitigación |
|---|---|---|---|---|
| R-01 | Retraso o cambio en la API externa. | Alta | Alto | Acordar contratos y continuar pruebas con Mock API. |
| R-02 | Crecimiento del alcance. | Alta | Alto | Priorizar el backlog y evaluar solicitudes antes de incorporarlas. |
| R-03 | Error en cálculo o ponderación. | Media | Alto | Probar límites y validar suma de ponderaciones al 100%. |
| R-04 | Acceso no autorizado. | Media | Alto | Validar permisos en servidor y probar los roles. |
| R-05 | Pérdida o inconsistencia de datos. | Media | Alto | Definir persistencia, respaldos y recuperación. |
| R-06 | Conectividad intermitente durante un evento. | Alta | Medio | Probar caché PWA y definir procedimiento alternativo. |
| R-07 | Baja adopción de la plataforma. | Media | Medio | Capacitar usuarios y validar el sistema con ellos. |
| R-08 | Beneficios sobreestimados. | Media | Alto | Medir línea base y validar supuestos económicos. |
| R-09 | Exposición de datos personales. | Media | Alto | Revisar privacidad, permisos y retención con la institución. |
| R-10 | Conocimiento técnico concentrado en una persona. | Media | Medio | Documentar arquitectura, instalación y decisiones técnicas. |
| R-11 | Pruebas insuficientes por presión de tiempo. | Media | Alto | Reservar tiempo de QA y no cerrar con defectos críticos. |
| R-12 | Confusión entre prototipo y despliegue productivo. | Media | Alto | Declarar límites y documentar pendientes de producción. |

La respuesta seleccionada en el análisis es la **mitigación**. Cada riesgo debe revisarse en los Sprint Reviews y actualizarse con evidencia de los controles realizados. El riesgo residual no debe reducirse solo porque una acción esté planeada.

---

<div align="center">

**PEI · Plataforma de Evaluación de Integradoras**

*Proyecto integrador · TALTECH · UTXJ*

</div>