# Agent Guidelines for GratiaMesh

Compact reference for OpenCode sessions. When in doubt, trust executable config over this file.

## 1. Developer Commands (from repo root)

Always prefer `make` shortcuts; they encode env vars and ordering gotchas.

- **Dev stack (Docker Compose):**
  - `make dev` — backend + frontend + Postgres/Redis/MinIO/LiteLLM; rate limit ON.
  - `make dev-e2e` — same but `SOFIA_APP_RATE_LIMIT_ENABLED=false`; **use this before Playwright** to avoid 429s.
  - `make dev-langfuse` — adds Langfuse observability stack (`--profile langfuse`).
  - `make dev-down` — `docker compose down -v`.
- **Logs:**
  - `make logs-tail` — last 200 lines.
  - `make logs-errors` — greps last 400 lines for `error|exception|traceback|failed|fatal|ECONNREFUSED`.
- **Backend tests:**
  - `make test-backend` — `cd backend && pytest`.
  - Run a single test: `cd backend && pytest tests/test_api_subscriptions.py::test_function_name -v`.
  - **Config:** `pyproject.toml` sets `testpaths = ["backend/tests"]` and `asyncio_mode = "auto"`.
- **Frontend unit tests:**
  - `make test-front` — `cd frontend && npm test` (Vitest run).
  - Single file: `cd frontend && vitest run src/lib/api.test.ts`.
  - Watch mode: `cd frontend && npm run test:watch`.
  - Coverage: `make test-front-coverage` (HTML report in `frontend/coverage/`).
- **Frontend E2E (Playwright):**
  - First time only: `cd frontend && npm run test:e2e:install`.
  - `make test-e2e` — full E2E suite; requires stack up (prefer `make dev-e2e`).
  - Targeted: `make test-e2e-targeted E2E_ARGS='e2e/llms-crud.spec.ts'`.
- **Lint / security:**
  - `make test-ruff` — `ruff check backend/`.
  - `make test-trivy` — scans `gratiamesh:latest` image for HIGH/CRITICAL.
- **Load testing:**
  - `make test-load` — endpoints públicos (`/health`, `/version`, `/ready`), sin auth. Requiere stack arriba.
  - `make test-load-auth` — endpoints autenticados (`/auth/me`, `/llm/providers`, `/agents`), login único compartido.
  - `make test-load-duration` — modo duración 30s, 100 concurrentes; útil para comparar iteraciones.
  - `make test-load-history` — muestra tabla comparativa de todos los runs (`test-results/load/README.md`).
  - `make docker-run-chat-load` — arranca imagen con **mock LLM** + rate limit OFF para testear chat.
  - `make test-load-chat` — test carga **chat completions** (non-stream, mock LLM, no consume tokens).
  - `make test-load-chat-stream` — test carga **chat completions streaming** (mock LLM).
- **Build production image:** `make docker-build` — tags `gratiamesh:<VERSION>` + `gratiamesh:latest`.

## 2. Architecture & Entrypoints

- **Monolith Docker image:** FastAPI backend + Astro SPA served from same origin.
  - Backend entry: `backend/main.py` (FastAPI app).
  - Frontend entry: `frontend/src/pages/` (Astro file-based routing).
  - `Dockerfile` is multi-stage: Node build → Python 3.12 slim (Debian bookworm, **not Alpine**; needed for binary wheels like `onnxruntime`).
- **Same-origin serving:** In production, static files mount at `/*` with SPA fallback to `index.html`; API mounts at `/api/v1/*` and `/raw/*`. In dev, Astro dev server proxies `/api` to `localhost:8000`.
- **Database:** SQLite default (`data/sofia.db`). Docker Compose also provides **PostgreSQL 16** and Redis for testing primary/replica and caching.
- **Version source of truth:** root `VERSION` file (semver). Injected into image at build time; exposed via `GET /api/v1/version`.

## 3. Backend (Python)

- **Deps:** `backend/requirements.txt`. Key stack: FastAPI, SQLAlchemy 2, Pydantic, LangGraph, OpenAI SDK, ChromaDB, Qdrant client, diskcache, slowapi, logfire.
- **Lint / format:** **Ruff** (not Black). Use `ruff check backend/ --fix && ruff format backend/`.
- **Tests:**
  - Fixtures live in `backend/conftest.py` (global `client` fixture with SQLite `:memory:`).
  - Pytest config is in `pyproject.toml`, not `pytest.ini`.
  - A known upstream warning is filtered: `model_fields` deprecation from ChromaDB under Pydantic 2.11+.
- **Background loops at startup:** audit prune, DB replication, LiteLLM sync, event-loop lag probe, alerting engine. In tests, `DISABLE_AUDIT_PRUNE_LOOP=1` prevents the prune loop from starting.
- **Concurrency cap:** Global `asyncio.Semaphore` + `httpx.Limits` capped by `app_settings.max_concurrent_upstream` (default 200). See `backend/core/concurrency.py`.

## 4. Frontend (Astro + React + Tailwind)

- **Framework:** Astro 5 + React 19 + Tailwind CSS v4 (utility-first; responsive prefixes `md:`, `lg:`).
- **Tests:**
  - Vitest 3 with `globals: true` and `environment: "node"`.
  - **Critical:** `vitest.config.ts` explicitly excludes `**/e2e/**` so Playwright specs are never picked up by Vitest.
  - E2E specs live in `frontend/e2e/*.spec.ts`; auth setup in `frontend/e2e/auth.setup.ts`.
- **No ESLint config found** — rely on TypeScript compiler for type safety.
- **Naming:** Components `PascalCase.astro` / `PascalCase.tsx`; variables/functions `camelCase`; constants `UPPER_SNAKE_CASE`.

## 5. Testing Gotchas

- **Rate limit & E2E:** default image quota is ~100/min. Compose dev sets `SOFIA_APP_APPLICATION_RATE_LIMIT=250/minute`, but **E2E can still 429**. Always use `make dev-e2e` (disables rate limit) before running Playwright.
- **Knowledge E2E without real LLM key:** `.txt` specs accept `ready` or `error`; `.pdf` specs require `pypdf` installed and real ingest.
- **Playwright artifacts:** `playwright-report/` and `playwright/.auth/` are gitignored. If `test-results/` is owned by root (Docker), fix with `sudo chown -R "$USER" test-results`.
- **E2E credentials:** default admin is `root` / `root`.

## 6. Operational Notes

- **Required env for some flows:** `OPENAI_API_KEY` is referenced by LiteLLM service in compose and by LLM tests.
- **Langfuse:** only started with `make dev-langfuse` or `--profile langfuse`. UI at `http://localhost:3000`.
- **Initial admin seed:** If `data/sofia.db` is missing/empty, startup creates one admin `root` / `root` (name `Root`).
- **Cache:** hybrid `lru_cache` (immutable config) + `diskcache` (TTL data, default dir `/tmp/sofia-app-cache`).
