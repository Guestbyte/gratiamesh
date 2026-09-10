---
name: gratiamesh-cli
description: >-
  Use the GratiaMesh CLI (gratiamesh / bin/gratiamesh-cli) for auth, CRUD,
  apply manifests, sandboxes, knowledge, jobs, metrics, and chat completions.
  Apply when the user asks to operate GratiaMesh from the terminal, manage
  resources via CLI, or when shell API curls can be replaced by gratiamesh.
---

# GratiaMesh CLI

## When to use

Prefer this CLI over raw `curl` for GratiaMesh REST ops in this repo.

- Binary: `make build-cli` → `bin/gratiamesh-cli` (symlink `bin/gratiamesh`)
- Install: `make install-cli` → `~/.local/bin/gratiamesh` (no sudo)
- Docs: `docs/CLI.md` · Tests: `make test-cli`

## Defaults

```bash
BIN=./bin/gratiamesh
SRV='--server https://gratiamesh.local --insecure'
# Prod: --server https://gratiamesh.prod.local --insecure
```

Always `--insecure` with mkcert. Auth via profile after login, or `--api-key sl_...`.

## Auth

```bash
make build-cli
./bin/gratiamesh auth login --email root --password root $SRV
./bin/gratiamesh auth refresh          # after ~15m access JWT expiry
./bin/gratiamesh auth whoami
```

Stores `token` + `refresh_token` in `~/.config/gratiamesh/config.yaml`.

## Command map

| Intent | Command |
|--------|---------|
| List / get | `get agents\|llms\|llm-providers\|knowledge\|tools\|mcp\|sandboxes\|users\|jobs [NAME]` |
| LLM catalog / sync | `llm catalog` · `llm sync-status` · `llm reconcile` · `llm providers …` |
| Watch | `get jobs --watch --interval 5s` · `health --watch` |
| Create / update / delete | `create\|update\|delete RESOURCE` (`-f`/`-d`, delete `--yes`) |
| Apply manifest | `apply -f manifest.json` (`gratia/v1`) |
| Sandbox ops | `sandbox publish\|deploy\|stop\|restart\|logs\|commands\|test` |
| Knowledge | `knowledge upload\|reindex --wait\|documents\|index-runs` |
| Jobs | `jobs failed\|retry\|cancel\|bulk-retry --ids 1,2` |
| Metrics | `metrics [overview\|chat\|footer\|prometheus]` |
| Eval | `eval datasets\|suites\|runs …` (`suites run --wait`, `runs cancel`) |
| Chat (+ SSE) | `chat --model X --message "…" [--stream]` |
| Health deep | `health --deep` |
| Raw API | `api METHOD PATH [-d JSON]` |

Names resolve by exact name, full UUID, or 8-char prefix. Job IDs are **numeric**.

## Agent rules

1. Build/test via Makefile: `make build-cli`, `make test-cli`, `make install-cli`.
2. No sudo install (`~/.local/bin`).
3. Admin creds for sandbox/knowledge/jobs/CRUD.
4. Prefer `-o json` when piping.
5. Escape hatch: `gratiamesh api` for endpoints without a dedicated shortcut (Bifrost `/v1/providers` passthrough).
6. After JWT expiry: `auth refresh` (needs stored refresh_token from login).

## Examples

```bash
./bin/gratiamesh create knowledge --name manuals $SRV
./bin/gratiamesh apply -f ./fixtures/seed/my-manifest.json $SRV
./bin/gratiamesh chat --model poc-echo -m "4+8" $SRV
./bin/gratiamesh metrics overview $SRV -o json
./bin/gratiamesh get jobs --status failed --watch --interval 5s $SRV
```

## Out of scope

GoReleaser/Homebrew; backup/restore; direct Bifrost provider/key CRUD (use UI passthrough or `api`).
