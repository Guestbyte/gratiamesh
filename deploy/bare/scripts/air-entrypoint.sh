#!/bin/sh
# Air hot-reload entrypoint for bare compose DEV (parity with k3s-dev Helm helper).
set -e
# poppler-utils: pdftotext / pdftoppm (same as k3s air pods)
apk add --no-cache git wget poppler-utils 2>/dev/null || true
export PATH="${PATH}:/go/bin"
AIR_VERSION="${AIR_VERSION:-v1.65.0}"
if ! command -v air >/dev/null 2>&1; then
  echo "Installing air ${AIR_VERSION}..."
  go install "github.com/air-verse/air@${AIR_VERSION}"
fi
cd /app
case "${GRATIA_ROLE}" in
  worker) AIR_CFG=".air.worker.toml" ;;
  *) AIR_CFG=".air.toml" ;;
esac
echo "Starting air (watch /app, role=${GRATIA_ROLE}, config ${AIR_CFG})..."
exec air -c "${AIR_CFG}"
