-- +goose Up
-- +goose StatementBegin
-- RBAC P1: user_groups + members + group→roles. Effective perms = direct ∪ group-inherited.

CREATE TABLE IF NOT EXISTS gratia.user_groups (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        TEXT NOT NULL UNIQUE,
    description TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS gratia.user_group_members (
    group_id   UUID NOT NULL REFERENCES gratia.user_groups(id) ON DELETE CASCADE,
    user_id    UUID NOT NULL REFERENCES gratia.users(id) ON DELETE CASCADE,
    added_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    added_by   UUID REFERENCES gratia.users(id),
    PRIMARY KEY (group_id, user_id)
);

CREATE INDEX IF NOT EXISTS user_group_members_user_id_idx ON gratia.user_group_members (user_id);

CREATE TABLE IF NOT EXISTS gratia.user_group_roles (
    group_id UUID NOT NULL REFERENCES gratia.user_groups(id) ON DELETE CASCADE,
    role_id  UUID NOT NULL REFERENCES gratia.roles(id) ON DELETE CASCADE,
    PRIMARY KEY (group_id, role_id)
);

CREATE INDEX IF NOT EXISTS user_group_roles_role_id_idx ON gratia.user_group_roles (role_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS gratia.user_group_roles;
DROP TABLE IF EXISTS gratia.user_group_members;
DROP TABLE IF EXISTS gratia.user_groups;
-- +goose StatementEnd
