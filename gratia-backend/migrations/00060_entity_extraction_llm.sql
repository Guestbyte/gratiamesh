-- +goose Up
-- +goose StatementBegin
-- Global default chat LLM for knowledge-graph entity extraction (textgraphsvc).
-- Per-collection override lives in knowledge.graph_config.extraction_llm_id.
-- See docs/MODEL_CATALOG.md · docs/GRAPH_MEMORY_PLAN.md.

ALTER TABLE gratia.app_settings
    ADD COLUMN IF NOT EXISTS entity_extraction_llm_id UUID
        REFERENCES gratia.llms(id) ON DELETE SET NULL;

COMMENT ON COLUMN gratia.app_settings.entity_extraction_llm_id IS
    'Default chat LLM for graph entity/relationship extraction (Bifrost). NULL = worker fallback model string.';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.app_settings
    DROP COLUMN IF EXISTS entity_extraction_llm_id;
-- +goose StatementEnd
