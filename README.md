# GratiaMesh

> Unified **Go platform** (monorepo, **Chi + eino + Bifrost + PostgreSQL 18**): **api** pods serve the embedded Astro UI; **worker** pods run background jobs; optional **MCP sandbox** pods. Full stack:
- **HTTP router**: `go-chi/chi/v5` with standard middleware
- **AI orchestration**: `cloudwego/eino` (agents, RAG, memory)
- **LLM Gateway**: Bifrost OSS with shared PostgreSQL
- **DB**: `pgx/v5` + `sqlc` (CRUD) + pure `pgx` (vector)
- **Vector search**: `pgvector` + `pg_trgm` + RRF
- **Queue + cron**: PostgreSQL `background_jobs` + `internal/jobs`
- **Auth**: Argon2id + JWT with `SameSite=Strict` cookies
- **Observability**: OpenTelemetry + Prometheus (opt-in)
- **Frontend**: Astro static embedded in binary
- **Extraction**: Apache Tika via REST

## Architecture

![GratiaMesh C4 containers: ingress, api, worker, PostgreSQL, SeaweedFS, Bifrost](docs/assets/c4-containers.png)

C4 model (context, containers, API and worker components): [`docs/C4.md`](docs/C4.md). One binary, two roles (`GRATIA_ROLE=api|worker`). Functional sequences: [`docs/FLOWS.md`](docs/FLOWS.md).

## Quick start — install with Docker Compose

On Ubuntu, install Docker Engine and the Compose v2 plugin. You do not clone the repository and nothing is compiled on the machine. Write `.env` once (secrets plus local or public settings). Full guide: [`deploy/compose/README.md`](deploy/compose/README.md) · [`.env.example`](deploy/compose/.env.example).

**Local (HTTP on loopback):**

```bash
curl -fsSL https://raw.githubusercontent.com/Guestbyte/gratiamesh/main/deploy/compose/docker-compose.yml -o docker-compose.yml

cat << EOF > .env
JWT_SECRET=$(openssl rand -base64 32)
GRATIA_MCP_PUBLISH_KEY=$(openssl rand -hex 24)
AI_MEMORY_ROOT_TOKEN=aim_$(openssl rand -hex 24)
AI_MEMORY_TOKEN_PEPPER=$(openssl rand -base64 32)
GRATIA_COOKIE_SECURE=false
GRATIA_PUBLIC_BASE_URL=http://127.0.0.1:8080
EOF
chmod 600 .env

docker compose --profile memory up -d
```

Console: http://127.0.0.1:8080/admin/login — default seed is `root` / `root` on **new installs only**; change it after the first login.

**Public VPS** (DNS A/AAAA → server IP, firewall allows 22, 80, 443):

```bash
curl -fsSL https://raw.githubusercontent.com/Guestbyte/gratiamesh/main/deploy/compose/docker-compose.yml -o docker-compose.yml

cat << EOF > .env
JWT_SECRET=$(openssl rand -base64 32)
GRATIA_MCP_PUBLISH_KEY=$(openssl rand -hex 24)
AI_MEMORY_ROOT_TOKEN=aim_$(openssl rand -hex 24)
AI_MEMORY_TOKEN_PEPPER=$(openssl rand -base64 32)
GRATIA_PUBLIC_HOST=vps.example.com
GRATIA_PUBLIC_BASE_URL=https://vps.example.com
GRATIA_COOKIE_SECURE=true
ACME_EMAIL=admin@example.com
EOF
chmod 600 .env

docker compose --profile memory --profile public up -d
```

After the setup wizard changes the `root` password, add `APP_ENV=production` to `.env` and run `docker compose --profile memory --profile public up -d` again.

Keep `.env`. Regenerating secrets breaks sessions and the ai-memory volume.

Stop it (volumes are kept):

```bash
docker compose --profile memory --profile public down
```

[`deploy/compose/docker-compose.yml`](deploy/compose/docker-compose.yml) runs Postgres, Bifrost, SeaweedFS, ai-memory, api, worker, and optional Caddy (profile `public`). The API listens on `127.0.0.1:8080` only; Caddy serves HTTPS on 80/443 when the public profile is enabled. Helper: [`scripts/install-compose.sh`](scripts/install-compose.sh) · `make compose-up` from a checkout.

## Quick start (contributors — k3s + hot reload)

Local environment: **k3s + Helm** in `deploy/k3s-dev/`.

```bash
cp .env.example .env          # OPENROUTER_API_KEY for make seed (optional)
cd deploy/k3s-dev
make install                  # k3s single-node (first time)
make mkcert-install && make mkcert-generate
make hosts-add
make dev                      # golang:1.26-alpine + air + bind-mount
make seed                     # optional: LLMs, knowledge and demo agents
```

**URLs:**
- API + embedded UI: https://gratiamesh.local
- OpenAI-compatible: https://gratiamesh.local/v1 (Bearer `sl_*`) — **recommended:** `POST /v1/responses`; legacy: `POST /v1/chat/completions`
- Seed login (new empty DB only): `root` / `root` — rotate after first login

Full guide: [`deploy/k3s-dev/README.md`](deploy/k3s-dev/README.md).

## Default administrator user (new installs)

When starting with an **empty** database, migration `00001_init.sql` creates one administrator:

- **Email**: `root`
- **Password**: `root`
- **Role**: `admin`

That pair is a **bootstrap seed for new installations**, not a shared password for a hosted demo or a public VPS. Change it (or replace the user) before any real use.

Login (local / your own deploy):
```bash
curl -sk -X POST https://gratiamesh.local/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"email":"root","password":"root"}'
```

> **Security note**: With `APP_ENV=production` (or `prod`), api and worker refuse to boot while that user's password is still `root`. Dev (`APP_ENV=development`) and an unset `APP_ENV` keep the seed login for local work.

## Documentation

**Start here:** [`docs/ONBOARDING.md`](docs/ONBOARDING.md) (Docker Compose first) · full index [`docs/README.md`](docs/README.md) · site: [gratiamesh.com](https://gratiamesh.com).

Internal maintainer plans are **not** in this GitHub tree (`docs/private/` is gitignored; see [`docs/INTERNAL_DOCUMENTATION.md`](docs/INTERNAL_DOCUMENTATION.md)).

| Document | Description |
|----------|-------------|
| `docs/OPEN_SOURCE_STRATEGY.md` | Open Max + services model, person-centered AI ethics |
| `docs/ETHICAL_USE.md` | Responsible platform use (secular criteria) |
| `docs/GUARDRAILS_RULES.md` | Rules schema (`token_quota`, allowlists, …) |
| `docs/EDUCATION_QUICKSTART.md` | Quickstart for education, NGOs and SMEs |
| `presets/education/` | Pre-built packs (tutor, exam-mode, literacy) |
| `PUBLIC_ROADMAP.md` | Summarized public roadmap |
| `LICENSE` | Apache-2.0 (GratiaMesh Core) |
| `SECURITY.md` | Responsible vulnerability reporting |
| `STATUS.md` | Current POC state, implemented features |
| `ARCHITECTURE.md` | Technical decisions, structure, roadmap |
| `docs/C4.md` | C4 diagrams: context, containers, components, Docker and k3s deployment |
| `docs/ARCHITECTURE.d2` | Earlier communication sketch (container view is `docs/c4/containers.puml`) |
| `docs/FLOWS.md` | Functional sequence diagrams for chat, agents, knowledge, models, tools, evals, jobs, webhooks |
| `PARITY_REPORT.md` | Internal maturity comparison (historical reference) |
| `docs/DEPLOY.md` | Production deployment guide |
| `deploy/k3s-dev/README.md` | Local development environment (k3s + Helm + air) |
| `docs/OPERATIONS.md` | Monitoring, troubleshooting, maintenance |
| `docs/CONTRIBUTING.md` | How to add endpoints, workers, UI pages |
| `docs/ONBOARDING.md` | Compose-first install and contributor paths |
| `docs/PRODUCT_MAP.md` | Core platform vs optional modules |
| `docs/DEPLOY_PROFILES.md` | Compose profiles and minimal stack |
| `gratia-frontend/docs/UI_PLAN.md` | 14-page Astro plan + components |
| `docs/REPOSITORY_LAYOUT.md` | Repo structure after promoting v2 to root |

## Dynamic API documentation

- **OpenAPI JSON**: https://gratiamesh.local/openapi.json
- **Swagger UI**: https://gratiamesh.local/docs

The spec is generated at runtime from the Chi router, with no manual `swag init` steps or static files.

## Make commands

### Local development (k3s)

| Command | Where | Description |
|---------|-------|-------------|
| `make dev` | `deploy/k3s-dev/` | Install/upgrade chart (air + hot reload) |
| `make seed` | `deploy/k3s-dev/` | Import demo fixtures (LLMs, knowledge, agents) |
| `make logs-api` | `deploy/k3s-dev/` | API pod logs |
| `make port-forward-postgres` | `deploy/k3s-dev/` | Postgres on `localhost:5432` (for `make test`) |

### Repo root

| Command | Description |
|---------|-------------|
| `make test` | Go tests (`DATABASE_URL` + Postgres on `:5432`; see below) |
| `make test-v` | Verbose tests (all packages) |
| `make test-db` | Database tests (`internal/db`) |
| `make test-llmgateway` | llmgateway tests (`internal/llmgateway`) |
| `make lint` | `go vet` + `staticcheck` |
| `make build` | Compile `bin/gratia` binary (includes `frontend-embed`) |
| `make frontend-embed` | Build Astro + sync to `internal/static/web/dist` (**Node ≥ 22.12**) |
| `make test-e2e` | Playwright (`make test-e2e` delegates to k3s port-forward) |
| `make test-all` | lint + Go tests + E2E |
| `make verify-release` | test-all + build + docker-build + docker-smoke |
| `make build-cli` | Compile `gratiamesh` CLI |
| `make install-cli` | Install CLI to `/usr/local/bin/gratiamesh` |
### UI development (Tailwind v4 + Astro)

- After changes to `gratia-frontend/src/` or `public/lib/`: `make frontend-embed` (syncs `dist/`; the API pod with air recompiles the binary). Requires **Node ≥ 22.12** (Astro 5).
- E2E: in another terminal, `cd deploy/k3s-dev && make port-forward-api` → then `make test-e2e`.
- Go tests with k3s: `make port-forward-postgres` + `DATABASE_URL=postgres://gratiamesh:gratiamesh@localhost:5432/gratiamesh?sslmode=disable&search_path=gratia,public make test`.

## Tests (current state)

> **Requirement**: Go 1.26+ (see `make go-update` to update the system version)

| Package | Tests | Status |
|---------|-------|--------|
| `internal/db` | 4 (connect, user CRUD, app settings, agent CRUD) | ✅ PASS |
| `internal/llmgateway` | 9 (list models, cache, ensure provider, chat, usage, retry, reconcile all, reconcile single, last synced) | ✅ PASS |
| `internal/auth` | 3 (hash/verify password, token middleware, current user ID) | ✅ PASS |
| `internal/agents` | 1 (boundary agents no persistence) | ✅ PASS |
| `internal/agents/memory` | 1 (postgres message store) | ✅ PASS |
| `internal/handlers` | 16 (agent CRUD, serialization, health, version, compression, chunking, supervisor, auth, knowledge, dashboard, RSS probe/sync) | ✅ PASS |
| `internal/knowledgesvc` | 10 (RSS parse, probe, metadata, min) | ✅ PASS |

**Command**: `make test` (runs with Go 1.26.8, no sudo required)

## Go toolchain

The project uses Go **1.26.8** (`go.mod`). Prefer a system or user install:

```bash
make go-update                 # sudo → /usr/local/go
# or without sudo:
# extract go1.26.8 to ~/sdk/go1.26.8 and put it first on PATH
export PATH="$HOME/sdk/go1.26.8/bin:$PATH"
```

With `GOTOOLCHAIN=auto`, an older local Go can still download 1.26.8 when building this module.

```bash
make go-version
make test
go version   # expect go1.26.8
```

## Structure

```
gratia-backend/
├── cmd/gratia/main.go       # Entrypoint
├── internal/
│   ├── agents/              # eino graphs
│   ├── auth/                # Argon2id + JWT
│   ├── chat/               # Sessions, memory, SSE
│   ├── db/                  # GENERATED by sqlc (models, querier, CRUD)
│   ├── extraction/          # Tika client + chunker + eino indexer adapter
│   ├── handlers/            # Chi handlers (CRUD + proxy)
│   ├── http/                # Router, middleware, SPA fallback
│   ├── jobs/                # Background job workers (ingest, sync, reconcile)
│   ├── llmgateway/          # Gateway interface + Bifrost impl + reconciler
│   ├── retrieval/           # Hybrid RRF retriever + eino adapter
│   ├── repository/
│   │   └── vectorrepo/      # pure pgx (search, bulk upsert)
│   └── observability/       # OTel + Prometheus
├── migrations/              # Goose migrations (.sql)
├── queries/                 # sqlc input (NO vector operators)
├── internal/db/             # GENERATED by sqlc
├── internal/static/web/dist/  # Astro build output (go:embed)
├── sqlc.yaml               # sqlc config
├── go.mod / go.sum         # Dependencies
└── Makefile                # Make commands
```

## Endpoints (completed)

### Health / System
| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/health` | Status + PostgreSQL ping + extensions |
| GET | `/api/v1/version` | Service semantic version |
| GET | `/api/v1/ready` | Readiness check |
| GET | `/metrics` | Prometheus metrics |

### Auth
| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | `/api/v1/auth/register` | Register user |
| POST | `/api/v1/auth/login` | Login (JWT cookie) |
| POST | `/api/v1/auth/logout` | Logout (clears cookie) |
| GET | `/api/v1/auth/me` | Authenticated user |

### Users
| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/api/v1/users` | List users |
| GET | `/api/v1/users/{id}` | Get user |
| PUT | `/api/v1/users/{id}` | Update user |
| DELETE | `/api/v1/users/{id}` | Delete user |

### LLM providers (CRUD + catálogo)
| Method | Endpoint | Description |
|--------|----------|-------------|
| GET/POST | `/api/v1/llm` | List / create LLM |
| GET/PUT/DELETE | `/api/v1/llm/{id}` | LLM detail / update / delete |
| GET/POST/DELETE | `/api/v1/llm/{id}/avatar` | LLM avatar (PNG/JPEG/WebP ≤2 MB · SeaweedFS) |
| GET | `/api/v1/llm/catalog` | Model catalog (per use case) |
| POST | `/api/v1/llm/reconcile` | Reconcile LLMs ↔ Bifrost |

### Agents
| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/api/v1/agents` | List agents |
| POST | `/api/v1/agents` | Create agent |
| GET | `/api/v1/agents/{id}` | Agent detail |
| PUT | `/api/v1/agents/{id}` | Update agent |
| DELETE | `/api/v1/agents/{id}` | Delete agent |
| POST | `/api/v1/agents/{id}/run` | Run agent |
| GET/POST/DELETE | `/api/v1/agents/{id}/avatar` | Agent avatar (PNG/JPEG/WebP ≤2 MB · SeaweedFS) |

### Chat / Sessions
| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/api/v1/playground/sessions` | List user PlayGround sessions |
| POST | `/api/v1/playground/sessions` | Create session |
| GET | `/api/v1/playground/sessions/{id}` | Get session |
| PATCH | `/api/v1/playground/sessions/{id}` | Rename session |
| DELETE | `/api/v1/playground/sessions/{id}` | Delete session |
| GET | `/api/v1/playground/sessions/{id}/messages` | List messages |
| POST | `/api/v1/playground/sessions/{id}/messages` | Post message |

### Knowledge
| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/api/v1/knowledge` | List knowledge |
| POST | `/api/v1/knowledge` | Create knowledge |
| GET | `/api/v1/knowledge/{id}` | Get knowledge |
| PUT | `/api/v1/knowledge/{id}` | Update knowledge |
| DELETE | `/api/v1/knowledge/{id}` | Delete knowledge |
| POST | `/api/v1/knowledge/upload` | Upload file (Tika + chunking) |
| POST | `/api/v1/knowledge/{id}/reindex` | Reindex knowledge (202, worker) |
| POST | `/api/v1/knowledge/{id}/sync-s3` | Sync S3 |
| POST | `/api/v1/knowledge/{id}/sync-drive` | Sync Drive |
| POST | `/api/v1/knowledge/{id}/sync-git` | Sync Git |
| POST | `/api/v1/knowledge/{id}/sync-web` | Crawl web |
| POST | `/api/v1/knowledge/{id}/sync-rss` | Sync RSS feed (202, worker) |
| POST | `/api/v1/knowledge/git-probe` | Probe Git repo |
| POST | `/api/v1/knowledge/web-probe` | Probe seed URL |
| POST | `/api/v1/knowledge/rss-probe` | Probe RSS feed URL |
| POST | `/api/v1/knowledge/microsoft365-probe` | Probe SharePoint Graph (pre-create) |
| POST | `/api/v1/knowledge/{id}/sync-microsoft365` | Manual SharePoint sync |
| GET/POST | `/api/v1/knowledge/{id}/graph/nodes` | List / create nodes (`source_type=graph`) |
| GET/PUT/DELETE | `/api/v1/knowledge/{id}/graph/nodes/{node_id}` | Node CRUD |
| GET/POST | `/api/v1/knowledge/{id}/graph/edges` | List / create edges |
| DELETE | `/api/v1/knowledge/{id}/graph/edges/{edge_id}` | Delete edge |
| POST | `/api/v1/knowledge/{id}/graph/traverse` | BFS from node |
| GET | `/api/v1/knowledge/{id}/graph/mutations` | Async mutation history |
| POST | `/api/v1/knowledge/{id}/graph/mutations/{mid}/retry` | Retry failed mutation |

### Datasources
| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/api/v1/datasources` | List datasources |
| POST | `/api/v1/datasources` | Create datasource |
| GET | `/api/v1/datasources/{id}` | Get datasource |
| PUT | `/api/v1/datasources/{id}` | Update datasource |
| DELETE | `/api/v1/datasources/{id}` | Delete datasource |

### Dashboard / Admin
| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/api/v1/dashboard/stats` | Aggregated KPIs |
| GET | `/api/v1/admin/background-jobs?status=failed` | Failed jobs (see also `/api/v1/admin/background-jobs/bulk/*`) |

### Bifrost integration (providers, keys and chat)
| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/v1/models` | Available models from Bifrost |
| GET | `/v1/models/base` | Base model catalog (not editable) |
| GET | `/v1/providers` | Providers configured in the config store |
| GET | `/v1/providers/{name}` | Full provider configuration |
| POST | `/v1/providers` | Register **custom** provider in Bifrost |
| PUT | `/v1/providers/{name}` | Update provider (full payload required) |
| DELETE | `/v1/providers/{name}` | Delete provider |
| GET | `/v1/providers/keys` | All registered keys (mirror of `/api/keys`) |
| GET/POST/PUT/DELETE | `/v1/providers/{provider}/keys` | Per-provider key CRUD |
| POST | `/v1/responses` | **OpenAI Responses API** (recommended — LLM passthrough + native agents) |
| GET/DELETE | `/v1/responses/{id}` | Lifecycle (GM store for `resp_*`; Bifrost passthrough for LLM) |
| POST/GET/DELETE | `/v1/conversations` | Server-side conversation state for Responses |
| POST | `/v1/chat/completions` | OpenAI-compatible legacy (streaming supported) |

> Base providers shipped by Bifrost can only be managed via `GET`/`PUT`; they cannot be recreated with `POST` (Bifrost returns `409`).

> Default supported providers: `openai`, `azure`, `anthropic`, `bedrock`, `cohere`, `vertex`, `vllm`, `mistral`, `ollama`, `groq`, `sgl`, `parasail`, `perplexity`, `replicate`, `cerebras`, `gemini`, `openrouter`, `elevenlabs`, `huggingface`, `nebius`, `xai`, `runway`, `fireworks`.

#### Reference cURL

```bash
# Register custom provider (e.g. openrouter)
curl 'http://localhost:8082/api/providers' \
  -H 'Content-Type: application/json' \
  --data-raw '{"provider":"openrouter"}'

# Create key for a provider
curl 'http://localhost:8082/api/providers/openrouter/keys' \
  -H 'Content-Type: application/json' \
  --data-raw '{
    "id":"d4cc19b3-514c-4bc2-a33c-4f99931fe11d",
    "name":"key",
    "value":{"value":"sk-or-...","env_var":"","from_env":false},
    "models":["*"],
    "blacklisted_models":[],
    "weight":1,
    "enabled":true
  }'

# Responses API (recommended)
curl -sk 'https://gratiamesh.local/v1/responses' \
  -H 'Content-Type: application/json' \
  -H 'Authorization: Bearer sl_YOUR_API_KEY' \
  --data-raw '{
    "model":"your-llm-indicator",
    "input":"tell me a short joke",
    "stream":false
  }'

# Chat completions (legacy compat)
curl -sk 'https://gratiamesh.local/v1/chat/completions' \
  -H 'Content-Type: application/json' \
  --data-raw '{
    "model":"openrouter/google/gemini-3.1-flash-lite",
    "stream":false,
    "messages":[
      {"role":"system","content":"You are interacting through GratiaMesh ↔ Bifrost test harness."},
      {"role":"user","content":"openrouter/google/gemini-3.1-flash-lite"},
      {"role":"assistant","content":"Acknowledged."},
      {"role":"user","content":"tell me a joke"}
    ]
  }'
```

## Completed tasks

### Wave 1: Foundation
| Task | Description | Status |
|------|-------------|--------|
| T1 | Go scaffolding + Chi + config | ✅ |
| T1.5 | Astro embedded (embed.FS) | ✅ |
| T2 | Custom PostgreSQL (pgvector, pg_trgm, pgcrypto) | ✅ |
| T3 | Bifrost + PG ConfigStore | ✅ |
| T4 | Auth Argon2id + JWT | ✅ |
| T5 | Database layer (sqlc + pgx + goose + pgvector) | ✅ |
| T0.5 | Stub API layer | ✅ |

### Wave 2: Core
| Task | Description | Status |
|------|-------------|--------|
| T6 | LLM management | ✅ |
| T7 | Bifrost integration (Gateway + Reconciler) | ✅ |
| T8 | Agents CRUD + eino graph | ⏳ (CRUD complete; eino graph stubs) |
| T9 | Knowledge: Tika + chunking | ✅ |
| T10 | Knowledge: embeddings + HNSW | ⏳ (tables ready; missing Bifrost embeddings integration) |
| T11 | Knowledge: hybrid retriever (RRF) | ⏳ (vectorrepo stub) |
| T12 | Datasources: SQL probe | ✅ |
| T13 | GratiaMesh dashboard | ✅ |

### Wave 3: Async + Streaming
| Task | Description | Status |
|------|-------------|--------|
| T14 | SSE streaming `/v1/chat/completions` | ✅ (via Gateway) |
| T15 | background_jobs runner + DLQ | ⏳ (workers stub; missing real River + DLQ middleware) |
| T16 | Rate limiting middleware | ✅ |
| T17 | Observability (OTel + Jaeger) | ⏳ (tracer init; missing Jaeger profile + metrics) |
| T18 | gzip/brotli compression (no SSE) | ✅ |

## Environment variables

See `.env.example`. Highlights:

- `DATABASE_URL` — PostgreSQL with gratia schema (default: `postgres://gratia:gratia@localhost:5432/gratia?sslmode=disable&search_path=gratia`)
- `BIFROST_BASE_URL` — base HTTP to Bifrost (compose: `http://bifrost:8080`)
- `BIFROST_API_KEY` — API key for Bifrost communication (optional)
- `BIFROST_DB_PASSWORD` — bifrost role password (Docker init scripts)
- `TIKA_BASE_URL` — Apache Tika (`http://tika:9998`)

## Clean Postgres

If you change init scripts or schema:
```bash
make dev-down
docker volume rm v2_gratia_pgdata 2>/dev/null || true
make dev
```

## Architecture decisions (ADRs)

| ID | Decision | Document |
|----|----------|-----------|
| D1 | Astro embedded in Go binary (no parallel service) | Agent plan |
| D2 | `eino` vs `langchaingo` | Agent plan |
| D3 | Chi vs Echo/Gin/Fiber | Agent plan |
| D4 | Single PostgreSQL + minimal extensions | Agent plan |
| D5 | Bifrost OSS on shared PG | Agent plan |
| D12 | sqlc 90% + pgx 10% (vector) | Agent plan |

Full reference: `.sisyphus/plans/gratia-v2-go-bifrost-poc-mejorado.md`
