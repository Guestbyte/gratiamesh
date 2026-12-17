# Shared agent memory — happy path and validation

Functional guide for operators and admins. Technical API reference: [`MEMORY_ADMIN.md`](MEMORY_ADMIN.md).

## What you are enabling

**Team memory (ai-memory / Akira)** lets agents share **pages and team messages** across sessions via runtime tools (`memory_query`, `memory_write_page`, …). It is **not** document RAG (that stays in **Knowledge**).

Recommended first use case: **project decisions and operating context** — one agent **writes** agreed facts; others **read** in new chats without copy-paste.

For platform validation that also includes RAG, data products, public API tools, and channels, use **UC-08** preferences path: [`UC_08_GOVERNED_SUPPORT_HUB.md`](UC_08_GOVERNED_SUPPORT_HUB.md) §3 (memory slug `support-hub-prefs`).

---

## Happy path (Console)

Prerequisites on the **API/worker host**:

- Sidecar running (`make memory-up` on bare/VPS).
- `AI_MEMORY_ROOT_TOKEN` and `GRATIA_AI_MEMORY_DOCKER_CONTAINER` set for the worker (see `deploy/bare/.env`).
- `GRATIA_AI_MEMORY_URL` reachable from api/worker (usually `http://127.0.0.1:49374`).

| Step | Where | Action |
|------|--------|--------|
| 1 | **Manage → Settings → Agent memory** | Enable shared memory; set backend URL and docker container name; save root token once (write-only). |
| 2 | **Discover → Memorias** | Create a memory (name + slug). Wait until **status = ready** (provision job). |
| 3 | **Build → Agents → edit** | Bind **Agent A** with **write**; **Agent B** with **read** (or set members in memory detail). Save agent. |
| 4 | **Operate → Jobs** (optional) | Confirm `AgentMemorySyncJob` completed without error. |
| 5 | **Chat** | With **Agent A**, ask the model to store a fact in team memory (e.g. “Save to memory: ACME prefers quarterly billing.”). |
| 6 | **New session, Agent B** | Ask “What do we know about ACME billing?” — answer should use shared memory, not only the current thread. |

Agents do **not** need manual MCP tools in Build → Tools; memory tools are injected at run time when steps 1–3 succeed.

---

## Happy path (automation)

On a host with Docker + sidecar + Gratia API:

```bash
# Sidecar isolation (gate G2 — ai-memory only)
make memory-smoke

# Gratia product wiring (API: settings, memory, bindings, provision ready)
GRATIA_URL=https://gratiamesh.local ./deploy/bare/scripts/memory-product-happy-path.sh

# Full stack: runtime tools A writes → B reads (needs DATABASE_URL + same env as worker)
cd gratia-backend && go test -tags=integration -count=1 -run TestMemoryHappyPathTwoAgents ./internal/agentmemory/
```

Root Makefile shortcut:

```bash
make memory-happy-path          # smoke + product script (local bare .env)
make memory-happy-path-vps      # against GRATIA_PUBLIC_URL (see make help-maintainer)
```

---

## Post-deploy ops (step 2)

After a remote deploy / bare host restart, or enabling memory for the first time:

```bash
# From repo root (loads deploy/bare/.env when present)
make memory-ops-check

# Full wiring smoke (sidecar + API product path)
make memory-happy-path
```

**Quick Console checks**

| Check | Where |
|-------|--------|
| Sidecar enabled + root token | Manage → Settings → Agent memory |
| Memories **ready** (not pending/failed) | Discover → Memorias |
| Stuck provision | [Operate → Jobs → `AgentMemorySyncJob`](/admin/operate/jobs?kind=AgentMemorySyncJob) |
| Prometheus | `gratia_memory_sync_total{outcome="ready"}` on `/metrics` |

Stale api/worker on `:8080` / `:8081` after deploy → `make bare-host-restart` (see symptom table).

---

## Symptom → likely cause

| Symptom | Check |
|---------|--------|
| No memory tools in agent run | Settings **disabled**; agent **not bound**; memory **not ready**; agent credential **not ready** (failed sync). |
| Memory stuck **pending** / **failed** | Operate → Jobs → `AgentMemorySyncJob` error; `docker` missing on worker host; wrong container name; missing **root token** in Settings. |
| Tools appear but MCP errors | Sidecar down; wrong `backend_url`; firewall (must not expose `/mcp` publicly). |
| Agent A works, B does not | B only has **read** but memory empty; or B not bound; or B credential sync failed. |
| Console creates memory, agents never see it | Old API process still on `:8080` after deploy — restart api (`make bare-host-restart`). |
| Memory stays **pending** forever | **Worker** not running background jobs (stale worker on `:8081`/`:9091`) — `make bare-host-restart` (script stops orphan listeners). |
| Settings save returns **403** | Needs `settings.manage` (admin role); fixed in routes for memory settings PUT. |
| Works on VPS, not in k3s | Enable chart `aiMemory.enabled` + set `aiMemory.rootToken` / `tokenPepper`; worker uses **http_admin** (`GRATIA_AI_MEMORY_URL` → cluster Service). |

---

## Use case validation checklist (project memory)

Use this to sign off **step 2** (value proof) with two agents:

1. **Write (Agent A, write):** Store one sentence of fake “project decision” (billing, escalation tier, naming convention).
2. **Read (Agent A, new session):** Retrieve it with a paraphrased question (not the exact sentence).
3. **Isolate (Agent B before grant):** B should **not** see A’s project if B was unbound — optional; product bindings usually grant B read explicitly.
4. **Read (Agent B, read, new session):** Same question → should cite the shared fact.
5. **Noise:** Confirm agents are not uploading files into memory (only tool writes).

Pass criteria: steps 1, 2, and 4 succeed without pasting the fact into the user message.

---

## Security reminders

- Never publish ai-memory **admin** or **MCP** on the public internet.
- Root token and `aim_` keys are secrets; rotate via sidecar ops (`make memory-backup` before upgrades).
- Kill-switch: disable memory in Settings — agents stop receiving memory tools immediately (fail-closed).
