-- +goose Up
-- +goose StatementBegin
-- Eval runs (Épica 2). See docs/PLAN_AGENT_EVALUATION.md §4.3–4.5.

CREATE TABLE IF NOT EXISTS gratia.eval_runs (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    suite_id             UUID NOT NULL REFERENCES gratia.eval_suites(id) ON DELETE CASCADE,
    status               VARCHAR(16) NOT NULL DEFAULT 'pending'
                         CHECK (status IN ('pending', 'running', 'completed', 'failed', 'cancelled')),
    dataset_version_id   UUID NOT NULL REFERENCES gratia.eval_dataset_versions(id) ON DELETE RESTRICT,
    target_snapshot      JSONB NOT NULL DEFAULT '{}'::jsonb,
    baseline_run_id      UUID REFERENCES gratia.eval_runs(id) ON DELETE SET NULL,
    triggered_by         VARCHAR(16) NOT NULL DEFAULT 'manual'
                         CHECK (triggered_by IN ('manual', 'schedule', 'api')),
    summary              JSONB,
    comparison           JSONB,
    total_tokens         INT NOT NULL DEFAULT 0,
    total_cost_usd       NUMERIC(12,6) NOT NULL DEFAULT 0,
    error_message        TEXT,
    job_id               BIGINT,
    started_at           TIMESTAMPTZ,
    finished_at          TIMESTAMPTZ,
    created_by           UUID REFERENCES gratia.users(id) ON DELETE SET NULL,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS eval_runs_suite_created_idx
    ON gratia.eval_runs (suite_id, created_at DESC);
CREATE INDEX IF NOT EXISTS eval_runs_status_idx
    ON gratia.eval_runs (status);

CREATE TABLE IF NOT EXISTS gratia.eval_run_results (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id         UUID NOT NULL REFERENCES gratia.eval_runs(id) ON DELETE CASCADE,
    row_id         UUID NOT NULL REFERENCES gratia.eval_dataset_rows(id) ON DELETE CASCADE,
    response       JSONB,
    judge_scores   JSONB NOT NULL DEFAULT '{}'::jsonb,
    passed         BOOLEAN NOT NULL DEFAULT false,
    latency_ms     INT,
    tokens         INT NOT NULL DEFAULT 0,
    cost_usd       NUMERIC(12,6) NOT NULL DEFAULT 0,
    error          TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT eval_run_results_run_row_unique UNIQUE (run_id, row_id)
);

CREATE INDEX IF NOT EXISTS eval_run_results_run_idx
    ON gratia.eval_run_results (run_id);

COMMENT ON TABLE gratia.eval_runs IS
    'One evaluation execution of a suite against a pinned dataset version.';
COMMENT ON TABLE gratia.eval_run_results IS
    'Per-case agent response and judge scores for an eval run.';

INSERT INTO gratia.background_job_kind_policy (kind, description) VALUES
    ('EvalRunJob', 'Execute eval suite: agentrun per case + judges + summary')
ON CONFLICT (kind) DO NOTHING;

ALTER TABLE gratia.usage_log
    DROP CONSTRAINT IF EXISTS usage_log_source_check;
ALTER TABLE gratia.usage_log
    ADD CONSTRAINT usage_log_source_check
    CHECK (source IN ('raw', 'session', 'agent', 'eval'));
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM gratia.usage_log WHERE source = 'eval';
ALTER TABLE gratia.usage_log
    DROP CONSTRAINT IF EXISTS usage_log_source_check;
ALTER TABLE gratia.usage_log
    ADD CONSTRAINT usage_log_source_check
    CHECK (source IN ('raw', 'session', 'agent'));

DELETE FROM gratia.background_job_kind_policy WHERE kind = 'EvalRunJob';
DROP TABLE IF EXISTS gratia.eval_run_results;
DROP TABLE IF EXISTS gratia.eval_runs;
-- +goose StatementEnd
