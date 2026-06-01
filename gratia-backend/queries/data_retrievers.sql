-- name: CreateDataRetriever :one
INSERT INTO gratia.data_retrievers (
    name, type, datasource_id, knowledge_id, content_columns, incremental, enabled,
    sql_query, incremental_sql_query, folder_path, file_pattern, recursive, cron_expression
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
RETURNING *;

-- name: GetDataRetrieverByID :one
SELECT * FROM gratia.data_retrievers WHERE id = $1;

-- name: ListDataRetrievers :many
SELECT * FROM gratia.data_retrievers ORDER BY created_at DESC;

-- name: ListDataRetrieversByKnowledgeID :many
SELECT * FROM gratia.data_retrievers WHERE knowledge_id = $1 ORDER BY name;

-- name: UpdateDataRetriever :one
UPDATE gratia.data_retrievers SET
    name = $2, type = $3, datasource_id = $4, knowledge_id = $5,
    content_columns = $6, incremental = $7, enabled = $8,
    sql_query = $9, incremental_sql_query = $10, folder_path = $11,
    file_pattern = $12, recursive = $13, cron_expression = $14, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateDataRetrieverSyncState :exec
UPDATE gratia.data_retrievers SET
    last_execution = now(),
    last_sync_status = $2,
    last_error_message = $3,
    error_count = CASE WHEN $2 = 'error' THEN error_count + 1 ELSE error_count END,
    updated_at = now()
WHERE id = $1;

-- name: DeleteDataRetriever :exec
DELETE FROM gratia.data_retrievers WHERE id = $1;

-- name: ListEnabledDataRetrieversWithCron :many
SELECT * FROM gratia.data_retrievers
WHERE enabled = true AND cron_expression IS NOT NULL AND cron_expression <> '';
