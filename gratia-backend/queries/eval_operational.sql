-- name: GetEvalOperationalConfig :one
SELECT eval_operational_config FROM gratia.app_settings LIMIT 1;

-- name: SetEvalOperationalConfig :one
UPDATE gratia.app_settings
SET eval_operational_config = $1,
    updated_at = now()
RETURNING eval_operational_config;
