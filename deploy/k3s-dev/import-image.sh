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
if sudo -n k3s ctr images import "$TMPTAR" 2>/dev/null; then
  :
elif [ -f "$(dirname "$0")/import-image-job.yaml" ]; then
  BASENAME=$(basename "$TMPTAR")
  cp "$TMPTAR" "/tmp/$BASENAME"
  echo "==> sudo unavailable; using privileged import Job (nsenter)..."
  KUBECONFIG="${KUBECONFIG:-$HOME/.kube/config}" kubectl delete job gratiamesh-image-import -n kube-system --ignore-not-found >/dev/null 2>&1 || true
  KUBECONFIG="${KUBECONFIG:-$HOME/.kube/config}" kubectl apply -f "$(dirname "$0")/import-image-job.yaml"
  KUBECONFIG="${KUBECONFIG:-$HOME/.kube/config}" kubectl wait --for=condition=complete job/gratiamesh-image-import -n kube-system --timeout=300s
else
  echo "Error: need passwordless sudo for 'k3s ctr images import' or import-image-job.yaml"
  exit 1
fi

echo "==> Done. Image $IMAGE available in k3s."
echo "    Verify: sudo k3s ctr images ls | grep $IMAGE"
