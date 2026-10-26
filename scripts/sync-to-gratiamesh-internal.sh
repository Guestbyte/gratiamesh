#!/usr/bin/env bash
# Sync docs/private snapshot from gratiamesh backup branch into a gratiamesh-internal checkout.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
TARGET="${1:-$ROOT/gratiamesh-internal}"
REF="${GRATIA_INTERNAL_SOURCE_REF:-origin/backup/private-strategy-plans-5786}"

cd "$ROOT"
git fetch origin backup/private-strategy-plans-5786 2>/dev/null || true

if ! git rev-parse --verify "$REF" >/dev/null 2>&1; then
  echo "error: ref $REF not found (fetch backup branch first)" >&2
  exit 1
fi

mkdir -p "$TARGET"
TMP="$(mktemp -d)"
git archive "$REF" docs/private | tar -x -C "$TMP"
rsync -a --delete "$TMP/docs/private/" "$TARGET/"
rm -rf "$TMP"

# Preserve repo-specific README / .gitignore if present in target
for f in README.md .gitignore; do
  if [[ -f "$ROOT/gratiamesh-internal/$f" && "$TARGET" != "$ROOT/gratiamesh-internal" ]]; then
    cp "$ROOT/gratiamesh-internal/$f" "$TARGET/$f" 2>/dev/null || true
  fi
done

if [[ -d "$TARGET/.git" ]]; then
  (cd "$TARGET" && git add -A && git status -sb)
  echo "[sync-to-gratiamesh-internal] Review changes in $TARGET and commit."
else
  echo "[sync-to-gratiamesh-internal] Synced to $TARGET (not a git repo yet — run bootstrap-gratiamesh-internal.sh)."
fi
