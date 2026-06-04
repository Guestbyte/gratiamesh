-- name: CreateAgentRun :one
INSERT INTO gratia.agent_runs (agent_id, user_id, status, input, output, tokens_in, tokens_out, error, started_at, completed_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING *;

-- name: GetAgentRunByID :one
SELECT * FROM gratia.agent_runs WHERE id = $1;

-- name: MarkAgentRunRunning :exec
UPDATE gratia.agent_runs
SET status = 'running', started_at = COALESCE(started_at, now())
WHERE id = $1 AND status = 'pending';

-- name: UpdateAgentRunStatus :one
UPDATE gratia.agent_runs
SET status = $2, output = $3, tokens_in = $4, tokens_out = $5, error = $6, completed_at = $7
WHERE id = $1
RETURNING *;

-- name: DeleteAgentRun :exec
DELETE FROM gratia.agent_runs WHERE id = $1;
