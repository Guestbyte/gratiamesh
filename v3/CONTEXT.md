# GratiaMesh Domain Context (v3)

Este archivo define el lenguaje unificado para el ecosistema GratiaMesh v3, garantizando consistencia entre componentes y evitando ambigüedades terminológicas.

## Terminología Canónica

- **Agente Orquestador (Controller):** Entidad central inteligente (Hermes Engine) responsable de descomponer tareas de alto nivel y dirigir sub-agentes.
- **Sub-agente (Worker):** Entidad especializada con herramientas limitadas (skills) diseñada para ejecuciones específicas (ej: K8s Runner, Git Manager).
- **Entorno Efímero (Sandbox):** Entorno de ejecución temporal, aislado (vcluster/DevPod), aprovisionado bajo demanda por un trabajador para tareas de CI/CD o testing.
- **Protocolo de Contexto (MCP):** Capa de abstracción estándar utilizada por los agentes para interactuar con data sources externos (Git, S3, PostgreSQL).
- **Panel de Observabilidad (Observability UI):** Interfaz para supervisión humana, validación de acciones críticas y trazabilidad de eventos del motor de agentes.

## Decisiones Arquitectónicas Clave (ADRs)

- [ADR-0001: Adopción de MCP como capa de abstracción para servicios externos.]
