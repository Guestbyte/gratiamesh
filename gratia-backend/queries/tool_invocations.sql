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
    args_json,
    result_text,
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
    sqlc.narg('args_json'),
    sqlc.narg('result_text'),
    sqlc.arg('latency_ms'),
    sqlc.arg('ok'),
    sqlc.narg('error_code'),
    sqlc.narg('error_message')
)
RETURNING *;

-- name: ListToolInvocations :many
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
    ti.created_at,
    a.name AS agent_name,
    a.indicator AS agent_indicator
FROM gratia.tool_invocations ti
LEFT JOIN gratia.agents a ON a.id = ti.agent_id
ORDER BY ti.created_at DESC
LIMIT sqlc.arg('row_limit');
