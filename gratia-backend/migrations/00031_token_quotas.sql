-- +goose Up
-- +goose StatementBegin
-- FinOps token quotas (UI-first). See docs/PLAN_FINOPS_TOKEN_QUOTAS.md.
-- NULL token_quota on entity = inherit Settings default.
-- {"limit_tokens":0} = explicit unlimited. Positive limit_tokens = enforced.

ALTER TABLE gratia.app_settings
    ADD COLUMN IF NOT EXISTS default_user_token_quota JSONB,
    ADD COLUMN IF NOT EXISTS default_agent_token_quota JSONB,
    ADD COLUMN IF NOT EXISTS default_llm_token_quota JSONB,
    ADD COLUMN IF NOT EXISTS token_quota_timezone TEXT NOT NULL DEFAULT 'UTC';

ALTER TABLE gratia.users
    ADD COLUMN IF NOT EXISTS token_quota JSONB;

ALTER TABLE gratia.agents
    ADD COLUMN IF NOT EXISTS token_quota JSONB;

ALTER TABLE gratia.llms
    ADD COLUMN IF NOT EXISTS token_quota JSONB;

ALTER TABLE gratia.usage_log
    ADD COLUMN IF NOT EXISTS agent_id UUID REFERENCES gratia.agents(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS usage_log_agent_id_created_at_idx
    ON gratia.usage_log (agent_id, created_at DESC);

-- Backfill agent_id from metadata when present (best-effort).
UPDATE gratia.usage_log ul
SET agent_id = (ul.metadata->>'agent_id')::uuid
WHERE ul.agent_id IS NULL
  AND ul.metadata ? 'agent_id'
  AND (ul.metadata->>'agent_id') ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS gratia.usage_log_agent_id_created_at_idx;
ALTER TABLE gratia.usage_log DROP COLUMN IF EXISTS agent_id;
ALTER TABLE gratia.llms DROP COLUMN IF EXISTS token_quota;
ALTER TABLE gratia.agents DROP COLUMN IF EXISTS token_quota;
ALTER TABLE gratia.users DROP COLUMN IF EXISTS token_quota;
ALTER TABLE gratia.app_settings
    DROP COLUMN IF EXISTS default_user_token_quota,
    DROP COLUMN IF EXISTS default_agent_token_quota,
    DROP COLUMN IF EXISTS default_llm_token_quota,
    DROP COLUMN IF EXISTS token_quota_timezone;
-- +goose StatementEnd
