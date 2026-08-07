-- +goose Up
-- +goose StatementBegin
-- Per-knowledge extraction override. inherit (default) follows app_settings.extraction_mode.
-- See docs/PLAN_EXTRACTION_INTERNAL.md §4.2.

ALTER TABLE gratia.knowledge
    ADD COLUMN IF NOT EXISTS extraction_mode TEXT NOT NULL DEFAULT 'inherit'
        CHECK (extraction_mode IN ('inherit', 'tika', 'internal'));

COMMENT ON COLUMN gratia.knowledge.extraction_mode IS
    'inherit = app_settings.extraction_mode; tika|internal = override. Applies to all documents in this knowledge.';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.knowledge DROP COLUMN IF EXISTS extraction_mode;
-- +goose StatementEnd
