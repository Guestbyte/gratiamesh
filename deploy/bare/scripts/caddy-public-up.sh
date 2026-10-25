#!/usr/bin/env bash
# Caddy with automatic HTTPS for GRATIA_PUBLIC_HOST → api on :8080.
set -euo pipefail

BARE="$(cd "$(dirname "$0")/.." && pwd)"
RUNDIR="$BARE/run"
LOGDIR="$BARE/logs"
ENV_FILE="${BARE_ENV_FILE:-$BARE/.env}"

mkdir -p "$RUNDIR" "$LOGDIR"

if [[ -f "$ENV_FILE" ]]; then
  set -a
  # shellcheck source=/dev/null
  source "$ENV_FILE"
  set +a
fi

: "${GRATIA_PUBLIC_HOST:?set GRATIA_PUBLIC_HOST in deploy/bare/.env}"

if ! command -v caddy >/dev/null 2>&1; then
  echo "ERROR: caddy not in PATH — install: sudo apt install -y caddy" >&2
  exit 1
fi

PIDFILE="$RUNDIR/caddy-public.pid"
if [[ -f "$PIDFILE" ]] && kill -0 "$(cat "$PIDFILE")" 2>/dev/null; then
  echo "[caddy-public] already running pid=$(cat "$PIDFILE")"
  exit 0
fi

export GRATIA_PUBLIC_HOST
export GRATIA_LANDING_ROOT="${GRATIA_LANDING_ROOT:-$HOME/gratiamesh/landing}"
nohup caddy run --config "$BARE/Caddyfile.public" >>"$LOGDIR/caddy-public.log" 2>&1 &
echo $! >"$PIDFILE"
sleep 1
echo "[caddy-public] https://${GRATIA_PUBLIC_HOST} landing=${GRATIA_LANDING_ROOT} → api :8080 (log: $LOGDIR/caddy-public.log)"
