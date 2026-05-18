# GratiaMesh - Visión v3: Orquestación Autónoma y Agentes como Servicio

Esta carpeta define la hoja de ruta para la evolución de GratiaMesh hacia una plataforma de automatización autónoma, integrando a Hermes como el motor orquestador central (Controller) detrás de una API REST/gRPC.

## Arquitectura de Flujo (Componentes)

El sistema se estructura bajo un modelo de Agente-Orquestador que gestiona sub-agentes especializados:

[Usuario/UI] -> [API Gateway (Orquestador)] -> [Hermes (Procesamiento/Decisión)]
                                     |
                                     v
                        [MCP Servers (Fuentes de Datos)]
                         - Git (Repositorios/PRs)
                         - K8s (Sandboxes/Deployments)
                         - PgVector (Memoria RAG)
                         - S3 (Almacenamiento)
                                     |
                                     v
                        [Ejecución en Sandboxes]
                        (vcluster/DevPod aislado)

## Objetivos Clave
1. **Desacoplamiento:** Hermes no interactúa directo con los recursos, utiliza protocolos MCP.
2. **Observabilidad:** La UI actúa como un panel de control humano-en-el-loop para validar acciones críticas del agente.
3. **Persistencia Dinámica:** Indexación automática de eventos y desarrollos en Pgvector.

## Riesgos Identificados
- **Deriva del Modelo (Token Drift):** El uso de agentes orquestadores puede disparar el consumo de tokens si no se limitan los contextos.
- **Seguridad en Sandboxes:** La escalada de privilegios dentro de sandboxes temporales si el agente es comprometido.
- **Latencia de Integración:** La gestión de múltiples servidores MCP puede ralentizar la respuesta del orquestador.

## Preguntas por Resolver
- ¿Qué nivel de granularidad tendrá la intervención humana necesaria para cada acción fuera del orquestador?
- ¿Cómo se gestionará la revocación de credenciales en los servidores MCP al finalizar una tarea programada?
- ¿Se mantendrá un único vector store global o segmentado por entorno?
