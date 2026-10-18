-- +goose Up
-- +goose StatementBegin

ALTER TABLE gratia.knowledge
    ADD COLUMN IF NOT EXISTS source_type TEXT NOT NULL DEFAULT 'files'
        CHECK (source_type IN ('files', 's3')),
    ADD COLUMN IF NOT EXISTS s3_prefix TEXT,
    ADD COLUMN IF NOT EXISTS s3_bucket TEXT;

CREATE TABLE IF NOT EXISTS gratia.knowledge_documents (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    knowledge_id    UUID NOT NULL REFERENCES gratia.knowledge(id) ON DELETE CASCADE,
    file_name       TEXT NOT NULL,
    content_type    TEXT,
    file_size       BIGINT,
    storage_key     TEXT,
    extracted_text  TEXT,
    status          TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'extracting', 'embedding', 'ready', 'error')),
    source_uri      TEXT,
    error_count     INT NOT NULL DEFAULT 0,
    last_error      TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS knowledge_documents_knowledge_idx
    ON gratia.knowledge_documents (knowledge_id, created_at DESC);

CREATE UNIQUE INDEX IF NOT EXISTS knowledge_documents_source_uri_idx
    ON gratia.knowledge_documents (knowledge_id, source_uri)
    WHERE source_uri IS NOT NULL AND source_uri <> '';

-- Backfill one document per legacy knowledge row that had file content.
INSERT INTO gratia.knowledge_documents (
    knowledge_id, file_name, content_type, file_size, storage_key, extracted_text, status, source_uri
)
SELECT
    k.id,
    COALESCE(NULLIF(k.file_name, ''), k.name),
    k.content_type,
    k.file_size,
    k.storage_key,
    k.extracted_text,
    CASE k.status
        WHEN 'ready' THEN 'ready'
        WHEN 'error' THEN 'error'
        WHEN 'embedding' THEN 'embedding'
        WHEN 'extracting' THEN 'extracting'
        ELSE 'pending'
    END,
    CASE WHEN k.storage_key IS NOT NULL AND k.storage_key <> '' THEN 'legacy:' || k.id::text ELSE NULL END
FROM gratia.knowledge k
WHERE (k.file_name IS NOT NULL AND k.file_name <> '')
   OR (k.storage_key IS NOT NULL AND k.storage_key <> '')
   OR (k.extracted_text IS NOT NULL AND k.extracted_text <> '')
AND NOT EXISTS (
    SELECT 1 FROM gratia.knowledge_documents d
    WHERE d.knowledge_id = k.id
      AND d.source_uri = 'legacy:' || k.id::text
);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP TABLE IF EXISTS gratia.knowledge_documents;

ALTER TABLE gratia.knowledge
    DROP COLUMN IF EXISTS s3_bucket,
    DROP COLUMN IF EXISTS s3_prefix,
    DROP COLUMN IF EXISTS source_type;

-- +goose StatementEnd
