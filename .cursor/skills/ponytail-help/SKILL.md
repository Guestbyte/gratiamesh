---
name: ponytail-help
description: >
  Quick-reference card for all ponytail modes, skills, and commands.
  One-shot display, not a persistent mode. Trigger: /ponytail-help,
  "ponytail help", "what ponytail commands", "how do I use ponytail".
---

# Ponytail Help

Display this reference card when invoked. One-shot, do NOT change mode,
write flag files, or persist anything.

## Levels

| Level | Trigger | What change |
| ----- | ----------------- | -------------------------------------------------------------------------------------------- |
| **Lite** | `/ponytail lite` | Build what's asked, name the lazier alternative in one line. |
| **Full** | `/ponytail` | The ladder enforced: YAGNI -> stdlib -> native -> one line -> minimum. |
| **Ultra** | `/ponytail ultra` | YAGNI extremist. Deletion before addition. Challenges requirements before building. Default. |

Level sticks until changed or session end.

## Skills

| Skill | Trigger | What it does |
| ------------------- | ------------------ | ----------------------------------------------------------------------- |
| **ponytail** | `/ponytail` | Lazy mode itself. Simplest solution that works. |
| **ponytail-review** | `/ponytail-review` | Over-engineering review: `L42: yagni: factory, one product. Inline.` |
| **ponytail-audit** | `/ponytail-audit` | Whole-repo over-engineering audit: ranked list of what to delete. |
| **ponytail-debt** | `/ponytail-debt` | Harvest `ponytail:` shortcut comments into a tracked ledger. |
| **ponytail-gain** | `/ponytail-gain` | Measured-impact scoreboard: less code, less cost, more speed. |
| **ponytail-help** | `/ponytail-help` | This card. |
| **ponytail-update** | `/ponytail-update` | Refresh Ponytail skills from upstream and re-apply ultra patches. |

Cursor uses slash commands in Agent chat.

## Deactivate

Say "stop ponytail" or "normal mode". Resume anytime with `/ponytail`.

## Configure Default Mode

Default mode = `ultra`, auto-active every Agent session. Change it:

**Windows (PowerShell):**
```powershell
& "$env:USERPROFILE\.cursor\plugins\local\ponytail\scripts\set-ponytail-mode.ps1" ultra
```

**macOS / Linux:**
```bash
"$HOME/.cursor/plugins/local/ponytail/scripts/set-ponytail-mode.sh" ultra
```

Reload Cursor after changing mode (`Ctrl+Shift+P` / `Cmd+Shift+P` -> Developer: Reload Window).

## Update

Use `/ponytail-update` in Agent chat, or run `update-ponytail.ps1` / `update-ponytail.sh`.

## More

Full Cursor docs: https://github.com/rizalrepo/ponytail-cursor-IDE
