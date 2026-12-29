# Operate

Use after connect + `/auth/me`. CLI or REST, same jobs.

## Permission gate

| Caller | Allowed |
|--------|---------|
| Has `ui.admin_access` | Console-equivalent ops the permission list allows |
| `operator` / chat-only | `/v1/responses` and own history. No admin CRUD |
| Missing a `*.read` | That list returns 403 — do not retry with another identity |

Writes need the matching `*.create` / `*.update` / `*.delete` / `jobs.manage` / `eval.manage`. The API is the authority.

## Playbooks

**Health / incident**

1. `/health`, `/api/v1/ready`, `/api/v1/version`
2. Failed jobs (`status=failed`)
3. Metrics overview if `metrics.view`

**Knowledge**

1. List collections, get one, list documents
2. Upload or reindex only after confirm
3. Search to verify retrieval

**Agents**

1. List / get (prompt, LLM, knowledge, tools)
2. Create/update from user-supplied JSON
3. Optional smoke: one `/v1/responses` turn

**Glossary**

1. List/get terms (`status=all` includes drafts)
2. Create, update, publish or delete only after confirm; a metric data product needs a glossary link to certify in production

**Data products (custom, multi-KB)**

1. Create a draft DP with its `attribute_schema` (schema-first), or start from discovery
2. Link each KB with its own `extract_config`: `target_fields` it owns (keep them disjoint across KBs), file filters, `mode` (`enrich_only` never creates rows), `key_normalize`
3. Preview with `materialize --dry-run`; then materialize. Rows merge on the normalized natural key; conflicts are last-write-wins
4. Certify separately; the physical records table is created at certification
5. For a SQL Data Product, link Knowledge collections to enable semantic search through `POST /api/v1/data-products/{id}/search` or `search_data_product` (MCP and agents). Do not dry-run or materialize SQL Data Products
6. External REST and MCP reads require `production` or `published`. Use the admin catalog and `test-query` to inspect drafts

**Data-level RBAC V2**

Row rules (RLS) and column PII rules (`mask|redact|block`) on data products, plus per-document ACL on knowledge. Read before changing; writes need confirm. Results a caller sees depend on their identity — do not treat a filtered result as the full dataset.

**Platform assistant**

`gratia-assistant` (`agent:gratia-assistant`) is the in-product admin copilot with the `gm_*` platform tools (glossary CRUD, data products, PII/RLS). This skill drives the instance from outside; do not confuse the two.

**Jobs**

1. List failed
2. Retry or cancel by numeric id after confirm
3. Re-list to verify

**Users / RBAC**

Only with `users.read` / `users.manage`. Creating a user may return an API key once — show it to the user, do not store it in skill files or git.

**Eval**

List datasets/suites/runs with `eval.read`. Start/cancel/schedule needs `eval.manage` and confirm.
- Deterministic judges: `exact_match`, `contains`, `not_contains` (`config.text`), `similarity`, `tool_called` (`config.tool`), `tool_not_called` (`config.tool`).
- Agent run results include redacted `response.evidence` (tools, citations, knowledge hits, quote claims); run `comparison` includes per-case `newly_failed` / `newly_passed` (capped at 50 items + `total`). Prompt-improve automatically rejects any candidate with `newly_failed > 0`.

**Vault**

List/get metadata only. Never ask the API to print secret values into the chat. Create/rotate from a file or env the user already has.

## Reporting

Return: instance version, identity, transport (cli|rest), what changed, and any 403. Keep secrets out of the summary.

## Operating Live SQL Access (Mode A & Mode B)

1. **Harden the DB role:** Use a dedicated read-only Postgres role (`USAGE` on target schemas + `SELECT` on target tables/views; zero access to Gratia's internal DB).
2. **Allow private host if internal:** Set `GRATIA_DATASOURCE_ALLOWED_PRIVATE_HOSTS` (comma-separated) for internal Postgres hosts; Gratia always blocks self-connecting to its own internal `DATABASE_URL`.
3. **Mode A (SQL Data Products):** Enable `sql_access` with `allowed_schemas` on the Connection → run `discover-dp` → review PII/Glossary/RLS → certify to `production` → bind to agent `data_product_ids`.
4. **Mode B (Direct SQL):** Bind via `context_policy.sql_connections` (requires explicit `schemas`). Effective limits are always `min(agent, connection, server ceiling)`.
5. **Inspect traces & metrics:** Check `RunTraceDialog` or `GET /api/v1/agent-runs/{id}/trace` for normalized SQL, PII masking, RLS, and latency; Prometheus exposes `gratia_sql_queries_total`, `gratia_sql_query_duration_seconds`, `gratia_sql_rate_limited_total`, and `gratia_sql_pii_events_total`.

## Model Pools

- Virtual pools live in `gratia.llms` with `provider: "gratia"` and `extra.gm.route` (`priority`, `weighted`, `fastest`, `cost`).
- Same `llm_id` can appear multiple times with distinct `reasoning_effort` (`none`, `minimal`, `low`, `medium`, `high`, `xhigh`).
- FinOps always logs the **real resolved `llm_id`** in `usage_log.llm_id` and routing trace in `usage_log.metadata`.
- Use `/pool/health`, `/pool/simulate` (0 tokens), and `/pool/pin` (emergency override) to operate pools.
- Pools cannot be used for embeddings, eval judges, decisions, or stateful `/v1/responses` (`previous_response_id`/`store: true`).
- OCR and knowledge ingestion pool calls also record `user_id`, `operation=chat`, `source=raw` and `status_code=200`; `metadata.source` identifies `ocr` or `knowledge_di`.

## Agent guardrails

- When `showExecutionSteps` is enabled, guardrail interventions appear as `guardrail_stop` steps naming the guardrail and the reason, in the execution trace and in non-streaming `POST /api/v1/agents/{id}/run` responses (`executionSteps`).
- `require_rag_citation` blocks only when a knowledge search (automatic retrieval or `search_knowledge`) returned no verified sources. Turns without a search and bare greetings such as "Hola" pass through unless the model explicitly searches. Data access remains enforced by tool permissions, data products and RBAC.
