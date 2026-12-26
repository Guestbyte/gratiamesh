# GratiaMesh — Architecture (summary)

> **Canonical state:** [`docs/PRODUCT_MAP.md`](docs/PRODUCT_MAP.md) (core vs optional) · [`PUBLIC_ROADMAP.md`](PUBLIC_ROADMAP.md) (direction) · [`docs/README.md`](docs/README.md) (full docs index).
> This file is a **stable overview**, not a task backlog.

---

## What it is

Single **Go monorepo** (`gratia-backend/`) with:

- **api** role — REST, OpenAI-compatible `/v1`, Gold semantic catalog (`lookup_definition`, `list_certified_objects`), embedded Astro UI (`go:embed` → `internal/static/web/dist/`)
- **worker** role — background jobs (ingest, reindex, agent runs, eval, sync, webhooks)
- **PostgreSQL 18** — app data, vectors (`pgvector`), job queue (`background_jobs`), optional Bifrost config store
- **LLM routing** — direct provider routing (e.g. OpenRouter) or optional **Bifrost** multi-provider gateway
- **SeaweedFS** — S3-compatible objects (knowledge, avatars, attachments)
- **Optional profiles & services** — AI Memory (`--profile memory`), Sandbox Operator + MCP (`--profile sandbox`), Apache Tika (document extraction), OIDC IdP

Orchestration: **Chi** router, **cloudwego/eino** agents, hybrid RRF retrieval (vector + trigram + FTS).

Frontend: **Astro 5** + Tailwind v4, vanilla JS; admin Console at **`/admin/*`**, end-user chat at **`/app/*`**.

---

## Diagrams and flows

| Doc | Content |
|-----|---------|
| [`docs/architecture.mmd`](docs/architecture.mmd) / [`docs/assets/architecture.svg`](docs/assets/architecture.svg) | High-level architecture (Mermaid source + SVG) |
| [`docs/C4.md`](docs/C4.md) | Context, containers, components |
| [`docs/FLOWS.md`](docs/FLOWS.md) | Chat, ingest, jobs, eval |

---

## Repository layout

See [`docs/REPOSITORY_LAYOUT.md`](docs/REPOSITORY_LAYOUT.md). CLI module: `gratiamesh-cli/`. Frontend source: `gratia-frontend/`.

---

## Install (default)

**Docker Compose** without clone: [`deploy/compose/README.md`](deploy/compose/README.md) · [`docs/ONBOARDING.md`](docs/ONBOARDING.md).

Contributors: clone + `make bare-compose-up` or advanced [`deploy/k3s-dev/`](deploy/k3s-dev/README.md).

---

## API surface (high level)

- System: `/health`, `/api/v1/version`, `/api/v1/ready`, `/metrics` (restricted)
- Auth: `/api/v1/auth/*`
- Domain CRUD: `/api/v1/agents`, `knowledge`, `tools`, `users`, …
- Chat: agent sessions, `/v1/responses`, `/v1/chat/completions`
- Data Products: `/api/v1/data-products/*` (governed records, SQL, hybrid Knowledge search), `/api/v1/mcp`, OAuth 2.0 + PKCE
- OpenAPI: `/openapi.json` · Swagger: `/docs`

Details: root [`README.md`](README.md).

---

## Security notes

- Seed admin `root` / `root` only for empty dev DB; rotate for production (`APP_ENV=production` enforces non-default password).
- Report vulnerabilities per [`SECURITY.md`](SECURITY.md).
