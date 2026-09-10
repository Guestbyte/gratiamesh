-- +goose Up
ALTER TABLE gratia.agents
    ADD COLUMN IF NOT EXISTS orchestration_config JSONB NOT NULL DEFAULT '{}';

ALTER TABLE gratia.agents DROP CONSTRAINT IF EXISTS agents_agent_type_check;

UPDATE gratia.agents SET agent_type = 'leaf' WHERE agent_type IN ('simple_chat', 'rag');

ALTER TABLE gratia.agents
    ADD CONSTRAINT agents_agent_type_check
    CHECK (agent_type IN ('leaf', 'chain', 'supervisor', 'external'));

ALTER TABLE gratia.agents ALTER COLUMN agent_type SET DEFAULT 'leaf';

-- +goose Down
ALTER TABLE gratia.agents DROP CONSTRAINT IF EXISTS agents_agent_type_check;
ALTER TABLE gratia.agents
    ADD CONSTRAINT agents_agent_type_check
    CHECK (agent_type IN ('simple_chat', 'rag', 'external'));

UPDATE gratia.agents SET agent_type = 'simple_chat' WHERE agent_type = 'leaf';

ALTER TABLE gratia.agents ALTER COLUMN agent_type SET DEFAULT 'simple_chat';

ALTER TABLE gratia.agents DROP COLUMN IF EXISTS orchestration_config;
