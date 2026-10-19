-- +goose Up
-- OIDC SSO: N providers, JIT+domain, federated role/group grants.

ALTER TABLE gratia.users
    ALTER COLUMN password_hash DROP NOT NULL;

ALTER TABLE gratia.users
    DROP CONSTRAINT IF EXISTS users_auth_method_check;

ALTER TABLE gratia.users
    ADD CONSTRAINT users_auth_method_check
    CHECK (auth_method IN ('local', 'oidc', 'local_and_oidc'));

CREATE TABLE IF NOT EXISTS gratia.oidc_providers (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name            TEXT NOT NULL UNIQUE,
    display_name    TEXT NOT NULL DEFAULT '',
    issuer          TEXT NOT NULL UNIQUE,
    client_id       TEXT NOT NULL,
    client_secret_enc BYTEA,
    redirect_uri    TEXT NOT NULL,
    scopes          TEXT NOT NULL DEFAULT 'openid email profile',
    enabled         BOOLEAN NOT NULL DEFAULT false,
    is_default      BOOLEAN NOT NULL DEFAULT false,
    sort_order      INT NOT NULL DEFAULT 0,
    email_domains   TEXT[] NOT NULL DEFAULT '{}',
    email_claim     TEXT NOT NULL DEFAULT 'email',
    name_claim      TEXT NOT NULL DEFAULT 'name',
    groups_claim    TEXT NOT NULL DEFAULT 'groups',
    jit_enabled     BOOLEAN NOT NULL DEFAULT true,
    default_role    TEXT NOT NULL DEFAULT 'operator',
    allowed_email_domains TEXT[] NOT NULL DEFAULT '{}',
    require_email_verified BOOLEAN NOT NULL DEFAULT true,
    group_sync_mode TEXT NOT NULL DEFAULT 'groups_and_roles'
        CHECK (group_sync_mode IN ('off', 'groups', 'roles', 'groups_and_roles')),
    group_prefix    TEXT NOT NULL DEFAULT '',
    extra           JSONB NOT NULL DEFAULT '{}',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT oidc_jit_requires_domains CHECK (
        NOT jit_enabled OR cardinality(allowed_email_domains) >= 1
    )
);

CREATE UNIQUE INDEX IF NOT EXISTS oidc_providers_one_default
    ON gratia.oidc_providers ((true)) WHERE is_default;

CREATE TABLE IF NOT EXISTS gratia.oidc_user_links (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       UUID NOT NULL REFERENCES gratia.users(id) ON DELETE CASCADE,
    provider_id   UUID NOT NULL REFERENCES gratia.oidc_providers(id) ON DELETE CASCADE,
    issuer        TEXT NOT NULL,
    subject       TEXT NOT NULL,
    email_at_link TEXT,
    last_login_at TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (issuer, subject),
    UNIQUE (user_id, provider_id)
);

CREATE TABLE IF NOT EXISTS gratia.oidc_group_maps (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    provider_id  UUID NOT NULL REFERENCES gratia.oidc_providers(id) ON DELETE CASCADE,
    idp_value    TEXT NOT NULL,
    map_kind     TEXT NOT NULL CHECK (map_kind IN ('user_group', 'role')),
    target_id    UUID NOT NULL,
    UNIQUE (provider_id, idp_value, map_kind, target_id)
);

CREATE TABLE IF NOT EXISTS gratia.oidc_auth_states (
    state          TEXT PRIMARY KEY,
    provider_id    UUID NOT NULL REFERENCES gratia.oidc_providers(id) ON DELETE CASCADE,
    nonce          TEXT NOT NULL,
    code_verifier  TEXT NOT NULL,
    redirect_after TEXT NOT NULL DEFAULT '/v2/',
    prompt_none    BOOLEAN NOT NULL DEFAULT false,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS oidc_auth_states_created_idx ON gratia.oidc_auth_states (created_at);

ALTER TABLE gratia.user_roles
    ADD COLUMN IF NOT EXISTS source TEXT NOT NULL DEFAULT 'local';

ALTER TABLE gratia.user_roles
    DROP CONSTRAINT IF EXISTS user_roles_source_check;

ALTER TABLE gratia.user_roles
    ADD CONSTRAINT user_roles_source_check CHECK (source IN ('local', 'oidc'));

ALTER TABLE gratia.user_roles
    ADD COLUMN IF NOT EXISTS oidc_provider_id UUID REFERENCES gratia.oidc_providers(id) ON DELETE CASCADE;

ALTER TABLE gratia.user_group_members
    ADD COLUMN IF NOT EXISTS source TEXT NOT NULL DEFAULT 'local';

ALTER TABLE gratia.user_group_members
    DROP CONSTRAINT IF EXISTS user_group_members_source_check;

ALTER TABLE gratia.user_group_members
    ADD CONSTRAINT user_group_members_source_check CHECK (source IN ('local', 'oidc'));

ALTER TABLE gratia.user_group_members
    ADD COLUMN IF NOT EXISTS oidc_provider_id UUID REFERENCES gratia.oidc_providers(id) ON DELETE CASCADE;

-- +goose Down
ALTER TABLE gratia.user_group_members DROP COLUMN IF EXISTS oidc_provider_id;
ALTER TABLE gratia.user_group_members DROP CONSTRAINT IF EXISTS user_group_members_source_check;
ALTER TABLE gratia.user_group_members DROP COLUMN IF EXISTS source;

ALTER TABLE gratia.user_roles DROP COLUMN IF EXISTS oidc_provider_id;
ALTER TABLE gratia.user_roles DROP CONSTRAINT IF EXISTS user_roles_source_check;
ALTER TABLE gratia.user_roles DROP COLUMN IF EXISTS source;

DROP TABLE IF EXISTS gratia.oidc_auth_states;
DROP TABLE IF EXISTS gratia.oidc_group_maps;
DROP TABLE IF EXISTS gratia.oidc_user_links;
DROP TABLE IF EXISTS gratia.oidc_providers;

ALTER TABLE gratia.users DROP CONSTRAINT IF EXISTS users_auth_method_check;
ALTER TABLE gratia.users ALTER COLUMN password_hash SET NOT NULL;
