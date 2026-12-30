# Changelog

All notable changes to this project are documented here.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/).

## [0.41.0] - 2026-12-29

### Changed
- **Agent Workspace Sandboxes (Simplified Phase 2):**
  - Replaced dual `general` / `python-data` images with a single minimal image (`docker.io/guestbyte/gratiamesh-agent-sandbox:0.41.0`: Bash, Python 3.12 + pip, Git, curl, and basic CLI utilities, without Node.js or preinstalled heavy data libraries). Legacy agent configs with `template: general|python-data` automatically map to `default`.
  - Added an all-or-nothing global admin internet switch (`agent_sandbox_settings.internet_enabled`, default `false`) plus per-agent opt-in (`sandbox_config.network.mode: none|internet`). Turning off the global switch forces new sessions to `none` and closes active internet sessions.
  - Added isolated internet egress: dedicated Docker bridge `agent_sandbox_web` (`br-gratia-asb`, ICC disabled, public DNS) with host `DOCKER-USER` firewall script (`deploy/compose/agent-sandbox-firewall.sh`) blocking RFC1918/loopback/CGNAT/metadata, and Kubernetes `allow-agent-sandbox-internet` NetworkPolicy.
  - Configured `pip install` into `/workspace/.local` (with read-only rootfs) and public `git clone`; updated the deterministic classifier so network/install commands require HITL approval when internet is enabled and stay blocked with a clear message otherwise.
  - Updated admin and agent-editor UI, audit events (`agent_sandbox.settings_updated`, `agent_sandbox.session_created`), and embedded frontend.

### Security
- **Agent Workspace Sandboxes: internet or private data, never both.** Sessions with effective network `internet` no longer load Knowledge, Data Products or My Documents into `/data`; if the model requests them through `inputs`, the tool returns a clear error. Chat attachments uploaded by the user in the conversation are still loaded. The decision uses the network mode stored in the session snapshot, which is fixed at creation. Saving, drafting, publishing or restoring an agent with `network.mode=internet` plus private sources is rejected with HTTP 400, and the agent editor clears and disables those sources when Internet is selected. Rejections are audited as `agent_sandbox.private_sources_denied`.
- **Sandbox security doctor:** `sudo -E make sandbox-doctor` (`sandbox/agent-workspace/doctor.sh`) runs the agent sandbox image with the operator's Docker spec in modes `none` and `internet` and verifies allowed access and proven denials (read-only mounts, no Docker socket/SSH keys/credentials, non-root, `CapEff=0`, no network in `none`, public egress plus firewall DROP counters for private ranges, metadata and the Docker host in `internet`). Skipped checks exit 2. Not yet wired into GitHub Actions.

## [0.38.1] - 2026-12-26

### Fixes

- fix(configbundle): redact *_enc secrets in app_settings export and preserve target memory_config token on import

## [0.40.2] - 2026-12-28

### Fixes

- fix(agent-runs): preserve trace tools across HITL pauses and resumptions

## [0.42.0] - 2026-12-29

### Fixed
- **Agent Workspace Sandboxes:** approved tools now resume after HITL with the same chat session scope and context as tools executed during a normal run. Pending approval steps close as approved, rejected or expired, and failures of approved tools are recorded as error steps.

### Added
- **Agent Workspace Sandboxes:** iproute2 (the ip command) is included in the default image docker.io/guestbyte/gratiamesh-agent-sandbox:0.42.0.
- **Audit:** the audit list and NDJSON export include network_mode for agent_sandbox.session_created events.

### Features

- feat(agent-sandbox): exclude private sources from internet sessions and add security doctor

## [0.42.1] - 2026-12-29

### Fixes

- fix(agent-runs): restore tool context when resuming approved sandbox tools

## [0.43.0] - 2026-12-29

### Added
- **Agent Workspace Sandboxes — Egress Allowlist Proxy (Docker only):**
  - Added standalone `GRATIA_ROLE=egress-proxy` HTTP/CONNECT forward proxy enforcing `agent_sandbox_settings.egress_allowlist` (exact hosts and `*.domain` wildcards; defaults: `pypi.org`, `files.pythonhosted.org`, `github.com`, `codeload.github.com`, `objects.githubusercontent.com`), port 80/443 restriction, and `internal/ssrf` IP pinning against DNS rebinding.
  - Switched `agent_sandbox_web` to a Docker `internal: true` bridge (no direct internet route), injecting `HTTP_PROXY`/`HTTPS_PROXY`/`NO_PROXY` into internet sessions and keeping the host firewall as defense-in-depth.
  - Added egress audit events (`agent_sandbox.egress_allowed` / `agent_sandbox.egress_denied`, host only), Prometheus counter `gratiamesh_agent_sandbox_egress_total{decision}`, admin UI allowlist editor, and 4 new `make sandbox-doctor` checks (36 total).
- **Agent Workspace Sandboxes — Context-Leak Prevention:**
  - Rejected `network.mode=internet` (HTTP 400 on create/update/draft/publish/restore and runtime guard) when the agent or any orchestrated sub-agent has Knowledge/RAG, Data Products, Glossary, SQL connections, shared memories, or MCP/platform tools (`web_search` remains allowed).
- **Agent Workspace Sandboxes — Optional Per-User Persistence (Docker only):**
  - Added `lifecycle=persistent` with migration `00140_agent_sandbox_persistence.sql`, saving/restoring `/workspace` tar.gz snapshots in SeaweedFS (excluding `.cache`, preserving `/workspace/.local`) with configurable size limit (256 MB) and retention (30 days), `ListReferencedStorageKeys`/`ListUserStorageKeys` integration, user/admin delete endpoints, and automatic invalidation on `network.mode` changes.
- **Agent Workspace Sandboxes — Quotas & FinOps Costs:**
  - Added migration `00141_agent_sandbox_usage.sql` recording per-session `active_seconds`, `cpu_seconds`, `peak_memory_bytes`, `artifact_bytes`, and `snapshot_bytes` via Docker cgroup stats.
  - Added daily active-minute and persistent-storage quotas with RBAC role overrides (`role_quotas`), optional EUR compute/storage pricing, admin usage/cost tables by user and agent, `sandbox_costs` in `GET /api/v1/metrics/costs` (separate from LLM), and low-cardinality Prometheus counters.

## [0.44.0] - 2026-12-29

### Features

- feat(agent-sandbox): add quotas, cgroup usage costs, FinOps view, and v0.43.0 docs (block C)
- feat(agent-sandbox): add optional per-user persistent workspace snapshots (block B)

## [0.45.0] - 2026-12-29

### Features

- feat(ontology): enforce graph entity types, document mutate_graph, add catalog gaps and negative feedback view

## [0.45.1] - 2026-12-29

### Fixes

- fix(sandbox): restore persistent workspace on new sessions, avoid orphan agents on rejected create, honor graph_write_enabled on knowledge create

## [0.46.0] - 2026-12-29

### Features

- feat(eval): persist case evidence, add tool/not_contains judges, and diff cases in compare & prompt-improve

## [0.46.1] - 2026-12-29

### Fixes

- fix(tools): resolve bound data product names without discovery suffix

## [0.46.2] - 2026-12-29

### Fixes

- fix(sqlaccess): list available columns when SQL references unknown columns or tables

## [0.46.3] - 2026-12-29

### Fixes

- fix(tools): announce tabular and document kinds in list_certified_objects

## [0.47.0] - 2026-12-29

### Features

- feat(eval): add case-to-dataset review flow from failed runs and negative feedback

### Fixes

- fix(pii): mask PII in document search and record tools when agent pii_policy is deny
- fix(agents): validate bindings, output schema, and sandbox config before persisting PUT /agents
- fix(ci): stabilize DNS/duckdb tests and bump spdystream to v0.5.1 (CVE-2026-35469)

## [0.47.1] - 2026-12-29

### Fixes

- fix(llm): delete playground sessions when deleting an LLM

## [0.48.0] - 2026-12-29

### Features

- feat(router): add Model Router phase 2 auto strategy with System-1 selector

## [0.49.0] - 2026-12-29

### Features

- feat(sandbox): add phase 3 gVisor runtime, custom image templates, scheduled routines, and Vault git proxy

## [0.50.0] - 2026-12-29

### Features

- feat(catalog): add autonomous agent data products, durable S3 attachment archival, chat PDF text, and write HITL classification

## [0.51.0] - 2026-12-29

### Features

- feat(catalog): system data product tools, column lifecycle, mandatory HITL, My Documents archival, and /app threads & attachment preview

## [0.52.0] - 2026-12-30

### Features

- feat(app): async run polling, owner HITL approvals in Spanish, and compatible extra knowledge filtering

## [0.52.1] - 2026-12-30

### Fixes

- fix(knowledge): use default embedding model for My Documents

## [0.52.2] - 2026-12-30

### Fixes

- fix(chat): archive chat uploads to My Documents and read scanned PDFs via OCR

## [0.52.3] - 2026-12-30

### Fixes

- fix(jobs): ReconcileBifrost skips LLMs without provider and tolerates existing providers

## [0.52.4] - 2026-12-30

### Fixes

- fix(knowledge): close document-delete orphan chunks and Mis Documentos isolation leaks

## [0.52.5] - 2026-12-30

### Fixes

- fix(knowledge): Mis Documentos visible only to their owner, including admins

## [0.53.0] - 2026-12-30

### Features

- feat(security): EU/ENS high-priority hardening (no fallback models, deny-by-default ACL, hash-chained audit)

## [Unreleased]

### Fixes

- fix(agent-runs): keep `trace.tools` (and steps, knowledge hits, citations) complete across HITL pauses and resumptions in `GET /api/v1/agent-runs/{id}/trace`

## [0.40.1] - 2026-12-28

### Fixes

- fix(agent-sandbox): accept safe /workspace and read-only /data paths in agent tools, clarify path descriptions, avoid republishing identical artifacts, and retain sandbox execution and publication results in the model context

## [0.40.0] - 2026-12-28

### Features

- feat(agent-sandbox): Phase 1 MVP ephemeral Linux workspace sandboxes per user & conversation (`internal/sandbox/workspace`, Docker via `sandbox-operator` `/v1/workspaces/*` and Kubernetes in `gratia-agent-sandboxes`, no network, non-root `10001:10001`, RO rootfs, 0.5 CPU / 512 MB RAM / 512 MB disk)
- feat(agent-sandbox): 5 dynamic agent tools (`sandbox_exec`, `sandbox_read_file`, `sandbox_write_file`, `sandbox_list_files`, `sandbox_publish_artifact`) with deterministic HITL risk classifier (`balanced` / `strict`), `DataHydrator` (attachments including Parquet/ZIP, My Documents, Knowledge ACL, Data Products RLS + PII masking), and `ArtifactPublisher` (SeaweedFS, 30-day retention, safe attachment headers)
- feat(agent-sandbox): migration `00139_agent_workspace_sandbox.sql`, `sandboxes.agent_enable` RBAC permission, `agentversions` snapshotting, `configbundle` export/import (imported disabled), reaper with PG advisory lock, mandatory audit, and Prometheus metrics
- feat(ui): Agent Workspace Sandbox editor in **Build → Agents**, **Entornos de agentes** admin tab & emergency stop in **Build → Sandboxes**, and **Entorno y archivos** panel + HITL approval actions in **Product → Chat**

## [0.39.2] - 2026-12-28

### Fixes

- fix(agents): show guardrail execution steps explaining which guardrail stopped or rewrote a response and why, including non-streaming runs
- fix(guardrails): apply `require_rag_citation` only after a knowledge search returns no verified sources, allowing greetings and turns without a search
- fix(ui): display the Model Pool editor as a floating dialog in **Build → Models**
- fix(finops): record user, operation, source and status code for Model Pool usage in OCR and knowledge ingestion

## [0.39.1] - 2026-12-27

### Fixes

- fix(ui): open the Model Pool create/edit modal and simulator in **Build → Models** by moving the modal into its Alpine component
- fix(finops): record streaming Model Pool usage with source raw, matching non-streaming gateway calls, while preserving the real model and routing metadata
- fix(model-pools): rewrite every streaming SSE chunk to the Model Pool logical name, including the final chunks

## [0.39.0] - 2026-12-27

### Features

- feat(model-pools): add Phase 1 virtual Model Pools (`provider = "gratia"`, `extra.gm.route`) with `priority`, `weighted`, `fastest` (Peak EWMA × inflight+1), and `cost` (`model_prices`) strategies, per-model circuit breaker (3 failures / 30s) and independent 429 `Retry-After` cooldown, bounded attempt/total timeouts, fail-closed region/capability/token/model-quota filters, `sticky_per_run` affinity, and admin pinning (`llm_pool.pin`/`unpin` audited)
- feat(model-pools): allow the same `llm_id` multiple times in a pool with distinct per-member `reasoning_effort` (`none`, `minimal`, `low`, `medium`, `high`, `xhigh`), tracking Peak EWMA per `(llm_id, reasoning_effort)` and recording `reasoning_effort` and routing trace in `usage_log.metadata`
- feat(finops): attribute `usage_log.llm_id` to the real resolved model across agents, `/v1/chat/completions`, stateless `/v1/responses`, tool passthrough, OCR, and Knowledge DI/ingestion so `cost_estimate` and `/api/v1/metrics/costs` stay exact
- feat(ocr,ingestion): support Model Pools in document/image OCR (auto-enforcing `vision` capability) and Knowledge DI/entity extraction; explicitly reject pools for embeddings, eval judges, and decisions
- feat(ui,cli,configbundle): add Pool editor/health/dry-run simulator and real-model Capabilities & Region in `Build → Models`, Pool labels in `Build → Agents`, `gratiamesh llm pool health|simulate|pin` in CLI, delete/disable protection for pool members, and portable logical-name export/import with dependency expansion in `configbundle`

### Security

- fix(configbundle): strip `*_enc` and secret keys (including `memory_config.root_token_enc`) from exported `app_settings.yaml` and preserve the target instance's existing `memory_config.root_token_enc` on import when omitted

## [0.37.0] - 2026-12-26

### Features

- feat(finops): record estimated USD costs from `model_prices`, run IDs and agent cost center snapshots in usage logs; add cost breakdowns to Operate → Metrics
- feat(rbac): add `runs.read_all` for `superadmin` and `admin`, with audited access to other users' agent runs and traces
- feat(configbundle): expand Import/Export bundle coverage to `data_products` (including metric contracts and `knowledge_sources`), `glossary`, `oauth_clients`, agent `cost_center`/governance/catalog bindings, and `app_settings` (`model_prices`, `memory_config`, `runtime_config`, `eval_operational_config`, `bifrost_breaker_config`, alerts/quotas/HNSW) with dependency expansion, Mode A secret redaction, and legacy bundle backwards compatibility

### Fixes

- fix(finops): record usage for asynchronous and resumed agent runs and for the Responses API
- fix(security): resolve all 6 npm Dependabot alerts on `domutils` (`<= 4.0.2` → `4.1.2`) in `gratia-frontend`
- fix(ui): hide the floating Admin Assistant button while the Try drawer is open so it no longer overlaps the Send button
- fix(seo): serve `/robots.txt` and `/sitemap.xml` from the landing root in `Caddyfile.public` and disallow `/admin`, `/api`, `/v1`, `/app`, and `/login` in `landing/robots.txt`

## [0.36.0] - 2026-12-26

### Features

- feat(dp-api,mcp,agents): hybrid SQL + RAG search over Knowledge linked to a Data Product via `POST /api/v1/data-products/{id}/search` and the `search_data_product` MCP and agent tools, with collection and document ACLs
- feat(ui): show hybrid search in the Data Product **Sources** and **Connect** tabs

### Changed

- **Breaking:** external REST and MCP Data Product reads now require `production` or `published` status (`409` otherwise). Admin catalog and `test-query` still work for drafts.

## [0.34.1] - 2026-12-26

### Features

- feat(ui): add a Connect tab to Data Products with REST, MCP and OAuth instructions and scoped API keys; manage OAuth clients and API keys in Manage → Identity

## [0.34.0] - 2026-12-26

### Features

- feat(dp-api,security): harden Data Product record writes (403 on masked PII columns, transactional `FOR UPDATE` upserts, strict `attribute_schema` validation, `ETag`/`If-Match` optimistic concurrency, `production` guard & audit on `PATCH`/`DELETE`, `WhereSQL` in `ClearOverrides`, 1 MiB body limit, `consumption_policy=refuse`)
- feat(pg18,dp-api,openapi): typed record filters without `::text` casts, keyset pagination with partial `(updated_at DESC, id DESC)` index, real `UNIQUE INDEX`, opt-in `gin`/`trgm` and RLS indexes, `statement_timeout=10s`, `POST /api/v1/data-products/{id}/aggregate` & `/query` (read-only SQL DPs), OpenAPI documentation, and `api_keys` expiration + `scopes`/`allowed_dp_ids` CRUD
- feat(oauth,cors): Gratia as OAuth 2.0 Authorization Code + PKCE (`S256`) IdP (`/.well-known/oauth-authorization-server`, `/api/v1/oauth/{authorize,token,revoke}`, rotating refresh tokens with reuse detection, `token_version` revocation, admin OAuth clients CRUD, `permissions` in `/api/v1/auth/me`) and allowlist CORS middleware
- feat(mcp): governed stateless JSON-RPC 2.0 Streamable HTTP MCP server at `POST /api/v1/mcp` with `Origin` check, 8 read tools, 3 write tools (`data_products.records_write` + `dp:write` + `resource_acl.write`), schema/glossary resources, and `channel: "mcp"` audit logging

## [0.33.1] - 2026-12-26

### Fixes

- fix(datasources,ssrf): keep the original hostname in `BuildPostgresConnConfig` (`LookupFunc` passthrough) so pgx does not pre-resolve it to an IP before the SSRF dialer runs; Connections to allowlisted private hosts such as `postgres:5432` (`GRATIA_DATASOURCE_ALLOWED_PRIVATE_HOSTS`) now pass Probe and SQL access
- fix(ui,datasources): move the "Generar DP candidatos" modal inside the `g2Datasources()` Alpine scope so its bindings (`discoverOpen`, schemas, preview/create) work

## [0.33.0] - 2026-12-26

### Features

- feat(sql,data-products,agents,ui,cli): unified read-only SQL engine (`internal/sqlaccess`) supporting **Mode A** (certified live `sql_query` Data Products discovered from Postgres Connections via `POST /api/v1/datasources/{id}/discover-data-products`, previewed via `POST /api/v1/knowledge/catalog/products/{pid}/test-query`, queried via `query_data_products`) and **Mode B** (direct SQL Connections via `agents.context_policy.sql_connections`, `inspect_sql_schema_<conn>`, `query_sql_connection_<conn>`, inheriting certified DP PII/RLS or applying heuristic PII by default)
- feat(security,observability): hardened SQL AST validation (no lock clauses, no system schemas, no comments/dollar-quoting, function allowlist, positional/alias-safe & whole-row PII protection, RLS wrapping across JOIN/UNION/views), SSRF private-host allowlist (`GRATIA_DATASOURCE_ALLOWED_PRIVATE_HOSTS`), self-DB connection block, per-user/agent/connection/turn rate & concurrency limits, columnar payload budgets, structured `SQLTraceMeta` in `agent_run_traces`, and Prometheus SQL metrics
- feat(ui,assistant,cli,skill): Admin UI for Connection `sql_access` + "Generar DP candidatos" modal, SQL DP `SQL · live` badges + "Origen SQL" + "Probar consulta", Agent Direct SQL connections editor, SQL trace cards in `RunTraceDialog`, `gratia-assistant` tools (`gm_discover_datasource_data_products`, `sql_access`, `context_policy`), CLI commands (`connections probe|sql-access|discover-dp`, `data-products test-query`, `agents sql-connections`), and updated `gratia-operate` skill

### Removals

- refactor(data-agents): retire legacy `data_agents` HTTP routes, Admin UI, and `configbundle` support in favor of SQL Data Products & Direct SQL Connections (0 DB migrations; unused tables left intact)

## [0.32.1] - 2026-12-25

### Fixes

- fix(agents,ui): keep default `prune_tool_results_after_rounds` when `context_policy` omits it, persist progress `style` through saved `execution_steps`, truncate progress labels on sentence/word boundaries, and render conversational progress in the Admin Try playground

## [0.32.0] - 2026-12-25

### Features

- feat(agents,ui): configurable conversational agent progress narration (`context_policy.progress_narration` with `off`/`deterministic`/`conversational` modes and `chat_bubbles`/`timeline` styles), streaming preamble diversion without polluting `Message.Content` or Evals, visible persisted progress bubbles in chat/widget/embed, and default `conversational` narration for `gratia-assistant`

## [0.31.0] - 2026-12-25

### Features

- feat(data-products): custom schema-first and multi-KB data products (phases 0-3)

### Fixes

- fix(ui): fix responsive layout across admin console views
- fix(ui,assistant): residual admin mobile fixes (dialogs, DP RLS/PII inputs, audit dates, rail scroll, + New agent) and `gratia-assistant` defaults (`max_tool_result_chars: 24000`, glossary/data product tools in `tool_core`, prefer `gm_*` catalog tools)

## [0.30.0] - 2026-12-25

### Features

- feat(assistant): add data product PII and RLS policy tools

## [0.29.0] - 2026-12-25

### Features

- feat(catalog,cli,console,assistant): add full glossary CRUD and platform assistant tools

## [0.28.2] - 2026-12-25

### Fixes

- fix(agents,console): neutral synthesis hints against content_filter and fix data-agents LLM list route

## [0.31.1] - 2026-12-25

### Fixes

- fix(ui,assistant): residual admin mobile fixes and gratia-assistant defaults

## [0.33.2] - 2026-12-26

### Fixes

- fix(data-products): quote default test-query preview identifiers with backticks

## [0.35.0] - 2026-12-26

### Features

- feat(ui): add Data Product Connect tab and Identity connection management (v0.34.1)

## [0.38.0] - 2026-12-26

### Features

- feat(configbundle,ui,security): expand import/export coverage, fix Dependabot & UI/SEO (v0.37.0)

## [Unreleased]

## [0.28.0] - 2026-12-25

### Features
