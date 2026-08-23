---
name: gratiamesh-cli
description: >-
  Use the GratiaMesh CLI (gratiamesh / bin/gratiamesh-cli) for auth, listing
  resources, sandbox MCP ops, knowledge upload/reindex, and background jobs.
  Apply when the user asks to operate GratiaMesh from the terminal, manage
  sandboxes, jobs, knowledge via CLI, or when shell API curls can be replaced
  by gratiamesh commands.
---

# GratiaMesh CLI

## When to use

Prefer this CLI over raw `curl` for GratiaMesh REST ops in this repo.

- Binary: `make build-cli` → `bin/gratiamesh-cli` (symlink `bin/gratiamesh`)
- Install for PATH: `make install-cli` → `~/.local/bin/gratiamesh` (no sudo)
- Docs: `docs/CLI.md`
- Tests: `make test-cli`

## Defaults for local / prod k3s

```bash
# Dev
BIN=./bin/gratiamesh
SRV='--server https://gratiamesh.local --insecure'

# Prod local
SRV='--server https://gratiamesh.prod.local --insecure'
```

Always pass `--insecure` with mkcert hosts. Auth via profile after login, or `--api-key sl_...`.

## First-time auth

```bash
make build-cli
./bin/gratiamesh auth login --email root --password root \
  --server https://gratiamesh.local --insecure
./bin/gratiamesh auth whoami $SRV
```

Config: `~/.config/gratiamesh/config.yaml`.

## Command map (alta + media)

| Intent | Command |
|--------|---------|
| List agents/llms/knowledge/tools/mcp/sandboxes/users | `gratiamesh get <resource> [NAME\|ID]` |
| Background jobs | `gratiamesh get jobs [--status failed] [--kind …]` |
| Sandbox lifecycle | `gratiamesh sandbox publish\|deploy\|stop\|restart NAME` |
| Sandbox logs / commands / MCP test | `gratiamesh sandbox logs\|commands\|test …` |
| Knowledge upload | `gratiamesh knowledge upload FILE [--name …] [--knowledge NAME\|ID]` |
| Reindex (+ wait) | `gratiamesh knowledge reindex NAME --wait` |
| Docs / index runs | `gratiamesh knowledge documents\|index-runs NAME` |
| Failed jobs / retry | `gratiamesh jobs failed` · `jobs retry ID` · `jobs bulk-retry --ids 1,2` |
| Anything else | `gratiamesh api METHOD PATH [-d JSON]` |
| Health | `gratiamesh health` · `gratiamesh version` |

Resource names resolve by **exact name**, full UUID, or **8-char UUID prefix**.

## Agent rules

1. Run via Makefile when building/testing: `make build-cli`, `make test-cli`, `make install-cli`.
2. Do not `sudo` install; default install dir is `~/.local/bin`.
3. Sandbox/knowledge/jobs admin routes need admin credentials.
4. Job IDs are **numeric** (`int64`), not UUIDs.
5. There is no separate DLQ API — use `jobs failed` / `get jobs --status failed`.
6. Escape hatch: `gratiamesh api` for CRUD create/update/delete and chat/completions.
7. Prefer `-o json` when piping into scripts or further tool calls.

## Examples (copy-paste)

```bash
./bin/gratiamesh get sandboxes --server https://gratiamesh.local --insecure
./bin/gratiamesh sandbox test poc-python add --args '{"a":4,"b":8}' \
  --server https://gratiamesh.local --insecure
./bin/gratiamesh knowledge reindex my-kb --wait --timeout 10m \
  --server https://gratiamesh.local --insecure
./bin/gratiamesh jobs failed --server https://gratiamesh.local --insecure
./bin/gratiamesh api GET /api/v1/agents -o json \
  --server https://gratiamesh.local --insecure
```

## Out of scope for dedicated subcommands

Create/update/delete agents, LLMs, tools, datasources; chat SSE; provider keys; backup/restore.
Use `gratiamesh api` or the UI.
