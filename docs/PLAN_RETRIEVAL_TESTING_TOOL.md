# Plan: Retrieval Testing Tool

> Plan detallado para implementar la UI de testing de retrieval en GratiaMesh.  
> **Estrategia:** P1 — bloquea calidad UC-01 ([`PLAN_USE_CASES.md`](PLAN_USE_CASES.md)); alineado con `DIFY_VS_GRATIAMESH_ANALYSIS.md` §11.5.  
> **Backlog:** [`TODO.md`](../TODO.md) § P1 UC-01

**Estado:** investigación (jun 2026) · **Prioridad:** 🟢 P1 (elevada 2026-07) · **Target:** antes de UC-01 fase B

---

## 1. Contexto y motivación

**Problema actual**: cuando un admin quiere validar "¿este knowledge collection recupera bien para esta query?", tiene que:

1. Abrir el chat con un agent que use esa knowledge.
2. Escribir la query.
3. Esperar el LLM call (gastar tokens).
4. Inspeccionar manualmente los chunks que el LLM usó (no los ve en la UI, solo en logs).
5. Cambiar un parámetro (top-K, weights) y repetir.

Esto es **lento, opaco y costoso**. En producción, un admin que está afinando una KB puede gastar 5-10 USD al día solo en pruebas.

**Solución**: una UI dedicada que **simula el retrieval sin gastar LLM tokens**. Solo embedding + vector search + lexical search + RRF + rerank (si está configurado). Devuelve los top-K chunks con sus scores, metadatos, y permite ajustar parámetros en vivo.

**Comparativa con Dify**: Dify tiene `/knowledge/{id}/retrieval-test` con la misma idea. Funciona muy bien. Es probablemente el feature con más valor-por-tiempo-invertido que tiene.

---

## 2. Modelo de datos

### 2.1 Tabla nueva `retrieval_test_records` (audit + replay)

```sql
-- Migration 00032_retrieval_test.sql
CREATE TABLE gratia.retrieval_test_records (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    knowledge_id UUID NOT NULL REFERENCES gratia.knowledge(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES gratia.users(id),
    query_text TEXT NOT NULL,
    query_embedding_tokens INT NOT NULL,  -- tokens consumidos en embedding
    retrieval_settings JSONB NOT NULL,  -- copia del top_k, weights, etc. al momento del test
    results JSONB NOT NULL,  -- top-K con scores, chunk_id, document_id, content_snippet
    latency_ms INT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX rtr_knowledge_id_idx ON gratia.retrieval_test_records (knowledge_id, created_at DESC);
CREATE INDEX rtr_user_id_idx ON gratia.retrieval_test_records (user_id);
```

Esto da:
- **Histórico**: "qué probé hace 3 días" → consultable.
- **Comparativa A/B**: "con weight=0.4 vs weight=0.6, ¿qué cambia?".
- **Coste real**: "embeddings tokens consumidos este mes" → facturable a cliente.

### 2.2 NO se persiste el contenido completo del chunk

`results` almacena `chunk_id`, `document_id`, `position`, `score`, `content_snippet` (primeros 200 chars). El chunk completo se obtiene con `GET /api/v1/knowledge/{id}/chunks/{chunk_id}` (read-only, ya existe o se crea).

Razón: el contenido puede ser sensible (datos de cliente). El snippet basta para validar relevancia sin filtrar todo el documento.

---

## 3. API HTTP

### 3.1 Endpoint principal

```
POST /api/v1/knowledge/{id}/retrieval-test
```

**Request body**:

```json
{
  "query": "¿cuál es la política de devoluciones?",
  "settings": {
    "top_k": 10,
    "vector_weight": 0.6,
    "lexical_weight": 0.4,
    "candidate_pool_k": 50,
    "rerank_enabled": true,
    "rerank_provider": "cohere"
  }
}
```

**Response**:

```json
{
  "test_id": "uuid",
  "query_embedding_tokens": 12,
  "latency_ms": 87,
  "results": [
    {
      "rank": 1,
      "chunk_id": "uuid",
      "document_id": "uuid",
      "document_name": "manual-devoluciones-v3.pdf",
      "page_no": 4,
      "char_offset": 1240,
      "heading_path": ["Capítulo 3", "Política general", "Plazos"],
      "content_snippet": "Las devoluciones deben solicitarse dentro de los 30 días...",
      "score_combined": 0.92,
      "score_vector": 0.89,
      "score_lexical": 0.95,
      "rerank_score": 0.94
    },
    ...
  ]
}
```

### 3.2 Endpoints auxiliares

| Método | Path | Descripción |
|--------|------|-------------|
| `GET` | `/api/v1/knowledge/{id}/retrieval-test/history` | Lista los últimos N tests del usuario actual o de todos (admin) |
| `GET` | `/api/v1/retrieval-test/{test_id}` | Devuelve un test específico (replay) |
| `GET` | `/api/v1/knowledge/{id}/retrieval-test/aggregate?since=...` | Stats agregados: avg latency, top docs más recuperados, queries frecuentes |
| `POST` | `/api/v1/retrieval-test/{test_id}/feedback` | Marcar un resultado como "relevante" o "no relevante" (para training futuro) |

### 3.3 Endpoints modificados

- `GET /api/v1/knowledge/{id}` — añade `chunk_strategy`, `chunk_metadata_schema`, `rerank_config` para que la UI los muestre.

### 3.4 Permisos

- User: puede testear sobre `knowledge_id` donde tenga `read` o `write`.
- Admin: puede testear sobre cualquier knowledge del tenant.
- Auditor (futuro): puede ver histórico pero no ejecutar.

---

## 4. UI (gratia-frontend)

### 4.1 Página `/knowledge/{id}/retrieval-test`

```
┌────────────────────────────────────────────────────────────────────┐
│  Retrieval Testing — Knowledge: "manuales-empresa"                 │
│                                                                     │
│  Query:                                                            │
│  [ ¿Cuál es la política de devoluciones?                  ]       │
│                                                                     │
│  Settings (temporary, only this test):                             │
│  ┌────────────────────┐  ┌────────────────────┐                    │
│  │ top_k: 10          │  │ vector_weight: 0.6 │                    │
│  │ candidate_pool: 50 │  │ lexical_weight: 0.4│                    │
│  │ rerank: ☑ Cohere   │  │                   │                    │
│  └────────────────────┘  └────────────────────┘                    │
│                                                                     │
│  [ Run Test ]   12 embedding tokens · 87ms latency                 │
│                                                                     │
│  ────────────────────────────────────────────────────────          │
│  Results (10):                                                     │
│                                                                     │
│  #1 score 0.92 ████████████████████░                              │
│     manual-devoluciones-v3.pdf · p.4 · "Capítulo 3 > Política..." │
│     "Las devoluciones deben solicitarse dentro de los 30 días..." │
│     [View chunk] [✓ relevant] [✗ not relevant]                   │
│                                                                     │
│  #2 score 0.85 ████████████████░░░░░                              │
│     ...                                                              │
└────────────────────────────────────────────────────────────────────┘
```

### 4.2 Tab "History" en la misma página

Tabla cronológica inversa con: timestamp, query (truncada), top-1 score, latency, embedding tokens, link to replay.

### 4.3 Tab "Aggregate"

Gráficos simples (sin librería pesada):
- **Top 10 documentos más recuperados** (bar chart).
- **Distribución de scores** (histograma con buckets 0.0-0.2, 0.2-0.4, ..., 0.8-1.0).
- **Latencia p50/p95/p99** por día.
- **Coste de embeddings** por día.

### 4.4 Side-by-side comparison

```
┌─────────────────────┐  ┌─────────────────────┐
│ Test #5             │  │ Test #6             │
│ top_k=10, weight=0.6│  │ top_k=10, weight=0.4│
│ score top-1: 0.92   │  │ score top-1: 0.81   │
│ [results list]      │  │ [results list]      │
└─────────────────────┘  └─────────────────────┘
[Save as preset "balanced"]  [Save as preset "lexical-heavy"]
```

Esto permite A/B testing visual sin escribir JSON.

---

## 5. Implementación interna

### 5.1 Handler reusa `EinoHybridRetriever`

El endpoint `POST /retrieval-test` invoca directamente `internal/retrieval.EinoHybridRetriever.Retrieve()` con los settings del body (no los settings persistidos en `knowledge`). Esto es lo crítico: **el admin prueba configuraciones sin persistir nada**.

```go
// internal/handlers/retrieval_test.go (esqueleto)
func (h *RetrievalTestHandler) RunTest(w http.ResponseWriter, r *http.Request) {
    knowledgeID := chi.URLParam(r, "id")
    var req TestRequest
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil { ... }

    // Construir retriever ad-hoc con los settings del request
    retriever, err := h.buildAdHocRetriever(r.Context(), knowledgeID, req.Settings)
    if err != nil { ... }

    // Embed query
    queryEmb, embTokens, err := h.embedder.Embed(r.Context(), req.Query)
    if err != nil { ... }

    // Retrieve
    start := time.Now()
    chunks, err := retriever.Retrieve(r.Context(), req.Query, queryEmb, req.Settings.TopK)
    latency := time.Since(start).Milliseconds()

    // Persist test
    testID, _ := h.repo.SaveTestRecord(r.Context(), TestRecord{
        KnowledgeID: knowledgeID,
        UserID:      userIDFromCtx(r.Context()),
        Query:       req.Query,
        EmbedTokens: embTokens,
        Settings:    req.Settings,
        Results:     formatResults(chunks),
        LatencyMs:   latency,
    })

    json.NewEncoder(w).Encode(TestResponse{TestID: testID, ...})
}
```

### 5.2 `buildAdHocRetriever`

Construye un `EinoHybridRetriever` con los `req.Settings` en lugar de los del `knowledge`. **Importante**: el `chunk_strategy` del `knowledge` sí se respeta (no se puede cambiar el chunker en runtime, eso requiere reindex), pero top-K, weights, rerank provider sí son ajustables.

### 5.3 Feedback como dataset futuro

El endpoint `POST /retrieval-test/{id}/feedback` registra pares `(query, chunk_id, relevant: bool)`. Esto construye un dataset que se puede usar para:
- Evaluar nuevos rerankers offline (`precision@k`).
- Fine-tunear embeddings (out of scope V1).
- Alertar si un chunk se marca "not relevant" N veces (calidad decay).

---

## 6. Métricas Prometheus

```
gratia_retrieval_tests_total{knowledge_id="..."}                      # counter
gratia_retrieval_test_latency_ms{knowledge_id="...", quantile=...}    # histogram
gratia_retrieval_test_embedding_tokens_total{knowledge_id="..."}      # counter
gratia_retrieval_test_feedback_total{knowledge_id="...", feedback="relevant|not"}
gratia_retrieval_test_top_score{knowledge_id="..."}                   # gauge: distribución
```

---

## 7. Tests

### 7.1 Unit tests

- `retrieval_test_handler_test.go`: parse body, validate settings, persist test.
- `buildAdHocRetriever_test.go`: cada combinación de settings produce retriever correcto.

### 7.2 Integration (requieren DB + embeddings)

- `TestRunTestReturnsResults`: test básico con query conocida, assert que top-K no está vacío.
- `TestRunTestPersistsRecord`: tras test, `retrieval_test_records` tiene nueva fila.
- `TestRunTestWithInvalidKnowledgeID`: 404.
- `TestFeedbackUpdatesRecord`: POST feedback, assert is_relevant flip.
- `TestTopKSettingIsRespected`: si top_k=3, devuelve exactamente 3 resultados.

### 7.3 E2E (Playwright)

- `e2e/retrieval_test.spec.ts`: login → knowledge → retrieval-test → escribir query → assert que hay resultados → click en "View chunk" → assert que muestra el chunk completo.
- `e2e/retrieval_test_history.spec.ts`: ejecutar 3 tests → ver history → replay el primero → assert que los resultados coinciden.

---

## 8. Plan de implementación (2 semanas)

| Semana | Tarea | Commit |
|--------|-------|--------|
| 1 | Migración `00032_retrieval_test.sql` + modelo Go | `feat(db): retrieval test records schema` |
| 1 | `internal/handlers/retrieval_test.go` con 4 endpoints | `feat(handlers): retrieval test API` |
| 1 | `buildAdHocRetriever` con settings del request | `feat(retrieval): ad-hoc retriever builder` |
| 1 | Tests unit + integration | `test: retrieval test tests` |
| 2 | UI `/knowledge/{id}/retrieval-test.astro` con query, settings, results | `feat(frontend): retrieval test page` |
| 2 | Tab History + Aggregate con gráficos simples (Chart.js CDN) | `feat(frontend): retrieval test history` |
| 2 | Feedback buttons + métricas + E2E | `feat(frontend): retrieval test feedback` |

**Entregable**: 1 PR `feat/retrieval-testing-tool` con 5-7 commits, 1000-1500 LOC, tests pasando.

---

## 9. Riesgos y mitigaciones

| Riesgo | Mitigación |
|--------|-----------|
| **Abuso**: admin ejecuta miles de tests → agotar embedding quota | Rate limit por user (100 tests/hora). Si supera, return 429. |
| **Coste de embeddings**: cada test gasta tokens | La UI muestra "12 tokens consumidos" en cada test + aggregate de coste/mes. |
| **Almacenamiento de `results` JSONB**: 10KB × N tests × N users = GBs en meses | Política: `retrieval_test_records` con `created_at < now() - interval '90 days'` se purga automáticamente (reaper ya existe para `background_jobs`). |
| **Settings inválidos** (top_k > 1000) | Validación en handler: top_k ∈ [1, 100], weights ∈ [0, 1] que sumen ≤ 1, candidate_pool_k ≥ top_k. |
| **Bypass de la knowledge del usuario** (user A testeando sobre knowledge de user B) | Middleware de auth ya valida `WHERE owner_id = ?` en cada query; el retriever respeta el scope. |
| **Feedback se usa para "manipular" el retrieval** (user marca como "relevant" chunks de su propio doc) | Solo admin puede marcar feedback. Los user-level feedback se ignoran en V1. |

---

## 10. Out of scope (explícito)

Lo que **NO** se hace en V1:

- A/B testing entre dos configuraciones simultáneas en producción (necesita experiment framework, fuera de scope).
- Fine-tuning de embeddings usando los pares (query, chunk, relevant).
- Visualización interactiva del grafo de chunks relacionados (es la Fase 4 graph memory).
- Tests de retrieval sobre knowledge multimodales (imágenes, audio).
- Exportar el dataset a JSONL para fine-tuning externo.

---

## 11. Referencias cruzadas

- `DIFY_VS_GRATIAMESH_ANALYSIS.md` §11.5 — análisis del Retrieval Testing de Dify.
- `docs/RAG_ARCHITECTURES_ANALYSIS.md` §Opción A — Reranker API, decisiones de design.
- `internal/retrieval/eino_adapter.go` — el `EinoHybridRetriever` que se reutiliza.
- `internal/metrics/rag.go` — métricas RAG existentes (commit `a60bcba0`).
- `TODO.md` (investigación #5) — entrada actualizada con este plan.
