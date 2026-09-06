-- +goose Up
-- +goose StatementBegin

-- PublicOps / Agent: sandbox inventory (no URLs with secrets, no config JSON).
CREATE OR REPLACE VIEW gratia_metrics.v_sandboxes_status AS
SELECT
    s.status,
    count(*)::bigint AS sandboxes,
    count(*) FILTER (WHERE s.mcp_server_id IS NOT NULL)::bigint AS with_mcp,
    count(*) FILTER (WHERE s.published_at IS NOT NULL)::bigint AS published
FROM gratia.sandboxes s
GROUP BY 1;

COMMENT ON VIEW gratia_metrics.v_sandboxes_status IS
    'Sandbox counts by status — no internal URLs or config.';

CREATE OR REPLACE VIEW gratia_metrics.v_sandboxes_catalog AS
SELECT
    s.id,
    s.name,
    s.status,
    s.runtime_language,
    s.published_at,
    s.updated_at,
    m.name AS mcp_server_name,
    (SELECT count(*)::bigint FROM gratia.sandbox_commands c WHERE c.sandbox_id = s.id AND c.enabled) AS commands_enabled
FROM gratia.sandboxes s
LEFT JOIN gratia.mcp_servers m ON m.id = s.mcp_server_id;

COMMENT ON VIEW gratia_metrics.v_sandboxes_catalog IS
    'Sandbox catalog for PublicOps panels — no config/source.';

-- MCP invokes (agent-filterable). No args/result bodies.
CREATE OR REPLACE VIEW gratia_metrics.v_mcp_invocations_daily AS
SELECT
    (date_trunc('day', t.created_at AT TIME ZONE 'UTC'))::date AS day,
    t.agent_id,
    coalesce(nullif(t.mcp_server, ''), '(none)') AS mcp_server,
    coalesce(nullif(t.mcp_tool, ''), t.tool_name) AS mcp_tool,
    t.ok,
    count(*)::bigint AS invocations,
    round(avg(t.latency_ms)::numeric, 1) AS avg_latency_ms,
    percentile_cont(0.95) WITHIN GROUP (ORDER BY t.latency_ms)::numeric AS p95_latency_ms
FROM gratia.tool_invocations t
WHERE t.tool_type = 'mcp' OR t.mcp_server IS NOT NULL OR t.mcp_tool IS NOT NULL
GROUP BY 1, 2, 3, 4, 5;

COMMENT ON VIEW gratia_metrics.v_mcp_invocations_daily IS
    'MCP tool invocations daily — latency for cold-start signals; no args.';

CREATE OR REPLACE VIEW gratia_metrics.v_mcp_servers_catalog AS
SELECT
    m.id,
    m.name,
    m.enabled,
    m.updated_at,
    (SELECT count(*)::bigint FROM gratia.sandboxes s WHERE s.mcp_server_id = m.id) AS sandboxes
FROM gratia.mcp_servers m;

COMMENT ON VIEW gratia_metrics.v_mcp_servers_catalog IS
    'MCP server catalog — name/enabled only (no URL).';

-- Audit enrichment for Security & Audit (no email/detail/summary PII).
CREATE OR REPLACE VIEW gratia_metrics.v_audit_actor_daily AS
SELECT
    (date_trunc('day', a.created_at AT TIME ZONE 'UTC'))::date AS day,
    a.actor_user_id,
    a.action,
    a.resource_type,
    count(*)::bigint AS events
FROM gratia.audit_events a
GROUP BY 1, 2, 3, 4;

COMMENT ON VIEW gratia_metrics.v_audit_actor_daily IS
    'Audit by actor UUID + action — no email/detail.';

CREATE OR REPLACE VIEW gratia_metrics.v_audit_recent_safe AS
SELECT
    a.created_at,
    a.action,
    a.resource_type,
    a.resource_id,
    a.resource_name,
    a.actor_user_id
FROM gratia.audit_events a;

COMMENT ON VIEW gratia_metrics.v_audit_recent_safe IS
    'Recent audit rows without detail/summary/email.';

GRANT SELECT ON ALL TABLES IN SCHEMA gratia_metrics TO gratiamesh_grafana;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP VIEW IF EXISTS gratia_metrics.v_audit_recent_safe;
DROP VIEW IF EXISTS gratia_metrics.v_audit_actor_daily;
DROP VIEW IF EXISTS gratia_metrics.v_mcp_servers_catalog;
DROP VIEW IF EXISTS gratia_metrics.v_mcp_invocations_daily;
DROP VIEW IF EXISTS gratia_metrics.v_sandboxes_catalog;
DROP VIEW IF EXISTS gratia_metrics.v_sandboxes_status;
-- +goose StatementEnd
