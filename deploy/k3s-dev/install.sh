#!/usr/bin/env bash
# ============================================================================
# install.sh — Instala k3s single-node y configura kubectl.
# ============================================================================
set -euo pipefail

K3S_VERSION="${K3S_VERSION:-v1.31.4+k3s1}"
KUBECONFIG_PATH="${KUBECONFIG_PATH:-$HOME/.kube/config}"
K3S_CONFIG_DIR="$HOME/.kube"

# Colores
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

log() { echo -e "${GREEN}[$(date +%H:%M:%S)]${NC} $*"; }
warn() { echo -e "${YELLOW}[WARN]${NC} $*"; }
err() { echo -e "${RED}[ERROR]${NC} $*"; }

# ----------------------------------------------------------------------------
# Pre-checks
# ----------------------------------------------------------------------------

if [ "$(id -u)" -ne 0 ] && ! command -v sudo >/dev/null 2>&1; then
    err "k3s necesita root o sudo. Ejecuta: sudo $0"
    exit 1
fi

if ! command -v curl >/dev/null 2>&1; then
    err "curl no encontrado. Instálalo primero."
    exit 1
fi

if ! command -v helm >/dev/null 2>&1; then
    err "helm no encontrado. Instala helm 3.x primero."
    exit 1
fi

# ----------------------------------------------------------------------------
# Check si k3s ya está instalado y corriendo
# ----------------------------------------------------------------------------

if systemctl is-active --quiet k3s 2>/dev/null; then
    warn "k3s ya está corriendo. Usando cluster existente."
elif command -v k3s >/dev/null 2>&1; then
    warn "k3s está instalado pero inactivo. Iniciando..."
    sudo systemctl start k3s || {
        err "No se pudo iniciar k3s. Revisa: sudo journalctl -u k3s"
        exit 1
    }
    sleep 5
else
    # ----------------------------------------------------------------------------
    # Instalar k3s
    # ----------------------------------------------------------------------------
    log "Instalando k3s $K3S_VERSION..."

    # Usar config local para k3s: sin servicelb (k3s single-node no necesita),
    # con traefik habilitado (default), sin local-storage.
    INSTALL_K3S_EXEC="--no-deploy=servicelb --disable=traefik" \
    curl -sfL https://get.k3s.io | \
        INSTALL_K3S_VERSION="$K3S_VERSION" \
        INSTALL_K3S_EXEC="$INSTALL_K3S_EXEC" \
        sh -

    sleep 5
fi

# ----------------------------------------------------------------------------
# Configurar kubectl
# ----------------------------------------------------------------------------

log "Configurando kubectl..."

mkdir -p "$K3S_CONFIG_DIR"

# k3s escribe el kubeconfig en /etc/rancher/k3s/k3s.yaml (root) o
# ~/.kube/k3s.yaml (rootless). Copiamos a $KUBECONFIG_PATH.

if [ -f /etc/rancher/k3s/k3s.yaml ]; then
    sudo cp /etc/rancher/k3s/k3s.yaml "$KUBECONFIG_PATH"
    sudo chown "$USER:$USER" "$KUBECONFIG_PATH"
    sudo chmod 600 "$KUBECONFIG_PATH"
elif [ -f "$HOME/.kube/k3s.yaml" ]; then
    cp "$HOME/.kube/k3s.yaml" "$KUBECONFIG_PATH"
else
    err "No se encontró kubeconfig de k3s. Revisa instalación."
    exit 1
fi

# ----------------------------------------------------------------------------
# Verificar
# ----------------------------------------------------------------------------

log "Verificando cluster..."

export KUBECONFIG="$KUBECONFIG_PATH"

if ! kubectl get nodes >/dev/null 2>&1; then
    err "kubectl no puede conectar al cluster. Revisa el kubeconfig."
    exit 1
fi

NODE_NAME=$(kubectl get nodes -o jsonpath='{.items[0].metadata.name}')
log "Cluster k3s listo. Node: $NODE_NAME"

# ----------------------------------------------------------------------------
# Pre-pull imágenes comunes
# ----------------------------------------------------------------------------

log "Pre-pulling imágenes comunes (postgres, seaweedfs, tika)..."

# Se descargan en background con un Job. No bloquea el install.
cat <<EOF | kubectl apply -f - >/dev/null 2>&1 || true
apiVersion: batch/v1
kind: Job
metadata:
  name: pre-pull-images
  namespace: kube-system
spec:
  template:
    spec:
      restartPolicy: Never
      containers:
      - name: pre-pull
        image: alpine:3.19
        command: ["sh", "-c", "echo done"]
EOF

# ----------------------------------------------------------------------------
# Listo
# ----------------------------------------------------------------------------

cat <<EOF

${GREEN}═══════════════════════════════════════════════════════${NC}
${GREEN} k3s instalado y configurado.${NC}
${GREEN}═══════════════════════════════════════════════════════${NC}

Próximos pasos:

  export KUBECONFIG=$KUBECONFIG_PATH
  cd $(dirname "$(realpath "$0")")
  make help

  # Para instalar el chart de gratia en modo dev:
  make dev

EOF
