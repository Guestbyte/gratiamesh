# Ownership y respuesta ante incidentes (agentes)

Plantilla prevista para cumplimiento del **ARS test 28** (preparación organizacional). Complétela con personas reales del entorno donde se opere GratiaMesh.

**Modelo de producto (identidad):** el Sponsor accountable vive en BD (`agents.sponsor_id`), no solo en esta tabla. Ver [`PLAN_AGENT_IDENTITY.md`](PLAN_AGENT_IDENTITY.md). Esta página sigue siendo el runbook de escalación / on-call; rellenarla desde los sponsors reales.

## Por agente o flujo automatizado

| Identificador / nombre UI | Área propietaria | Contacto escalation | Responsable técnico (on-call primera línea) | Runbook / enlace |
|----------------------------|-------------------|---------------------|--------------------------------------------|-------------------|
| *p. ej. `support-indicator`* | *Producto / Soporte* | *…* | *…* | *`/docs/` o wiki* |

## Plataforma (mesh)

|Ámbito|Owner|Escalación|Notas|
|------|-----|---------|-----|
|Peticiones Knowledge / feedback (`POST …/knowledge/feedback`)|*|*|Definir consumo desde producto/dashboard|
| Kill-switch de agentes (ARS test **21**) | *…* | *…* | `PATCH …/agents/{id}/enabled` con `enabled: false`; inferencia **`/raw`** y **`POST …/knowledge/chat/completions`** ⇒ **403**; `/metrics`: `gratiamesh_agent_kill_switch_blocks_total`. |
|Inferencia `/raw`/LLM timeouts y guardrails|*|*|Vars `SOFIA_APP_CHAT_*`|
|Índices vectoriales / ingest|*|*|Reindex ante cambio de modelo de embeddings|

## Revisiones recomendadas

- **Trimestral:** revisar esta tabla antes de grandes releases agentic.
- Tras cualquier grave incidencia: actualizar escalation y huecos detectados.

*Completado el documento,* enlazarlo desde el proceso interno del equipo si aplica; el archivo en repo sirve como evidencia mínima de que el proceso existe.
