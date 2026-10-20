#!/usr/bin/env bash
# Import fixtures/seed/*.json into a running GratiaMesh
# (providers, LLMs, knowledge, agents, MCP, sandboxes, tools, datasources).
# Idempotent: skips existing names / indicators.
# LLM keys live on the shared provider (POST /api/v1/llm/providers), not on each model.
# Datasource host/password: SEED_POSTGRES_HOST (default postgres),
# SEED_POSTGRES_PASSWORD (default gratiamesh). Git probe placeholder:
# SEED_GIT_USER / SEED_GIT_PAT.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SEED_FILE="${1:-$ROOT/fixtures/seed/dev-baseline.json}"
GRATIA_URL="${2:-https://gratiamesh.local}"
SEED_USER="${SEED_USER:-root}"
SEED_PASSWORD="${SEED_PASSWORD:-root}"

COOKIE_JAR=""
cleanup() {
  [[ -n "$COOKIE_JAR" && -f "$COOKIE_JAR" ]] && rm -f "$COOKIE_JAR"
  rm -f /tmp/seed-llm-resp.json /tmp/seed-agent-resp.json /tmp/seed-knowledge-resp.json /tmp/seed-mcp-resp.json /tmp/seed-tool-resp.json /tmp/seed-ds-resp.json /tmp/seed-provider-resp.json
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
need_cmd python3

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

# Local mkcert (gratiamesh.local) is often not in the system trust store; allow -k for HTTPS.
CURL_OPTS=(-s)
if [[ "${GRATIA_URL}" == https://* ]]; then
  CURL_OPTS+=(-k)
fi

if ! curl "${CURL_OPTS[@]}" -f "${GRATIA_URL%/}/health" >/dev/null; then
  die "GratiaMesh not reachable at $GRATIA_URL (run: cd deploy/k3s-dev && make dev)"
fi

COOKIE_JAR="$(mktemp)"
login_code="$(curl "${CURL_OPTS[@]}" -o /dev/null -w '%{http_code}' -c "$COOKIE_JAR" \
  -X POST "${GRATIA_URL%/}/api/v1/auth/login" \
  -H 'Content-Type: application/json' \
  -d "$(jq -n --arg email "$SEED_USER" --arg password "$SEED_PASSWORD" \
    '{email: $email, password: $password}')")"
[[ "$login_code" == "200" ]] || die "login failed (HTTP $login_code) as $SEED_USER"

echo "seed-import: using $SEED_FILE → $GRATIA_URL"

export SEED_POSTGRES_HOST="${SEED_POSTGRES_HOST:-postgres}"
export SEED_POSTGRES_PASSWORD="${SEED_POSTGRES_PASSWORD:-gratiamesh}"
export SEED_GIT_USER="${SEED_GIT_USER:-seed}"
export SEED_GIT_PAT="${SEED_GIT_PAT:-seed-placeholder-pat}"

expand_seed_templates() {
  python3 -c '
import json, os, re, sys
def sub(s):
    def repl(m):
        return os.environ.get(m.group(1), "")
    return re.sub(r"\$\{([A-Za-z_][A-Za-z0-9_]*)\}", repl, s)
def walk(v):
    if isinstance(v, str):
        return sub(v)
    if isinstance(v, list):
        return [walk(x) for x in v]
    if isinstance(v, dict):
        return {k: walk(x) for k, x in v.items()}
    return v
json.dump(walk(json.load(sys.stdin)), sys.stdout, separators=(",", ":"))
'
}

# Shared provider credential must exist before any LLM row (migration 00094+).
provider_created=0
provider_skipped=0
provider_failed=0
providers_with_key=""
existing_providers="$(curl "${CURL_OPTS[@]}" -f -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/llm/providers" || echo '[]')"

while IFS= read -r provider_name; do
  [[ -z "$provider_name" || "$provider_name" == "null" ]] && continue
  provider_key=""
  while IFS= read -r llm_row; do
    row_provider="$(jq -r '.provider' <<<"$llm_row")"
    [[ "$row_provider" == "$provider_name" ]] || continue
    provider_key="$(resolve_env_template "$(jq -r '.api_key // empty' <<<"$llm_row")")"
    [[ -n "$provider_key" ]] && break
  done < <(jq -c '.llms[]?' "$SEED_FILE")

  existing_id="$(jq -r --arg n "$provider_name" '.[] | select(.name == $n) | .id' <<<"$existing_providers" | head -n1)"
  has_key="$(jq -r --arg n "$provider_name" '.[] | select(.name == $n) | .has_api_key // false' <<<"$existing_providers" | head -n1)"
  # A key already stored on the instance is enough. OPENROUTER_API_KEY is only
  # required when the provider row has no credential yet.
  if [[ -n "$existing_id" && "$existing_id" != "null" && "$has_key" == "true" ]]; then
    echo "  Provider skip: $provider_name (credential already set)"
    provider_skipped=$((provider_skipped + 1))
    providers_with_key="${providers_with_key}${provider_name}"$'\n'
    continue
  fi

  if [[ -z "$provider_key" ]]; then
    echo "  Provider skip: $provider_name (api_key empty — set OPENROUTER_API_KEY or the provider key in .env)"
    provider_skipped=$((provider_skipped + 1))
    continue
  fi

  if [[ -n "$existing_id" && "$existing_id" != "null" ]]; then
    http_code="$(curl "${CURL_OPTS[@]}" -o /tmp/seed-provider-resp.json -w '%{http_code}' -b "$COOKIE_JAR" \
      -X PUT "${GRATIA_URL%/}/api/v1/llm/providers/${existing_id}" \
      -H 'Content-Type: application/json' \
      -d "$(jq -nc --arg k "$provider_key" '{api_key: $k, enabled: true}')")"
    if [[ "$http_code" == "200" ]]; then
      echo "  Provider credential set: $provider_name"
      provider_created=$((provider_created + 1))
      providers_with_key="${providers_with_key}${provider_name}"$'\n'
    else
      detail="$(jq -r '.detail // .error // .message // empty' /tmp/seed-provider-resp.json 2>/dev/null || true)"
      echo "  Provider FAIL update: $provider_name (HTTP $http_code) ${detail:+$detail}" >&2
      provider_failed=$((provider_failed + 1))
    fi
    continue
  fi

  http_code="$(curl "${CURL_OPTS[@]}" -o /tmp/seed-provider-resp.json -w '%{http_code}' -b "$COOKIE_JAR" \
    -X POST "${GRATIA_URL%/}/api/v1/llm/providers" \
    -H 'Content-Type: application/json' \
    -d "$(jq -nc --arg n "$provider_name" --arg k "$provider_key" '{name: $n, kind: $n, api_key: $k, enabled: true}')")"
  if [[ "$http_code" == "201" || "$http_code" == "200" ]]; then
    echo "  Provider created: $provider_name"
    provider_created=$((provider_created + 1))
    providers_with_key="${providers_with_key}${provider_name}"$'\n'
    existing_providers="$(curl "${CURL_OPTS[@]}" -f -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/llm/providers")"
  elif [[ "$http_code" == "409" ]]; then
    echo "  Provider skip: $provider_name (409 conflict)"
    provider_skipped=$((provider_skipped + 1))
    providers_with_key="${providers_with_key}${provider_name}"$'\n'
  else
    detail="$(jq -r '.detail // .error // .message // empty' /tmp/seed-provider-resp.json 2>/dev/null || true)"
    echo "  Provider FAIL: $provider_name (HTTP $http_code) ${detail:+$detail}" >&2
    provider_failed=$((provider_failed + 1))
  fi
done < <(jq -r '.llms[]?.provider' "$SEED_FILE" | sort -u)

llm_created=0
llm_skipped=0
llm_failed=0
llm_missing_credential=0

existing_llms="$(curl "${CURL_OPTS[@]}" -f -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/llm" || die "failed to list LLMs")"

while IFS= read -r llm_row; do
  name="$(jq -r '.name' <<<"$llm_row")"
  existing_id="$(jq -r --arg n "$name" '.[] | select(.name == $n) | .id' <<<"$existing_llms" | head -n1)"
  if [[ -n "$existing_id" && "$existing_id" != "null" ]]; then
    echo "  LLM skip: $name (exists)"
    llm_skipped=$((llm_skipped + 1))
    continue
  fi

  api_key="$(resolve_env_template "$(jq -r '.api_key // empty' <<<"$llm_row")")"
  provider_name="$(jq -r '.provider' <<<"$llm_row")"
  if [[ -z "$api_key" ]] && ! grep -qx "$provider_name" <<<"$providers_with_key"; then
    echo "  LLM skip: $name (no provider credential — set OPENROUTER_API_KEY in .env and re-run make seed)"
    llm_skipped=$((llm_skipped + 1))
    llm_missing_credential=$((llm_missing_credential + 1))
    continue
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
    + (if .reasoning_effort then {reasoning_effort: .reasoning_effort} else {} end)
    + (if .extra then {extra: .extra} else {} end)
  ' <<<"$llm_row")"

  http_code="$(curl "${CURL_OPTS[@]}" -o /tmp/seed-llm-resp.json -w '%{http_code}' -b "$COOKIE_JAR" \
    -X POST "${GRATIA_URL%/}/api/v1/llm" \
    -H 'Content-Type: application/json' \
    -d "$body")"

  if [[ "$http_code" == "201" ]]; then
    echo "  LLM created: $name"
    llm_created=$((llm_created + 1))
    existing_llms="$(curl "${CURL_OPTS[@]}" -f -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/llm")"
  elif [[ "$http_code" == "409" ]]; then
    echo "  LLM skip: $name (409 conflict)"
    llm_skipped=$((llm_skipped + 1))
    existing_llms="$(curl "${CURL_OPTS[@]}" -f -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/llm")"
  else
    detail="$(jq -r '.detail // .error // .message // empty' /tmp/seed-llm-resp.json 2>/dev/null || true)"
    echo "  LLM FAIL: $name (HTTP $http_code) ${detail:+$detail}" >&2
    llm_failed=$((llm_failed + 1))
  fi
done < <(jq -c '.llms[]?' "$SEED_FILE")

knowledge_created=0
knowledge_skipped=0
knowledge_failed=0

existing_knowledge="$(curl "${CURL_OPTS[@]}" -f -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/knowledge" || die "failed to list knowledge")"

while IFS= read -r know_row; do
  kname="$(jq -r '.name' <<<"$know_row")"
  kid="$(jq -r --arg n "$kname" '.[] | select(.name == $n) | .id' <<<"$existing_knowledge" | head -n1)"

  if [[ -z "$kid" || "$kid" == "null" ]]; then
    emb_name="$(jq -r '.embedding_llm' <<<"$know_row")"
    emb_id="$(jq -r --arg n "$emb_name" '.[] | select(.name == $n) | .id' <<<"$existing_llms" | head -n1)"
    if [[ -z "$emb_id" || "$emb_id" == "null" ]]; then
      echo "  Knowledge skip: $kname (embedding LLM $emb_name not found — seed LLMs first)"
      knowledge_skipped=$((knowledge_skipped + 1))
      continue
    fi

    body="$(jq -c --arg eid "$emb_id" '
      {
        name,
        source_type: (.source_type // "files"),
        embedding_llm_id: $eid
      }
      + (if .description then {description: .description} else {} end)
    ' <<<"$know_row")"

    http_code="$(curl "${CURL_OPTS[@]}" -o /tmp/seed-knowledge-resp.json -w '%{http_code}' -b "$COOKIE_JAR" \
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
    existing_knowledge="$(curl "${CURL_OPTS[@]}" -f -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/knowledge")"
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

    http_code="$(curl "${CURL_OPTS[@]}" -o /tmp/seed-knowledge-resp.json -w '%{http_code}' -b "$COOKIE_JAR" \
      -X POST "${GRATIA_URL%/}/api/v1/knowledge/${kid}/documents/upload" \
      -F "file=@${doc_path}" \
      -F "name=${fname}")"

    if [[ "$http_code" == "201" || "$http_code" == "202" ]]; then
      echo "    document uploaded: $fname (HTTP $http_code)"
    else
      detail="$(jq -r '.detail // .error // .message // empty' /tmp/seed-knowledge-resp.json 2>/dev/null || true)"
      echo "    document FAIL: $fname (HTTP $http_code) ${detail:+$detail}" >&2
      knowledge_failed=$((knowledge_failed + 1))
    fi
  done < <(jq -c '.documents[]?' <<<"$know_row")

  reindex_code="$(curl "${CURL_OPTS[@]}" -o /tmp/seed-knowledge-resp.json -w '%{http_code}' -b "$COOKIE_JAR" \
    -X POST "${GRATIA_URL%/}/api/v1/knowledge/${kid}/reindex")"
  if [[ "$reindex_code" == "200" || "$reindex_code" == "202" ]]; then
    chunks="$(jq -r '.chunks // 0' /tmp/seed-knowledge-resp.json 2>/dev/null || echo 0)"
    echo "    reindex OK (HTTP $reindex_code, chunks: $chunks)"
  elif [[ "$reindex_code" == "409" ]]; then
    echo "    reindex already running/queued (HTTP 409)"
  else
    warn="$(jq -r '.embedding_warning // .detail // empty' /tmp/seed-knowledge-resp.json 2>/dev/null || true)"
    echo "    reindex note (HTTP $reindex_code) ${warn:+$warn}"
  fi
done < <(jq -c '.knowledge[]?' "$SEED_FILE" 2>/dev/null || true)

agent_created=0
agent_skipped=0
agent_failed=0

existing_agents="$(curl "${CURL_OPTS[@]}" -f -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/agents" || die "failed to list agents")"

import_agent() {
  local agent_row="$1"
  local indicator llm_name body http_code detail llm_id existing_id
  indicator="$(jq -r '.indicator' <<<"$agent_row")"
  existing_id="$(jq -r --arg ind "$indicator" '.[] | select(.indicator == $ind) | .id' <<<"$existing_agents" | head -n1)"

  llm_name="$(jq -r '.llm // empty' <<<"$agent_row")"
  llm_id=""
  if [[ -n "$llm_name" ]]; then
    llm_id="$(jq -r --arg n "$llm_name" '.[] | select(.name == $n) | .id' <<<"$existing_llms" | head -n1)"
    if [[ -z "$llm_id" || "$llm_id" == "null" ]]; then
      echo "  Agent skip: $indicator (LLM $llm_name not found — seed LLMs first)"
      agent_skipped=$((agent_skipped + 1))
      return 0
    fi
  fi

  knowledge_ids_json="[]"
  if jq -e '.knowledge // [] | length > 0' <<<"$agent_row" >/dev/null; then
    knowledge_ids_json="$(jq -c --argjson existing "$existing_knowledge" '
      [.knowledge[] as $kn |
        ($existing | map(select(.name == $kn)) | .[0].id) // empty]
    ' <<<"$agent_row")"
    if [[ "$(jq 'length' <<<"$knowledge_ids_json")" -eq 0 ]]; then
      echo "  Agent skip: $indicator (no knowledge collections resolved)"
      agent_skipped=$((agent_skipped + 1))
      return 0
    fi
  fi

  orch_json="null"
  if jq -e '.children // [] | length > 0' <<<"$agent_row" >/dev/null; then
    orch_json="$(jq -c --argjson agents "$existing_agents" '
      [.children[] as $ind |
        ($agents | map(select(.indicator == $ind)) | .[0].id) // empty] | {children: .}
    ' <<<"$agent_row")"
    if [[ "$(jq '.children | length' <<<"$orch_json")" -eq 0 ]]; then
      echo "  Agent skip: $indicator (could not resolve children indicators)"
      agent_skipped=$((agent_skipped + 1))
      return 0
    fi
  fi

  # Re-seed refreshes selected agents' prompt/LLM without recreating the row.
  if [[ -n "$existing_id" && "$existing_id" != "null" ]]; then
    if [[ "$indicator" == "poc-echo" || "$indicator" == "gratia-assistant" ]]; then
      body="$(jq -c \
        --arg lid "$llm_id" \
        '
        {
          name,
          agent_type,
          enabled: (.enabled // true),
          chat_memory_limit: (.chat_memory_limit // 20)
        }
        + (if .description then {description: .description} else {} end)
        + (if .system_prompt then {system_prompt: .system_prompt} else {} end)
        + (if .temperature != null then {temperature: .temperature} else {} end)
        + (if .reasoning_effort then {reasoning_effort: .reasoning_effort} else {} end)
        + (if $lid != "" then {llm_id: $lid} else {} end)
      ' <<<"$agent_row")"
      http_code="$(curl "${CURL_OPTS[@]}" -o /tmp/seed-agent-resp.json -w '%{http_code}' -b "$COOKIE_JAR" \
        -X PUT "${GRATIA_URL%/}/api/v1/agents/${existing_id}" \
        -H 'Content-Type: application/json' \
        -d "$body")"
      if [[ "$http_code" == "200" ]]; then
        echo "  Agent updated: $indicator"
        agent_created=$((agent_created + 1))
      else
        detail="$(jq -r '.detail // .error // .message // empty' /tmp/seed-agent-resp.json 2>/dev/null || true)"
        echo "  Agent FAIL update: $indicator (HTTP $http_code) ${detail:+$detail}" >&2
        agent_failed=$((agent_failed + 1))
      fi
      return 0
    fi
    echo "  Agent skip: $indicator (exists)"
    agent_skipped=$((agent_skipped + 1))
    return 0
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
    + (if .reasoning_effort then {reasoning_effort: .reasoning_effort} else {} end)
    + (if ($kids | length) > 0 then {knowledge_ids: $kids} else {} end)
    + (if $orch != null then {orchestration_config: $orch} else {} end)
    + (if $lid != "" then {llm_id: $lid} else {} end)
  ' <<<"$agent_row")"

  http_code="$(curl "${CURL_OPTS[@]}" -o /tmp/seed-agent-resp.json -w '%{http_code}' -b "$COOKIE_JAR" \
    -X POST "${GRATIA_URL%/}/api/v1/agents" \
    -H 'Content-Type: application/json' \
    -d "$body")"

  if [[ "$http_code" == "201" ]]; then
    echo "  Agent created: $indicator"
    agent_created=$((agent_created + 1))
    existing_agents="$(curl "${CURL_OPTS[@]}" -f -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/agents")"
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

existing_mcp_servers="$(curl "${CURL_OPTS[@]}" -f -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/mcp/servers" || die "failed to list mcp servers")"
mcp_created=0
mcp_skipped=0
mcp_failed=0

while IFS= read -r mcp_row; do
  mcp_name="$(jq -r '.name' <<<"$mcp_row")"
  if jq -e --arg n "$mcp_name" '.[] | select(.name == $n)' <<<"$existing_mcp_servers" >/dev/null; then
    echo "  MCP skip: $mcp_name (exists)"
    mcp_skipped=$((mcp_skipped + 1))
    continue
  fi

  body="$(jq -c '
    {
      name,
      url,
      enabled: (.enabled // true),
      config: (.config // {})
    }
  ' <<<"$mcp_row")"

  http_code="$(curl "${CURL_OPTS[@]}" -o /tmp/seed-mcp-resp.json -w '%{http_code}' -b "$COOKIE_JAR" \
    -X POST "${GRATIA_URL%/}/api/v1/mcp/servers" \
    -H 'Content-Type: application/json' \
    -d "$body")"

  if [[ "$http_code" == "201" ]]; then
    echo "  MCP created: $mcp_name"
    mcp_created=$((mcp_created + 1))
    existing_mcp_servers="$(curl "${CURL_OPTS[@]}" -f -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/mcp/servers")"
  else
    detail="$(jq -r '.detail // .error // .message // empty' /tmp/seed-mcp-resp.json 2>/dev/null || true)"
    echo "  MCP FAIL: $mcp_name (HTTP $http_code) ${detail:+$detail}" >&2
    mcp_failed=$((mcp_failed + 1))
  fi
done < <(jq -c '.mcp_servers[]?' "$SEED_FILE")

existing_sandboxes="$(curl "${CURL_OPTS[@]}" -f -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/sandboxes" || die "failed to list sandboxes")"
sandbox_created=0
sandbox_skipped=0
sandbox_failed=0
sandbox_publish_failed=0
command_created=0
command_skipped=0
command_failed=0

while IFS= read -r sb_row; do
  sb_name="$(jq -r '.name' <<<"$sb_row")"
  sb_id="$(jq -r --arg n "$sb_name" '.[] | select(.name == $n) | .id' <<<"$existing_sandboxes" | head -n1)"

  if [[ -z "$sb_id" || "$sb_id" == "null" ]]; then
    mcp_name="$(jq -r '.mcp_server_name // empty' <<<"$sb_row")"
    mcp_id=""
    if [[ -n "$mcp_name" ]]; then
      mcp_id="$(jq -r --arg n "$mcp_name" '.[] | select(.name == $n) | .id' <<<"$existing_mcp_servers" | head -n1)"
    fi
    body="$(jq -c --arg mid "${mcp_id:-}" '
      {
        name,
        runtime_language: (.runtime_language // "python"),
        status: (.status // "draft"),
        internal_base_url: (.url // ""),
        config: (.config // {})
      }
      + (if $mid != "" then {mcp_server_id: $mid} else {} end)
    ' <<<"$sb_row")"
    http_code="$(curl "${CURL_OPTS[@]}" -o /tmp/seed-sandbox-resp.json -w '%{http_code}' -b "$COOKIE_JAR" \
      -X POST "${GRATIA_URL%/}/api/v1/sandboxes" \
      -H 'Content-Type: application/json' \
      -d "$body")"
    if [[ "$http_code" == "201" ]]; then
      sb_id="$(jq -r '.id' /tmp/seed-sandbox-resp.json)"
      echo "  Sandbox created: $sb_name"
      sandbox_created=$((sandbox_created + 1))
      existing_sandboxes="$(curl "${CURL_OPTS[@]}" -f -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/sandboxes")"
    else
      detail="$(jq -r '.detail // .error // .message // empty' /tmp/seed-sandbox-resp.json 2>/dev/null || true)"
      echo "  Sandbox FAIL: $sb_name (HTTP $http_code) ${detail:+$detail}" >&2
      sandbox_failed=$((sandbox_failed + 1))
      continue
    fi
  else
    echo "  Sandbox skip: $sb_name (exists)"
    sandbox_skipped=$((sandbox_skipped + 1))
  fi

  existing_cmds="$(curl "${CURL_OPTS[@]}" -f -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/sandboxes/${sb_id}/commands" || echo '[]')"
  sb_lang="$(jq -r '.runtime_language // "python"' <<<"$sb_row")"
  while IFS= read -r cmd_row; do
    cmd_name="$(jq -r '.name' <<<"$cmd_row")"
    cmd_body="$(jq -c --arg lang "$sb_lang" '
      {
        name,
        description: (.description // ""),
        input_schema: (.input_schema // {"type":"object"}),
        source_code: (.source_code // ""),
        source_language: (.source_language // $lang),
        enabled: (.enabled // true)
      }
    ' <<<"$cmd_row")"
    existing_cmd_id="$(jq -r --arg n "$cmd_name" '.[] | select(.name == $n) | .id' <<<"$existing_cmds" | head -n1)"
    if [[ -n "$existing_cmd_id" && "$existing_cmd_id" != "null" ]]; then
      cmd_http="$(curl "${CURL_OPTS[@]}" -o /tmp/seed-cmd-resp.json -w '%{http_code}' -b "$COOKIE_JAR" \
        -X PUT "${GRATIA_URL%/}/api/v1/sandboxes/${sb_id}/commands/${existing_cmd_id}" \
        -H 'Content-Type: application/json' \
        -d "$cmd_body")"
      if [[ "$cmd_http" == "200" ]]; then
        echo "    Command updated: $sb_name/$cmd_name"
        command_created=$((command_created + 1))
      else
        detail="$(jq -r '.detail // .error // .message // empty' /tmp/seed-cmd-resp.json 2>/dev/null || true)"
        echo "    Command FAIL update: $sb_name/$cmd_name (HTTP $cmd_http) ${detail:+$detail}" >&2
        command_failed=$((command_failed + 1))
      fi
      continue
    fi
    cmd_http="$(curl "${CURL_OPTS[@]}" -o /tmp/seed-cmd-resp.json -w '%{http_code}' -b "$COOKIE_JAR" \
      -X POST "${GRATIA_URL%/}/api/v1/sandboxes/${sb_id}/commands" \
      -H 'Content-Type: application/json' \
      -d "$cmd_body")"
    if [[ "$cmd_http" == "201" ]]; then
      echo "    Command created: $sb_name/$cmd_name"
      command_created=$((command_created + 1))
      existing_cmds="$(curl "${CURL_OPTS[@]}" -f -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/sandboxes/${sb_id}/commands")"
    else
      detail="$(jq -r '.detail // .error // .message // empty' /tmp/seed-cmd-resp.json 2>/dev/null || true)"
      echo "    Command FAIL: $sb_name/$cmd_name (HTTP $cmd_http) ${detail:+$detail}" >&2
      command_failed=$((command_failed + 1))
    fi
  done < <(jq -c '.commands[]?' <<<"$sb_row")

  pub_http="$(curl "${CURL_OPTS[@]}" -o /tmp/seed-pub-resp.json -w '%{http_code}' -b "$COOKIE_JAR" \
    -X POST "${GRATIA_URL%/}/api/v1/sandboxes/${sb_id}/publish" \
    -H 'Content-Type: application/json')"
  if [[ "$pub_http" == "200" ]]; then
    echo "  Sandbox published: $sb_name"
  else
    detail="$(jq -r '.detail // .error // .message // empty' /tmp/seed-pub-resp.json 2>/dev/null || true)"
    echo "  Sandbox publish FAIL: $sb_name (HTTP $pub_http) ${detail:+$detail}" >&2
    sandbox_publish_failed=$((sandbox_publish_failed + 1))
  fi
done < <(jq -c '.sandboxes[]?' "$SEED_FILE")

existing_tools="$(curl "${CURL_OPTS[@]}" -f -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/tools" || die "failed to list tools")"
tool_created=0
tool_updated=0
tool_failed=0

while IFS= read -r tool_row; do
  tool_name="$(jq -r '.name' <<<"$tool_row")"
  tool_id="$(jq -r --arg n "$tool_name" '.[] | select(.name == $n) | .id' <<<"$existing_tools" | head -n1)"
  body="$(jq -c '
    {
      name,
      tool_type,
      description: (.description // ""),
      enabled: (.enabled // true),
      config: (.config // {})
    }
  ' <<<"$tool_row")"

  if [[ -n "$tool_id" && "$tool_id" != "null" ]]; then
    http_code="$(curl "${CURL_OPTS[@]}" -o /tmp/seed-tool-resp.json -w '%{http_code}' -b "$COOKIE_JAR" \
      -X PUT "${GRATIA_URL%/}/api/v1/tools/${tool_id}" \
      -H 'Content-Type: application/json' \
      -d "$body")"
    if [[ "$http_code" == "200" ]]; then
      echo "  Tool updated: $tool_name"
      tool_updated=$((tool_updated + 1))
    else
      detail="$(jq -r '.detail // .error // .message // empty' /tmp/seed-tool-resp.json 2>/dev/null || true)"
      echo "  Tool FAIL update: $tool_name (HTTP $http_code) ${detail:+$detail}" >&2
      tool_failed=$((tool_failed + 1))
    fi
    continue
  fi

  http_code="$(curl "${CURL_OPTS[@]}" -o /tmp/seed-tool-resp.json -w '%{http_code}' -b "$COOKIE_JAR" \
    -X POST "${GRATIA_URL%/}/api/v1/tools" \
    -H 'Content-Type: application/json' \
    -d "$body")"

  if [[ "$http_code" == "201" ]]; then
    echo "  Tool created: $tool_name"
    tool_created=$((tool_created + 1))
    existing_tools="$(curl "${CURL_OPTS[@]}" -f -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/tools")"
  else
    detail="$(jq -r '.detail // .error // .message // empty' /tmp/seed-tool-resp.json 2>/dev/null || true)"
    echo "  Tool FAIL: $tool_name (HTTP $http_code) ${detail:+$detail}" >&2
    tool_failed=$((tool_failed + 1))
  fi
done < <(jq -c '.tools[]?' "$SEED_FILE")

# Refresh tools list after upserts so bindings see latest ids.
existing_tools="$(curl "${CURL_OPTS[@]}" -f -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/tools" || die "failed to list tools")"
existing_tool_groups="$(curl "${CURL_OPTS[@]}" -f -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/tool-groups" || echo '[]')"

binding_failed=0
while IFS= read -r binding_row; do
  agent_indicator="$(jq -r '.agent_indicator' <<<"$binding_row")"
  agent_id="$(jq -r --arg ind "$agent_indicator" '.[] | select(.indicator == $ind) | .id' <<<"$existing_agents" | head -n1)"
  if [[ -z "$agent_id" || "$agent_id" == "null" ]]; then
    echo "  Agent tool binding skip: $agent_indicator (agent not imported — usually missing LLM credential)"
    continue
  fi
  tool_ids="$(jq -c --argjson toolsDb "$existing_tools" '
    [(.tools // [])[] as $toolName | ($toolsDb | map(select(.name == $toolName)) | .[0].id) // empty]
  ' <<<"$binding_row")"
  tool_group_ids="$(jq -c --argjson groupsDb "${existing_tool_groups:-[]}" '
    [(.tool_groups // [])[] as $slug |
      ($groupsDb | map(select(.slug == $slug)) | .[0].id) // empty]
  ' <<<"$binding_row")"
  if [[ "$(jq 'length' <<<"$tool_ids")" -eq 0 && "$(jq 'length' <<<"$tool_group_ids")" -eq 0 ]]; then
    echo "  Agent tool binding FAIL: no tools/groups resolved for $agent_indicator" >&2
    binding_failed=$((binding_failed + 1))
    continue
  fi
  body="$(jq -cn --argjson ids "$tool_ids" --argjson gids "$tool_group_ids" '{tool_ids: $ids, tool_group_ids: $gids}')"
  http_code="$(curl "${CURL_OPTS[@]}" -o /tmp/seed-tool-resp.json -w '%{http_code}' -b "$COOKIE_JAR" \
    -X PUT "${GRATIA_URL%/}/api/v1/agents/${agent_id}/tools" \
    -H 'Content-Type: application/json' \
    -d "$body")"
  if [[ "$http_code" == "200" ]]; then
    echo "  Agent tools set: $agent_indicator"
  else
    detail="$(jq -r '.detail // .error // .message // empty' /tmp/seed-tool-resp.json 2>/dev/null || true)"
    echo "  Agent tool binding FAIL: $agent_indicator (HTTP $http_code) ${detail:+$detail}" >&2
    binding_failed=$((binding_failed + 1))
  fi
done < <(jq -c '.agent_tools[]?' "$SEED_FILE")

datasource_created=0
datasource_skipped=0
datasource_failed=0
existing_datasources="$(curl "${CURL_OPTS[@]}" -f -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/datasources" || echo '[]')"

while IFS= read -r ds_row; do
  ds_name="$(jq -r '.name' <<<"$ds_row")"
  existing_id="$(jq -r --arg n "$ds_name" '.[] | select(.name == $n) | .id' <<<"$existing_datasources" | head -n1)"
  if [[ -n "$existing_id" && "$existing_id" != "null" ]]; then
    echo "  Datasource skip: $ds_name (exists)"
    datasource_skipped=$((datasource_skipped + 1))
    continue
  fi
  body="$(expand_seed_templates <<<"$ds_row")"
  http_code="$(curl "${CURL_OPTS[@]}" -o /tmp/seed-ds-resp.json -w '%{http_code}' -b "$COOKIE_JAR" \
    -X POST "${GRATIA_URL%/}/api/v1/datasources" \
    -H 'Content-Type: application/json' \
    -d "$body")"
  if [[ "$http_code" == "201" ]]; then
    echo "  Datasource created: $ds_name"
    datasource_created=$((datasource_created + 1))
    ds_id="$(jq -r '.id // empty' /tmp/seed-ds-resp.json)"
    if [[ -n "$ds_id" ]]; then
      probe_code="$(curl "${CURL_OPTS[@]}" -o /tmp/seed-ds-resp.json -w '%{http_code}' --max-time 25 -b "$COOKIE_JAR" \
        -X POST "${GRATIA_URL%/}/api/v1/datasources/${ds_id}/probe")"
      probe_msg="$(jq -r '.message // .detail // .error // empty' /tmp/seed-ds-resp.json 2>/dev/null || true)"
      echo "    probe HTTP $probe_code ${probe_msg:+($probe_msg)}"
    fi
    existing_datasources="$(curl "${CURL_OPTS[@]}" -f -b "$COOKIE_JAR" "${GRATIA_URL%/}/api/v1/datasources")"
  else
    detail="$(jq -r '.detail // .error // .message // empty' /tmp/seed-ds-resp.json 2>/dev/null || true)"
    echo "  Datasource FAIL: $ds_name (HTTP $http_code) ${detail:+$detail}" >&2
    datasource_failed=$((datasource_failed + 1))
  fi
done < <(jq -c '.datasources[]?' "$SEED_FILE")

echo "seed-import: done — providers: ${provider_created} created, ${provider_skipped} skipped, ${provider_failed} failed"
echo "              LLMs: ${llm_created} created, ${llm_skipped} skipped, ${llm_failed} failed"
echo "              knowledge: ${knowledge_created} created, ${knowledge_skipped} skipped, ${knowledge_failed} failed"
echo "              agents: ${agent_created} created, ${agent_skipped} skipped, ${agent_failed} failed"
echo "              mcp servers: ${mcp_created} created, ${mcp_skipped} skipped, ${mcp_failed} failed"
echo "              sandboxes: ${sandbox_created} created, ${sandbox_skipped} skipped, ${sandbox_failed} failed, publish_fail=${sandbox_publish_failed}"
echo "              commands: ${command_created} created, ${command_skipped} skipped, ${command_failed} failed"
echo "              tools: ${tool_created} created, ${tool_updated} updated, ${tool_failed} failed"
echo "              datasources: ${datasource_created} created, ${datasource_skipped} skipped, ${datasource_failed} failed"

if [[ "$provider_failed" -gt 0 || "$llm_failed" -gt 0 || "$agent_failed" -gt 0 || "$knowledge_failed" -gt 0 || "$mcp_failed" -gt 0 || "$sandbox_failed" -gt 0 || "$sandbox_publish_failed" -gt 0 || "$command_failed" -gt 0 || "$tool_failed" -gt 0 || "$binding_failed" -gt 0 || "$datasource_failed" -gt 0 ]]; then
  exit 1
fi

if [[ "$llm_missing_credential" -gt 0 ]]; then
  echo "seed-import: FAIL — ${llm_missing_credential} LLM(s) skipped because the provider has no API key. Set OPENROUTER_API_KEY and re-run." >&2
  exit 1
fi

echo "Agents: poc-echo, chat-assistant, code-assistant, support-rag, security-guard, support-supervisor"
echo "Chat model examples: agent:chat-assistant | agent:support-supervisor"
