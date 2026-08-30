-- name: ListEffectivePermissionCodes :many
-- Permissions from direct user_roles (P0). Group-inherited perms added in P1.
SELECT DISTINCT p.code
FROM gratia.user_roles ur
JOIN gratia.role_permissions rp ON rp.role_id = ur.role_id
JOIN gratia.permissions p ON p.id = rp.permission_id
WHERE ur.user_id = $1
ORDER BY p.code;

-- name: ListPermissions :many
SELECT * FROM gratia.permissions ORDER BY code;

-- name: GetPermissionByCode :one
SELECT * FROM gratia.permissions WHERE code = $1;

-- name: ListRoles :many
SELECT * FROM gratia.roles ORDER BY is_system DESC, name;

-- name: GetRoleByName :one
SELECT * FROM gratia.roles WHERE name = $1;

-- name: GetRoleByID :one
SELECT * FROM gratia.roles WHERE id = $1;

-- name: ListRolePermissionCodes :many
SELECT p.code
FROM gratia.role_permissions rp
JOIN gratia.permissions p ON p.id = rp.permission_id
WHERE rp.role_id = $1
ORDER BY p.code;

-- name: ListUserRoles :many
SELECT r.*
FROM gratia.user_roles ur
JOIN gratia.roles r ON r.id = ur.role_id
WHERE ur.user_id = $1
ORDER BY r.name;

-- name: AssignUserRole :exec
INSERT INTO gratia.user_roles (user_id, role_id, granted_by)
VALUES ($1, $2, sqlc.narg('granted_by'))
ON CONFLICT DO NOTHING;

-- name: RevokeUserRole :exec
DELETE FROM gratia.user_roles WHERE user_id = $1 AND role_id = $2;

-- name: CountUsersWithRole :one
SELECT COUNT(*)::bigint FROM gratia.user_roles WHERE role_id = $1;

-- name: UserHasPermissionCode :one
SELECT EXISTS (
    SELECT 1
    FROM gratia.user_roles ur
    JOIN gratia.role_permissions rp ON rp.role_id = ur.role_id
    JOIN gratia.permissions p ON p.id = rp.permission_id
    WHERE ur.user_id = $1 AND p.code = $2
)::boolean AS has_permission;

-- name: SyncUserLegacyRole :exec
UPDATE gratia.users
SET role = $2, updated_at = now()
WHERE id = $1;
