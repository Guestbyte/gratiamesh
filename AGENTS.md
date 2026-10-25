# GratiaMesh — Agent Knowledge Base

> Referencia compacta para sesiones de IDE/AI sobre **GratiaMesh** (raíz del repositorio).
> Cuando dudes, **manda lo ejecutable** (`deploy/k3s-dev/Makefile`, `Makefile`, `gratia-backend/go.mod`) sobre este documento.

---

## 1. Qué es GratiaMesh

**Plataforma Go** (monorepo, Chi + eino + Bifrost + PostgreSQL 18): pods **api** (REST + UI Astro embebida vía `go:embed`) y **worker** (jobs async, ingest), más sandboxes **MCP** opcionales. Mismo codebase, roles vía `GRATIA_ROLE` — no microservicios desacoplados para el core.
Sustituye la stack Python archivada en `legacy/python-v1/`. Producto **OSS** Apache-2.0 (ver `docs/OPEN_SOURCE_STRATEGY.md`).

**Principios:**
- Monorepo Go: imágenes **api** (~distroless) y **worker** (debian-slim), mismo código.
- Sin Redis, sin WebSocket (SSE nativo), sin microservicios para el core de negocio.
- PostgreSQL **único** datastore (datos + vectores + cola background_jobs + DLQ + ConfigStore de Bifrost).
- Frontend Astro estático embebido vía `go:embed` en `internal/static/web/dist`.
- Producto = **plataforma de contexto gobernado** (madurez L1→L2); **no** ADP/IDP de SDLC — ver `docs/private/docs/PRODUCT_STRATEGY.md` §3.1–3.3 (privado).
- Licencia = **Open Max + Servicios** (Apache-2.0; sin feature-gates) — ver `docs/OPEN_SOURCE_STRATEGY.md`.

---

## 2. Stack

| Capa | Tecnología | Notas |
|------|-----------|-------|
| HTTP router | `go-chi/chi/v5` | middleware estándar, SSE transparente |
| Orquestación IA | `cloudwego/eino` | DAG, ReAct, streaming, memoria PG |
| LLM Gateway | **Bifrost OSS** (`maximhq/bifrost:v2.1.1`) | proxy OpenAI-compatible, multi-provider, PG compartido |
| DB driver | `pgx/v5` | + `sqlc` para CRUD y `pgx` puro para vectoriales |
| Vector search | `pgvector` + `pg_trgm` + RRF | fusión en una sola CTE PostgreSQL |
| Migraciones | `pressly/goose` v3 | embebidas en binario; corren al arrancar |
| Auth | Argon2id (PHC) + JWT en cookie `SameSite=Strict` | seed de usuario en migración 00001 (ver `.env.example` `GRATIA_SEED_*`) |
| Queue + cron | PostgreSQL `background_jobs` + `internal/jobs` | SKIP LOCKED, DLQ, reaper |
| Extracción | Apache Tika (`apache/tika:latest-full`) | REST, OCR incluido |
| Object storage | SeaweedFS (`chrislusf/seaweedfs:3.80`) | S3-compatible, knowledge + branding + adjuntos |
| Frontend | Astro 5 + Tailwind v4 | vanilla JS (`<script is:inline>`), sin React en cliente |
| Observabilidad | OpenTelemetry + Prometheus (`make observability-up`) | Grafana `grafana.<domain>` · Jaeger/Langfuse OTLP opt-in |
| Toolchain Go | **Go 1.26.8+** (goose/google API deps; pin 1.26.8) | binario en PATH o `~/sdk/go1.26.8` |

---

## 3. Estructura

```
./
├── README · ARCHITECTURE · STATUS · SECURITY · PARITY_REPORT · LICENSE · PUBLIC_ROADMAP.md
├── Makefile · Dockerfile · .env.example
├── deploy/k3s-dev/                    # entorno dev local (k3s + Helm + air)
├── legacy/python-v1/                  # Python/FastAPI archivado (no desarrollar)
├── .secrets/ · bin/ · docker/         # secretos, binarios, Postgres+SeaweedFS configs
├── docs/                              # CONTRIBUTING · DEPLOY · OPERATIONS · OPEN_SOURCE_STRATEGY · …
├── gratia-backend/                    # módulo Go `gratia` (Go 1.26.8, Air, sqlc, Goose)
│   ├── main.go · go.mod · sqlc.yaml · .air.toml · Dockerfile{,.dev}
│   ├── migrations/                    # NNNNN_*.sql Goose (embed.go)
│   ├── queries/                       # *.sql sqlc — sin operadores vectoriales
│   └── internal/
│       ├── agents/ (+memory/)         # eino graphs · memory = único cruce a DB
│       ├── agentrun/ · jobs/          # runtime de agentes · background_jobs runner + DLQ
│       ├── auth/ · middleware/        # Argon2id+JWT · logger, rate limit, compresión
│       ├── handlers/ · server/        # Chi handlers · router + SPA fallback + banner
│       ├── db/                        # GENERADO por sqlc — no editar
│       ├── repository/vectorrepo/     # pgx puro (HNSW, RRF, bulk upsert)
│       ├── retrieval/ · embedding/    # hybrid RRF retriever · cliente embeddings Bifrost
│       ├── llmgateway/ · bifrost/ · llmutil/   # Gateway+reconciler · cliente HTTP · helpers
│       ├── knowledgesvc/ · extraction/ · chatmedia/   # knowledge · Tika+chunker recursive · adjuntos
│       ├── datasources/ · tools/      # SQL probe · MCP + custom tools
│       ├── appsettings/ · docs/       # config dinámico · OpenAPI runtime + Swagger
│       ├── observability/ · metrics/  # OTel tracer · contadores Prometheus
│       ├── httpx/ · storage/          # helpers HTTP · cliente S3 (SeaweedFS)
│       └── static/                    # embed.go + web/dist/ (Astro build embebida)
└── gratia-frontend/                   # Astro 5 + Tailwind v4 + Playwright
    ├── astro.config.mjs · package.json · playwright.config.ts
    ├── src/pages/admin/                  # Gratia Console (admin UI) bajo `/admin/…`
    ├── src/pages/app/                 # End-user chat `/app/*`
    ├── src/pages/*.astro              # Redirects legacy → Console
    ├── src/{components,layouts,lib,styles}/   # AdminLayout, AppLayout, theme, i18n
    ├── e2e/console/                   # Playwright Console (+ end-user / responses en e2e/)
    └── docs/UI_PLAN.md
```

---

## 4. Dónde mirar (búsqueda rápida)

| Tarea | Dónde |
|-------|-------|
| Levantar stack local | `cd deploy/k3s-dev && make dev` (ver `deploy/k3s-dev/README.md`) |
| Quickstart + endpoints | `README.md` |
| Cómo añadir endpoint/worker/página | `docs/CONTRIBUTING.md` |
| Decisiones y roadmap | `ARCHITECTURE.md`, `PUBLIC_ROADMAP.md`, `docs/private/docs/PRODUCT_STRATEGY.md` (privado) |
| Bare-metal / binario (sin k8s) | `docs/PLAN_BARE_METAL_DEPLOY.md` (P0 activo) · k3s = advanced |
| PostgreSQL 18 (pin + uuidv7/AIO) | `docs/PLAN_POSTGRES_18.md` · chart `pgvector/pgvector:0.8.6-pg18` |
| Casos de uso y wedge producto | `docs/private/docs/PLAN_USE_CASES.md` (privado) |
| Estado actual de features | `STATUS.md` (multimodal, tool-calling fallback, agent empty-completion, usage en agent path, retriever logs — ver avance 2026-06-23) |
| Despliegue producción | `docs/DEPLOY.md` |
| Operación / jobs fallidos (DLQ) / runbooks | `docs/OPERATIONS.md` |
| Copiloto admin + tools `platform` | `docs/PLATFORM_ASSISTANT.md` · boot `platformassist.Ensure` (`gratia-assistant`) · `internal/tools/platform/` · tool groups (`tool_groups`) |
| OSS vs servicios | `docs/OPEN_SOURCE_STRATEGY.md` |
| Lenguaje del core (Go; Rust out of scope) | `docs/RUST_EVALUATION.md` |
| Plan de proveedores LLM | `docs/LLM_PROVIDERS_PLAN.md` |
| Plan de fuentes knowledge | `docs/KNOWLEDGE_SOURCES_PLAN.md` |
| Golden corpus + Data Intelligence | `docs/PLAN_GOLDEN_DATASETS.md` · `docs/PLAN_KNOWLEDGE_DISCOVERY.md` · `fixtures/golden/` |
| Memoria / colección Wiki (eval) | `docs/MARKDOWN_MEMORY_EVALUATION.md` |
| Workflows + sandboxes (plan unificado) | `docs/SANDBOX_PLAN.md` · ops `docs/SANDBOX_ADMIN.md` · runtime isolation `docs/RUNTIME_SANDBOXING_PLAN.md` |
| Webhooks (inbound HMAC → agente; outbound planeado) | `docs/WEBHOOKS_PLAN.md` (diferido; ver `TODO_DEFERRED`) |
| Eval agentes/modelos (MVP cerrado) | `docs/PLAN_AGENT_EVALUATION.md` · UI `/admin/operate/eval-*` · API `/api/v1/eval/…` · tools `gm_list_eval_*` / `gm_get_eval_*` |
| Fuzzing / property-based testing (propuesto) | `docs/PLAN_FUZZING_PROPERTY_TESTS.md` · `make fuzz` stdlib (0 deps) · `fuzz` judge en Eval · regresión permanente |
| Plan de UI (Gratia Console, Alpine/`--g2-*`) | `gratia-frontend/docs/UI_PLAN.md` · páginas `/admin/…` · E2E `e2e/console/` |
| Editor de agentes (página dedicada 2 col) | `src/pages/admin/build/agents/edit.astro` + `public/lib/admin/agent-edit.js` · URLs `/admin/build/agents/edit?id=<uuid>|new[&from=]` · E2E `agent-edit.spec.ts` |
| Avatares agentes/LLMs (SeaweedFS + mascota fija asistente) | `handlers/agent_avatar.go` · `handlers/llm_avatar.go` · `GET/POST/DELETE /api/v1/{agents|llm}/{id}/avatar` · asistente `gratia-assistant` locked (mascota embed, 403 en POST/DELETE) |
| Context policy (ventana / prune / Tool RAG) | `docs/PLAN_CONTEXT_POLICY.md` |
| Prometheus + Grafana (#14 ✅ cerrado · stack opt-in) | `docs/PLAN_PROMETHEUS_GRAFANA.md` · alertas humanas ≠ ops: `docs/PLAN_ALERTS.md` |
| Autoscaler interno (worker / sandbox / api) | `docs/PLAN_INTERNAL_AUTOSCALER.md` · **MVP cerrado** fases 0–4 ✅ · fase 5 vertical aplazada |
| Chat end-user (ChatGPT-style, white-label instancia) | `docs/PLAN_END_USER_CHAT.md` · `/app/*` (MVP P0–P2 ✅) · paridad con chat de referencia: `docs/PLAN_END_USER_CHAT_PARITY.md` |
| Model catalog OpenRouter (por caso de uso) | `docs/MODEL_CATALOG.md` · seed agents · `app_settings.entity_extraction_llm_id` |
| Estado runtime | `STATUS.md` |
| Migraciones SQL | `gratia-backend/migrations/*.sql` |
| Queries sqlc | `gratia-backend/queries/*.sql` |
| Modelos sqlc generados | `gratia-backend/internal/db/` (regenerar con `make sqlc-generate`; no editar a mano salvo emergencia) |
| Usage log / tokens chat | `handlers/usage_log.go`, `llmgateway/usage_parse.go`, `queries/usage_log.sql` |
| Usage por LLM / usuario | `GET /api/v1/llm/{id}/usage`, `GET /api/v1/users/{id}/usage` |
| Chat multimodal/vision | `handlers/chat_agent_proxy.go` (`openAIContentToMultiParts`); `BifrostChatModel` propaga `UserInputMultiContent`; `llmgateway/chatmodel_codec.go:80` |
| Tool-calling / finish_reason / streaming usage | `handlers/chat_agent_proxy.go` (`extractAgentCompletionToolCalls`, `buildAttemptCompletionToolCall`, `parseAgentCompletionUsage`, `writeAgentChatStream`) |
| Reglas Go por área | `.cursor/rules/go-*.mdc` (root del repo) |
| Reglas UI confirmación | `.cursor/rules/ui-confirm-modals.mdc` |
| OpenAPI runtime | https://gratiamesh.local/openapi.json |
| Swagger UI | https://gratiamesh.local/docs |

---

## 5. Comandos (siempre vía `make`)

> **Regla de usuario:** *siempre considerar el Makefile para ejecutar acciones*. `make help` lista todo desde la raíz.

**Desarrollo local (k3s-dev):**
```bash
cp .env.example .env
cd deploy/k3s-dev
make install                        # primera vez: k3s
make mkcert-generate && make hosts-add
make dev                            # Helm chart + air hot reload
make seed                           # opcional: fixture demo
make logs-api
```

**Raíz del repo (build, tests, CLI):**
```bash
make test                           # go test ./... (requiere Postgres :5432)
make test-v                         # verbose
make test-db                        # solo internal/db
make test-llmgateway                # solo llmgateway
make test-race                      # con detector de carrera
make test-storage-int               # SeaweedFS integration (S3_ENDPOINT)
make test-e2e                       # Playwright (auto-embed + espera gratiamesh)
make test-e2e-targeted E2E_ARGS='e2e/llms.spec.ts'
make test-all                       # lint + go test + embed + e2e
```

**Build & calidad:**
```bash
make build                          # binario bin/gratia (con frontend-embed previo)
make docker-build                   # imagen gratiamesh:latest (multi-stage distroless)
make docker-build                   # imágenes api+worker (usa make prod en k3s)
# Prod local k8s: cd deploy/k3s-dev && make prod  → https://gratiamesh.prod.local
# (docker-run-prod está deprecado)
make docker-smoke                   # curls https://gratiamesh.local
make verify-release                 # test-all + build + docker-build + docker-smoke
make lint                           # go vet + staticcheck
make vet                            # solo go vet
```

**Base de datos:**
```bash
make psql                           # gratiamesh@localhost:5432 (port-forward-postgres)
make sqlc-generate                  # regenera internal/db/*
make postgres-clean                 # → make dev-clean (k3s PVCs)
```

**Seguridad (Trivy vía Docker):**
```bash
make trivy-fs                       # filesystem gratia-backend/
make trivy-container                # imagen gratiamesh:latest
make trivy-security                 # ambos
# Opcional: TRIVY_SEVERITY=HIGH,CRITICAL
```

**Go toolchain:**
```bash
make go-version                     # versión actual
make go-update                      # instala Go 1.26.8 (sudo /usr/local/go)
make go-mod-tidy                    # go mod tidy
```

**CLI (gratiamesh-cli):**
```bash
make build-cli                      # Compila bin/gratiamesh-cli (+ symlink bin/gratiamesh)
make install-cli                    # Instala en ~/.local/bin/gratiamesh (sin sudo)
make test-cli                       # Tests del CLI
make clean-cli                      # Limpia binario CLI
```

---

### 5.1 Onboarding 5 min (primer arranque)

Secuencia mínima con **k3s-dev** (Linux + k3s):

```bash
# 0. Prerrequisito: Go ≥ 1.26.8 (ver .cursor/rules/go-build.mdc). Si dudas:
make go-version

# 1. Configuración base (.env con OPENROUTER_API_KEY si vas a hacer seed).
cp .env.example .env

# 2. Cluster + TLS + hosts.
cd deploy/k3s-dev
make install                        # k3s (solo primera vez)
make mkcert-install && make mkcert-generate
make hosts-add

# 3. Desplegar chart (Postgres, Bifrost, SeaweedFS, Tika, API/worker con air).
make dev

# 4. Healthchecks.
curl -fsSk https://gratiamesh.local/health          # bifrost + db ok
curl -fsSk https://gratiamesh.local/api/v1/ready

# 5. Seed demo (opcional; requiere OPENROUTER_API_KEY en .env).
make seed

# 6. UI.
xdg-open https://gratiamesh.local/login   # root / root (rotar tras primer login)
```

Si algo falla en el paso 4:
- `make logs-api` — primer arranque: air install + `go build` puede tardar ~2 min.
- Bifrost no verde: `kubectl logs -n gratiamesh -l app.kubernetes.io/component=bifrost`.
- Reinicio: `make dev` (helm upgrade idempotente).

**Tests Go desde el host** (otra terminal):
```bash
cd deploy/k3s-dev && make port-forward-postgres
DATABASE_URL='postgres://gratiamesh:gratiamesh@localhost:5432/gratiamesh?sslmode=disable&search_path=gratia,public' make test
```

**E2E Playwright:** `make port-forward-api` (k3s-dev) + `make frontend-embed test-e2e` (raíz).

---

## 6. URLs y puertos (k3s-dev)

| Servicio | URL | Notas |
|----------|-----|-------|
| GratiaMesh API + UI embed | https://gratiamesh.local | Traefik + mkcert TLS |
| OpenAI-compatible API | https://gratiamesh.local/v1 | Bearer JWT o `sl_*` API key |
| Bifrost (interno) | `http://gratiamesh-dev-bifrost:8080` | Solo dentro del cluster |
| PostgreSQL (interno) | `gratiamesh-dev-postgres:5432` | user/pass `gratiamesh` / `gratiamesh` |
| Apache Tika (interno) | pod `tika` :9998 | Extracción de documentos |
| SeaweedFS S3 (interno) | pod `seaweedfs` :8333 | Object storage |
| Swagger UI | https://gratiamesh.local/docs | |

**Port-forward (debug desde host):** `deploy/k3s-dev/Makefile` → `port-forward-api`, `port-forward-postgres`.

**Credenciales seed (migración 00001):** usuario `root` / `root`. **ROTAR INMEDIATAMENTE en cualquier despliegue no-dev**.

---

## 7. Convenciones

### Go
- Errores: `fmt.Errorf("contexto: %w", err)`, nunca strings sueltos.
- `context.Context` **siempre** como primer parámetro; propaga por todas las llamadas a LLM/DB/HTTP.
- Sin panics fuera de `init()` y boundaries asincrónicos controlados.
- Interfaces **donde se consumen**, no donde se implementan.
- Toda llamada a LLM/vector usa `context.WithTimeout` (30–60s por defecto).
- Fan-out paralelo: `errgroup.WithContext`, nunca goroutines fire-and-forget.
- `make test-race` antes de cualquier merge que toque concurrencia.

### Boundaries (CRÍTICO)
- **`internal/agents/*` NO puede importar** `pgx`, `sqlc`, `internal/db`, `internal/repository`. Solo `internal/agents/memory` está autorizado a cruzar el boundary (PostgresMessageStore).
- Verificación obligatoria (imports directos; `memory` puede usar `internal/db`; `retrieval` es el adaptador de `vectorrepo`):
  ```bash
  cd gratia-backend && go test ./internal/agents/ -run TestBoundaryAgentsNoPersistence
  ```
- Los agentes reciben **interfaces canónicas** (`retrieval.Retriever`, `model.ChatModel`). Adapters concretos viven en `internal/retrieval` / `internal/llmgateway`.

### SQL
- CRUD plano → `queries/*.sql` → `sqlc generate` → `internal/db/*` (no editar a mano).
- Operadores vectoriales (`<=>`, `<->`, `<#>`) **prohibidos en `queries/`**. Van en `internal/repository/vectorrepo/` con `pgx` puro.
- Migraciones Goose: `migrations/NNNNN_descripcion.sql` (formato up/down), embebidas vía `migrations/embed.go`, corren al arrancar gratiamesh.

### Astro / UI
- `prerender = true` en todas las páginas.
- JS vanilla con `<script is:inline>`. **Sin React en cliente.**
- Tailwind v4 vía `@tailwindcss/vite`. Estilos en `src/styles/global.css` + `src/lib/gratia-theme.css` + `src/lib/gratia-layout.css`.
- Componentes reutilizables: `src/components/ui/` y `src/components/layout/`.
- **Confirmaciones modales:** SIEMPRE `window.gmConfirm({...})` (montado en `AppLayout`/`AdminLayout` vía `ConfirmDialog.astro`). **Prohibido** `window.confirm/alert/prompt` en flujos de app. En E2E asentar con `#app-confirm-ok` / `#app-confirm-cancel`.
- Tras tocar `gratia-frontend/src/` o `public/lib/`: `make frontend-embed` re-sincroniza el `dist` embebido y triggea rebuild de Air en el contenedor (**Node ≥ 22.12**).

### Build (release)
- `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 -trimpath -ldflags="-s -w -X ..."` (versión/commit/fecha inyectados, no env vars).
- Imagen final: `gcr.io/distroless/static-debian12:nonroot` (~25 MB, uid 65532).
- Multi-stage estricto: frontend (`node:20-alpine`) → go (`golang:1.26-alpine`) → runtime distroless.
- Detalle completo en `.cursor/rules/go-build.mdc`.

### Commits
- **Conventional Commits en inglés**; sin líneas `Co-Authored-By: AI`.
- DCO obligatorio: `git commit -s` añade `Signed-off-by:`.
- **Sin pull requests.** El agente commitea y hace push **directo a `main`**. Ver `.cursor/rules/git-main-direct.mdc`. Una PR solo si el usuario lo pide en ese mensaje.
- Comunicación (issues y comentarios) puede ir en **español**; código, identificadores y mensajes de commit en **inglés**.

### Cursor — Ponytail (ahorro de tokens / YAGNI)
- Regla siempre activa: `.cursor/rules/ponytail.mdc` (modo **ultra** por defecto).
- Skills: `.cursor/skills/ponytail*` (`/ponytail`, `/ponytail-review`, `/ponytail-audit`, …).
- Reinstalar o actualizar en una máquina nueva: `bash scripts/install-ponytail-cursor.sh` (plugin en `~/.cursor/plugins/local/ponytail` + copia al repo).
- Desactivar en una sesión: `stop ponytail` o `normal mode`. La regla añade contexto por turno pero suele reducir código y salida verbosa.

---

## 8. Variables de entorno (resumen)

Ver `.env.example` para lista completa. Las críticas:

| Variable | Default dev | Notas |
|----------|-------------|-------|
| `DATABASE_URL` | ver `.env.example` | En compose apunta a `gratia-db:5432` |
| `BIFROST_BASE_URL` | ver `.env.example` | Endpoint Bifrost |
| `BIFROST_API_KEY` | (vacío) | Opcional |
| `BIFROST_ENCRYPTION_KEY` | ver `.env.example` | **ROTAR en prod** |
| `BIFROST_DB_PASSWORD` | `.secrets/bifrost_db_password.txt` | Generado por `make secrets-init`. No commitear. |
| `TIKA_BASE_URL` | ver `.env.example` | |
| `S3_ENDPOINT` | ver `.env.example` | SeaweedFS |
| `S3_ACCESS_KEY` / `S3_SECRET_KEY` | `.secrets/*.txt` (gitignored) | Generados por `make secrets-init` |
| `S3_BUCKET` | ver `.env.example` | |
| `JWT_SECRET` | `.secrets/*.txt` (gitignored) | **ROTAR en prod** |
| `OPENAI_API_KEY` / `ANTHROPIC_API_KEY` / `GOOGLE_API_KEY` | — | Consumidas por Bifrost si configuras providers |

`.secrets/db_password.txt` y `.secrets/bifrost_db_password.txt` son **archivos de secreto** (gitignored). Inicializa con `make secrets-init`.

---

## 9. Anti-patrones / gotchas

- ❌ Editar `internal/db/*.go` a mano — son **generados por sqlc**. Cambia `queries/*.sql` y corre `make sqlc-generate`.
- ❌ Importar `pgx`/`sqlc`/`internal/db`/`internal/repository` desde `internal/agents/*` (excepto `memory/`). Rompe el boundary; el check `go list -deps` falla.
- ❌ Operadores vectoriales en `queries/*.sql`: sqlc no entiende `<=>`. Van en `vectorrepo`.
- ❌ `window.confirm/alert/prompt` en UI. Usa `window.gmConfirm()`.
- ❌ Invocar el CLI `gratiamesh` desde el runtime del agente (agent → CLI → HTTP). Ops del assistant van en `tool_type=platform` (`docs/PLATFORM_ASSISTANT.md`).
- ❌ React en cliente en páginas Astro. Solo vanilla JS `is:inline`.
- ❌ Hardcodear versión vía env var. Inyectar con `-ldflags -X` (ver `.cursor/rules/go-build.mdc`).
- ❌ Build local sin `-trimpath`/`CGO_ENABLED=0`: el binario filtra rutas absolutas y no es portable a distroless.
- ❌ Olvidar `make frontend-embed` tras cambios en `gratia-frontend/src/` o `public/lib/`: el binario embebe `dist/` antiguo (p. ej. playground LLM sigue en `/v1/chat/completions`).
- ❌ Cambiar schema sin migración Goose nueva. Cada cambio de DB = `migrations/NNNNN_*.sql` correlativa.
- ❌ Levantar gratiamesh en host sin PostgreSQL en `:5432` o sin SeaweedFS en `:8333` — los healthchecks fallan en cascada.
- ⚠️ **Reset DB completo**: `make postgres-clean` borra `.docker-volumes/pgdata` (destructivo, requiere confirmar `yes`).
- ⚠️ **Bifrost providers “base”**: solo `GET`/`PUT`. `POST` devuelve 409. Solo providers custom se crean con `POST`.

---

## 10. Endpoints principales

Tablas completas en `README.md` §Endpoints. Resumen:

- **Sistema:** `GET /health`, `GET /api/v1/version`, `GET /api/v1/ready`, `GET /metrics`
- **Auth:** `POST /api/v1/auth/{register,login,logout}`, `GET /api/v1/auth/me`
- **Users / Agents / Knowledge / Datasources / Chat sessions / Dashboard:** CRUD bajo `/api/v1/...`
- **Knowledge avanzado:** `POST /api/v1/knowledge/upload`, `POST /api/v1/knowledge/{id}/reindex`, `POST /api/v1/knowledge/{id}/search` (RAG híbrido)
- **Datasource probe:** `POST /api/v1/datasources/{id}/probe`
- **Admin jobs (incluye failed/DLQ):** `/api/v1/admin/background-jobs*` (+ `?status=failed`, bulk, kinds) · UI Operate → Jobs (`/admin/operate/jobs?status=failed`; la página DLQ v2 fue retirada)
- **Evaluation:** `/api/v1/eval/datasets|suites|runs` (+ publish version, suite run/schedule, run compare/results)
- **Bifrost passthrough:** `GET /v1/models`, `GET /v1/providers`, **`POST /v1/responses`** (recommended: LLM + native agents, conversations, FinOps quotas), `POST /v1/chat/completions` (legacy OpenAI-compatible: multimodal `content` array con `image_url` base64/http/https, tool-calling con `attempt_completion` anti-loop fallback, streaming SSE con chunk final `usage`)

---

## 11. Testing — convenciones rápidas

- **Tests Go:** requieren PostgreSQL en `localhost:5432` (`make port-forward-postgres` en k3s-dev + `DATABASE_URL` con user `gratiamesh`). Tests viven junto al código (`*_test.go`). Frame: `stretchr/testify`.
- **Tests de agentes:** mockean `retrieval.Retriever` y `model.ChatModel`. **No** usan PostgreSQL real.
- **E2E Playwright:** `gratia-frontend/e2e/*.spec.ts`. Requiere API en `:8080` (`make port-forward-api` en k3s-dev) + `make frontend-embed`. `make test-e2e` automatiza embed y espera healthcheck.
- **Datos iniciales en tests E2E:** usuario seed `root`/`root`.
- **Boundary check** (obligatorio en CI): ver §7.

---

## 12. Roadmap / estado (resumen)

Ver `STATUS.md` y `ARCHITECTURE.md` para el desglose detallado. Implementado a fecha del último update:

| Wave | Tarea | Estado |
|------|-------|--------|
| Foundation | Scaffolding, Postgres custom, Bifrost+PG, Auth, DB layer | ✅ |
| Core | LLM mgmt, Bifrost integration, Agents CRUD, Knowledge (Tika+chunking), Datasources, Dashboard | ✅ |
| RAG | Embeddings + HNSW + Hybrid retriever RRF | ⏳ parcial |
| Async/Stream | SSE chat, background_jobs runner + DLQ, Rate limit, Compresión, OTel | ✅ excepto OTel completo y River stub |
| Gobierno (fase 6) | Import/export, auditoría avanzada, API keys programáticas | ❌ pendiente |

---

## 13. CLI (gratiamesh-cli)

CLI autónomo escrito en Go (Cobra + Viper) para gestionar GratiaMesh vía API REST. Módulo separado en `gratiamesh-cli/`. Guía de usuario: [`docs/CLI.md`](docs/CLI.md). Skill Cursor: [`.cursor/skills/gratiamesh-cli/SKILL.md`](.cursor/skills/gratiamesh-cli/SKILL.md).

**Instalación:**
```bash
make build-cli      # bin/gratiamesh-cli (+ symlink bin/gratiamesh)
make install-cli    # ~/.local/bin/gratiamesh (sin sudo; override CLI_INSTALL_DIR=…)
make test-cli
```

**Comandos disponibles:**

| Comando | Descripción |
|---------|-------------|
| `gratiamesh auth login\|whoami\|logout\|regenerate-api-key` | Auth + perfil YAML |
| `gratiamesh health` / `version` | Health + ready + versión |
| `gratiamesh get agents\|llms\|knowledge\|tools\|mcp\|sandboxes\|users\|jobs` | List/get por name o ID |
| `gratiamesh sandbox list\|publish\|deploy\|stop\|restart\|logs\|commands\|test` | Ops MCP sandbox |
| `gratiamesh knowledge upload\|reindex\|documents\|index-runs` | Ingest + reindex (`--wait`) |
| `gratiamesh jobs failed\|retry\|cancel\|bulk-retry` | Background jobs fallidos |
| `gratiamesh logs --type jobs` | Alias de `get jobs` |
| `gratiamesh api METHOD PATH -d '{...}'` | Escape hatch raw API |

**Flags globales:** `--server`, `--profile`, `--api-key`, `--insecure`, `--output`

**Perfiles:** Config YAML en `~/.config/gratiamesh/config.yaml` con múltiples perfiles (server, token, api_key).

### 13.1 Cobertura CLI ↔ REST

El CLI expone **atajos específicos** para los flujos más usados y un *escape hatch* genérico (`api`) para todo lo demás. Cobertura actual (verificada contra `internal/server/routes_*.go` y `gratiamesh-cli/internal/cmd/`):

| Comando CLI | Endpoint REST principal | Notas |
|-------------|------------------------|-------|
| `gratiamesh health` | `GET /health` + `GET /api/v1/ready` | Ping rápido del servidor. |
| `gratiamesh version` | `GET /api/v1/version` | Versión/commit/fecha. |
| `gratiamesh auth login` | `POST /api/v1/auth/login` | Persiste token en perfil YAML. |
| `gratiamesh auth whoami` | `GET /api/v1/auth/me` | Usuario actual. |
| `gratiamesh auth logout` | `POST /api/v1/auth/logout` | Borra credenciales locales; no invalida el JWT. |
| `gratiamesh auth regenerate-api-key` | regenerate API key del usuario | Genera `sl_...`. |
| `gratiamesh get agents\|llms\|knowledge\|tools\|mcp\|sandboxes\|users` | `GET /api/v1/...` | List + get por name/ID. |
| `gratiamesh get jobs` | `GET /api/v1/admin/background-jobs` | Filtros `--status` / `--kind`. |
| `gratiamesh sandbox *` | `/api/v1/sandboxes/{id}/…` | publish, deploy, stop, restart, logs, commands, test. |
| `gratiamesh knowledge *` | upload / reindex / documents / index-runs | multipart + `--wait` en reindex. |
| `gratiamesh jobs failed\|retry\|cancel\|bulk-retry` | admin background-jobs | Sin DLQ separada. |
| `gratiamesh eval datasets\|suites\|runs …` | `/api/v1/eval/…` | list/get, `suites run --wait`, `runs cancel/progress/wait`, template |
| `gratiamesh api METHOD PATH -d '{...}'` | cualquiera | Escape hatch raw (sin wrapper). |

**Fuera de cobertura CLI (usar `gratiamesh api`):** create/update/delete de agents/LLM/tools/datasources, probe datasource, search knowledge, agent runs, `/v1/responses`, `/v1/chat/completions`, providers/keys.

> **Regla:** si necesitas algo que no es atajo, usa `gratiamesh api`. Si el atajo se vuelve recurrente, promuévelo a subcomando dedicado en `gratiamesh-cli/internal/cmd/`.

---

## 14. Estimación de trabajo (agentes / planes / TODO)

Al priorizar, planificar o recomendar siguiente paso: **no estimar duración** (días, semanas, sprints, trimestres). El tiempo **no es factor** de planificación en este repo.

Usar siempre estas dimensiones:

| Dimensión | Escala | Qué describir |
|-----------|--------|----------------|
| **Complejidad** | `S` · `M` · `L` · `XL` | `S` = fix localizado · `M` = módulo acotado · `L` = varias capas (handler+svc+SQL+tests) · `XL` = schema+migración+UI+jobs+integración externa |
| **Cambio (LOC)** | orden de magnitud | diff neto aproximado: `~50` · `~200` · `~500` · `~1k+`. Indicar si pesa backend, frontend, SQL o docs |
| **Riesgo** | `bajo` · `medio` · `alto` | regresión en RAG / chat SSE / auth · breaking API · migración destructiva · dependencia upstream (Eino, Bifrost) |
| **Superficie** | áreas | packages o rutas tocadas (ej. `handlers/`, `migrations/`, `e2e/`) |
| **Dependencias** | bloqueantes | migración Goose, flag `AGENT_RUNTIME_ADK`, corpus externo, Keycloak, LLM en CI |
| **Verificación** | cierre | `make test`, spec E2E concreto, probe manual, checklist compliance |

**Formato recomendado (una línea por ítem):**

`Ítem — Complejidad / ~LOC / riesgo / superficie / verificación`

**Ejemplos:**

- `DATA_PROCESSING.md` — `S` / ~150 LOC docs / bajo / raíz `docs/` / revisión legal
- `Dataset golden precision@k` — `M` / ~200 LOC + YAML / medio / `retrieval/` + CI / `make test` + umbral en harness
- `RBAC + OIDC Keycloak` — `XL` / ~2–4k LOC / alto / auth+middleware+migración+UI / tests auth + E2E login
- `Chunking parent-child` — `L` / ~400 LOC / medio / `extraction/` + migración + reindex / tests unit + reindex smoke

**Fuente de verdad del backlog:** `docs/private/TODO.md` (privado) (roadmap #1–#14 + investigaciones, privado) + [`docs/TODO_DONE.md`](docs/TODO_DONE.md) + `docs/private/docs/TODO_DEFERRED.md` (privado) + [`STATUS.md`](STATUS.md). Estrategia: `docs/private/docs/PRODUCT_STRATEGY.md` (privado). Los `docs/PLAN_*.md` pueden conservar esfuerzo histórico en semanas; al actualizarlos, **sustituir por la matriz anterior**, no añadir nuevas estimaciones temporales.

---

## 15. Notas finales

- **`Makefile` es la interfaz primaria.** No inventes comandos sueltos; añade un target si falta.
- **Documentación OpenAPI es dinámica:** se genera en runtime desde el router Chi (`internal/docs`). No hay `swag init` ni archivos estáticos que mantener.
- **`internal/static/web/dist`** se considera **artefacto de build**, no fuente. La fuente es `gratia-frontend/src/`.
- **Reglas Cursor (`.cursor/rules/go-*.mdc`)** del repo padre aplican aquí: build, módulos, errors, concurrencia, formato, idiomatic, performance, security, structure.
- Si vas a tocar varias áreas en paralelo, declara las suposiciones explícitas antes de implementar (ver `general-cursor-rules`: "Think Before Coding" + "Simplicity First" + "Surgical Changes" + "Goal-Driven Execution").

---

## Cursor Cloud specific instructions

Cloud Agent VMs use the **bare Compose** stack (`make bare-compose-up`), not k3s. Postgres 18, Bifrost, SeaweedFS, Tika, Prometheus, Grafana, and the Air api/worker containers are started on boot.

- Go **1.26.8** is `/usr/local/bin/go`. Node **22** is `/usr/local/bin/node` (Astro needs ≥ 22.12). `staticcheck` is `/usr/local/bin/staticcheck`.
- UI: `https://gratiamesh.local/login` with `root` / `root`. Direct API: `http://127.0.0.1:8080/health` (also checks db, Bifrost, and SeaweedFS).
- Tests need the published Postgres port:

```bash
DATABASE_URL='postgres://gratiamesh:gratiamesh@localhost:5432/gratiamesh?sslmode=disable&search_path=gratia,public' make test
```

- `make lint` runs `go vet`. `staticcheck ./...` currently reports existing findings and the Makefile treats a non-zero staticcheck exit as “not installed”.
- A cold Air compile inside `gratiamesh-api` / `gratiamesh-worker` can take several minutes before `/health` succeeds. Logs: `docker logs gratiamesh-api`. Dockerd log: `/var/log/dockerd.log`.
- mkcert certs live in `~/certs`. Do not install k3s for this environment.
