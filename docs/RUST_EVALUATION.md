# Rust evaluation in GratiaMesh (vs Go)

> **Date:** 2026-07-17  
> **Status:** current decision — **do not migrate** the Go platform to Rust  
> **Scope:** strategic evaluation (migration, greenfield, hybrid, agent sidecar)

This document formally closes the question "is it worth rewriting GratiaMesh in Rust?". It does not estimate duration; it uses the repo matrix (Complexity / ~LOC / risk / surface / verification). See [`AGENTS.md`](../AGENTS.md) §14.

---

## 1. TL;DR / verdict

**Do not migrate the Go platform to Rust.**

GratiaMesh aligns with its product differentiator: Go monorepo with api/worker pods, Astro UI embedded in api, Bifrost + PostgreSQL + Eino orchestration. A rewrite would be **Complexity XL / ~40–60k+ LOC / high risk**, with no evidence that the bottleneck is the Go runtime. Dominant cost is LLM, I/O to PostgreSQL/S3/Tika, and network.

**Rust as a complement (hybrid):** only if profiling shows CPU-bound hot paths (e.g. bulk chunking, parsers, DuckDB helpers in the worker). Not as a replacement for the API or agent runtime.

| Scenario | Decision |
|-----------|----------|
| A — Full rewrite Go → Rust | **Reject** |
| B — Parallel Rust greenfield | **Reject** |
| C — Hybrid Go + Rust crate on measured hot path | **Tactically acceptable** (conditional) |
| D — Rust sidecar for agents only | **Reject** (except non-prod experiment) |

---

## 2. Go baseline

| Dimension | State |
|-----------|--------|
| Backend | Go 1.26.8+ platform (monorepo, api/worker roles), Chi, sqlc + pgx, Goose |
| AI orchestration | `cloudwego/eino` (ADK, leaf/chain/supervisor graphs, streaming) |
| LLM | Bifrost OSS (separate process; HTTP client in `internal/llmgateway`) |
| Datastore | PostgreSQL 17 + pgvector + `background_jobs` |
| UI | Embedded Astro (`go:embed` → distroless) |
| Roles | `api` (~62 MB, `CGO=0`) vs `worker` (~150–180 MB, CGO + DuckDB) |
| Estimated LOC (2026-07) | ~39k prod + ~12k tests + ~10k sqlc generated |
| OSS positioning | [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md): Open Core on **Go binary**; Python archived in `legacy/python-v1/` |

Most expensive packages to port: `handlers` (~15k), `knowledgesvc` (~9k), `llmgateway`, `agentrun` / `agents`, `jobs`, `dataagent`.

```mermaid
flowchart LR
  subgraph keep [Keep without rewrite]
    UI[Astro embed]
    API[Go API Chi]
    Worker[Go Worker jobs]
    Eino[Eino agents]
    Bifrost[Bifrost sidecar]
    PG[(PostgreSQL)]
  end
  subgraph rustMaybe [Rust only if profiling justifies]
    Hot[Hot path crate]
  end
  UI --> API
  API --> Eino
  API --> Bifrost
  Worker --> PG
  API --> PG
  Worker -.->|optional FFI or subprocess| Hot
```

### Critical dependencies (port blockers)

| Dependency | Role | Impact on Rust |
|-------------|-----|-----------------|
| **`cloudwego/eino`** | Agent DAGs, ADK, ReAct, streaming, tools | **Blocker** — no drop-in equivalent; full semantic rewrite |
| **Bifrost** (HTTP) | Multi-provider proxy, embeddings, ConfigStore in PG | Keep sidecar; reimplementing client is viable |
| **pgx + sqlc + Goose** | Typed CRUD, embedded migrations, vector codec | Mature Rust ecosystem; does not justify migration |
| **DuckDB (worker CGO)** | Data agents SQL | Already breaks static-pure; `duckdb-rs` does not remove FFI |

---

## 3. Potential benefits vs workload reality

| Benefit | Relevance in GratiaMesh | Note |
|-----------|--------------------------|------|
| Memory / no GC pauses | Low–medium | I/O + LLM-bound workload; Go GC is not the current pain |
| Compile-time safety | Medium | Go is already memory-safe; Rust adds ownership, not automatic "more product security" |
| Small static binary | Low | Already met with `CGO_ENABLED=0` + distroless (~25–62 MB api) |
| Concurrency without data races | Medium | Go + `make test-race` covers the model; Rust enforces at compile time |
| Native vector ecosystem (Qdrant, LanceDB) | Low | GratiaMesh bets on **pgvector in-PG**; see [`PLAN_VECTOR_STORE_PROVIDERS.md`](PLAN_VECTOR_STORE_PROVIDERS.md) |
| OSS "cool factor" | Low–medium | May attract a niche; fragments stack and contribution curve |

**What Rust does not fix:** chat latency, RAG quality, token cost, Bifrost maturity, or governance roadmap (RBAC / OIDC / OWL). Those are product levers in [`PUBLIC_ROADMAP.md`](../PUBLIC_ROADMAP.md) and private `PRODUCT_STRATEGY.md`.

---

## 4. Risks and blockers

1. **Eino blocker.** No drop-in equivalent to `cloudwego/eino` with the API/semantics used in `agentrun` / `agents`. Rust alternatives (`adk-rs`, `echo-agent`, `juncture`, etc.) are early or different models: implies rewriting orchestration + regressions in SSE / tool-calling / multimodal.
2. **Second language rewrite.** The product already migrated from Python (`legacy/python-v1/`) to Go. Another runtime migration consumes roadmap without measurable user value.
3. **Loss of velocity.** ~40k LOC + Goose migrations + E2E Playwright tied to the Go binary. Toolchain (Air, sqlc, Makefile, `go-*.mdc` rules) is optimized for Go.
4. **Product / OSS.** GTM and docs sell a Go monolith; two languages in the core complicate contributions and releases.
5. **Worker CGO / DuckDB.** The worker already breaks the "static pure" ideal; Rust does not remove that complexity (bindings remain FFI).
6. **Protocol parity.** `/v1/chat/completions` has documented edge cases (Roo Code, `attempt_completion`, usage in SSE, multimodal). Rewriting them is high regression risk.

---

## 5. Component-by-component matrix

| GratiaMesh component | Plausible Rust equivalent | Difficulty | Recommendation |
|----------------------|----------------------------|------------|---------------|
| Chi HTTP + middleware | axum / tower | S | Do not port |
| sqlc + pgx | sqlx / SeaORM + tokio-postgres | M | Do not port |
| Goose migrations | refinery / sqlx migrate | S | SQL schema reusable; runtime irrelevant |
| Auth Argon2id + JWT | `argon2` + `jsonwebtoken` | S | Easy parity if ever needed |
| S3 / SeaweedFS | aws-sdk-rust | S | Do not port |
| Bifrost HTTP client | reqwest + SSE | M | Keep Go client |
| **Eino agent graphs** | adk-rs / echo-agent / custom | **XL** | **Keep Go** |
| SSE chat proxy | axum SSE | L | Keep Go (edge cases) |
| `background_jobs` SKIP LOCKED | sqlx + tokio | M | Keep Go |
| `vectorrepo` RRF CTE | identical SQL | S | SQL portable; runtime irrelevant |
| `knowledgesvc` (Tika, Drive, Git, …) | reqwest + git2 + Google APIs | L | Keep Go |
| DuckDB data agents | duckdb-rs | M | Future hybrid candidate (after profiling) |
| `go:embed` UI | `include_dir!` / rust-embed | S | Irrelevant |
| OpenAPI runtime from router | utoipa | M | Keep Go |
| OTel / Sentry / Prometheus | mature crates | S | Do not port |
| CLI (`gratiamesh-cli`) | clap | M | Keep Go (same language as API) |

---

## 6. Scenarios evaluated

### A — Full Go → Rust rewrite

| Dimension | Value |
|-----------|-------|
| Complexity | XL |
| ~LOC | 40–80k (incl. tests and parity) |
| Risk | high |
| Surface | all `gratia-backend/` + Docker/Makefile/CI |
| Verification | current Go suite + E2E Playwright + chat/RAG parity harness |

**Decision: reject.** Opportunity cost vs P0 features (governance, RAG quality, compliance).

### B — Rust greenfield (parallel product)

Same conclusion as A, worse: two codebases, two release trains, schema drift and OpenAI-compatible protocol drift.

**Decision: reject.**

### C — Hybrid: Go core + Rust crates on hot paths

Pattern: subprocess or C-ABI (`cdylib`) invoked from worker/api.

Candidates **only after benchmark** (`pprof` / flamegraph showing CPU in own code):

- CPU-bound parsing / chunking at scale
- DuckDB / Parquet transformation helpers
- future external vector connectors (if the providers plan requires them)

| Dimension | Value |
|-----------|-------|
| Complexity | M–L per crate |
| ~LOC | ~200–2k per scoped crate |
| Risk | medium (FFI, dual builds, debug) |
| Surface | worker or isolated library; **not** `agents/` / `agentrun` in the first iteration |
| Verification | parity tests + `make test` / worker smoke |

**Decision: acceptable as a tactical option, not strategic.**

### D — Rust sidecar for agents only

Replace Eino with a Rust framework via gRPC/HTTP. Duplicates runtime, breaks the "one binary" model, adds latency and operational surface.

**Decision: reject**, except isolated non-prod experiment with no product commitment.

---

## 7. Reopening criteria

Reconsider Rust (scenario **C** only, or in extremis A) **if and only if** all of the following hold:

1. **Profiling evidence:** flamegraph / `pprof` shows a significant CPU threshold in own code (not waiting on LLM/network/PG).
2. **Scoped footprint:** crate with stable API, without touching `internal/agents` or `internal/agentrun` in the first delivery.
3. **Parity:** golden / property tests proving functional equivalence with the Go path.
4. **Operations:** documented Makefile target + worker image; no degradation of distroless story for `api` role.
5. **Product:** written justification in issue/PR linking this document and user metrics (p95, cost, precision@k), not language preference.

Without those criteria, "port to Rust" issues/PRs for the core are **out of scope**.

---

## 8. Actionable recommendations

1. **OSS core language = Go.** Do not open rewrite work without a measured business case (this document is the reference).
2. **Invest in product, not language.** P0 items in [`PUBLIC_ROADMAP.md`](../PUBLIC_ROADMAP.md) yield more than any theoretical Rust gain.
3. **Measure what matters:** chat p95 latency (LLM + RAG), precision@k, token cost, `api` image size — not HTTP framework microbenchmarks.
4. **If proposing a Rust crate:** apply the §7 checklist before designing FFI.

---

## 9. References

| Resource | Use |
|---------|-----|
| [`AGENTS.md`](../AGENTS.md) | Stack, conventions, estimation matrix |
| [`STATUS.md`](../STATUS.md) | Feature status (chat, RAG, ADK, graph) |
| [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) | Open Core on Go binary |
| PRODUCT_STRATEGY.md (private) | Product prioritization |
| [`gratia-backend/go.mod`](../gratia-backend/go.mod) | Dependencies (Eino, pgx, Chi, …) |
| [`.cursor/rules/go-build.mdc`](../.cursor/rules/go-build.mdc) | Static binary, distroless, release flags |
| [`PLAN_VECTOR_STORE_PROVIDERS.md`](PLAN_VECTOR_STORE_PROVIDERS.md) | Rust stores (Qdrant/LanceDB) as external providers, not monolith rewrite |