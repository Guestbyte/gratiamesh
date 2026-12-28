#!/usr/bin/env bash
set -uo pipefail

# Fixed wrapper for agent sandbox exec calls.
# Args: <pgid_file> <workdir> <command>
if [ "$#" -lt 3 ]; then
  echo "usage: gratia-exec-wrapper <pgid_file> <workdir> <command>" >&2
  exit 64
fi

PGID_FILE="$1"
WORKDIR="$2"
CMD="$3"

case "$WORKDIR" in
  /workspace|/workspace/*) ;;
  *)
    echo "workdir must be inside /workspace" >&2
    exit 64
    ;;
esac

if [ ! -d "$WORKDIR" ]; then
  echo "workdir does not exist: $WORKDIR" >&2
  exit 64
fi

# Apply ulimits (especially needed on Kubernetes where Pod ulimits are not configurable).
ulimit -n 1024 2>/dev/null || true
ulimit -f 262144 2>/dev/null || true
ulimit -c 0 2>/dev/null || true

cd "$WORKDIR" || exit 64

# Start command in its own session so PGID == child PID and the whole group can be killed.
setsid bash -c "$CMD" &
CHILD_PID=$!
echo "$CHILD_PID" > "$PGID_FILE" 2>/dev/null || true

wait "$CHILD_PID"
EXIT_CODE=$?
rm -f "$PGID_FILE" 2>/dev/null || true
exit "$EXIT_CODE"
