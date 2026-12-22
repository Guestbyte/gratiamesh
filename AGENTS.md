# GratiaMesh — Contributor & Agent Guide

Compact reference for humans and AI coding agents working in this repository.
When in doubt, trust what runs (`Makefile`, `deploy/k3s-dev/Makefile`, `gratia-backend/go.mod`) over this file.

## What it is

GratiaMesh is a Go monorepo (Chi + eino + Bifrost + PostgreSQL 18 with pgvector). One codebase runs as **api** (REST + embedded Astro UI via `go:embed`) and **worker** (async jobs, ingest), selected with `GRATIA_ROLE`, plus optional MCP sandboxes. Apache-2.0.

- PostgreSQL is the single datastore: data, vectors (pgvector + pg_trgm, RRF), `background_jobs` queue + DLQ, Bifrost config.
- No Redis, no WebSocket (SSE), no microservices for core logic.
- Static Astro 5 + Tailwind v4 frontend, vanilla JS on the client (no React).

## Layout

```
├── Makefile · Dockerfile · .env.example · VERSION · CHANGELOG.md
├── deploy/compose/          # Docker Compose (recommended start)
├── deploy/k3s-dev/          # advanced dev env (k3s + Helm + Air)
├── docs/                    # public docs (index: docs/README.md)
├── gratia-backend/          # Go module `gratia`
│   ├── migrations/          # Goose SQL, embedded, run at startup
│   ├── queries/             # sqlc queries (no vector operators)
│   └── internal/            # agents, agentrun, jobs, handlers, db (generated), retrieval, llmgateway, knowledgesvc, tools, static/web/dist (build artifact)
├── gratia-frontend/         # Astro console (/admin) + end-user app (/app), Playwright e2e
├── gratiamesh-cli/          # CLI
├── presets/ · skills/ · fixtures/ · sandbox/
```

## Getting started

```bash
cp .env.example .env
# Docker Compose: see docs/ONBOARDING.md and deploy/compose/README.md
# or k3s-dev:
cd deploy/k3s-dev && make install && make mkcert-generate && make hosts-add && make dev
```

UI: https://gratiamesh.local/login — seed user `root` / `root` on new installs; rotate it immediately.

## Common commands (always via `make`; `make help` lists them)

```bash
DATABASE_URL='postgres://gratiamesh:gratiamesh@localhost:5432/gratiamesh?sslmode=disable&search_path=gratia,public' make test
make test-race          # before merging concurrency changes
make lint               # go vet (+ staticcheck if installed)
make sqlc-generate      # regenerate internal/db
make frontend-embed     # rebuild UI into the Go embed dir (Node >= 22.12)
make test-e2e           # Playwright
make build · make docker-build · make build-cli
```

Toolchain: Go 1.26.8+, Node 22.12+, PostgreSQL 18 with pgvector.

## Conventions

**Go**
- Wrap errors with `fmt.Errorf("context: %w", err)`; `context.Context` is the first parameter and is propagated.
- Timeouts on every LLM/vector call; fan out with `errgroup.WithContext`.
- Define interfaces where they are consumed.

**Boundaries**
- `internal/agents/*` must not import `pgx`, `sqlc`, `internal/db` or `internal/repository` (only `internal/agents/memory` may). Check: `cd gratia-backend && go test ./internal/agents/ -run TestBoundaryAgentsNoPersistence`.

**SQL**
- CRUD: `queries/*.sql` → `make sqlc-generate` → `internal/db` (never hand-edit).
- Vector operators (`<=>`, `<->`, `<#>`) only in `internal/repository/vectorrepo/` with pure pgx.
- Migrations: `migrations/NNNNN_description.sql` (Goose up/down).

**UI**
- `prerender = true`, vanilla JS with `<script is:inline>`.
- Confirmations use `window.gmConfirm({...})`, never `window.confirm/alert/prompt`.
- `internal/static/web/dist` is generated; edit `gratia-frontend/src` and run `make frontend-embed`.

**Commits**
- Conventional Commits in English.
- DCO required: `git commit -s` (see docs/CONTRIBUTING.md).
- `fix:` → patch, `feat:` → minor in `VERSION`, with a `CHANGELOG.md` entry.

## Docs

- [README.md](README.md) · [ARCHITECTURE.md](ARCHITECTURE.md) · [PUBLIC_ROADMAP.md](PUBLIC_ROADMAP.md) · [SECURITY.md](SECURITY.md)
- [docs/README.md](docs/README.md) (index) · [docs/CONTRIBUTING.md](docs/CONTRIBUTING.md) · [docs/TESTING.md](docs/TESTING.md) · [docs/EXTENDING_AGENTS.md](docs/EXTENDING_AGENTS.md) · [docs/DEPLOY.md](docs/DEPLOY.md) · [docs/CLI.md](docs/CLI.md)
- Runtime OpenAPI: `/openapi.json`, Swagger UI: `/docs`.
