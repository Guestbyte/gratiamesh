-- +goose Up
-- +goose StatementBegin
-- Fase 1 — toggle extraction stack (Tika default, internal override per-knowledge).
-- OCR columns present from Fase 1; the OCR pipeline lands in Fase 3.
-- See docs/PLAN_EXTRACTION_INTERNAL.md.

ALTER TABLE gratia.app_settings
    ADD COLUMN IF NOT EXISTS extraction_mode TEXT NOT NULL DEFAULT 'tika'
        CHECK (extraction_mode IN ('tika', 'internal')),
    ADD COLUMN IF NOT EXISTS extraction_ocr_enabled BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS extraction_ocr_llm_id UUID
        REFERENCES gratia.llms(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS extraction_ocr_config JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS extraction_max_bytes BIGINT NOT NULL DEFAULT 52428800;

COMMENT ON COLUMN gratia.app_settings.extraction_mode IS
    'Global default extraction backend. tika = Apache Tika sidecar (default). internal = in-process Go stack (Fase 2+).';
COMMENT ON COLUMN gratia.app_settings.extraction_ocr_enabled IS
    'Reserved for Fase 3 — toggles Bifrost multimodal OCR for scanned PDFs. Currently a no-op flag.';
COMMENT ON COLUMN gratia.app_settings.extraction_ocr_llm_id IS
    'Reserved for Fase 3 — vision LLM used to describe images extracted from documents.';
COMMENT ON COLUMN gratia.app_settings.extraction_ocr_config IS
    'Reserved for Fase 3 — JSONB knobs (prompt, timeout, max_images, concurrency).';
COMMENT ON COLUMN gratia.app_settings.extraction_max_bytes IS
    'Hard ceiling applied by handlers.UploadKnowledge via http.MaxBytesReader and by extractText before parsers.';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.app_settings
    DROP COLUMN IF EXISTS extraction_max_bytes,
    DROP COLUMN IF EXISTS extraction_ocr_config,
    DROP COLUMN IF EXISTS extraction_ocr_llm_id,
    DROP COLUMN IF EXISTS extraction_ocr_enabled,
    DROP COLUMN IF EXISTS extraction_mode;
-- +goose StatementEnd
