-- +goose Up
-- +goose StatementBegin

-- Deny-by-default for shared resources (knowledge, agents, data_products) without ACL.
-- To preserve existing production visibility, backfill an explicit 'all-users' group ACL
-- on legacy shared resources that currently have no ACL rows. Personal collections
-- (gratia.knowledge_personal) are excluded and remain owner-only.

INSERT INTO gratia.user_groups (name, description)
VALUES ('all-users', 'Backfill group preserving legacy read access on shared resources without explicit ACL')
ON CONFLICT (name) DO NOTHING;

INSERT INTO gratia.user_group_members (group_id, user_id)
SELECT g.id, u.id
FROM gratia.user_groups g
CROSS JOIN gratia.users u
WHERE g.name = 'all-users'
ON CONFLICT (group_id, user_id) DO NOTHING;

INSERT INTO gratia.resource_acl (resource_type, resource_id, subject_type, subject_id, access_level)
SELECT 'knowledge', k.id, 'group', g.id, 'read'
FROM gratia.knowledge k
JOIN gratia.user_groups g ON g.name = 'all-users'
WHERE NOT EXISTS (
    SELECT 1 FROM gratia.knowledge_personal kp WHERE kp.knowledge_id = k.id
)
  AND NOT EXISTS (
    SELECT 1 FROM gratia.resource_acl a
    WHERE a.resource_type = 'knowledge' AND a.resource_id = k.id
)
ON CONFLICT (resource_type, resource_id, subject_type, subject_id) DO NOTHING;

INSERT INTO gratia.resource_acl (resource_type, resource_id, subject_type, subject_id, access_level)
SELECT 'agent', ag.id, 'group', g.id, 'read'
FROM gratia.agents ag
JOIN gratia.user_groups g ON g.name = 'all-users'
WHERE NOT EXISTS (
    SELECT 1 FROM gratia.resource_acl a
    WHERE a.resource_type = 'agent' AND a.resource_id = ag.id
)
ON CONFLICT (resource_type, resource_id, subject_type, subject_id) DO NOTHING;

INSERT INTO gratia.resource_acl (resource_type, resource_id, subject_type, subject_id, access_level)
SELECT 'data_product', dp.id, 'group', g.id, 'read'
FROM gratia.data_products dp
JOIN gratia.user_groups g ON g.name = 'all-users'
WHERE NOT EXISTS (
    SELECT 1 FROM gratia.resource_acl a
    WHERE a.resource_type = 'data_product' AND a.resource_id = dp.id
)
ON CONFLICT (resource_type, resource_id, subject_type, subject_id) DO NOTHING;

COMMENT ON TABLE gratia.resource_acl IS
    'Allow-list (deny by default). No rows means only owner/sponsor and rbac.manage.';

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
COMMENT ON TABLE gratia.resource_acl IS
    'Optional allow-list. No rows means the existing role permission is enough.';
-- +goose StatementEnd
