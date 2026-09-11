-- +goose Up
-- +goose StatementBegin
-- Agent versioning (docs/PLAN_AGENT_VERSIONING.md, grill 2026-09-11).
-- Entering-live convention: create = v1; publish/restore create the next
-- version snapshotting the config that ENTERS live. Direct (legacy) updates
-- rewrite the snapshot of the current live version so eval stamping stays honest.

CREATE TABLE IF NOT EXISTS gratia.agent_versions (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    agent_id        UUID NOT NULL REFERENCES gratia.agents(id) ON DELETE CASCADE,
    version_number  INT NOT NULL,
    config_snapshot JSONB NOT NULL,
    source          VARCHAR(16) NOT NULL DEFAULT 'publish'
                    CHECK (source IN ('publish', 'restore', 'create', 'prompt_improve')),
    notes           TEXT,
    created_by      UUID REFERENCES gratia.users(id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT agent_versions_agent_version_unique UNIQUE (agent_id, version_number)
);

CREATE INDEX IF NOT EXISTS agent_versions_agent_created_idx
    ON gratia.agent_versions (agent_id, version_number DESC);

COMMENT ON TABLE gratia.agent_versions IS
    'Immutable agent config snapshots (entering-live): create=v1, publish/restore append next version.';

-- Draft stored on the agents row itself (same spirit as sandbox source_versions,
-- no separate row). NULL draft_config = draft is in sync with live.
ALTER TABLE gratia.agents
    ADD COLUMN IF NOT EXISTS draft_config JSONB,
    ADD COLUMN IF NOT EXISTS draft_saved_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS draft_saved_by UUID REFERENCES gratia.users(id) ON DELETE SET NULL;

COMMENT ON COLUMN gratia.agents.draft_config IS
    'Pending draft config (agentversions.Snapshot shape). NULL = no pending draft.';

-- The live config always has a version number (D13 entering-live).
ALTER TABLE gratia.agents
    ADD COLUMN IF NOT EXISTS live_version_number INT NOT NULL DEFAULT 1;

COMMENT ON COLUMN gratia.agents.live_version_number IS
    'Version number of the config currently live (entering-live convention).';

-- Eval stamping (D7 passive link): which agent version served each eval run.
ALTER TABLE gratia.eval_runs
    ADD COLUMN IF NOT EXISTS target_agent_version INT;

COMMENT ON COLUMN gratia.eval_runs.target_agent_version IS
    'Agent live_version_number at run creation (null for llm targets / legacy rows).';

-- Backfill: v1 (create) for every existing agent missing versions.
INSERT INTO gratia.agent_versions
    (agent_id, version_number, config_snapshot, source, created_at)
SELECT a.id, 1,
       jsonb_build_object(
         'name', a.name,
         'description', a.description,
         'system_prompt', a.system_prompt,
         'llm_id', CASE WHEN a.llm_id IS NULL THEN NULL ELSE to_jsonb(a.llm_id) END,
         'temperature', a.temperature,
         'enabled', a.enabled,
         'knowledge_ids', to_jsonb(a.knowledge_ids),
         'chat_memory_limit', a.chat_memory_limit,
         'token_quota', a.token_quota,
         'run_budget', a.run_budget,
         'require_rag_citation', a.require_rag_citation,
         'reasoning_effort', a.reasoning_effort,
         'context_policy', a.context_policy,
         'orchestration_config', a.orchestration_config
       ),
       'create', a.created_at
FROM gratia.agents a
WHERE NOT EXISTS (SELECT 1 FROM gratia.agent_versions v WHERE v.agent_id = a.id);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.eval_runs DROP COLUMN IF EXISTS target_agent_version;
ALTER TABLE gratia.agents
    DROP COLUMN IF EXISTS live_version_number,
    DROP COLUMN IF EXISTS draft_saved_by,
    DROP COLUMN IF EXISTS draft_saved_at,
    DROP COLUMN IF EXISTS draft_config;
DROP TABLE IF EXISTS gratia.agent_versions;
-- +goose StatementEnd