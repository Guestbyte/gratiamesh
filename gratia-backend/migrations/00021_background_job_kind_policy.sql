-- +goose Up
CREATE TABLE IF NOT EXISTS gratia.background_job_kind_policy (
    kind        TEXT PRIMARY KEY,
    paused      BOOLEAN NOT NULL DEFAULT false,
    description TEXT NOT NULL DEFAULT '',
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO gratia.background_job_kind_policy (kind, description) VALUES
    ('IngestKnowledgeJob', 'Full knowledge ingest pipeline (legacy batch)'),
    ('IngestKnowledgeDocumentJob', 'Tika extract + chunk one document'),
    ('SyncKnowledgeS3Job', 'S3 list, enqueue ingests, tombstone, finalize'),
    ('SyncKnowledgeDriveJob', 'Google Drive sync phases'),
    ('SyncKnowledgeGitJob', 'Git repo sync phases'),
    ('SyncKnowledgeWebJob', 'Web crawl list, enqueue, tombstone, finalize'),
    ('AgentRunJob', 'Async agent graph execution'),
    ('ReconcileBifrostJob', 'Mirror LLM providers and API keys into Bifrost gateway'),
    ('ReindexEmbeddingsJob', 'Rebuild chunk embeddings for a collection')
ON CONFLICT (kind) DO NOTHING;

-- +goose Down
DROP TABLE IF EXISTS gratia.background_job_kind_policy;
