-- name: CreateSandboxCommand :one
INSERT INTO gratia.sandbox_commands (
    sandbox_id, name, description, input_schema, output_schema,
    source_code, source_language, version, enabled, execution_timeout_sec
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING *;

-- name: GetSandboxCommandByID :one
SELECT * FROM gratia.sandbox_commands WHERE id = $1;

-- name: GetSandboxCommandByName :one
SELECT * FROM gratia.sandbox_commands
WHERE sandbox_id = $1 AND name = $2;

-- name: ListSandboxCommands :many
SELECT * FROM gratia.sandbox_commands
WHERE sandbox_id = $1
ORDER BY name;

-- name: ListEnabledSandboxCommands :many
SELECT * FROM gratia.sandbox_commands
WHERE sandbox_id = $1 AND enabled = true
ORDER BY name;

-- name: UpdateSandboxCommand :one
UPDATE gratia.sandbox_commands
SET name = $2,
    description = $3,
    input_schema = $4,
    output_schema = $5,
    source_code = $6,
    source_language = $7,
    version = version + 1,
    enabled = $8,
    execution_timeout_sec = $9,
    source_versions = $10,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteSandboxCommand :exec
DELETE FROM gratia.sandbox_commands WHERE id = $1;
