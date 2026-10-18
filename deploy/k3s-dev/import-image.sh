#!/usr/bin/env bash
# ============================================================================
# import-image.sh — Importa una imagen Docker local al containerd de k3s.
# ============================================================================
# k3s usa containerd embebido. Para que un pod use una imagen local, hay que
# importarla via `k3s ctr image import` (equivalente a `docker load`).
# ============================================================================
set -euo pipefail

if [ $# -lt 1 ]; then
    echo "Uso: $0 <imagen>[:tag] [imagen2...]"
    echo "Ej:  $0 gratiamesh-api:latest"
    exit 1
fi

IMAGES=("$@")

if ! command -v k3s >/dev/null 2>&1; then
    echo "k3s no encontrado. Ejecuta install.sh primero."
    exit 1
fi

# Fixed path for the privileged Job fallback (must match import-image-job.yaml).
IMPORT_TAR=/tmp/gratiamesh-import.tar
rm -f "$IMPORT_TAR"

echo "==> Saving Docker image(s) ${IMAGES[*]} to $IMPORT_TAR..."
docker save "${IMAGES[@]}" -o "$IMPORT_TAR"

echo "==> Importing into k3s containerd..."
if sudo -n k3s ctr images import "$IMPORT_TAR" 2>/dev/null; then
  :
elif [ -f "$(dirname "$0")/import-image-job.yaml" ]; then
  echo "==> sudo unavailable; using privileged import Job (nsenter)..."
  KUBECONFIG="${KUBECONFIG:-$HOME/.kube/config}" kubectl delete job gratiamesh-image-import -n kube-system --ignore-not-found >/dev/null 2>&1 || true
  KUBECONFIG="${KUBECONFIG:-$HOME/.kube/config}" kubectl apply -f "$(dirname "$0")/import-image-job.yaml"
  KUBECONFIG="${KUBECONFIG:-$HOME/.kube/config}" kubectl wait --for=condition=complete job/gratiamesh-image-import -n kube-system --timeout=300s
else
  echo "Error: need passwordless sudo for 'k3s ctr images import' or import-image-job.yaml"
  exit 1
fi

echo "==> Done. Image(s) available in k3s: ${IMAGES[*]}"
echo "    Verify: sudo k3s ctr images ls | grep gratiamesh"
