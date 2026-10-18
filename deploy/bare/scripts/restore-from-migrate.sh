#!/usr/bin/env bash
# Restore .bare-migrate snapshot into bare Postgres (wipe volume schemas first).
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../../.." && pwd)"
MIGRATE_DIR="${MIGRATE_DIR:-$ROOT/.bare-migrate}"
CONTAINER="${POSTGRES_CONTAINER:-gratiamesh-postgres}"

if ! docker ps --format '{{.Names}}' | grep -qx "$CONTAINER"; then
  echo "ERROR: container $CONTAINER not running (make bare-deps-up first)" >&2
  exit 1
fi

echo "[bare-restore] wiping database gratiamesh (recreate empty DB)…"
docker exec -i "$CONTAINER" psql -U gratiamesh -d postgres -v ON_ERROR_STOP=1 <<'SQL'
SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = 'gratiamesh' AND pid <> pg_backend_pid();
DROP DATABASE IF EXISTS gratiamesh;
CREATE DATABASE gratiamesh OWNER gratiamesh;
SQL

# Re-apply extensions/schemas for empty DB (init scripts only run on first volume)
docker exec -i "$CONTAINER" psql -U gratiamesh -d gratiamesh -v ON_ERROR_STOP=1 <<'SQL'
CREATE EXTENSION IF NOT EXISTS vector;
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS pg_stat_statements;
CREATE EXTENSION IF NOT EXISTS pgcrypto;
CREATE SCHEMA IF NOT EXISTS gratia;
CREATE SCHEMA IF NOT EXISTS bifrost;
CREATE SCHEMA IF NOT EXISTS gratia_metrics;
SQL

if [[ -f "$MIGRATE_DIR/gratiamesh.dump" ]]; then
  echo "[bare-restore] pg_restore custom dump…"
  docker cp "$MIGRATE_DIR/gratiamesh.dump" "$CONTAINER:/tmp/gratiamesh.dump"
  # --no-owner: dump may reference roles from k3s that don't exist here
  docker exec -i "$CONTAINER" pg_restore -U gratiamesh -d gratiamesh --no-owner --role=gratiamesh \
    /tmp/gratiamesh.dump || true
  echo "[bare-restore] pg_restore finished (some NOTICE/ERROR on extensions OK)"
elif [[ -f "$MIGRATE_DIR/gratiamesh.sql.gz" ]]; then
  echo "[bare-restore] loading SQL gzip…"
  gunzip -c "$MIGRATE_DIR/gratiamesh.sql.gz" | docker exec -i "$CONTAINER" psql -U gratiamesh -d gratiamesh -v ON_ERROR_STOP=0
else
  echo "ERROR: no dump in $MIGRATE_DIR" >&2
  exit 1
fi

echo "[bare-restore] counts:"
docker exec -i "$CONTAINER" psql -U gratiamesh -d gratiamesh -c \
  "SELECT (SELECT count(*) FROM gratia.agents) AS agents, (SELECT count(*) FROM gratia.tools) AS tools, (SELECT count(*) FROM gratia.users) AS users;"

if [[ -f "$MIGRATE_DIR/config-bundle.tar.gz" ]]; then
  echo "[bare-restore] config-bundle at $MIGRATE_DIR/config-bundle.tar.gz (optional after api up)"
fi
