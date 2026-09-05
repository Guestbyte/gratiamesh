-- name: CreateEvalPromptAcceptHistory :one
INSERT INTO gratia.eval_prompt_accept_history (
    improve_job_id, suite_id, agent_id, target_kind,
    previous_prompt, accepted_prompt, cycle_index, best_pass_rate, created_by, hard_gate_override
) VALUES (
    $1, $2, $3, $4,
    $5, $6, $7, $8, $9, $10
)
RETURNING *;

-- name: ListEvalPromptAcceptHistory :many
SELECT * FROM gratia.eval_prompt_accept_history
WHERE (sqlc.narg('suite_id')::uuid IS NULL OR suite_id = sqlc.narg('suite_id'))
  AND (sqlc.narg('agent_id')::uuid IS NULL OR agent_id = sqlc.narg('agent_id'))
  AND (sqlc.narg('improve_job_id')::uuid IS NULL OR improve_job_id = sqlc.narg('improve_job_id'))
ORDER BY created_at DESC
LIMIT $1 OFFSET $2;

-- name: CountEvalPromptAcceptHistory :one
SELECT count(*)::bigint FROM gratia.eval_prompt_accept_history
WHERE (sqlc.narg('suite_id')::uuid IS NULL OR suite_id = sqlc.narg('suite_id'))
  AND (sqlc.narg('agent_id')::uuid IS NULL OR agent_id = sqlc.narg('agent_id'))
  AND (sqlc.narg('improve_job_id')::uuid IS NULL OR improve_job_id = sqlc.narg('improve_job_id'));
