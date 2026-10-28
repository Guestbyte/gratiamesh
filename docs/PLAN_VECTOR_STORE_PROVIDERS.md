# Plan: Vector Store Providers (alternativos a pgvector)

> Plan detallado para evaluar e integrar vector stores alternativos (Qdrant, Weaviate, Milvus, Chroma, OpenSearch, LanceDB), alineado con `DIFY_VS_GRATIAMESH_ANALYSIS.md` §11.13 y `TODO.md` (investigación #7).

**Estado:** investigación (jun 2026) · **Prioridad:** ⬜ Baja-Media · **Esfuerzo:** 2-3 semanas por provider (después de la primera) · **Target:** Q2 2027 (si surge demanda)

---

## 1. Contexto y motivación

**Estado actual**: GratiaMesh solo soporta **pgvector** (`gratia.knowledge_embeddings` con columna `vector(N)` + índice HNSW).

**Por qué considerar otros**:

1. **Escala**: pgvector funciona bien hasta ~10M vectores / 50GB. Por encima, latencia sube y HNSW se vuelve pesado.
2. **Multi-tenancy con aislamiento de coste**: cada tenant quiere su propio vector store (compliance + billing). pgvector no facilita esto.
3. **Vector store gestionado** (Pinecone, Weaviate Cloud): para clientes que no quieren operar infraestructura.
4. **Búsqueda híbrida más rica** (BM25 + vector + metadata) que pgvector + pg_trgm.
5. **Casos específicos** (LanceDB embebido para edge deployment).

**Por qué NO cambiar ahora**:

- pgvector cubre el 90% de los casos hasta 10M vectores.
- Tu target (integradores, edu, ONG) probablemente no llega a esa escala.
- Adoptar múltiples providers tiene coste de mantenimiento y testing.

**Decisión estratégica**: mantener pgvector como default, **permitir override por knowledge** (no global). Esto da flexibilidad sin complejidad operativa.

---

## 2. Proveedores a evaluar

### 2.1 Qdrant (⭐ recomendación si surge demanda)

| Criterio | Detalle |
|----------|---------|
| **Tipo** | OSS self-hosted (Rust, rápido) |
| **License** | Apache-2.0 |
| **URL** | `github.com/qdrant/qdrant` |
| **Stars (jun 2026)** | ~25k |
| **Ventajas** | Excelente performance, Go client oficial, soporta metadata filtering, cloud gestionado (Qdrant Cloud) |
| **Desventajas** | Otro container que mantener (RAM ~500MB-2GB por réplica) |
| **Esfuerzo integración** | 2-3 semanas |
| **Cuándo** | Si el cliente llega a 1M+ vectores o pide metadata filtering avanzado |

### 2.2 Weaviate

| Criterio | Detalle |
|----------|---------|
| **Tipo** | OSS self-hosted (Go) |
| **License** | BSD-3-Clause |
| **URL** | `github.com/weaviate/weaviate` |
| **Stars (jun 2026)** | ~14k |
| **Ventajas** | Mismo lenguaje que GratiaMesh (Go), buen DX, integración nativa con OpenAI, soporta multimodal (CLIP) |
| **Desventajas** | Más pesado que Qdrant (~1-2GB RAM por réplica) |
| **Esfuerzo integración** | 3-4 semanas |
| **Cuándo** | Si el cliente pide multimodal (imágenes + texto) o ya usa Weaviate |

### 2.3 Milvus

| Criterio | Detalle |
|----------|---------|
| **Tipo** | OSS self-hosted (Go + C++ + Python) |
| **License** | Apache-2.0 |
| **URL** | `github.com/milvus-io/milvus` |
| **Stars (jun 2026)** | ~36k |
| **Ventajas** | Escala a billones de vectores, muy maduro, soporta GPU |
| **Desventajas** | Complejo de operar (etcd + Pulsar + MinIO + múltiples pods), excesivo para GratiaMesh target |
| **Esfuerzo integración** | 4-6 semanas |
| **Cuándo** | Si el cliente es claramente enterprise a escala masiva (no anticipado) |

### 2.4 Chroma

| Criterio | Detalle |
|----------|---------|
| **Tipo** | OSS self-hosted (Python) |
| **License** | Apache-2.0 |
| **URL** | `github.com/chroma-core/chroma` |
| **Stars (jun 2026)** | ~14k |
| **Ventajas** | Simple, embebible, ideal para PoC y single-tenant |
| **Desventajas** | No escala a millones, single-node only (multi-node en beta) |
| **Esfuerzo integración** | 1-2 semanas |
| **Cuándo** | Solo para PoCs internos; no para producción GratiaMesh |

### 2.5 Pinecone (SaaS only)

| Criterio | Detalle |
|----------|---------|
| **Tipo** | SaaS only, no self-hosted |
| **License** | proprietary |
| **Desventajas** | **No encaja con tu principio OSS**. Vendor lock-in. |
| **Esfuerzo integración** | 1 semana |
| **Cuándo** | Si un cliente lo pide explícitamente y acepta que es un fork no-OSS |

### 2.6 Vespa

| Criterio | Detalle |
|----------|---------|
| **Tipo** | OSS self-hosted (Java) |
| **License** | Apache-2.0 |
| **Ventajas** | Motor de búsqueda completo (vector + texto + structured query) |
| **Desventajas** | Java, no encaja con stack Go; curva de aprendizaje alta |
| **Cuándo** | Si el cliente ya lo usa |

### 2.7 LanceDB

| Criterio | Detalle |
|----------|---------|
| **Tipo** | OSS embebido (Rust + wrappers Python/JS) |
| **License** | Apache-2.0 |
| **Ventajas** | Excelente para edge/embedded, formato Lance columnar |
| **Desventajas** | No es server; hay que integrarlo en proceso |
| **Cuándo** | Spill de un knowledge grande o multimodal, escrito por el worker. No como índice online del chat. Comparación con DuckDB+VSS y pgvector: [`VECTOR_INDEX_LANCE_DUCKDB.md`](VECTOR_INDEX_LANCE_DUCKDB.md) (2026-10-28) |

### 2.8 OpenSearch k-NN

| Criterio | Detalle |
|----------|---------|
| **Tipo** | OSS (fork de Elasticsearch) |
| **License** | Apache-2.0 |
| **Ventajas** | Si el cliente ya usa OpenSearch, k-NN es gratis |
| **Desventajas** | Pesado; necesitas OpenSearch cluster |
| **Cuándo** | Si el cliente ya lo opera |

---

## 3. Modelo de datos

### 3.1 Schema extensible

Añadir columna `vector_store` a `knowledge` con un enum:

```sql
-- Migration 00034_vector_store_provider.sql
ALTER TABLE gratia.knowledge
    ADD COLUMN vector_store VARCHAR(32) NOT NULL DEFAULT 'pgvector',
    ADD COLUMN vector_store_config JSONB NOT NULL DEFAULT '{}'::jsonb;

-- CHECK constraint
ALTER TABLE gratia.knowledge
    ADD CONSTRAINT knowledge_vector_store_check
    CHECK (vector_store IN ('pgvector', 'qdrant', 'weaviate', 'milvus', 'chroma', 'pinecone', 'vespa', 'lancedb', 'opensearch'));

-- Si vector_store != 'pgvector', las columnas vectoriales no se usan
-- En su lugar, se usa una tabla "remote" o se hace lookup por ID
```

### 3.2 Tabla de configuración de vector stores externos

```sql
CREATE TABLE gratia.vector_store_configs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    provider VARCHAR(32) NOT NULL,  -- 'qdrant', 'weaviate', etc.
    name VARCHAR(64) NOT NULL,
    endpoint TEXT NOT NULL,  -- 'http://qdrant.acme.com:6333' or 'https://xxx.pinecone.io'
    api_key_encrypted BYTEA NULL,  -- cifrado con GRATIA_OIDC_KEY pattern
    collection_prefix VARCHAR(64) NOT NULL DEFAULT 'gratia_',
    extra_config JSONB NOT NULL DEFAULT '{}'::jsonb,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX vector_store_configs_tenant_name_unique
    ON gratia.vector_store_configs (tenant_id, name);
```

### 3.3 `knowledge.vector_store_config` ejemplo

```json
// Para Qdrant
{
  "config_id": "uuid-de-vector_store_configs",
  "collection_name": "manual_devoluciones_v3",
  "vector_size": 1536,
  "distance": "Cosine"
}
```

---

## 4. Refactor de la capa de retrieval

### 4.1 Interfaz abstracta

```go
// internal/retrieval/vectorstore/vectorstore.go
type VectorStore interface {
    // Insertar/actualizar embeddings
    Upsert(ctx context.Context, vectors []Vector) error
    // Búsqueda por similitud
    Search(ctx context.Context, query []float32, topK int, filter map[string]any) ([]ScoredID, error)
    // Borrar por IDs
    Delete(ctx context.Context, ids []string) error
    // Crear collection (si no existe)
    EnsureCollection(ctx context.Context, name string, vectorSize int) error
    // Health
    Ping(ctx context.Context) error
}

type Vector struct {
    ID     string
    Values []float32
    Meta   map[string]any
}

type ScoredID struct {
    ID    string
    Score float32
    Meta  map[string]any
}
```

### 4.2 Implementaciones

```go
// internal/retrieval/vectorstore/pgvector.go
type PGVector struct{ db *sql.DB }
func (p *PGVector) Upsert(ctx, vectors) error {
    // INSERT INTO gratia.knowledge_embeddings (knowledge_id, chunk_id, embedding) VALUES (...)
    // ON CONFLICT (chunk_id) DO UPDATE SET embedding = EXCLUDED.embedding
}
func (p *PGVector) Search(ctx, query, topK, filter) ([]ScoredID, error) {
    // SELECT chunk_id, 1 - (embedding <=> $1) AS score
    // FROM gratia.knowledge_embeddings
    // WHERE knowledge_id = $2 [AND filter]
    // ORDER BY embedding <=> $1
    // LIMIT $3
}

// internal/retrieval/vectorstore/qdrant.go
type Qdrant struct{ client *qdrant.Client }
func (q *Qdrant) Upsert(ctx, vectors) error {
    // PUT /collections/{name}/points
}
func (q *Qdrant) Search(ctx, query, topK, filter) ([]ScoredID, error) {
    // POST /collections/{name}/points/search
}

// ... (weaviate.go, milvus.go, chroma.go, etc.)
```

### 4.3 Factory

```go
// internal/retrieval/vectorstore/factory.go
func NewVectorStore(cfg Config) (VectorStore, error) {
    switch cfg.Provider {
    case "pgvector": return NewPGVector(cfg.DB)
    case "qdrant":   return NewQdrant(cfg.Endpoint, cfg.APIKey)
    // ...
    }
}
```

### 4.4 Modificación a `EinoHybridRetriever`

```go
// internal/retrieval/eino_adapter.go (modificar)
type EinoHybridRetriever struct {
    vectorStore vectorstore.VectorStore  // <-- antes: *pgx.Conn directo
    lexicalStore LexicalStore
    reranker Reranker
    config Config
}
```

Cambio en cascada: `BuildRetriever` (server startup) ahora crea el `VectorStore` según la config del primer knowledge, o uno por knowledge (más complejo).

---

## 5. Plan de implementación por provider

### 5.1 Qdrant (primera prioridad si surge demanda)

**Esfuerzo**: 2-3 semanas.

| Semana | Tarea | Commit |
|--------|-------|--------|
| 1 | Migración 00034 + tabla `vector_store_configs` | `feat(db): vector store provider schema` |
| 1 | `internal/retrieval/vectorstore/` con interfaz abstracta + pgvector | `feat(retrieval): abstract vector store interface` |
| 1 | Implementación Qdrant con `qdrant/go-client` | `feat(retrieval): Qdrant vector store` |
| 2 | Refactor `EinoHybridRetriever` para usar la interfaz | `refactor(retrieval): use vector store interface` |
| 2 | UI admin `/admin/vector-stores` + selector en `knowledge.astro` | `feat(frontend): vector store config UI` |
| 2 | Tests + métricas | `test: vector store provider tests` |
| 3 | Documentación `docs/VECTOR_STORES.md` + bench Qdrant vs pgvector | `docs: vector store comparison` |

### 5.2 Weaviate (segunda prioridad)

**Esfuerzo**: 3-4 semanas. Similar al de Qdrant.

### 5.3 Chroma (solo PoC)

**Esfuerzo**: 1-2 semanas. Solo para entornos dev.

### 5.4 Milvus, Pinecone, Vespa, LanceDB, OpenSearch

**No se planifican** hasta que haya demanda concreta.

---

## 6. Tests

### 6.1 Unit

- `pgvector_test.go`: upsert, search, delete, ensure collection.
- `qdrant_test.go` (con Qdrant testcontainers): mismo coverage.
- `factory_test.go`: cada provider produce instancia correcta.

### 6.2 Integration (con docker compose levantando Qdrant)

- `TestEndToEndQdrant`: knowledge con `vector_store='qdrant'` → ingest chunk → search → top-K correcto.
- `TestMixedKnowledge`: dos knowledges, uno pgvector, otro Qdrant, mismo agent los usa indistintamente.

### 6.3 Benchmarks

- `bench_pgvector_vs_qdrant.go`: insertar 1M vectores random, medir:
  - Latencia de search (p50, p95, p99).
  - Latencia de upsert batch.
  - RAM usage.
  - Disk usage.

Resultados esperados (publicar en docs):
- pgvector: 50ms p99 para top-10, 1M vectores, 1536 dims.
- Qdrant: 15ms p99 para top-10, 1M vectores, 1536 dims.

---

## 7. Métricas Prometheus

```
gratia_vectorstore_upsert_total{provider="pgvector|qdrant|..."}   # counter
gratia_vectorstore_upsert_latency_ms{provider="...", quantile=...} # histogram
gratia_vectorstore_search_total{provider="..."}                    # counter
gratia_vectorstore_search_latency_ms{provider="...", quantile=...} # histogram
gratia_vectorstore_search_top_score{provider="..."}                 # gauge
gratia_vectorstore_collections{provider="..."}                      # gauge: count
gratia_vectorstore_health{provider="..."}                           # gauge: 0/1
```

---

## 8. UI (gratia-frontend)

### 8.1 `/admin/vector-stores`

```
┌──────────────────────────────────────────────────────────┐
│  Vector Store Providers                                   │
│                                                           │
│  [+] Add Provider                                        │
│                                                           │
│  ┌─────────────────────────────────────────────────────┐ │
│  │ pgvector (default, in-postgres)            [edit]  │ │
│  │ Qdrant acme-prod                       [test] [edit]│ │
│  │   endpoint: http://qdrant.acme.com:6333              │ │
│  │   collection_prefix: gratia_                        │ │
│  │   health: ✅ 0.5s                                    │ │
│  │   collections: 12 (3.2M vectors)                     │ │
│  └─────────────────────────────────────────────────────┘ │
│                                                           │
│  Default for new knowledge: pgvector ▾                    │
└──────────────────────────────────────────────────────────┘
```

### 8.2 En `knowledge.astro` tab "Settings"

Añadir:
- "Vector store: [pgvector ▾]" (selector; muestra los providers configurados).
- "Collection: [auto-generated]".
- "Distance metric: [cosine ▾]".

---

## 9. Riesgos y mitigaciones

| Riesgo | Mitigación |
|--------|-----------|
| **Bug en driver externo** (Qdrant, Weaviate) → retrieval se cae | Health check + fallback automático a pgvector (con warning) si el provider está caído. |
| **Latencia inesperada** en Qdrant vs pgvector | Benchmarks antes de promover. Si >2x peor, reconsiderar. |
| **Cifrado de API keys** | Mismo patrón que OIDC `client_secret_encrypted`. |
| **Multi-tenant isolation** (tenant A ve collection de tenant B) | `collection_prefix` por tenant. El driver debe pasar siempre el prefix correcto. Test E2E verifica. |
| **Cost de proveedores gestionados** (Pinecone) | El admin decide; warning si >$X/mes esperado. |
| **Complejidad operativa** (más containers) | Documentación clara + `make ps` extendido + healthcheck. |

---

## 10. Out of scope (explícito)

- **Vector quantization** (product quantization, scalar quantization): mejora performance pero es V2.
- **Re-ranking a nivel de vector store** (Cohere, BGE-reranker): ya cubierto por `internal/retrieval/reranker.go` (Fase 2 RAG).
- **Metadata filtering avanzado** (range queries, geo): depende del provider. Chroma/Qdrant/Weaviate lo soportan out-of-the-box.
- **Hybrid search (BM25 + vector) en el provider**: Weaviate y Qdrant lo hacen nativo; pgvector + pg_trgm lo hace separado. El refactor de `EinoHybridRetriever` mantiene la opción "external hybrid" (Qdrant) o "split hybrid" (pgvector).

---

## 11. Referencias cruzadas

- `DIFY_VS_GRATIAMESH_ANALYSIS.md` §11.13 — análisis comparativo de providers.
- `internal/retrieval/eino_adapter.go` — el retriever a refactorizar.
- `docs/RAG_ARCHITECTURES_ANALYSIS.md` §Rerank — la otra mitad del retrieval.
- `docs/DUCKDB_OPPORTUNITIES.md` — DuckDB como capa OLAP adyacente (no vector store).
- `TODO.md` (investigación #7) — entrada actualizada.
- External: qdrant.tech, weaviate.io, milvus.io, trychroma.com, docs.pinecone.io.
