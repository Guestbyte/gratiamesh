#!/usr/bin/env bash
# recover-local-disk.sh — clear DiskPressure and recreate SeaweedFS PVC for gratiamesh-dev.
# Cause: kubelet soft eviction defaults to nodefs.available<15% even when eviction-hard is 2Gi.
# Run from deploy/k3s-dev:  make recover-disk   (or: bash recover-local-disk.sh)
set -euo pipefail

ROOT="$(cd "$(dirname "$0")" && pwd)"
export KUBECONFIG="${KUBECONFIG:-$HOME/.kube/config}"

echo "==> Disk before"
df -h / /mnt/data | sed -n '1,3p'

echo "==> Vacuum journals + apt cache (needs sudo password)"
sudo journalctl --vacuum-size=100M
sudo apt-get clean || true

K3S_CFG=/etc/rancher/k3s/config.yaml
echo "==> Set eviction soft/hard for constrained / (systemd keeps --data-dir=/mnt/data/k3s)"
sudo cp -a "$K3S_CFG" "${K3S_CFG}.bak.$(date +%Y%m%d%H%M%S)" 2>/dev/null || true
sudo tee "$K3S_CFG" >/dev/null <<'EOF'
# Soft default (<15% of /) keeps DiskPressure with ~6–10Gi free on a 74Gi root.
# Hard/soft below match a laptop with k3s --data-dir on /mnt/data.
kubelet-arg:
  - "eviction-hard=nodefs.available<1Gi,imagefs.available<1Gi"
  - "eviction-soft=nodefs.available<2Gi,imagefs.available<2Gi"
  - "eviction-soft-grace-period=nodefs.available=1m,imagefs.available=1m"
EOF

echo "==> Restart k3s"
sudo systemctl restart k3s
for _ in 1 2 3 4 5 6 7 8 9 10; do
  if kubectl get nodes >/dev/null 2>&1; then break; fi
  sleep 2
done

NODE="$(kubectl get nodes -o jsonpath='{.items[0].metadata.name}')"
echo "==> Node $NODE DiskPressure / taints"
kubectl describe node "$NODE" | grep -E 'Taints:|DiskPressure' || true

echo "==> Delete failed/evicted pods"
kubectl delete pods -A --field-selector=status.phase=Failed --wait=false 2>/dev/null || true
kubectl -n gratiamesh delete pod --field-selector=status.phase!=Running --wait=false 2>/dev/null || true

echo "==> Recreate SeaweedFS PVC (chart: 5Gi, volumeSizeLimitMB=512)"
kubectl -n gratiamesh delete sts gratiamesh-dev-seaweedfs --cascade=orphan --wait=false 2>/dev/null || true
sleep 2
kubectl -n gratiamesh delete pod -l app.kubernetes.io/component=seaweedfs --force --grace-period=0 2>/dev/null || true
kubectl -n gratiamesh delete pvc data-gratiamesh-dev-seaweedfs-0 --wait=true 2>/dev/null || true
kubectl get pv -o json 2>/dev/null \
  | jq -r '.items[] | select(.spec.claimRef.name=="data-gratiamesh-dev-seaweedfs-0") | .metadata.name' \
  | xargs -r kubectl delete pv 2>/dev/null || true

echo "==> Helm upgrade (make dev)"
cd "$ROOT"
make dev

echo "==> Disk after / pods"
df -h / /mnt/data | sed -n '1,3p'
kubectl -n gratiamesh get pods -o wide
kubectl -n gratiamesh get pvc
echo "Done."
