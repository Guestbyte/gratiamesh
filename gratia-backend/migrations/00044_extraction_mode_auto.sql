-- +goose Up
-- +goose StatementBegin
-- extraction_mode=auto (per-document MIME router) + document status skipped + ingest pause flags.
-- See docs/PLAN_EXTRACTION_MIME_ROUTER.md

ALTER TABLE gratia.app_settings DROP CONSTRAINT IF EXISTS app_settings_extraction_mode_check;
ALTER TABLE gratia.app_settings
  ADD CONSTRAINT app_settings_extraction_mode_check
  CHECK (extraction_mode IN ('tika', 'internal', 'auto'));

COMMENT ON COLUMN gratia.app_settings.extraction_mode IS
  'tika | internal | auto (per-document MIME router: internal-capable → Go stack, else Tika)';

ALTER TABLE gratia.knowledge DROP CONSTRAINT IF EXISTS knowledge_extraction_mode_check;
ALTER TABLE gratia.knowledge
  ADD CONSTRAINT knowledge_extraction_mode_check
  CHECK (extraction_mode IN ('inherit', 'tika', 'internal', 'auto'));

ALTER TABLE gratia.knowledge
  ALTER COLUMN extraction_mode SET DEFAULT 'auto';

COMMENT ON COLUMN gratia.knowledge.extraction_mode IS
  'inherit = app_settings; tika|internal|auto = override. auto routes per document MIME.';

ALTER TABLE gratia.knowledge_documents DROP CONSTRAINT IF EXISTS knowledge_documents_status_check;
ALTER TABLE gratia.knowledge_documents
  ADD CONSTRAINT knowledge_documents_status_check
  CHECK (status IN ('pending', 'extracting', 'embedding', 'ready', 'error', 'skipped'));

COMMENT ON COLUMN gratia.knowledge_documents.status IS
  'pending|extracting|embedding|ready|error|skipped. skipped = omitted (e.g. auto + Tika off + MIME not internal-capable).';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
UPDATE gratia.knowledge_documents SET status = 'error' WHERE status = 'skipped';

ALTER TABLE gratia.knowledge_documents DROP CONSTRAINT IF EXISTS knowledge_documents_status_check;
ALTER TABLE gratia.knowledge_documents
  ADD CONSTRAINT knowledge_documents_status_check
  CHECK (status IN ('pending', 'extracting', 'embedding', 'ready', 'error'));

ALTER TABLE gratia.knowledge ALTER COLUMN extraction_mode SET DEFAULT 'inherit';

ALTER TABLE gratia.knowledge DROP CONSTRAINT IF EXISTS knowledge_extraction_mode_check;
ALTER TABLE gratia.knowledge
  ADD CONSTRAINT knowledge_extraction_mode_check
  CHECK (extraction_mode IN ('inherit', 'tika', 'internal'));

ALTER TABLE gratia.app_settings DROP CONSTRAINT IF EXISTS app_settings_extraction_mode_check;
ALTER TABLE gratia.app_settings
  ADD CONSTRAINT app_settings_extraction_mode_check
  CHECK (extraction_mode IN ('tika', 'internal'));
-- +goose StatementEnd
