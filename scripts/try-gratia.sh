#!/usr/bin/env bash
# GratiaMesh P0 — try in one command (bare Docker, no k3s).
#   curl -fsSL https://raw.githubusercontent.com/Guestbyte/gratiamesh/main/scripts/try-gratia.sh | bash
#   bash scripts/try-gratia.sh          # from a checkout
#   bash ~/.gratiamesh-try/src/scripts/try-gratia.sh down
set -euo pipefail

GRATIA_TRY_REPO="${GRATIA_TRY_REPO:-Guestbyte/gratiamesh}"
GRATIA_TRY_REF="${GRATIA_TRY_REF:-main}"
GRATIA_TRY_DIR="${GRATIA_TRY_DIR:-${HOME}/.gratiamesh-try/src}"
GRATIA_TRY_RAW_BASE="${GRATIA_TRY_RAW_BASE:-https://raw.githubusercontent.com/${GRATIA_TRY_REPO}/${GRATIA_TRY_REF}}"
# Compose files and the few configs they mount. No git clone.
TRY_BUNDLE_FILES=(
  scripts/try-gratia.sh
  deploy/bare/docker-compose.deps.yml
  deploy/bare/docker-compose.api.yml
  deploy/bare/docker-compose.try.yml
  deploy/bare/env.dev.example
  deploy/bare/scripts/prepare_env.py
  deploy/bare/scripts/memory-secrets.sh
  deploy/bare/postgres/init/01-extensions.sql
  deploy/bare/bifrost/config.json
  deploy/bare/seaweedfs/s3.json
)
USED_REMOTE_BUNDLE=0
GRATIA_TRY_MIN_RAM_MB="${GRATIA_TRY_MIN_RAM_MB:-3500}"
GRATIA_TRY_MIN_DISK_GB="${GRATIA_TRY_MIN_DISK_GB:-15}"
GRATIA_LOGIN_URL="${GRATIA_LOGIN_URL:-http://127.0.0.1:8080/v2/login}"

ACTION="${1:-up}"
if [[ "${ACTION}" != "up" && "${ACTION}" != "down" && "${ACTION}" != "status" ]]; then
  echo "[try-gratia] usage: $0 [up|down|status]" >&2
  exit 2
fi

log() { echo "[try-gratia] $*" >&2; }
die() { log "ERROR: $*"; exit 1; }

need_cmd() {
  command -v "$1" >/dev/null 2>&1 || die "missing required command: $1"
}

# True when this process is not already sitting in a GratiaMesh checkout.
needs_remote_bundle() {
  if [[ -n "${GRATIA_TRY_REPO_PATH:-}" ]]; then
    return 1
  fi
  local src="${BASH_SOURCE[0]:-$0}"
  local here root
  here="$(cd "$(dirname "${src}")" 2>/dev/null && pwd || true)"
  if [[ -z "${here}" ]]; then
    return 0
  fi
  root="$(cd "${here}/.." 2>/dev/null && pwd || true)"
  if [[ -n "${root}" && -f "${root}/deploy/bare/docker-compose.deps.yml" ]]; then
    return 1
  fi
  return 0
}

fetch_try_bundle() {
  local dest="$1"
  local stage rel base
  need_cmd curl
  base="${GRATIA_TRY_RAW_BASE%/}"
  stage="$(mktemp -d)"
  log "fetching Compose files with curl from ${base}"
  for rel in "${TRY_BUNDLE_FILES[@]}"; do
    mkdir -p "${stage}/$(dirname "${rel}")"
    curl -fsSL "${base}/${rel}" -o "${stage}/${rel}"
  done
  chmod +x "${stage}/scripts/try-gratia.sh" "${stage}/deploy/bare/scripts/memory-secrets.sh"
  mkdir -p "${dest}"
  cp -a "${stage}/." "${dest}/"
  rm -rf "${stage}"
  USED_REMOTE_BUNDLE=1
}

print_requirements() {
  log "machine requirements (checked before ${ACTION} does any work):"
  log "  Docker Engine with the daemon running"
  log "  Docker Compose v2 (docker compose version)"
  log "  curl, to download the Compose files (no git clone)"
  log "  python3 and openssl"
  log "  ${GRATIA_TRY_MIN_RAM_MB} MiB effective memory (available RAM + half of free swap)"
  log "  ${GRATIA_TRY_MIN_DISK_GB} GiB free under ${HOME}"
  log "  ports while the stack is up: 5432, 8080, 8333, 18080, 49374"
}

preflight() {
  local -a errors=()
  print_requirements

  if ! command -v docker >/dev/null 2>&1; then
    errors+=("Docker Engine is not installed")
  elif ! docker info >/dev/null 2>&1; then
    errors+=("Docker is installed but the daemon is not running")
  elif ! docker compose version >/dev/null 2>&1; then
    errors+=("Docker Compose v2 is required (docker compose version)")
  fi

  if [[ "${ACTION}" != "up" ]]; then
    if ((${#errors[@]})); then
      local err
      for err in "${errors[@]}"; do log "ERROR: ${err}"; done
      exit 1
    fi
    log "machine requirements satisfied"
    return 0
  fi

  local os
  os="$(uname -s 2>/dev/null || echo unknown)"
  case "${os}" in
    Linux) ;;
    Darwin)
      log "macOS detected — Docker Desktop needs at least 4 GiB of memory allocated"
      ;;
    *)
      log "WARN: untested OS (${os}); Ubuntu is the supported try path"
      ;;
  esac

  if needs_remote_bundle && ! command -v curl >/dev/null 2>&1; then
    errors+=("curl is required to download the Compose files into ${GRATIA_TRY_DIR}")
  fi
  if ! command -v python3 >/dev/null 2>&1; then
    errors+=("python3 is required to prepare deploy/bare/.env")
  fi
  if ! command -v openssl >/dev/null 2>&1; then
    errors+=("openssl is required to generate the ai-memory token")
  fi

  local ram_mb=0 swap_mb=0 effective_mb=0 avail_gb=0
  ram_mb="$(awk '/MemAvailable:/ {print int($2/1024)}' /proc/meminfo 2>/dev/null || echo 0)"
  swap_mb="$(awk '/SwapFree:/ {print int($2/1024)}' /proc/meminfo 2>/dev/null || echo 0)"
  effective_mb=$((ram_mb + swap_mb / 2))
  if [[ "${ram_mb}" -gt 0 && "${effective_mb}" -lt "${GRATIA_TRY_MIN_RAM_MB}" ]]; then
    errors+=("need at least ${GRATIA_TRY_MIN_RAM_MB} MiB effective memory (RAM≈${ram_mb} MiB + half swap≈$((swap_mb / 2)) MiB). Add swap or free memory.")
  elif [[ "${ram_mb}" -gt 0 && "${ram_mb}" -lt "${GRATIA_TRY_MIN_RAM_MB}" && "${swap_mb}" -ge 1024 ]]; then
    log "RAM is below ${GRATIA_TRY_MIN_RAM_MB} MiB (≈${ram_mb} MiB) and free swap is ≈${swap_mb} MiB — continuing"
  fi

  avail_gb="$(df -BG --output=avail "${HOME}" 2>/dev/null | tail -1 | tr -dc '0-9' || echo 99)"
  if [[ -z "${avail_gb}" ]]; then
    avail_gb=99
  fi
  if [[ "${avail_gb}" -lt "${GRATIA_TRY_MIN_DISK_GB}" ]]; then
    errors+=("need at least ${GRATIA_TRY_MIN_DISK_GB} GiB free disk under ${HOME} (about ${avail_gb} GiB free)")
  fi

  if ((${#errors[@]})); then
    local err
    for err in "${errors[@]}"; do log "ERROR: ${err}"; done
    exit 1
  fi
  log "machine requirements satisfied (RAM≈${ram_mb} MiB, swap free≈${swap_mb} MiB, disk free≈${avail_gb} GiB)"
}

script_dir() {
  local src="${BASH_SOURCE[0]:-$0}"
  cd "$(dirname "${src}")" && pwd
}

resolve_repo_root() {
  if [[ -n "${GRATIA_TRY_REPO_PATH:-}" ]]; then
    local root="${GRATIA_TRY_REPO_PATH}"
    [[ -d "${root}/deploy/bare" ]] || die "GRATIA_TRY_REPO_PATH invalid (no deploy/bare): ${root}"
    echo "${root}"
    return
  fi
  local here root
  here="$(script_dir)"
  root="$(cd "${here}/.." && pwd)"
  if [[ -f "${root}/deploy/bare/docker-compose.deps.yml" ]]; then
    echo "${root}"
    return
  fi
  echo ""
}

ensure_repo() {
  local root
  root="$(resolve_repo_root)"
  if [[ -n "${root}" ]]; then
    log "using checkout at ${root}"
    echo "${root}"
    return
  fi
  if [[ "${ACTION}" != "up" && -f "${GRATIA_TRY_DIR}/deploy/bare/docker-compose.deps.yml" ]]; then
    log "using Compose files in ${GRATIA_TRY_DIR}"
    USED_REMOTE_BUNDLE=1
    echo "${GRATIA_TRY_DIR}"
    return
  fi
  fetch_try_bundle "${GRATIA_TRY_DIR}"
  log "Compose files saved in ${GRATIA_TRY_DIR}"
  echo "${GRATIA_TRY_DIR}"
}

bare_dir() {
  echo "$(ensure_repo)/deploy/bare"
}

COMPOSE_TRY=(docker compose --profile memory -f docker-compose.deps.yml -f docker-compose.api.yml -f docker-compose.try.yml --env-file .env)

wait_deps() {
  local bare="$1"
  log "waiting for postgres…"
  local i
  for i in $(seq 1 60); do
    docker exec gratiamesh-postgres pg_isready -U gratiamesh -d gratiamesh >/dev/null 2>&1 && break
    sleep 1
  done
  docker exec gratiamesh-postgres pg_isready -U gratiamesh -d gratiamesh

  log "waiting for bifrost…"
  for i in $(seq 1 40); do
    curl -fsS http://127.0.0.1:18080/v1/models >/dev/null 2>&1 && break
    sleep 2
  done
  curl -fsS http://127.0.0.1:18080/v1/models >/dev/null

  log "waiting for ai-memory…"
  for i in $(seq 1 40); do
    docker exec gratiamesh-ai-memory ai-memory status >/dev/null 2>&1 && break
    sleep 2
  done
  docker exec gratiamesh-ai-memory ai-memory status
}

wait_api() {
  log "waiting for api /health…"
  local i ok=0
  for i in $(seq 1 240); do
    if curl -fsS http://127.0.0.1:8080/health >/dev/null 2>&1; then ok=1; break; fi
    sleep 3
  done
  if [[ "${ok}" != "1" ]]; then
    docker logs gratiamesh-api 2>&1 | tail -40 || true
    die "api /health not ready — check: docker logs gratiamesh-api"
  fi
  curl -fsS http://127.0.0.1:8080/health
  echo
}

cmd_up() {
  preflight
  local bare
  bare="$(bare_dir)"
  need_cmd python3
  log "preparing deploy/bare/.env"
  python3 "${bare}/scripts/prepare_env.py"
  log "preparing ai-memory credentials"
  bash "${bare}/scripts/memory-secrets.sh"
  log "pulling images, then starting postgres, bifrost, seaweedfs, ai-memory, api, and worker…"
  (
    cd "${bare}"
    "${COMPOSE_TRY[@]}" pull
    "${COMPOSE_TRY[@]}" up -d
  )
  wait_deps "${bare}"
  wait_api
  log "ready"
  local stop_cmd="bash ${GRATIA_TRY_DIR}/scripts/try-gratia.sh down"
  if [[ "${USED_REMOTE_BUNDLE}" != "1" ]] && { [[ -n "${GRATIA_TRY_REPO_PATH:-}" ]] || [[ -f "$(script_dir)/../Makefile" ]]; }; then
    stop_cmd="make try-gratia-down"
  fi
  echo ""
  echo "  Console    ${GRATIA_LOGIN_URL}"
  echo "  Health     http://127.0.0.1:8080/health"
  echo "  ai-memory  http://127.0.0.1:49374"
  echo "  Login      root / root  (change after first login)"
  echo ""
  echo "  Stop:      ${stop_cmd}"
  echo "  Logs:      cd ${bare} && ${COMPOSE_TRY[*]} logs -f api worker ai-memory"
}

cmd_down() {
  preflight
  local bare
  bare="$(bare_dir)"
  if [[ ! -f "${bare}/.env" ]]; then
    log "no ${bare}/.env — nothing to stop"
    exit 0
  fi
  (
    cd "${bare}"
    "${COMPOSE_TRY[@]}" down --remove-orphans
  )
  log "stopped (volumes kept — postgres, seaweedfs, and ai-memory data persist)"
}

cmd_status() {
  preflight
  curl -fsS http://127.0.0.1:8080/health 2>/dev/null && echo || echo "api: not healthy on :8080"
  docker ps --filter name=gratiamesh- --format 'table {{.Names}}\t{{.Status}}' 2>/dev/null || true
}

case "${ACTION}" in
  up) cmd_up ;;
  down) cmd_down ;;
  status) cmd_status ;;
esac
