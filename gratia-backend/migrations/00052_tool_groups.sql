-- +goose Up
-- +goose StatementBegin

-- Well-known system group IDs (stable across environments).
-- a0000000-0000-4000-8000-000000000001 = ungrouped
-- a0000000-0000-4000-8000-000000000002 = gratia-platform-read
-- a0000000-0000-4000-8000-000000000003 = gratia-platform-write

CREATE TABLE IF NOT EXISTS gratia.tool_groups (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        TEXT NOT NULL UNIQUE,
    slug        TEXT NOT NULL UNIQUE,
    description TEXT,
    is_system   BOOLEAN NOT NULL DEFAULT false,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO gratia.tool_groups (id, name, slug, description, is_system) VALUES
    ('a0000000-0000-4000-8000-000000000001', 'Ungrouped', 'ungrouped',
     'Default folder for tools not yet assigned to a custom group.', true),
    ('a0000000-0000-4000-8000-000000000002', 'GratiaMesh Platform (read)', 'gratia-platform-read',
     'System GM tools: list/get/metrics/audit (read-only ops).', true),
    ('a0000000-0000-4000-8000-000000000003', 'GratiaMesh Platform (write)', 'gratia-platform-write',
     'System GM tools: tool CRUD/bindings, reindex, job retry/cancel.', true)
ON CONFLICT (id) DO NOTHING;

ALTER TABLE gratia.tools
    ADD COLUMN IF NOT EXISTS group_id UUID REFERENCES gratia.tool_groups(id),
    ADD COLUMN IF NOT EXISTS tags TEXT[] NOT NULL DEFAULT '{}';

UPDATE gratia.tools
SET group_id = 'a0000000-0000-4000-8000-000000000001'
WHERE group_id IS NULL;

ALTER TABLE gratia.tools
    ALTER COLUMN group_id SET DEFAULT 'a0000000-0000-4000-8000-000000000001',
    ALTER COLUMN group_id SET NOT NULL;

CREATE INDEX IF NOT EXISTS tools_group_id_idx ON gratia.tools (group_id);

-- Assign existing gm_* tools into platform read/write.
UPDATE gratia.tools
SET group_id = 'a0000000-0000-4000-8000-000000000003'
WHERE name IN (
    'gm_create_tool', 'gm_update_tool', 'gm_delete_tool',
    'gm_bind_agent_tool', 'gm_unbind_agent_tool', 'gm_set_agent_tools',
    'gm_reindex_knowledge', 'gm_retry_job', 'gm_cancel_job'
);

UPDATE gratia.tools
SET group_id = 'a0000000-0000-4000-8000-000000000002'
WHERE name LIKE 'gm_%'
  AND group_id = 'a0000000-0000-4000-8000-000000000001';

CREATE TABLE IF NOT EXISTS gratia.agent_tool_groups (
    agent_id UUID NOT NULL REFERENCES gratia.agents(id) ON DELETE CASCADE,
    group_id UUID NOT NULL REFERENCES gratia.tool_groups(id) ON DELETE CASCADE,
    PRIMARY KEY (agent_id, group_id)
);

COMMENT ON TABLE gratia.tool_groups IS
    'Toolbox-style tool folders. System groups (is_system) are seed-managed; agents bind live via agent_tool_groups.';
COMMENT ON TABLE gratia.agent_tool_groups IS
    'Live agent↔group bindings. Effective tools = group members ∪ agent_tools.';

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS gratia.agent_tool_groups;
ALTER TABLE gratia.tools DROP COLUMN IF EXISTS tags;
ALTER TABLE gratia.tools DROP COLUMN IF EXISTS group_id;
DROP TABLE IF EXISTS gratia.tool_groups;
-- +goose StatementEnd
