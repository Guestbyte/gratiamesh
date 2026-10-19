-- +goose Up
-- +goose StatementBegin

ALTER TABLE gratia.llm_providers
    ADD COLUMN IF NOT EXISTS api_key_enc BYTEA;

COMMENT ON COLUMN gratia.llm_providers.api_key IS
    'Legacy plaintext upstream key. New writes store NULL and seal api_key_enc.';
COMMENT ON COLUMN gratia.llm_providers.api_key_enc IS
    'AES-256-GCM sealed upstream API key (WSE1 legacy or WSE2 with key id).';

ALTER TABLE gratia.datasources
    ADD COLUMN IF NOT EXISTS config_secret_enc BYTEA;

COMMENT ON COLUMN gratia.datasources.config IS
    'Non-secret connection fields (host, bucket, tenant). Passwords live in config_secret_enc.';
COMMENT ON COLUMN gratia.datasources.config_secret_enc IS
    'AES-256-GCM JSON of secret fields extracted from config.';

ALTER TABLE gratia.knowledge
    ADD COLUMN IF NOT EXISTS s3_inline_secret_enc BYTEA,
    ADD COLUMN IF NOT EXISTS drive_inline_secret_enc BYTEA,
    ADD COLUMN IF NOT EXISTS git_inline_secret_enc BYTEA,
    ADD COLUMN IF NOT EXISTS web_inline_secret_enc BYTEA,
    ADD COLUMN IF NOT EXISTS microsoft365_inline_secret_enc BYTEA;

CREATE TABLE IF NOT EXISTS gratia.data_retention (
    id          BOOLEAN PRIMARY KEY DEFAULT true CHECK (id),
    chat_days   INT NOT NULL DEFAULT 0 CHECK (chat_days >= 0 AND chat_days <= 3650),
    usage_days  INT NOT NULL DEFAULT 0 CHECK (usage_days >= 0 AND usage_days <= 3650),
    audit_days  INT NOT NULL DEFAULT 0 CHECK (audit_days >= 0 AND audit_days <= 3650),
    export_days INT NOT NULL DEFAULT 0 CHECK (export_days >= 0 AND export_days <= 3650),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO gratia.data_retention (id)
VALUES (true)
ON CONFLICT (id) DO NOTHING;

COMMENT ON TABLE gratia.data_retention IS
    'Product retention in days. 0 keeps the rows. Jobs stay on app_settings.job_retention_days.';

INSERT INTO gratia.background_job_kind_policy (kind, description) VALUES
    ('RebuildHNSWIndexJob', 'Create partial HNSW indexes for chunk embeddings'),
    ('ReconcileObjectStorageJob', 'Report missing objects and delete capped orphan keys')
ON CONFLICT (kind) DO NOTHING;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DELETE FROM gratia.background_job_kind_policy
WHERE kind IN ('RebuildHNSWIndexJob', 'ReconcileObjectStorageJob');

DROP TABLE IF EXISTS gratia.data_retention;

ALTER TABLE gratia.knowledge
    DROP COLUMN IF EXISTS microsoft365_inline_secret_enc,
    DROP COLUMN IF EXISTS web_inline_secret_enc,
    DROP COLUMN IF EXISTS git_inline_secret_enc,
    DROP COLUMN IF EXISTS drive_inline_secret_enc,
    DROP COLUMN IF EXISTS s3_inline_secret_enc;

ALTER TABLE gratia.datasources DROP COLUMN IF EXISTS config_secret_enc;
ALTER TABLE gratia.llm_providers DROP COLUMN IF EXISTS api_key_enc;

-- +goose StatementEnd
