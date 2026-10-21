-- name: GetSetupState :one
SELECT setup_completed_at, setup_intent FROM gratia.app_settings LIMIT 1;

-- name: SaveSetupState :exec
UPDATE gratia.app_settings
SET setup_completed_at = $1,
    setup_intent = $2,
    updated_at = now();

-- name: SaveSetupIntent :exec
UPDATE gratia.app_settings
SET setup_intent = $1,
    updated_at = now();

-- name: SetAgentLLMByIndicator :execrows
UPDATE gratia.agents
SET llm_id = $2,
    updated_at = now()
WHERE indicator = $1;
