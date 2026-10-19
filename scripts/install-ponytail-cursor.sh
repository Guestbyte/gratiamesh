#!/usr/bin/env bash
# Install Ponytail for Cursor (global plugin + optional sync into this repo).
# Upstream: https://github.com/rizalrepo/ponytail-cursor-IDE
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PLUGIN="$HOME/.cursor/plugins/local/ponytail"

echo "[ponytail] Installing Cursor plugin to $PLUGIN ..."
curl -fsSL https://raw.githubusercontent.com/rizalrepo/ponytail-cursor-IDE/main/install.sh | bash

echo "[ponytail] Syncing skills + rule into $ROOT/.cursor/ ..."
mkdir -p "$ROOT/.cursor/skills" "$ROOT/.cursor/rules"
for d in ponytail ponytail-help ponytail-review ponytail-audit ponytail-debt ponytail-gain ponytail-update; do
  rm -rf "$ROOT/.cursor/skills/$d"
  cp -a "$PLUGIN/skills/$d" "$ROOT/.cursor/skills/"
done
cp "$PLUGIN/rules/ponytail.mdc" "$ROOT/.cursor/rules/ponytail.mdc"

echo "[ponytail] Done (v$(jq -r .version "$PLUGIN/.cursor-plugin/plugin.json" 2>/dev/null || echo unknown))."
echo "  Reload Cursor window. Disable: say \"stop ponytail\" or remove .cursor/rules/ponytail.mdc"
echo "  Update plugin: /ponytail-update in Agent chat"
