-- +goose Up
-- +goose StatementBegin
-- Eval Suites (Épica 1). See docs/PLAN_AGENT_EVALUATION.md §4.3 / §9.

CREATE TABLE IF NOT EXISTS gratia.eval_suites (
    id                           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name                         VARCHAR(128) NOT NULL,
    description                  TEXT NOT NULL DEFAULT '',
    dataset_id                   UUID NOT NULL REFERENCES gratia.eval_datasets(id) ON DELETE RESTRICT,
    pinned_dataset_version_id    UUID NOT NULL REFERENCES gratia.eval_dataset_versions(id) ON DELETE RESTRICT,
    use_latest_dataset_version   BOOLEAN NOT NULL DEFAULT false,
    target_kind                  VARCHAR(16) NOT NULL
                                 CHECK (target_kind IN ('agent', 'llm')),
    target_agent_id              UUID REFERENCES gratia.agents(id) ON DELETE SET NULL,
    target_llm_id                UUID REFERENCES gratia.llms(id) ON DELETE SET NULL,
    target_overrides             JSONB NOT NULL DEFAULT '{}'::jsonb,
    judge_llm_id                 UUID REFERENCES gratia.llms(id) ON DELETE SET NULL,
    judges                       JSONB NOT NULL DEFAULT '[]'::jsonb,
    budgets                      JSONB NOT NULL DEFAULT '{}'::jsonb,
    thresholds                   JSONB NOT NULL DEFAULT '{}'::jsonb,
    compare_baseline             VARCHAR(32) NOT NULL DEFAULT 'last_success'
                                 CHECK (compare_baseline IN ('last_success', 'pinned_run')),
    schedule_cron                TEXT,
    schedule_enabled             BOOLEAN NOT NULL DEFAULT false,
    created_by                   UUID NOT NULL REFERENCES gratia.users(id),
    created_at                   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at                   TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT eval_suites_name_unique UNIQUE (name),
    CONSTRAINT eval_suites_target_agent_chk CHECK (
        (target_kind = 'agent' AND target_agent_id IS NOT NULL) OR
        (target_kind = 'llm' AND target_llm_id IS NOT NULL)
    )
);

CREATE INDEX IF NOT EXISTS eval_suites_created_at_idx
    ON gratia.eval_suites (created_at DESC);
CREATE INDEX IF NOT EXISTS eval_suites_dataset_id_idx
    ON gratia.eval_suites (dataset_id);
CREATE INDEX IF NOT EXISTS eval_suites_target_agent_idx
    ON gratia.eval_suites (target_agent_id)
    WHERE target_agent_id IS NOT NULL;

COMMENT ON TABLE gratia.eval_suites IS
    'Reusable evaluation config: dataset pin/latest + agent/llm target + judges + budgets.';

-- Optional regression suite link on agents (soft gating in Épica 6).
ALTER TABLE gratia.agents
    ADD COLUMN IF NOT EXISTS eval_suite_id UUID
        REFERENCES gratia.eval_suites(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS agents_eval_suite_id_idx
    ON gratia.agents (eval_suite_id)
    WHERE eval_suite_id IS NOT NULL;

-- Global default judge LLM (COALESCE suite.judge_llm_id, this).
ALTER TABLE gratia.app_settings
    ADD COLUMN IF NOT EXISTS default_eval_judge_llm_id UUID
        REFERENCES gratia.llms(id) ON DELETE SET NULL;

COMMENT ON COLUMN gratia.app_settings.default_eval_judge_llm_id IS
    'Default LLM for eval llm_adherence judge when suite.judge_llm_id is null.';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.app_settings DROP COLUMN IF EXISTS default_eval_judge_llm_id;
ALTER TABLE gratia.agents DROP COLUMN IF EXISTS eval_suite_id;
DROP TABLE IF EXISTS gratia.eval_suites;
-- +goose StatementEnd
