# PEI · Plataforma de Evaluación de Proyectos Integradores

Plataforma web del equipo TALTECH para apoyar la gestión, seguimiento y evaluación de los Proyectos Integradores de la Universidad Tecnológica de Xicotepec de Juárez (UTXJ).

## Problemática y propósito

El registro, revisión, preselección y evaluación de proyectos se realizaba con información dispersa, hojas de cálculo y formatos separados. PEI busca centralizar esos procesos, dar trazabilidad a los proyectos y ofrecer acceso a la información según las responsabilidades de cada usuario.

### Objetivo general

Desarrollar una plataforma web que gestione de forma organizada los Proyectos Integradores, desde su registro y seguimiento hasta su evaluación y consulta de resultados.

### Objetivos específicos

- Centralizar la información de proyectos, eventos y participantes.
- Facilitar el registro, consulta y seguimiento de proyectos.
- Apoyar la preselección y evaluación con criterios definidos.
- Proporcionar herramientas de administración y publicación de resultados.
- Controlar el acceso conforme a roles y permisos.

## Alcance y funcionalidades

El repositorio contiene una API REST en Go y una aplicación web Vue 3. El sistema contempla gestión de usuarios y catálogos, eventos y convocatorias, proyectos y evidencias, preselección, rúbricas, asignación y evaluación, ranking, estadísticas, resultados y auditoría. La UI incluye sitio público, operaciones de administración y vistas diferenciadas para estudiantes y evaluadores. La cobertura concreta se documenta en [`frontend/COBERTURA.md`](frontend/COBERTURA.md) y el estado técnico en los README de cada componente.

## Tipos de usuario

- **Administrador:** administra cuentas, permisos, catálogos y configuración.
- **Coordinador:** gestiona eventos, proyectos, evaluadores y resultados.
- **Docente/evaluador:** atiende proyectos asignados y captura evaluaciones.
- **Estudiante:** consulta y da seguimiento a sus proyectos.
- **Visitante:** consulta información y resultados publicados.

Los permisos efectivos se verifican en el backend. Las capacidades de cada rol pueden depender de la configuración almacenada.

## Tecnologías y arquitectura

Aplicación cliente-servidor: el navegador consume la API por HTTP/JSON; solo el backend accede a las bases de datos.

| Componente | Tecnología |
|---|---|
| Frontend | Vue 3, Vite 6, JavaScript |
| API y backend | Go 1.25, `net/http`, API REST y OpenAPI 3.0.3 |
| Datos transaccionales | MySQL |
| Auditoría | MongoDB, alimentado mediante Outbox desde MySQL |
| Versionamiento | Git y GitHub |
| Gestión del proyecto | Scrum (según documentación del equipo) |

MySQL es la fuente de verdad de los datos de negocio. La auditoría se registra primero en MySQL y se replica de forma asíncrona a MongoDB. La UI y API están en directorios separados.

## Organización del repositorio

- [`frontend/`](frontend/): SPA, vistas, componentes, estado y cliente HTTP.
- [`backend/`](backend/): API Go, módulos, OpenAPI, migraciones SQL, inicialización Mongo y pruebas.
- [`Documentacion/`](Documentacion/): requisitos y documentos académicos del proyecto.
- [`Recursos/`](Recursos/): recursos gráficos y materiales del equipo.
- [`docs/context/`](docs/context/): diagnóstico técnico y handoff para herramientas de desarrollo asistido.

## Requisitos generales

- Go 1.25 o superior.
- Node.js según `frontend/package.json` y npm.
- MySQL con el esquema requerido por backend (por defecto `0004_v4`).
- MongoDB para la proyección de auditoría; su obligatoriedad se configura.
- Variables locales de entorno creadas a partir de los `.env.example`; no versionar secretos.

Para instalar y arrancar servicios consulta [`INSTALACION.md`](INSTALACION.md), [`backend/README.md`](backend/README.md) y [`frontend/README.md`](frontend/README.md). La API publica Swagger/OpenAPI durante la ejecución.

## Estado del proyecto

**En desarrollo.** La rama principal contiene backend/API y una interfaz web con flujos públicos, administrativos, de estudiante y evaluación. El proyecto aún requiere validación integral en el entorno objetivo, revisión de cobertura frente a los requisitos institucionales y evolución de sus módulos. No se afirma aquí que las pruebas se hayan ejecutado en este punto de guardado.

## Equipo TALTECH · Equipo #1

Integrantes y responsabilidades reproducidos de la documentación inicial del proyecto:

| Integrante | Responsabilidad documentada |
|---|---|
| Angel Saúl Barrios Martínez | Líder del equipo / SysAdmin |
| Luis Felipe Cázares Márquez | DNSAdmin |
| Carlos Rene Morales Santos | Desarrollo |
| Juan Pablo Reyes Cruz | Desarrollo |
| Aylin Esteban Luna | Desarrollo |
| Jonhy Neri Hernandez | Desarrollo |
| Erick Uriel Perez Valenzuela | Desarrollo |

## Documentación

- [Instalación general](INSTALACION.md)
- [API y contrato OpenAPI](backend/api/README.md)
- [Backend](backend/README.md)
- [Frontend](frontend/README.md) · [cobertura de pantallas](frontend/COBERTURA.md)
- [Documentación institucional y requisitos](Documentacion/)
- [Contexto técnico y handoff](docs/context/00_CONTEXTO_ACTUAL.md)

Proyecto académico desarrollado para la Universidad Tecnológica de Xicotepec de Juárez.
