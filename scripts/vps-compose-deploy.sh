#!/usr/bin/env bash
# Sync repo, build api/worker images on VPS, update ~/gratiamesh-compose, recreate stack.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
VERSION="$(cat "$ROOT/VERSION" 2>/dev/null || echo dev)"
ENV_FILE="${VPS_SYNC_ENV:-$ROOT/.secrets/vps-ovh-test.env}"

"$ROOT/scripts/vps-sync.sh"

set -a
# shellcheck source=/dev/null
source "$ENV_FILE"
set +a
: "${VPS_TEST_SSH:?}"

SSH=(ssh -o StrictHostKeyChecking=accept-new "${VPS_TEST_SSH}")
if [[ -n "${SSHPASS:-}" ]] && command -v sshpass >/dev/null 2>&1; then
  export SSHPASS
  SSH=(sshpass -e ssh -o StrictHostKeyChecking=accept-new "${VPS_TEST_SSH}")
fi

echo "[vps-compose-deploy] copying compose file + override (VERSION=$VERSION)…"
SCP=(scp -o StrictHostKeyChecking=accept-new)
if [[ -n "${SSHPASS:-}" ]] && command -v sshpass >/dev/null 2>&1; then
  export SSHPASS
  SCP=(sshpass -e scp -o StrictHostKeyChecking=accept-new)
fi
"${SCP[@]}" \
  "$ROOT/deploy/compose/docker-compose.yml" \
  "${VPS_TEST_SSH}:gratiamesh-compose/docker-compose.yml"

"${SSH[@]}" bash -s "$VERSION" <<'REMOTE'
set -euo pipefail
VERSION="$1"
COMPOSE="$HOME/gratiamesh-compose"
cat > "$COMPOSE/docker-compose.override.yml" <<EOF
services:
  api:
    image: gratiamesh-api:${VERSION}
    pull_policy: never
  worker:
    image: gratiamesh-worker:${VERSION}
    pull_policy: never
  sandbox-operator:
    image: gratiamesh-sandbox-operator:bundle-fix
    pull_policy: never
  caddy:
    volumes:
      - ${HOME}/gratiamesh/landing:/srv/landing:ro
EOF
export PATH="$HOME/sdk/go1.26.10/bin:$HOME/.nvm/versions/node/v22.12.0/bin:$PATH"
cd ~/gratiamesh
VERSION="$VERSION" IMAGE_TAG="$VERSION" make frontend-embed docker-build-api docker-build-worker
cd "$COMPOSE"
docker compose --profile memory --profile public --profile sandbox up -d api worker caddy
echo "[vps-compose-deploy] $(curl -fsS https://gratiamesh.com/api/v1/version 2>/dev/null || curl -fsS http://127.0.0.1:8080/api/v1/version)"
REMOTE

echo "[vps-compose-deploy] done"
