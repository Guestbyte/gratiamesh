-- +goose Up
ALTER TABLE gratia.knowledge_chunks
    ADD COLUMN IF NOT EXISTS search_vector tsvector
    GENERATED ALWAYS AS (to_tsvector('simple', coalesce(content, ''))) STORED;

CREATE INDEX IF NOT EXISTS knowledge_chunks_search_vector_gin
    ON gratia.knowledge_chunks USING gin (search_vector);

COMMENT ON COLUMN gratia.knowledge_chunks.search_vector IS
    'FTS lexeme vector (simple) for hybrid RRF third branch; auto-maintained';

-- +goose Down
DROP INDEX IF EXISTS gratia.knowledge_chunks_search_vector_gin;
ALTER TABLE gratia.knowledge_chunks DROP COLUMN IF EXISTS search_vector;
