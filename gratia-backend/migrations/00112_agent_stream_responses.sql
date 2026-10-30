-- +goose Up
-- +goose StatementBegin
-- Per-agent SSE: when true, POST /agents/{id}/run?stream=1 emits token deltas.
ALTER TABLE gratia.agents
    ADD COLUMN IF NOT EXISTS stream_responses BOOLEAN NOT NULL DEFAULT true;

COMMENT ON COLUMN gratia.agents.stream_responses IS
    'When true, agent runs that request stream emit assistant text deltas over SSE.';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.agents DROP COLUMN IF EXISTS stream_responses;
-- +goose StatementEnd
