# Release binaries (bare-metal) — F1

> Plan: [`PLAN_BARE_METAL_DEPLOY.md`](PLAN_BARE_METAL_DEPLOY.md) §F1 · Decision D8: **Linux only** amd64/arm64 as server binaries.

## What the target produces

```bash
make build-binaries
```

Builds 4 Linux binaries (`GOOS=linux`, `-trimpath`, `ldflags '-s -w'`) in `bin/`:

- **api:** `CGO_ENABLED=0`, tag `api` (no DuckDB).
- **worker:** `CGO_ENABLED=1`, tag `worker` (parity with `gratiamesh-worker` image).

| File | Role | Build tag |
|---|---|---|
| `bin/gratia-api-linux-amd64` | HTTP API (`GRATIA_ROLE=api`) | `api` |
| `bin/gratia-api-linux-arm64` | same, ARM64 | `api` |
| `bin/gratia-worker-linux-amd64` | Worker (`GRATIA_ROLE=worker`) | `worker` |
| `bin/gratia-worker-linux-arm64` | same, ARM64 | `worker` |

- API or worker only: `make build-binaries-api` / `make build-binaries-worker`.
- Other architectures: `make build-binaries GOARCHES="amd64"`.
- Version injected via `-X gratia/internal/build.Version=<VERSION>-<short git sha>` (e.g. `0.2.0-3ab12cd`); visible on the build info endpoint. Override: `make build-binaries VERSION=1.0.0`.
- Docker Hub images (`api-X.Y.Z`, `worker-X.Y.Z`) and git tag `vX.Y.Z` are published by CI. See [`RELEASE_IMAGES.md`](RELEASE_IMAGES.md).
- Requires Go 1.26+ (`make check-go` runs first). `bin/` is in `.gitignore`.

## Dependencies (compose)

Binaries talk over URL to deps in [`deploy/bare/docker-compose.deps.yml`](../deploy/bare/docker-compose.deps.yml) (Postgres 18, Bifrost, Tika, SeaweedFS):

```bash
cd deploy/bare && docker compose -f docker-compose.deps.yml up -d
```

You do not need to run the compose `api`/`worker` containers: the binary runs on the host (or another VM) pointing at the same services.

## Minimum environment variables

API and worker read the same config from the environment (see `deploy/bare/env.dev.example`):

```bash
export GRATIA_ROLE=api            # or worker
export JWT_SECRET="change-this-to-a-secret-of-at-least-32-characters"  # REQUIRED: binary will not start without it
export DATABASE_URL="postgres://gratiamesh:***@127.0.0.1:5432/gratiamesh?sslmode=disable&search_path=gratia,public"
export BIFROST_BASE_URL="http://127.0.0.1:8080"
export BIFROST_ENCRYPTION_KEY="changeme"
export S3_ENDPOINT="http://127.0.0.1:8333"
export S3_ACCESS_KEY="gratia"
export S3_SECRET_KEY="gratia_dev_secret"
export S3_BUCKET="gratia"
export S3_REGION="us-east-1"
export S3_FORCE_PATH_STYLE="true"
export TIKA_BASE_URL="http://127.0.0.1:9998"
```

(The worker inherits DB/S3 config; roles are selected with `GRATIA_ROLE`, decision D3 — unchanged from the Docker image.)

## Startup

```bash
./bin/gratia-api-linux-amd64    # HTTP :8080 (default port)
GRATIA_ROLE=worker ./bin/gratia-worker-linux-amd64
```

To change the port use `PORT` as an **integer without colons** (`PORT=8090`;
the `:8090` form fails with "too many colons in address"). The worker also exposes
metrics on `:9091` (`METRICS_PORT`) and gRPC on `:8081` (`GRPC_PORT`).

## Minimal systemd (example)

`/etc/systemd/system/gratia-api.service`:

```ini
[Unit]
Description=GratiaMesh API
After=network-online.target
Wants=network-online.target

[Service]
User=gratia
EnvironmentFile=/etc/gratia/env
Environment=GRATIA_ROLE=api
ExecStart=/usr/local/bin/gratia-api
Restart=on-failure
RestartSec=5
# Basic hardening
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true

[Install]
WantedBy=multi-user.target
```

`/etc/systemd/system/gratia-worker.service` is identical with `GRATIA_ROLE=worker` and `ExecStart=/usr/local/bin/gratia-worker`.

`/etc/gratia/env` (chmod 600) contains the variables from the section above.

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now gratia-api gratia-worker
systemctl status gratia-api
```