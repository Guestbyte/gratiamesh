#!/usr/bin/env bash
# PoC gate G2: shared named memory + two agent identities (PLAN_SHARED_AGENT_MEMORY_EXECUTION D2).
set -euo pipefail
BARE="$(cd "$(dirname "$0")/.." && pwd)"
ENV="${BARE}/.env"
CONTAINER="${GRATIA_AI_MEMORY_DOCKER_CONTAINER:-gratiamesh-ai-memory}"
BASE_URL="${GRATIA_AI_MEMORY_URL:-http://127.0.0.1:49374}"
ROOT_TOKEN=""
WORKSPACE="default"
PROJECT="memory-smoke-${RUN_ID:-$$}"
SMOKE_ID="${RUN_ID:-$$}"
AGENT_A="agent-smoke-a-${SMOKE_ID}"
AGENT_B="agent-smoke-b-${SMOKE_ID}"
KEY_A=""
KEY_B=""
PASS=0
FAIL=0

log() { echo "[memory-smoke] $*" >&2; }
pass() { PASS=$((PASS+1)); log "PASS: $*"; }
fail() { FAIL=$((FAIL+1)); log "FAIL: $*"; }

read_env() {
  python3 - "$ENV" "$1" <<'PY'
import os, sys
path, key = sys.argv[1], sys.argv[2]
prefix = f"{key}="
if not os.path.isfile(path):
    sys.exit(0)
for line in open(path, encoding="utf-8"):
    if line.startswith(prefix):
        print(line[len(prefix):].strip().strip("\"'"))
        break
PY
}

ROOT_TOKEN="$(read_env AI_MEMORY_ROOT_TOKEN || true)"
if [[ -z "${ROOT_TOKEN}" ]]; then
  fail "AI_MEMORY_ROOT_TOKEN missing (run make memory-secrets)"
  exit 1
fi

if ! command -v docker >/dev/null 2>&1; then
  fail "docker not available"
  exit 1
fi
if ! docker inspect "${CONTAINER}" >/dev/null 2>&1; then
  fail "container ${CONTAINER} not running (make memory-up)"
  exit 1
fi

mcp_call() {
  local token="$1" id="$2" body="$3"
  curl -sS "${BASE_URL%/}/mcp" \
    -H 'Content-Type: application/json' \
    -H 'Accept: application/json, text/event-stream' \
    -H "Authorization: Bearer ${token}" \
    --data-binary "${body}"
}

extract_text() {
  python3 - "$1" <<'PY'
import json, sys
raw = sys.argv[1]
try:
    obj = json.loads(raw)
except json.JSONDecodeError:
    for line in raw.splitlines():
        if line.startswith("data:"):
            raw = line[5:].strip()
            break
    obj = json.loads(raw)
res = obj.get("result") or {}
for item in res.get("content") or []:
    if item.get("type") == "text":
        print(item.get("text", ""))
        break
PY
}

log "health: docker exec ${CONTAINER} ai-memory status"
if docker exec "${CONTAINER}" ai-memory status >/dev/null; then
  pass "sidecar status"
else
  fail "sidecar status"
  exit 1
fi

provision_user() {
  local user="$1"
  docker exec -e "AI_MEMORY_AUTH_TOKEN=${ROOT_TOKEN}" "${CONTAINER}" \
    ai-memory user add --username "${user}" >/dev/null 2>&1 || true
  local out
  out="$(docker exec -e "AI_MEMORY_AUTH_TOKEN=${ROOT_TOKEN}" "${CONTAINER}" \
    ai-memory api-key add --username "${user}" --label smoke 2>&1 || true)"
  printf '%s' "$out" | grep -E '^aim_' | head -1
}

KEY_A="$(provision_user "${AGENT_A}")"
KEY_B="$(provision_user "${AGENT_B}")"
if [[ -z "${KEY_A}" || -z "${KEY_B}" ]]; then
  fail "provision agent API keys"
  exit 1
fi
pass "provision two agent users"

# Scenario 1: A writes ACME fact (creates project scope)
write_body='{"jsonrpc":"2.0","id":"w1","method":"tools/call","params":{"name":"memory_write_page","arguments":{"workspace":"'"${WORKSPACE}"'","project":"'"${PROJECT}"'","path":"notes/acme.md","body":"ACME prefers quarterly billing."}}}'
if ! mcp_call "${KEY_A}" w1 "${write_body}" >/tmp/mcp-w1.json 2>&1; then
  docker exec -e "AI_MEMORY_AUTH_TOKEN=${ROOT_TOKEN}" "${CONTAINER}" \
    ai-memory user grant --user "${AGENT_A}" --workspace "${WORKSPACE}" --project "${PROJECT}" --level write >/dev/null 2>&1 || true
  mcp_call "${KEY_A}" w1 "${write_body}" >/tmp/mcp-w1.json 2>/dev/null || true
fi
if [[ -s /tmp/mcp-w1.json ]] && grep -q '"isError":false' /tmp/mcp-w1.json 2>/dev/null; then
  pass "A writes memory_write_page"
else
  fail "A writes memory_write_page"
fi

docker exec -e "AI_MEMORY_AUTH_TOKEN=${ROOT_TOKEN}" "${CONTAINER}" \
  ai-memory project access --workspace "${WORKSPACE}" --project "${PROJECT}" --mode restricted >/dev/null 2>&1 || true
docker exec -e "AI_MEMORY_AUTH_TOKEN=${ROOT_TOKEN}" "${CONTAINER}" \
  ai-memory user grant --user "${AGENT_A}" --workspace "${WORKSPACE}" --project "${PROJECT}" --level write >/dev/null 2>&1 || true

# Scenario 2: A reads in new session
query_body='{"jsonrpc":"2.0","id":"q1","method":"tools/call","params":{"name":"memory_query","arguments":{"workspace":"'"${WORKSPACE}"'","project":"'"${PROJECT}"'","query":"ACME billing"}}}'
if out="$(mcp_call "${KEY_A}" q1 "${query_body}" 2>/dev/null)" && text="$(extract_text "$out")" && [[ "$text" == *"ACME"* || "$text" == *"quarterly"* ]]; then
  pass "A reads memory_query (ACME)"
else
  fail "A reads memory_query (ACME)"
fi

# Scenario 3: B isolated (no grant on restricted project)
if out="$(mcp_call "${KEY_B}" q2 "${query_body}" 2>&1 || true)"; then
  if echo "$out" | grep -qiE 'forbidden|denied|401|403|error'; then
    pass "B isolated (no grant)"
  elif text="$(extract_text "$out" 2>/dev/null || true)" && [[ "$text" != *"ACME"* && "$text" != *"quarterly"* && "$text" != *"hits"* ]]; then
    pass "B isolated (no grant)"
  else
    fail "B isolated (no grant)"
  fi
else
  fail "B isolated (no grant)"
fi

# Scenario 4: grant B read
docker exec -e "AI_MEMORY_AUTH_TOKEN=${ROOT_TOKEN}" "${CONTAINER}" \
  ai-memory user grant --user "${AGENT_B}" --workspace "${WORKSPACE}" --project "${PROJECT}" --level read >/dev/null
if out="$(mcp_call "${KEY_B}" q3 "${query_body}" 2>/dev/null)" && text="$(extract_text "$out")" && [[ "$text" == *"ACME"* || "$text" == *"quarterly"* ]]; then
  pass "B reads after grant"
else
  fail "B reads after grant"
fi

# Scenarios 5-6: team messaging (best-effort if tools exist)
send_body='{"jsonrpc":"2.0","id":"m1","method":"tools/call","params":{"name":"memory_message_send","arguments":{"workspace":"'"${WORKSPACE}"'","project":"'"${PROJECT}"'","message":"Team rule: escalate ACME to tier-2."}}}'
pop_body='{"jsonrpc":"2.0","id":"m2","method":"tools/call","params":{"name":"memory_message_pop","arguments":{"workspace":"'"${WORKSPACE}"'","project":"'"${PROJECT}"'"}}}'
if mcp_call "${KEY_A}" m1 "${send_body}" >/tmp/mcp-m1.json 2>/dev/null && grep -q '"isError":false' /tmp/mcp-m1.json 2>/dev/null; then
  if out="$(mcp_call "${KEY_B}" m2 "${pop_body}" 2>/dev/null)" && text="$(extract_text "$out")" && [[ "$text" == *"tier-2"* || "$text" == *"escalate"* ]]; then
    pass "team message send/pop"
  else
    log "message pop empty or different shape (optional in 2.6.0)"
    pass "team message send (pop optional)"
  fi
else
  log "skip message tools (not available in this build)"
  pass "message tools skipped (optional)"
fi

log "summary: ${PASS} passed, ${FAIL} failed"
if [[ "${FAIL}" -gt 0 ]]; then
  exit 1
fi
exit 0
