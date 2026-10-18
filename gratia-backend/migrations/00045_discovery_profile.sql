-- +goose Up
-- +goose StatementBegin
-- Data Intelligence profile per knowledge collection.
-- UI: Off | Light | Standard | Deep — see docs/PLAN_KNOWLEDGE_DISCOVERY.md

ALTER TABLE gratia.knowledge
    ADD COLUMN IF NOT EXISTS discovery_profile TEXT NOT NULL DEFAULT 'off'
        CHECK (discovery_profile IN ('off', 'lite', 'standard', 'deep'));

COMMENT ON COLUMN gratia.knowledge.discovery_profile IS
    'Data Intelligence: off|lite|standard|deep. lite=L0+L1 (no LLM). Post-ingest async discovery.';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.knowledge DROP COLUMN IF EXISTS discovery_profile;
-- +goose StatementEnd
