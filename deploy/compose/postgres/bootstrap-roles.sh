#!/usr/bin/env bash
# Idempotent bootstrap for least-privilege PostgreSQL roles (api, worker, bifrost).
# Optional: single-user deployments continue working without running this script.
set -euo pipefail

PGHOST="${PGHOST:-127.0.0.1}"
PGPORT="${PGPORT:-5432}"
PGDATABASE="${PGDATABASE:-gratiamesh}"
PGADMIN_USER="${PGADMIN_USER:-gratiamesh}"

API_DB_USER="${API_DB_USER:-gratia_api}"
WORKER_DB_USER="${WORKER_DB_USER:-gratia_worker}"
BIFROST_DB_USER="${BIFROST_DB_USER:-gratia_bifrost}"

: "${API_DB_PASSWORD:?set API_DB_PASSWORD}"
: "${WORKER_DB_PASSWORD:?set WORKER_DB_PASSWORD}"
: "${BIFROST_DB_PASSWORD:?set BIFROST_DB_PASSWORD}"

esc_sql() { printf '%s' "$1" | sed "s/'/''/g"; }
API_PW="$(esc_sql "$API_DB_PASSWORD")"
WORKER_PW="$(esc_sql "$WORKER_DB_PASSWORD")"
BIFROST_PW="$(esc_sql "$BIFROST_DB_PASSWORD")"

psql -h "$PGHOST" -p "$PGPORT" -U "$PGADMIN_USER" -d "$PGDATABASE" -v ON_ERROR_STOP=1 <<SQL
CREATE SCHEMA IF NOT EXISTS gratia;
CREATE SCHEMA IF NOT EXISTS gratia_metrics;
CREATE SCHEMA IF NOT EXISTS gratia_records;
CREATE SCHEMA IF NOT EXISTS bifrost;

REVOKE CREATE ON SCHEMA public FROM PUBLIC;

DO \$\$
DECLARE
  r text;
BEGIN
  FOREACH r IN ARRAY ARRAY['${API_DB_USER}', '${WORKER_DB_USER}', '${BIFROST_DB_USER}'] LOOP
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = r) THEN
      EXECUTE format('CREATE ROLE %I WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT', r);
    END IF;
  END LOOP;
END \$\$;

ALTER ROLE "${API_DB_USER}" WITH PASSWORD '${API_PW}';
ALTER ROLE "${WORKER_DB_USER}" WITH PASSWORD '${WORKER_PW}';
ALTER ROLE "${BIFROST_DB_USER}" WITH PASSWORD '${BIFROST_PW}';

GRANT CONNECT ON DATABASE "${PGDATABASE}" TO "${API_DB_USER}", "${WORKER_DB_USER}", "${BIFROST_DB_USER}";

-- API and Worker: runtime DML on gratia schemas only (no DDL, no superuser).
GRANT USAGE ON SCHEMA gratia, gratia_metrics, gratia_records, public TO "${API_DB_USER}", "${WORKER_DB_USER}";
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA gratia, gratia_metrics, gratia_records TO "${API_DB_USER}", "${WORKER_DB_USER}";
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA gratia, gratia_metrics, gratia_records TO "${API_DB_USER}", "${WORKER_DB_USER}";

ALTER DEFAULT PRIVILEGES FOR ROLE "${PGADMIN_USER}" IN SCHEMA gratia, gratia_metrics, gratia_records
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO "${API_DB_USER}", "${WORKER_DB_USER}";
ALTER DEFAULT PRIVILEGES FOR ROLE "${PGADMIN_USER}" IN SCHEMA gratia, gratia_metrics, gratia_records
  GRANT USAGE, SELECT ON SEQUENCES TO "${API_DB_USER}", "${WORKER_DB_USER}";

-- Defense-in-depth on append-only audit log (triggers also enforce immutability).
DO \$\$
BEGIN
  IF to_regclass('gratia.audit_events') IS NOT NULL THEN
    EXECUTE format('REVOKE UPDATE, DELETE, TRUNCATE ON gratia.audit_events FROM %I, %I', '${API_DB_USER}', '${WORKER_DB_USER}');
  END IF;
END \$\$;

-- Bifrost: isolated to bifrost and public (legacy config_store tables); no access to gratia schemas.
REVOKE ALL ON SCHEMA gratia, gratia_metrics, gratia_records FROM "${BIFROST_DB_USER}";
GRANT USAGE, CREATE ON SCHEMA bifrost, public TO "${BIFROST_DB_USER}";
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA bifrost, public TO "${BIFROST_DB_USER}";
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA bifrost, public TO "${BIFROST_DB_USER}";
ALTER DEFAULT PRIVILEGES FOR ROLE "${PGADMIN_USER}" IN SCHEMA bifrost, public
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO "${BIFROST_DB_USER}";
ALTER DEFAULT PRIVILEGES FOR ROLE "${PGADMIN_USER}" IN SCHEMA bifrost, public
  GRANT USAGE, SELECT ON SEQUENCES TO "${BIFROST_DB_USER}";
-- Migration history and its sequence belong only to the migration owner.
DO \$\$
DECLARE
  seq text;
BEGIN
  IF to_regclass('public.goose_db_version') IS NOT NULL THEN
    EXECUTE format('REVOKE ALL ON TABLE public.goose_db_version FROM %I', '${BIFROST_DB_USER}');
    seq := pg_get_serial_sequence('public.goose_db_version', 'id');
    IF seq IS NOT NULL THEN
      EXECUTE format('REVOKE ALL ON SEQUENCE %s FROM %I', seq, '${BIFROST_DB_USER}');
    END IF;
  END IF;
END \$\$;
SQL

echo "[bootstrap-roles] roles configured: ${API_DB_USER}, ${WORKER_DB_USER}, ${BIFROST_DB_USER}"
