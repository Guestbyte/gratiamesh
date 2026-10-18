-- name: CreateConfigExportSchedule :one
INSERT INTO gratia.config_export_schedules (
    name, enabled, schedule_preset, secrets_mode, scope, mirror, next_run_at, actor_user_id
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8
)
RETURNING *;

-- name: GetConfigExportScheduleByID :one
SELECT * FROM gratia.config_export_schedules WHERE id = $1;

-- name: ListConfigExportSchedules :many
SELECT * FROM gratia.config_export_schedules
ORDER BY created_at DESC
LIMIT $1 OFFSET $2;

-- name: CountConfigExportSchedules :one
SELECT count(*)::bigint FROM gratia.config_export_schedules;

-- name: UpdateConfigExportSchedule :one
UPDATE gratia.config_export_schedules
SET name = $2,
    enabled = $3,
    schedule_preset = $4,
    secrets_mode = $5,
    scope = $6,
    mirror = $7,
    next_run_at = $8,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteConfigExportSchedule :exec
DELETE FROM gratia.config_export_schedules WHERE id = $1;

-- name: ListDueConfigExportSchedules :many
SELECT * FROM gratia.config_export_schedules
WHERE enabled = true
  AND next_run_at IS NOT NULL
  AND next_run_at <= now()
ORDER BY next_run_at ASC
LIMIT $1;

-- name: MarkConfigExportScheduleRunning :one
UPDATE gratia.config_export_schedules
SET last_run_at = now(),
    last_error = NULL,
    last_export_id = $2,
    next_run_at = $3,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: MarkConfigExportScheduleError :one
UPDATE gratia.config_export_schedules
SET last_error = $2,
    next_run_at = $3,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: CountPendingExportsForSchedule :one
SELECT count(*)::bigint FROM gratia.config_exports
WHERE status IN ('pending', 'running')
  AND scope->>'schedule_id' = sqlc.arg('schedule_id')::text;
