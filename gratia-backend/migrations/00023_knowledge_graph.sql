-- +goose Up
-- +goose StatementBegin

ALTER TABLE gratia.knowledge
  DROP CONSTRAINT IF EXISTS knowledge_source_type_check;

ALTER TABLE gratia.knowledge
  ADD CONSTRAINT knowledge_source_type_check
    CHECK (source_type IN ('files', 's3', 'drive', 'git', 'web', 'rss', 'graph'));

ALTER TABLE gratia.knowledge
  ADD COLUMN IF NOT EXISTS graph_write_enabled BOOLEAN NOT NULL DEFAULT false,
  ADD COLUMN IF NOT EXISTS graph_config JSONB NOT NULL DEFAULT '{}';

CREATE TABLE IF NOT EXISTS gratia.knowledge_graph_nodes (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    knowledge_id    UUID NOT NULL REFERENCES gratia.knowledge(id) ON DELETE CASCADE,
    label           TEXT NOT NULL DEFAULT 'Entity',
    name            TEXT NOT NULL,
    properties      JSONB NOT NULL DEFAULT '{}',
    version         INT NOT NULL DEFAULT 1,
    source_agent_id UUID REFERENCES gratia.agents(id) ON DELETE SET NULL,
    source_run_id   UUID REFERENCES gratia.agent_runs(id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (knowledge_id, name)
);

CREATE TABLE IF NOT EXISTS gratia.knowledge_graph_edges (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    knowledge_id    UUID NOT NULL REFERENCES gratia.knowledge(id) ON DELETE CASCADE,
    source_node_id  UUID NOT NULL REFERENCES gratia.knowledge_graph_nodes(id) ON DELETE CASCADE,
    target_node_id  UUID NOT NULL REFERENCES gratia.knowledge_graph_nodes(id) ON DELETE CASCADE,
    rel_type        TEXT NOT NULL,
    properties      JSONB NOT NULL DEFAULT '{}',
    weight          REAL NOT NULL DEFAULT 1.0,
    source_agent_id UUID REFERENCES gratia.agents(id) ON DELETE SET NULL,
    source_run_id   UUID REFERENCES gratia.agent_runs(id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (knowledge_id, source_node_id, target_node_id, rel_type)
);

CREATE TABLE IF NOT EXISTS gratia.knowledge_graph_mutations (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    knowledge_id      UUID NOT NULL REFERENCES gratia.knowledge(id) ON DELETE CASCADE,
    agent_id          UUID REFERENCES gratia.agents(id) ON DELETE SET NULL,
    run_id            UUID REFERENCES gratia.agent_runs(id) ON DELETE SET NULL,
    background_job_id UUID,
    idempotency_key   TEXT NOT NULL UNIQUE,
    ops               JSONB NOT NULL,
    status            TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'applied', 'failed')),
    error             TEXT,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    applied_at        TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS knowledge_graph_nodes_knowledge_idx
    ON gratia.knowledge_graph_nodes (knowledge_id);
CREATE INDEX IF NOT EXISTS knowledge_graph_nodes_name_trgm_idx
    ON gratia.knowledge_graph_nodes USING gin (name gin_trgm_ops);
CREATE INDEX IF NOT EXISTS knowledge_graph_nodes_properties_gin_idx
    ON gratia.knowledge_graph_nodes USING gin (properties);

CREATE INDEX IF NOT EXISTS knowledge_graph_edges_source_idx
    ON gratia.knowledge_graph_edges (knowledge_id, source_node_id);
CREATE INDEX IF NOT EXISTS knowledge_graph_edges_target_idx
    ON gratia.knowledge_graph_edges (knowledge_id, target_node_id);
CREATE INDEX IF NOT EXISTS knowledge_graph_edges_rel_type_idx
    ON gratia.knowledge_graph_edges (rel_type, knowledge_id);
CREATE INDEX IF NOT EXISTS knowledge_graph_edges_properties_gin_idx
    ON gratia.knowledge_graph_edges USING gin (properties);

CREATE INDEX IF NOT EXISTS knowledge_graph_mutations_knowledge_idx
    ON gratia.knowledge_graph_mutations (knowledge_id, created_at DESC);

CREATE INDEX IF NOT EXISTS knowledge_graph_collections_idx
    ON gratia.knowledge (source_type) WHERE source_type = 'graph';

INSERT INTO gratia.background_job_kind_policy (kind, description) VALUES
    ('GraphMutationJob', 'Apply async graph memory mutations from agents')
ON CONFLICT (kind) DO NOTHING;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP TABLE IF EXISTS gratia.knowledge_graph_mutations;
DROP TABLE IF EXISTS gratia.knowledge_graph_edges;
DROP TABLE IF EXISTS gratia.knowledge_graph_nodes;

DELETE FROM gratia.background_job_kind_policy WHERE kind = 'GraphMutationJob';

ALTER TABLE gratia.knowledge
  DROP COLUMN IF EXISTS graph_config,
  DROP COLUMN IF EXISTS graph_write_enabled;

ALTER TABLE gratia.knowledge
  DROP CONSTRAINT IF EXISTS knowledge_source_type_check;

ALTER TABLE gratia.knowledge
  ADD CONSTRAINT knowledge_source_type_check
    CHECK (source_type IN ('files', 's3', 'drive', 'git', 'web', 'rss'));

-- +goose StatementEnd
