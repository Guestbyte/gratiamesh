# GratiaMesh Assistant y tools de plataforma

Copiloto admin de la instancia (`agent:gratia-assistant`) y catálogo `tool_type=platform`: acciones in-process sobre la misma API/DB, no un exec del CLI.

## Principios

- El assistant es un **agente leaf normal**. Recibe tools vía `agent_tools` / `agent_tool_groups`; no hay runtime especial.
- Las tools `platform` viven en `gratia-backend/internal/tools/platform/` y se montan en `internal/agentrun/tools.go` junto a MCP.
- El CLI (`gratiamesh`) es el cliente humano. Las tools **espejan esa superficie**; el agente no invoca el binario CLI.
- Escrituras: sesión **admin** + `confirm=true`. Borrar tools `gm_*` exige además `force=true`.
- No hay feature-gates: cualquier agente puede recibir un subconjunto granular de estas tools.

Chat / OpenAI-compatible: modelo `agent:gratia-assistant`.

**Bootstrap en cada despliegue:** al arrancar la API/worker (tras migraciones), `platformassist.Ensure` upserta las tools `gm_*`, el agente y los bindings a `gratia-platform-read` / `gratia-platform-write`. No depende de `make seed` ni de `OPENROUTER_API_KEY`. El LLM se asigna si existe (`preferred_llm` del catálogo, p. ej. `kimi-k2.6`, o el primer LLM habilitado); si aún no hay LLMs, el agente queda sin `llm_id` hasta que configures uno.

Catálogo embebido: `gratia-backend/internal/platformassist/catalog.json` (origen: seed). Tras cambiar tools/prompt del assistant en el seed:

```bash
bash scripts/sync-platform-assistant-catalog.sh
```

`make seed` sigue siendo opcional para demos (otros agentes, knowledge, LLMs OpenRouter).

## Cómo añadir una action

1. `register("dominio.accion", handler)` en el paquete `platform` (init).
2. Fila en seed (`name` `gm_*`, `tool_type: platform`, `config.action`) **y** `bash scripts/sync-platform-assistant-catalog.sh`.
3. Binding vía grupos `gratia-platform-read` / `gratia-platform-write` (o `agent_tools`).
4. Escrituras: `requireAdmin` + `requireConfirm`; `audit.Record` tras éxito.
5. `gm_list_platform_actions` lista el registro en runtime.

Clasificación automática: nombres `gm_create_*` / `gm_update_*` / `gm_delete_*` / `gm_bind_*` / `gm_publish_*` / … → `gratia-platform-write`; resto de `gm_*` → read.

Migración `00050_tool_type_platform.sql` admite `tool_type='platform'`.

## Catálogo seed (`gm_*`)

### Lectura

| Tool | Action | Qué hace |
|------|--------|----------|
| `gm_health` | `system.health` | Versión, DB, storage |
| `gm_list_agents` | `agents.list` | Agentes |
| `gm_list_llms` | `llms.list` | LLMs |
| `gm_list_knowledge` | `knowledge.list` | Colecciones (+ cron/bucket si aplica) |
| `gm_list_tools` | `tools.list` | Catálogo tools |
| `gm_list_mcp` | `mcp.list` | Servidores MCP |
| `gm_list_sandboxes` | `sandboxes.list` | Sandboxes |
| `gm_list_jobs` | `jobs.list` | Background jobs |
| `gm_list_eval_datasets` | `eval.datasets.list` | Datasets de evaluation |
| `gm_get_eval_dataset` | `eval.datasets.get` | Dataset + versiones publicadas |
| `gm_list_eval_dataset_rows` | `eval.datasets.rows.list` | Casos de una versión |
| `gm_analyze_eval_dataset` | `eval.datasets.analyze` | Gap analysis heurístico (categorías faltantes + casos sugeridos) |
| `gm_list_eval_suites` | `eval.suites.list` | Suites (target, schedule) |
| `gm_get_eval_suite` | `eval.suites.get` | Suite + última run completed |
| `gm_list_eval_runs` | `eval.runs.list` | Runs (filtro suite/status) |
| `gm_get_eval_run` | `eval.runs.get` | Run (summary/comparison) |
| `gm_list_eval_run_results` | `eval.runs.results.list` | Resultados por caso (+ `failed_only`) |
| `gm_start_eval_suite_run` | `eval.suites.run` | Arrancar run (`confirm=true`, `eval.manage`) |
| `gm_schedule_eval_suite` | `eval.suites.schedule` | Schedule suite (`confirm=true`, `eval.manage`) |
| `gm_compare_eval_run` | `eval.runs.compare` | Comparar vs baseline (`confirm=true`, `eval.manage`) |
| `gm_cancel_eval_run` | `eval.runs.cancel` | Cancelar run pending/running (`confirm=true`, `eval.manage`) |
| `gm_list_users` | `users.list` | Usuarios |
| `gm_get_user` | `users.get` | Usuario por id/email (admin) |
| `gm_list_datasources` | `datasources.list` | Datasources |
| `gm_get_datasource` | `datasources.get` | Datasource (config sin secretos) |
| `gm_get_agent` | `agents.get` | Agente por id/indicator/name: **system prompt**, knowledge_ids, llm, temperatura |
| `gm_get_llm` | `llms.get` | LLM por id/name |
| `gm_get_knowledge` | `knowledge.get` | Knowledge enriquecido (storage, vectores, grafo, cron, source) |
| `gm_list_knowledge_documents` | `knowledge.documents` | Documentos de una colección |
| `gm_get_sandbox` | `sandboxes.get` | Sandbox (+ config, deploy, published snapshot) |
| `gm_list_sandbox_commands` | `sandboxes.commands` | Commands del sandbox |
| `gm_get_sandbox_command` | `sandboxes.commands.get` | Command con source_code |
| `gm_sandbox_runtime_stats` | `sandboxes.runtime_stats` | CPU/RAM pods |
| `gm_get_tool` | `tools.get` | Tool de catálogo (+ tags/group) |
| `gm_get_mcp` | `mcp.get` | MCP server |
| `gm_sandbox_logs` | `sandboxes.logs` | Logs del sandbox |
| `gm_list_platform_actions` | `platform.actions` | Actions registradas |
| `gm_discover_tools` | `tools.discover` | Tool RAG: busca catálogo effective; **inyecta schemas mid-run** |
| `gm_list_tool_groups` | `tool_groups.list` | Grupos |
| `gm_get_tool_group` | `tool_groups.get` | Grupo + tools miembro |
| `gm_list_agent_tool_groups` | `agents.list_tool_groups` | Grupos bound a un agente |
| `gm_list_tags` | `tags.list` | Tags únicos (+ counts) |
| `gm_list_tools_by_tag` | `tags.tools` | Tools con un tag |
| `gm_list_buckets` | `storage.list_buckets` | Buckets visibles en SeaweedFS/S3 |
| `gm_list_bucket` | `storage.list_objects` | Objetos en un bucket (`prefix`, `limit`, paginación) |
| `gm_bucket_stats` | `storage.bucket_stats` | Conteo + tamaño total (+ top prefixes / largest) |
| `gm_get_app_settings` | `settings.get` | App settings (display name, default token quotas, rate limits, …); admin |
| `gm_alerts_status` | `alerts.status` | SMTP configured + firings 24h |
| `gm_list_alert_rules` | `alerts.rules.list` | Fixed packs + resolved config (default **opt-in / off**) |
| `gm_list_alert_firings` | `alerts.firings.list` | Firings filtrados |
| `gm_get_alert_firing` | `alerts.firings.get` | Detalle de un firing |

### Métricas

Misma fuente que dashboard/metrics HTTP (`usage_log`, counts sqlc, `metrics.BuildOverview`).

| Tool | Action | Qué hace |
|------|--------|----------|
| `gm_dashboard_stats` | `dashboard.stats` | KPIs |
| `gm_metrics_overview` | `metrics.overview` | Overview + health (+ `grafana_url`) |
| `gm_runtime_snapshot` | `metrics.runtime_snapshot` | Pool/process/jobs snapshot + hints (sin Prometheus) |
| `gm_prometheus_query` | `metrics.prometheus_query` | PromQL allowlisted / presets (requiere `GRATIA_PROMETHEUS_URL`). Presets **Data Engineer**: `ingest_fail`, `embed_coverage`, `db_size`, `s3_bytes`, … Dashboard Official: `data-engineer` |
| `gm_usage_by_llm` / `gm_usage_by_user` / `gm_usage_by_agent` | `usage.by_*` | Totales + ventana |
| `gm_usage_timeseries` | `usage.timeseries` | Tokens/requests por día |
| `gm_token_quota_status` | `quotas.status` | used/limit/%/resets_at (user\|agent\|llm) |
| `gm_check_token_quota` | `quotas.check` | Dry-run con `reserved` / `estimated_input_text` (sin IncBlock) |
| `gm_tool_error_rate` | `tool_invocations.error_rate` | Error rate por tool |
| `gm_list_usage` | `usage.list` | Filas `usage_log` |
| `gm_usage_top_llms` | `usage.top_llms` | Ranking LLMs |
| `gm_list_tool_invocations` | `tool_invocations.list` | Invocaciones |

### Escritura (admin + `confirm=true`)

| Tool | Action | Efecto |
|------|--------|--------|
| `gm_create_agent` / `gm_update_agent` / `gm_delete_agent` | `agents.create/update/delete` | CRUD agentes (`name`=display; indicator inmutable en update; `token_quota` + `run_budget` en update; borrar `gratia-assistant` → `force=true`) |
| `gm_create_llm` / `gm_update_llm` / `gm_delete_llm` | `llms.*` | CRUD LLMs + sync Bifrost (`token_quota` en update; delete in-use → `force=true`) |
| `gm_create_user` / `gm_update_user` / `gm_delete_user` | `users.*` | CRUD users (create devuelve `apiKey` una vez; `token_quota` en update; root/self → `force=true`) |
| `gm_create_datasource` / `gm_update_datasource` / `gm_delete_datasource` | `datasources.*` | CRUD datasources (secrets merge en update) |
| `gm_probe_datasource` | `datasources.probe` | Probe + actualiza status |
| `gm_create_tool` / `gm_update_tool` / `gm_delete_tool` | `tools.*` | CRUD catálogo (`gm_*` delete → `force=true`) |
| `gm_list_agent_tools` / `gm_bind_agent_tool` / `gm_unbind_agent_tool` / `gm_set_agent_tools` | `agents.*_tool*` | Bindings directos |
| `gm_create_tool_group` / `gm_update_tool_group` / `gm_delete_tool_group` | `tool_groups.*` | CRUD grupos custom (system locked) |
| `gm_move_tool_group` | `tools.set_group` | Mover tool no-`gm_*` a un grupo |
| `gm_bind_agent_tool_group` / `gm_unbind_agent_tool_group` / `gm_set_agent_tool_groups` | `agents.*_tool_group*` | Bindings de grupos |
| `gm_set_tool_tags` | `tools.set_tags` | Replace tags de una tool |
| `gm_create_knowledge` | `knowledge.create` | `files` \| `s3` (platform) \| `graph` |
| `gm_update_knowledge` | `knowledge.update` | Metadata, cron, s3, embedding, graph |
| `gm_delete_knowledge` | `knowledge.delete` | Borra colección + objetos storage |
| `gm_sync_knowledge` | `knowledge.sync` | Encola sync por source_type |
| `gm_reindex_knowledge` | `knowledge.reindex` | Encola `ReindexKnowledgeJob` |
| `gm_create_mcp` / `gm_update_mcp` / `gm_delete_mcp` | `mcp.*` | CRUD servidores MCP (+ `allowed_tools`) |
| `gm_create_sandbox` / `gm_update_sandbox` / `gm_delete_sandbox` | `sandboxes.*` | CRUD (+ undeploy al borrar) |
| `gm_publish_sandbox` / `gm_deploy_sandbox` / `gm_stop_sandbox` / `gm_restart_sandbox` | `sandboxes.*` | Lifecycle k8s |
| `gm_create_sandbox_command` / `gm_update_sandbox_command` / `gm_delete_sandbox_command` | `sandboxes.commands.*` | CRUD comandos MCP |
| `gm_validate_sandbox_command` / `gm_test_sandbox_command` | `sandboxes.commands.*` | Validar / invocar vía MCP |
| `gm_retry_job` / `gm_cancel_job` | `jobs.*` | Jobs |
| `gm_compact_session` | `sessions.compact` | Compacta contexto de una sesión (summary extractivo + keep recent; admin + `confirm`) |
| `gm_update_app_settings` | `settings.update` | Patch settings (mismo shape que `PATCH /api/v1/app-settings`; admin + `confirm`) |
| `gm_update_alert_rules` | `alerts.rules.update` | Reemplaza/limpia overrides `alert_rules` (`reset=true` → opt-in off) |
| `gm_delete_alert_firings` | `alerts.firings.bulk_delete` | Borra firings por ids |
| `gm_test_alert_channel` | `alerts.test` | Test SMTP |

### Agent channels (API `ch_*` + web embed)

REST/UI en ficha agente → Channels + `/embed/{id}`. Plan: [`PLAN_AGENT_CHANNELS.md`](PLAN_AGENT_CHANNELS.md).

| Tool | Action | Qué hace |
|------|--------|----------|
| `gm_agent_channels_summary` | `agents.channels.summary` | KPIs total/enabled por kind |
| `gm_list_agent_channels` / `gm_get_agent_channel` | `agents.channels.list` / `.get` | List/get (sin secretos) |
| `gm_create_agent_channel` / `gm_update_agent_channel` / `gm_delete_agent_channel` | `agents.channels.*` | CRUD (`api` devuelve key once) |
| `gm_rotate_agent_channel_key` | `agents.channels.rotate_key` | Rotar `ch_*` (show-once) |

Escrituras / rotate: admin + `confirm=true`. No confundir con webhooks Operate.

### Webhooks (inbound + outbound)

REST/UI + tools assistant ✅. Detalle en [`WEBHOOKS_PLAN.md`](WEBHOOKS_PLAN.md) §4.9.

| Tool | Action | Qué hace |
|------|--------|----------|
| `gm_webhooks_summary` | `webhooks.summary` | KPIs triggers/subscriptions + deliveries 24h |
| `gm_list_webhook_events` | `webhooks.events.list` | Catálogo eventos outbound (+ `webhook.test`) |
| `gm_list_webhook_triggers` / `gm_get_webhook_trigger` | `webhooks.triggers.*` | List/get inbound |
| `gm_list_webhook_deliveries` / `gm_get_webhook_delivery` | `webhooks.deliveries.*` | Historial inbound |
| `gm_create_webhook_trigger` / `gm_update_webhook_trigger` / `gm_delete_webhook_trigger` | `webhooks.triggers.*` | CRUD (+ secret show-once) |
| `gm_rotate_webhook_secret` | `webhooks.triggers.rotate_secret` | Rotar secret inbound |
| `gm_list_webhook_subscriptions` / `gm_get_webhook_subscription` | `webhooks.subscriptions.*` | Outbound |
| `gm_create_webhook_subscription` / `gm_update_webhook_subscription` / `gm_delete_webhook_subscription` | `webhooks.subscriptions.*` | CRUD outbound (SSRF) |
| `gm_rotate_webhook_subscription_secret` | `webhooks.subscriptions.rotate_secret` | Rotar secret outbound |
| `gm_test_webhook_subscription` | `webhooks.subscriptions.test` | Ping `webhook.test` |
| `gm_list_webhook_outbound_deliveries` / `gm_get_webhook_outbound_delivery` | `webhooks.outbound.*` | Historial outbound |
| `gm_retry_webhook_outbound_delivery` | `webhooks.outbound.retry` | Reencolar delivery |
| `gm_emit_webhook_event` | `webhooks.emit` | Disparar evento a suscriptores (o test a una subscription) |

Escrituras / emit / test / rotate / retry: admin + `confirm=true`.

### Auditoría

Tabla `gratia.audit_events` (migración `00051`). Insertos best-effort (`internal/audit.Record`).

| Tool | Action | Qué hace |
|------|--------|----------|
| `gm_audit_search` | `audit.search` | Eventos (filtros `resource_type`, `resource_id`, `action`, `actor_email`) |

## Seguridad

- Lectura: el agente que tenga la tool (el seed asume admin).
- Escritura: `auth.CurrentUserID` + `users.role=admin` + `confirm=true`.
- El modelo **debe** pedir confirmación humana antes de `confirm=true` (system prompt del assistant).
- No hay ontología/OWL para KPIs de plataforma: métricas SQL + catálogo de tools. OWL/data products quedan para dominio de cliente.

## Fuera de alcance (hoy)

- Pricing USD / spend multi-provider en tiempo real (FinOps P2)
- CRUD de `guardrail_rules` YAML / tabla declarativa
- OWL de plataforma
- Create knowledge de sources complejos vía assistant (`drive`/`git`/`web`/`rss`/`microsoft365` con inline secrets): usar API/CLI; el assistant cubre `files`/`s3` platform/`graph`
- Compactación de contexto como tool primaria del modelo — ver plan runtime [`PLAN_CONTEXT_POLICY.md`](PLAN_CONTEXT_POLICY.md) (ventana → policy interna → Tool RAG)

Escape hatch humano: `gratiamesh api METHOD PATH`.

## Inspección de agentes (prompt + knowledge)

El assistant **sí puede** leer el system prompt y el knowledge de cualquier agente — no tiene ese límite:

1. `gm_get_agent` (por id, indicator o name) → `systemPrompt` (truncado), `knowledgeIds`, `llmId`, `chatMemoryLimit`, `agentType`.
2. `gm_get_knowledge` (por id de `knowledgeIds`) → estado, sourceType, docs, storage, vectores.
3. `gm_list_knowledge_documents` → documentos de la colección.

`gm_get_agent` / `gm_get_knowledge` están en el `tool_core` del assistant (siempre activos); las demás se descubren con `gm_discover_tools`. Si una tool llamada no está en el set activo del turno, el runtime la inyecta desde el catálogo y re-ejecuta la llamada (recovery 2026-09-10); solo si la tool no existe en el catálogo el modelo recibe un nudge con las tools disponibles.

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
| `gratia-platform-write` | `gm_*` mutators (create/update/delete/publish/…) |

System platform groups: **use-only** (bind to agents). Membership of `gm_*` is seed/API-auto; no rename/delete.

### API

- `GET/POST /api/v1/tool-groups`, `GET/PUT/DELETE /api/v1/tool-groups/{id}`
- Tools: `group_id`, `tags[]` (filter metadata; binding sigue siendo por group/tool)
- Agent: `tool_ids` + `tool_group_ids`; response also `effectiveToolIds`

### Seed

`gratia-assistant` binds `tool_groups: ["gratia-platform-read","gratia-platform-write"]`.

**Sin knowledge/RAG:** el assistant no tiene colecciones MD adjuntas. El contexto operativo sale de las tools `gm_*` (estado vivo). FAQ de producto y playbook de desarrollo van a `support-rag` / `code-assistant`. Añadir knowledge al assistant solo diluye el foco y puede alucinar docs desactualizados.

Tags: optional on tools for UI filters; **not** used for binding.

## Admin UI widget (v2)

Copiloto embebido en el shell admin v2 (FAB + panel rico). Plan de implementación: [`ASSISTANT_WIDGET_PLAN.md`](ASSISTANT_WIDGET_PLAN.md).

- Visible solo si el usuario es **admin** y el agente está **enabled** con **llmId**.
- Chat vía `POST /api/v1/agents/{id}/run` + chat sessions; **no** es la página Playground.
- Sesiones marcadas `metadata.source = "admin-assistant-widget"` para no mezclarse con el listado del Playground.

## Verificar

```bash
# Tras make dev (sin seed): el agente debe existir
curl -fsSk https://gratiamesh.local/api/v1/agents | jq '.[] | select(.indicator=="gratia-assistant")'
# Chat: modelo agent:gratia-assistant (asignar LLM si aún no hay)
# GET /api/v1/tool-groups → ungrouped + platform-read/write
# gm_list_platform_actions → incluye tool_groups.*, knowledge.create, mcp.*, sandboxes.deploy, …
```

Demo completa (LLMs OpenRouter + otros agentes): `cd deploy/k3s-dev && make seed`.