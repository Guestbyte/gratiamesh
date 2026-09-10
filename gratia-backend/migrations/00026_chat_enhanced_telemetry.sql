-- +goose Up
-- +goose StatementBegin

-- Añadir campos para telemetría completa del nuevo chat
ALTER TABLE gratia.chat_messages 
ADD COLUMN IF NOT EXISTS reasoning_content TEXT,
ADD COLUMN IF NOT EXISTS input_tokens INT DEFAULT 0,
ADD COLUMN IF NOT EXISTS output_tokens INT DEFAULT 0,
ADD COLUMN IF NOT EXISTS total_tokens INT DEFAULT 0,
ADD COLUMN IF NOT EXISTS knowledge_refs JSONB DEFAULT '[]'::jsonb,
ADD COLUMN IF NOT EXISTS model_used TEXT,
ADD COLUMN IF NOT EXISTS agent_used TEXT;

-- Renombrar tokens_in/tokens_out existentes si existen
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = 'chat_messages' AND column_name = 'tokens_in') THEN
    -- Copiar datos si existen
    UPDATE gratia.chat_messages SET input_tokens = COALESCE(tokens_in, 0) WHERE input_tokens = 0;
    UPDATE gratia.chat_messages SET output_tokens = COALESCE(tokens_out, 0) WHERE output_tokens = 0;
  END IF;
END $$;

-- Índice para búsqueda por tools/knowledges
CREATE INDEX IF NOT EXISTS idx_chat_messages_telemetry 
ON gratia.chat_messages USING gin(knowledge_refs);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE gratia.chat_messages 
DROP COLUMN IF EXISTS reasoning_content,
DROP COLUMN IF EXISTS input_tokens,
DROP COLUMN IF EXISTS output_tokens,
DROP COLUMN IF EXISTS total_tokens,
DROP COLUMN IF EXISTS knowledge_refs,
DROP COLUMN IF EXISTS model_used,
DROP COLUMN IF EXISTS agent_used;

DROP INDEX IF EXISTS gratia.idx_chat_messages_telemetry;

-- +goose StatementEnd
