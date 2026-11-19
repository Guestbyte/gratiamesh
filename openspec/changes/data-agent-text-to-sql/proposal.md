# Proposal

## Why

Data Agents already have CRUD, DuckDB loading (worker), a strict SELECT-only validator, and an `/ask` API — but SQL generation is a deterministic stub (`SELECT * FROM data LIMIT N`), Boot returns a fake schema, and `handlers.DataAgentRegistry` is never wired at process boot so `/ask` returns 503 in real deployments. The admin UI promises “NL → SQL” while the runtime cannot deliver it. Closing this gap turns scaffolding into a usable governed text-to-SQL path over one tabular source, without inventing a second agent stack (no ReAct `list_tables` tools yet).

## What Changes

- Wire the data-agent registry on **worker** boot (DuckDB-capable binary) and make `/ask` reachable from the Console (API → worker handoff).
- Replace stub Boot schema with real DESCRIBE / column types + row count persisted in `data_agent_schemas`.
- Replace stub SQL generation with an LLM call (agent’s `llm_id` via Bifrost) using schema + optional `schema_hints`.
- Add bounded SQL repair (retry on validator/engine errors with the error text fed back), row truncation flag (`truncated` via N+1 fetch), and honor `max_query_time_ms`.
- Enrich Ask UX: show generated SQL, result table, truncated badge, attempt errors, and recent invocations — not a raw JSON dump.
- Add optional `schema_hints` (domain traps: join fan-out, ID semantics) on create/edit.
- Wire a minimal eval path that judges **result values** (not SQL text) for data agents.
- Document surface coverage (audit, metrics, `gm_*`, CLI escape) with done / N/A / deferred.

**Non-goals (this change):** multi-table DuckDB catalogs, ReAct tools (`list_tables` / `describe_table` / `run_sql`), warehouse proxy (Snowflake/BQ), knowledge→DuckDB materialisation beyond current stub, turning data agents into eino agents.

## Capabilities

### New Capabilities
- `data-agent-ask`: End-to-end NL→SQL→rows for a single-table data agent (boot schema, LLM SQL, validate, execute, truncate, repair, audit invocation).
- `data-agent-admin-ux`: Console Build → Data Agents flows for create/edit with hints, Ask playground, schema preview, and invocation history.
- `data-agent-eval`: Eval suite target (or harness) that scores data-agent answers by expected cell values / contains checks.

### Modified Capabilities
- *(none — no existing openspec/specs yet)*

## Impact

- **Backend:** `internal/dataagent` (Boot, Answer, generator, timeouts), `internal/handlers/data_agents.go`, worker/api boot wiring, possible internal HTTP or job for ask offload, optional migration for `schema_hints` / invocation attempt metadata.
- **LLM:** Bifrost chat via agent `llm_id` + `usage_log` attribution for `/ask`.
- **Frontend:** `admin/build/data-agents.astro` (+ i18n); `make frontend-embed`.
- **Eval:** `internal/eval` target kind or thin harness + Operate UI note.
- **Ops surfaces:** Prometheus counters for ask/success/fail; `gm_*` list/ask; CLI via `gratiamesh api` or `get data-agents` shortcut.
- **Risk:** LLM SQL quality; worker-only DuckDB; path jail; timeout budget when repair loops add LLM calls.
