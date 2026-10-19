-- name: SetAgentSponsor :one
UPDATE gratia.agents
SET sponsor_id = sqlc.arg('sponsor_id'),
    sponsor_inferred = false,
    sponsor_orphaned = false,
    updated_at = now()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: OrphanAgentsBySponsor :exec
UPDATE gratia.agents
SET enabled = false,
    sponsor_orphaned = true,
    updated_at = now()
WHERE sponsor_id = sqlc.arg('sponsor_id');

-- name: ListEnabledUsersBrief :many
SELECT id, email, name
FROM gratia.users
WHERE enabled = true
ORDER BY email
LIMIT 200;

-- name: CountResourceACL :one
SELECT COUNT(*)::bigint
FROM gratia.resource_acl
WHERE resource_type = sqlc.arg('resource_type')
  AND resource_id = sqlc.arg('resource_id');

-- name: ResourceACLAllowsUser :one
SELECT EXISTS (
    SELECT 1
    FROM gratia.resource_acl a
    WHERE a.resource_type = sqlc.arg('resource_type')
      AND a.resource_id = sqlc.arg('resource_id')
      AND (
          (a.subject_type = 'user' AND a.subject_id = sqlc.arg('user_id'))
          OR (
              a.subject_type = 'group'
              AND a.subject_id IN (
                  SELECT group_id FROM gratia.user_group_members WHERE user_id = sqlc.arg('user_id')
              )
          )
      )
) AS allowed;

-- name: ListResourceACL :many
SELECT * FROM gratia.resource_acl
WHERE resource_type = sqlc.arg('resource_type')
  AND resource_id = sqlc.arg('resource_id')
ORDER BY subject_type, created_at;

-- name: DeleteResourceACL :exec
DELETE FROM gratia.resource_acl
WHERE resource_type = sqlc.arg('resource_type')
  AND resource_id = sqlc.arg('resource_id');

-- name: InsertResourceACL :exec
INSERT INTO gratia.resource_acl (resource_type, resource_id, subject_type, subject_id)
VALUES (
    sqlc.arg('resource_type'),
    sqlc.arg('resource_id'),
    sqlc.arg('subject_type'),
    sqlc.arg('subject_id')
)
ON CONFLICT DO NOTHING;

-- name: ListEnabledOIDCProviders :many
SELECT id, name, issuer
FROM gratia.oidc_providers
WHERE enabled
ORDER BY name;

-- name: ListOIDCProviders :many
SELECT * FROM gratia.oidc_providers ORDER BY name;

-- name: GetOIDCProviderByName :one
SELECT * FROM gratia.oidc_providers WHERE name = $1;

-- name: GetOIDCProviderByID :one
SELECT * FROM gratia.oidc_providers WHERE id = $1;

-- name: InsertOIDCProvider :one
INSERT INTO gratia.oidc_providers (
    name, issuer, client_id, client_secret_enc, scopes, enabled,
    email_claim, name_claim, groups_claim, jit_enabled, default_role,
    allowed_email_domains, group_sync_mode
) VALUES (
    sqlc.arg('name'), sqlc.arg('issuer'), sqlc.arg('client_id'), sqlc.narg('client_secret_enc'),
    sqlc.arg('scopes'), sqlc.arg('enabled'), sqlc.arg('email_claim'), sqlc.arg('name_claim'),
    sqlc.arg('groups_claim'), sqlc.arg('jit_enabled'), sqlc.arg('default_role'),
    sqlc.arg('allowed_email_domains'), sqlc.arg('group_sync_mode')
)
RETURNING *;

-- name: UpdateOIDCProvider :one
UPDATE gratia.oidc_providers
SET name = sqlc.arg('name'),
    issuer = sqlc.arg('issuer'),
    client_id = sqlc.arg('client_id'),
    client_secret_enc = COALESCE(sqlc.narg('client_secret_enc'), client_secret_enc),
    scopes = sqlc.arg('scopes'),
    enabled = sqlc.arg('enabled'),
    email_claim = sqlc.arg('email_claim'),
    name_claim = sqlc.arg('name_claim'),
    groups_claim = sqlc.arg('groups_claim'),
    jit_enabled = sqlc.arg('jit_enabled'),
    default_role = sqlc.arg('default_role'),
    allowed_email_domains = sqlc.arg('allowed_email_domains'),
    group_sync_mode = sqlc.arg('group_sync_mode'),
    updated_at = now()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: DeleteOIDCProvider :exec
DELETE FROM gratia.oidc_providers WHERE id = $1;

-- name: GetOIDCUserLink :one
SELECT * FROM gratia.oidc_user_links WHERE issuer = $1 AND subject = $2;

-- name: InsertOIDCUserLink :exec
INSERT INTO gratia.oidc_user_links (issuer, subject, user_id)
VALUES ($1, $2, $3)
ON CONFLICT DO NOTHING;

-- name: InsertOIDCLoginState :exec
INSERT INTO gratia.oidc_login_states (state, provider_name, verifier, nonce, next_path, expires_at)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: ConsumeOIDCLoginState :one
DELETE FROM gratia.oidc_login_states
WHERE state = $1 AND expires_at > now()
RETURNING *;

-- name: CreateOIDCUser :one
INSERT INTO gratia.users (email, name, password_hash, role, auth_method)
VALUES ($1, $2, '!', $3, 'oidc')
RETURNING *;
