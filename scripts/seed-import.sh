#!/usr/bin/env bash
# Import fixtures/seed/*.json into a running GratiaMesh (LLMs, knowledge, agents).
# Idempotent: skips existing LLM names, knowledge collection names, agent indicators.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SEED_FILE="${1:-$ROOT/fixtures/seed/dev-baseline.json}"
GRATIA_URL="${2:-https://gratiamesh.local}"
SEED_USER="${SEED_USER:-root}"
SEED_PASSWORD="${SEED_PASSWORD:-root}"

COOKIE_JAR=""
cleanup() {
  [[ -n "$COOKIE_JAR" && -f "$COOKIE_JAR" ]] && rm -f "$COOKIE_JAR"
  rm -f /tmp/seed-llm-resp.json /tmp/seed-agent-resp.json /tmp/seed-knowledge-resp.json
}
trap cleanup EXIT

die() {
  echo "seed-import: $*" >&2
  exit 1
}

need_cmd() {
  command -v "$1" >/dev/null 2>&1 || die "missing required command: $1"
}

resolve_env_template() {
  local val="$1"
  if [[ "$val" =~ ^\$\{([A-Za-z_][A-Za-z0-9_]*)\}$ ]]; then
    local var="${BASH_REMATCH[1]}"
    printf '%s' "${!var:-}"
    return
  fi
  printf '%s' "$val"
}

need_cmd curl
need_cmd jq

[[ -f "$SEED_FILE" ]] || die "seed file not found: $SEED_FILE"

if [[ -f "$ROOT/.env" ]]; then
  set -a
  # shellcheck disable=SC1091
  source "$ROOT/.env"
  set +a
fi

schema_version="$(jq -r '.schema_version // 0' "$SEED_FILE")"
if [[ "$schema_version" != "1" ]]; then
  die "unsupported schema_version=$schema_version (expected 1)"
fi

if ! curl -sf "${GRATIA_URL%/}/health" >/dev/null; then
  die "GratiaMesh not reachable at $GRATIA_URL (run: cd deploy/k3s-dev && make dev)"
fi

COOKIE_JAR="$(mktemp)"
login_code="$(curl -s -o /dev/null -w '%{http_code}' -c "$COOKIE_JAR" \
  -X POST "${GRATIA_URL%/}/api/v1/auth/login" \
  -H 'Content-Type: application/json' \
  -d "$(jq -n --arg email "$SEED_USER" --arg password "$SEED_PASSWORD" \
    '{email: $email, password: $password}')")"
[[ "$login_code" == "200" ]] || die "login failed (HTTP $login_code) as $SEED_USER"

echo "seed-import: using $SEED_FILE → $GRATIA_URL"

llm_created=0
llm_skipped=0
llm_failed=0

existing_llms="$(curl -sf -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/llm" || die "failed to list LLMs")"

while IFS= read -r llm_row; do
  name="$(jq -r '.name' <<<"$llm_row")"
  existing_id="$(jq -r --arg n "$name" '.[] | select(.name == $n) | .id' <<<"$existing_llms" | head -n1)"
  if [[ -n "$existing_id" && "$existing_id" != "null" ]]; then
    echo "  LLM skip: $name (exists)"
    llm_skipped=$((llm_skipped + 1))
    continue
  fi

  api_key="$(resolve_env_template "$(jq -r '.api_key // empty' <<<"$llm_row")")"
  if [[ -z "$api_key" ]]; then
    die "LLM $name: api_key empty (set env var referenced in seed JSON, e.g. OPENAI_API_KEY in .env)"
  fi

  body="$(jq -c --arg k "$api_key" '
    {
      name, provider, model_name,
      type: (.type // "llm"),
      api_key: $k,
      enabled: (.enabled // true)
    }
    + (if .base_url then {base_url: .base_url} else {} end)
    + (if .max_input_tokens then {max_input_tokens: .max_input_tokens} else {} end)
    + (if .max_output_tokens then {max_output_tokens: .max_output_tokens} else {} end)
    + (if .temperature then {temperature: .temperature} else {} end)
    + (if .extra then {extra: .extra} else {} end)
  ' <<<"$llm_row")"

  http_code="$(curl -s -o /tmp/seed-llm-resp.json -w '%{http_code}' -b "$COOKIE_JAR" \
    -X POST "${GRATIA_URL%/}/api/v1/llm" \
    -H 'Content-Type: application/json' \
    -d "$body")"

  if [[ "$http_code" == "201" ]]; then
    echo "  LLM created: $name"
    llm_created=$((llm_created + 1))
    existing_llms="$(curl -sf -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/llm")"
  elif [[ "$http_code" == "409" ]]; then
    echo "  LLM skip: $name (409 conflict)"
    llm_skipped=$((llm_skipped + 1))
    existing_llms="$(curl -sf -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/llm")"
  else
    detail="$(jq -r '.detail // .error // .message // empty' /tmp/seed-llm-resp.json 2>/dev/null || true)"
    echo "  LLM FAIL: $name (HTTP $http_code) ${detail:+$detail}" >&2
    llm_failed=$((llm_failed + 1))
  fi
done < <(jq -c '.llms[]?' "$SEED_FILE")

knowledge_created=0
knowledge_skipped=0
knowledge_failed=0

existing_knowledge="$(curl -sf -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/knowledge" || die "failed to list knowledge")"

while IFS= read -r know_row; do
  kname="$(jq -r '.name' <<<"$know_row")"
  kid="$(jq -r --arg n "$kname" '.[] | select(.name == $n) | .id' <<<"$existing_knowledge" | head -n1)"

  if [[ -z "$kid" || "$kid" == "null" ]]; then
    emb_name="$(jq -r '.embedding_llm' <<<"$know_row")"
    emb_id="$(jq -r --arg n "$emb_name" '.[] | select(.name == $n) | .id' <<<"$existing_llms" | head -n1)"
    if [[ -z "$emb_id" || "$emb_id" == "null" ]]; then
      die "Knowledge $kname: embedding LLM $emb_name not found"
    fi

    body="$(jq -c --arg eid "$emb_id" '
      {
        name,
        source_type: (.source_type // "files"),
        embedding_llm_id: $eid
      }
      + (if .description then {description: .description} else {} end)
    ' <<<"$know_row")"

    http_code="$(curl -s -o /tmp/seed-knowledge-resp.json -w '%{http_code}' -b "$COOKIE_JAR" \
      -X POST "${GRATIA_URL%/}/api/v1/knowledge" \
      -H 'Content-Type: application/json' \
      -d "$body")"

    if [[ "$http_code" != "201" ]]; then
      detail="$(jq -r '.detail // .error // .message // empty' /tmp/seed-knowledge-resp.json 2>/dev/null || true)"
      echo "  Knowledge FAIL: $kname (HTTP $http_code) ${detail:+$detail}" >&2
      knowledge_failed=$((knowledge_failed + 1))
      continue
    fi
    kid="$(jq -r '.id // .ID // empty' /tmp/seed-knowledge-resp.json)"
    echo "  Knowledge created: $kname"
    knowledge_created=$((knowledge_created + 1))
    existing_knowledge="$(curl -sf -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/knowledge")"
  else
    echo "  Knowledge skip: $kname (exists)"
    knowledge_skipped=$((knowledge_skipped + 1))
    continue
  fi

  while IFS= read -r doc_row; do
    rel="$(jq -r '.file' <<<"$doc_row")"
    doc_path="$ROOT/$rel"
    [[ -f "$doc_path" ]] || die "Knowledge $kname: document not found: $doc_path"
    fname="$(basename "$doc_path")"

    http_code="$(curl -s -o /tmp/seed-knowledge-resp.json -w '%{http_code}' -b "$COOKIE_JAR" \
      -X POST "${GRATIA_URL%/}/api/v1/knowledge/${kid}/documents/upload" \
      -F "file=@${doc_path}" \
      -F "name=${fname}")"

    if [[ "$http_code" == "201" ]]; then
      echo "    document uploaded: $fname"
    else
      detail="$(jq -r '.detail // .error // .message // empty' /tmp/seed-knowledge-resp.json 2>/dev/null || true)"
      echo "    document FAIL: $fname (HTTP $http_code) ${detail:+$detail}" >&2
      knowledge_failed=$((knowledge_failed + 1))
    fi
  done < <(jq -c '.documents[]?' <<<"$know_row")

  reindex_code="$(curl -s -o /tmp/seed-knowledge-resp.json -w '%{http_code}' -b "$COOKIE_JAR" \
    -X POST "${GRATIA_URL%/}/api/v1/knowledge/${kid}/reindex")"
  if [[ "$reindex_code" == "200" ]]; then
    chunks="$(jq -r '.chunks // 0' /tmp/seed-knowledge-resp.json 2>/dev/null || echo 0)"
    echo "    reindex OK (chunks: $chunks)"
  else
    warn="$(jq -r '.embedding_warning // .detail // empty' /tmp/seed-knowledge-resp.json 2>/dev/null || true)"
    echo "    reindex note (HTTP $reindex_code) ${warn:+$warn}"
  fi
done < <(jq -c '.knowledge[]?' "$SEED_FILE" 2>/dev/null || true)

agent_created=0
agent_skipped=0
agent_failed=0

existing_agents="$(curl -sf -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/agents" || die "failed to list agents")"

import_agent() {
  local agent_row="$1"
  local indicator llm_name body http_code detail llm_id
  indicator="$(jq -r '.indicator' <<<"$agent_row")"

  if jq -e --arg ind "$indicator" '.[] | select(.indicator == $ind)' <<<"$existing_agents" >/dev/null; then
    echo "  Agent skip: $indicator (exists)"
    agent_skipped=$((agent_skipped + 1))
    return 0
  fi

  llm_name="$(jq -r '.llm // empty' <<<"$agent_row")"
  llm_id=""
  if [[ -n "$llm_name" ]]; then
    llm_id="$(jq -r --arg n "$llm_name" '.[] | select(.name == $n) | .id' <<<"$existing_llms" | head -n1)"
    if [[ -z "$llm_id" || "$llm_id" == "null" ]]; then
      die "Agent $indicator: LLM $llm_name not found"
    fi
  fi

  knowledge_ids_json="[]"
  if jq -e '.knowledge // [] | length > 0' <<<"$agent_row" >/dev/null; then
    knowledge_ids_json="$(jq -c --argjson existing "$existing_knowledge" '
      [.knowledge[] as $kn |
        ($existing | map(select(.name == $kn)) | .[0].id) // empty]
    ' <<<"$agent_row")"
    if [[ "$(jq 'length' <<<"$knowledge_ids_json")" -eq 0 ]]; then
      die "Agent $indicator: no knowledge collections resolved"
    fi
  fi

  orch_json="null"
  if jq -e '.children // [] | length > 0' <<<"$agent_row" >/dev/null; then
    orch_json="$(jq -c --argjson agents "$existing_agents" '
      [.children[] as $ind |
        ($agents | map(select(.indicator == $ind)) | .[0].id) // empty] | {children: .}
    ' <<<"$agent_row")"
    if [[ "$(jq '.children | length' <<<"$orch_json")" -eq 0 ]]; then
      die "Agent $indicator: could not resolve children indicators"
    fi
  fi

  body="$(jq -c \
    --arg lid "$llm_id" \
    --argjson kids "$knowledge_ids_json" \
    --argjson orch "$orch_json" \
    '
    {
      indicator,
      name,
      agent_type,
      enabled: (.enabled // true),
      chat_memory_limit: (.chat_memory_limit // 20)
    }
    + (if .description then {description: .description} else {} end)
    + (if .system_prompt then {system_prompt: .system_prompt} else {} end)
    + (if .temperature != null then {temperature: .temperature} else {} end)
    + (if ($kids | length) > 0 then {knowledge_ids: $kids} else {} end)
    + (if $orch != null then {orchestration_config: $orch} else {} end)
    + (if $lid != "" then {llm_id: $lid} else {} end)
  ' <<<"$agent_row")"

  http_code="$(curl -s -o /tmp/seed-agent-resp.json -w '%{http_code}' -b "$COOKIE_JAR" \
    -X POST "${GRATIA_URL%/}/api/v1/agents" \
    -H 'Content-Type: application/json' \
    -d "$body")"

  if [[ "$http_code" == "201" ]]; then
    echo "  Agent created: $indicator"
    agent_created=$((agent_created + 1))
    existing_agents="$(curl -sf -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/agents")"
  else
    detail="$(jq -r '.detail // .error // .message // empty' /tmp/seed-agent-resp.json 2>/dev/null || true)"
    echo "  Agent FAIL: $indicator (HTTP $http_code) ${detail:+$detail}" >&2
    agent_failed=$((agent_failed + 1))
  fi
}

while IFS= read -r agent_row; do
  import_agent "$agent_row"
done < <(jq -c '.agents[]? | select(.agent_type != "supervisor")' "$SEED_FILE")

while IFS= read -r agent_row; do
  import_agent "$agent_row"
done < <(jq -c '.agents[]? | select(.agent_type == "supervisor")' "$SEED_FILE")

echo "seed-import: done — LLMs: ${llm_created} created, ${llm_skipped} skipped, ${llm_failed} failed"
echo "              knowledge: ${knowledge_created} created, ${knowledge_skipped} skipped, ${knowledge_failed} failed"
echo "              agents: ${agent_created} created, ${agent_skipped} skipped, ${agent_failed} failed"

if [[ "$llm_failed" -gt 0 || "$agent_failed" -gt 0 || "$knowledge_failed" -gt 0 ]]; then
  exit 1
fi

echo "Agents: chat-assistant, code-assistant, support-rag, security-guard, support-supervisor"
echo "Chat model examples: agent:chat-assistant | agent:support-supervisor"
