# GratiaMesh

**GratiaMesh is an AI Mesh Platform:** an AI mesh that connects and orchestrates models, agents, tools, and data under a unified layer of operations and governance.

**GratiaMesh: the mesh layer for running AI in production.**

**Web:** [gratiamesh.com](https://gratiamesh.com)

> **Producto actual (v2):** el desarrollo activo y la estrategia Open Source están en **[`v2/`](v2/)** — monolito **Go** + **Bifrost** + **PostgreSQL** (`cd v2 && make dev`).  
> El stack **Python** en la raíz (`backend/`, `frontend/`) está **deprecado** — ver [`legacy/README.md`](legacy/README.md).

**Identidad visual:** paleta *Deep Mesh & Core Glow* — ver [`docs/brand-colors-gratia-mesh.md`](docs/brand-colors-gratia-mesh.md).

| Recurso | Enlace |
|---------|--------|
| Quickstart v2 | [`v2/README.md`](v2/README.md) |
| Open Source (Open Core) | [`v2/docs/OPEN_SOURCE_STRATEGY.md`](v2/docs/OPEN_SOURCE_STRATEGY.md) |
| Licencia Core | [`v2/LICENSE`](v2/LICENSE) (Apache-2.0) |

---

## Visión y propuesta de valor (v2)

GratiaMesh concentra en un runtime coherente lo que en arquitecturas clásicas suele repartirse entre **backend, proxy de inferencia, hooks y paneles de administración**. El objetivo es ofrecer **paridad funcional** con plataformas enterprise de IA: mismos contratos y flujos donde importa al integrador, sin obligar a orquestar media docena de servicios el día uno.

**Para quién es:** organizaciones que necesitan **gobernanza** (usuarios, API keys, auditoría), **flexibilidad de proveedor** (LLMs compatibles OpenAI, LiteLLM, trazas Langfuse/LangSmith) y **conexión a fuentes de datos** (catálogo de datasources, import desde entornos existentes), con la opción de **crecer hacia** vector store, knowledge avanzado, hooks programados y capacidades multimodales.

**Qué incluye hoy (línea base):**

- **Una imagen**, un proceso operable: FastAPI (`/api/v1`) + SPA (Astro) servidos desde el mismo origen.
- **Inferencia compatible OpenAI** vía `/raw` (modelos, chat completions, streaming donde aplica) y orquestación con **LangGraph** para chat y agentes.
- **Gestión en consola:** suscripciones, catálogo de LLMs, agentes (incl. avatares), **datasources** unificados (tipos SQL, Git, SharePoint, Drive, S3, SMB), prueba de conexión e importación de catálogos exportados desde administración clásica.
- **Operación:** panel de KPIs, auditoría HTTP/raw con retención configurable, límites de tasa en el borde y **techo de concurrencia** hacia upstream para proteger proveedores y estabilizar latencias.
- **Ajustes de producto:** branding, defaults por proveedor, vector store y trazas; versión expuesta en API y pie de la UI.
- **Portabilidad:** exportación/importación de configuración en JSON con **selección dinámica** guiada por el OpenAPI del servicio (snapshots reproducibles entre entornos).

**Hoja de ruta (paridad y ampliación):** autenticación y permisos al estilo proxy enterprise (`model_access`, integración opcional con IdP), índices vectoriales y **knowledge** con herramientas de consulta e ingesta desde datasources, **hooks** y planificación tipo orchestrator, controles de coste y guardrails, multimodal (voz, transcripción, visión) cuando el producto lo exija, y endurecimiento continuo de tests E2E y seguridad de imagen.

**Operación agentic:** plantilla de **ownership/on-call** en [`docs/OWNER_AGENTS.md`](docs/OWNER_AGENTS.md). Feedback tipo outcome (ARS): `POST /api/v1/knowledge/feedback` (thumbs + `knowledge_ids` opcional). Inferencia `/raw`/chat con **techo de tokens de salida** y timeout HTTP configurables (`SOFIA_APP_CHAT_PLATFORM_MAX_OUTPUT_TOKENS`, `SOFIA_APP_CHAT_UPSTREAM_TIMEOUT_SECONDS`).

> **Nota de empaquetado:** los ejemplos de Docker de este repositorio siguen usando la etiqueta de imagen **`gratiamesh`** mientras se completa el cambio de naming en pipelines y registries; el producto comercial es **GratiaMesh**.

## Arquitectura

```
┌─────────────────────────────────────────────┐
│  Imagen Docker                              │
│  ┌─────────────────────────────────────┐   │
│  │  uvicorn → FastAPI                   │   │
│  │    ├── /api/v1/* → Endpoints REST              │   │
│  │    ├── /raw/*   → Chat completions (OpenAI MVP) │   │
│  │    ├── data/    → SQLite (sofia.db)  │   │
│  │    └── /*       → SPA (dist/)        │   │
│  └─────────────────────────────────────┘   │
└─────────────────────────────────────────────┘
```

- **API REST**: prefijo `/api/v1` — suscripciones, LLMs, usuarios, health, etc.
- **Raw (paridad proxy)**: `GET /raw`, `GET /raw/health`, `GET /raw/v1/models`, `POST /raw/v1/chat/completions` — ver `features/llm-raw-chat-completions-parity-openai.md`. Auth: `Authorization: Bearer <api_key>` (cada usuario tiene una api_key única; al crear o al regenerar se muestra en el formulario de **Edit**; al volver a abrir Edit la clave no se lista — usar *Regenerate API key*); fallback: sesión admin por cookie.
- **Frontend SPA**: Astro — Inicio (`/`), CRUD Suscripciones (`/subscriptions`), CRUD LLMs (`/llms`), Agents (`/agents`), **Datasources** (`/datasources`: catálogo unificado, test de conexión, import JSON SofIA Admin)
- **SQLite**: fichero local `data/sofia.db` — persistencia en disco

### Concurrencia upstream (LLM / HTTP)

La app aplica un **techo duro de concurrencia async** hacia proveedores externos (LLM OpenAI-compatible, streaming de chat y peticiones HTTP a LiteLLM para sincronizar modelos):

- **Mecanismo:** un `asyncio.Semaphore` global más `httpx.Limits` alineados (mismo techo de conexiones que el semáforo), para no disparar cientos de llamadas concurrentes sin límite.
- **Valor por defecto:** **200** operaciones concurrentes máximas (columna `app_settings.max_concurrent_upstream` en SQLite/PostgreSQL).
- **Configuración:** **Settings** en la UI — campo *Max concurrent upstream (LLM / HTTP)* — o `PATCH /api/v1/app-settings` con `max_concurrent_upstream` (rango 1–10000). El valor se aplica al vuelo tras guardar.
- **Qué cubre:** llamadas al SDK OpenAI vía LangGraph (incl. test de conexión), streaming `POST /raw/.../chat/completions`, y `GET` de modelos contra la API LiteLLM en sync.
- **Beneficio:** reduce embudos hacia downstream (proveedor LLM, proxy LiteLLM): menos timeouts, menos reintentos, menos churn de sockets y presión de RAM; suele mejorar **p99** y **RPS sostenido** aunque el **p50** apenas cambie. Complementa, pero no sustituye, el **rate limit** por usuario/IP en el borde HTTP (SlowAPI): allí se limita la *tasa* de peticiones entrantes; aquí se limita la *concurrencia de salida* hacia upstream.

Código: `backend/core/concurrency.py`.

### ¿Cola + pool de workers (`asyncio.Queue` + N workers)?

**Evaluación en SofIA Light:** **no está implementado** y **no compensa** como infraestructura general en el estado actual del código.

| Enfoque | Encaja aquí |
|--------|-------------|
| **Cola acotada + workers** | Tiene sentido cuando hay **muchos ítems de trabajo internos** (p. ej. `create_task` por mensaje/job) y quieres **backpressure** en la cola y un número fijo de consumidores. |
| **Este proyecto** | Las peticiones HTTP ya son **una corrutina por request** en Starlette/uvicorn (modelo estándar); no hay bucles que disparen **una tarea nueva por mensaje**. El único `gather` de ejemplo es el demo `/demo-concurrent`; los bucles en background son **3 tareas fijas** (auditoría, réplica, sync LiteLLM). El sync LiteLLM recorre instancias en **serie** en un bucle periódico, no miles de tareas. |
| **Ya cubierto** | El **semáforo upstream** acota concurrencia hacia LLM/HTTP; el **rate limit** HTTP limita entrada. Eso ataca el riesgo de “estampida” sin añadir una cola global delante de cada endpoint. |

**Cuándo volver a valorarlo:** si aparece un productor interno de alto volumen (cola de webhooks, batch de embeddings, ingestión masiva) donde se use `create_task` por ítem o se encolen miles de jobs; entonces un `Queue(maxsize=…)` + workers puede reducir overhead de scheduling y dar **presión hacia atrás** explícita entre productores y el pool.

## Uso

### Versión (semver)

- El número de versión vive en **`VERSION`** en la raíz del paquete (p. ej. `0.2.0`).
- **API:** `GET /api/v1/version` devuelve la misma cadena (también configurable con env `SOFIA_APP_VERSION` en runtime).
- **Frontend:** en build de producción se inyecta `PUBLIC_SOFIA_APP_VERSION` y se muestra en el pie de página. En `npm run dev` sin esa variable verás **`dev`**.
- **Compatibilidad:** el backend y el layout del frontend siguen aceptando temporalmente los nombres antiguos `SOFIA_LIGHT_*` / `PUBLIC_SOFIA_LIGHT_VERSION` como respaldo.
- **Imagen Docker:** desde la raíz del proyecto:
  ```bash
  make docker-build   # genera gratiamesh:<VERSION> y gratiamesh:latest
  ```
  Equivale a `docker build --build-arg SOFIA_APP_VERSION=$(cat VERSION | tr -d '[:space:]') -t gratiamesh:<versión> -t gratiamesh:latest .`

  La imagen de producción usa **Python 3.12** sobre **Debian bookworm slim** (no Alpine) para que `pip` pueda instalar wheels con binarios (`chromadb` → `onnxruntime`, `psycopg[binary]`, etc.).

**Release:** edita `VERSION`, ejecuta `make docker-build`, publica ambas etiquetas en el registry (`:latest` y `:<VERSION>`).

**Panel Home (KPIs):** la página de inicio muestra contadores agregados (usuarios, LLMs, agents, datasources, suscripciones, sesiones, tamaño del fichero SQLite) y **salud del event loop** (lag en ms: último valor y pico en ventana ~3 s) vía `GET /api/v1/dashboard/stats`. Descripción de cada métrica: `features/dashboard-kpis.md`.

**Datasources (API):** `GET /api/v1/datasources/types`, CRUD bajo `/api/v1/datasources`, `POST .../probe` (borrador), `POST .../{id}/probe` (guardado), `POST .../import-sofia` (mismo formato de export que SofIA Admin: array `datasources`). Tipos: `sql`, `git`, `sharepoint`, `sharepoint-graph`, `drive`, `s3`, `smb`.

### Build y ejecución

```bash
# Desde la raíz del proyecto (recomendado)
make docker-build
docker run -p 8000:8000 gratiamesh:latest
```

Abre http://localhost:8000

**Persistencia SQLite (Docker):** Montar volumen para conservar datos entre reinicios:
```bash
docker run -p 8000:8000 -v $(pwd)/data:/app/data gratiamesh
```

### Usuario administrador inicial (BD vacía)

Si `data/sofia.db` no existe o la tabla de usuarios está vacía, se crea **un** usuario administrador **`root` / `root`** (nombre completo `Root`). Tras el primer arranque, gestiona cuentas en **Settings → Users**.

Con **docker compose**, puedes usar un fichero `.env` en el mismo directorio que `docker-compose.yml` (ver `.env.example`).

**Producción:** La imagen usa 4 workers por defecto (`WEB_CONCURRENCY=4`), uvloop y httptools (incluidos en `uvicorn[standard]`). Para cambiar el número de workers:
```bash
docker run -p 8000:8000 -e WEB_CONCURRENCY=8 gratiamesh
```

### Desarrollo local

**Con Docker Compose (hot reload backend + frontend):**
```bash
docker compose up --build
```
- Frontend: http://localhost:4321
- API: http://localhost:8000
- Hot reload en ambos servicios

**Imagen de producción con hot reload del backend (mounts):**
```bash
# 1. Build de la imagen
make docker-build

# 2. Ejecutar con mounts y --reload
docker compose -f docker-compose.dev-from-prod.yml up
```
- Backend: hot reload (mount `./backend` sobre `/app/backend`)
- Frontend: estático (el build incluido en la imagen)
- API: http://localhost:8000

Equivalente manual:
```bash
docker run -p 8000:8000 -v $(pwd)/backend:/app/backend \
  -e WEB_CONCURRENCY=1 \
  gratiamesh \
  python -m uvicorn backend.main:app --host 0.0.0.0 --port 8000 --reload
```

**Sin Docker (manual):**
```bash
# Terminal 1: Backend
cd backend && pip install -r requirements.txt && uvicorn backend.main:app --reload

# Terminal 2: Frontend (con proxy a /api)
cd frontend && npm install && npm run dev
```

### Makefile (desarrollo en `gratiamesh/`)

| Comando | Uso |
|---------|-----|
| `make dev` | `docker compose up -d` y seguimiento de logs (rate limit activo por defecto). |
| `make dev-e2e` | Igual con `SOFIA_APP_RATE_LIMIT_ENABLED=false` — **recomendado antes de Playwright** para evitar 429 con muchas peticiones seguidas. |
| `make dev-down` | Para el stack de compose. |
| `make logs-tail` | Últimas ~200 líneas de todos los servicios. |
| `make logs-errors` | Busca en ~400 líneas patrones tipo `error`, `exception`, `FATAL`, `ECONNREFUSED` (ruido habitual: intentos de conexión a Postgres con usuario incorrecto; frontend puede mostrar `ECONNREFUSED` al arrancar antes de que el backend esté listo). |
| `make test-e2e` | Suite E2E en `frontend/` (Playwright); requiere frontend en `4321` y API accesible vía proxy. |
| `make test-load` | Test de carga: endpoints públicos (`/health`, `/version`, `/ready`), sin auth. Requiere stack arriba. |
| `make test-load-auth` | Test de carga: endpoints autenticados (`/auth/me`, `/llm/providers`, `/agents`), login único compartido. |
| `make test-load-duration` | Test de carga modo duración (30s, 100 concurrentes); útil para comparar iteraciones. |
| `make test-load-history` | Muestra tabla comparativa de todos los runs de carga. |
| `make docker-run-load` | Ejecuta imagen `:latest` con rate limit OFF para benchmarking. |
| `make docker-run-chat-load` | Ejecuta imagen `:latest` con **mock LLM** (no consume tokens) para testear chat. |
| `make test-load-chat` | Test de carga: chat completions (non-streaming, mock LLM). |
| `make test-load-chat-stream` | Test de carga: chat completions (streaming, mock LLM). |

**E2E:** `cd frontend && npm run test:e2e:install` la primera vez. Con rate limit encendido y muchas specs, el backend puede responder 429; usa `make dev-e2e` o `.env` con `SOFIA_APP_RATE_LIMIT_ENABLED=false`. En **docker compose** el backend arranca con `SOFIA_APP_APPLICATION_RATE_LIMIT=250/minute` por defecto (más margen que la cuota `100/minute` de la imagen suelta); puedes subirla o poner `SOFIA_APP_RATE_LIMIT_ENABLED=false`.

## Estructura

```
.
├── Dockerfile
├── backend/
│   ├── main.py              # FastAPI: API + mount de estáticos
│   ├── api/                 # Endpoints REST
│   ├── core/config.py         # Settings, database_url
│   ├── core/database.py       # SQLite engine, SessionLocal, init_db
│   ├── models/                # Modelos SQLAlchemy (Subscription, LLM, User, …)
│   ├── schemas/               # Pydantic (request/response)
│   ├── middlewares/           # Security, RateLimit, CORS
│   ├── services/              # Lógica de dominio, diskcache
│   ├── docs/CACHE_PATTERN.md  # Patrón cache
│   ├── docs/MIDDLEWARES.md    # Middlewares y orden
│   ├── docs/TESTING.md        # Testing (pytest)
│   ├── tests/                 # Tests unitarios
│   └── requirements.txt
└── frontend/
    ├── src/
    │   ├── lib/          # api.ts, api.test.ts
    │   └── pages/
    ├── docs/TESTING.md
    ├── vitest.config.ts
    ├── astro.config.mjs
    └── package.json
```

## Análisis de seguridad (Trivy)

Escaneo de vulnerabilidades en la imagen Docker:

```bash
# Tras hacer build de la imagen
make docker-build
trivy image gratiamesh:latest
```

**Opciones útiles:**
```bash
# Solo vulnerabilidades HIGH y CRITICAL
trivy image --severity HIGH,CRITICAL gratiamesh

# Ignorar vulnerabilidades sin fix disponible
trivy image --ignore-unfixed gratiamesh

# Salida JSON (para CI/CD)
trivy image --format json --output trivy-report.json gratiamesh

# Fallar en CI si hay vulnerabilidades críticas
trivy image --exit-code 1 --severity CRITICAL gratiamesh
```

**Sin instalar Trivy (vía Docker):**
```bash
docker run --rm -v /var/run/docker.sock:/var/run/docker.sock \
  aquasec/trivy image gratiamesh
```

## API REST (SQLite)

Endpoints principales (ver OpenAPI en `/docs` o `/openapi.json`):

| Método | Endpoint | Descripción |
|--------|----------|-------------|
| GET | `/api/v1/health` | Liveness |
| GET | `/api/v1/ready` | Readiness (DB accesible) |
| GET | `/api/v1/version` | Versión del componente |
| GET | `/api/v1/dashboard/stats` | KPIs agregados (admin) |
| GET | `/api/v1/audit-events` | Auditoría: eventos HTTP/raw (admin, filtros y paginación) |
| GET | `/api/v1/audit-settings` | Retención de auditoría en días (default 7) |
| PATCH | `/api/v1/audit-settings` | Actualiza retención y ejecuta purga inmediata |
| POST | `/api/v1/audit-settings/purge` | Purga manual según retención guardada |
| GET | `/api/v1/scheduled-tasks` | Tareas periódicas internas (p. ej. purga por retención; no es `/subscriptions`) |
| GET | `/api/v1/subscriptions` | Lista suscripciones |
| GET | `/api/v1/subscriptions/{id}` | Obtiene suscripción |
| POST | `/api/v1/subscriptions` | Crea suscripción (name, url, cron, user_ids, roles, enabled opcional) |
| PUT | `/api/v1/subscriptions/{id}` | Actualiza suscripción |
| DELETE | `/api/v1/subscriptions/delete/{id}` | Elimina suscripción |
| GET | `/api/v1/llm` | Lista LLMs |
| GET | `/api/v1/llm/{id}` | Obtiene LLM |
| POST | `/api/v1/llm` | Crea LLM (name, provider, model_name, …) |
| PUT | `/api/v1/llm/{id}` | Actualiza LLM |
| PATCH | `/api/v1/llm/{id}/enabled` | Activa/desactiva (`{ "enabled": bool }`) |
| DELETE | `/api/v1/llm/{id}` | Elimina LLM (409 si un agente referencia ese LLM). |
| GET | `/api/v1/llm/providers` | Catálogo de proveedores LLM (campos del formulario y defaults). |
| GET | `/api/v1/agents` | Lista agentes (paridad con copilots SofIA Admin). |
| POST | `/api/v1/agents` | Crea agente (`indicator`, `agent_type`, `llm_id`, `agent_prompt`, …). |
| GET | `/api/v1/agents/{id}` | Detalle. |
| PUT | `/api/v1/agents/{id}` | Actualiza (el `indicator` no cambia). |
| DELETE | `/api/v1/agents/{id}` | Elimina. |
| PATCH | `/api/v1/agents/{id}/enabled` | Activa/desactiva (**kill-switch**): si `enabled=false`, las rutas de inferencia que usan el agente devuelven **403** y se incrementa `gratiamesh_agent_kill_switch_blocks_total` en `/metrics`. |
| GET | `/api/v1/agents/{id}/avatar` | Avatar (público, sin cookie). |
| POST | `/api/v1/agents/{id}/avatar` | Sube avatar (admin). |
| DELETE | `/api/v1/agents/{id}/avatar` | Quita avatar. |
| GET | `/api/v1/models` | Modelos chat + entradas `agent:{indicator}` (mismo cuerpo que `GET /raw/v1/models`). |
| GET | `/api/v1/app-settings` | Ajustes de aplicación (incl. `llm_provider_defaults` por proveedor). |
| PATCH | `/api/v1/app-settings` | Actualiza ajustes (defaults LLM, Langfuse, vector store, **`max_concurrent_upstream`**, **`application_log_level`** `INFO`\|`DEBUG`, etc.). |
| POST | `/api/v1/app-settings/test-langfuse` | Prueba URL y claves contra Langfuse (`GET /api/public/projects`) sin guardar. |
| POST | `/api/v1/app-settings/test-langsmith` | Prueba API key LangSmith (`Client.list_projects`) sin guardar. |
| POST | `/api/v1/app-settings/branding/avatar` | Sube avatar de marca (admin). |
| DELETE | `/api/v1/app-settings/branding/avatar` | Quita avatar de marca. |

**Config SQLite:** `DATABASE_URL` (default: `sqlite:///./data/sofia.db`).

**Nivel de registro:** en **Settings → Application** (`application_log_level`: **INFO** en producción, **DEBUG** para diagnóstico con más SQL y trazas Logfire). Antes de cargar la BD se puede forzar con **`SOFIA_APP_LOG_LEVEL`** o **`SOFIA_LIGHT_LOG_LEVEL`** (`INFO` \| `DEBUG`); al terminar `init_db` prevalece el valor guardado en `app_settings`.

**Auditoría (retención en background):** `AUDIT_PRUNE_INTERVAL_SECONDS` (segundos entre purgas, default `3600`). En tests se usa `DISABLE_AUDIT_PRUNE_LOOP=1` para no arrancar el bucle.

Si actualizas desde una versión antigua que tenía la tabla `items`, puedes eliminarla en SQLite (opcional): `DROP TABLE IF EXISTS items;`

## Cache (producción)

Estrategia híbrida:
- **lru_cache**: config/singletons (get_settings) — inmutable, máximo rendimiento
- **diskcache**: datos/lookups con TTL — persistente, compartido entre workers

Config: `CACHE_DIR` (default: `/tmp/sofia-app-cache`). Ver `backend/docs/CACHE_PATTERN.md`.

## Testing (pytest)

Tests unitarios de los endpoints API con pytest 9.x:

```bash
# Instalar deps e ejecutar tests
pip install -r backend/requirements.txt
pytest

# Verbose
pytest -v

# Solo un módulo de tests
pytest backend/tests/test_api_subscriptions.py -v
```

- **Base de datos en tests:** SQLite en memoria (`:memory:`), aislada por ejecución.
- **Documentación:** `backend/docs/TESTING.md`.

### Testing Frontend (Vitest)

Tests unitarios del cliente API:

```bash
cd frontend && npm install && npm run test
```

- **Vitest** 3.x para tests unitarios.
- `src/lib/api.ts` + `api.test.ts`: `fetchHealth` con mocks.
- **E2E (Playwright):** ver `frontend/docs/TESTING.md` y `make test-e2e`.

### Load Testing (test de carga)

Benchmarks de rendimiento con script Python nativo (`httpx` + `asyncio`):

```bash
# Endpoints públicos (sin auth): /api/v1/health, /version, /ready
make test-load

# Endpoints autenticados (login previo, sesión compartida)
make test-load-auth

# Modo duración: 30 segundos, 100 concurrentes
make test-load-duration

# Ver tabla comparativa histórica
make test-load-history
```

- **Requiere stack arriba:** levantar primero con `make dev` o `make dev-e2e`.
- **Resultados:** se guardan automáticamente en `test-results/load/`:
  - `load_YYYY-MM-DD_HH-MM-SS.json` — detalle del run.
  - `history.jsonl` — historial acumulado (append).
  - `README.md` — tabla comparativa legible.

#### Chat Completions (LangGraph + Mock LLM)

Para testear `/raw/v1/chat/completions` sin consumir tokens reales:

```bash
# 1. Arrancar imagen con mock LLM (no consume tokens)
make docker-run-chat-load

# 2. Esperar ~10s y ejecutar test de carga
make test-load-chat           # Non-streaming
make test-load-chat-stream    # Streaming
```

- **Mock LLM:** activado con `SOFIA_LOAD_TEST_MOCK_LLM=1` en el contenedor.
- **Auth:** usa `Authorization: Bearer <api_key>` (login + regenerate-api-key automático).
- **Requiere LLM configurado:** la app necesita al menos un LLM con `api_key` (puede ser cualquier valor; el mock la ignora).

## Ruff (lint y formateo Python)

[Ruff](https://docs.astral.sh/ruff/) es linter y formateador Python unificado (reemplazo de Flake8, Black, isort).

```bash
# Instalar
pip install ruff

# Lint (detectar problemas)
ruff check backend/

# Lint con auto-fix
ruff check backend/ --fix

# Formatear código (estilo Black)
ruff format backend/

# Formatear (solo preview, sin aplicar)
ruff format backend/ --diff

# Lint + format en un paso
ruff check backend/ --fix && ruff format backend/
```

**Configuración:** Crear `pyproject.toml` o `ruff.toml` en la raíz para reglas y excludes.

## Configuración del frontend para la API

En producción (Docker), frontend y backend están en el mismo origen, así que las peticiones a `/api/v1/health` funcionan directamente.

En desarrollo, el `astro.config.mjs` incluye un proxy para enviar `/api` al backend en `localhost:8000`.
