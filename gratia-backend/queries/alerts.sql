-- name: InsertAlertFiring :one
INSERT INTO gratia.alert_firings (
    kind, severity, resource_type, resource_id, dedupe_key,
    status, skip_reason, channel, recipients, payload, error_message, sent_at
) VALUES (
    $1, $2, $3, $4, $5,
    $6, $7, $8,
    COALESCE(sqlc.narg('recipients')::jsonb, '[]'::jsonb),
    COALESCE(sqlc.narg('payload')::jsonb, '{}'::jsonb),
    $9, $10
)
RETURNING *;

-- name: GetAlertFiringByDedupeKey :one
SELECT * FROM gratia.alert_firings WHERE dedupe_key = $1;

-- name: GetAlertFiringByID :one
SELECT * FROM gratia.alert_firings WHERE id = $1;

-- name: ListAlertFirings :many
SELECT * FROM gratia.alert_firings
WHERE (sqlc.narg('kind')::text IS NULL OR kind = sqlc.narg('kind'))
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status'))
  AND (sqlc.narg('resource_type')::text IS NULL OR resource_type = sqlc.narg('resource_type'))
  AND (sqlc.narg('since')::timestamptz IS NULL OR created_at >= sqlc.narg('since'))
ORDER BY created_at DESC
LIMIT $1 OFFSET $2;

-- name: CountAlertFirings :one
SELECT count(*)::bigint FROM gratia.alert_firings
WHERE (sqlc.narg('kind')::text IS NULL OR kind = sqlc.narg('kind'))
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status'))
  AND (sqlc.narg('resource_type')::text IS NULL OR resource_type = sqlc.narg('resource_type'))
  AND (sqlc.narg('since')::timestamptz IS NULL OR created_at >= sqlc.narg('since'));

-- name: CountAlertFiringsByStatusSince :many
SELECT status, count(*)::bigint AS n
FROM gratia.alert_firings
WHERE created_at >= $1
GROUP BY status;

-- name: ListAlertFiringsForResource :many
SELECT * FROM gratia.alert_firings
WHERE resource_type = $1 AND resource_id = $2
ORDER BY created_at DESC
LIMIT $3;

-- name: CountAlertFiringsByKindSince :one
SELECT count(*)::bigint FROM gratia.alert_firings
WHERE kind = $1 AND created_at >= $2;

-- name: DeleteAlertFiringsByIDs :execrows
DELETE FROM gratia.alert_firings
WHERE id = ANY(sqlc.arg('ids')::uuid[]);
