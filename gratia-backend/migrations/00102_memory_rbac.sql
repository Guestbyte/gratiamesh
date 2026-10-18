-- +goose Up
-- +goose StatementBegin
INSERT INTO gratia.permissions (code, description, assignable_to) VALUES
    ('memory.read', 'List and view shared agent memories and bindings', 'user'),
    ('memory.write', 'Create, update, delete memories and manage bindings', 'user')
ON CONFLICT (code) DO NOTHING;

INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name IN ('superadmin', 'admin', 'developer') AND p.code IN ('memory.read', 'memory.write')
ON CONFLICT DO NOTHING;

INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name IN ('analyst', 'readonly') AND p.code = 'memory.read'
ON CONFLICT DO NOTHING;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM gratia.role_permissions
WHERE permission_id IN (SELECT id FROM gratia.permissions WHERE code IN ('memory.read', 'memory.write'));
DELETE FROM gratia.permissions WHERE code IN ('memory.read', 'memory.write');
-- +goose StatementEnd
