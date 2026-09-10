# Plan: Reranker Wiring (cerrar el gap del Reranker)

> Plan detallado para wirear el `Reranker` stub en el flujo principal del retrieval, alineado con `DIFY_VS_GRATIAMESH_ANALYSIS.md` §11.14 y `TODO.md`.

**Estado:** investigación (jun 2026) · **Prioridad:** 🟡 Media · **Esfuerzo:** 3-5 días · **Target:** inmediatamente tras mergear `feat/rag-fase2-adk-streaming`

---

## 1. Contexto y motivación

**Pregunta del usuario**: ¿Por qué GratiaMesh no tiene el reranker "verde"?

**Estado actual (jun 2026)**:

| Capa | Estado | Detalle |
|------|--------|---------|
| Interfaz `Reranker` | ✅ implementado | `internal/retrieval/reranker.go` |
| `NoopReranker` | ✅ implementado | tests 3/3 PASS |
| `CohereReranker` | ✅ implementado | `internal/llmgateway/reranker_cohere.go` con fallback a NoopReranker |
| Tests Cohere | ✅ 5/5 PASS | no-key, request/response, 401, empty, malformed |
| Métricas | ✅ implementado | `rag_reranker_*_total` en `/metrics` |
| **Wiring en `BuildRetriever`** | ❌ **NO HECHO** | gap explícito |
| **Pool de candidatos ampliado** | ❌ **NO HECHO** | hoy top-20 → top-5; debería ser top-50 → top-5 |

**Por qué no se wireó** (ver `DIFY_VS_GRATIAMESH_ANALYSIS.md` §11.14 para detalle):

1. Scope decidido así (commit `a60bcba0` explícitamente dijo "stub + métricas, wiring en fase 3").
2. Depende de decisión de diseño: ¿global, per-agent, per-knowledge?
3. Riesgo de regresión: el wiring cambia el comportamiento del retrieval.
4. Costo: Cohere cuesta dinero; hasta no tener métricas, no se sabe si vale la pena.

---

## 2. Decisión de diseño

### 2.1 Scope: per-knowledge (recomendado)

| Scope | Pro | Contra |
|-------|-----|--------|
| **Global** (`BuildRetriever` lee env var) | Simple | No permite opt-out por knowledge; algunas KBs pequeñas no se benefician |
| **Per-agent** | El agent decide | Acopla retrieval a config de agent; menos granular |
| **Per-knowledge** (recomendado) | Cada KB tiene su config; el admin afina cada una | Más tablas, más UI |

**Razón**: el reranker es una decisión de **calidad de retrieval**, no de orquestación de agent. Una knowledge de FAQs cortas no se beneficia de reranking (overkill). Una knowledge de papers densos sí. Por tanto, per-knowledge es lo correcto.

### 2.2 Configuración per-knowledge

```sql
-- Migration 00029_graph_text_extraction.sql (misma que Fase 4; añadir columna)
ALTER TABLE gratia.knowledge
    ADD COLUMN rerank_config JSONB NOT NULL DEFAULT '{}'::jsonb;

-- Estructura del JSON:
-- {
--   "enabled": false,                          -- default off
--   "provider": "cohere",                      -- 'cohere' | 'noop' (más providers V2)
--   "candidate_pool_multiplier": 5,            -- topK * 5 = 25 si topK=5
--   "max_candidates": 100,                     -- cap superior
--   "min_candidates": 20                       -- si topK*5 < 20, no rerank
-- }
```

### 2.3 Default behavior (backwards compat)

Si `rerank_config.enabled = false` o vacío → comportamiento actual (one-shot RRF, sin rerank). No hay breaking change.

---

## 3. Implementación

### 3.1 Refactor `EinoHybridRetriever`

```go
// internal/retrieval/eino_adapter.go
type EinoHybridRetriever struct {
    vectorStore vectorrepo.VectorStore
    lexicalStore LexicalStore
    reranker     Reranker          // <-- antes nil
    config       Config
}

type Config struct {
    TopK           int
    DefaultRerankConfig *RerankConfig  // <-- nuevo
}

type RerankConfig struct {
    Enabled                bool
    Provider               string
    CandidatePoolMultiplier int
    MaxCandidates          int
    MinCandidates          int
}
```

### 3.2 Lógica en `Retrieve`

```go
func (r *EinoHybridRetriever) Retrieve(ctx context.Context, q string, qEmb []float32, topK int) ([]Chunk, error) {
    // 1. Determinar pool size
    poolSize := topK
    if r.reranker != nil && r.shouldRerank(topK) {
        poolSize = topK * r.config.DefaultRerankConfig.CandidatePoolMultiplier
        if poolSize > r.config.DefaultRerankConfig.MaxCandidates {
            poolSize = r.config.DefaultRerankConfig.MaxCandidates
        }
    }

    // 2. Retrieve (RRF)
    candidates, err := r.retrieveHybrid(ctx, q, qEmb, poolSize)
    if err != nil { return nil, err }

    metrics.RagRetrievalRequests.WithLabelValues(knowledgeID).Inc()
    metrics.RagCandidatePoolDocs.WithLabelValues(knowledgeID).Add(float64(len(candidates)))

    // 3. Rerank si está configurado
    if r.reranker != nil && r.shouldRerank(topK) && len(candidates) >= r.config.DefaultRerankConfig.MinCandidates {
        metrics.RagRerankerRequests.WithLabelValues(knowledgeID).Inc()
        reranked, err := r.reranker.Rerank(ctx, q, candidates, topK)
        if err != nil {
            metrics.RagRerankerErrors.WithLabelValues(knowledgeID).Inc()
            metrics.RagRerankerDegraded.WithLabelValues(knowledgeID).Inc()
            // degraded mode: devolver top-K de candidates sin rerank
            return truncate(candidates, topK), nil
        }
        metrics.RagRetrievedDocsKept.WithLabelValues(knowledgeID).Add(float64(len(reranked)))
        return reranked, nil
    }

    metrics.RagRetrievedDocsKept.WithLabelValues(knowledgeID).Add(float64(len(candidates)))
    return truncate(candidates, topK), nil
}

func (r *EinoHybridRetriever) shouldRerank(topK int) bool {
    if r.config.DefaultRerankConfig == nil || !r.config.DefaultRerankConfig.Enabled {
        return false
    }
    return topK * r.config.DefaultRerankConfig.CandidatePoolMultiplier >= r.config.DefaultRerankConfig.MinCandidates
}
```

### 3.3 Inyección de `Reranker` en `BuildRetriever`

```go
// internal/server/build_retriever.go (o donde esté)
func BuildRetriever(ctx context.Context, cfg Config) (*EinoHybridRetriever, error) {
    var reranker retrieval.Reranker = retrieval.NoopReranker{}

    if cfg.CohereAPIKey != "" {
        actual, err := llmgateway.NewCohereRerankerFromEnv()
        if err != nil {
            log.Warn("failed to create Cohere reranker, falling back to noop", "err", err)
        } else {
            reranker = actual
        }
    }

    return &EinoHybridRetriever{
        vectorStore:  vectorStore,
        lexicalStore: lexicalStore,
        reranker:     reranker,
        config:       cfg,
    }, nil
}
```

### 3.4 Inyección per-knowledge (futuro, no V1)

En V1, el `Reranker` se inyecta globalmente (si env var existe). En V2, se puede pasar el `RerankConfig` de la knowledge específica en el `Retrieve` call. Eso requiere un cambio mayor en el API.

Decisión: V1 = global via env. V2 = per-knowledge. Documentado en §9.

---

## 4. UI

### 4.1 `knowledge.astro` tab "Settings"

Añadir sección "Reranking":

```
Reranking
  [ ] Enable rerank for this knowledge
  
  When enabled:
  Provider:           [ Cohere ▾ ]
  Candidate pool:     [ 50 ] (topK × 10)
  Max candidates:     [ 100 ]
  Min candidates:     [ 20 ]
  
  Status (if enabled):
  ⓘ Cohere API key: detected (from GRATIA_COHERE_API_KEY)
  ⓘ Latency added: ~250ms
  ⓘ Cost: ~$0.001 per query
```

### 4.2 Banner informativo

"Si activas rerank, asegúrate de tener `GRATIA_COHERE_API_KEY` configurada. Si no, fallback a noop (sin mejora de precisión)."

---

## 5. Tests

### 5.1 Unit

- `eino_adapter_test.go`: con rerank nil → comportamiento actual.
- `eino_adapter_test.go`: con rerank Cohere mock → top-K viene del rerank.
- `eino_adapter_test.go`: rerank falla → degraded mode top-K del RRF.
- `eino_adapter_test.go`: pool size = min(topK × multiplier, max_candidates).

### 5.2 Integration (con Cohere testcontainers o mock server)

- `TestE2ERerankImprovesPrecision`: comparar precision@5 con vs sin rerank en un set de 20 queries. Esperar mejora ≥ 10%.
- `TestE2ERerankDegraded`: Cohere 500 → degrada a RRF top-K → query no falla.
- `TestE2ERerankNoOpWhenNoAPIKey`: no env var → `NoopReranker` → comportamiento actual.

### 5.3 E2E (Playwright)

- `e2e/rerank.spec.ts`: admin activa rerank en knowledge → user hace chat → assert que `/metrics` muestra `rag_reranker_requests_total > 0`.
- `e2e/rerank_no_key.spec.ts`: sin `COHERE_API_KEY` → rerank no se invoca → métricas `rag_reranker_degraded_total = 0`.

---

## 6. Métricas Prometheus (ya implementadas)

```
gratia_rag_reranker_requests_total{knowledge_id="..."}        # ya existe
gratia_rag_reranker_errors_total{knowledge_id="..."}          # ya existe
gratia_rag_reranker_degraded_total{knowledge_id="..."}       # ya existe
gratia_rag_reranker_latency_ms{knowledge_id="..."}           # <-- nuevo histogram
gratia_rag_candidate_pool_docs_total{knowledge_id="..."}     # ya existe
gratia_rag_retrieved_docs_kept{knowledge_id="..."}           # ya existe
```

Añadir `gratia_rag_reranker_latency_ms` con histogram (5ms buckets hasta 2s) para monitorear SLA de Cohere.

---

## 7. Documentación

### 7.1 README

Añadir sección "Reranking" (opt-in):

```bash
# Para activar rerank con Cohere
export COHERE_API_KEY=*** 
# (no requiere flag; se detecta en startup)
```

### 7.2 SECURITY.md

Notas:
- La API key se lee del entorno, no se commitea.
- El traffic va a `https://api.cohere.ai/v1/rerank` con TLS 1.2+.
- Los chunks enviados a Cohere no se persisten en Cohere (verificar con su ToS).

### 7.3 OPERATIONS.md

Runbook:
- "Si latency sube >500ms en retrieval → check `gratia_rag_reranker_latency_ms` → si p99 > 1s, desactivar rerank temporalmente".
- "Si `gratia_rag_reranker_degraded_total` crece rápido → Cohere rate limit; contactar soporte Cohere o cambiar a plan superior".

---

## 8. Plan de implementación (3-5 días)

| Día | Tarea | Commit |
|-----|-------|--------|
| 1 | Migración 00029 (add `rerank_config` a `knowledge`) | `feat(db): per-knowledge rerank_config` |
| 1 | Refactor `EinoHybridRetriever` con `DefaultRerankConfig` | `feat(retrieval): rerank wiring in EinoHybridRetriever` |
| 2 | `BuildRetriever` lee env `COHERE_API_KEY` y crea `CohereReranker` | `feat(server): wire Cohere reranker from env` |
| 2 | Métrica `gratia_rag_reranker_latency_ms` | `feat(metrics): rerank latency histogram` |
| 3 | UI `knowledge.astro` tab Settings con sección Reranking | `feat(frontend): rerank config UI` |
| 3 | Tests unit + integration | `test: rerank wiring tests` |
| 4 | E2E + benchmark (precision@5 con vs sin rerank) | `test(e2e): rerank E2E + benchmark` |
| 4 | Docs (README, SECURITY.md, OPERATIONS.md) | `docs: rerank setup and runbook` |
| 5 | Polish + revisión | `feat: rerank wiring polish` |

**Entregable**: 1 PR `feat/rerank-wiring` con 6-8 commits, 500-800 LOC, tests pasando.

---

## 9. V2 — Per-knowledge Rerank (no V1)

Lo que se hace en V2:

```go
// Retrieve ahora recibe la config de la knowledge
func (r *EinoHybridRetriever) Retrieve(
    ctx context.Context,
    q string,
    qEmb []float32,
    topK int,
    knowledgeConfig *KnowledgeConfig,  // <-- V2
) ([]Chunk, error) {
    rerankCfg := knowledgeConfig.RerankConfig
    if rerankCfg.Enabled {
        // Usar rerank provider de la knowledge (puede ser distinto al global)
    }
    // ...
}
```

Esto permite que cada knowledge tenga su propio provider (Cohere, Jina, BGE-reranker, etc.) y config (threshold, max candidates). V1 = global. V2 = per-knowledge.

**Esfuerzo V2**: 1 semana, tras V1 mergeada y validada en producción.

---

## 10. Riesgos y mitigaciones

| Riesgo | Mitigación |
|--------|-----------|
| **Regresión de calidad**: rerank activo degrada en lugar de mejorar | Benchmark pre-merge con test set de 20 queries; assert precision@5 ≥ baseline |
| **Latencia inaceptable**: 500ms+ por query | Métrica `gratia_rag_reranker_latency_ms` con alerting >p95 de 1s |
| **Coste Cohere**: 1000 queries/día × $0.001 = $1/día = $30/mes | Métrica `gratia_rag_reranker_requests_total` × tarifa Cohere → coste estimado/mes. Warning si >$X. |
| **Cohere rate limit**: 429 → degraded o error | Retry con backoff + degraded mode top-K del RRF |
| **API key leak** en logs | Redacción en logger (igual que login_audit) |
| **Toggle per-knowledge falla** (config inválida) | Validación al save: schema check, range check en multipliers |
| **V1 no soporta per-knowledge** | Documentado en §9. No es bug; es scope. |

---

## 11. Out of scope (explícito)

- **Multi-provider rerank** (Cohere + Jina + BGE-reranker simultáneos): V2.
- **Local reranker models** (cross-encoder entrenado in-house): V3.
- **Rerank en agent tool** (no en retrieval primario): V2.
- **Cohere fine-tuning**: no, no es tu producto.

---

## 12. Referencias cruzadas

- `DIFY_VS_GRATIAMESH_ANALYSIS.md` §11.14 — análisis del estado actual.
- `internal/retrieval/reranker.go` — interfaz `Reranker` y `NoopReranker`.
- `internal/llmgateway/reranker_cohere.go` — `CohereReranker` con fallback.
- `internal/retrieval/eino_adapter.go` — el retriever a refactorizar.
- `docs/RAG_ARCHITECTURES_ANALYSIS.md` §Opción A — diseño de rerank API.
- `internal/metrics/rag.go` — métricas Prometheus existentes.
- `TODO.md` — entrada de investigación del rerank.
- PR `a60bcba0` (commit original del stub).
- PR `feat/rag-fase2-adk-streaming` (donde se mergea el stub).
