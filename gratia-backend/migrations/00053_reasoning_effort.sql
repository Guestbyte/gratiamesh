-- +goose Up
ALTER TABLE gratia.llms
  ADD COLUMN IF NOT EXISTS reasoning_effort TEXT;

ALTER TABLE gratia.agents
  ADD COLUMN IF NOT EXISTS reasoning_effort TEXT;

COMMENT ON COLUMN gratia.llms.reasoning_effort IS
  'Default reasoning effort for this LLM (none|minimal|low|medium|high|xhigh); NULL = omit (provider default)';

COMMENT ON COLUMN gratia.agents.reasoning_effort IS
  'Overrides linked LLM reasoning_effort when set; NULL = inherit from LLM';

-- +goose Down
ALTER TABLE gratia.agents DROP COLUMN IF EXISTS reasoning_effort;
ALTER TABLE gratia.llms DROP COLUMN IF EXISTS reasoning_effort;
