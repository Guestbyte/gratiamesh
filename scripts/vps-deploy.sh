#!/usr/bin/env bash
# Sync + rebuild (optional embed) + restart host api/worker on VPS.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
WITH_EMBED="${VPS_DEPLOY_EMBED:-1}"
GOARCHES="${GOARCHES:-amd64}"
VERSION="$(cat "$ROOT/VERSION" 2>/dev/null || echo dev)"

"$ROOT/scripts/vps-sync.sh"

ENV_FILE="${VPS_SYNC_ENV:-$ROOT/.secrets/vps-ovh-test.env}"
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

REMOTE_CMD="set -euo pipefail
export PATH=\"\$HOME/sdk/go1.26.10/bin:\$HOME/.nvm/versions/node/v22.12.0/bin:\$PATH\"
cd ~/gratiamesh
"

if [[ "$WITH_EMBED" == 1 ]]; then
  REMOTE_CMD+="VERSION=$VERSION make frontend-embed GOARCHES=$GOARCHES build-binaries
"
else
  REMOTE_CMD+="VERSION=$VERSION GOARCHES=$GOARCHES make build-binaries
"
fi

REMOTE_CMD+="make -C deploy/bare bare-host-restart
make -C deploy/bare bare-caddy-public-down bare-caddy-public-up
"

echo "[vps-deploy] remote build VERSION=$VERSION (embed=$WITH_EMBED) + bare-host-restart + caddy reload…"
"${SSH[@]}" bash -lc "$REMOTE_CMD"
echo "[vps-deploy] done"
