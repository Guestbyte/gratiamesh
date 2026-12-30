-- name: GetAllowedLLMRegions :one
SELECT allowed_llm_regions FROM gratia.app_settings LIMIT 1;

-- name: UpdateAllowedLLMRegions :one
UPDATE gratia.app_settings
SET allowed_llm_regions = $1, updated_at = now()
RETURNING allowed_llm_regions;
