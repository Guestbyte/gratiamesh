-- +goose Up
-- Per-kind claim cap + circuit-breaker metadata (quota/availability).
-- max_running NULL = unlimited (legacy). paused_by: '' | admin | circuit.

ALTER TABLE gratia.background_job_kind_policy
    ADD COLUMN IF NOT EXISTS max_running INT,
    ADD COLUMN IF NOT EXISTS pause_reason TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS paused_by TEXT NOT NULL DEFAULT '';

-- Initial seed (superseded to 2 by 00132). Cap shares worker slots with ingest.
UPDATE gratia.background_job_kind_policy
SET max_running = 1, updated_at = now()
WHERE kind IN ('ExtractEntitiesJob', 'DiscoverKnowledgeJob')
  AND max_running IS NULL;

-- +goose Down
ALTER TABLE gratia.background_job_kind_policy
    DROP COLUMN IF EXISTS paused_by,
    DROP COLUMN IF EXISTS pause_reason,
    DROP COLUMN IF EXISTS max_running;
