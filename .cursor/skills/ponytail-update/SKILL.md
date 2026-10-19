---
name: ponytail-update
description: >
  Update the local Ponytail Cursor plugin from DietrichGebert/ponytail upstream.
  Syncs all skills (including new ones), regenerates the always-on rule, and
  preserves the saved intensity mode. Trigger with /ponytail-update or when the
  user asks to update ponytail.
---

# Ponytail Update (Cursor)

When this skill is triggered, update the local Ponytail Cursor plugin from the official upstream repository.

## Steps

1. **Run the update script** (preferred — deterministic):

**Windows (PowerShell):**
```powershell
& "$env:USERPROFILE\.cursor\plugins\local\ponytail\scripts\update-ponytail.ps1"
```

**macOS / Linux:**
```bash
"$HOME/.cursor/plugins/local/ponytail/scripts/update-ponytail.sh"
```

2. **If the script fails**, perform the same work manually:
   - Pull `https://github.com/DietrichGebert/ponytail` into the tools cache:
     - Windows: `%USERPROFILE%\tools\ponytail`
     - macOS/Linux: `~/tools/ponytail`
   - List upstream skills via GitHub API:
     `https://api.github.com/repos/DietrichGebert/ponytail/contents/skills`
   - Replace `~/.cursor/plugins/local/ponytail/skills/` with upstream skills (exclude `ponytail-update` — it is local-only)
   - Restore `ponytail-update` from `~/.cursor/plugins/local/ponytail/scripts/assets/ponytail-update/SKILL.md`
   - Regenerate the always-on rule with saved mode (PowerShell example):

```powershell
. "$env:USERPROFILE\.cursor\plugins\local\ponytail\scripts\ponytail-mode.ps1"
Apply-SavedPonytailMode
```

3. **Report a summary** to the user:
   - Previous version → new version (from upstream `package.json`)
   - Which skills were synced (list folder names under `skills/`)
   - Vendored overlays restored: `ponytail`, `ponytail-help`, `ponytail-update`
   - Any newly discovered upstream skills
   - Remind: **Developer: Reload Window** in Cursor (`Ctrl+Shift+P` / `Cmd+Shift+P`)

## Notes

- Upstream: https://github.com/DietrichGebert/ponytail
- Distro repo: https://github.com/rizalrepo/ponytail-cursor-IDE
- Vendored ultra-patched skills live in `plugin/scripts/assets/skills/`
- `ponytail-update` is a local Cursor-only skill and is restored from vendored assets
- Saved mode (`lite` / `full` / `ultra`) is preserved in `scripts/mode.json` (default: ultra)
