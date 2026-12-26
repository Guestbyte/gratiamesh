# Product map — core vs optional

GratiaMesh is a **self-hosted context platform**: auth, agents, knowledge (RAG), tools/MCP, background jobs, and an embedded admin Console. Optional modules add eval, sandboxes, FinOps guardrails, observability stacks, and ai-memory.

State of features: [`CHANGELOG.md`](../CHANGELOG.md). Public roadmap summary: [`PUBLIC_ROADMAP.md`](../PUBLIC_ROADMAP.md).

---

## Core (expected in every deployment)

| Capability | Console / API | Depends on |
|------------|---------------|------------|
| Auth (Argon2id + JWT, API keys) | `/admin/login`, `/api/v1/auth/*` | PostgreSQL |
| LLM gateway | Build → Models, `/v1/*` | Bifrost + PostgreSQL |
| Agents (eino graphs) | Build → Agents, `/api/v1/agents/*` (optional `output_schema` post-validate) | Bifrost, optional knowledge/tools |
| Agent channels (API `ch_*` + web embed) | Agent → Channels, `/api/v1/agents/{id}/channels`, `/embed/{id}`, `/v1/*` with channel key | Same agent runtime; scoped JWT/key |
| Knowledge + hybrid RAG | Discover → Knowledge, `/api/v1/knowledge/*` | PostgreSQL pgvector, worker, extraction (Tika or internal) |
| Connections + SQL ingest | Discover → Connections (`/api/v1/datasources`); Knowledge → SQL ingest (`/api/v1/data-retrievers`) | SQL probe + scheduled/sync ingest into collections |
| Data Intelligence + Data Products | Discover → Knowledge (DI) / Data Products; `/api/v1/knowledge/.../discover`, catalog products, pending-fields | Worker DI jobs + LLM probe; Gold catalog; optional records DDL. Agent consumption: `consumption_policy` warn/refuse, `PATCH …/products/{id}/consumption`, `GET /agents/{id}/binding-health`, SLO claim vs measured ([`PLAN_DATA_PRODUCT_GAP.md`](PLAN_DATA_PRODUCT_GAP.md)) |
| Background jobs | Operate → Jobs | PostgreSQL `background_jobs`, worker role |
| Tool invocations (ops) | Operate → Tool invocations | `tool_invocations` audit log; agent `tool_policy` + doom-loop in run budget |
| Web search tools | Build → Tools (`web_search`), bind per agent | Provider keys sealed; daily UTC quota; citations Knowledge\|Web; `require_citation` |
| End-user chat | `/app/*` | Same as agents + branding settings |
| Admin Console | `/admin/*` | API embed static UI |
| HTTP rate limit | Settings → Rate limit | Anonymous IP+path; valid session limited per user. |
| Operator agent skill | `GET /skills/gratia-operate/SKILL.md` | Embedded markdown; CLI if present, else REST |

External consumers use the governed Data Products API, OAuth 2.0 + PKCE, and `POST /api/v1/mcp`; the admin **Connect** tab and **Manage → Identity** configure these connections. Hybrid SQL + RAG search is available through `POST /api/v1/data-products/{id}/search` ([details](PLAN_HYBRID_SQL_RAG_DP.md)).

**Minimum runtime (Compose):** PostgreSQL, Bifrost, SeaweedFS (object storage), api + worker. Tika optional when using internal extraction mode.

---

## Optional modules

| Module | When to enable | Notes |
|--------|----------------|-------|
| **ai-memory** | Compose profile `memory` | MCP memory sidecar; extra secrets in `.env` |
| **Public HTTPS** | Compose profile `public` | Caddy + ACME |
| **Agent / model eval** | Default in full builds | Operate → Eval *; async jobs |
| **MCP sandboxes** | k3s or operator deploy; runtime helpers `call_*` + `sb_*` | Build → Sandboxes; see [`SANDBOX_ADMIN.md`](SANDBOX_ADMIN.md) |
| **UC-08 Support Hub (validation)** | When proving full platform surface | [`UC_08_GOVERNED_SUPPORT_HUB.md`](UC_08_GOVERNED_SUPPORT_HUB.md); UAT L17; Strata sample; preset `presets/enterprise/governed-support-hub/` |
| **UC-09 SQL / Data Ops** | When proving NL→SQL | [`UC_09_SQL_DATA_OPS.md`](UC_09_SQL_DATA_OPS.md); UAT L18; `fixtures/sql/meridian-mutual/` |
| **UC-10 / UC-11** | Deferred | Research desk / workflow automation docs only |
| **Prometheus / Grafana** | `make observability-up` | Opt-in; not required for core |
| **Platform assistant** | Auto on boot | Agent `gratia-assistant` + platform tools |
| **Internal autoscaling** | Off by default | Settings; do not combine with K8s HPA |
| **RSS / cloud knowledge sources** | Per-source config | Worker schedules sync jobs |

---

## Deployment paths

| Path | Audience | Doc |
|------|----------|-----|
| **Docker Compose** | Evaluators, VPS | [`deploy/compose/README.md`](../deploy/compose/README.md), [`DEPLOY_PROFILES.md`](DEPLOY_PROFILES.md) |
| **Linux binaries + Compose deps** | Bare metal | [`RELEASE_BINARIES.md`](RELEASE_BINARIES.md), [`DEPLOY.md`](DEPLOY.md) |
| **k3s-dev** | Contributors, sandboxes | [`deploy/k3s-dev/README.md`](../deploy/k3s-dev/README.md) |

---

## Architecture references

- Containers: [`C4.md`](C4.md)
- Sequences (chat, ingest, jobs): [`FLOWS.md`](FLOWS.md)
- Technical stack summary: [`ARCHITECTURE.md`](../ARCHITECTURE.md)
