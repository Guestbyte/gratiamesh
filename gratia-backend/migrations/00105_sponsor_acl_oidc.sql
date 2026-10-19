-- +goose Up
-- +goose StatementBegin

ALTER TABLE gratia.agents
    ADD COLUMN IF NOT EXISTS sponsor_id UUID REFERENCES gratia.users(id),
    ADD COLUMN IF NOT EXISTS sponsor_inferred BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS sponsor_orphaned BOOLEAN NOT NULL DEFAULT false;

UPDATE gratia.agents
SET sponsor_id = (
        SELECT id FROM gratia.users
        ORDER BY (email = 'root') DESC, created_at ASC
        LIMIT 1
    ),
    sponsor_inferred = true
WHERE sponsor_id IS NULL;

ALTER TABLE gratia.agents
    ALTER COLUMN sponsor_id SET NOT NULL;

CREATE INDEX IF NOT EXISTS agents_sponsor_id_idx ON gratia.agents (sponsor_id);

COMMENT ON COLUMN gratia.agents.sponsor_id IS
    'Human accountable for this agent. Not a permission proxy.';
COMMENT ON COLUMN gratia.agents.sponsor_inferred IS
    'True when the sponsor was backfilled, not chosen.';
COMMENT ON COLUMN gratia.agents.sponsor_orphaned IS
    'True after the sponsor was disabled. The agent stays off until a new sponsor is named.';

CREATE OR REPLACE FUNCTION gratia.agents_set_sponsor()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF NEW.sponsor_id IS NULL THEN
        SELECT id INTO NEW.sponsor_id
        FROM gratia.users
        ORDER BY (email = 'root') DESC, created_at ASC
        LIMIT 1;
        NEW.sponsor_inferred := true;
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS agents_set_sponsor ON gratia.agents;
CREATE TRIGGER agents_set_sponsor
    BEFORE INSERT ON gratia.agents
    FOR EACH ROW
    EXECUTE FUNCTION gratia.agents_set_sponsor();

ALTER TABLE gratia.agent_runs
    ADD COLUMN IF NOT EXISTS sponsor_id UUID REFERENCES gratia.users(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS acting_mode TEXT NOT NULL DEFAULT 'obo';

ALTER TABLE gratia.agent_runs
    DROP CONSTRAINT IF EXISTS agent_runs_acting_mode_check;
ALTER TABLE gratia.agent_runs
    ADD CONSTRAINT agent_runs_acting_mode_check
    CHECK (acting_mode IN ('obo', 'autonomous'));

UPDATE gratia.agent_runs r
SET sponsor_id = a.sponsor_id
FROM gratia.agents a
WHERE r.agent_id = a.id
  AND r.sponsor_id IS NULL;

CREATE OR REPLACE FUNCTION gratia.agent_runs_snapshot_sponsor()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF NEW.sponsor_id IS NULL THEN
        SELECT sponsor_id INTO NEW.sponsor_id
        FROM gratia.agents
        WHERE id = NEW.agent_id;
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS agent_runs_snapshot_sponsor ON gratia.agent_runs;
CREATE TRIGGER agent_runs_snapshot_sponsor
    BEFORE INSERT ON gratia.agent_runs
    FOR EACH ROW
    EXECUTE FUNCTION gratia.agent_runs_snapshot_sponsor();

CREATE TABLE IF NOT EXISTS gratia.resource_acl (
    id            UUID PRIMARY KEY DEFAULT uuidv7(),
    resource_type TEXT NOT NULL CHECK (resource_type IN ('agent', 'knowledge')),
    resource_id   UUID NOT NULL,
    subject_type  TEXT NOT NULL CHECK (subject_type IN ('user', 'group')),
    subject_id    UUID NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (resource_type, resource_id, subject_type, subject_id)
);

CREATE INDEX IF NOT EXISTS resource_acl_resource_idx
    ON gratia.resource_acl (resource_type, resource_id);

COMMENT ON TABLE gratia.resource_acl IS
    'Optional allow-list. No rows means the existing role permission is enough.';

CREATE TABLE IF NOT EXISTS gratia.oidc_providers (
    id                    UUID PRIMARY KEY DEFAULT uuidv7(),
    name                  TEXT NOT NULL UNIQUE,
    issuer                TEXT NOT NULL UNIQUE,
    client_id             TEXT NOT NULL,
    client_secret_enc     BYTEA,
    scopes                TEXT NOT NULL DEFAULT 'openid email profile',
    enabled               BOOLEAN NOT NULL DEFAULT false,
    email_claim           TEXT NOT NULL DEFAULT 'email',
    name_claim            TEXT NOT NULL DEFAULT 'name',
    groups_claim          TEXT NOT NULL DEFAULT 'groups',
    jit_enabled           BOOLEAN NOT NULL DEFAULT false,
    default_role          TEXT NOT NULL DEFAULT 'operator',
    allowed_email_domains TEXT[] NOT NULL DEFAULT '{}',
    group_sync_mode       TEXT NOT NULL DEFAULT 'off'
        CHECK (group_sync_mode IN ('off', 'groups', 'roles', 'groups_and_roles')),
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS gratia.oidc_user_links (
    id         UUID PRIMARY KEY DEFAULT uuidv7(),
    issuer     TEXT NOT NULL,
    subject    TEXT NOT NULL,
    user_id    UUID NOT NULL REFERENCES gratia.users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (issuer, subject)
);

CREATE TABLE IF NOT EXISTS gratia.oidc_login_states (
    state         TEXT PRIMARY KEY,
    provider_name TEXT NOT NULL,
    verifier      TEXT NOT NULL,
    nonce         TEXT NOT NULL,
    next_path     TEXT NOT NULL DEFAULT '/v2/',
    expires_at    TIMESTAMPTZ NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS gratia.oidc_login_states;
DROP TABLE IF EXISTS gratia.oidc_user_links;
DROP TABLE IF EXISTS gratia.oidc_providers;
DROP TABLE IF EXISTS gratia.resource_acl;
DROP TRIGGER IF EXISTS agent_runs_snapshot_sponsor ON gratia.agent_runs;
DROP FUNCTION IF EXISTS gratia.agent_runs_snapshot_sponsor();
ALTER TABLE gratia.agent_runs DROP CONSTRAINT IF EXISTS agent_runs_acting_mode_check;
ALTER TABLE gratia.agent_runs DROP COLUMN IF EXISTS acting_mode;
ALTER TABLE gratia.agent_runs DROP COLUMN IF EXISTS sponsor_id;
DROP TRIGGER IF EXISTS agents_set_sponsor ON gratia.agents;
DROP FUNCTION IF EXISTS gratia.agents_set_sponsor();
DROP INDEX IF EXISTS gratia.agents_sponsor_id_idx;
ALTER TABLE gratia.agents DROP COLUMN IF EXISTS sponsor_orphaned;
ALTER TABLE gratia.agents DROP COLUMN IF EXISTS sponsor_inferred;
ALTER TABLE gratia.agents DROP COLUMN IF EXISTS sponsor_id;
-- +goose StatementEnd
