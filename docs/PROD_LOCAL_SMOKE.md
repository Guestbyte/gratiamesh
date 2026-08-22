# Ruta de prueba — prod local k8s (`gratiamesh.prod.local`)

Smoke checklist after `cd deploy/k3s-dev && make prod` + seed.

## Prerequisites

```bash
cd deploy/k3s-dev
make mkcert-generate   # includes gratiamesh.prod.local
make hosts-add         # needs sudo once
make prod
make prod-status
```

**Hosts (si `make hosts-add` falla por sudo):**

```bash
sudo sh -c 'printf "%s\n" \
  "127.0.0.1 gratiamesh.prod.local" \
  "127.0.0.1 bifrost.gratiamesh.prod.local" \
  "127.0.0.1 seaweedfs.gratiamesh.prod.local" \
  "127.0.0.1 tika.gratiamesh.prod.local" >> /etc/hosts'
```

Seed (from repo root). Copy `.env.example` → `.env` and set `OPENROUTER_API_KEY` (and other keys) for full LLM/agent/knowledge seed; without keys, sandboxes/MCP/tools still import:

```bash
cp -n .env.example .env   # edit keys
make seed GRATIA_URL=https://gratiamesh.prod.local
```

Login: `root` / `root`

## Automated smoke

```bash
./scripts/smoke-prod-local.sh
# or
GRATIA_URL=https://gratiamesh.prod.local ./scripts/smoke-prod-local.sh
```

## Manual route (UI + API)

| # | Paso | Cómo verificar |
|---|------|----------------|
| 1 | Health | `curl -fsSk https://gratiamesh.prod.local/health` → `db`/`bifrost` ok (or degraded only if deps down) |
| 2 | Ready | `curl -fsSk https://gratiamesh.prod.local/api/v1/ready` → `{"status":"ok"}` |
| 3 | Login UI | Open https://gratiamesh.prod.local/login → `root` / `root` |
| 4 | Dashboard | https://gratiamesh.prod.local/ loads after login |
| 5 | Sandboxes admin | https://gratiamesh.prod.local/admin/sandboxes — list `poc-python`, `murcia-tourism` after seed |
| 6 | Tools | https://gratiamesh.prod.local/tools — MCP tools `add`, `fetch_post`, `murcia_*` |
| 7 | Agents | https://gratiamesh.prod.local/agents — `poc-echo`, `murcia-events` present |
| 8 | Chat smoke | Playground / chat with agent `poc-echo` (needs Bifrost + provider keys) |
| 9 | OpenAPI | https://gratiamesh.prod.local/docs |

## API-only checks (cookie after login)

```bash
COOKIE=$(mktemp)
curl -fsSk -c "$COOKIE" -X POST https://gratiamesh.prod.local/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"root","password":"root"}'
curl -fsSk -b "$COOKIE" https://gratiamesh.prod.local/api/v1/sandboxes | jq '.[].name'
curl -fsSk -b "$COOKIE" https://gratiamesh.prod.local/api/v1/tools | jq '.[].name'
rm -f "$COOKIE"
```

## Teardown

```bash
cd deploy/k3s-dev && make prod-down
# optional wipe PVCs: make prod-clean
```

Dev (`https://gratiamesh.local`) stays untouched.
