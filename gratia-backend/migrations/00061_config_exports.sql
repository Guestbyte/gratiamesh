-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS gratia.config_exports (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    actor_user_id   UUID REFERENCES gratia.users(id) ON DELETE SET NULL,
    status          TEXT NOT NULL DEFAULT 'pending'
                    CHECK (status IN ('pending', 'running', 'completed', 'failed')),
    secrets_mode    TEXT NOT NULL DEFAULT 'omit'
                    CHECK (secrets_mode IN ('omit', 'encrypted_payload')),
    scope           JSONB NOT NULL DEFAULT '{}'::jsonb,
    s3_key          TEXT,
    content_type    TEXT,
    byte_size       BIGINT,
    sha256          TEXT,
    error_message   TEXT,
    mirror_meta     JSONB NOT NULL DEFAULT '{}'::jsonb,
    job_id          BIGINT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at    TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS config_exports_created_at_idx
    ON gratia.config_exports (created_at DESC);
CREATE INDEX IF NOT EXISTS config_exports_status_idx
    ON gratia.config_exports (status);
CREATE INDEX IF NOT EXISTS config_exports_actor_idx
    ON gratia.config_exports (actor_user_id, created_at DESC);

COMMENT ON TABLE gratia.config_exports IS
    'Config definition export artifacts (defs-only bundles). See docs/CONFIG_IMPORT_EXPORT_PLAN.md.';

INSERT INTO gratia.background_job_kind_policy (kind, description) VALUES
    ('ExportConfigJob', 'Build config definition bundle and store under exports/ prefix')
ON CONFLICT (kind) DO NOTHING;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM gratia.background_job_kind_policy WHERE kind = 'ExportConfigJob';
DROP TABLE IF EXISTS gratia.config_exports;
-- +goose StatementEnd
