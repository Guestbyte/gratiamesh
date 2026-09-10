-- +goose Up
-- +goose StatementBegin
-- RBAC P0a: permissions, roles, role_permissions, user_roles + seed + migrate legacy users.role
-- user_groups deferred to P1. OIDC deferred to P3.

ALTER TABLE gratia.users
    ADD COLUMN IF NOT EXISTS auth_method TEXT NOT NULL DEFAULT 'local';

CREATE TABLE IF NOT EXISTS gratia.permissions (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code          TEXT NOT NULL UNIQUE,
    description   TEXT NOT NULL DEFAULT '',
    assignable_to TEXT NOT NULL DEFAULT 'user'
        CHECK (assignable_to IN ('user', 'agent', 'both'))
);

CREATE TABLE IF NOT EXISTS gratia.roles (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        TEXT NOT NULL UNIQUE,
    description TEXT NOT NULL DEFAULT '',
    is_system   BOOLEAN NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS gratia.role_permissions (
    role_id       UUID NOT NULL REFERENCES gratia.roles(id) ON DELETE CASCADE,
    permission_id UUID NOT NULL REFERENCES gratia.permissions(id) ON DELETE CASCADE,
    PRIMARY KEY (role_id, permission_id)
);

CREATE TABLE IF NOT EXISTS gratia.user_roles (
    user_id    UUID NOT NULL REFERENCES gratia.users(id) ON DELETE CASCADE,
    role_id    UUID NOT NULL REFERENCES gratia.roles(id) ON DELETE CASCADE,
    granted_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    granted_by UUID REFERENCES gratia.users(id),
    PRIMARY KEY (user_id, role_id)
);

CREATE INDEX IF NOT EXISTS user_roles_role_id_idx ON gratia.user_roles (role_id);

-- Seed permissions
INSERT INTO gratia.permissions (code, description, assignable_to) VALUES
    ('ui.admin_access', 'Access /v2 admin shell', 'user'),
    ('users.read', 'List and view users', 'user'),
    ('users.manage', 'Create/update/disable users', 'user'),
    ('rbac.assign', 'Assign system roles to users', 'user'),
    ('rbac.manage', 'Create custom roles and edit permission matrix', 'user'),
    ('platform_assistant.use', 'Open platform assistant widget', 'user'),
    ('audit.read', 'List audit_events and use audit.search', 'user'),
    ('chat.execute', 'Execute chat / playground', 'user'),
    ('chat.view_own_history', 'View own chat history', 'user'),
    ('chat.view_all_history', 'View all users chat history', 'user'),
    ('knowledge.create', 'Create knowledge collections', 'user'),
    ('knowledge.read', 'Read knowledge collections', 'user'),
    ('knowledge.update', 'Update knowledge metadata', 'user'),
    ('knowledge.delete', 'Delete knowledge collections', 'user'),
    ('knowledge.upload', 'Upload/delete documents', 'user'),
    ('knowledge.sync', 'Sync remote knowledge sources', 'user'),
    ('knowledge.reindex', 'Reindex knowledge', 'user'),
    ('knowledge.probe', 'Probe knowledge source connection', 'user'),
    ('knowledge.test_retrieval', 'Test RAG retrieval', 'user'),
    ('knowledge.discovery_scan', 'Run Data Intelligence scan', 'user'),
    ('knowledge.findings_manage', 'Validate/reject/promote findings', 'user'),
    ('knowledge.graph_write', 'Mutate knowledge graph', 'user'),
    ('datasources.create', 'Create datasources', 'user'),
    ('datasources.read', 'Read datasources', 'user'),
    ('datasources.update', 'Update datasources', 'user'),
    ('datasources.delete', 'Delete datasources', 'user'),
    ('datasources.probe', 'Probe datasource connection', 'user'),
    ('data_retrievers.create', 'Create data retrievers', 'user'),
    ('data_retrievers.read', 'Read data retrievers', 'user'),
    ('data_retrievers.update', 'Update data retrievers', 'user'),
    ('data_retrievers.delete', 'Delete data retrievers', 'user'),
    ('data_retrievers.sync', 'Sync data retrievers', 'user'),
    ('data_agents.create', 'Create data agents', 'user'),
    ('data_agents.read', 'Read data agents', 'user'),
    ('data_agents.update', 'Update data agents', 'user'),
    ('data_agents.delete', 'Delete data agents', 'user'),
    ('data_agents.invoke', 'Invoke/ask data agents', 'user'),
    ('agents.create', 'Create agents', 'user'),
    ('agents.read', 'Read agents', 'user'),
    ('agents.update', 'Update agents', 'user'),
    ('agents.delete', 'Delete agents', 'user'),
    ('agents.quota', 'Edit agent token quotas / budgets', 'user'),
    ('agents.publish', 'Publish agent versions', 'user'),
    ('llms.create', 'Create LLM configs', 'user'),
    ('llms.read', 'Read LLM configs', 'user'),
    ('llms.update', 'Update LLM configs', 'user'),
    ('llms.delete', 'Delete LLM configs', 'user'),
    ('tools.create', 'Create tools', 'user'),
    ('tools.read', 'Read tools', 'user'),
    ('tools.update', 'Update tools', 'user'),
    ('tools.delete', 'Delete tools', 'user'),
    ('tools.invoke', 'Invoke/try tools', 'user'),
    ('tools.http_expose', 'Configure Function URL / HTTP expose', 'user'),
    ('sandboxes.create', 'Create sandboxes', 'user'),
    ('sandboxes.read', 'Read sandboxes', 'user'),
    ('sandboxes.update', 'Update sandbox metadata', 'user'),
    ('sandboxes.delete', 'Delete sandboxes', 'user'),
    ('sandboxes.commands', 'Manage sandbox commands/source', 'user'),
    ('sandboxes.security', 'Edit script_policy and egress', 'user'),
    ('sandboxes.publish', 'Publish sandbox MCP snapshot', 'user'),
    ('sandboxes.deploy', 'Deploy sandbox replicas/resources', 'user'),
    ('sandboxes.runtime', 'Stop/restart sandbox pods', 'user'),
    ('sandboxes.invoke', 'Invoke/test sandbox commands', 'user'),
    ('sandboxes.logs', 'View sandbox pod logs', 'user'),
    ('jobs.read', 'View background jobs', 'user'),
    ('jobs.manage', 'Retry/cancel/DLQ jobs', 'user'),
    ('webhooks.read', 'View webhooks', 'user'),
    ('webhooks.manage', 'Manage webhooks', 'user'),
    ('autoscaling.read', 'View autoscaling', 'user'),
    ('autoscaling.manage', 'Manage autoscaling', 'user'),
    ('metrics.view', 'View metrics dashboards', 'user'),
    ('settings.read', 'View app settings', 'user'),
    ('settings.manage', 'Manage app settings/branding', 'user'),
    ('providers.manage', 'Manage Bifrost providers', 'user'),
    ('import_export.manage', 'Import/export configuration', 'user')
ON CONFLICT (code) DO NOTHING;

-- Seed system roles
INSERT INTO gratia.roles (name, description, is_system) VALUES ('superadmin', 'Full instance owner including RBAC matrix', TRUE) ON CONFLICT (name) DO NOTHING;
INSERT INTO gratia.roles (name, description, is_system) VALUES ('admin', 'Platform admin; assign system roles; no custom RBAC matrix', TRUE) ON CONFLICT (name) DO NOTHING;
INSERT INTO gratia.roles (name, description, is_system) VALUES ('developer', 'Build agents/knowledge/tools/sandboxes', TRUE) ON CONFLICT (name) DO NOTHING;
INSERT INTO gratia.roles (name, description, is_system) VALUES ('analyst', 'Read-heavy admin shell for audit and metrics', TRUE) ON CONFLICT (name) DO NOTHING;
INSERT INTO gratia.roles (name, description, is_system) VALUES ('readonly', 'Read-only admin shell', TRUE) ON CONFLICT (name) DO NOTHING;
INSERT INTO gratia.roles (name, description, is_system) VALUES ('operator', 'End-user chat only; no admin shell', TRUE) ON CONFLICT (name) DO NOTHING;

-- Seed role_permissions
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'agents.create'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'agents.delete'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'agents.publish'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'agents.quota'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'agents.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'agents.update'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'audit.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'autoscaling.manage'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'autoscaling.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'chat.execute'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'chat.view_all_history'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'chat.view_own_history'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'data_agents.create'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'data_agents.delete'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'data_agents.invoke'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'data_agents.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'data_agents.update'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'data_retrievers.create'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'data_retrievers.delete'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'data_retrievers.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'data_retrievers.sync'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'data_retrievers.update'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'datasources.create'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'datasources.delete'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'datasources.probe'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'datasources.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'datasources.update'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'import_export.manage'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'jobs.manage'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'jobs.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'knowledge.create'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'knowledge.delete'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'knowledge.discovery_scan'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'knowledge.findings_manage'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'knowledge.graph_write'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'knowledge.probe'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'knowledge.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'knowledge.reindex'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'knowledge.sync'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'knowledge.test_retrieval'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'knowledge.update'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'knowledge.upload'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'llms.create'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'llms.delete'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'llms.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'llms.update'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'metrics.view'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'platform_assistant.use'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'providers.manage'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'rbac.assign'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'rbac.manage'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'sandboxes.commands'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'sandboxes.create'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'sandboxes.delete'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'sandboxes.deploy'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'sandboxes.invoke'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'sandboxes.logs'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'sandboxes.publish'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'sandboxes.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'sandboxes.runtime'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'sandboxes.security'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'sandboxes.update'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'settings.manage'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'settings.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'tools.create'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'tools.delete'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'tools.http_expose'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'tools.invoke'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'tools.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'tools.update'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'ui.admin_access'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'users.manage'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'users.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'webhooks.manage'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'superadmin' AND p.code = 'webhooks.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'agents.create'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'agents.delete'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'agents.publish'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'agents.quota'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'agents.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'agents.update'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'audit.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'autoscaling.manage'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'autoscaling.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'chat.execute'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'chat.view_all_history'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'chat.view_own_history'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'data_agents.create'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'data_agents.delete'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'data_agents.invoke'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'data_agents.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'data_agents.update'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'data_retrievers.create'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'data_retrievers.delete'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'data_retrievers.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'data_retrievers.sync'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'data_retrievers.update'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'datasources.create'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'datasources.delete'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'datasources.probe'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'datasources.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'datasources.update'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'import_export.manage'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'jobs.manage'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'jobs.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'knowledge.create'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'knowledge.delete'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'knowledge.discovery_scan'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'knowledge.findings_manage'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'knowledge.graph_write'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'knowledge.probe'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'knowledge.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'knowledge.reindex'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'knowledge.sync'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'knowledge.test_retrieval'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'knowledge.update'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'knowledge.upload'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'llms.create'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'llms.delete'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'llms.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'llms.update'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'metrics.view'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'platform_assistant.use'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'providers.manage'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'rbac.assign'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'sandboxes.commands'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'sandboxes.create'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'sandboxes.delete'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'sandboxes.deploy'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'sandboxes.invoke'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'sandboxes.logs'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'sandboxes.publish'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'sandboxes.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'sandboxes.runtime'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'sandboxes.security'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'sandboxes.update'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'settings.manage'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'settings.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'tools.create'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'tools.delete'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'tools.http_expose'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'tools.invoke'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'tools.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'tools.update'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'ui.admin_access'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'users.manage'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'users.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'webhooks.manage'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'admin' AND p.code = 'webhooks.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'agents.create'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'agents.delete'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'agents.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'agents.update'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'chat.execute'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'chat.view_own_history'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'data_agents.create'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'data_agents.delete'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'data_agents.invoke'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'data_agents.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'data_agents.update'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'data_retrievers.create'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'data_retrievers.delete'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'data_retrievers.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'data_retrievers.sync'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'data_retrievers.update'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'datasources.create'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'datasources.delete'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'datasources.probe'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'datasources.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'datasources.update'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'jobs.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'knowledge.create'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'knowledge.delete'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'knowledge.discovery_scan'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'knowledge.findings_manage'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'knowledge.graph_write'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'knowledge.probe'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'knowledge.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'knowledge.reindex'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'knowledge.sync'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'knowledge.test_retrieval'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'knowledge.update'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'knowledge.upload'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'llms.create'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'llms.delete'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'llms.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'llms.update'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'metrics.view'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'platform_assistant.use'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'sandboxes.commands'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'sandboxes.create'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'sandboxes.delete'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'sandboxes.deploy'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'sandboxes.invoke'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'sandboxes.logs'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'sandboxes.publish'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'sandboxes.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'sandboxes.runtime'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'sandboxes.update'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'tools.create'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'tools.delete'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'tools.invoke'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'tools.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'tools.update'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'ui.admin_access'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'developer' AND p.code = 'webhooks.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'analyst' AND p.code = 'agents.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'analyst' AND p.code = 'audit.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'analyst' AND p.code = 'autoscaling.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'analyst' AND p.code = 'chat.view_all_history'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'analyst' AND p.code = 'chat.view_own_history'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'analyst' AND p.code = 'data_agents.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'analyst' AND p.code = 'data_retrievers.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'analyst' AND p.code = 'datasources.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'analyst' AND p.code = 'jobs.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'analyst' AND p.code = 'knowledge.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'analyst' AND p.code = 'knowledge.test_retrieval'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'analyst' AND p.code = 'llms.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'analyst' AND p.code = 'metrics.view'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'analyst' AND p.code = 'sandboxes.logs'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'analyst' AND p.code = 'sandboxes.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'analyst' AND p.code = 'settings.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'analyst' AND p.code = 'tools.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'analyst' AND p.code = 'ui.admin_access'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'analyst' AND p.code = 'users.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'analyst' AND p.code = 'webhooks.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'readonly' AND p.code = 'agents.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'readonly' AND p.code = 'audit.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'readonly' AND p.code = 'autoscaling.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'readonly' AND p.code = 'chat.view_all_history'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'readonly' AND p.code = 'chat.view_own_history'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'readonly' AND p.code = 'data_agents.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'readonly' AND p.code = 'data_retrievers.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'readonly' AND p.code = 'datasources.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'readonly' AND p.code = 'jobs.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'readonly' AND p.code = 'knowledge.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'readonly' AND p.code = 'llms.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'readonly' AND p.code = 'metrics.view'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'readonly' AND p.code = 'sandboxes.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'readonly' AND p.code = 'settings.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'readonly' AND p.code = 'tools.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'readonly' AND p.code = 'ui.admin_access'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'readonly' AND p.code = 'users.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'readonly' AND p.code = 'webhooks.read'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'operator' AND p.code = 'chat.execute'
ON CONFLICT DO NOTHING;
INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name = 'operator' AND p.code = 'chat.view_own_history'
ON CONFLICT DO NOTHING;

-- Migrate legacy users.role → user_roles
-- root email → superadmin; other admin → admin; user → operator
INSERT INTO gratia.user_roles (user_id, role_id)
SELECT u.id, r.id
FROM gratia.users u
JOIN gratia.roles r ON r.name = 'superadmin'
WHERE u.email = 'root' AND u.role = 'admin'
ON CONFLICT DO NOTHING;

INSERT INTO gratia.user_roles (user_id, role_id)
SELECT u.id, r.id
FROM gratia.users u
JOIN gratia.roles r ON r.name = 'admin'
WHERE u.role = 'admin' AND u.email <> 'root'
ON CONFLICT DO NOTHING;

INSERT INTO gratia.user_roles (user_id, role_id)
SELECT u.id, r.id
FROM gratia.users u
JOIN gratia.roles r ON r.name = 'operator'
WHERE u.role = 'user'
ON CONFLICT DO NOTHING;

-- Sync legacy users.role from ui.admin_access effective set
UPDATE gratia.users u
SET role = CASE
    WHEN EXISTS (
        SELECT 1
        FROM gratia.user_roles ur
        JOIN gratia.role_permissions rp ON rp.role_id = ur.role_id
        JOIN gratia.permissions p ON p.id = rp.permission_id
        WHERE ur.user_id = u.id AND p.code = 'ui.admin_access'
    ) THEN 'admin'
    ELSE 'user'
END,
updated_at = now();

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS gratia.user_roles;
DROP TABLE IF EXISTS gratia.role_permissions;
DROP TABLE IF EXISTS gratia.roles;
DROP TABLE IF EXISTS gratia.permissions;
ALTER TABLE gratia.users DROP COLUMN IF EXISTS auth_method;
-- +goose StatementEnd
