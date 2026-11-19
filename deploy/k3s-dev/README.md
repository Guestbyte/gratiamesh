# k3s-dev — GratiaMesh development environment on Kubernetes

> Official local development environment. Replaces **docker-compose** (deprecated). Single-node **k3s** cluster with Helm, Traefik ingress, and local TLS (`*.gratiamesh.local`).

## Cluster components (dev mode)

- **k3s** single-node (uses embedded containerd).
- **Helm** to install/upgrade the gratia chart.
- **MetalLB** disabled by default (single-node k3s does not need LoadBalancer).
- **Traefik** (k3s default ingress controller) for HTTP access to `api`.

## Chart-installed components

- **PostgreSQL** (with pgvector for embeddings).
- **Bifrost** (LLM gateway, if `bifrost.enabled=true`).
- **SeaweedFS** (S3-compatible for objects).
- **MinIO** (S3 alternative, optional).
- **Tika** (knowledge text extraction).
- **Redis** (optional, for V2).
- **gratiamesh-api** (Deployment with air + bind-mount of `gratia-backend/`)
- **gratiamesh-worker** (same binary in dev; air + bind-mount)
- **gratiamesh-lite** (optional, `GRATIA_ROLE=lite`, all-in-one).

## Installation modes

| Mode | Command | Images | Volumes | RAM per pod | Use |
|---|---|---|---|---|---|
| **dev** | `make dev` | `golang:1.26-alpine` + air | code bind-mount, hot-reload | ~1 vCPU req · ~1.5 Gi req | Edit code and see changes instantly |
| **dev + air (live-reload)** | `make dev-air` | `gratiamesh-dev:dev` (Dockerfile.dev) | code bind-mount | same as dev | Live-reload with air (requires `sudo ./import-image.sh gratiamesh-dev:dev`) |
| **prod** | `make prod` | `gratiamesh-api:[VERSION]` (distroless) + `gratiamesh-worker:[VERSION]` (debian-slim) | image-only, ns `gratiamesh-prod` | 2× api + 2× worker (~128Mi req each) | Minimal local prod with HA (2 replicas) |
| **prod-api** | `make prod-api` | alias of `make prod` | image-only | 2× api + 2× worker | Same as local prod |
| **prod-worker** | `make prod-worker` | alias of `make prod` | image-only | 2× api + 2× worker | Same as local prod |
| **lite** | `make lite` | `gratiamesh-worker:[VERSION]` (debian-slim, single-binary) | image-only | 1Gi lite | Try single-binary with DuckDB |

**Image naming (see `docs/DATA_AGENT_PLAN.md` §2.1 and `docs/DEPLOY.md` §3):**

| Image | Build tag | CGO | Base | Role |
|--------|-----------|-----|------|-----|
| `gratiamesh-api:[VERSION]` | `-tags api` | 0 | `gcr.io/distroless/static-debian12:nonroot` | API (HTTP) |
| `gratiamesh-worker:[VERSION]` | `-tags worker` | 1 | `debian:bookworm-slim` | Worker (DuckDB) |
| `gratiamesh-dev:dev` | — | — | `golang:1.26-alpine` + air | Dev with live-reload (optional) |

## Quick start

```bash
# 1. Install k3s (single-node, no LoadBalancer)
cd deploy/k3s-dev
make install

# 2. Install mkcert (self-signed cert for *.gratiamesh.local)
make mkcert-install

# 3. Add /etc/hosts entries
make hosts-add

# 4. Generate cert + create Secret in k3s
make mkcert-generate

# 5. Install gratia chart in dev mode (with air + hot-reload)
make dev

# 6. (Optional) Demo seed: LLMs, knowledge, and agents
make seed

# 7. View api logs
make logs-api

# 8. View worker logs
make logs-worker

# 9. When finished
make dev-down
```

### Local production (parallel to dev)

Same k3s cluster, separate namespace and release (`gratiamesh-prod`). Does not interfere with `make dev`.

```bash
cd deploy/k3s-dev
make mkcert-generate    # TLS for gratiamesh + gratiamesh-prod (includes gratiamesh.prod.local)
make hosts-add          # includes gratiamesh.prod.local
make prod-clean         # wipe ns + PVs (prod only; does not touch dev)
make mkcert-generate    # TLS secret again in gratiamesh-prod
make prod               # build image + helm install (2× api, 2× worker, minimal resources)
make prod-status
make seed GRATIA_URL=https://gratiamesh.prod.local   # from repo root
./scripts/smoke-prod-local.sh
make prod-down          # uninstall prod only
```

- **API + UI**: `https://gratiamesh.prod.local`
- **OpenAI-compatible**: `https://gratiamesh.prod.local/v1`
- **Functional checklist** (assistant boot, sandboxes, chat): [`docs/PROD_LOCAL_SMOKE.md`](../../docs/PROD_LOCAL_SMOKE.md)
- On startup, `platformassist.Ensure` creates `gratia-assistant` + `gm_*` tools without needing seed.

Cluster consumption: [`docs/DEPLOY.md`](../../docs/DEPLOY.md) (**dev** and **prod** sections).

### Dev sizing (`values-dev.yaml`)

Namespace `gratiamesh` · 1× api + 1× worker · `golang:1.26-alpine` + air image (code bind-mount).

| Pod | Request | Limit | Typical idle use |
|-----|---------|--------|-----------------|
| api (air) | 100m / 256Mi | 1 CPU / 1Gi | ~15m · ~83Mi |
| worker (air) | 500m / 512Mi | 2 CPU / 2Gi | ~21m · ~162Mi |
| postgres | 100m / 256Mi | 500m / 1Gi | ~1m · ~155Mi |
| bifrost | 100m / 128Mi | 500m / 512Mi | ~100m · ~133Mi |
| seaweedfs | 100m / 128Mi | 500m / 512Mi | ~2m · ~137Mi |
| tika | 100m / 256Mi | 500m / 1Gi | ~3m · ~165Mi |

**Sum of requests:** ~1 vCPU · ~1.5 Gi RAM · **Real idle use:** ~0.8–1 Gi in pods  
**Recommended node (dev only):** 2 vCPU · **6 Gi RAM** · ≥25 Gi disk  
**Extra host disk (bind-mounts):** `~/go/pkg/mod` (~2–7 Gi) + `~/.cache/go-build` (~0.5–1 Gi) + `gratia-backend/` source (~200 Mi)

If **dev + prod** run on the same k3s, add both profiles (~1.5 + ~1.2 Gi requests ≈ **2.7 Gi** scheduling + k3s overhead).

### Prod sizing (`values-prod.yaml`)

Single prod profile: **low requests + 2 replicas** api/worker to test load balancing without over-provisioning.

| Layer | Mechanism | Notes |
|------|-----------|-------|
| HTTP (UI, REST, `/v1`) | Ingress → Service `api` → round-robin | Scale with `api.replicas` |
| Jobs (`background_jobs`) | `SKIP LOCKED` per pod | Scale with `worker.replicas`; pending `GRATIA_ROLE` split |
| Postgres / Bifrost / Tika / SeaweedFS | 1 replica each | Vertical or managed services in real prod |

**Minimum recommended node:** 2 vCPU · 4 Gi RAM · ≥20 Gi free disk (see DEPLOY.md for PVC + image breakdown).

**SeaweedFS (dev):** PVC `5Gi`, `-volumeSizeLimitMB=512` (smaller `*.dat` files). A Bound PVC **cannot** be shrunk in-place: `make recover-disk` or `make dev-clean && make dev`.

**DiskPressure / Evicted pods:** kubelet default soft eviction (`nodefs <15%`) taints the node when `/` is low. Tune thresholds and recreate SeaweedFS with `make recover-disk` (asks for sudo).

## Local endpoints (after `make dev` + `make mkcert-generate`)

- **API + UI (HTTPS)**: `https://gratiamesh.local`
- **OpenAI-compatible API**: `https://gratiamesh.local/v1` (Bearer `sl_*` API key)
- **Seed login**: `root` / `root`

In-cluster services (access via `kubectl port-forward` if needed): PostgreSQL, worker gRPC.

Optional Ingress hosts (HTTP debug, after `make hosts-add`):

| Host | Service |
|------|----------|
| `https://gratiamesh.local` | API + UI |
| `https://bifrost.gratiamesh.local` | Bifrost LLM gateway |
| `https://seaweedfs.gratiamesh.local` | SeaweedFS S3 API |
| `https://tika.gratiamesh.local` | Apache Tika |

## TLS (local HTTPS)

Dev uses **mkcert** to generate a self-signed cert valid for `*.gratiamesh.local`. Same pattern as the SofIA reference Helm chart (external project).

**Workflow:**

```bash
# 1. Install mkcert (downloads binary to /usr/local/bin)
make mkcert-install

# 2. Generate self-signed cert for gratiamesh.local, *.gratiamesh.local, localhost, 127.0.0.1
#    Output: ~/certs/gratiamesh.pem + gratiamesh-key.pem
make mkcert-generate

# 3. Configure /etc/hosts (must have 127.0.0.1 gratiamesh.local, etc.)
make hosts-add   # idempotent: adds missing entries

# 4. When you install the chart (make dev), Traefik uses Secret gratiamesh-local-tls
make dev
```

**Secret `gratiamesh-local-tls` is created in namespace `gratiamesh`.** Chart Ingress (`values-dev.yaml`) references it automatically. **Nothing else required.**

**If Traefik reports cert mismatch:** run `make mkcert-generate` again (overwrites the Secret).

**Cleanup:** `make tls-clean` (deletes K8s Secret; files in `~/certs/` are kept).

## Structure

```
deploy/k3s-dev/
├── README.md                # this file
├── Makefile                 # dev/prod/lite commands
├── install.sh               # installs k3s + configures kubectl
├── uninstall.sh             # destroys the cluster
├── k3s-config.yaml          # k3s config (traefik, no servicelb)
└── helm/
    └── gratiamesh/
        ├── Chart.yaml
        ├── values.yaml              # defaults
        ├── values-dev.yaml          # dev mode (golang + air + bind mounts)
        ├── values-prod-api.yaml     # production-like API
        ├── values-prod-worker.yaml  # production-like worker
        ├── values-lite.yaml         # single-binary with DuckDB
        └── templates/
            ├── _helpers.tpl
            ├── api-deployment.yaml
            ├── worker-deployment.yaml
            ├── lite-deployment.yaml
            ├── api-service.yaml
            ├── worker-service.yaml
            ├── api-ingress.yaml
            ├── api-serviceaccount.yaml
            ├── api-configmap.yaml
            ├── api-secret.yaml
            ├── bifrost-configmap.yaml
            ├── bifrost.yaml
            ├── postgres.yaml
            ├── seaweedfs.yaml
            ├── minio.yaml
            ├── tika.yaml
            └── redis.yaml
```

`make dev` injects bind-mount paths via `--set` (repo `gratia-backend/`, host Go cache). No machine paths in git.

## Differences from `docker-compose`

| Aspect | docker-compose | k3s-dev |
|---|---|---|
| Runtime | Docker Compose | k3s (k8s) |
| Prod-like | No (overlays, network names) | Yes (same K8s primitives) |
| Network policy | No | Yes (K8s NetworkPolicy) |
| Resource limits | Optional | Strict (CPU/memory) |
| HPA | No | Yes (with metrics-server) |
| Ingress | Traefik container | Traefik ingress controller |
| Rollout | recreate | rolling update |
| Health checks | Optional | readiness + liveness probes |
| Live reload | docker volumes | k8s volumes + air (Go) or vite watch (UI) |
| HTTPS/TLS | Manual | cert-manager (optional) |
| Multi-cluster | No | Yes (you can add k3s nodes) |

## Troubleshooting

- **`make install` fails with "k3s already running"**: run `make uninstall` first.
- **`make dev` fails with "namespace not found"**: run `make install` first.
- **Cannot run `kubectl`**: you need `export KUBECONFIG=~/.kube/config` or use `k3s kubectl` directly.
- **air hot-reload does not detect changes**: verify bind-mount (`kubectl exec` into api pod, `ls /app`). `make dev` mounts `$(REPO_ROOT)/gratia-backend`.
- **api pod stuck in `CrashLoopBackOff`**: migrations may not have run. `make logs-api` for the error.
- **`make dev-down` leaves dangling volumes**: run `make dev-clean` to clean orphan volumes.
- **k3s uses too much RAM**: disable optional services (bifrost, minio, tika) in `values-dev.yaml`. For Tika in prod/demo internal-only, see checklist in `docs/DEPLOY.md` (optional Tika section) — first `extraction_mode=internal`, then `--set tika.enabled=false`.
- **Shared agent memory (ai-memory)**: opt-in with `aiMemory.enabled=true` and tokens `aiMemory.rootToken` / `aiMemory.tokenPepper` (same as `make memory-secrets` on bare). Worker provisions via HTTP (`GRATIA_MEMORY_PROVISION_MODE=http_admin`). See `docs/MEMORY_ADMIN.md`.

## Next steps

- Add `cert-manager` for dev TLS (optional).
- ~~Add `prometheus + grafana` for metrics (optional).~~ → `make observability-up` ([`PLAN_PROMETHEUS_GRAFANA.md`](../../docs/PLAN_PROMETHEUS_GRAFANA.md)).
- Add `k6` or `locust` for load testing.
- Migrate from `make dev` to `tilt` or `skaffold` (richer live reload).