-- name: CreateUser :one
INSERT INTO gratia.users (email, name, password_hash, role)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetUserByID :one
SELECT * FROM gratia.users WHERE id = $1;

-- name: GetUserByEmail :one
SELECT * FROM gratia.users WHERE email = $1;

-- name: ListUsers :many
SELECT * FROM gratia.users ORDER BY created_at DESC LIMIT $1 OFFSET $2;

-- name: UpdateUser :one
UPDATE gratia.users
SET name = $2, role = $3, enabled = $4, token_quota = $5, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteUser :exec
DELETE FROM gratia.users WHERE id = $1;

-- name: CountUsers :one
SELECT COUNT(*) FROM gratia.users;

-- name: CountUsersByRole :many
SELECT role, COUNT(*) FROM gratia.users GROUP BY role;

-- name: UpdateUserPassword :exec
UPDATE gratia.users SET password_hash = $2, updated_at = now() WHERE id = $1;

-- name: UpdateUserPreferences :one
UPDATE gratia.users SET preferences = $2, updated_at = now() WHERE id = $1 RETURNING *;

-- name: CreateOIDCUser :one
INSERT INTO gratia.users (email, name, password_hash, role, auth_method)
VALUES ($1, $2, NULL, $3, 'oidc')
RETURNING *;

-- name: UpdateUserAuthMethod :exec
UPDATE gratia.users SET auth_method = $2, updated_at = now() WHERE id = $1;
