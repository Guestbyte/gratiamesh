#!/usr/bin/env bash
# Apply MODEL_CATALOG agent LLM assignments to a running GratiaMesh instance.
# Usage: ./scripts/apply-model-catalog-agents.sh [https://gratiamesh.local]
set -euo pipefail
SERVER="${1:-https://gratiamesh.local}"
TOKEN=$(grep -E '^\s*token:' "${HOME}/.config/gratiamesh/config.yaml" 2>/dev/null | head -1 | awk '{print $2}' | tr -d '"' || true)
if [[ -z "${TOKEN}" ]]; then
  echo "No token in ~/.config/gratiamesh/config.yaml — run: gratiamesh auth login -s $SERVER --insecure --email root --password root" >&2
  exit 1
fi
AUTH="Authorization: Bearer ${TOKEN}"
curl_json() { curl -fsSk -H "$AUTH" -H "Content-Type: application/json" "$@"; }

echo "==> Resolving LLM ids on $SERVER"
curl_json "$SERVER/api/v1/llm" -o /tmp/gm-llms.json
llm_id() { /usr/bin/jq -r --arg n "$1" '.[] | select(.name==$n) | .id' /tmp/gm-llms.json; }
DS=$(llm_id deepseek-v4-flash)
KIMI=$(llm_id kimi-k2.6)
QWEN=$(llm_id qwen3-coder-next)
for need in deepseek-v4-flash:"$DS" kimi-k2.6:"$KIMI" qwen3-coder-next:"$QWEN"; do
  name="${need%%:*}"
  id="${need#*:}"
  if [[ -z "$id" || "$id" == "null" ]]; then
    echo "ERROR: missing LLM $name — create it or run make seed" >&2
    exit 1
  fi
  echo "  $name = $id"
done

curl_json "$SERVER/api/v1/agents" -o /tmp/gm-agents.json

# Agents use PUT (full replace). Merge llm_id (+ optional reasoning_effort) onto existing row.
put_agent() {
  local ind="$1" llm="$2" effort="${3:-}"
  local id body code
  id=$(/usr/bin/jq -r --arg i "$ind" '.[] | select(.indicator==$i) | .id' /tmp/gm-agents.json)
  if [[ -z "$id" || "$id" == "null" ]]; then
    echo "SKIP $ind (not found)"
    return 0
  fi
  body=$(/usr/bin/jq -c --arg l "$llm" --arg e "$effort" '
    .[] | select(.indicator==$ind) | {
      name: .name,
      agent_type: .agentType,
      llm_id: $l,
      description: (.description // ""),
      system_prompt: (.systemPrompt // ""),
      temperature: .temperature,
      enabled: .enabled,
      chat_memory_limit: .chatMemoryLimit,
      knowledge_ids: ([.knowledgeIds[]? // empty] | map(tostring)),
      reasoning_effort: (if $e != "" then $e else (.reasoningEffort // null) end)
    }
  ' --arg ind "$ind" /tmp/gm-agents.json)
  code=$(curl -sk -o /tmp/gm-put.json -w "%{http_code}" -X PUT -H "$AUTH" -H "Content-Type: application/json" \
    -d "$body" "$SERVER/api/v1/agents/$id")
  echo "PUT $ind -> $(/usr/bin/jq -r --arg id "$llm" '.[] | select(.id==$id) | .name' /tmp/gm-llms.json) ${effort:+(effort=$effort)} HTTP $code"
  if [[ "$code" != "200" ]]; then
    /usr/bin/jq -c . /tmp/gm-put.json 2>/dev/null || cat /tmp/gm-put.json
    echo
    return 1
  fi
}

put_agent chat-assistant "$DS" medium
put_agent support-rag "$DS" low
put_agent security-guard "$DS" minimal
put_agent support-supervisor "$DS" low
put_agent murcia-events "$DS"
put_agent poc-echo "$DS" low
put_agent poc-echo-nodejs "$DS" low
put_agent poc-echo-go "$DS" low
put_agent abore-graph-linker "$DS"
put_agent demo-supervisor "$DS" low
put_agent demo-greeter "$DS"
put_agent demo-math "$DS"
put_agent code-assistant "$QWEN" high
put_agent gratia-assistant "$KIMI" medium

echo "==> Setting entity_extraction_llm_id = deepseek-v4-flash"
code=$(curl -sk -o /tmp/gm-settings.json -w "%{http_code}" -X PATCH -H "$AUTH" -H "Content-Type: application/json" \
  -d "{\"entity_extraction_llm_id\":\"$DS\"}" "$SERVER/api/v1/app-settings")
echo "PATCH app-settings HTTP $code"
/usr/bin/jq '{entity_extraction_llm_id}' /tmp/gm-settings.json 2>/dev/null || true

curl_json "$SERVER/api/v1/agents" -o /tmp/gm-agents.json
echo "==> Done. Current mapping:"
/usr/bin/jq -r --slurpfile llms /tmp/gm-llms.json '
  .[] as $ag |
  (($llms[0][] | select(.id==$ag.llmId) | .name) // $ag.llmId) as $n |
  "\($ag.indicator)\t\($n)\t\($ag.reasoningEffort // "-")"
' /tmp/gm-agents.json
