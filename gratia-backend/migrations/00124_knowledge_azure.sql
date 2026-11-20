-- +goose Up
-- +goose StatementBegin

ALTER TABLE gratia.knowledge
    DROP CONSTRAINT IF EXISTS knowledge_source_type_check;

ALTER TABLE gratia.knowledge
    ADD CONSTRAINT knowledge_source_type_check
        CHECK (source_type IN (
            'files', 's3', 'drive', 'git', 'web', 'rss', 'graph', 'microsoft365',
            'azure_blob', 'azure_ai_search'
        ));

ALTER TABLE gratia.knowledge
    ADD COLUMN IF NOT EXISTS azure_blob_connection_mode TEXT
        CHECK (azure_blob_connection_mode IS NULL OR azure_blob_connection_mode IN (
            'external_datasource', 'external_inline'
        )),
    ADD COLUMN IF NOT EXISTS azure_blob_inline_config JSONB,
    ADD COLUMN IF NOT EXISTS azure_blob_inline_secret_enc BYTEA,
    ADD COLUMN IF NOT EXISTS azure_blob_prefix TEXT,
    ADD COLUMN IF NOT EXISTS azure_blob_file_pattern TEXT NOT NULL DEFAULT '*',
    ADD COLUMN IF NOT EXISTS azure_search_connection_mode TEXT
        CHECK (azure_search_connection_mode IS NULL OR azure_search_connection_mode IN (
            'external_datasource', 'external_inline'
        )),
    ADD COLUMN IF NOT EXISTS azure_search_inline_config JSONB,
    ADD COLUMN IF NOT EXISTS azure_search_inline_secret_enc BYTEA;

CREATE INDEX IF NOT EXISTS knowledge_azure_blob_sync_schedule_idx
    ON gratia.knowledge (next_sync_at)
    WHERE source_type = 'azure_blob'
      AND sync_schedule IS NOT NULL
      AND sync_schedule <> '';

ALTER TABLE gratia.datasources
    DROP CONSTRAINT IF EXISTS datasources_kind_check;

ALTER TABLE gratia.datasources
    ADD CONSTRAINT datasources_kind_check
        CHECK (kind IN (
            'postgres', 'mysql', 'sqlserver', 'oracle',
            's3', 'minio', 'drive', 'git',
            'azure_blob', 'azure_ai_search'
        ));

INSERT INTO gratia.background_job_kind_policy (kind, description) VALUES
    ('SyncKnowledgeAzureBlobJob', 'Azure Blob sync list/enqueue/tombstone/finalize')
ON CONFLICT (kind) DO NOTHING;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE gratia.knowledge
    DROP CONSTRAINT IF EXISTS knowledge_source_type_check;

ALTER TABLE gratia.knowledge
    ADD CONSTRAINT knowledge_source_type_check
        CHECK (source_type IN (
            'files', 's3', 'drive', 'git', 'web', 'rss', 'graph', 'microsoft365'
        ));

DROP INDEX IF EXISTS knowledge_azure_blob_sync_schedule_idx;

ALTER TABLE gratia.knowledge
    DROP COLUMN IF EXISTS azure_search_inline_secret_enc,
    DROP COLUMN IF EXISTS azure_search_inline_config,
    DROP COLUMN IF EXISTS azure_search_connection_mode,
    DROP COLUMN IF EXISTS azure_blob_file_pattern,
    DROP COLUMN IF EXISTS azure_blob_prefix,
    DROP COLUMN IF EXISTS azure_blob_inline_secret_enc,
    DROP COLUMN IF EXISTS azure_blob_inline_config,
    DROP COLUMN IF EXISTS azure_blob_connection_mode;

ALTER TABLE gratia.datasources
    DROP CONSTRAINT IF EXISTS datasources_kind_check;

ALTER TABLE gratia.datasources
    ADD CONSTRAINT datasources_kind_check
        CHECK (kind IN (
            'postgres', 'mysql', 'sqlserver', 'oracle',
            's3', 'minio', 'drive', 'git'
        ));

DELETE FROM gratia.background_job_kind_policy WHERE kind = 'SyncKnowledgeAzureBlobJob';

-- +goose StatementEnd
