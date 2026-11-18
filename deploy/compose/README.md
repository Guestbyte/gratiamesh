# Docker Compose install

One `docker-compose.yml` for **local evaluation** and **public VPS** deployments. No git clone and no Python on the host — only Docker Compose v2, `curl`, and `openssl`.

## Local (HTTP)

```bash
curl -fsSL https://raw.githubusercontent.com/Guestbyte/gratiamesh/main/deploy/compose/docker-compose.yml -o docker-compose.yml

cat << EOF > .env
JWT_SECRET=$(openssl rand -base64 32)
GRATIA_MCP_PUBLISH_KEY=$(openssl rand -hex 24)
AI_MEMORY_ROOT_TOKEN=aim_$(openssl rand -hex 24)
AI_MEMORY_TOKEN_PEPPER=$(openssl rand -base64 32)
GRATIA_COOKIE_SECURE=false
GRATIA_PUBLIC_BASE_URL=http://127.0.0.1:8080
EOF
chmod 600 .env

docker compose --profile memory up -d
```

Console: http://127.0.0.1:8080/admin/login — seed on **new installs** is `root` / `root`; change it after first login.

## Public VPS (HTTPS)

Point DNS at the server and open ports **22**, **80**, and **443**.

```bash
curl -fsSL https://raw.githubusercontent.com/Guestbyte/gratiamesh/main/deploy/compose/docker-compose.yml -o docker-compose.yml

cat << EOF > .env
JWT_SECRET=$(openssl rand -base64 32)
GRATIA_MCP_PUBLISH_KEY=$(openssl rand -hex 24)
AI_MEMORY_ROOT_TOKEN=aim_$(openssl rand -hex 24)
AI_MEMORY_TOKEN_PEPPER=$(openssl rand -base64 32)
GRATIA_PUBLIC_HOST=vps.example.com
GRATIA_PUBLIC_BASE_URL=https://vps.example.com
GRATIA_COOKIE_SECURE=true
ACME_EMAIL=admin@example.com
EOF
chmod 600 .env

docker compose --profile memory --profile public up -d
```

After the first-run wizard changes the `root` password, add `APP_ENV=production` to `.env` and run `docker compose --profile memory --profile public up -d` again.

## Helper script

```bash
curl -fsSL https://raw.githubusercontent.com/Guestbyte/gratiamesh/main/scripts/install-compose.sh -o install-compose.sh
chmod +x install-compose.sh
./install-compose.sh up              # local: creates .env if missing
./install-compose.sh up --public     # requires .env with GRATIA_PUBLIC_HOST
./install-compose.sh down --wipe     # stop and delete volumes
```

From a checkout: `make compose-up` / `make compose-down`.

## What runs

| Service | Notes |
|---------|--------|
| Postgres, Bifrost, SeaweedFS | Dev credentials in the YAML (rotate for hardened prod) |
| api, worker | `guestbyte/gratiamesh:api` / `:worker`. Small host: `make compose-up-all` (worker image runs both roles; volumes unchanged) |
| ai-memory | Profile `memory` |
| Caddy | Profile `public` — TLS on 80/443; **`/`** serves repo `landing/` (bind mount); **`/admin/*`**, `/app/*`, API → api. Grafana at `/grafana/` when observability is on |
| `sandbox-operator` | Profile `sandbox` — Docker Engine sidecar (socket only here). Set `GRATIA_SANDBOX_OPERATOR=docker` and `GRATIA_SANDBOX_OPERATOR_TOKEN` in `.env`. |
| MCP runners | One container per sandbox on `mcp_isolated` or `mcp_web` (not on `data`). See [`docs/PLAN_SANDBOX_OPERATOR_DOCKER.md`](../../docs/PLAN_SANDBOX_OPERATOR_DOCKER.md). |

Caddy sits on the `app` network. Postgres, Bifrost, SeaweedFS, and ai-memory sit on `data`. API and worker join both, so the proxy cannot open a database port. Loopback publishes stay on `127.0.0.1` except Caddy’s 80/443.

Ceilings below are for a 4 GiB host. Reservations are soft. Logs rotate at 10 MiB × 3 files per service.

| Service | Reservation | Limit |
|---------|-------------|-------|
| Postgres | — | none (host RAM) |
| Bifrost | 128 MiB | 512 MiB |
| SeaweedFS | 64 MiB | 384 MiB |
| API | — | none |
| Worker | — | none |
| ai-memory | 32 MiB | 256 MiB |
| Caddy | 16 MiB | 256 MiB, 1 CPU |

Postgres, Bifrost, SeaweedFS, ai-memory, and Caddy have healthchecks. API and worker do not: the API image is distroless and the worker image has no HTTP client to probe itself. API waits until Postgres, Bifrost, and SeaweedFS are healthy on first boot.

**Direct upstream (no Bifrost):** when every *enabled* `gratia.llm_providers` row uses `upstream=direct` (OpenRouter today), Gratia skips Bifrost health/footer probes and chat goes straight to the provider API. You may `docker compose stop bifrost` on a small VPS (~512 MiB limit freed). Catalog/discover still uses Bifrost passthrough when the container is up; with Bifrost stopped use registered models only. Postgres keeps an empty `bifrost` schema plus `gratia.bifrost_sync_state` (sync metadata, typically sub‑MB) until you run reconcile again with Bifrost.

See [`.env.example`](.env.example) for every knob.

## MCP sandboxes (optional)

```bash
# .env: GRATIA_SANDBOX_OPERATOR=docker, GRATIA_SANDBOX_OPERATOR_TOKEN=$(openssl rand -hex 24)
docker compose --profile memory --profile sandbox up -d
```

Console **Build → Sandboxes**: create commands, **Publish**, then **Deploy**. The UI hides Kubernetes-only controls (replicas, autoscale, remote URL, CPU requests). Without profile `sandbox`, use a [remote MCP URL](https://github.com/Guestbyte/gratiamesh/blob/main/docs/SANDBOX_ADMIN.md#remote-sandboxes-bare-metal-url--probe).

Build the operator image locally: `docker build -t gratiamesh-sandbox-operator:local --build-arg ROLE=sandbox-operator .`

**Runtimes:** Python pulls `python:3.12-alpine`; Node pulls `node:22-alpine`. **Go** needs the MCP runner image (`guestbyte/gratiamesh:mcp-go` from Docker Hub after release, or build once on the host):

```bash
docker build -t gratiamesh-mcp-go:local \
  -f gratia-backend/internal/sandbox/operator/Dockerfile \
  gratia-backend/internal/sandbox/operator
# .env: GRATIA_MCP_GO_IMAGE=gratiamesh-mcp-go:local   # if Hub tag not pulled yet
```

Go sandboxes need more memory (~1 Gi limit in defaults); on a 4 GiB VPS deploy one Go runner at a time.

## Observability (optional)

```bash
docker compose --profile memory --profile observability up -d
```

On a public VPS add `--profile public` as well. Prometheus stays on `127.0.0.1:9090`. Grafana listens on `127.0.0.1:3000` and, with the public profile, Caddy also serves it at `https://$GRATIA_PUBLIC_HOST/grafana/` on the certificate you already have. There is no `grafana.` subdomain unless you add that DNS name yourself. Login is Grafana’s own admin user; anonymous access and sign-up stay off. Set `GRATIA_METRICS_SCRAPE_TOKEN`, `GF_SECURITY_ADMIN_PASSWORD`, and `GF_POSTGRES_PASSWORD` in `.env` before the first start. `install-compose.sh up --public --observability` fills the public Grafana URL. Retention is 3 days.

Grafana loads the Official dashboards from `deploy/observability/dashboards` (Overview, CISO, FinOps, Education, Data Engineer, Agent) plus Caddy. Prometheus scrapes the API, the worker, Caddy (`:2019/metrics` on the Docker network only), Grafana, and itself. Business panels use a read-only Postgres role `gratiamesh_grafana` on schema `gratia_metrics`.

| Service | Reservation | Limit |
|---------|-------------|-------|
| Prometheus | 128 MiB | 384 MiB |
| Grafana | 128 MiB | 384 MiB |
