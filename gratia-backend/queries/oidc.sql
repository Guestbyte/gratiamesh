-- name: ListOIDCProviders :many
SELECT * FROM gratia.oidc_providers
ORDER BY sort_order, is_default DESC, name;

-- name: ListEnabledOIDCProviders :many
SELECT * FROM gratia.oidc_providers
WHERE enabled = true
ORDER BY sort_order, is_default DESC, name;

-- name: GetOIDCProvider :one
SELECT * FROM gratia.oidc_providers WHERE id = $1;

-- name: GetOIDCProviderByName :one
SELECT * FROM gratia.oidc_providers WHERE name = $1;

-- name: CreateOIDCProvider :one
INSERT INTO gratia.oidc_providers (
    name, display_name, issuer, client_id, client_secret_enc, redirect_uri,
    scopes, enabled, is_default, sort_order, email_domains,
    email_claim, name_claim, groups_claim, jit_enabled, default_role,
    allowed_email_domains, require_email_verified, group_sync_mode,
    group_prefix, extra
) VALUES (
    sqlc.arg(name),
    sqlc.arg(display_name),
    sqlc.arg(issuer),
    sqlc.arg(client_id),
    sqlc.narg(client_secret_enc),
    sqlc.arg(redirect_uri),
    sqlc.arg(scopes),
    sqlc.arg(enabled),
    sqlc.arg(is_default),
    sqlc.arg(sort_order),
    sqlc.arg(email_domains)::text[],
    sqlc.arg(email_claim),
    sqlc.arg(name_claim),
    sqlc.arg(groups_claim),
    sqlc.arg(jit_enabled),
    sqlc.arg(default_role),
    sqlc.arg(allowed_email_domains)::text[],
    sqlc.arg(require_email_verified),
    sqlc.arg(group_sync_mode),
    sqlc.arg(group_prefix),
    COALESCE(sqlc.narg(extra)::jsonb, '{}'::jsonb)
)
RETURNING *;

-- name: UpdateOIDCProvider :one
UPDATE gratia.oidc_providers
SET
    name = sqlc.arg(name),
    display_name = sqlc.arg(display_name),
    issuer = sqlc.arg(issuer),
    client_id = sqlc.arg(client_id),
    redirect_uri = sqlc.arg(redirect_uri),
    scopes = sqlc.arg(scopes),
    enabled = sqlc.arg(enabled),
    is_default = sqlc.arg(is_default),
    sort_order = sqlc.arg(sort_order),
    email_domains = sqlc.arg(email_domains)::text[],
    email_claim = sqlc.arg(email_claim),
    name_claim = sqlc.arg(name_claim),
    groups_claim = sqlc.arg(groups_claim),
    jit_enabled = sqlc.arg(jit_enabled),
    default_role = sqlc.arg(default_role),
    allowed_email_domains = sqlc.arg(allowed_email_domains)::text[],
    require_email_verified = sqlc.arg(require_email_verified),
    group_sync_mode = sqlc.arg(group_sync_mode),
    group_prefix = sqlc.arg(group_prefix),
    extra = COALESCE(sqlc.narg(extra)::jsonb, extra),
    updated_at = now()
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: UpdateOIDCProviderSecret :exec
UPDATE gratia.oidc_providers
SET client_secret_enc = sqlc.narg(client_secret_enc), updated_at = now()
WHERE id = sqlc.arg(id);

-- name: ClearOIDCProviderDefaults :exec
UPDATE gratia.oidc_providers SET is_default = false, updated_at = now()
WHERE is_default = true AND id <> sqlc.arg(except_id);

-- name: DeleteOIDCProvider :exec
DELETE FROM gratia.oidc_providers WHERE id = $1;

-- name: ListOIDCGroupMaps :many
SELECT * FROM gratia.oidc_group_maps
WHERE provider_id = $1
ORDER BY map_kind, idp_value;

-- name: InsertOIDCGroupMap :exec
INSERT INTO gratia.oidc_group_maps (provider_id, idp_value, map_kind, target_id)
VALUES ($1, $2, $3, $4)
ON CONFLICT (provider_id, idp_value, map_kind, target_id) DO NOTHING;

-- name: ClearOIDCGroupMaps :exec
DELETE FROM gratia.oidc_group_maps WHERE provider_id = $1;

-- name: GetOIDCUserLinkByIssuerSubject :one
SELECT * FROM gratia.oidc_user_links
WHERE issuer = $1 AND subject = $2;

-- name: GetOIDCUserLinkByUserProvider :one
SELECT * FROM gratia.oidc_user_links
WHERE user_id = $1 AND provider_id = $2;

-- name: ListOIDCUserLinksByUser :many
SELECT * FROM gratia.oidc_user_links WHERE user_id = $1 ORDER BY created_at;

-- name: InsertOIDCUserLink :one
INSERT INTO gratia.oidc_user_links (user_id, provider_id, issuer, subject, email_at_link, last_login_at)
VALUES ($1, $2, $3, $4, $5, now())
RETURNING *;

-- name: TouchOIDCUserLink :exec
UPDATE gratia.oidc_user_links SET last_login_at = now() WHERE id = $1;

-- name: InsertOIDCAuthState :exec
INSERT INTO gratia.oidc_auth_states (state, provider_id, nonce, code_verifier, redirect_after, prompt_none)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: GetOIDCAuthState :one
SELECT * FROM gratia.oidc_auth_states WHERE state = $1;

-- name: DeleteOIDCAuthState :exec
DELETE FROM gratia.oidc_auth_states WHERE state = $1;

-- name: ReapOIDCAuthStates :exec
DELETE FROM gratia.oidc_auth_states
WHERE created_at < now() - interval '10 minutes';
