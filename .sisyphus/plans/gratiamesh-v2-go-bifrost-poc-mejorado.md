# GratiaMesh v2: Go + Bifrost + PostgreSQL POC (mejorado)

## TL;DR

> **Objetivo**: POC del backend GratiaMesh en **Go monolítico** (Chi + eino + sqlc + River + pgx) con **Astro embebido en el binario** (no hay servicio frontend separado), Bifrost OSS como LLM Gateway compartiendo PostgreSQL, y PostgreSQL como datastore único (sin Redis).
>
> **Arquitectura objetivo**:
> ```
> ┌──────────────────────────────────────┐
> │ gratiamesh (single Go binary)        │
> │  ├── Chi router  (/api, /raw, /*)    │
> │  ├── embed.FS   → Astro static dist  │
> │  ├── eino       → orquestación       │
> │  ├── River      → jobs (queue+cron)  │
> │  └── OTel       → traces + metrics   │
> └────────┬───────────────┬─────────────┘
>          │               │
>          │ HTTP          │ HTTP (PUT /tika)
>          ▼               ▼
>     ┌─────────┐    ┌──────────────┐
>     │ Bifrost │    │ Apache Tika  │
>     │  (OSS)  │    │ (extraction) │
>     └────┬────┘    └──────────────┘
>          │
>          ▼
>     ┌──────────────────────────────┐
>     │ PostgreSQL 17                │
>     │  schemas:                    │
>     │   gratia.*  (app)            │
>     │   bifrost.* (gateway state)  │
>     │  ext: pgvector, pg_trgm,     │
>     │       pg_stat_statements,    │
>     │       pgcrypto               │
>     └──────────────────────────────┘
> ```
>
> **Stack tecnológico definitivo**:
> - **HTTP**: `chi` (compat `net/http`, transparente para SSE, mejor para `embed.FS` SPA fallback)
> - **Orquestación**: `cloudwego/eino` (no `langchaingo`) — generics, ReAct, DAG, validado en producción ByteDance
> - **DB driver**: `pgx/v5` con `sqlc` para CRUD, raw `pgx` para queries vectoriales dinámicas
> - **Migrations**: `pressly/goose`
> - **Queue + cron + retries**: `riverqueue/river` (transaccional con DB, MPL-2.0)
> - **Cache**: Go in-process (`ristretto` o `bigcache`); LISTEN/NOTIFY para invalidación cross-process
> - **LLM gateway**: Bifrost OSS, **persistencia en PG compartida** (schema `bifrost.*`)
> - **Extracción de documentos**: **Apache Tika** (`apache/tika:latest-full`) vía REST `PUT /tika`. Cubre PDF, DOCX, ODT, HTML, RTF, EPUB, etc. + OCR opcional (Tesseract). Apache-2.0.
> - **Auth**: `golang-jwt/jwt/v5` + `argon2id` (`golang.org/x/crypto/argon2`)
> - **Observability**: OpenTelemetry (`otelhttp`, `otelpgx`) → OTLP collector; Prometheus exporter; **NO** `pg_net`/`pg_cron`/`pgmq`
> - **Frontend**: Astro existente, build estático embebido en binario via `//go:embed`, **comprimido con brotli/gzip** servido por middleware Chi (`CAFxX/httpcompression`). Pre-compresión opcional con `astro-compress` para evitar CPU en runtime. **Sin WebSocket** en POC (polling simple si hace falta live updates).
> - **Memoria de chat**: tablas `gratia.chat_sessions` + `gratia.chat_messages` con `MessageStore` que devuelve `[]*schema.Message` para inyectar en grafos eino (D16).
> - **Versionado de embeddings**: tabla `gratia.chunk_embeddings` separada de `knowledge_chunks`, particionada por `embedding_model`. Permite re-indexación progresiva al cambiar de modelo (OpenAI ↔ Voyage ↔ Cohere) sin downtime (D15).
> - **Dead Letter Queue**: tabla propia `gratia.failed_jobs` (River OSS no incluye DLQ — es Pro). Worker hooks copian jobs `discarded` con error clasificado para revisión admin (D14).
>
> **Servicios en Docker Compose (4)**:
> 1. `gratiamesh` (Go binary con UI embebida)
> 2. `bifrost` (LLM gateway, persistencia en PG compartida)
> 3. `gratia-db` (PostgreSQL custom con extensiones)
> 4. `tika` (Apache Tika server, extracción de documentos)
>
> **Esfuerzo estimado**: Large (6-8 semanas)
> **Ejecución paralela**: 4 waves + verificación final
> **Ruta crítica**: T1 → T5 → T7 → T8 → T11 → T14 → T22 → F1-F4

---

## Context

### Solicitud Original
Replantear GratiaMesh con arquitectura nueva:
- Go en lugar de Python + LangGraph
- Bifrost como gateway LLM (reemplaza LiteLLM)
- PostgreSQL desde cero con extensiones core
- Mantener funcionalidades: datasources, knowledge, agents, dashboard, audit
- Es POC — validar stack, no migrar datos

### Decisiones Tomadas (este plan reemplaza al original)

#### D1. Frontend Astro embebido en binario Go (NO servicio paralelo)

**Decisión**: el output estático de Astro (`output: "static"` ya configurado en `frontend/astro.config.mjs`) se embebe en el binario Go con `//go:embed all:web/dist`. Chi sirve los assets con SPA fallback.

**Justificación**:
- Replicamos exactamente el patrón de **Bifrost** (PR #145), que embebe su Next.js dashboard con `embed.FS` y lo sirve desde el mismo binario.
- Same-origin → CORS muere, cookies `SameSite=Strict` posibles, no hay desincronización front/back en deploy.
- 4 servicios en compose en lugar de 5 (gratiamesh, bifrost, gratia-db, tika).
- Coherencia con la imagen actual de Python (que ya hace multi-stage Node→Python sirviendo estáticos desde FastAPI).

**Trade-off aceptado**:
- Hot-reload en dev necesita 2 procesos: `astro dev` en `:4321` con proxy a `:8080` para `/api/*`. Esto **ya existe** en `astro.config.mjs` líneas 31-46. No hay trabajo nuevo.
- Cambios de frontend exigen rebuild Go. Mitigación: `air` reescribe `dist/` en el container y recompila.

**Sin WebSocket en POC**: si hace falta live updates (logs, ingesta), polling cada 2-5s es suficiente. Eliminamos toda la complejidad de WS en T0.

#### D2. `eino` (CloudWeGo) como orquestación, NO `langchaingo`

**Decisión**: la capa de agentes/RAG/chains usa `github.com/cloudwego/eino` y `eino-ext`.

**Justificación**:
- `langchaingo` admite explícitamente "no LangGraph equivalent, no multi-agent orchestration, no checkpointing, streaming roto en agents". Construir esto a mano es deuda garantizada.
- `eino` (ByteDance) tiene grafos DAG, ReAct, generics Go, streaming nativo, validado en producción a escala (Doubao). 9.7k stars, commits cada pocos días.
- API compose-style cercana a LangGraph: `compose.NewGraph[I, O]()`, `AddChatModelNode`, `AddRetrieverNode`, `AddBranch` (condicionales).
- Componentes desacoplados: podemos usar `eino-ext/components/embedding/openai` y `eino-ext/components/retriever/pgvector` reutilizando lo que la comunidad ya escribió.

**Boundary claro — usar las abstracciones nativas de Eino**:

Eino define dos interfaces canónicas que el orquestador (grafos `compose.NewGraph[I, O]()`) consume. Implementamos esas interfaces en gratiamesh, NO inventamos las nuestras paralelas:

```go
// firmas oficiales de eino (cloudwego/eino/components/{retriever,indexer})
type Retriever interface {
    Retrieve(ctx context.Context, query string, opts ...Option) ([]*schema.Document, error)
}

type Indexer interface {
    Store(ctx context.Context, docs []*schema.Document, opts ...Option) (ids []string, err error)
}
```

**Adapter pattern** — ubicación de cada cosa:

| Capa | Ubicación | Conoce |
|---|---|---|
| Grafos eino (orquestador) | `internal/agents/*.go` | Solo `retriever.Retriever` y `indexer.Indexer` (interfaces de eino) |
| Adapter gratia → eino | `internal/retrieval/eino_adapter.go`, `internal/extraction/eino_adapter.go` | Implementa las interfaces de eino, recibe en su constructor `*vectorrepo.VectorRepo`, `*db.Queries`, `Embedder` |
| Implementación storage | `internal/repository/vectorrepo/` (pgx) y `internal/db/` (sqlc) | SQL puro, sin saber nada de eino ni schema.Document |

**Regla absoluta**: el grafo eino que recibe el `Retriever` por inyección **no puede importar** `internal/db`, `internal/repository/*`, `pgx`, ni `sqlc`. Si lo hace, el adapter está mal hecho.

```go
// internal/retrieval/eino_adapter.go
type EinoHybridRetriever struct {
    vectors  *vectorrepo.VectorRepo  // pgx puro (D12)
    embedder Embedder                 // Gateway → Bifrost
}

// Implementa eino-retriever.Retriever
func (e *EinoHybridRetriever) Retrieve(ctx context.Context, query string, opts ...retriever.Option) ([]*schema.Document, error) {
    o := retriever.GetCommonOptions(&retriever.Options{TopK: ptr(10)}, opts...)
    emb, err := e.embedder.Embed(ctx, query)
    if err != nil { return nil, err }
    chunks, err := e.vectors.SearchHybridChunks(ctx, emb, query, /*filter*/, /*opts con TopK*/)
    if err != nil { return nil, err }
    return chunksToDocs(chunks), nil  // mapper local, no expone tipos internos
}
```

```go
// internal/extraction/eino_adapter.go
type EinoChunkIndexer struct {
    queries  *db.Queries              // sqlc para metadata + chunk INSERT
    vectors  *vectorrepo.VectorRepo   // pgx para BulkUpsertEmbeddings
    embedder Embedder
}

// Implementa eino-indexer.Indexer
func (e *EinoChunkIndexer) Store(ctx context.Context, docs []*schema.Document, opts ...indexer.Option) ([]string, error) {
    embeddings, err := e.embedder.EmbedBatch(ctx, extractTexts(docs))
    if err != nil { return nil, err }
    return e.vectors.BulkUpsertEmbeddings(ctx, docs, embeddings)
}
```

**Beneficios concretos**:
- El grafo eino RAG (`Retriever → ChatModel`) es **idéntico al de los ejemplos oficiales**, lo que facilita usar nuevos componentes de `eino-ext` sin modificar nuestro código de orquestación.
- Tests de grafos: mockeamos `retriever.Retriever` con `httptest`-style fakes, sin levantar PG.
- Si mañana añadimos un retriever de `Elasticsearch`, `Weaviate` o `eino-ext/components/retriever/...` oficial, es swap por inyección sin tocar grafos.
- Si swap eino por otra librería: sólo se rescriben los adapters; los repos sqlc/pgx no se tocan.

#### D3. Chi como router HTTP

**Decisión**: `github.com/go-chi/chi/v5`.

**Justificación validada**:
- **SSE**: Chi expone `http.ResponseWriter` original. Type-assertion a `http.Flusher` directa, sin capas. Echo y Gin meten su `ResponseWriter` envuelto que requiere unwrap explícito y rompe con algunos middlewares.
- **Ecosistema Go**: la "moneda de cambio" es `http.Handler`. Cualquier middleware standard (Prometheus, OTel, sentry, ratelimit) se conecta sin adaptador. Si Bifrost (u otro proveedor) publica un middleware oficial, será `http.Handler` y entra directo.
- **embed.FS SPA fallback**: `r.Handle("/*", spa(distFS))` es 1 línea. Chi maneja el catch-all de forma predecible para que el router del SPA tome control.
- **Performance**: 78k req/s con 2.1 KB/req (la menor allocation). Diferencia con Echo/Gin es ruido para nuestro workload.

**Rechazado**:
- Echo (sin justificación estratégica, wrappers extra)
- Gin (sí maduro, pero allocations mayores y APIs propietarias)
- Fiber (rompe `net/http`, mata middleware genérico)

#### D4. PostgreSQL como datastore único

**Extensiones MÍNIMAS habilitadas** (eliminamos la sopa anterior):

| Extensión | Para qué |
|---|---|
| `pgvector` | Embeddings + ANN search (HNSW + halfvec) |
| `pg_trgm` | Fuzzy search lexical para hybrid retrieval (RRF) |
| `pg_stat_statements` | Observability gratis de queries |
| `pgcrypto` | UUID v4, hashing utilitarios |

**Eliminadas del plan original**:
- `pg_cron` → River cubre scheduling con `river.PeriodicJob`
- `pgmq` → River es la queue, no duplicar
- `pg_net` → anti-patrón. Go tiene el mejor cliente HTTP, no disparar HTTP desde triggers SQL
- `pgvectorscale` → solo si superamos 10M vectores, no en POC

**Cache en PG/Go (no Redis)**:
- Cache in-process: `ristretto` (LRU TTL eficiente) para models list, prompts, settings
- Invalidación cross-process: `LISTEN/NOTIFY` de PG si en algún momento hay >1 réplica
- Redis eliminado del compose. Si en producción hace falta cache distribuido, decisión posterior.

**pgvector configuración POC**:
- Tipo: `vector(1536)` para OpenAI embeddings; `halfvec(1536)` opcional para reducir storage 50%
- Índice: HNSW con `m=16, ef_construction=64` (defaults sensatos); `hnsw.ef_search=40` por defecto
- Particionado lógico: tabla `knowledge_chunks` particionada por `tenant_id` (o `knowledge_id` si single-tenant). Cada partición tiene su propio HNSW. Permite scaling sin sharding físico.
- `maintenance_work_mem=512MB` para builds aceptables en POC

#### D5. Bifrost OSS conectado a la MISMA PostgreSQL (no SQLite efímero)

**Decisión**: Bifrost OSS usa el `config_store` de PostgreSQL apuntando a `gratia-db` con schema `bifrost.*` separado.

**Justificación validada con docs**:
- Bifrost OSS **sí soporta PostgreSQL externo** como ConfigStore (no es feature Enterprise). Lo único Enterprise es el clustering multinodo P2P/Raft, que no necesitamos en POC.
- "OSS es suficiente para 3000-5000 RPS en una sola instancia" — sobra para POC.
- Schema separado (`bifrost.*` vs `gratia.*`) evita colisiones; mismas conexiones, mismo backup.
- Resuelve el problema del "bootstrap efímero": si Bifrost reinicia mantiene su estado, no hay race condition con el bootstrap script.

**Flujo de Sincronización y Fuente de la Verdad**:

La gestión de proveedores LLM sigue un patrón de reconciliación unidireccional, donde GratiaMesh es el "control plane" y Bifrost es el "data plane".

1.  **Fuente de la Verdad (Declarativa) - `gratia.llm_providers`**:
    - Esta tabla en la base de datos de GratiaMesh contiene el **estado deseado** (el "intent") que el administrador configura desde la UI.
    - **No contiene API keys**. Define qué modelos de los disponibles en Bifrost se quieren usar, bajo qué alias, y con qué políticas de GratiaMesh (ej: qué agente puede usar qué modelo).

2.  **Fuente de la Verdad (Real) - Estado de Bifrost**:
    - Bifrost gestiona la configuración real de los proveedores upstream (OpenAI, Anthropic, etc.) y sus API keys. Estas keys se proveen a Bifrost directamente (vía env vars o su UI/API), **nunca a través de GratiaMesh**.
    - El estado interno de Bifrost (sus rutas, virtual keys, budgets) es la verdad operativa en un momento dado.

3.  **Proceso de Reconciliación (Controller-style)**:
    - Un worker en Go (`internal/llmgateway/reconciler.go`), ejecutado como un job periódico de River (`ReconcileBifrostJob`, D14), se encarga de la sincronización.
    - **El flujo es**:
        a. **Leer el estado deseado**: `SELECT * FROM gratia.llm_providers;`
        b. **Leer el estado actual**: Llama a las APIs de Bifrost (`GET /api/providers`, `GET /api/routes`, `GET /api/virtual-keys`).
        c. **Comparar y Actuar (Diffing)**: El reconciliador calcula la diferencia y ejecuta acciones para que el estado de Bifrost refleje el de GratiaMesh:
            - **Crear**: Si un provider/ruta existe en `gratia` pero no en Bifrost, se llama a `POST /api/routes` en Bifrost.
            - **Actualizar**: Si una propiedad gestionada por GratiaMesh (ej: el `target` de una ruta virtual) cambia, se llama a `PUT /api/routes/{id}`.
            - **Eliminar**: Si un provider/ruta se elimina de `gratia`, se llama a `DELETE /api/routes/{id}` en Bifrost.
    - El proceso es **idempotente**: si se ejecuta múltiples veces sin cambios en `gratia.llm_providers`, no se realizan llamadas a la API de Bifrost. Si Bifrost se reinicia o pierde estado (improbable con PG store), el reconciliador lo restaurará a partir del estado deseado en la siguiente ejecución.

#### D6. Dashboard de gratiamesh propio (NO embed iframe de Bifrost)

**Decisión**: páginas de dashboard/analytics se renderizan en gratiamesh (Astro+React), consumiendo:
- Datos propios (agents, knowledge stats, audit) desde `gratia.*`
- Datos de Bifrost (usage, cost, latency) vía `GET /api/usage` proxy desde Go

**Justificación**: UX consistente, branding, control de acceso unificado, no depende del puerto interno 8080 de Bifrost.

**Trade-off**: hay que escribir las visualizaciones (no las heredamos del dashboard de Bifrost). Aceptable: las vistas core son ~6 (KPIs home, usage timeline, cost breakdown, top models, top users, errors).

#### D7. Agentes ejecutados en River jobs, NO inline en handler HTTP

**Decisión**: cuando un usuario lanza un flujo de agente complejo (RAG, multi-step, ingest), el handler de Chi:
1. Persiste la solicitud en `gratia.agent_runs` (estado `pending`)
2. Encola un `River` job tipado
3. Devuelve 202 + `run_id` + URL para polling/SSE

El worker River ejecuta el grafo eino, escribe estado intermedio, y emite chunks SSE a un stream PG (LISTEN/NOTIFY) que el handler relee.

**Casos en handler directo (síncrono)**:
- `/raw/v1/chat/completions` proxy directo a Bifrost (sin orquestación gratia)
- Chat simple de agente sin tools (single LLM call)

**Justificación**: LLMs son lentos y propensos a rate-limit. Bloquear handlers HTTP los hace agotar conexiones y cancelar por timeout. River da retry transaccional, observabilidad de jobs, recuperación tras crash.

#### D8. Knowledge: Hybrid retrieval con RRF (pgvector + pg_trgm)

**Decisión**: el retriever no usa solo similitud semántica. Combina:
1. Top-K por similitud coseno (`pgvector` `<=>`)
2. Top-K por similitud trigramática (`pg_trgm` `%`)
3. Fusión con **Reciprocal Rank Fusion** (RRF, `k=60` por defecto)

**Justificación**: agentes IA fallan con términos técnicos muy específicos (números de modelo, identificadores, siglas) si solo hay búsqueda semántica. RRF da resultados sólidos sin necesidad de reranker entrenado.

**Implementación**:
- SQL del RRF en `internal/repository/vectorrepo/search.go` (D12 — pgx puro, una sola CTE)
- Adapter para eino en `internal/retrieval/eino_adapter.go` (`EinoHybridRetriever` que **implementa la interfaz oficial `cloudwego/eino/components/retriever.Retriever`**, ver D2)
- El grafo eino RAG consume sólo `retriever.Retriever`. No conoce `vectorrepo`, ni `pgx`, ni `sqlc`.

#### D9. Observabilidad con OpenTelemetry (no extensiones PG)

**Decisión**:
- `otelhttp` middleware en Chi → traces de cada request
- `otelpgx` tracer en pgx pool → spans por query
- `eino` tiene callbacks/middleware para emitir spans en cada nodo del grafo
- Bifrost ya emite traces OTLP — los recibimos y correlacionamos
- Cliente Tika (`internal/extraction/tika.go`) crea spans con atributos: `tika.content_type`, `tika.size_bytes`, `tika.duration_ms`, `tika.ocr_used`, `tika.retry_count`
- Exporter: OTLP a `tempo`/`jaeger` (opcional via compose profile `--profile observability`)
- Métricas Prometheus en `/metrics` (request count, latency, errors, agent_run_states, llm_tokens, `tika_extractions_total{content_type,status}`, `tika_extraction_duration_seconds`)

**Justificación**: el cuello de botella es la latencia LLM, no SQL. Saturar PG con extensiones de métricas es ruido. OTel + Prometheus dan visibilidad real del flujo `Chi → eino → Bifrost → provider`.

#### D10. Apache Tika como servicio de extracción (NO `pdfcpu`, NO `unipdf`)

**Decisión**: extracción de documentos delegada a **Apache Tika Server** (`apache/tika:latest-full`) corriendo como contenedor en docker-compose. Gratiamesh hace `PUT /tika` con el binario y recibe texto plano (o XHTML si `Accept: application/xhtml+xml`).

**Justificación**:
- **Licencia limpia**: Apache-2.0 (`unipdf` es AGPL → incompatible con cierre comercial).
- **Superset funcional**: Tika cubre PDF, DOCX, ODT, RTF, HTML, EPUB, XLS/XLSX, PPT/PPTX, Markdown, código fuente, imágenes (con OCR), emails, archivos comprimidos. `pdfcpu` solo PDF.
- **Calidad**: Tika es el estándar de facto industrial para extracción (usado por Apache Solr, ElasticSearch ingest pipelines, OpenWebUI, RAG frameworks). Maneja PDFs escaneados con OCR (Tesseract integrado en `latest-full`), tablas con TabulaPDF, formularios.
- **Aislamiento de dependencia pesada**: Java/JVM + Tesseract no entran en el binario Go. Servicio separado escala/falla independiente. Si necesitamos más extracción, levantamos réplicas de `tika` sin tocar gratiamesh.
- **Evolución libre**: añadir DOCX/ODT/HTML al POC es solo cambiar el `Content-Type` detectado (Tika autodetecta). No requiere nueva dependencia.
- **Operación**: REST API estable (1.x desde 2014, 2.x desde 2022). Healthcheck simple `GET /version`.
- **Coste**: imagen `apache/tika:latest-full` ~700MB (incluye OCR). Si OCR no se necesita en POC, usar `apache/tika:latest` (~250MB) sin Tesseract.

**Trade-offs aceptados**:
- +1 servicio en compose (4 en lugar de 3). Asumible: cada servicio tiene un rol claro y separable.
- Latencia de red local (~1-5ms por extracción) vs in-process. Irrelevante para ingest async vía River.
- JVM consume ~500MB RAM en idle. Asumible para POC (configurable `JAVA_TOOL_OPTIONS=-Xmx512m`).

**Configuración POC**:
- Imagen inicial: `apache/tika:latest-full` (con OCR habilitado para PDFs escaneados — caso real frecuente)
- Timeout extracción: 120s configurable
- Tamaño máximo: 50MB upload (configurable en gratiamesh, no en Tika)
- TXT plano: lo procesa stdlib Go (no enviar a Tika, es overhead inútil)

#### D11. Auth con Argon2id, NO bcrypt

**Decisión**: hashing de contraseñas con `golang.org/x/crypto/argon2` (`argon2.IDKey`).

**Parámetros POC** (sweet spot para no matar latencia de login en servidores modestos):
| Parámetro | Valor | Notas |
|---|---|---|
| `time` (iterations) | `1` | suficiente cuando `memory` es alto; subir a 2-3 en prod si hardware lo permite |
| `memory` (KiB) | `64 * 1024` (64 MB) | mínimo recomendado OWASP 2023 para argon2id |
| `threads` (parallelism) | `4` | aprovecha multi-core sin saturar; bajar a 1-2 en VMs pequeñas |
| `keyLen` | `32` | output 256 bits |
| `saltLen` | `16` | salt único por usuario, generado con `crypto/rand` |

**Storage**: encoded string PHC: `$argon2id$v=19$m=65536,t=1,p=4$<salt>$<hash>` en `users.password_hash` (TEXT). Esto permite cambiar parámetros en el futuro sin migración: cada hash trae consigo sus propios params.

**Justificación**:
- **Bcrypt es puramente CPU-bound**: un atacante con GPU moderna puede paralelizar miles de intentos de bcrypt. La función no requiere memoria significativa.
- **Argon2id es memory-hard**: cada intento de hash requiere alocar 64 MB. Atacantes con GPUs (cientos de cores pero memoria limitada por core) y ASICs personalizados (diseñados para ops específicas, no para mover RAM) pierden su ventaja casi por completo.
- **Argon2id (variante mixta)** es la recomendada por OWASP frente a Argon2i (resistente a side-channel pero más débil contra TMTO) y Argon2d (resistente a GPU pero vulnerable a side-channel).
- **`golang.org/x/crypto/argon2`** es la implementación oficial del Go team, mantenida con la misma rigurosidad que el resto de stdlib crypto. No usar wrappers de terceros que añaden complejidad sin valor.
- **PHC string format**: portable y self-describing. Si en 2 años subimos `time=3`, los hashes viejos se siguen verificando con sus parámetros originales hasta que el usuario rote password.

**"Fresh start" justifica el cambio**: migrar de bcrypt a argon2id en una base existente requiere doble verificación (intentar bcrypt primero, rehash a argon2id en login exitoso). Como POC es base limpia, evitamos esa deuda.

**JWT**: sigue con `golang-jwt/jwt/v5` (HS256 en POC; considerar EdDSA con `ed25519` en prod por rotación de keys más simple).

#### D12. Hybrid Approach: sqlc para el 90% del esquema + pgx puro para vector search

**Decisión**: el acceso a base de datos sigue una división explícita y estricta:

- **`sqlc` cubre ~90% del esquema** (lo *aburrido* y de alto volumen):
  - `gratia.users`, `gratia.api_keys`, `gratia.sessions`
  - `gratia.agents`, `gratia.agent_runs`, `gratia.agent_run_chunks` (logs intermedios de eino)
  - `gratia.chat_sessions`, `gratia.chat_messages` (D16)
  - `gratia.knowledge` (metadata, `extracted_text`, `metadata JSONB`)
  - `gratia.knowledge_chunks` para INSERT/DELETE/UPDATE/SELECT por id (NO búsqueda vectorial)
  - `gratia.chunk_embeddings` para INSERT/DELETE (NO búsqueda) — D15
  - `gratia.failed_jobs` (D14, DLQ propia)
  - `gratia.llm_providers`, `gratia.datasources`, `gratia.app_settings`
  - `gratia.feedback`, `gratia.usage_log`
  - Agregaciones del dashboard (counts, group by, joins)
- **`pgx` puro en repositorio dedicado** cubre el ~10% restante:
  - `internal/repository/vectorrepo/` con métodos: `SearchSimilarChunks`, `SearchHybridChunks` (RRF), `BulkUpsertEmbeddings`
  - Cualquier query que use operadores `<=>`, `<->`, `<#>` con parámetros dinámicos (top-K variable, filtros condicionales por tenant/agent/knowledge_id, RRF window functions)
  - Queries con CTEs grandes que no se prestan a sqlc

**Estructura concreta del repositorio**:
```
internal/
├── db/                        # generado por sqlc — no editar a mano
│   ├── querier.go             # interface (mock-friendly)
│   ├── models.go              # tipos generados desde schema
│   ├── users.sql.go
│   ├── agents.sql.go
│   ├── agent_runs.sql.go
│   ├── chat_sessions.sql.go
│   ├── chat_messages.sql.go
│   ├── knowledge.sql.go
│   ├── knowledge_chunks.sql.go  # solo CRUD básico
│   ├── chunk_embeddings.sql.go  # solo CRUD básico (D15)
│   ├── failed_jobs.sql.go       # DLQ (D14)
│   ├── llm_providers.sql.go
│   ├── datasources.sql.go
│   ├── app_settings.sql.go
│   └── ...
├── repository/
│   ├── vectorrepo/            # PGX PURO — escrito a mano
│   │   ├── repo.go            # NewVectorRepo(pool *pgxpool.Pool)
│   │   ├── search.go          # SearchSimilarChunks, SearchHybridChunks
│   │   ├── bulk.go            # BulkUpsertEmbeddings con COPY o batch
│   │   └── repo_test.go       # testcontainers PG real
│   └── doc.go                 # explica el boundary
└── ...
queries/                       # input para sqlc generate
├── users.sql
├── agents.sql
├── agent_runs.sql
├── chat_sessions.sql
├── chat_messages.sql
├── knowledge.sql
├── knowledge_chunks.sql       # SELECT/INSERT/DELETE/UPDATE genérico
├── chunk_embeddings.sql       # CRUD genérico (no <=>)
├── failed_jobs.sql            # DLQ CRUD
└── ...
sqlc.yaml                      # type overrides: vector→pgvector.Vector, halfvec, etc.
```

**Reglas del boundary** (enforce en code review):
1. Si la query lleva `<=>`, `<->`, `<#>`, `similarity()`, `RANK()`/`ROW_NUMBER()` con CTE → `vectorrepo`
2. Si la query es CRUD (INSERT/UPDATE/DELETE/SELECT por PK/UK) → `sqlc`
3. Si la query es agregación simple (`COUNT`, `SUM`, `GROUP BY`) → `sqlc`
4. **NUNCA** mezclar: un handler usa `db.Querier` o `vectorrepo.VectorRepo`, pero las funciones del mismo módulo no comparten estilo.
5. Ambos comparten el mismo `*pgxpool.Pool` (1 sola pool, no duplicar)
6. **El orquestador de eino NO importa `internal/db` ni `internal/repository/*`** (ver D2). Sólo recibe interfaces `retriever.Retriever` / `indexer.Indexer` de eino. Los adapters (`internal/retrieval/eino_adapter.go`, `internal/extraction/eino_adapter.go`) son la única capa que conoce simultáneamente la interface de eino y los repos sqlc/pgx. Esto cierra el círculo: el grafo de agentes no sabe ni le importa si los datos vienen de un `sqlc.New(db)` o de una query manual de pgx.

**Justificación**:
- **sqlc** te da type safety + zero-cost al compilar, perfecto para esquemas grandes y estables. El generado es predecible, fácil de mockear (interface `Querier`), y elimina bugs de strings SQL mal formateados.
- **pgx puro** te da control total para queries vectoriales que sqlc no entiende bien (operadores custom, CTEs con RRF, COPY para bulk insert). Aquí la velocidad y flexibilidad importan más que el boilerplate.
- **Boundary explícito** evita el anti-patrón "todo sqlc forzado" (queries imposibles) y "todo pgx a mano" (tedio + bugs en CRUD trivial).

**Ejemplo concreto** (lo que VA en `vectorrepo/search.go`):
```go
// SearchSimilarChunks: top-K por similitud coseno, opcionalmente filtrado por tenant/knowledge.
func (r *VectorRepo) SearchSimilarChunks(
    ctx context.Context,
    queryEmbedding pgvector.Vector,
    embeddingModel string,           // D15: filter por modelo (partition pruning)
    knowledgeIDs []uuid.UUID,
    k int,
) ([]Chunk, error) {
    rows, err := r.pool.Query(ctx, `
        SELECT kc.id, kc.knowledge_id, kc.content, 1 - (ce.embedding <=> $1) AS score
        FROM gratia.chunk_embeddings ce
        JOIN gratia.knowledge_chunks kc ON kc.id = ce.chunk_id
        WHERE ce.embedding_model = $2
          AND ($3::uuid[] IS NULL OR kc.knowledge_id = ANY($3))
        ORDER BY ce.embedding <=> $1
        LIMIT $4
    `, queryEmbedding, embeddingModel, knowledgeIDs, k)
    // ... scan
}

// SearchHybridChunks: RRF entre vector + trigram (ver T11).
func (r *VectorRepo) SearchHybridChunks(...) ([]Chunk, error) { ... }
```

**Lo que NO va en `vectorrepo`** (sigue en sqlc, `queries/*.sql`):
```sql
-- name: GetChunkByID :one
SELECT * FROM gratia.knowledge_chunks WHERE id = $1;

-- name: DeleteChunksByKnowledgeID :exec
DELETE FROM gratia.knowledge_chunks WHERE knowledge_id = $1;

-- name: CountChunksByKnowledge :many
SELECT knowledge_id, COUNT(*) FROM gratia.knowledge_chunks GROUP BY knowledge_id;

-- name: ListChatMessages :many
SELECT * FROM gratia.chat_messages WHERE session_id = $1 ORDER BY ord ASC LIMIT $2;
```

#### D13. Astro build optimizado + compresión en middleware Chi

**Decisión**: maximizar la calidad del bundle estático y servirlo comprimido desde el binario Go. La UI embebida es un activo de larga vida (cada minuto que ahorras de bytes lo gana cualquier usuario en cada visita).

**Astro build (configurar en `frontend/astro.config.mjs`)**:
- `compressHTML: true` (Astro 5 default — confirmar)
- `build.inlineStylesheets: 'auto'` para CSS pequeño inline
- `build.assets: '_astro'` (ya configurado) con cache-busting hash en filename → permite cabeceras inmutables
- `prefetch: { defaultStrategy: 'viewport' }` (ya configurado)
- `vite.build.minify: 'esbuild'`, `cssMinify: 'lightningcss'` (más rápido y mejor que cssnano)
- `vite.build.target: 'es2022'` (no `esnext` para compat) — reduce polyfills
- `vite.build.modulePreload: { polyfill: false }` (browsers modernos)
- Pre-compresión opcional con `astro-compress` integration: genera `*.gz` y `*.br` junto a cada asset → Chi puede servirlos directamente sin re-comprimir en runtime

**Chi middleware de compresión**:
- `github.com/CAFxX/httpcompression` (mejor que `chi/middleware/compress`):
  - Soporta gzip, deflate, brotli (`andybalholm/brotli`) y zstd
  - Negocia `Accept-Encoding` correctamente (q-values)
  - Streaming-aware (no buffearea respuestas grandes)
- Aplicar a todas las rutas excepto SSE (`/raw/v1/chat/completions`, `/api/v1/agents/runs/*/stream`) — comprimir streams es contraproducente
- Si Astro genera `.gz`/`.br` precomprimidos: middleware custom que los sirve directamente cuando `Accept-Encoding` los soporta, evitando recomprimir en cada request (gana en CPU)
- Cabeceras para assets `_astro/*`: `Cache-Control: public, max-age=31536000, immutable` (los hashes en filenames hacen seguro el inmutable)
- `index.html` y rutas SPA fallback: `Cache-Control: no-cache` (siempre fresh para detectar deploys)

**Métricas de éxito esperadas** (POC con UI Astro actual):
- HTML inicial: ~5-10 KB (br) por página
- JS bundle inicial: ~80-120 KB (br) total
- Time-to-interactive en localhost: < 200 ms

**Trade-offs aceptados**:
- Brotli en runtime cuesta ~2-5ms CPU por respuesta. Con assets precomprimidos en build, el cost va a 0.
- Imagen Docker crece ~3-5 MB por las variantes `.gz`/`.br`. Asumible.

#### D14. River OSS + Dead Letter Queue propia para extracciones fallidas

**Contexto**: River OSS retiene jobs `discarded` (tras `max_attempts`) en `river_job` por 7 días y los borra. **Dead Letter Queue (DLQ) es feature de River Pro** (no la usamos, OSS only).

**Decisión**: implementar DLQ propia con tabla `gratia.failed_jobs` + worker middleware.

**Patrón**:
- Migration crea `gratia.failed_jobs`:
  ```sql
  CREATE TABLE gratia.failed_jobs (
      id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
      job_kind     TEXT NOT NULL,        -- 'IngestKnowledgeJob', 'AgentRunJob', etc.
      job_args     JSONB NOT NULL,        -- args originales del job
      attempts     INT NOT NULL,
      last_error   TEXT NOT NULL,
      error_kind   TEXT,                  -- 'tika_timeout', 'tika_unsupported', 'embed_quota', etc.
      created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
      original_id  BIGINT,                -- river_job.id de referencia
      retried_at   TIMESTAMPTZ,           -- NULL hasta que se reintenta manualmente
      retried_by   UUID                   -- user_id del admin que reintentó
  );
  CREATE INDEX ON gratia.failed_jobs (job_kind, created_at DESC);
  ```
- Hook en cada worker River: si el último attempt va a fallar (`job.Attempt >= job.MaxAttempts && err != nil`), copiar a `failed_jobs` antes de devolver el error. River marcará el job como `discarded` y limpieza normal procede.
- `max_attempts` por kind:
  - `IngestKnowledgeJob`: 3 (Tika puede fallar por timeout en PDFs grandes — pocas iteraciones, mejor moverlo a DLQ rápido)
  - `AgentRunJob`: 2 (LLM rate-limit típicamente se resuelve solo o no)
  - `ReconcileBifrostJob`: 5 (es periodic, no urgente)
- Errores **clasificados** (no todos van a DLQ):
  - Errores transitorios (`timeout`, `connection refused`, `429 rate-limit`) → reintento normal
  - Errores permanentes (`unsupported file type`, `corrupted file`, `4xx no-rate-limit`) → **fail-fast a DLQ con `River.Cancel()`** sin agotar reintentos
- Endpoints admin (montados bajo `/api/v1/admin/dlq/`):
  - `GET /api/v1/admin/dlq?kind=IngestKnowledgeJob` → listado paginado
  - `GET /api/v1/admin/dlq/{id}` → detalle (args, error, stack)
  - `POST /api/v1/admin/dlq/{id}/retry` → re-encola en River, marca `retried_at`
  - `DELETE /api/v1/admin/dlq/{id}` → soft delete después de revisión
- Métrica Prometheus: `failed_jobs_total{kind,error_kind}` para alertar
- River UI bajo `/_river/` muestra los jobs `discarded` recientes (últimos 7 días) — complementario a la DLQ persistente

**Justificación**:
- Tika no es 100% confiable en PDFs corruptos / contraseña / OCR de mala calidad. Sin DLQ, perdemos visibilidad de qué documentos no se ingestaron correctamente y por qué.
- DLQ propia + endpoints admin permite a operaciones (humanos) reintentar manualmente o aceptar la pérdida con auditoría.
- Diferenciar errores transitorios vs permanentes evita gastar 25 reintentos en algo que nunca va a funcionar (ej: PDF dañado).

#### D15. Versionado de modelo de embeddings + tabla `chunk_embeddings` separada

**Contexto**: Si cambias el modelo de embeddings (ej: `text-embedding-3-small/1536` → `voyage-3-large/1024`), las dimensiones cambian. No puedes meter `vector(1024)` en una columna `vector(1536)`. Más aún: aunque la dimensión sea igual, los espacios vectoriales no son compatibles (un embedding OpenAI no es comparable contra uno Voyage).

**Decisión**: separar embeddings en una tabla aparte `gratia.chunk_embeddings`, particionada por `embedding_model`. El chunk de texto vive una sola vez en `knowledge_chunks`; los embeddings viven en filas N:1.

**Esquema**:
```sql
-- Texto del chunk: una fila por chunk (no se duplica al cambiar modelo)
CREATE TABLE gratia.knowledge_chunks (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    knowledge_id  UUID NOT NULL,
    ord           INT NOT NULL,
    content       TEXT NOT NULL,
    char_count    INT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
) PARTITION BY HASH (knowledge_id);  -- mantenido por escala (D4)

-- GIN trigram en knowledge_chunks (lexical search no depende del modelo de embeddings)
CREATE INDEX ON gratia.knowledge_chunks USING gin (content gin_trgm_ops);

-- Embeddings: 1 fila por (chunk, modelo). Permite coexistencia de varios modelos.
CREATE TABLE gratia.chunk_embeddings (
    chunk_id         UUID NOT NULL REFERENCES gratia.knowledge_chunks(id) ON DELETE CASCADE,
    embedding_model  TEXT NOT NULL,    -- 'openai/text-embedding-3-small/1536'
    embedding_dim    INT NOT NULL,
    embedding        vector,           -- dim variable; index parcial por modelo
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (chunk_id, embedding_model)
) PARTITION BY LIST (embedding_model);

-- Particiones por modelo (cada una con su HNSW propio):
CREATE TABLE gratia.chunk_embeddings_openai_3small PARTITION OF gratia.chunk_embeddings
    FOR VALUES IN ('openai/text-embedding-3-small/1536');
CREATE INDEX ON gratia.chunk_embeddings_openai_3small
    USING hnsw ((embedding::vector(1536)) vector_cosine_ops)
    WITH (m=16, ef_construction=64);

-- Setting global: cuál es el modelo actual del retriever
-- gratia.app_settings.current_embedding_model = 'openai/text-embedding-3-small/1536'
```

**Flujo de re-indexación progresiva sin downtime**:
1. Operador cambia el setting `pending_embedding_model = 'voyage/voyage-3-large/1024'`
2. CREATE PARTITION para el nuevo modelo si no existe
3. River job `ReindexEmbeddingsJob` recorre `knowledge_chunks` en lotes:
   - Embed con el nuevo modelo
   - INSERT en partición nueva (chunk_id, new_model, embedding)
   - **No tocar las filas viejas todavía**
4. Mientras corre la reindexación, el retriever sigue usando `current_embedding_model` (modelo viejo). Tiempo de espera = el que tarde Bifrost en embedear todo
5. Cuando job termina y un check de coverage confirma `COUNT(chunks)` == `COUNT(chunk_embeddings WHERE model=new)`, switch atómico:
   ```sql
   UPDATE gratia.app_settings SET current_embedding_model = pending_embedding_model;
   ```
6. (Opcional) DELETE FROM partición vieja en background (o mantener para rollback)

**Implicaciones para el retriever (T11)**:
- `vectorrepo.SearchHybridChunks` recibe `embeddingModel` como parámetro y filtra `WHERE embedding_model = $X` (que en realidad es partition-pruning automático).
- El `EinoHybridRetriever` lee `current_embedding_model` de `app_settings` (cached con ristretto, invalida en cambio).
- Embed de la query: con el mismo modelo que el indexado (sino, comparas peras con manzanas).

**Trade-offs**:
- +1 JOIN en cada query vectorial: `knowledge_chunks JOIN chunk_embeddings ON id = chunk_id`. Asumible y particionamiento ayuda.
- +1 tabla con migration cuando se añade un modelo nuevo. Asumible (es operación de admin, no de runtime).
- Espacio: si mantienes 2 modelos durante migración, doblas el storage de embeddings temporalmente.

**Alternativa rechazada**: una columna por modelo (`embedding_openai vector(1536)`, `embedding_voyage vector(1024)`). Inflexible, requiere migration de schema cada vez que añades modelo, y filas con NULLs.

#### D16. Chat memory persistente en Postgres + Store que produce `[]*schema.Message`

**Contexto**: Eino deliberadamente NO provee componente de memoria built-in — lo trata como business-layer concern. El framework procesa mensajes (`*schema.Message`) pero no los almacena. Hay que implementar el storage.

**Decisión**: tablas `gratia.chat_sessions` + `gratia.chat_messages` en Postgres (vía sqlc, D12), y un `PostgresMessageStore` que devuelve `[]*schema.Message` listos para inyectar en el grafo eino.

**Esquema**:
```sql
CREATE TABLE gratia.chat_sessions (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES gratia.users(id) ON DELETE CASCADE,
    agent_id        UUID NOT NULL REFERENCES gratia.agents(id) ON DELETE CASCADE,
    title           TEXT,                       -- derivado del primer mensaje user
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_active_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    message_count   INT NOT NULL DEFAULT 0,
    metadata        JSONB NOT NULL DEFAULT '{}'::jsonb
);
CREATE INDEX ON gratia.chat_sessions (user_id, last_active_at DESC);
CREATE INDEX ON gratia.chat_sessions (agent_id);

CREATE TABLE gratia.chat_messages (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    session_id   UUID NOT NULL REFERENCES gratia.chat_sessions(id) ON DELETE CASCADE,
    ord          INT NOT NULL,                  -- orden estricto en la sesión
    role         TEXT NOT NULL CHECK (role IN ('system','user','assistant','tool')),
    content      TEXT NOT NULL,
    tool_calls   JSONB,                         -- si role='assistant' y hay tool calls
    tool_call_id TEXT,                          -- si role='tool'
    tokens_in    INT,
    tokens_out   INT,
    metadata     JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (session_id, ord)
);
CREATE INDEX ON gratia.chat_messages (session_id, ord);
```

**Implementación**: `internal/agents/memory/postgres_store.go` (sqlc-backed, no eino interface — eino no la define):
```go
import (
    "github.com/cloudwego/eino/schema"
)

type MessageStore interface {
    Append(ctx context.Context, sessionID uuid.UUID, msg *schema.Message) error
    GetMessages(ctx context.Context, sessionID uuid.UUID, opts ...GetOption) ([]*schema.Message, error)
}

type PostgresMessageStore struct {
    queries *db.Queries
}

func (s *PostgresMessageStore) GetMessages(
    ctx context.Context,
    sessionID uuid.UUID,
    opts ...GetOption,
) ([]*schema.Message, error) {
    o := applyGetOptions(opts...)  // Limit, IncludeSystem, SinceOrd, etc.
    rows, err := s.queries.ListChatMessages(ctx, db.ListChatMessagesParams{
        SessionID: sessionID,
        Limit:     int32(o.Limit),
    })
    if err != nil { return nil, err }
    msgs := make([]*schema.Message, 0, len(rows))
    for _, r := range rows {
        msgs = append(msgs, &schema.Message{
            Role:    schema.RoleType(r.Role),
            Content: r.Content,
            // ToolCalls, ToolCallID, etc. desde JSONB
        })
    }
    return msgs, nil
}
```

**Sliding window**: para no saturar el context window del LLM:
- Default: últimos 20 mensajes (configurable por agent)
- Estrategia futura (no POC): summarization de mensajes viejos vía LLM, persistir como `system` message especial

**Integración con grafos eino**:
- Handler de chat:
  1. Recibe `session_id` + nuevo mensaje user
  2. `INSERT` mensaje user con `ord = last_ord + 1`
  3. `store.GetMessages(sessionID, WithLimit(20))` → `[]*schema.Message`
  4. Prepend `system` message del agent
  5. Pasar al grafo eino: `graph.Invoke(ctx, map[string]any{"messages": msgs})`
  6. Stream respuesta del LLM al cliente vía SSE
  7. Al finalizar: `INSERT` mensaje assistant con `ord = last_ord + 2` y `tokens_in/out`
  8. UPDATE `last_active_at` y `message_count` en `chat_sessions`

**Endpoints**:
- `POST /api/v1/chat/sessions` (body: agent_id) → crea sesión nueva
- `GET /api/v1/chat/sessions?agent_id=...` → lista sesiones del usuario
- `GET /api/v1/chat/sessions/{id}/messages` → historial completo (paginable)
- `POST /api/v1/chat/sessions/{id}/messages` (body: content) → ejecuta turno (SSE response)
- `DELETE /api/v1/chat/sessions/{id}` → soft delete (o hard, decidir)
- `PATCH /api/v1/chat/sessions/{id}` → renombrar título

**Justificación**:
- Postgres ya está en el stack — no añadir dependencia.
- Sqlc cubre 100% del CRUD (D12) → `db.Queries.ListChatMessages`, `InsertChatMessage`, `GetSessionMetadata`.
- El store es **business-layer** (como recomienda eino), inyectable en handlers y workers. No fuga el tipo de DB hacia los grafos.
- Auditoría natural: `chat_messages` es la fuente de verdad de qué le pasó el usuario al LLM (y qué le respondió). Útil para debug, compliance, y futuras features (search en historial, etc.).

### Hallazgos de Investigación (resumen)

**Bifrost**:
- Go compilado, API OpenAI-compatible, Docker `maximhq/bifrost:alpine`
- DB ConfigStore: SQLite (default) **o PostgreSQL externo (OSS)** — NO requiere Enterprise
- Lo único Enterprise: clustering multinodo con sync P2P/Raft (no aplicable a POC)
- API `/api/providers`, `/api/governance/virtual-keys`, `/api/usage`
- OSS incluye: gateway, virtual keys, auto-route, retry, rate limits, budgets, circuit breaker, dashboard propio, request tracing, OTLP

**Eino vs LangChainGo (validado 2026)**:
| Criterio | langchaingo | eino |
|---|---|---|
| Stars | 8.7k | **9.7k** |
| Última actividad | ~2 meses sin commit | **~3 días** |
| Generics Go | No | **Sí** |
| Workflows DAG | No | **Sí** |
| ReAct + multi-agent | Cadenas básicas | **Built-in** |
| Producción a escala | Comunidad | **ByteDance Doubao** |
| Streaming en agents | Roto | **Funciona** |

**Chi (validado)**:
- Compat `net/http` total → middleware genérico funciona sin adaptadores
- 78k req/s, **2.1 KB/req** (menor allocation)
- SSE: type-assert directa a `http.Flusher`, sin abstracciones
- Catch-all `/*` predecible para SPA embedded

**pgvector + HNSW + particionado**:
- HNSW recomendado vs IVFFlat (mejor recall, sin pre-training, concurrencia)
- Sin índice: 4.2s en 1M vectores. Con HNSW: 2ms.
- Particionado por tenant/categoría: confina queries a un índice más pequeño
- `halfvec` reduce storage 50% con pérdida mínima de recall

**River**:
- 46k jobs/s en M2 Air
- Transaccional con la DB (atomic enqueue)
- Cron-like nativo (`river.PeriodicJob`) — reemplaza `pg_cron`
- River UI para monitoring (servir embedded o profile separado)

---

## Work Objectives

### Core Objective
POC funcional del backend GratiaMesh en Go demostrando viabilidad del stack **Chi + eino + Bifrost(OSS+PG) + Astro embebido + PostgreSQL único**, manteniendo compat API con frontend existente.

### Concrete Deliverables
- Nuevo directorio `gratia-backend/` con backend Go + binario que sirve UI embebida
- `docker-compose.yml` con **4 servicios**: `gratiamesh`, `bifrost`, `gratia-db`, `tika`
- `bifrost_config.json` mínimo (PG ConfigStore apuntando a `gratia-db`)
- `internal/llmgateway/` con interface `Gateway` (Bifrost behind abstraction)
- `internal/extraction/` con cliente Apache Tika + chunker
- `internal/agents/` con grafos eino (no langchaingo)
- `internal/retrieval/` con hybrid retriever (pgvector + pg_trgm + RRF)
- `internal/jobs/` con workers River para agent runs e ingest
- Endpoints: auth, users, agents, chat (`/raw`), knowledge, datasources, dashboard
- Frontend Astro existente buildea y se embebe en `gratia-backend/web/dist/`
- Tests Go para handlers y workers core
- OTel + Prometheus instrumentation
- ADRs (Architectural Decision Records) en `docs/adr/`

### Definition of Done
- [ ] `make dev` levanta `gratiamesh` (binary con UI) + Bifrost + PG + Tika (4 contenedores)
- [ ] `http://localhost:8080/` sirve la SPA Astro embebida
- [ ] `http://localhost:8080/api/v1/health` responde 200
- [ ] Login → ver agents → crear agent → chat funcionan
- [ ] `/raw/v1/chat/completions` con streaming SSE funciona vía Bifrost
- [ ] Knowledge ingest (TXT/PDF/DOCX) → Tika extrae → embeddings → hybrid query (pgvector+pg_trgm+RRF) funciona
- [ ] PDF escaneado (imagen) → Tika OCR → texto extraído correctamente
- [ ] River workers ejecutan agent runs e ingest en background con retry
- [ ] OTel traces visibles end-to-end (Chi → eino → Bifrost; Chi → Tika)
- [ ] Tests Go pasan
- [ ] Bifrost reinicia sin perder estado (gracias a PG ConfigStore)
- [ ] Tika reinicia y los jobs en cola se reintentan automáticamente vía River

### Must Have (POC)
1. Auth & Users (Argon2id, JWT, admin seed)
2. Agents CRUD + chat simple (1 LLM call) **con memoria de conversación persistente** (D16)
3. Agents con RAG (eino graph: retrieve→llm) ejecutado vía River job
4. Chat completions OpenAI-compat (`/raw/v1/chat/completions`) proxy a Bifrost con SSE streaming
5. Knowledge: ingest TXT/PDF/DOCX/ODT/HTML vía Apache Tika (con OCR para PDFs escaneados), chunk, embed, hybrid search (RRF)
6. **Versionado de embeddings**: tabla `chunk_embeddings` separada particionada por modelo, re-indexación progresiva sin downtime (D15)
7. Datasources: SQL probe (PostgreSQL, MySQL)
8. LLM management: list, declarative provider config sincronizado a Bifrost
9. Dashboard gratiamesh con KPIs propios + agregados de `bifrost.usage`
10. Docker Compose con 4 servicios (gratiamesh, bifrost, gratia-db, tika) + Jaeger opcional via `--profile observability`
11. Astro buildeado y embebido en binario Go, **comprimido (gzip+brotli) por middleware Chi** (D13)
12. River jobs con retry para agent runs e ingest, **+ DLQ propia (`gratia.failed_jobs`) con endpoints admin** (D14)
13. OTel tracing + Prometheus metrics, exporter OTLP opt-in cuando Jaeger está arriba
14. Chat sessions endpoints + memoria persistente en Postgres
15. Tests Go para endpoints y workers core

### Must NOT Have (Guardrails)
1. ❌ NO migrar datos existentes (POC = fresh start)
2. ❌ NO modificar el frontend Astro (solo cambiar pipeline de build/embed)
3. ❌ NO multi-agent orchestration compleja (1 grafo eino simple por agent type)
4. ❌ NO ChromaDB/Qdrant (pgvector único)
5. ❌ NO SharePoint/Drive/SMB datasources (SQL only)
6. ❌ NO Langfuse/LangSmith (OTel + Prometheus suficientes)
7. ❌ NO alert rules engine
8. ❌ NO webhook delivery
9. ❌ NO S3/MinIO (local filesystem)
10. ❌ NO `langchaingo`, NO `Echo`, NO `Gin`, NO `Fiber`, NO `unipdf`, NO `pdfcpu`, NO `gen2brain/go-fitz` (la extracción se delega a Apache Tika)
11. ❌ NO `Redis`, NO `pg_net`, NO `pgmq`, NO `pg_cron`, NO `pgvectorscale`
12. ❌ NO LiteLLM
13. ❌ NO Bifrost SQLite efímero (usa PG compartida)
14. ❌ NO servicio frontend separado en compose
15. ❌ NO WebSocket en POC (polling/SSE suficientes)
16. ❌ NO bcrypt (usar Argon2id)
17. ❌ NO Bifrost dashboard como iframe (gratiamesh tiene su propio dashboard)
18. ❌ NO ejecutar grafos eino largos en handler HTTP (River jobs)
19. ❌ NO features Enterprise de Bifrost
20. ❌ NO ORM pesado (GORM, ent) — sqlc + pgx

### Frontend Compatibility (Stub Layer)
Frontend hace ~125 llamadas API en ~23 áreas. POC implementa ~30 endpoints. Los demás devuelven stubs:
- **GET listas**: `[]`
- **GET objetos**: `{}` con defaults
- **Mutación de excluidos**: HTTP 501 + `{"detail": "Not implemented in POC"}`
- **`app_settings` GET**: TODOS los 40+ campos con defaults
- **`dashboard/stats` GET**: TODOS los campos que el frontend lee

`T0.5` implementa el middleware stub.

---

## Verification Strategy

### Test Decision
- **Infra existente**: NO (backend Go nuevo)
- **Tests automatizados**: YES (tests-after-implementation)
- **Framework**: `go test` + `testify`
- **Database tests**: `testcontainers-go` para PostgreSQL real con extensiones
- **Workers River**: tests con `riverpro/riverdrivertest` o test PG en `testcontainers`
- **Integration**: validar response shapes vs OpenAPI spec
- **E2E**: Playwright contra binario gratiamesh con UI embebida

### QA Policy
Cada tarea DEBE incluir escenarios QA ejecutables.

---

## Execution Strategy

### Parallel Execution Waves

```
Wave 1 (Foundation - start immediately):
├── T1:   Go scaffolding + Chi + middleware + zap + config
├── T1.5: Embed Astro dist en Go binary + SPA fallback
├── T2:   PostgreSQL custom (pgvector, pg_trgm, pg_stat_statements, pgcrypto)
├── T3:   Bifrost Docker setup + PG ConfigStore + bootstrap reconciler
├── T4:   Auth & Users (Argon2id + JWT)
├── T5:   Database layer (sqlc + pgx + goose + pgvector type registration)
└── T0.5: Stub API middleware

Wave 2 (Core modules - max parallel):
├── T6:  LLM management (intent declarativo en gratia.providers)
├── T7:  Bifrost integration (Gateway interface + reconciler controller-style)
├── T8:  Agents CRUD + grafo eino + chat sessions/memory (D16)
├── T9:  Knowledge: ingest multi-formato vía Apache Tika + chunking + DLQ classification (D14)
├── T10: Knowledge: embeddings + pgvector HNSW + chunk_embeddings particionado por modelo (D15)
├── T11: Knowledge: hybrid retriever (pgvector + pg_trgm + RRF) filtrado por current_embedding_model
├── T12: Datasources: SQL probe + CRUD
└── T13: Dashboard gratiamesh + colecta data Bifrost

Wave 3 (Async + Streaming + Polish):
├── T14: /raw/v1/chat/completions con SSE streaming (Chi Flusher directo)
├── T15: River workers (ingest, agents, reconcile, reindex-embeddings) + DLQ middleware + endpoints admin (D14)
├── T16: Rate limiting middleware
├── T17: Docker Compose orchestration (4 servicios + Jaeger opt-in via --profile observability)
├── T18: Frontend compatibility validation (UI embebida con compresión)
├── T19: OpenTelemetry + Prometheus metrics + OTLP exporter conditional
├── T20: OpenAPI spec source-of-truth (kin-openapi o swaggo/swag)
└── T21: Tests Go para handlers y workers core

Wave 4 (Documentation + final verification):
├── T22: README + ADRs (decisiones D1-D11)
├── T23: Validación end-to-end completa
└── T24: Performance benchmark vs Python (latency, throughput, memoria)

Wave FINAL (Verificación - 4 agentes paralelos):
├── F1: Plan Compliance Audit (oracle)
├── F2: Code Quality Review (unspecified-high)
├── F3: Real Manual QA (unspecified-high)
└── F4: Scope Fidelity Check (deep)
```

---

## TODOs

### Wave 1: Foundation

#### T1. Go Project Scaffolding + Chi + Config

**What to do**:
- Crear `gratia-backend/` con estructura Go estándar:
  ```
  gratia-backend/
  ├── cmd/gratia/main.go
  ├── internal/
  │   ├── http/                # Chi router, middleware
  │   ├── auth/
  │   ├── agents/              # eino graphs
  │   ├── extraction/          # Tika client + chunker
  │   ├── knowledge/
  │   ├── retrieval/           # hybrid RRF (orquestación, sin SQL)
  │   ├── llmgateway/          # Bifrost behind interface
  │   ├── jobs/                # River workers
  │   ├── db/                  # GENERADO por sqlc (CRUD ~90% del esquema)
  │   ├── repository/
  │   │   └── vectorrepo/      # ESCRITO A MANO en pgx puro (D12)
  │   └── observability/       # OTel, Prometheus
  ├── migrations/
  ├── queries/                 # sqlc input (NO operadores vectoriales)
  ├── web/
  │   └── dist/                # Astro build output (embedded)
  ├── sqlc.yaml
  └── go.mod
  ```
- `go mod init github.com/sofia/gratiamesh`
- Dependencias core: `chi/v5`, `pgx/v5`, `sqlc`, `pressly/goose/v3`, `riverqueue/river`, `golang-jwt/jwt/v5`, `go-playground/validator/v10`, `uber-go/zap`, `cloudwego/eino`, `cloudwego/eino-ext`, `dgraph-io/ristretto`, `go.opentelemetry.io/otel`, `cenkalti/backoff/v4` (cliente Tika usa `net/http` stdlib, sin lib externa)
- `.env.example` documentado
- Logging estructurado con zap

**Must NOT do**:
- ❌ No `lib/pq` (usar `pgx`)
- ❌ No Echo, Gin, Fiber
- ❌ No hardcodear credenciales

**Recommended Agent Profile**: `quick`
**Parallelization**: Wave 1, immediately
**Blocks**: T4, T5, T6, T8, T12

**Acceptance Criteria**:
- [ ] `go mod tidy` sin errores
- [ ] `go build ./cmd/gratia` compila
- [ ] `go vet ./...` limpio

---

#### T1.5. Embed Astro dist en Go binary + SPA fallback + compresión

**What to do**:
- Crear `gratia-backend/web/dist/.gitkeep` (placeholder)
- **Optimizar build de Astro** (D13). Actualizar `frontend/astro.config.mjs`:
  ```js
  export default defineConfig({
    output: 'static',
    compressHTML: true,
    build: {
      assets: '_astro',                    // ya existe; cache-bust por hash
      inlineStylesheets: 'auto',
    },
    prefetch: { defaultStrategy: 'viewport' },
    integrations: [
      react(),
      // opt-in al final cuando esté implementado el resto:
      // astroCompress({ HTML: true, CSS: true, JavaScript: true, SVG: true, Image: false }),
    ],
    vite: {
      build: {
        target: 'es2022',
        minify: 'esbuild',
        cssMinify: 'lightningcss',
        modulePreload: { polyfill: false },
      },
      // ... proxy de dev existente ...
    },
  });
  ```
- Añadir `astro-compress` a `frontend/package.json` como devDependency. Genera `*.gz` y `*.br` en `dist/` durante `npm run build`. Activarlo cuando el resto esté estable (no bloquear T1.5).
- En `internal/http/ui.go`:
  ```go
  import (
      "github.com/CAFxX/httpcompression"  // gzip + brotli + zstd con Accept-Encoding
  )

  //go:embed all:web/dist
  var distFS embed.FS

  func MountUI(r chi.Router) {
      sub, _ := fs.Sub(distFS, "web/dist")
      fileServer := http.FileServer(http.FS(sub))

      compressor, _ := httpcompression.DefaultAdapter()  // gzip + brotli
      handler := compressor(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
          path := strings.TrimPrefix(req.URL.Path, "/")
          if path == "" || isSPARoute(path) {
              serveIndex(w, req, sub)  // Cache-Control: no-cache
              return
          }
          if _, err := fs.Stat(sub, path); err == nil {
              setAssetCacheHeaders(w, path)  // immutable para /_astro/*
              fileServer.ServeHTTP(w, req)
              return
          }
          serveIndex(w, req, sub)  // SPA fallback
      }))

      r.Get("/*", handler.ServeHTTP)
  }

  func setAssetCacheHeaders(w http.ResponseWriter, path string) {
      if strings.HasPrefix(path, "_astro/") {
          w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
      } else {
          w.Header().Set("Cache-Control", "no-cache")
      }
  }
  ```
- **Excluir SSE de la compresión** (los streams no se deben comprimir):
  ```go
  // En internal/http/router.go: NO envolver /raw/v1/chat/completions ni /api/v1/agents/runs/*/stream con compressor
  ```
- (Opcional, optimización extra) Servir assets pre-comprimidos directamente cuando existen:
  ```go
  // Si hay sample.js.br y Accept-Encoding: br → servirlo con Content-Encoding: br
  // Evita re-comprimir en cada request → CPU=0
  ```
- Pipeline build: `Makefile` target `build-ui` → `cd ../frontend && npm ci && npm run build && rm -rf ../gratia-backend/web/dist && cp -r dist ../gratia-backend/web/dist`
- `Dockerfile` multi-stage: `node:lts-alpine` build Astro → `golang:1.23-alpine` build Go con `web/dist` ya copiado → `gcr.io/distroless/static` runtime
- Dev mode: `astro dev` en `:4321` con proxy a `:8080` para `/api/*` (config existente reutilizada)

**Must NOT do**:
- ❌ No servir UI desde container separado
- ❌ No usar nginx/Caddy frente al binario
- ❌ No WebSocket (polling/SSE solo)
- ❌ NO comprimir respuestas SSE (es contraproducente — bufferea hasta cerrar el stream)
- ❌ NO `Cache-Control: immutable` en `index.html` (rompe deploys nuevos)

**Recommended Agent Profile**: `quick`
**Parallelization**: Wave 1
**Blocked By**: T1
**Blocks**: T17, T18

**Acceptance Criteria**:
- [ ] `make build-ui && go build` produce binario que sirve `index.html` en `/`
- [ ] Rutas SPA (`/agents`, `/chat`, `/knowledge`) devuelven `index.html`
- [ ] `/api/v1/*` no es interceptado por el catch-all
- [ ] Tamaño binario < 50 MB
- [ ] `curl -H "Accept-Encoding: gzip" http://localhost:8080/` devuelve `Content-Encoding: gzip`
- [ ] `curl -H "Accept-Encoding: br" http://localhost:8080/_astro/index.<hash>.js` devuelve `Content-Encoding: br`
- [ ] `curl -N http://localhost:8080/raw/v1/chat/completions` (SSE) NO devuelve `Content-Encoding`
- [ ] Assets `/_astro/*` devuelven `Cache-Control: public, max-age=31536000, immutable`
- [ ] `/index.html` devuelve `Cache-Control: no-cache`

---

#### T2. PostgreSQL Custom Image + Extensiones MÍNIMAS

**What to do**:
- `docker/postgres/Dockerfile` basado en `pgvector/pgvector:pg17`
- `init-scripts/01-extensions.sql`:
  ```sql
  CREATE EXTENSION IF NOT EXISTS vector;
  CREATE EXTENSION IF NOT EXISTS pg_trgm;
  CREATE EXTENSION IF NOT EXISTS pg_stat_statements;
  CREATE EXTENSION IF NOT EXISTS pgcrypto;

  CREATE SCHEMA IF NOT EXISTS gratia;
  CREATE SCHEMA IF NOT EXISTS bifrost;
  ```
- `init-scripts/02-roles.sql`: usuarios `gratia` y `bifrost` con permisos a sus schemas respectivos
- `postgresql.conf` ajustes:
  ```
  shared_preload_libraries = 'pg_stat_statements'
  pg_stat_statements.track = all
  maintenance_work_mem = 512MB    # builds HNSW
  shared_buffers = 256MB
  ```
- Verificar que las 4 extensiones cargan al startup

**Must NOT do**:
- ❌ NO instalar `pg_cron`, `pg_net`, `pgmq`, `pgvectorscale`
- ❌ NO Alpine
- ❌ NO compilar extensiones desde source (las 4 vienen disponibles)

**Recommended Agent Profile**: `quick`
**Parallelization**: Wave 1
**Blocks**: T3, T5, T10, T17

**Acceptance Criteria**:
- [ ] `docker build docker/postgres` compila
- [ ] Container arranca y `\dx` muestra las 4 extensiones
- [ ] Schemas `gratia` y `bifrost` creados
- [ ] Usuarios con permisos correctos

---

#### T3. Bifrost Docker Setup + PG ConfigStore + Reconciler

**What to do**:
- `bifrost_config.json` mínimo con `config_store` apuntando a `gratia-db`:
  ```json
  {
    "config_store": {
      "type": "postgresql",
      "url": "postgresql://bifrost:${BIFROST_DB_PASSWORD}@gratia-db:5432/gratia?search_path=bifrost"
    },
    "providers": []
  }
  ```
- En compose, servicio `bifrost`:
  - Imagen: `maximhq/bifrost:alpine`
  - Puerto: `8082:8080` (interno; gratiamesh proxea `/raw` a `bifrost:8080`)
  - Mount `./bifrost_config.json:/app/data/config.json:ro`
  - `depends_on: { gratia-db: { condition: service_healthy } }`
  - Sin volumen para SQLite (no se usa)
  - Health check: `curl -f http://localhost:8080/v1/models`
- Providers se registran via API desde el reconciler de gratiamesh (T7), no en config.json

**Must NOT do**:
- ❌ NO hardcodear API keys en config.json (env vars `OPENAI_API_KEY`, etc.)
- ❌ NO usar features Enterprise (clustering)
- ❌ NO SQLite efímero — usamos PG compartida

**Recommended Agent Profile**: `quick`
**Parallelization**: Wave 1
**Blocked By**: T2
**Blocks**: T7, T17

**Acceptance Criteria**:
- [ ] `docker compose up bifrost` arranca y conecta a `gratia-db`
- [ ] `GET http://bifrost:8080/v1/models` responde 200 (vacío hasta T7)
- [ ] `bifrost.*` schema en PG tiene tablas creadas por Bifrost
- [ ] Bifrost reinicia y conserva su estado

---

#### T0.5. Stub API Layer

**What to do**:
- Middleware Chi que registre stubs para endpoints no implementados:
  - GET listas: `[]`
  - GET objetos: `{}` con defaults completos
  - POST/PUT/PATCH/DELETE excluidos: 501 + `{"detail": "Not implemented in POC"}`
- Endpoints a cubrir: subscriptions, audit, alerts, webhooks, storage, vector_endpoints, database_connections, data_retrievers
- `app_settings` GET: TODOS los 40+ campos con defaults documentados
- `dashboard/stats` GET: TODOS los campos que el frontend lee
- Marcar cada stub con TODO datado (ej: `// STUB: implement by 2026-08-01`) y owner

**Must NOT do**:
- ❌ NO devolver 404 (rompe navigation del frontend)
- ❌ NO implementar lógica real

**Recommended Agent Profile**: `quick`
**Blocked By**: T1, T5
**Blocks**: T18

**Acceptance Criteria**:
- [ ] GET `/api/v1/subscriptions` → `[]`
- [ ] GET `/api/v1/audit-events` → `{"items": [], "total": 0}`
- [ ] GET `/api/v1/app-settings` → objeto completo
- [ ] POST excluido → 501 con mensaje descriptivo

---

#### T4. Auth & Users (Argon2id + JWT)

**What to do**:
- Tabla `gratia.users` (id, email, name, password_hash TEXT, role, created_at, updated_at)
- Hashing con `golang.org/x/crypto/argon2` (D11 — sweet spot POC):
  ```go
  // internal/auth/argon2.go
  type Argon2Params struct {
      Time    uint32 // 1
      Memory  uint32 // 64 * 1024 (64 MB en KiB)
      Threads uint8  // 4
      KeyLen  uint32 // 32
      SaltLen uint32 // 16
  }

  func DefaultArgon2Params() Argon2Params {
      return Argon2Params{
          Time:    1,
          Memory:  64 * 1024,
          Threads: 4,
          KeyLen:  32,
          SaltLen: 16,
      }
  }

  func HashPassword(password string, p Argon2Params) (string, error) {
      salt := make([]byte, p.SaltLen)
      if _, err := rand.Read(salt); err != nil { return "", err }
      hash := argon2.IDKey([]byte(password), salt, p.Time, p.Memory, p.Threads, p.KeyLen)
      // Encoded PHC string: $argon2id$v=19$m=65536,t=1,p=4$<b64salt>$<b64hash>
      return encodePHC(p, salt, hash), nil
  }

  func VerifyPassword(password, encoded string) (bool, error) {
      params, salt, want, err := decodePHC(encoded)
      if err != nil { return false, err }
      got := argon2.IDKey([]byte(password), salt, params.Time, params.Memory, params.Threads, params.KeyLen)
      return subtle.ConstantTimeCompare(got, want) == 1, nil
  }
  ```
- Parámetros configurables vía env (`ARGON2_TIME`, `ARGON2_MEMORY_KIB`, `ARGON2_THREADS`) con defaults arriba
- JWT con `golang-jwt/jwt/v5` (access + refresh tokens; HS256 para POC, considerar EdDSA con `ed25519` en prod)
- Middleware Chi de auth (Bearer token + cookie session)
- Endpoints: `POST /api/v1/auth/login`, `GET /api/v1/auth/me`, `POST /api/v1/auth/logout`, `POST /api/v1/auth/refresh`
- Seed: admin `root/root` (cambiar inmediatamente warning en logs)
- Cookie: `SameSite=Strict` (gracias a same-origin con UI embebida), `HttpOnly`, `Secure` configurable
- API keys: UUID v4 por usuario (tabla `gratia.api_keys`)

**Must NOT do**:
- ❌ NO bcrypt
- ❌ NO Argon2i ni Argon2d (usar variante `id` mixta — `argon2.IDKey`)
- ❌ NO `time > 3` ni `memory > 128MB` en POC (mata latencia de login en hardware modesto)
- ❌ NO portar HKDF de Python (fresh start)
- ❌ NO `SameSite=None` (no hace falta porque es same-origin)
- ❌ NO almacenar hash sin formato PHC (rompería rotación de parámetros futura)

**Recommended Agent Profile**: `unspecified-high`
**Parallelization**: Wave 1
**Blocked By**: T1, T5
**Blocks**: T6, T8, T12, T14

**Acceptance Criteria**:
- [ ] `POST /api/v1/auth/login` con `root/root` → JWT en < 100ms (en M2/Ryzen modesto, params default)
- [ ] `GET /api/v1/auth/me` con cookie funciona
- [ ] `password_hash` en DB tiene formato PHC `$argon2id$v=19$m=65536,t=1,p=4$...`
- [ ] Cambiar `ARGON2_TIME` / `ARGON2_MEMORY_KIB` env vars y rearrancar: hashes nuevos usan los nuevos params, hashes viejos siguen verificándose (gracias a PHC self-describing)
- [ ] Tests: login OK, login KO (constant-time compare), token expirado, refresh, hash con params modificados verifica correctamente
- [ ] Benchmark Go: `BenchmarkHashPassword` reporta < 80ms con params default en hardware POC

---

#### T5. Database Layer (sqlc + pgx + goose + pgvector type)

**What to do**:
- `sqlc.yaml` con queries en `queries/`, modelos generados en `internal/db/`
- `pgxpool.Config` con `AfterConnect` que registra tipos pgvector:
  ```go
  pgxvec.RegisterTypes(ctx, conn)
  ```
- Schema inicial (migrations en `migrations/`):
  - `gratia.users`, `gratia.api_keys`
  - `gratia.agents`, `gratia.agent_runs` (estado pending/running/done/failed)
  - `gratia.agent_run_chunks` (chunks intermedios de eino para SSE bridge)
  - `gratia.chat_sessions`, `gratia.chat_messages` (D16 — memoria de chat)
  - `gratia.llm_providers` (intent declarativo, sincronizado a Bifrost)
  - `gratia.knowledge` (metadata + extracted_text + metadata JSONB)
  - `gratia.knowledge_chunks` (sin embedding — solo content, particionada por HASH(knowledge_id))
  - `gratia.chunk_embeddings` (D15 — particionada por LIST(embedding_model))
  - `gratia.failed_jobs` (D14 — DLQ propia)
  - `gratia.datasources`, `gratia.app_settings` (incluye `current_embedding_model`, `pending_embedding_model`)
  - `gratia.feedback`, `gratia.usage_log`
  - `river.*` (creadas por River)
- Goose para migrations (`migrations/00001_init.sql`, `00002_chunk_embeddings.sql`, `00003_chat.sql`, `00004_failed_jobs.sql`...)
- Índices clave:
  ```sql
  -- knowledge_chunks: GIN trigram (lexical search no depende de embedding model)
  CREATE INDEX ON gratia.knowledge_chunks_p0
    USING gin (content gin_trgm_ops);

  -- chunk_embeddings: HNSW POR PARTICIÓN DE MODELO (D15)
  CREATE INDEX ON gratia.chunk_embeddings_openai_3small
    USING hnsw ((embedding::vector(1536)) vector_cosine_ops)
    WITH (m=16, ef_construction=64);
  -- ... mismo patrón para cada modelo añadido

  -- chat_messages: para cargar historial rápido
  CREATE INDEX ON gratia.chat_messages (session_id, ord);

  -- failed_jobs: revisión por kind y fecha
  CREATE INDEX ON gratia.failed_jobs (job_kind, created_at DESC);
  ```
- Boundary explícito (D12 — Hybrid Approach):
  - **`sqlc` cubre ~90% del esquema**: users, sessions, agents, agent_runs, agent_run_chunks (logs eino), knowledge metadata, knowledge_chunks CRUD, llm_providers, datasources, app_settings, feedback, usage_log, agregaciones del dashboard
  - **`pgx` puro en `internal/repository/vectorrepo/`**: SOLO queries con operadores vectoriales (`<=>`, `<->`, `<#>`), RRF con CTEs/window functions, y `BulkUpsertEmbeddings` con `COPY`
  - Ambos comparten **el mismo `*pgxpool.Pool`** (no duplicar pools)
  - sqlc.yaml configurado con type overrides:
    ```yaml
    overrides:
      - go_type: "github.com/pgvector/pgvector-go.Vector"
        db_type: "vector"
      - go_type: "github.com/pgvector/pgvector-go.HalfVector"
        db_type: "halfvec"
    ```
- Estructura de directorios:
  ```
  internal/
  ├── db/                       # GENERADO por sqlc (no editar)
  │   ├── querier.go            # interface mockeable
  │   ├── models.go
  │   └── *.sql.go
  ├── repository/
  │   └── vectorrepo/           # ESCRITO A MANO (pgx puro)
  │       ├── repo.go
  │       ├── search.go         # SearchSimilarChunks, SearchHybridChunks
  │       ├── bulk.go           # BulkUpsertEmbeddings (COPY o batch)
  │       └── repo_test.go      # testcontainers PG
  queries/                      # input para sqlc (CRUD + agregados)
  └── *.sql
  sqlc.yaml
  ```
- Reglas enforce en code review:
  1. Query con operador vectorial o RRF/window function → `vectorrepo`
  2. Query CRUD/agregado simple → `sqlc`
  3. **Nunca** escribir SQL a mano para CRUD trivial; **nunca** forzar sqlc para queries vectoriales

**Must NOT do**:
- ❌ NO ORM pesado (GORM, ent)
- ❌ NO `lib/pq`
- ❌ NO escribir queries de RRF en sqlc (son largas y dinámicas)
- ❌ NO duplicar el `*pgxpool.Pool` entre db/sqlc y vectorrepo
- ❌ NO meter SearchSimilar/RRF en `queries/*.sql`
- ❌ NO escribir CRUD trivial a mano en pgx (debe estar en sqlc)

**Recommended Agent Profile**: `deep`
**Parallelization**: Wave 1
**Blocked By**: T1, T2
**Blocks**: T6, T8, T9, T10, T11, T12, T13

**Acceptance Criteria**:
- [ ] `goose up` aplica todas las migrations
- [ ] `sqlc generate` produce código sin errores
- [ ] `pgxpool` conecta y registra tipos vector
- [ ] Tests testcontainers verifican CRUD básico de cada tabla
- [ ] HNSW index existe en cada partición de `knowledge_chunks`
- [ ] `internal/repository/vectorrepo/` existe con interface `VectorRepo` y stub para `SearchSimilarChunks` (impl real en T11)
- [ ] El mismo `*pgxpool.Pool` es inyectado en `db.New(pool)` y `vectorrepo.NewVectorRepo(pool)`
- [ ] CI lint check: `queries/*.sql` no contiene `<=>`, `<->`, `<#>` (regla de boundary)

---

### Wave 2: Core Modules

#### T6. LLM Management (Intent Declarativo)

**What to do**:
- Tabla `gratia.llm_providers`: id, name, kind (openai/anthropic/google/azure/groq/ollama), config JSONB, enabled, last_synced_at
- Endpoints: `GET/POST/PUT/PATCH/DELETE /api/v1/llm/providers`
- Endpoint: `GET /api/v1/llm/models` → lista combinada (cache 60s con ristretto) desde Bifrost
- Endpoint: `POST /api/v1/llm/providers/{id}/test` → llama Bifrost con minimal prompt
- Cualquier mutación dispara `Reconcile()` del controller (T7)

**Must NOT do**:
- ❌ NO replicar catálogo Python
- ❌ NO implementar fallback manual (Bifrost lo hace)
- ❌ NO token budget en gratiamesh (Bifrost lo hace)

**Recommended Agent Profile**: `unspecified-high`
**Blocked By**: T4, T5
**Blocks**: T7, T14

**Acceptance Criteria**:
- [ ] CRUD providers funciona
- [ ] Mutación dispara reconcile
- [ ] `/api/v1/llm/models` devuelve lista desde Bifrost
- [ ] Cache invalida tras mutación

---

#### T7. Bifrost Integration (Gateway interface + Reconciler)

**What to do**:
- `internal/llmgateway/gateway.go` con interface:
  ```go
  type Gateway interface {
      ListModels(ctx context.Context) ([]Model, error)
      EnsureProvider(ctx context.Context, p ProviderSpec) error
      DeleteProvider(ctx context.Context, name string) error
      ChatCompletions(ctx context.Context, req ChatRequest) (io.ReadCloser, error)
      Usage(ctx context.Context, since time.Time) (UsageReport, error)
  }
  ```
- `internal/llmgateway/bifrost.go`: implementación concreta
- `internal/llmgateway/reconciler.go`: controller-style
  - Al startup: lee `gratia.llm_providers` con enabled=true → `EnsureProvider` para cada uno
  - Idempotente: comparar config actual de Bifrost vs deseado
  - Periodic reconcile cada 5 min (River PeriodicJob)
  - Trigger reconcile inmediato vía channel cuando T6 muta
- Errores: retry exponencial con `cenkalti/backoff/v4`
- Cache de `ListModels` con ristretto (60s TTL, invalidar tras EnsureProvider)

**Must NOT do**:
- ❌ NO guardar API keys en gratiamesh DB (van directas a Bifrost env)
- ❌ NO duplicar la lógica de routing/fallback
- ❌ NO exponer la `*BifrostClient` fuera del package

**Recommended Agent Profile**: `deep`
**Blocked By**: T3, T6
**Blocks**: T8, T11, T14

**Acceptance Criteria**:
- [ ] Reconciler arranca y crea providers en Bifrost desde PG
- [ ] Cambio en `gratia.llm_providers` se refleja en Bifrost en < 10s
- [ ] Bifrost reiniciado: estado intacto (porque vive en PG)
- [ ] Tests: reconcile idempotente (run 2x sin efecto)

---

#### T8. Agents CRUD + Eino Graph Simple

**What to do**:
- Tabla `gratia.agents` (id, indicator, name, agent_type, llm_provider_id, system_prompt, enabled, avatar, knowledge_ids[])
- Endpoints CRUD `/api/v1/agents`
- Kill-switch: PATCH enabled=false → 403 para inferencia futura (jobs en curso terminan)
- Configurar `internal/agents/`:
  - `simple_chat.go`: grafo eino con 1 nodo `model.ChatModel` (vía Gateway)
  - `rag.go`: grafo eino `retriever.Retriever → model.ChatModel` (Retriever de T11)
  - `memory/postgres_store.go`: `PostgresMessageStore` (D16) que devuelve `[]*schema.Message` para inyectar en grafos. Implementado con sqlc (`db.Queries.ListChatMessages`, `InsertChatMessage`). NO es interface eino (eino no la define — memoria es business-layer).
  - `factory.go`: construye grafos con sus dependencias (gateway → ChatModel; vectorrepo+embedder → EinoHybridRetriever; queries → PostgresMessageStore)
- **Inyección de dependencias en builders** — los constructores de grafos reciben SÓLO interfaces canónicas de eino:
  ```go
  // internal/agents/rag.go
  func BuildRAGGraph(r retriever.Retriever, m model.ChatModel) (*compose.Graph[...], error) { ... }

  // internal/agents/simple_chat.go
  func BuildSimpleChatGraph(m model.ChatModel) (*compose.Graph[...], error) { ... }
  ```
- El paquete `internal/agents/` (excepto `memory/`) **NO IMPORTA**: `internal/db`, `internal/repository/*`, `pgx`, `sqlc`. Esto se enforce con un test estilo `archtest` o lint custom (ver F2). El subpaquete `internal/agents/memory/` SÍ usa sqlc — es la única excepción justificada porque su contrato no es eino sino un store local.
- Streaming: eino emite chunks → bridge a SSE en el handler
- Selección de grafo según `agent.agent_type` (factory en `internal/agents/factory.go` que recibe los adapters ya construidos)

**Must NOT do**:
- ❌ NO multi-step / tool calling en POC (queda T8 future)
- ❌ NO `langchaingo`
- ❌ NO ejecutar grafos largos en handler (usar River — ver T15)

**Recommended Agent Profile**: `unspecified-high`
**Blocked By**: T4, T5, T7
**Blocks**: T11, T14, T15

**Endpoints chat (D16)**:
- `POST /api/v1/chat/sessions` (body: `{agent_id, title?}`) → crea sesión, devuelve `{session_id}`
- `GET /api/v1/chat/sessions?agent_id=...&limit=...` → lista paginada de sesiones del usuario
- `GET /api/v1/chat/sessions/{id}` → metadata + último mensaje
- `GET /api/v1/chat/sessions/{id}/messages?limit=...&before=...` → historial paginado
- `POST /api/v1/chat/sessions/{id}/messages` (body: `{content}`) → ejecuta turno, SSE response
  - Carga últimos N (default 20, configurable por agent) mensajes vía `PostgresMessageStore.GetMessages`
  - Inyecta en grafo eino con system prompt del agent al inicio
  - Stream chunks SSE al cliente
  - Al cerrar: persiste mensaje assistant con `tokens_in/out`, actualiza `last_active_at` y `message_count`
- `PATCH /api/v1/chat/sessions/{id}` (body: `{title}`) → renombrar
- `DELETE /api/v1/chat/sessions/{id}` → soft delete (cascada respeta FK ON DELETE CASCADE)

**Acceptance Criteria**:
- [ ] CRUD agents funciona
- [ ] Agent simple chat: prompt → respuesta del LLM (vía Bifrost)
- [ ] Kill-switch bloquea inferencia futura
- [ ] Tests: grafo eino simple ejecuta y emite chunks
- [ ] Tests con mocks de `retriever.Retriever` y `model.ChatModel` ejecutan grafo RAG sin levantar PG ni Bifrost
- [ ] `go list -deps ./internal/agents/...` (excepto `internal/agents/memory/`) no incluye `pgx`, `sqlc`, `internal/db` ni `internal/repository`
- [ ] Chat session: 2do mensaje del usuario "¿qué te dije antes?" → el LLM responde correctamente porque recibió el historial vía `PostgresMessageStore.GetMessages`
- [ ] Sliding window: configurar `chat_memory_limit=5` en agent y verificar que sólo los últimos 5 mensajes llegan al LLM
- [ ] `chat_messages` persiste tokens_in y tokens_out después de cada turno

---

#### T9. Knowledge: Document Ingestion + Chunking (Apache Tika)

**What to do**:
- Tablas: `gratia.knowledge` (metadata), `gratia.knowledge_chunks` (chunks con embedding)
- Endpoint: `POST /api/v1/knowledge/ingest` (multipart form)
- Cliente Tika en `internal/extraction/tika.go`:
  ```go
  type TikaClient struct {
      baseURL    string  // http://tika:9998
      httpClient *http.Client
      timeout    time.Duration  // 120s default
  }

  func (c *TikaClient) Extract(ctx context.Context, body io.Reader, contentType string) (string, map[string]string, error) {
      // PUT /tika con body = bytes; Accept: text/plain
      // Headers opcionales: Content-Type (autodetect si vacío), X-Tika-OCRLanguage, X-Tika-PDFOcrStrategy
      // Devuelve: texto plano + metadata extraída de PUT /meta (segunda llamada opcional)
  }
  ```
- Pipeline ingest:
  1. Upload llega al handler → persistir bytes en filesystem temporal (o memoria si <10MB)
  2. Detectar tipo: TXT → procesar in-process con stdlib (UTF-8 normalize, BOM strip); cualquier otro tipo → enviar a Tika
  3. Encolar `River` job `IngestKnowledgeJob` (T15) con la ruta del archivo y metadata
  4. Handler responde `202 + knowledge_id` con estado `pending`
- Worker `IngestKnowledgeJob` (River, `MaxAttempts: 3` — D14):
  1. Si tipo != TXT → llamar `tika.Extract()`. Reintentos internos: 3 con backoff exponencial (Tika puede tardar en PDFs grandes)
  2. **Clasificación de errores Tika** (D14):
     - `422 Unsupported`, `400 Bad Request` (PDF corrupto), `password protected` → `river.JobCancel(err)` con `error_kind="tika_unsupported"` → fail-fast a DLQ
     - `timeout`, `5xx`, `connection refused` → retornar error normal → River reintenta hasta `MaxAttempts`
  3. Persistir texto extraído en `gratia.knowledge.extracted_text` (auditoría + reingest sin re-Tika) — **vía sqlc** (`db.Queries.UpdateKnowledgeExtractedText`)
  4. Persistir metadata Tika en `gratia.knowledge.metadata JSONB` (autor, título, páginas, language) — vía sqlc
  5. Chunker: ventanas de caracteres (default 800 chars, 100 overlap; configurable) — implementación en `internal/extraction/chunker.go`
  6. Convertir chunks a `[]*schema.Document` (formato eino) y delegar al `EinoChunkIndexer` (T10), que implementa `cloudwego/eino/components/indexer.Indexer`. El worker no llama directamente a `vectorrepo` ni a `sqlc` para insertar chunks: pasa por la abstracción de eino.
- **Hook DLQ** (en `internal/jobs/middleware/dlq.go`, aplicado a todos los workers — D14):
  - Si `job.Attempt >= job.MaxAttempts && err != nil` → `INSERT INTO gratia.failed_jobs` con `(job_kind, job_args, attempts, last_error, error_kind, original_id)` antes de devolver el error a River (que marca el job como `discarded`)
  - Métrica: `failed_jobs_total{kind, error_kind}` se incrementa
- Estado: `pending → extracting → embedding → ready/error`
- Tipos soportados de fábrica (todos via Tika): PDF, DOCX, ODT, RTF, HTML, EPUB, XLS/XLSX, PPT/PPTX, Markdown
- TXT/MD plano: stdlib Go (skip Tika por overhead innecesario)
- Startup sweep: marcar como `pending` cualquier `extracting`/`embedding` huérfano (River reintenta automáticamente, este sweep es defensa extra)

**Must NOT do**:
- ❌ NO `unipdf` (AGPL), NO `pdfcpu`, NO `gen2brain/go-fitz`
- ❌ NO ingest síncrono (siempre vía River)
- ❌ NO duplicar texto: persistir extracción una vez en `gratia.knowledge.extracted_text` para reingest sin re-Tika
- ❌ NO confiar en `Content-Type` del cliente (Tika autodetecta por magic bytes)
- ❌ NO enviar TXT a Tika (overhead innecesario)

**Recommended Agent Profile**: `unspecified-high`
**Blocked By**: T5, T17 (Tika service)
**Blocks**: T10, T11, T15

**Acceptance Criteria**:
- [ ] POST ingest TXT → 202 + `knowledge_id`; texto extraído sin pasar por Tika
- [ ] POST ingest PDF → 202 + worker llama Tika + chunks generados
- [ ] POST ingest DOCX → funciona sin código nuevo (mismo flujo Tika)
- [ ] POST ingest PDF escaneado (imagen) → OCR vía Tika devuelve texto
- [ ] Tika caído (error transitorio) → job reintenta hasta 3 veces; tras agotar, fila aparece en `gratia.failed_jobs` con `error_kind="tika_timeout"` y endpoint admin la lista
- [ ] PDF corrupto/protegido (error permanente) → fail-fast a DLQ sin agotar reintentos, `error_kind="tika_unsupported"`
- [ ] `POST /api/v1/admin/dlq/{id}/retry` re-encola el job → si causa raíz arreglada, llega a `ready`
- [ ] Estado transiciona correctamente: `pending → extracting → embedding → ready`
- [ ] Reingest no llama Tika de nuevo (lee de `extracted_text`)
- [ ] Tests: cliente Tika con `httptest.Server` mock + chunker produce overlap correcto + clasificación de errores correcta

---

#### T10. Knowledge: Embeddings + pgvector HNSW + Particionado (vía Eino Indexer)

**What to do**:
- Embeddings via `eino-ext/components/embedding/openai` (vía Gateway, que pasa por Bifrost)
- Batch embeddings: 24 items por batch (configurable)
- **Almacenar en tabla separada `gratia.chunk_embeddings`** (D15) particionada por `embedding_model`. NO en `knowledge_chunks` (que solo guarda `content`).
- `knowledge_chunks` particionada por HASH (`knowledge_id`) en N particiones (default 8) con GIN trgm index
- `chunk_embeddings` particionada por LIST (`embedding_model`); cada partición con su HNSW
- Upsert por modelo actual: DELETE chunks viejos + INSERT chunks nuevos + INSERT embeddings en partición de `current_embedding_model` — todo en una transacción (vía `vectorrepo.BulkUpsertEmbeddings`)
- El indexer lee `current_embedding_model` desde `app_settings` (o desde el agent si tiene override)
- Settings configurables en `app_settings`: `current_embedding_model`, `pending_embedding_model`, `m`, `ef_construction`, `ef_search`
- **Adapter eino** en `internal/extraction/eino_adapter.go` que implementa `cloudwego/eino/components/indexer.Indexer`:
  ```go
  import (
      "github.com/cloudwego/eino/components/indexer"
      "github.com/cloudwego/eino/schema"
  )

  // EinoChunkIndexer implementa indexer.Indexer (cloudwego/eino).
  // El worker / grafo eino sólo conoce esta interface, NO sabe de pgx ni sqlc.
  type EinoChunkIndexer struct {
      vectors        *vectorrepo.VectorRepo // pgx puro: BulkUpsertEmbeddings con COPY
      embedder       Embedder                // via Gateway → Bifrost
      embeddingModel string                  // D15: ej. "openai/text-embedding-3-small/1536"
      embeddingDim   int                     // D15: dimensiones del modelo
      knowID         uuid.UUID                // bound al knowledge_id del job
  }

  // Store cumple cloudwego/eino/components/indexer.Indexer.
  func (e *EinoChunkIndexer) Store(
      ctx context.Context,
      docs []*schema.Document,
      opts ...indexer.Option,
  ) ([]string, error) {
      // 1. Embed batch con el modelo bound al indexer
      texts := make([]string, len(docs))
      for i, d := range docs { texts[i] = d.Content }

      embeddings, err := e.embedder.EmbedBatch(ctx, e.embeddingModel, texts) // → Bifrost
      if err != nil { return nil, err }

      // 2. Bulk upsert atómico (D15 + D12):
      //    - DELETE chunks viejos del knowledge_id (cascada borra embeddings por FK)
      //    - INSERT chunks nuevos en knowledge_chunks (sin embedding)
      //    - INSERT embeddings en chunk_embeddings con embedding_model = e.embeddingModel
      //      (partition pruning automático por LIST)
      ids, err := e.vectors.BulkUpsertEmbeddings(ctx, vectorrepo.BulkUpsertParams{
          KnowledgeID:    e.knowID,
          Docs:           docs,
          Embeddings:     embeddings,
          EmbeddingModel: e.embeddingModel,
          EmbeddingDim:   e.embeddingDim,
      })
      return ids, err
  }
  ```
- El worker `IngestKnowledgeJob` instancia el indexer y le pasa `[]*schema.Document` ya chunked. **No conoce `vectorrepo`, ni `pgx`, ni los detalles de COPY**:
  ```go
  // internal/jobs/ingest.go (extracto)
  func (w *IngestWorker) Work(ctx context.Context, job *river.Job[IngestKnowledgeArgs]) error {
      // ... extracción Tika, chunking ...
      idx := extraction.NewEinoChunkIndexer(w.vectors, w.embedder, job.Args.KnowledgeID)
      _, err := idx.Store(ctx, docs)  // ← interface eino, nada más
      return err
  }
  ```

**Must NOT do**:
- ❌ NO ChromaDB/Qdrant
- ❌ NO un único índice global (no escala)
- ❌ NO embeddings síncronos (van en River job de T15)
- ❌ NO definir una interface `Indexer` propia — usar `cloudwego/eino/components/indexer.Indexer` directamente
- ❌ NO importar `pgx`, `sqlc`, `vectorrepo` desde `internal/jobs/` o desde grafos eino. Sólo el adapter conoce esas dependencias.

**Recommended Agent Profile**: `deep`
**Blocked By**: T2, T5, T7, T9
**Blocks**: T11

**Acceptance Criteria**:
- [ ] `internal/extraction/eino_adapter.go` implementa `cloudwego/eino/components/indexer.Indexer`
- [ ] `EinoChunkIndexer.Store` ejecuta DELETE + bulk INSERT atómicamente (transacción pgx)
- [ ] Embeddings se generan en batch (24 default) y persisten en la partición correcta del HASH
- [ ] Cada partición tiene HNSW + GIN índices
- [ ] Re-ingest del mismo `knowledge_id` reemplaza chunks atómicamente (no quedan huérfanos si crash)
- [ ] Test del worker IngestKnowledgeJob con un `indexer.Indexer` mock — prueba que el worker no depende del backend de storage
- [ ] Tests integración con testcontainers PG: similarity search devuelve top-k correcto

---

#### T11. Knowledge: Hybrid Retriever (RRF) + RAG Query

**What to do**:
- Implementación SQL en `internal/repository/vectorrepo/search.go` (D12 — pgx puro porque mezcla `<=>`, `similarity()` y CTE/window functions):
  ```go
  // SearchHybridChunks ejecuta la query RRF en una sola ida a PG.
  // No usa sqlc porque combina operadores vectoriales + similarity + CTEs.
  func (r *VectorRepo) SearchHybridChunks(
      ctx context.Context,
      queryEmbedding pgvector.Vector,
      queryText string,
      filter ChunkFilter, // knowledge_ids, tenant_id opcionales
      opts HybridOpts,    // vectorK, lexicalK, finalK, rrfK
  ) ([]ScoredChunk, error) {
      const q = `
          WITH vec AS (
              SELECT id, knowledge_id, content,
                     ROW_NUMBER() OVER (ORDER BY embedding <=> $1) AS rank
              FROM gratia.knowledge_chunks
              WHERE ($3::uuid[] IS NULL OR knowledge_id = ANY($3))
              ORDER BY embedding <=> $1
              LIMIT $4
          ),
          lex AS (
              SELECT id, knowledge_id, content,
                     ROW_NUMBER() OVER (ORDER BY similarity(content, $2) DESC) AS rank
              FROM gratia.knowledge_chunks
              WHERE content % $2
                AND ($3::uuid[] IS NULL OR knowledge_id = ANY($3))
              ORDER BY similarity(content, $2) DESC
              LIMIT $5
          ),
          fused AS (
              SELECT id, knowledge_id, content, SUM(score) AS rrf_score FROM (
                  SELECT id, knowledge_id, content, 1.0 / ($6 + rank) AS score FROM vec
                  UNION ALL
                  SELECT id, knowledge_id, content, 1.0 / ($6 + rank) AS score FROM lex
              ) u
              GROUP BY id, knowledge_id, content
          )
          SELECT id, knowledge_id, content, rrf_score
          FROM fused
          ORDER BY rrf_score DESC
          LIMIT $7;
      `
      // ... pool.Query + scan
  }
  ```
- Adapter para eino en `internal/retrieval/eino_adapter.go` (delgado, NO contiene SQL, **implementa la interface oficial de eino**):
  ```go
  import (
      "github.com/cloudwego/eino/components/retriever"
      "github.com/cloudwego/eino/schema"
  )

  // EinoHybridRetriever implementa retriever.Retriever (cloudwego/eino).
  // El grafo eino sólo conoce esta interface, NO sabe de pgx ni sqlc.
  type EinoHybridRetriever struct {
      vectors        *vectorrepo.VectorRepo // pgx puro (D12)
      embedder       Embedder                // via Gateway → Bifrost
      settings       SettingsReader          // lee current_embedding_model (D15) — ristretto-cached
      vectorK        int  // default 30
      lexicalK       int  // default 30
      rrfK           int  // default 60
  }

  func NewEinoHybridRetriever(v *vectorrepo.VectorRepo, e Embedder, s SettingsReader) *EinoHybridRetriever {
      return &EinoHybridRetriever{vectors: v, embedder: e, settings: s, vectorK: 30, lexicalK: 30, rrfK: 60}
  }

  // Retrieve cumple cloudwego/eino/components/retriever.Retriever.
  func (e *EinoHybridRetriever) Retrieve(
      ctx context.Context,
      query string,
      opts ...retriever.Option,
  ) ([]*schema.Document, error) {
      o := retriever.GetCommonOptions(&retriever.Options{TopK: ptr(10)}, opts...)

      // D15: leer modelo actual y embed con el MISMO modelo con que se indexó
      model := e.settings.CurrentEmbeddingModel(ctx)
      emb, err := e.embedder.Embed(ctx, model, query)
      if err != nil { return nil, err }

      scored, err := e.vectors.SearchHybridChunks(ctx, vectorrepo.HybridQuery{
          QueryEmbedding: emb,
          QueryText:      query,
          EmbeddingModel: model,                             // D15: filtra partición
          Filter:         vectorrepo.ChunkFilter{ /* knowledge_ids del agent */ },
          Opts: vectorrepo.HybridOpts{
              VectorK:  e.vectorK,
              LexicalK: e.lexicalK,
              FinalK:   *o.TopK,
              RRFK:     e.rrfK,
          },
      })
      if err != nil { return nil, err }

      // Mapper local: chunk interno → eino schema.Document.
      // Ningún tipo de pgx/sqlc cruza esta función hacia el grafo.
      return chunksToEinoDocs(scored), nil
  }
  ```
- En `internal/agents/rag.go`, el grafo eino sólo recibe la interface canónica:
  ```go
  func BuildRAGGraph(r retriever.Retriever, m model.ChatModel) (*compose.Graph[map[string]any, *schema.Message], error) {
      g := compose.NewGraph[map[string]any, *schema.Message]()
      _ = g.AddRetrieverNode("retrieve", r)
      _ = g.AddChatModelNode("answer", m, /* prompt template */)
      _ = g.AddEdge("retrieve", "answer")
      // ... compile
  }

  // BuildRAGGraph NO importa internal/db, internal/repository/*, pgx, ni sqlc.
  ```
- Algoritmo (lo ejecuta PG en una sola query, no en Go):
  1. Embed query (vía Gateway → Bifrost)
  2. CTE `vec`: top-N por coseno con `ROW_NUMBER() ... <=>`
  3. CTE `lex`: top-N por trigrama con `ROW_NUMBER() ... similarity()`
  4. CTE `fused`: `SUM(1.0 / (rrfK + rank))` por chunk en ambas listas
  5. `ORDER BY rrf_score DESC LIMIT finalK`
- Endpoint: `POST /api/v1/knowledge/query`
  - Flujo: handler instancia `EinoHybridRetriever` → construye grafo RAG con `BuildRAGGraph(retriever, chatModel)` → ejecuta y stream chunks SSE
  - Si query simple (síncrono OK): inline
  - Si query complejo o agente con multi-step: encolar River job (T15) que reusa exactamente las mismas piezas
- Endpoint: `POST /api/v1/knowledge/feedback` (thumb up/down, persiste en `gratia.feedback` vía sqlc)

**Must NOT do**:
- ❌ NO solo búsqueda semántica (siempre hybrid)
- ❌ NO multi-query rewriting en POC (queda fase 2)
- ❌ NO reranker entrenado (RRF es suficiente para POC)
- ❌ NO meter el SQL del RRF en `queries/*.sql` (rompe boundary D12)
- ❌ NO ejecutar las dos queries (vec, lex) por separado en Go y fusionar en memoria — la query única en PG es 3-5× más rápida
- ❌ NO definir una interface `Retriever` propia en gratiamesh (usar `cloudwego/eino/components/retriever.Retriever` directamente)
- ❌ NO importar `internal/db`, `internal/repository/*`, `pgx` ni `sqlc` desde `internal/agents/*` (boundary D2/D12)

**Recommended Agent Profile**: `unspecified-high`
**Blocked By**: T5 (`vectorrepo` skeleton), T7, T8, T10
**Blocks**: T14, T15

**Acceptance Criteria**:
- [ ] `vectorrepo.SearchHybridChunks` implementado con la CTE RRF de una sola query
- [ ] `internal/retrieval/eino_adapter.go` implementa `cloudwego/eino/components/retriever.Retriever`
- [ ] El adapter NO contiene SQL (orquesta sólo, delega en `vectorrepo`)
- [ ] `internal/agents/rag.go` no importa `internal/db`, `internal/repository/*`, `pgx`, ni `sqlc` (verificable con `go list -deps` o lint custom)
- [ ] Test del grafo RAG con un `retriever.Retriever` mock (sin PG) funciona — prueba que el boundary funciona
- [ ] Test integración con testcontainers PG real verifica los 3 caminos del retriever (semantic-only, lexical-only, ambos contribuyen)
- [ ] Hybrid retriever combina pgvector + pg_trgm con RRF
- [ ] Query con término técnico exacto encuentra el doc por trgm aunque embedding semántico falle
- [ ] Query semántico encuentra docs por embedding aunque términos no coincidan
- [ ] SSE streaming funciona para respuesta del LLM
- [ ] Tests: cobertura de los 3 caminos (semantic-only good, lexical-only good, ambos contribuyen)

---

#### T12. Datasources: SQL Probe + CRUD

**What to do**:
- Tabla `gratia.datasources` (id, name, kind, config JSONB encrypted, status, last_probed_at)
- Tipos POC: `postgres`, `mysql`
- Endpoints CRUD `/api/v1/datasources`
- `POST /api/v1/datasources/{id}/probe`: abre conexión, ejecuta `SELECT 1`, mide latencia, cierra
- Drivers: `pgx/v5` para postgres, `go-sql-driver/mysql` para mysql
- Credenciales encriptadas en columna con `pgcrypto` (clave maestra en env)

**Must NOT do**:
- ❌ NO Git, SharePoint, Drive, S3, SMB
- ❌ NO almacenar credenciales en plain text

**Recommended Agent Profile**: `unspecified-high`
**Blocked By**: T4, T5
**Blocks**: T17

**Acceptance Criteria**:
- [ ] CRUD datasources funciona
- [ ] Probe a PG válido devuelve OK + latencia
- [ ] Probe a credenciales inválidas devuelve error claro
- [ ] Credenciales nunca aparecen en logs ni respuestas

---

#### T13. Dashboard gratiamesh + Colecta de Bifrost

**What to do**:
- Endpoint `GET /api/v1/dashboard/stats` con TODOS los campos que el frontend espera
- Agregaciones desde:
  - `gratia.*`: count users, agents, llm_providers, datasources, knowledge_docs
  - **`bifrost.*` (lectura directa de tablas Bifrost)** o vía `Gateway.Usage()`: requests/min, tokens, cost, top models, top providers, errors
- Cache 30s con ristretto (refresca en background con River job)
- Settings simplificadas en POC: `log_level`, `max_concurrent_upstream`, `embedding_model`, `default_chunk_size`, hnsw params
- `GET/PATCH /api/v1/app-settings` con esos campos + el resto como stub (T0.5)
- Vistas Astro: `/dashboard`, `/analytics` (consumen el endpoint, gráficos básicos con `chart.js` o `apexcharts`)

**Must NOT do**:
- ❌ NO embed dashboard de Bifrost (UI es de gratiamesh)
- ❌ NO replicar 40+ columnas de app_settings (resto stub)
- ❌ NO Langfuse/LangSmith

**Recommended Agent Profile**: `unspecified-high`
**Blocked By**: T5, T7
**Blocks**: T17

**Acceptance Criteria**:
- [ ] `/api/v1/dashboard/stats` responde con datos reales de gratia + bifrost
- [ ] Vista `/dashboard` muestra KPIs y gráficos
- [ ] Cache invalida tras refresh job
- [ ] Tests: agregadores devuelven counts correctos con fixtures

---

### Wave 3: Async + Streaming + Polish

#### T14. /raw/v1/chat/completions con SSE Streaming

**What to do**:
- Endpoint: `POST /raw/v1/chat/completions` (OpenAI-compatible, sin orquestación gratia, proxy puro)
- Flow:
  1. Auth (Bearer JWT o API key)
  2. Extraer `model`, `messages`, `stream` del body
  3. Llamar `Gateway.ChatCompletions(ctx, req)` que retorna `io.ReadCloser`
  4. Stream chunks con type-assert directo a `http.Flusher`:
     ```go
     flusher, _ := w.(http.Flusher)
     w.Header().Set("Content-Type", "text/event-stream")
     // copy from upstream io.ReadCloser, flush per chunk
     ```
  5. Token usage: registrar tras stream completion en `gratia.usage_log` (Bifrost también lo registra; doble book-keeping intencional)
- Format byte-identical a Python (mismos `data: {...}\n\n` chunks)
- Headers de propagación a Bifrost: `x-bf-vk` (virtual key), tracing headers (W3C `traceparent`)

**Must NOT do**:
- ❌ NO buffering del stream
- ❌ NO modificar formato SSE
- ❌ NO depender de Echo/Gin Flusher wrappers

**Recommended Agent Profile**: `deep`
**Blocked By**: T6, T7, T8, T11
**Blocks**: T17, T23

**Acceptance Criteria**:
- [ ] Stream SSE funciona end-to-end
- [ ] `curl -N` muestra chunks en tiempo real
- [ ] Cancelación de cliente cierra upstream (context cancel)
- [ ] Token usage registrado tras completion

---

#### T15. River Workers (agent runs + ingest jobs) + SSE bridge

**What to do**:
- Configurar River:
  ```go
  river.NewClient[pgx.Tx](
      riverpgxv5.New(pool),
      &river.Config{
          Queues: map[string]river.QueueConfig{
              river.QueueDefault: {MaxWorkers: 10},
              "ingest":           {MaxWorkers: 4},
              "agents":           {MaxWorkers: 8},
          },
          PeriodicJobs: []*river.PeriodicJob{
              river.NewPeriodicJob(
                  river.PeriodicInterval(5*time.Minute),
                  func() (river.JobArgs, *river.InsertOpts) { return ReconcileBifrostJob{}, nil },
                  nil,
              ),
              // refresh dashboard cache, prune audit, etc.
          },
      },
  )
  ```
- Workers:
  - `IngestKnowledgeJob` (queue=ingest, MaxAttempts=3, D14): Tika → chunks → `EinoChunkIndexer.Store`
  - `AgentRunJob` (queue=agents, MaxAttempts=2, D14): ejecuta grafo eino, escribe chunks intermedios en `gratia.agent_run_chunks` y emite via `pg_notify('agent_run:{id}', chunk)`
  - `ReconcileBifrostJob` (default, MaxAttempts=5, periodic 5 min)
  - `ReindexEmbeddingsJob` (queue=ingest, D15): re-embed progresivo cuando `pending_embedding_model != current_embedding_model`. Recorre `knowledge_chunks` por lotes, llama `EinoChunkIndexer` con el nuevo modelo, escribe en partición nueva. Cuando completa coverage 100%, dispara switch atómico.
  - `RefreshDashboardCacheJob` (default, periodic 30s): refresca cache ristretto con datos agregados de gratia + bifrost
- **Middleware DLQ** (`internal/jobs/middleware/dlq.go`, D14):
  ```go
  // Wrapper aplicado a TODOS los Workers.
  // Si último intento falla, copia a gratia.failed_jobs antes de devolver el error.
  type dlqMiddleware struct{ queries *db.Queries; metrics *metrics.Metrics }

  func (m *dlqMiddleware) Work(ctx context.Context, job *river.Job[any]) error {
      err := next(ctx, job)
      if err != nil && job.Attempt >= job.MaxAttempts {
          kind := classifyError(err)  // tika_timeout, embed_quota, etc.
          _ = m.queries.InsertFailedJob(ctx, db.InsertFailedJobParams{
              JobKind: job.Kind, JobArgs: job.EncodedArgs,
              Attempts: int32(job.Attempt), LastError: err.Error(),
              ErrorKind: kind, OriginalID: int64(job.ID),
          })
          m.metrics.FailedJobs.WithLabelValues(job.Kind, kind).Inc()
      }
      return err  // River marca como discarded
  }
  ```
- Endpoint `GET /api/v1/agents/runs/{id}/stream`:
  - Suscribe via `LISTEN agent_run:{id}` a PG
  - Convierte cada NOTIFY en SSE chunk al cliente
  - Si run termina, cierra stream
- **Endpoints admin DLQ** (D14):
  - `GET /api/v1/admin/dlq?kind=...&since=...` → listado paginado de `failed_jobs`
  - `GET /api/v1/admin/dlq/{id}` → detalle (args, error, stack)
  - `POST /api/v1/admin/dlq/{id}/retry` → re-encola en River, marca `retried_at`
  - `DELETE /api/v1/admin/dlq/{id}` → soft delete
- Retry: River default (configurable por job — D14)
- Discarded jobs visibles en River UI (montada bajo `/_river/` con auth admin) — complementario a la DLQ persistente

**Must NOT do**:
- ❌ NO ejecutar grafos largos en handler HTTP
- ❌ NO usar canales Go in-process para fan-out (no sobrevive restart)
- ❌ NO exponer River UI sin auth

**Recommended Agent Profile**: `deep`
**Blocked By**: T8, T9, T11
**Blocks**: T17, T21

**Acceptance Criteria**:
- [ ] Ingest TXT/PDF se ejecuta en worker (verificable en logs y en River UI)
- [ ] Restart del binario en mitad del job: River retoma automáticamente
- [ ] Agent run con RAG produce chunks SSE consumibles desde frontend
- [ ] Tests: worker IngestKnowledgeJob con testcontainers PG

---

#### T16. Rate Limiting Middleware

**What to do**:
- Middleware Chi en `internal/http/ratelimit.go`
- Token bucket per (user_id || ip) — usar `golang.org/x/time/rate` con un map sync.Map (no Redis)
- Configurable: enabled, rate, burst
- Bifrost maneja rate limit de LLM (delegado), gratiamesh solo HTTP genérico

**Must NOT do**:
- ❌ NO replicar SlowAPI exactamente
- ❌ NO Redis para esto

**Recommended Agent Profile**: `quick`
**Blocked By**: T1
**Blocks**: T17

**Acceptance Criteria**:
- [ ] Excede límite → HTTP 429 + `Retry-After`
- [ ] Configurable on/off
- [ ] Tests: bucket per-user funciona

---

#### T17. Docker Compose Orchestration (4 servicios)

**What to do**:
- `docker-compose.yml`:
  ```yaml
  services:
    gratia-db:
      build: ./docker/postgres
      environment: { POSTGRES_USER, POSTGRES_PASSWORD, POSTGRES_DB }
      volumes: ["gratia_pgdata:/var/lib/postgresql/data"]
      healthcheck: { test: ["CMD", "pg_isready", "-U", "gratia"], interval: 5s }

    bifrost:
      image: maximhq/bifrost:alpine
      depends_on: { gratia-db: { condition: service_healthy } }
      environment: { OPENAI_API_KEY, ANTHROPIC_API_KEY, BIFROST_DB_PASSWORD, ... }
      volumes: ["./bifrost_config.json:/app/data/config.json:ro"]
      ports: ["8082:8080"]
      healthcheck: { test: ["CMD", "wget", "-q", "-O-", "http://localhost:8080/v1/models"] }

    tika:
      image: apache/tika:latest-full
      ports: ["9998:9998"]
      environment:
        JAVA_TOOL_OPTIONS: "-Xmx512m"
      healthcheck:
        test: ["CMD-SHELL", "wget -q -O- http://localhost:9998/version || exit 1"]
        interval: 10s
        timeout: 5s
        retries: 5
        start_period: 30s   # JVM cold start
      restart: unless-stopped

    gratiamesh:
      build: ./gratia-backend
      depends_on:
        gratia-db: { condition: service_healthy }
        bifrost:   { condition: service_healthy }
        tika:      { condition: service_healthy }
      ports: ["8080:8080"]
      environment:
        DATABASE_URL:
        BIFROST_BASE_URL: http://bifrost:8080
        TIKA_BASE_URL: http://tika:9998
        TIKA_TIMEOUT: 120s
        JWT_SECRET:
        # OTLP export — opt-in: vacío = no exporta. Cuando levantas Jaeger, define este env.
        OTEL_EXPORTER_OTLP_ENDPOINT: ${OTEL_EXPORTER_OTLP_ENDPOINT:-}
        OTEL_SERVICE_NAME: gratiamesh
        # ... resto

    # ---- Observabilidad: arranque manual con --profile observability ----
    jaeger:
      image: jaegertracing/all-in-one:1.60
      profiles: ["observability"]
      environment:
        COLLECTOR_OTLP_ENABLED: "true"
      ports:
        - "16686:16686"   # UI: http://localhost:16686
        - "4317:4317"     # OTLP gRPC (gratiamesh emite aquí)
        - "4318:4318"     # OTLP HTTP (Bifrost emite aquí)
      restart: unless-stopped

  volumes:
    gratia_pgdata:
  ```
- Variantes:
  - **Default**: `apache/tika:latest-full` (~700MB, incluye OCR Tesseract). Recomendado en POC porque PDFs escaneados son caso real.
  - **Lite opt-in** (env `TIKA_VARIANT=lite`): `apache/tika:latest` (~250MB, sin OCR). Documentar en README.
- Ningún servicio frontend separado (UI embebida en `gratiamesh`)
- **Jaeger es opcional**: por defecto NO arranca. Se levanta con `--profile observability`. Cuando se levanta, gratiamesh empieza a exportar OTLP (vía env var).
- `Makefile` actualizado:
  - `make dev` → compose up con UI buildeada (4 servicios — sin Jaeger)
  - `make dev-front` → compose up + `cd frontend && npm run dev` en :4321 con proxy
  - `make dev-observability` → `OTEL_EXPORTER_OTLP_ENDPOINT=http://jaeger:4317 docker compose --profile observability up -d` (5 servicios)
  - `make jaeger-up` → solo Jaeger (`docker compose --profile observability up -d jaeger`) + recordatorio para reiniciar gratiamesh con el endpoint OTLP
  - `make tika-test` → curl directo a Tika con un PDF de prueba para validar OCR/extracción

**Must NOT do**:
- ❌ NO servicio `gratia-frontend`
- ❌ NO Redis
- ❌ NO volumen para Bifrost SQLite (no se usa)
- ❌ NO nginx/Caddy
- ❌ NO Tika sin healthcheck (JVM cold start ~20s, sin start_period falla `depends_on`)

**Recommended Agent Profile**: `unspecified-high`
**Blocked By**: T1.5, T2, T3, T12, T13, T14, T15, T16
**Blocks**: T18, T23

**Acceptance Criteria**:
- [ ] `make dev` levanta 4 contenedores y todos pasan healthcheck (NO incluye Jaeger por defecto)
- [ ] `http://localhost:8080/` sirve UI
- [ ] `http://localhost:8080/api/v1/health` responde 200
- [ ] `http://localhost:8080/raw/v1/chat/completions` proxea a Bifrost
- [ ] `curl -T sample.pdf http://localhost:9998/tika -H "Accept: text/plain"` devuelve texto
- [ ] `gratiamesh` arranca solo después de que `tika` esté healthy
- [ ] `make dev-observability` levanta 5 contenedores incluyendo Jaeger
- [ ] `http://localhost:16686/` muestra UI de Jaeger
- [ ] Tras hacer un chat completion: en Jaeger UI aparece trace con spans de Chi → eino → Bifrost → provider
- [ ] Tras un ingest PDF: trace en Jaeger muestra spans Chi → River worker → Tika → embedder → vectorrepo
- [ ] Sin `--profile observability`: Jaeger NO está corriendo (`docker compose ps` no lo lista)

---

#### T18. Frontend Compatibility Validation (UI embebida)

**What to do**:
- Build Astro: `cd frontend && npm run build` → copia `dist/` a `gratia-backend/web/dist/`
- Compilar binario: `go build -o bin/gratia ./cmd/gratia`
- Ejecutar binario y validar:
  - Login funciona
  - Navegación a todas las rutas top-level (no 404)
  - Agents CRUD via UI
  - Chat via UI con streaming
  - Knowledge ingest + query via UI
  - Stubs no rompen navegación
- Playwright E2E suite contra `http://localhost:8080` (binario, no astro dev)
- Documentar incompatibilidades en `docs/POC-LIMITATIONS.md`

**Must NOT do**:
- ❌ NO modificar el frontend
- ❌ NO bypassar el binario (correr astro dev separado en validación final)

**Recommended Agent Profile**: `unspecified-high`
**Skills**: `playwright`
**Blocked By**: T17, T0.5
**Blocks**: T23

**Acceptance Criteria**:
- [ ] Suite Playwright pasa contra binario embebido
- [ ] Lista de endpoints validada: ~80 calls
- [ ] Documento de limitaciones generado

---

#### T19. OpenTelemetry + Prometheus

**What to do**:
- `internal/observability/otel.go`: setup OTLP exporter (gRPC a `tempo:4317` opcional via profile)
- Middleware Chi: `otelhttp.NewHandler(router, "gratiamesh")`
- pgx tracer: `otelpgx.NewTracer()` en `pgxpool.Config.ConnConfig.Tracer`
- Eino: registrar callbacks que emiten spans por nodo del grafo
- River: handler que crea span por job
- Bifrost emite OTLP — Jaeger recibe ambos y muestra trace continuo
- Cliente Tika instrumentado: span con `tika.content_type`, `tika.size_bytes`, `tika.duration_ms`, `tika.ocr_used`, `tika.retry_count`
- Métricas Prometheus en `/metrics`:
  - `http_requests_total{method, path, status}`
  - `http_request_duration_seconds`
  - `agent_runs_total{type, status}`
  - `llm_tokens_total{model, kind=prompt|completion}`
  - `knowledge_chunks_total`
  - `river_jobs_total{queue, status}`
  - `failed_jobs_total{kind, error_kind}` (D14)
  - `tika_extractions_total{content_type, status}`
  - `tika_extraction_duration_seconds{content_type}`
  - `chat_messages_total{role}` (D16)
  - `embedding_model_in_use{model}` gauge (D15)
- **Setup OTLP exporter conditional**:
  ```go
  // internal/observability/otel.go
  func InitTracing(cfg Config) (*sdktrace.TracerProvider, error) {
      if cfg.OTLPEndpoint == "" {
          return sdktrace.NewTracerProvider(), nil  // no-op exporter; spans se descartan
      }
      exp, err := otlptracegrpc.New(ctx, otlptracegrpc.WithEndpoint(cfg.OTLPEndpoint), otlptracegrpc.WithInsecure())
      // ... TracerProvider con exporter activo
  }
  ```
  - Si `OTEL_EXPORTER_OTLP_ENDPOINT` está vacío (default en `make dev`): no exporta, sin overhead
  - Si está poblado (vía `make dev-observability`): exporta a Jaeger
- Compose profile `--profile observability` ya añade `jaeger` (T17). Opcionalmente extender con `prometheus` + `grafana` para métricas (no urgente para POC)

**Must NOT do**:
- ❌ NO Langfuse/LangSmith
- ❌ NO `pg_stat_statements` para todo (ya está pero solo via Grafana ad-hoc)

**Recommended Agent Profile**: `unspecified-high`
**Blocked By**: T1, T5, T8, T15
**Blocks**: T23

**Acceptance Criteria**:
- [ ] `/metrics` expone métricas Prometheus
- [ ] Trace de chat completions visible end-to-end (Chi → eino → Bifrost → provider)
- [ ] Trace de ingest visible (handler → River → workers → embedding → upsert)

---

#### T20. OpenAPI Spec source-of-truth

**What to do**:
- Decidir mecanismo:
  - **Recomendado**: spec OpenAPI 3.1 en `api/openapi.yaml` mantenido a mano, validado en CI con `kin-openapi`
  - Validador en runtime opcional: middleware que rechaza requests/responses fuera de spec en dev
- Generar tipos Go con `oapi-codegen` (server stubs opcional para Chi)
- Generar tipos TS con `openapi-typescript` para el frontend (compatibilidad fuerte)
- Documentar en `docs/api-contract.md` cómo se mantiene
- Enlazar desde README como contrato canónico

**Must NOT do**:
- ❌ NO inferir spec de código (frágil)
- ❌ NO mantener tipos de frontend a mano

**Recommended Agent Profile**: `unspecified-high`
**Blocked By**: T6, T8, T11, T12, T13, T14
**Blocks**: T22

**Acceptance Criteria**:
- [ ] `api/openapi.yaml` cubre todos los endpoints implementados
- [ ] CI valida que cada handler tiene spec
- [ ] Generación de tipos TS funciona

---

#### T21. Tests Go para Endpoints + Workers

**What to do**:
- Tests unitarios: handlers, gateway interface (mock Bifrost), retriever, chunker, RRF
- Tests integración: testcontainers PG con extensiones, River workers reales
- Mock Bifrost: `httptest.Server` que responde a `/v1/models`, `/v1/chat/completions`, `/api/providers`, `/api/usage`
- Coverage target: >80% en handlers core, >70% en workers
- Tests SSE: cliente test que consume y valida chunks

**Must NOT do**:
- ❌ NO tests sin PG (testcontainers obligatorio para integration)
- ❌ NO mockear pgx (tests integration con DB real)

**Recommended Agent Profile**: `unspecified-high`
**Blocked By**: T4-T16
**Blocks**: T23

**Acceptance Criteria**:
- [ ] `go test ./...` pasa
- [ ] Coverage >80% en `internal/http`, `internal/llmgateway`, `internal/retrieval`
- [ ] Tests workers con River + testcontainers funcionan

---

### Wave 4: Documentation + Final Verification

#### T22. README + ADRs

**What to do**:
- `gratia-backend/README.md`: setup local, build, test, troubleshooting
- `docs/adr/0001-go-monolith-with-embedded-ui.md` (D1)
- `docs/adr/0002-eino-vs-langchaingo.md` (D2)
- `docs/adr/0003-chi-router.md` (D3)
- `docs/adr/0004-postgres-only-extensions-minimal.md` (D4)
- `docs/adr/0005-bifrost-shared-pg.md` (D5)
- `docs/adr/0006-gratiamesh-dashboard.md` (D6)
- `docs/adr/0007-river-jobs-async-agents.md` (D7)
- `docs/adr/0008-hybrid-retrieval-rrf.md` (D8)
- `docs/adr/0009-otel-observability.md` (D9)
- `docs/adr/0010-apache-tika-extraction.md` (D10)
- `docs/adr/0011-argon2id-auth.md` (D11)
- `docs/adr/0012-hybrid-sqlc-pgx-vectorrepo.md` (D12)
- `docs/adr/0013-astro-build-and-compression.md` (D13)
- `docs/adr/0014-river-oss-with-custom-dlq.md` (D14)
- `docs/adr/0015-embedding-model-versioning.md` (D15)
- `docs/adr/0016-postgres-chat-memory.md` (D16)
- `docs/ARCHITECTURE.md`: diagrama actualizado
- `docs/API.md`: link al `openapi.yaml`
- `docs/BIFROST.md`: integración + reconciler
- `docs/MIGRATION.md`: notas de migración desde v1 Python (futuro)

**Recommended Agent Profile**: `writing`

---

#### T23. Validación End-to-End Completa

**What to do**:
- Ejecutar:
  1. `make dev` levanta 4 servicios (gratiamesh, bifrost, gratia-db, tika)
  2. Login admin → crear LLM provider → reconciler crea en Bifrost
  3. Crear agent → chat streaming
  4. Ingest TXT + PDF → River workers procesan → query con RRF
  5. Dashboard muestra KPIs reales (gratia + bifrost)
  6. Reiniciar Bifrost → estado intacto (PG)
  7. Reiniciar gratiamesh mid-job → River retoma
  8. Playwright E2E pasa contra binario embebido
  9. Tests Go pasan
- Capturar evidencia: screenshots, logs, traces (Tempo/Jaeger)
- Documentar en `.sisyphus/evidence/poc-validation.md`

**Recommended Agent Profile**: `unspecified-high`
**Blocked By**: T17, T18, T19, T20, T21

---

#### T24. Performance Benchmark vs Python

**What to do**:
- Benchmarks con `make test-load` y `make test-load-chat-stream` (existentes)
- Métricas comparadas:
  - p50/p95/p99 latency `GET /api/v1/health`
  - Throughput chat completions (mock LLM, no consume tokens)
  - Memory footprint (RSS) bajo carga
  - Cold start time
  - Binary size vs Python image size
- Documentar en `docs/BENCHMARKS.md` con tablas y verdict

**Recommended Agent Profile**: `unspecified-high`

---

## Final Verification Wave

> 4 agentes en PARALELO. Todos deben APROBAR.

- [ ] **F1. Plan Compliance Audit** — `oracle`
  - Verificar cada Must Have existe
  - Verificar Must NOT Have ausente (especialmente: NO langchaingo, NO Echo, NO Redis, NO bcrypt, NO unipdf/pdfcpu, NO pg_cron/pgmq/pg_net, NO frontend separado, NO River Pro)
  - Verificar 4 servicios en compose (gratiamesh, bifrost, gratia-db, tika) y que `tika` tiene healthcheck con start_period
  - Verificar `jaeger` está bajo `profiles: ["observability"]` (NO arranca en `make dev`)
  - Verificar que `IngestKnowledgeJob` llama a Tika para tipos != TXT y persiste `extracted_text`
  - **Boundary D12**: `internal/db/` solo contiene código generado por sqlc; `internal/repository/vectorrepo/` solo contiene queries vectoriales/RRF a mano; ninguna query con `<=>`, `<->`, `<#>`, `similarity()` aparece en `queries/*.sql`
  - **D13 (compresión)**: middleware `httpcompression` aplicado a `/api/v1` y `/`, **excluido** de `/raw/v1/chat/completions` y `/api/v1/agents/runs/*/stream`
  - **D14 (DLQ)**: existe tabla `gratia.failed_jobs` y middleware `dlq.go` envuelve TODOS los workers; endpoints `/api/v1/admin/dlq/*` implementados
  - **D15 (embedding versioning)**: existe tabla `gratia.chunk_embeddings` particionada por `embedding_model`, `knowledge_chunks` NO tiene columna `embedding`, setting `current_embedding_model` configurable
  - **D16 (chat memory)**: existen tablas `gratia.chat_sessions` + `gratia.chat_messages` con endpoints; `PostgresMessageStore` devuelve `[]*schema.Message`
  - Verificar que ambos comparten un único `*pgxpool.Pool`
  - Comparar deliverables contra plan
  - Output: `Must Have [N/N] | Must NOT Have [N/N] | Boundary D12 [PASS/FAIL] | D13-D16 [PASS/FAIL] | VERDICT`

- [ ] **F2. Code Quality Review** — `unspecified-high`
  - `go test ./...`, `go vet ./...`, `gofmt -l`, `staticcheck ./...`, `golangci-lint run`
  - Buscar AI slop: comentarios excesivos, over-abstraction, panics no recuperables
  - Verificar interfaces no fugan tipos internos a través de eino (no exponer `pgvector.Vector`, `pgx.Rows`, `db.Knowledge` desde adapters — sólo `*schema.Document`)
  - **Boundary check** (D2 + D12): ejecutar `go list -deps ./internal/agents/... | grep -E 'pgx|sqlc|internal/db|internal/repository'` debe devolver vacío
  - **Boundary check Bifrost**: `go list -deps ./internal/agents/...` no debe incluir el cliente HTTP de Bifrost; debe pasar por `internal/llmgateway` interface
  - Output: `Build [PASS/FAIL] | Lint [PASS/FAIL] | Tests [N/N] | Boundary [PASS/FAIL] | VERDICT`

- [ ] **F3. Real Manual QA** — `unspecified-high` (+ playwright skill)
  - Ejecutar CADA escenario QA de CADA tarea
  - Edge cases: payload vacío, JSON inválido, kill-switch, Bifrost caído, PG caído
  - Verificar SSE no se buffearea
  - Verificar restart Bifrost mantiene estado
  - Verificar restart gratiamesh retoma jobs
  - Guardar en `.sisyphus/evidence/final-qa/`
  - Output: `Scenarios [N/N] | VERDICT`

- [ ] **F4. Scope Fidelity Check** — `deep`
  - Para cada tarea: leer "What to do", comparar con diff real
  - Detectar scope creep
  - Verificar 1:1 con decisiones D1-D11
  - Output: `Tasks [N/N] | Contamination [CLEAN/N] | VERDICT`

---

## Commit Strategy

- Wave 1: `feat(backend-go): scaffolding chi+pgx+sqlc+river, ui embed, postgres image, bifrost shared-pg`
- Wave 2: `feat(backend-go): llm reconciler, agents eino, knowledge ingest via apache tika, hybrid retriever rrf, dashboard`
- Wave 3: `feat(backend-go): sse streaming, river workers async, otel+prometheus, openapi contract, tests`
- Wave 4: `docs(backend-go): adrs, architecture, benchmarks, e2e validation`
- Wave FINAL: `chore: ajustes post-verificación final`

---

## Success Criteria

### Verification Commands
```bash
make dev

curl http://localhost:8080/                       # SPA Astro embebida
curl http://localhost:8080/api/v1/health
curl http://localhost:8080/api/v1/version
curl http://localhost:8080/metrics                # Prometheus

# Login
curl -X POST http://localhost:8080/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"root","password":"root"}'

# Chat completion
curl -N -X POST http://localhost:8080/raw/v1/chat/completions \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $JWT" \
  -d '{"model":"gpt-4o","messages":[{"role":"user","content":"Hello"}],"stream":true}'

# Knowledge query (hybrid RRF)
curl -X POST http://localhost:8080/api/v1/knowledge/query \
  -H "Authorization: Bearer $JWT" \
  -d '{"query":"qué dice el doc XYZ","agent_id":"..."}'

# Reiniciar Bifrost: estado preservado en PG
docker compose restart bifrost
sleep 5
curl http://localhost:8082/api/providers          # Bifrost mantiene los providers

# Validar Apache Tika directamente
curl http://localhost:9998/version                # debería responder "Apache Tika 2.x"
curl -T sample.pdf http://localhost:9998/tika \
  -H "Accept: text/plain"                          # extracción directa
curl -T scanned.pdf http://localhost:9998/tika \
  -H "Accept: text/plain" \
  -H "X-Tika-PDFOcrStrategy: ocr_only"             # OCR forzado

# Ingest vía gratiamesh (que internamente usa Tika)
curl -X POST http://localhost:8080/api/v1/knowledge/ingest \
  -H "Authorization: Bearer $JWT" \
  -F "file=@document.docx" \
  -F "knowledge_id=550e8400-e29b-41d4-a716-446655440000"

# Compresión: assets devuelven brotli/gzip
curl -I -H "Accept-Encoding: br, gzip" http://localhost:8080/_astro/index.<hash>.js

# SSE NO se comprime
curl -N -I http://localhost:8080/raw/v1/chat/completions  # no Content-Encoding

# Chat con memoria persistente (D16)
SID=$(curl -X POST http://localhost:8080/api/v1/chat/sessions \
  -H "Authorization: Bearer $JWT" \
  -d '{"agent_id":"...","title":"Test"}' | jq -r .session_id)
curl -X POST -N "http://localhost:8080/api/v1/chat/sessions/$SID/messages" \
  -H "Authorization: Bearer $JWT" \
  -d '{"content":"Mi color favorito es azul"}'
curl -X POST -N "http://localhost:8080/api/v1/chat/sessions/$SID/messages" \
  -H "Authorization: Bearer $JWT" \
  -d '{"content":"¿Cuál es mi color favorito?"}'
# Respuesta debe mencionar "azul" (memoria funciona)

# DLQ: revisar jobs fallidos (D14)
curl http://localhost:8080/api/v1/admin/dlq -H "Authorization: Bearer $ADMIN_JWT"
curl -X POST http://localhost:8080/api/v1/admin/dlq/$ID/retry \
  -H "Authorization: Bearer $ADMIN_JWT"

# Re-indexación con nuevo modelo (D15)
curl -X PATCH http://localhost:8080/api/v1/app-settings \
  -H "Authorization: Bearer $ADMIN_JWT" \
  -d '{"pending_embedding_model":"voyage/voyage-3-large/1024"}'
# ReindexEmbeddingsJob arranca en background; cuando completa coverage, switch atómico

# Observability: levantar Jaeger
make dev-observability
open http://localhost:16686  # buscar service "gratiamesh"

make test-go
make test-e2e
```

### Final Checklist
- [ ] Stack: Chi + eino + sqlc + pgx + River + pgvector + pg_trgm + OTel + Prometheus + Argon2id + Apache Tika + brotli/gzip compression + Jaeger (opt-in)
- [ ] **NO**: langchaingo, Echo, Gin, Fiber, Redis, pg_cron, pgmq, pg_net, pgvectorscale, unipdf, pdfcpu, bcrypt, frontend container, WebSocket, River Pro DLQ (usamos DLQ propia)
- [ ] **4 servicios** en Docker Compose por defecto: `gratiamesh`, `bifrost`, `gratia-db`, `tika`. Jaeger se añade con `--profile observability`.
- [ ] Astro embebido en binario Go via `embed.FS`, servido con compresión brotli/gzip (D13)
- [ ] Assets `_astro/*` con `Cache-Control: immutable`; `index.html` con `no-cache`
- [ ] SSE excluido de la compresión (verificable con `curl -N`)
- [ ] DLQ propia (`gratia.failed_jobs`) con endpoints admin para listar/reintentar/borrar (D14)
- [ ] Errores Tika clasificados: transitorios → reintenta; permanentes → fail-fast a DLQ
- [ ] Tabla `chunk_embeddings` separada de `knowledge_chunks`, particionada por `embedding_model` (D15)
- [ ] Setting `current_embedding_model` en `app_settings` controla qué modelo usa el retriever
- [ ] `ReindexEmbeddingsJob` permite cambiar de modelo (ej: OpenAI → Voyage) sin downtime
- [ ] Tablas `chat_sessions` + `chat_messages` con endpoints CRUD y SSE en `POST /api/v1/chat/sessions/{id}/messages` (D16)
- [ ] `PostgresMessageStore.GetMessages` devuelve `[]*schema.Message` con sliding window
- [ ] Sesión multi-turno: el LLM "recuerda" mensajes previos sin que el cliente reenvíe historial
- [ ] Bifrost OSS con PG ConfigStore (estado persistente)
- [ ] Apache Tika servidor con healthcheck + start_period para JVM cold start (opcional en docker compose)
- [ ] Reconciler controller-style sincroniza `gratia.providers` → Bifrost
- [ ] River workers ejecutan ingest y agent runs (no inline en handler)
- [ ] Cliente Tika con reintentos exponenciales en worker `IngestKnowledgeJob`
- [ ] `gratia.knowledge.extracted_text` persiste extracción Tika (reingest sin re-Tika)
- [ ] Hybrid retriever (pgvector + pg_trgm + RRF) en knowledge query, query RRF en una sola CTE en PG
- [ ] HNSW + tabla particionada en `knowledge_chunks`
- [ ] **Hybrid Approach D12**: sqlc para CRUD + `internal/repository/vectorrepo/` (pgx puro) para SearchSimilarChunks/SearchHybridChunks/BulkUpsertEmbeddings
- [ ] Un único `*pgxpool.Pool` compartido entre `db.New(pool)` y `vectorrepo.NewVectorRepo(pool)`
- [ ] CI lint check: `queries/*.sql` no contiene operadores vectoriales
- [ ] **Boundary D2/D12**: `internal/agents/*` consume sólo `cloudwego/eino/components/{retriever,indexer,model}` y NO importa `pgx`, `sqlc`, `internal/db`, `internal/repository`
- [ ] `internal/retrieval/eino_adapter.go` implementa `retriever.Retriever`; `internal/extraction/eino_adapter.go` implementa `indexer.Indexer`
- [ ] Tests de grafos eino corren con mocks de `Retriever`/`Indexer`/`ChatModel` (sin PG ni Bifrost)
- [ ] Dashboard de gratiamesh propio con datos de Bifrost agregados
- [ ] OTel traces end-to-end visibles (incl. spans hacia Tika)
- [ ] PDF escaneado con OCR funciona end-to-end
- [ ] DOCX/ODT/HTML funcionan sin código nuevo (mismo flujo Tika)
- [ ] Tests pasan, Playwright E2E pasa contra binario embebido
- [ ] ADRs D1-D16 documentados
- [ ] Usuario confirmó "okay" después de F1-F4
