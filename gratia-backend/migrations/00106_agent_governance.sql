-- +goose Up
-- +goose StatementBegin

ALTER TABLE gratia.agents
    ADD COLUMN IF NOT EXISTS tool_hitl JSONB NOT NULL DEFAULT '{"mutating":false,"dangerous":false}'::jsonb,
    ADD COLUMN IF NOT EXISTS pii_policy TEXT NOT NULL DEFAULT 'allow';

ALTER TABLE gratia.agents
    DROP CONSTRAINT IF EXISTS agents_pii_policy_check;
ALTER TABLE gratia.agents
    ADD CONSTRAINT agents_pii_policy_check CHECK (pii_policy IN ('allow', 'deny'));

COMMENT ON COLUMN gratia.agents.tool_hitl IS
    'Opt-in HITL: mutating/dangerous tools pause until an operator approves. Default off so existing agents keep running.';
COMMENT ON COLUMN gratia.agents.pii_policy IS
    'allow = linked knowledge may contain PII; deny = run fails if any linked collection has contains_pii.';

ALTER TABLE gratia.knowledge
    ADD COLUMN IF NOT EXISTS data_classification TEXT NOT NULL DEFAULT 'unclassified',
    ADD COLUMN IF NOT EXISTS contains_pii BOOLEAN NOT NULL DEFAULT false;

ALTER TABLE gratia.knowledge
    DROP CONSTRAINT IF EXISTS knowledge_data_classification_check;
ALTER TABLE gratia.knowledge
    ADD CONSTRAINT knowledge_data_classification_check
    CHECK (data_classification IN ('unclassified', 'public', 'internal', 'confidential', 'restricted'));

COMMENT ON COLUMN gratia.knowledge.contains_pii IS
    'Operator flag. When true and the agent pii_policy is deny, retrieval runs are refused.';

CREATE TABLE IF NOT EXISTS gratia.hitl_requests (
    id           UUID PRIMARY KEY DEFAULT uuidv7(),
    agent_id     UUID NOT NULL REFERENCES gratia.agents(id) ON DELETE CASCADE,
    run_id       UUID,
    tool_name    TEXT NOT NULL,
    risk_tier    TEXT NOT NULL,
    args_preview TEXT NOT NULL DEFAULT '',
    status       TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'approved', 'rejected', 'expired')),
    decided_by   UUID,
    expires_at   TIMESTAMPTZ NOT NULL,
    decided_at   TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS hitl_requests_pending_idx
    ON gratia.hitl_requests (status, expires_at);

COMMENT ON TABLE gratia.hitl_requests IS
    'In-flight tool approvals. The agent run polls until approved, rejected, or expired.';

CREATE OR REPLACE VIEW gratia_metrics.v_agent_fleet AS
SELECT
    a.id,
    a.indicator,
    a.name,
    a.agent_type,
    a.enabled,
    a.pii_policy,
    a.updated_at,
    lr.last_run_at,
    lr.last_status,
    COALESCE(u.tokens_30d, 0)::bigint AS tokens_30d,
    COALESCE(te.tool_errors_30d, 0)::bigint AS tool_errors_30d,
    ev.cases_passed,
    ev.cases_total,
    CASE
        WHEN NOT a.enabled THEN 'disabled'
        WHEN lr.last_run_at IS NULL THEN 'review_never_run'
        WHEN lr.last_run_at < now() - interval '90 days' THEN 'review_stale'
        WHEN ev.cases_total > 0 AND (ev.cases_passed::numeric / ev.cases_total) < 0.8 THEN 'review_eval'
        WHEN COALESCE(te.tool_errors_30d, 0) >= 5 THEN 'review_tools'
        ELSE 'ok'
    END AS review_hint
FROM gratia.agents a
LEFT JOIN LATERAL (
    SELECT r.created_at AS last_run_at, r.status AS last_status
    FROM gratia.agent_runs r
    WHERE r.agent_id = a.id
    ORDER BY r.created_at DESC
    LIMIT 1
) lr ON true
LEFT JOIN LATERAL (
    SELECT COALESCE(SUM(ul.tokens_in + ul.tokens_out), 0)::bigint AS tokens_30d
    FROM gratia.usage_log ul
    WHERE ul.agent_id = a.id
      AND ul.created_at >= now() - interval '30 days'
) u ON true
LEFT JOIN LATERAL (
    SELECT COUNT(*)::bigint AS tool_errors_30d
    FROM gratia.tool_invocations t
    WHERE t.agent_id = a.id
      AND t.ok = false
      AND t.created_at >= now() - interval '30 days'
) te ON true
LEFT JOIN LATERAL (
    SELECT
        (SELECT COUNT(*)::bigint FROM gratia.eval_run_results rr WHERE rr.run_id = r.id) AS cases_total,
        (SELECT COUNT(*)::bigint FROM gratia.eval_run_results rr WHERE rr.run_id = r.id AND rr.passed) AS cases_passed
    FROM gratia.eval_runs r
    JOIN gratia.eval_suites s ON s.id = r.suite_id
    WHERE s.target_agent_id = a.id
      AND r.status = 'completed'
    ORDER BY r.finished_at DESC NULLS LAST
    LIMIT 1
) ev ON true;

COMMENT ON VIEW gratia_metrics.v_agent_fleet IS
    'One row per agent for the Grafana fleet table: activity, tokens, eval, tool errors, review hint.';

GRANT SELECT ON gratia_metrics.v_agent_fleet TO gratiamesh_grafana;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP VIEW IF EXISTS gratia_metrics.v_agent_fleet;
DROP TABLE IF EXISTS gratia.hitl_requests;
ALTER TABLE gratia.knowledge DROP CONSTRAINT IF EXISTS knowledge_data_classification_check;
ALTER TABLE gratia.knowledge DROP COLUMN IF EXISTS contains_pii;
ALTER TABLE gratia.knowledge DROP COLUMN IF EXISTS data_classification;
ALTER TABLE gratia.agents DROP CONSTRAINT IF EXISTS agents_pii_policy_check;
ALTER TABLE gratia.agents DROP COLUMN IF EXISTS pii_policy;
ALTER TABLE gratia.agents DROP COLUMN IF EXISTS tool_hitl;
-- +goose StatementEnd
