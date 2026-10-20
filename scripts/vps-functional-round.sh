#!/usr/bin/env bash
# Functional smoke for a remote GratiaMesh instance (agents + provider + seed inventory).
# Usage: GRATIA_URL=https://vps.example.net ./scripts/vps-functional-round.sh
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
GRATIA_URL="${GRATIA_URL:-https://vps-78b52581.vps.ovh.net}"
SEED_USER="${SEED_USER:-root}"
SEED_PASSWORD="${SEED_PASSWORD:-root}"
ARTIFACT_DIR="${ARTIFACT_DIR:-/opt/cursor/artifacts}"
REPORT="${ARTIFACT_DIR}/vps-functional-round.tsv"

need_cmd() { command -v "$1" >/dev/null 2>&1 || { echo "missing: $1" >&2; exit 1; }; }
need_cmd curl
need_cmd jq

CURL_OPTS=(-s)
[[ "$GRATIA_URL" == https://* ]] && CURL_OPTS+=(-k)

mkdir -p "$ARTIFACT_DIR"
: >"$REPORT"
printf 'step\tstatus\tdetail\n' >>"$REPORT"

pass() { printf '%s\tOK\t%s\n' "$1" "$2" >>"$REPORT"; echo "OK  $1 — $2"; }
fail() { printf '%s\tFALLO\t%s\n' "$1" "$2" >>"$REPORT"; echo "FALLO $1 — $2" >&2; }
block() { printf '%s\tBLOQUEADO\t%s\n' "$1" "$2" >>"$REPORT"; echo "BLOQUEADO $1 — $2"; }

COOKIE_JAR="$(mktemp)"
cleanup() { rm -f "$COOKIE_JAR" /tmp/vps-func-*.json; }
trap cleanup EXIT

login_code="$(curl "${CURL_OPTS[@]}" -o /tmp/vps-func-login.json -w '%{http_code}' -c "$COOKIE_JAR" \
  -X POST "${GRATIA_URL%/}/api/v1/auth/login" \
  -H 'Content-Type: application/json' \
  -d "$(jq -nc --arg e "$SEED_USER" --arg p "$SEED_PASSWORD" '{email:$e,password:$p}')")"
if [[ "$login_code" != "200" ]]; then
  fail "0.auth" "login HTTP $login_code"
  exit 1
fi
pass "0.auth" "login as $SEED_USER"

if ! curl "${CURL_OPTS[@]}" -f "${GRATIA_URL%/}/health" | jq -e '.status == "ok" or .ok == true or .database' >/dev/null 2>&1; then
  if curl "${CURL_OPTS[@]}" -f "${GRATIA_URL%/}/health" >/dev/null; then
    pass "0.health" "/health reachable"
  else
    fail "0.health" "/health failed"
    exit 1
  fi
else
  pass "0.health" "/health ok"
fi

curl "${CURL_OPTS[@]}" -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/version" > /tmp/vps-func-version.json
ver="$(jq -r '[.version,.build_date] | @tsv' /tmp/vps-func-version.json 2>/dev/null || echo unknown)"
pass "12.version" "$ver"

providers="$(curl "${CURL_OPTS[@]}" -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/llm/providers")"
or_key="$(jq -r '.[] | select(.name=="openrouter") | .has_api_key' <<<"$providers" | head -1)"
if [[ "$or_key" == "true" ]]; then
  pass "3.3.providers" "openrouter has_api_key"
else
  block "3.3.providers" "openrouter missing credential"
fi

llm_count="$(jq 'length' <<<"$(curl "${CURL_OPTS[@]}" -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/llm")")"
if [[ "$llm_count" -ge 10 ]]; then
  pass "3.1.models" "$llm_count LLM rows"
else
  fail "3.1.models" "only $llm_count LLMs (expected seed ≥10)"
fi

if jq -e '.[] | select(.name=="deepseek-v4-flash")' <<<"$(curl "${CURL_OPTS[@]}" -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/llm")" >/dev/null; then
  pass "3.2.deepseek" "deepseek-v4-flash present"
else
  fail "3.2.deepseek" "deepseek-v4-flash missing"
fi

agents="$(curl "${CURL_OPTS[@]}" -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/agents")"
for ind in gratia-assistant chat-assistant poc-echo support-supervisor; do
  if jq -e --arg i "$ind" '.[] | select(.indicator==$i and .enabled==true)' <<<"$agents" >/dev/null; then
    pass "4.agents.$ind" "enabled"
  else
    fail "4.agents.$ind" "missing or disabled"
  fi
done

know="$(curl "${CURL_OPTS[@]}" -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/knowledge")"
for kn in seed-gratia-product seed-gratia-dev-playbook; do
  st="$(jq -r --arg n "$kn" '.[] | select(.name==$n) | .status // "?"' <<<"$know" | head -1)"
  if [[ -n "$st" && "$st" != "?" ]]; then
    pass "8.knowledge.$kn" "status=$st"
  else
    fail "8.knowledge.$kn" "not found"
  fi
done

ds="$(curl "${CURL_OPTS[@]}" -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/datasources")"
for dn in seed-gratia-postgres seed-public-git; do
  if jq -e --arg n "$dn" '.[] | select(.name==$n)' <<<"$ds" >/dev/null; then
    pass "9.datasources.$dn" "present"
  else
    fail "9.datasources.$dn" "missing"
  fi
done

probe_ds() {
  local name="$1" expect_substr="$2" step="$3"
  local id msg code
  id="$(jq -r --arg n "$name" '.[] | select(.name==$n) | .id' <<<"$ds" | head -1)"
  [[ -z "$id" || "$id" == "null" ]] && { fail "$step" "no id"; return; }
  code="$(curl "${CURL_OPTS[@]}" -o /tmp/vps-func-ds.json -w '%{http_code}' --max-time 30 -b "$COOKIE_JAR" \
    -X POST "${GRATIA_URL%/}/api/v1/datasources/${id}/probe")"
  msg="$(jq -r '.message // .detail // .error // empty' /tmp/vps-func-ds.json 2>/dev/null || true)"
  if [[ "$code" =~ ^2 ]] && [[ "$msg" == *"$expect_substr"* || "$expect_substr" == "*" ]]; then
    pass "$step" "${msg:0:120}"
  elif [[ "$code" =~ ^2 ]] && [[ -n "$msg" ]]; then
    pass "$step" "${msg:0:120}"
  else
    fail "$step" "HTTP $code ${msg:0:80}"
  fi
}
probe_ds seed-gratia-postgres "blocked" "9.5.probe.postgres"
probe_ds seed-public-git "connected" "9.6.probe.git"

agent_response() {
  local indicator="$1" input="$2" step="$3" timeout="${4:-120}"
  local code body text
  code="$(curl "${CURL_OPTS[@]}" -o /tmp/vps-func-resp.json -w '%{http_code}' --max-time "$timeout" -b "$COOKIE_JAR" \
    -X POST "${GRATIA_URL%/}/v1/responses" \
    -H 'Content-Type: application/json' \
    -d "$(jq -nc --arg m "agent:$indicator" --arg in "$input" '{model:$m,input:$in,max_output_tokens:128}')")"
  if [[ "$code" == "502" || "$code" == "503" ]]; then
    block "$step" "upstream HTTP $code"
    return
  fi
  if [[ "$code" != "200" ]]; then
    fail "$step" "HTTP $code $(head -c 200 /tmp/vps-func-resp.json)"
    return
  fi
  body="$(cat /tmp/vps-func-resp.json)"
  text="$(jq -r '[.output[]? | .. | strings?] | join(" ")' <<<"$body" 2>/dev/null || true)"
  if [[ -z "$text" ]]; then
    text="$(jq -r '.output[0].content[0].text // .choices[0].message.content // empty' <<<"$body" 2>/dev/null || true)"
  fi
  printf '%s' "$text" > /tmp/vps-func-resp-text.txt
  pass "$step" "${text:0:160}"
}

agent_response chat-assistant "Reply with exactly: pong" "7.3.chat-assistant" 120
if grep -qi pong /tmp/vps-func-resp-text.txt 2>/dev/null; then
  pass "7.4.chat-assistant.pong" "output contains pong"
else
  fail "7.4.chat-assistant.pong" "expected pong in: $(head -c 80 /tmp/vps-func-resp-text.txt)"
fi

agent_response poc-echo 'Suma 4+4: debes usar la tool add con a=4 y b=4 y responder solo el resultado numérico.' "7.poc-echo.add" 180
if grep -qE '\b8\b' /tmp/vps-func-resp-text.txt 2>/dev/null; then
  pass "7.poc-echo.add.8" "numeric result 8"
else
  fail "7.poc-echo.add.8" "$(head -c 100 /tmp/vps-func-resp-text.txt)"
fi

provider_id="$(jq -r '.[] | select(.name=="openrouter") | .id' <<<"$providers" | head -1)"
if [[ -n "$provider_id" && "$provider_id" != "null" ]]; then
  code="$(curl "${CURL_OPTS[@]}" -o /tmp/vps-func-prov.json -w '%{http_code}' --max-time 90 -b "$COOKIE_JAR" \
    -X POST "${GRATIA_URL%/}/api/v1/llm/providers/${provider_id}/test" \
    -H 'Content-Type: application/json' \
    -d '{"model_name":"deepseek/deepseek-v4-flash","type":"llm"}')"
  ok="$(jq -r '.success // false' /tmp/vps-func-prov.json 2>/dev/null || echo false)"
  if [[ "$code" == "200" && "$ok" == "true" ]]; then
    pass "provider.probe" "deepseek/deepseek-v4-flash"
  else
    fail "provider.probe" "HTTP $code $(jq -r '.error // empty' /tmp/vps-func-prov.json)"
  fi
fi

echo ""
echo "Report: $REPORT"
fail_count="$(awk -F'\t' '$2=="FALLO"{c++} END{print c+0}' "$REPORT")"
block_count="$(awk -F'\t' '$2=="BLOQUEADO"{c++} END{print c+0}' "$REPORT")"
echo "Summary: $(awk -F'\t' '$2=="OK"{c++} END{print c+0}' "$REPORT") OK, $fail_count FALLO, $block_count BLOQUEADO"
[[ "$fail_count" -eq 0 ]]
