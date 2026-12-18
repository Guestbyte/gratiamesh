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
