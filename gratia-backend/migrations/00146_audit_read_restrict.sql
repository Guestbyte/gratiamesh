-- +goose Up
-- +goose StatementBegin

-- Restrict audit.read to admin and superadmin (remove from analyst and readonly).
DELETE FROM gratia.role_permissions rp
USING gratia.roles r, gratia.permissions p
WHERE rp.role_id = r.id
  AND rp.permission_id = p.id
  AND r.name IN ('analyst', 'readonly')
  AND p.code = 'audit.read';

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM gratia.roles r
JOIN gratia.permissions p ON p.code = 'audit.read'
WHERE r.name IN ('analyst', 'readonly')
ON CONFLICT DO NOTHING;
-- +goose StatementEnd
