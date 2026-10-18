#!/usr/bin/env bash
set -euo pipefail
BARE="$(cd "$(dirname "$0")/.." && pwd)"
PIDFILE="$BARE/run/caddy-public.pid"
if [[ -f "$PIDFILE" ]]; then
  pid="$(cat "$PIDFILE" 2>/dev/null || true)"
  if [[ -n "${pid:-}" ]] && kill -0 "$pid" 2>/dev/null; then
    kill "$pid" 2>/dev/null || true
    sleep 0.5
    kill -9 "$pid" 2>/dev/null || true
  fi
  rm -f "$PIDFILE"
fi
echo "[caddy-public] stopped"
