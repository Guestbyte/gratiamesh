# Plan: Agentic RAG (mejoras incrementales)

> Plan detallado para cerrar el gap con Dify Agentic RAG, alineado con `DIFY_VS_GRATIAMESH_ANALYSIS.md` §11.6 y `TODO.md` (investigación pendiente).

**Estado:** investigación (jun 2026) · **Prioridad:** 🟡 Media · **Esfuerzo:** 8-14 semanas (incremental) · **Target:** Q1-Q2 2027

---

## 1. Contexto y motivación

**Problema actual**: el retriever de GratiaMesh hace **one-shot retrieval**:

```
[query] → [vector search top-20] + [lexical top-20] → [RRF] → [top-5] → [LLM]
```

Esto es **RAG tradicional**. Funciona bien para queries concretas y cortas. Falla en:

- **Queries ambiguas**: "¿qué dice la ley sobre eso?" → no sabemos qué retrieve.
- **Queries multi-step**: "dame las cláusulas del contrato X que se refieran a la normativa Y" → necesita 2 retrievals cruzados.
- **Queries con knowledge disperso**: la respuesta requiere chunks de 3 knowledge bases diferentes; el sistema elige 1.

**Agentic RAG** (lo que Dify llama así) = el agente decide **dinámicamente** qué hacer:

1. Analizar la query.
2. Elegir el tool de retrieval (vector, lexical, graph, web).
3. Elegir la knowledge base.
4. **Evaluar** si los resultados son suficientes.
5. **Iterar** (refinar la query, cambiar de tool, añadir contexto).
6. Solo entonces generar la respuesta.

**Comparativa con Dify**: Dify tiene esto via "Agent Node" en su canvas visual. Tú lo harás **sin canvas** (DAG declarativo en Go via Eino), que es más code-first pero igualmente capaz.

---

## 2. Estado actual vs target

| Capa | Estado actual | Target |
|------|---------------|--------|
| **Intent analysis** | ❌ No existe | El agente interpreta la query antes de retrieve |
| **Tool selection** | 🟡 Vector O lexical (uno u otro, configurado en `rag_mode`) | El agente elige dinámicamente entre 4 tools: vector, lexical, graph (T4.4), web |
| **Source selection** | 🟡 Configurado en `agent.knowledge_ids` (estático) | El agente elige knowledge base dinámicamente si hay metadata útil |
| **Query execution** | ✅ Pipeline funciona | Igual |
| **Evaluation loop** | ❌ No existe | El agente evalúa "¿estos chunks son suficientes?" |
| **Query refinement** | ❌ No existe | Si resultados son malos, reformula la query (rewrite) |
| **Cross-collection** | ❌ No existe | Si KB A no da nada, prueba KB B |
| **Iteration limits** | ❌ No existe | Cap de N iteraciones para evitar loops infinitos |
| **Métricas de calidad** | 🟡 `precision@k` (programático) | Métricas en runtime: p@k, nDCG, recall por retrieval |

---

## 3. Diseño del Agentic RAG

### 3.1 Nuevos tools del agente

```go
// internal/agentrun/agentic_rag_tools.go

// analyze_query decide cómo retrieve
type AnalyzeQueryTool struct { ... }
func (t *AnalyzeQueryTool) Run(ctx, input) (intent Intent, err error) {
    // Llama al LLM con prompt estructurado:
    //   "Analiza esta query. Output JSON con:
    //   - intent: 'lookup' | 'comparison' | 'synthesis' | 'aggregation'
    //   - requires_kg: bool
    //   - requires_web: bool
    //   - refinement_keywords: []string"
    //   - target_kbs: []string (si el user mencionó nombres de KBs)"
}

// select_tools decide qué tools usar
type SelectToolsTool struct { ... }
func (t *SelectToolsTool) Run(ctx, intent Intent) (tools []string, err error) {
    // Mapa de decisión:
    //   intent=lookup + small KB          → vector only
    //   intent=lookup + large KB          → vector + lexical
    //   intent=lookup + many entities     → graph (entities)
    //   intent=comparison + 2 KBs         → vector on both + cross compare
    //   intent=synthesis + requires_web   → vector + web
}

// evaluate_results decide si iterar
type EvaluateResultsTool struct { ... }
func (t *EvaluateResultsTool) Run(ctx, query string, chunks []Chunk) (Eval, err error) {
    // Llama al LLM:
    //   "Tengo estos chunks para responder a '{query}'.
    //   ¿Son suficientes? Output JSON:
    //   - sufficient: bool
    //   - confidence: 0.0-1.0
    //   - missing_aspects: []string
    //   - suggested_refinement: string (si sufficient=false)"
}

// refine_query reformula
type RefineQueryTool struct { ... }
func (t *RefineQueryTool) Run(ctx, originalQuery, suggested string) (newQuery string, err error) {
    // Llama al LLM: "Reformula esta query para: '{suggested}'.
    //   Output la nueva query más específica."
}
```

### 3.2 Flujo del agente (Eino DAG)

```go
// internal/agentrun/agentic_rag_dag.go
func BuildAgenticRAGDAG(cfg AgenticRAGConfig) compose.Runnable {
    return compose.NewGraph().
        AddNode("analyze", analyzeQuery).
        AddNode("select_tools", selectTools).
        AddNode("retrieve_vector", vectorRetriever).
        AddNode("retrieve_lexical", lexicalRetriever).
        AddNode("retrieve_graph", graphRetriever).
        AddNode("retrieve_web", webRetriever).
        AddNode("evaluate", evaluateResults).
        AddNode("refine", refineQuery).
        AddNode("generate", llmGenerate).
        AddBranch("analyze", "select_tools").
        AddBranch("select_tools", "retrieve_vector", "retrieve_lexical", "retrieve_graph", "retrieve_web").
        AddBranch("retrieve_*", "evaluate").
        AddBranch("evaluate", "refine", "generate").
        AddBranch("refine", "retrieve_vector", "retrieve_lexical", "retrieve_graph").  // loop back
        AddBranch("refine", "generate").  // cap N iterations
        Compile()
}
```

### 3.3 Configuración (per-agent)

```sql
-- Migration 00033_agentic_rag.sql
ALTER TABLE gratia.agents
    ADD COLUMN agentic_rag_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN agentic_rag_config JSONB NOT NULL DEFAULT '{}'::jsonb;
-- agentic_rag_config contiene:
--   max_iterations INT default 3
--   enable_web_search BOOLEAN default false
--   enable_graph_search BOOLEAN default false (requiere T4.4)
--   evaluation_threshold FLOAT default 0.7
```

---

## 4. Implementación por fases

### Fase 1 — Evaluation loop + Query refinement (4-5 semanas)

Esta es la pieza que más valor aporta.

**Entregables**:
- `internal/agentrun/agentic_rag_tools.go` con `AnalyzeQueryTool` y `EvaluateResultsTool`.
- DAG `BuildAgenticRAGDAG` con iteration loop.
- Migración 00033 con `agentic_rag_enabled` y `agentic_rag_config`.
- Settings en `agents.astro` para activar/desactivar y configurar thresholds.
- Métricas Prometheus: `gratia_agentic_rag_iterations_total`, `gratia_agentic_rag_evaluations_total{verdict=sufficient|insufficient}`.

**Criterio de éxito**: en un test set de 50 queries, Agentic RAG mejora `precision@5` ≥ 15% vs one-shot retrieval.

### Fase 2 — Multi-tool selection (2-3 semanas)

Añadir el tool `SelectToolsTool` que decide dinámicamente entre vector, lexical, graph, web. Requiere que Fase 4 graph memory (T4.4) esté en producción.

**Entregable**: `SelectToolsTool` + integración en el DAG.

**Criterio de éxito**: el agente elige correctamente el tool en ≥ 80% de las queries (medido con logs).

### Fase 3 — Cross-collection selection (2-3 semanas)

El agente elige dinámicamente entre N knowledge bases según metadata, schema, o experiencia previa.

**Entregable**: `SelectCollectionTool` que evalúa `knowledge.metadata` y `previous_runs.relevant_collections` para elegir.

**Criterio de éxito**: en multi-KB scenarios, el agente elige la KB correcta en ≥ 85% de las queries.

### Fase 4 — Métricas de calidad runtime (1-2 semanas)

Añadir `p@k`, `nDCG`, `recall` per-retrieval en runtime, no solo en evaluation harness.

**Entregable**: helper `EvaluateRetrieval(query, chunks, groundTruth)` que se puede llamar desde el agente en evaluation step.

---

## 5. Comparativa con Dify Agentic RAG (post-implementación)

| Feature | Dify | GratiaMesh (post-fase 4) | Diferencia |
|---------|------|--------------------------|------------|
| **Intent analysis** | ✅ (LLM call) | ✅ (Fase 1) | Empate |
| **Multi-tool selection** | ✅ (configurable en canvas) | ✅ (Fase 2) | Empate funcional, Dify visual, tú declarativo |
| **Evaluation loop** | ✅ (configurable) | ✅ (Fase 1) | Empate |
| **Query refinement** | ✅ (configurable) | ✅ (Fase 1) | Empate |
| **Cross-collection** | 🟡 (config manual) | ✅ (Fase 3) | **Ventaja GratiaMesh** |
| **Iteration limits** | ✅ (built-in) | ✅ (Fase 1) | Empate |
| **Métricas runtime** | 🟡 (básicas) | ✅ (Fase 4, más profundas) | **Ventaja GratiaMesh** |
| **Visual canvas** | ✅ (killer feature) | ❌ | **Ventaja Dify** (categoría distinta) |

**Veredicto**: tras Fase 1-4, GratiaMesh tiene **paridad funcional** con Dify Agentic RAG, con ventaja en cross-collection y métricas. Dify mantiene ventaja en UX visual, pero no en capacidad.

---

## 6. Riesgos y mitigaciones

| Riesgo | Mitigación |
|--------|-----------|
| **Coste LLM**: cada iteración es 1 LLM call extra | Hard cap `max_iterations=3`. Medir coste por run, alertar si sube. |
| **Latencia**: 3 iteraciones × 500ms = 1.5s extra | Acceptable. Medir con métricas. |
| **Loop infinito**: el agente no converge | `max_iterations` es hard cap. Después de N, generar respuesta con "evidence insuficiente" y warning. |
| **Evaluación falsa**: el LLM dice "sufficient" pero no lo es | Cross-validate con `precision@k` post-hoc en evaluation harness. |
| **Complejidad del DAG**: errores de Eino al compilar | Tests E2E con DAG real + unit tests de cada tool por separado. |
| **Latency budget de un agent** que ya gasta tokens en LLM principal | Agentic RAG debería ser opt-in. Default off. Solo usuarios power lo activan. |

---

## 7. Plan de implementación (orden recomendado)

| Semana | Fase | Tarea | Commit |
|--------|------|-------|--------|
| 1-2 | F1 | `internal/agentrun/agentic_rag_tools.go` (Analyze, Evaluate) | `feat(agentrun): agentic RAG tools` |
| 1-2 | F1 | DAG `BuildAgenticRAGDAG` con iteration loop | `feat(agentrun): agentic RAG DAG` |
| 2-3 | F1 | Migración 00033 + settings en `agents.astro` | `feat(db,frontend): agentic RAG config` |
| 3-4 | F1 | Métricas + tests E2E | `test(e2e): agentic RAG iteration` |
| 4-5 | F1 | Test set 50 queries, medir precision@5 vs one-shot | `docs: agentic RAG baseline` |
| 6-7 | F2 | `SelectToolsTool` + DAG update (requiere T4.4) | `feat(agentrun): dynamic tool selection` |
| 8-9 | F3 | `SelectCollectionTool` | `feat(agentrun): cross-collection selection` |
| 10-11 | F4 | Métricas runtime | `feat(metrics): retrieval quality in runtime` |
| 12-14 | polish | Tests + docs + UI | `feat(frontend,docs): agentic RAG polish` |

**Entregable**: 4 PRs incrementales (`feat/agentic-rag-f1`, `-f2`, `-f3`, `-f4`). Cada uno mergeable independientemente. ~3000-4500 LOC total.

---

## 8. Out of scope (explícito)

Lo que **NO** se hace:

- **Visual canvas** de Agent Node (es el diferenciador de Dify; no compites ahí).
- **Multi-agent orchestration** (un agent invocando a otros como tools). Ya lo tienes via Eino `AgentTool`; no requiere Agentic RAG.
- **Streaming parcial de iteraciones** (el user ve "evaluando..." antes de la respuesta). Posible V2.
- **Self-play** (el agente se entrena con sus propias iteraciones). Out of scope, requiere infra de training.

---

## 9. Referencias cruzadas

- `DIFY_VS_GRATIAMESH_ANALYSIS.md` §11.6 — análisis del gap.
- `docs/EINO_RESEARCH_AND_PLAN.md` §E3 — Eino DAG, base para el Agentic RAG DAG.
- `docs/GRAPH_MEMORY_PLAN.md` — Fase 4 provee el tool `retrieve_graph` (T4.4).
- `internal/retrieval/eval.go` — `PrecisionAtK` que se reusa.
- `internal/agentrun/adk_rag.go` — `rag_mode` actual que se reemplaza/extiende.
- `TODO.md` — sin entrada específica todavía; este plan la crea.
