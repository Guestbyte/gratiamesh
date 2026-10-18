# GratiaMesh v2: Resumen Técnico para Implementación

## 1. Objetivo y Arquitectura

**Misión**: Construir un POC de GratiaMesh v2 como un **monolito moderno en Go**. Un único binario que sirve una UI Astro embebida y se comunica con 3 servicios de soporte (Bifrost, Tika, PostgreSQL).

**Arquitectura**:
```
┌──────────────────────────────────────┐
│ gratiamesh (single Go binary)        │
│  ├── Chi router  (/api, /raw, /*)    │
│  ├── embed.FS   → Astro static dist  │
│  ├── eino       → orquestación IA    │
│  ├── River      → jobs (queue+cron)  │
│  └── OTel       → observabilidad     │
└────────┬───────────────┬─────────────┘
         │               │
         │ HTTP          │ HTTP (PUT /tika)
         ▼               ▼
    ┌─────────┐    ┌──────────────┐
    │ Bifrost │    │ Apache Tika  │
    │  (OSS)  |    │ (extraction) │
    └────┬────┘    └──────────────┘
         │
         ▼
    ┌──────────────────────────────┐
    │ PostgreSQL 17                │
    │  schemas: gratia.*, bifrost.*│
    │  ext: pgvector, pg_trgm, ... │
    └──────────────────────────────┘
```

**Servicios (4)**: `gratiamesh`, `bifrost`, `gratia-db`, `tika`.

## 2. Stack Tecnológico

| Capa | Tecnología | Notas |
|---|---|---|
| **HTTP router** | `go-chi/chi/v5` | Compatible `net/http`, ideal para SSE y `embed.FS`. |
| **Orquestación IA** | `cloudwego/eino` + `eino-ext` | Grafos DAG, ReAct, generics. **No usar `langchaingo`**. |
| **LLM Gateway** | Bifrost OSS | Persistencia en el mismo PostgreSQL (schema `bifrost.*`). |
| **DB Driver** | `pgx/v5` + `sqlc` + `pgxpool` | Híbrido: `sqlc` para CRUD, `pgx` puro para vectores. |
| **Vector Search** | `pgvector` (HNSW) | En `internal/repository/vectorrepo/` con `pgx` puro. |
| **Lexical Search** | `pg_trgm` + GIN | Fusión RRF en una sola CTE con la búsqueda vectorial. |
| **Queue + Cron** | `riverqueue/river` (OSS) | Jobs transaccionales con la DB. |
| **Cache** | `dgraph-io/ristretto` | In-process, con invalidación vía `LISTEN/NOTIFY`. **No Redis**. |
| **Migrations** | `pressly/goose/v3` | SQL-first. |
| **Extracción Docs** | Apache Tika (servicio REST) | `PUT /tika` para PDF, DOCX, etc. OCR incluido. **No librerías Go**. |
| **Auth** | `golang-jwt/jwt/v5` + Argon2id | Hashing con `time=1, mem=64MB, threads=4`. **No `bcrypt`**. |
| **Observabilidad** | OpenTelemetry (`otelhttp`, `otelpgx`) | Opt-in vía env vars. Exportador Prometheus en `/metrics`. |
| **Frontend** | Astro `static` + `//go:embed` | Servido y comprimido (Brotli/Gzip) por middleware Chi. |
| **Chat Memory**| `gratia.chat_sessions` + `gratia.chat_messages` | `PostgresMessageStore` que devuelve `[]*schema.Message` para eino. |

## 3. Decisiones Arquitectónicas Clave

- **D1. UI Embebida**: El `dist/` de Astro se embebe en el binario Go (`//go:embed all:web/dist`) y se sirve con Chi. Cero CORS, un solo artefacto de deploy.
- **D2. Límite de Agentes/Persistencia**: Los grafos de `eino` en `internal/agents/*` **NO DEBEN** importar `pgx`, `sqlc`, `internal/db` o `internal/repository`. Reciben interfaces canónicas (`retriever.Retriever`, `indexer.Indexer`) por inyección de dependencias. Los adaptadores viven en `internal/retrieval/` y `internal/extraction/`.
- **D5. Reconciliación con Bifrost**: GratiaMesh gestiona el estado *deseado* de los LLM en `gratia.llm_providers`. Un `ReconcileBifrostJob` (River) periódico sincroniza este estado con Bifrost vía su API, de forma idempotente. GratiaMesh **no maneja API keys** de proveedores.
- **D7. Jobs Asíncronos**: Toda operación >2s (ingesta, ejecución de agentes) se procesa en un worker de `River`, no en el handler HTTP. El handler encola el job y devuelve un `run_id`.
- **D8. Retrieval Híbrido**: La búsqueda combina `pgvector` (`<=>`) y `pg_trgm` (`similarity()`) en una única query con CTE, fusionando resultados con **Reciprocal Rank Fusion (RRF)**.
- **D10. Extracción con Tika**: La extracción de texto de ficheros (PDF, DOCX, etc.) se delega a un servicio `tika` vía REST API. GratiaMesh no incluye librerías de parsing de ficheros.
- **D11. Auth con Argon2id**: Hashing de contraseñas con `golang.org/x/crypto/argon2.IDKey` y parámetros `time=1, memory=64*1024, threads=4`. El hash se almacena en formato PHC.
- **D12. Híbrido `sqlc` + `pgx`**:
    - **`sqlc`**: Para todo el CRUD y agregaciones simples (`queries/*.sql`).
    - **`pgx` puro**: **Solo** en `internal/repository/vectorrepo/` para queries con operadores vectoriales (`<=>`), RRF y `COPY` para bulk inserts.
- **D13. Compresión HTTP**: Usar `CAFxX/httpcompression` para comprimir todas las respuestas (gzip+brotli) **excepto** las rutas de streaming SSE (`/raw/v1/chat/completions`, etc.).
- **D14. Dead Letter Queue (DLQ)**: Implementar una tabla `gratia.failed_jobs` y un middleware de River para capturar jobs que fallan permanentemente. River OSS no tiene DLQ. Incluir endpoints admin para gestionar la DLQ.
- **D15. Versionado de Embeddings**: La tabla `gratia.chunk_embeddings` está separada de `knowledge_chunks` y particionada por `embedding_model`. Esto permite reindexar a un nuevo modelo sin downtime. El retriever siempre filtra por el `current_embedding_model`.
- **D16. Memoria de Chat**: Persistencia en `gratia.chat_sessions` y `gratia.chat_messages`. Un `PostgresMessageStore` carga el historial como `[]*schema.Message` (tipo de eino) para pasarlo a los grafos.

## 4. Estructura de Directorios Crítica

```
internal/
├── agents/                  # Grafos Eino. NO deben importar capas de persistencia.
│   └── memory/              # Implementación del MessageStore para chat.
├── db/                      # Código generado por sqlc. NO editar.
├── repository/
│   └── vectorrepo/          # Queries con pgx puro para pgvector/RRF.
├── retrieval/
│   └── eino_adapter.go      # Adapter que implementa eino.Retriever usando vectorrepo.
├── extraction/
│   ├── tika.go              # Cliente para el servicio Apache Tika.
│   └── eino_adapter.go      # Adapter que implementa eino.Indexer.
├── llmgateway/              # Abstracción sobre Bifrost + reconciliador.
├── jobs/                    # Workers de River.
└── ...
queries/                     # Ficheros .sql para sqlc. NO deben contener operadores pgvector.
migrations/                  # Ficheros .sql para goose.
web/
└── dist/                    # Output del build de Astro (embebido en el binario).
```

## 5. Tareas Principales (Must Have)

1.  **Auth**: Login con Argon2id + JWT.
2.  **Agentes**: CRUD y chat simple con memoria persistente.
3.  **RAG**: Agentes con retrieval híbrido (RRF) ejecutados en jobs de River.
4.  **Streaming**: Endpoint `/raw/v1/chat/completions` compatible con OpenAI haciendo proxy a Bifrost.
5.  **Knowledge**: Ingesta de TXT/PDF/DOCX vía Tika, chunking, y versionado de embeddings.
6.  **Admin**: Sincronización de LLMs con Bifrost y UI para la DLQ de River.
7.  **Core**: Binario Go con UI Astro embebida y comprimida, orquestado con Docker Compose.
8.  **Observabilidad**: Tracing con OTel y métricas con Prometheus.

## 6. Guardrails (Must NOT Have)

- **NO** usar `langchaingo`, `Echo`, `Gin`, `Fiber`.
- **NO** usar ORMs como `GORM` o `ent`.
- **NO** usar `Redis`, `pg_net`, `pgmq`, `pg_cron`.
- **NO** implementar lógica de agentes compleja en handlers HTTP (usar River).
- **NO** usar `bcrypt`.
- **NO** añadir dependencias de parsing de ficheros en Go (usar Tika).
- **NO** escribir SQL con operadores vectoriales fuera de `vectorrepo`.
