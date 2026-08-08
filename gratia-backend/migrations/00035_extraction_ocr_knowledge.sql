-- +goose Up
-- +goose StatementBegin
-- Fase 5c — per-knowledge OCR override (inherit global extraction_ocr_enabled).
ALTER TABLE gratia.knowledge
    ADD COLUMN IF NOT EXISTS extraction_ocr_mode TEXT NOT NULL DEFAULT 'inherit'
        CHECK (extraction_ocr_mode IN ('inherit', 'on', 'off'));

COMMENT ON COLUMN gratia.knowledge.extraction_ocr_mode IS
    'inherit = app_settings.extraction_ocr_enabled; on|off = force OCR for this collection (mode internal only).';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.knowledge DROP COLUMN IF EXISTS extraction_ocr_mode;
-- +goose StatementEnd
