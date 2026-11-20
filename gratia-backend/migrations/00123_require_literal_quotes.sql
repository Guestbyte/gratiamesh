-- +goose Up
-- +goose StatementBegin
ALTER TABLE gratia.agents
  ADD COLUMN IF NOT EXISTS require_literal_quotes BOOLEAN NOT NULL DEFAULT false;

COMMENT ON COLUMN gratia.agents.require_literal_quotes IS
  'G7: when true (and require_rag_citation), verify assistant quotes against knowledge chunks (soft badges; no refuse).';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.agents DROP COLUMN IF EXISTS require_literal_quotes;
-- +goose StatementEnd
