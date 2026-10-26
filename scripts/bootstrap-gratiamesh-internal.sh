#!/usr/bin/env bash
# Create local gratiamesh-internal repo and optionally push to GitHub (private).
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
TARGET="${GRATIA_INTERNAL_DIR:-$ROOT/gratiamesh-internal}"
REMOTE_ORG="${GRATIA_INTERNAL_GITHUB_ORG:-Guestbyte}"
REPO_NAME="${GRATIA_INTERNAL_REPO:-gratiamesh-internal}"
REMOTE_URL="${GRATIA_INTERNAL_REMOTE:-https://github.com/${REMOTE_ORG}/${REPO_NAME}.git}"

"$ROOT/scripts/sync-to-gratiamesh-internal.sh" "$TARGET"

# Ensure canonical README and gitignore from monorepo templates (when not the same path)
TEMPLATE_DIR="$ROOT/scripts/internal-repo-template"
if [[ -f "$TEMPLATE_DIR/README.md" ]] && [[ "$(realpath "$TEMPLATE_DIR/README.md")" != "$(realpath "$TARGET/README.md" 2>/dev/null || echo x)" ]]; then
  cp "$TEMPLATE_DIR/README.md" "$TARGET/README.md"
fi
if [[ -f "$TEMPLATE_DIR/.gitignore" ]] && [[ "$(realpath "$TEMPLATE_DIR/.gitignore")" != "$(realpath "$TARGET/.gitignore" 2>/dev/null || echo x)" ]]; then
  cp "$TEMPLATE_DIR/.gitignore" "$TARGET/.gitignore"
fi

if [[ ! -d "$TARGET/.git" ]]; then
  git -C "$TARGET" init -b main
fi

git -C "$TARGET" add -A
if git -C "$TARGET" diff --cached --quiet; then
  echo "[bootstrap-gratiamesh-internal] No changes to commit in $TARGET"
else
  git -C "$TARGET" commit -s -m "chore: sync internal docs from gratiamesh backup branch"
fi

if git -C "$TARGET" remote get-url origin >/dev/null 2>&1; then
  echo "[bootstrap-gratiamesh-internal] origin=$(git -C "$TARGET" remote get-url origin)"
  echo "  git -C \"$TARGET\" push -u origin main"
  exit 0
fi

if command -v gh >/dev/null 2>&1 && gh auth status >/dev/null 2>&1; then
  if gh repo create "${REMOTE_ORG}/${REPO_NAME}" --private --description "GratiaMesh internal strategy and ops" --source="$TARGET" --remote=origin --push 2>/dev/null; then
    echo "[bootstrap-gratiamesh-internal] Created and pushed ${REMOTE_ORG}/${REPO_NAME}"
    exit 0
  fi
  echo "[bootstrap-gratiamesh-internal] gh repo create failed (permissions?). Create the empty private repo in GitHub UI, then:"
fi

echo "[bootstrap-gratiamesh-internal] Manual steps:"
echo "  1. Create private repo: https://github.com/new → ${REMOTE_ORG}/${REPO_NAME}"
echo "  2. git -C \"$TARGET\" remote add origin $REMOTE_URL"
echo "  3. git -C \"$TARGET\" push -u origin main"
