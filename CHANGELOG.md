# Changelog

All notable changes to this project are documented here.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/).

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

## [Unreleased]

## [0.28.0] - 2026-12-25

### Features

- feat(eval): pass tool execution trace to LLM judge, handle content_filter retries, and harden SQLi refusals

## [0.27.1] - 2026-12-25

### Fixes

- fix(agentrun): harden red-team guardrails, empty-lookup synthesis, and content-filter handling

## [0.27.0] - 2026-12-24

### Features

- feat(rbac): data-level RBAC v2 (DP RLS, PII masking, knowledge doc ACL, UI & CLI)
- feat(cli): add data-product records, ACL and eval run-as-user commands

## [0.26.0] - 2026-12-24

### Features

- feat(console): UX Phase D (fast sandboxes load, tools filters/pagination, agent-eval bridge)

## [0.25.0] - 2026-12-24

### Features

- feat(console): close UX Phases A/B leftovers and add RBAC V1 UI

## [0.24.2] - 2026-12-18

### Fixed

- fix(security): rate-limit client IP uses the rightmost `X-Forwarded-For` hop from a trusted proxy, so a caller cannot pick a fresh bucket by prepending the header

## [0.24.1] - 2026-12-18

### Changed

- Shared knowledge-sync enqueue, batch-ingest, and limit helpers across S3, Git, Drive, Web, Microsoft 365, Azure Blob, and SFTP. `ResolveKnowledgeSyncLimits` is the canonical name (`ResolveS3SyncLimits` remains an alias). Web crawl fallback batch stays 20.

### Fixed

- Azure Blob and SFTP batch ingest now defer collection reindex until the sync finalize phase, matching the other remote sources.
- Microsoft 365 manual sync JSON now returns `requeued: true`, matching the other sync endpoints.

## [0.24.0] - 2026-12-18

### Added

- feat(skills): `gratia-operate` Agent Skill for external agents — CLI if present, else REST; embedded at `GET /skills/*`; published on the landing page
- feat(security): HTTP rate limit applies to a valid session or API key (per user, ceiling `max(4 × anonymous, 1000)`/min). Anonymous callers stay on IP+path. `X-Forwarded-For` is trusted only from a private or loopback proxy. Counter `gratia_http_rate_limited_total`. Public VPS deploy sets `GRATIA_RATE_LIMIT_ENABLED=true`. Defense note: `docs/INFORME_DEFENSA_TECNICA.md`

## [0.23.1] - 2026-12-17

### Changed

- fix(jobs): Extract/Discover `max_running` default **2** (not fully serial); tune via `PATCH …/kinds/{kind}` `{"max_running":N}` (`0`=unlimited). Pending ceiling remains the storm guard.

## [0.23.0] - 2026-12-17

### Added

- feat(jobs): provider-quota circuit breaker auto-pauses `ExtractEntitiesJob` / `DiscoverKnowledgeJob` (resume via `PATCH …/background-jobs/kinds/{kind}`)
- feat(jobs): per-kind `max_running` on claim (`ExtractEntities`/`Discover` default 2 after 0.23.1) — shares worker slots, no stampede
- feat(jobs): extract enqueue ceiling (`MaxExtractEntitiesPending=200`) with fill-on-complete backlog in the same kind

### Fixed

- fix(knowledge): no graph extract / Discover when embeddings unavailable; ingest soft-completes without retry churn
- fix(jobs): `ErrPermanent` fails immediately (no +30s×N ClaimNext burn); Prom `job_kind_circuit_trips_total`

## [0.22.11] - 2026-12-17

### Fixes

- fix(agents): citation grounding matches tool result text (ToolExecMeta not always on hit)

## [0.22.10] - 2026-12-17

### Fixes

- fix(agents): `require_rag_citation` accepts memory/MCP tool grounding (not only RAG/web)

## [0.22.9] - 2026-12-17

### Fixes

- fix(memory): EnrichSystemPrompt no longer forces read-only when write tools are bound
- fix(sandbox): create command defaults `enabled=true` when omitted

## [0.22.8] - 2026-12-17

### Added

- feat(dp): natural key toggles in Schema UI; promote guesses NK (`policy_number`, …)
- feat(dp): ingest fill-empty merge (blank extract does not wipe cells)

### Fixes

- fix(dp): skip materialize when natural key values are blank

## [0.22.8] - 2026-12-17

### Fixes

- fix(ui): show Knowledge catalog Records inside the DP card
- fix(dp): create records table when production lacks relation
- fix(ui): DP cards, certify owner UX, and LLM schema field types
- fix(ui): Knowledge Settings grid minmax to prevent fold clipping
- fix(ui): Knowledge DI checkbox rows use horizontal switch layout
- fix(ui): Knowledge Settings DI grid + Graph view canvas height
- fix(ui): Knowledge editor folds closable; Settings open by default
- fix(ui): DI findings search, dedupe, and card styles

## [0.22.7] - 2026-12-17

### Fixes

- fix(dp): create records table on Schema save or Materialize when production lacks relation
- fix(ui): clearer empty-records hint (Schema → Save / Materialize; reindex needs mat:on)

## [0.22.6] - 2026-12-17

### Fixes

- fix(ui): Data Products cards + More menu styles (global finding-card)
- fix(ui): Certify explains owner_function and opens Schema/Open when missing
- fix(di): promote schema reads LLM `fields` + `number`→`numeric` types
- fix(ui): empty records hint points to Materialize now / mat:on

## [0.22.5] - 2026-12-17

### Fixes

- fix(ui): Knowledge Settings grid minmax so long model names do not clip

## [0.22.4] - 2026-12-17

### Fixes

- fix(ui): Knowledge Settings DI block full-width grid alignment
- fix(ui): Graph view Cytoscape canvas height (global CSS) + resize after fold/tab

## [0.22.3] - 2026-12-17

### Fixes

- fix(ui): Knowledge editor — all sections closable folds; only Settings starts open

## [0.22.2] - 2026-12-17

### Fixes

- fix(ui): Data Intelligence findings search, duplicate collapse, and visible finding cards
- fix(deploy): set writable HOME/XDG for pdfcpu OCR on distroless VPS api

## [0.22.1] - 2026-12-07

### Fixes

- fix(ui): keep Halt danger button readable on hover in binding-health strip
- fix(ui): hide "no dead bindings" copy when DP contract chips are present

## [0.22.0] - 2026-12-07

### Features

- feat(dp): per-data-product `consumption_policy` (`warn` default, `refuse`): catalog/record tools return `data_contract_failed` when the contract is `failed`; bind is a hard 400 under `refuse`; Prom `gratia_data_contract_refused_total{tool,status}`; mig `00130`
- feat(agents): `GET /agents/{id}/binding-health` (dead/untyped tools, bound DP contracts) + `PATCH /agents/{id}/enabled` halt/resume (audited); Console health strip with Halt
- feat(dp): `slo_summary` (freshness claim vs measured), opt-in `data_product_bind_requires_passed` setting, Console contract panel
- feat(dp): `fail_closed` materialize + `last_materialize` summary; attribute `coerce=false` keeps identifiers verbatim (leading zeros)
- feat(tools): MCP tools validate args with full JSON Schema on every entry (agent, HITL resume, sandbox, HTTP invoke); Console flags untyped MCP tools

## [0.21.1] - 2026-12-22

### Fixes

- fix(landing): close JSON-LD script tag properly in index.html

## [0.21.0] - 2026-11-29

### Features

- feat(llm): catalog type `decisions` (System-1 / OpenRouter Decisions probe)

## [0.20.8] - 2026-11-28

### Features

- feat(discover): Connections rename and Knowledge SQL ingest
- feat(di): Data Products UI, CLI/gm_* surfaces, v0.19.0
- feat(discovery): data intelligence flags, embedded graph, LLM DP propose
- feat(knowledge): unify collection editor page (UAT-001)
- feat(vault): wire consumer refs, call_http, and secrets-init
- feat(vault): add HTTP handlers, routes, and seal packages
- feat(vault): add Console UI, CLI, and platform assistant tools
- feat(gold): harden metric data products for agent catalog
- feat(jobs): LLM extract for prose/PDF data product materialize
- feat(ui): polish data product catalog UX and cover with tests
- feat: ship data product typed records (schema, DDL, API, materialize)
- feat(console): collapse Operate Eval rail into tabbed hub
- feat(console): Try/Runs advanced traces with KB and sandbox
- feat(console): retire playground; Try on agent and model
- feat(console): list KPI chips as filter stats
- feat(console): Metrics usage dashboard (dedupe vs Home)
- feat(console): section overview heroes for Operate–Product
- feat(sandbox): runtime helpers call_agent/tool/model with sb_* identity
- feat(console): agent editor sticky TOC + Try docs (v0.16.10)
- feat(console): Foundry-style Try drawer on agent editor

### Fixes

- fix(ui): load Graph panel for DI-enabled files knowledge
- fix(di): enqueue record materialize on certify and keep mat:on
- fix(ui): show certify gate failures and edit DP owner
- fix(di): allow embedded graph API and mutations on DI files KBs
- fix(di): persist LLM DP candidates with detected_by=llm
- fix(di): route DI LLM via provider upstream (direct skips Bifrost)
- fix(di): OpenRouter nested model id for Luna probe
- fix(ui): Data Products reject visibility and knowledge filter
- fix(knowledge): expose DI flags on list API
- fix(ui): Knowledge editor WordPress two-column shell
- fix(ui): Knowledge editor fold order, closed accordions, compact DI
- fix(ui): Knowledge editor Agents-like TOC and docs-first (UAT-001)
- fix(ui): login Sign in cursor is pointer, not blocked
- fix(providers): Test feedback, direct base_url, Catalog copy (UAT-004)
- fix(uat): P0/P1 Console webhooks, run budget, Trace, and Try UX
- fix(ui): clear Alpine null-draft console errors on Knowledge
- fix(deploy): mount Vault KEK on VPS compose api
- fix(vault): correct visible secrets list query ordering
- fix: close go test and race failures from quality pass
- fix(ui): share Deep Mesh brand hex in brand.css
- fix(i18n): Metrics subtitle matches usage dashboard

## [0.20.7] - 2026-11-28

### Features

- feat(discover): Connections rename and Knowledge SQL ingest
- feat(di): Data Products UI, CLI/gm_* surfaces, v0.19.0
- feat(discovery): data intelligence flags, embedded graph, LLM DP propose
- feat(knowledge): unify collection editor page (UAT-001)
- feat(vault): wire consumer refs, call_http, and secrets-init
- feat(vault): add HTTP handlers, routes, and seal packages
- feat(vault): add Console UI, CLI, and platform assistant tools
- feat(gold): harden metric data products for agent catalog
- feat(jobs): LLM extract for prose/PDF data product materialize
- feat(ui): polish data product catalog UX and cover with tests
- feat: ship data product typed records (schema, DDL, API, materialize)
- feat(console): collapse Operate Eval rail into tabbed hub
- feat(console): Try/Runs advanced traces with KB and sandbox
- feat(console): retire playground; Try on agent and model
- feat(console): list KPI chips as filter stats
- feat(console): Metrics usage dashboard (dedupe vs Home)
- feat(console): section overview heroes for Operate–Product
- feat(sandbox): runtime helpers call_agent/tool/model with sb_* identity
- feat(console): agent editor sticky TOC + Try docs (v0.16.10)
- feat(console): Foundry-style Try drawer on agent editor

### Fixes

- fix(di): enqueue record materialize on certify and keep mat:on
- fix(ui): show certify gate failures and edit DP owner
- fix(di): allow embedded graph API and mutations on DI files KBs
- fix(di): persist LLM DP candidates with detected_by=llm
- fix(di): route DI LLM via provider upstream (direct skips Bifrost)
- fix(di): OpenRouter nested model id for Luna probe
- fix(ui): Data Products reject visibility and knowledge filter
- fix(knowledge): expose DI flags on list API
- fix(ui): Knowledge editor WordPress two-column shell
- fix(ui): Knowledge editor fold order, closed accordions, compact DI
- fix(ui): Knowledge editor Agents-like TOC and docs-first (UAT-001)
- fix(ui): login Sign in cursor is pointer, not blocked
- fix(providers): Test feedback, direct base_url, Catalog copy (UAT-004)
- fix(uat): P0/P1 Console webhooks, run budget, Trace, and Try UX
- fix(ui): clear Alpine null-draft console errors on Knowledge
- fix(deploy): mount Vault KEK on VPS compose api
- fix(vault): correct visible secrets list query ordering
- fix: close go test and race failures from quality pass
- fix(ui): share Deep Mesh brand hex in brand.css
- fix(i18n): Metrics subtitle matches usage dashboard

## [0.20.6] - 2026-11-28

### Features

- feat(discover): Connections rename and Knowledge SQL ingest
- feat(di): Data Products UI, CLI/gm_* surfaces, v0.19.0
- feat(discovery): data intelligence flags, embedded graph, LLM DP propose
- feat(knowledge): unify collection editor page (UAT-001)
- feat(vault): wire consumer refs, call_http, and secrets-init
- feat(vault): add HTTP handlers, routes, and seal packages
- feat(vault): add Console UI, CLI, and platform assistant tools
- feat(gold): harden metric data products for agent catalog
- feat(jobs): LLM extract for prose/PDF data product materialize
- feat(ui): polish data product catalog UX and cover with tests
- feat: ship data product typed records (schema, DDL, API, materialize)
- feat(console): collapse Operate Eval rail into tabbed hub
- feat(console): Try/Runs advanced traces with KB and sandbox
- feat(console): retire playground; Try on agent and model
- feat(console): list KPI chips as filter stats
- feat(console): Metrics usage dashboard (dedupe vs Home)
- feat(console): section overview heroes for Operate–Product
- feat(sandbox): runtime helpers call_agent/tool/model with sb_* identity
- feat(console): agent editor sticky TOC + Try docs (v0.16.10)
- feat(console): Foundry-style Try drawer on agent editor

### Fixes

- fix(ui): show certify gate failures and edit DP owner
- fix(di): allow embedded graph API and mutations on DI files KBs
- fix(di): persist LLM DP candidates with detected_by=llm
- fix(di): route DI LLM via provider upstream (direct skips Bifrost)
- fix(di): OpenRouter nested model id for Luna probe
- fix(ui): Data Products reject visibility and knowledge filter
- fix(knowledge): expose DI flags on list API
- fix(ui): Knowledge editor WordPress two-column shell
- fix(ui): Knowledge editor fold order, closed accordions, compact DI
- fix(ui): Knowledge editor Agents-like TOC and docs-first (UAT-001)
- fix(ui): login Sign in cursor is pointer, not blocked
- fix(providers): Test feedback, direct base_url, Catalog copy (UAT-004)
- fix(uat): P0/P1 Console webhooks, run budget, Trace, and Try UX
- fix(ui): clear Alpine null-draft console errors on Knowledge
- fix(deploy): mount Vault KEK on VPS compose api
- fix(vault): correct visible secrets list query ordering
- fix: close go test and race failures from quality pass
- fix(ui): share Deep Mesh brand hex in brand.css
- fix(i18n): Metrics subtitle matches usage dashboard

## [0.20.5] - 2026-11-28

### Fixes

- fix(ui): certify gate failure toast + checklist; owner field for non-metric DPs
- fix(di): default owner_function on auto-created data products

## [0.20.4] - 2026-11-28

### Fixes

- fix(di): embedded graph read/write on DI files KBs (API + mutations)

## [0.20.3] - 2026-11-28

### Fixes

- fix(di): persist LLM DP candidates (`detected_by=llm` matches DB CHECK)

## [0.20.2] - 2026-11-28

### Fixes

- fix(di): respect provider upstream=direct (bypass Bifrost) for probe/extract/propose


## [0.20.1] - 2026-11-28

### Fixes

- fix(di): Bifrost model id for OpenRouter nested models (gpt-6-luna probe)
- fix(ui): block DI save without probe; show DI in-progress status


## [0.20.0] - 2026-11-28

### Features

- feat(discover): Connections rename; fold Data Retrievers into Knowledge SQL ingest
- feat(assistant): gm_* tools for SQL ingest pipelines (data_retrievers.*)
- feat(cli): get datasources|connections and data-retrievers|sql-ingest


## [0.19.2] - 2026-11-28

### Fixes

- fix(ui): hide Reject on production data products; normalize knowledge filter list

## [0.19.1] - 2026-11-28

### Fixes

- fix(knowledge): include DI flags on list knowledge API response

## [0.19.0] - 2026-11-28

### Features

- feat(knowledge): Data Intelligence On/Off, LLM probe gate, embedded graph self-target
- feat(data-products): LLM propose + product_key, pending fields Accept/Reject, Discover page
- feat(cli): `get data-products`, `knowledge di-run` / `rediscover-schema`
- feat(assistant): `gm_*` for data products list/get/certify/reject/pending + `gm_run_knowledge_di`

## [0.18.5] - 2026-11-27

### Fixes

- fix(ui): Knowledge editor WordPress two-column shell (Agents `g2-aedit` parity)

## [0.18.4] - 2026-11-27

### Fixes

- fix(ui): Knowledge editor fold order Settings→Documents→DI, closed by default, compact paginated findings

## [0.18.3] - 2026-11-27

### Fixes

- fix(ui): Knowledge editor Agents-like TOC, docs-first layout, hide DI on graph

## [0.18.2] - 2026-11-27

### Fixes

- fix(ui): login Sign in button uses pointer (not blocked) until submit is in flight

## [0.18.1] - 2026-11-27

### Fixes

- fix(providers): Test feedback (toast error + inline) and fallback probe model when none registered
- fix(providers): show/edit API base URL for `upstream=direct` (stored as `config.base_url`)
- fix(ui): Models Catalog tab copy clarifies provider catalog, not web search

## [0.18.0] - 2026-11-27

### Features

- feat(knowledge): unify collection edit + detail on `/admin/discover/knowledge/edit` (Agents-like)
- feat(knowledge): document size (KB) + extracted-text preview in the collection workspace

### Fixes

- fix(ui): Knowledge list name/edit/docs all open the same editor page; naming option A (Knowledge product, collection item)

## [0.17.4] - 2026-12-17

### Fixes

- fix(ui): DP cards, certify owner UX, and LLM schema field types

## [0.17.3] - 2026-11-27

### Fixes

- fix(uat): outbound webhooks Actions menu, toast feedback, and res.ok handling
- fix(guardrails): distinct max tool rounds vs LLM calls stop messages + editor hint
- fix(trace): persist and show tool latency_ms; Trace accordions; strip latency in seconds
- fix(ui): Agents/Models Try waiting, Esc, citations/activity, Channels fold, embed hide Try

## [0.17.2] - 2026-11-27

### Fixes

- fix(ui): stop Alpine null-draft Expression Errors on Knowledge and detail overlays
- fix(ui): keep Jobs/Operate overview/Sandboxes help modals inside x-data scope
- fix(ui): name cmdk and assistant file inputs; restore Users form error state

## [0.17.1] - 2026-11-27

### Features

- feat(vault): wire consumer refs, call_http, and secrets-init
- feat(vault): add HTTP handlers, routes, and seal packages
- feat(vault): add Console UI, CLI, and platform assistant tools
- feat(gold): harden metric data products for agent catalog
- feat(jobs): LLM extract for prose/PDF data product materialize
- feat(ui): polish data product catalog UX and cover with tests
- feat: ship data product typed records (schema, DDL, API, materialize)
- feat(console): collapse Operate Eval rail into tabbed hub
- feat(console): Try/Runs advanced traces with KB and sandbox
- feat(console): retire playground; Try on agent and model
- feat(console): list KPI chips as filter stats
- feat(console): Metrics usage dashboard (dedupe vs Home)
- feat(console): section overview heroes for Operate–Product
- feat(sandbox): runtime helpers call_agent/tool/model with sb_* identity
- feat(console): agent editor sticky TOC + Try docs (v0.16.10)
- feat(console): Foundry-style Try drawer on agent editor

### Fixes

- fix(deploy): mount Vault KEK on VPS compose api
- fix(vault): correct visible secrets list query ordering
- fix: close go test and race failures from quality pass
- fix(ui): share Deep Mesh brand hex in brand.css
- fix(i18n): Metrics subtitle matches usage dashboard

## [0.17.0] - 2026-11-27

### Features

- feat(vault): Secrets Vault (WSE3 + local KEK) with Console, CLI, and `gm_vault_*`
- feat(vault): consumer refs (LLM/datasource/settings/webhooks) + sandbox `call_http` injection
- feat(vault): secrets-init + VPS compose KEK mount

### Fixes

- fix(vault): visible secrets list query (no DISTINCT/ORDER BY mismatch)
- fix(deploy): mount Vault KEK on VPS compose api

## [0.15.0] - 2026-11-18

### Features

- feat(settings): configurable knowledge download cap and OCR budgets
- feat(chat): verifiable citations and message thumbs
- feat(channels): wire KPIs, gm_*, CLI, Grafana, and usage attribution
- feat(channels): agent API keys and web embed
- feat(tools): Operate invocations page and agent tool policy
- feat(agents): expose doom-loop threshold and run signal
- feat(observability): show proxy caps and load-test latency bands
- feat(load): add k6 break scripts for high VU baseline and auth paths
- feat(load): pg_stat preload, k6 100 VU and per-endpoint metrics
- feat(agentmemory): start ai-memory sidecar from settings with health probe
- feat(ui): hide Bifrost settings when direct-only upstream
- feat(llm): optional Bifrost with per-provider direct OpenRouter upstream
- feat(deploy): run the test VPS in single-container all mode
- feat(compose): add single-container api+worker profile
- feat(ui): stream agent SSE and execution steps in all chat surfaces
- feat(agents): stream localized execution steps during tool runs
- feat(rag): snapshot knowledge embeddings as Parquet
- feat(rag): isolate large knowledge collections with partial HNSW
- feat(agents): stream assistant tokens over SSE
- feat(ui): move Console from /v2 to /admin and wire landing at root
- feat(app): complete P2/P2.5 end-user chat shell and branding
- feat(compose): publish mcp-go image and seed Go/Node sandbox deploy defaults
- feat(sandbox): Docker operator for MCP runners in Compose
- feat(release): tag semver images from conventional commits
- feat(release): tag semver images from conventional commits
- feat(compose): publish Grafana at /grafana/ on the public host
- feat(compose): optional Prometheus and Grafana profile
- feat: add Caddy and public settings to the try compose file
- feat: add a single compose file for try installs
- feat: close setup after the model probe and open the assistant
- feat: refine the first-run password step and interview chat
- feat: add the first-run admin wizard
- feat: add functional-vps smoke for agents on remote hosts
- feat(seed): import datasources and provider credentials
- feat(ui): edit sponsors, access lists, identity-provider sign-in, and audit download
- feat(governance): add sponsors, resource allow lists, and OpenID login
- feat(db): add sponsor, resource access, and OpenID login tables
- feat(observability): add a Grafana table of agents to review first
- feat(ui): show audit queue, tool pause, and personal-data flags
- feat(governance): pause opted-in tool calls and refuse flagged PII
- feat(settings): add retrieval, retention, and seal status
- feat(data): seal credentials, index vectors, and purge by retention
- feat(crypto): seal secrets with a WSE2 envelope
- feat(ui): add hybrid SSO login, skip-form, and Identity admin
- feat(auth): add OIDC SSO with PKCE, JIT, and federated grants
- feat(ui): preview group permissions and hide eval writes without eval.manage
- feat(eval): UX reports and FinOps caps for eval runs
- feat(eval): judge aggregates, llm_relevance judge, and CI gates
- feat(memory): HTTP admin provisioner and k8s ai-memory chart
- feat(memory): RBAC, write budget, ops check, and sync metrics

### Fixes

- fix(graph): idempotent node upsert on concurrent mutations
- fix(rag): use collection embedding route for query-time retrieve
- fix(eval): impersonate CreatedBy for platform tools in EvalRunJob
- fix(tool-rag): mitigate large-catalog selection risks
- fix(contextpolicy): stop Spanish de/el/si flooding tool RAG top-k
- fix(db): keep reindex lock and LISTEN off pgxpool
- fix(compose): remove api/postgres CPU/RAM caps; optional rate limit off
- fix(agentmemory): steer read agents away from RAG loops
- fix(memory): allow ai-memory MCP in compose SSRF policy
- fix(jobs): skip ReconcileBifrostJob when no bifrost upstream providers
- fix(deps): bump chi, go-jose, and otel/sdk for CVE fixes
- fix(ui): hide Bifrost from footer when unused; drop v2 chips
- fix(llm): health skip Bifrost when only disabled providers use it
- fix(llm): tighten direct OpenRouter upstream after review
- fix(server): serve SPA fallback without FileServer redirect
- fix(app): SPA fallback for /app/c/ deep links and activity history
- fix(llmgateway): decode streamed tool argument fragments
- fix(agents): normalize platform tool args and expand assistant tool_core
- fix(db): renumber agent stream/steps migrations to 112/113
- fix(compose): set GOMEMLIMIT on worker too
- fix(compose): set GOMEMLIMIT on public api/worker
- fix(deploy): set GOMEMLIMIT and keep HPA off Go memory
- fix(errors): replace stringly error checks with errors.Is
- fix(scripts): use sshpass for scp in vps-compose-deploy
- fix(frontend): merge Alpine mixins without breaking getters
- fix(mcp): allow Docker sandbox runner hosts in SSRF private allowlist
- fix(sandbox): use host bundle dir for Docker MCP runners via socket
- fix(frontend): responsive end-user /app chat, login and settings
- fix(ui): responsive admin tables, forms, and dialogs on narrow viewports
- fix(ui): responsive v2 shell and /app chat on mobile viewports
- fix(release): set git identity before the annotated version tag
- fix(deps): patch compress, jsonparser, and x/image in the api image
- fix(deps): patch grpc, excelize, and go-billy flagged by Docker Scout
- fix(assistant): replace a missing chat session instead of 404ing
- fix(compose): add healthchecks, resource limits, and split networks
- fix(setup): leave wizard provider fields empty by default
- fix(compose): escape Caddy env placeholders for Compose interpolation
- fix: use light text on the dark setup screen
- fix(sonar): clear Community findings in source
- fix(deps): patch kin-openapi and x/net flagged in the api image
- fix(try): download Compose files with curl
- fix(ui): repair eval runs script and webhook help scope
- fix(ui): style injected chat markdown outside Astro scope
- fix(ui): give chat markdown tables a visible grid
- fix(ui): show provider display name and render chat tables
- fix(app): keep the user turn and wait for agents before sending
- fix(ui): separate provider label from Bifrost id and show /app replies
- fix(ui): provider edit mask, rename cascade, and /app chat errors
- fix: provider Test probe skips E2E placeholder models
- fix: seed models when the provider key is already stored
- fix(seed): fail when fixture LLMs have no provider key
- fix(jobs): cancel work when the heartbeat loses the row
- fix(auth): refuse the default root password in production
- fix(auth): harden OIDC redirects, issuers, and claims
- fix(memory): provision project scope, settings RBAC, worker port cleanup

## [0.14.2] - 2026-11-18

### Fixes

- fix(graph): idempotent node upsert on concurrent mutations

## [0.14.1] - 2026-11-18

### Fixes

- fix(rag): use collection embedding route for query-time retrieve

## [0.14.0] - 2026-11-18

### Features

- feat(settings): configurable knowledge download cap and OCR budgets

## [0.13.0] - 2026-11-17

### Features

- feat(chat): verifiable citations and message thumbs

### Fixes

- fix(eval): impersonate CreatedBy for platform tools in EvalRunJob
- fix(tool-rag): mitigate large-catalog selection risks
- fix(contextpolicy): stop Spanish de/el/si flooding tool RAG top-k

## [0.12.0] - 2026-11-17

### Features

- feat(channels): wire KPIs, gm_*, CLI, Grafana, and usage attribution

## [0.11.0] - 2026-11-17

### Features

- feat(channels): agent API keys and web embed

## [0.9.0] - 2026-11-17

### Features

- feat(agents): expose doom-loop threshold and run signal
- feat(tools): Operate tool-invocations page and per-agent tool_policy allow/deny

### Docs

- STATUS / PUBLIC_ROADMAP / TODO_DONE / GUARDRAILS: tools runtime A–C closed; HITL Operate inbox deferred

## [0.8.5] - 2026-11-16

### Fixes

- fix(db): knowledge reindex advisory lock and job `LISTEN` use dedicated `pgx.Conn` outside `pgxpool` (pool slots stay free during embed/LISTEN)

### Docs

- `OPERATIONS.md`: DB pool budget formula and session-scoped client notes; PgBouncer session-mode pointer

## [0.8.4] - 2026-10-30

### Fixes

- fix(llmgateway): decode streamed tool-call argument fragments (all tools on SSE runs)

## [0.8.3] - 2026-10-30

### Features

- feat(agents): normalize platform tool args (numeric strings, discover query aliases)
- feat(platformassist): keep gm_list_llms and gm_list_users in assistant tool_core

### Fixes

- fix(ui): label execution-step timeline as Activity in app and Playground

## [0.8.2] - 2026-10-30

### Features

- feat(ui): shared agent run SSE helper; stream tokens and execution steps in Playground, app chat, and assistant widget

## [0.8.1] - 2026-10-30

### Features

- feat(agents): stream assistant tokens over SSE (`stream_responses`)
- feat(agents): live localized execution steps during tool, delegate, and HITL runs

### Security
- **Argon2id rehash on login:** a successful login upgrades hashes below current policy (`t=2`) via compare-and-swap, without overwriting a concurrent password change; failed attempts do not rehash.
- **Tool call and LLM response validation:** arguments validated against registered JSON Schema without losing precision/keywords; extreme exponents rejected before the validator. Argument, schema, and upstream response limits (streaming and non-streaming); SSE read failures propagated. Focused tests and independent review passed; no production rollout.
- **NASA/JPL-inspired reliability audit:** first partial review of SSRF, extraction, and job leases; documents uncapped OCR image limit risk and possible duplicate effects after job reclaim. No runtime changes; scope, evidence, and tests in `docs/PLAN_NASA_POWER_OF_TEN_GRATIAMESH.md`.
- **Security waves 1–2 / W4 tranche 2 (2026-10-07; no production rollout):** tools/chat authz, JWT, XSS; PostgreSQL DSN with read-only/statement timeout and SSRF-safe dial; credentials bound to destination; Tika/configbundle/multipart and S3-key import limits; allowlist and DNS pinning for MCP/S3; DuckDB fail-closed with path jail and backend validation. Tranche 2 implemented and reviewed; residuals in `docs/PLAN_SECURITY_REMEDIATION.md` §§10–12.
- **W4 tranche 2 — limits follow-up (2026-10-07):** `storage.Store` requires `GetLimited`; S3 imports return 413 with bounded reads; DuckDB separates CSV/Parquet bootstrap with external access from query runtime, which reopens with external access off. Independent review passed; Go suite passes except two tests sensitive to shared DB state/contention (`jobs` package revalidated); targeted import/export E2E passes (2 tests). No production rollout; limited risk during allowlisted bootstrap reads.
- **MEM-0 (2026-10-07): MCP client no longer sends `X-Gratia-MCP-Key` to external
  servers.** Previously the API attached the platform secret (`GRATIA_MCP_PUBLISH_KEY`)
  to any registered MCP server and remote URL sandboxes; a third-party server could
  reuse it against sandbox runners and the snapshot endpoint. Now sent only to operator
  runners (exact form
  `http://<name>.<GRATIA_K8S_NAMESPACE>.svc[.cluster.local]:8080`), hosts in
  `GRATIA_MCP_PLATFORM_KEY_HOSTS`, or `mcp_servers.config.auth_type = "gratia_key"`;
  `none`/`bearer`/unknown block (fail-closed). MCP client **no longer follows redirects**
  (Go forwarded the header to 3xx targets, including other hosts): 3xx is an error and
  the final URL must be registered. Sanitized logs (`scheme://host`). `initialize`
  handshake cached per auth mode; external servers work without `GRATIA_MCP_PUBLISH_KEY`.
  **If you use GratiaMesh runners outside the cluster** (bare metal F2): add the host
  to `GRATIA_MCP_PLATFORM_KEY_HOSTS` (log `event=platform_key_withheld` signals this).
  Doc: `docs/SANDBOX_ADMIN.md`.

### Docs
- **NASA/JPL pilot:** documents scoped auth finding, fix, and tests; states datasource/SSRF, extraction, and jobs/retries remain unaudited and GratiaMesh is not NASA-certified.
- **NASA/JPL Power of Ten — research and plan for GratiaMesh:** separates JPL’s 10 rules, `LordMoMa/Ai_skills` 12-rule adaptation, and real NASA obligations; proposes risk-based Go application without compliance claims or implementation start.
- **PLAN_AI_MEMORY (2026-10-07):** MEM-0 marked done in `c049315e`, mitigated risks corrected, F1 still pending approval; integration not started.
- **PLAN_SECURITY_REMEDIATION (2026-10-07):** reconciled W4 state with follow-up published in `74c4d4f6` and operational residuals.
- **PLAN_SECURITY_REMEDIATION (2026-10-07):** technical implementation and tracking doc for security waves: RBAC, secrets, SSRF/datasources, XSS, webhooks, Kubernetes, dependencies, tests, rollout, rollback.
- **PLAN_AI_MEMORY v2 (2026-10-07):** persistent agent memory plan with
  `akitaonrails/ai-memory` rewritten and validated against real 2.6.0 spike
  (MCP protocol, per-project ACL, A/B isolation, team grants, claim-once messaging,
  sanitizer, latency). Fixes v1 (2.6.0 not 1.30, existing per-project ACL, 23 tools,
  overlap with graph memory). Details infra (compose `memory` profile, Helm
  `aiMemory.enabled` with `Recreate`/securityContext/NetworkPolicy/backup), code
  (`internal/agentmemory`, migs 00097–00098), threat model, phases MEM-0…MEM-7 (proposals only).
  Documented finding: MCP client sent `X-Gratia-MCP-Key` to any registered MCP server and
  did not support authenticated Streamable HTTP (401/406).

### Verified
- **Smoke reasoning effort (2026-10-05):** manual end-to-end check against OpenRouter
  (`openai/gpt-oss-20b` via Bifrost): `reasoning_effort` low vs high yield 289 vs 718
  completion tokens on identical prompt (effort reaches upstream); agent override
  (`none` over LLM `high`) triggers expected upstream 400 ("Reasoning is mandatory"),
  confirming agent > LLM precedence. Known issue: client body `reasoning` block not
  forwarded on `agent:` path (plan §3.3) — backlog item `S`.

### Added
- **Orientation cost estimator per run:** agent editor reads admin-maintained exact prices (USD per million tokens) and shows a projection only when `max_tokens_per_run` is set; does not invent prices or sync live rates. Mig. 00099.
- **Native agent run detail (R4/R9, 2026-10-11):** `/admin/operate/runs` list and per-run trace (steps/tools, knowledge hits, latency, error class) with owner access, secret redaction, storage limits · migration 00098 · run traces persisted by default; OTel span export with payloads remains opt-in.
- **Hybrid full-text search:** third PostgreSQL `tsvector` + `ts_rank_cd` branch in RRF (pgvector + pg_trgm + FTS), generated `search_vector` column and GIN index (mig. 00097). Exact ID and empty lexical branch tests.
- **Fuzzing F1–F2 (2026-10-04):** deterministic properties (`testing/quick`) + bounded Go fuzz for chat protocol sanitization, MIME routing, UTF-8/Tika extraction, job priorities. `make fuzz` needs no Postgres; `test-all` includes it. No new deps or runtime changes.
- **R3 follow-ups (2026-10-04):** differentiated error codes on execution gate (503
  `agent execution is disabled` vs `runtime configuration unavailable` on chat
  completions sync/stream, agent proxy, and /v1/responses) · pre-existing panic fix:
  nil `*BifrostChatModel` returns `ErrNoChatModel` instead of panicking when no LLM
  (`chatmodel_nil_test.go`) · audit events for `runtime_config.update` and breaker PATCH ·
  context cancellation no longer counts as breaker failure · binaries regenerated
  (`make build-binaries`).
- **R3 — execution governance (2026-10-04):** global agent kill-switch (platform toggle,
  fail-closed) + Bifrost gateway circuit breaker (open/half-open/closed with probe,
  metrics, live config from Settings). Migration 00096.
- **Bare-metal F2 ✅ (2026-10-04):** remote MCP sandboxes by URL + probe
  (`POST /api/v1/sandboxes/probe-url`, per-sandbox persisted probe, UI
  `/admin/build/sandboxes` with Reachable/Unreachable badge); k8s operator clean 501 on
  bare; no migration (reuses `internal_base_url`).
- **Bare-metal F0/F1 (P0):** self-host without k8s.
  - F0 (deps composition + dev compose) available: `deploy/bare/` —
    `make bare-compose-up` (Air + bind-mount), `bare-compose-prod` (static images),
    `bare-dev` (host), `bare-restore` (migrate from `.bare-migrate/`).
  - F1 ✅ (2026-10-04): static Linux amd64/arm64 binaries (`CGO=0`, `Go 1.26.8`) —
    `make build-binaries` → `bin/gratia-{api,worker}-linux-{amd64,arm64}` with
    version/commit/date; install docs in `docs/RELEASE_BINARIES.md` (compose deps +
    systemd). Smoke `/health` 200 verified.
  - F2 ✅ (2026-10-04): remote MCP sandboxes by URL + probe — editable
    `internal_base_url` in admin, `POST /api/v1/sandboxes/probe-url` (MCP initialize,
    no persist) and `POST /api/v1/sandboxes/{id}/probe` (persists reachable/unreachable +
    latency + time in `config.probe`); UI URL field, Probe button, per-sandbox badge;
    anonymous probe without shared MCP secret (auth-required URLs not probeable); k8s
    operator noop without k8s. Docs: [`SANDBOX_ADMIN.md`](docs/SANDBOX_ADMIN.md) §Remote sandboxes.

### Fixed
- **Reasoning body passthrough on agents:** explicit client `reasoning` overrides agent/LLM config; if omitted, agent > LLM precedence. Streaming and non-streaming; focused Go tests verified.
- `deploy/k3s-dev/install.sh`: correct `INSTALL_K3S_EXEC`/`INSTALL_K3S_VERSION` export
  (broke with `set -u`) and replace removed `--no-deploy` (k3s ≥ 1.33) with `--disable`.
- `deploy/bare/postgres/init/`: directory permissions (755/644) so PostgreSQL container
  can read init scripts on bind-mount.

### Changed
- `.gitignore`: ignores `.bare-migrate/` (local config export bundle).

## [0.8.0] - 2026-10-28

### Features

- feat(rag): snapshot knowledge embeddings as Parquet
- feat(rag): isolate large knowledge collections with partial HNSW
- feat(ui): move Console from /v2 to /admin and wire landing at root
- feat(app): complete P2/P2.5 end-user chat shell and branding
- feat(compose): publish mcp-go image and seed Go/Node sandbox deploy defaults
- feat(sandbox): Docker operator for MCP runners in Compose
- feat(release): tag semver images from conventional commits
- feat(release): tag semver images from conventional commits
- feat(compose): publish Grafana at /grafana/ on the public host
- feat(compose): optional Prometheus and Grafana profile
- feat: add Caddy and public settings to the try compose file
- feat: add a single compose file for try installs
- feat: close setup after the model probe and open the assistant
- feat: refine the first-run password step and interview chat
- feat: add the first-run admin wizard
- feat: add functional-vps smoke for agents on remote hosts
- feat(seed): import datasources and provider credentials
- feat(ui): edit sponsors, access lists, identity-provider sign-in, and audit download
- feat(governance): add sponsors, resource allow lists, and OpenID login
- feat(db): add sponsor, resource access, and OpenID login tables
- feat(observability): add a Grafana table of agents to review first
- feat(ui): show audit queue, tool pause, and personal-data flags
- feat(governance): pause opted-in tool calls and refuse flagged PII
- feat(settings): add retrieval, retention, and seal status
- feat(data): seal credentials, index vectors, and purge by retention
- feat(crypto): seal secrets with a WSE2 envelope
- feat(ui): add hybrid SSO login, skip-form, and Identity admin
- feat(auth): add OIDC SSO with PKCE, JIT, and federated grants
- feat(ui): preview group permissions and hide eval writes without eval.manage
- feat(eval): UX reports and FinOps caps for eval runs
- feat(eval): judge aggregates, llm_relevance judge, and CI gates
- feat(memory): HTTP admin provisioner and k8s ai-memory chart
- feat(memory): RBAC, write budget, ops check, and sync metrics
- feat(finops): estimate agent run costs
- feat(operate): add native agent run detail
- feat(retrieval): add full-text RRF branch
- feat(runtime): differentiated execution-gate errors + nil chat model guard
- feat(runtime): execution kill-switch (app_settings) + bifrost circuit breaker (R3)
- feat(sandboxes): add remote URL probe for bare deploy
- feat(bare): add build-binaries target (static linux amd64/arm64)
- feat(landing): add GratiaMesh product landing page for GitHub Pages
- feat(llm): centralize API keys on providers, drop per-model keys
- feat(agents): version config with draft/publish and eval stamping
- feat(agents): collapse Behavior, Knowledge and Tools cards in agent editor

### Fixes

- fix(compose): set GOMEMLIMIT on worker too
- fix(compose): set GOMEMLIMIT on public api/worker
- fix(deploy): set GOMEMLIMIT and keep HPA off Go memory
- fix(errors): replace stringly error checks with errors.Is
- fix(scripts): use sshpass for scp in vps-compose-deploy
- fix(frontend): merge Alpine mixins without breaking getters
- fix(mcp): allow Docker sandbox runner hosts in SSRF private allowlist
- fix(sandbox): use host bundle dir for Docker MCP runners via socket
- fix(frontend): responsive end-user /app chat, login and settings
- fix(ui): responsive admin tables, forms, and dialogs on narrow viewports
- fix(ui): responsive v2 shell and /app chat on mobile viewports
- fix(release): set git identity before the annotated version tag
- fix(deps): patch compress, jsonparser, and x/image in the api image
- fix(deps): patch grpc, excelize, and go-billy flagged by Docker Scout
- fix(assistant): replace a missing chat session instead of 404ing
- fix(compose): add healthchecks, resource limits, and split networks
- fix(setup): leave wizard provider fields empty by default
- fix(compose): escape Caddy env placeholders for Compose interpolation
- fix: use light text on the dark setup screen
- fix(sonar): clear Community findings in source
- fix(deps): patch kin-openapi and x/net flagged in the api image
- fix(try): download Compose files with curl
- fix(ui): repair eval runs script and webhook help scope
- fix(ui): style injected chat markdown outside Astro scope
- fix(ui): give chat markdown tables a visible grid
- fix(ui): show provider display name and render chat tables
- fix(app): keep the user turn and wait for agents before sending
- fix(ui): separate provider label from Bifrost id and show /app replies
- fix(ui): provider edit mask, rename cascade, and /app chat errors
- fix: provider Test probe skips E2E placeholder models
- fix: seed models when the provider key is already stored
- fix(seed): fail when fixture LLMs have no provider key
- fix(jobs): cancel work when the heartbeat loses the row
- fix(auth): refuse the default root password in production
- fix(auth): harden OIDC redirects, issuers, and claims
- fix(memory): provision project scope, settings RBAC, worker port cleanup
- fix(security): validate and bound agent tool calls
- fix(agents): bound tool schema validation and streams
- fix(auth): rehash legacy Argon2id passwords
- fix(agents): validate tool arguments before execution
- fix(chat): honor request reasoning for agent runs
- fix(security): bound config imports and isolate DuckDB bootstrap
- fix(tools/mcp): stop leaking X-Gratia-MCP-Key to external MCP servers (MEM-0)
- fix(k3s-dev): install.sh — export INSTALL_K3S vars and use --disable (k3s >=1.33 removed --no-deploy); ignore .bare-migrate/
- fix(assistant): allow agent introspection and recover unknown tool calls

## [0.7.1] - 2026-10-26

### Fixes

- fix(deploy): set GOMEMLIMIT and keep HPA off Go memory
- fix(errors): replace stringly error checks with errors.Is
- fix(scripts): use sshpass for scp in vps-compose-deploy

## [0.7.0] - 2026-10-25

### Features

- feat(ui): move Console from /v2 to /admin and wire landing at root

### Fixes

- fix(frontend): merge Alpine mixins without breaking getters

## [0.6.1] - 2026-10-25

### Changed

- **Console admin UI** moved from `/v2/*` to **`/admin/*`** (pages, embed, OIDC allowlist, alert links). Legacy `/v2/*` and flat paths redirect to `/admin/*`.
- **Public site:** `gratiamesh.com/` serves marketing `landing/` via Caddy; **Live demo** → `/admin/login` (Compose and bare `Caddyfile.public`).
- Docs and Playwright console E2E updated for `/admin` URLs.

## [0.6.0] - 2026-10-25

### Features

- feat(app): complete P2/P2.5 end-user chat shell and branding

## [0.5.0] - 2026-10-25

### Features

- feat(compose): publish mcp-go image and seed Go/Node sandbox deploy defaults

## [0.4.2] - 2026-10-25

### Fixes

- fix(mcp): allow Docker sandbox runner hosts in SSRF private allowlist

## [0.4.1] - 2026-10-25

### Fixes

- fix(sandbox): use host bundle dir for Docker MCP runners via socket

## [0.4.0] - 2026-10-24

### Features

- feat(sandbox): Docker operator for MCP runners in Compose

## [0.3.2] - 2026-10-24

### Fixes

- fix(frontend): responsive end-user /app chat, login and settings
- fix(ui): responsive admin tables, forms, and dialogs on narrow viewports

## [0.3.1] - 2026-10-24

### Fixes

- fix(ui): responsive v2 shell and /app chat on mobile viewports

## [0.3.0] - 2026-10-22

### Features

- feat(compose): publish Grafana at /grafana/ on the public host
- feat(compose): optional Prometheus and Grafana profile
- feat: add Caddy and public settings to the try compose file
- feat: add a single compose file for try installs

### Fixes

- fix(compose): add healthchecks, resource limits, and split networks
- fix(setup): leave wizard provider fields empty by default
- fix(compose): escape Caddy env placeholders for Compose interpolation

## [0.2.0] - 2026-09

Detailed state: see STATUS.md.
Earlier historical versions are not documented in this file (see git history).

### Changed (F1 QA fixes — 2026-10-04)
- `make build-binaries`: also injects `Commit` and `BuildDate` in ldflags
  (`/api/v1/version` no longer reports them as "unknown").
- `docs/RELEASE_BINARIES.md`: documents required `JWT_SECRET` and `PORT` (integer,
  no colon) in minimal env and systemd example.
