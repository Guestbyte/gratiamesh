# REST path

Use this file when `gratiamesh` is **not** on `PATH`. Drive the instance with `curl` (or any HTTP client). Shape comes from `GET $BASE/openapi.json` for **this** version.

Set:

```bash
AUTH="Authorization: Bearer ${GRATIA_API_KEY:-$TOKEN}"
```

`-k` only for lab TLS.

## Discover

```bash
curl -fsS "$BASE/openapi.json" -o /tmp/gratia-openapi.json
curl -fsS "$BASE/docs"
```

If a path in this skill disagrees with OpenAPI, trust OpenAPI.

## Common reads

```bash
curl -fsS "$BASE/api/v1/auth/me" -H "$AUTH"
curl -fsS "$BASE/api/v1/agents" -H "$AUTH"
curl -fsS "$BASE/api/v1/llm" -H "$AUTH"
curl -fsS "$BASE/api/v1/knowledge" -H "$AUTH"
curl -fsS "$BASE/api/v1/datasources" -H "$AUTH"
curl -fsS "$BASE/api/v1/tools" -H "$AUTH"
curl -fsS "$BASE/api/v1/admin/background-jobs?status=failed" -H "$AUTH"
curl -fsS "$BASE/api/v1/users" -H "$AUTH"
```

Confirm list paths in OpenAPI if a call 404s — collection routes can differ by resource (`/api/v1/llm` vs `/api/v1/llms`).

## Common writes (confirm first)

```bash
curl -fsS -X POST "$BASE/api/v1/knowledge" -H "$AUTH" -H 'Content-Type: application/json' \
  -d '{"name":"manuals"}'

curl -fsS -X POST "$BASE/api/v1/knowledge/ID/reindex" -H "$AUTH"

curl -fsS -X POST "$BASE/api/v1/knowledge/ID/search" -H "$AUTH" -H 'Content-Type: application/json' \
  -d '{"query":"foo","limit":5}'
```

Uploads are multipart (`POST /api/v1/knowledge/upload`). Do not invent field names — read OpenAPI or the 400 body.

Deletes and user/RBAC changes need an explicit user confirmation in the conversation.

## Glossary, data products and data-level RBAC

```bash
# Glossary
curl -fsS "$BASE/api/v1/knowledge/catalog/glossary?status=all" -H "$AUTH"
curl -fsS "$BASE/api/v1/knowledge/catalog/glossary/GID" -H "$AUTH"
curl -fsS -X POST  "$BASE/api/v1/knowledge/catalog/glossary" -H "$AUTH" -H 'Content-Type: application/json' \
  -d '{"term":"Annual Premium","definition":"…"}'
curl -fsS -X PATCH "$BASE/api/v1/knowledge/catalog/glossary/GID" -H "$AUTH" -H 'Content-Type: application/json' -d '{"definition":"…"}'
curl -fsS -X POST  "$BASE/api/v1/knowledge/catalog/glossary/GID/publish" -H "$AUTH"
curl -fsS -X DELETE "$BASE/api/v1/knowledge/catalog/glossary/GID" -H "$AUTH"
curl -fsS "$BASE/api/v1/knowledge/catalog/unmatched-terms?days=30" -H "$AUTH"
curl -fsS -X POST "$BASE/api/v1/knowledge/catalog/unmatched-terms/queue" -H "$AUTH" -H 'Content-Type: application/json' -d '{"term":"…"}'
curl -fsS "$BASE/api/v1/knowledge/catalog/negative-feedback?days=30" -H "$AUTH"

# Custom schema-first data product (draft) and KB links
curl -fsS -X POST "$BASE/api/v1/knowledge/catalog/products" -H "$AUTH" -H 'Content-Type: application/json' \
  -d '{"name":"policies_claims","kind":"tabular","attribute_schema":{…}}'
curl -fsS "$BASE/api/v1/knowledge/catalog/products/PID/knowledge-links" -H "$AUTH"
curl -fsS -X PUT "$BASE/api/v1/knowledge/KB_ID/data-products/PID" -H "$AUTH" -H 'Content-Type: application/json' \
  -d '{"materialize_on_reindex":true,"extract_config":{"target_fields":["reserve_amount"],"mode":"enrich_only"}}'
curl -fsS -X DELETE "$BASE/api/v1/knowledge/KB_ID/data-products/PID" -H "$AUTH"
curl -fsS -X POST "$BASE/api/v1/data-products/PID/materialize?dry_run=true" -H "$AUTH"   # preview; optional {"knowledge_id":"…"}
curl -fsS -X POST "$BASE/api/v1/data-products/PID/materialize" -H "$AUTH"               # one job per linked KB unless knowledge_id given
curl -fsS -X PATCH "$BASE/api/v1/knowledge/catalog/products/PID/metric-contract" -H "$AUTH" -H 'Content-Type: application/json' -d '{…}'

# Consume production/published data products (otherwise 409)
curl -fsS "$BASE/api/v1/data-products/PID/records?limit=10" -H "$AUTH"
curl -fsS -X POST "$BASE/api/v1/data-products/PID/aggregate" -H "$AUTH" -H 'Content-Type: application/json' -d '{"op":"count"}'
curl -fsS -X POST "$BASE/api/v1/data-products/PID/query" -H "$AUTH" -H 'Content-Type: application/json' -d '{"limit":10}'
# Hybrid search over linked Knowledge; optional "sql" and "limit" for sql_query data products
curl -fsS -X POST "$BASE/api/v1/data-products/PID/search" -H "$AUTH" -H 'Content-Type: application/json' \
  -d '{"query":"cancellation policy","top_k":5}'

# Data-level RBAC V2
curl -fsS "$BASE/api/v1/data-products/PID/row-rules" -H "$AUTH"
curl -fsS -X PUT "$BASE/api/v1/data-products/PID/row-rules" -H "$AUTH" -H 'Content-Type: application/json' -d '{"rules":[…]}'
curl -fsS "$BASE/api/v1/data-products/PID/pii" -H "$AUTH"
curl -fsS -X PUT "$BASE/api/v1/data-products/PID/pii" -H "$AUTH" -H 'Content-Type: application/json' -d '{"entries":[…]}'
curl -fsS -X PUT "$BASE/api/v1/knowledge/KB_ID/documents/DOC_ID/acl" -H "$AUTH" -H 'Content-Type: application/json' -d '{…}'
```

`extract_config` keys: `target_fields`, `file_globs`, `filename_regex`, `extract_mode` (`auto|tabular_strict|llm_structured`), `match_hint`, `mode` (`upsert|enrich_only`), `key_normalize` (`none|trim_upper|trim_lower`). PII `handling` per column: `allow|mask|redact|block`; masked columns also reject filters, prefix search, grouping and min/max on that column (anti-inference). Confirm exact bodies in OpenAPI.

## Chat (operator users)

End-user chat uses `/v1/responses` (preferred) or `/v1/chat/completions` with the same Bearer `sl_*` or JWT, `model` = agent indicator or LLM name.

```bash
curl -fsS "$BASE/v1/responses" -H "$AUTH" -H 'Content-Type: application/json' \
  -d '{"model":"AGENT","input":"ping"}'
```

## Errors

| Status | Meaning |
|--------|---------|
| 401 | Missing/expired credential — login or refresh |
| 403 | Authenticated but missing permission — stop, report the permission |
| 404 | Wrong path or id — re-check OpenAPI and name→id |
| 409 | Conflict (in use, eval hard gate, …) — report `code` if present |
| 503 | Database unavailable — retry after `/health` |

Never dump response bodies that contain `api_key`, `password`, or vault payloads into the transcript. Redact.

## SQL Connections & SQL Data Products

- `POST /api/v1/datasources/{id}/probe` — Test connection connectivity.
- `PUT /api/v1/datasources/{id}` — Configure `config.sql_access` (`enabled`, `allowed_schemas`, `connect_timeout_ms`, `statement_timeout_ms`, `lock_timeout_ms`, `max_rows`, `max_response_bytes`, `max_cell_chars`, `rate_per_min`, `max_concurrent`, `heuristic_pii`).
- `POST /api/v1/datasources/{id}/discover-data-products` — Body `{"schemas":["meridian"],"include_views":true,"dry_run":false}`. Introspects Postgres tables/views and idempotently creates/updates `in_review` `sql_query` Data Products.
- `POST /api/v1/knowledge/catalog/products/{pid}/test-query` — Body `{"sql":"...","limit":5}`. Runs read-only preview with caller PII/RLS and returns `{"result":{columns,rows,...},"trace":{...}}`.
- `PUT /api/v1/agents/{id}` — Bind Mode A via `data_product_ids` (production DPs) and/or Mode B via `context_policy.sql_connections`.
- `GET /api/v1/agent-runs/{id}/trace` — Tool calls include `sql` (`SQLTraceMeta`) when a SQL tool ran.

## Model Pools (Phase 1)

```bash
# Live per-member health
curl -fsS "$BASE/api/v1/llm/$POOL_ID/pool/health" -H "$AUTH"

# Dry-run failover simulation (0 tokens)
curl -fsS -X POST "$BASE/api/v1/llm/$POOL_ID/pool/simulate" -H "$AUTH" -H "Content-Type: application/json" \
  -d '{"failed_llm_ids":["<member-uuid>"],"require_capabilities":["tools"]}'

# Admin pin / unpin (audited)
curl -fsS -X POST "$BASE/api/v1/llm/$POOL_ID/pool/pin" -H "$AUTH" -H "Content-Type: application/json" \
  -d '{"pinned_llm_id":"<member-uuid>","pinned_reasoning_effort":"high"}'
curl -fsS -X POST "$BASE/api/v1/llm/$POOL_ID/pool/pin" -H "$AUTH" -H "Content-Type: application/json" \
  -d '{"pinned_llm_id":""}'
```
