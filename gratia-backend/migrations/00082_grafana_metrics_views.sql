-- +goose Up
-- +goose StatementBegin
-- Grafana F3: read-only business metrics views (docs/PLAN_PROMETHEUS_GRAFANA.md §3.2).
-- Role password is set by Helm Grafana initContainer (never store secrets here).

CREATE SCHEMA IF NOT EXISTS gratia_metrics;

COMMENT ON SCHEMA gratia_metrics IS
    'Read-only aggregates for Grafana datasource (no secrets / chat bodies).';

-- Daily usage rollup (tokens + requests). Safe columns only.
CREATE OR REPLACE VIEW gratia_metrics.v_usage_daily AS
SELECT
    (date_trunc('day', ul.created_at AT TIME ZONE 'UTC'))::date AS day,
    ul.user_id,
    ul.agent_id,
    ul.llm_id,
    ul.model,
    ul.operation,
    ul.source,
    count(*)::bigint AS requests,
    coalesce(sum(ul.tokens_in), 0)::bigint AS tokens_in,
    coalesce(sum(ul.tokens_out), 0)::bigint AS tokens_out,
    coalesce(sum(ul.cost_estimate), 0)::numeric AS cost_estimate
FROM gratia.usage_log ul
GROUP BY 1, 2, 3, 4, 5, 6, 7;

COMMENT ON VIEW gratia_metrics.v_usage_daily IS
    'usage_log daily aggregates for FinOps / Overview Grafana panels.';

-- Tokens by day (chart-friendly, no dimensions).
CREATE OR REPLACE VIEW gratia_metrics.v_usage_tokens_by_day AS
SELECT
    (date_trunc('day', ul.created_at AT TIME ZONE 'UTC'))::date AS day,
    count(*)::bigint AS requests,
    coalesce(sum(ul.tokens_in), 0)::bigint AS tokens_in,
    coalesce(sum(ul.tokens_out), 0)::bigint AS tokens_out,
    coalesce(sum(ul.tokens_in + ul.tokens_out), 0)::bigint AS tokens_total,
    coalesce(sum(ul.cost_estimate), 0)::numeric AS cost_estimate
FROM gratia.usage_log ul
GROUP BY 1;

-- Background job inventory by status/kind.
CREATE OR REPLACE VIEW gratia_metrics.v_jobs_status AS
SELECT
    status,
    kind,
    count(*)::bigint AS jobs
FROM gratia.background_jobs
GROUP BY 1, 2;

COMMENT ON VIEW gratia_metrics.v_jobs_status IS
    'background_jobs counts by status and kind.';

-- Eval runs with pass counts (no response bodies).
CREATE OR REPLACE VIEW gratia_metrics.v_eval_runs_summary AS
SELECT
    r.id AS run_id,
    r.suite_id,
    r.status,
    r.triggered_by,
    r.created_at,
    r.finished_at,
    r.total_tokens,
    r.total_cost_usd,
    (SELECT count(*)::bigint FROM gratia.eval_run_results rr WHERE rr.run_id = r.id) AS cases_total,
    (SELECT count(*)::bigint FROM gratia.eval_run_results rr WHERE rr.run_id = r.id AND rr.passed) AS cases_passed
FROM gratia.eval_runs r;

COMMENT ON VIEW gratia_metrics.v_eval_runs_summary IS
    'Eval run summaries without case response payloads.';

-- Knowledge collection health (no extracted_text).
CREATE OR REPLACE VIEW gratia_metrics.v_knowledge_health AS
SELECT
    k.id AS knowledge_id,
    k.name,
    k.slug,
    k.status,
    k.source_type,
    (SELECT count(*)::bigint FROM gratia.knowledge_documents d WHERE d.knowledge_id = k.id) AS documents,
    (SELECT count(*)::bigint
       FROM gratia.knowledge_documents d
      WHERE d.knowledge_id = k.id AND d.status = 'ready') AS documents_ready,
    (SELECT count(*)::bigint FROM gratia.knowledge_chunks c WHERE c.knowledge_id = k.id) AS chunks,
    k.updated_at
FROM gratia.knowledge k;

COMMENT ON VIEW gratia_metrics.v_knowledge_health IS
    'Knowledge collection inventory for Data Engineer panels.';

-- Audit volume by day/action (no detail JSONB / emails).
CREATE OR REPLACE VIEW gratia_metrics.v_audit_daily AS
SELECT
    (date_trunc('day', a.created_at AT TIME ZONE 'UTC'))::date AS day,
    a.action,
    a.resource_type,
    count(*)::bigint AS events
FROM gratia.audit_events a
GROUP BY 1, 2, 3;

COMMENT ON VIEW gratia_metrics.v_audit_daily IS
    'audit_events daily counts — no detail/PII columns.';

-- Product alert firings volume (payload omitted).
CREATE OR REPLACE VIEW gratia_metrics.v_alert_firings_daily AS
SELECT
    (date_trunc('day', f.created_at AT TIME ZONE 'UTC'))::date AS day,
    f.kind,
    f.status,
    f.severity,
    count(*)::bigint AS firings
FROM gratia.alert_firings f
GROUP BY 1, 2, 3, 4;

COMMENT ON VIEW gratia_metrics.v_alert_firings_daily IS
    'alert_firings daily counts — no payload/recipients.';

-- Grafana RO role (password via Helm).
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'gratiamesh_grafana') THEN
        CREATE ROLE gratiamesh_grafana WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT;
    END IF;
END
$$;

GRANT USAGE ON SCHEMA gratia_metrics TO gratiamesh_grafana;
GRANT SELECT ON ALL TABLES IN SCHEMA gratia_metrics TO gratiamesh_grafana;
ALTER DEFAULT PRIVILEGES IN SCHEMA gratia_metrics
    GRANT SELECT ON TABLES TO gratiamesh_grafana;

DO $$
BEGIN
  EXECUTE format('GRANT CONNECT ON DATABASE %I TO gratiamesh_grafana', current_database());
END
$$;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
  EXECUTE format('REVOKE CONNECT ON DATABASE %I FROM gratiamesh_grafana', current_database());
EXCEPTION WHEN undefined_object THEN NULL;
END
$$;
DROP VIEW IF EXISTS gratia_metrics.v_alert_firings_daily;
DROP VIEW IF EXISTS gratia_metrics.v_audit_daily;
DROP VIEW IF EXISTS gratia_metrics.v_knowledge_health;
DROP VIEW IF EXISTS gratia_metrics.v_eval_runs_summary;
DROP VIEW IF EXISTS gratia_metrics.v_jobs_status;
DROP VIEW IF EXISTS gratia_metrics.v_usage_tokens_by_day;
DROP VIEW IF EXISTS gratia_metrics.v_usage_daily;
DROP SCHEMA IF EXISTS gratia_metrics CASCADE;
-- Keep role (may hold password from Helm); drop only if unused.
-- +goose StatementEnd
