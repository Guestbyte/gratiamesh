-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS gratia.audit_events (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    actor_user_id UUID REFERENCES gratia.users(id) ON DELETE SET NULL,
    actor_email   TEXT,
    action        TEXT NOT NULL,
    resource_type TEXT NOT NULL,
    resource_id   TEXT,
    resource_name TEXT,
    summary       TEXT,
    detail        JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS audit_events_created_at_idx
    ON gratia.audit_events (created_at DESC);
CREATE INDEX IF NOT EXISTS audit_events_resource_idx
    ON gratia.audit_events (resource_type, resource_id);
CREATE INDEX IF NOT EXISTS audit_events_actor_idx
    ON gratia.audit_events (actor_user_id, created_at DESC);

COMMENT ON TABLE gratia.audit_events IS
    'Platform CRUD/ops audit trail (who did what to which resource).';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS gratia.audit_events;
-- +goose StatementEnd
