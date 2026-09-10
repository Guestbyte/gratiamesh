-- +goose Up
-- +goose StatementBegin

ALTER TABLE gratia.background_jobs
    ADD COLUMN IF NOT EXISTS priority SMALLINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS worker_id TEXT,
    ADD COLUMN IF NOT EXISTS heartbeat_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_background_jobs_pending_claim
    ON gratia.background_jobs (priority DESC, scheduled_at ASC, id ASC)
    WHERE status = 'pending';

CREATE INDEX IF NOT EXISTS idx_background_jobs_running_stale
    ON gratia.background_jobs (started_at ASC)
    WHERE status = 'running';

ALTER TABLE gratia.background_jobs SET (
    autovacuum_vacuum_scale_factor = 0.05,
    autovacuum_vacuum_threshold = 100,
    autovacuum_vacuum_cost_limit = 1000
);

CREATE OR REPLACE FUNCTION gratia.notify_background_job_enqueued()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    PERFORM pg_notify('gratia_background_jobs', NEW.id::text);
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_background_jobs_notify ON gratia.background_jobs;
CREATE TRIGGER trg_background_jobs_notify
    AFTER INSERT ON gratia.background_jobs
    FOR EACH ROW
    WHEN (NEW.status = 'pending')
    EXECUTE FUNCTION gratia.notify_background_job_enqueued();

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP TRIGGER IF EXISTS trg_background_jobs_notify ON gratia.background_jobs;
DROP FUNCTION IF EXISTS gratia.notify_background_job_enqueued();
DROP INDEX IF EXISTS gratia.idx_background_jobs_running_stale;
DROP INDEX IF EXISTS gratia.idx_background_jobs_pending_claim;
ALTER TABLE gratia.background_jobs
    DROP COLUMN IF EXISTS heartbeat_at,
    DROP COLUMN IF EXISTS worker_id,
    DROP COLUMN IF EXISTS priority;
ALTER TABLE gratia.background_jobs RESET (
    autovacuum_vacuum_scale_factor,
    autovacuum_vacuum_threshold,
    autovacuum_vacuum_cost_limit
);
-- +goose StatementEnd
