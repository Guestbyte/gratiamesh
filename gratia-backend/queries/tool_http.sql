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
