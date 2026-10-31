#!/usr/bin/env bash
# Capture docker stats during load test (run on VPS via SSH).
set -euo pipefail
OUT="${1:-/tmp/gratia-docker-stats.log}"
DURATION="${2:-900}"
end=$((SECONDS + DURATION))
echo "timestamp,container,cpu_percent,mem_usage,mem_limit,pids" >"$OUT"
while (( SECONDS < end )); do
  ts="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  docker stats --no-stream --format "{{.Name}}\t{{.CPUPerc}}\t{{.MemUsage}}\t{{.PIDs}}" \
    gratiamesh-api gratiamesh-postgres gratiamesh-ai-memory gratiamesh-caddy 2>/dev/null \
    | while IFS=$'\t' read -r name cpu mem pids; do
        echo "${ts},${name},${cpu},${mem},${pids}" >>"$OUT"
      done
  sleep 5
done
