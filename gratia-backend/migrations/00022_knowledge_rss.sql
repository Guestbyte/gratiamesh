-- +goose Up
-- +goose StatementBegin
ALTER TABLE gratia.knowledge
  DROP CONSTRAINT IF EXISTS knowledge_source_type_check;

ALTER TABLE gratia.knowledge
  ADD CONSTRAINT knowledge_source_type_check
    CHECK (source_type IN ('files', 's3', 'drive', 'git', 'web', 'rss'));
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.knowledge
  DROP CONSTRAINT IF EXISTS knowledge_source_type_check;

ALTER TABLE gratia.knowledge
  ADD CONSTRAINT knowledge_source_type_check
    CHECK (source_type IN ('files', 's3', 'drive', 'git', 'web'));
-- +goose StatementEnd
