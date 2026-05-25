-- +goose Up
-- +goose StatementBegin

ALTER TABLE gratia.knowledge
    ADD COLUMN IF NOT EXISTS embedding_llm_id UUID REFERENCES gratia.llms(id) ON DELETE RESTRICT;

CREATE INDEX IF NOT EXISTS knowledge_embedding_llm_idx ON gratia.knowledge (embedding_llm_id);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP INDEX IF EXISTS gratia.knowledge_embedding_llm_idx;

ALTER TABLE gratia.knowledge
    DROP COLUMN IF EXISTS embedding_llm_id;

-- +goose StatementEnd
