-- +goose Up
-- Raise LLM-kind concurrency: pending ceiling (200) stops PG storms;
-- max_running shares worker slots without forcing full serial extract.
-- Default worker max_concurrent_jobs=4 → extract/discover take at most half.

UPDATE gratia.background_job_kind_policy
SET max_running = 2, updated_at = now()
WHERE kind IN ('ExtractEntitiesJob', 'DiscoverKnowledgeJob')
  AND (max_running IS NULL OR max_running = 1);

-- +goose Down
UPDATE gratia.background_job_kind_policy
SET max_running = 1, updated_at = now()
WHERE kind IN ('ExtractEntitiesJob', 'DiscoverKnowledgeJob')
  AND max_running = 2;
