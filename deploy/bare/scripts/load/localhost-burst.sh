#!/usr/bin/env bash
# Quick localhost load (no TLS) — run on VPS via SSH.
set -euo pipefail
TOKEN="${GRATIA_LOAD_API_KEY:?}"
AGENT="${GRATIA_LOAD_AGENT_ID:-bce04ca4-a35e-456c-a67a-d3250392d895}"
BASE="http://127.0.0.1:8080"
AUTH=(-H "Authorization: Bearer ${TOKEN}")
OUT="${1:-/tmp/gratia-localhost-load.tsv}"
echo -e "endpoint\tcode\tseconds" >"$OUT"
probe() {
  local name=$1 path=$2 method=${3:-GET} body=${4:-}
  local args=(-sS -o /dev/null -w "${name}\t%{http_code}\t%{time_total}\n" "${AUTH[@]}" -X "$method" "${BASE}${path}")
  [[ -n "$body" ]] && args+=(-H 'Content-Type: application/json' --data-binary "$body")
  curl "${args[@]}" >>"$OUT"
}
for i in $(seq 1 200); do
  probe ready "/api/v1/ready" &
  probe auth_me "/api/v1/auth/me" &
  probe agent_mem "/api/v1/agents/${AGENT}/memories" &
done
wait
python3 - <<'PY' "$OUT"
import sys, statistics
from collections import defaultdict
path=sys.argv[1]
by=defaultdict(list)
codes=defaultdict(int)
for line in open(path):
    if line.startswith('endpoint'): continue
    name,code,sec=line.strip().split('\t')
    codes[code]+=1
    if code=='200' or code=='201':
        by[name].append(float(sec)*1000)
print('=== localhost parallel burst (200 x 3 endpoints) ===')
print('status codes', dict(codes))
for name,vals in sorted(by.items()):
    vals.sort()
    def p(q):
        return vals[int(len(vals)*q)] if vals else 0
    print(f"{name}: n={len(vals)} p50={p(0.5):.0f}ms p99={p(0.99):.0f}ms max={max(vals):.0f}ms")
PY
