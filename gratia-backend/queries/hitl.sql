-- name: InsertHITLRequest :one
INSERT INTO gratia.hitl_requests (
    agent_id, run_id, tool_name, risk_tier, args_preview, status, expires_at
) VALUES (
    sqlc.arg('agent_id'),
    sqlc.narg('run_id'),
    sqlc.arg('tool_name'),
    sqlc.arg('risk_tier'),
    sqlc.arg('args_preview'),
    'pending',
    sqlc.arg('expires_at')
)
RETURNING *;

-- name: GetHITLRequest :one
SELECT * FROM gratia.hitl_requests WHERE id = $1;

-- name: ListPendingHITLRequests :many
SELECT *
FROM gratia.hitl_requests
WHERE status = 'pending' AND expires_at > now()
ORDER BY created_at ASC
LIMIT sqlc.arg('row_limit');

-- name: DecideHITLRequest :one
UPDATE gratia.hitl_requests
SET status = sqlc.arg('status'),
    decided_by = sqlc.narg('decided_by'),
    decided_at = now()
WHERE id = sqlc.arg('id')
  AND status = 'pending'
  AND expires_at > now()
RETURNING *;
