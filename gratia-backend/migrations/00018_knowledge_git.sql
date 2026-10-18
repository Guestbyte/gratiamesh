-- +goose Up
-- +goose StatementBegin

ALTER TABLE gratia.knowledge
    DROP CONSTRAINT IF EXISTS knowledge_source_type_check;

ALTER TABLE gratia.knowledge
    ADD CONSTRAINT knowledge_source_type_check
        CHECK (source_type IN ('files', 's3', 'drive', 'git'));

ALTER TABLE gratia.knowledge
    ADD COLUMN IF NOT EXISTS git_connection_mode TEXT
        CHECK (git_connection_mode IS NULL OR git_connection_mode IN (
            'external_datasource', 'external_inline'
        )),
    ADD COLUMN IF NOT EXISTS git_inline_config JSONB,
    ADD COLUMN IF NOT EXISTS git_path_prefix TEXT,
    ADD COLUMN IF NOT EXISTS git_branch TEXT,
    ADD COLUMN IF NOT EXISTS git_last_commit_sha TEXT;

CREATE INDEX IF NOT EXISTS knowledge_git_sync_schedule_idx
    ON gratia.knowledge (next_sync_at)
    WHERE source_type = 'git'
      AND sync_schedule IS NOT NULL
      AND sync_schedule <> '';

ALTER TABLE gratia.datasources
    DROP CONSTRAINT IF EXISTS datasources_kind_check;

ALTER TABLE gratia.datasources
    ADD CONSTRAINT datasources_kind_check
        CHECK (kind IN ('postgres', 'mysql', 'sqlserver', 'oracle', 's3', 'minio', 'drive', 'git'));

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP INDEX IF EXISTS gratia.knowledge_git_sync_schedule_idx;

ALTER TABLE gratia.knowledge
    DROP COLUMN IF EXISTS git_last_commit_sha,
    DROP COLUMN IF EXISTS git_branch,
    DROP COLUMN IF EXISTS git_path_prefix,
    DROP COLUMN IF EXISTS git_inline_config,
    DROP COLUMN IF EXISTS git_connection_mode;

ALTER TABLE gratia.knowledge
    DROP CONSTRAINT IF EXISTS knowledge_source_type_check;

ALTER TABLE gratia.knowledge
    ADD CONSTRAINT knowledge_source_type_check
        CHECK (source_type IN ('files', 's3', 'drive'));

ALTER TABLE gratia.datasources
    DROP CONSTRAINT IF EXISTS datasources_kind_check;

ALTER TABLE gratia.datasources
    ADD CONSTRAINT datasources_kind_check
        CHECK (kind IN ('postgres', 'mysql', 'sqlserver', 'oracle', 's3', 'minio', 'drive'));

-- +goose StatementEnd
