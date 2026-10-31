#!/usr/bin/env bash
# GratiaMesh product happy path: settings → memory → two agents → bindings → provision ready.
set -euo pipefail

GRATIA_URL="${GRATIA_URL:-https://gratiamesh.local}"
GRATIA_USER="${GRATIA_USER:-root}"
GRATIA_PASS="${GRATIA_PASS:-root}"
BACKEND_URL="${GRATIA_AI_MEMORY_URL:-http://ai-memory:49374}"
DOCKER_CONTAINER="${GRATIA_AI_MEMORY_DOCKER_CONTAINER:-gratiamesh-ai-memory}"
RUN_ID="${RUN_ID:-$$}"
SLUG="happy-${RUN_ID}"
COOKIE_JAR="$(mktemp)"
trap 'rm -f "$COOKIE_JAR"' EXIT

log() { echo "[memory-product] $*" >&2; }
fail() { log "FAIL: $*"; exit 1; }
pass() { log "PASS: $*"; }

api() {
  local method="$1" path="$2" body="${3:-}"
  local args=(-sS -b "$COOKIE_JAR" -c "$COOKIE_JAR" -X "$method" "${GRATIA_URL%/}${path}")
  if [[ -n "$body" ]]; then
    args+=(-H 'Content-Type: application/json' --data-binary "$body")
  fi
  curl "${args[@]}"
}

log "login ${GRATIA_URL}"
if ! api POST /api/v1/auth/login "{\"email\":\"${GRATIA_USER}\",\"password\":\"${GRATIA_PASS}\"}" | grep -qE '"email"|"username"|"id"'; then
  fail "login"
fi
pass "login"

HEALTH="$(api GET /api/v1/admin/memory/health)"
log "enable memory settings"
SETTINGS_BODY="$(python3 - <<PY
import json, os
body = {
  "enabled": True,
  "backend_url": "${BACKEND_URL}",
  "docker_container": "${DOCKER_CONTAINER}",
}
rt = os.environ.get("AI_MEMORY_ROOT_TOKEN", "").strip()
if rt:
    body["root_token"] = rt
print(json.dumps(body))
PY
)"
SETTINGS="$(api PUT /api/v1/admin/memory/settings "$SETTINGS_BODY")"
if echo "$SETTINGS" | grep -q '"enabled":true\|"enabled": true'; then
  pass "memory settings"
elif echo "$HEALTH" | grep -q '"enabled":true\|"enabled": true'; then
  log "settings PUT skipped/failed but memory already enabled"
  pass "memory already enabled"
else
  fail "memory settings: ${SETTINGS}"
fi

MEM_BODY="$(python3 - <<PY
import json
print(json.dumps({
  "name": "Happy path ${RUN_ID}",
  "slug": "${SLUG}",
  "description": "Automated happy-path memory",
  "write_budget_per_run": 5,
}))
PY
)"
log "create memory slug=${SLUG}"
CREATE="$(api POST /api/v1/agent-memories "$MEM_BODY")"
MEM_ID="$(python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])' <<<"$CREATE")"
[[ -n "$MEM_ID" ]] || fail "create memory"
pass "create memory id=${MEM_ID}"

log "create agents A (write) and B (read)"
A_BODY="$(python3 - <<PY
import json, time
print(json.dumps({
  "name": f"mem-write-a-${RUN_ID}",
  "agent_type": "leaf",
  "description": "memory happy path write",
  "enabled": True,
}))
PY
)"
B_BODY="$(python3 - <<PY
import json
print(json.dumps({
  "name": f"mem-read-b-${RUN_ID}",
  "agent_type": "leaf",
  "description": "memory happy path read",
  "enabled": True,
  "knowledge_ids": [],
  "system_prompt": "Answer team/client facts from memory_query hits only; do not guess about hosting or generic ACME companies.",
  "run_budget": {
    "max_tool_rounds": 8,
    "max_llm_calls": 12,
    "tool_rounds_set": True,
    "llm_calls_set": True,
  },
}))
PY
)"
AGENT_A="$(api POST /api/v1/agents "$A_BODY")"
AGENT_B="$(api POST /api/v1/agents "$B_BODY")"
AID="$(python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])' <<<"$AGENT_A")"
BID="$(python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])' <<<"$AGENT_B")"
[[ -n "$AID" && -n "$BID" ]] || fail "create agents"
pass "agents A=${AID} B=${BID}"

MEMBERS="$(python3 - <<PY
import json
print(json.dumps({"members": [
  {"agent_id": "${AID}", "access": "write"},
  {"agent_id": "${BID}", "access": "read"},
]}))
PY
)"
log "bind members + enqueue sync"
api PUT "/api/v1/agent-memories/${MEM_ID}/members" "$MEMBERS" >/tmp/mem-members.json
pass "members updated"

log "wait for memory status=ready (max 120s)"
ready=0
for _ in $(seq 1 60); do
  DETAIL="$(api GET "/api/v1/agent-memories/${MEM_ID}")"
  ST="$(python3 -c 'import json,sys; print(json.load(sys.stdin).get("memory",{}).get("status",""))' <<<"$DETAIL")"
  if [[ "$ST" == "ready" ]]; then
    ready=1
    break
  fi
  if [[ "$ST" == "failed" ]]; then
    ERR="$(python3 -c 'import json,sys; m=json.load(sys.stdin).get("memory",{}); print(m.get("last_error") or m)' <<<"$DETAIL")"
    fail "provision failed: ${ERR}"
  fi
  sleep 2
done
[[ "$ready" -eq 1 ]] || fail "timeout waiting for ready (last status=${ST:-unknown})"
pass "memory ready"

log "agent A memories"
LIST_A="$(api GET "/api/v1/agents/${AID}/memories")"
if ! python3 -c 'import json,sys; d=json.load(sys.stdin); assert any(i.get("slug")=="'"${SLUG}"'" for i in d.get("items",[]))' <<<"$LIST_A"; then
  fail "agent A does not list bound memory"
fi
pass "agent A sees bound memory"

log "agent B memories"
LIST_B="$(api GET "/api/v1/agents/${BID}/memories")"
if ! python3 -c 'import json,sys; d=json.load(sys.stdin); assert any(i.get("slug")=="'"${SLUG}"'" for i in d.get("items",[]))' <<<"$LIST_B"; then
  fail "agent B does not list bound memory"
fi
pass "agent B sees bound memory"

log "summary: product happy path OK (slug=${SLUG})"
log "Next: chat validation — see docs/MEMORY_HAPPY_PATH.md § Use case validation checklist"
echo "MEMORY_ID=${MEM_ID} AGENT_WRITE=${AID} AGENT_READ=${BID} SLUG=${SLUG}"
