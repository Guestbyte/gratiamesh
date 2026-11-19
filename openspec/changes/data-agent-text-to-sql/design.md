# Design

## Context

See `proposal.md` for why. Current code reality:

- Tables + validator + DuckDB backend exist (`migrations/00030`, `internal/dataagent`).
- `Agent.Boot` returns a **stub** schema; `Agent.Answer` emits `SELECT * FROM data LIMIT N` and never calls the LLM despite `llm_id` on the row.
- `handlers.DataAgentRegistry` is documented as set in `Server.Run` but **never assigned** → `/ask` always 503.
- API binary is `CGO_ENABLED=0` (no DuckDB); worker builds with DuckDB. Ask must run on worker.
- Console: Build → Data Agents list + create modal + Ask modal that dumps JSON into a `<pre>`.
- Eval framework targets `agent` | `llm` only; not `data_agent`.

Constraint: keep single-table `data` jail and AST validator; do not merge into eino ReAct tools in this change.

## Goals / Non-Goals

**Goals:**
- Working NL→SQL→rows path in admin (and API) with real schema + LLM.
- Safe repair loop, truncation flag, real timeouts.
- Admin UX that operators can trust (SQL visible, truncated clear, history).
- Thin eval for result values.
- Feature-surface checklist filled (done / N/A / deferred).

**Non-Goals:**
- Multi-CSV views / Olist-style joins across many tables.
- `list_tables` / `describe_table` / `run_sql` ReAct tools.
- Warehouse connectors.
- Full knowledge→DuckDB materialisation (keep stub status explicit in UI).

## Decisions

### D1 — Ask execution: API enqueues / proxies to worker (not DuckDB on api)

**Choice:** Keep DuckDB only on worker. Prefer **internal HTTP forward** from api → worker ask endpoint (service URL env, e.g. `GRATIA_WORKER_INTERNAL_URL`) with the user JWT or a short-lived internal token; fallback design: `background_jobs` kind `data_agent_ask` + poll (worse UX latency).

**Alternatives:** (a) load DuckDB on api — breaks distroless/CGO split; (b) always 503 on api — current broken state.

**Bare/compose:** document that Ask requires worker healthy; health/ready should expose data-agent registry status on worker.

### D2 — Wire registry on worker boot

In worker role startup: `NewRegistry(loader)` → `LoadAll` → `handlers.DataAgentRegistry = reg` (or inject via server deps). Reload on create/update/delete of enabled agents (best-effort: invalidate one id; full reload acceptable for V1 if agent count is small).

### D3 — SQL generation = single LLM call + optional repair, not ReAct tools

Prompt package includes: system instructions (SELECT-only, table `data`, LIMIT discipline, no invent columns), `schema_json`, `schema_hints`, user question. Parse model output as fenced SQL or raw SELECT. Validate → Query. On failure, one repair message with error. Cap attempts at `max_repair` (default 2 repairs → 3 total generations).

**Why not tools:** with one table, describe/list tools burn tokens; schema is known at boot. Revisit only if multi-table lands.

### D4 — Schema detection

DuckDB: `DESCRIBE data` / `PRAGMA table_info` + `SELECT COUNT(*) FROM data` inside Boot after materialise. Persist UPSERT to `data_agent_schemas`. Expose on `GET /data-agents/{id}`.

### D5 — Truncation

Request `max_rows+1` from engine (or stop after N+1 in scan); return at most `max_rows` rows; set `truncated` bool on `AnswerResult` + persist on invocation if column added (or pack into existing JSON later). Prefer additive JSON field first; migration for `truncated` column optional.

### D6 — Timeouts

Compose deadlines: outer ask context = `max_query_time_ms` + LLM budget (e.g. 30s per generation × attempts) clamped to platform max (e.g. 60–90s). Engine Query uses `max_query_time_ms` (today hardcoded 30s — fix).

### D7 — `schema_hints` storage

Add optional text/JSONB on `data_agents` via Goose migration (`schema_hints TEXT`) rather than overloading `description`. UI textarea. Inject into prompt only.

### D8 — Eval

Minimal path: new suite `target_kind=data_agent` + `target_data_agent_id`, judge `contains` / custom “all expected values present in flattened row strings”. Defer LLM-as-judge for data agents. Seed 3–5 fixture cases on a tiny CSV in tests (not Olist).

### D9 — Usage attribution

Each generation/repair Call through Bifrost with metadata `source=data_agent_ask`, `data_agent_id=…` so FinOps can filter.

## Functional flow (runtime)

```
Admin Ask
  → API POST /data-agents/{id}/ask
  → (if no local registry) forward to worker
  → Registry.Get(id)
  → Answer(question):
       1. Build prompt(schema, hints, question)
       2. LLM → sql_candidate
       3. Validate(sql) ──fail──► repair loop (≤N) or return sqlValid=false
       4. Backend.Query with timeout
       5. Scan ≤ max_rows; set truncated if N+1
       6. Return AnswerResult
  → async persistInvocation
  → JSON to UI
```

Boot (worker):

```
Load enabled agents → materialise source → DESCRIBE+COUNT → UPSERT schema
→ status ready|failed + last_error
```

## Admin UX flow

### A. List (`/admin/build/data-agents`)
- Table: name, indicator, source type, status (`draft`/`ready`/`failed`), actions Ask | Edit | History | Delete.
- Filters unchanged (search, source, status).
- Badge/tooltip when worker ask path unhealthy (optional strip).

### B. Create / Edit
1. Name, indicator, description.
2. Source type → path / delimiter / knowledge id (knowledge: warn “materialisation stub” until implemented).
3. LLM select (required).
4. **Schema hints** textarea (examples: “customer_id is per-order; use customer_unique_id for people”).
5. Validator JSON advanced (max_rows, max_query_time_ms).
6. Enabled toggle → Save.
7. On save: API persists; worker reload boots agent; UI polls/refreshes until `ready` or shows `last_error`.

### C. Schema panel (detail or side of Ask)
- Columns table from `schema_json` + row_count + detected_at.
- Empty if draft/failed.

### D. Ask playground
1. Open Ask on a `ready` agent (disabled otherwise with reason).
2. Question textarea + Run.
3. Result layout:
   - Status line: duration, row count, truncated badge, repair attempts.
   - SQL panel (copy button).
   - Results table (first N columns scrollable).
   - Error callout if sqlValid=false or engine error.
4. Does **not** invent natural-language “short answer” in V1 (rows + SQL are the product); optional LLM narrative is deferred (ponytail).

### E. Invocations
- Drawer/modal: last 50 asks — question, sqlValid, duration, error, truncated.
- Click row → expand SQL.

### F. Delete
- `gmConfirm` danger → DELETE → list refresh.

## Phasing (implementation order)

| Phase | Scope | Complexity / ~LOC / risk |
|-------|--------|---------------------------|
| **P0** | Wire registry on worker + API→worker ask handoff; stop 503 | `M` / ~200–400 / medium (routing) |
| **P1** | Real Boot DESCRIBE; LLM SQL; validate; truncated; timeouts; usage_log | `L` / ~500–800 / medium |
| **P2** | Repair loop; schema_hints migration + UI; Ask result layout + invocations UI | `M` / ~300–500 / low–medium |
| **P3** | Eval target data_agent + 3 fixture cases; Prom counters; gm_*/CLI surface | `M` / ~300–500 / medium (eval schema) |

Overall change: **L–XL** if all phases; ship P0+P1 as first vertical slice.

## Feature surface coverage (plan)

| Surface | Plan |
|---------|------|
| API / handlers | Extend ask response; hints on CRUD |
| Audit | create/update/delete already should Record — verify; ask stays in invocations |
| Dashboard KPIs | Optional count of data_agents ready — **defer** if not already there |
| Prometheus | `data_agent_ask_total{result=}` + latency histogram — **P3** |
| Grafana | N/A until Prom — **defer** |
| Assistant `gm_*` | list/get/ask — **P3** |
| CLI | `gratiamesh api` escape documented; optional `get data-agents` — **P3** |
| Usage | **P1** required |
| Docs | PRODUCT_MAP + STATUS + this OpenSpec — **P1** |

## Risks / Trade-offs

- [Ask latency] → LLM + optional repairs; mitigate with attempt cap and UI spinner + duration.
- [API/worker split bugs] → explicit 503/502 messages; e2e smoke on compose.
- [LLM invents columns] → schema-only prompt + validator; repair on “column not found”.
- [Timeout too short for LLM+SQL] → separate LLM vs engine budgets.
- [Knowledge source still stub] → UI warning; do not claim NL→SQL over knowledge until materialise exists.
- [Eval flaky] → tiny deterministic CSV fixture; avoid live Olist.

## Migration Plan

1. Deploy worker with registry wiring (P0) — Ask starts working only after P1 LLM (or keep stub until P1 lands in same release).
2. Ship P0+P1 together preferred: avoid “Ask returns SELECT *” regression window in production messaging.
3. Migration for `schema_hints` (+ optional `truncated` on invocations) — backward compatible defaults.
4. Rollback: feature flag `GRATIA_DATA_AGENT_LLM=0` falls back to stub SQL for emergency (optional); registry wiring stays.

## Open Questions

- Prefer sync HTTP forward vs job+poll for ask? **Default: sync forward** unless worker networking forbids it in some profiles.
- Should Ask also return a short NL summary? **Default: no** in V1 (SQL+table only).
- Edit modal vs create-only today — implement edit in P2 with same form.
