-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS gratia.config_imports (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    actor_user_id   UUID REFERENCES gratia.users(id) ON DELETE SET NULL,
    status          TEXT NOT NULL DEFAULT 'pending'
                    CHECK (status IN ('pending', 'running', 'completed', 'failed', 'dry_run')),
    secrets_mode    TEXT NOT NULL DEFAULT 'omit'
                    CHECK (secrets_mode IN ('omit', 'encrypted_payload')),
    dry_run         BOOLEAN NOT NULL DEFAULT true,
    strategy        TEXT NOT NULL DEFAULT 'merge'
                    CHECK (strategy IN ('merge')),
    replacements    JSONB NOT NULL DEFAULT '[]'::jsonb,
    plan            JSONB NOT NULL DEFAULT '{}'::jsonb,
    source_s3_key   TEXT,
    source_sha256   TEXT,
    byte_size       BIGINT,
    error_message   TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at    TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS config_imports_created_at_idx
    ON gratia.config_imports (created_at DESC);
CREATE INDEX IF NOT EXISTS config_imports_status_idx
    ON gratia.config_imports (status);
CREATE INDEX IF NOT EXISTS config_imports_actor_idx
    ON gratia.config_imports (actor_user_id, created_at DESC);

COMMENT ON TABLE gratia.config_imports IS
    'Config definition import runs (dry-run + apply). See docs/CONFIG_IMPORT_EXPORT_PLAN.md.';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS gratia.config_imports;
-- +goose StatementEnd
