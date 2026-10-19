-- name: ListEffectivePermissionCodes :many
-- Permissions from direct user_roles ∪ roles inherited via user_groups (P1).
SELECT DISTINCT p.code
FROM (
    SELECT rp.permission_id
    FROM gratia.user_roles ur
    JOIN gratia.role_permissions rp ON rp.role_id = ur.role_id
    WHERE ur.user_id = $1
    UNION
    SELECT rp.permission_id
    FROM gratia.user_group_members ugm
    JOIN gratia.user_group_roles ugr ON ugr.group_id = ugm.group_id
    JOIN gratia.role_permissions rp ON rp.role_id = ugr.role_id
    WHERE ugm.user_id = $1
) src
JOIN gratia.permissions p ON p.id = src.permission_id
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

-- name: ListEffectiveRoleNames :many
-- Distinct role names from direct membership ∪ group inheritance.
SELECT DISTINCT r.name
FROM (
    SELECT ur.role_id FROM gratia.user_roles ur WHERE ur.user_id = $1
    UNION
    SELECT ugr.role_id
    FROM gratia.user_group_members ugm
    JOIN gratia.user_group_roles ugr ON ugr.group_id = ugm.group_id
    WHERE ugm.user_id = $1
) src
JOIN gratia.roles r ON r.id = src.role_id
ORDER BY r.name;

-- name: AssignUserRole :exec
INSERT INTO gratia.user_roles (user_id, role_id, granted_by)
VALUES ($1, $2, sqlc.narg('granted_by'))
ON CONFLICT DO NOTHING;

-- name: RevokeUserRole :exec
DELETE FROM gratia.user_roles WHERE user_id = $1 AND role_id = $2;

-- name: ClearUserRoles :exec
DELETE FROM gratia.user_roles WHERE user_id = $1;

-- name: CountUsersWithRole :one
SELECT COUNT(*)::bigint FROM gratia.user_roles WHERE role_id = $1;

-- name: ListEnabledUserEmailsByRoleName :many
-- Emails for enabled users that hold the role directly or via a group.
SELECT DISTINCT lower(u.email)::text AS email
FROM gratia.users u
WHERE u.enabled = true
  AND trim(u.email) <> ''
  AND (
    EXISTS (
        SELECT 1
        FROM gratia.user_roles ur
        JOIN gratia.roles r ON r.id = ur.role_id
        WHERE ur.user_id = u.id AND r.name = $1
    )
    OR EXISTS (
        SELECT 1
        FROM gratia.user_group_members ugm
        JOIN gratia.user_group_roles ugr ON ugr.group_id = ugm.group_id
        JOIN gratia.roles r ON r.id = ugr.role_id
        WHERE ugm.user_id = u.id AND r.name = $1
    )
    OR u.role = $1
  )
ORDER BY 1;

-- name: UserHasPermissionCode :one
SELECT EXISTS (
    SELECT 1
    FROM (
        SELECT rp.permission_id
        FROM gratia.user_roles ur
        JOIN gratia.role_permissions rp ON rp.role_id = ur.role_id
        WHERE ur.user_id = $1
        UNION
        SELECT rp.permission_id
        FROM gratia.user_group_members ugm
        JOIN gratia.user_group_roles ugr ON ugr.group_id = ugm.group_id
        JOIN gratia.role_permissions rp ON rp.role_id = ugr.role_id
        WHERE ugm.user_id = $1
    ) src
    JOIN gratia.permissions p ON p.id = src.permission_id
    WHERE p.code = $2
)::boolean AS has_permission;

-- name: SyncUserLegacyRole :exec
UPDATE gratia.users
SET role = $2, updated_at = now()
WHERE id = $1;

-- name: CreateRole :one
INSERT INTO gratia.roles (name, description, is_system)
VALUES ($1, $2, FALSE)
RETURNING *;

-- name: UpdateRoleMeta :one
UPDATE gratia.roles
SET name = $2, description = $3
WHERE id = $1 AND is_system = FALSE
RETURNING *;

-- name: DeleteRole :exec
DELETE FROM gratia.roles WHERE id = $1 AND is_system = FALSE;

-- name: ClearRolePermissions :exec
DELETE FROM gratia.role_permissions WHERE role_id = $1;

-- name: AddRolePermissionByCode :exec
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT $1, p.id FROM gratia.permissions p WHERE p.code = $2
ON CONFLICT DO NOTHING;

-- ── User groups (P1) ──────────────────────────────────────────────────────────

-- name: ListUserGroups :many
SELECT * FROM gratia.user_groups ORDER BY name;

-- name: GetUserGroupByID :one
SELECT * FROM gratia.user_groups WHERE id = $1;

-- name: GetUserGroupByName :one
SELECT * FROM gratia.user_groups WHERE name = $1;

-- name: CreateUserGroup :one
INSERT INTO gratia.user_groups (name, description)
VALUES ($1, $2)
RETURNING *;

-- name: UpdateUserGroup :one
UPDATE gratia.user_groups
SET name = $2, description = $3
WHERE id = $1
RETURNING *;

-- name: DeleteUserGroup :exec
DELETE FROM gratia.user_groups WHERE id = $1;

-- name: ListUserGroupMembers :many
SELECT u.id, u.email, u.name, u.enabled, ugm.added_at
FROM gratia.user_group_members ugm
JOIN gratia.users u ON u.id = ugm.user_id
WHERE ugm.group_id = $1
ORDER BY u.email;

-- name: ListUserGroupMemberIDs :many
SELECT user_id FROM gratia.user_group_members WHERE group_id = $1;

-- name: AddUserGroupMember :exec
INSERT INTO gratia.user_group_members (group_id, user_id, added_by)
VALUES ($1, $2, sqlc.narg('added_by'))
ON CONFLICT DO NOTHING;

-- name: AssignOIDCUserRole :exec
INSERT INTO gratia.user_roles (user_id, role_id, source, oidc_provider_id)
VALUES ($1, $2, 'oidc', sqlc.narg('oidc_provider_id'))
ON CONFLICT DO NOTHING;

-- name: ClearOIDCUserRolesForProvider :exec
DELETE FROM gratia.user_roles
WHERE user_id = $1 AND source = 'oidc' AND oidc_provider_id = $2;

-- name: AddOIDCUserGroupMember :exec
INSERT INTO gratia.user_group_members (group_id, user_id, source, oidc_provider_id)
VALUES ($1, $2, 'oidc', sqlc.narg('oidc_provider_id'))
ON CONFLICT DO NOTHING;

-- name: ClearOIDCUserGroupMembersForProvider :exec
DELETE FROM gratia.user_group_members
WHERE user_id = $1 AND source = 'oidc' AND oidc_provider_id = $2;

-- name: RemoveUserGroupMember :exec
DELETE FROM gratia.user_group_members WHERE group_id = $1 AND user_id = $2;

-- name: ClearUserGroupMembers :exec
DELETE FROM gratia.user_group_members WHERE group_id = $1;

-- name: ListUserGroupRoleNames :many
SELECT r.name
FROM gratia.user_group_roles ugr
JOIN gratia.roles r ON r.id = ugr.role_id
WHERE ugr.group_id = $1
ORDER BY r.name;

-- name: ListUserGroupRoles :many
SELECT r.*
FROM gratia.user_group_roles ugr
JOIN gratia.roles r ON r.id = ugr.role_id
WHERE ugr.group_id = $1
ORDER BY r.name;

-- name: ClearUserGroupRoles :exec
DELETE FROM gratia.user_group_roles WHERE group_id = $1;

-- name: AddUserGroupRole :exec
INSERT INTO gratia.user_group_roles (group_id, role_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: ListGroupsForUser :many
SELECT g.*
FROM gratia.user_group_members ugm
JOIN gratia.user_groups g ON g.id = ugm.group_id
WHERE ugm.user_id = $1
ORDER BY g.name;

-- name: CountUserGroupMembers :one
SELECT COUNT(*)::bigint FROM gratia.user_group_members WHERE group_id = $1;
