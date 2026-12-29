-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS gratia.agent_routines (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name               TEXT NOT NULL,
    agent_id           UUID NOT NULL REFERENCES gratia.agents(id) ON DELETE CASCADE,
    owner_user_id      UUID NOT NULL REFERENCES gratia.users(id) ON DELETE CASCADE,
    prompt             TEXT NOT NULL,
    schedule_preset    TEXT NOT NULL CHECK (schedule_preset IN ('15m', '1h', '6h', '24h')),
    enabled            BOOLEAN NOT NULL DEFAULT true,
    allow_sandbox_exec BOOLEAN NOT NULL DEFAULT false,
    last_run_id        UUID REFERENCES gratia.agent_runs(id) ON DELETE SET NULL,
    last_run_at        TIMESTAMPTZ,
    next_run_at        TIMESTAMPTZ,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS agent_routines_due_idx
    ON gratia.agent_routines (enabled, next_run_at)
    WHERE enabled = true AND next_run_at IS NOT NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS gratia.agent_routines_due_idx;
DROP TABLE IF EXISTS gratia.agent_routines;
-- +goose StatementEnd
