# Tasks

## 1. P0 — Registry + ask reachability

- [ ] 1.1 Wire `dataagent.Registry` on worker boot (`LoadAll`, assign `handlers.DataAgentRegistry`) and verify worker `/health` or dedicated ready path shows registry booted
- [ ] 1.2 Implement API→worker ask handoff (`GRATIA_WORKER_INTERNAL_URL` or existing internal base) and verify ask from api pod no longer returns 503 when worker is up
- [ ] 1.3 Reload/invalidate registry entry on data-agent create/update/delete (or full reload) and verify new agents become askable without process restart
- [ ] 1.4 Add/adjust Go tests for 503 vs forward paths; run `go test ./internal/handlers/ -run DataAgent` and `./internal/dataagent/`

## 2. P1 — Real schema + LLM SQL + safety knobs

- [ ] 2.1 Implement Boot DESCRIBE + COUNT on DuckDB backend; persist UPSERT to `data_agent_schemas`; verify GET agent returns real columns (not stub JSON)
- [ ] 2.2 Add SQL generator using agent `llm_id` via Bifrost (`schema` + question → SELECT); unit-test parse of fenced/raw SQL
- [ ] 2.3 Replace Answer stub with generate → Validate → Query; verify validator still rejects non-SELECT / non-`data` tables
- [ ] 2.4 Implement N+1 truncation (`truncated` on `AnswerResult`) and honor `max_query_time_ms` on engine Query; verify unit tests for both
- [ ] 2.5 Attribute LLM usage (`usage_log` metadata `source=data_agent_ask`) and verify a successful ask leaves usage and invocation rows
- [ ] 2.6 Document P1 behavior in `STATUS.md` / `docs/PRODUCT_MAP.md` (data agents section) and note knowledge source still stub

## 3. P2 — Repair, hints, admin UX

- [ ] 3.1 Add Goose migration for `schema_hints` (and optional invocation `truncated`); `make sqlc-generate`; verify CRUD round-trip
- [ ] 3.2 Implement bounded repair loop (≤3 generations) feeding SQL errors back; verify typo recovery test with fake LLM
- [ ] 3.3 Extend Console create/edit with schema hints, edit existing agent, schema preview panel; `make frontend-embed`
- [ ] 3.4 Redesign Ask modal: SQL panel, results table, truncated badge, duration/errors (no primary JSON dump); verify manual or Playwright smoke
- [ ] 3.5 Add invocations history drawer using existing list API; verify failed asks appear with errors
- [ ] 3.6 Ensure delete uses `gmConfirm`; verify cancel does not DELETE

## 4. P3 — Eval + ops surfaces

- [ ] 4.1 Add eval target kind `data_agent` (or harness) with value-contains judge; verify suite run against fixture CSV agent
- [ ] 4.2 Seed ≥3 deterministic eval cases (count, filter, “must return id rows”); verify one intentional fail case for aggregate-only answers
- [ ] 4.3 Add Prometheus counters/histogram for ask outcomes; verify `/metrics` scrape
- [ ] 4.4 Add platform `gm_*` list/get/ask (confirm on ask if required) + catalog test; update `docs/PLATFORM_ASSISTANT.md`
- [ ] 4.5 CLI: document `gratiamesh api` escape and/or add `get data-agents`; update `docs/CLI.md` / AGENTS §13 table
- [ ] 4.6 Complete feature-surface checklist rows (done / N/A / deferred) in this change’s design or STATUS

## 5. Integration check

- [ ] 5.1 Compose/bare smoke: create CSV data agent → wait ready → Ask question → see SQL + rows + invocation; capture log artifact
- [ ] 5.2 Run targeted tests: `go test ./internal/dataagent/ ./internal/handlers/ -count=1` with `DATABASE_URL` as in AGENTS.md
- [ ] 5.3 `openspec validate --change data-agent-text-to-sql` passes after any task edits

## Workflow follow-up

- Archive the OpenSpec change after P0–P2 (or full P3) lands on `main` and review is satisfied.
- Follow-up change for multi-table / ReAct SQL tools only if a real multi-source need appears.
