-- +goose Up
-- +goose StatementBegin

ALTER TABLE gratia.knowledge DROP CONSTRAINT IF EXISTS knowledge_status_check;
ALTER TABLE gratia.knowledge
    ADD CONSTRAINT knowledge_status_check
        CHECK (status IN ('pending', 'extracting', 'embedding', 'ready', 'error', 'degraded'));

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE gratia.knowledge DROP CONSTRAINT IF EXISTS knowledge_status_check;
ALTER TABLE gratia.knowledge
    ADD CONSTRAINT knowledge_status_check
        CHECK (status IN ('pending', 'extracting', 'embedding', 'ready', 'error'));

-- +goose StatementEnd
