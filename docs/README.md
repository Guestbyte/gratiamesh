# Documentation index (public)

Published documentation for GratiaMesh OSS.

---

## Start

| Document | Description |
|----------|-------------|
| [`ONBOARDING.md`](ONBOARDING.md) | Compose-first install + contributor paths |
| [`PRODUCT_MAP.md`](PRODUCT_MAP.md) | Core vs optional modules |
| [`DEPLOY_PROFILES.md`](DEPLOY_PROFILES.md) | Compose profiles and minimal stack |
| [`../PUBLIC_ROADMAP.md`](../PUBLIC_ROADMAP.md) | Public roadmap summary |

---

## Operate and deploy

| Document | Description |
|----------|-------------|
| [`DEPLOY.md`](DEPLOY.md) | Production deployment |
| [`OPERATIONS.md`](OPERATIONS.md) | Jobs, troubleshooting, maintenance (incluye §DB pool) |
| [`PGBOUNCER_PRODUCTION_K8S.md`](PGBOUNCER_PRODUCTION_K8S.md) | Propuesta PgBouncer (session mode; presupuesto conexiones) |
| [`RELEASE_BINARIES.md`](RELEASE_BINARIES.md) | api/worker Linux binaries |
| [`../deploy/compose/README.md`](../deploy/compose/README.md) | Docker Compose install |
| [`SANDBOX_ADMIN.md`](SANDBOX_ADMIN.md) | MCP sandboxes operations |
| [`OPERATOR_SKILL.md`](OPERATOR_SKILL.md) | External agent skill to operate a running instance |

---

## Develop

| Document | Description |
|----------|-------------|
| [`CONTRIBUTING.md`](CONTRIBUTING.md) | Endpoints, workers, UI pages |
| [`TESTING.md`](TESTING.md) | Make targets and prerequisites |
| [`EXTENDING_AGENTS.md`](EXTENDING_AGENTS.md) | eino, Bifrost, boundaries |
| [`CLI.md`](CLI.md) | gratiamesh CLI |
| [`PLATFORM_ASSISTANT.md`](PLATFORM_ASSISTANT.md) | Admin copilot tools |
| [`../deploy/k3s-dev/README.md`](../deploy/k3s-dev/README.md) | Advanced k3s dev |

---

## Evaluate and quality

| Document | Description |
|----------|-------------|
| [`FLOWS.md`](FLOWS.md) | Includes eval sequence (`flows/evals.d2`) |
| [`CLI.md`](CLI.md) | `gratiamesh eval …` (datasets, suites, runs, prompt-improve) |
| [`AGENT_RELIABILITY_SCORE_METHODOLOGY.md`](AGENT_RELIABILITY_SCORE_METHODOLOGY.md) | ARS scoring method (platform reliability, not model leaderboard) |

> User-facing eval hub (`EVALUATION.md`) is listed as a P0 gap in the Opik comparison doc.

---

## Architecture and product

| Document | Description |
|----------|-------------|
| [`../ARCHITECTURE.md`](../ARCHITECTURE.md) | Stack and structure (summary) |
| [`PLAN_GOVERNED_DP_API_MCP.md`](PLAN_GOVERNED_DP_API_MCP.md) | Governed Data Products API, OAuth 2.0 + PKCE, and MCP server |
| [`PLAN_HYBRID_SQL_RAG_DP.md`](PLAN_HYBRID_SQL_RAG_DP.md) | Hybrid SQL + RAG Data Products and production read gate |
| [`PLAN_FINOPS_AND_ADMIN_TRACES.md`](PLAN_FINOPS_AND_ADMIN_TRACES.md) | FinOps costs, cost centers and audited admin access to agent runs |
| [`C4.md`](C4.md) | C4 diagrams |
| [`FLOWS.md`](FLOWS.md) | Sequence diagrams |
| [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) | OSS scope |
| [`WHY_GRATIAMESH.md`](WHY_GRATIAMESH.md) | Name (*gratia*), gratitude, learn-it-all |
| [`UC_08_GOVERNED_SUPPORT_HUB.md`](UC_08_GOVERNED_SUPPORT_HUB.md) | UC-08 composition lab (Strata corpus, DP, memory, public tools, eval, channel) |
| [`UC_09_SQL_DATA_OPS.md`](UC_09_SQL_DATA_OPS.md) | UC-09 SQL / Data Ops (Meridian relational fixture) |
| [`UC_10_MULTI_AGENT_RESEARCH.md`](UC_10_MULTI_AGENT_RESEARCH.md) | UC-10 Multi-Agent Research (deferred) |
| [`UC_11_WORKFLOW_AUTOMATION.md`](UC_11_WORKFLOW_AUTOMATION.md) | UC-11 Workflow Automation (deferred) |
| [`brand/README.md`](brand/README.md) | Brand / Grati mascot |
| [`brand-colors-gratia-mesh.md`](brand-colors-gratia-mesh.md) | Deep Mesh & Core Glow palette |
| [`PLAN_CONSOLE_UX_UI.md`](PLAN_CONSOLE_UX_UI.md) | Admin Console UX/UI analysis + unification plan |
| [`PLAN_AGENT_EDITOR_UX.md`](PLAN_AGENT_EDITOR_UX.md) | Agent editor jump-nav UX (item 1; planned) |
| [`ui-components.md`](ui-components.md) | UI component catalog |
| [`REPOSITORY_LAYOUT.md`](REPOSITORY_LAYOUT.md) | Repo tree |
| [`PLAN_DECISION_TIERS_LAYA.md`](PLAN_DECISION_TIERS_LAYA.md) | Decision tiers T0–T3 + Laya/System-1 sidecar (proposal; VPS RAM note) |

---

## Security and compliance

| Document | Description |
|----------|-------------|
| [`../SECURITY.md`](../SECURITY.md) | Vulnerability reporting |
| [`ETHICAL_USE.md`](ETHICAL_USE.md) | Responsible use |
| [`GUARDRAILS_RULES.md`](GUARDRAILS_RULES.md) | Guardrails schema |
| [`PLAN_EU_COMPLIANCE.md`](PLAN_EU_COMPLIANCE.md) | GDPR / LOPDGDD and EU AI Act alignment: verdict per requirement and plan |
| [`DATA_PROCESSING.md`](DATA_PROCESSING.md) | What data is stored, retention, subprocessors |
| [`CRYPTO_POLICY.md`](CRYPTO_POLICY.md) | Encryption of secrets and object storage |
