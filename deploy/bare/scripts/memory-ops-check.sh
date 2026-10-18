#!/usr/bin/env bash
# Post-deploy / on-call checklist for shared agent memory (bare/VPS).
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
BARE_ENV="${BARE_ENV:-$ROOT/deploy/bare/.env}"
GRATIA_URL="${GRATIA_URL:-https://gratiamesh.local}"

if [[ -f "$BARE_ENV" ]]; then
  # shellcheck disable=SC1090
  source "$BARE_ENV"
fi

fail=0
ok() { echo "[memory-ops] OK  $*"; }
warn() { echo "[memory-ops] WARN $*"; }
bad() { echo "[memory-ops] FAIL $*"; fail=1; }

echo "[memory-ops] URL=$GRATIA_URL"

if curl -fsSk "${GRATIA_URL}/health" >/dev/null 2>&1; then
  ok "API /health"
else
  bad "API /health unreachable"
fi

if command -v docker >/dev/null 2>&1; then
  c="${GRATIA_AI_MEMORY_DOCKER_CONTAINER:-gratiamesh-ai-memory}"
  if docker ps --format '{{.Names}}' | grep -qx "$c"; then
    ok "sidecar container $c running"
  else
    bad "sidecar container $c not running (make memory-up)"
  fi
else
  warn "docker not in PATH — skip container check"
fi

if [[ -z "${AI_MEMORY_ROOT_TOKEN:-}" ]]; then
  bad "AI_MEMORY_ROOT_TOKEN unset (worker cannot provision)"
else
  ok "AI_MEMORY_ROOT_TOKEN set"
fi

if [[ -n "${GRATIA_AI_MEMORY_URL:-}" ]]; then
  if curl -fsS --max-time 3 "${GRATIA_AI_MEMORY_URL%/}/health" >/dev/null 2>&1; then
    ok "sidecar HTTP ${GRATIA_AI_MEMORY_URL}"
  else
    warn "sidecar HTTP health failed at ${GRATIA_AI_MEMORY_URL} (may be normal if /health differs)"
  fi
fi

for port in 8080 8081; do
  if command -v ss >/dev/null 2>&1; then
    if ss -ltn 2>/dev/null | grep -q ":${port} "; then
      ok "listener :${port}"
    else
      warn "no listener on :${port} (api/worker may be down)"
    fi
  fi
done

if [[ -x "$ROOT/deploy/bare/scripts/memory-smoke.sh" ]] && [[ -n "${AI_MEMORY_ROOT_TOKEN:-}" ]]; then
  if GRATIA_AI_MEMORY_DOCKER_CONTAINER="${GRATIA_AI_MEMORY_DOCKER_CONTAINER:-gratiamesh-ai-memory}" \
    "$ROOT/deploy/bare/scripts/memory-smoke.sh" >/dev/null 2>&1; then
    ok "memory-smoke"
  else
    bad "memory-smoke failed"
  fi
fi

if [[ $fail -ne 0 ]]; then
  echo "[memory-ops] See docs/MEMORY_HAPPY_PATH.md (symptom table) and Operate → Jobs → AgentMemorySyncJob"
  exit 1
fi
echo "[memory-ops] all checks passed"
exit 0
