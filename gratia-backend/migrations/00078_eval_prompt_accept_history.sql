-- +goose Up
-- +goose StatementBegin
-- Audit trail for explicit prompt-improve Accept (promote) actions.

CREATE TABLE IF NOT EXISTS gratia.eval_prompt_accept_history (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    improve_job_id    UUID REFERENCES gratia.eval_prompt_improve_jobs(id) ON DELETE SET NULL,
    suite_id          UUID NOT NULL REFERENCES gratia.eval_suites(id) ON DELETE CASCADE,
    agent_id          UUID REFERENCES gratia.agents(id) ON DELETE SET NULL,
    target_kind       VARCHAR(16) NOT NULL
                      CHECK (target_kind IN ('agent', 'llm')),
    previous_prompt   TEXT NOT NULL DEFAULT '',
    accepted_prompt   TEXT NOT NULL DEFAULT '',
    cycle_index       INT,
    best_pass_rate    DOUBLE PRECISION NOT NULL DEFAULT 0,
    created_by        UUID REFERENCES gratia.users(id) ON DELETE SET NULL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS eval_prompt_accept_history_suite_idx
    ON gratia.eval_prompt_accept_history (suite_id, created_at DESC);
CREATE INDEX IF NOT EXISTS eval_prompt_accept_history_agent_idx
    ON gratia.eval_prompt_accept_history (agent_id, created_at DESC)
    WHERE agent_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS eval_prompt_accept_history_job_idx
    ON gratia.eval_prompt_accept_history (improve_job_id)
    WHERE improve_job_id IS NOT NULL;

COMMENT ON TABLE gratia.eval_prompt_accept_history IS
    'Append-only history of prompts promoted via prompt-improve Accept.';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS gratia.eval_prompt_accept_history;
-- +goose StatementEnd
