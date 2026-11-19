# Deployment Guide

> Local deploy: **Compose DEV** recommended (`make bare-compose-up` → Air + bind-mount; [`deploy/bare/README.md`](../deploy/bare/README.md)). Smoke with static images: `make bare-compose-prod`. Host fallback: `make bare-dev`. **k3s + Helm** (`deploy/k3s-dev/`) = advanced / HA.  
> Datastore: PostgreSQL **18** + pgvector (`0.8.6-pg18`) — [`PLAN_POSTGRES_18.md`](PLAN_POSTGRES_18.md).

## Quick start (automated)

```bash
cd deploy/k3s-dev
make install          # k3s (first time only)
make mkcert-install   # local TLS (first time only)
make hosts-add
make mkcert-generate
make dev              # development (air + hot-reload)
# or
make prod             # local prod (distroless, 2× api + 2× worker)
```

Command and mode detail: [`deploy/k3s-dev/README.md`](../deploy/k3s-dev/README.md).

### What the chart does without manual steps

When GratiaMesh pods start (`make dev` / `make prod`), the binary:

- Waits for PostgreSQL and applies embedded **Goose migrations**.
- Creates extensions (`pgvector`, `pg_trgm`, `pgcrypto`) and schema `gratia` via migrations.
- Inserts seed user **`root` / `root`** (migration `00001`) — rotate in any non-dev environment.
- Connects to Bifrost, SeaweedFS, and Tika deployed by the same chart.

**You do not need** to create the DB by hand, run `goose up`, or start the binary outside the chart if you use k3s-dev.

### Manual steps (only these)

| Step | When | Command / action |
|------|------|------------------|
| `/etc/hosts` + local TLS | First time on the machine | `make hosts-add` · `make mkcert-generate` |
| Rotate secrets | Before exposing beyond localhost | Edit `values-prod.yaml` (`jwt.secret`, `bifrost.encryptionKey`, S3 keys) |
| Demo seed (LLMs, knowledge, agents) | Optional | `make seed` or `make seed GRATIA_URL=https://gratiamesh.prod.local` |
| LLM providers | For real chat | Configure API keys in Bifrost (`https://bifrost*.gratiamesh.local` / `https://bifrost.gratiamesh.prod.local`) |
| Internet prod | Public TLS + strong secrets | Reverse proxy (Nginx/Traefik) + managed Postgres/S3 (see below) |

Tras `make prod`: **https://gratiamesh.prod.local** · login `root` / `root`.

### Pod roles (`GRATIA_ROLE`)

The Helm chart sets `GRATIA_ROLE=api` on `api` pods and `GRATIA_ROLE=worker` on `worker` pods (see `deploy/k3s-dev/helm/gratiamesh/templates/`). Since R13, **`GRATIA_ROLE` is required**: the binary fails with `[boot] FATAL: roles: GRATIA_ROLE is required` if the env is unset or not `api|worker`. The chart also fails render if `values.api.role` or `values.worker.role` are empty.

| `GRATIA_ROLE` | Public HTTP | Job runner | Use |
|---------------|-------------|------------|-----|
| `api` | yes | no | API + UI + chat, does not compete for jobs |
| `worker` | no (gRPC health only) | yes | Processes `background_jobs` and reconciles |
| `all` (default if empty) | yes | yes | Transitional compat (single api+worker pod; log warning) |

**Schedules** (Bifrost reconcile, knowledge S3/Drive/Git/Web/M365 sync) run on all pods but only enqueue jobs; the worker executes them.

Unknown values cause `log.Fatalf` on startup.

---

## Docker images

**Naming convention (ver `DATA_AGENT_PLAN.md` §2.1 y §2.7):**

The monorepo builds the same binary con dos **build tags** variants. Each build tag produces a different Docker image. **Role (api/worker) is selected at build time**, not at runtime.

| Imagen | Build tag | CGO | Base | Contenido |
|--------|-----------|-----|------|-----------|
| `gratiamesh-api:[VERSION]` | `-tags api` | 0 | `gcr.io/distroless/static-debian12:nonroot` | Binary + embedded Astro UI. **Does NOT load DuckDB.** Sirve HTTP en `:8080`. |
| `gratiamesh-worker:[VERSION]` | `-tags worker` | 1 | `debian:bookworm-slim` | Binary with embedded DuckDB. Sirve gRPC en `:8081`. Runs analytical queries. |

**Deployment modes** (defined by chart values `deploy/k3s-dev/helm/gratiamesh/`):

| Modo | Chart values | Images used | Description |
|------|--------------|-----------------|-------------|
| `prod` (default) | `values.yaml + values-prod-api.yaml` | `gratiamesh-api:[VERSION]` + `gratiamesh-worker:[VERSION]` | 2 deployments separados, high performance, distroless on api. |
| `lite` | `values.yaml + values-lite.yaml` | `gratiamesh-worker:[VERSION]` (single-binary) | 1 deployment with everything, CGO=1 (libstdc++), DuckDB embebido. Edge/education/dev. |
| `dev` | `values.yaml + values-dev.yaml` | `golang:1.26-alpine` (runtime) + bind-mount of source code | No custom image. Compiles in the pod. No live-reload (via cached `go run`/`go build` in `/tmp`). |
| `dev + air` (live-reload) | `values.yaml + values-dev.yaml` + `gratiamesh-dev:dev` | `gratiamesh-dev:dev` (Dockerfile.dev) + bind-mount of source code | Local image with air pre-installed. Requires `sudo ./import-image.sh gratiamesh-dev:dev`. |

**Typical sizes** (medidos con `make docker-build` en k3s-dev, 2026-07-04):

| Imagen | Measured size | Notes |
|--------|---------------|-------|
| `gratiamesh-api:[VERSION]` | **63 MB** | `gcr.io/distroless/static-debian12:nonroot` + UI Astro embebida. CGO=0, `-tags api`. Build con `golang:1.26-alpine`. |
| `gratiamesh-worker:[VERSION]` | **146 MB** | `debian:bookworm-slim` + libstdc++6. CGO=1, `-tags worker`. Build con `golang:1.26-bookworm` (glibc) para coherencia con el runtime. ~80 MB extra vienen del base image, no del binario. |
| `gratiamesh-dev:dev` | **~300 MB** | `golang:1.26-alpine` + air + binario cacheado. |

El binario Go suelto (`make build` → `bin/gratia`) ronda **~16 MB** (CGO=0). En dev no se empaqueta en imagen custom: se compila dentro del pod (o desde el `Dockerfile.dev`).

**Production build** (from the repo root, with root `Dockerfile` or `gratia-backend/Dockerfile` — equivalent):

```bash
# Build api (distroless, CGO=0)
docker build -t gratiamesh-api:0.1.0 -f Dockerfile \
    --build-arg ROLE=api .

# Build worker (debian-slim, CGO=1, DuckDB)
docker build -t gratiamesh-worker:0.1.0 -f Dockerfile \
    --build-arg ROLE=worker .
```

Or with the root `Makefile` (shortcuts):

```bash
make docker-build        # both images
make docker-build-api    # gratiamesh-api only
make docker-build-worker # gratiamesh-worker only
```

**The k3s-dev `Makefile` automates this** (ver `deploy/k3s-dev/Makefile`):

```bash
cd deploy/k3s-dev
make build   # = make docker-build + frontend-embed + import-image
make prod    # = build + helm upgrade con gratiamesh-api + gratiamesh-worker
```

**Build dev** (con air + bind-mount, opcional):

```bash
docker build \
    --build-context backend=./gratia-backend \
    -f deploy/k3s-dev/helm/gratiamesh/Dockerfile.dev \
    -t gratiamesh-dev:dev \
    deploy/k3s-dev/helm/gratiamesh

sudo ./deploy/k3s-dev/import-image.sh gratiamesh-dev:dev
```

**Planned tags** (not built yet):

| Imagen | Uso | Estado |
|--------|-----|--------|
| `gratiamesh:operator` | Sandbox deploy (does not replace the API) | ⬜ — [`WORKFLOWS_SANDBOX_IMPLEMENTATION_PLAN.md`](WORKFLOWS_SANDBOX_IMPLEMENTATION_PLAN.md) |

---

## Cluster consumption (k3s, local dev)

Measured with `make dev` (`values-dev.yaml`), namespace `gratiamesh`, pods estables con air (no active compile), **2026-07-03**.

### CPU and memory (pods)

| Pod | Replicas | Request (c/u) | Limit (each) | Typical idle use |
|-----|----------|---------------|--------------|-----------------|
| gratiamesh-api (air) | 1 | 100m / 256Mi | 1 CPU / 1Gi | ~15m · ~83Mi |
| gratiamesh-worker (air) | 1 | 500m / 512Mi | 2 CPU / 2Gi | ~21m · ~162Mi |
| postgres | 1 | 100m / 256Mi | 500m / 1Gi | ~1m · ~155Mi |
| bifrost | 1 | 100m / 128Mi | 500m / 512Mi | ~100m · ~133Mi |
| seaweedfs | 1 | 100m / 128Mi | 500m / 512Mi | ~2m · ~137Mi |
| tika (`latest-full`) | 1 | 100m / 256Mi | 500m / 1Gi | ~3m · ~165Mi |

**Suma requests (scheduling):** ~1 vCPU · ~1.5 Gi RAM  
**Sum limits:** ~5 vCPU · ~6 Gi RAM  
**Real idle use in pods:** ~0.8–1 Gi RAM (api+worker lighter than prod distroless in RAM due to in-process Go runtime, but air worker uses more than `gratiamesh-api:[VERSION]` idle)

**Expected peaks (not idle):**

| Activity | Componente | Effect |
|-----------|------------|--------|
| First api/worker pod start | air + `go install` | CPU alto, egress a `proxy.golang.org` |
| Guardar `.go` (hot-reload) | api/worker | CPU ~1–2 cores during `go build` (1/2 CPU limit) |
| Knowledge / embedding indexing | worker + bifrost | worker RAM up to 2Gi; Bifrost CPU |
| Chat / LLM | bifrost | CPU 200–400m sustained |

```bash
kubectl top pods -n gratiamesh
kubectl get deploy,sts -n gratiamesh \
  -o custom-columns='NAME:.metadata.name,REPLICAS:.spec.replicas,CPU_REQ:.spec.template.spec.containers[0].resources.requests.cpu,MEM_REQ:.spec.template.spec.containers[0].resources.requests.memory'
```

### Storage

| Resource | Typical size | Notes |
|---------|---------------|-------|
| PVC PostgreSQL | 5 Gi provisioned | ~50–200 Mi empty; ~200 Mi after seed |
| PVC SeaweedFS | 20 Gi provisioned | ~10–50 Mi empty; **several Gi** tras `make seed` (knowledge) |
| k3s images (containerd) | ~2–3 Gi | `golang:1.26-alpine`, `pgvector`, Bifrost, SeaweedFS, Tika |
| Bind-mount `~/go/pkg/mod` | 2–7 Gi on host | Compartido api/worker; crece con dependencias |
| Bind-mount `~/.cache/go-build` | 0.5–1 Gi on host | Go build cache |
| Fuente `gratia-backend/` | ~200 Mi | Repo on host |

```bash
kubectl get pvc -n gratiamesh
kubectl exec -n gratiamesh gratiamesh-dev-postgres-0 -- du -sh /var/lib/postgresql
kubectl exec -n gratiamesh gratiamesh-dev-seaweedfs-0 -- du -sh /data
du -sh ~/go/pkg/mod ~/.cache/go-build
```

**Recommended node disk (dev only):** ≥**25 Gi** free (PVC 25 Gi + images + host caches + anti-eviction margin).

**Dev + prod on the same k3s:** sumar ~15 Gi PVC prod + ~1.2 Gi requests RAM prod + imagen `gratiamesh-api:[VERSION]` (~62 MB). Comfortable RAM: **8 Gi** en el nodo.

---

## Consumo del cluster (k3s, prod local)

Measured with `make prod` (`values-prod.yaml`: 2× api, 2× worker), namespace `gratiamesh-prod`, idle without active load.

### CPU and memory (pods)

| Pod | Replicas | Request (c/u) | Limit (each) | Typical idle use |
|-----|----------|---------------|--------------|-----------------|
| gratiamesh-api | 2 | 50m / 128Mi | 500m / 384Mi | ~2m CPU · ~17Mi RAM |
| gratiamesh-worker | 2 | 50m / 128Mi | 500m / 384Mi | ~2m CPU · ~17Mi RAM |
| postgres | 1 | 100m / 256Mi | 500m / 768Mi | ~4m CPU · ~150Mi RAM |
| bifrost | 1 | 50m / 128Mi | 500m / 512Mi | picos CPU · ~160Mi RAM |
| seaweedfs | 1 | 50m / 64Mi | 300m / 384Mi | ~3m CPU · ~30Mi RAM |
| tika (`latest-full`) | 1 | 50m / 256Mi | 500m / 768Mi | ~4m CPU · ~136Mi RAM |

**Suma requests:** ~450m CPU · ~1.2 Gi RAM  
**Sum limits:** ~3.5 vCPU · ~3.2 Gi RAM  
**Images in containerd:** ~2–4 Gi (Gratia ~62 MB ×1 on shared disk + Postgres, Bifrost, SeaweedFS, Tika).

```bash
kubectl top pods -n gratiamesh-prod
kubectl get pvc -n gratiamesh-prod
kubectl exec -n gratiamesh-prod gratiamesh-prod-postgres-0 -- du -sh /var/lib/postgresql
kubectl exec -n gratiamesh-prod gratiamesh-prod-seaweedfs-0 -- du -sh /data
```

### Storage (PVC)

| Volume | PVC (greenfield) | Empty | After `make seed` |
|---------|------------------|-------|------------------|
| PostgreSQL | 5 Gi | ~50–150 Mi | crece con embeddings |
| SeaweedFS | 10 Gi | ~10–50 Mi | crece con uploads (demo: several Gi) |

**Recommended node disk:** ≥20 Gi free (PVC + images + margin). PVCs **do not shrink** in-place; `make prod-clean` + reinstall to change size.

---

## Cloud production sizing

> **Disclaimer:** **indicative** figures, based on workload measured en `make prod` (~450 m CPU / ~1.2 Gi RAM in *requests*, ~3.5 vCPU / ~3.2 Gi RAM in *limits*, +15 Gi PVC, Tika con OCR incluido). **Prices as of 2026-08** (USD/mes, on-demand, without reservations or Savings Plans). Validate with the provider calculator before any deploy.

El chart Helm de `deploy/k3s-dev/helm/gratiamesh/` es portable: cualquier cluster Kubernetes 1.30+ deploys with `helm upgrade --install` y los mismos `values-*.yaml`. Sizing boils down to three questions: (a) **how many nodes?**, (b) **which SKU per node?**, (c) **which storage class?**

### Reference workload (what nodes must run)

Sum of *requests* (what the scheduler reserves) and *limits* (ceiling) on baseline `values-prod.yaml`:

| Componente | Replicas | Request c/u | Limit c/u | PVC | Notes |
|---|---|---|---|---|---|
| `gratiamesh-api` | 2 | 50 m / 128 Mi | 500 m / 384 Mi | — | Distroless, CGO=0, ~63 MB |
| `gratiamesh-worker` | 2 | 50 m / 128 Mi | 500 m / 384 Mi | — | Debian-slim, CGO=1, DuckDB |
| `postgres` | 1 | 100 m / 256 Mi | 500 m / 768 Mi | **10 Gi** | StatefulSet, requiere SSD |
| `bifrost` | 1 | 50 m / 128 Mi | 500 m / 512 Mi | — | Proxy LLM, picos de CPU |
| `seaweedfs` | 1 | 50 m / 64 Mi | 300 m / 384 Mi | **5 Gi** | S3-compatible |
| `tika` | 1 | 50 m / 256 Mi | 500 m / 768 Mi | — | `apache/tika:latest-full` con OCR |
| **Total** | **8 pods** | **~450 m / ~1.2 Gi** | **~3.5 vCPU / ~3.2 Gi** | **15 Gi** | |

**Practical rules to convert this to nodes:**

- **Tika with OCR** is heaviest on CPU/RAM when uploads run → always reserve at least **1 Gi RAM / 500 m CPU** per node that may host it.
- **Postgres** needs SSD with low latency (<10 ms p99); in cloud use *managed disks* (Premium SSD v2 / gp3) y *StorageClass* con `volumeBindingMode: WaitForFirstConsumer`.
- **SeaweedFS** tolera HDD pero penaliza latencia en lecturas; SSD recommended.
- Go binary is very RAM-efficient (~17 Mi per `api`/`worker` pod), but *limits* are high for spike headroom (mass embedding, RAG, analytical DuckDB).
- Con el perfil HA (`values-prod-ha.yaml`) el HPA can scale api to 6 replicas and KEDA workers to 4 → size for **at least double** baseline if you enable HA.

### Azure Kubernetes Service (AKS)

**Official provider constraints (revisado 2026-07-13):**
- System node pool: minimum **2 vCPU / 4 GiB RAM per node**, **minimum 2 nodos** (Microsoft recomienda **3** para HA). VMs serie B **not supported** en system pools.
- User node pools: minimum **2 vCPU / 2 GiB RAM** per node.

#### Baseline minimum "Production Economy" (single node pool)

Recommended for GratiaMesh con basic HA profile:

| Resource | Configuration |
|---|---|
| **System + user node pool** | `Standard_D2ds_v5` (2 vCPU / 8 GiB), **3 nodos** (meets uptime SLA, tolerates 1 node down) |
| **Disco OS** | Premium SSD v2, 64 Gi per node |
| **StorageClass** | `managed-csi-premium` (Azure Disks, *WaitForFirstConsumer*) para Postgres/SeaweedFS |
| **Postgres PVC** | 10 Gi, Premium SSD v2 (~3000 IOPS / 125 MiB/s incluidos) |
| **SeaweedFS PVC** | 5 Gi, Premium SSD v2 |
| **Ingress** | Traefik (incluido) o Application Gateway Ingress Controller |
| **Container Registry** | ACR (free for basic tier), push `gratiamesh-api:[VER]` y `gratiamesh-worker:[VER]` |

**Indicative cost (westeurope, on-demand, 2026-08):**
- 3 × D2ds_v5 ≈ **3 × $99 ≈ $297/mes** (compute)
- 3 × 64 Gi Premium SSD v2 ≈ **3 × ~$30 ≈ $90/mes** (OS disk)
- 15 Gi PVC prod ≈ **~$5–10/mes**
- Load Balancer Standard ≈ **~$25/mes** + traffic
- **Total compute + storage ≈ $400–450/mes** (before egress, Bifrost providers y logs)

> **Why not B-series:** Microsoft prohibits them in system pools due to unpredictable throttling. GratiaMesh tiene Postgres in-cluster — CPU throttling in production causes *connection refused* in cascade.

#### HA with split pools (recommended for real SLA)

| Pool | VM | Nodos | Role |
|---|---|---|---|
| `system` | `Standard_D2s_v5` (2 vCPU / 8 GiB) | 3 | kube-system, CoreDNS, Traefik |
| `user-general` | `Standard_D2ds_v5` (2 vCPU / 8 GiB) | 2 (min) → 6 (HPA) | api, worker, bifrost, seaweedfs, tika |
| `user-data` | `Standard_E2ds_v5` (2 vCPU / 16 GiB) | 2 | postgres (RAM extra para shared_buffers) |

`Standard_DS4_v2` (4 vCPU / 14 GiB) o `Standard_D4ds_v5` (4 vCPU / 16 GiB) are roomier alternatives if you enable KEDA + heavy knowledge indexing from day one.

**Indicative cost:** ~$500–700/mes compute + storage, before reservations. With 1-year Reserved Instances drops to ~$300–450/mes.

#### Storage

- **Premium SSD v2** is the default option in 2026: 3000 IOPS y 125 MiB/s incluidos, scales independently of size.
- Postgres con 10 Gi y carga moderada is plenty; if indexing thousands of knowledge items, go to 20–50 Gi y provision extra IOPS (~3000 IOPS extra ≈ $15/mes).
- Para SeaweedFS Premium SSD v2 or standard HDD if you prioritize cost over latency.

---

### Amazon Elastic Kubernetes Service (EKS)

**Official constraints (reviewed 2026):**
- No published technical minimum per node, pero AWS recommends avoiding nano/micro/small instances in production: kubelet + CNI + DaemonSets overhead eats too much of the node.
- Nodos "good balance" for general production: **m6i/m6a/m7g .xlarge o .2xlarge** (4 vCPU / 16 GiB minimum per node).
- gp3 baseline: **3000 IOPS / 125 MiB/s incluidos**, escalable hasta 80000 IOPS. **Usar instancias EBS-optimized** (todas las modernas lo son).

#### Baseline minimum (Managed Node Groups)

| Resource | Configuration |
|---|---|
| **Node group** | `m6i.large` (2 vCPU / 8 GiB) o `m7g.large` (2 vCPU / 8 GiB, Graviton) |
| **Nodes** | 3 (EKS SLA, tolerates 1 failure) |
| **Disco** | gp3 80 Gi per node, 3000 IOPS provisioned |
| **StorageClass** | `gp3` con `volumeBindingMode: WaitForFirstConsumer` |
| **Postgres PVC** | 10 Gi gp3 (~3000 IOPS included free) |
| **SeaweedFS PVC** | 5 Gi gp3 |
| **Container Registry** | ECR (~$0.10/GB/mes), `gratiamesh-api:[VER]` y `gratiamesh-worker:[VER]` |

**Indicative cost (eu-west-1, on-demand, 2026-08):**
- 3 × m6i.large ≈ **3 × $78 ≈ $234/mes** (compute)
- 3 × 80 Gi gp3 ≈ **3 × ~$9 ≈ $27/mes** (disco)
- 15 Gi PVC prod ≈ **~$5/mes**
- NAT Gateway (1 AZ) ≈ **$33/mes** + traffic
- **Total compute + storage ≈ $300–350/mes**

> **Graviton (m7g.large)** cuts ~25% cost per vCPU y los ARM64 builds de `gratiamesh-{api,worker}` are already supported por el Dockerfile multi-stage. Para HA de Postgres en EKS, usa EBS gp3 en Multi-Attach **no** — Postgres needs an exclusive PVC.

#### HA con Karpenter (recommended para escalar bajo carga real)

Karpenter replaces Managed Node Groups + Cluster Autoscaler and allows on-demand family/size choice:

```yaml
# Example: Karpenter NodePool for GratiaMesh workloads
apiVersion: karpenter.sh/v1
kind: NodePool
metadata: { name: gratia-general }
spec:
  template:
    spec:
      requirements:
        - key: kubernetes.io/arch
          operator: In
          values: ["amd64", "arm64"]
        - key: karpenter.k8s.aws/instance-family
          operator: In
          values: ["m6i", "m7g", "m6a"]
        - key: karpenter.k8s.aws/instance-size
          operator: NotIn
          values: ["nano", "micro", "small"]
      nodeClassRef: { name: default }
```

Minimum: **2 nodos m6i.large / m7g.large**. HA: 3 nodos. Karpenter provisions more nodes of the same type when api HPA or worker KEDA requests it.

**Indicative cost HA:** ~$250–300/mes compute (Graviton, eu-west-1), ~$300–400 con Karpenter + Savings Plan 1 year.

#### Storage

- **gp3** is the modern gp2 replacement: lower price/GB, IOPS independent of size.
- Postgres 10 Gi + 3000 IOPS incluidos ≈ **$1.15/mes**. If you need more (mass indexing), provisioned IOPS extra cuesta **$0.005/IOPS-mes** above 3000.
- Snapshots EBS automatizados for Postgres backup: daily policy, retention 7–30 days (~$0.05/GB-mes).

---

### Kubernetes "manual" sobre VPS (k3s single-node / multi-node)

Para entornos self-hosted (Hetzner Cloud, DigitalOcean, OVH, etc.) con k3s instalado a mano (`curl -sfL https://get.k3s.io | sh -`). **Restricciones oficiales k3s:**
- Server node minimum: **2 vCPU / 2 GiB RAM**; agente minimum: 1 vCPU / 512 MiB.
- Servidor con un workload real consume ~1.6 GiB de RAM solo por el control plane (k3s + etcd embebido).
- Storage: **SSD/NVMe obligatorio**. SD cards / eMMC no sirven para etcd.
- HA requiere **minimum 3 server nodes** (quorum etcd).

#### Baseline minimum — single-node (k3s + todo en uno)

> **Suitable for**: 1–10 active users, knowledge <50 docs, no continuous indexing. **Not critical production** (no redundancy).

| Resource | Minimum | Recommended | Notes |
|---|---|---|---|
| **vCPU** | 2 cores | **4 cores** | Postgres + Bifrost + Tika picos |
| **RAM** | 4 GiB | **8 GiB** | k3s ~1.6 Gi + Postgres ~700 Mi + Tika ~700 Mi + gratia ~600 Mi |
| **Disco** | 40 Gi SSD | **80 Gi NVMe** | OS 8 Gi + PVC 15 Gi + images 5 Gi + logs/margen |
| **Tipo VPS** | Shared vCPU aceptable | **Dedicated vCPU** para prod | Bifrost y Tika tienen picos de CPU que en shared vCPU sufferen |

**Ejemplo concreto Hetzner Cloud (Falkenstein/Nuremberg, 2026-08):**
- `CX32` (4 vCPU shared, 8 GiB RAM, 80 Gi NVMe): **€14.99/mes** (~$16) — single-node GratiaMesh minimum.
- `CCX13` (2 vCPU **dedicated** AMD Milan, 8 GiB RAM, 80 Gi NVMe): **~$18/mes** — CPU garantizada, ideal para Bifrost/Tika.
- `CPX31` (4 vCPU shared, 8 GiB RAM, 160 Gi NVMe): **€20.99/mes** (~$22) — more disk for heavy seed.

> **Shared vs dedicated:** GratiaMesh con Postgres in-cluster no tolera bien throttling de CPU sustained. Si el VPS es shared, monitorizar CPU steal con `top`/`vmstat`. Si sube >10% en picos → migrar a dedicated.

#### Baseline HA — 3 nodos server + 1 nodo data

For serious GratiaMesh production on VPS:

| Nodo | vCPU | RAM | Disco | Role | Coste Hetzner (ej.) |
|---|---|---|---|---|---|
| k3s-server-1 | 4 | 8 GiB | 80 Gi NVMe | control plane + workloads api/worker/bifrost/tika | `CX32` €14.99 |
| k3s-server-2 | 4 | 8 GiB | 80 Gi NVMe | control plane (etcd quorum) | `CX32` €14.99 |
| k3s-server-3 | 4 | 8 GiB | 80 Gi NVMe | control plane (etcd quorum) | `CX32` €14.99 |
| k3s-data-1 (opcional) | 4 | 16 GiB | 200 Gi NVMe | Postgres + SeaweedFS | `CPX41` €38.99 / `CCX23` |
| **Total** | — | — | — | — | **~$50–90/mes** |

**Notes HA VPS:**
- Los 3 servers deben estar en **different zones** del proveedor si are available (Hetzner: fsn1/nbg1/hel1). Si no, al menos en **different physical hosts** — verify with provider.
- Nodo `data` separado aplica `nodeSelector` + `taint` para que solo Postgres y SeaweedFS land there. Ejemplo en `values-prod.yaml`:

```yaml
postgres:
  nodeSelector:
    node-role/gratia-data: "true"
  tolerations:
    - key: dedicated
      operator: Equal
      value: data
      effect: NoSchedule
```

- **Backup outside the cluster**: snapshot semanal del PVC Postgres a S3-compatible externo (Hetzner Storage Box, Backblaze B2, etc.) — k3s no incluye snapshots automatic.

#### Storage en VPS

- **Hetzner Cloud Volumes** (block storage): NVMe, ~€0.05/GiB-mes, IOPS decentes para Postgres. Minimum size 10 Gi.
- **Snapshots**: Hetzner cobra ~€0.01/GiB-mes por snapshot.
- **DigitalOcean Volumes**: SSD, $0.10/GiB-mes, minimum 1 Gi.
- **OVH Cloud Volumes**: HDD by default, SSD opcional, requiere seleccionar SSD para Postgres.
- **Self-hosted**: ZFS local con lz4 compression + periodic snapshots; mejor $/GiB pero requires sysadmin.

---

### Resumen — minimum por entorno

| Entorno | vCPU totales | RAM total | Disco total | Nodos | Coste orientativo /mes |
|---|---|---|---|---|---|
| **k3s-dev (referencia)** | 4–8 | 8 Gi | 25 Gi | 1 | self-hosted |
| **k3s-prod self-hosted HA (VPS)** | 12–16 | 32–48 Gi | 240–360 Gi | 3 (+1 data) | **~$50–90** |
| **AKS Production Economy** | 6–8 | 24–32 Gi | ~200 Gi | 3 | **~$400–450** |
| **AKS HA separado** | 8–12 | 32–48 Gi | ~250 Gi | 3+2+2 | **~$500–700** |
| **EKS baseline** | 6 | 24 Gi | ~240 Gi | 3 | **~$300–350** |
| **EKS + Karpenter + HA** | 6–16 | 24–64 Gi | ~250 Gi | 3+ | **~$250–400** (Graviton + SP) |

> **Regla de dedo**: para GratiaMesh con Postgres **in-cluster**, el cuello de botella no es CPU sino **RAM del nodo** (k3s 1.6 Gi + Postgres 0.5–1 Gi + Tika 0.5 Gi + gratia 0.5 Gi ≈ 3 Gi solo de control plane/servicios) y **IOPS del disco** (Postgres con embeddings). Elige nodos con **≥8 Gi RAM** y **SSD con ≥3000 IOPS**.

---

## Optional Tika (`internal` extraction)

> Plan: [`PLAN_EXTRACTION_INTERNAL.md`](PLAN_EXTRACTION_INTERNAL.md) **Fase 4**. The chart still defaults **`tika.enabled=true`.** Do not change the chart default until the checklist below is green in your environment.

La stack Go in-process (`app_settings.extraction_mode=internal`) covers text, Office (DOCX/PPTX/XLSX), PDF digital (`pdfcpu`), and images via Bifrost OCR. Tika remains the escape hatch for legacy formats y PDFs hard scanned.

### When you can turn off the sidecar

| Condition | Practical criterion |
|-----------|-------------------|
| Product default | Settings → Extraction → mode **`internal`** (global) y critical collections without override `tika` |
| Formats | You do not depend on `.doc` legacy, exotic EPUB, nor raster-only PDFs without extractable embedded images |
| OCR | If you index images/PDFs with figures: OCR on + vision LLM; acceptable Bifrost timeouts |
| Ingest | Jobs `IngestKnowledgeDocumentJob` complete; docs do not stay in `error` due to `tika unavailable` |
| Capacidades | `GET /api/v1/app-settings/extraction-capabilities` → `tika_reachable` may be `false` **only** if nobody uses mode `tika` |

### How to disable (Helm)

```bash
# 1) First in UI/DB: extraction_mode=internal (global) and per-knowledge overrides.
# 2) Then remove the sidecar (frees ~500m–1Gi RAM):
cd deploy/k3s-dev
helm upgrade --install gratiamesh-dev ./helm/gratiamesh \
  -n gratiamesh -f ./helm/gratiamesh/values.yaml \
  --set tika.enabled=false
# (adjust release/values to your environment: values-prod.yaml, etc.)
```

Chart effects:

- Does not deploy `templates/tika.yaml`.
- `TIKA_BASE_URL` is **not** injected en el ConfigMap de API/worker.
- NetworkPolicy stops opening Tika port.

If any knowledge (or default) remains in mode `tika`, ingest fails with `extraction mode unavailable: TIKA_BASE_URL unset…` (o probe fallido). No silent fallback to `internal`.

### Rollback

```bash
helm upgrade ... --set tika.enabled=true
# Wait for tika pod ready, luego:
curl -fsS "$TIKA_BASE_URL/version"
```

Settings UI shows warning if mode=`tika` y `tika_reachable=false`.

### Expected savings

See “Sizing delta” table below (removing Tika ≈ **−500 m CPU / −768 Mi RAM** of typical limits). On small nodes (VPS 4 Gi) this is usually the cheapest lever **before** externalizing SeaweedFS.

---

## PAYG replacements for Tika and SeaweedFS (backlog)

> **Status:** prior research. **Not implemented** in the current chart. The figures below help decide whether to promote a candidate to product backlog and what it would cost per cloud environment.

GratiaMesh couples Tika and SeaweedFS via **configurable HTTP URL**, not a proprietary SDK. That means any service that meets the contract is swappable:

- **Tika** (`gratia-backend/internal/extraction/tika.go`): simple HTTP client that does `PUT {TIKA_BASE_URL}/tika` with document bytes y `Accept: text/plain`. Returns plain text.
- **SeaweedFS** (`gratia-backend/internal/storage/`): standard S3 client con `S3_FORCE_PATH_STYLE=true` by default. Compatible with any S3-API backend.

### Document extraction candidates (Tika replacement)

| Provider | Coste PAYG (referencia 2026-08) | Maturity | Replaces Tika as-is | Notes |
|---|---|---|---|---|
| **AWS Textract** — `DetectDocumentText` | **$1.50 / 1.000 pages** (≤1 M); $0.60 / 1.000 (>1 M) | Alta (GA desde 2019) | No (proprietary API: `detect_document_text`, returns JSON blocks) | Plain OCR. Para Forms+Tables: $50–$70 / 1.000. Free tier 3 months × 1.000 pages/mes. |
| **Azure Document Intelligence** — model `Read` | **$1.50 / 1.000 pages** (≤1 M); $0.60 / 1.000 (>1 M) | Alta (formerly Form Recognizer) | No (API REST propia: `POST /documentModels/{model}:analyze`) | Layout/Prebuilt $10/1.000; Custom Extraction $30/1.000. Commitment tiers hasta $0.45/1.000. |
| **Google Document AI** — Enterprise Document OCR | **$1.50 / 1.000 pages** (≤5 M); $0.60 / 1.000 (>5 M) | Alta | No (proprietary API: `processDocuments`) | Form Parser $30/1.000. Note: the 1–5 M es pricier than AWS/Azure. |
| **Unstructured.io** (SaaS) | **$0.03 / page**; primeras 15.000/mes gratis; cap de $3.000 hasta 1 M pages | Media (younger) | No (proprietary API) | More expensive per page than hyperscalers, but returns *elementos estructurados* (titles, lists, tables) ready for RAG chunking. |

**Backlog observations:**

- **Plain OCR** (what Tika does today for most formats) is commodity: all three hyperscalers are at **$1.50 / 1.000 pages**. Choice should be ecosystem and compliance, not price.
- **Tika is NOT OCR-only**: extracts text, metadata, and structure from >1,000 formats (PDF, Office, OpenDocument, EPUB, images, basic audio…). If GratiaMesh depends on that, the replacement must cover it or the admin must classify the document before calling the external service.
- **Estimated cost for a medium organization** (10.000 docs/month, 10 pages each = 100.000 pages): **$150/mes** on any hyperscaler; **$2.850/mes** en Unstructured.io. Above 1M pages/month, cost stays ~linear on AWS/Azure but **Google stays high until 5M** without discount.
- **Design implication**: el cliente Tika actual (`TikaClient.Extract`) would need replacing with an interface `Extractor` with per-provider implementations. Tika’s HTTP plain-text interface is very simple — hyperscalers return JSON, not text, so the chunker (`RecursiveChunk` en `extraction/tika.go:124`) would need to accept both formats.

### Object storage candidates (SeaweedFS replacement)

SeaweedFS is already S3-compatible, so **any S3-API fits without touching the client**, only changing `S3_ENDPOINT` / deshabilitando `S3_FORCE_PATH_STYLE`.

| Provider | Storage $/GB-month | Egress | S3-compatible | Notes |
|---|---|---|---|---|
| **AWS S3 Standard** (us-east-1) | $0.023 (≤50 TB) → $0.021 (>500 TB) | $0.09/GB after 100 GB free | Native | Egress is the killer — 10 TB/mes of reads ≈ **$900**. Use CloudFront for public serving. |
| **Cloudflare R2** | $0.015 Standard · $0.01 Infrequent Access | **$0** | Yes (full API) | 10 GB + 1 M Class A + 10 M Class B free/month. Reads $0.36/M. **Most interesting for serving attachments/branding to the frontend.** |
| **Backblaze B2** | $0.00695 (~$7/TB) | $0.01/GB (free until 3× average storage; fully free via Bandwidth Alliance with Cloudflare) | Yes | **Cheapest storage**, ideal if fronted by Cloudflare CDN. B2 Overdrive ($15/TB-mes) adds high throughput and unlimited egress. |
| **MinIO** (self-hosted) | node disk cost | cluster egress cost | Native (is the SDK GratiaMesh uses) | Replaces SeaweedFS 1:1 pero con mejor soporte de versioning, KMS, lifecycle. Does not apply to "external PAYG" analysis. |
| **Hetzner Storage Box** | €3.81/TB-mes (BX/FSN) | depende del plan; 1 TB incluido en BX | Solo SFTP/WebDAV, **no S3** nativo | Descartado: needs s3proxy on top to fit. |

**Backlog observations:**

- **If GratiaMesh serves files to the frontend** (logo de branding, attachments de chat, avatares de agentes, knowledge previsualizado): **R2 is the natural candidate** (egress = $0). Typical cost of 100 GB + 1 TB/mes de egress: **~$1.50/mes** en R2 vs **~$92/mes** en S3.
- **If GratiaMesh is backend-only** (the UI does not download binaries; everything is processed server-side): **S3 + Glacier for archive** o **B2** are the cheapest options. 1 TB almacenado + 100 GB/mes egress: **~$23/mes** S3 vs **~$7/mes** B2.
- **Azure Blob is out of scope** for this analysis: its native API is not S3; requires an adapter ([s3proxy](https://github.com/gaul/s3proxy), [Azure Blob S3 adapter](https://github.com/Azure/azure-sdk-for-go)) which adds a failure point and operational complexity. If the customer is on Azure and wants native blob, the right move is **rewriting the storage client** for `azblob` SDK; that is a different story.
- **Design implication**: today the chart mounts SeaweedFS with 5 Gi PVC. Replacing it is just `S3_ENDPOINT=<url>` + disable the Deployment (`seaweedfs.enabled: false` en `values-prod.yaml`). **No code change required**, only a Helm toggle and an admin UI entry so the operator configures endpoint/bucket/keys without editing YAML.

### Sizing delta — what changes if Tika and/or SeaweedFS are external

Asumiendo el mismo baseline `values-prod.yaml` (2× api + 2× worker, postgres in-cluster):

| Escenario | Pods removed | Resources freed (limit) | Storage freed | Cost delta vs baseline |
|---|---|---|---|---|
| **Solo SeaweedFS externo** (Tika interno) | 1× seaweedfs | 300 m / 384 Mi | 5 Gi PVC | **−$0–$5/mes** en compute del cluster (the PVC is small); **−$1–$50/mes** en storage externo depending on chosen tier (R2 barato, S3 caro). |
| **Solo Tika externo** (SeaweedFS interno) | 1× tika | 500 m / 768 Mi (was heaviest on RAM) | — | **−$5–$10/mes** en compute (pods fit better on small nodes). + coste externo per page (see extraction table). |
| **Ambos external** | 1× seaweedfs + 1× tika | **800 m / ~1.1 Gi** | 5 Gi PVC | **Nodes can be ~1 vCPU / ~1 Gi smaller** → el cluster minimum baja de "3 × D2ds_v5 / m6i.large" a "3 × B2ms / t4g.small" en AKS/EKS (~$150/mes menos in cloud compute). En VPS, el `CX22` (2 vCPU / 4 Gi) can replace `CX32` (4 vCPU / 8 Gi) si se externaliza Tika (~$10/mes menos en Hetzner). |

**Main implication of externalizing Tika:** el cuello de botella RAM del nodo drops from ~3 Gi to ~2 Gi of cluster services, which opens the door to nodes **2 vCPU / 4 Gi** instead of 2 vCPU / 8 Gi. Eso en AKS D2ds_v5 son los mismos $99/mes/nodo, pero en EKS m6i.large (2/8) vs t4g.small (2/2) the difference is **$78 vs ~$30/mes/nodo** → un cluster de 3 nodos saves **~$145/mes**.

**Main implication of externalizing SeaweedFS:** the 5 Gi PVC disappears, so minimum cluster en disco baja de **20 Gi free** a **15 Gi free**. In cloud this barely matters (OS Premium SSD v2 / gp3 is always ≥64 Gi). On VPS, allows elegir un plan con 40 Gi instead of 80 Gi si el resto cabe (Hetzner `CX21` con 40 Gi NVMe vs `CX32` con 80 Gi: €5.99 vs €14.99/mes).

### Summary table — final sizing with external PAYG

| Escenario | AKS 3 nodos | EKS 3 nodos | Hetzner 3 VPS | Notes |
|---|---|---|---|---|
| **All internal (reference)** | 3 × D2ds_v5 ≈ $400–450 | 3 × m6i.large ≈ $300–350 | 3 × CX32 ≈ $50 | Postgres + Bifrost + Tika + SeaweedFS inside the cluster. |
| **Solo Tika externo** | 3 × D2ds_v5 ≈ $400; +$0.15/1k pg | 3 × m6i.large ≈ $300; +$0.15/1k pg | 3 × CX22 ≈ $30; +$0.15/1k pg | Lower CPU/RAM, but external per-page cost scales with usage. |
| **Solo SeaweedFS externo** | 3 × D2ds_v5 ≈ $400; +storage externo | 3 × m6i.large ≈ $300; +storage externo | 3 × CX22 ≈ $30; +storage externo | You save the 5 Gi PVC. R2 ≈ $1.50/mes para 100 GB; S3 ≈ $92/mes para 100 GB. |
| **Ambos external** | 3 × D2pds_v5 / t4g equivalente ≈ $200–250; +uso | 3 × t4g.small ≈ $150–200; +uso | 3 × CX21 / CCX13 ≈ $25–35; +uso | Smaller nodes thanks to freeing ~1 Gi RAM and 800 m CPU. |

> **Suggested backlog decision:** externalize **SeaweedFS → Cloudflare R2** is the best $/value lever (free egress, drops the PVC and keeps code intact). Externalize **Tika → AWS Textract / Azure Document Intelligence** only if operational cost of running Tika (`apache/tika:latest-full`, 1 Gi RAM, heavy OCR) outweighs per-page cost — for low volume (<10 k pages/mes) probably **not worth it**.

### Scaling

1. **Static horizontal**: `api.replicas` / `worker.replicas` en `values-prod.yaml`.
2. **Autoscaler interno (recommended OSS / air-gapped):** `app_settings.autoscaling_config` (Settings → Autoscaling). Job `AutoscaleReconcileJob` scales **worker** (queue), **sandbox** (invokes), and **api** (HTTP p95/RPS/5xx). Default **off + dry_run**. Plan: [`PLAN_INTERNAL_AUTOSCALER.md`](PLAN_INTERNAL_AUTOSCALER.md).
3. **HPA CPU (api, legacy Helm):** `api.autoscaling.enabled: true` → `HorizontalPodAutoscaler`. **Do not combine** con `autoscaling_config.enabled` + `api.enabled` del autoscaler interno (two control loops).
4. **KEDA (worker, legacy Helm):** `worker.autoscaling.enabled: true` → `ScaledObject` sobre `background_jobs`. **Requires KEDA.** Prefer internal autoscaler if the cluster lacks the CRD. **Do not combine** con `autoscaling_config.worker.enabled`.
5. **Vertical**: raise `limits` de worker/bifrost before mass indexing.
6. **Real prod**: Postgres y S3 external.

> **Mutual exclusion:** si activas el autoscaler interno para un target, disable the Helm counterpart (`api.autoscaling` / `worker.autoscaling`). Sandboxes: autoscaling via `sandboxes.config.autoscaling` (no KEDA).

#### Go runtime memory (GOMEMLIMIT)

Go’s GC can spike **RSS** under load even when the service is fine. Autoscalers that watch **memory utilization** then add pods and inflate cloud spend — often more than any language-speed gap. GratiaMesh avoids that path:

| Control | Metric | Notes |
|---------|--------|-------|
| Helm HPA (`api-hpa.yaml`) | **CPU only** | Do **not** add a memory metric. |
| KEDA worker | Postgres queue depth | Not RSS. |
| Autoscaler interno | cola / HTTP p95·RPS·5xx (+ CPU); sandbox may use mem as a secondary signal with active invokes | Prefer those over raw memory for api/worker. |

Pods set `GOMEMLIMIT` via Helm `api.go.memLimit` / `worker.go.memLimit` / `lite.go.memLimit` (~90% of `resources.limits.memory`). That soft-caps the heap so GC releases before cgroup OOM. Keep `memLimit` in sync when you change memory limits. Leave `GOGC` unset unless you have a profile that says otherwise (`api.go.gogc`).

#### HA profile (K3)

`values-prod-ha.yaml` inherits from `values-prod.yaml` and enables **HPA + KEDA + PodDisruptionBudget** for api and worker. Use when you validated minimum baseline and need scale under real load or guaranteed availability during `kubectl drain`/`node upgrade`.

```bash
helm upgrade --install gratiamesh-prod deploy/k3s-dev/helm/gratiamesh \
  --namespace gratiamesh-prod --create-namespace \
  -f deploy/k3s-dev/helm/gratiamesh/values.yaml \
  -f deploy/k3s-dev/helm/gratiamesh/values-prod.yaml \
  -f deploy/k3s-dev/helm/gratiamesh/values-prod-ha.yaml
```

Resources the HA profile adds (verificado con `helm template`):

| Recurso | api | worker |
|---------|-----|--------|
| HorizontalPodAutoscaler | min 2, max 6, CPU 70% | — |
| ScaledObject (KEDA) | — | min 1, max 4, cola > 2 jobs/replica |
| TriggerAuthentication | — | reuses `<release>-api-secret` |
| PodDisruptionBudget | minAvailable: 1 | minAvailable: 1 |

#### KEDA install (for K2 and K3)

```bash
helm repo add kedacore https://kedacore.github.io/charts
helm repo update
helm install keda kedacore/keda --namespace keda --create-namespace
# Verifica: kubectl get crd | grep keda
```

Once KEDA is installed, enable worker scaling with:

```bash
helm upgrade gratiamesh-prod deploy/k3s-dev/helm/gratiamesh \
  --namespace gratiamesh-prod \
  -f deploy/k3s-dev/helm/gratiamesh/values.yaml \
  -f deploy/k3s-dev/helm/gratiamesh/values-prod.yaml \
  --set worker.autoscaling.enabled=true
```

El `TriggerAuthentication` mounts with existing `DB_PASSWORD` en el Secret `<release>-api-secret` (same source as worker). No need to create new credentials.

---

## Deploy outside k3s-dev (manual)

Only if you **do not** use the Helm chart (VM, standalone Docker, own K8s):

1. PostgreSQL 18+ with `pgvector`, `pg_trgm`, `pgcrypto` and schema `gratia` (recommended image: `pgvector/pgvector:0.8.6-pg18`; ver [`PLAN_POSTGRES_18.md`](PLAN_POSTGRES_18.md)).
2. Bifrost OSS (`maximhq/bifrost:v2.1.1`) reachable via `BIFROST_BASE_URL`.
3. Imagen `gratiamesh-api:[VERSION]` with minimum variables:

```bash
DATABASE_URL=postgres://user:pass@host:5432/gratia?sslmode=require&search_path=gratia,public
BIFROST_BASE_URL=http://bifrost:8080
TIKA_BASE_URL=http://tika:9998   # omit if tika.enabled=false and extraction_mode=internal
JWT_SECRET=<minimum 32 caracteres>
S3_ENDPOINT=...
```

Migrations run **on binary start** (no `goose` CLI needed). See `.env.example` for the full list.

---

## SSL/TLS (internet production)

GratiaMesh listens on HTTP in the pod. Terminate TLS at ingress or reverse proxy. For SSE (chat), disable buffering and lengthen timeouts:

```nginx
proxy_buffering off;
proxy_cache off;
proxy_read_timeout 300s;
```

---

## Backup PostgreSQL

```bash
pg_dump -h localhost -U gratia -d gratia \
  --schema=gratia \
  --exclude-table='gratia.agent_run_chunks' \
  --exclude-table='gratia.chat_messages' \
  | gzip > gratia-backup-$(date +%Y%m%d).sql.gz
```

---

## Troubleshooting

| Symptom | Likely cause | Fix |
|---------|----------------|----------|
| Pod `CrashLoopBackOff` tras upgrade | Low memory limit (Bifrost/Tika) | Raise `limits` in values |
| `db_error: connection refused` | Postgres not ready | `kubectl get pods -n gratiamesh` o `gratiamesh-prod` |
| Knowledge upload 503/500 | Stale NetworkPolicy or ConfigMap | `helm upgrade` + restart api |
| Login `root`/`root` fails | DB not migrated or corrupt hash | API pod logs; `make prod-clean` if drift |
| Bifrost connection refused | Bifrost crash/OOM | `kubectl logs -n gratiamesh-prod -l component=bifrost` |
| PVC does not shrink after lowering `persistence.size` | StatefulSet limitation | `make prod-clean` y reinstalar |

More operations: [`OPERATIONS.md`](OPERATIONS.md).
