# Ruta de prueba — prod local k8s (`gratiamesh.prod.local`)

Smoke checklist after a **clean** prod-local redeploy (`make prod-clean` → `make prod`) + seed.
Goal: validate the same binary/image built from DEV sources in a **real** image-only namespace (no air, no bind-mount).

## Prerequisites

```bash
cd deploy/k3s-dev
make mkcert-generate   # includes gratiamesh.prod.local (+ TLS secret in both ns)
make hosts-add         # needs sudo once
```

**Hosts (si `make hosts-add` falla por sudo):**

```bash
sudo sh -c 'printf "%s\n" \
  "127.0.0.1 gratiamesh.prod.local" \
  "127.0.0.1 bifrost.gratiamesh.prod.local" \
  "127.0.0.1 seaweedfs.gratiamesh.prod.local" \
  "127.0.0.1 tika.gratiamesh.prod.local" >> /etc/hosts'
```

## Wipe + redeploy (prod-like)

Destructive **only** for `gratiamesh-prod` (dev `gratiamesh` untouched):

```bash
cd deploy/k3s-dev
make prod-clean        # helm uninstall + delete ns + orphan PVs
make mkcert-generate   # recreate ns + TLS secret
make prod              # frontend-embed + docker build api/worker/mcp-go + helm install
make prod-status
```

Expect: 2× api, 2× worker, postgres, bifrost, seaweedfs, tika — all Ready.
URL: `https://gratiamesh.prod.local`

On API boot (no seed yet), logs should show:

```text
[boot] platformassist: created agent gratia-assistant
# or: ensured agent gratia-assistant (71 platform tools)
```

## Seed

From repo root. Copy `.env.example` → `.env` and set `OPENROUTER_API_KEY` (and other keys) for full LLM/agent/knowledge seed; without keys, sandboxes/MCP/tools still import:

```bash
cp -n .env.example .env   # edit keys
make seed GRATIA_URL=https://gratiamesh.prod.local
```

Login: `root` / `root`

After seed: `gratia-assistant` keeps platform groups; LLM prefers `kimi-k2.6` when present.

## Automated smoke

```bash
./scripts/smoke-prod-local.sh
# or
GRATIA_URL=https://gratiamesh.prod.local ./scripts/smoke-prod-local.sh
```

## Functional route (API)

| # | Paso | Cómo verificar |
|---|------|----------------|
| 1 | Health / ready | `curl -fsSk https://gratiamesh.prod.local/health` → db/bifrost/storage ok; `/api/v1/ready` → `ok` |
| 2 | Login | `POST /api/v1/auth/login` `root`/`root` |
| 3 | Assistant boot | `GET /api/v1/agents` → `gratia-assistant`, ~71 `effectiveToolIds`, 2 tool groups, 0 knowledge |
| 4 | Catalog | ≥17 LLMs (con seed+keys), tools include `gm_*` + MCP tools, 4 sandboxes, 4 MCP servers |
| 5 | Sandbox deploy | `POST /api/v1/sandboxes/{id}/deploy` → status `running` |
| 6 | Sandbox command | `POST .../commands/{commandId}/test` e.g. `add` → `sum` |
| 7 | Chat agent | `POST /v1/chat/completions` `model=agent:poc-echo` (tool add) |
| 8 | Chat assistant | `model=agent:gratia-assistant` asking for `gm_health` |
| 9 | UI | `/admin/build/agents/`, `/admin/build/tools/`, `/admin/build/sandboxes/` → 200 |

### Cookie helpers

```bash
COOKIE=$(mktemp)
curl -fsSk -c "$COOKIE" -X POST https://gratiamesh.prod.local/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"root","password":"root"}'
curl -fsSk -b "$COOKIE" https://gratiamesh.prod.local/api/v1/sandboxes | jq '.[].name'
curl -fsSk -b "$COOKIE" https://gratiamesh.prod.local/api/v1/tools | jq '[.[]|select(.name|startswith("gm_"))]|length'
rm -f "$COOKIE"
```

## Fix loop (DEV → PROD)

If something fails in prod-local:

1. Fix in **DEV** sources (and/or `make dev` on `gratiamesh.local`) — never patch running prod pods.
2. Re-run `cd deploy/k3s-dev && make prod` (rebuilds images from repo) or only redeploy after commit.
3. Re-seed if DB schema/fixtures changed: `make seed GRATIA_URL=https://gratiamesh.prod.local`.
4. Re-run `./scripts/smoke-prod-local.sh` + the functional table above.

## Teardown

```bash
cd deploy/k3s-dev && make prod-down
# optional wipe PVCs/PVs: make prod-clean
```

Dev (`https://gratiamesh.local`) stays untouched.
