-- +goose Up
-- +goose StatementBegin
-- Agent-centric read-only views for Grafana «Agent» dashboard (filter by agent + time).

-- Catalog for Grafana dropdown (no system_prompt / secrets).
CREATE OR REPLACE VIEW gratia_metrics.v_agents_catalog AS
SELECT
    a.id,
    a.indicator,
    a.name,
    a.agent_type,
    a.enabled,
    a.llm_id,
    a.rag_mode,
    a.eval_suite_id,
    a.created_at,
    a.updated_at
FROM gratia.agents a;

COMMENT ON VIEW gratia_metrics.v_agents_catalog IS
    'Agent picker for Grafana (safe columns only).';

-- Runs without input/output bodies.
CREATE OR REPLACE VIEW gratia_metrics.v_agent_runs_safe AS
SELECT
    r.id AS run_id,
    r.agent_id,
    r.user_id,
    r.status,
    coalesce(r.tokens_in, 0)::bigint AS tokens_in,
    coalesce(r.tokens_out, 0)::bigint AS tokens_out,
    left(coalesce(r.error, ''), 200) AS error_preview,
    r.started_at,
    r.completed_at,
    r.created_at
FROM gratia.agent_runs r;

COMMENT ON VIEW gratia_metrics.v_agent_runs_safe IS
    'agent_runs without input/output payloads.';

CREATE OR REPLACE VIEW gratia_metrics.v_agent_runs_daily AS
SELECT
    (date_trunc('day', r.created_at AT TIME ZONE 'UTC'))::date AS day,
    r.agent_id,
    r.status,
    count(*)::bigint AS runs,
    coalesce(sum(r.tokens_in), 0)::bigint AS tokens_in,
    coalesce(sum(r.tokens_out), 0)::bigint AS tokens_out
FROM gratia.agent_runs r
GROUP BY 1, 2, 3;

-- Tool invocations aggregated (no args).
CREATE OR REPLACE VIEW gratia_metrics.v_agent_tool_daily AS
SELECT
    (date_trunc('day', t.created_at AT TIME ZONE 'UTC'))::date AS day,
    t.agent_id,
    t.tool_name,
    t.tool_type,
    t.ok,
    count(*)::bigint AS invocations,
    coalesce(avg(t.latency_ms), 0)::double precision AS avg_latency_ms
FROM gratia.tool_invocations t
WHERE t.agent_id IS NOT NULL
GROUP BY 1, 2, 3, 4, 5;

CREATE OR REPLACE VIEW gratia_metrics.v_agent_tool_invocations_safe AS
SELECT
    t.id,
    t.agent_id,
    t.run_id,
    t.tool_name,
    t.tool_type,
    t.ok,
    t.error_code,
    left(coalesce(t.error_message, ''), 200) AS error_preview,
    t.latency_ms,
    t.created_at
FROM gratia.tool_invocations t
WHERE t.agent_id IS NOT NULL;

-- Chat sessions per agent/day (no titles/metadata).
CREATE OR REPLACE VIEW gratia_metrics.v_agent_sessions_daily AS
SELECT
    (date_trunc('day', s.created_at AT TIME ZONE 'UTC'))::date AS day,
    s.agent_id,
    count(*)::bigint AS sessions,
    coalesce(sum(s.message_count), 0)::bigint AS messages
FROM gratia.chat_sessions s
WHERE s.agent_id IS NOT NULL
GROUP BY 1, 2;

-- Eval runs targeting an agent (via suite).
CREATE OR REPLACE VIEW gratia_metrics.v_agent_eval_runs AS
SELECT
    r.id AS run_id,
    s.target_agent_id AS agent_id,
    r.suite_id,
    r.status,
    r.triggered_by,
    r.created_at,
    r.finished_at,
    r.total_tokens,
    r.total_cost_usd,
    (SELECT count(*)::bigint FROM gratia.eval_run_results rr WHERE rr.run_id = r.id) AS cases_total,
    (SELECT count(*)::bigint FROM gratia.eval_run_results rr WHERE rr.run_id = r.id AND rr.passed) AS cases_passed
FROM gratia.eval_runs r
JOIN gratia.eval_suites s ON s.id = r.suite_id
WHERE s.target_agent_id IS NOT NULL;

GRANT SELECT ON ALL TABLES IN SCHEMA gratia_metrics TO gratiamesh_grafana;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP VIEW IF EXISTS gratia_metrics.v_agent_eval_runs;
DROP VIEW IF EXISTS gratia_metrics.v_agent_sessions_daily;
DROP VIEW IF EXISTS gratia_metrics.v_agent_tool_invocations_safe;
DROP VIEW IF EXISTS gratia_metrics.v_agent_tool_daily;
DROP VIEW IF EXISTS gratia_metrics.v_agent_runs_daily;
DROP VIEW IF EXISTS gratia_metrics.v_agent_runs_safe;
DROP VIEW IF EXISTS gratia_metrics.v_agents_catalog;
-- +goose StatementEnd
