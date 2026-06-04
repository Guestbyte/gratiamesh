# Informe Arquitectónico: Integración de Runtime de Agentes (Hermes) en GratiaMesh v3

## 1. Visión General
Esta arquitectura define la integración de **Hermes** como el motor ejecutor (Worker) dentro del ecosistema de GratiaMesh v3. El objetivo es desacoplar la orquestación lógica (Eino/LangGraph) de la ejecución operativa de bajo nivel (I/O, sistemas de archivos, integraciones, scripts).

## 2. Componentes y Responsabilidades
- **Backend Go (Eino/LangGraph):** El "Cerebro". Responsable de la lógica de negocio, orquestación de grafos, gestión de estado y persistencia (DB).
- **Hermes (Worker):** El "Brazo". Runtime ejecutor de tareas de "última milla". Consume Skills para interactuar con sistemas externos (SMB, Sharepoint, S3, etc.).
- **Bifrost (Gateway):** Router universal de LLMs. Centraliza autenticación, balanceo y logs de tokens.
- **Kubernetes (Infraestructura):** Orquestador de tareas. El Backend Go dispara Jobs de K8s donde corre Hermes para tareas de larga duración o intensivas en recursos.

## 3. Flujo de Trabajo
1. El Backend Go recibe un trigger (API, Cron, Evento).
2. Eino planifica la tarea.
3. El Backend Go crea un Job en K8s o invoca al binario de Hermes (si es tarea corta) inyectando la configuración dinámica y secretos corporativos.
4. Hermes procesa la tarea utilizando Skills instaladas.
5. Hermes reporta el resultado al Backend Go (u observabilidad centralizada).

## 4. Diagrama de Componentes (ASCII)
  +----------------+           +--------------------------+
  |  Frontend      |           |  Kubernetes (K8s)        |
  |  (Astro)       |           | +----------------------+ |
  +-------+--------+           | | Job: Hermes Worker   | |
          |                    | | +------------------+ | |
  +-------v--------+           | | | Binario Hermes   | | |
  | Backend Go     |<----------+ | +------------------+ | |
  | (Orquestador)  |           | +----------------------+ |
  +-------+--------+           +--------------------------+
          |
  +-------v--------+
  | Bifrost LLM    |
  | Gateway        |
  +----------------+

## 5. Decisiones Técnicas
- Hermes como binario efímero/transitorio: Nunca correrá como un servicio persistente de larga vida, para evitar acoplamiento.
- Configuración Inyectada: El estado y configuración de los proveedores se inyecta por tarea, asegurando la mutabilidad dinámica sin recompilar.
- Separación de preocupaciones: La lógica de ingesta y conexión vive en Skills de Hermes; la lógica de negocio reside exclusivamente en Go.

## 6. Dudas Pendientes y Riesgos
- **Latencia de arranque:** Evaluar el impacto de la inicialización del contenedor/binario en tareas de muy alta concurrencia.
- **Sincronización de Logs:** Cómo unificar los logs dispersos de múltiples Pods de Hermes en una vista coherente para monitorización.
- **Seguridad en la ejecución:** Asegurar que los Jobs de K8s tengan solo los permisos necesarios (RBAC mínimo) para acceder a los repositorios o fuentes de datos.
- **Coordinación de estado:** Cómo manejar la consistencia de datos si un Job de K8s muere a mitad de la ingesta (estrategias de checkpointing).