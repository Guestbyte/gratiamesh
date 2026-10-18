-- +goose Up
-- +goose StatementBegin
-- Dedupe key for background jobs: prevents enqueueing the same logical work
-- twice while a previous instance is pending or running. The unique partial
-- index only covers pending/running rows, so a dedupe_key is released as soon
-- as a job completes or fails (allowing deliberate re-enqueue after failure).

ALTER TABLE gratia.background_jobs
    ADD COLUMN IF NOT EXISTS dedupe_key TEXT;

CREATE UNIQUE INDEX IF NOT EXISTS uq_background_jobs_dedupe_pending_running
    ON gratia.background_jobs (dedupe_key)
    WHERE dedupe_key IS NOT NULL AND status IN ('pending','running');
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS gratia.uq_background_jobs_dedupe_pending_running;
ALTER TABLE gratia.background_jobs
    DROP COLUMN IF EXISTS dedupe_key;
-- +goose StatementEnd