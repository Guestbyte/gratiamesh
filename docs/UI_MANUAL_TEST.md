# Manual test script — GratiaMesh UI

> **Value journeys (GTM):** [`UAT_GTM_USE_CASES.md`](UAT_GTM_USE_CASES.md). This file describes **screens and controls** with **replaceable** URLs.

Replace everywhere in this script:

| Placeholder | Example |
|-------------|---------|
| `BASE` | `https://your-host.example.com` (your instance) |
| Console login | `BASE/admin/login` |
| Product chat | `BASE/app/` |

User after **new install** (empty DB): seed `root` / `root` — rotate before real use. Do not use that pair as a shared public credential.

Seed: `fixtures/seed/dev-baseline.json` via `scripts/seed-import.sh` or `make seed` with `GRATIA_URL=BASE`.

## How to return feedback

One line per step. Marks: `OK`, `FAIL`, `BLOCKED` (no LLM key), `MISSING` (control not in this build).

Do not delete seed rows or save **Settings** unintentionally.

## Expected inventory after seed

Without `openrouter` credential, product models/knowledge/agents may stay `BLOCKED`. Fixture MCP/sandboxes (`poc-*`, tourism demos) and `gm_*` tools are usually created anyway.

| What | Where |
|------|--------|
| `GratiaMesh Assistant` | Build → Agents |
| Product agents (if models exist) | Build → Agents |
| Sandboxes `poc-python`, etc. | Build → Sandboxes |
| Datasource `seed-gratia-postgres` | Discover → Datasources (`SEED_POSTGRES_HOST` = VPS host or `postgres` in local compose) |

## Steps (summary)

Substitute `BASE` in each URL.

| # | Action | Expected |
|---|--------|----------|
| 0.1 | Open `BASE/admin/login` | Login form; page not blank |
| 1.2 | `root` / correct password | Land on `/admin/` |
| 2.2 | Open **Agents** | `/admin/build/agents` |
| 6.1 | Build → **Sandboxes** | Seed sandbox list |
| 10.6 | Sign out; open `BASE/admin/build/agents` | Redirect to login |
| 12.1 | `BASE/api/v1/version` | JSON `version` + `build_date` |

Full list of steps 0–13 (responsive, jobs, chat): same structure as before; always use `BASE` instead of a fixed host.

## Re-seed

```bash
# export OPENROUTER_API_KEY=...
export GRATIA_URL=https://your-host.example.com
# On remote VPS, if applicable:
# export SEED_POSTGRES_HOST=your-host.example.com
make seed
```

Local with k3s-dev / compose: `GRATIA_URL=https://gratiamesh.local`, no `SEED_POSTGRES_HOST`.

## Runbook with real URLs (maintainers)

UAT with concrete hostnames: `docs/private/ops/UI_MANUAL_TEST.md` (local gitignored) or `~/gratiamesh-private/ops/` on maintainer VPS — not published on GitHub.