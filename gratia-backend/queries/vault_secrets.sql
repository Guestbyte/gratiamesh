-- name: CreateVaultSecret :one
INSERT INTO gratia.vault_secrets (
    name, display_name, credential_type, auth_config, storage, status, created_by
) VALUES (
    $1, $2, $3, $4, $5, 'active', $6
) RETURNING *;

-- name: GetVaultSecretByID :one
SELECT * FROM gratia.vault_secrets WHERE id = $1;

-- name: GetVaultSecretByName :one
SELECT * FROM gratia.vault_secrets WHERE lower(name) = lower($1);

-- name: ListVaultSecrets :many
SELECT * FROM gratia.vault_secrets
ORDER BY lower(name);

-- name: ListVaultSecretsVisible :many
SELECT s.*
FROM gratia.vault_secrets s
WHERE
    sqlc.arg(manage_all)::bool
    OR s.created_by = sqlc.arg(actor_id)
    OR EXISTS (
        SELECT 1 FROM gratia.vault_secret_grants g
        WHERE g.secret_id = s.id
          AND g.grantee_kind = 'user'
          AND g.grantee_id = sqlc.arg(actor_id)
    )
ORDER BY lower(s.name);

-- name: UpdateVaultSecretMeta :one
UPDATE gratia.vault_secrets
SET display_name = COALESCE(sqlc.narg('display_name'), display_name),
    auth_config = COALESCE(sqlc.narg('auth_config'), auth_config),
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: SetVaultSecretStatus :one
UPDATE gratia.vault_secrets
SET status = $2,
    disabled_at = CASE WHEN $2 = 'disabled' THEN now() ELSE NULL END,
    disabled_by = CASE WHEN $2 = 'disabled' THEN sqlc.narg('disabled_by')::uuid ELSE NULL END,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: TouchVaultSecretUsed :exec
UPDATE gratia.vault_secrets SET last_used_at = now() WHERE id = $1;

-- name: DeleteVaultSecret :exec
DELETE FROM gratia.vault_secrets WHERE id = $1;

-- name: CountVaultSecretBindings :one
SELECT COUNT(*)::bigint FROM gratia.vault_secret_bindings WHERE secret_id = $1;

-- name: CreateVaultSecretVersion :one
INSERT INTO gratia.vault_secret_versions (
    secret_id, value_version, ciphertext, nonce, wrapped_dek, wrapped_by_key_id, active, created_by
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8
) RETURNING *;

-- name: DeactivateVaultSecretVersions :exec
UPDATE gratia.vault_secret_versions
SET active = false
WHERE secret_id = $1 AND active;

-- name: GetActiveVaultSecretVersion :one
SELECT * FROM gratia.vault_secret_versions
WHERE secret_id = $1 AND active
LIMIT 1;

-- name: MaxVaultSecretVersion :one
SELECT COALESCE(MAX(value_version), 0)::int AS max_version
FROM gratia.vault_secret_versions
WHERE secret_id = $1;

-- name: DeleteInactiveVaultSecretVersions :exec
DELETE FROM gratia.vault_secret_versions
WHERE secret_id = $1 AND NOT active;

-- name: CreateVaultSecretBinding :one
INSERT INTO gratia.vault_secret_bindings (
    secret_id, consumer_kind, consumer_id, alias, purpose, destination, created_by
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
) RETURNING *;

-- name: GetVaultSecretBindingByID :one
SELECT * FROM gratia.vault_secret_bindings WHERE id = $1;

-- name: ListVaultSecretBindingsBySecret :many
SELECT * FROM gratia.vault_secret_bindings
WHERE secret_id = $1
ORDER BY created_at;

-- name: GetVaultSecretBindingByConsumerAlias :one
SELECT * FROM gratia.vault_secret_bindings
WHERE consumer_kind = $1 AND consumer_id = $2 AND alias = $3
LIMIT 1;

-- name: DeleteVaultSecretBinding :exec
DELETE FROM gratia.vault_secret_bindings WHERE id = $1;

-- name: CreateVaultSecretGrant :one
INSERT INTO gratia.vault_secret_grants (
    secret_id, grantee_kind, grantee_id, grant_level, created_by
) VALUES (
    $1, $2, $3, $4, $5
) RETURNING *;

-- name: ListVaultSecretGrants :many
SELECT * FROM gratia.vault_secret_grants
WHERE secret_id = $1
ORDER BY created_at;

-- name: DeleteVaultSecretGrant :exec
DELETE FROM gratia.vault_secret_grants WHERE id = $1;

-- name: HasVaultSecretGrant :one
SELECT EXISTS(
    SELECT 1 FROM gratia.vault_secret_grants
    WHERE secret_id = $1
      AND grantee_kind = 'user'
      AND grantee_id = $2
      AND grant_level IN ('use', 'manage')
)::bool AS has_grant;

-- name: VaultSecretsOverview :one
SELECT
    COUNT(*)::bigint AS secrets_total,
    COUNT(*) FILTER (WHERE status = 'active')::bigint AS secrets_active,
    COUNT(*) FILTER (WHERE status = 'disabled')::bigint AS secrets_disabled
FROM gratia.vault_secrets;
