# Manual test script — LLM catalog, shared providers & CLI

> **Scope:** P0–P2 of upstream catalog plan + shared credentials + CLI.  
> **Environment:** k3s-dev (`https://gratiamesh.local`) · admin seed user `root`/`root`  
> **Rough duration:** 20–30 min

## 0. Prerequisites

```bash
cd deploy/k3s-dev && make dev          # cluster OK
curl -fsSk https://gratiamesh.local/health

make build-cli install-cli             # ~/.local/bin/gratiamesh
export SRV='--server https://gratiamesh.local --insecure'

gratiamesh auth login --email root --password root $SRV
gratiamesh auth whoami $SRV
```

**Criterion:** `/health` → `status: ok` · `whoami` → role admin.

---

## 1. CLI — shared credentials (providers)

| # | Action | Command | Expected |
|---|--------|---------|----------|
| 1.1 | List (empty or existing) | `gratiamesh get llm-providers $SRV` | Table JSON/array; no 401 |
| 1.2 | Create provider | `gratiamesh llm providers create -d '{"name":"openrouter","kind":"openrouter","api_key":"sk-or-TEST-..."}' $SRV` | HTTP 201 · `has_api_key: true` (secret not shown) |
| 1.3 | Get by name | `gratiamesh llm providers get openrouter $SRV -o json` | Same id · `enabled: true` |
| 1.4 | get shortcut | `gratiamesh get llm-providers openrouter $SRV` | Same as 1.3 |
| 1.5 | Rotate key | `gratiamesh llm providers update openrouter -d '{"api_key":"sk-or-NEW-..."}' $SRV` | 200 · still `has_api_key: true` |
| 1.6 | List again | `gratiamesh get llm-providers $SRV` | Row `openrouter` present |

**Notes:** replace `sk-or-TEST-...` with a real OpenRouter key in dev.

---

## 2. CLI — LLM without its own api_key

| # | Action | Command | Expected |
|---|--------|---------|----------|
| 2.1 | Create LLM without key | `gratiamesh create llms -d '{"name":"cli-shared-test","provider":"openrouter","model_name":"deepseek/deepseek-v4-flash","enabled":true}' $SRV` | 201 · Bifrost sync OK (may take a moment) |
| 2.2 | Verify row | `gratiamesh get llms cli-shared-test $SRV -o json` | `has_api_key: false` · provider `openrouter` |
| 2.3 | Sync status | `gratiamesh llm sync-status $SRV -o json` | Row `cli-shared-test` with `sync_status: synced` (or `pending` → retry after job) |
| 2.4 | Reconcile | `gratiamesh llm reconcile --yes $SRV` | `queued: true` |
| 2.5 | Test connection (UI or API) | Playground or `gratiamesh api POST /api/v1/llm/test-connection -d '{"provider":"openrouter","model_name":"deepseek/deepseek-v4-flash","type":"llm"}' $SRV` | `success: true` |

**Expected failure (negative):** delete provider with active LLMs:

```bash
gratiamesh llm providers delete openrouter --yes $SRV
# → 409 conflict if cli-shared-test still uses openrouter
```

---

## 3. CLI — upstream catalog

| # | Action | Command | Expected |
|---|--------|---------|----------|
| 3.1 | List catalog | `gratiamesh llm catalog --provider openrouter $SRV -o json` | `data[]` with models · field `provider` |
| 3.2 | registered filter | `gratiamesh llm catalog --provider openrouter --registered false --page-size 5 $SRV` | Only unregistered models |
| 3.3 | Search | `gratiamesh llm catalog --provider openrouter --q deepseek $SRV` | Subset with “deepseek” in name/id |
| 3.4 | Second call (cache) | Repeat 3.1 immediately | Same response · lower latency (30 min TTL cache) |
| 3.5 | Invalidate cache | `gratiamesh llm reconcile --yes $SRV` | After job, catalog stays consistent |

---

## 4. UI v2 — parity with CLI

Open `https://gratiamesh.local/admin/build/models`

| # | Tab | Verification |
|---|---------|--------------|
| 4.1 | **Providers** | Table shows `openrouter` · “Configured” badge |
| 4.2 | **Providers** | Create/edit credential · success toast |
| 4.3 | **Models** | New model → provider `openrouter` → hint “Optional — shared credential” · create without API key |
| 4.4 | **Discover** | Upstream list · “Register model” pre-fills form |
| 4.5 | **Sync status** | Row for created LLM · Reconcile enqueues job |

---

## 5. Assistant (optional)

In chat with `agent:gratia-assistant`:

1. “List shared LLM providers” → tool `gm_list_llm_providers`
2. “Unregistered openrouter catalog” → `gm_list_llm_catalog`
3. “LLM sync status” → `gm_llm_sync_status`

---

## 6. Cleanup

```bash
gratiamesh delete llms cli-shared-test --yes $SRV
gratiamesh llm providers delete openrouter --yes $SRV
```

**Final criterion:** `get llm-providers` empty · test LLM deleted.

---

## Summary checklist

- [ ] CLI providers CRUD
- [ ] LLM create without `api_key` with shared provider
- [ ] `llm catalog` / `sync-status` / `reconcile`
- [ ] UI Providers + Discover + shared key modal
- [ ] Cleanup done

See also: [`MODEL_CATALOG.md`](MODEL_CATALOG.md) · [`CLI.md`](CLI.md)