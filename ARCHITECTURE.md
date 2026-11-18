# GratiaMesh — Architecture (summary)

> **Canonical state:** [`STATUS.md`](STATUS.md) (features) · [`docs/PRODUCT_MAP.md`](docs/PRODUCT_MAP.md) (core vs optional) · [`PUBLIC_ROADMAP.md`](PUBLIC_ROADMAP.md) (direction).
> This file is a **stable overview**, not a task backlog. Historical wave tables were removed to avoid contradicting `STATUS.md`.

---

## What it is

Single **Go monorepo** (`gratia-backend/`) with:

- **api** role — REST, OpenAI-compatible `/v1`, embedded Astro UI (`go:embed` → `internal/static/web/dist/`)
- **worker** role — background jobs (ingest, reindex, agent runs, eval, sync)
- **PostgreSQL 18** — data, vectors (pgvector), job queue, Bifrost config store
- **Bifrost** — LLM gateway (multi-provider)
- **SeaweedFS** — S3-compatible objects (knowledge, avatars, attachments)
- **Apache Tika** (optional) — document extraction when not using internal mode

Orchestration: **Chi** router, **cloudwego/eino** agents, hybrid RRF retrieval (vector + trigram + FTS).

Frontend: **Astro 5** + Tailwind v4, vanilla JS; admin Console at **`/admin/*`**.

---

## Diagrams and flows

| Doc | Content |
|-----|---------|
| [`docs/C4.md`](docs/C4.md) | Context, containers, components |
| [`docs/FLOWS.md`](docs/FLOWS.md) | Chat, ingest, jobs, eval |
| Root README | Container PNG |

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
- OpenAPI: `/openapi.json` · Swagger: `/docs`

Details: root [`README.md`](README.md) endpoints section.

---

## Security notes

- Seed admin `root` / `root` only for empty dev DB; rotate for production (`APP_ENV=production` enforces non-default password).
- Report vulnerabilities per [`SECURITY.md`](SECURITY.md).

---

## Internal planning

Feature execution plans and research notes live in **`docs/private/`** (gitignored, not on GitHub) and optionally on the maintainer VPS under `~/gratiamesh-private/`. Public docs index: [`docs/README.md`](docs/README.md).
