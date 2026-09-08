# Bare-metal + Compose local

Two local modes (same hosts as k3s-dev):

| Mode | Command | What runs where |
|------|---------|-----------------|
| **bare-dev** (recommended UI) | `make bare-dev` (repo root) | Postgres/Bifrost/S3(/Tika) in Docker; **api + worker** as host processes; **Caddy** TLS → `https://gratiamesh.local` |
| **compose** | `make bare-compose-up` | Same deps + **api/worker containers** |

## Prerequisites

- Docker Compose v2
- `caddy` in PATH (`~/.local/bin/caddy` ok)
- mkcert certs: `cd deploy/k3s-dev && make mkcert-generate` → `~/certs/gratiamesh.pem`
- `/etc/hosts` entries: `make bare-hosts` (or `cd deploy/k3s-dev && make hosts-add`)
- **Stop k3s Traefik** before bare (ports 80/443/5432): `make dev-down`

## Quick start (from k3s state)

```bash
# 1) Snapshot (if k3s still up) — already under .bare-migrate/ if you ran migrate
make bare-migrate-export

# 2) Tear down k3s so hosts/ports are free
make dev-down

# 3) Bare local + restore
make bare-dev
make bare-restore

# 4) Validate
curl -fsSk https://gratiamesh.local/health
xdg-open https://gratiamesh.local/login   # root / root

# 5) Tests (api on :8080 — no port-forward)
make test
make test-e2e-bare
```

## Make targets (root delegates here)

| Target | Action |
|--------|--------|
| `bare-dev` | env + deps + caddy + build + api/worker |
| `bare-down` | stop processes + caddy + deps |
| `bare-restore` | load `.bare-migrate/gratiamesh.sql.gz` into postgres |
| `bare-logs` | tail api/worker logs |
| `bare-compose-up` / `down` | full compose path |
| `bare-migrate-export` | dump PG + config-bundle from live k3s |

Optional Tika: `make bare-deps-up PROFILES=tika`

## URLs

| Host | Backend |
|------|---------|
| `https://gratiamesh.local` | api via Caddy `:443` (Docker host network) |
| `http://127.0.0.1:8080` | API direct (E2E / Playwright) |
| `https://bifrost.gratiamesh.local` | Bifrost |
| `https://grafana.gratiamesh.local` | Grafana `admin`/`admin` — folder **Official** (6 dashboards) |
| `http://127.0.0.1:9090` | Prometheus |
| `https://tika.gratiamesh.local` | Tika |

Grafana always starts with the stack (`bare-deps-up` / `bare-compose-up`). Provisioning mounts `deploy/observability/dashboards/*.json` plus Prometheus + `gratia_metrics` PG datasources (`grafana-pg-bootstrap` creates RO role `gratiamesh_grafana`).

Hosts names match k3s-dev (`make hosts-add`).

## Notes

- JWT matches k3s-dev: `dev-secret-change-in-prod` (seed user `root`/`root` travels with SQL dump).
- Config-bundle alone omits users and platform tools; **SQL dump** is the source of truth for migrate.
- Knowledge **object bytes** in SeaweedFS are not copied; re-upload/reindex if needed.
- Hot-reload: rebuild (`make bare-build && make -C deploy/bare bare-run`) — host `air` optional later.
