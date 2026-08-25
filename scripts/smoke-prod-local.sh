#!/usr/bin/env bash
# Smoke checks against k8s prod local (https://gratiamesh.prod.local).
set -euo pipefail

GRATIA_URL="${GRATIA_URL:-https://gratiamesh.prod.local}"
SEED_USER="${SEED_USER:-root}"
SEED_PASSWORD="${SEED_PASSWORD:-root}"
RESOLVE_IP="${GRATIA_RESOLVE_IP:-127.0.0.1}"
HOST="$(printf '%s' "$GRATIA_URL" | sed -E 's#https?://([^/:]+).*#\1#')"

CURL=(curl -fsSk --resolve "${HOST}:443:${RESOLVE_IP}" --resolve "${HOST}:80:${RESOLVE_IP}")
fail=0

ok() { echo "  OK  $*"; }
bad() { echo "  FAIL $*"; fail=1; }

echo "smoke-prod-local: $GRATIA_URL (--resolve ${HOST}:443:${RESOLVE_IP})"

if ! "${CURL[@]}" "${GRATIA_URL%/}/health" >/tmp/gm-prod-health.json; then
  bad "GET /health"
  exit 1
fi
ok "GET /health"
jq -e '.db == "ok"' /tmp/gm-prod-health.json >/dev/null && ok "health.db=ok" || bad "health.db (got $(jq -r .db /tmp/gm-prod-health.json))"
bf="$(jq -r '.bifrost // "n/a"' /tmp/gm-prod-health.json)"
[[ "$bf" == "ok" ]] && ok "health.bifrost=ok" || echo "  WARN health.bifrost=$bf"

if ! "${CURL[@]}" "${GRATIA_URL%/}/api/v1/ready" | jq -e '.status == "ok"' >/dev/null; then
  bad "GET /api/v1/ready"
else
  ok "GET /api/v1/ready"
fi

COOKIE="$(mktemp)"
trap 'rm -f "$COOKIE" /tmp/gm-prod-health.json' EXIT

code="$("${CURL[@]}" -o /dev/null -w '%{http_code}' -c "$COOKIE" \
  -X POST "${GRATIA_URL%/}/api/v1/auth/login" \
  -H 'Content-Type: application/json' \
  -d "{\"email\":\"$SEED_USER\",\"password\":\"$SEED_PASSWORD\"}")"
[[ "$code" == "200" ]] && ok "POST /api/v1/auth/login" || bad "login HTTP $code"

if "${CURL[@]}" -b "$COOKIE" "${GRATIA_URL%/}/api/v1/sandboxes" | jq -e 'type == "array"' >/dev/null; then
  names="$("${CURL[@]}" -b "$COOKIE" "${GRATIA_URL%/}/api/v1/sandboxes" | jq -r '.[].name' | tr '\n' ' ')"
  ok "GET /api/v1/sandboxes ($names)"
else
  bad "GET /api/v1/sandboxes"
fi

if "${CURL[@]}" -b "$COOKIE" "${GRATIA_URL%/}/api/v1/tools" | jq -e 'type == "array"' >/dev/null; then
  gm_n="$("${CURL[@]}" -b "$COOKIE" "${GRATIA_URL%/}/api/v1/tools" | jq '[.[] | select(.name | startswith("gm_"))] | length')"
  ok "GET /api/v1/tools (gm_*=$gm_n)"
  [[ "$gm_n" -ge 50 ]] || bad "expected >=50 gm_* tools (got $gm_n)"
else
  bad "GET /api/v1/tools"
fi

agents_json="$("${CURL[@]}" -b "$COOKIE" "${GRATIA_URL%/}/api/v1/agents?limit=100" || true)"
if echo "$agents_json" | jq -e 'type == "array"' >/dev/null; then
  ga="$(echo "$agents_json" | jq -c '[.[] | select(.indicator=="gratia-assistant")][0] // empty')"
  if [[ -n "$ga" && "$ga" != "null" ]]; then
    eff="$(echo "$ga" | jq -r '.effectiveToolIds // [] | length')"
    ok "agent gratia-assistant (effectiveTools=$eff)"
    [[ "$eff" -ge 50 ]] || bad "gratia-assistant effective tools < 50"
  else
    bad "agent gratia-assistant missing (boot platformassist.Ensure?)"
  fi
else
  bad "GET /api/v1/agents"
fi

html_code="$("${CURL[@]}" -o /dev/null -w '%{http_code}' -b "$COOKIE" "${GRATIA_URL%/}/admin/sandboxes/" || true)"
[[ "$html_code" == "200" ]] && ok "GET /admin/sandboxes/ ($html_code)" || bad "GET /admin/sandboxes/ ($html_code)"

v2_code="$("${CURL[@]}" -o /dev/null -w '%{http_code}' -b "$COOKIE" "${GRATIA_URL%/}/v2/build/agents/" || true)"
[[ "$v2_code" == "200" ]] && ok "GET /v2/build/agents/ ($v2_code)" || bad "GET /v2/build/agents/ ($v2_code)"

if [[ "$fail" -ne 0 ]]; then
  echo "smoke-prod-local: FAILED"
  exit 1
fi
echo "smoke-prod-local: PASSED"
echo "UI: ${GRATIA_URL%/}/login  (añade hosts si el navegador no resuelve)"
echo "Docs: docs/PROD_LOCAL_SMOKE.md"
