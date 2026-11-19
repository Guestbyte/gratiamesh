# Evaluation: agent memory in Markdown (without RAG)

> **Status:** scoped product (Wiki + M2 + RO + UI KPIs); M2 impact documented.  
> **Date:** 2026-07-20.  
> **Source:** [The Road to Unlimited Agent Memory — No RAG, No Papers, Just Markdown](https://medium.com/@andrew_zhu/the-road-to-unlimited-agent-memory-no-rag-no-papers-just-markdown) (Andrew Zhu, 2026-07-12).  
> **Related:** [`GRAPH_MEMORY_PLAN.md`](GRAPH_MEMORY_PLAN.md), [`KNOWLEDGE_SOURCES_PLAN.md`](KNOWLEDGE_SOURCES_PLAN.md), [`RAG_ARCHITECTURES_ANALYSIS.md`](RAG_ARCHITECTURES_ANALYSIS.md), [`TODO.md`](../PUBLIC_ROADMAP.md) § Research.

---

## TL;DR — Recommendation

| Question | Answer |
|----------|--------|
| Type name? | **`source_type=wiki`** (UI: “Wiki”). Page format is Markdown; “wiki” describes the product. |
| How is it built? | **M2:** an LLM job **compiles** sources → `index.md` + `topics/*.md` (+ links), analogous to “compiling” vectors, but the artifact is a navigable wiki. |
| Does the agent write? | **No.** Read-only only (`list_index`, `read_page`, follow links). |
| Graph? | **No.** No nodes; collection independent of `graph`. |
| Replaces RAG? | **No** as default; another retrieval mode (browse wiki vs RRF). |
| Does admin see the wiki? | **Yes (MVP):** KPIs + open `.md` read-only (§1.4). |
| Prompt / Tika? | **Yes:** dedicated compile prompt (default + override); **Tika** to extract text (bypass `.md`/`.txt`) — §1.5. |
| Implement now? | **Not yet** — plan when prioritized; M2 impact is `XL` (see §1.2). |

**Decisions (Fernando, 2026-07-20):** pure MD in storage · type **Wiki** · **M2** · agent read-only · no graph · **admin UI KPIs + RO browser**.

**MVP Wiki M2 estimate:** Complexity `XL` / ~1.5–2.5k LOC / risk `high` / jobs LLM + storage + tools + partition + **UI KPIs/browser** + reindex/idempotency.

---

### The “Ms” (ingest only)

| Mode | In one sentence | Status |
|------|-----------------|--------|
| **M1 — mirror** | 1 doc → 1 `.md` | Cheaper alternative; not chosen |
| **M2 — synthesize** | LLM organizes topics + links | **Chosen** |
| **M3 — hybrid** | M1/M2 + human post-hoc editing | Useful complement (admin edits wiki) |

```text
  SOURCES                    COMPILATION              RUNTIME
  ───────                    ───────────              ───────
  PDF/MD/… ──► Tika ──► LLM Job (M2) ──► wiki .md     agent ──► RO tools
                              │              + index
                              └─ (similar in role to
                                 embed→vectors, but
                                 the index is the wiki)
```

---

## 1.2 M2 impact (and vector analogy)

### The “like a vector” analogy — yes, at product level

| | Vector pipeline (RAG) | Wiki M2 pipeline |
|--|-------------------------|------------------|
| Input | Source documents | Same |
| Compilation | Embed → `chunk_embeddings` | LLM → `.md` pages + `index.md` |
| Artifact | Vectors (opaque, similarity) | Wiki (readable, link navigation) |
| Runtime | RRF / cosine | Tools: list index, read page, follow link |
| **Recompile on “model” change** | Re-embed everything **mandatory** | Recompile **optional**; old wiki stays readable (§1.3) |
| Source of truth | Still the original doc | Same — wiki is **derived** |

So M2 **does not** avoid the cost of “indexing with a model”; it **changes form**. You move from embedding tokens to **generation** tokens (usually more expensive per document) and the result is inspectable.

### Concrete impacts

| Dimension | M2 impact | Notes |
|-----------|------------|-------|
| **Cost $ / tokens** | **High** at index time | Generate/rewrite N topics per ingest or reindex. Worse than embed if the LLM is frontier. Mitigate: dedicated cheap model (`wiki_llm_id`), batch, page limits. |
| **Index latency** | Minutes, async | Like graph extract / reindex; UI “indexing…” + job status. |
| **Incremental** | **Hard** | New doc: merge into existing topics or regenerate all? Full regenerate = stable but expensive. Incremental merge = cheap but drift/duplicates. Key design decision. |
| **Idempotency / drift** | **High risk** | Two M2 runs on the same corpus can produce different slugs/topics → breaks bookmarks and citations. Mitigate: stable slugs per canonical topic, or wiki versioning (`wiki_generation`). |
| **Quality / hallucination** | **Medium–high** | LLM may merge poorly, invent facts, or omit detail. Mitigate: cite `source_uri` on each page; keep Tika extract linked; reindex + diff in UI. |
| **Detail loss** | Real | Summary ≠ full document. For compliance/literal quotes, RAG or source attachment remains better. |
| **Overlap with graph extract** | **High conceptually** | `textgraphsvc` already does “LLM organizes knowledge” → nodes/edges. Wiki M2 does the same → MD files. **Do not share tables**; can share patterns (job, prompt schema, Bifrost, metrics). Avoid two divergent extractors without reusing prompts/helpers. |
| **Operations** | Reindex on prompt/LLM change | Same as changing `embedding_llm_id`; need `RecompileWikiJob` + policy “who wins” if admin hand-edited (M3). |
| **Corpus scale** | Best at **tens–hundreds** of sources | Thousands of docs → huge index or overly generic topics. For massive UC-01, Hybrid RAG stays default. |
| **Agent runtime** | More tool rounds | list → read → maybe follow = more latency/tokens at **query time** vs one RRF retrieve. Trade-off: full page context, no broken chunk. |
| **Security** | Lower than write | Read-only reduces M10-style injection write; prompt injection risk remains in **source content** the LLM copies into the wiki. |
| **Engineering complexity** | `XL` | Migration, materialize, LLM compile, storage layout, catalog, partition, tools, UI, reindex, quality tests. |

### What M2 does not “fix” vs the article

The article sells “no RAG / no embeddings”. M2 **avoids vectors in retrieval**, but **introduces** an LLM at index time. The real advantage is **inspectability**, **whole pages**, and — above all — **decoupling at query time** (see §1.3), not “free and immutable”.

### 1.3 Model coupling: Wiki vs embeddings

| | Embeddings (RAG) | Wiki M2 |
|--|------------------|---------|
| Need same model to **search**? | **Yes.** Query and chunks must live in the same space. Mixing models = noise. | **No.** The agent only **reads Markdown**. Any chat LLM works. |
| Changing index model “breaks” what is indexed? | **Yes, immediately** if you do not re-embed everything (or if you mix old/new vectors). | **No.** Written wiki remains valid text. No semantic space to invalidate. |
| Recompile when changing `wiki_llm_id`? | N/A (re-embed mandatory) | **Optional.** Recompile = *different* wiki (topics/slugs may move), not a “corrupt” index. |
| Breaks operational process? | Mass re-embed = hard downtime/cost | Compiler LLM change **without** recompile = zero retrieval impact. With recompile = cost + possible structure drift (bookmarks to paths). |

```text
  VECTORS                         WIKI
  ────────                         ────
  embed_model_A → vectors_A        wiki_llm_A → topics/*.md
  embed_model_B → (incompatible)   wiki_llm_B → (optional recompile)
  query must use same model        query: any LLM reads the .md
```

**Conclusion:** you are not tied to a single LLM in the embedding sense. Coupling is only in the **compile** phase (wiki quality/style). The published artifact is **portable** across runtime models.

Product implications:

1. **`wiki_llm_id`** per collection (compiler), independent of agent LLM; changing it does not invalidate existing wiki (§1.3).
2. UI: soft warning on compiler change — “Recompile recommended…” — not a hard error.
3. **Attached sources** on each topic (`source_uri`).
4. **Rebuild v1:** full recompile on demand; incremental = phase 2.
5. **`wiki_revision`** for current revision.
6. **Optional M3:** admin edit with `user_edited`.
7. **Do not** mix `knowledge_graph_*` tables; reuse job/`textgraphsvc` patterns.
8. **Admin UI KPIs + RO browser** (§1.4).
9. **Compile prompt + Tika** (§1.5).

### 1.4 Admin UI — KPIs and files (product requirement)

Wiki’s value vs vectors is that admin **sees and understands** the index. Collection detail UI (`/knowledge`, Wiki-style panel) must expose metrics and page reading **in MVP**, not as nice-to-have.

#### KPIs (last compile + cumulative)

| KPI | Description | Suggested persistence |
|-----|-------------|------------------------|
| **Compile status** | `idle` / `compiling` / `ready` / `failed` (+ error) | columns or job status |
| **Wiki revision** | current id/generation | `wiki_revision` |
| **Pages generated** | count of `topics/*.md` (+ whether `index.md` counted separately) | catalog `COUNT` / `wiki_page_count` |
| **Total size** | bytes in SeaweedFS (pages + index sum) | `wiki_total_bytes` on job close |
| **Ingested sources** | doc/source count that fed compile | job input count |
| **Ingest/compile tokens** | prompt + completion (and total) of `CompileWikiJob` | `wiki_prompt_tokens`, `wiki_completion_tokens` (last run); optional history |
| **Estimated cost** | optional if 1k price in LLM config | derived or `wiki_cost_usd` |
| **Generation duration** | compile wall time | `wiki_last_compile_duration_ms` + `wiki_last_compiled_at` |
| **Compiler LLM** | name/`wiki_llm_id` used in last run | metrics snapshot |
| **Agent reads** | optional: sum catalog `retrieved_count` | aggregate |

Show in detail header (badges/stats row), aligned with current `detail-doc-count` / status pattern in `knowledge.astro`.

#### File browser (read-only)

| Capability | Notes |
|------------|--------|
| Tree / table list | `index.md` + `topics/*` (path, title, size, updated_at) |
| Open page | Markdown viewer **read-only** (rendered preview + raw source toggle) |
| Download | Optional MVP: download single `.md` |
| List search | Filter by title/path |
| Link to sources | From frontmatter/`## Sources` → origin docs if they exist |
| No edit in MVP | Write/M3 = later phase; UI offers no save |

Minimal API (admin auth):

- `GET /api/v1/knowledge/{id}/wiki/stats` — KPIs
- `GET /api/v1/knowledge/{id}/wiki/pages` — catalog list
- `GET /api/v1/knowledge/{id}/wiki/pages/{path}` — RO content (or by page id)

`CompileWikiJob` **must** write these counters on finish (success or partial failure), not compute them only in the frontend by listing S3.

### 1.5 Compile prompt and Tika

#### Is there a specific prompt?

**Yes.** M2 is not “upload PDF to chat”: there is a **compilation prompt** (`CompileWiki`) that instructs the LLM to produce wiki structure (e.g. JSON/schema → `index` + list of `{path, title, body_markdown, sources[], related[]}`), not unconstrained prose.

| Piece | Behavior |
|-------|----------|
| **Default** | System/template prompt embedded in code (`wikisvc` / similar), versioned with product |
| **Override** | `wiki_prompt_template` (or in `wiki_config` JSONB), admin-editable — same pattern as graph `extraction_prompt_template` |
| **Validation** | Reuse `ValidateUserPrompt` ideas (size, anti-injection); override goes as user/content part when possible, not as system root |
| **Test/preview** | `POST .../wiki/compile-config/test` with sample text → page preview (like graph extraction-config/test) |
| **Output** | Strict schema (JSON) validated in Go before writing SeaweedFS; on failure → job `failed` / retry |
| **Context** | Collection name, source list (`source_uri`, title) + **extracted text** (possibly chunked for context limits) |

The **agent runtime** prompt (chat) is separate: only `list_wiki_index` / `read_wiki_page` tools. It does not reuse the compile prompt.

#### Must it go through Tika?

**Yes, in the general case** — same criterion as current document ingest (`knowledgesvc` + `extraction.TikaClient`).

```text
  upload/sync ──► SeaweedFS (original blob)
                      │
                      ▼
                   Tika extract ──► plain text (extracted_text)
                      │
                      ▼
               CompileWikiJob + prompt ──► topics/*.md + index.md
```

| Input | Tika? | Notes |
|-------|--------|--------|
| PDF, DOCX, HTML, OCR images, etc. | **Yes** | No text = no useful M2 |
| `.md` / `.txt` / `text/plain` / `text/markdown` | **Optional bypass** | Read bytes as UTF-8; Tika remains fallback if decode fails |
| Text sources already (e.g. paste API) | No | Straight to compile |

**Important:** Tika **does not** replace the LLM. It only produces text. The LLM **organizes** that text into a wiki. RAG chunk→embed pipeline is not required on Wiki hot path (unless hybrid is offered later).

**Context limit:** if extracted corpus exceeds `wiki_llm` window, job must **partition** (map-reduce: compile per source batch → merge topics, or outline first then fill). Part of M2 `XL` cost; document in implementation plan.

---

## 1. What the article proposes

Core idea: long-term agent memory **does not need vectors**. Linked Markdown files are enough:

```
memory/
├── index.md              ← unified index (topics, dates, retrieved, rank)
└── topics/
    ├── your_agent.md
    ├── user_preferences.md
    └── gpu_benchmarks.md
```

Flow:

1. The agent **creates/updates** an `.md` with content to remember.
2. Adds references in the **index** and in the source file.
3. When remembering: read `index.md`, sort by rank (retrievals + recency), load top-N and **follow links** between topics.

RAG criticisms the author highlights:

| RAG problem | Article claim |
|-------------|---------------|
| Chunking | Cuts information mid-way; “acceptable” ~60% useful retrievals |
| Embedding model change | Re-embed **entire** corpus; incompatible semantic space |
| Opacity | Vector DB not inspectable; Markdown is |

Proposed ranking: more retrievals → higher rank; recency boost; no cosine similarity.

### 1.1 GratiaMesh product variant (agreed)

**Closed (2026-07-20):**

| Decision | Value |
|----------|-------|
| Type | New **`source_type=wiki`** (UI label “Wiki”; pages in Markdown) |
| Compilation | **M2** — LLM job organizes topics + index + links |
| Storage | SeaweedFS: `index.md` + `topics/*.md` |
| Graph | **No** |
| Agent | **Read-only only** |
| Retrieval | Tools on index + pages; **no** chunks/embeddings on hot path |

```mermaid
flowchart LR
  Src["Upload / sync"] --> Store["SeaweedFS original"]
  Store --> Tika["Tika extract (or bypass .md/.txt)"]
  Tika --> Job["CompileWikiJob + M2 prompt"]
  Job --> S3["SeaweedFS: index.md + topics/*.md"]
  Job --> Cat["PG: page catalog + revision + KPIs"]
  Agent["Agent knowledge_ids"] --> Tools["list_wiki_index / read_wiki_page"]
  Tools --> Cat
  Tools --> S3
```

| Piece | Behavior |
|-------|----------|
| **Collection** | `source_type=wiki`; optional `wiki_llm_id`; in `agents.knowledge_ids` |
| **Ingest** | Sources → Tika → **CompileWiki** (M2) → writes `.md` + catalog |
| **Catalog** | PG: path, title, rank counters, storage_key, wiki_revision |
| **Retrieval** | Partition outside `BuildRetriever`; RO tools in `BuildToolset` |
| **Agent write** | Disabled |

Why **Wiki** and not “Markdown”? Markdown is the page **format**; Wiki is the **knowledge mode** (compiled index + linked topics). In CHECK/API: `wiki`. In UI: “Wiki”.

---

## 2. GratiaMesh state (memory / knowledge maps)

GratiaMesh already has **three distinct layers** the article mixes under “agent memory”:

| Layer | What exists today | Is it the article’s memory? |
|------|---------------------|----------------------------|
| **Session memory** | `internal/agents/memory` → `PostgresMessageStore` (chat history) | No — short term, turns |
| **Document RAG** | `source_type` ∈ `files\|s3\|drive\|git\|web\|rss\|microsoft365` → Tika → chunk → embed → RRF | No — **external** indexed knowledge; read-dominated |
| **Graph memory** | `source_type=graph` → nodes/edges in PG; tools `search_graph_nodes`, `traverse_graph`, `mutate_graph` | **Close relative** — linked knowledge, agent writes, no Tika/chunk in MVP |

Also:

- **Git knowledge** can already ingest a Markdown repo (Obsidian/GitBook wiki) **via RAG** (yes chunk/embed).
- **Skills** in presets are static instruction `.md`, not mutable memory.
- **Phase 4 graph** added optional node embeddings → “re-embed tax” the article criticizes returns, but **only on semantic graph**, not basic tool-driven reads.

```mermaid
flowchart TB
  subgraph short["Short term"]
    SM[PostgresMessageStore]
  end
  subgraph long["Long term / knowledge"]
    RAG[Hybrid document RAG]
    GR[Graph memory PG]
    MD["Markdown wiki (article proposal)"]
  end
  Agent --> SM
  Agent -->|pre-inject + search_knowledge| RAG
  Agent -->|tools sync/async| GR
  Agent -.->|tools read/write index| MD
  MD -.->|strong overlap| GR
```

---

## 3. Comparison with existing and planned types

### 3.1 Matrix

| Dimension | Document RAG | Graph (`graph`) | Git → RAG | Markdown wiki (article) |
|-----------|--------------|-----------------|-----------|---------------------------|
| Unit | Chunk + embedding | Node / edge | File → chunks | Full `.md` page |
| Links | Implicit (similarity) | Explicit (`edges`) | Path / commit | Markdown links |
| Agent write | No (external ingest) | Yes (`mutate_graph`) | No (sync pull) | Yes (create/edit pages) |
| Human inspection | Partial (docs UI) | Cytoscape UI + JSON props | Git repo | Any editor |
| Corpus scale | Thousands–tens of thousands docs | Hundreds–thousands nodes | Same as RAG | Tens–hundreds topics (then degrades) |
| Re-embed on model change | Yes (all) | Optional Phase 4 | Yes | No |
| Chunking | Yes | No (MVP) | Yes | No |
| Multi-hop | Weak | Strong (BFS/CTE) | Weak | Medium (follow links) |
| UC-01 enterprise fit | **Core** | Relational complement | File-like source | Preferences / agent scratchpad |
| Implemented | ✅ | ✅ Phases 1–4 | ✅ | ❌ |

### 3.2 Article criticisms vs GratiaMesh reality

| Criticism | In GratiaMesh | Mitigation already planned |
|---------|---------------|---------------------------|
| Chunking breaks context | Real (800/100 hardcoded) | `PLAN_RETRIEVAL_TESTING_TOOL`, parent-child chunking in backlog |
| Re-embed on model change | Real (`embedding_llm_id` per collection; reindex) | Reindex job; graph has `ReembedGraphEntitiesJob` |
| RAG “always” | No — graph is tool-only; `rag_mode` (`always`/`tool_only`/`auto`) | Vector vs graph partition exists |
| Opacity | Chunks in PG + UI; not total “black box” | Citations / retrieval testing P1 |

Conclusion: criticisms are **valid for document corpora**, but GratiaMesh already offers an escape hatch (**graph**) without abandoning RAG where it helps (UC-01).

### 3.3 Overlap with Graph Memory

The article is, in practice, a **document graph** with:

| Article | Graph equivalent |
|----------|-------------------|
| Topic file | Node + `properties.body` (Markdown) |
| Related Memories links | Edges `rel_type=related` |
| `index.md` table | Materialized view / query `ORDER BY retrieved_count, updated_at` |
| Rank | Column or formula in `graph_config` |
| Agent writes | `mutate_graph` (already async + audit) |

**Real gap today:** graph nodes are `name` + `properties` JSONB; no “Markdown page” UX, no rank-first index, no prose-oriented `read_page` / `upsert_page` tools. Mutation is structured graph, not wiki.

### 3.4 Planned sources (do not confuse)

From [`KNOWLEDGE_SOURCES_PLAN.md`](KNOWLEDGE_SOURCES_PLAN.md): Confluence, Notion, SMB, SQL retrievers, etc. are **external ingest → RAG**, not agent-writable memory. `md_wiki` **does not** replace those connectors.

---

## 4. Implementation options in GratiaMesh

### Chosen option — `source_type=wiki` (M2, read-only)

1. Migration: CHECK `wiki` + `knowledge_wiki_pages` table + `wiki_llm_id`, `wiki_revision`.
2. `CompileWikiJob`: source text → LLM → writes `topics/*.md` + `index.md` in SeaweedFS + catalog.
3. Partition + RO tools: `list_wiki_index`, `read_wiki_page`.
4. Admin UI: “Wiki” wizard, KPI panel (§1.4), **read-only** file browser, compile status; no “agent write”.
5. Full recompile in v1; optional M3 (admin edit) in phase 2.

Complexity: `XL` / risk `high` — see §1.2.

### Option B (graph topic pages) — discarded

### Options C (git→RAG) / D (skill) — not applicable

---

## 5. Product decision

### Agreed

1. **`source_type=wiki`**, Markdown pages in object storage.
2. **M2** compilation (LLM), role analogous to indexing vectors but artifact = wiki.
3. Agent **read-only only**; no graph nodes.
4. Does not replace Document RAG.
5. **Admin UI:** compile KPIs + open files RO (§1.4).
6. Dedicated **compile prompt** + **Tika** on non-text source ingest (§1.5).

### Pending implementation (not product)

- Detailed technical plan (`PLAN_WIKI_KNOWLEDGE.md` or section in this doc) when prioritized.
- Incremental vs full rebuild policy; default `wiki_llm_id` model.

### No-Go

- Write tools for the agent.
- Mix graph tables.
- Use Wiki as default on massive UC-01 corpora (keep Hybrid RAG).

---

## 6. Triggers to promote to P1 / implementation

| Target | Trigger |
|---------|-----------|
| **Plan + MVP Wiki M2** | Product priority / pilot with small–medium corpus where readable wiki beats RRF |
| **M3 UI edit** | Admins need to edit topics without full recompile |
| **Incremental compile** | Full-rebuild cost unacceptable |

Current state: research + closed decisions; **ready to plan** when it leaves “low priority”.

---

## 7. Risks and anti-patterns

| Risk | Mitigation |
|--------|------------|
| Huge index in one tool result | Paginate `list_markdown_index` (top by rank + optional query) |
| Scale > ~200 pages without search | ILIKE/`pg_trgm` on catalog **without** embeddings |
| List S3 on every tool call | PG catalog mandatory; S3 = blob store |
| Confuse with graph / session memory | Distinct `source_type`; UI docs |
| Expect article “map” with M1 only | Document that rich Related links = M2 or M3 editing |

---

## 8. MVP checklist (`wiki`, M2, read-only)

- [ ] Implementation plan (prompts, full recompile, `wiki_llm_id`, S3 layout, job metrics, map-reduce if short context)
- [ ] Migration `source_type=wiki` + pages table + revision + KPI columns (§1.4)
- [ ] Default prompt + `wiki_prompt_template` + validation + preview test (§1.5)
- [ ] Extraction: Tika (reuse `knowledgesvc`) + text/Markdown bypass
- [ ] `CompileWikiJob` + persist tokens/duration/bytes/page_count on close
- [ ] API `wiki/stats`, `wiki/pages`, `wiki/pages/{path}` (RO)
- [ ] Partition + agent RO tools; no embeddings on hot path
- [ ] Wiki wizard UI + KPI panel + RO MD browser/viewer + compile prompt editor
- [ ] Tests (LLM fixture + stats) + 1 E2E; cite `source_uri` on pages
- [ ] Update `KNOWLEDGE_SOURCES_PLAN.md` catalog

---

## 9. Internal references

| Doc | Use |
|-----|-----|
| [`GRAPH_MEMORY_PLAN.md`](GRAPH_MEMORY_PLAN.md) / `textgraphsvc` | LLM organization job pattern (reuse ideas, **not** tables) |
| [`KNOWLEDGE_SOURCES_PLAN.md`](KNOWLEDGE_SOURCES_PLAN.md) | `source_type` catalog |
| [`RAG_ARCHITECTURES_ANALYSIS.md`](RAG_ARCHITECTURES_ANALYSIS.md) | Hybrid RRF default for documents |
| [`PLAN_AGENTIC_RAG.md`](PLAN_AGENTIC_RAG.md) | Retrieve-as-tool |