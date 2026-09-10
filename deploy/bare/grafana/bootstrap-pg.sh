#!/bin/bash
# Ensure Grafana RO role can read gratia_metrics views (Official PG panels).
set -euo pipefail

PGHOST="${PGHOST:-postgres}"
PGPORT="${PGPORT:-5432}"
PGDATABASE="${PGDATABASE:-gratiamesh}"
PGADMIN_USER="${PGADMIN_USER:-gratiamesh}"
export PGPASSWORD="${PGPASSWORD:-gratiamesh}"
GF_PG_USER="${GF_PG_USER:-gratiamesh_grafana}"
GF_POSTGRES_PASSWORD="${GF_POSTGRES_PASSWORD:-gratiamesh_grafana_dev}"

echo "[grafana-pg] waiting for postgres…"
until psql -h "$PGHOST" -p "$PGPORT" -U "$PGADMIN_USER" -d "$PGDATABASE" -c 'SELECT 1' >/dev/null 2>&1; do
  sleep 2
done

echo "[grafana-pg] waiting for gratia_metrics schema…"
until psql -h "$PGHOST" -p "$PGPORT" -U "$PGADMIN_USER" -d "$PGDATABASE" -tAc \
  "SELECT 1 FROM information_schema.schemata WHERE schema_name='gratia_metrics'" | grep -q 1; do
  sleep 3
done

PASS_ESC=${GF_POSTGRES_PASSWORD//\'/\'\'}
psql -h "$PGHOST" -p "$PGPORT" -U "$PGADMIN_USER" -d "$PGDATABASE" -v ON_ERROR_STOP=1 <<SQL
DO \$\$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = '${GF_PG_USER}') THEN
    EXECUTE format('CREATE ROLE %I WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT', '${GF_PG_USER}');
  END IF;
END \$\$;
ALTER ROLE "${GF_PG_USER}" WITH PASSWORD '${PASS_ESC}';
GRANT USAGE ON SCHEMA gratia_metrics TO "${GF_PG_USER}";
GRANT SELECT ON ALL TABLES IN SCHEMA gratia_metrics TO "${GF_PG_USER}";
ALTER DEFAULT PRIVILEGES IN SCHEMA gratia_metrics GRANT SELECT ON TABLES TO "${GF_PG_USER}";
SQL
echo "[grafana-pg] ok"
