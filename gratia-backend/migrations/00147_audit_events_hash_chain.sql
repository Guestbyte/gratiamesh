-- +goose Up
-- +goose StatementBegin

-- Hash-chained append-only audit trail on gratia.audit_events.
-- Drop FK ON DELETE SET NULL on actor_user_id so user deletion cannot mutate
-- historical audit rows and break the hash chain.
ALTER TABLE gratia.audit_events
    DROP CONSTRAINT IF EXISTS audit_events_actor_user_id_fkey;

ALTER TABLE gratia.audit_events
    ADD COLUMN IF NOT EXISTS seq BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS prev_hash TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS hash TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS gratia.audit_chain_anchors (
    id            BIGSERIAL PRIMARY KEY,
    purged_before TIMESTAMPTZ NOT NULL,
    deleted_count BIGINT NOT NULL,
    last_seq      BIGINT NOT NULL,
    last_hash     TEXT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

COMMENT ON TABLE gratia.audit_chain_anchors IS
    'Checkpoints recorded when retention purge removes a prefix of gratia.audit_events.';

CREATE OR REPLACE FUNCTION gratia.audit_event_hash(
    p_prev_hash     TEXT,
    p_id            UUID,
    p_actor_user_id UUID,
    p_actor_email   TEXT,
    p_action        TEXT,
    p_resource_type TEXT,
    p_resource_id   TEXT,
    p_resource_name TEXT,
    p_summary       TEXT,
    p_detail        JSONB,
    p_created_at    TIMESTAMPTZ
) RETURNS TEXT
LANGUAGE sql
IMMUTABLE
AS $$
    SELECT encode(
        sha256(
            convert_to(
                concat_ws(
                    E'\x1f',
                    COALESCE(p_prev_hash, ''),
                    p_id::text,
                    COALESCE(p_actor_user_id::text, ''),
                    COALESCE(p_actor_email, ''),
                    COALESCE(p_action, ''),
                    COALESCE(p_resource_type, ''),
                    COALESCE(p_resource_id, ''),
                    COALESCE(p_resource_name, ''),
                    COALESCE(p_summary, ''),
                    COALESCE(p_detail, '{}'::jsonb)::text,
                    to_char(p_created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
                ),
                'UTF8'
            )
        ),
        'hex'
    );
$$;

-- Backfill existing rows once in deterministic order before enabling immutability triggers.
DO $$
DECLARE
    r         RECORD;
    v_prev    TEXT := 'GENESIS';
    v_seq     BIGINT := 0;
    v_hash    TEXT;
BEGIN
    FOR r IN
        SELECT id, actor_user_id, actor_email, action, resource_type,
               resource_id, resource_name, summary, detail, created_at
        FROM gratia.audit_events
        ORDER BY created_at ASC, id ASC
    LOOP
        v_seq := v_seq + 1;
        v_hash := gratia.audit_event_hash(
            v_prev, r.id, r.actor_user_id, r.actor_email, r.action,
            r.resource_type, r.resource_id, r.resource_name, r.summary,
            r.detail, r.created_at
        );
        UPDATE gratia.audit_events
        SET seq = v_seq,
            prev_hash = v_prev,
            hash = v_hash
        WHERE id = r.id;
        v_prev := v_hash;
    END LOOP;
END;
$$;

CREATE UNIQUE INDEX IF NOT EXISTS audit_events_seq_uidx
    ON gratia.audit_events (seq);

CREATE OR REPLACE FUNCTION gratia.audit_events_chain_before_insert()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    v_prev_seq  BIGINT;
    v_prev_hash TEXT;
BEGIN
    -- Serialize chain appends across concurrent sessions so seq and prev_hash stay strictly ordered.
    PERFORM pg_advisory_xact_lock(hashtext('gratia.audit_events.chain'));

    IF NEW.id IS NULL THEN
        NEW.id := gen_random_uuid();
    END IF;
    IF NEW.created_at IS NULL THEN
        NEW.created_at := now();
    END IF;
    IF NEW.detail IS NULL THEN
        NEW.detail := '{}'::jsonb;
    END IF;

    SELECT seq, hash INTO v_prev_seq, v_prev_hash
    FROM gratia.audit_events
    ORDER BY seq DESC
    LIMIT 1;

    IF v_prev_hash IS NULL THEN
        SELECT last_seq, last_hash INTO v_prev_seq, v_prev_hash
        FROM gratia.audit_chain_anchors
        ORDER BY id DESC
        LIMIT 1;
    END IF;

    IF v_prev_hash IS NULL THEN
        v_prev_seq := 0;
        v_prev_hash := 'GENESIS';
    END IF;

    NEW.seq := v_prev_seq + 1;
    NEW.prev_hash := v_prev_hash;
    NEW.hash := gratia.audit_event_hash(
        NEW.prev_hash, NEW.id, NEW.actor_user_id, NEW.actor_email, NEW.action,
        NEW.resource_type, NEW.resource_id, NEW.resource_name, NEW.summary,
        NEW.detail, NEW.created_at
    );
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS audit_events_chain_insert ON gratia.audit_events;
CREATE TRIGGER audit_events_chain_insert
    BEFORE INSERT ON gratia.audit_events
    FOR EACH ROW
    EXECUTE FUNCTION gratia.audit_events_chain_before_insert();

CREATE OR REPLACE FUNCTION gratia.audit_events_prevent_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_OP = 'UPDATE' THEN
        RAISE EXCEPTION 'gratia.audit_events is append-only: UPDATE is forbidden';
    END IF;
    IF TG_OP = 'DELETE' THEN
        IF current_setting('gratia.audit_allow_purge', true) IS DISTINCT FROM 'on' THEN
            RAISE EXCEPTION 'gratia.audit_events is append-only: DELETE requires gratia.purge_audit_events_older_than()';
        END IF;
        RETURN OLD;
    END IF;
    RETURN NULL;
END;
$$;

DROP TRIGGER IF EXISTS audit_events_immutable ON gratia.audit_events;
CREATE TRIGGER audit_events_immutable
    BEFORE UPDATE OR DELETE ON gratia.audit_events
    FOR EACH ROW
    EXECUTE FUNCTION gratia.audit_events_prevent_mutation();

-- Controlled retention purge: removes only a contiguous prefix of seq where all rows
-- have created_at < p_cutoff, records an anchor checkpoint, and allows DELETE for this tx.
CREATE OR REPLACE FUNCTION gratia.purge_audit_events_older_than(p_cutoff TIMESTAMPTZ)
RETURNS BIGINT
LANGUAGE plpgsql
AS $$
DECLARE
    v_cut_seq   BIGINT;
    v_last_hash TEXT;
    v_deleted   BIGINT := 0;
BEGIN
    PERFORM pg_advisory_xact_lock(hashtext('gratia.audit_events.chain'));

    SELECT COALESCE(MIN(seq) - 1, (SELECT MAX(seq) FROM gratia.audit_events))
    INTO v_cut_seq
    FROM gratia.audit_events
    WHERE created_at >= p_cutoff;

    IF v_cut_seq IS NULL OR v_cut_seq <= 0 THEN
        RETURN 0;
    END IF;

    SELECT hash INTO v_last_hash
    FROM gratia.audit_events
    WHERE seq <= v_cut_seq
    ORDER BY seq DESC
    LIMIT 1;

    IF v_last_hash IS NULL THEN
        RETURN 0;
    END IF;

    PERFORM set_config('gratia.audit_allow_purge', 'on', true);

    DELETE FROM gratia.audit_events
    WHERE seq <= v_cut_seq;
    GET DIAGNOSTICS v_deleted = ROW_COUNT;

    IF v_deleted > 0 THEN
        INSERT INTO gratia.audit_chain_anchors (purged_before, deleted_count, last_seq, last_hash)
        VALUES (p_cutoff, v_deleted, v_cut_seq, v_last_hash);
    END IF;

    RETURN v_deleted;
END;
$$;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP FUNCTION IF EXISTS gratia.purge_audit_events_older_than(TIMESTAMPTZ);
DROP TRIGGER IF EXISTS audit_events_immutable ON gratia.audit_events;
DROP FUNCTION IF EXISTS gratia.audit_events_prevent_mutation();
DROP TRIGGER IF EXISTS audit_events_chain_insert ON gratia.audit_events;
DROP FUNCTION IF EXISTS gratia.audit_events_chain_before_insert();
DROP INDEX IF EXISTS gratia.audit_events_seq_uidx;
DROP FUNCTION IF EXISTS gratia.audit_event_hash(TEXT, UUID, UUID, TEXT, TEXT, TEXT, TEXT, TEXT, TEXT, JSONB, TIMESTAMPTZ);
DROP TABLE IF EXISTS gratia.audit_chain_anchors;
ALTER TABLE gratia.audit_events
    DROP COLUMN IF EXISTS hash,
    DROP COLUMN IF EXISTS prev_hash,
    DROP COLUMN IF EXISTS seq;
-- +goose StatementEnd
