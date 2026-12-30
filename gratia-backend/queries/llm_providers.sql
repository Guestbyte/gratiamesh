-- name: CreateLLMProvider :one
INSERT INTO gratia.llm_providers (name, kind, config, enabled, api_key, api_key_enc, upstream, region, zdr, no_training, mask_pii)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING *;

-- name: GetLLMProviderByID :one
SELECT * FROM gratia.llm_providers WHERE id = $1;

-- name: GetLLMProviderByName :one
SELECT * FROM gratia.llm_providers WHERE name = $1;

-- name: ListLLMProviders :many
SELECT * FROM gratia.llm_providers ORDER BY created_at DESC;

-- name: UpdateLLMProvider :one
UPDATE gratia.llm_providers
SET name = $2, kind = $3, config = $4, enabled = $5, api_key = $6, api_key_enc = $7, upstream = $8, region = $9, zdr = $10, no_training = $11, mask_pii = $12, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: ListLLMProvidersWithPlainAPIKey :many
SELECT id, api_key FROM gratia.llm_providers
WHERE api_key IS NOT NULL AND btrim(api_key) <> ''
  AND (api_key_enc IS NULL OR octet_length(api_key_enc) = 0)
LIMIT $1;

-- name: SealLLMProviderAPIKey :exec
UPDATE gratia.llm_providers
SET api_key = NULL, api_key_enc = $2, updated_at = now()
WHERE id = $1;

-- name: SetLLMProviderVaultSecret :exec
UPDATE gratia.llm_providers
SET vault_secret_id = $2,
    api_key = NULL,
    api_key_enc = NULL,
    updated_at = now()
WHERE id = $1;

-- name: DeleteLLMProvider :exec
DELETE FROM gratia.llm_providers WHERE id = $1;

-- name: UpdateLLMProviderLastSynced :exec
UPDATE gratia.llm_providers SET last_synced_at = now() WHERE id = $1;

-- name: CountLLMProviders :one
SELECT COUNT(*) FROM gratia.llm_providers;

-- name: AnyLLMProviderUsesBifrostUpstream :one
SELECT EXISTS (
  SELECT 1 FROM gratia.llm_providers WHERE upstream = 'bifrost' AND enabled = true
) AS exists;
