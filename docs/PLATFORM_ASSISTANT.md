# GratiaMesh Assistant and platform tools

Instance admin copilot (`agent:gratia-assistant`) and `tool_type=platform` catalog: in-process actions on the same API/DB, not a CLI exec.

## Principles

- The assistant is a **normal leaf agent**. It receives tools via `agent_tools` / `agent_tool_groups`; there is no special runtime.
- Platform tools live in `gratia-backend/internal/tools/platform/` and mount in `internal/agentrun/tools.go` alongside MCP.
- The CLI (`gratiamesh`) is the human client. Tools **mirror that surface**; the agent does not invoke the CLI binary.
- Writes: **admin** session + `confirm=true`. Deleting `gm_*` tools also requires `force=true`.
- No feature gates: any agent can receive a granular subset of these tools.

Chat / OpenAI-compatible: model `agent:gratia-assistant`.

**Bootstrap on every deploy:** on API/worker start (after migrations), `platformassist.Ensure` upserts `gm_*` tools, the agent, and bindings to `gratia-platform-read` / `gratia-platform-write`. Does not depend on `make seed` or `OPENROUTER_API_KEY`. LLM is assigned if one exists (`preferred_llm` in catalog, e.g. `kimi-k2.6`, or the first enabled LLM); if there are no LLMs yet, the agent has no `llm_id` until you configure one.

Embedded catalog: `gratia-backend/internal/platformassist/catalog.json` (source: seed). After changing assistant tools/prompt in seed:

```bash
bash scripts/sync-platform-assistant-catalog.sh
```

`make seed` remains optional for demos (other agents, knowledge, OpenRouter LLMs).

## How to add an action

1. `register("domain.action", handler)` in the `platform` package (init).
2. Row in seed (`name` `gm_*`, `tool_type: platform`, `config.action`) **and** `bash scripts/sync-platform-assistant-catalog.sh`.
3. Binding via `gratia-platform-read` / `gratia-platform-write` groups (or `agent_tools`).
4. Writes: `requireAdmin` + `requireConfirm`; `audit.Record` on success.
5. `gm_list_platform_actions` lists the runtime registry.

Automatic classification: names `gm_create_*` / `gm_update_*` / `gm_delete_*` / `gm_bind_*` / `gm_publish_*` / … → `gratia-platform-write`; other `gm_*` → read.

Migration `00050_tool_type_platform.sql` allows `tool_type='platform'`.

## Seed catalog (`gm_*`)

### Read

| Tool | Action | What it does |
|------|--------|--------------|
| `gm_health` | `system.health` | Version, DB, storage |
| `gm_list_agents` | `agents.list` | Agents |
| `gm_list_llms` | `llms.list` | LLMs |
| `gm_list_knowledge` | `knowledge.list` | Collections (+ cron/bucket if applicable) |
| `gm_list_tools` | `tools.list` | Tool catalog |
| `gm_list_mcp` | `mcp.list` | MCP servers |
| `gm_list_sandboxes` | `sandboxes.list` | Sandboxes |
| `gm_list_jobs` | `jobs.list` | Background jobs |
| `gm_list_eval_datasets` | `eval.datasets.list` | Evaluation datasets |
| `gm_get_eval_dataset` | `eval.datasets.get` | Dataset + published versions |
| `gm_list_eval_dataset_rows` | `eval.datasets.rows.list` | Cases for a version |
| `gm_analyze_eval_dataset` | `eval.datasets.analyze` | Heuristic gap analysis (missing categories + suggested cases) |
| `gm_list_eval_suites` | `eval.suites.list` | Suites (target, schedule) |
| `gm_get_eval_suite` | `eval.suites.get` | Suite + last completed run |
| `gm_list_eval_runs` | `eval.runs.list` | Runs (suite/status filter) |
| `gm_get_eval_run` | `eval.runs.get` | Run (summary/comparison) |
| `gm_list_eval_run_results` | `eval.runs.results.list` | Per-case results (+ `failed_only`) |
| `gm_start_eval_suite_run` | `eval.suites.run` | Start run (`confirm=true`, `eval.manage`) |
| `gm_schedule_eval_suite` | `eval.suites.schedule` | Schedule suite (`confirm=true`, `eval.manage`) |
| `gm_compare_eval_run` | `eval.runs.compare` | Compare vs baseline (`confirm=true`, `eval.manage`) |
| `gm_cancel_eval_run` | `eval.runs.cancel` | Cancel pending/running run (`confirm=true`, `eval.manage`) |
| `gm_list_users` | `users.list` | Users |
| `gm_get_user` | `users.get` | User by id/email (admin) |
| `gm_list_datasources` | `datasources.list` | Connections (datasources) |
| `gm_get_datasource` | `datasources.get` | Connection (config without secrets) |
| `gm_list_data_retrievers` | `data_retrievers.list` | SQL ingest pipelines (Knowledge → Ingest); filter by `knowledge_id`/`knowledge_name` |
| `gm_get_data_retriever` | `data_retrievers.get` | One SQL ingest pipeline |
| `gm_get_agent` | `agents.get` | Agent by id/indicator/name: **system prompt**, knowledge_ids, llm, temperature |
| `gm_get_llm` | `llms.get` | LLM by id/name |
| `gm_get_knowledge` | `knowledge.get` | Enriched knowledge (storage, vectors, graph, cron, source) |
| `gm_list_knowledge_documents` | `knowledge.documents` | Documents in a collection |
| `gm_get_sandbox` | `sandboxes.get` | Sandbox (+ config, deploy, published snapshot) |
| `gm_list_sandbox_commands` | `sandboxes.commands` | Sandbox commands |
| `gm_get_sandbox_command` | `sandboxes.commands.get` | Command with source_code |
| `gm_sandbox_runtime_stats` | `sandboxes.runtime_stats` | Pod CPU/RAM |
| `gm_get_tool` | `tools.get` | Catalog tool (+ tags/group) |
| `gm_get_mcp` | `mcp.get` | MCP server |
| `gm_sandbox_logs` | `sandboxes.logs` | Sandbox logs |
| `gm_list_platform_actions` | `platform.actions` | Registered actions |
| `gm_discover_tools` | `tools.discover` | Tool RAG: searches effective catalog; **injects schemas mid-run** |
| `gm_list_tool_groups` | `tool_groups.list` | Groups |
| `gm_get_tool_group` | `tool_groups.get` | Group + member tools |
| `gm_list_agent_tool_groups` | `agents.list_tool_groups` | Groups bound to an agent |
| `gm_list_tags` | `tags.list` | Unique tags (+ counts) |
| `gm_list_tools_by_tag` | `tags.tools` | Tools with a tag |
| `gm_list_buckets` | `storage.list_buckets` | Buckets visible in SeaweedFS/S3 |
| `gm_list_bucket` | `storage.list_objects` | Objects in a bucket (`prefix`, `limit`, pagination) |
| `gm_bucket_stats` | `storage.bucket_stats` | Count + total size (+ top prefixes / largest) |
| `gm_get_app_settings` | `settings.get` | App settings (display name, default token quotas, rate limits, …); admin |
| `gm_alerts_status` | `alerts.status` | SMTP configured + firings 24h |
| `gm_list_alert_rules` | `alerts.rules.list` | Fixed packs + resolved config (default **opt-in / off**) |
| `gm_list_alert_firings` | `alerts.firings.list` | Filtered firings |
| `gm_get_alert_firing` | `alerts.firings.get` | Firing detail |

### Metrics

Same source as dashboard/metrics HTTP (`usage_log`, sqlc counts, `metrics.BuildOverview`).

| Tool | Action | What it does |
|------|--------|--------------|
| `gm_dashboard_stats` | `dashboard.stats` | KPIs |
| `gm_metrics_overview` | `metrics.overview` | Overview + health (+ `grafana_url`) |
| `gm_runtime_snapshot` | `metrics.runtime_snapshot` | Pool/process/jobs snapshot + hints (no Prometheus) |
| `gm_prometheus_query` | `metrics.prometheus_query` | Allowlisted PromQL / presets (requires `GRATIA_PROMETHEUS_URL`). **Data Engineer** presets: `ingest_fail`, `embed_coverage`, `db_size`, `s3_bytes`, … Official dashboard: `data-engineer` |
| `gm_usage_by_llm` / `gm_usage_by_user` / `gm_usage_by_agent` | `usage.by_*` | Totals + window |
| `gm_usage_timeseries` | `usage.timeseries` | Tokens/requests per day |
| `gm_token_quota_status` | `quotas.status` | used/limit/%/resets_at (user\|agent\|llm) |
| `gm_check_token_quota` | `quotas.check` | Dry-run with `reserved` / `estimated_input_text` (no IncBlock) |
| `gm_tool_error_rate` | `tool_invocations.error_rate` | Error rate per tool |
| `gm_list_usage` | `usage.list` | `usage_log` rows |
| `gm_usage_top_llms` | `usage.top_llms` | LLM ranking |
| `gm_list_tool_invocations` | `tool_invocations.list` | Invocations |

### Write (admin + `confirm=true`)

| Tool | Action | Effect |
|------|--------|--------|
| `gm_create_agent` / `gm_update_agent` / `gm_delete_agent` | `agents.create/update/delete` | Agent CRUD (`name`=display; indicator immutable on update; `token_quota` + `run_budget` on update; delete `gratia-assistant` → `force=true`) |
| `gm_create_llm` / `gm_update_llm` / `gm_delete_llm` | `llms.*` | LLM CRUD + Bifrost sync (`token_quota` on update; delete in-use → `force=true`) |
| `gm_create_user` / `gm_update_user` / `gm_delete_user` | `users.*` | User CRUD (create returns `apiKey` once; `token_quota` on update; root/self → `force=true`) |
| `gm_create_datasource` / `gm_update_datasource` / `gm_delete_datasource` | `datasources.*` | Connection CRUD (secrets merge on update) |
| `gm_probe_datasource` | `datasources.probe` | Probe Connection + updates status |
| `gm_create_data_retriever` / `gm_update_data_retriever` / `gm_delete_data_retriever` | `data_retrievers.*` | SQL ingest pipeline CRUD (UI: Knowledge → SQL ingest) |
| `gm_sync_data_retriever` | `data_retrievers.sync` | Run now (enqueues knowledge reindex) |
| `gm_create_tool` / `gm_update_tool` / `gm_delete_tool` | `tools.*` | Catalog CRUD (`gm_*` delete → `force=true`) |
| `gm_list_agent_tools` / `gm_bind_agent_tool` / `gm_unbind_agent_tool` / `gm_set_agent_tools` | `agents.*_tool*` | Direct bindings |
| `gm_create_tool_group` / `gm_update_tool_group` / `gm_delete_tool_group` | `tool_groups.*` | Custom group CRUD (system locked) |
| `gm_move_tool_group` | `tools.set_group` | Move non-`gm_*` tool to a group |
| `gm_bind_agent_tool_group` / `gm_unbind_agent_tool_group` / `gm_set_agent_tool_groups` | `agents.*_tool_group*` | Group bindings |
| `gm_set_tool_tags` | `tools.set_tags` | Replace tags on a tool |
| `gm_create_knowledge` | `knowledge.create` | `files` \| `s3` (platform) \| `graph` |
| `gm_update_knowledge` | `knowledge.update` | Metadata, cron, s3, embedding, graph |
| `gm_delete_knowledge` | `knowledge.delete` | Deletes collection + storage objects |
| `gm_sync_knowledge` | `knowledge.sync` | Enqueues sync by source_type |
| `gm_reindex_knowledge` | `knowledge.reindex` | Enqueues `ReindexKnowledgeJob` |
| `gm_run_knowledge_di` | `knowledge.di.run` | Enqueue DI discover (`full`\|`schema_only`) |
| `gm_list_data_products` / `gm_get_data_product` | `data_products.list/get` | Catalog candidates + certified |
| `gm_certify_data_product` / `gm_reject_data_product` | `data_products.certify/reject` | CertifyGate / reject+denylist |
| `gm_accept_data_product_pending_field` / `gm_reject_data_product_pending_field` | `data_products.pending.*` | Schema drift Accept/Reject |
| `gm_list_data_product_records` / `gm_upsert_data_product_record` | `data_products.records.*` | Certified records CRUD |
| `gm_create_mcp` / `gm_update_mcp` / `gm_delete_mcp` | `mcp.*` | MCP server CRUD (+ `allowed_tools`) |
| `gm_create_sandbox` / `gm_update_sandbox` / `gm_delete_sandbox` | `sandboxes.*` | CRUD (+ undeploy on delete) |
| `gm_publish_sandbox` / `gm_deploy_sandbox` / `gm_stop_sandbox` / `gm_restart_sandbox` | `sandboxes.*` | K8s lifecycle |
| `gm_get_sandbox_runtime` / `gm_set_sandbox_runtime` / `gm_test_sandbox_runtime` | `sandboxes.runtime.*` | Helpers allowlist (`sb_*`); test = allowlist check (full invoke via API/CLI) |
| `gm_create_sandbox_command` / `gm_update_sandbox_command` / `gm_delete_sandbox_command` | `sandboxes.commands.*` | MCP command CRUD |
| `gm_validate_sandbox_command` / `gm_test_sandbox_command` | `sandboxes.commands.*` | Validate / invoke via MCP |
| `gm_retry_job` / `gm_cancel_job` | `jobs.*` | Jobs |
| `gm_compact_session` | `sessions.compact` | Compacts session context (extractive summary + keep recent; admin + `confirm`) |
| `gm_update_app_settings` | `settings.update` | Patch settings (same shape as `PATCH /api/v1/app-settings`; admin + `confirm`) |
| `gm_update_alert_rules` | `alerts.rules.update` | Replace/clear `alert_rules` overrides (`reset=true` → opt-in off) |
| `gm_delete_alert_firings` | `alerts.firings.bulk_delete` | Delete firings by ids |
| `gm_test_alert_channel` | `alerts.test` | SMTP test |

### Agent channels (API `ch_*` + web embed)

REST/UI on agent detail → Channels + `/embed/{id}`. Plan: [`PLAN_AGENT_CHANNELS.md`](PLAN_AGENT_CHANNELS.md).

| Tool | Action | What it does |
|------|--------|--------------|
| `gm_agent_channels_summary` | `agents.channels.summary` | KPIs total/enabled by kind |
| `gm_list_agent_channels` / `gm_get_agent_channel` | `agents.channels.list` / `.get` | List/get (no secrets) |
| `gm_create_agent_channel` / `gm_update_agent_channel` / `gm_delete_agent_channel` | `agents.channels.*` | CRUD (`api` returns key once) |
| `gm_rotate_agent_channel_key` | `agents.channels.rotate_key` | Rotate `ch_*` (show-once) |

Writes / rotate: admin + `confirm=true`. Do not confuse with Operate webhooks.

### Webhooks (inbound + outbound)

REST/UI + assistant tools ✅. Detail in [`WEBHOOKS_PLAN.md`](WEBHOOKS_PLAN.md) §4.9.

| Tool | Action | What it does |
|------|--------|--------------|
| `gm_webhooks_summary` | `webhooks.summary` | KPIs triggers/subscriptions + deliveries 24h |
| `gm_list_webhook_events` | `webhooks.events.list` | Outbound event catalog (+ `webhook.test`) |
| `gm_list_webhook_triggers` / `gm_get_webhook_trigger` | `webhooks.triggers.*` | Inbound list/get |
| `gm_list_webhook_deliveries` / `gm_get_webhook_delivery` | `webhooks.deliveries.*` | Inbound history |
| `gm_create_webhook_trigger` / `gm_update_webhook_trigger` / `gm_delete_webhook_trigger` | `webhooks.triggers.*` | CRUD (+ secret show-once) |
| `gm_rotate_webhook_secret` | `webhooks.triggers.rotate_secret` | Rotate inbound secret |
| `gm_list_webhook_subscriptions` / `gm_get_webhook_subscription` | `webhooks.subscriptions.*` | Outbound |
| `gm_create_webhook_subscription` / `gm_update_webhook_subscription` / `gm_delete_webhook_subscription` | `webhooks.subscriptions.*` | Outbound CRUD (SSRF) |
| `gm_rotate_webhook_subscription_secret` | `webhooks.subscriptions.rotate_secret` | Rotate outbound secret |
| `gm_test_webhook_subscription` | `webhooks.subscriptions.test` | Ping `webhook.test` |
| `gm_list_webhook_outbound_deliveries` / `gm_get_webhook_outbound_delivery` | `webhooks.outbound.*` | Outbound history |
| `gm_retry_webhook_outbound_delivery` | `webhooks.outbound.retry` | Requeue delivery |
| `gm_emit_webhook_event` | `webhooks.emit` | Fire event to subscribers (or test one subscription) |

Writes / emit / test / rotate / retry: admin + `confirm=true`.

### Vault (secrets)

Manage → Vault stores credentials without revealing values. Assistant tools are **metadata-only** (no create/rotate with `value`). Instruct operators to use the Console or `gratiamesh vault create|rotate --value-file …`.

| Tool | Action | What it does |
|------|--------|--------------|
| `gm_list_vault_secrets` | `secrets.list` | Authorized names, types, status, binding counts |
| `gm_get_vault_secret` | `secrets.get` | Metadata + bindings |
| `gm_bind_vault_secret` / `gm_unbind_vault_secret` | `secrets.bind` / `.unbind` | Bindings (`confirm=true`) |
| `gm_disable_vault_secret` / `gm_enable_vault_secret` | `secrets.disable` / `.enable` | Emergency state (`confirm=true`) |
| `gm_delete_vault_secret` | `secrets.delete` | Delete when disabled + unbound (`confirm=true`) |

### Audit

Table `gratia.audit_events` (migration `00051`). Best-effort inserts (`internal/audit.Record`).

| Tool | Action | What it does |
|------|--------|--------------|
| `gm_audit_search` | `audit.search` | Events (filters `resource_type`, `resource_id`, `action`, `actor_email`) |

## Security

- Read: agent that has the tool (seed assumes admin).
- Write: `auth.CurrentUserID` + `users.role=admin` + `confirm=true`.
- The model **must** ask for human confirmation before `confirm=true` (assistant system prompt).
- No OWL/ontology for platform KPIs: SQL metrics + tool catalog. OWL/data products remain for customer domain.

## Out of scope (today)

- Real-time multi-provider USD spend (FinOps P2)
- CRUD for declarative `guardrail_rules` YAML / table
- Platform OWL
- Create knowledge for complex sources via assistant (`drive`/`git`/`web`/`rss`/`microsoft365` with inline secrets): use API/CLI; assistant covers `files`/`s3` platform/`graph`
- Context compaction as the model’s primary tool — see runtime plan [`PLAN_CONTEXT_POLICY.md`](PLAN_CONTEXT_POLICY.md) (window → internal policy → Tool RAG)

Human escape hatch: `gratiamesh api METHOD PATH`.

## Agent inspection (prompt + knowledge)

The assistant **can** read any agent’s system prompt and knowledge — no such limit:

1. `gm_get_agent` (by id, indicator, or name) → `systemPrompt` (truncated), `knowledgeIds`, `llmId`, `chatMemoryLimit`, `agentType`.
2. `gm_get_knowledge` (by `knowledgeIds` id) → status, sourceType, docs, storage, vectors.
3. `gm_list_knowledge_documents` → collection documents.

`gm_get_agent` / `gm_get_knowledge` are in the assistant `tool_core` (always active); others are discovered via `gm_discover_tools`. If a called tool is not in the turn’s active set, the runtime injects it from the catalog and re-executes the call (recovery 2026-09-10); only if the tool does not exist in the catalog does the model get a nudge with available tools.

## Tool groups (toolbox-style)

Tools live in exactly one **group** (`tool_groups`). Agents bind:

- **Groups** (live): `agent_tool_groups` — membership changes apply at runtime
- **Loose tools**: `agent_tools` — extras outside (or instead of) a full group

Effective tools = group members ∪ direct tools.

### System groups (seed / migration `00052`)

| Slug | Use |
|------|-----|
| `ungrouped` | Default for new non-GM tools |
| `gratia-platform-read` | `gm_*` list/get/metrics/audit |
| `gratia-platform-write` | `gm_*` mutators (create/update/delete/publish/…) |

System platform groups: **use-only** (bind to agents). `gm_*` membership is seed/API-auto; no rename/delete.

### API

- `GET/POST /api/v1/tool-groups`, `GET/PUT/DELETE /api/v1/tool-groups/{id}`
- Tools: `group_id`, `tags[]` (filter metadata; binding remains by group/tool)
- Agent: `tool_ids` + `tool_group_ids`; response also `effectiveToolIds`

### Seed

`gratia-assistant` binds `tool_groups: ["gratia-platform-read","gratia-platform-write"]`.

**No knowledge/RAG:** the assistant has no attached MD collections. Operational context comes from `gm_*` tools (live state). Product FAQ and development playbook belong in `support-rag` / `code-assistant`. Adding knowledge to the assistant only dilutes focus and can hallucinate stale docs.

Tags: optional on tools for UI filters; **not** used for binding.

## Admin UI widget (v2)

Copilot embedded in admin v2 shell (FAB + rich panel). Implementation plan: [`ASSISTANT_WIDGET_PLAN.md`](ASSISTANT_WIDGET_PLAN.md).

- Visible only if the user is **admin** and the agent is **enabled** with **llmId**.
- Chat via `POST /api/v1/agents/{id}/run` + chat sessions; **not** the Playground page.
- Sessions marked `metadata.source = "admin-assistant-widget"` so they do not mix with Playground listing.

## Verify

```bash
# After make dev (without seed): agent must exist
curl -fsSk https://gratiamesh.local/api/v1/agents | jq '.[] | select(.indicator=="gratia-assistant")'
# Chat: model agent:gratia-assistant (assign LLM if none yet)
# GET /api/v1/tool-groups → ungrouped + platform-read/write
# gm_list_platform_actions → includes tool_groups.*, knowledge.create, mcp.*, sandboxes.deploy, …
```

Full demo (OpenRouter LLMs + other agents): `cd deploy/k3s-dev && make seed`.