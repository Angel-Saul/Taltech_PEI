# 🎓 PEI – Plataforma de Evaluación de Integradoras

<p align="center">
  <strong>Universidad Tecnológica de Xicotepec de Juárez</strong>
</p>

<p align="center">
  Plataforma web para la gestión, seguimiento y evaluación de Proyectos Integradores.
</p>

---

## 📌 Descripción del proyecto

**PEI (Plataforma de Evaluación de Proyectos Integradores)** es un sistema web desarrollado por el equipo TALTECH para la Universidad Tecnológica de Xicotepec de Juárez.

El proyecto surge de la necesidad de centralizar y mejorar los procesos relacionados con los Proyectos Integradores, debido a que actividades como el registro, consulta, preselección, evaluación y administración se realizan mediante herramientas dispersas, hojas de cálculo y formatos independientes.

La plataforma busca ofrecer un espacio centralizado que facilite la gestión de la información, optimice los procesos administrativos y permita dar seguimiento a los proyectos durante sus diferentes etapas.

## 🎯 Objetivo general

Desarrollar una plataforma web que permita gestionar de manera organizada los Proyectos Integradores de la Universidad Tecnológica de Xicotepec de Juárez, facilitando su registro, consulta, preselección, evaluación y administración mediante herramientas digitales.

## 🎯 Objetivos específicos

- Centralizar la información de los Proyectos Integradores.
- Facilitar el registro y consulta de proyectos.
- Optimizar los procesos de preselección y evaluación.
- Proporcionar herramientas para la administración de proyectos.
- Mejorar el seguimiento de las actividades y resultados.
- Facilitar el acceso a la información de acuerdo con los permisos de cada usuario.

## 🚀 Funcionalidades principales

La plataforma contempla los siguientes módulos:

| Módulo | Descripción |
|---|---|
| Gestión de usuarios | Administración de cuentas y accesos. |
| Registro de proyectos | Captura y almacenamiento de información de proyectos integradores. |
| Consulta de proyectos | Visualización de proyectos registrados. |
| Preselección | Organización y revisión de propuestas. |
| Evaluación | Gestión del proceso de evaluación de proyectos. |
| Administración | Control y gestión general de la plataforma. |
| Seguimiento | Consulta del avance y estado de los proyectos. |

*Nota: Los módulos descritos representan el alcance funcional del proyecto y su implementación dependerá de la etapa de desarrollo.*

## 🏗️ Arquitectura del proyecto

PEI se desarrolla como una plataforma web con una estructura orientada a facilitar la administración de información y la interacción entre los diferentes tipos de usuarios.

Sus principales áreas de trabajo son:

- **Interfaz de usuario:** presentación de información y herramientas de interacción.
- **Lógica del sistema:** procesamiento de operaciones y reglas de negocio.
- **Gestión de datos:** almacenamiento, consulta y administración de información.
- **Control de acceso:** administración de usuarios y permisos.

## 🛠️ Tecnologías utilizadas

Las tecnologías definitivas se documentarán conforme a la implementación del proyecto.

| Área | Tecnología |
|---|---|
| Frontend | Vue 3 y Vite 6 (aplicación en `frontend/`) |
| Backend | Go 1.25 (API REST `sei-api`, carpeta `backend/`) |
| Base de datos | MySQL 8/9 (datos) y MongoDB 7 (auditoría) |
| Diseño de interfaces | Figma |
| Control de versiones | Git y GitHub |
| Gestión del proyecto | Metodología Scrum |

## ⚙️ Instalación y ejecución

La guía completa para instalar y ejecutar el backend después de clonar está en **[INSTALACION.md](INSTALACION.md)**:
programas necesarios, creación de las bases de datos, archivo `.env`, arranque, comprobación y problemas comunes.

Resumen (Windows, PowerShell):

```powershell
git clone https://github.com/Angel-Saul/Taltech_PEI.git
cd Taltech_PEI\backend
# Crear las bases con db/mysql/0003_v3_base.sql, db/mysql/0004_v4.sql y db/mongo/init.js (ver INSTALACION.md)
Copy-Item .env.example .env   # completar MySQL, MongoDB y SEI_JWT_SECRET
go run ./cmd/sei-api          # API en http://localhost:8080 · Swagger en http://localhost:8080/docs
```

En otra terminal, inicia el frontend desde `frontend/` con `npm install`, copia `.env.example` a `.env` y ejecuta `npm run dev`. La interfaz abre en http://localhost:5173. Consulta [frontend/README.md](frontend/README.md) y [frontend/COBERTURA.md](frontend/COBERTURA.md) para los pasos y las pantallas disponibles.

## 👥 Equipo de desarrollo

**Equipo #1 – TALTECH**

| Integrante | Responsabilidad |
|---|---|
| Angel Saúl Barrios Martínez | Líder del equipo / SysAdmin |
| Luis Felipe Cázarez Márquez | DNSAdmin |
| Carlos Rene Morales Santos | Desarrollo |
| Juan Pablo Reyes Cruz | Desarrollo |
| Aylin Esteban Luna | Desarrollo |
| Jonhy Neri Hernandez | Desarrollo |
| Erick Uriel Perez Valenzuela | Desarrollo |

## 📋 Metodología de trabajo

El desarrollo del proyecto se organiza mediante la metodología ágil **Scrum**, que permite distribuir las actividades en iteraciones o sprints, establecer objetivos de trabajo y dar seguimiento al avance del equipo.

## 🌐 Información del proyecto

- **Nombre del proyecto:** Plataforma de Evaluación de Proyectos Integradores.
- **Nombre corto:** PEI.
- **Equipo de desarrollo:** TALTECH.
- **Equipo:** #1.
- **Institución:** Universidad Tecnológica de Xicotepec de Juárez.
- **Tipo de alojamiento:** Propio.
- **Repositorio:** [Taltech_PEI](https://github.com/Angel-Saul/Taltech_PEI).

## 📈 Estado del proyecto

**En desarrollo.**

El proyecto se encuentra en proceso de construcción, integración y documentación de sus diferentes componentes.

## 📄 Licencia

Proyecto académico desarrollado para la Universidad Tecnológica de Xicotepec de Juárez.

---

<p align="center">
  <strong>PEI – TALTECH</strong><br>
  Transformando la gestión de los Proyectos Integradores mediante soluciones digitales.
</p>
