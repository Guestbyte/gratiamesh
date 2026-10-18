-- +goose Up
-- +goose StatementBegin
-- Auto-delete background_jobs older than N days, any status (live-read by jobs.Runner).
ALTER TABLE gratia.app_settings
    ADD COLUMN IF NOT EXISTS job_retention_days INT NOT NULL DEFAULT 60
        CHECK (job_retention_days >= 1 AND job_retention_days <= 3650);

COMMENT ON COLUMN gratia.app_settings.job_retention_days IS
    'Delete background_jobs older than this many days (any status). Runner reads this live; change applies without restart.';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.app_settings
    DROP COLUMN IF EXISTS job_retention_days;
-- +goose StatementEnd
