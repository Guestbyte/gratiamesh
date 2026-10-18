-- +goose Up
CREATE TABLE gratia.agent_run_traces (
    run_id UUID PRIMARY KEY REFERENCES gratia.agent_runs(id) ON DELETE CASCADE,
    trace JSONB NOT NULL DEFAULT '{}'::jsonb,
    error_class TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT agent_run_traces_payload_size CHECK (octet_length(trace::text) <= 65536)
);

-- +goose Down
DROP TABLE gratia.agent_run_traces;
