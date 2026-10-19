-- name: SetAgentSponsor :one
UPDATE gratia.agents
SET sponsor_id = sqlc.arg('sponsor_id'),
    sponsor_inferred = false,
    sponsor_orphaned = false,
    updated_at = now()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: OrphanAgentsBySponsor :exec
UPDATE gratia.agents
SET enabled = false,
    sponsor_orphaned = true,
    updated_at = now()
WHERE sponsor_id = sqlc.arg('sponsor_id');

-- name: ListEnabledUsersBrief :many
SELECT id, email, name
FROM gratia.users
WHERE enabled = true
ORDER BY email
LIMIT 200;

-- name: CountResourceACL :one
SELECT COUNT(*)::bigint
FROM gratia.resource_acl
WHERE resource_type = sqlc.arg('resource_type')
  AND resource_id = sqlc.arg('resource_id');

-- name: ResourceACLAllowsUser :one
SELECT EXISTS (
    SELECT 1
    FROM gratia.resource_acl a
    WHERE a.resource_type = sqlc.arg('resource_type')
      AND a.resource_id = sqlc.arg('resource_id')
      AND (
          (a.subject_type = 'user' AND a.subject_id = sqlc.arg('user_id'))
          OR (
              a.subject_type = 'group'
              AND a.subject_id IN (
                  SELECT group_id FROM gratia.user_group_members WHERE user_id = sqlc.arg('user_id')
              )
          )
      )
) AS allowed;

-- name: ListResourceACL :many
SELECT * FROM gratia.resource_acl
WHERE resource_type = sqlc.arg('resource_type')
  AND resource_id = sqlc.arg('resource_id')
ORDER BY subject_type, created_at;

-- name: DeleteResourceACL :exec
DELETE FROM gratia.resource_acl
WHERE resource_type = sqlc.arg('resource_type')
  AND resource_id = sqlc.arg('resource_id');

-- name: InsertResourceACL :exec
INSERT INTO gratia.resource_acl (resource_type, resource_id, subject_type, subject_id)
VALUES (
    sqlc.arg('resource_type'),
    sqlc.arg('resource_id'),
    sqlc.arg('subject_type'),
    sqlc.arg('subject_id')
)
ON CONFLICT DO NOTHING;

