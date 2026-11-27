-- +goose Up
-- Product Vault KV: encrypted secret catalog, versions, bindings, grants, RBAC.

-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS gratia.vault_secrets (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name            TEXT NOT NULL,
    display_name    TEXT NOT NULL DEFAULT '',
    credential_type TEXT NOT NULL,
    auth_config     JSONB NOT NULL DEFAULT '{}'::jsonb,
    storage         TEXT NOT NULL DEFAULT 'postgres',
    status          TEXT NOT NULL DEFAULT 'active',
    created_by      UUID REFERENCES gratia.users(id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    disabled_at     TIMESTAMPTZ,
    disabled_by     UUID REFERENCES gratia.users(id) ON DELETE SET NULL,
    last_used_at    TIMESTAMPTZ,
    CONSTRAINT vault_secrets_name_len CHECK (char_length(name) BETWEEN 1 AND 128),
    CONSTRAINT vault_secrets_name_fmt CHECK (name ~ '^[a-z0-9][a-z0-9/_-]{0,127}$'),
    CONSTRAINT vault_secrets_type_chk CHECK (credential_type IN ('bearer', 'api_key_header', 'basic_password', 'opaque')),
    CONSTRAINT vault_secrets_storage_chk CHECK (storage IN ('postgres', 'file', 'blob')),
    CONSTRAINT vault_secrets_status_chk CHECK (status IN ('active', 'disabled'))
);

CREATE UNIQUE INDEX IF NOT EXISTS vault_secrets_name_uidx ON gratia.vault_secrets (lower(name));
CREATE INDEX IF NOT EXISTS vault_secrets_status_idx ON gratia.vault_secrets (status);
CREATE INDEX IF NOT EXISTS vault_secrets_created_by_idx ON gratia.vault_secrets (created_by);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS gratia.vault_secret_versions (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    secret_id          UUID NOT NULL REFERENCES gratia.vault_secrets(id) ON DELETE CASCADE,
    value_version      INT NOT NULL,
    ciphertext         BYTEA NOT NULL,
    nonce              BYTEA NOT NULL,
    wrapped_dek        BYTEA NOT NULL,
    wrapped_by_key_id  TEXT NOT NULL,
    active             BOOLEAN NOT NULL DEFAULT true,
    created_by         UUID REFERENCES gratia.users(id) ON DELETE SET NULL,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT vault_secret_versions_ver_pos CHECK (value_version >= 1),
    CONSTRAINT vault_secret_versions_nonce_len CHECK (octet_length(nonce) = 12),
    CONSTRAINT vault_secret_versions_unique_ver UNIQUE (secret_id, value_version)
);

CREATE UNIQUE INDEX IF NOT EXISTS vault_secret_versions_one_active_uidx
    ON gratia.vault_secret_versions (secret_id)
    WHERE active;
CREATE INDEX IF NOT EXISTS vault_secret_versions_key_idx
    ON gratia.vault_secret_versions (wrapped_by_key_id);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS gratia.vault_secret_bindings (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    secret_id       UUID NOT NULL REFERENCES gratia.vault_secrets(id) ON DELETE RESTRICT,
    consumer_kind   TEXT NOT NULL,
    consumer_id     UUID NOT NULL,
    alias           TEXT NOT NULL DEFAULT '',
    purpose         TEXT NOT NULL,
    destination     JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_by      UUID REFERENCES gratia.users(id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT vault_secret_bindings_kind_chk CHECK (consumer_kind IN (
        'agent', 'tool', 'sandbox', 'datasource', 'knowledge',
        'webhook_trigger', 'webhook_subscription', 'app_setting', 'llm_provider'
    )),
    CONSTRAINT vault_secret_bindings_purpose_chk CHECK (purpose IN (
        'mcp_auth', 'http_outbound', 'tool_config', 'provider_key',
        'connector', 'webhook_hmac', 'smtp_password', 'opaque'
    )),
    CONSTRAINT vault_secret_bindings_alias_len CHECK (char_length(alias) <= 64)
);

CREATE UNIQUE INDEX IF NOT EXISTS vault_secret_bindings_unique_uidx
    ON gratia.vault_secret_bindings (secret_id, consumer_kind, consumer_id, purpose, alias);
CREATE INDEX IF NOT EXISTS vault_secret_bindings_consumer_idx
    ON gratia.vault_secret_bindings (consumer_kind, consumer_id);
CREATE INDEX IF NOT EXISTS vault_secret_bindings_secret_idx
    ON gratia.vault_secret_bindings (secret_id);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS gratia.vault_secret_grants (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    secret_id    UUID NOT NULL REFERENCES gratia.vault_secrets(id) ON DELETE CASCADE,
    grantee_kind TEXT NOT NULL,
    grantee_id   UUID NOT NULL,
    grant_level  TEXT NOT NULL DEFAULT 'use',
    created_by   UUID REFERENCES gratia.users(id) ON DELETE SET NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT vault_secret_grants_kind_chk CHECK (grantee_kind IN ('user', 'group')),
    CONSTRAINT vault_secret_grants_level_chk CHECK (grant_level IN ('use', 'manage')),
    CONSTRAINT vault_secret_grants_unique UNIQUE (secret_id, grantee_kind, grantee_id)
);
CREATE INDEX IF NOT EXISTS vault_secret_grants_grantee_idx
    ON gratia.vault_secret_grants (grantee_kind, grantee_id);
-- +goose StatementEnd

-- Compatibility refs on existing consumers (NULL = legacy seal still authoritative).
-- +goose StatementBegin
ALTER TABLE gratia.llm_providers
    ADD COLUMN IF NOT EXISTS vault_secret_id UUID REFERENCES gratia.vault_secrets(id) ON DELETE RESTRICT;
ALTER TABLE gratia.datasources
    ADD COLUMN IF NOT EXISTS vault_secret_id UUID REFERENCES gratia.vault_secrets(id) ON DELETE RESTRICT;
ALTER TABLE gratia.app_settings
    ADD COLUMN IF NOT EXISTS smtp_password_vault_id UUID REFERENCES gratia.vault_secrets(id) ON DELETE RESTRICT;
ALTER TABLE gratia.webhook_triggers
    ADD COLUMN IF NOT EXISTS vault_secret_id UUID REFERENCES gratia.vault_secrets(id) ON DELETE RESTRICT;
ALTER TABLE gratia.webhook_subscriptions
    ADD COLUMN IF NOT EXISTS vault_secret_id UUID REFERENCES gratia.vault_secrets(id) ON DELETE RESTRICT;
-- +goose StatementEnd

-- +goose StatementBegin
INSERT INTO gratia.permissions (code, description, assignable_to) VALUES
    ('secrets.read', 'List and get Vault secrets owned by or granted to the actor', 'user'),
    ('secrets.read_all_metadata', 'Global Vault inventory (name/type/status only)', 'user'),
    ('secrets.own', 'Create Vault secrets and manage own values, grants, and bindings', 'user'),
    ('secrets.bind_shared', 'Bind an explicitly granted Vault secret to an editable consumer', 'user'),
    ('secrets.manage', 'Full Vault lifecycle and grants', 'user')
ON CONFLICT (code) DO NOTHING;

INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name IN ('superadmin', 'admin')
  AND p.code IN ('secrets.read', 'secrets.read_all_metadata', 'secrets.own', 'secrets.bind_shared', 'secrets.manage')
ON CONFLICT DO NOTHING;

INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer'
  AND p.code IN ('secrets.read', 'secrets.own')
ON CONFLICT DO NOTHING;

INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name IN ('analyst', 'readonly')
  AND p.code = 'secrets.read'
ON CONFLICT DO NOTHING;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE VIEW gratia_metrics.vault_secrets AS
SELECT
    COUNT(*)::bigint AS secrets_total,
    COUNT(*) FILTER (WHERE status = 'active')::bigint AS secrets_active,
    COUNT(*) FILTER (WHERE status = 'disabled')::bigint AS secrets_disabled,
    (SELECT COUNT(*)::bigint FROM gratia.vault_secret_bindings) AS bindings_total,
    (SELECT COUNT(*)::bigint FROM gratia.vault_secret_grants) AS grants_total
FROM gratia.vault_secrets;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP VIEW IF EXISTS gratia_metrics.vault_secrets;
-- +goose StatementEnd

-- +goose StatementBegin
DELETE FROM gratia.role_permissions
WHERE permission_id IN (
    SELECT id FROM gratia.permissions
    WHERE code IN ('secrets.read', 'secrets.read_all_metadata', 'secrets.own', 'secrets.bind_shared', 'secrets.manage')
);
DELETE FROM gratia.permissions
WHERE code IN ('secrets.read', 'secrets.read_all_metadata', 'secrets.own', 'secrets.bind_shared', 'secrets.manage');
-- +goose StatementEnd

-- +goose StatementBegin
ALTER TABLE gratia.webhook_subscriptions DROP COLUMN IF EXISTS vault_secret_id;
ALTER TABLE gratia.webhook_triggers DROP COLUMN IF EXISTS vault_secret_id;
ALTER TABLE gratia.app_settings DROP COLUMN IF EXISTS smtp_password_vault_id;
ALTER TABLE gratia.datasources DROP COLUMN IF EXISTS vault_secret_id;
ALTER TABLE gratia.llm_providers DROP COLUMN IF EXISTS vault_secret_id;
-- +goose StatementEnd

-- +goose StatementBegin
DROP TABLE IF EXISTS gratia.vault_secret_grants;
DROP TABLE IF EXISTS gratia.vault_secret_bindings;
DROP TABLE IF EXISTS gratia.vault_secret_versions;
DROP TABLE IF EXISTS gratia.vault_secrets;
-- +goose StatementEnd
