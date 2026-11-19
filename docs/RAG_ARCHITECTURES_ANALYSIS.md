# Analysis: Four RAG Architectures vs GratiaMesh

> Last updated: 2026-06-25 (Phase 2: reranker stub + metrics + SSE streaming)  
> Source: [I Tested 4 RAG Architectures. One Survived Production.](https://blog.stackademic.com/i-tested-4-rag-architectures-one-survived-production-42e60a000dc4) (Stackademic, May 2026)  
> Related: [`GRAPH_MEMORY_PLAN.md`](GRAPH_MEMORY_PLAN.md), [`KNOWLEDGE_SOURCES_PLAN.md`](KNOWLEDGE_SOURCES_PLAN.md), [`TODO.md`](../PUBLIC_ROADMAP.md) § Knowledge RAG

---

## Executive summary

The article compares four RAG architectures on a real corpus (~50k documents) and concludes that **Hybrid RAG + Reranking** survives production best: a good balance of precision, latency, and operational complexity. It recommends **Agentic RAG** only for ~30% of complex queries and **GraphRAG** for domains with stable relationships and multi-hop questions.

**GratiaMesh today** already surpasses the article's *Naive RAG* (hybrid vector + lexical — `pg_trgm` and PostgreSQL full-text (`tsvector`) — + RRF), but **still lacks a production reranker path in the default retriever**, RAG agents are **partially agentic** (mandatory pre-injection + one round of tools), and **pragmatic GraphRAG is at MVP** (shared graph in PostgreSQL, sync/async tools, no automatic pre-injection — see [`GRAPH_MEMORY_PLAN.md`](GRAPH_MEMORY_PLAN.md)).

| Architecture (article) | Status in GratiaMesh | Recommended adjustment |
|-------------------------|----------------------|--------------------|
| Naive RAG | Surpassed (never vector-only) | Do not regress; use as test baseline |
| **Hybrid + Rerank** | **Hybrid done / Rerank stub (Cohere)** | **Phase 2 started**: CohereReranker stub in `llmgateway/reranker_cohere.go`; pending wiring in `BuildRetriever` + real precision@k metrics |
| Agentic RAG | **~80% implemented** (E3 ADK router + E5 rag_mode) | E1–E5 complete (see `EINO_RESEARCH_AND_PLAN.md`); pending: rerank wiring, evaluation harness |
| GraphRAG | **Phase 4 delivered** (LLM extraction + embeddings + semantic search + RRF + Cytoscape UI) | See [`GRAPH_MEMORY_PLAN.md`](GRAPH_MEMORY_PLAN.md) Phase 4 (T4.1–T4.7) |

**Conclusion for GratiaMesh:** the architecture that fits the Go monolith + single PostgreSQL best is **Hybrid + Rerank as default**, evolving toward **selective agentic routing** and **lightweight GraphRAG in Postgres** (not full Microsoft GraphRAG) where metrics justify it.

### Eino substrate compatibility (2026-06-25)

Eino plan phase 2 (see [`EINO_RESEARCH_AND_PLAN.md`](EINO_RESEARCH_AND_PLAN.md)) introduces `ChatModelAgent + AgentTool` as the new multi-agent orchestration substrate. Implications for RAG:

- **Pre-injection moves to `adk.ChatModelAgentMiddleware`** (`adk_rag.go`): `BeforeModelRewriteState` rewrites the system prompt with retrieved chunks, same as legacy `supervisor.go` but via middleware (cleaner, test-friendly).
- **`rag_mode` flag** (`agents/rag_mode.go`): per agent, controls whether middleware pre-injects (`always`), never (`tool_only`), or decides heuristically (`auto`).
- **RAG Prometheus metrics** (`metrics/rag.go`): `rag_retrieval_requests_total`, `rag_reranker_requests_total`, `rag_avg_kept_per_run`, `rag_avg_pool_per_run`, `rag_avg_pool_to_kept_ratio`. Exposed on `/metrics`.
- **Feature flag `AGENT_RUNTIME_ADK`** (`agentrun/runner.go`): `false` = legacy SupervisorGraph + manual pre-inject; `true` = Eino ADK + middleware. Default `false` for rollback; opt-in via env var.
- **SSE streaming** (`adk_runner.go` + `agent_run.go`): ADK leaf uses single-frame SSE (partial Bifrost token-by-token; upstream bug pending on tool_call fragment re-assembly). ADK router disables streaming for the same reason.

---

## What the article measures

The author evaluates four dimensions in real production:

1. **Retrieval precision** — are retrieved chunks relevant?
2. **Answer faithfulness** — does the answer stay grounded in context?
3. **Latency under load**
4. **Confident wrong answers** — incorrect answers with a confident tone (critical prod metric)

Reported results (same corpus, same queries):

| Architecture | Precision | Confident wrong answers | Latency | Setup complexity |
|--------------|-----------|----------------------------|----------|-------------------|
| Naive RAG | Low | High | ~800 ms | Low |
| Hybrid + Rerank | High | Low (−60%) | ~1.1 s | Medium |
| Agentic RAG | Very high | Very low | 2–5 s | High |
| GraphRAG | High (relational) | Low | 1.5–4 s | Very high |

Real load distribution: **~70% factual lookups** (Hybrid sufficient), **~30% multi-hop/comparisons** (Agentic or Graph help).

---

## Current GratiaMesh state (baseline)

### Ingestion pipeline

```
Source (files/s3/drive/git/web/rss)
  → Tika extract
  → chunk 800 chars / overlap 100
  → embed via Bifrost
  → gratia.knowledge_chunks + gratia.chunk_embeddings
```

Key files: `internal/knowledgesvc/reindex.go`, `internal/embedding/knowledge.go`, `internal/llmgateway/embedder.go`.

### Runtime retrieval pipeline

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
    J -->|call_agent_*| K[runDelegatedLeaf with own RAG]
```

| Parameter | Current value | Location |
|-----------|--------------|-----------|
| Chunk size / overlap | 800 / 100 (hardcoded) | `knowledgesvc/reindex.go` |
| Top-K retrieval | 10 | `retrieval/eino_adapter.go` |
| RRF candidate pool | 2× top-K per branch | `vectorrepo/repo.go` |
| RRF constant k | 60 | Embedded SQL |
| Lexical | pg_trgm (`%`, `similarity`) + `tsvector` (`plainto_tsquery('simple')`, `ts_rank_cd`) | Two lexical branches fused with vector via RRF; not BM25 |
| Reranker | **Not in default path** | — |
| HNSW index | Settings in `app_settings`, **index not created** | — |
| RAG pre-injection | **Always** when `knowledge_ids` set | `agents/supervisor.go` |

### Agent ↔ knowledge binding

- `agents.knowledge_ids UUID[]` — no join table
- RAG active when the array is non-empty (independent of `agent_type`)
- All linked collections must share the same embedding model (`embedding/resolve.go`)

---

## Architecture 1: Naive RAG

### What the article proposes

Classic retrieve-then-generate: chunk → embed → vector DB → top-k by cosine similarity → prompt the LLM.

```python
# Article pattern (LangChain + Qdrant)
retriever = vectorstore.as_retriever(search_kwargs={"k": 5})
chain = RetrievalQA.from_chain_type(llm=llm, retriever=retriever)
```

**Prod problem:** semantic similarity ≠ relevance. Fails on technical identifiers, acronyms, model numbers, and multi-document questions. Many wrong answers with high confidence.

### What GratiaMesh has

GratiaMesh **never shipped pure Naive RAG**. Since the POC ([`.sisyphus/plans/gratiamesh-v2-go-bifrost-poc-mejorado.md`](../.sisyphus/plans/gratiamesh-v2-go-bifrost-poc-mejorado.md) §D8) the decision was **hybrid mandatory**:

```27:60:gratia-backend/internal/repository/vectorrepo/repo.go
// vector_results (cosine) FULL OUTER JOIN trigram_results FULL OUTER JOIN fts_results → RRF score
```

The Go equivalent of naive (vector-only) flow would be trivial — `ORDER BY embedding <=> $query LIMIT k` — but **it is not the production path**.

### How to implement in Go (if a baseline were needed)

| Component | Implementation |
|------------|----------------|
| Vector-only retriever | New `vectorrepo.SearchSimilarChunks` method (referenced in POC, possible stub) |
| Wiring | `retrieval_mode=vector_only` flag on agent or knowledge collection |
| Complexity | **Low** (1–2 days) |

### Verdict for GratiaMesh

| | |
|---|---|
| **Implement?** | Not as a production path |
| **Use** | Eval baseline (`make test` + golden queries) to measure hybrid delta |
| **Advantage** | Simplicity, minimum latency (~800 ms per article) |
| **Disadvantage** | Worse precision; contradicts decisions already taken in the repo |

---

## Architecture 2: Hybrid RAG + Reranking

### What the article proposes

Three layers:

1. **Dense** (embeddings) + **Sparse** (BM25) in parallel
2. **RRF** to merge rankings
3. **Cross-encoder reranker** on top-20 candidates → final top-5

This is the architecture that **survived production** in the article: −60% confident wrong answers, ~1.1 s latency acceptable.

### What GratiaMesh has today

| Layer | Article | GratiaMesh | Gap |
|------|----------|------------|-----|
| Dense | ✅ | ✅ pgvector cosine | HNSW not applied on index |
| Sparse | BM25 | pg_trgm + PostgreSQL full-text (`tsvector`) | Complementary lexical; not equivalent to BM25 |
| Fusion | RRF | RRF k=60 in one CTE | Hardcoded constants |
| Rerank | Cross-encoder | ❌ | **Main gap** |
| Candidates → final | 20 → 5 | 20 → 10 (2×10) | Enlarge pre-rerank pool |

[`TODO.md`](../PUBLIC_ROADMAP.md) L65–68 explicitly states the goal: *"Hybrid RAG + Reranking"* with ColBERT/cross-encoder as the gold standard.

### How to implement in Go (proposal)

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

#### Option A — API reranker (recommended for GratiaMesh)

Fits Bifrost as multi-provider gateway:

| Provider | API | Integration |
|-----------|-----|-------------|
| Cohere | `/v1/rerank` | New client in `internal/llmgateway/reranker.go` |
| Jina | Rerank API | Same |
| Voyage | Rerank | Same |
| Local | `cross-encoder/ms-marco-MiniLM` | Python sidecar or `onnxruntime-go` — more ops |

**New package:** `internal/retrieval/rerank.go`

```go
type Reranker interface {
    Rerank(ctx context.Context, query string, docs []RerankDoc, topN int) ([]RerankDoc, error)
}

// EinoHybridRetriever.Retrieve:
// 1. SearchHybridChunks(ctx, ..., k=50)  // widen pool
// 2. reranker.Rerank(ctx, query, chunks, topN=10)
```

#### Option B — Native Postgres full-text `tsvector` (not BM25)

Replace or complement trigram with `tsvector` + `ts_rank_cd`:

```sql
-- Migration: search_vector GENERATED column
ALTER TABLE gratia.knowledge_chunks
  ADD COLUMN search_vector tsvector
  GENERATED ALWAYS AS (to_tsvector('simple', content)) STORED;
CREATE INDEX ON gratia.knowledge_chunks USING gin (search_vector);
```

Third branch in the RRF CTE: `vector | trigram | fts`. GratiaMesh uses `ts_rank_cd` with `plainto_tsquery('simple')`; this is native full-text search and must not be described as BM25. Complexity **medium**.

#### Option C — ColBERT / late interaction

Requires storing per-token embeddings — **incompatible** with the current one-vector-per-chunk model. Index redesign. Complexity **very high**. Defer.

### Estimated complexity

| Task | Effort | Priority |
|-------|----------|-----------|
| Widen pool to k=50, rerank to top-10 | 3–5 days | P0 |
| Reranker client + `app_settings` config | 2–3 days | P0 |
| BM25/tsvector (optional) | 3–4 days | P1 |
| HNSW index + tunable `ef_search` | 2 days | P1 |
| precision@k, MRR metrics | 2 days | P1 |

### Verdict for GratiaMesh

| | |
|---|---|
| **Best fit?** | **Yes — recommended default architecture** |
| **Advantages** | Aligned with article + TODO + single PG stack; high impact, low risk |
| **Disadvantages** | +200–400 ms latency; reranker API cost; another failure point (degraded: skip rerank) |
| **Good practices** | Degraded mode: if reranker fails → return RRF top-K; log + metric; do not block chat |

---

## Architecture 3: Agentic RAG

### What the article proposes

Paradigm shift: *"decide how to retrieve → generate → evaluate whether the answer is sufficient → re-retrieve if not"*.

LangGraph components from the article:

- **Query routing** — comparisons → hybrid; listings → dense k=15; default → compression retriever
- **Generate** with context
- **Evaluate** — LLM responde `sufficient` / `insufficient`
- **Loop** up to 3 iterations

Outcome: very high precision on multi-hop; 2–5 s latency; LLM cost × iterations.

### What GratiaMesh has today

| Agentic capability | Status | Detail |
|--------------------|--------|---------|
| Tool `search_knowledge` | ✅ | LLM can re-search with a different query |
| Mandatory pre-injection | ⚠️ | RAG **always** before first Generate |
| ReAct multi-step | ❌ | One tool round; no evaluate→retrieve loop |
| Query routing | ❌ | No intent classifier |
| Self-critique | ❌ | Does not evaluate answer quality |
| Supervisor delegation | ✅ | `call_agent_*` — routing a sub-agentes, no a estrategias RAG |
| eino `compose.Graph` | ❌ | Custom orchestration in `SupervisorGraph` |

```99:117:gratia-backend/internal/agents/supervisor.go
// Pre-injection ALWAYS when Retriever != nil
if g.config.Retriever != nil && retrievalQuery != "" {
    docs, err := g.config.Retriever.Retrieve(ctx, retrievalQuery)
    // → system message "Retrieved context:\n- ..."
}
```

**Diagnosis:** GratiaMesh is **"Hybrid RAG + optional tools"**, not full Agentic RAG. Fixed pre-injection contradicts the agentic principle of deciding *whether* and *how* to retrieve.

### How to implement in Go (proposal)

Respecting the **boundary** (`internal/agents/*` without pgx) and the existing pattern:

#### Phase 1 — On-demand retrieval (quick win)

- Flag on agent: `rag_mode: always | tool_only | auto`
- `always` = current behavior
- `tool_only` = `search_knowledge` only; LLM decides when to search
- `auto` = simple heuristic (query length, keywords `compare|list|all`) without extra LLM

**Files:** `agents_params.go`, `supervisor.go` (gate pre-inject), migration column `rag_mode`.

#### Phase 2 — Evaluate→retrieve loop (Agentic lite)

Extend `SupervisorGraph` or add `AgenticRAGGraph` in `internal/agents/`:

```mermaid
stateDiagram-v2
    [*] --> RouteQuery
    RouteQuery --> Retrieve: strategy selected
    Retrieve --> Generate
    Generate --> Evaluate
    Evaluate --> Retrieve: insufficient AND iterations lt 3
    Evaluate --> [*]: sufficient OR max iterations
```

Implementation without LangGraph — fits eino or manual Go loop:

```go
// internal/agents/agentic_rag.go (new)
type AgenticRAGConfig struct {
    Retriever   retrieval.Retriever  // interface, no concrete
    ChatModel   model.ChatModel
    MaxIters    int  // default 3
    RouteFn     func(query string) RetrieveStrategy
}
```

**Cost:** +1–2 LLM calls per complex query (evaluate + possible re-retrieve).

#### Phase 3 — Multi-tool routing (aligned with TODO.md L72)

Route to different tools by intent:

| Question type | GratiaMesh tool |
|---------------|------------------------|
| Fact lookup | Hybrid + Rerank (default) |
| Comparison / multi-hop | Agentic loop |
| Relational (Q3 sales) | `datasources` probe + Text-to-SQL (future) |
| Infrastructure / relations | Graph traverse ([`GRAPH_MEMORY_PLAN.md`](GRAPH_MEMORY_PLAN.md)) |
| Long structured PDF | Vectorless / page-tree (future, TODO L62) |

### Estimated complexity

| Phase | Effort | When |
|------|----------|--------|
| rag_mode tool_only | 2–3 days | After reranker |
| Evaluate loop (3 iter max) | 1–2 weeks | If metrics require it |
| Routing multi-tool | 2–3 weeks | With Graph + SQL RAG |

### Verdict for GratiaMesh

| | |
|---|---|
| **Best fit?** | **Complement**, not hybrid replacement |
| **Advantages** | Better on ~30% complex queries; fits existing supervisor/chain |
| **Disadvantages** | Variable latency; token cost; hard to reason about in SLAs |
| **Good practices (article + Gratia)** | Hybrid default; Agentic only with complexity signals; instrument iterations and abort early |

---

## Architecture 4: GraphRAG

### What the article proposes

Supplements or replaces vector DB with a **knowledge graph**. Microsoft GraphRAG adds:

- Entity and relation extraction
- Hierarchical **community summaries**
- **Local search** (neighbor entities, fast)
- **Global search** (corpus-wide themes, slow)

Better on relational and global multi-hop questions; worse on simple lookups; **high indexing cost** on frequently changing corpora.

### What GratiaMesh has today

**Code: 0%.** Detailed plan in [`GRAPH_MEMORY_PLAN.md`](GRAPH_MEMORY_PLAN.md):

- `source_type='graph'` on `gratia.knowledge`
- Nodes/edges in PostgreSQL (`knowledge_graph_nodes`, `knowledge_graph_edges`)
- Traversal with **`WITH RECURSIVE`** (no Neo4j) — alternative article cited in prior discussion
- Tools: `search_graph_nodes`, `traverse_graph`, `mutate_graph` (async)
- Shared multi-agent writes via `GraphMutationJob` queue

[`TODO.md`](../PUBLIC_ROADMAP.md) L63 mentions Neo4j/FalkorDB; the agreed plan **rejects** a second datastore to stay aligned with "single PostgreSQL".

### Diferencia: Microsoft GraphRAG vs plan GratiaMesh

| Aspect | Microsoft GraphRAG | GratiaMesh plan |
|---------|-------------------|-----------------|
| Storage | Graph + external vector | PostgreSQL property graph |
| Indexing | LLM extract + community detection | Manual + agent writes + future bulk extract |
| Global queries | Map-reduce sobre summaries | Not planned phases 1–3 |
| Update cost | Rebuild communities | Incremental (nodes/edges + async mutations) |
| Complejidad | Very high | Medium-high |

The GratiaMesh plan is **pragmatic GraphRAG** — closer to the article's *local search* than the full Microsoft pipeline.

### How to implement in Go

Follow [`GRAPH_MEMORY_PLAN.md`](GRAPH_MEMORY_PLAN.md) phases T1–T4:

1. `internal/repository/graphrepo/` — recursive CTEs (pure pgx)
2. Partition `knowledge_ids` → vector vs graph in `agentrun`
3. Tools sync + async write
4. (Future) Entity extraction from documents → batch job

Integration with agentic routing (TODO L72):

```
"How does API X connect to auth Y?" → traverse_graph(from=X, rel=USES, depth=3)
```

### Estimated complexity

| Phase | Effort | ROI |
|------|----------|-----|
| GRAPH_MEMORY_PLAN Phase 1–2 | 2–3 weeks | Medium — only if relational use cases exist |
| Community summaries (MS style) | 4–6 weeks | Low except legal/research domains |
| Hybrid graph+vector embeddings (plan Phase 4) | 2 weeks | High long term |

### Verdict for GratiaMesh

| | |
|---|---|
| **Best fit?** | **Yes, but scoped** — complement for relations, not default |
| **Advantages** | Same PG; shared multi-agent memory; CTEs without Neo4j |
| **Disadvantages** | Does not replace document RAG; manual initial indexing; no MS global search |
| **When to use** | Infra, ontologies, CRM relations, stable data ([`KNOWLEDGE_SOURCES_PLAN.md`](KNOWLEDGE_SOURCES_PLAN.md) stable corpora) |

---

## Comparative matrix: article vs GratiaMesh vs proposal

| Dimension | Naive | Hybrid+Rerank | Agentic | GraphRAG |
|-----------|-------|---------------|---------|----------|
| **GratiaMesh status** | Surpassed | 70% (rerank pending) | 40% | 0% (plan) |
| **Go+PG monolith fit** | High | **Very high** | High | High (PG plan) |
| **Implementation complexity** | Low | **Medium** | High | Medium-high |
| **Expected latency** | ~800 ms | ~1–1.5 s | 2–5 s | 1–3 s |
| **Ops / extra infra** | None | API rerank | None | None (vs Neo4j) |
| **Best for** | Demos | **General prod (70%)** | Multi-hop (30%) | Stable relations |
| **GratiaMesh priority** | — | **P0** | P1 | P2 |

---

## Roadmap recommendation for GratiaMesh

Aligned with the article, [`TODO.md`](../PUBLIC_ROADMAP.md), and [`GRAPH_MEMORY_PLAN.md`](GRAPH_MEMORY_PLAN.md):

```mermaid
flowchart TD
    subgraph P0 [P0 — Default prod]
        H[Current hybrid pgvector+trgm+RRF]
        R[+ Reranker API top50→10]
        M[Retrieval + faithfulness metrics]
    end
    subgraph P1 [P1 — Selective agentic]
        T[rag_mode tool_only / auto]
        E[Evaluate loop opt-in max 3]
        RT[Simple heuristic routing]
    end
    subgraph P2 [P2 — Graph complement]
        G[GRAPH_MEMORY_PLAN Phase 1-2]
        GR[traverse_graph in routing]
    end
    subgraph P3 [P3 — Metrics-driven only]
        B[BM25 tsvector third branch]
        C[Community summaries]
        S[Text-to-SQL datasources]
    end
    H --> R --> M
    M --> T
    T --> G
    G --> B
```

### P0 — Close Hybrid + Rerank (2 weeks)

- [ ] Reranker client in `internal/llmgateway/reranker.go`
- [ ] Pool k=50 → rerank top-10 in `EinoHybridRetriever.Retrieve`
- [ ] Config: `app_settings.rerank_enabled`, `rerank_model`, `rerank_top_n`
- [ ] Degraded mode without reranker
- [ ] Golden set eval: precision@5, "confident wrong" rate (manual or LLM-judge)

### P1 — Selective agentic (2–3 weeks)

- [ ] `agents.rag_mode`: `always | tool_only | auto`
- [ ] Disable pre-inject in `tool_only`
- [ ] Per-agent opt-in evaluate→retrieve loop (`agentic_rag_enabled`)
- [ ] Metrics: `rag_iterations`, `rag_route_strategy`

### P2 — Pragmatic GraphRAG (see GRAPH_MEMORY_PLAN)

- [x] Graph plan phases T1–T2 (MVP: `source_type=graph`, tools, async worker, admin UI)
- [ ] Integrate `traverse_graph` into selective agentic routing (P1)
- [x] Metrics on `/metrics`: `graph_mutations_applied_total`, `graph_mutations_failed_total`, `graph_traversal_duration_seconds`
- [ ] Do not implement full Microsoft GraphRAG unless explicitly required

### P3 — On-demand extensions

- [x] / 🟡 **tsvector 3rd RRF branch** — plan ready, **next executable task:** [`PLAN_TSVECTOR_RRF.md`](PLAN_TSVECTOR_RRF.md) (before roadmap #1)
- [ ] HNSW index real + tuning
- [ ] Text-to-SQL via `datasources` (TODO L70)
- [ ] Vectorless RAG for long PDFs (TODO L62)
- [ ] Chunk metadata + exact filter (wave after tsvector; see 2026-08 analysis)

---

## Good practices (article + GratiaMesh)

### 1. Instrument everything

The article insists: without metrics there is no improvement. GratiaMesh has opt-in OTel/Prometheus ([`docs/OPERATIONS.md`](OPERATIONS.md)) but **lacks RAG-specific metrics**:

| Metric | Type | Use |
|---------|------|-----|
| `rag_retrieval_duration_seconds` | Histogram | Latency per stage (embed, search, rerank) |
| `rag_chunks_returned` | Gauge | Empty retrieval? |
| `rag_rerank_skipped_total` | Counter | Degraded mode |
| `rag_agentic_iterations` | Histogram | Agentic cost |
| `rag_user_feedback` | Event | Thumbs up/down in chat UI |

### 2. Evaluate with real queries

Not synthetic benchmarks only. Capture queries from `/chat` (anonymized) → golden set in `gratia-backend/internal/retrieval/eval_test.go`.

### 3. Start simple, add complexity only with data

Article order validated for GratiaMesh:

1. Verify chunking + embedding on simple queries
2. Add reranker (highest ROI)
3. Agentic only if reranker insufficient on complex cohort
4. Graph only for confirmed relational domains

### 4. Coherent degraded modes

Pattern already used in ingest (`degraded` without embeddings → trigram only):

| Failure | Behavior |
|-------|----------------|
| Bifrost embed down | 503 on agent with knowledge (current) |
| Reranker down | Skip rerank, use RRF top-K |
| Graph traverse timeout | Partial answer + log |
| Agentic max iters | Respond best-effort + disclaimer |

### 5. Do not break the Go boundary

- Recursive SQL → `graphrepo/`, `vectorrepo/` (pgx)
- RAG orchestration → `internal/retrieval/`, `internal/agentrun/`
- Agents → interfaces (`retriever.Retriever`, `memory.Store`) without importing `db`

---

## Conclusion

The article and GratiaMesh state converge on the same lesson: **Hybrid + Rerank is the production default**. GratiaMesh already has the hard part (hybrid + RRF in one PostgreSQL CTE, ingest pipeline, multi-agent wiring); the **next highest-impact step is the reranker**, not jumping to Agentic or GraphRAG.

Optimal strategy for the Go monolith:

1. **Default:** Hybrid + Rerank (P0)
2. **~30% complex queries:** Agentic opt-in with on-demand retrieval (P1)
3. **Stable relational domains:** Graph in PostgreSQL per [`GRAPH_MEMORY_PLAN.md`](GRAPH_MEMORY_PLAN.md) (P2)
4. **Naive RAG:** evaluation baseline only, not prod

This progression respects single PostgreSQL, Bifrost as gateway, the `background_jobs` queue for async graph writes, and avoids Neo4j or full Microsoft GraphRAG operational complexity until metrics demand it.

---

## Internal references

| Document | Relevance |
|-----------|------------|
| [`GRAPH_MEMORY_PLAN.md`](GRAPH_MEMORY_PLAN.md) | GraphRAG in PG, tools, async queue |
| [`MARKDOWN_MEMORY_EVALUATION.md`](MARKDOWN_MEMORY_EVALUATION.md) | Agent memory via Markdown/links (no RAG): No-Go as substitute; optional spike on graph |
| [`KNOWLEDGE_SOURCES_PLAN.md`](KNOWLEDGE_SOURCES_PLAN.md) | Sources, ingest, sync |
| [`TODO.md`](../PUBLIC_ROADMAP.md) L61–72 | Explicit team RAG backlog |
| [`ARCHITECTURE.md`](../ARCHITECTURE.md) §T11 | Hybrid RRF (partially stale doc) |
| [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) | L4 Knowledge, single PG |
| [`EINO_RESEARCH_AND_PLAN.md`](EINO_RESEARCH_AND_PLAN.md) | Eino plan + ADK + RAG middleware (E1–E5 + D) |
| `gratia-backend/internal/repository/vectorrepo/repo.go` | Current RRF implementation |
| `gratia-backend/internal/agents/rag_mode.go` | `rag_mode` flag (always/tool_only/auto) |
| `gratia-backend/internal/agentrun/adk_rag.go` | ADK RAG middleware (replaces manual pre-inject) |
| `gratia-backend/internal/llmgateway/reranker_cohere.go` | Cohere reranker stub (Phase 2) |
| `gratia-backend/internal/metrics/rag.go` | RAG Prometheus metrics (Phase 2) |

## External reference

- [I Tested 4 RAG Architectures. One Survived Production.](https://blog.stackademic.com/i-tested-4-rag-architectures-one-survived-production-42e60a000dc4) — Stackademic, May 2026
- [Graph Queries with Recursive CTEs — You Don't Need Neo4j](https://www.crunchydata.com/blog/recursive-ctes-for-graph-queries) — PG alternative for lightweight GraphRAG
