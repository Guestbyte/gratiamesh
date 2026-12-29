#!/usr/bin/env bash
# Idempotent host firewall rules for GratiaMesh agent sandboxes with internet access.
# Blocks traffic from the dedicated sandbox bridge (br-gratia-asb) to internal/private
# networks, loopback, CGNAT, cloud metadata, and host services, allowing public internet only.
#
# Usage: sudo ./deploy/compose/agent-sandbox-firewall.sh [apply|remove]
set -euo pipefail

IFACE="${GRATIA_AGENT_SANDBOX_BRIDGE:-br-gratia-asb}"
ACTION="${1:-apply}"
CHAIN="GRATIA-AGENT-SANDBOX"

PRIVATE_CIDRS=(
  "10.0.0.0/8"
  "172.16.0.0/12"
  "192.168.0.0/16"
  "100.64.0.0/10"
  "169.254.0.0/16"
  "127.0.0.0/8"
)

if [ "$(id -u)" -ne 0 ]; then
  echo "error: run as root (sudo)" >&2
  exit 1
fi

remove_rules() {
  while iptables -C DOCKER-USER -i "$IFACE" -j "$CHAIN" 2>/dev/null; do
    iptables -D DOCKER-USER -i "$IFACE" -j "$CHAIN"
  done
  while iptables -C INPUT -i "$IFACE" -m conntrack --ctstate ESTABLISHED,RELATED -j ACCEPT 2>/dev/null; do
    iptables -D INPUT -i "$IFACE" -m conntrack --ctstate ESTABLISHED,RELATED -j ACCEPT
  done
  while iptables -C INPUT -i "$IFACE" -j DROP 2>/dev/null; do
    iptables -D INPUT -i "$IFACE" -j DROP
  done
  iptables -F "$CHAIN" 2>/dev/null || true
  iptables -X "$CHAIN" 2>/dev/null || true
}

apply_rules() {
  remove_rules

  iptables -N "$CHAIN"
  # Allow return traffic for established outbound connections.
  iptables -A "$CHAIN" -m conntrack --ctstate ESTABLISHED,RELATED -j RETURN
  # Allow intra-bridge traffic solely to the allowlisted egress proxy port (3128).
  iptables -A "$CHAIN" -o "$IFACE" -p tcp --dport 3128 -j RETURN
  # Drop all private, loopback, CGNAT, and link-local/metadata destinations.
  for cidr in "${PRIVATE_CIDRS[@]}"; do
    iptables -A "$CHAIN" -d "$cidr" -j DROP
  done
  # Allow remaining public internet destinations.
  iptables -A "$CHAIN" -j RETURN

  # Insert at top of DOCKER-USER so Docker's forwarding rules cannot bypass it.
  iptables -I DOCKER-USER 1 -i "$IFACE" -j "$CHAIN"

  # Block sandbox containers from reaching any port on the Docker host itself.
  iptables -I INPUT 1 -i "$IFACE" -j DROP
  iptables -I INPUT 1 -i "$IFACE" -m conntrack --ctstate ESTABLISHED,RELATED -j ACCEPT

  echo "Applied agent sandbox firewall rules on interface $IFACE."
}

case "$ACTION" in
  apply)  apply_rules ;;
  remove) remove_rules; echo "Removed agent sandbox firewall rules on interface $IFACE." ;;
  *)
    echo "usage: $0 [apply|remove]" >&2
    exit 64
    ;;
esac
