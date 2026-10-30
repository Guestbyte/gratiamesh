-- +goose Up
-- +goose StatementBegin
-- Live activity timeline (tool / delegate / HITL) on agent SSE runs.
ALTER TABLE gratia.agents
    ADD COLUMN IF NOT EXISTS show_execution_steps BOOLEAN NOT NULL DEFAULT true;

COMMENT ON COLUMN gratia.agents.show_execution_steps IS
    'When true, streamed agent runs emit localized execution-step events (event: step).';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.agents DROP COLUMN IF EXISTS show_execution_steps;
-- +goose StatementEnd
