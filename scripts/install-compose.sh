#!/usr/bin/env bash
# GratiaMesh — Docker Compose install (local HTTP or public HTTPS via Caddy).
#   curl -fsSL https://raw.githubusercontent.com/Guestbyte/gratiamesh/main/scripts/install-compose.sh -o install-compose.sh
#   chmod +x install-compose.sh && ./install-compose.sh up
set -euo pipefail

GRATIA_COMPOSE_REPO="${GRATIA_COMPOSE_REPO:-Guestbyte/gratiamesh}"
GRATIA_COMPOSE_REF="${GRATIA_COMPOSE_REF:-main}"
GRATIA_COMPOSE_DIR="${GRATIA_COMPOSE_DIR:-${HOME}/gratiamesh-compose}"
GRATIA_COMPOSE_RAW="${GRATIA_COMPOSE_RAW:-https://raw.githubusercontent.com/${GRATIA_COMPOSE_REPO}/${GRATIA_COMPOSE_REF}}"
GRATIA_COMPOSE_MIN_RAM_MB="${GRATIA_COMPOSE_MIN_RAM_MB:-3500}"
GRATIA_COMPOSE_MIN_DISK_GB="${GRATIA_COMPOSE_MIN_DISK_GB:-15}"

ACTION="${1:-up}"
PUBLIC="${GRATIA_COMPOSE_PUBLIC:-0}"
if [[ "${2:-}" == "--public" || "${GRATIA_COMPOSE_PUBLIC:-}" == "1" ]]; then
  PUBLIC=1
fi

log() { echo "[gratia-compose] $*" >&2; }
die() { log "ERROR: $*"; exit 1; }

need_cmd() {
  command -v "$1" >/dev/null 2>&1 || die "missing required command: $1"
}

script_dir() {
  local src="${BASH_SOURCE[0]:-$0}"
  cd "$(dirname "${src}")" && pwd
}

checkout_compose_file() {
  local root
  root="$(cd "$(script_dir)/.." && pwd)"
  if [[ -f "${root}/deploy/compose/docker-compose.yml" ]]; then
    echo "${root}/deploy/compose/docker-compose.yml"
    return
  fi
  echo ""
}

preflight() {
  need_cmd docker
  need_cmd curl
  need_cmd openssl
  docker compose version >/dev/null 2>&1 || die "Docker Compose v2 required"
  docker info >/dev/null 2>&1 || die "Docker daemon is not running"
  if [[ "${ACTION}" == "up" ]]; then
    local ram_mb swap_mb effective_mb avail_gb
    ram_mb="$(awk '/MemAvailable:/ {print int($2/1024)}' /proc/meminfo 2>/dev/null || echo 0)"
    swap_mb="$(awk '/SwapFree:/ {print int($2/1024)}' /proc/meminfo 2>/dev/null || echo 0)"
    effective_mb=$((ram_mb + swap_mb / 2))
    if [[ "${ram_mb}" -gt 0 && "${effective_mb}" -lt "${GRATIA_COMPOSE_MIN_RAM_MB}" ]]; then
      die "need at least ${GRATIA_COMPOSE_MIN_RAM_MB} MiB effective memory"
    fi
    avail_gb="$(df -BG --output=avail "${HOME}" 2>/dev/null | tail -1 | tr -dc '0-9' || echo 99)"
    if [[ "${avail_gb}" -lt "${GRATIA_COMPOSE_MIN_DISK_GB}" ]]; then
      die "need at least ${GRATIA_COMPOSE_MIN_DISK_GB} GiB free under ${HOME}"
    fi
  fi
}

ensure_bundle() {
  local checkout file
  checkout="$(checkout_compose_file)"
  mkdir -p "${GRATIA_COMPOSE_DIR}"
  if [[ -n "${checkout}" ]]; then
    cp "${checkout}" "${GRATIA_COMPOSE_DIR}/docker-compose.yml"
    if [[ -f "$(dirname "${checkout}")/.env.example" ]]; then
      cp "$(dirname "${checkout}")/.env.example" "${GRATIA_COMPOSE_DIR}/.env.example"
    fi
    return
  fi
  log "downloading docker-compose.yml from ${GRATIA_COMPOSE_RAW}"
  curl -fsSL "${GRATIA_COMPOSE_RAW}/deploy/compose/docker-compose.yml" -o "${GRATIA_COMPOSE_DIR}/docker-compose.yml"
  curl -fsSL "${GRATIA_COMPOSE_RAW}/deploy/compose/.env.example" -o "${GRATIA_COMPOSE_DIR}/.env.example" || true
}

write_local_env() {
  local env="${GRATIA_COMPOSE_DIR}/.env"
  cat <<EOF >"${env}"
JWT_SECRET=$(openssl rand -base64 32)
GRATIA_MCP_PUBLISH_KEY=$(openssl rand -hex 24)
AI_MEMORY_ROOT_TOKEN=aim_$(openssl rand -hex 24)
AI_MEMORY_TOKEN_PEPPER=$(openssl rand -base64 32)
GRATIA_COOKIE_SECURE=false
GRATIA_PUBLIC_BASE_URL=http://127.0.0.1:8080
EOF
  chmod 600 "${env}"
  log "wrote ${env} for local HTTP"
}

ensure_env() {
  local env="${GRATIA_COMPOSE_DIR}/.env"
  if [[ -f "${env}" ]]; then
    return
  fi
  if [[ "${PUBLIC}" == "1" ]]; then
    die "create ${env} first (see deploy/compose/.env.example for public VPS settings)"
  fi
  write_local_env
}

uses_public_profile() {
  [[ "${PUBLIC}" == "1" ]] && return 0
  [[ -f "${GRATIA_COMPOSE_DIR}/.env" ]] && grep -q '^GRATIA_PUBLIC_HOST=' "${GRATIA_COMPOSE_DIR}/.env"
}

compose_cmd() {
  local -a profiles=(--profile memory)
  if uses_public_profile; then
    profiles+=(--profile public)
  fi
  (
    cd "${GRATIA_COMPOSE_DIR}"
    docker compose -f docker-compose.yml --env-file .env "${profiles[@]}" "$@"
  )
}

cmd_up() {
  preflight
  ensure_bundle
  ensure_env
  log "pulling images and starting stack in ${GRATIA_COMPOSE_DIR}"
  compose_cmd pull
  compose_cmd up -d
  log "waiting for /health"
  local i ok=0 url
  if uses_public_profile && [[ -f "${GRATIA_COMPOSE_DIR}/.env" ]]; then
    # shellcheck disable=SC1090
    set -a && source "${GRATIA_COMPOSE_DIR}/.env" && set +a
    url="${GRATIA_PUBLIC_BASE_URL:-https://${GRATIA_PUBLIC_HOST:-localhost}}/health"
  else
    url="http://127.0.0.1:8080/health"
  fi
  for i in $(seq 1 120); do
    if curl -fsS "${url}" >/dev/null 2>&1; then ok=1; break; fi
    sleep 3
  done
  if [[ "${ok}" != "1" ]]; then
    compose_cmd logs --tail 40 api caddy || true
    die "health check failed at ${url}"
  fi
  curl -fsS "${url}"
  echo
  log "ready"
  if uses_public_profile && [[ -f "${GRATIA_COMPOSE_DIR}/.env" ]]; then
    # shellcheck disable=SC1090
    set -a && source "${GRATIA_COMPOSE_DIR}/.env" && set +a
    echo "  Console  ${GRATIA_PUBLIC_BASE_URL:-https://${GRATIA_PUBLIC_HOST}}/v2/login"
  else
    echo "  Console  http://127.0.0.1:8080/v2/login"
  fi
  echo "  Stop     GRATIA_COMPOSE_DIR=${GRATIA_COMPOSE_DIR} $0 down"
}

cmd_down() {
  preflight
  [[ -f "${GRATIA_COMPOSE_DIR}/docker-compose.yml" ]] || die "no install in ${GRATIA_COMPOSE_DIR}"
  local wipe="${GRATIA_COMPOSE_WIPE:-0}"
  if [[ "${2:-}" == "--wipe" ]]; then wipe=1; fi
  if [[ "${wipe}" == "1" ]]; then
    compose_cmd down -v --remove-orphans
    log "stopped and removed volumes"
  else
    compose_cmd down --remove-orphans
    log "stopped (volumes kept)"
  fi
}

cmd_status() {
  preflight
  curl -fsS http://127.0.0.1:8080/health 2>/dev/null && echo || echo "api: not healthy on loopback :8080"
  docker ps --filter name=gratiamesh- --format 'table {{.Names}}\t{{.Status}}' 2>/dev/null || true
}

case "${ACTION}" in
  up) cmd_up ;;
  down) cmd_down "$@" ;;
  status) cmd_status ;;
  *)
    echo "usage: $0 [up|down|status] [--public]  (down: add --wipe to delete volumes)" >&2
    exit 2
    ;;
esac
