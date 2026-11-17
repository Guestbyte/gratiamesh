-- +goose Up
-- +goose StatementBegin
-- Grafana / ops: inventory of agent exposure channels (no secrets).

CREATE OR REPLACE VIEW gratia_metrics.v_agent_channels AS
SELECT
    c.id,
    c.agent_id,
    a.indicator AS agent_indicator,
    a.name AS agent_name,
    c.kind,
    c.name,
    c.enabled,
    cardinality(c.allowed_origins) AS origins_count,
    c.last_used_at,
    c.created_at,
    c.updated_at
FROM gratia.agent_channels c
JOIN gratia.agents a ON a.id = c.agent_id;

COMMENT ON VIEW gratia_metrics.v_agent_channels IS
    'Agent API/embed channels inventory for Grafana (no key hashes).';

CREATE OR REPLACE VIEW gratia_metrics.v_agent_channels_by_kind AS
SELECT
    kind,
    count(*)::bigint AS total,
    count(*) FILTER (WHERE enabled)::bigint AS enabled,
    count(*) FILTER (WHERE last_used_at IS NOT NULL)::bigint AS used_ever
FROM gratia.agent_channels
GROUP BY kind;

COMMENT ON VIEW gratia_metrics.v_agent_channels_by_kind IS
    'Channel counts by kind for Overview/Operate Grafana panels.';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP VIEW IF EXISTS gratia_metrics.v_agent_channels_by_kind;
DROP VIEW IF EXISTS gratia_metrics.v_agent_channels;
-- +goose StatementEnd
