-- name: CreateEvalSuite :one
INSERT INTO gratia.eval_suites (
    name, description, dataset_id, pinned_dataset_version_id, use_latest_dataset_version,
    target_kind, target_agent_id, target_llm_id, target_overrides,
    judge_llm_id, judges, budgets, thresholds, compare_baseline,
    schedule_cron, schedule_enabled, created_by, notify
) VALUES (
    $1, $2, $3, $4, $5,
    $6, $7, $8, COALESCE(sqlc.narg('target_overrides')::jsonb, '{}'::jsonb),
    $9, COALESCE(sqlc.narg('judges')::jsonb, '[]'::jsonb),
    COALESCE(sqlc.narg('budgets')::jsonb, '{}'::jsonb),
    COALESCE(sqlc.narg('thresholds')::jsonb, '{}'::jsonb),
    $10, $11, $12, $13,
    COALESCE(sqlc.narg('notify')::jsonb, '{}'::jsonb)
)
RETURNING *;

-- name: GetEvalSuiteByID :one
SELECT * FROM gratia.eval_suites WHERE id = $1;

-- name: GetEvalSuiteByName :one
SELECT * FROM gratia.eval_suites WHERE name = $1;

-- name: ListEvalSuites :many
SELECT * FROM gratia.eval_suites
ORDER BY created_at DESC
LIMIT $1 OFFSET $2;

-- name: CountEvalSuites :one
SELECT count(*)::bigint FROM gratia.eval_suites;

-- name: UpdateEvalSuite :one
UPDATE gratia.eval_suites
SET name = $2,
    description = $3,
    dataset_id = $4,
    pinned_dataset_version_id = $5,
    use_latest_dataset_version = $6,
    target_kind = $7,
    target_agent_id = $8,
    target_llm_id = $9,
    target_overrides = COALESCE(sqlc.narg('target_overrides')::jsonb, target_overrides),
    judge_llm_id = $10,
    judges = COALESCE(sqlc.narg('judges')::jsonb, judges),
    budgets = COALESCE(sqlc.narg('budgets')::jsonb, budgets),
    thresholds = COALESCE(sqlc.narg('thresholds')::jsonb, thresholds),
    compare_baseline = $11,
    schedule_cron = $12,
    schedule_enabled = $13,
    notify = COALESCE(sqlc.narg('notify')::jsonb, notify),
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteEvalSuite :exec
DELETE FROM gratia.eval_suites WHERE id = $1;

-- name: LatestEvalDatasetVersionID :one
SELECT id FROM gratia.eval_dataset_versions
WHERE dataset_id = $1
ORDER BY version DESC
LIMIT 1;

-- name: UpdateAgentEvalSuiteID :one
UPDATE gratia.agents
SET eval_suite_id = sqlc.narg('eval_suite_id'),
    updated_at = now()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: ListDueEvalSuites :many
SELECT * FROM gratia.eval_suites
WHERE schedule_enabled = true
  AND next_run_at IS NOT NULL
  AND next_run_at <= now()
ORDER BY next_run_at ASC
LIMIT $1;

-- name: UpdateEvalSuiteNextRun :one
UPDATE gratia.eval_suites
SET next_run_at = $2,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateEvalSuiteTargetOverrides :one
UPDATE gratia.eval_suites
SET target_overrides = COALESCE(sqlc.narg('target_overrides')::jsonb, target_overrides),
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateEvalSuiteSchedule :one
UPDATE gratia.eval_suites
SET schedule_cron = $2,
    schedule_enabled = $3,
    next_run_at = $4,
    updated_at = now()
WHERE id = $1
RETURNING *;
