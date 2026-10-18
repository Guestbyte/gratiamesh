-- +goose Up
-- +goose StatementBegin

CREATE TABLE IF NOT EXISTS gratia.discovery_runs (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    knowledge_id    UUID NOT NULL REFERENCES gratia.knowledge(id) ON DELETE CASCADE,
    profile         TEXT NOT NULL CHECK (profile IN ('lite', 'standard', 'deep')),
    status          TEXT NOT NULL CHECK (status IN ('running', 'completed', 'failed')),
    started_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at     TIMESTAMPTZ,
    error_text      TEXT,
    details         JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS discovery_runs_kid_started_idx
    ON gratia.discovery_runs (knowledge_id, started_at DESC);

CREATE UNIQUE INDEX IF NOT EXISTS discovery_runs_one_active_per_knowledge_idx
    ON gratia.discovery_runs (knowledge_id)
    WHERE status = 'running';

CREATE TABLE IF NOT EXISTS gratia.discovery_findings (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    knowledge_id    UUID NOT NULL REFERENCES gratia.knowledge(id) ON DELETE CASCADE,
    run_id          UUID REFERENCES gratia.discovery_runs(id) ON DELETE SET NULL,
    document_id     UUID REFERENCES gratia.knowledge_documents(id) ON DELETE SET NULL,
    finding_type    TEXT NOT NULL CHECK (finding_type IN ('pii', 'glossary_term', 'data_product_candidate', 'relationship')),
    status          TEXT NOT NULL DEFAULT 'suggested' CHECK (status IN ('suggested', 'in_review', 'validated', 'rejected')),
    payload         JSONB NOT NULL DEFAULT '{}'::jsonb,
    evidence        JSONB NOT NULL DEFAULT '{}'::jsonb,
    confidence      REAL NOT NULL DEFAULT 0.5,
    detected_by     TEXT NOT NULL DEFAULT 'heuristic' CHECK (detected_by IN ('regex', 'heuristic', 'llm', 'manual', 'graph')),
    owner_function  TEXT,
    pii_handling    TEXT CHECK (pii_handling IS NULL OR pii_handling IN ('allow', 'mask', 'redact', 'block')),
    promoted_to     UUID,
    fingerprint     TEXT NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS discovery_findings_kid_status_idx
    ON gratia.discovery_findings (knowledge_id, status);

CREATE UNIQUE INDEX IF NOT EXISTS discovery_findings_kid_fingerprint_idx
    ON gratia.discovery_findings (knowledge_id, fingerprint);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP INDEX IF EXISTS gratia.discovery_findings_kid_fingerprint_idx;
DROP INDEX IF EXISTS gratia.discovery_findings_kid_status_idx;
DROP TABLE IF EXISTS gratia.discovery_findings;

DROP INDEX IF EXISTS gratia.discovery_runs_one_active_per_knowledge_idx;
DROP INDEX IF EXISTS gratia.discovery_runs_kid_started_idx;
DROP TABLE IF EXISTS gratia.discovery_runs;

-- +goose StatementEnd
