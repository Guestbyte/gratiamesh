#!/bin/sh
# One container, two processes of the worker image: HTTP api + job runner.
# Postgres and object storage stay outside this process. SIGTERM stops both.
set -eu

api_pid=""
worker_pid=""

stop_children() {
  if [ -n "$api_pid" ]; then
    kill -TERM "$api_pid" 2>/dev/null || true
  fi
  if [ -n "$worker_pid" ]; then
    kill -TERM "$worker_pid" 2>/dev/null || true
  fi
  wait 2>/dev/null || true
}

trap 'stop_children; exit 0' TERM INT

GOMEMLIMIT="${GOMEMLIMIT_API:-400MiB}" GRATIA_ROLE=api PORT="${PORT:-8080}" /usr/bin/gratia &
api_pid=$!

GOMEMLIMIT="${GOMEMLIMIT_WORKER:-520MiB}" GRATIA_ROLE=worker METRICS_PORT="${METRICS_PORT:-9091}" /usr/bin/gratia &
worker_pid=$!

while kill -0 "$api_pid" 2>/dev/null && kill -0 "$worker_pid" 2>/dev/null; do
  sleep 2
done

stop_children
exit 1
