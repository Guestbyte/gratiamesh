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

## Architecture and product

| Document | Description |
|----------|-------------|
| [`../ARCHITECTURE.md`](../ARCHITECTURE.md) | Stack and structure (summary) |
| [`C4.md`](C4.md) | C4 diagrams |
| [`FLOWS.md`](FLOWS.md) | Sequence diagrams |
| [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) | OSS scope |
| [`WHY_GRATIAMESH.md`](WHY_GRATIAMESH.md) | Name (*gratia*), gratitude, learn-it-all |
| [`GTM_POSITIONING.md`](GTM_POSITIONING.md) | GTM pillars + founder-tone note |
| [`brand/README.md`](brand/README.md) | Brand / Grati mascot |
| [`brand-colors-gratia-mesh.md`](brand-colors-gratia-mesh.md) | Deep Mesh & Core Glow palette |
| [`PLAN_CONSOLE_UX_UI.md`](PLAN_CONSOLE_UX_UI.md) | Admin Console UX/UI analysis + unification plan |
| [`PLAN_AGENT_EDITOR_UX.md`](PLAN_AGENT_EDITOR_UX.md) | Agent editor jump-nav UX (punto 1; planned) |
| [`UAT_FIX_NOTES.md`](UAT_FIX_NOTES.md) | Living UAT apuntes + research (fixes pendientes de discutir) |
| [`ui-components.md`](ui-components.md) | UI component catalog |
| [`REPOSITORY_LAYOUT.md`](REPOSITORY_LAYOUT.md) | Repo tree |
| [`PLAN_DIRECT_LLM_UPSTREAM.md`](PLAN_DIRECT_LLM_UPSTREAM.md) | Bifrost optional: per-provider direct route (OpenRouter first) |

---

## Security and compliance

| Document | Description |
|----------|-------------|
| [`../SECURITY.md`](../SECURITY.md) | Vulnerability reporting |
| [`CRYPTO_POLICY.md`](CRYPTO_POLICY.md) | Seal-at-rest (WSE1/WSE2) |
| [`PLAN_SECRETS_KMS_MCP.md`](PLAN_SECRETS_KMS_MCP.md) | Vault KV + Go CDK KMS + MCP sandbox secrets (design) |
| [`ETHICAL_USE.md`](ETHICAL_USE.md) | Responsible use |
| [`GUARDRAILS_RULES.md`](GUARDRAILS_RULES.md) | Guardrails schema |
