-- +goose Up
-- +goose StatementBegin

CREATE TABLE IF NOT EXISTS gratia.knowledge_index_runs (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    knowledge_id    UUID NOT NULL REFERENCES gratia.knowledge(id) ON DELETE CASCADE,
    trigger         TEXT NOT NULL DEFAULT 'unknown',
    owner           TEXT,
    status          TEXT NOT NULL,
    started_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at     TIMESTAMPTZ,
    duration_secs   INT NOT NULL DEFAULT 0,
    error_text      TEXT,
    details         JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS knowledge_index_runs_kid_started_idx
    ON gratia.knowledge_index_runs (knowledge_id, started_at DESC);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP INDEX IF EXISTS gratia.knowledge_index_runs_kid_started_idx;
DROP TABLE IF EXISTS gratia.knowledge_index_runs;

-- +goose StatementEnd
