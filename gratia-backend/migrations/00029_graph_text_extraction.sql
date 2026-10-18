-- +goose Up
-- +goose StatementBegin

-- =============================================================================
-- T4.1 (docs/GRAPH_MEMORY_PLAN.md): Fase 4 graph text extraction
-- Adds per-collection embedding LLM configuration + per-node embeddings
-- table (pgvector with HNSW) + per-chunk entity link for UI traceability.
--
-- Tables added here are NEW. The base tables
--   knowledge_graph_nodes / knowledge_graph_edges / knowledge_graph_mutations
-- already exist in migration 00023; this migration only adds the parts
-- that depended on having Fase 4 design approved.
-- =============================================================================

-- 1. Per-collection embedding LLM for entity embeddings (Fase 4 T4.4).
--    Defaults are NULL = use the system-global default embedding LLM.
ALTER TABLE gratia.knowledge
    ADD COLUMN IF NOT EXISTS embedding_llm_id UUID REFERENCES gratia.llms(id) ON DELETE SET NULL;

-- Backfill-friendly comment:
COMMENT ON COLUMN gratia.knowledge.embedding_llm_id IS
    'Optional per-collection embedding LLM used by Fase 4 entity embedding. '
    'NULL means: use the system default embedding LLM chosen at startup.';

-- 2. Per-node embeddings (Fase 4 T4.4 + T4.5).
--    The vector dimension is declared as 1536 (text-embedding-3-small / 3-large).
--    If you change models you must wipe and re-embed; see plan §Riesgos
--    (cambiar el modelo a mitad de vida deja embeddings viejos de otra dimensión).
--    We intentionally do NOT introduce a `vector` type with a fixed dim here
--    so the migration applies even if pgvector is at the binary default;
--    the runtime picks the right dimension via the embedding_llm_id config
--    and ensures it matches before inserting.
CREATE TABLE IF NOT EXISTS gratia.knowledge_graph_node_embeddings (
    knowledge_id UUID NOT NULL REFERENCES gratia.knowledge(id) ON DELETE CASCADE,
    node_id      UUID NOT NULL REFERENCES gratia.knowledge_graph_nodes(id) ON DELETE CASCADE,
    embedding    DOUBLE PRECISION[] NOT NULL,    -- raw float array; semantic-search via graphrepo
    model        TEXT NOT NULL,                   -- e.g. "text-embedding-3-small"
    dim          INT  NOT NULL CHECK (dim > 0),   -- explicit; prevents dim drift across rebuilds
    embedded_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (knowledge_id, node_id)
);

-- Indexes for semantic search (Fase 4 T4.4). We intentionally do NOT use
-- pgvector's HNSW here because the embedding column is plain double precision
-- (we keep migration 00029 free of pgvector-specific types in case the
-- extension isn't enabled yet). Cosine similarity is computed in Go via
-- graphrepo.cosine_top_k. If/when we add pgvector here, switch embedding to
-- `vector(N)` and create `USING hnsw (embedding vector_cosine_ops)`. See
-- plan T4.4 § "Búsqueda semántica".
CREATE INDEX IF NOT EXISTS knowledge_graph_node_embeddings_knowledge_idx
    ON gratia.knowledge_graph_node_embeddings (knowledge_id);

-- 3. Chunk ↔ entity link (Fase 4 T4.1 + T4.6).
--    Allows the UI to show "this node came from this chunk"; allows
--    accounting per knowledge and per agent.
CREATE TABLE IF NOT EXISTS gratia.knowledge_graph_chunk_links (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    knowledge_id  UUID NOT NULL REFERENCES gratia.knowledge(id) ON DELETE CASCADE,
    chunk_id      UUID NOT NULL,           -- soft FK to knowledge chunks; we do not FK because
                                          -- chunk storage is heterogeneous (Tika chunks live
                                          -- in different tables per source_type; we keep the
                                          -- link loose and validated by the worker)
    entity_name   TEXT NOT NULL,           -- denormalized from the entity; helps JOINless previews
    entity_label  TEXT NOT NULL,           -- denormalized label, also for previews
    source_run_id UUID REFERENCES gratia.agent_runs(id) ON DELETE SET NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (knowledge_id, chunk_id, entity_name, entity_label)
);

CREATE INDEX IF NOT EXISTS knowledge_graph_chunk_links_knowledge_idx
    ON gratia.knowledge_graph_chunk_links (knowledge_id);

CREATE INDEX IF NOT EXISTS knowledge_graph_chunk_links_chunk_idx
    ON gratia.knowledge_graph_chunk_links (chunk_id);

-- 4. Register the new job kinds in background_job_kind_policy.
--    Existing entry for GraphMutationJob is already in the seed from 00023;
--    idempotent thanks to ON CONFLICT (kind) DO NOTHING.
INSERT INTO gratia.background_job_kind_policy (kind, description) VALUES
    ('ExtractEntitiesJob', 'Fase 4 text-graph: extract entities/relationships from a chunk via Bifrost and queue a GraphMutationJob for them'),
    ('ReembedGraphEntitiesJob', 'Fase 4 text-graph: re-embed entities for a knowledge when embedding model changes (post-MVP)')
ON CONFLICT (kind) DO NOTHING;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM gratia.background_job_kind_policy
    WHERE kind IN ('ExtractEntitiesJob', 'ReembedGraphEntitiesJob');

DROP TABLE IF EXISTS gratia.knowledge_graph_chunk_links;
DROP TABLE IF EXISTS gratia.knowledge_graph_node_embeddings;

ALTER TABLE gratia.knowledge DROP COLUMN IF EXISTS embedding_llm_id;
-- +goose StatementEnd
