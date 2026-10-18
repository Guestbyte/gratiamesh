-- +goose Up
-- +goose StatementBegin
-- Eval-driven prompt auto-improve jobs (docs/PLAN_PROMPT_AUTO_IMPROVE.md).
-- Never mutates agent rows: candidates run via eval_runs.target_snapshot.system_prompt.

ALTER TABLE gratia.eval_runs
    DROP CONSTRAINT IF EXISTS eval_runs_triggered_by_check;
ALTER TABLE gratia.eval_runs
    ADD CONSTRAINT eval_runs_triggered_by_check
    CHECK (triggered_by IN ('manual', 'schedule', 'api', 'prompt_improve'));

CREATE TABLE IF NOT EXISTS gratia.eval_prompt_improve_jobs (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    suite_id             UUID NOT NULL REFERENCES gratia.eval_suites(id) ON DELETE CASCADE,
    status               VARCHAR(16) NOT NULL DEFAULT 'pending'
                         CHECK (status IN ('pending', 'running', 'completed', 'failed', 'cancelled')),
    max_cycles           INT NOT NULL DEFAULT 3
                         CHECK (max_cycles >= 1 AND max_cycles <= 8),
    researcher_llm_id    UUID REFERENCES gratia.llms(id) ON DELETE SET NULL,
    baseline_prompt      TEXT NOT NULL DEFAULT '',
    best_prompt          TEXT NOT NULL DEFAULT '',
    current_prompt       TEXT NOT NULL DEFAULT '',
    best_run_id          UUID REFERENCES gratia.eval_runs(id) ON DELETE SET NULL,
    best_pass_rate       DOUBLE PRECISION NOT NULL DEFAULT 0,
    cycles               JSONB NOT NULL DEFAULT '[]'::jsonb,
    report               JSONB NOT NULL DEFAULT '{}'::jsonb,
    error_message        TEXT,
    job_id               BIGINT,
    started_at           TIMESTAMPTZ,
    finished_at          TIMESTAMPTZ,
    created_by           UUID REFERENCES gratia.users(id) ON DELETE SET NULL,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS eval_prompt_improve_jobs_suite_idx
    ON gratia.eval_prompt_improve_jobs (suite_id, created_at DESC);
CREATE INDEX IF NOT EXISTS eval_prompt_improve_jobs_status_idx
    ON gratia.eval_prompt_improve_jobs (status);

COMMENT ON TABLE gratia.eval_prompt_improve_jobs IS
    'Async eval-driven system prompt research loops; does not mutate agents.';

INSERT INTO gratia.background_job_kind_policy (kind, description) VALUES
    ('PromptImproveJob', 'Eval-driven agent/LLM system prompt auto-improve cycles')
ON CONFLICT (kind) DO NOTHING;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM gratia.background_job_kind_policy WHERE kind = 'PromptImproveJob';
DROP TABLE IF EXISTS gratia.eval_prompt_improve_jobs;

ALTER TABLE gratia.eval_runs
    DROP CONSTRAINT IF EXISTS eval_runs_triggered_by_check;
ALTER TABLE gratia.eval_runs
    ADD CONSTRAINT eval_runs_triggered_by_check
    CHECK (triggered_by IN ('manual', 'schedule', 'api'));
-- +goose StatementEnd
