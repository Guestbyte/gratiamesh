-- +goose Up
-- Governed DP API Phase 2: Gratia as OAuth 2.0 Authorization Code + PKCE IdP and JWT token_version.

-- +goose StatementBegin
ALTER TABLE gratia.users
    ADD COLUMN IF NOT EXISTS token_version INT NOT NULL DEFAULT 1;

CREATE TABLE IF NOT EXISTS gratia.oauth_clients (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    client_id       TEXT UNIQUE NOT NULL,
    name            TEXT NOT NULL,
    redirect_uris   TEXT[] NOT NULL,
    allowed_origins TEXT[] NOT NULL DEFAULT '{}',
    allowed_scopes  TEXT[] NOT NULL DEFAULT '{openid,profile,dp:read}',
    is_public       BOOLEAN NOT NULL DEFAULT true,
    enabled         BOOLEAN NOT NULL DEFAULT true,
    created_by      UUID REFERENCES gratia.users(id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS gratia.oauth_auth_codes (
    code_hash             TEXT PRIMARY KEY,
    client_id             TEXT NOT NULL REFERENCES gratia.oauth_clients(client_id) ON DELETE CASCADE,
    user_id               UUID NOT NULL REFERENCES gratia.users(id) ON DELETE CASCADE,
    redirect_uri          TEXT NOT NULL,
    scope                 TEXT NOT NULL,
    code_challenge        TEXT NOT NULL,
    code_challenge_method TEXT NOT NULL DEFAULT 'S256',
    family_id             UUID NOT NULL DEFAULT gen_random_uuid(),
    expires_at            TIMESTAMPTZ NOT NULL,
    used_at               TIMESTAMPTZ,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS oauth_auth_codes_expires_idx
    ON gratia.oauth_auth_codes (expires_at);

CREATE TABLE IF NOT EXISTS gratia.oauth_refresh_tokens (
    token_hash       TEXT PRIMARY KEY,
    family_id        UUID NOT NULL,
    client_id        TEXT NOT NULL REFERENCES gratia.oauth_clients(client_id) ON DELETE CASCADE,
    user_id          UUID NOT NULL REFERENCES gratia.users(id) ON DELETE CASCADE,
    scope            TEXT NOT NULL,
    expires_at       TIMESTAMPTZ NOT NULL,
    revoked_at       TIMESTAMPTZ,
    replaced_by_hash TEXT,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS oauth_refresh_tokens_family_idx
    ON gratia.oauth_refresh_tokens (family_id);

CREATE INDEX IF NOT EXISTS oauth_refresh_tokens_user_idx
    ON gratia.oauth_refresh_tokens (user_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS gratia.oauth_refresh_tokens_user_idx;
DROP INDEX IF EXISTS gratia.oauth_refresh_tokens_family_idx;
DROP TABLE IF EXISTS gratia.oauth_refresh_tokens;
DROP INDEX IF EXISTS gratia.oauth_auth_codes_expires_idx;
DROP TABLE IF EXISTS gratia.oauth_auth_codes;
DROP TABLE IF EXISTS gratia.oauth_clients;
ALTER TABLE gratia.users DROP COLUMN IF EXISTS token_version;
-- +goose StatementEnd
