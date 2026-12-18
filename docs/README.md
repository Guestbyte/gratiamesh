# Documentation index (public)

Published documentation for GratiaMesh OSS. **Internal plans and research** are not on GitHub; maintainers keep `docs/private/` locally and/or `~/gratiamesh-private/` on the ops VPS (see [`private/README.md`](private/README.md), [`INTERNAL_DOCUMENTATION.md`](INTERNAL_DOCUMENTATION.md)).

---

## Start

| Document | Description |
|----------|-------------|
| [`ONBOARDING.md`](ONBOARDING.md) | Compose-first install + contributor paths |
| [`PRODUCT_MAP.md`](PRODUCT_MAP.md) | Core vs optional modules |
| [`DEPLOY_PROFILES.md`](DEPLOY_PROFILES.md) | Compose profiles and minimal stack |
| [`../STATUS.md`](../STATUS.md) | Current feature state |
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
| [`BENCHMARK_VPS_OVH.md`](BENCHMARK_VPS_OVH.md) | VPS HTTP/PG load benchmark (k6, reproducible) |
| [`EXTENDING_AGENTS.md`](EXTENDING_AGENTS.md) | eino, Bifrost, boundaries |
| [`CLI.md`](CLI.md) | gratiamesh CLI |
| [`PLATFORM_ASSISTANT.md`](PLATFORM_ASSISTANT.md) | Admin copilot tools |
| [`../deploy/k3s-dev/README.md`](../deploy/k3s-dev/README.md) | Advanced k3s dev |

---

## Evaluate and quality

| Document | Description |
|----------|-------------|
| [`OPIK_VS_GRATIAMESH_GAPS.md`](OPIK_VS_GRATIAMESH_GAPS.md) | Gaps vs Opik (README/docs format + eval/results); prioritized backlog |
| [`FLOWS.md`](FLOWS.md) | Includes eval sequence (`flows/evals.d2`) |
| [`CLI.md`](CLI.md) | `gratiamesh eval …` (datasets, suites, runs, prompt-improve) |
| [`AGENT_RELIABILITY_SCORE_METHODOLOGY.md`](AGENT_RELIABILITY_SCORE_METHODOLOGY.md) | ARS scoring method (platform reliability, not model leaderboard) |

> User-facing eval hub (`EVALUATION.md`) is listed as a P0 gap in the Opik comparison doc.

---

## Architecture and product

| Document | Description |
|----------|-------------|
| [`../ARCHITECTURE.md`](../ARCHITECTURE.md) | Stack and structure (summary) |
| [`C4.md`](C4.md) | C4 diagrams |
| [`FLOWS.md`](FLOWS.md) | Sequence diagrams |
| [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) | OSS scope |
| [`WHY_GRATIAMESH.md`](WHY_GRATIAMESH.md) | Name (*gratia*), gratitude, learn-it-all |
| [`GTM_POSITIONING.md`](GTM_POSITIONING.md) | GTM pillars + founder-tone note |
| [`UC_08_GOVERNED_SUPPORT_HUB.md`](UC_08_GOVERNED_SUPPORT_HUB.md) | UC-08 composition lab (Strata corpus, DP, memory, public tools, eval, channel) |
| [`UC_08_STRATA_VPS_RUNBOOK.md`](UC_08_STRATA_VPS_RUNBOOK.md) | UC-08 VPS: Strata full load waves → knowledge smoke → agent → eval |
| [`UC_09_SQL_DATA_OPS.md`](UC_09_SQL_DATA_OPS.md) | UC-09 SQL / Data Ops (Meridian relational fixture) |
| [`UC_10_MULTI_AGENT_RESEARCH.md`](UC_10_MULTI_AGENT_RESEARCH.md) | UC-10 Multi-Agent Research (deferred) |
| [`UC_11_WORKFLOW_AUTOMATION.md`](UC_11_WORKFLOW_AUTOMATION.md) | UC-11 Workflow Automation (deferred) |
| [`brand/README.md`](brand/README.md) | Brand / Grati mascot |
| [`brand-colors-gratia-mesh.md`](brand-colors-gratia-mesh.md) | Deep Mesh & Core Glow palette |
| [`PLAN_CONSOLE_UX_UI.md`](PLAN_CONSOLE_UX_UI.md) | Admin Console UX/UI analysis + unification plan |
| [`PLAN_AGENT_EDITOR_UX.md`](PLAN_AGENT_EDITOR_UX.md) | Agent editor jump-nav UX (punto 1; planned) |
| [`UAT_FIX_NOTES.md`](UAT_FIX_NOTES.md) | Living UAT apuntes + research (fixes pendientes de discutir) |
| [`ui-components.md`](ui-components.md) | UI component catalog |
| [`REPOSITORY_LAYOUT.md`](REPOSITORY_LAYOUT.md) | Repo tree |
| [`PLAN_DIRECT_LLM_UPSTREAM.md`](PLAN_DIRECT_LLM_UPSTREAM.md) | Bifrost optional: per-provider direct route (OpenRouter first) |
| [`PLAN_DECISION_TIERS_LAYA.md`](PLAN_DECISION_TIERS_LAYA.md) | Decision tiers T0–T3 + Laya/System-1 sidecar (proposal; VPS RAM note) |

---

## Security and compliance

| Document | Description |
|----------|-------------|
| [`../SECURITY.md`](../SECURITY.md) | Vulnerability reporting |
| [`INFORME_DEFENSA_TECNICA.md`](INFORME_DEFENSA_TECNICA.md) | Technical defense: performance, security, scale, rate limit |
| [`ETHICAL_USE.md`](ETHICAL_USE.md) | Responsible use |
| [`GUARDRAILS_RULES.md`](GUARDRAILS_RULES.md) | Guardrails schema |
