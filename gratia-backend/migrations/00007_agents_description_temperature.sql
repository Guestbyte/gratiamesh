-- +goose Up
ALTER TABLE gratia.agents
    ADD COLUMN IF NOT EXISTS description TEXT,
    ADD COLUMN IF NOT EXISTS temperature DOUBLE PRECISION;

COMMENT ON COLUMN gratia.agents.description IS 'Human-readable summary for UI; not sent to the model';
COMMENT ON COLUMN gratia.agents.temperature IS 'Overrides linked LLM temperature when set';

-- +goose Down
ALTER TABLE gratia.agents
    DROP COLUMN IF EXISTS temperature,
    DROP COLUMN IF EXISTS description;
