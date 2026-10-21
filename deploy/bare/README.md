# Bare-metal + Compose local

| Mode | Command | What runs where |
|------|---------|-----------------|
| **compose DEV (recommended)** | `make bare-compose-up` | Deps + **api/worker with Air** (bind-mount `gratia-backend/`) + Caddy → `https://gratiamesh.local` |
| **compose prod-like** | `make bare-compose-prod` | Same deps + **static** api/worker images (smoke / release-like) |
| **bare-dev (fallback)** | `make bare-dev` | Deps in Docker; **api + worker** as host binaries (no Air) |
| **Compose install (OSS)** | `make compose-up` | Single-file stack in `deploy/compose/` — local HTTP or public HTTPS (`--profile public`) |
| **memory sidecar** | `make memory-up` | Same ai-memory container for a bare-host api/worker (`127.0.0.1:49374`) |

Tear down k3s first if it holds ports 443/5432: `make dev-down`.

## Prerequisites

- Docker Compose v2
- mkcert certs: `cd deploy/k3s-dev && make mkcert-generate` → `~/certs/gratiamesh.pem`
- `/etc/hosts` entries: `make bare-hosts` (or `cd deploy/k3s-dev && make hosts-add`)
- **Stop k3s Traefik** before bare (ports 80/443/5432)

## Quick start

```bash
make bare-compose-up          # Air cold build: first /health may take 2–4 min
make bare-logs                # docker compose logs -f api worker
# optional seed / restore
make bare-restore             # if you have .bare-migrate/
GRATIA_URL=https://gratiamesh.local make seed

curl -fsSk https://gratiamesh.local/health
xdg-open https://gratiamesh.local/login   # root / root

make test
make test-e2e-bare
```

Edit Go under `gratia-backend/` → Air rebuilds api/worker automatically.  
UI changes: `make frontend-embed` (touches `embed.go` so Air rebuilds).

## Make targets (root delegates here)

| Target | Action |
|--------|--------|
| `bare-compose-up` | **DEV**: Air + bind-mount + deps + Grafana + Caddy |
| `bare-compose-prod` | Static images + deps (needs `docker-build`) |
| `bare-compose-down` | Stop compose + Caddy (volumes kept) |
| `bare-logs` | Follow api/worker (compose preferred; else host log files) |
| `bare-dev` | Fallback host api/worker |
| `bare-down` | Stop host processes + caddy + deps |
| `bare-restore` | Load `.bare-migrate/gratiamesh.sql.gz` into postgres |
| `bare-migrate-export` | Dump PG + config-bundle from live k3s |

## URLs

| Host | Backend |
|------|---------|
| `https://gratiamesh.local` | api via Caddy `:443` (Docker host network) |
| `http://127.0.0.1:8080` | API direct (E2E / Playwright) |
| `https://bifrost.gratiamesh.local` | Bifrost |
| `https://grafana.gratiamesh.local` | Grafana `admin`/`admin` — folder **Official** (6 dashboards) |
| `http://127.0.0.1:9090` | Prometheus |
| `https://tika.gratiamesh.local` | Tika |

Grafana starts with the stack. Provisioning mounts `deploy/observability/dashboards/*.json` plus Prometheus + `gratia_metrics` PG datasources (`grafana-pg-bootstrap` creates RO role `gratiamesh_grafana`).

## Notes

- JWT default matches k3s-dev length requirement (`deploy/bare/env.dev.example`).
- Compose project name: `gratiamesh-bare`. Go module/build caches: Docker volumes `bare_gomod`, `bare_gobuild_*`.
- Knowledge **object bytes** in SeaweedFS are not copied by SQL restore; re-upload/reindex if needed.
