#!/usr/bin/env bash
# ============================================================================
# import-image.sh — Importa una imagen Docker local al containerd de k3s.
# ============================================================================
# k3s usa containerd embebido. Para que un pod use una imagen local, hay que
# importarla via `k3s ctr image import` (equivalente a `docker load`).
# ============================================================================
set -euo pipefail

if [ $# -lt 1 ]; then
    echo "Uso: $0 <imagen>[:tag]"
    echo "Ej:  $0 gratiamesh-dev:dev"
    exit 1
fi

IMAGE="$1"

if ! command -v k3s >/dev/null 2>&1; then
    echo "k3s no encontrado. Ejecuta install.sh primero."
    exit 1
fi

# Save Docker image a un tar
TMPTAR=$(mktemp /tmp/gratiamesh-image-XXXXX.tar)
trap "rm -f $TMPTAR" EXIT

echo "==> Saving Docker image $IMAGE to $TMPTAR..."
docker save "$IMAGE" -o "$TMPTAR"

echo "==> Importing into k3s containerd..."
sudo k3s ctr image import "$TMPTAR"

echo "==> Done. Image $IMAGE available in k3s."
echo "    Verify: sudo k3s ctr images ls | grep $IMAGE"
