#!/usr/bin/env bash
# Sync embedded platform-assistant catalog from fixtures/seed/dev-baseline.json.
# Run after changing gm_* tools or the gratia-assistant agent in the seed.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SEED="${1:-$ROOT/fixtures/seed/dev-baseline.json}"
OUT="$ROOT/gratia-backend/internal/platformassist/catalog.json"

jq '{
  tools: [.tools[] | select(.tool_type=="platform") | {name, description, enabled: (.enabled // true), config}],
  agent: (.agents[] | select(.indicator=="gratia-assistant") | {
    indicator, name, agent_type, description, temperature, chat_memory_limit, system_prompt,
    preferred_llm: .llm,
    context_policy
  }),
  tool_groups: (.agent_tools[] | select(.agent_indicator=="gratia-assistant") | .tool_groups)
}' "$SEED" > "$OUT"

echo "synced $(jq '.tools|length' "$OUT") platform tools → $OUT"
