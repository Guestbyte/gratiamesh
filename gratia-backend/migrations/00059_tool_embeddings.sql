-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS gratia.tool_embeddings (
    tool_id         UUID NOT NULL REFERENCES gratia.tools(id) ON DELETE CASCADE,
    embedding_model TEXT NOT NULL,
    embedding_dim   INT NOT NULL,
    embedding       vector NOT NULL,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (tool_id, embedding_model)
);

CREATE INDEX IF NOT EXISTS tool_embeddings_model_idx
    ON gratia.tool_embeddings (embedding_model);

COMMENT ON TABLE gratia.tool_embeddings IS
  'Vector embeddings for Tool RAG (name+description). See docs/PLAN_CONTEXT_POLICY.md F2.';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS gratia.tool_embeddings CASCADE;
-- +goose StatementEnd
