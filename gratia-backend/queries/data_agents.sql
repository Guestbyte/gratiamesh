-- name: CreateDataAgent :one
INSERT INTO gratia.data_agents (
    name, indicator, description, source_type, source_config,
    llm_id, sql_validator_config, status, last_error, enabled, created_by
)
VALUES (
    $1, $2, $3, $4, COALESCE(sqlc.narg('source_config')::jsonb, '{}'::jsonb),
    $5, COALESCE(sqlc.narg('sql_validator_config')::jsonb, '{"max_rows":1000,"max_query_time_ms":5000}'::jsonb),
    COALESCE(sqlc.narg('status'), 'draft'), sqlc.narg('last_error'),
    COALESCE(sqlc.narg('enabled'), true), sqlc.narg('created_by')
)
RETURNING *;

-- name: GetDataAgentByID :one
SELECT * FROM gratia.data_agents WHERE id = $1;

-- name: GetDataAgentByIndicator :one
SELECT * FROM gratia.data_agents WHERE indicator = $1;

-- name: ListDataAgents :many
SELECT * FROM gratia.data_agents
ORDER BY created_at DESC
LIMIT $1 OFFSET $2;

-- name: ListEnabledDataAgents :many
SELECT * FROM gratia.data_agents
WHERE enabled = true
ORDER BY created_at DESC;

-- name: UpdateDataAgent :one
UPDATE gratia.data_agents
SET name = $2,
    description = $3,
    source_type = $4,
    source_config = COALESCE(sqlc.narg('source_config')::jsonb, source_config),
    llm_id = $5,
    sql_validator_config = COALESCE(sqlc.narg('sql_validator_config')::jsonb, sql_validator_config),
    enabled = $6,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateDataAgentStatus :one
UPDATE gratia.data_agents
SET status = $2,
    last_error = $3,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteDataAgent :exec
DELETE FROM gratia.data_agents WHERE id = $1;

-- name: CountDataAgents :one
SELECT COUNT(*) FROM gratia.data_agents;

-- name: UpsertDataAgentSchema :one
INSERT INTO gratia.data_agent_schemas (data_agent_id, schema_json, row_count, detected_at)
VALUES ($1, $2, $3, now())
ON CONFLICT (data_agent_id) DO UPDATE
    SET schema_json = EXCLUDED.schema_json,
        row_count   = EXCLUDED.row_count,
        detected_at = EXCLUDED.detected_at
RETURNING *;

-- name: GetDataAgentSchema :one
SELECT * FROM gratia.data_agent_schemas WHERE data_agent_id = $1;

-- name: CreateDataAgentInvocation :one
INSERT INTO gratia.data_agent_invocations (
    data_agent_id, user_id, question, generated_sql, sql_valid, sql_error,
    result_rows, result_columns, duration_ms, error, started_at, finished_at
)
VALUES (
    $1, $2, $3, $4, COALESCE(sqlc.narg('sql_valid'), false), sqlc.narg('sql_error'),
    sqlc.narg('result_rows'), sqlc.narg('result_columns'), $5, sqlc.narg('error'),
    COALESCE(sqlc.narg('started_at'), now()), sqlc.narg('finished_at')
)
RETURNING *;

-- name: ListDataAgentInvocations :many
SELECT * FROM gratia.data_agent_invocations
WHERE data_agent_id = $1
ORDER BY started_at DESC
LIMIT $2 OFFSET $3;

-- name: CountDataAgentInvocations :one
SELECT COUNT(*) FROM gratia.data_agent_invocations WHERE data_agent_id = $1;
