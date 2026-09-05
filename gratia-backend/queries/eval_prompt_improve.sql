-- name: CreateEvalPromptImproveJob :one
INSERT INTO gratia.eval_prompt_improve_jobs (
    suite_id, status, max_cycles, researcher_llm_id,
    baseline_prompt, best_prompt, current_prompt, created_by
) VALUES (
    $1, 'pending', $2, $3,
    $4, $4, $4, $5
)
RETURNING *;

-- name: GetEvalPromptImproveJobByID :one
SELECT * FROM gratia.eval_prompt_improve_jobs WHERE id = $1;

-- name: ListEvalPromptImproveJobs :many
SELECT * FROM gratia.eval_prompt_improve_jobs
WHERE (sqlc.narg('suite_id')::uuid IS NULL OR suite_id = sqlc.narg('suite_id'))
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status'))
ORDER BY created_at DESC
LIMIT $1 OFFSET $2;

-- name: CountEvalPromptImproveJobs :one
SELECT count(*)::bigint FROM gratia.eval_prompt_improve_jobs
WHERE (sqlc.narg('suite_id')::uuid IS NULL OR suite_id = sqlc.narg('suite_id'))
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status'));

-- name: UpdateEvalPromptImproveRunning :one
UPDATE gratia.eval_prompt_improve_jobs
SET status = 'running',
    job_id = COALESCE(sqlc.narg('job_id'), job_id),
    started_at = COALESCE(started_at, now()),
    error_message = NULL,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: AttachEvalPromptImproveJobID :one
UPDATE gratia.eval_prompt_improve_jobs
SET job_id = $2, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateEvalPromptImproveProgress :one
UPDATE gratia.eval_prompt_improve_jobs
SET current_prompt = $2,
    best_prompt = $3,
    best_run_id = sqlc.narg('best_run_id'),
    best_pass_rate = $4,
    cycles = COALESCE(sqlc.narg('cycles')::jsonb, cycles),
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: MarkEvalPromptImproveCancelled :one
UPDATE gratia.eval_prompt_improve_jobs
SET status = 'cancelled',
    error_message = COALESCE(sqlc.narg('error_message'), 'cancelled by user'),
    finished_at = COALESCE(finished_at, now()),
    updated_at = now()
WHERE id = $1
  AND status IN ('pending', 'running')
RETURNING *;

-- name: UpdateEvalPromptImproveFinished :one
UPDATE gratia.eval_prompt_improve_jobs
SET status = $2,
    best_prompt = COALESCE(sqlc.narg('best_prompt'), best_prompt),
    best_run_id = COALESCE(sqlc.narg('best_run_id'), best_run_id),
    best_pass_rate = COALESCE(sqlc.narg('best_pass_rate'), best_pass_rate),
    cycles = COALESCE(sqlc.narg('cycles')::jsonb, cycles),
    report = COALESCE(sqlc.narg('report')::jsonb, report),
    error_message = sqlc.narg('error_message'),
    finished_at = now(),
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: FindPromptImproveBackgroundJob :one
SELECT id, kind, status, attempts, max_attempts, created_at
FROM gratia.background_jobs
WHERE kind = 'PromptImproveJob'
  AND args->>'improve_id' = $1::text
ORDER BY created_at DESC
LIMIT 1;
