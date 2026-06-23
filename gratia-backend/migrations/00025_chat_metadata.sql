-- +goose Up
-- +goose StatementBegin
ALTER TABLE gratia.chat_messages 
ADD COLUMN IF NOT EXISTS reasoning_content TEXT,
ADD COLUMN IF NOT EXISTS input_tokens INT DEFAULT 0,
ADD COLUMN IF NOT EXISTS output_tokens INT DEFAULT 0,
ADD COLUMN IF NOT EXISTS total_tokens INT DEFAULT 0,
ADD COLUMN IF NOT EXISTS tool_calls JSONB DEFAULT '[]'::jsonb,
ADD COLUMN IF NOT EXISTS knowledge_refs JSONB DEFAULT '[]'::jsonb,
ADD COLUMN IF NOT EXISTS model_used TEXT,
ADD COLUMN IF NOT EXISTS agent_used TEXT;

-- Índice para búsqueda por tools/knowledges
CREATE INDEX IF NOT EXISTS idx_chat_messages_telemetry 
ON gratia.chat_messages USING gin(tool_calls, knowledge_refs);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.chat_messages 
DROP COLUMN IF EXISTS reasoning_content,
DROP COLUMN IF EXISTS input_tokens,
DROP COLUMN IF EXISTS output_tokens,
DROP COLUMN IF EXISTS total_tokens,
DROP COLUMN IF EXISTS tool_calls,
DROP COLUMN IF EXISTS knowledge_refs,
DROP COLUMN IF EXISTS model_used,
DROP COLUMN IF EXISTS agent_used;

DROP INDEX IF EXISTS gratia.idx_chat_messages_telemetry;
-- +goose StatementEnd
