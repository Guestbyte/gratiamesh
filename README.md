# GratiaMesh

> Stack Python (FastAPI) archivado en [`legacy/python-v1/`](legacy/python-v1/). Tag: `legacy/python-v1-final`.

Backend Go monolítico (**Chi + eino + Bifrost + PostgreSQL 17**) que sirve la UI Astro embebida. Stack completo:
- **HTTP router**: `go-chi/chi/v5` con middleware estándar
- **Orquestación IA**: `cloudwego/eino` (agentes, RAG, memoria)
- **LLM Gateway**: Bifrost OSS con PostgreSQL compartido
- **DB**: `pgx/v5` + `sqlc` (CRUD) + `pgx` puro (vectoriales)
- **Vector search**: `pgvector` + `pg_trgm` + RRF
- **Queue + cron**: PostgreSQL `background_jobs` + `internal/jobs`
- **Auth**: Argon2id + JWT con cookies `SameSite=Strict`
- **Observabilidad**: OpenTelemetry + Prometheus (opt-in)
- **Frontend**: Astro static embebido en binario
- **Extracción**: Apache Tika vía REST

## Quick start (desarrollo local — k3s)

Entorno local: **k3s + Helm** en `deploy/k3s-dev/`.

```bash
cp .env.example .env          # OPENROUTER_API_KEY para make seed (opcional)
cd deploy/k3s-dev
make install                  # k3s single-node (primera vez)
make mkcert-install && make mkcert-generate
make hosts-add
make dev                      # golang:1.25-alpine + air + bind-mount
make seed                     # opcional: LLMs, knowledge y agentes demo
```

**URLs:**
- API + UI embebida: https://gratiamesh.local
- OpenAI-compatible: https://gratiamesh.local/v1 (Bearer `sl_*`) — **recommended:** `POST /v1/responses`; legacy: `POST /v1/chat/completions`
- Login seed: `root` / `root`

Guía completa: [`deploy/k3s-dev/README.md`](deploy/k3s-dev/README.md).

## Usuario administrador por defecto

Al arrancar con una base de datos vacía, la migración `00001_init.sql` crea automáticamente un usuario administrador:

- **Email**: `root`
- **Password**: `root`
- **Role**: `admin`

Login:
```bash
curl -sk -X POST https://gratiamesh.local/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"email":"root","password":"root"}'
```

> **Nota de seguridad**: En producción, cambiar inmediatamente la contraseña del usuario `root` o eliminarlo tras crear un nuevo admin.

## Documentación

| Documento | Descripción |
|-----------|-------------|
| `docs/PRODUCT_STRATEGY.md` | North star: contexto gobernado, pilares, ICP |
| `docs/PLAN_USE_CASES.md` | Casos de uso UC-01/02, wedge, KPIs, investigación |
| `docs/OPEN_SOURCE_STRATEGY.md` | Modelo Open Core, marco ético IA centrada en la persona, matriz Core vs Enterprise |
| `docs/ETHICAL_USE.md` | Uso responsable de la plataforma (criterios laicos) |
| `docs/GUARDRAILS_RULES.md` | Esquema de rules (`token_quota`, allowlists, …) |
| `docs/EDUCATION_QUICKSTART.md` | Quickstart para educación, ONG y PYME |
| `presets/education/` | Packs precreados (tutor, exam-mode, alfabetización) |
| `TODO.md` | Backlog priorizado (P0–P3) + índice de planes |
| `docs/TODO_DEFERRED.md` | Backlog largo plazo (tools, sandbox, marketplace, …) |
| `LICENSE` | Apache-2.0 (GratiaMesh Core) |
| `SECURITY.md` | Reporte responsable de vulnerabilidades |
| `STATUS.md` | Estado actual del POC, features implementadas |
| `ARCHITECTURE.md` | Decisiones técnicas, estructura, roadmap |
| `PARITY_REPORT.md` | Comparativa interna de madurez (referencia histórica) |
| `docs/DEPLOY.md` | Guía de despliegue en producción |
| `deploy/k3s-dev/README.md` | Entorno de desarrollo local (k3s + Helm + air) |
| `docs/OPERATIONS.md` | Monitoreo, troubleshooting, mantenimiento |
| `docs/CONTRIBUTING.md` | Cómo añadir endpoints, workers, páginas UI |
| `gratia-frontend/docs/UI_PLAN.md` | Plan de 14 páginas Astro + componentes |
| `docs/REPOSITORY_LAYOUT.md` | Estructura del repo tras promover v2 a raíz |

## Documentación dinámica de la API

- **OpenAPI JSON**: https://gratiamesh.local/openapi.json
- **Swagger UI**: https://gratiamesh.local/docs

La especificación se genera en tiempo de ejecución a partir del router Chi, sin pasos manuales de `swag init` ni archivos estáticos.

## Comandos Make

### Desarrollo local (k3s)

| Comando | Dónde | Descripción |
|---------|-------|-------------|
| `make dev` | `deploy/k3s-dev/` | Instala/actualiza chart (air + hot reload) |
| `make seed` | `deploy/k3s-dev/` | Importa fixture demo (LLMs, knowledge, agentes) |
| `make logs-api` | `deploy/k3s-dev/` | Logs del pod API |
| `make port-forward-postgres` | `deploy/k3s-dev/` | Postgres en `localhost:5432` (para `make test`) |

### Raíz del repo

| Comando | Descripción |
|---------|-------------|
| `make test` | Tests Go (`DATABASE_URL` + Postgres en `:5432`; ver abajo) |
| `make test-v` | Tests con verbose (all packages) |
| `make test-db` | Tests de database (`internal/db`) |
| `make test-llmgateway` | Tests de llmgateway (`internal/llmgateway`) |
| `make lint` | `go vet` + `staticcheck` |
| `make build` | Compila binario `bin/gratia` (incluye `frontend-embed`) |
| `make frontend-embed` | Build Astro + sync a `internal/static/web/dist` (**Node ≥ 22.12**) |
| `make test-e2e` | Playwright (`make test-e2e` delega a k3s port-forward) |
| `make test-all` | lint + Go tests + E2E |
| `make verify-release` | test-all + build + docker-build + docker-smoke |
| `make build-cli` | Compila CLI `gratiamesh` |
| `make install-cli` | Instala CLI en `/usr/local/bin/gratiamesh` |
### Desarrollo UI (Tailwind v4 + Astro)

- Tras cambios en `gratia-frontend/src/` o `public/lib/`: `make frontend-embed` (sincroniza `dist/`; el pod API con air recompila el binario). Requiere **Node ≥ 22.12** (Astro 5).
- E2E: en otra terminal, `cd deploy/k3s-dev && make port-forward-api` → luego `make test-e2e`.
- Tests Go con k3s: `make port-forward-postgres` + `DATABASE_URL=postgres://gratiamesh:gratiamesh@localhost:5432/gratiamesh?sslmode=disable&search_path=gratia,public make test`.

## Tests (estado actual)

> **Requisito**: Go 1.25+ (ver `make go-update` para actualizar del sistema)

| Paquete | Tests | Estado |
|---------|-------|--------|
| `internal/db` | 4 (connect, user CRUD, app settings, agent CRUD) | ✅ PASS |
| `internal/llmgateway` | 9 (list models, cache, ensure provider, chat, usage, retry, reconcile all, reconcile single, last synced) | ✅ PASS |
| `internal/auth` | 3 (hash/verify password, token middleware, current user ID) | ✅ PASS |
| `internal/agents` | 1 (boundary agents no persistence) | ✅ PASS |
| `internal/agents/memory` | 1 (postgres message store) | ✅ PASS |
| `internal/handlers` | 16 (agent CRUD, serialization, health, version, compression, chunking, supervisor, auth, knowledge, dashboard, RSS probe/sync) | ✅ PASS |
| `internal/knowledgesvc` | 10 (RSS parse, probe, metadata, min) | ✅ PASS |

**Comando**: `make test` (ejecuta con Go 1.25 cached, no requiere sudo)

## Go toolchain

El proyecto usa Go 1.25 (requerido por `pgx/v5.9.2`). Ya está descargado y cacheado en el módulo Go:

```
/home/fortiz/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.25.10.linux-amd64/bin/go
```

El **Makefile** usa automáticamente este binario (`make test`, `make build`, etc.). **No necesitas instalar nada**.

Para **actualizar Go del sistema** permanentemente:
```bash
make go-update   # requiere sudo para escribir /usr/local/go
```

Para verificar versión:
```bash
make test
# o directo:
/home/fortiz/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.25.10.linux-amd64/bin/go version
```

## Estructura

```
gratia-backend/
├── cmd/gratia/main.go       # Entrypoint
├── internal/
│   ├── agents/              # Grafos eino
│   ├── auth/                # Argon2id + JWT
│   ├── chat/               # Sesiones, memoria, SSE
│   ├── db/                  # GENERADO por sqlc (models, querier, CRUD)
│   ├── extraction/          # Tika client + chunker + eino indexer adapter
│   ├── handlers/            # Chi handlers (CRUD + proxy)
│   ├── http/                # Router, middleware, SPA fallback
│   ├── jobs/                # Background job workers (ingest, sync, reconcile)
│   ├── llmgateway/          # Gateway interface + Bifrost impl + reconciler
│   ├── retrieval/           # Hybrid RRF retriever + eino adapter
│   ├── repository/
│   │   └── vectorrepo/      # pgx puro (search, bulk upsert)
│   └── observability/       # OTel + Prometheus
├── migrations/              # Goose migrations (.sql)
├── queries/                 # sqlc input (NO operadores vectoriales)
├── internal/db/             # GENERADO por sqlc
├── internal/static/web/dist/  # Astro build output (go:embed)
├── sqlc.yaml               # Config sqlc
├── go.mod / go.sum         # Dependencias
└── Makefile                # Comandos make
```

## Endpoints (completados)

### Health / System
| Método | Endpoint | Descripción |
|--------|----------|-------------|
| GET | `/health` | Estado + ping a PostgreSQL + extensiones |
| GET | `/api/v1/version` | Versión semántica del servicio |
| GET | `/api/v1/ready` | Readiness check |
| GET | `/metrics` | Métricas Prometheus |

### Auth
| Método | Endpoint | Descripción |
|--------|----------|-------------|
| POST | `/api/v1/auth/register` | Registrar usuario |
| POST | `/api/v1/auth/login` | Login (cookie JWT) |
| POST | `/api/v1/auth/logout` | Logout (borra cookie) |
| GET | `/api/v1/auth/me` | Usuario autenticado |

### Users
| Método | Endpoint | Descripción |
|--------|----------|-------------|
| GET | `/api/v1/users` | Listar usuarios |
| GET | `/api/v1/users/{id}` | Obtener usuario |
| PUT | `/api/v1/users/{id}` | Actualizar usuario |
| DELETE | `/api/v1/users/{id}` | Eliminar usuario |

### Agents
| Método | Endpoint | Descripción |
|--------|----------|-------------|
| GET | `/api/v1/agents` | Listar agentes |
| POST | `/api/v1/agents` | Crear agente |
| GET | `/api/v1/agents/{id}` | Detalle de agente |
| PUT | `/api/v1/agents/{id}` | Actualizar agente |
| DELETE | `/api/v1/agents/{id}` | Eliminar agente |
| POST | `/api/v1/agents/{id}/run` | Ejecutar agente |

### Chat / Sessions
| Método | Endpoint | Descripción |
|--------|----------|-------------|
| GET | `/api/v1/playground/sessions` | List user PlayGround sessions |
| POST | `/api/v1/playground/sessions` | Create session |
| GET | `/api/v1/playground/sessions/{id}` | Get session |
| PATCH | `/api/v1/playground/sessions/{id}` | Rename session |
| DELETE | `/api/v1/playground/sessions/{id}` | Delete session |
| GET | `/api/v1/playground/sessions/{id}/messages` | List messages |
| POST | `/api/v1/playground/sessions/{id}/messages` | Post message |

### Knowledge
| Método | Endpoint | Descripción |
|--------|----------|-------------|
| GET | `/api/v1/knowledge` | Listar knowledge |
| POST | `/api/v1/knowledge` | Crear knowledge |
| GET | `/api/v1/knowledge/{id}` | Obtener knowledge |
| PUT | `/api/v1/knowledge/{id}` | Actualizar knowledge |
| DELETE | `/api/v1/knowledge/{id}` | Eliminar knowledge |
| POST | `/api/v1/knowledge/upload` | Subir archivo (Tika + chunking) |
| POST | `/api/v1/knowledge/{id}/reindex` | Reindexar knowledge (202, worker) |
| POST | `/api/v1/knowledge/{id}/sync-s3` | Sync S3 |
| POST | `/api/v1/knowledge/{id}/sync-drive` | Sync Drive |
| POST | `/api/v1/knowledge/{id}/sync-git` | Sync Git |
| POST | `/api/v1/knowledge/{id}/sync-web` | Crawl web |
| POST | `/api/v1/knowledge/{id}/sync-rss` | Sync RSS feed (202, worker) |
| POST | `/api/v1/knowledge/git-probe` | Probe repo Git |
| POST | `/api/v1/knowledge/web-probe` | Probe seed URL |
| POST | `/api/v1/knowledge/rss-probe` | Probe RSS feed URL |
| POST | `/api/v1/knowledge/microsoft365-probe` | Probe SharePoint Graph (pre-create) |
| POST | `/api/v1/knowledge/{id}/sync-microsoft365` | Sync SharePoint manual |
| GET/POST | `/api/v1/knowledge/{id}/graph/nodes` | Listar / crear nodos (`source_type=graph`) |
| GET/PUT/DELETE | `/api/v1/knowledge/{id}/graph/nodes/{node_id}` | CRUD nodo |
| GET/POST | `/api/v1/knowledge/{id}/graph/edges` | Listar / crear aristas |
| DELETE | `/api/v1/knowledge/{id}/graph/edges/{edge_id}` | Borrar arista |
| POST | `/api/v1/knowledge/{id}/graph/traverse` | BFS desde nodo |
| GET | `/api/v1/knowledge/{id}/graph/mutations` | Historial mutaciones async |
| POST | `/api/v1/knowledge/{id}/graph/mutations/{mid}/retry` | Reintentar mutación failed |

### Datasources
| Método | Endpoint | Descripción |
|--------|----------|-------------|
| GET | `/api/v1/datasources` | Listar datasources |
| POST | `/api/v1/datasources` | Crear datasource |
| GET | `/api/v1/datasources/{id}` | Obtener datasource |
| PUT | `/api/v1/datasources/{id}` | Actualizar datasource |
| DELETE | `/api/v1/datasources/{id}` | Eliminar datasource |

### Dashboard / Admin
| Método | Endpoint | Descripción |
|--------|----------|-------------|
| GET | `/api/v1/dashboard/stats` | KPIs agregados |
| GET | `/api/v1/admin/dlq` | Listar DLQ |
| GET | `/api/v1/admin/dlq/{id}` | Detalle job fallido |
| POST | `/api/v1/admin/dlq/{id}/retry` | Reintentar job |
| DELETE | `/api/v1/admin/dlq/{id}` | Eliminar job fallido |

### Integración Bifrost (providers, keys y chat)
| Método | Endpoint | Descripción |
|--------|----------|-------------|
| GET | `/v1/models` | Modelos disponibles desde Bifrost |
| GET | `/v1/models/base` | Catálogo de modelos base (no editables) |
| GET | `/v1/providers` | Providers configurados en el config store |
| GET | `/v1/providers/{name}` | Configuración completa de un provider |
| POST | `/v1/providers` | Alta de provider **custom** en Bifrost |
| PUT | `/v1/providers/{name}` | Actualiza provider (debe enviarse payload completo) |
| DELETE | `/v1/providers/{name}` | Eliminar provider |
| GET | `/v1/providers/keys` | Todas las keys registradas (mirror de `/api/keys`) |
| GET/POST/PUT/DELETE | `/v1/providers/{provider}/keys` | CRUD de keys por provider |
| POST | `/v1/responses` | **OpenAI Responses API** (recommended — LLM passthrough + native agents) |
| GET/DELETE | `/v1/responses/{id}` | Lifecycle (GM store for `resp_*`; Bifrost passthrough for LLM) |
| POST/GET/DELETE | `/v1/conversations` | Server-side conversation state for Responses |
| POST | `/v1/chat/completions` | OpenAI-compatible legacy (streaming soportado) |

> Los providers “base” entregados por Bifrost se gestionan solo vía `GET`/`PUT`; no se pueden recrear con `POST` (Bifrost retorna `409`).

> Providers soportados por defecto: `openai`, `azure`, `anthropic`, `bedrock`, `cohere`, `vertex`, `vllm`, `mistral`, `ollama`, `groq`, `sgl`, `parasail`, `perplexity`, `replicate`, `cerebras`, `gemini`, `openrouter`, `elevenlabs`, `huggingface`, `nebius`, `xai`, `runway`, `fireworks`.

#### cURL de referencia

```bash
# Alta de provider custom (ej. openrouter)
curl 'http://localhost:8082/api/providers' \
  -H 'Content-Type: application/json' \
  --data-raw '{"provider":"openrouter"}'

# Crear key para un provider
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
    "input":"dime un chiste corto",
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
      {"role":"user","content":"dime un chiste"}
    ]
  }'
```

## Tareas completadas

### Wave 1: Foundation
| Tarea | Descripción | Estado |
|-------|-------------|--------|
| T1 | Go scaffolding + Chi + config | ✅ |
| T1.5 | Astro embebido (embed.FS) | ✅ |
| T2 | PostgreSQL custom (pgvector, pg_trgm, pgcrypto) | ✅ |
| T3 | Bifrost + PG ConfigStore | ✅ |
| T4 | Auth Argon2id + JWT | ✅ |
| T5 | Database layer (sqlc + pgx + goose + pgvector) | ✅ |
| T0.5 | Stub API layer | ✅ |

### Wave 2: Core
| Tarea | Descripción | Estado |
|-------|-------------|--------|
| T6 | LLM management | ✅ |
| T7 | Bifrost integration (Gateway + Reconciler) | ✅ |
| T8 | Agents CRUD + eino graph | ⏳ (CRUD completo; grafos eino stubs) |
| T9 | Knowledge: Tika + chunking | ✅ |
| T10 | Knowledge: embeddings + HNSW | ⏳ (tablas listas; falta integración Bifrost embeddings) |
| T11 | Knowledge: hybrid retriever (RRF) | ⏳ (vectorrepo stub) |
| T12 | Datasources: SQL probe | ✅ |
| T13 | Dashboard gratiamesh | ✅ |

### Wave 3: Async + Streaming
| Tarea | Descripción | Estado |
|-------|-------------|--------|
| T14 | SSE streaming `/v1/chat/completions` | ✅ (via Gateway) |
| T15 | background_jobs runner + DLQ | ⏳ (workers stub; falta River real + DLQ middleware) |
| T16 | Rate limiting middleware | ✅ |
| T17 | Observability (OTel + Jaeger) | ⏳ (tracer init; falta Jaeger profile + métricas) |
| T18 | Compresión gzip/brotli (sin SSE) | ✅ |

## Variables de entorno

Ver `.env.example`. Destacados:

- `DATABASE_URL` — PostgreSQL con schema gratia (default: `postgres://gratia:gratia@localhost:5432/gratia?sslmode=disable&search_path=gratia`)
- `BIFROST_BASE_URL` — base HTTP hacia Bifrost (compose: `http://bifrost:8080`)
- `BIFROST_API_KEY` — API key para comunicación Bifrost (opcional)
- `BIFROST_DB_PASSWORD` — contraseña rol bifrost (Docker init scripts)
- `TIKA_BASE_URL` — Apache Tika (`http://tika:9998`)

## Postgres limpio

Si cambias scripts de init o schema:
```bash
make dev-down
docker volume rm v2_gratia_pgdata 2>/dev/null || true
make dev
```

## Decisiones de arquitectura (ADRs)

| ID | Decisión | Documento |
|----|----------|-----------|
| D1 | Astro embebido en Go binary (no servicio paralelo) | Plan del agente |
| D2 | `eino` vs `langchaingo` | Plan del agente |
| D3 | Chi vs Echo/Gin/Fiber | Plan del agente |
| D4 | PostgreSQL único + extensiones mínimas | Plan del agente |
| D5 | Bifrost OSS en PG compartida | Plan del agente |
| D12 | sqlc 90% + pgx 10% (vectorial) | Plan del agente |

Referencia completa: `.sisyphus/plans/gratia-v2-go-bifrost-poc-mejorado.md`
