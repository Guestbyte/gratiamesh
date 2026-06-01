-- +goose Up
-- +goose StatementBegin
ALTER TABLE gratia.chat_sessions
    ALTER COLUMN agent_id DROP NOT NULL;

ALTER TABLE gratia.chat_sessions
    ADD COLUMN IF NOT EXISTS llm_id UUID REFERENCES gratia.llms(id) ON DELETE SET NULL;

ALTER TABLE gratia.chat_sessions DROP CONSTRAINT IF EXISTS chat_sessions_target_check;
ALTER TABLE gratia.chat_sessions ADD CONSTRAINT chat_sessions_target_check
    CHECK (agent_id IS NOT NULL OR llm_id IS NOT NULL);

CREATE INDEX IF NOT EXISTS chat_sessions_llm_id_idx ON gratia.chat_sessions (llm_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS gratia.chat_sessions_llm_id_idx;
ALTER TABLE gratia.chat_sessions DROP CONSTRAINT IF EXISTS chat_sessions_target_check;
ALTER TABLE gratia.chat_sessions DROP COLUMN IF EXISTS llm_id;
ALTER TABLE gratia.chat_sessions ALTER COLUMN agent_id SET NOT NULL;
-- +goose StatementEnd
