## [0.55.2] - 2026-12-30

### Security
- **Protected migration history:** The optional PostgreSQL role bootstrap script now removes `gratia_bifrost`'s access to the `public.goose_db_version` migration table and its sequence. Installations using separate database roles should rerun the script; on a fresh installation, rerun it after the first migration.

## [0.55.1] - 2026-12-30

### Fixed
- **Dedicated Bifrost database role on legacy installations:** The optional PostgreSQL role bootstrap script now grants `gratia_bifrost` access to existing and future tables and sequences in the `public` schema, where older installations store Bifrost configuration. Fixed shell escaping that prevented the script from running. Installations using the single default database user need no changes.

## [0.55.0] - 2026-12-30

### Added
- **Local Tesseract OCR in worker with rule validation:** The worker image now includes `tesseract-ocr` (`spa` and `eng`) with `OMP_THREAD_LIMIT=1`, grayscale PGM rasterization (`pdftoppm -gray`) at 150 DPI, a worker-wide single-page OCR semaphore, and the existing 16-page cap. Scanned PDFs and standalone images run local Tesseract first and fall back per page to the vision LLM only when mean confidence or deterministic content rules fail (low character count, high garbage ratio, missing financial amounts on invoices, or corrupt IBAN/NIF/CIF/DNI). Added the OCR engine mode setting (`tesseract_then_vision` default, `tesseract_only`, `vision_only`) in Settings -> Document extraction. The API image does not include Tesseract.
- **Optional least-privilege PostgreSQL roles per process:** Added `MIGRATE_DATABASE_URL` support in Goose migrations, `deploy/compose/postgres/bootstrap-roles.sh`, backward-compatible per-process overrides in `deploy/compose/docker-compose.yml` (`API_DATABASE_URL`, `WORKER_DATABASE_URL`, `BIFROST_DB_USER`, `BIFROST_DB_PASSWORD`), and `docs/DATABASE_ROLES.md`. Single-user deployments continue working unchanged.
- **Update runbook and Dependabot automation:** Added `docs/UPDATING.md` (pre-flight, backup, pull, migrations, verification, rollback) and weekly `.github/dependabot.yml` updates for Go modules, frontend npm packages, and Docker.
- **Encryption at rest and backup guidance:** Expanded `docs/BACKUP_POLICY.md` to document host/volume encryption, encrypted off-host backups, operator responsibility, and optional SeaweedFS S3 Server-Side Encryption (SSE, off by default).

### Changed
- **Literal vision OCR prompt:** Updated the default vision OCR fallback prompt to request literal verbatim transcription of text, numbers, amounts, tables, dates, and identifiers instead of general visual descriptions.
## [0.54.0] - 2026-12-30

### Features

- feat(compliance): EU medium-priority controls (AI notices, self-hosted assets, regions, ZDR/PII masking, LLM call audit, untrusted RAG, GDPR export)

## [0.54.0] - 2026-12-30

### Added
- **AI transparency notices & content marking:** Added visible "You are talking to an AI assistant" notices and subtle "AI-generated" message labels in `/app` chat and the embeddable `/embed` widget, plus `X-Gratia-AI-Generated: true` headers on chat responses and AI-generated notices in user data exports.
- **Provider & model region routing:** Added an optional nullable `region` field on LLM providers (no default value), inherited by models with optional per-model override. Model pools, the `auto` selector, embeddings, OCR, and entity extraction enforce region routing when pool `allowed_regions` or instance `allowed_llm_regions` is configured; behavior is unchanged when unconfigured.
- **Provider/model compliance flags & reversible PII/secrets masking:** Added declarative `zdr` (Zero Data Retention) and `no_training` flags on providers and models (shown in Admin -> Models -> Providers), plus optional per-provider/model reversible PII & secrets masking (`mask_pii`, off by default) that redacts emails, phones, DNI/NIE, IBANs, Luhn-valid payment cards, and API keys/passwords in RAM before upstream calls and rehydrates responses (including streaming SSE and tool calls).
- **Admin-only LLM destination audit:** Every upstream LLM call (chat, streaming, pools, embeddings) now records an admin-only `llm.call` event in `audit_events` with exact provider, sent model, and upstream response model (never prompt text and never shown to end users), and attaches upstream provider/model metadata to `usage_log`.
- **Per-user GDPR data export (JSON & CSV):** Added self-service export (`GET /api/v1/users/me/data-export?format=json|csv`, exposed in `/app/settings`) and admin export (`GET /api/v1/users/{id}/data-export?format=json|csv`, exposed in Admin -> Users). My Documents (`knowledge_personal`) metadata is included only for the owner and strictly excluded when an admin exports another user.

### Security
- **Untrusted RAG context framing:** Wrapped pre-injected and `search_knowledge` retrieved RAG chunks in explicit `[untrusted_rag_context]...[/untrusted_rag_context]` delimiters with embedded-tag escaping and a clear data-not-instructions directive.
- **Self-hosted fonts and Alpine.js:** Bundled Inter, IBM Plex Sans, and IBM Plex Mono `.woff2` fonts and Alpine.js locally so the console, `/app`, and `/embed` make zero browser requests to Google Fonts or jsDelivr.

### Migrations
- `00148_llm_region_compliance.sql`

## [0.53.1] - 2026-12-30

### Fixed
- **Login audit recording:** Moved the deferred `auth.login.succeeded` / `auth.login.failed` audit block from `RegisterHandler` to `LoginHandler` so production logins are properly recorded in `gratia.audit_events`.

## [0.53.0] - 2026-12-30

### Security
- **No hidden fallback or default models:** Removed implicit fallback models across entity extraction, document ingestion, embeddings, and upstream routing. Unconfigured jobs and routes now fail clearly instead of silently calling external defaults.
- **Deny-by-default ACL on shared resources:** Shared collections, agents, data products, and connections with no ACL entries are no longer open by default; owners and admins retain access while migration `00145` backfills the `all-users` group on legacy shared resources so existing users keep access.
- **Restricted audit visibility & opt-in audit webhooks:** Migration `00146` removes `audit.read` from `analyst` and `readonly` roles so only admins can read audit logs. Outbound webhooks now deliver `audit.recorded` only to subscriptions that explicitly opt in.
- **Hash-chained append-only audit log:** Migration `00147` adds a SHA-256 hash chain (`seq`, `prev_hash`, `hash`) with append-only database triggers and retention anchor records, plus the `gratia audit-verify` CLI command to verify chain integrity.
- **Expanded security audit events:** Added audit recording for login outcomes, document downloads and previews (shared Knowledge and My Documents), and chat answers (SHA-256 digest and cited document/chunk IDs only, no free-text PII).

### Changed
- Removed internal planning and research notes from the public repository documentation so published docs stay focused on users and operators.

### Migrations
- `00145_resource_acl_deny_default_backfill.sql`
- `00146_audit_read_restrict.sql`
- `00147_audit_events_hash_chain.sql`

## [0.52.5] - 2026-12-30

### Security
- **My Documents strict owner isolation:** Personal collections (`knowledge_personal`) are now visible only to their owner across listing, search, download, and preview, including against `admin` and `root` roles.

## [0.52.4] - 2026-12-30

### Security
- **Cascade-delete chunks with documents:** Migration `00143` changes `knowledge_chunks.document_id` to `ON DELETE CASCADE` so deleted document fragments and embeddings are removed immediately instead of remaining searchable until reindexing.
- **Personal collection isolation:** Migration `00144` marks My Documents collections in `knowledge_personal` to prevent cross-user exposure.

## [0.52.3] - 2026-12-30

### Fixed
- **Bifrost reconciliation:** Skip LLMs without a configured provider and tolerate providers that already exist in Bifrost.

## [0.52.2] - 2026-12-30

### Fixed
- **Chat uploads & scanned PDFs:** Archive chat file uploads to My Documents and read scanned PDFs via OCR.

## [0.52.1] - 2026-12-30

### Fixed
- **My Documents embeddings:** Use the configured default embedding model when creating My Documents collections.

## [0.52.0] - 2026-12-30

### Added
- **Async run polling & owner HITL approvals:** Added async agent run polling in `/app`, Spanish owner HITL approval prompts, and compatible extra-knowledge filtering for My Documents.

## [0.51.0] - 2026-12-30

### Added
- **Data product & chat improvements:** Added system data product tools, column lifecycle management, mandatory HITL for destructive writes, My Documents archival, and `/app` chat threads with attachment preview.

## [0.50.0] - 2026-12-29

### Added
- **Autonomous agent data products & durable uploads:** Added autonomous agent data products, durable S3 attachment archival, chat PDF text extraction, and write HITL classification.

## [0.49.0] - 2026-12-29

### Added
- **Agent Workspace Sandboxes (Phase 3):** Added gVisor runtime support, custom image templates, scheduled agent routines, and a Vault-backed git proxy.

## [0.48.0] - 2026-12-29

### Added
- **Model Router (Phase 2):** Added the `auto` routing strategy with a System-1 selector model.

## [0.47.1] - 2026-12-29

### Fixed
- **LLM deletion:** Clean up playground sessions when deleting an LLM.

## [0.47.0] - 2026-12-29

### Added
- **Eval review workflow:** Added a case-to-dataset review flow from failed eval runs and negative chat feedback.

### Security
- **PII masking under `pii_policy=deny`:** Mask PII in document search and record tools when an agent sets `pii_policy=deny`.
- **Dependency update:** Bumped `spdystream` to v0.5.1 (CVE-2026-35469).

### Fixed
- Validate agent bindings, output schema, and sandbox config before persisting `PUT /agents`.

## [0.46.3] - 2026-12-29

### Fixed
- Announce tabular and document kinds in `list_certified_objects`.

## [0.46.2] - 2026-12-29

### Fixed
- List available columns when SQL queries reference unknown columns or tables.

## [0.46.1] - 2026-12-29

### Fixed
- Resolve bound data product names without discovery suffixes.

## [0.46.0] - 2026-12-29

### Added
- **Evaluations:** Persist per-case evidence, add `tool` and `not_contains` judges, and show case diffs in compare and prompt-improve views.

## [0.45.1] - 2026-12-29

### Fixed
- Restore persistent sandbox workspaces on new sessions, avoid orphan agents on rejected creation, and honor `graph_write_enabled` on knowledge creation.

## [0.45.0] - 2026-12-29

### Added
- **Ontology & feedback:** Enforce graph entity types, document `mutate_graph`, and add catalog gaps and negative feedback views.

## [0.44.0] - 2026-12-29

### Added
- **Agent Workspace Sandboxes (Persistent & FinOps):** Added optional per-user persistent workspace snapshots, quotas, cgroup usage cost tracking, and a FinOps view.

## [0.43.0] - 2026-12-29

### Security
- **Agent Workspace Sandboxes (Egress & Isolation):** Added an egress allowlist proxy and blocked context leaks between sessions.

## [0.42.1] - 2026-12-29

### Fixed
- Restore tool context when resuming HITL-approved sandbox tool executions.

## [0.42.0] - 2026-12-29

### Security
- **Agent Workspace Sandboxes:** Excluded private Knowledge, Data Products, and My Documents sources from internet-enabled sandbox sessions, and added the `make sandbox-doctor` security verification script.

## [0.41.0] - 2026-12-29

### Changed
- **Agent Workspace Sandboxes (Simplified Phase 2):** Unified sandbox images into a single minimal Python/Bash/Git/curl image (`gratiamesh-agent-sandbox`), added a global admin internet toggle with per-agent opt-in, isolated internet egress bridge and firewall script, and HITL approval for package/network commands.

## [0.40.2] - 2026-12-28

### Fixed
- Preserve trace tools across HITL pauses and resumptions

## [0.40.1] - 2026-12-28

### Fixed
- Normalize tool paths and preserve execution results (v0.40.1)

## [0.40.0] - 2026-12-28

### Added
- Implement Phase 1 MVP Linux workspace sandboxes (v0.40.0)

## [0.39.2] - 2026-12-28

### Fixed
- Explain guardrail stops and allow conversational replies (v0.39.2)

## [0.39.1] - 2026-12-27

### Fixed
- Restore pool modal and fix streaming usage logging and model rewriting (v0.39.1)

## [0.39.0] - 2026-12-27

### Added
- Implement Phase 1 virtual Model Pools with per-member reasoning_effort, FinOps, OCR/ingestion, CLI, UI & configbundle (v0.39.0)

## [0.38.1] - 2026-12-26

### Security
- Redact *_enc secrets in app_settings export and preserve target memory_config token on import

## [0.38.0] - 2026-12-26

### Added
- Expand import/export coverage, fix Dependabot & UI/SEO (v0.37.0)

## [0.37.0] - 2026-12-26

### Security
- Record usage costs and add audited cross-user run traces

## [0.36.0] - 2026-12-26

### Added
- Add hybrid SQL and Knowledge search (v0.36.0)

## [0.35.0] - 2026-12-26

### Added
- Add Data Product Connect tab and Identity connection management (v0.34.1)

## [0.34.0] - 2026-12-26

### Added
- Governed DP CRUD API, PG18 keyset/indexes, OAuth2+PKCE IdP, CORS & MCP server

### Changed
- Keep GitHub Private Vulnerability Reporting as sole contact
- Update SECURITY.md reporting channels, supported versions and verified controls

## [0.33.2] - 2026-12-26

### Fixed
- Quote default test-query preview identifiers with backticks

## [0.33.1] - 2026-12-26

### Security
- Keep hostname for SSRF dialer and scope discover DP modal (v0.33.1)

## [0.33.0] - 2026-12-26

### Added
- Unified SQL Data Products (Mode A), Direct SQL Connections (Mode B), traces, limits, CLI, skill & retire data_agents (v0.33.0)

## [0.32.1] - 2026-12-25

### Fixed
- Progress narration defaults, style persistence, truncation, and Try rendering (v0.32.1)

## [0.32.0] - 2026-12-25

### Added
- Add configurable conversational progress narration (v0.32.0)

## [0.31.1] - 2026-12-25

### Changed
- Update gratia-operate skill, README, changelog, CLI docs and landing for 0.31.0

### Fixed
- Residual admin mobile fixes and gratia-assistant defaults

## [0.31.0] - 2026-12-25

### Added
- Custom schema-first and multi-KB data products (phases 0-3)

### Changed
- Refresh embedded web dist for multi-KB DP and admin responsive UI

### Fixed
- Fix responsive layout across admin console views

## [0.30.0] - 2026-12-25

### Security
- Add data product PII and RLS policy tools

## [0.29.0] - 2026-12-25

### Added
- Add full glossary CRUD and platform assistant tools

## [0.28.2] - 2026-12-25

### Changed
- Reorder CHANGELOG.md sections by descending version

### Fixed
- Neutral synthesis hints against content_filter and fix data-agents LLM list route

## [0.28.1] - 2026-12-25

### Fixed
- Neutralize jailbreak phrasing on judge content_filter retry and stop search_knowledge loops

## [0.28.0] - 2026-12-25

### Added
- Pass tool execution trace to LLM judge, handle content_filter retries, and harden SQLi refusals

## [0.27.1] - 2026-12-25

### Fixed
- Harden red-team guardrails, empty-lookup synthesis, and content-filter handling

## [0.27.0] - 2026-12-24

### Security
- Data-level RBAC v2 (DP RLS, PII masking, knowledge doc ACL, UI & CLI)
- Add data-product records, ACL and eval run-as-user commands

## [0.26.0] - 2026-12-24

### Added
- UX Phase D (fast sandboxes load, tools filters/pagination, agent-eval bridge)

## [0.25.0] - 2026-12-24

### Security
- Close UX Phases A/B leftovers and add RBAC V1 UI

## [0.24.0] - 2026-12-24

### Security
- Data-level RBAC v1 (fail-closed ACL, DP read/write, async/graph propagation, eval run_as_user_id)

## [0.23.0] - 2026-12-24

### Added
- Richer record tools for agents (filters, search, total, aggregate, read-only default)

## [0.22.2] - 2026-12-24

### Fixed
- Resolve runtime errors, polish UI defects and redesign Eval run results workspace

## [0.22.1] - 2026-12-22

### Security
- Bump mapstructure/v2 in cli and override css-what in frontend

## [0.22.0] - 2026-12-22

### Added
- Upgrade Astro to 7.x and refresh embedded web dist

### Security
- Bump golang.org/x/net and Go toolchain for security checks
- Patch frontend build dependencies and refresh embedded web dist

## [0.21.1] - 2026-12-22

### Changed
- Bump github.com/go-chi/chi/v5 (#32)
- Expand capabilities, governance, and FAQ; compact quickstart; round Grati images
- Remove live demo links, refresh hero/quickstart/skill, add image lightbox
- Refresh copy, use cases, structure, i18n, and SEO for v0.21
- Update THREAT_MODEL for optional Bifrost and MCP sandboxes
- Add real-world use cases section to README
- Sharpen README opening value proposition
- Fix broken markdown links, refresh PUBLIC_ROADMAP, and remove stale internal references
- Remove maintainer-only help and include references
- Add README explaining runner layout
- Remove openspec and root leftover scripts, polish enterprise presets README
- Remove remaining local demo references from tests, i18n, and docs
- Remove obsolete Demo Tourism entries from dev-baseline seed
- Archive outdated RAG, M365, and UI manual test docs
- Archive internal plans/docs and remove obsolete migration/config files
- Remove internal docs, Ponytail scripts, and refresh AGENTS.md
- Add Grati header, ethos, and Why GratiaMesh section
- Refresh README, English architecture diagram, and public docs
- Prepare repository for public release

### Fixed
- Close JSON-LD script tag properly in index.html

## [0.21.0] - 2026-12-18

### Added
- Rate-limit valid sessions and document technical defense

### Fixed
- Share sync enqueue and defer azure/sftp reindex

### Security
- Use the proxy hop for rate-limit client IP

## [0.20.0] - 2026-12-18

### Added
- Ship gratia-operate for external agents

### Fixed
- Restore VERSION to 0.23.1 after bot downgrade

## [0.19.1] - 2026-12-17

### Fixed
- Allow parallel extract/discover via max_running=2

## [0.19.0] - 2026-12-17

### Added
- Resilient LLM quota handling without dual queues

## [0.18.2] - 2026-12-17

### Fixed
- Ground citations on tool result text
- Accept memory/MCP tools for require_rag_citation

## [0.18.1] - 2026-12-17

### Fixed
- Honor write access in EnrichSystemPrompt

## [0.18.0] - 2026-12-17

### Added
- Natural key merge for materialize records

### Fixed
- Show Knowledge catalog Records inside the DP card
- Create records table when production lacks relation

## [0.17.4] - 2026-12-17

### Fixed
- DP cards, certify owner UX, and LLM schema field types

## [0.17.3] - 2026-12-17

### Fixed
- Knowledge Settings grid minmax to prevent fold clipping
- Knowledge DI checkbox rows use horizontal switch layout
- Knowledge Settings DI grid + Graph view canvas height
- Knowledge editor folds closable; Settings open by default

## [0.17.2] - 2026-12-17

### Changed
- Add UC-08 Strata full VPS runbook (load before agent)
- UC-08 Strata lab + UC-09 Meridian SQL + deferred UC-10/11
- Define UC-08 Governed Support Hub for platform validation
- Gitignore GratiaFactory evolve/ tree
- Add executive verdict to Opik gaps report
- Dedupe Opik gap link in docs index
- Opik vs GratiaMesh gaps (README format + eval)

### Fixed
- DI findings search, dedupe, and card styles

## [0.17.1] - 2026-12-07

### Fixed
- Keep Halt button readable on binding-health hover

## [0.17.0] - 2026-12-07

### Added
- Contract panel, binding-health strip and bind gate setting
- Enforce data contract at the agent boundary
- Add decisions catalog type with OpenRouter probe
- Connections rename and Knowledge SQL ingest
- Data Products UI, CLI/gm_* surfaces, v0.19.0
- Data intelligence flags, embedded graph, LLM DP propose
- Unify collection editor page (UAT-001)
- Wire consumer refs, call_http, and secrets-init
- Add HTTP handlers, routes, and seal packages
- Add Console UI, CLI, and platform assistant tools
- Harden metric data products for agent catalog
- LLM extract for prose/PDF data product materialize
- Polish data product catalog UX and cover with tests
- Ship data product typed records (schema, DDL, API, materialize)
- Collapse Operate Eval rail into tabbed hub
- Try/Runs advanced traces with KB and sandbox
- Retire playground; Try on agent and model
- List KPI chips as filter stats
- Metrics usage dashboard (dedupe vs Home)
- Section overview heroes for Operate–Product
- Runtime helpers call_agent/tool/model with sb_* identity
- Agent editor sticky TOC + Try docs (v0.16.10)
- Foundry-style Try drawer on agent editor

### Changed
- Plan data-product gap closure for agents
- Lock Jev via OpenRouter as decision catalog like embed
- Prefer OpenRouter Decisions API for 4GiB VPS spike
- Plan decision tiers with Laya System-1 sidecar
- Validate DI+DP plan — security, UX, paused migrate
- DI+DP plan — complexity, risks, tests, KB reapply
- Plan Data Intelligence + source-agnostic DP candidates
- Mark UAT-002 as research; clarify remaining bug vs feature
- Drop UAT-001 from remaining summary after v0.18.0
- Plain-language summary of done vs remaining UAT
- Hub worker publish is from VPS (vps-hub-push-worker)
- Move secrets/KMS plan to private; drop OpenBao
- Plan Vault KV + Go CDK KMS for MCP sandboxes
- Plan harden metric data products (Gold)
- Extend UAT-011 with overlap flow control
- Append agent scheduled-loop UAT need (UAT-011)
- Append model/agent-router UAT need (UAT-010)
- Append Blue/Red Agent UAT need (UAT-009)
- Style: gofmt gratia-backend (208 files)
- Append outbound webhooks Actions UAT notes (UAT-008)
- Append max-steps vs tool-rounds UAT notes (UAT-007)
- Append Try Trace/activity/citations UAT notes (UAT-006)
- Append Agents Try/Channels UAT notes (UAT-005)
- Append Models Try and Providers UAT fix notes
- Add living UAT fix notes for Knowledge and Discover
- Close DP records grill; lock glossary in_review publish (G1)
- Lock D3 copy suggested fields into draft attribute_schema
- Lock D1 PDF/prose DP candidates via LLM under standard/deep
- Lock rematerialize skip for API-overridden DP fields
- Lock knowledge↔DP materialize-on-reindex binding model
- Lock DP field evolution as hard DROP only in v1
- Lock float Console money warning for DP fields
- Lock DP records multi-tenant as single schema + RLS later
- Lock DP records scale ladder (flat v1, BRIN then partition)
- Defer cross-DP record FKs to post-v1
- Lock agent DP record writes with soft delete
- Note source_missing in DP system columns list
- Lock DP record soft-orphan on document delete
- Lock DP record upsert key natural_key or doc:index
- Lock DP extract cardinality 0..N cap 50 per doc
- Lock DP extract B + field description/extract_hint
- Allow DP record field DROP with destructive UI confirm
- DP records additive ALTER evolution; float and int/bigint
- Lock DP records to 32 fields and batched version migrate
- Plan data product records with typed physical tables
- Sandbox meta and logs in Try/Runs Details
- Enrich traces plan with graph and KB snippets
- Lock Try/Runs traces plan without TTFT
- Lock grilled playground→Try decisions
- Plan playground only on agent and model
- Plan agent editor jump-nav UX (punto 1)

### Fixed
- Render Data Product schema and records as tables
- Load Graph panel for DI-enabled files knowledge
- Enqueue record materialize on certify and keep mat:on
- Show certify gate failures and edit DP owner
- Allow embedded graph API and mutations on DI files KBs
- Persist LLM DP candidates with detected_by=llm
- Route DI LLM via provider upstream (direct skips Bifrost)
- OpenRouter nested model id for Luna probe
- Data Products reject visibility and knowledge filter
- Expose DI flags on list API
- Knowledge editor WordPress two-column shell
- Knowledge editor fold order, closed accordions, compact DI
- Knowledge editor Agents-like TOC and docs-first (UAT-001)
- Login Sign in cursor is pointer, not blocked
- Test feedback, direct base_url, Catalog copy (UAT-004)
- P0/P1 Console webhooks, run budget, Trace, and Try UX
- Clear Alpine null-draft console errors on Knowledge
- Correct visible secrets list query ordering
- Close go test and race failures from quality pass
- Share Deep Mesh brand hex in brand.css
- Metrics subtitle matches usage dashboard

### Security
- Lock DP records RBAC and upsert-on-reindex policy

## [0.16.9] - 2026-11-21

### Added
- SFTP ingest with remote/mirror hybrid (G11)
- Unify admin UX shell, light Deep Mesh theme
- Azure Foundry first-run wizard + CLI llm test
- Azure Blob sync, AI Search remote RAG, and Azure LLM console

### Changed
- Add Console UX/UI unification analysis plan
- Add Azure knowledge plan and schema migration 00124

## [0.16.5] - 2026-11-20

### Added
- G7 soft literal quote verification

## [0.16.4] - 2026-11-20

### Added
- Durable park+resume tool approvals (G2)

## [0.16.3] - 2026-11-20

### Added
- Add governed web_search (Tavily/Brave/Serper)

## [0.16.2] - 2026-11-20

### Added
- Enrich run traces with citations and pins

## [0.16.1] - 2026-11-20

### Added
- Post-validate final answers with output_schema

## [0.16.0] - 2026-11-20

### Added
- Document IM bridge via ch_* API keys

### Changed
- Plan data-agent text-to-SQL vertical slice
- Record gratia gratitude and learn-it-all ethos
- Remove unused Portuguese security-audit PDF generator
- Clear last Spanish leftovers in OWL and enterprise preset
- English for Dify vs GratiaMesh comparative analysis
- English for vector index Lance vs DuckDB analysis
- English polish for STATUS, DuckDB, and markdown memory
- English for RAG, UAT, brand, M365, and TODO archive
- Polish CONTRIBUTING and OPERATIONS English
- English for STATUS, deploy, ops, and platform assistant
- English for strategy, contributing, sandboxes, and POC plan
- Finish English pass on AGENTS, changelog, and clean guides
- Translate maintainer plans and public guides to English

### Security
- English for release, RBAC, roadmap, and product notes

## [0.15.1] - 2026-11-19

### Changed
- Point ONBOARDING at the new README product story
- Rewrite README for experience-first public landing
- Scan published Docker images with Trivy
- Add Trivy filesystem security workflow
- Run Go tests on pull requests
- Add Go vet/test workflow without Postgres
- Slim public help; move VPS targets to Makefile.maintainer

### Fixed
- Force Console default locale to English
- Pin trivy-action to v0.36.0

## [0.15.0] - 2026-11-18

### Changed
- Keep private corpus off GitHub; clarify seed login
- Add Sommelier-DO and AMT-Hangar golden datasets

## [0.14.2] - 2026-11-18

### Fixed
- Idempotent node upsert on concurrent mutations

## [0.14.1] - 2026-11-18

### Fixed
- Use collection embedding route for query-time retrieve

## [0.14.0] - 2026-11-18

### Added
- Configurable knowledge download cap and OCR budgets

## [0.13.0] - 2026-11-17

### Added
- Verifiable citations and message thumbs

### Fixed
- Impersonate CreatedBy for platform tools in EvalRunJob
- Mitigate large-catalog selection risks
- Stop Spanish de/el/si flooding tool RAG top-k

## [0.12.0] - 2026-11-17

### Added
- Wire KPIs, gm_*, CLI, Grafana, and usage attribution

### Changed
- Require feature surface coverage on every ship
- Note channels gaps for KPIs, audit, assistant, CLI

## [0.11.0] - 2026-11-17

### Added
- Agent API keys and web embed

### Changed
- Align channels research with webhook product and API/embed plan
- Technical plan for agent API and embed channels
- Research agent exposure channels (Studio/Foundry map)
- Defer agent blueprints; keep duplicate-agent flow
- Record tools runtime A–C and deferred HITL inbox

## [0.10.0] - 2026-11-17

### Added
- Operate invocations page and agent tool policy

## [0.9.0] - 2026-11-17

### Added
- Expose doom-loop threshold and run signal

### Changed
- Align PG pool docs with 0.8.5 dedicated sessions

## [0.8.5] - 2026-11-16

### Added
- Show proxy caps and load-test latency bands
- Add k6 break scripts for high VU baseline and auth paths
- Pg_stat preload, k6 100 VU and per-endpoint metrics
- Start ai-memory sidecar from settings with health probe
- Hide Bifrost settings when direct-only upstream
- Optional Bifrost with per-provider direct OpenRouter upstream
- Run the test VPS in single-container all mode
- Add single-container api+worker profile

### Changed
- Record 0.8.5 pool hold fixes
- Add gratiamesh-internal private repo bootstrap
- Default rate limit off and drop Caddy gzip
- Add public VPS load benchmark (k6 results and methodology)
- Endpoint tags, 50 VU chat write, fix summary parser
- Add k6 scripts for VPS API and PG write tests
- Improve VPS read validation script
- Plan per-provider direct LLM upstream

### Fixed
- Keep reindex lock and LISTEN off pgxpool
- Remove api/postgres CPU/RAM caps; optional rate limit off
- Steer read agents away from RAG loops
- Skip ReconcileBifrostJob when no bifrost upstream providers
- Bump chi, go-jose, and otel/sdk for CVE fixes
- Hide Bifrost from footer when unused; drop v2 chips
- Health skip Bifrost when only disabled providers use it
- Tighten direct OpenRouter upstream after review
- Serve SPA fallback without FileServer redirect
- SPA fallback for /app/c/ deep links and activity history

### Security
- Cache resource ACL row counts with invalidation
- Share RBAC cache and cut hot-path DB lookups
- Allow ai-memory MCP in compose SSRF policy

## [0.8.4] - 2026-10-30

### Added
- Stream agent SSE and execution steps in all chat surfaces
- Stream localized execution steps during tool runs
- Stream assistant tokens over SSE

### Changed
- P0 public onboarding; remove published plans from tree
- Add DX first-impression adjustment plan
- Plan reusable agent blueprints
- Tie agent red team to the eval flow
- Investigate agent red-team evaluation
- Plan temporary agent execution tracing
- Ignore local gratiamesh-internal checkout
- Drop accidental gratiamesh-internal gitlink

### Fixed
- Decode streamed tool argument fragments
- Normalize platform tool args and expand assistant tool_core
- Renumber agent stream/steps migrations to 112/113

## [0.8.0] - 2026-10-28

### Added
- Snapshot knowledge embeddings as Parquet
- Isolate large knowledge collections with partial HNSW
- Move Console from /v2 to /admin and wire landing at root
- Complete P2/P2.5 end-user chat shell and branding
- Publish mcp-go image and seed Go/Node sandbox deploy defaults
- Docker operator for MCP runners in Compose
- Tag semver images from conventional commits
- Publish Grafana at /grafana/ on the public host
- Optional Prometheus and Grafana profile
- Add Caddy and public settings to the try compose file
- Add a single compose file for try installs
- Close setup after the model probe and open the assistant
- Refine the first-run password step and interview chat
- Add the first-run admin wizard
- Add functional-vps smoke for agents on remote hosts
- Import datasources and provider credentials
- Edit sponsors, access lists, identity-provider sign-in, and audit download
- Add sponsors, resource allow lists, and OpenID login
- Add sponsor, resource access, and OpenID login tables
- Add a Grafana table of agents to review first
- Show audit queue, tool pause, and personal-data flags
- Add retrieval, retention, and seal status
- Seal credentials, index vectors, and purge by retention
- Seal secrets with a WSE2 envelope
- Add hybrid SSO login, skip-form, and Identity admin
- Add OIDC SSO with PKCE, JIT, and federated grants
- Preview group permissions and hide eval writes without eval.manage
- UX reports and FinOps caps for eval runs
- Judge aggregates, llm_relevance judge, and CI gates
- HTTP admin provisioner and k8s ai-memory chart
- Estimate agent run costs
- Add native agent run detail
- Add full-text RRF branch
- Differentiated execution-gate errors + nil chat model guard
- Execution kill-switch (app_settings) + bifrost circuit breaker (R3)
- Add remote URL probe for bare deploy
- Add build-binaries target (static linux amd64/arm64)
- Add GratiaMesh product landing page for GitHub Pages
- Centralize API keys on providers, drop per-model keys
- Version config with draft/publish and eval stamping
- Collapse Behavior, Knowledge and Tools cards in agent editor

### Changed
- Add admin UX and test coverage to vector isolation plan
- Add technical plan for knowledge vector isolation
- Make Parquet the canonical knowledge snapshot format
- Detail pgvector partial indexes, Lance size, and cross-env migrate
- Recommend Lance as per-knowledge S3 snapshot, not online index
- Explain per-knowledge physical vector separation options
- Compare LanceDB, DuckDB VSS, and pgvector for knowledge RAG
- Generic VPS and UI manual test templates on main
- Align OPEN_SOURCE_STRATEGY public cross-links
- Drop tracked gratia binary and fix public doc links
- Vps-compose-deploy script, landing canonical gratiamesh.com
- Docs/E2E /admin paths, Caddy landing on bare, v0.6.1 VPS deploy
- Plan gratiamesh.com landing at root with demo CTA to Console
- Split knowledge, sandboxes, chat markdown and settings
- Extract /app chat CSS; split configbundle apply
- Complete end-user chat plan with P2.5 shell phase
- Publish sandbox-operator image to Docker Hub
- Add mobile responsive checklist to UI manual test (gratiamesh.com)
- Document multi-host GRATIA_PUBLIC_HOST for custom domain
- Plan Docker operator for MCP sandboxes
- Define Tools, Skills, and Knowledge Bases vs GratiaMesh
- Add GTM-centered UAT use-case playbook (L0-L16)
- Stop publishing commit sha image tags
- Record d1-omni VPS latency and the model response
- Report decision models Jev and Microsoft-Decision-1
- Point adoption and roadmap at deploy/compose install
- Rename try install to deploy/compose and add install script
- Lock the first-run wizard gate and interview
- Propose a first-run admin wizard before the assistant
- Plan boot secrets for try, compose, and Kubernetes
- Document the Ubuntu try command and start ai-memory
- Build the worker image per architecture
- Publish api and worker images to Docker Hub
- Add C4 deployment diagrams for Docker and k3s
- Regenerate C4 diagrams with PlantUML
- Install c4-diagram-generator skill
- Add C4 context, container and component diagrams
- Add functional D2 sequence diagrams
- Add GratiaMesh architecture diagram in D2
- Add Ponytail skills and ultra rule
- Add numbered Gratia Console manual test script
- Commit directly to main, do not open PRs
- Record crypto, backup, and processing policy
- Plan data-layer encryption, indexes, and retention
- Specify Manage Identity SSO admin and group capability recipes
- Recommend Keycloak as OIDC OP, not a gateway in front of GM
- Clarify is_default is visual only, not silent SSO
- Plan N IdPs and skip login form when GM session is alive
- Sync federated grants after linking existing local users
- Lock OIDC JIT+domain provisioning and technical spec
- Add OIDC SSO federation plan for Keycloak and Entra
- Note Cloud Agent bare compose setup
- Note ai-memory helm opt-in
- Happy path guide and product validation script
- Record NASA-inspired audit review
- Record Argon2id login rehash pilot
- Document agent cost estimates
- Plan NASA-inspired GratiaMesh audit
- Mark MEM-0 complete and clarify F1 gate
- Reconcile W4 follow-up status
- [verified] docs: clarify remaining security work
- [verified] docs: finalize W4 security status
- [verified] security: harden W4 data boundaries
- [verified] security: harden auth and data boundaries
- Add security remediation implementation plan
- Record MEM-0 MCP platform-key fix (status, todo_done)
- Smoke reasoning effort verificado (low/high/override) + hallazgo body passthrough
- Record R3 follow-ups (error codes, nil chat model fix, audit)
- CheckEnabled guard helper; settings e2e coverage + rebuild embed
- Record R3 governance delivery and F2 sandbox URL+probe (changelog, status, todo)
- Mark bare-metal F1 as done (binaries release)
- Fix RELEASE_BINARIES env gaps (JWT_SECRET, PORT) and inject Commit/BuildDate in build-binaries
- Add keep-a-changelog (Unreleased: bare-metal F0/F1 progress, k3s install fixes)
- Production readiness gap analysis (9 AI engineering rules)
- Apply experience-first positioning to strategy, landing and roadmap
- Plan fuzzing/property-based testing as verification lever
- Plan Ising panel judges aggregation
- Remove deprecated targets (docker-run-prod, check-hosts, mcp-poc)
- Add Go+HTMX admin console research (verdict: no adopt)
- Rewrite agent versioning plan (auto-snapshot + draft/publish)
- Drop 'Sofia' naming from codebase

### Fixed
- Set GOMEMLIMIT on worker too
- Set GOMEMLIMIT on public api/worker
- Set GOMEMLIMIT and keep HPA off Go memory
- Replace stringly error checks with errors.Is
- Merge Alpine mixins without breaking getters
- Use host bundle dir for Docker MCP runners via socket
- Responsive end-user /app chat, login and settings
- Responsive admin tables, forms, and dialogs on narrow viewports
- Responsive v2 shell and /app chat on mobile viewports
- Set git identity before the annotated version tag
- Patch compress, jsonparser, and x/image in the api image
- Patch grpc, excelize, and go-billy flagged by Docker Scout
- Replace a missing chat session instead of 404ing
- Add healthchecks, resource limits, and split networks
- Leave wizard provider fields empty by default
- Escape Caddy env placeholders for Compose interpolation
- Use light text on the dark setup screen
- Clear Community findings in source
- Patch kin-openapi and x/net flagged in the api image
- Download Compose files with curl
- Repair eval runs script and webhook help scope
- Style injected chat markdown outside Astro scope
- Give chat markdown tables a visible grid
- Show provider display name and render chat tables
- Keep the user turn and wait for agents before sending
- Separate provider label from Bifrost id and show /app replies
- Provider edit mask, rename cascade, and /app chat errors
- Provider Test probe skips E2E placeholder models
- Seed models when the provider key is already stored
- Fail when fixture LLMs have no provider key
- Cancel work when the heartbeat loses the row
- Refuse the default root password in production
- Harden OIDC redirects, issuers, and claims
- Bound tool schema validation and streams
- Rehash legacy Argon2id passwords
- Validate tool arguments before execution
- Honor request reasoning for agent runs
- Stop leaking X-Gratia-MCP-Key to external MCP servers (MEM-0)
- Install.sh — export INSTALL_K3S vars and use --disable (k3s >=1.33 removed --no-deploy); ignore .bare-migrate/
- Allow agent introspection and recover unknown tool calls

### Security
- Allow Docker sandbox runner hosts in SSRF private allowlist
- Plan decision-model PII classifier on discovery findings
- Record sponsor, resource ACL, OIDC login, and audit export
- Record fleet, HITL, RBAC, PII, and deferred telemetry
- Pause opted-in tool calls and refuse flagged PII
- Hybrid login and IdP group/role sync to GM RBAC
- RBAC, write budget, ops check, and sync metrics
- Provision project scope, settings RBAC, worker port cleanup
- Bound config imports and isolate DuckDB bootstrap

## [0.7.1] - 2026-10-26

### Fixed
- Set GOMEMLIMIT and keep HPA off Go memory
- Replace stringly error checks with errors.Is

## [0.7.0] - 2026-10-25

### Added
- Move Console from /v2 to /admin and wire landing at root

### Changed
- Vps-compose-deploy script, landing canonical gratiamesh.com
- Docs/E2E /admin paths, Caddy landing on bare, v0.6.1 VPS deploy
- Plan gratiamesh.com landing at root with demo CTA to Console
- Split knowledge, sandboxes, chat markdown and settings
- Extract /app chat CSS; split configbundle apply

### Fixed
- Merge Alpine mixins without breaking getters

## [0.6.0] - 2026-10-25

### Added
- Complete P2/P2.5 end-user chat shell and branding

### Changed
- Complete end-user chat plan with P2.5 shell phase

## [0.5.0] - 2026-10-25

### Added
- Publish mcp-go image and seed Go/Node sandbox deploy defaults

## [0.4.2] - 2026-10-25

### Security
- Allow Docker sandbox runner hosts in SSRF private allowlist

## [0.4.1] - 2026-10-25

### Fixed
- Use host bundle dir for Docker MCP runners via socket

## [0.4.0] - 2026-10-24

### Added
- Docker operator for MCP runners in Compose

### Changed
- Publish sandbox-operator image to Docker Hub
- Plan Docker operator for MCP sandboxes

## [0.3.2] - 2026-10-24

### Changed
- Add mobile responsive checklist to UI manual test (gratiamesh.com)

### Fixed
- Responsive end-user /app chat, login and settings
- Responsive admin tables, forms, and dialogs on narrow viewports

## [0.3.1] - 2026-10-24

### Changed
- Document multi-host GRATIA_PUBLIC_HOST for custom domain
- Define Tools, Skills, and Knowledge Bases vs GratiaMesh
- Add GTM-centered UAT use-case playbook (L0-L16)

### Fixed
- Responsive v2 shell and /app chat on mobile viewports

## [0.3.0] - 2026-10-22

### Added
- Publish Grafana at /grafana/ on the public host
- Optional Prometheus and Grafana profile
- Add Caddy and public settings to the try compose file
- Add a single compose file for try installs

### Changed
- Point adoption and roadmap at deploy/compose install
- Rename try install to deploy/compose and add install script

### Fixed
- Add healthchecks, resource limits, and split networks
- Leave wizard provider fields empty by default
- Escape Caddy env placeholders for Compose interpolation

## [0.2.1] - 2026-10-22

### Changed
- Stop publishing commit sha image tags
- Record d1-omni VPS latency and the model response
- Report decision models Jev and Microsoft-Decision-1

### Fixed
- Replace a missing chat session instead of 404ing

### Security
- Plan decision-model PII classifier on discovery findings

## [0.2.0] - 2026-10-22

### Added
- Tag semver images from conventional commits
- Close setup after the model probe and open the assistant
- Refine the first-run password step and interview chat
- Add the first-run admin wizard
- Add functional-vps smoke for agents on remote hosts
- Import datasources and provider credentials
- Edit sponsors, access lists, identity-provider sign-in, and audit download
- Add sponsors, resource allow lists, and OpenID login
- Add sponsor, resource access, and OpenID login tables
- Add a Grafana table of agents to review first
- Show audit queue, tool pause, and personal-data flags
- Add retrieval, retention, and seal status
- Seal credentials, index vectors, and purge by retention
- Seal secrets with a WSE2 envelope
- Add hybrid SSO login, skip-form, and Identity admin
- Add OIDC SSO with PKCE, JIT, and federated grants
- Preview group permissions and hide eval writes without eval.manage
- UX reports and FinOps caps for eval runs
- Judge aggregates, llm_relevance judge, and CI gates
- HTTP admin provisioner and k8s ai-memory chart
- Memory settings, Console memories Alpine, agent bindings, MCP auth E2E
- Agent memory bindings API and MCP auth config merge
- Shared agent memories, MCP transport, and VPS smoke
- Opt-in ai-memory sidecar and shared-memory product plan
- Add P0 try-gratia one-command Docker stack
- Add vps-sync and vps-deploy for OVH test host
- Host api/worker stack with public Caddy TLS on VPS
- Estimate agent run costs
- Add native agent run detail
- Add full-text RRF branch
- Differentiated execution-gate errors + nil chat model guard
- Execution kill-switch (app_settings) + bifrost circuit breaker (R3)
- Add remote URL probe for bare deploy
- Add build-binaries target (static linux amd64/arm64)
- Add GratiaMesh product landing page for GitHub Pages
- Centralize API keys on providers, drop per-model keys
- Version config with draft/publish and eval stamping
- Collapse Behavior, Knowledge and Tools cards in agent editor
- Move resize grip to top-left corner
- Dedicated two-column editor page with per-agent URL
- Warn on console session expiry and return to origin page
- Assistant avatar and fullscreen mode
- Resizable chat panel with persisted size
- Show agent/LLM avatar in session bar and replies
- Per-agent and per-LLM avatars with SeaweedFS storage
- Apply Silk Moth brand palette to v2 console
- Rebrand v2 console with teal identity, Plex type and entrance glow
- Make compose DEV use Air hot-reload by default
- Add compose/host local stack with Official Grafana dashboards
- Upgrade PostgreSQL to 18 with AIO and uuidv7 defaults
- Tool HTTP tk_* keys and import conflict guards
- Agent catalog tools, graph promote, and shape eval
- Optional Idempotency-Key on Function URL invoke
- Certify gate, quality checks, and admin catalog UI
- Expose EnqueueWithOpts for dedupe-aware schedulers
- Dedupe_key to prevent duplicate enqueues
- Default packs opt-in and expand platform tools
- Show sad Grati mascot on the 404 page
- Serve a minimal HTML 404 for unknown static paths
- Retire legacy admin UI in favor of Gratia Console
- Document remaining backlog and add bulk filters UI
- Wire P2 digests for DLQ, MCP, autoscaling, and data products
- Wire P0/P1 fixed alert packs into domain hooks
- Unify alert rules + firings inbox into one page
- Close #14 Grafana plan with ops alert seed
- Manage fixed alert rules from /v2/operate/alert-rules
- Fold PublicOps into Agent, expand Security & Audit, clarify Grafana admin password
- Ship Operate alerts inbox and Knowledge/Security/Reliability packs
- Ship Official DE/Agent dashboards with PG views and reliable provision
- Add help modals and polish Discover and Product pages
- Add help modals and polish Operate and Build pages
- Add runtime snapshot and Prometheus query tools
- Enrich Official Grafana dashboards with banners and thresholds
- Add per-section help modals in Manage Settings
- Opt-in Prometheus/Grafana and assistant quota UX
- Platform SMTP firings with eval and FinOps soft-warn MVP
- Hard gate UX, accept audit, PDF report and richer improve context
- Surface dataset CSV import/export in UI and API
- Accept prompt-improve candidate onto agent
- Prompt auto-improve cycles without mutating agents
- Phase 3 LLM target, judge catalog and llm_custom
- CLI commands, cancel running runs, UX polish
- CSV template, day schedules, gap analysis, live progress
- Hard gate, overrides, write tools, and Prometheus metrics
- Add platform tools for assistant eval consultation
- Complete agent evaluation MVP (runs, UI, schedule)
- Add eval suites CRUD and agent link (epic 1)
- Add versioned eval datasets API (epic 0)
- Add Mis Documentos user-owned RAG (Q1.4)
- Admin try, gm_* HTTP endpoints, webhook tool_invoke
- Add MCP Function URL HTTP access (POST /api/v1/t/{id})
- Add Product section with Overview and My Documents pages
- Add end-user Chat (/app) link to admin footer
- Mid-run Tool RAG expand via gm_discover_tools
- Add FinOps token quota tools for gratia-assistant
- Add webhook gm_* tools and emit event action
- Emit quota, auth, run-start, and exhaustion events
- Expand outbound events and fix playground Alpine keys
- Ship outbound worker, admin API, and Operate UI
- Add sandbox command tools for gratia-assistant
- Add llm catalog, sync, and shared provider commands
- Complete P2 provider credentials UI and catalog cache invalidation
- Add catalog cache TTL and shared provider credentials
- Add outbound schema and emit/deliver core
- Add upstream catalog API, sync status UI, and assistant tools
- Show and edit slug on knowledge and datasources discover pages
- Inbound HMAC triggers with async agent runs
- Scheduled exports, S3 mirror, and CLI config commands
- Slug identity for knowledge/datasources and import-export UI
- Configurable LLM for knowledge graph entity extraction
- Import definitions with dry-run plan and merge apply
- Export definitions bundle with omit/encrypted modes
- End-user Q1 parity — thinking toggle, RAG citations, export, multi-attach
- End-user Q0 UX parity — markdown, copy, edit/regenerate, stop
- Chat API alias, image attachments and end-user E2E
- Complete post-MVP metrics, embeddings, and UI
- Scaffold end-user chat shell and self-service prefs
- Admin assistant widget and settings tools
- Operate events UI, Prometheus and purge
- Apply window, prune, Tool RAG and compact
- Wire reasoning_effort on LLMs and agents
- Show model and reasoning effort beside tools chip
- Add internal autoscaler for worker, sandbox and API
- Close UI parity gaps for knowledge, users and sandboxes
- Add CRUD tools for agents, LLMs, users, datasources
- Ensure gratia-assistant on every deploy
- Add SeaweedFS bucket list and stats tools
- Add command validate, MCP tool gate, and platform CRUD tools
- Close v1→v2 UI parity gaps
- Add toolbox-style tool groups with live agent binding
- Add configurable script policy and egress guardrails
- Add assistant metrics, ops writes, and audit trail
- Complete MCP P1 hardening and document status
- Harden MCP P0 and prebuild Go runner
- Ship Discover pages, playground/sandbox fixes, and Grati branding
- Add apply, CRUD, chat, and metrics commands
- Promote validated findings to Gold catalog
- Read linked knowledge graph in Light profile
- Add findings tray API and knowledge UI
- Add Data Intelligence profile and L0+L1 scan job
- Prepare frontend v2 for i18n (EN default, ES ready)
- Add footer status bar with health and 5m metrics
- Add MIME router for extraction_mode=auto
- Add Build and Manage Overview hub pages
- Add get/sandbox/knowledge/jobs commands with tests
- Add Home dashboard and Discover/Operate Overview hubs
- Add Models page and Operate (Jobs, DLQ, Metrics)
- Add Node.js and Go PoC sandboxes with add/sum agents
- Add Foundry-style section flyouts to the top banner
- Add Node.js and Go MCP runners
- Apply full navigation structure across rail, sections and palette
- K8s prod on gratiamesh.prod.local; deprecate docker-run-prod
- Monaco editors, tool sync on command save, sandbox E2E
- Complete sandboxes Fase 3 UI and list filters
- Runtime load UI, deploy modal, MCP runner and tool invocations
- Add K8s operator and admin sandboxes UI (Demo Fase 3 MVP)
- Add Demo tourism MCP sandbox (events + attractions)
- Add Settings page (v2) with sectioned config form
- Mirror real GratiaMesh navigation in v2 and add Users page
- Foundry-style v2 shell with Alpine, tokens and command palette
- Add doom-loop detection and propagate run_id to MCP audit
- Phase 1 tool invocation audit and MCP client tests
- Close Phase 0 PoC Echo with idempotent seed and tests
- Phase 0 sandboxes DB, tool telemetry, and code editor UI
- Implement OpenAI Responses API (W1-W4)
- Live job concurrency, safer embed batches, and knowledge reindex locks
- Add LangSmith OTLP export via LANGSMITH_* env
- Async reindex job and scanned PDF page OCR via poppler
- OCR cost caps, per-knowledge override, and metrics (Fase 5c)
- Image vision OCR, async upload ingest, UI polish
- Office/PDF parsers and Bifrost OCR for internal mode
- Settings extraction panel + knowledge extraction mode override
- Extraction capabilities + re-extract + upload MaxBytes
- Extraction Patch/Apply/Validate + re-extract queue
- ResolveMode + EnsureModeAvailable + refactor extractText
- Extractor interface, registry, TikaExtractor adapter, limits
- Migrations 00033 + 00034 for extraction toggle and per-knowledge override
- FinOps status UI, run budget, and input reserve
- Enforce token quotas for user, agent, and LLM
- Message telemetry, knowledge hits, fix jobs list
- Rename chat UI/API and add in-page target edit
- Probe SeaweedFS and worker in footer status
- Keep API alive when Postgres or S3 are down
- Wire real DuckDB backend behind build tag
- Expose pgxpool stats on /metrics
- Tune pgxpool with env vars and sensible defaults
- Wire Sentry SDK behind SENTRY_DSN opt-in
- Extend login_audit to register and logout endpoints
- F0.6 admin UI page + sidebar entry
- F0.5 REST CRUD + ask endpoints (V1 data agent API)
- F0.2-F0.4 SQL validator, agent, registry, /healthz
- F0.1 schema + CRUD scaffold (V1 data agents)
- Reusable OpenAI-compatible mock for tests + dev
- HA profile values-prod-ha.yaml (K3)
- KEDA ScaledObject for worker (K2)
- HPA CPU for api (K1)
- Feat(roles)!: drop GRATIA_ROLE=all fallback (R13)
- Add worker NetworkPolicy restricted to api (R8)
- Add gRPC health server bound to GRPC_PORT (R5)
- Warn on all role and document role split (R4)
- Gate background runner on GRATIA_ROLE (R3)
- Gate public HTTP listener on GRATIA_ROLE (R2)
- Add GRATIA_ROLE helper (R1 of split-api-worker plan)
- Add local prod release (gratiamesh-prod) parallel to dev
- Complete k3s-dev stack and remove docker-compose
- Add k3s-dev helm chart for local Kubernetes development
- Allow CORS in vite dev server for external LLM clients
- Recursive chunking with text pre-cleaning
- ADK leaf SSE streaming and precision@k harness
- Complete Fase 4 entity extraction pipeline
- Wire Cohere reranker and hybrid graph node search
- Graph view + settings tabs for graph knowledge (T4.6)
- Wire T4.5 extraction-config + render endpoints
- Extraction-config + render endpoints (T4.5)
- Semantic search with cosine + RRF (T4.4)
- ExtractEntitiesJob worker + Fase 4 Prometheus counters
- BuildOps + EnqueueExtraction glue to existing GraphMutationJob
- Entity extractor + JSON validation + Bifrost HTTP client
- Extraction prompt template + anti-injection validator
- Graph text extraction migration for Fase 4
- Structured login_audit log line + RAG/Eino doc refresh
- ADK SSE streaming with router single-frame workaround
- Cohere reranker stub + Prometheus RAG counters + precision@k helpers
- Eino ADK runtime + agent rag_mode + Reranker interface
- Gratiamesh-cli operator client (Cobra + Viper)
- Extract page scripts to /lib, rebuild chat with vision support
- Structured logging package, build info, CLI make targets
- Chat message telemetry columns and usage_log.agent source
- Dynamic rate limiter and quieter polling routes
- Regenerate sqlc for chat_messages telemetry and usage_log.agent source
- Tool-calling fallback, multimodal vision, graceful empty-completion
- Enrich chat logging with request meta, response preview and tool calls
- Add Microsoft 365 SharePoint sync via Graph API
- Complete graph memory phase 3 polish
- Add shared graph memory collections
- Add RSS/Atom feed collection sync
- Add architectural report and background jobs queue plan for GratiaMesh v3
- Add tests and enhance web crawling functionality
- Enhance knowledge management with web and git integration
- Add OpenRouter API key and enhance Makefile with new seed and cleanup commands
- Implement parsing and handling of assistant completion responses with image support
- Add seed-import script for importing LLMs, knowledge, and agents into GratiaMesh
- Add initial development baseline and knowledge documents for GratiaMesh
- Add MinIO service for external S3 simulation and update configurations
- Update KPI cards and enhance knowledge page tests
- Add S3 sync limits configuration and enhance data source probing
- Add comprehensive knowledge sources plan for GratiaMesh v2
- Show agent count in card and detail modal
- Add dashboard stats hours configuration
- Add comprehensive knowledge base for GratiaMesh v2
- Enhance ConditionalLogger to support path prefixes
- Add startup banner functionality for GratiaMesh v2
- Introduce agent run functionality and refactor handlers
- Implement patch application and validation logic
- Add S3 configuration file and update API endpoints in documentation
- Add example secrets files and README for Docker Compose integration
- Httpx helper + sqlc initialisms config
- Add initial documentation and architecture for GratiaMesh v3
- Add architectural report for Hermes integration in GratiaMesh v3
- Hot-reload frontend Astro in Docker dev stack
- Standardize reusable UI components
- Redesigned login page with corporate theme
- Enhanced dashboard with 8 KPIs, health strip, recent activity, quick actions
- Complete GratiaMesh v2 Go monolith + Astro frontend
- Enhance webhooks table migration and UI event type selection
- Add webhooks management page and navigation link
- Implement webhook management and delivery system
- Add CRUDForm and ToastNotification components for enhanced UI functionality
- Add load testing for chat completions with mock LLM
- Enhance load testing capabilities and UI components
- Add documentation for PostgreSQL pool configuration and psycopg3 migration
- Enhance PostgreSQL connection pooling and app settings management
- Add .opencodeignore file and update AGENTS.md and TODO.md
- Add data retrievers page and integrate with existing UI
- Restructure admin UI menu for improved usability
- Implement data retriever functionality and associated CRUD operations
- Add ruff and trivy test commands to Makefile
- Introduce utc_now_naive function and refactor date handling
- Add frontend test coverage command and update warnings in pyproject.toml
- Add coverage support and improve UI components
- Implement session guard and enhance navigation
- Enhance settings panel and improve UI components
- Enhance footer and improve layout styling
- Initial GratiaMesh commit with complete BaseLayout

### Changed
- Lock the first-run wizard gate and interview
- Propose a first-run admin wizard before the assistant
- Plan boot secrets for try, compose, and Kubernetes
- Document the Ubuntu try command and start ai-memory
- Build the worker image per architecture
- Publish api and worker images to Docker Hub
- Add C4 deployment diagrams for Docker and k3s
- Regenerate C4 diagrams with PlantUML
- Install c4-diagram-generator skill
- Add C4 context, container and component diagrams
- Add functional D2 sequence diagrams
- Add GratiaMesh architecture diagram in D2
- Add Ponytail skills and ultra rule
- Add numbered Gratia Console manual test script
- Commit directly to main, do not open PRs
- Record crypto, backup, and processing policy
- Plan data-layer encryption, indexes, and retention
- Specify Manage Identity SSO admin and group capability recipes
- Recommend Keycloak as OIDC OP, not a gateway in front of GM
- Clarify is_default is visual only, not silent SSO
- Plan N IdPs and skip login form when GM session is alive
- Sync federated grants after linking existing local users
- Lock OIDC JIT+domain provisioning and technical spec
- Add OIDC SSO federation plan for Keycloak and Entra
- Note Cloud Agent bare compose setup
- Note ai-memory helm opt-in
- Happy path guide and product validation script
- Add detailed shared agent memory execution plan
- Contrast Azure Foundry UX and propose Console patterns
- GTM dual positioning and one-command adoption plan (P0/P1)
- Add OVH VPS test host env template
- Record NASA-inspired audit review
- Record Argon2id login rehash pilot
- Document agent cost estimates
- Plan NASA-inspired GratiaMesh audit
- Mark MEM-0 complete and clarify F1 gate
- Reconcile W4 follow-up status
- [verified] docs: clarify remaining security work
- [verified] docs: finalize W4 security status
- [verified] security: harden W4 data boundaries
- [verified] security: harden auth and data boundaries
- Add security remediation implementation plan
- Record MEM-0 MCP platform-key fix (status, todo_done)
- Smoke reasoning effort verificado (low/high/override) + hallazgo body passthrough
- Record R3 follow-ups (error codes, nil chat model fix, audit)
- CheckEnabled guard helper; settings e2e coverage + rebuild embed
- Record R3 governance delivery and F2 sandbox URL+probe (changelog, status, todo)
- Mark bare-metal F1 as done (binaries release)
- Fix RELEASE_BINARIES env gaps (JWT_SECRET, PORT) and inject Commit/BuildDate in build-binaries
- Add keep-a-changelog (Unreleased: bare-metal F0/F1 progress, k3s install fixes)
- Production readiness gap analysis (9 AI engineering rules)
- Apply experience-first positioning to strategy, landing and roadmap
- Plan fuzzing/property-based testing as verification lever
- Plan Ising panel judges aggregation
- Remove deprecated targets (docker-run-prod, check-hosts, mcp-poc)
- Add Go+HTMX admin console research (verdict: no adopt)
- Rewrite agent versioning plan (auto-snapshot + draft/publish)
- Drop 'Sofia' naming from codebase
- Sync docs with 2026-09 UI console wave and DLQ removal
- Remove redundant DLQ page, fold into Jobs
- Plan additive memory phase 5b from agent memory research
- Install frontend-design skill
- Drop Sokai from competitive report vs SofIA
- Map OSS+services to AI adoption vs fluency
- Extract v2 agents/import-export/eval-suites Alpine.data
- Extract v2 webhooks and settings Alpine.data to public/lib/v2
- Extract end-user chat Alpine.data to public/lib/app
- Split run.go into per-concern files
- Extract pure collection update apply
- Extract finding status lifecycle to discovery pkg
- Split routes_eval.go into dataset/suite/run registrars
- Extract shared admin helpers
- Split manage_webhooks.go into thematic files
- Share empty-completion classification and fallback
- Bump Go toolchain to 1.26.8
- Extract tool-declaring client protocol to internal/chatprotocol
- Fold single-box lessons into bare-metal plan
- Prioritize bare-metal deploy as active P0
- Add bare-metal binary deploy plan
- Freeze PUT/PATCH convention and archive job dedupe
- Validate data contracts plan against discovery code
- Disambiguate eval/golden datasets vs data contracts
- Plan data contracts for governed context data products
- Plan dedupe_key for background_jobs
- Style(chat): polish end-user chat UI/UX to minimalist professional look
- Track gratia-frontend src/components/v2 in git
- Platform terminology, roadmap plans, and v2 UI polish
- Sync WEBHOOKS_PLAN and platform assistant notes
- Close import/export MVP; polish webhooks operate UI
- Propose personal documents RAG plan (Q1.4)
- Propose admin UX details for D11
- Mark Q1.1/Q1.2/Q1.3/Q1.5 done, defer Q1.4
- Sync /app frontend build from Q0 parity work
- Add SofIA parity plan and link from AGENTS/plan
- Finalize import/export plan and functional roadmap
- Add agent and model evaluation plan
- Close MVP checklist and document follow-ups
- Close internal autoscaler MVP (phases 0-4)
- Add import/export, webhooks, end-user chat and CLI install plans
- Ignore .omo agent scratch directory
- Split E2E specs and extract Alpine into public/lib/v2
- Close hardening arc status in plans and TODO
- Add golden datasets and Data Intelligence discovery plan
- Move Docs link from banner and palette to footer
- Sync embedded dist assets (V2Layout css hash)
- Point AGENTS.md to k8s prod URL; fix hosts-add sudo errors
- Style(frontend): redesign Settings page with Foundry layout and polish
- Record refactor wave 1/2a and Demo Fase 2 next step
- Extract knowledge helpers to common.js and add E2E
- Embed playground page.js after refactor wave 1
- Wave 1 file splits, httpx pagination, remove dead chat code
- Translate public README to English
- Separate public narrative from private strategy
- Record OSS-first publication plan and GTM grill decisions
- Sync Responses W4 closure and playground embed notes
- Add Responses API and agent identity plans
- Harness production messaging and tsvector RRF next task
- Align strategy and backlog with sprawl, PAR, graph Fase 5, MCP governance
- Require PG readonly session on schema extract into DPs
- Close backlog reorg (TODO_DONE + TODO_DEFERRED refresh)
- Align product narrative with token-rationing (2026-08)
- Tika-optional runbook for internal extraction (Fase 4)
- Lock pre-coding decisions; liberate Fase 1 for implementation
- Pre-impl review — pin migration IDs, sqlc-update risk, MaxBytesReader gap
- Plan for internal extraction stack (Tika toggle, OSS-only PDF)
- Add production cloud sizing guidance
- Add Eino vs Google ADK comparison
- Mark C1–C4/H1–H3 remediations and clarify posture
- Add wiki memory eval, Rust out-of-scope note, and ponytail audit
- Adopt Open Max + Services and agentic maturity L1–L2
- Split api/worker into two distinct Docker images
- Smoke R10 — dev pod boots with split roles (R10)
- Worker Service now exposes 8081 by default (R9)
- Drop legacy role env vars and move worker to gRPC probes (R7)
- Document cluster consumption and minimum k3s footprint
- Unify prod profile with minimal resources and 2 replicas
- Align local dev docs with k3s-dev (gratiamesh.local)
- Add §4.7 end-to-end communication diagram
- Apply consolidated architecture (monorepo, 2 images, 2 roles)
- Compact plan from 1422 to 1251 lines (-12%)
- Close 3 OpenSpec decisions (refresh, glossary, lineage)
- Add SET threads aligned to pod CPU limit
- Add §2.6.6 readinessProbe + §2.6.7 memory calc + emptyDir Memory
- Add §2.6 concurrencia + hardening motor DuckDB
- Add DATA_AGENT_PLAN + 2 TODO entries (media + alta)
- Add RUNTIME_SANDBOXING_PLAN — gVisor/Kata/Firecracker plan
- Apply 3 KubeCon Broadcom insights (hardening, MCP scope, tracing)
- Unify workflows_sandbox + sandbox_mcp_builder plans
- Federation hub-and-spoke plan
- GitOps plan — export/import declarativo + sync remoto
- Restructure backlog around governed context platform
- Bump dev baseline LLM minimax-m2.7 to minimax-m3
- Rename roocode_sanitize to tool_driven_client_messages
- Restart gratiamesh on failure and tighten healthcheck
- Compliance wave 1, AGENTS estimation matrix, TODO priorities
- Align STATUS, TODO, and plans with Graph Fase 4 delivery
- Align STATUS + TODO + RAG_ARCHITECTURES with Fase 4 delivery
- Re-embed Astro dist after T4.6 graph view + settings tabs
- Reranker wiring (close the 70% gap of Cohere stub)
- Vector store providers (Qdrant, Weaviate, Milvus, etc.)
- Documentation catalog for SOC2/ISO27001/ENS/GDPR/LOPDGDD
- Agentic RAG (evaluation loop + query refinement + multi-tool)
- Retrieval testing tool (UI to test retrieval without LLM cost)
- Agent versioning (draft/live/history, restore)
- Dify vs GratiaMesh comparative analysis (1100+ lines)
- Fase 4 brief for graph text extraction + DuckDB opportunities analysis
- Drop Node build stage, embed pre-built Astro dist
- Re-embed Astro dist after /lib refactor and chat vision UI
- Split knowledge probes, dashboard detail and chat message CRUD
- Update status, agent knowledge and todo with 2026-06-23 advances
- Add EINO_RESEARCH_AND_PLAN for Eino analysis and opportunities
- Update CLI plan with OpenAPI and API key details
- Add CLI plan and consolidate technical backlog
- Mark graph memory MVP complete in plans and status
- Add graph memory plan and RAG architecture analysis
- Update AGENTS and README to reflect background_jobs integration
- Delete: remove legacy Python v1 components from GratiaMesh
- Delete: remove outdated desktop components for GratiaMesh
- Delete: remove outdated architecture, context, and README files for GratiaMesh v3
- Promote Go stack to repository root
- Remove 'v2' profile references from docker-compose and Makefile
- Improve cleanup logic in Postgres message store tests
- Update to exclude secrets files
- Update Makefile to clarify GratiaMesh v2 core stack startup instructions
- Refactor
- Update README and TODO for GratiaMesh v2
- V2: restore Settings UI with branding API and app-settings
- V2: UI shell refactor with sidebar layout and theme system
- Add .docker-volumes to .gitignore
- Pre-dashboard-enhancement: save state before v2 UI improvements
- Polish(badges+home): StatusBadge uses .badge-* classes, KPI cards squared/dense/flat
- Polish(all-pages): apply table-row-hover to Subscriptions, Datasources, Knowledge, Knowledge, Data-retrievers, Admin pages
- Design(antd-override): square dense flat Ant Design aesthetic layer — buttons, forms, tables, panels, modals, badges
- Design(tables): intensify hover/zebra/selected colors for visibility
- Polish(pages): apply corporate design tokens to priority pages (Agents, LLMs, Settings)
- Design(components): DataTable corporate styling, accordion redesign, badge system, panels
- Design(tokens+buttons+forms): add corporate elevation tokens, btn-ghost, enhanced form states
- Remove unused imports and improve code organization
- Clean up unused imports across multiple files
- Improve code readability and consistency across multiple files

### Fixed
- Set git identity before the annotated version tag
- Patch compress, jsonparser, and x/image in the api image
- Patch grpc, excelize, and go-billy flagged by Docker Scout
- Use light text on the dark setup screen
- Clear Community findings in source
- Patch kin-openapi and x/net flagged in the api image
- Download Compose files with curl
- Repair eval runs script and webhook help scope
- Style injected chat markdown outside Astro scope
- Give chat markdown tables a visible grid
- Show provider display name and render chat tables
- Keep the user turn and wait for agents before sending
- Separate provider label from Bifrost id and show /app replies
- Provider edit mask, rename cascade, and /app chat errors
- Provider Test probe skips E2E placeholder models
- Seed models when the provider key is already stored
- Fail when fixture LLMs have no provider key
- Cancel work when the heartbeat loses the row
- Refuse the default root password in production
- Harden OIDC redirects, issuers, and claims
- Stop orphan api listener on host restart
- Log to stderr and allow swap in RAM preflight
- Bound tool schema validation and streams
- Rehash legacy Argon2id passwords
- Validate tool arguments before execution
- Honor request reasoning for agent runs
- Stop leaking X-Gratia-MCP-Key to external MCP servers (MEM-0)
- Install.sh — export INSTALL_K3S vars and use --disable (k3s >=1.33 removed --no-deploy); ignore .bare-migrate/
- Allow agent introspection and recover unknown tool calls
- Stop double-marshaling background job args in enqueuers
- Darker light-mode text and deeper dark-mode canvas
- Widen system status panel to keep name and meta on one line
- Guard i18n lookup against undefined keys
- Forbid deleting the platform assistant agent
- Preserve avatar_url on CRUD update and enforce assistant mascot lock
- Evict stale entries from unbounded in-memory maps
- Restore suite hygiene after slug and tool-set drift
- Render alert rules as a real aligned table
- Enforce Official dashboard parity on observability-up
- Open help modals on Discover pages
- Polish eval hard-gate notices and improve dialog UX
- Commit /app frontend build css hash for Mis Documentos
- Polish inbound UI and allow worker MCP tool calls
- Handle empty upstream completions and improve k3s-dev air
- Expose 24h event gauges on API /metrics scrape
- Harden supervisor tool routing and playground Enter-to-send
- Resolve agents by display name and soft-fail tools
- Wire Spanish i18n for home, hubs, and list chrome
- Pass job args as struct to avoid double JSON marshal
- Open section submenus on hover and show caret indicator
- Enable k8s operator in prod and allow apiserver egress
- Treat knowledge upload/reindex 202 as success
- Docker-run-prod uses gratiamesh-api image and host network
- Version embedded /v2/* pages so go:embed ships them from a fresh clone
- Embed LLM playground Responses API dist
- Fall back to pdftotext for CID/Identity-H PDFs
- LangSmith Threads, agent span depth, and OTLP session 404
- Offload document-delete reindex and RSS sync to worker
- Soft-fail reindex embeddings and always release index lock
- Extraction format hints and playground vision packaging
- Allow login when only API and database are healthy
- Shrink SeaweedFS volumes and add recover-disk
- Restore shell && in recipe commands
- Remove ADK runtime and restore legacy tool loops
- Honor DUCKDB_DATA_PATH + LIMIT spacing bug + E2E smoke
- Generic tool-declaring client support + close empty-compaction 400
- Stabilize RooCode read_file tool loops for tool clients
- Preserve tool-loop attachments from tool-declaring clients
- Only wrap text in attempt_completion when client declared it
- Preserve multimodal parts in agent path and dedupe SSE
- Parse Roo Code multi-turn envelopes for agent chat
- Sanitize Roo Code history before agent chat runs
- Agent SSE streaming for Roo Code tool-driven clients
- Remove unused writeAgentStream dead code
- Register pgvector.VectorCodec in pgx pool
- Make confirm modals closable + robust Modal init
- Add missing closing brace in @theme block
- Update PostgreSQL dependency in documentation

### Security
- Record sponsor, resource ACL, OIDC login, and audit export
- Record fleet, HITL, RBAC, PII, and deferred telemetry
- Pause opted-in tool calls and refuse flagged PII
- Hybrid login and IdP group/role sync to GM RBAC
- RBAC, write budget, ops check, and sync metrics
- Provision project scope, settings RBAC, worker port cleanup
- Bound config imports and isolate DuckDB bootstrap
- Add help modals and polish Manage forms for users, groups, rbac and import-export
- User groups, UI polish, and stop authz on users.role
- Manage roles UI/API and lock Build/Discover reads
- Expose permissions on /me and gate v2 admin UI
- Enforce fine-grained RequirePerm on admin routes
- Add permissions schema, seed roles, and resolver
- Prioritize control-plane plan and permission matrix
- Reject disabled login, redact datasource secrets, add headers (M2/M5/M6)
- Gate /metrics and harden auth cookies (H8/H9)
- Unify SSRF policy across user-influenced fetches (H6)
- Require admin for catalog mutations (H5)
- Close IDOR on chat sessions and harden admin routes
- Enforce P0a auth hardening and short JWT TTL
- Isolation mechanism options A/B + Squid SSRF proxy config
- RBAC + Keycloak OIDC integration (Opcion C: local + OIDC)
