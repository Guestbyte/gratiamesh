-- name: InsertToolInvocation :one
INSERT INTO gratia.tool_invocations (
    request_id,
    agent_id,
    run_id,
    session_id,
    tool_id,
    tool_name,
    tool_type,
    mcp_server,
    mcp_tool,
    args_hash,
    latency_ms,
    ok,
    error_code,
    error_message
)
VALUES (
    sqlc.narg('request_id'),
    sqlc.narg('agent_id'),
    sqlc.narg('run_id'),
    sqlc.narg('session_id'),
    sqlc.narg('tool_id'),
    sqlc.arg('tool_name'),
    sqlc.arg('tool_type'),
    sqlc.narg('mcp_server'),
    sqlc.narg('mcp_tool'),
    sqlc.narg('args_hash'),
    sqlc.arg('latency_ms'),
    sqlc.arg('ok'),
    sqlc.narg('error_code'),
    sqlc.narg('error_message')
)
RETURNING *;

-- name: ListToolInvocations :many
SELECT *
FROM gratia.tool_invocations
ORDER BY created_at DESC
LIMIT sqlc.arg('row_limit');
