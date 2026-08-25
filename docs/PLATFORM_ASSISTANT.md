# GratiaMesh Assistant y tools de plataforma

Copiloto admin de la instancia (`agent:gratia-assistant`) y catálogo `tool_type=platform`: acciones in-process sobre la misma API/DB, no un exec del CLI.

## Principios

- El assistant es un **agente leaf normal**. Recibe tools vía `agent_tools`; no hay runtime especial.
- Las tools `platform` viven en `gratia-backend/internal/tools/platform/` y se montan en `internal/agentrun/tools.go` junto a MCP.
- El CLI (`gratiamesh`) es el cliente humano. Las tools **espejan esa superficie**; el agente no invoca el binario CLI (evitaría agent → CLI → HTTP → mismo monolito).
- Escrituras: sesión **admin** + `confirm=true`. Borrar tools `gm_*` exige además `force=true`.
- No hay feature-gates: cualquier agente puede recibir un subconjunto granular de estas tools.

Chat / OpenAI-compatible: modelo `agent:gratia-assistant`. Seed: `fixtures/seed/dev-baseline.json` (`make seed`).

## Cómo añadir una action

1. `register("dominio.accion", handler)` en el paquete `platform` (init).
2. Fila en seed (`name` `gm_*`, `tool_type: platform`, `config.action`).
3. Binding en `agent_tools` del assistant (u otro agente).
4. Escrituras: `requireAdmin` + `requireConfirm`; `audit.Record` tras éxito.
5. `gm_list_platform_actions` lista el registro en runtime.

Migración `00050_tool_type_platform.sql` admite `tool_type='platform'`.

## Catálogo seed (`gm_*`)

### Lectura

| Tool | Action | Qué hace |
|------|--------|----------|
| `gm_health` | `system.health` | Versión, DB, storage |
| `gm_list_agents` | `agents.list` | Agentes |
| `gm_list_llms` | `llms.list` | LLMs |
| `gm_list_knowledge` | `knowledge.list` | Colecciones |
| `gm_list_tools` | `tools.list` | Catálogo tools |
| `gm_list_mcp` | `mcp.list` | Servidores MCP |
| `gm_list_sandboxes` | `sandboxes.list` | Sandboxes |
| `gm_list_jobs` | `jobs.list` | Background jobs |
| `gm_list_users` | `users.list` | Usuarios |
| `gm_list_datasources` | `datasources.list` | Datasources |
| `gm_get_agent` | `agents.get` | Agente por id/indicator |
| `gm_get_llm` | `llms.get` | LLM por id/name |
| `gm_get_knowledge` | `knowledge.get` | Knowledge por id/name |
| `gm_get_sandbox` | `sandboxes.get` | Sandbox |
| `gm_get_tool` | `tools.get` | Tool de catálogo |
| `gm_sandbox_logs` | `sandboxes.logs` | Logs del sandbox |
| `gm_list_platform_actions` | `platform.actions` | Actions registradas |

### Métricas

Misma fuente que dashboard/metrics HTTP (`usage_log`, counts sqlc, `metrics.BuildOverview`).

| Tool | Action | Qué hace |
|------|--------|----------|
| `gm_dashboard_stats` | `dashboard.stats` | KPIs (users, agents, jobs failed, tokens ventana) |
| `gm_metrics_overview` | `metrics.overview` | Overview + health DB/storage |
| `gm_usage_by_llm` | `usage.by_llm` | Totales + ventana por LLM (`id` o `name`) |
| `gm_usage_by_user` | `usage.by_user` | Totales + ventana por usuario (`id` o `email`) |
| `gm_usage_by_agent` | `usage.by_agent` | Tokens ventana por agente (`id` o `indicator`) |
| `gm_usage_timeseries` | `usage.timeseries` | Chat tokens/requests por día UTC (`days`, max 90) |
| `gm_tool_error_rate` | `tool_invocations.error_rate` | Error rate por tool (muestra reciente) |
| `gm_list_usage` | `usage.list` | Filas recientes de `usage_log` |
| `gm_usage_top_llms` | `usage.top_llms` | Ranking LLMs por tokens |
| `gm_list_tool_invocations` | `tool_invocations.list` | Invocaciones MCP/platform |

### Escritura (admin + `confirm=true`)

| Tool | Action | Efecto |
|------|--------|--------|
| `gm_create_tool` | `tools.create` | Alta catálogo (`mcp` necesita server+tool; `platform` necesita action conocida) |
| `gm_update_tool` | `tools.update` | Editar tool |
| `gm_delete_tool` | `tools.delete` | Borrar (`gm_*` → `force=true`) |
| `gm_list_agent_tools` | `agents.list_tools` | Bindings de un agente |
| `gm_bind_agent_tool` | `agents.bind_tool` | Añadir binding |
| `gm_unbind_agent_tool` | `agents.unbind_tool` | Quitar binding |
| `gm_set_agent_tools` | `agents.set_tools` | Replace total de bindings |
| `gm_reindex_knowledge` | `knowledge.reindex` | Encola `ReindexKnowledgeJob` |
| `gm_retry_job` | `jobs.retry` | Requeue job |
| `gm_cancel_job` | `jobs.cancel` | Cancela job |

### Auditoría

Tabla `gratia.audit_events` (migración `00051`). Insertos best-effort (`internal/audit.Record`): no fallan la mutación si el insert falla.

| Tool | Action | Qué hace |
|------|--------|----------|
| `gm_audit_search` | `audit.search` | Eventos (filtros `resource_type`, `resource_id`, `action`, `actor_email`) |

Quedan auditados: CRUD HTTP de agents/LLMs/tools; mutaciones platform de tools/bindings; reindex y retry/cancel (HTTP y tools).

## Seguridad

- Lectura: el agente que tenga la tool (el seed asume admin).
- Escritura: `auth.CurrentUserID` + `users.role=admin` + `confirm=true`.
- El modelo **debe** pedir confirmación humana antes de `confirm=true` (system prompt del assistant).
- No hay ontología/OWL para KPIs de plataforma: métricas SQL + catálogo de tools. OWL/data products quedan para dominio de cliente.

## Fuera de alcance (hoy)

CRUD MCP servers, sandbox deploy/stop/restart, quotas FinOps como tools, OWL de plataforma.

Escape hatch humano: `gratiamesh api METHOD PATH`.

## Tool groups (toolbox-style)

Tools live in exactly one **group** (`tool_groups`). Agents bind:

- **Groups** (live): `agent_tool_groups` — membership changes apply at runtime
- **Tools sueltas**: `agent_tools` — extras outside (or instead of) a full group

Effective tools = group members ∪ direct tools.

### System groups (seed / migration `00052`)

| Slug | Uso |
|------|-----|
| `ungrouped` | Default for new non-GM tools |
| `gratia-platform-read` | `gm_*` list/get/metrics/audit |
| `gratia-platform-write` | `gm_*` CRUD tools, reindex, jobs |

System platform groups: **use-only** (bind to agents). Membership of `gm_*` is seed/API-auto; no rename/delete.

### API

- `GET/POST /api/v1/tool-groups`, `GET/PUT/DELETE /api/v1/tool-groups/{id}`
- Tools: `group_id`, `tags[]` (optional filter metadata)
- Agent: `tool_ids` + `tool_group_ids`; response also `effectiveToolIds`

### Seed

`gratia-assistant` binds `tool_groups: ["gratia-platform-read","gratia-platform-write"]`.

Tags: optional on tools for future UI filters; **not** used for binding.

## Verificar

```bash
cd deploy/k3s-dev && make seed
# Chat: modelo agent:gratia-assistant
# GET /api/v1/tool-groups → ungrouped + platform-read/write
# Agent picker v2: groups + individual tools
```
