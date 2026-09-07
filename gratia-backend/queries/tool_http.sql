-- name: ListToolHTTPEndpointSummaries :many
SELECT id, tool_id, enabled FROM gratia.tool_http_endpoints;

-- name: GetToolHTTPEndpointByToolID :one
SELECT * FROM gratia.tool_http_endpoints WHERE tool_id = $1;

-- name: GetToolHTTPEndpointByID :one
SELECT * FROM gratia.tool_http_endpoints WHERE id = $1;

-- name: UpsertToolHTTPEndpoint :one
INSERT INTO gratia.tool_http_endpoints (
    tool_id, enabled, rate_limit_per_minute, max_body_bytes, timeout_ms, ip_allowlist, created_by
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
)
ON CONFLICT (tool_id) DO UPDATE SET
    enabled = EXCLUDED.enabled,
    rate_limit_per_minute = EXCLUDED.rate_limit_per_minute,
    max_body_bytes = EXCLUDED.max_body_bytes,
    timeout_ms = EXCLUDED.timeout_ms,
    ip_allowlist = EXCLUDED.ip_allowlist,
    updated_at = now()
RETURNING *;

-- name: ListToolInvocationsByToolID :many
SELECT
    ti.id,
    ti.request_id,
    ti.agent_id,
    ti.run_id,
    ti.session_id,
    ti.tool_id,
    ti.tool_name,
    ti.tool_type,
    ti.mcp_server,
    ti.mcp_tool,
    ti.args_hash,
    ti.args_json,
    ti.result_text,
    ti.latency_ms,
    ti.ok,
    ti.error_code,
    ti.error_message,
    ti.created_at
FROM gratia.tool_invocations ti
WHERE ti.tool_id = $1
ORDER BY ti.created_at DESC
LIMIT sqlc.arg('row_limit');

-- name: GetToolHTTPIdempotency :one
SELECT * FROM gratia.tool_http_idempotency
WHERE endpoint_id = $1
  AND idempotency_key = $2
  AND expires_at > now();

-- name: UpsertToolHTTPIdempotency :one
-- Inserts a fresh cache row. On key conflict: reclaim if expired; otherwise
-- DO NOTHING (active duplicate — caller keeps its own response).
INSERT INTO gratia.tool_http_idempotency (
    endpoint_id, idempotency_key, request_hash, status_code, response_body, expires_at
) VALUES (
    $1, $2, $3, $4, $5, $6
)
ON CONFLICT (endpoint_id, idempotency_key) DO UPDATE SET
    request_hash = EXCLUDED.request_hash,
    status_code = EXCLUDED.status_code,
    response_body = EXCLUDED.response_body,
    created_at = now(),
    expires_at = EXCLUDED.expires_at
WHERE gratia.tool_http_idempotency.expires_at <= now()
RETURNING *;

-- name: ListToolHTTPKeysByEndpoint :many
SELECT * FROM gratia.tool_http_keys
WHERE endpoint_id = $1
ORDER BY created_at DESC;

-- name: GetToolHTTPKeyByHash :one
SELECT * FROM gratia.tool_http_keys
WHERE key_hash = $1
  AND revoked_at IS NULL
  AND (expires_at IS NULL OR expires_at > now());

-- name: CreateToolHTTPKey :one
INSERT INTO gratia.tool_http_keys (
    endpoint_id, name, key_prefix, key_hash, expires_at, created_by
) VALUES (
    $1, $2, $3, $4, sqlc.narg('expires_at'), $5
)
RETURNING *;

-- name: RevokeToolHTTPKey :one
UPDATE gratia.tool_http_keys
SET revoked_at = now()
WHERE id = $1 AND endpoint_id = $2 AND revoked_at IS NULL
RETURNING *;

-- name: TouchToolHTTPKeyLastUsed :exec
UPDATE gratia.tool_http_keys
SET last_used_at = now()
WHERE id = $1;
