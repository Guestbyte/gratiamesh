-- +goose Up
-- +goose StatementBegin

-- =============================================================================
-- FASE 0 (docs/DATA_AGENT_PLAN.md): self-contained data agents
-- V1 introduces three tables:
--   * data_agents           — the artefact (name, source, validator config)
--   * data_agent_schemas    — the detected schema (regenerated on boot)
--   * data_agent_invocations — per-call audit + metrics
--
-- Scope: Parquet + csv + knowledge references, single LLM, no medallion yet.
-- Silver/Gold layers (entities, data products, glossary) come in migrations
-- 00031+ and are out of scope here.
--
-- Design notes:
--   * No tenant_id: GratiaMesh today is single-tenant (gratia.users is the
--     only identity table; no gratia.tenants). RBAC is handled by users +
--     roles in the auth package. created_by carries the owner.
--   * source_type is a closed set; add new variants by ALTER ... ADD VALUE.
--   * sql_validator_config is a JSONB blob so we can iterate the policy
--     (max_rows, max_query_time_ms, allowed_functions, etc.) without
--     DDL churn.
--   * status='failed' carries last_error so the admin UI can show a
--     diagnostic without a second endpoint.
-- =============================================================================

CREATE TABLE IF NOT EXISTS gratia.data_agents (
    id                       UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name                     TEXT NOT NULL,
    indicator                TEXT NOT NULL UNIQUE,
    description              TEXT,
    source_type              TEXT NOT NULL CHECK (source_type IN ('parquet', 'csv', 'knowledge')),
    -- source_config examples:
    --   parquet   : {"path": "/data-cache/sales.parquet"}
    --   csv       : {"path": "/data-cache/sales.csv", "delimiter": ","}
    --   knowledge : {"knowledge_id": "uuid"}
    source_config            JSONB NOT NULL DEFAULT '{}'::jsonb,
    llm_id                   UUID NOT NULL REFERENCES gratia.llms(id) ON DELETE RESTRICT,
    -- sql_validator_config examples:
    --   {"max_rows": 10000, "max_query_time_ms": 5000}
    sql_validator_config     JSONB NOT NULL DEFAULT '{"max_rows":1000,"max_query_time_ms":5000}'::jsonb,
    status                   TEXT NOT NULL DEFAULT 'draft'
                             CHECK (status IN ('draft', 'ready', 'failed')),
    last_error               TEXT,
    enabled                  BOOLEAN NOT NULL DEFAULT true,
    created_by               UUID REFERENCES gratia.users(id) ON DELETE SET NULL,
    created_at               TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at               TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS data_agents_enabled_idx
    ON gratia.data_agents (enabled);
CREATE INDEX IF NOT EXISTS data_agents_status_idx
    ON gratia.data_agents (status);
CREATE INDEX IF NOT EXISTS data_agents_created_by_idx
    ON gratia.data_agents (created_by);

-- Detected schema, regenerated on worker boot. One row per data agent
-- (PK is data_agent_id) so we can UPSERT cleanly on reindex.
CREATE TABLE IF NOT EXISTS gratia.data_agent_schemas (
    data_agent_id   UUID PRIMARY KEY REFERENCES gratia.data_agents(id) ON DELETE CASCADE,
    schema_json     JSONB NOT NULL,
    row_count       BIGINT,
    detected_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Per-invocation audit + metrics. Kept in PG (not SeaweedFS) so the
-- admin can query recent activity with simple SQL.
CREATE TABLE IF NOT EXISTS gratia.data_agent_invocations (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    data_agent_id   UUID NOT NULL REFERENCES gratia.data_agents(id) ON DELETE CASCADE,
    user_id         UUID REFERENCES gratia.users(id) ON DELETE SET NULL,
    question        TEXT NOT NULL,
    generated_sql   TEXT,
    sql_valid       BOOLEAN NOT NULL DEFAULT false,
    sql_error       TEXT,
    result_rows     INTEGER,
    result_columns  TEXT[],
    duration_ms     INTEGER NOT NULL DEFAULT 0,
    error           TEXT,
    started_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at     TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS data_agent_invocations_agent_idx
    ON gratia.data_agent_invocations (data_agent_id, started_at DESC);
CREATE INDEX IF NOT EXISTS data_agent_invocations_user_idx
    ON gratia.data_agent_invocations (user_id, started_at DESC);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS gratia.data_agent_invocations;
DROP TABLE IF EXISTS gratia.data_agent_schemas;
DROP TABLE IF EXISTS gratia.data_agents;
-- +goose StatementEnd
