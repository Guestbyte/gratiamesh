-- name: CreateEvalRun :one
INSERT INTO gratia.eval_runs (
    suite_id, status, dataset_version_id, target_snapshot,
    triggered_by, created_by, run_as_user_id
) VALUES (
    $1, 'pending', $2, COALESCE(sqlc.narg('target_snapshot')::jsonb, '{}'::jsonb),
    $3, $4, sqlc.narg('run_as_user_id')
)
RETURNING *;

-- name: GetEvalRunByID :one
SELECT * FROM gratia.eval_runs WHERE id = $1;

-- name: ListEvalRuns :many
SELECT * FROM gratia.eval_runs
WHERE (sqlc.narg('suite_id')::uuid IS NULL OR suite_id = sqlc.narg('suite_id'))
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status'))
ORDER BY created_at DESC
LIMIT $1 OFFSET $2;

-- name: CountEvalRuns :one
SELECT count(*)::bigint FROM gratia.eval_runs
WHERE (sqlc.narg('suite_id')::uuid IS NULL OR suite_id = sqlc.narg('suite_id'))
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status'));

-- name: UpdateEvalRunRunning :one
UPDATE gratia.eval_runs
SET status = 'running',
    job_id = COALESCE(sqlc.narg('job_id'), job_id),
    started_at = COALESCE(started_at, now()),
    error_message = NULL
WHERE id = $1
RETURNING *;

-- name: SetEvalRunTargetAgentVersion :one
-- Agent versioning stamp (docs/PLAN_AGENT_VERSIONING.md §6).
UPDATE gratia.eval_runs
SET target_agent_version = $2
WHERE id = $1
RETURNING *;

-- name: AttachEvalRunJobID :one
UPDATE gratia.eval_runs
SET job_id = $2
WHERE id = $1
RETURNING *;

-- name: MarkEvalRunCancelled :one
UPDATE gratia.eval_runs
SET status = 'cancelled',
    error_message = COALESCE(sqlc.narg('error_message'), 'cancelled by user'),
    finished_at = COALESCE(finished_at, now())
WHERE id = $1
  AND status IN ('pending', 'running')
RETURNING *;

-- name: UpdateEvalRunFinished :one
UPDATE gratia.eval_runs
SET status = $2,
    summary = COALESCE(sqlc.narg('summary')::jsonb, summary),
    comparison = COALESCE(sqlc.narg('comparison')::jsonb, comparison),
    baseline_run_id = COALESCE(sqlc.narg('baseline_run_id'), baseline_run_id),
    total_tokens = $3,
    total_cost_usd = $4,
    error_message = sqlc.narg('error_message'),
    finished_at = now()
WHERE id = $1
RETURNING *;

-- name: FindBaselineEvalRun :one
SELECT * FROM gratia.eval_runs
WHERE suite_id = $1
  AND dataset_version_id = $2
  AND status = 'completed'
  AND id <> $3
ORDER BY finished_at DESC NULLS LAST, created_at DESC
LIMIT 1;

-- name: CreateEvalRunResult :one
INSERT INTO gratia.eval_run_results (
    run_id, row_id, response, judge_scores, passed, latency_ms, tokens, cost_usd, error
) VALUES (
    $1, $2,
    COALESCE(sqlc.narg('response')::jsonb, NULL),
    COALESCE(sqlc.narg('judge_scores')::jsonb, '{}'::jsonb),
    $3, $4, $5, $6, sqlc.narg('error')
)
RETURNING *;

-- name: ListEvalRunResults :many
SELECT * FROM gratia.eval_run_results
WHERE run_id = $1
ORDER BY created_at ASC
LIMIT $2 OFFSET $3;

-- name: CountEvalRunResults :one
SELECT count(*)::bigint FROM gratia.eval_run_results WHERE run_id = $1;

-- name: CountEvalRunResultsPassed :one
SELECT count(*)::bigint FROM gratia.eval_run_results WHERE run_id = $1 AND passed = true;

-- name: ListEvalDatasetRowsAll :many
SELECT * FROM gratia.eval_dataset_rows
WHERE dataset_version_id = $1
ORDER BY position ASC;

-- name: GetLatestCompletedEvalRunForSuite :one
SELECT * FROM gratia.eval_runs
WHERE suite_id = $1 AND status = 'completed'
ORDER BY finished_at DESC NULLS LAST, created_at DESC
LIMIT 1;

-- name: UpdateEvalRunComparison :one
UPDATE gratia.eval_runs
SET comparison = COALESCE(sqlc.narg('comparison')::jsonb, comparison),
    baseline_run_id = COALESCE(sqlc.narg('baseline_run_id'), baseline_run_id)
WHERE id = $1
RETURNING *;
