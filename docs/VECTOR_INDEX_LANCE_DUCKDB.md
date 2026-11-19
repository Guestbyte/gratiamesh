# Vector index: PostgreSQL+pgvector, DuckDB+VSS, and LanceDB

> **Status:** recommendation (not implemented)
> **Date:** 2026-10-28
> **Audience:** architecture decision for knowledge RAG
> **Related:** [`PLAN_KNOWLEDGE_VECTOR_ISOLATION.md`](PLAN_KNOWLEDGE_VECTOR_ISOLATION.md) (implementation plan) · [`DUCKDB_OPPORTUNITIES.md`](DUCKDB_OPPORTUNITIES.md) · [`PLAN_VECTOR_STORE_PROVIDERS.md`](PLAN_VECTOR_STORE_PROVIDERS.md) · [`PLAN_DATA_LAYER_STORAGE.md`](PLAN_DATA_LAYER_STORAGE.md) · [`PLAN_POSTGRES_18.md`](PLAN_POSTGRES_18.md)

The question is whether knowledge retrieval can move off `pgvector` and be read from a Lance or DuckDB file on S3, and whether Lance adds anything that Parquet plus a DuckDB index does not cover.

**Decision:** online index in PostgreSQL + pgvector. With **few large knowledges**, physical separation = **partial HNSW per `knowledge_id`** (denormalize the column). Snapshots and migration across environments = **one Parquet (ZSTD) per knowledge** + `manifest.json` (model/dim gate). Lance only if cold ANN or online spill is needed later. DuckDB+VSS: no.

---

## 1. What Gratia does today

Retrieval is not “one vector.” `SearchHybridChunks` (`gratia-backend/internal/repository/vectorrepo/repo.go`) opens a transaction, sets `hnsw.ef_search`, and fuses three branches with RRF (k = 60):

| Branch | Where | Filter |
|--------|--------|--------|
| Dense | `chunk_embeddings.embedding <=>` (cosine, pgvector) | `embedding_model` + `knowledge_id = ANY($3)` |
| Trigram | `pg_trgm` on `knowledge_chunks.content` | same `knowledge_id` |
| Lexical | `tsvector` (`simple`) + GIN | same `knowledge_id` |

The HNSW index already exists: partial on `(embedding_model, embedding_dim)`, created in the background (`hnsw_sql.go`, `POST /api/v1/app-settings/hnsw-rebuild`). It is not partitioned by knowledge.

Chunk text, ACL, and catalog live in the same tables. Deleting or reindexing a document is one Postgres transaction.

DuckDB is already in the stack, but not on the RAG path. The **api** binary is `CGO_ENABLED=0` (distroless static). The **worker** links DuckDB with CGO (`//go:build duckdb`) for data agents: one `.duckdb` file per agent, materialized at startup from Parquet/CSV or from a `knowledge_id`, on the pod’s local disk (`emptyDir`), not on S3. Read-only queries. See `internal/dataagent/backend_duckdb.go` and `docs/RELEASE_BINARIES.md`.

SeaweedFS stores the original binary (`knowledge/`, `userdocs/`). Embeddings are not there: they live in `chunk_embeddings`.

---

## 1.1 Separation by knowledge — logical vs physical

Today there is **logical separation**, not physical.

| What | Today |
|-----|-----|
| Rows | A chunk belongs to one `knowledge_id`. The embedding hangs off the chunk. |
| Search | `WHERE knowledge_id = ANY($3)` on all three branches. |
| ANN index | One HNSW **partial on `(embedding_model, embedding_dim)`**. All knowledges with the same model share the graph. |
| Delete | `ON DELETE CASCADE` cleans rows. The HNSW graph is not “partitioned”: it is rewritten by the rebuild job. |
| Disk / dump | A single `chunk_embeddings` table on the Postgres volume. |

The agent or user asks “search this collection.” Postgres filters after walking the shared graph. If the collection is small relative to the corpus, many graph neighbors are useless and recall drops. pgvector 0.8 mitigates that with `hnsw.iterative_scan` (still one graph).

**Physical separation** = each knowledge has its own vector store (partition, dedicated partial index, or file). Deleting the collection deletes that store. Dense search does not look at vectors from other collections.

### Functional options (product view)

| Option | What changes for user / operator | Physical separation | Engine / format | Complexity |
|--------|----------------------------------------|-------------------|-----------------|-------------|
| **A. As today + `iterative_scan`** | Better recall when filtering by collection. Same UI, same backup. | No | pgvector (already) | `S` |
| **B. Partial HNSW index per knowledge** | Each large collection has its own graph. Rebuild and delete per collection. Same database. | Yes, at index level | pgvector `WHERE knowledge_id = '…'` | `M` (few “large” collections; one index per UUID does not scale to thousands) |
| **C. Partition `chunk_embeddings` by `knowledge_id`** | Postgres stores each collection in its partition. One parent `CREATE INDEX` creates HNSW per partition. Dump/vacuum/delete are isolated. Chat and hybrid contract unchanged. | Yes, on PG volume | pgvector + `PARTITION BY LIST` (or hash of few buckets if too many UUIDs) | `L` (migration, PK, joins; embedding row does not carry `knowledge_id` today — must denormalize or partition via join/table) |
| **D. One Lance dataset per knowledge on S3** | Vectors (and optional blobs) outside Postgres. Prefix `knowledge/{id}/index.lance`. Delete = delete prefix. Reindex = rewrite dataset. Chat still cites chunks from PG (text/ACL) or from the dataset. | Yes, outside PG | **Lance** (format). Search engine: LanceDB on worker, or DuckDB + `lance` extension | `L` |
| **E. One `.duckdb` per knowledge with VSS** | Same “file per collection” idea, worse index: experimental HNSW, integer in RAM, not native on S3. | Yes, local file | DuckDB+VSS | `XL` and **not recommended** |
| **F. Parquet per knowledge** | For tabular SQL (data agent). No usable ANN: exact scan or copy to another engine. | Yes, objects | Parquet + DuckDB | Already exists for data agents; **not** for dense RAG |

### Which engine / format if you want physical separation

1. **Stay on Postgres and only need ANN graph isolation** → option **B** (few huge knowledges) or **C** (many, with partition design). Best engine: **pgvector**. No second stack, no CGO on api, hybrid intact.
2. **Move vector weight off Postgres volume / dump** → option **D**. Best format: **Lance**, one dataset per `knowledge_id` on SeaweedFS. Not Parquet (no ANN index). Not DuckDB+VSS (experimental persistence, RAM, one local writer).
3. **SQL on tables only** → data-agent Parquet + DuckDB (already). Do not confuse with chat index.

Practical rule: physical separation **inside PG** (B/C) while the problem is recall or index maintenance; **Lance on S3** (D) when the problem is `chunk_embeddings` size, multimodal, or backup cost. You do not need to change the chat engine for “one file per knowledge”: try B or C first.

---

## 1.2 Snapshot / migration per knowledge (Parquet), without moving the online index

The combination that delivers the most value with the least risk:

1. **Online:** pgvector + partial HNSW per knowledge (§1.3).
2. **Offline / S3:** one **ZSTD Parquet per knowledge** + `manifest.json`.

The file does not serve chat. The worker writes to SeaweedFS; the api stays on Postgres.

### What the snapshot solves (and what it does not)

| Use case | Parquet snapshot? | Notes |
|-------------|-------------------|-------|
| Restore without re-embedding | Yes | → `BulkUpsertEmbeddings` (+ chunks if in parquet) |
| Migrate knowledge between Gratia environments | Yes | Same artifact; model gate (§1.5–1.6) |
| Reproducible eval | Yes | Same parquet version |
| Archive cold knowledge | Yes | Vectors + ids outside PG |
| Replace platform `pg_dump` | No | Chats, RBAC, jobs stay in PG |
| Online ANN from file | No | That would be Lance spill (D) |

### Minimal product routine

```
S3 prefix:  knowledge/{knowledge_id}/snapshots/{embedding_model}/{version}/
files:      embeddings.parquet   (ZSTD, float32 + ids + model + dim)
            manifest.json        (model, dim, row_count, sha, …)
            chunks.parquet       (optional: content, ord)
trigger:    end of successful reindex · cron · admin export / migrate
restore:    worker reads Parquet → BulkUpsert (+ chunks) → rebuild partial HNSW
```

One knowledge = one prefix (bundle). You can pack a `.tar`/zip of the prefix for transfer between environments; the canonical payload remains parquet.

- The **api** needs no new CGO (the worker already has DuckDB/Parquet).
- After restore: rebuild partial HNSW for that knowledge.
- Encryption: bucket SSE-S3; embeddings in clear inside the object (same as PG).

### Delivery order

| Step | What | Complexity | Format |
|------|-----|-------------|--------|
| 1 | `hnsw.iterative_scan` | `S` | — |
| 2 | Partial HNSW per knowledge (§1.3) | `M` | PG |
| 3 | Parquet snapshot + restore + model gate | `M` | Parquet |
| 4 | Migration between environments (export/import) | `L` | Parquet |
| 5 | Optional Lance online spill | `L` | Lance |

Physical separation in PG and Parquet snapshot reinforce each other: export/restore is scoped to one collection.

---

## 1.3 Physical separation in pgvector — few large knowledges

Assumed product profile: **few collections, each large** (manuals, legal corpora, internal wiki). Not thousands of tiny tenants.

pgvector 0.8 docs fit: *“If filtering by only a few distinct values, consider partial indexing.”* Partitioning the whole table by UUID is the path when there are **many** values; here it is overkill.

### Target design

One **partial HNSW on `(knowledge_id, embedding_model, embedding_dim)`**. A query with `WHERE knowledge_id = $uuid AND embedding_model = $m` uses that graph. Zero neighbors from other collections. Rebuild and `DROP INDEX` scoped to that collection.

Today the index is only `(embedding_model, embedding_dim)` (`hnsw_sql.go`). The knowledge filter arrives **after** ANN.

### Schema blocker

`chunk_embeddings` **does not have** `knowledge_id`. Only `chunk_id` → join to `knowledge_chunks`. A `CREATE INDEX … WHERE knowledge_id = …` requires the column on the same table. You cannot build partial HNSW on a join.

Required step:

```sql
ALTER TABLE gratia.chunk_embeddings
  ADD COLUMN knowledge_id UUID REFERENCES gratia.knowledge(id) ON DELETE CASCADE;

-- backfill from knowledge_chunks; NOT NULL after
-- support index: (knowledge_id, embedding_model)
```

On insert (`BulkUpsertEmbeddings`) denormalize the chunk’s `knowledge_id`. Cascade on knowledge delete already cleans embeddings via chunk; with direct FK you can also delete by collection without going through chunks.

### How the index is built

Same routine as current rebuild (`POST …/hnsw-rebuild`), extended:

```sql
CREATE INDEX CONCURRENTLY IF NOT EXISTS chunk_emb_hnsw_<hash>
ON gratia.chunk_embeddings
USING hnsw ((embedding::vector(D)) vector_cosine_ops)
WITH (m = …, ef_construction = …)
WHERE knowledge_id = '<uuid>'
  AND embedding_model = '<key>'
  AND embedding_dim = D;
```

- Name hash: `knowledge_id + model + dim` (today only model+dim).
- Trigger: end of reindex for **that** knowledge; no global rebuild unless admin.
- **Small** knowledges (below a threshold, e.g. &lt; 5k chunks): no partial; keep global per-model index + `hnsw.iterative_scan`. Avoids empty index proliferation.
- **Large** knowledges (Gratia’s case): one partial per collection.

### Hybrid query

The dense CTE must carry predicates the planner can match to the index:

- Single `knowledge_id` → `kc.knowledge_id = $id` **and** `ce.knowledge_id = $id` (after denormalize). Planner picks the partial.
- Multiple IDs (`ANY($3)`, agent with N collections): one partial does not cover the list. Options:
  1. `UNION ALL` of one ANN per id (N partials) + RRF after — correct if N is 2–5.
  2. Fall back to global per-model index + `iterative_scan` + `ANY` filter — correct if N is large.
- `knowledgeIDs IS NULL` (unfiltered search): global per-model index; no partial “for all.”

Keep **two index classes**: global `(model, dim)` for multi-collection / unfiltered path, and partials per large knowledge. Rebuild job lists targets `(knowledge_id, model, dim)` with `COUNT(*) >= threshold`, plus globals `(NULL, model, dim)`.

### Why not partition the table (for this profile)

| | Partial HNSW (B) | `PARTITION BY LIST (knowledge_id)` (C) |
|--|------------------|----------------------------------------|
| Fit “few large” | Yes — pgvector recommendation | Oversized |
| Migration | `ADD COLUMN` + backfill + indexes | Rewrite table, composite PK, detach/attach |
| Multi-knowledge agent | UNION of few partials or global | Merge Append partitions |
| Complexity | `M` | `L`–`XL` |
| DROP collection | `DROP INDEX` + row `DELETE` | `DETACH` + `DROP` partition (cleaner on disk) |

With few large collections, **B wins**. C only if later vacuum/dump of the single table still hurts with 1–2 huge corpora.

### Complexity of B

| Piece | Change |
|-------|--------|
| Goose migration: column + backfill | ~50 LOC SQL |
| `BulkUpsertEmbeddings` + callers | denormalize `knowledge_id` |
| `hnsw_sql.go` / ensure: per-knowledge targets | threshold + index name |
| `SearchHybridChunks`: predicate on `ce` + 1-id vs N-id path | `S`–`M` |
| Rebuild job when one knowledge’s reindex finishes | wire up |
| Tests: EXPLAIN uses partial; multi-id does not break | integration |

Rough total: **`M` / ~300–500 LOC** / medium risk (planner + prepared statements: partial predicate must show in plan; avoid generic plans that lose UUID equality).

---

## 1.4 Snapshot size: Lance vs Parquet vs DuckDB

float32 embeddings **barely compress**. Size is driven by `N × dim × 4` bytes, not the container.

Formula: `bytes ≈ rows × dim × 4` (+ ids/text). Examples:

| Corpus | Dim | Raw float32 | Order of magnitude |
|--------|-----|-------------|-------------------|
| 100k chunks | 1536 | ~586 MiB | medium knowledge |
| 1M chunks | 1536 | ~5.7 GiB | large knowledge |
| 1M chunks | 768 | ~2.9 GiB | smaller models |

Public benchmark (10k × 1536, Feb 2026): Lance **58.67 MB** ≈ uncompressed Parquet LIST **58.65 MB**. Parquet LIST + byte-stream-split + ZSTD drops to **~50.8 MB** (~13% less). Lance wins on vector write/read; not on raw footprint. Sources: gist vector-test; lance#3705 discussion (“no compression of vector embeddings” in formats 2.0/2.1); Lance v2.2 compresses **text/blobs** better, not miracles on float32.

| Format | Relative size (f32 vectors only) | ANN without restore | Restore to PG | Notes |
|--------|-------------------------------------|-----------------|--------------|-------|
| f32 Parquet + ZSTD | **Most compact** (~0.85–0.95×) | No | Yes | Best if artifact is dead file only |
| Lance f32 (data) | ~1.0× raw | Yes (with separate IVF-PQ index) | Yes | Versioning; path to spill |
| Lance + IVF-PQ (index) | PQ codes ≪ f32 (order 10–30× less in index) | Yes | PQ index **does not** restore faithful float32 | PQ is for search, not rehydrating PG |
| DuckDB `.duckdb` (+ VSS) | ≥ raw + DB overhead | Experimental | Possible | Monolithic file; poor versioned S3 object |
| custom `pg_dump` of rows | Similar to COPY | No | Yes | Ops, not product |

**For recoverable snapshot (rehydrate PG without re-embedding):** you need **full float32 (or float16)**. Parquet ZSTD is slightly smaller; Lance costs ~the same and adds ANN validation + versioning + migration (below).

**Artifact recommendation (snapshot + migration):**

1. **Canonical: one Parquet per knowledge** (`embeddings.parquet`, ZSTD, vectors in `FIXED_SIZE_LIST` / f32 list) + `manifest.json` alongside.
2. One knowledge = one S3 prefix, e.g. `knowledge/{id}/snapshots/{model}/{version}/` with those two files (and optional `chunks.parquet` for text). Lance is not required for restore or migration.
3. **Do not** replace payload with IVF-PQ / Lance index-only alone: does not faithfully rehydrate float to pgvector.
4. Lance: only if product needs ANN validation **without** rehydrating PG, or online spill (D). Until then, extra dependency.
5. DuckDB `.duckdb`: no; worse as versioned object on S3.

Dominant MiB are vectors; ZSTD + byte-stream-split on Parquet is realistic compression (~10–15% vs raw).

---

## 1.5 Embedding model compatibility

Restoring or migrating vectors to another knowledge / environment is **safe only** if the embedding space is the same. Mixing models (or same family with different dimension) silently corrupts ANN: cosines between vectors from different spaces.

### What Gratia already fixes

- Each knowledge has `embedding_llm_id` (migration 00010 / 00029).
- `chunk_embeddings.embedding_model` = `StorageKey` (`provider/model`, sometimes with suffix).
- `embedding_dim` stored per row.
- Agent with multiple collections requires the **same** `StorageKey` (`ResolveForAgentKnowledge`).

### Snapshot contract (manifest)

```json
{
  "schema_version": 1,
  "knowledge_id_source": "…",
  "embedding_model": "openrouter/openai/text-embedding-3-small",
  "embedding_dim": 1536,
  "distance": "cosine",
  "row_count": 125000,
  "content_included": true,
  "created_at": "…",
  "content_sha256": "…"
}
```

Rules on **restore / import**:

1. Resolve destination `embedding_llm_id` → expected `StorageKey` + dim (probe or LLM metadata).
2. If `manifest.embedding_model != StorageKey` **or** `manifest.embedding_dim != dim` → **reject** (HTTP 409 / job error). Do not silently re-embed.
3. If destination lacks that LLM: operator creates/points it, or import only materializes vectors and leaves `embedding_llm_id` pending until bind — dense search stays off until compatible bind.
4. Changing a knowledge’s embedding LLM in UI = invalidate previous snapshots for that model (or mark `stale`); reindex generates new snapshot under another path key (`…/snapshots/{model}/…`).

S3 path already partitions by model: a knowledge can keep snapshots of old models after embedder change; restore picks explicit version + model.

---

## 1.6 Migrating knowledges between Gratia environments (without re-embedding)

Yes, with the same Parquet artifact. One file (bundle) per knowledge; pgvector in the destination is the online source again.

```
Environment A                      Environment B
─────────                          ─────────
knowledge + chunks + embeddings
        │
        ▼
export job → embeddings.parquet + manifest.json
        + copy original objects (knowledge/… on SeaweedFS)
        │
        ▼ transfer (prefix sync or bundle tar)
        │
        ▼
import job → create knowledge (new UUID)
           → insert chunks (new UUIDs or remap)
           → BulkUpsertEmbeddings (same vectors)
           → bind compatible embedding_llm (gate §1.5)
           → rebuild partial HNSW for that knowledge
           → (opt) copy originals to new storage_keys
```

### What must be remapped

| Field | Treatment |
|-------|-------------|
| `knowledge.id` | New UUID in B (or allowlist “same id” on controlled clones) |
| `chunk.id` | New UUIDs; old→new map table in job, or stable ids in Lance |
| `embedding` | **Identical** byte-for-byte / float |
| `embedding_model` / dim | Same; strict gate |
| `embedding_llm_id` | Local FK: match by LLM `StorageKey` in B |
| Original S3 objects | Copy and rewrite `storage_key`; without that you have text/chunks but not binary |
| ACL / owner | Recreate in B; does not travel in vector Lance |

### Without re-embedding — when it holds

- Compatible manifest (§1.5).
- Full float vectors in artifact (not PQ only).
- Same space: same logical model and dimension. “text-embedding-3-small” in A via OpenRouter and same id in B counts as compatible if normalized `StorageKey` matches.
- If B cannot resolve that model in Bifrost, vectors may load but **query embedding** for new searches fails until LLM is configured — import should surface that (`status=needs_embedding_llm` or similar).

### Parquet (canonical) vs Lance for migration

Migration **does not require Lance**. One Parquet per knowledge + manifest suffices: same floats, model gate, UUID remap, S3 original copy. The worker already speaks Parquet via DuckDB on data agents — reuse that path in export/import job.

Lance only adds cold ANN / future spill. Not blocking for “move collection to another Gratia without re-embedding.”

Export/import between environments complexity: **`L` / ~600–900 LOC** (job + manifest + UUID remap + storage copy + Operate UI) / medium risk (model gate, ACL, orphan objects).

---

## 2. What would change “retrieve from a file”

Pressure is real. `chunk_embeddings` is among the heaviest parts of the cluster: lengthens `pg_dump`, vacuum and backup, and duplicates the document (S3 object + text + vector). One dataset per knowledge in the bucket isolates cost and deletion.

That does not make the file the chat index.

1. **Replicas.** Chat is served by api. A local file is visible to one pod. N replicas need shared storage (Postgres, or an S3 object each pod can open).
2. **Binary.** LanceDB Go (`lancedb-go`, 0.1.x line) and DuckDB are CGO. Putting either in api breaks distroless static image. Pattern that already works: worker writes and indexes; api does not open the engine.
3. **Hybrid.** If vectors leave and trigram/FTS stay, the single CTE goes away. Fusion moves to Go (two top-k, same RRF). If lexical also leaves, second stack (Tantivy inside Lance, or DuckDB FTS) beside `pg_trgm`.
4. **Writes.** Reindex is a worker job while api responds. Need single writer, or immutable dataset per index version. DuckDB file does not admit multiple writers. Lance dataset on S3 has transactions, and on SeaweedFS pays many small GET/PUT fragments.

---

## 3. The three engines

### 3.1 PostgreSQL + pgvector (what runs today)

HNSW inside Postgres process, SQL filter, join to chunk, backup and replica same as other data. Pinned image: `pgvector/pgvector:0.8.6-pg18`.

Practical limit cited in [`PLAN_VECTOR_STORE_PROVIDERS.md`](PLAN_VECTOR_STORE_PROVIDERS.md): on the order of 10M vectors before HNSW and table size dominate. Gratia’s target (integrators, edu, NGOs) is below that.

Concrete, cheap gap: HNSW is global per model, and the query filters `knowledge_id` after. On large corpus with small knowledge, index returns neighbors the filter discards. pgvector 0.8 fixes that with `hnsw.iterative_scan` (`strict_order` or `relaxed_order`) in the same transaction as `hnsw.ef_search`. Gratia does not set it yet. That is a local change in `vectorrepo`, not a new engine.

### 3.2 DuckDB + VSS extension

VSS adds HNSW (usearch) on `FLOAT[]` / `ARRAY` columns. Current DuckDB docs say, literally, not to use persistence in production:

- By default HNSW is created only on an **in-memory** database.
- On disk you need `SET hnsw_enable_experimental_persistence = true`. Extension index WAL is not closed: dirty shutdown can corrupt index or lose data.
- No incremental update of persisted index. Each checkpoint rewrites entire index. On reopen, full deserialize to RAM.
- Index is not buffer-managed: **must fit in RAM**, and that size does not count toward `memory_limit`.
- Deletes are marked; need `PRAGMA hnsw_compact_index` or recreate index.
- `FLOAT` 32-bit only.

Source: [Vector Similarity Search Extension](https://www.duckdb.org/docs/current/core_extensions/vss) (DuckDB Foundation, 2026).

The `.duckdb` file is not a lake object. DuckDB reads Parquet on S3 (`httpfs`) with pushdown, but HNSW does not live inside Parquet: it lives in the database file, on local POSIX. Copying that file to the bucket and opening from each replica is unsupported mode, and RAM load on each start is the cost.

Fits a batch: load corpus, build index, run eval, discard. Does not fit knowledge reindexing during chat, nor multiple api replicas.

`DUCKDB_OPPORTUNITIES.md` (June 2026) said DuckDB had no HNSW. It does now, and still is not a service index. The three opportunities in that doc (SQL on Parquet/CSV, text-to-SQL to warehouses, `usage_log` OLAP) are unchanged: they do not use VSS.

### 3.3 LanceDB / Lance format

Lance is columnar (Arrow), like Parquet, with three things Parquet lacks: random access, versioning (MVCC, time travel), and secondary indexes beside data (IVF-PQ, HNSW variants, FTS, btree, bitmap). A row can carry text, metadata, embedding, and blob (image, audio) without a second database.

ANN index is designed for disk and object storage: in IVF-PQ centroids fit in RAM and codes read from object. Does not require full HNSW graph in memory, which is VSS’s ceiling.

DuckDB can use it without becoming the index. The `lance` extension (announced by DuckDB May 21, 2026, and LanceDB Jan 12, 2026) exposes `lance_vector_search`, `lance_fts`, and `lance_hybrid_search` as SQL functions, work pushed to Lance. DuckDB stays the query engine; Lance is the store. Fits worker (already CGO), does not force Lance link in api.

Limits for Gratia:

- Official Go client via CGO and native binary (`lancedb-go` 0.1.x, 2025–2026). Same api/worker split as DuckDB.
- On S3-compatible (SeaweedFS: `allow_http`, path-style) it works, and is chatty: many small fragments. Good for large read-mostly dataset; expensive if each reindex of a 20-page PDF rewrites the dataset.
- Lance FTS is another lexicon (Tantivy). Does not replace `pg_trgm` or `simple` `tsvector` the hybrid already uses.
- Lance format and LanceDB OSS license: Apache-2.0. LanceDB Enterprise is another product; not required.

---

## 4. Comparison

| | PostgreSQL + pgvector | DuckDB + VSS | LanceDB |
|--|----------------------|--------------|---------|
| Role | OLTP + online index | In-process OLAP | Columnar lake with ANN |
| Where index lives | Table, shared by all replicas | Local file or process RAM | Dataset (directory) on disk or `s3://` |
| HNSW in production | Yes (pgvector 0.8.6, wired) | Experimental; docs discourage persist | IVF-PQ / IVF-HNSW in format, disk-oriented |
| Index RAM | Postgres buffer | Entire index, outside `memory_limit` | Centroids; rest from object |
| Filter by knowledge | SQL in same CTE | SQL, if text copied inside | Column predicate, or dataset per knowledge |
| Hybrid vector + lexical | RRF in one CTE (vector + trigram + FTS) | SQL, no `pg_trgm` | `lance_hybrid_search` (vector + Tantivy FTS), no trigram |
| Multimodal (blob + vector) | Binary in S3; vector in PG | Blob not the focus | One row: blob, text, embedding |
| Writers | Postgres | One | One recommended; version per transaction |
| Fits api `CGO=0` | Yes | No | No |
| Replaces Parquet | No | No; reads Parquet, index not inside | Yes, when ANN or random access needed |
| Gratia fit today | Chat index | Tabular data agents, no VSS | Future spill, worker, one knowledge |

No latency numbers measured in this cluster. Table is fit, not a benchmark.

---

## 5. Parquet, Lance, and DuckDB’s index are not the same thing

| Need | Format |
|-----------|---------|
| `SUM` / `GROUP BY` on sales CSV or Parquet | Parquet (or CSV) read by data-agent DuckDB. Already `backend_duckdb.go` design. |
| Nearest neighbor on millions of embeddings, data on S3 | Lance. Parquet forces scan or copy vectors to DuckDB table and build HNSW that then lives in RAM. |
| Exact KNN on small data agent (tens of thousands of rows) | `array_cosine_distance` in DuckDB, no VSS. Exact, no experimental flag. |
| Chat retrieve, with chunk citation and collection filter | pgvector + hybrid CTE. |

Lance competes with Parquet in the lake. It does not compete with Postgres on the chat row, job, or permission.

---

## 6. Lance opportunities, in order

1. **Nothing on hot path.** Partial HNSW and hybrid CTE cover text RAG. Next tweak, if large knowledge loses recall from filter, is `hnsw.iterative_scan` in `SearchHybridChunks`. Complexity `S` / ~20 LOC / low risk / `vectorrepo` / existing hybrid test.

2. **Parquet snapshot per knowledge on S3 (§1.2, §1.4).** Export/restore/migration job. Online stays pgvector. Complexity `M`. No Lance.

3. **Lance spill (D), only if Parquet exists and ANN outside PG is still needed.** Complexity `L`.

4. **Do not use Lance as data-agent Parquet.** Aggregation gains nothing from vector index.

5. **Do not enable VSS on data agent** “in case there are embeddings.” Below ~100k rows exact scan is enough. Above that, index belongs in Lance or pgvector, not experimental flag.

---

## 7. Recommendation

Keep **one online index: PostgreSQL + pgvector**. Gratia RAG’s differentiator is hybrid fusion and collection filter in the same transaction, not the ANN algorithm.

DuckDB stays where it is: SQL on tabular files and, if needed someday, SQL client to a Lance dataset. **Do not enable VSS in production.**

Reserve Lance as **worker spill format**, one dataset per knowledge on SeaweedFS, the day size or multimodal justifies it. Not as provider number nine beside Qdrant and Milvus (catalog in [`PLAN_VECTOR_STORE_PROVIDERS.md`](PLAN_VECTOR_STORE_PROVIDERS.md) §3 still unbuilt, not next step).

| Item | Complexity | Change | Risk | Surface | Verification |
|------|-------------|--------|--------|------------|--------------|
| Keep pgvector as chat index | — | 0 | low | — | already covered by `vectorrepo` + retrieval |
| `hnsw.iterative_scan` in hybrid CTE | `S` | ~20 LOC | low | `vectorrepo` | hybrid test with filter excluding global neighbors |
| Partial HNSW per knowledge (§1.3) | `M` | ~300–500 LOC | medium | `knowledge_id` migration, `vectorrepo`, rebuild | EXPLAIN uses partial; multi-id OK |
| Parquet snapshot + model gate (§1.2–1.5) | `M` | ~300 LOC | low–medium | worker, DuckDB/Parquet, manifest | restore rejects model/dim mismatch |
| Migration between environments via Parquet (§1.6) | `L` | ~600–900 LOC | medium | export/import, UUID remap, S3 copy | import without re-embed; search OK after LLM bind |
| Lance online spill (D) | `L` | ~600 LOC | medium | worker + RRF in Go | optional, later |
| DuckDB+VSS as RAG index | `XL` | ~1k+ | high | — | no |

---

## 8. Sources

- DuckDB, *Vector Similarity Search Extension* (docs current, 2026): experimental persistence, index resident in RAM, no incremental on-disk index updates. <https://www.duckdb.org/docs/current/core_extensions/vss>
- DuckDB, *Test-Driving the Lance Lakehouse Format in DuckDB* (May 21, 2026): `lance` extension, scan and search functions. <https://duckdb.org/2026/05/21/test-driving-lance>
- LanceDB, *Lance × DuckDB* (Jan 12, 2026): `lance_vector_search`, `lance_fts`, `lance_hybrid_search`, dataset on `s3://`. <https://www.lancedb.com/blog/lance-x-duckdb-sql-retrieval-on-the-multimodal-lakehouse-format>
- `lancedb-go`: CGO bindings, local and S3 storage. <https://github.com/lancedb/lancedb-go>
- Code: `internal/repository/vectorrepo/repo.go`, `hnsw_sql.go`; `internal/dataagent/backend_duckdb.go`; `docs/RELEASE_BINARIES.md`.