#!/usr/bin/env bash
# Start api + worker host processes for bare-dev (deps must already be up).
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../../.." && pwd)"
BARE="$ROOT/deploy/bare"
BIN="$ROOT/bin/gratia"
PIDDIR="$BARE/run"
ARCH="amd64"
case "$(uname -m)" in
  aarch64|arm64) ARCH=arm64 ;;
esac
LOGDIR="$BARE/logs"
ENV_FILE="${BARE_ENV_FILE:-$BARE/.env}"

mkdir -p "$PIDDIR" "$LOGDIR"

if [[ ! -f "$ENV_FILE" ]]; then
  echo "ERROR: missing $ENV_FILE — run: make bare-env" >&2
  exit 1
fi

set -a
# shellcheck source=/dev/null
source "$ENV_FILE"
if [[ -f "$ROOT/.env" ]]; then
  # shellcheck source=/dev/null
  source "$ROOT/.env"
fi
set +a

: "${JWT_SECRET:?JWT_SECRET required}"
: "${DATABASE_URL:?DATABASE_URL required}"
: "${BIFROST_BASE_URL:?BIFROST_BASE_URL required}"

bin_for_role() {
  local role="$1"
  local custom=""
  if [[ "$role" == api ]]; then
    custom="${GRATIA_API_BIN:-}"
  else
    custom="${GRATIA_WORKER_BIN:-}"
  fi
  if [[ -n "$custom" && -x "$custom" ]]; then
    echo "$custom"
    return
  fi
  local rel="$ROOT/bin/gratia-${role}-linux-${ARCH}"
  if [[ "${BARE_USE_RELEASE_BINARIES:-0}" == 1 ]]; then
    if [[ ! -x "$rel" ]]; then
      echo "ERROR: missing $rel — run: GOARCHES=$ARCH make build-binaries" >&2
      exit 1
    fi
    echo "$rel"
    return
  fi
  if [[ -x "$rel" ]]; then
    echo "$rel"
    return
  fi
  if [[ ! -x "$BIN" ]]; then
    echo "[bare-run] building bin/gratia…"
    make -C "$ROOT" build
  fi
  echo "$BIN"
}

stop_port_listener() {
  local port="${1:-8080}"
  if ! command -v ss >/dev/null 2>&1; then
    return 0
  fi
  local pid
  pid="$(ss -tlnp "sport = :$port" 2>/dev/null | sed -n 's/.*pid=\([0-9]*\).*/\1/p' | head -1)"
  if [[ -n "${pid:-}" ]] && kill -0 "$pid" 2>/dev/null; then
    echo "[bare-run] stopping orphan listener on :$port pid=$pid"
    kill "$pid" 2>/dev/null || true
    sleep 0.3
    kill -9 "$pid" 2>/dev/null || true
  fi
}

stop_one() {
  local name="$1"
  local pidfile="$PIDDIR/$name.pid"
  if [[ -f "$pidfile" ]]; then
    local pid
    pid="$(cat "$pidfile" 2>/dev/null || true)"
    if [[ -n "${pid:-}" ]] && kill -0 "$pid" 2>/dev/null; then
      echo "[bare-run] stopping $name pid=$pid"
      kill "$pid" 2>/dev/null || true
      sleep 0.3
      kill -9 "$pid" 2>/dev/null || true
    fi
    rm -f "$pidfile"
  fi
}

start_one() {
  local role="$1"
  local logfile="$LOGDIR/$role.log"
  local pidfile="$PIDDIR/$role.pid"
  local exe
  exe="$(bin_for_role "$role")"
  stop_one "$role"
  if [[ "$role" == "api" ]]; then
    stop_port_listener "${PORT:-8080}"
  fi
  if [[ "$role" == "worker" ]]; then
    stop_port_listener "${METRICS_PORT:-9091}"
    stop_port_listener "${GRPC_PORT:-8081}"
  fi
  echo "[bare-run] starting GRATIA_ROLE=$role ($exe) → $logfile"

  # Own session so IDE/agent shell teardown does not reap the process.
  setsid bash -c "
    cd \"$ROOT/gratia-backend\"
    export GRATIA_ROLE=\"$role\"
    export GRATIA_COOKIE_SECURE=\"${GRATIA_COOKIE_SECURE:-}\"
    export TIKA_BASE_URL=\"${TIKA_BASE_URL:-}\"
    export JWT_SECRET=\"$JWT_SECRET\"
    export DATABASE_URL=\"$DATABASE_URL\"
    export BIFROST_BASE_URL=\"$BIFROST_BASE_URL\"
    export BIFROST_ENCRYPTION_KEY=\"${BIFROST_ENCRYPTION_KEY:-changeme}\"
    export S3_ENDPOINT=\"${S3_ENDPOINT:-}\"
    export S3_ACCESS_KEY=\"${S3_ACCESS_KEY:-}\"
    export S3_SECRET_KEY=\"${S3_SECRET_KEY:-}\"
    export S3_BUCKET=\"${S3_BUCKET:-}\"
    export S3_REGION=\"${S3_REGION:-}\"
    export S3_FORCE_PATH_STYLE=\"${S3_FORCE_PATH_STYLE:-true}\"
    export PORT=\"${PORT:-8080}\"
    export OPENROUTER_API_KEY=\"${OPENROUTER_API_KEY:-}\"
    export OPENAI_API_KEY=\"${OPENAI_API_KEY:-}\"
    export ANTHROPIC_API_KEY=\"${ANTHROPIC_API_KEY:-}\"
    export GOOGLE_API_KEY=\"${GOOGLE_API_KEY:-}\"
    if [[ \"$role\" == \"worker\" ]]; then
      export METRICS_PORT=\"${METRICS_PORT:-9091}\"
    fi
    nohup \"$exe\" >>\"$logfile\" 2>&1 &
    echo \$! > \"$pidfile\"
  "
  sleep 0.3
  echo "[bare-run] $role pid=$(cat "$pidfile" 2>/dev/null || echo '?')"
}

cmd="${1:-start}"
case "$cmd" in
  start)
    start_one api
    start_one worker
    ;;
  stop)
    stop_one api
    stop_one worker
    ;;
  restart)
    stop_one api
    stop_one worker
    start_one api
    start_one worker
    ;;
  status)
    for role in api worker; do
      pidfile="$PIDDIR/$role.pid"
      if [[ -f "$pidfile" ]] && kill -0 "$(cat "$pidfile")" 2>/dev/null; then
        echo "$role: running pid=$(cat "$pidfile")"
      else
        echo "$role: stopped"
      fi
    done
    ;;
  *)
    echo "usage: $0 {start|stop|restart|status}" >&2
    exit 2
    ;;
esac
