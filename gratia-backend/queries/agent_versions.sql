-- Agent versioning (docs/PLAN_AGENT_VERSIONING.md). Snapshots live in
-- gratia.agent_versions; the draft lives on gratia.agents (draft_config).

-- name: CreateAgentVersion :one
INSERT INTO gratia.agent_versions (agent_id, version_number, config_snapshot, source, notes, created_by)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: GetAgentVersionByNumber :one
SELECT * FROM gratia.agent_versions
WHERE agent_id = $1 AND version_number = $2;

-- name: ListAgentVersions :many
SELECT * FROM gratia.agent_versions
WHERE agent_id = $1
ORDER BY version_number DESC;

-- name: GetLatestAgentVersion :one
SELECT * FROM gratia.agent_versions
WHERE agent_id = $1
ORDER BY version_number DESC
LIMIT 1;

-- name: UpdateAgentDraftConfig :one
UPDATE gratia.agents
SET draft_config = sqlc.arg('draft_config')::jsonb,
    draft_saved_at = now(),
    draft_saved_by = sqlc.narg('draft_saved_by')::uuid,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: ClearAgentDraftConfig :one
UPDATE gratia.agents
SET draft_config = NULL,
    draft_saved_at = NULL,
    draft_saved_by = NULL,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateAgentLiveConfig :one
-- Applies a snapshot to the live row (publish / restore / legacy update).
-- Version columns are bumped separately inside the versioning tx.
-- sqlc.narg keeps llm_id NULL-able (agents can have no LLM bound).
UPDATE gratia.agents
SET name = sqlc.arg('name'),
    description = sqlc.arg('description')::text,
    system_prompt = sqlc.arg('system_prompt')::text,
    llm_id = sqlc.narg('llm_id')::uuid,
    temperature = sqlc.narg('temperature')::float8,
    enabled = sqlc.arg('enabled')::boolean,
    knowledge_ids = sqlc.arg('knowledge_ids')::uuid[],
    chat_memory_limit = sqlc.arg('chat_memory_limit')::int,
    token_quota = sqlc.arg('token_quota')::jsonb,
    run_budget = sqlc.arg('run_budget')::jsonb,
    require_rag_citation = sqlc.arg('require_rag_citation')::boolean,
    require_literal_quotes = sqlc.arg('require_literal_quotes')::boolean,
    reasoning_effort = sqlc.narg('reasoning_effort')::text,
    context_policy = COALESCE(sqlc.narg('context_policy')::jsonb, context_policy),
    orchestration_config = COALESCE(sqlc.narg('orchestration_config')::jsonb, orchestration_config),
    sandbox_config = COALESCE(sqlc.narg('sandbox_config')::jsonb, '{"enabled":false}'::jsonb),
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: RewriteAgentVersionSnapshot :exec
-- Legacy direct updates keep the current live version honest (plan §5).
UPDATE gratia.agent_versions
SET config_snapshot = sqlc.arg('config_snapshot')::jsonb
WHERE agent_id = $1 AND version_number = $2;

-- name: SetAgentLiveVersionNumber :one
UPDATE gratia.agents
SET live_version_number = $2
WHERE id = $1
RETURNING *;

-- name: CountAgentVersions :one
SELECT COUNT(*)::bigint FROM gratia.agent_versions WHERE agent_id = $1;

-- name: ListAgentVersionEvals :many
-- Eval aggregates per agent version (passive stamping, plan §6).
SELECT ev.target_agent_version::int AS version_number,
       COUNT(*)::bigint AS run_count,
       ROUND(AVG((ev.summary->>'pass_rate')::numeric), 3) AS avg_pass_rate,
       MIN(ev.created_at) AS first_seen_at,
       MAX(ev.created_at) AS last_seen_at
FROM gratia.eval_runs ev
JOIN gratia.eval_suites es ON es.id = ev.suite_id
WHERE es.target_kind = 'agent'
  AND es.target_agent_id = $1
  AND ev.target_agent_version IS NOT NULL
GROUP BY ev.target_agent_version;