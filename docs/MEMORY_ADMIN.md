# Agent memory (ai-memory sidecar) — operations

Shared agent memories use the optional **ai-memory** container (`make memory-up`). GratiaMesh provisions per-agent `aim_` keys and injects MCP tools at runtime when `memory.enabled` is true in Settings.

## Bare metal / VPS

```bash
make memory-secrets   # AI_MEMORY_ROOT_TOKEN + pepper in deploy/bare/.env
make memory-up        # sidecar on 127.0.0.1:49374
make memory-smoke     # gate G2 (6 scenarios)
```

Set on the **api/worker host** (see `deploy/bare/.env`):

- `GRATIA_AI_MEMORY_URL=http://127.0.0.1:49374` (or `http://ai-memory:49374` from compose worker)
- `GRATIA_MEMORY_PROVISION_MODE=http_admin` (default) — worker calls `/admin/*` with root token
- `GRATIA_AI_MEMORY_DOCKER_CONTAINER=gratiamesh-ai-memory` — only when `provision_mode=docker_cli`

Never expose `/mcp` or `/admin` on the public internet; only loopback or cluster internal DNS.

## Backup

```bash
make memory-backup
```

Copy `/data/backups/*.tar.gz` from the container volume before upgrading the pinned image (`akitaonrails/ai-memory:2.6.0`).

## Kill-switch

Console → Settings → Memory, or `PUT /api/v1/admin/memory/settings` with `"enabled": false`. Agent runs stop attaching memory tools (fail-closed).

## Product API

- `GET/POST /api/v1/agent-memories` — CRUD shared memories
- `PUT /api/v1/agent-memories/{id}/members` — bind agents (read/write)
- `GET /api/v1/agents/{id}/memories` — agent view

**Operator happy path and troubleshooting:** [`MEMORY_HAPPY_PATH.md`](MEMORY_HAPPY_PATH.md).

See [`PLAN_SHARED_AGENT_MEMORY_EXECUTION.md`](PLAN_SHARED_AGENT_MEMORY_EXECUTION.md) for gates and deferred work (Helm chart, E2E, HITL).
