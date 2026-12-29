#!/usr/bin/env bash
# Sandbox security doctor (factory-doctor style) for the GratiaMesh agent workspace.
# Starts the agent sandbox image with the operator's own Docker spec (buildDockerWorkspaceSpec)
# in network modes "none" and "internet" and verifies allowed and denied access.
# Negative checks must prove the denial (EROFS/EACCES, ENETUNREACH, firewall DROP counters).
#
# Requirements: Docker daemon, Go, root (sudo) to read iptables counters, and the host firewall
# applied: sudo ./deploy/compose/agent-sandbox-firewall.sh apply
# Usage: sudo -E sandbox/agent-workspace/doctor.sh
# Env: GRATIA_AGENT_SANDBOX_IMAGE (default guestbyte/gratiamesh-agent-sandbox:0.42.0)
# Exit: 0 all checks passed (SKIP lines are reported explicitly), non-zero on any FAIL.
#
# Not wired into GitHub Actions yet (.github/workflows needs a token with workflow scope).
set -euo pipefail
cd "$(dirname "$0")/../../gratia-backend"
export PATH="$PATH:/usr/sbin:/sbin"
out="$(mktemp)"
trap 'rm -f "$out"' EXIT
set +e
go test -tags sandboxdoctor -count=1 -v ./internal/sandbox/operator/ -run '^TestSandboxDoctor' 2>&1 | tee "$out"
rc=${PIPESTATUS[0]}
set -e
echo
echo "Summary: $(grep -c '^ *DOCTOR PASS' "$out" || true) PASS, $(grep -c '^ *DOCTOR FAIL' "$out" || true) FAIL, $(grep -c '^ *DOCTOR SKIP' "$out" || true) SKIP"
if [ "$rc" -eq 0 ] && grep -q '^ *DOCTOR SKIP' "$out"; then
  echo "Some checks were SKIPPED: not a pass. Fix the reported prerequisite and rerun."
  exit 2
fi
exit "$rc"
