-- +goose Up
-- +goose StatementBegin
ALTER TABLE gratia.llm_providers
    ADD COLUMN IF NOT EXISTS upstream text NOT NULL DEFAULT 'bifrost';

ALTER TABLE gratia.llm_providers
    DROP CONSTRAINT IF EXISTS llm_providers_upstream_check;

ALTER TABLE gratia.llm_providers
    ADD CONSTRAINT llm_providers_upstream_check
    CHECK (upstream IN ('direct', 'bifrost'));

COMMENT ON COLUMN gratia.llm_providers.upstream IS
    'LLM call route for this provider: bifrost (gateway) or direct (upstream OpenAI-compatible API).';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.llm_providers DROP CONSTRAINT IF EXISTS llm_providers_upstream_check;
ALTER TABLE gratia.llm_providers DROP COLUMN IF EXISTS upstream;
-- +goose StatementEnd
