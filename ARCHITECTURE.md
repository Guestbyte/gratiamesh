# GratiaMesh v2 - Estado Actual + Roadmap

## TL;DR

### Lo que FUNCIONA AHORA (2026-05-10)

| Wave | Tarea | Estado |
|------|-------|--------|
| **T1** | Go scaffolding + Chi router | ✅ Completado |
| **T2** | PostgreSQL custom (pgvector, pg_trgm) | ✅ Completado |
| **T3** | Bifrost + PG ConfigStore | ✅ Completado |
| **T4** | Auth (Argon2id + JWT) | ✅ Completado |
| **T5** | Database layer (sqlc + pgx) | ✅ Completado |
| **T7** | Bifrost integration (Gateway + Reconciler) | ✅ Completado |
| **T8** | Agents CRUD + eino graph | ✅ Completado |
| **T14** | SSE streaming proxy | ✅ Completado |

### Lo que puedes hacer HOY

#### 1. 🔐 Auth (Login/Register)
```bash
# Register
POST /api/v1/auth/register
{"email":"user@example.com","password":"pass123","name":"User"}

# Login
POST /api/v1/auth/login
{"email":"user@example.com","password":"pass123"}

# Me (autenticado)
GET /api/v1/auth/me
Authorization: Bearer <token>
```

#### 2. 🔑 Providers + Keys
```bash
# Crear proveedor con key
POST /v1/providers
{
  "provider": "openrouter",
  "name": "openrouter",
  "keys": [{
    "name": "default",
    "value": "sk-or-v1-...",
    "models": ["google/gemini-3-flash-preview"]
  }]
}

# Listar providers
GET /v1/providers

# Chat completions (via Bifrost)
POST /v1/chat/completions
Authorization: Bearer <token>
{"model":"openrouter/google/gemini-3-flash-preview","messages":[{"role":"user","content":"Hi"}]}
```

### Lo que NO funciona todavía (requiere más tareas)

| Feature | Blocking Tasks |
|---------|---------------|
| **PDF Upload** | T9 (Tika extraction) + T10 (Embeddings) + T11 (Hybrid Retriever) |
| **RAG Chat** | T9 + T10 + T11 |
| **Dashboard** | T22 |
| **Async Jobs** | T15 (workers + DLQ → migrado a `background_jobs` + `internal/jobs`; DLQ = `status=failed` + `gratia.failed_jobs`) |
| **Observability** | T17 (OTel + Prometheus) |

---

## Próximas Tareas Críticas

### T9 - Tika + Chunking (Knowledge)
- Ingestar archivos PDF vía Apache Tika
- Chunking: ventanas 800 chars / 100 overlap
- Guardar `extracted_text` en `gratia.knowledge`

### T10 - Embeddings + HNSW
- Generar embeddings con modelo configurable
- Guardar en `gratia.chunk_embeddings` particionada por modelo
- HNSW index en pgvector

### T11 - Hybrid Retriever (RRF)
- Vector search (`<=>`) + Trigrama (`similarity()`)
- Fusión RRF en una sola CTE PostgreSQL
- No fusionar en Go

### Para RAG completo (TU pregunta)

| Paso | Tecnología | Estado |
|------|-----------|--------|
| 1. Upload PDF | Tika (PUT /tika) | ❌ Pendiente T9 |
| 2. Extract text | Tika OCR | ❌ Pendiente T9 |
| 3. Chunk text | 800/100 | ❌ Pendiente T9 |
| 4. Embed chunks | OpenAI/Voyage | ❌ Pendiente T10 |
| 5. Store vectors | pgvector HNSW | ❌ Pendiente T10 |
| 6. Query with chat | RRF (vec+lex) | ❌ Pendiente T11 |
| 7. Retrieve context | Hybrid CTE | ❌ Pendiente T11 |
| 8. Send to LLM | Bifrost proxy | ✅ IMPLEMENTADO |
| 9. Stream response | SSE | ✅ IMPLEMENTADO |

**Estimación para PDF+RAG: 2-3 semanas de trabajo**

---

## Estructura del Proyecto

```
./
├── gratia-backend/
│   ├── cmd/gratia/main.go          # Entrypoint
│   ├── internal/
│   │   ├── agents/                  # Eino graphs (simple_chat, RAG)
│   │   ├── agents/memory/           # PostgresMessageStore
│   │   ├── auth/                    # Argon2id + JWT
│   │   ├── handlers/                # Chi handlers (CRUD + auth)
│   │   ├── handlers/keys.go         # Provider keys endpoints
│   │   ├── llmgateway/              # Bifrost gateway + reconciler
│   │   ├── db/                      # sqlc generated models
│   │   ├── server/server.go         # Chi router + middleware
│   │   └── repository/vectorrepo/     # pgx puro (HNSW)
│   ├── migrations/                  # Goose migrations
│   ├── queries/*.sql               # sqlc input
│   ├── web/dist/                   # Astro build (embed)
│   └── sqlc.yaml
├── gratia-frontend/                  # Astro (TO DO: T1.5)
├── docker-compose.yml               # 4 servicios
└── Makefile                         # 20+ comandos
```

## Comandos Útiles

```bash
# Development
`make dev` en la raíz delega a `deploy/k3s-dev` (k3s + Helm + air).
make test             # go test ./...
make build            # go build

# Database
cd gratia-backend
make migrate-up       # goose up
make migrate-status   # status
make sqlc-generate    # sqlc generate

# Bifrost directo
curl localhost:8082/api/providers
curl localhost:8082/v1/models

# Tika directo
curl localhost:9998/version
```

## Decisones de Arquitectura

| Decisión | Tecnología | Justificación |
|----------|-----------|---------------|
| Backend | Go 1.26 | Performance, static linking |
| Router | Chi | net/http compatible, transparente SSE |
| Orquestación | Eino | DAG, ReAct, streaming nativo |
| Database | PostgreSQL | Datstore único (sin Redis) |
| Vector | pgvector HNSW | SQL-first, sin ChromaDB |
| Búsqueda | pg_trgm + RRF | Fusión en PG, no en Go |
| LLM Gateway | Bifrost OSS | Multy-provider, shared PG |
| Queue | River | Transaccional con DB |
| Auth | Argon2id + JWT | PHC format, SameSite=Strict |
| Frontend | Astro static | Embed en binario Go |
| Extraction | Apache Tika | REST, cubre todo |

## Testing

```bash
# Todo debe pasar
go vet ./...
staticcheck ./...
golangci-lint run
go test ./...

# Boundary check (agents no importan db/pgx)
go list -deps ./internal/agents/... | grep -vE 'memory' | grep -E 'pgx|sqlc|internal/db|internal/repository'
# → Debe devolver vacío
```
