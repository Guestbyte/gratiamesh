#!/usr/bin/env bash
# GratiaMesh P0 — try in one command (bare Docker, no k3s).
#   curl -fsSL https://raw.githubusercontent.com/Guestbyte/gratiamesh/main/scripts/try-gratia.sh | bash
#   bash scripts/try-gratia.sh          # from a clone
#   GRATIA_TRY_REPO_PATH=/path bash scripts/try-gratia.sh down
set -euo pipefail

GRATIA_TRY_REPO="${GRATIA_TRY_REPO:-Guestbyte/gratiamesh}"
GRATIA_TRY_REF="${GRATIA_TRY_REF:-main}"
GRATIA_TRY_DIR="${GRATIA_TRY_DIR:-${HOME}/.gratiamesh-try/src}"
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

preflight() {
  need_cmd docker
  if ! docker compose version >/dev/null 2>&1; then
    die "Docker Compose v2 required (docker compose version)"
  fi
  if [[ "${ACTION}" == "up" ]]; then
    local os
    os="$(uname -s 2>/dev/null || echo unknown)"
    case "${os}" in
      Linux) ;;
      Darwin)
        log "macOS detected — ensure Docker Desktop has ≥4 GiB memory allocated"
        ;;
      *)
        log "WARN: untested OS (${os}); Linux is recommended"
        ;;
    esac
    local ram_mb swap_mb effective_mb
    ram_mb="$(awk '/MemAvailable:/ {print int($2/1024)}' /proc/meminfo 2>/dev/null || echo 0)"
    swap_mb="$(awk '/SwapFree:/ {print int($2/1024)}' /proc/meminfo 2>/dev/null || echo 0)"
    effective_mb=$((ram_mb + swap_mb / 2))
    if [[ "${ram_mb}" -gt 0 && "${effective_mb}" -lt "${GRATIA_TRY_MIN_RAM_MB}" ]]; then
      die "need at least ${GRATIA_TRY_MIN_RAM_MB} MiB effective memory (RAM≈${ram_mb} MiB + half swap≈$((swap_mb / 2)) MiB). Add swap or free memory."
    fi
    if [[ "${ram_mb}" -gt 0 && "${ram_mb}" -lt "${GRATIA_TRY_MIN_RAM_MB}" && "${swap_mb}" -ge 1024 ]]; then
      log "RAM below ${GRATIA_TRY_MIN_RAM_MB} MiB (≈${ram_mb} MiB) but swap free ≈${swap_mb} MiB — continuing (Docker build may be slow)"
    fi
    local avail_gb
    avail_gb="$(df -BG --output=avail "${HOME}" 2>/dev/null | tail -1 | tr -dc '0-9' || echo 99)"
    if [[ "${avail_gb}" -lt "${GRATIA_TRY_MIN_DISK_GB}" ]]; then
      die "need at least ${GRATIA_TRY_MIN_DISK_GB} GiB free disk under ${HOME}"
    fi
  fi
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
    log "using repo at ${root}"
    echo "${root}"
    return
  fi
  need_cmd git
  if [[ ! -d "${GRATIA_TRY_DIR}/.git" ]]; then
    log "cloning ${GRATIA_TRY_REPO} (${GRATIA_TRY_REF}) into ${GRATIA_TRY_DIR}…"
    mkdir -p "$(dirname "${GRATIA_TRY_DIR}")"
    git clone --depth 1 --branch "${GRATIA_TRY_REF}" \
      "https://github.com/${GRATIA_TRY_REPO}.git" "${GRATIA_TRY_DIR}"
  else
    log "refreshing shallow clone in ${GRATIA_TRY_DIR}…"
    git -C "${GRATIA_TRY_DIR}" fetch --depth 1 origin "${GRATIA_TRY_REF}" 2>/dev/null || true
    git -C "${GRATIA_TRY_DIR}" checkout -q "${GRATIA_TRY_REF}" 2>/dev/null || true
    git -C "${GRATIA_TRY_DIR}" pull --ff-only origin "${GRATIA_TRY_REF}" 2>/dev/null || true
  fi
  echo "${GRATIA_TRY_DIR}"
}

bare_dir() {
  echo "$(ensure_repo)/deploy/bare"
}

COMPOSE_TRY_FILES="-f docker-compose.deps.yml -f docker-compose.api.yml -f docker-compose.try.yml"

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
  log "pulling api and worker from Docker Hub, then starting the stack…"
  (
    cd "${bare}"
    docker compose ${COMPOSE_TRY_FILES} --env-file .env pull
    docker compose ${COMPOSE_TRY_FILES} --env-file .env up -d
  )
  wait_deps "${bare}"
  wait_api
  log "ready"
  echo ""
  echo "  Console  ${GRATIA_LOGIN_URL}"
  echo "  Health   http://127.0.0.1:8080/health"
  echo "  Login    root / root  (change after first login)"
  echo ""
  echo "  Stop:    bash scripts/try-gratia.sh down"
  echo "  Logs:    cd deploy/bare && docker compose ${COMPOSE_TRY_FILES} logs -f api worker"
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
    docker compose ${COMPOSE_TRY_FILES} --env-file .env down --remove-orphans
  )
  log "stopped (volumes kept — postgres data persists)"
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
