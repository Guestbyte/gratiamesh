-- name: CreateEvalDataset :one
INSERT INTO gratia.eval_datasets (name, description, created_by)
VALUES ($1, $2, $3)
RETURNING *;

-- name: GetEvalDatasetByID :one
SELECT * FROM gratia.eval_datasets WHERE id = $1;

-- name: GetEvalDatasetByName :one
SELECT * FROM gratia.eval_datasets WHERE name = $1;

-- name: ListEvalDatasets :many
SELECT * FROM gratia.eval_datasets
ORDER BY created_at DESC
LIMIT $1 OFFSET $2;

-- name: CountEvalDatasets :one
SELECT count(*)::bigint FROM gratia.eval_datasets;

-- name: UpdateEvalDataset :one
UPDATE gratia.eval_datasets
SET name = $2,
    description = $3,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteEvalDataset :exec
DELETE FROM gratia.eval_datasets WHERE id = $1;

-- name: CreateEvalDatasetVersion :one
INSERT INTO gratia.eval_dataset_versions (
    dataset_id, version, stage, tag, row_count, checksum, published_by
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
)
RETURNING *;

-- name: GetEvalDatasetVersionByID :one
SELECT * FROM gratia.eval_dataset_versions WHERE id = $1;

-- name: GetEvalDatasetVersion :one
SELECT * FROM gratia.eval_dataset_versions
WHERE dataset_id = $1 AND version = $2;

-- name: ListEvalDatasetVersions :many
SELECT * FROM gratia.eval_dataset_versions
WHERE dataset_id = $1
ORDER BY version DESC;

-- name: NextEvalDatasetVersion :one
SELECT COALESCE(MAX(version), 0)::int + 1 AS next_version
FROM gratia.eval_dataset_versions
WHERE dataset_id = $1;

-- name: CreateEvalDatasetRow :one
INSERT INTO gratia.eval_dataset_rows (
    dataset_version_id, position, input, expected, metadata
) VALUES (
    $1, $2, $3, $4, COALESCE(sqlc.narg('metadata')::jsonb, '{}'::jsonb)
)
RETURNING *;

-- name: ListEvalDatasetRows :many
SELECT * FROM gratia.eval_dataset_rows
WHERE dataset_version_id = $1
ORDER BY position ASC
LIMIT $2 OFFSET $3;

-- name: GetEvalDatasetRowByID :one
SELECT * FROM gratia.eval_dataset_rows WHERE id = $1;

-- name: CountEvalDatasetRows :one
SELECT count(*)::bigint FROM gratia.eval_dataset_rows
WHERE dataset_version_id = $1;
