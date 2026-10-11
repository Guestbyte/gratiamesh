# Análisis: 4 arquitecturas RAG vs GratiaMesh

> Última actualización: 2026-06-25 (Fase 2: reranker stub + métricas + streaming SSE)  
> Fuente: [I Tested 4 RAG Architectures. One Survived Production.](https://blog.stackademic.com/i-tested-4-rag-architectures-one-survived-production-42e60a000dc4) (Stackademic, May 2026)  
> Relacionado: [`GRAPH_MEMORY_PLAN.md`](GRAPH_MEMORY_PLAN.md), [`KNOWLEDGE_SOURCES_PLAN.md`](KNOWLEDGE_SOURCES_PLAN.md), [`TODO.md`](../PUBLIC_ROADMAP.md) § Knowledge RAG

---

## Resumen ejecutivo

El artículo compara cuatro arquitecturas RAG en un corpus real (~50k documentos) y concluye que **Hybrid RAG + Reranking** es la que mejor sobrevive en producción: buen equilibrio entre precisión, latencia y complejidad operativa. Recomienda **Agentic RAG** solo para el ~30% de consultas complejas y **GraphRAG** para dominios con relaciones estables y preguntas multi-hop.

**GratiaMesh hoy** ya supera el *Naive RAG* del artículo (tiene híbrido vector + léxico — `pg_trgm` y full-text PostgreSQL (`tsvector`) — + RRF), pero **aún no tiene reranker**, el agente RAG es **parcialmente agéntico** (pre-inyección obligatoria + un round de tools), y **GraphRAG pragmático está en MVP** (grafo compartido en PostgreSQL, tools sync/async, sin pre-inyección automática — ver [`GRAPH_MEMORY_PLAN.md`](GRAPH_MEMORY_PLAN.md)).

| Arquitectura (artículo) | Estado en GratiaMesh | Ajuste recomendado |
|-------------------------|----------------------|--------------------|
| Naive RAG | Superado (nunca fue solo vector) | No regresar; usar como baseline de tests |
| **Hybrid + Rerank** | **Híbrido ✅ / Rerank ✅ stub (Cohere)** | **Fase 2 iniciada**: CohereReranker stub en `llmgateway/reranker_cohere.go`; pendiente wiring en `BuildRetriever` + métricas precision@k reales |
| Agentic RAG | **Implementado ~80%** (E3 router ADK + E5 rag_mode) | E1–E5 completos (ver `EINO_RESEARCH_AND_PLAN.md`); pendiente: rerank wiring, evaluation harness |
| GraphRAG | **Fase 4 entregada** (extracción LLM + embeddings + búsqueda semántica + RRF + UI Cytoscape) | ✅ Ver [`GRAPH_MEMORY_PLAN.md`](GRAPH_MEMORY_PLAN.md) §Fase 4 (T4.1–T4.7) |

**Conclusión para GratiaMesh:** la arquitectura que mejor se acopla al monolito Go + PostgreSQL único es **Hybrid + Rerank como default**, evolucionando hacia **routing agéntico selectivo** y **GraphRAG ligero en Postgres** (no Microsoft GraphRAG completo) donde las métricas lo justifiquen.

### Compatibilidad con el substrate Eino (2026-06-25)

La fase 2 del plan Eino (ver [`EINO_RESEARCH_AND_PLAN.md`](EINO_RESEARCH_AND_PLAN.md)) introduce `ChatModelAgent + AgentTool` como nuevo substrate para orquestación multi-agente. Implicaciones para RAG:

- **Pre-inyección migra a `adk.ChatModelAgentMiddleware`** (`adk_rag.go`): el `BeforeModelRewriteState` re-escribe el system prompt con chunks retrieved, igual que `supervisor.go` legacy pero via middleware (más limpio, test-friendly).
- **`rag_mode` flag** (`agents/rag_mode.go`): por agente, controla si el middleware pre-inyecta (`always`), nunca (`tool_only`), o decide heurísticamente (`auto`).
- **Métricas RAG Prometheus** (`metrics/rag.go`): `rag_retrieval_requests_total`, `rag_reranker_requests_total`, `rag_avg_kept_per_run`, `rag_avg_pool_per_run`, `rag_avg_pool_to_kept_ratio`. Visibles en `/metrics`.
- **Feature flag `AGENT_RUNTIME_ADK`** (`agentrun/runner.go`): `false` = legacy SupervisorGraph + pre-inject manual; `true` = Eino ADK + middleware. Default `false` para rollback; opt-in via env var.
- **Streaming SSE** (`adk_runner.go` + `agent_run.go`): Leaf ADK hace single-frame SSE (Bifrost token-by-token parcial, pendiente upstream bug en tool_call fragment re-assembly). Router ADK deshabilita streaming por la misma razón.

---

## Qué mide el artículo

El autor evalúa cuatro dimensiones en producción real:

1. **Retrieval precision** — ¿los chunks recuperados son relevantes?
2. **Answer faithfulness** — ¿la respuesta se apoya en el contexto?
3. **Latencia bajo carga**
4. **Confident wrong answers** — respuestas incorrectas pero con tono seguro (métrica crítica en prod)

Resultados reportados (mismo corpus, mismas queries):

| Arquitectura | Precisión | Resp. incorrectas confiadas | Latencia | Complejidad setup |
|--------------|-----------|----------------------------|----------|-------------------|
| Naive RAG | Baja | Alta | ~800 ms | Baja |
| Hybrid + Rerank | Alta | Baja (−60%) | ~1.1 s | Media |
| Agentic RAG | Muy alta | Muy baja | 2–5 s | Alta |
| GraphRAG | Alta (relacional) | Baja | 1.5–4 s | Muy alta |

Distribución de carga real: **~70% lookups factuales** (Hybrid suficiente), **~30% multi-hop/comparativas** (Agentic o Graph ayudan).

---

## Estado actual de GratiaMesh (baseline)

### Pipeline de ingestión

```
Fuente (files/s3/drive/git/web/rss)
  → Tika extract
  → chunk 800 chars / overlap 100
  → embed vía Bifrost
  → gratia.knowledge_chunks + gratia.chunk_embeddings
```

Archivos clave: `internal/knowledgesvc/reindex.go`, `internal/embedding/knowledge.go`, `internal/llmgateway/embedder.go`.

### Pipeline de retrieval en runtime

```mermaid
flowchart TD
    A[POST agent run] --> B[agentrun.Run]
    B --> C[BuildRetriever]
    C --> D[EinoHybridRetriever]
    D --> E[vectorrepo.SearchHybridChunks]
    E --> F["pgvector cosine + pg_trgm + tsvector/ts_rank_cd + RRF (k=60)"]
    F --> G[SupervisorGraph.Invoke]
    G --> H["Pre-inject: Retrieved context (top-K=10)"]
    H --> I[LLM Generate]
    I --> J{tool call?}
    J -->|search_knowledge| D
    J -->|call_agent_*| K[runDelegatedLeaf con RAG propio]
```

| Parámetro | Valor actual | Ubicación |
|-----------|--------------|-----------|
| Chunk size / overlap | 800 / 100 (hardcoded) | `knowledgesvc/reindex.go` |
| Top-K retrieval | 10 | `retrieval/eino_adapter.go` |
| Pool candidatos RRF | 2× top-K por rama | `vectorrepo/repo.go` |
| RRF constant k | 60 | SQL embebido |
| Lexical | pg_trgm (`%`, `similarity`) + `tsvector` (`plainto_tsquery('simple')`, `ts_rank_cd`) | Dos ramas léxicas fusionadas con la vectorial por RRF; no BM25 |
| Reranker | **No existe** | — |
| HNSW index | Settings en `app_settings`, **sin índice creado** | — |
| Pre-inyección RAG | **Siempre** si hay `knowledge_ids` | `agents/supervisor.go` |

### Vínculo agente ↔ knowledge

- `agents.knowledge_ids UUID[]` — sin join table
- RAG activo cuando el array no está vacío (independiente de `agent_type`)
- Todos los collections vinculados deben compartir el mismo modelo de embedding (`embedding/resolve.go`)

---

## Arquitectura 1: Naive RAG

### Qué propone el artículo

Retrieve-then-generate clásico: chunk → embed → vector DB → top-k por similitud coseno → prompt al LLM.

```python
# Patrón del artículo (LangChain + Qdrant)
retriever = vectorstore.as_retriever(search_kwargs={"k": 5})
chain = RetrievalQA.from_chain_type(llm=llm, retriever=retriever)
```

**Problema en prod:** similitud semántica ≠ relevancia. Falla en identificadores técnicos, siglas, números de modelo y preguntas multi-documento. Muchas respuestas incorrectas con alta confianza.

### Qué tiene GratiaMesh

GratiaMesh **nunca implementó Naive RAG puro**. Desde el POC ([`.sisyphus/plans/gratiamesh-v2-go-bifrost-poc-mejorado.md`](../.sisyphus/plans/gratiamesh-v2-go-bifrost-poc-mejorado.md) §D8) la decisión fue **híbrido obligatorio**:

```27:60:gratia-backend/internal/repository/vectorrepo/repo.go
// vector_results (cosine) FULL OUTER JOIN trigram_results FULL OUTER JOIN fts_results → RRF score
```

Equivalente Go del flujo naive (solo vector) sería trivial — una query `ORDER BY embedding <=> $query LIMIT k` — pero **no es el path de producción**.

### Cómo implementarlo en Go (si se necesitara baseline)

| Componente | Implementación |
|------------|----------------|
| Retriever vector-only | Nuevo método `vectorrepo.SearchSimilarChunks` (ya referenciado en POC, posible stub) |
| Wiring | Flag `retrieval_mode=vector_only` en agent o knowledge collection |
| Complejidad | **Baja** (1–2 días) |

### Veredicto para GratiaMesh

| | |
|---|---|
| **¿Implementar?** | No como path de producción |
| **Uso** | Baseline en evals (`make test` + golden queries) para medir el delta del híbrido |
| **Ventaja** | Simplicidad, latencia mínima (~800 ms artículo) |
| **Desventaja** | Peor precisión; contradice decisiones ya tomadas en el repo |

---

## Arquitectura 2: Hybrid RAG + Reranking

### Qué propone el artículo

Tres capas:

1. **Dense** (embeddings) + **Sparse** (BM25) en paralelo
2. **RRF** para fusionar rankings
3. **Cross-encoder reranker** sobre top-20 candidatos → top-5 finales

Es la arquitectura que **sobrevivió en producción** del artículo: −60% respuestas incorrectas confiadas, latencia ~1.1 s aceptable.

### Qué tiene GratiaMesh hoy

| Capa | Artículo | GratiaMesh | Gap |
|------|----------|------------|-----|
| Dense | ✅ | ✅ pgvector cosine | HNSW no aplicado en índice |
| Sparse | BM25 | pg_trgm + PostgreSQL full-text (`tsvector`) | Léxico complementario; no equivale a BM25 |
| Fusión | RRF | ✅ RRF k=60 en una CTE | Constantes hardcoded |
| Rerank | Cross-encoder | ❌ | **Gap principal** |
| Candidatos → final | 20 → 5 | 20 → 10 (2×10) | Ampliar pool pre-rerank |

[`TODO.md`](../PUBLIC_ROADMAP.md) L65–68 describe explícitamente el objetivo: *"RAG Híbrido + Reranking"* con ColBERT/cross-encoder como estándar de oro.

### Cómo implementarlo en Go (propuesta)

```mermaid
flowchart LR
    Q[Query] --> E[Embed via Bifrost]
    Q --> T[Trigram / ts_rank]
    E --> V[vector_results k=50]
    T --> L[lexical_results k=50]
    V --> R[RRF merge]
    L --> R
    R --> RR[Reranker top_n=10]
    RR --> C[Context → LLM]
```

#### Opción A — Reranker vía API (recomendada para GratiaMesh)

Encaja con Bifrost como gateway multi-provider:

| Proveedor | API | Integración |
|-----------|-----|-------------|
| Cohere | `/v1/rerank` | Nuevo cliente en `internal/llmgateway/reranker.go` |
| Jina | Rerank API | Idem |
| Voyage | Rerank | Idem |
| Local | `cross-encoder/ms-marco-MiniLM` | Sidecar Python o `onnxruntime-go` — más ops |

**Paquete nuevo:** `internal/retrieval/rerank.go`

```go
type Reranker interface {
    Rerank(ctx context.Context, query string, docs []RerankDoc, topN int) ([]RerankDoc, error)
}

// EinoHybridRetriever.Retrieve:
// 1. SearchHybridChunks(ctx, ..., k=50)  // ampliar pool
// 2. reranker.Rerank(ctx, query, chunks, topN=10)
```

#### Opción B — Full-text `tsvector` nativo en Postgres (no BM25)

Sustituir o complementar trigram con `tsvector` + `ts_rank_cd`:

```sql
-- Migración: columna search_vector GENERATED
ALTER TABLE gratia.knowledge_chunks
  ADD COLUMN search_vector tsvector
  GENERATED ALWAYS AS (to_tsvector('simple', content)) STORED;
CREATE INDEX ON gratia.knowledge_chunks USING gin (search_vector);
```

Tercera rama en la CTE RRF: `vector | trigram | fts`. GratiaMesh usa `ts_rank_cd` con `plainto_tsquery('simple')`; es búsqueda full-text nativa y no debe describirse como BM25. Complejidad **media**.

#### Opción C — ColBERT / late interaction

Requiere almacenar embeddings por token — **incompatible** con el modelo actual de un vector por chunk. Es un rediseño de indexación. Complejidad **muy alta**. Posponer.

### Complejidad estimada

| Tarea | Esfuerzo | Prioridad |
|-------|----------|-----------|
| Ampliar pool a k=50, rerank a top-10 | 3–5 días | P0 |
| Cliente reranker + config en `app_settings` | 2–3 días | P0 |
| BM25/tsvector (opcional) | 3–4 días | P1 |
| HNSW index + `ef_search` tunable | 2 días | P1 |
| Métricas precision@k, MRR | 2 días | P1 |

### Veredicto para GratiaMesh

| | |
|---|---|
| **¿Mejor acoplamiento?** | **Sí — arquitectura default recomendada** |
| **Ventajas** | Alineado con artículo + TODO + stack PG único; impacto alto, riesgo bajo |
| **Desventajas** | +200–400 ms latencia; coste API reranker; otro punto de fallo (degraded: skip rerank) |
| **Buenas prácticas** | Degraded mode: si reranker falla → devolver top-K RRF; log + métrica; no bloquear chat |

---

## Arquitectura 3: Agentic RAG

### Qué propone el artículo

Cambio de paradigma: *"decide cómo recuperar → genera → evalúa si la respuesta es suficiente → re-recupera si no"*.

Componentes LangGraph del artículo:

- **Query routing** — comparativas → híbrido; listados → dense k=15; default → compression retriever
- **Generate** con contexto
- **Evaluate** — LLM responde `sufficient` / `insufficient`
- **Loop** hasta 3 iteraciones

Resultado: muy alta precisión en multi-hop; latencia 2–5 s; coste LLM × iteraciones.

### Qué tiene GratiaMesh hoy

| Capacidad agéntica | Estado | Detalle |
|--------------------|--------|---------|
| Tool `search_knowledge` | ✅ | LLM puede re-buscar con query distinta |
| Pre-inyección obligatoria | ⚠️ | RAG **siempre** antes del primer Generate |
| ReAct multi-step | ❌ | Un round de tools; no loop evaluate→retrieve |
| Query routing | ❌ | No hay clasificador de intención |
| Self-critique | ❌ | No evalúa calidad de respuesta |
| Supervisor delegation | ✅ | `call_agent_*` — routing a sub-agentes, no a estrategias RAG |
| eino `compose.Graph` | ❌ | Orchestración custom en `SupervisorGraph` |

```99:117:gratia-backend/internal/agents/supervisor.go
// Pre-inyección SIEMPRE que Retriever != nil
if g.config.Retriever != nil && retrievalQuery != "" {
    docs, err := g.config.Retriever.Retrieve(ctx, retrievalQuery)
    // → system message "Retrieved context:\n- ..."
}
```

**Diagnóstico:** GratiaMesh es **"Hybrid RAG + tools opcionales"**, no Agentic RAG completo. La pre-inyección fija contradice el principio agéntico de decidir *si* y *cómo* recuperar.

### Cómo implementarlo en Go (propuesta)

Respetando el **boundary** (`internal/agents/*` sin pgx) y el patrón existente:

#### Fase 1 — Retrieval bajo demanda (quick win)

- Flag en agent: `rag_mode: always | tool_only | auto`
- `always` = comportamiento actual
- `tool_only` = solo `search_knowledge`; el LLM decide cuándo buscar
- `auto` = heurística simple (longitud query, keywords `compare|list|all`) sin LLM extra

**Archivos:** `agents_params.go`, `supervisor.go` (condicionar pre-inject), migración columna `rag_mode`.

#### Fase 2 — Loop evaluate→retrieve (Agentic lite)

Extender `SupervisorGraph` o añadir `AgenticRAGGraph` en `internal/agents/`:

```mermaid
stateDiagram-v2
    [*] --> RouteQuery
    RouteQuery --> Retrieve: strategy selected
    Retrieve --> Generate
    Generate --> Evaluate
    Evaluate --> Retrieve: insufficient AND iterations lt 3
    Evaluate --> [*]: sufficient OR max iterations
```

Implementación sin LangGraph — encaja con eino o loop manual en Go:

```go
// internal/agents/agentic_rag.go (nuevo)
type AgenticRAGConfig struct {
    Retriever   retrieval.Retriever  // interface, no concrete
    ChatModel   model.ChatModel
    MaxIters    int  // default 3
    RouteFn     func(query string) RetrieveStrategy
}
```

**Coste:** +1–2 llamadas LLM por query compleja (evaluate + posible re-retrieve).

#### Fase 3 — Routing multi-herramienta (alineado con TODO.md L72)

Enrutar a distintas herramientas según intención:

| Tipo pregunta | Herramienta GratiaMesh |
|---------------|------------------------|
| Fact lookup | Hybrid + Rerank (default) |
| Comparativa / multi-hop | Agentic loop |
| Relacional (ventas Q3) | `datasources` probe + Text-to-SQL (futuro) |
| Infraestructura / relaciones | Graph traverse ([`GRAPH_MEMORY_PLAN.md`](GRAPH_MEMORY_PLAN.md)) |
| PDF largo estructurado | Vectorless / page-tree (futuro, TODO L62) |

### Complejidad estimada

| Fase | Esfuerzo | Cuándo |
|------|----------|--------|
| rag_mode tool_only | 2–3 días | Tras reranker |
| Evaluate loop (3 iter max) | 1–2 semanas | Si métricas lo piden |
| Routing multi-tool | 2–3 semanas | Con Graph + SQL RAG |

### Veredicto para GratiaMesh

| | |
|---|---|
| **¿Mejor acoplamiento?** | **Complemento**, no reemplazo del híbrido |
| **Ventajas** | Mejor en ~30% queries complejas; encaja con supervisor/chain existentes |
| **Desventajas** | Latencia variable; coste tokens; difícil de razonar en SLA |
| **Buenas prácticas (artículo + Gratia)** | Hybrid default; Agentic solo con señales de complejidad; instrumentar iteraciones y abort early |

---

## Arquitectura 4: GraphRAG

### Qué propone el artículo

Suplementa o reemplaza vector DB con **knowledge graph**. Microsoft GraphRAG añade:

- Extracción de entidades y relaciones
- **Community summaries** jerárquicos
- **Local search** (entidades vecinas, rápido)
- **Global search** (temas corpus-wide, lento)

Mejor en preguntas relacionales y multi-hop global; peor en lookups simples; **indexing cost alto** en corpora que cambian frecuentemente.

### Qué tiene GratiaMesh hoy

**Código: 0%.** Plan detallado en [`GRAPH_MEMORY_PLAN.md`](GRAPH_MEMORY_PLAN.md):

- `source_type='graph'` en `gratia.knowledge`
- Nodos/aristas en PostgreSQL (`knowledge_graph_nodes`, `knowledge_graph_edges`)
- Traversal con **`WITH RECURSIVE`** (sin Neo4j) — artículo alternativo citado en conversación previa
- Tools: `search_graph_nodes`, `traverse_graph`, `mutate_graph` (async)
- Escritura compartida multi-agente vía cola `GraphMutationJob`

[`TODO.md`](../PUBLIC_ROADMAP.md) L63 menciona Neo4j/FalkorDB; el plan acordado **rechaza** segundo datastore por alineación con "PostgreSQL único".

### Diferencia: Microsoft GraphRAG vs plan GratiaMesh

| Aspecto | Microsoft GraphRAG | Plan GratiaMesh |
|---------|-------------------|-----------------|
| Storage | Graph + vector externo | PostgreSQL property graph |
| Indexing | LLM extract + community detection | Manual + agent writes + futuro bulk extract |
| Global queries | Map-reduce sobre summaries | No planificado fase 1–3 |
| Update cost | Rebuild communities | Incremental (nodos/edges + async mutations) |
| Complejidad | Muy alta | Media-alta |

El plan GratiaMesh es **GraphRAG pragmático** — más cercano al *local search* del artículo que al pipeline completo Microsoft.

### Cómo implementarlo en Go

Seguir [`GRAPH_MEMORY_PLAN.md`](GRAPH_MEMORY_PLAN.md) fases T1–T4:

1. `internal/repository/graphrepo/` — CTE recursivas (pgx puro)
2. Partición `knowledge_ids` → vector vs graph en `agentrun`
3. Tools sync + async write
4. (Futuro) Extracción entidades desde documentos → job batch

Integración con routing agéntico (TODO L72):

```
"¿Cómo se conecta API X con auth Y?" → traverse_graph(from=X, rel=USES, depth=3)
```

### Complejidad estimada

| Fase | Esfuerzo | ROI |
|------|----------|-----|
| GRAPH_MEMORY_PLAN Fase 1–2 | 2–3 semanas | Medio — solo si hay casos relationales |
| Community summaries (estilo MS) | 4–6 semanas | Bajo salvo dominio legal/investigación |
| Hybrid graph+vector embeddings (Fase 4 plan) | 2 semanas | Alto a largo plazo |

### Veredicto para GratiaMesh

| | |
|---|---|
| **¿Mejor acoplamiento?** | **Sí, pero acotado** — complemento para relaciones, no default |
| **Ventajas** | Mismo PG; memoria compartida multi-agente; CTEs sin Neo4j |
| **Desventajas** | No sustituye RAG documental; indexing manual inicial; no global search MS |
| **Cuándo usar** | Infra, ontologías, CRM relations, datos estables ([`KNOWLEDGE_SOURCES_PLAN.md`](KNOWLEDGE_SOURCES_PLAN.md) corpora estables) |

---

## Matriz comparativa: artículo vs GratiaMesh vs propuesta

| Dimensión | Naive | Hybrid+Rerank | Agentic | GraphRAG |
|-----------|-------|---------------|---------|----------|
| **Estado GratiaMesh** | Superado | 70% (falta rerank) | 40% | 0% (plan) |
| **Encaje monolito Go+PG** | Alto | **Muy alto** | Alto | Alto (plan PG) |
| **Complejidad impl.** | Baja | **Media** | Alta | Media-alta |
| **Latencia esperada** | ~800 ms | ~1–1.5 s | 2–5 s | 1–3 s |
| **Ops / infra extra** | Ninguna | API rerank | Ninguna | Ninguna (vs Neo4j) |
| **Mejor para** | Demos | **Prod general (70%)** | Multi-hop (30%) | Relaciones estables |
| **Prioridad GratiaMesh** | — | **P0** | P1 | P2 |

---

## Recomendación de roadmap para GratiaMesh

Alineada con el artículo, [`TODO.md`](../PUBLIC_ROADMAP.md) y [`GRAPH_MEMORY_PLAN.md`](GRAPH_MEMORY_PLAN.md):

```mermaid
flowchart TD
    subgraph P0 [P0 — Default prod]
        H[Hybrid actual pgvector+trgm+RRF]
        R[+ Reranker API top50→10]
        M[Métricas retrieval + faithfulness]
    end
    subgraph P1 [P1 — Agéntico selectivo]
        T[rag_mode tool_only / auto]
        E[Evaluate loop opt-in max 3]
        RT[Routing heurístico simple]
    end
    subgraph P2 [P2 — Graph complement]
        G[GRAPH_MEMORY_PLAN Fase 1-2]
        GR[traverse_graph en routing]
    end
    subgraph P3 [P3 — Solo si métricas]
        B[BM25 tsvector tercera rama]
        C[Community summaries]
        S[Text-to-SQL datasources]
    end
    H --> R --> M
    M --> T
    T --> G
    G --> B
```

### P0 — Cerrar Hybrid + Rerank (2 semanas)

- [ ] Cliente reranker en `internal/llmgateway/reranker.go`
- [ ] Pool k=50 → rerank top-10 en `EinoHybridRetriever.Retrieve`
- [ ] Config: `app_settings.rerank_enabled`, `rerank_model`, `rerank_top_n`
- [ ] Degraded mode sin reranker
- [ ] Golden set eval: precision@5, tasa "confident wrong" (manual o LLM-judge)

### P1 — Agentic selectivo (2–3 semanas)

- [ ] `agents.rag_mode`: `always | tool_only | auto`
- [ ] Desactivar pre-inject en `tool_only`
- [ ] Loop evaluate→retrieve opt-in por agent (`agentic_rag_enabled`)
- [ ] Métricas: `rag_iterations`, `rag_route_strategy`

### P2 — GraphRAG pragmático (ver GRAPH_MEMORY_PLAN)

- [x] Fases T1–T2 del plan de grafo (MVP: `source_type=graph`, tools, worker async, UI admin)
- [ ] Integrar `traverse_graph` en routing agéntico selectivo (P1)
- [x] Métricas en `/metrics`: `graph_mutations_applied_total`, `graph_mutations_failed_total`, `graph_traversal_duration_seconds`
- [ ] No implementar Microsoft GraphRAG completo salvo requisito explícito

### P3 — Extensiones bajo demanda

- [x] / 🟡 **tsvector 3ª rama RRF** — plan listo, **próxima tarea ejecutable:** [`PLAN_TSVECTOR_RRF.md`](PLAN_TSVECTOR_RRF.md) (antes de roadmap #1)
- [ ] HNSW index real + tuning
- [ ] Text-to-SQL vía `datasources` (TODO L70)
- [ ] Vectorless RAG para PDFs largos (TODO L62)
- [ ] Chunk metadata + filtro exacto (ola posterior a tsvector; ver análisis 2026-08)

---

## Buenas prácticas (artículo + GratiaMesh)

### 1. Instrumentar todo

El artículo insiste: sin métricas no hay mejora. GratiaMesh tiene OTel/Prometheus opt-in ([`docs/OPERATIONS.md`](OPERATIONS.md)) pero **faltan métricas RAG específicas**:

| Métrica | Tipo | Uso |
|---------|------|-----|
| `rag_retrieval_duration_seconds` | Histogram | Latencia por etapa (embed, search, rerank) |
| `rag_chunks_returned` | Gauge | ¿Recuperación vacía? |
| `rag_rerank_skipped_total` | Counter | Degraded mode |
| `rag_agentic_iterations` | Histogram | Coste Agentic |
| `rag_user_feedback` | Event | Thumbs up/down en UI chat |

### 2. Evaluar con queries reales

No synthetic benchmarks only. Capturar queries de `/chat` (anonimizadas) → golden set en `gratia-backend/internal/retrieval/eval_test.go`.

### 3. Empezar simple, añadir complejidad solo con datos

Orden del artículo validado para GratiaMesh:

1. Verificar chunking + embedding en queries simples
2. Añadir reranker (mayor ROI)
3. Agentic solo si reranker insuficiente en cohorte compleja
4. Graph solo para dominios relacionales confirmados

### 4. Degraded modes coherentes

Patrón ya usado en ingest (`degraded` sin embeddings → trigram only):

| Fallo | Comportamiento |
|-------|----------------|
| Bifrost embed down | 503 en agent con knowledge (actual) |
| Reranker down | Skip rerank, usar RRF top-K |
| Graph traverse timeout | Respuesta parcial + log |
| Agentic max iters | Responder con mejor esfuerzo + disclaimer |

### 5. No romper el boundary Go

- SQL recursivo → `graphrepo/`, `vectorrepo/` (pgx)
- Orquestación RAG → `internal/retrieval/`, `internal/agentrun/`
- Agentes → interfaces (`retriever.Retriever`, `memory.Store`) sin importar `db`

---

## Conclusión

El artículo y el estado de GratiaMesh convergen en la misma lección: **Hybrid + Rerank es el default de producción**. GratiaMesh ya tiene la parte difícil (híbrido + RRF en una CTE PostgreSQL, pipeline ingest, wiring multi-agente); el **siguiente paso de mayor impacto es el reranker**, no saltar a Agentic o GraphRAG.

La estrategia óptima para el monolito Go:

1. **Default:** Hybrid + Rerank (P0)
2. **~30% queries complejas:** Agentic opt-in con retrieval bajo demanda (P1)
3. **Dominios relacionales estables:** Graph en PostgreSQL según [`GRAPH_MEMORY_PLAN.md`](GRAPH_MEMORY_PLAN.md) (P2)
4. **Naive RAG:** solo como baseline de evaluación, no en prod

Esta progresión respeta PostgreSQL único, Bifrost como gateway, la cola `background_jobs` para escrituras graph async, y evita la complejidad operativa de Neo4j o Microsoft GraphRAG completo hasta que las métricas lo exijan.

---

## Referencias internas

| Documento | Relevancia |
|-----------|------------|
| [`GRAPH_MEMORY_PLAN.md`](GRAPH_MEMORY_PLAN.md) | GraphRAG en PG, tools, cola async |
| [`MARKDOWN_MEMORY_EVALUATION.md`](MARKDOWN_MEMORY_EVALUATION.md) | Memoria agente vía Markdown/links (sin RAG): No-Go como sustituto; spike opcional sobre graph |
| [`KNOWLEDGE_SOURCES_PLAN.md`](KNOWLEDGE_SOURCES_PLAN.md) | Fuentes, ingest, sync |
| [`TODO.md`](../PUBLIC_ROADMAP.md) L61–72 | Backlog RAG explícito del equipo |
| [`ARCHITECTURE.md`](../ARCHITECTURE.md) §T11 | Hybrid RRF (doc parcialmente stale) |
| [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) | L4 Conocimiento, PG único |
| [`EINO_RESEARCH_AND_PLAN.md`](EINO_RESEARCH_AND_PLAN.md) | Plan Eino + ADK + RAG middleware (E1–E5 + D) |
| `gratia-backend/internal/repository/vectorrepo/repo.go` | Implementación RRF actual |
| `gratia-backend/internal/agents/rag_mode.go` | `rag_mode` flag (always/tool_only/auto) |
| `gratia-backend/internal/agentrun/adk_rag.go` | ADK RAG middleware (substituye pre-inject manual) |
| `gratia-backend/internal/llmgateway/reranker_cohere.go` | Cohere reranker stub (Fase 2) |
| `gratia-backend/internal/metrics/rag.go` | Métricas Prometheus RAG (Fase 2) |

## Referencia externa

- [I Tested 4 RAG Architectures. One Survived Production.](https://blog.stackademic.com/i-tested-4-rag-architectures-one-survived-production-42e60a000dc4) — Stackademic, May 2026
- [Graph Queries with Recursive CTEs — You Don't Need Neo4j](https://www.crunchydata.com/blog/recursive-ctes-for-graph-queries) — alternativa PG para GraphRAG ligero
