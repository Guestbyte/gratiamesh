#!/usr/bin/env bash
# ============================================================================
# uninstall.sh — Destruye el cluster k3s y limpia archivos de config.
# ============================================================================
set -euo pipefail

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

log() { echo -e "${GREEN}[$(date +%H:%M:%S)]${NC} $*"; }
warn() { echo -e "${YELLOW}[WARN]${NC} $*"; }
err() { echo -e "${RED}[ERROR]${NC} $*"; }

# ----------------------------------------------------------------------------
# Confirmar
# ----------------------------------------------------------------------------

read -p "Esto DESTRUIRÁ el cluster k3s y todas sus imágenes/volúmenes. ¿Continuar? [y/N] " -n 1 -r
echo
if [[ ! $REPLY =~ ^[Yy]$ ]]; then
    log "Cancelado."
    exit 0
fi

# ----------------------------------------------------------------------------
# Uninstall k3s
# ----------------------------------------------------------------------------

if command -v k3s-uninstall.sh >/dev/null 2>&1; then
    log "Ejecutando k3s-uninstall.sh..."
    sudo k3s-uninstall.sh
elif [ -f /usr/local/bin/k3s-uninstall.sh ]; then
    log "Ejecutando /usr/local/bin/k3s-uninstall.sh..."
    sudo /usr/local/bin/k3s-uninstall.sh
else
    warn "k3s-uninstall.sh no encontrado. Asumiendo que k3s no está instalado."
fi

# ----------------------------------------------------------------------------
# Limpiar kubeconfig
# ----------------------------------------------------------------------------

KUBECONFIG_PATH="${KUBECONFIG_PATH:-$HOME/.kube/config}"
if [ -f "$KUBECONFIG_PATH" ]; then
    log "Borrando kubeconfig..."
    rm -f "$KUBECONFIG_PATH"
fi

# Limpiar datos residuales de k3s
log "Limpiando datos residuales..."
sudo rm -rf /var/lib/rancher/k3s 2>/dev/null || true
sudo rm -rf /etc/rancher/k3s 2>/dev/null || true
sudo rm -rf "$HOME/.kube" 2>/dev/null || true

# ----------------------------------------------------------------------------
# Listo
# ----------------------------------------------------------------------------

log "Cluster k3s destruido. Imágenes Docker conservadas (ejecuta 'docker system prune' si quieres limpiarlas)."
