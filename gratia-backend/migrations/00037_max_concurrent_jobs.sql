-- +goose Up
-- +goose StatementBegin
-- Per-worker background job concurrency (live-read by jobs.Runner; no pod restart).
ALTER TABLE gratia.app_settings
    ADD COLUMN IF NOT EXISTS max_concurrent_jobs INT NOT NULL DEFAULT 4
        CHECK (max_concurrent_jobs >= 1 AND max_concurrent_jobs <= 64);

COMMENT ON COLUMN gratia.app_settings.max_concurrent_jobs IS
    'Max parallel background_jobs per worker pod. Runner reads this live; change applies without restart.';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.app_settings
    DROP COLUMN IF EXISTS max_concurrent_jobs;
-- +goose StatementEnd
