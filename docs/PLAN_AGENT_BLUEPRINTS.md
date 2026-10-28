# Plan: blueprints de agente

> **Estado:** propuesto (2026-10-28). No implementar todavía.
> **Prioridad:** media.
> **Refs:** [`PLAN_AGENT_VERSIONING.md`](PLAN_AGENT_VERSIONING.md) · [`PLAN_AGENT_IDENTITY.md`](PLAN_AGENT_IDENTITY.md) · [`PLATFORM_ASSISTANT.md`](PLATFORM_ASSISTANT.md) · presets en `presets/`

Un blueprint es una plantilla de **comportamiento** guardada en la instancia. El admin parte de un agente y la guarda, o el widget del asistente la crea. Al usarla se copian el system prompt y las opciones de run. No se copian tools, knowledge, ni la identidad del agente.

El texto de Foundry llama blueprint a la plantilla de **permisos** (qué bases, APIs y storage puede tocar una identidad). Ese objeto, en Gratia, es el grant del plan de identidad (sponsor, `ga_*`, OBO). No se mezcla aquí: un blueprint no abre acceso a nada.

| | |
|---|---|
| Complejidad | `M` / ~450–650 LOC / riesgo bajo / migración + handlers + 3 tools `gm_*` + botón en el editor + lista corta |
| Depende de | Nada de identidad ni de tracing. El asistente ya tiene `gm_create_agent` y `confirm` |
| Verificación | guardar desde un agente no deja `knowledge_ids` ni filas de `agent_tools` / `agent_tool_groups`; aplicar a un agente vivo no las borra; la tool del asistente exige `confirm` |

## 1. Qué entra y qué no

Copia al guardar. Editar el agente después no mueve el blueprint. Editar el blueprint después no mueve a los agentes que ya salieron de él.

| Entra | No entra |
|-------|----------|
| `system_prompt`, `description` | `id`, `indicator`, sponsor |
| `agent_type` | `llm_id` (se elige al crear el agente) |
| `temperature`, `reasoning_effort` | `knowledge_ids`, `data_product_ids`, `glossary_ids` |
| `chat_memory_limit`, `rag_mode`, `require_rag_citation` | `agent_tools`, `agent_tool_groups` |
| `context_policy`, `run_budget`, `token_quota` | hijos de `orchestration_config` (otros agentes) |
| `pii_policy`, `tool_hitl` (regla, no la tool) | avatar, `eval_suite_id`, draft, secretos |

`tool_hitl` y `pii_policy` se quedan porque dicen cómo debe portarse el agente cuando más tarde le enganchen tools o un corpus. No conceden ni una ni otro.

El nombre del blueprint es el suyo. El nombre del agente de origen se guarda como sugerencia (`suggested_name`), el admin lo cambia al aplicar.

## 2. Cómo se usa

Cuatro usos. Los dos primeros son el producto. Los otros dos salen solos de las mismas filas.

1. **Agente nuevo desde un blueprint.** En `/admin/build/agents/edit?id=new` un selector rellena el formulario. Tools y knowledge quedan vacíos. El admin engancha los de esa instancia y elige el LLM. El duplicar de hoy (`?from=`) sigue siendo un clon de un agente concreto; el blueprint es la plantilla con nombre, reutilizable, ya recortada.

2. **Aplicar sobre un agente que ya existe.** Pisa solo los campos de la tabla de arriba. Indicator, sponsor, LLM, tools y knowledge se quedan. Pide `gmConfirm`. El snapshot de `agent_versions` cubre el paso atrás (el publish/restore ya archiva el live).

3. **El widget crea el blueprint, no el agente.** El admin escribe en el asistente «guarda un blueprint de tutor que cite y no dé la solución». Tool nueva `gm_create_blueprint` (prompt + opciones, `confirm: true`, el mismo gate que `gm_create_agent`). No llama a `gm_create_agent`. Así no aparece un agente encendido sin corpus ni un binding accidental.

4. **Familia.** Varios agentes con el mismo prompt, el mismo presupuesto y las mismas reglas, y distinto knowledge o distintas tools. Es el «un template, muchos agentes del mismo tipo» del texto de Foundry, aplicado a comportamiento. El acceso de cada uno se configura después, agente por agente.

Aplicar es una copia. No hay enlace vivo: un cambio de prompt en el blueprint no reescribe producción. Si hace falta empujar el mismo cambio a varios, es un apply repetido, con confirmación en cada uno. Una herencia automática es el bug de las 3 de la mañana.

El asistente también puede, en un segundo paso y con otro `confirm`, crear el agente vacío de tools a partir del blueprint (`gm_apply_blueprint` con `mode=create`). Parar ahí. Preguntar qué knowledge y qué tools enganchar es otra tool que ya existe; no se encadenan solas.

## 3. Piezas

Tabla `gratia.agent_blueprints`:

- `id`, `slug` único, `name`, `suggested_name`, `config jsonb`, `source_agent_id` nullable `ON DELETE SET NULL`, `created_by`, `created_at`, `updated_at`
- `config` solo con las claves de la tabla de arriba. Un test rechaza `knowledge_ids`, `llm_id` y cualquier clave de tools.

API, permiso `agents.create` para guardar y `agents.update` para aplicar sobre uno vivo:

- `POST /api/v1/agents/{id}/blueprint` — recorta el agente y crea la fila
- `GET /api/v1/blueprints` y `GET /api/v1/blueprints/{id}`
- `POST /api/v1/blueprints/{id}/apply` — body `{ "agent_id" }` o `{ "name", "indicator" }` para uno nuevo
- `DELETE /api/v1/blueprints/{id}`

Tools del asistente, grupo `gratia-platform-write`, más `gm_list_blueprints` / `gm_get_blueprint` en read: `gm_create_blueprint`, `gm_save_blueprint_from_agent`, `gm_apply_blueprint`. Las tres de escritura exigen `confirm`.

UI mínima: botón **Guardar como blueprint** en el editor; selector en el alta; lista en `/admin/build/blueprints` (nombre, origen, borrar). Sin editor de prompt propio: se edita un agente y se vuelve a guardar, o lo reescribe el asistente.

No se siembran blueprints de fábrica. `presets/` ya es el catálogo YAML para importar un agente entero, knowledge incluido. Un blueprint de instancia es otra cosa.

## 4. Fuera

- Plantilla de permisos (grants, `ga_*`, qué API o qué base). Sigue en [`PLAN_AGENT_IDENTITY.md`](PLAN_AGENT_IDENTITY.md).
- Versionado del blueprint. La fila se sustituye; los agentes ya creados no se enteran.
- Importar un YAML de `presets/` a blueprint.
- Que el widget ate tools o knowledge al aplicar.

## 5. Cuando se implemente

- Guardar un agente con knowledge y una tool: el JSON del blueprint no tiene esas claves y no hay filas nuevas en `agent_tools`.
- Aplicar sobre un agente que ya tiene una tool: la tool sigue y el `system_prompt` cambia.
- `gm_create_blueprint` sin `confirm` no inserta.
