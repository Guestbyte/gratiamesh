-- name: InsertAuditEvent :one
INSERT INTO gratia.audit_events (
    actor_user_id,
    actor_email,
    action,
    resource_type,
    resource_id,
    resource_name,
    summary,
    detail
) VALUES (
    sqlc.narg('actor_user_id'),
    sqlc.narg('actor_email'),
    sqlc.arg('action'),
    sqlc.arg('resource_type'),
    sqlc.narg('resource_id'),
    sqlc.narg('resource_name'),
    sqlc.narg('summary'),
    COALESCE(sqlc.narg('detail')::jsonb, '{}'::jsonb)
)
RETURNING *;

-- name: ListAuditEvents :many
SELECT *
FROM gratia.audit_events
WHERE (
    sqlc.narg('resource_type')::text IS NULL
    OR sqlc.narg('resource_type')::text = ''
    OR resource_type = sqlc.narg('resource_type')::text
)
AND (
    sqlc.narg('resource_id')::text IS NULL
    OR sqlc.narg('resource_id')::text = ''
    OR resource_id = sqlc.narg('resource_id')::text
)
AND (
    sqlc.narg('action')::text IS NULL
    OR sqlc.narg('action')::text = ''
    OR action = sqlc.narg('action')::text
)
AND (
    sqlc.narg('actor_email')::text IS NULL
    OR sqlc.narg('actor_email')::text = ''
    OR actor_email ILIKE '%' || sqlc.narg('actor_email')::text || '%'
)
ORDER BY created_at DESC
LIMIT sqlc.arg('row_limit');
