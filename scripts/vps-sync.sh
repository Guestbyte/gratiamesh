#!/usr/bin/env bash
# Sync workspace → OVH test VPS (private repo; no git clone on host).
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
ENV_FILE="${VPS_SYNC_ENV:-$ROOT/.secrets/vps-ovh-test.env}"
REMOTE_DIR="${VPS_REMOTE_DIR:-gratiamesh}"

if [[ ! -f "$ENV_FILE" ]]; then
  echo "ERROR: missing $ENV_FILE (copy from .secrets/vps-ovh-test.env.example)" >&2
  exit 1
fi

set -a
# shellcheck source=/dev/null
source "$ENV_FILE"
set +a

: "${VPS_TEST_SSH:?VPS_TEST_SSH required in $ENV_FILE}"

if ! command -v rsync >/dev/null 2>&1; then
  echo "ERROR: rsync not installed" >&2
  exit 1
fi

RSYNC_SSH=(ssh -o StrictHostKeyChecking=accept-new)
if [[ -n "${SSHPASS:-}" ]] && command -v sshpass >/dev/null 2>&1; then
  export SSHPASS
  RSYNC_SSH=(sshpass -e ssh -o StrictHostKeyChecking=accept-new)
fi

DEST="${VPS_TEST_SSH}:${REMOTE_DIR}/"
echo "[vps-sync] → $DEST"

rsync -az --delete \
  -e "${RSYNC_SSH[*]}" \
  --exclude '.git/' \
  --exclude 'node_modules/' \
  --exclude 'gratia-frontend/dist/' \
  --exclude 'gratia-frontend/.astro/' \
  --exclude 'gratia-frontend/playwright-report/' \
  --exclude 'gratia-frontend/test-results/' \
  --exclude 'bin/' \
  --exclude '.gocache/' \
  --exclude '.gomodcache/' \
  --exclude '.docker-volumes/' \
  --exclude 'legacy/' \
  --exclude 'docs/private/' \
  --exclude '.secrets/vps-ovh-test.env' \
  --exclude '.secrets/*.txt' \
  --exclude '.env' \
  "$ROOT/" "$DEST"

echo "[vps-sync] done"
