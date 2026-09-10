-- +goose Up
-- +goose StatementBegin

ALTER TABLE gratia.llm_providers
    ADD COLUMN IF NOT EXISTS api_key TEXT;

COMMENT ON COLUMN gratia.llm_providers.api_key IS
    'Shared upstream API key for all LLMs of this provider name; gratia.llms.api_key overrides when set.';

-- Relax kind constraint so declarative providers match Bifrost names (openrouter, gemini, …).
ALTER TABLE gratia.llm_providers DROP CONSTRAINT IF EXISTS llm_providers_kind_check;
ALTER TABLE gratia.llm_providers ADD CONSTRAINT llm_providers_kind_check
    CHECK (kind IN (
        'openai', 'anthropic', 'google', 'gemini', 'azure', 'groq', 'ollama',
        'openrouter', 'bedrock', 'cohere', 'mistral', 'custom'
    ));

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE gratia.llm_providers DROP COLUMN IF EXISTS api_key;

ALTER TABLE gratia.llm_providers DROP CONSTRAINT IF EXISTS llm_providers_kind_check;
ALTER TABLE gratia.llm_providers ADD CONSTRAINT llm_providers_kind_check
    CHECK (kind IN ('openai', 'anthropic', 'google', 'azure', 'groq', 'ollama', 'custom'));

-- +goose StatementEnd
