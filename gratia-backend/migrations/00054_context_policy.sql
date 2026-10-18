-- +goose Up
-- +goose StatementBegin
ALTER TABLE gratia.agents
  ADD COLUMN IF NOT EXISTS context_policy JSONB;

COMMENT ON COLUMN gratia.agents.context_policy IS
  'Optional context engineering policy (trim tool results, summarize history, tool retrieval). See docs/PLAN_CONTEXT_POLICY.md';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.agents DROP COLUMN IF EXISTS context_policy;
-- +goose StatementEnd
