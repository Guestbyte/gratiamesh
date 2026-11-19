# DuckDB in GratiaMesh — opportunity analysis

> **Status:** analysis (no action plan)
> **Date:** 2026-06-29
> **Vector / RAG:** do not use the VSS extension as a knowledge index. Decision and comparison with Lance and pgvector in [`VECTOR_INDEX_LANCE_DUCKDB.md`](VECTOR_INDEX_LANCE_DUCKDB.md) (2026-10-28).
> **Audience:** OSS architecture / AI agent decisions
> **Related:** [`ARCHITECTURE.md`](../ARCHITECTURE.md) §1 (principles), [`AGENTS.md`](../AGENTS.md) §1–§7, [`docs/RAG_ARCHITECTURES_ANALYSIS.md`](RAG_ARCHITECTURES_ANALYSIS.md) §Structured RAG, [`docs/KNOWLEDGE_SOURCES_PLAN.md`](KNOWLEDGE_SOURCES_PLAN.md), [`docs/EINO_RESEARCH_AND_PLAN.md`](EINO_RESEARCH_AND_PLAN.md) §E5, [`TODO.md`](../PUBLIC_ROADMAP.md).

---

## Executive summary

DuckDB is an in-process, columnar, OLAP-optimized SQL engine, Apache-2.0 OSS. It is not a replacement for PostgreSQL or SeaweedFS, but it covers three concrete gaps GratiaMesh **does not close** with the current stack:

1. **SQL over tabular knowledge files (Parquet/CSV/JSONL on S3)** — exploit structure in data that is lost today when going through Tika → chunks → embeddings.
2. **Text-to-SQL over external data warehouses** — Snowflake/BigQuery/Databricks without building a connector per vendor.
3. **In-process OLAP over owned data** — heavy aggregations on `usage_log` / `chat_messages` that PostgreSQL solves expensively and slowly.

All three opportunities share the same **architectural guarantee**: DuckDB stays an **adjacent analytical layer** (in-process); PostgreSQL remains the only transactional datastore. It does not break the “single PostgreSQL” principle in `AGENTS.md` §1 because primary data stays in PG; DuckDB only reads projections or external files.

**Synergy with `background_jobs`:** the monolith’s durable queue (`background_jobs` + SKIP LOCKED + DLQ) covers all async DuckDB work (nightly refresh, introspection on upload, cache of heavy queries) **for free solving the HA multi-replica problem** that Option A in-process had. See the “Coordination with `background_jobs`” section for per-use-case detail.

---

## Current stack state (what each layer already covers)

| Layer | Technology | Covers | Gap it leaves |
|------|-----------|-------|----------------|
| Data + vectors + queue | PostgreSQL 17 + pgvector + pg_trgm | CRUD, hybrid RRF search, `usage_log`, `chat_messages`, embedding store | Columnar OLAP over millions of rows; heavy aggregations; SQL over external files without loading into memory |
| Knowledge extraction | Tika → chunk 800/100 → embed | PDF/DOCX/HTML/images/CSV/XLSX | Loses tabular structure: columns, types, joins, partitions. Only embeds and indexes by similarity. |
| Object storage | SeaweedFS (S3-compatible) | Knowledge sources, branding, attachments | No in-place querying over Parquet/CSV/JSONL already in the bucket |
| Datasources | `internal/datasources/` (probe.go + git/s3/drive) | Connection to external SQL sources with probe | No real Text-to-SQL (TODO L70, `docs/RAG_ARCHITECTURES_ANALYSIS.md` §Structured RAG). Snowflake/BigQuery/Databricks pending. |
| Tools (agents) | `internal/tools/{graph,search}.go` + MCP | GraphRAG (mutate/traverse) + external tools | No OLAP tool. Nothing for “ask about your 2 GB CSV without loading it whole”. |
| Background jobs | `background_jobs` + DLQ + reaper | Durable queue with SKIP LOCKED | No periodic analytical runner (cohorts, p95, drift detection). |
| Usage / metrics | `usage_log` + `metrics/*.go` + Prometheus `/metrics` | Real-time KPIs + counters | Aggregations over large volumes (`recent_activity` 90d, cohort retention, top-N over long windows) are slow in PG. |

---

## Why DuckDB fits (and why it does not break principles)

DuckDB in 2026 is a mature engine (v1.2+) with:

- **Apache-2.0 OSS**, same license as the rest of the stack.
- **Official Go binding** (`github.com/marcboeker/go-duckdb`, ~3 years of stability).
- **Native read of Parquet/CSV/JSONL** without intermediate ETL.
- **`httpfs` + `aws` extensions** enabling `SELECT * FROM read_parquet('s3://bucket/key')` with predicate pushdown on S3 (filters applied before transfer).
- **Strong SQL client against analytic warehouses** (official drivers Snowflake, BigQuery, Databricks, MotherDuck).
- **In-process or local file** → no distributed service with authoritative state to operate.
- **Columnar OLAP + vectorized** → 10–100× faster than PG for aggregations over >1M rows.

Why it **does not** replace what you already have:

- Not transactional (does not replace `usage_log`, `chat_sessions`, or `background_jobs`).
- Not multi-writer concurrent (not a shared datastore).
- The VSS extension adds HNSW, but persistence is experimental and the index must fit in RAM. Not a pgvector substitute; see [`VECTOR_INDEX_LANCE_DUCKDB.md`](VECTOR_INDEX_LANCE_DUCKDB.md).
- Not server-side (serving analytic queries to several processes needs a sidecar or file replication).
- OLAP, not OLTP: single-row queries are **slower** than in PG.

**Conclusion:** fits as an **analytical projection layer**, not a datastore. Honors “single PG” in `AGENTS.md` §1 because DuckDB is never source of truth — it either reads external files (cases 1 and 2) or explicit projections from PG tables (case 3), without replacing anything.

---

## Opportunity 1 — SQL over tabular knowledge files (Parquet/CSV/JSONL on S3)

### Problem it solves

Today GratiaMesh treats all knowledge sources the same: Tika extracts plain text → chunker 800/100 → embeddings → pgvector. That works for PDFs and HTML, but **destroys structural information** in tabular datasets:

- A CSV with 50 columns and 5M rows → becomes N text chunks (`"col1: value, col2: value..."`) the agent cannot query as a table.
- An XLSX with several sheets → flattened to text; loses sheet notion, formulas, table relationships.
- A date-partitioned Parquet → loaded as text and partitioning is lost.

The agent ends up doing “similarity search” on what was an obvious SQL query. Cost: latency, LLM token spend (filling context), and imprecise answers when the question is analytic.

### How DuckDB changes this

DuckDB reads Parquet/CSV/JSONL directly from S3 (via `httpfs` + `aws`) with predicate pushdown: WHERE filters apply before data transfer, so only matching rows arrive.

**Representative use case:**

> A user uploads `ventas_2025.parquet` (500 MB, partitioned by month) to a `parquet` knowledge. They ask the agent: *"What was total sales in EMEA region in Q4, excluding returns?"*
>
> **Today (current GratiaMesh):** Tika extracts plain text → 8,000 chunks → embeddings → RRF → top-K to LLM → approximate answer with risk of hallucinated numbers.
>
> **With DuckDB:** the agent recognizes an analytic question (heuristic: aggregations, ranges, numeric filters) → generates SQL `SELECT SUM(amount) FROM read_parquet('s3://gratia/ventas_2025.parquet') WHERE region='EMEA' AND quarter=4 AND type='sale'` → DuckDB runs with pushdown on S3 → returns exact number + top-K rows as evidence → LLM drafts answer citing the result.

### Fit with what already exists

- **Knowledge source model**: fits as new `source_type = 'parquet'` (or `csv-tabular`). Goose migration adds column/attribute; does not break current `files`, `s3`, `drive`, `git`, `web`, `rss`, `graph`, `microsoft365`.
- **Extraction pipeline:** Tika stays for PDF/HTML/DOCX. New `parquet`/`csv-tabular` types skip Tika and record `s3_key + inferred_schema + row_count + last_refreshed_at` directly.
- **Agent tools:** new tool `internal/tools/parquet_query.go` exposing `query_parquet(knowledge_id, sql, limit)` with SQL validation (read-only, mandatory LIMIT ≤10k, no ATTACH/DETACH) — same security pattern as `internal/datasources/probe.go`.
- **Storage:** zero impact on SeaweedFS. Parquet/CSV stay where they are; DuckDB reads in-place.

### When it adds value

- Tabular datasets ≥50 MB where typical questions are “filter / group / join” (not free-text search).
- Onboarding analytic data without Tika.
- Audit: the agent can return exact SQL executed (vs textual chunk), more defensible in regulated environments.

### Honest limitations

- Only for **structured analytic questions** — free-text search still wins with vector RAG.
- Needs routing heuristic: when does the agent choose SQL vs RAG? Does not exist today; would add in Eino middleware (likely `agents/routing_mode.go` parallel to `agents/rag_mode.go`).
- Validating LLM-generated SQL is **non-trivial**. Current models (even `minimax-m3`) produce SQL almost always correct but with subtle bugs (cross joins, lost aliases). Validator needs AST parsing, not regex.
- Cold-start latency: first Parquet query against S3 pays bucket listing and footer download (~1–3s). Subsequent queries with metadata cache drop to <500ms.

---

## Opportunity 2 — Text-to-SQL over external data warehouses

### Problem it solves

`docs/RAG_ARCHITECTURES_ANALYSIS.md` lines 337 and 502 mark Text-to-SQL as **pending**. `TODO.md` L70 (Agentic Knowledge RAG) and L88 (Structured/Relational RAG Text-to-SQL) describe the case: agent gets a business question → decides relational data is needed → generates SQL → executes → drafts answer with evidence.

Today GratiaMesh has `internal/datasources/` with `probe.go` connecting to **Postgres and SQL Server** only. Nothing for Snowflake/BigQuery/Databricks.

### Why DuckDB is the ideal connector

Building a connector per warehouse is serious work:
- Snowflake: proprietary HTTP protocol, OAuth/JWT key-pair auth with rotation.
- BigQuery: Storage API + OAuth service account + cost-based planning.
- Databricks: SQL endpoint + PAT/token rotation.
- MotherDuck: HTTP API.

Each has its Go driver, credential management, error model, telemetry format. **Five connectors = five maintenance burdens**.

DuckDB already speaks SQL with Snowflake, BigQuery, Databricks, and MotherDuck via official extensions (same PostgreSQL-flavored dialect GratiaMesh already supports for probe). Translation is delegated to DuckDB, which handles the native protocol:

- `ATTACH 'snowflake://account.snowflakecomputing.com' AS sf (TYPE snowflake);` → `SELECT * FROM sf.database.schema.table;`
- `INSTALL bigquery; LOAD bigquery; ATTACH 'project=my-project' AS bq (TYPE bigquery);`
- `INSTALL databricks; LOAD databricks; ATTACH 'databricks://token@host:443' AS dbx (TYPE databricks);`

**Result:** a single `Engine.Query(ctx, sql)` in `internal/duckdbsvc/` serves all four providers. The agent layer does not change.

### Fit with what already exists

- **Datasources table:** new `datasource_type = 'snowflake' | 'bigquery' | 'databricks' | 'motherduck'` reusing existing `datasources` table (already stores `connection_url`, `credentials_ref`, `last_probe_at`). `probe.go` specializes with `driver_duckdb.go` delegating to the engine.
- **Tools:** single tool `internal/tools/sql_query.go` taking `datasource_id + sql` (same anti-injection validations as probe) — tool need not know which provider is behind.
- **Agent routing:** Eino middleware detects analytic question → picks datasource from agent metadata (same pattern as `rag_mode`) → generates SQL → executes → drafts.
- **Secrets:** `internal/storage/` (S3) already has secret patterns. Snowflake/BigQuery/Databricks credentials in new `datasource_credentials` table or env vars by segment (OSS = env; Enterprise = vault).

### When it adds value

- Teams with existing data warehouse (Snowflake/BigQuery/Databricks dominate analytic market 2026).
- Agents answering *"Q3 sales"* with real production data without an ETL pipeline.
- Replaces what `TODO.md` L88 calls “Structured or Relational RAG (Text-to-SQL / Text-to-Cypher)” without separate Cypher (Cypher covered later with GraphRAG MVP already in PG).

### Honest limitations

- DuckDB extensions for Snowflake/BigQuery/Databricks are **newer and less battle-tested** than core. Snowflake and BigQuery are stable; MotherDuck and Databricks had regressions in 2025–2026.
- Cost: each `ATTACH` may bill permanent connection to warehouse. Avoid zombie connections: pool + close after query, hard timeout.
- DuckDB does not abstract dialect — SQL Server `SELECT TOP 10` behaves differently in Snowflake. LLM prompt must know which dialect to emit; better fix `dialect = 'duckdb'` (PostgreSQL-flavored) and map after.
- **Does not replace existing probe.** Probe remains useful for connectivity validation, schema discovery, latency baseline. DuckDB enters when datasource is already sane.

---

## Opportunity 3 — In-process OLAP over owned data

### Problem it solves

`gratia.usage_log` is source of truth for tokens, latencies, costs, models, and users. It grows fast: every `/v1/chat/completions`, every `agent_run`, every logged request adds a row. After months in production, tens of millions of rows.

Typical dashboard queries (`/api/v1/dashboard/stats`, `/api/v1/users/{id}/usage`, `/api/v1/llm/{id}/usage`) aggregate over windows (`GROUP BY user_id, model_id WHERE created_at > now() - interval '30 days'`). PostgreSQL solves them, but at cost:

- Indexes on `(user_id, created_at)` and `(model_id, created_at)` help but do not cover all GROUP BY combinations.
- `recent_activity` with `user + model + status` filters can scan millions of rows on long windows.
- Cohorts (retention by signup week), p95 latency per agent, top-N consumption per organization — queries that take seconds in PG; milliseconds in DuckDB because the engine is vectorized and columnar.

### How DuckDB changes this

Pattern: **periodic replication** from `usage_log` (PG) to file `usage_log_olap.duckdb` or in-memory DuckDB (`?memory=true`), refreshed by nightly job or every N minutes. Heavy queries (`/usage/olap/*`) hit DuckDB; transactional queries still hit PG.

**Simpler alternative:** in-process DuckDB attaching to Postgres via `postgres_scanner` (official extension). Zero replication; DuckDB agent reads PG directly with predicate pushdown. Trade-off: not as fast as local file, but **instant** (no ETL) and enough for most queries.

### Fit with what already exists

- **`internal/metrics/`:** add `WriteUsageOLAP(w, query)` writing counters + response time for the analytic endpoint. Zero change to existing Prometheus.
- **`background_jobs`:** add job `usage_log_olap_refresh` (cron nightly via `internal/jobs/scheduler.go`) dumping `usage_log` → `usage_log.duckdb` on SeaweedFS or volume. Painless fallback: if job fails, endpoint still works with last cached version.
- **`internal/handlers/dashboard.go`:** new endpoints `GET /api/v1/usage/olap/{cohort,top-users,p95-latency,token-drift}` delegating to DuckDB. Same auth + rate limiting + observability as the rest.
- **Frontend `/metrics`:** extra “OLAP” cards on Segment D (FinOps) dashboard. Consumption per organization, p95/p99 latency per agent, drift detection (current week vs 4-week moving average).

### When it adds value

- **Does not add** if current dashboard responds in <100ms. Measure first.
- **Adds a lot** when >10M rows in `usage_log` and Segment D users ask for cohorts/p95 PG solves in >2s.
- **Adds structurally** when GratiaMesh is offered Enterprise multi-tenant: OLAP queries per organization cannot afford global table scans; need partitioned projections DuckDB materializes naturally.

### Honest limitations

- **Replication adds lag** between PG and DuckDB. For “right now, how much did I spend today?” keep asking PG. Solution: hybrid — `/usage/olap/*` for historical/heavy, existing `/usage/*` for real time.
- **In-process means per-replica.** If GratiaMesh runs N replicas behind a load balancer, each has its own in-memory DuckDB (potentially out of sync). For Enterprise multi-replica, use sidecar with shared file on SeaweedFS or MotherDuck.
- **`postgres_scanner` is not free:** each query pays PG round-trip + DuckDB planning. If query is not truly heavy, worse than PG direct. Profile before moving anything.
- **“Replication lag” clashes with FinOps transparency:** if user sees “your spend today: €0” for 6 hours after last query, they open a ticket. Design UX explicitly.

---

## Execution mode — why in-process (Option A) and when to migrate

This section describes **how** to run DuckDB inside GratiaMesh (the “where” question), not the “what” or “why” covered above. Operational annex readable independently.

### The fact that drives the choice

`gratia-backend/Dockerfile` builds with `CGO_ENABLED=0` and produces a static binary on `gcr.io/distroless/static-debian12:nonroot` (no shell, no package manager, no dynamic libs). That rules out `github.com/marcboeker/go-duckdb` (official Go binding) as-is, because it requires CGO. The architectural consequence is **Option A implies breaking static-build**.

Not destructive breakage: binary and image change in a known, reproducible way. But be conscious before implementing.

### Three concrete deployment options

#### Option A — In-process inside `gratiamesh` binary

```
┌──────────────────────────────────────────────┐
│ Pod gratiamesh                               │
│  ┌────────────────────────────────────────┐  │
│  │ static-linked binary + DuckDB linked  │  │
│  │ CGO=1, base-debian12 (not static)     │  │
│  │  - PostgreSQL/pgx (primary datastore)│  │
│  │  - DuckDB in-process (?memory=true     │  │
│  │    or ./olap.duckdb on PVC)           │  │
│  └────────────────────────────────────────┘  │
└──────────────────────────────────────────────┘
```

- **How to mount:** `go.mod` adds `github.com/marcboeker/go-duckdb`. Dockerfile stage 1 uses `golang:1.25-bookworm` with `gcc libc6-dev`, build with `CGO_ENABLED=1`. Stage 3 uses `gcr.io/distroless/base-debian12:nonroot` (not `static-debian12`) for `libstdc++` and glibc at runtime.
- **Internal API:** `internal/duckdbsvc/engine.go` with `Engine.Query(ctx, sql, args)` and `Engine.Exec(ctx, sql, args)`. Singleton per process, `db.SetMaxOpenConns(1)`.
- **Persistence:** volume `./.docker-volumes/duckdb/olap.duckdb` (dev) or PVC + ConfigMap (K8s). Lazy load: binary does not load DuckDB until something calls `New()`.
- **Final size:** binary ~40–55 MB (vs ~16 MB static). Image ~70–90 MB (vs ~40 MB). Still a single deployable artifact.
- **`AGENTS.md` change:** explicit note that “target ~25 MB” revised to “~50 MB” due to DuckDB.

**When it fits:**
- Single-replica (`make dev`, K3s one active pod, monolithic deploy).
- Multi-replica **only if** OLAP queries are one-shot on S3 (no shared state between pods) or materialization runs on one pod via lease / `background_jobs`.
- Any environment where inline latency beats network hop.

#### Option B — Sidecar `pg_duckdb` in compose / K8s

```
┌────────────────────────────┐    ┌─────────────────────────────┐
│ Pod gratiamesh             │    │ Pod duckdb-olap             │
│  (static, no CGO)          │───▶│  pgduckdb/pgduckdb:latest   │
│  pgx: postgresql://gratia  │    │  PostgreSQL protocol:5432   │
│  pgx: postgresql://duckdb  │    │  shared DuckDB volume       │
│     @duckdb-olap:5433      │    │  via PVC                    │
└────────────────────────────┘    └─────────────────────────────┘
```

- **How to mount:** image `pgduckdb/pgduckdb` (`pg_duckdb` extension built into Postgres). Exposes standard Postgres protocol. `gratiamesh` opens another `pgx` connection parallel to `gratia-db`. Same `internal/duckdbsvc/engine.go`, different DSN.
- **Docker change:** none (gratia stays static). Only add `duckdb-olap` to `docker-compose.yml` and chart Helm deployment.
- **gratia size:** unchanged (~16 MB).
- **Operational cost:** +1 container / +1 Deployment.

**When it fits:**
- HA multi-replica with shared OLAP state (all three conditions mentioned below hold).
- When “~25 MB” binary target is non-negotiable dogma.
- When a data team operates DuckDB cluster independently of the monolith.

#### Option C — Dedicated K8s service (Deployment + Service + PVC)

Same as B but formalized in Helm chart. Not justified today: `sofia-helm` chart does not yet formalize `gratia-db`, so jumping to Helm for DuckDB when the monolith **is** the AI service is premature. Revisit if A and B fail in real production.

### When it scales fine (A) and when it breaks (migrate to B)

Option A **breaks** only if **all three** hold simultaneously:

1. **Real HA with N ≥ 2 active pods** behind load balancer (not stand-by replicas).
2. **OLAP with shared state:** materialized file (e.g. precomputed `usage_log` view) several pods must read consistently.
3. **Concurrent writes between pods** on that state.

All three together are an anti-pattern avoided by design: materialization job (nightly cron) runs **once** via distributed lease, resulting `.duckdb` file mounted read-only on other pods. That works with A.

If the scenario cannot be avoided (1)+(2)+(3), migrate to B. Migration is **non-destructive for application code:** `Engine.Query/Exec/Attach` unchanged, only DSN changes. Same tools (`parquet_query.go`, `sql_query.go`, etc.), same auth, same metrics.

### Concrete multi-replica frictions for A and mitigations

| # | Friction | Mitigation from day 1 |
|---|----------|------------------------|
| 1 | Each pod has its own DuckDB. Replica A says “last materialization 5 min ago”, B says “7 min ago”. | OLAP endpoints declare freshness: `?freshness=realtime` → PG; `?freshness=cached` → DuckDB. Default = `realtime`. Client decides. |
| 2 | Heavy query runs up to N times (each pod tries materialization). | Existing rate-limit in `internal/middleware/dynamic_ratelimit.go` extended with `duckdb_*_queries_per_minute`. |
| 3 | PG → DuckDB replication job runs once per pod → 3× compute. | Distributed lease in `internal/jobs/scheduler.go`. Simpler alternative: run job on first-starting pod and mount resulting `.duckdb` read-only on others via PVC — second option already implies B, so real HA replica should plan B migration. |
| 4 | Cold-start multiplied by N rotating pods (Air rollout, HPA, kubectl rollout). | Pre-warm in `internal/duckdbsvc/init.go` with `extension_loader.go` calling `INSTALL httpfs; LOAD httpfs;` etc. on first use and cache. Amortized cost. |
| 5 | CGO breaks original static-build. | Document exception in `AGENTS.md` §1: target revised ~25 MB → ~50 MB. Acceptable in 2026; not in 2023. |

### A → B migration pattern (no code rewrite)

```go
// internal/duckdbsvc/engine.go
type Config struct {
    Mode       string  // "inproc" | "sidecar"
    DSN        string  // "?memory=true" or "./olap.duckdb" or "postgres://duckdb:..."
    Extensions []string
}

func New(ctx context.Context, cfg Config) (*Engine, error) {
    switch cfg.Mode {
    case "inproc":
        return newInProcess(ctx, cfg)
    case "sidecar":
        return newSidecar(ctx, cfg)
    }
}
```

Migrate A → B = change `DUCKSVC_MODE=inproc` to `DUCKSVC_MODE=sidecar` + `DUCKSVC_DSN=postgres://…` + start sidecar. Zero recompilation of tools.

### Verdict

| Phase | Execution mode | Reason |
|------|----------------|--------|
| **1 — Text-to-SQL on Parquet/CSV/JSONL on S3** | **A in-process** (interactive queries) + **queue** for introspection/materialization on upload | Interactive queries are sync; upload introspection async via `background_jobs`. |
| **2 — Text-to-SQL on external warehouses** | **A in-process** (short queries) + **queue** for long query cache | Snowflake/BigQuery/Databricks per-process without shared state. Queries >5s queued and cached. |
| **3 — OLAP usage_log** | **A in-process** + **queue** with distributed lease | SKIP LOCKED already guarantees single writer. HA multi-replica covered without sidecar. |

Dedicated K8s (Option C) ruled out for now: no formal Helm chart for current gratiamesh services; adding one only for DuckDB would be premature.

---

## Coordination with `background_jobs` — when yes and when no, by use case

This subsection details synergy between in-process DuckDB (Option A) and the monolith’s durable `background_jobs` queue. Refinement of the prior verdict — does not contradict — and specifies **which work goes which path**.

### General pattern

```
                     ┌──────────────────────────────────────┐
                     │ background_jobs + SKIP LOCKED        │
                     │  - OlapRefreshUsageLogJob (lease)    │
                     │  - ParquetIngestInspectJob (upload)  │
                     │  - WarehouseQueryCacheJob            │
                     └────────────────┬─────────────────────┘
                                      │ writes
                                      ▼
                     ┌──────────────────────────────────────┐
                     │ DuckDB in-process                    │
                     │  - olap.usage_log                    │
                     │  - olap.parquet_inspect              │
                     │  - olap.warehouse_cache              │
                     │  - read_parquet('s3://...') direct   │
                     └────────────────┬─────────────────────┘
                                      ▲
                                      │ sync read
                                      │
                     ┌──────────────────────────────────────┐
                     │ handlers + agent tools               │
                     │  - GET /api/v1/usage/olap/*          │
                     │  - tool parquet_query                │
                     │  - tool warehouse_query              │
                     └──────────────────────────────────────┘
```

**Mental model** same as monolith elsewhere:

- **Queue (`background_jobs`)** for **async** work that must not block the user: refresh, ingest, materialization, cache.
- **In-process direct** for **sync** work Eino middleware decides dynamically inside chat flow.

### Case A — Periodic PG → DuckDB replication (Phase 3) → **via queue, yes**

`OlapRefreshUsageLogJob` is the flagship case. Fits existing pattern (`SyncKnowledgeS3Job`, `SyncKnowledgeDriveJob`, `ReindexEmbeddingsJob`):

- `kind = 'OlapRefreshUsageLogJob'` registered in `migrations/00021_background_job_kind_policy.sql`.
- Trigger: cron via `internal/jobs/scheduler.go` (same as `SyncKnowledgeS3Job`).
- Worker `worker_olap_refresh.go`:
  ```go
  func (j *OlapRefreshJob) Run(ctx context.Context) error {
      engine := duckdbsvc.Get()
      sql := `COPY olap.usage_log FROM postgres_scan(
          'SELECT user_id, model_id, prompt_tokens, completion_tokens,
                  latency_ms, created_at, source
             FROM gratia.usage_log
            WHERE created_at > now() - interval ''30 days''')`
      return engine.Exec(ctx, sql)
  }
  ```
- Critical benefit: **SKIP LOCKED already guarantees single writer among N monolith replicas**. Makes Option A viable in HA multi-replica **without sidecar**. Friction #3 (nightly job run 3×) disappears with the queue.

### Case B — Parquet file introspection on upload (Phase 1) → **via queue, yes**

When user uploads `ventas_2025.parquet` (2 GB) to knowledge, you do not want `DESCRIBE + SUMMARIZE` during HTTP request. Materialize schema, row_count, column stats once:

- `kind = 'ParquetIngestInspectJob'`.
- Worker `worker_parquet_inspect.go` runs DESCRIBE and saves result in `parquet_knowledge_files.columns_json + row_count + last_refreshed_at`.
- **Idempotent and retry-safe:** re-runnable after crash without corrupting state. Queue provides that free.
- Same pattern as `IngestKnowledgeDocumentJob` (Tika extract + chunk) but for Parquet path.

### Case C — Cache of heavy warehouse queries (Phase 2) → **via queue for cache, NO for direct query**

If Snowflake query takes 30s and user asks often, queue + cache removes absurd latency:

- `kind = 'WarehouseQueryCacheJob'`.
- Worker `worker_warehouse_cache.go` runs heavy SQL against Snowflake/BigQuery/Databricks and dumps result to `olap.warehouse_cache`.
- OLAP endpoint serves from DuckDB instead of hitting warehouse every request.
- Short warehouse queries still go inline (next case).

### Case D — Interactive queries during chat (Phase 1 + 2) → **NOT via queue**

What **must not** go through the queue. Three reasons:

1. **User expects immediate answer.** Chat cannot wait for job + polling. UX requires sync inside generation flow.
2. **Eino middleware decides what to run.** `adk_rag.go` decides per prompt if vector RAG, structured RAG, or another tool. Dynamic, not schedulable.
3. **Latency is the metric.** 200ms SQL to Snowflake gains nothing from queueing — only overhead (write PG, wait pickup, execute, return to handler).

These queries go **inline** from `internal/tools/parquet_query.go` and `internal/tools/warehouse_query.go`, run against singleton `Engine` (in-process), return directly to agent flow.

### Honest limitations of the queue approach

1. **SKIP LOCKED gives “at least one”, not “exactly one for job lifetime”.** If job lasts 5 min and another runner starts at 4:55, it may try to grab and block. For real deduplication, add `UPDATE ... SET locked_until = now() + interval 'X min'` guards. Same pattern as `internal/jobs/runner.go` for long jobs.
2. **DLQ stores large results.** If OLAP query returns 100k rows and fails, DLQ stores JSON. For heavy jobs write result to `olap_*` and leave DLQ only a pointer.
3. **Job runner shares process memory.** Heavy OLAP queries (load 1M rows in heap) share memory with binary. OOM kills monolith. Options: cap `runtime.GOMAXPROCS`, or run worker as separate process (`cmd/olap-worker/main.go`) — latter is already Option C.
4. **Reaper must clean old results.** Otherwise `background_jobs` grows forever with stale caches/materializations.

### Concrete repo changes when implemented

| File | Change |
|---|---|
| `migrations/00021_background_job_kind_policy.sql` | Add `OlapRefreshUsageLogJob`, `ParquetIngestInspectJob`, `WarehouseQueryCacheJob` |
| `internal/jobs/worker_olap_refresh.go` | Worker with `COPY FROM postgres_scan(...)` |
| `internal/jobs/worker_parquet_inspect.go` | Introspection worker |
| `internal/jobs/worker_warehouse_cache.go` | Warehouse cache worker |
| `internal/jobs/scheduler.go` | Cron for `OlapRefreshUsageLogJob` (nightly) + `ParquetIngestInspectJob` (on upload) |
| `internal/duckdbsvc/engine.go` | Singleton with `sync.Once` for any worker |
| `internal/tools/{parquet_query,warehouse_query}.go` | Sync in-process, no queue |
| `internal/handlers/` | OLAP endpoints with `?freshness=realtime|cached` |

### Consolidated verdict

| Case | Via queue | Why |
|------|-----------|-----|
| Nightly PG → DuckDB refresh | ✅ | SKIP LOCKED solves HA. Free DLQ. |
| Parquet introspection on upload | ✅ | Async schema materialization. Retry-safe. |
| Heavy Snowflake/BigQuery query cache | ✅ | For queries >5s; short ones inline. |
| Agent interactive query to Parquet on S3 | ❌ | Sync, dynamic Eino decision, latency matters. |
| Agent interactive query to Snowflake/BigQuery | ❌ | Sync, dynamic decision, latency matters. |

“In-process Option A + queue for materialization” **turns HA multi-replica into solved problem without sidecar**. Strengthens Option A vs initial “Execution mode” section.

---

## What the three opportunities are NOT

| Common temptation | Why reject |
|----------------|--------------------|
| “Replace PostgreSQL with DuckDB” | PG is transactional + vector store + job queue. DuckDB is mono-writer OLAP-only. Breaks `AGENTS.md` §1. |
| “Migrate embeddings to DuckDB” | pgvector with HNSW + RRF + `pg_trgm` is mature. Change breaks `EinoHybridRetriever` and PR `feat/rag-fase2-adk-streaming`. |
| “Migrate Bifrost ConfigStore to DuckDB” | Bifrost OSS stores config in shared PG. Moving breaks DLQ + reconciler. |
| “Use DuckDB as event store” | `background_jobs` with SKIP LOCKED is the chosen pattern. DuckDB is not server-side. |
| “DuckDB for critical runtime serving” | Add ~30 MB to distroless binary (if CGO) or lose Parquet streaming (if pure-Go). Cost > benefit if not analytic. |
| “One mega-function covering all three” | Each opportunity has different risk profile (SQL security, S3 cold-start, replication). Better separate capabilities with own adoption. |

---

## Risks common to all three opportunities

1. **Binary size:** official Go binding (`github.com/marcboeker/go-duckdb`) requires CGO. Pure-Go alternative (`pure-go-duckdb`) exists but without Parquet streaming. Binary decision: +25 MB (CGO) vs lose feature 1.
2. **Cold-start:** first query loads extensions (`httpfs`, `aws`, `postgres_scanner`), compiles plans, materializes catalogs. In in-process sidecar negligible; remote sidecar needs pre-warm.
3. **SQL security:** current LLMs generate SQL almost always correct but with subtle bugs (cross joins, lost aliases, SQLi comments). Validation **with AST parser**, not regex. Same lesson as current `probe.go`.
4. **Operational cost:** if agent learns to launch heavy queries “because it can”, cost-per-second Snowflake bleeds. Need: rate limit per datasource + budget per organization + circuit breaker.
5. **Multi-replica operation:** in-process means state per replica. Enterprise production path is sidecar (official `duckdb/duckdb` image) or managed MotherDuck.
6. **Observability:** DuckDB queries do not appear in `pg_stat_statements` or `pg_stat_activity`. Add specific OTel tracing (DuckDB extensions expose parseable `EXPLAIN ANALYZE`).

---

## Fit with ethical principle

`docs/OPEN_SOURCE_STRATEGY.md` §0 sets person-centered AI + anti-monopoly + transparency. All three opportunities reinforce that direction:

- **Opportunity 1 (Parquet/CSV)** democratizes access to tabular data that used to need a data engineer (ETL + warehouse + BI). Agent as accessibility layer.
- **Opportunity 2 (Text-to-SQL)** reduces dependence on single BI vendors. Snowflake, BigQuery, or Databricks interchangeable from agent view; user not locked in.
- **Opportunity 3 (owned OLAP)** gives operator real visibility of cost/latency/usage without sending telemetry to external SaaS. Compatible with “Self-hosted / Sovereignty” segment.

All three respect subsidiarity: each capability activates only if operator configures it (DuckDB extensions load on demand; GratiaMesh without DuckDB config does not load them).

---

## One-line summary per opportunity

| # | Opportunity | One line |
|---|-------------|-----------|
| 1 | SQL over Parquet/CSV/JSONL on S3 | Agent answers analytic questions on tabular datasets without losing structure and without ETL. |
| 2 | Text-to-SQL over external warehouses | One engine covers Snowflake + BigQuery + Databricks + MotherDuck without five connectors. |
| 3 | In-process OLAP over owned data | Heavy aggregations on `usage_log` and `chat_messages` PG solves expensively; DuckDB in milliseconds. |

---

## Cross-references in the repo

- `AGENTS.md` §1 — “single PostgreSQL datastore” principle (compatible with DuckDB as adjacent layer).
- `docs/RAG_ARCHITECTURES_ANALYSIS.md` §Structured RAG (L337, L468, L502) — explicit Text-to-SQL demand.
- `docs/KNOWLEDGE_SOURCES_PLAN.md` L33 — connector roadmap; Snowflake/BigQuery/Databricks listed as target.
- `docs/EINO_RESEARCH_AND_PLAN.md` §E5 — per-agent `rag_mode`; inspiration for `query_mode` (sql | vector | graph | hybrid).
- `TODO.md` L70, L88 — Text-to-SQL pending.
- `STATUS.md` §Dev operations — natural place for DuckDB note.
- `gratia-backend/internal/tools/{graph,search}.go` — agent tool pattern with validation + metrics + traces.
- `gratia-backend/internal/datasources/probe.go` — SQL validation + safe read pattern.

---

*No action plan. This document describes the “what” and “why”; the “how” and “when” live elsewhere.*