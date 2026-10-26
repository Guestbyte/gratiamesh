# Guía de Despliegue

> Despliegue local: **Compose DEV** recomendado (`make bare-compose-up` → Air + bind-mount; [`deploy/bare/README.md`](../deploy/bare/README.md)). Smoke con imágenes estáticas: `make bare-compose-prod`. Fallback host: `make bare-dev`. **k3s + Helm** (`deploy/k3s-dev/`) = advanced / HA.  
> Datastore: PostgreSQL **18** + pgvector (`0.8.6-pg18`) — [`PLAN_POSTGRES_18.md`](PLAN_POSTGRES_18.md).

## Quick start (automático)

```bash
cd deploy/k3s-dev
make install          # k3s (solo la primera vez)
make mkcert-install   # TLS local (solo la primera vez)
make hosts-add
make mkcert-generate
make dev              # desarrollo (air + hot-reload)
# o
make prod             # prod local (distroless, 2× api + 2× worker)
```

Detalle de comandos y modos: [`deploy/k3s-dev/README.md`](../deploy/k3s-dev/README.md).

### Qué hace el chart sin pasos manuales

Al arrancar los pods de GratiaMesh (`make dev` / `make prod`), el binario:

- Espera PostgreSQL y aplica **migraciones Goose** embebidas.
- Crea extensiones (`pgvector`, `pg_trgm`, `pgcrypto`) y schema `gratia` vía migraciones.
- Inserta usuario seed **`root` / `root`** (migración `00001`) — rotar en cualquier entorno no-dev.
- Conecta a Bifrost, SeaweedFS y Tika desplegados por el mismo chart.

**No hace falta** crear la BD a mano, ejecutar `goose up` ni levantar el binario a mano fuera del chart si usas k3s-dev.

### Pasos manuales (solo estos)

| Paso | Cuándo | Comando / acción |
|------|--------|------------------|
| `/etc/hosts` + TLS local | Primera vez en la máquina | `make hosts-add` · `make mkcert-generate` |
| Rotar secretos | Antes de exponer fuera de localhost | Editar `values-prod.yaml` (`jwt.secret`, `bifrost.encryptionKey`, S3 keys) |
| Seed demo (LLMs, knowledge, agentes) | Opcional | `make seed` o `make seed GRATIA_URL=https://gratiamesh.prod.local` |
| Proveedores LLM | Para chat real | Configurar API keys en Bifrost (`https://bifrost*.gratiamesh.local` / `https://bifrost.gratiamesh.prod.local`) |
| Prod en internet | TLS público + secretos fuertes | Reverse proxy (Nginx/Traefik) + Postgres/S3 gestionados (ver abajo) |

Tras `make prod`: **https://gratiamesh.prod.local** · login `root` / `root`.

### Roles de pod (`GRATIA_ROLE`)

El chart Helm pasa `GRATIA_ROLE=api` a los pods `api` y `GRATIA_ROLE=worker` a los pods `worker` (ver `deploy/k3s-dev/helm/gratiamesh/templates/`). Desde R13, **`GRATIA_ROLE` es obligatorio**: el binario falla con `[boot] FATAL: roles: GRATIA_ROLE is required` si la env no está seteada o tiene un valor distinto a `api|worker`. El chart también rompe en render si `values.api.role` o `values.worker.role` están vacíos.

| `GRATIA_ROLE` | HTTP público | Job runner | Uso |
|---------------|--------------|------------|-----|
| `api` | sí | no | API + UI + chat, no compite por jobs |
| `worker` | no (solo gRPC health) | sí | Procesa `background_jobs` y reconciles |
| `all` (default si vacío) | sí | sí | Compatibilidad transitoria (un solo pod api+worker; warning en log) |

Los **schedules** (Bifrost reconcile, knowledge S3/Drive/Git/Web/M365 sync) corren en todos los pods, pero solo encolan jobs: los ejecuta el worker.

Valores desconocidos hacen `log.Fatalf` al arrancar.

---

## Imágenes Docker

**Convención de nomenclatura (ver `DATA_AGENT_PLAN.md` §2.1 y §2.7):**

El monorepo compila el mismo binario con dos **build tags** distintos. Cada build tag produce una imagen Docker diferente. **El rol (api/worker) se selecciona en build time**, no en runtime.

| Imagen | Build tag | CGO | Base | Contenido |
|--------|-----------|-----|------|-----------|
| `gratiamesh-api:[VERSION]` | `-tags api` | 0 | `gcr.io/distroless/static-debian12:nonroot` | Binario + UI Astro embebida. **NO carga DuckDB.** Sirve HTTP en `:8080`. |
| `gratiamesh-worker:[VERSION]` | `-tags worker` | 1 | `debian:bookworm-slim` | Binario con DuckDB embebido. Sirve gRPC en `:8081`. Ejecuta queries analíticas. |

**Modos de deployment** (definidos por los values del chart `deploy/k3s-dev/helm/gratiamesh/`):

| Modo | Chart values | Imágenes usadas | Descripción |
|------|--------------|-----------------|-------------|
| `prod` (default) | `values.yaml + values-prod-api.yaml` | `gratiamesh-api:[VERSION]` + `gratiamesh-worker:[VERSION]` | 2 deployments separados, alto rendimiento, distroless en el api. |
| `lite` | `values.yaml + values-lite.yaml` | `gratiamesh-worker:[VERSION]` (single-binary) | 1 deployment con todo, CGO=1 (libstdc++), DuckDB embebido. Edge/educación/dev. |
| `dev` | `values.yaml + values-dev.yaml` | `golang:1.26-alpine` (runtime) + bind-mount del código | Sin imagen custom. Compila en el pod. Sin live-reload (vía `go run`/`go build` cacheado en `/tmp`). |
| `dev + air` (live-reload) | `values.yaml + values-dev.yaml` + `gratiamesh-dev:dev` | `gratiamesh-dev:dev` (Dockerfile.dev) + bind-mount del código | Imagen local con air pre-instalado. Requiere `sudo ./import-image.sh gratiamesh-dev:dev`. |

**Tamaños típicos** (medidos con `make docker-build` en k3s-dev, 2026-07-04):

| Imagen | Tamaño medido | Notas |
|--------|---------------|-------|
| `gratiamesh-api:[VERSION]` | **63 MB** | `gcr.io/distroless/static-debian12:nonroot` + UI Astro embebida. CGO=0, `-tags api`. Build con `golang:1.26-alpine`. |
| `gratiamesh-worker:[VERSION]` | **146 MB** | `debian:bookworm-slim` + libstdc++6. CGO=1, `-tags worker`. Build con `golang:1.26-bookworm` (glibc) para coherencia con el runtime. ~80 MB extra vienen del base image, no del binario. |
| `gratiamesh-dev:dev` | **~300 MB** | `golang:1.26-alpine` + air + binario cacheado. |

El binario Go suelto (`make build` → `bin/gratia`) ronda **~16 MB** (CGO=0). En dev no se empaqueta en imagen custom: se compila dentro del pod (o desde el `Dockerfile.dev`).

**Build de producción** (desde la raíz del repo, con el `Dockerfile` raíz o `gratia-backend/Dockerfile` — son equivalentes):

```bash
# Build api (distroless, CGO=0)
docker build -t gratiamesh-api:0.1.0 -f Dockerfile \
    --build-arg ROLE=api .

# Build worker (debian-slim, CGO=1, DuckDB)
docker build -t gratiamesh-worker:0.1.0 -f Dockerfile \
    --build-arg ROLE=worker .
```

O con el `Makefile` raíz (atajos):

```bash
make docker-build        # ambas imágenes
make docker-build-api    # solo gratiamesh-api
make docker-build-worker # solo gratiamesh-worker
```

**El `Makefile` de k3s-dev lo automatiza** (ver `deploy/k3s-dev/Makefile`):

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

**Tags planificados** (no built aún):

| Imagen | Uso | Estado |
|--------|-----|--------|
| `gratiamesh:operator` | Deploy de sandboxes (no sustituye la API) | ⬜ — [`WORKFLOWS_SANDBOX_IMPLEMENTATION_PLAN.md`](WORKFLOWS_SANDBOX_IMPLEMENTATION_PLAN.md) |

---

## Consumo del cluster (k3s, dev local)

Medición con `make dev` (`values-dev.yaml`), namespace `gratiamesh`, pods estables con air (sin compilación activa), **2026-07-03**.

### CPU y memoria (pods)

| Pod | Réplicas | Request (c/u) | Límite (c/u) | Uso idle típico |
|-----|----------|---------------|--------------|-----------------|
| gratiamesh-api (air) | 1 | 100m / 256Mi | 1 CPU / 1Gi | ~15m · ~83Mi |
| gratiamesh-worker (air) | 1 | 500m / 512Mi | 2 CPU / 2Gi | ~21m · ~162Mi |
| postgres | 1 | 100m / 256Mi | 500m / 1Gi | ~1m · ~155Mi |
| bifrost | 1 | 100m / 128Mi | 500m / 512Mi | ~100m · ~133Mi |
| seaweedfs | 1 | 100m / 128Mi | 500m / 512Mi | ~2m · ~137Mi |
| tika (`latest-full`) | 1 | 100m / 256Mi | 500m / 1Gi | ~3m · ~165Mi |

**Suma requests (scheduling):** ~1 vCPU · ~1.5 Gi RAM  
**Suma límites:** ~5 vCPU · ~6 Gi RAM  
**Uso real idle en pods:** ~0.8–1 Gi RAM (api+worker más livianos que prod distroless en RAM por el runtime Go en proceso, pero worker air usa más que `gratiamesh-api:[VERSION]` idle)

**Picos esperados (no idle):**

| Actividad | Componente | Efecto |
|-----------|------------|--------|
| Primer arranque pod api/worker | air + `go install` | CPU alto, egress a `proxy.golang.org` |
| Guardar `.go` (hot-reload) | api/worker | CPU ~1–2 cores durante `go build` (límite 1/2 CPU) |
| Indexación knowledge / embeddings | worker + bifrost | RAM worker hasta 2Gi; Bifrost CPU |
| Chat / LLM | bifrost | CPU 200–400m sostenido |

```bash
kubectl top pods -n gratiamesh
kubectl get deploy,sts -n gratiamesh \
  -o custom-columns='NAME:.metadata.name,REPLICAS:.spec.replicas,CPU_REQ:.spec.template.spec.containers[0].resources.requests.cpu,MEM_REQ:.spec.template.spec.containers[0].resources.requests.memory'
```

### Almacenamiento

| Recurso | Tamaño típico | Notas |
|---------|---------------|-------|
| PVC PostgreSQL | 5 Gi provisionados | ~50–200 Mi vacío; ~200 Mi tras seed |
| PVC SeaweedFS | 20 Gi provisionados | ~10–50 Mi vacío; **varios Gi** tras `make seed` (knowledge) |
| Imágenes k3s (containerd) | ~2–3 Gi | `golang:1.26-alpine`, `pgvector`, Bifrost, SeaweedFS, Tika |
| Bind-mount `~/go/pkg/mod` | 2–7 Gi en host | Compartido api/worker; crece con dependencias |
| Bind-mount `~/.cache/go-build` | 0.5–1 Gi en host | Cache compilación Go |
| Fuente `gratia-backend/` | ~200 Mi | Repo en host |

```bash
kubectl get pvc -n gratiamesh
kubectl exec -n gratiamesh gratiamesh-dev-postgres-0 -- du -sh /var/lib/postgresql
kubectl exec -n gratiamesh gratiamesh-dev-seaweedfs-0 -- du -sh /data
du -sh ~/go/pkg/mod ~/.cache/go-build
```

**Disco nodo recomendado (solo dev):** ≥**25 Gi** libres (PVC 25 Gi + imágenes + caches host + margen anti-eviction).

**Dev + prod en el mismo k3s:** sumar ~15 Gi PVC prod + ~1.2 Gi requests RAM prod + imagen `gratiamesh-api:[VERSION]` (~62 MB). RAM cómoda: **8 Gi** en el nodo.

---

## Consumo del cluster (k3s, prod local)

Medición con `make prod` (`values-prod.yaml`: 2× api, 2× worker), namespace `gratiamesh-prod`, idle sin carga activa.

### CPU y memoria (pods)

| Pod | Réplicas | Request (c/u) | Límite (c/u) | Uso idle típico |
|-----|----------|---------------|--------------|-----------------|
| gratiamesh-api | 2 | 50m / 128Mi | 500m / 384Mi | ~2m CPU · ~17Mi RAM |
| gratiamesh-worker | 2 | 50m / 128Mi | 500m / 384Mi | ~2m CPU · ~17Mi RAM |
| postgres | 1 | 100m / 256Mi | 500m / 768Mi | ~4m CPU · ~150Mi RAM |
| bifrost | 1 | 50m / 128Mi | 500m / 512Mi | picos CPU · ~160Mi RAM |
| seaweedfs | 1 | 50m / 64Mi | 300m / 384Mi | ~3m CPU · ~30Mi RAM |
| tika (`latest-full`) | 1 | 50m / 256Mi | 500m / 768Mi | ~4m CPU · ~136Mi RAM |

**Suma requests:** ~450m CPU · ~1.2 Gi RAM  
**Suma límites:** ~3.5 vCPU · ~3.2 Gi RAM  
**Imágenes en containerd:** ~2–4 Gi (Gratia ~62 MB ×1 en disco compartido + Postgres, Bifrost, SeaweedFS, Tika).

```bash
kubectl top pods -n gratiamesh-prod
kubectl get pvc -n gratiamesh-prod
kubectl exec -n gratiamesh-prod gratiamesh-prod-postgres-0 -- du -sh /var/lib/postgresql
kubectl exec -n gratiamesh-prod gratiamesh-prod-seaweedfs-0 -- du -sh /data
```

### Almacenamiento (PVC)

| Volumen | PVC (greenfield) | Vacío | Tras `make seed` |
|---------|------------------|-------|------------------|
| PostgreSQL | 5 Gi | ~50–150 Mi | crece con embeddings |
| SeaweedFS | 10 Gi | ~10–50 Mi | crece con uploads (demo: varios Gi) |

**Disco nodo recomendado:** ≥20 Gi libres (PVC + imágenes + margen). Los PVC **no se reducen** in-place; `make prod-clean` + reinstalar para cambiar tamaño.

---

## Sizing para producción en cloud

> **Disclaimer:** cifras **orientativas**, basadas en el workload medido en `make prod` (~450 m CPU / ~1.2 Gi RAM en *requests*, ~3.5 vCPU / ~3.2 Gi RAM en *limits*, +15 Gi PVC, Tika con OCR incluido). **Precios a fecha 2026-08** (USD/mes, on-demand, sin reservas ni Savings Plans). Validar con la calculadora del proveedor antes de cualquier despliegue.

El chart Helm de `deploy/k3s-dev/helm/gratiamesh/` es portable: cualquier cluster Kubernetes 1.30+ lo levanta con `helm upgrade --install` y los mismos `values-*.yaml`. La decisión de tamaño se reduce a tres preguntas: (a) **¿cuántos nodos?**, (b) **¿qué SKU por nodo?**, (c) **¿qué clase de almacenamiento?**

### Workload de referencia (lo que tienen que mover los nodos)

Suma de *requests* (lo que el scheduler reserva) y *limits* (el techo) sobre el baseline `values-prod.yaml`:

| Componente | Réplicas | Request c/u | Limit c/u | PVC | Notas |
|---|---|---|---|---|---|
| `gratiamesh-api` | 2 | 50 m / 128 Mi | 500 m / 384 Mi | — | Distroless, CGO=0, ~63 MB |
| `gratiamesh-worker` | 2 | 50 m / 128 Mi | 500 m / 384 Mi | — | Debian-slim, CGO=1, DuckDB |
| `postgres` | 1 | 100 m / 256 Mi | 500 m / 768 Mi | **10 Gi** | StatefulSet, requiere SSD |
| `bifrost` | 1 | 50 m / 128 Mi | 500 m / 512 Mi | — | Proxy LLM, picos de CPU |
| `seaweedfs` | 1 | 50 m / 64 Mi | 300 m / 384 Mi | **5 Gi** | S3-compatible |
| `tika` | 1 | 50 m / 256 Mi | 500 m / 768 Mi | — | `apache/tika:latest-full` con OCR |
| **Total** | **8 pods** | **~450 m / ~1.2 Gi** | **~3.5 vCPU / ~3.2 Gi** | **15 Gi** | |

**Reglas prácticas para convertir esto en nodos:**

- **Tika con OCR** es el más pesado en CPU/RAM cuando hay subidas → reservar siempre al menos **1 Gi RAM / 500 m CPU** por nodo que pueda alojarlo.
- **Postgres** necesita SSD con baja latencia (<10 ms p99); en cloud usar *managed disks* (Premium SSD v2 / gp3) y *StorageClass* con `volumeBindingMode: WaitForFirstConsumer`.
- **SeaweedFS** tolera HDD pero penaliza latencia en lecturas; SSD recomendado.
- El binario Go es muy eficiente en RAM (~17 Mi por pod `api`/`worker`), pero los *limits* son altos por si entran picos (embedding masivo, RAG, DuckDB analítica).
- Con el perfil HA (`values-prod-ha.yaml`) el HPA puede llevar api a 6 réplicas y KEDA los workers a 4 → dimensionar para **al menos el doble** del baseline si activas HA.

### Azure Kubernetes Service (AKS)

**Restricciones oficiales del proveedor (revisado 2026-07-13):**
- System node pool: mínimo **2 vCPU / 4 GiB RAM por nodo**, **mínimo 2 nodos** (Microsoft recomienda **3** para HA). VMs serie B **no soportadas** en system pools.
- User node pools: mínimo **2 vCPU / 2 GiB RAM** por nodo.

#### Baseline mínimo "Production Economy" (un solo node pool)

Recomendado para GratiaMesh con perfil HA básico:

| Recurso | Configuración |
|---|---|
| **System + user node pool** | `Standard_D2ds_v5` (2 vCPU / 8 GiB), **3 nodos** (cumple SLA uptime, tolera 1 nodo caído) |
| **Disco OS** | Premium SSD v2, 64 Gi por nodo |
| **StorageClass** | `managed-csi-premium` (Azure Disks, *WaitForFirstConsumer*) para Postgres/SeaweedFS |
| **Postgres PVC** | 10 Gi, Premium SSD v2 (~3000 IOPS / 125 MiB/s incluidos) |
| **SeaweedFS PVC** | 5 Gi, Premium SSD v2 |
| **Ingress** | Traefik (incluido) o Application Gateway Ingress Controller |
| **Container Registry** | ACR (gratis para tier básico), empuja `gratiamesh-api:[VER]` y `gratiamesh-worker:[VER]` |

**Coste orientativo (westeurope, on-demand, 2026-08):**
- 3 × D2ds_v5 ≈ **3 × $99 ≈ $297/mes** (compute)
- 3 × 64 Gi Premium SSD v2 ≈ **3 × ~$30 ≈ $90/mes** (disco OS)
- 15 Gi PVC prod ≈ **~$5–10/mes**
- Load Balancer Standard ≈ **~$25/mes** + tráfico
- **Total compute + storage ≈ $400–450/mes** (antes de egress, Bifrost providers y logs)

> **Por qué no B-series:** Microsoft las prohíbe en system pools por throttling impredecible. GratiaMesh tiene Postgres in-cluster — un throttling de CPU en producción causa *connection refused* en cascada.

#### HA con separación de pools (recomendado para SLA real)

| Pool | VM | Nodos | Función |
|---|---|---|---|
| `system` | `Standard_D2s_v5` (2 vCPU / 8 GiB) | 3 | kube-system, CoreDNS, Traefik |
| `user-general` | `Standard_D2ds_v5` (2 vCPU / 8 GiB) | 2 (min) → 6 (HPA) | api, worker, bifrost, seaweedfs, tika |
| `user-data` | `Standard_E2ds_v5` (2 vCPU / 16 GiB) | 2 | postgres (RAM extra para shared_buffers) |

`Standard_DS4_v2` (4 vCPU / 14 GiB) o `Standard_D4ds_v5` (4 vCPU / 16 GiB) son alternativas más holgadas si vas a activar KEDA + indexación knowledge pesada desde el día 1.

**Coste orientativo:** ~$500–700/mes compute + storage, antes de reservas. Con Reserved Instances 1 año baja a ~$300–450/mes.

#### Storage

- **Premium SSD v2** es la opción por defecto en 2026: 3000 IOPS y 125 MiB/s incluidos, escala independiente del tamaño.
- Postgres con 10 Gi y carga moderada va sobrado; si vas a indexar miles de knowledge, sube a 20–50 Gi y provisiona IOPS extra (~3000 IOPS extra ≈ $15/mes).
- Para SeaweedFS vale Premium SSD v2 o HDD estándar si priorizas coste sobre latencia.

---

### Amazon Elastic Kubernetes Service (EKS)

**Restricciones oficiales (revisado 2026):**
- No hay mínimo técnico publicado por nodo, pero AWS recomienda evitar instancias nano/micro/small en producción: la sobrecarga de kubelet + CNI + DaemonSets come demasiado porcentaje del nodo.
- Nodos "buen equilibrio" para producción general: **m6i/m6a/m7g .xlarge o .2xlarge** (4 vCPU / 16 GiB mínimo por nodo).
- gp3 baseline: **3000 IOPS / 125 MiB/s incluidos**, escalable hasta 80000 IOPS. **Usar instancias EBS-optimized** (todas las modernas lo son).

#### Baseline mínimo (Managed Node Groups)

| Recurso | Configuración |
|---|---|
| **Node group** | `m6i.large` (2 vCPU / 8 GiB) o `m7g.large` (2 vCPU / 8 GiB, Graviton) |
| **Nodos** | 3 (cumple SLA EKS, tolera 1 caído) |
| **Disco** | gp3 80 Gi por nodo, 3000 IOPS provisioned |
| **StorageClass** | `gp3` con `volumeBindingMode: WaitForFirstConsumer` |
| **Postgres PVC** | 10 Gi gp3 (~3000 IOPS incluidos gratis) |
| **SeaweedFS PVC** | 5 Gi gp3 |
| **Container Registry** | ECR (~$0.10/GB/mes), `gratiamesh-api:[VER]` y `gratiamesh-worker:[VER]` |

**Coste orientativo (eu-west-1, on-demand, 2026-08):**
- 3 × m6i.large ≈ **3 × $78 ≈ $234/mes** (compute)
- 3 × 80 Gi gp3 ≈ **3 × ~$9 ≈ $27/mes** (disco)
- 15 Gi PVC prod ≈ **~$5/mes**
- NAT Gateway (1 AZ) ≈ **$33/mes** + tráfico
- **Total compute + storage ≈ $300–350/mes**

> **Graviton (m7g.large)** baja ~25% el coste por vCPU y los ARM64 builds de `gratiamesh-{api,worker}` ya están soportados por el Dockerfile multi-stage. Para HA de Postgres en EKS, usa EBS gp3 en Multi-Attach **no** — Postgres necesita un PVC exclusivo.

#### HA con Karpenter (recomendado para escalar bajo carga real)

Karpenter sustituye a Managed Node Groups + Cluster Autoscaler y permite elegir familia/tamaño on-demand:

```yaml
# Ejemplo: Karpenter NodePool para workloads de GratiaMesh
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

Mínimo: **2 nodos m6i.large / m7g.large**. HA: 3 nodos. Karpenter aprovisiona más nodos del mismo tipo cuando el HPA de api o el KEDA de worker lo piden.

**Coste orientativo HA:** ~$250–300/mes compute (Graviton, eu-west-1), ~$300–400 con Karpenter + Savings Plan 1 año.

#### Storage

- **gp3** es el reemplazo moderno de gp2: precio/GB menor, IOPS independientes del tamaño.
- Postgres 10 Gi + 3000 IOPS incluidos ≈ **$1.15/mes**. Si necesitas más (indexación masiva), provisioned IOPS extra cuesta **$0.005/IOPS-mes** sobre 3000.
- Snapshots EBS automatizados para backup de Postgres: política diaria, retención 7–30 días (~$0.05/GB-mes).

---

### Kubernetes "manual" sobre VPS (k3s single-node / multi-node)

Para entornos self-hosted (Hetzner Cloud, DigitalOcean, OVH, etc.) con k3s instalado a mano (`curl -sfL https://get.k3s.io | sh -`). **Restricciones oficiales k3s:**
- Server node mínimo: **2 vCPU / 2 GiB RAM**; agente mínimo: 1 vCPU / 512 MiB.
- Servidor con un workload real consume ~1.6 GiB de RAM solo por el control plane (k3s + etcd embebido).
- Storage: **SSD/NVMe obligatorio**. SD cards / eMMC no sirven para etcd.
- HA requiere **mínimo 3 server nodes** (quorum etcd).

#### Baseline mínimo — single-node (k3s + todo en uno)

> **Adecuado para**: 1–10 usuarios activos, conocimiento <50 docs, sin indexación continua. **No producción crítica** (sin redundancia).

| Recurso | Mínimo | Recomendado | Notas |
|---|---|---|---|
| **vCPU** | 2 cores | **4 cores** | Postgres + Bifrost + Tika picos |
| **RAM** | 4 GiB | **8 GiB** | k3s ~1.6 Gi + Postgres ~700 Mi + Tika ~700 Mi + gratia ~600 Mi |
| **Disco** | 40 Gi SSD | **80 Gi NVMe** | OS 8 Gi + PVC 15 Gi + imágenes 5 Gi + logs/margen |
| **Tipo VPS** | Shared vCPU aceptable | **Dedicated vCPU** para prod | Bifrost y Tika tienen picos de CPU que en shared vCPU sufferen |

**Ejemplo concreto Hetzner Cloud (Falkenstein/Nuremberg, 2026-08):**
- `CX32` (4 vCPU shared, 8 GiB RAM, 80 Gi NVMe): **€14.99/mes** (~$16) — single-node GratiaMesh mínimo.
- `CCX13` (2 vCPU **dedicated** AMD Milan, 8 GiB RAM, 80 Gi NVMe): **~$18/mes** — CPU garantizada, ideal para Bifrost/Tika.
- `CPX31` (4 vCPU shared, 8 GiB RAM, 160 Gi NVMe): **€20.99/mes** (~$22) — más disco por si seed pesado.

> **Shared vs dedicated:** GratiaMesh con Postgres in-cluster no tolera bien throttling de CPU sostenido. Si el VPS es shared, monitorizar CPU steal con `top`/`vmstat`. Si sube >10% en picos → migrar a dedicated.

#### Baseline HA — 3 nodos server + 1 nodo data

Para GratiaMesh en producción seria sobre VPS:

| Nodo | vCPU | RAM | Disco | Función | Coste Hetzner (ej.) |
|---|---|---|---|---|---|
| k3s-server-1 | 4 | 8 GiB | 80 Gi NVMe | control plane + workloads api/worker/bifrost/tika | `CX32` €14.99 |
| k3s-server-2 | 4 | 8 GiB | 80 Gi NVMe | control plane (etcd quorum) | `CX32` €14.99 |
| k3s-server-3 | 4 | 8 GiB | 80 Gi NVMe | control plane (etcd quorum) | `CX32` €14.99 |
| k3s-data-1 (opcional) | 4 | 16 GiB | 200 Gi NVMe | Postgres + SeaweedFS | `CPX41` €38.99 / `CCX23` |
| **Total** | — | — | — | — | **~$50–90/mes** |

**Notas HA VPS:**
- Los 3 servers deben estar en **distintas zonas** del proveedor si están disponibles (Hetzner: fsn1/nbg1/hel1). Si no, al menos en **distintos hosts físicos** — verificar con el proveedor.
- Nodo `data` separado aplica `nodeSelector` + `taint` para que solo Postgres y SeaweedFS caigan ahí. Ejemplo en `values-prod.yaml`:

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

- **Backup fuera del cluster**: snapshot semanal del PVC Postgres a S3-compatible externo (Hetzner Storage Box, Backblaze B2, etc.) — k3s no incluye snapshots automáticos.

#### Storage en VPS

- **Hetzner Cloud Volumes** (block storage): NVMe, ~€0.05/GiB-mes, IOPS decentes para Postgres. Tamaño mínimo 10 Gi.
- **Snapshots**: Hetzner cobra ~€0.01/GiB-mes por snapshot.
- **DigitalOcean Volumes**: SSD, $0.10/GiB-mes, mínimo 1 Gi.
- **OVH Cloud Volumes**: HDD por defecto, SSD opcional, requiere seleccionar SSD para Postgres.
- **Self-hosted**: ZFS local con compresión lz4 + snapshot定期; mejor $/GiB pero requiere sysadmin.

---

### Resumen — mínimo por entorno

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

## Tika opcional (extracción `internal`)

> Plan: [`PLAN_EXTRACTION_INTERNAL.md`](PLAN_EXTRACTION_INTERNAL.md) **Fase 4**. El chart sigue con **`tika.enabled=true` por defecto**. No cambies el default del chart hasta que el checklist de abajo esté verde en tu entorno.

La stack Go in-process (`app_settings.extraction_mode=internal`) cubre texto, Office (DOCX/PPTX/XLSX), PDF digital (`pdfcpu`), e imágenes vía OCR Bifrost. Tika sigue siendo el escape hatch para formatos legacy y PDFs escaneados “duros”.

### Cuándo puedes apagar el sidecar

| Condición | Criterio práctico |
|-----------|-------------------|
| Default de producto | Settings → Extraction → mode **`internal`** (global) y colecciones críticas sin override `tika` |
| Formatos | No dependes de `.doc` legacy, EPUB exótico, ni PDFs solo-raster sin imágenes embebidas extraíbles |
| OCR | Si indexas imágenes/PDF con figuras: OCR on + vision LLM; timeouts Bifrost aceptables |
| Ingest | Jobs `IngestKnowledgeDocumentJob` completan; docs no se quedan en `error` por `tika unavailable` |
| Capacidades | `GET /api/v1/app-settings/extraction-capabilities` → `tika_reachable` puede ser `false` **solo** si nadie usa mode `tika` |

### Cómo deshabilitar (Helm)

```bash
# 1) Primero en UI/DB: extraction_mode=internal (global) y overrides por knowledge.
# 2) Luego quita el sidecar (libera ~500m–1Gi RAM):
cd deploy/k3s-dev
helm upgrade --install gratiamesh-dev ./helm/gratiamesh \
  -n gratiamesh -f ./helm/gratiamesh/values.yaml \
  --set tika.enabled=false
# (ajusta release/values a tu entorno: values-prod.yaml, etc.)
```

Efectos del chart:

- No se despliega `templates/tika.yaml`.
- `TIKA_BASE_URL` **no** se inyecta en el ConfigMap de API/worker.
- NetworkPolicy deja de abrir el puerto Tika.

Si algún knowledge (o el default) sigue en mode `tika`, el ingest falla con `extraction mode unavailable: TIKA_BASE_URL unset…` (o probe fallido). No hay fallback silencioso a `internal`.

### Rollback

```bash
helm upgrade ... --set tika.enabled=true
# Esperar ready del pod tika, luego:
curl -fsS "$TIKA_BASE_URL/version"
```

Settings UI muestra aviso si mode=`tika` y `tika_reachable=false`.

### Ahorro esperado

Ver tabla “Sizing delta” más abajo (quitar Tika ≈ **−500 m CPU / −768 Mi RAM** de limits típicos). En nodos pequeños (VPS 4 Gi) suele ser la palanca más barata **antes** de externalizar SeaweedFS.

---

## Reemplazos PAYG para Tika y SeaweedFS (backlog)

> **Estado:** investigación previa. **No implementado** en el chart actual. Las cifras siguientes sirven para decidir si promover algún candidato a backlog de producto y cuánto costaría en cada entorno cloud.

GratiaMesh acopla Tika y SeaweedFS por **URL HTTP configurable**, no por SDK propietario. Eso significa que cualquier servicio que cumpla el contrato es intercambiable:

- **Tika** (`gratia-backend/internal/extraction/tika.go`): cliente HTTP simple que hace `PUT {TIKA_BASE_URL}/tika` con los bytes del documento y `Accept: text/plain`. Devuelve texto plano.
- **SeaweedFS** (`gratia-backend/internal/storage/`): cliente S3 estándar con `S3_FORCE_PATH_STYLE=true` por defecto. Compatible con cualquier backend S3-API.

### Candidatos para extracción de documentos (sustituto de Tika)

| Proveedor | Coste PAYG (referencia 2026-08) | Madurez | Sustituye a Tika "tal cual" | Notas |
|---|---|---|---|---|
| **AWS Textract** — `DetectDocumentText` | **$1.50 / 1.000 páginas** (≤1 M); $0.60 / 1.000 (>1 M) | Alta (GA desde 2019) | No (API propia: `detect_document_text`, devuelve bloques JSON) | Plain OCR. Para Forms+Tables: $50–$70 / 1.000. Free tier 3 meses × 1.000 páginas/mes. |
| **Azure Document Intelligence** — modelo `Read` | **$1.50 / 1.000 páginas** (≤1 M); $0.60 / 1.000 (>1 M) | Alta (antes Form Recognizer) | No (API REST propia: `POST /documentModels/{model}:analyze`) | Layout/Prebuilt $10/1.000; Custom Extraction $30/1.000. Commitment tiers hasta $0.45/1.000. |
| **Google Document AI** — Enterprise Document OCR | **$1.50 / 1.000 páginas** (≤5 M); $0.60 / 1.000 (>5 M) | Alta | No (API propia: `processDocuments`) | Form Parser $30/1.000. Ojo: el tramo 1–5 M es más caro que AWS/Azure. |
| **Unstructured.io** (SaaS) | **$0.03 / página**; primeras 15.000/mes gratis; cap de $3.000 hasta 1 M páginas | Media (más joven) | No (API propia) | Más caro por página que los hyperscalers, pero devuelve *elementos estructurados* (titles, lists, tables) listos para chunking RAG. |

**Observaciones para el backlog:**

- **Plain OCR** (lo que hace Tika hoy con la mayoría de formatos) es commodity: los 3 hyperscalers están a **$1.50 / 1.000 páginas**. La elección no debe ser por precio sino por ecosistema y compliance.
- **Tika NO es solo OCR**: extrae texto, metadatos y estructura de >1.000 formatos (PDF, Office, OpenDocument, EPUB, imágenes, audio básico…). Si GratiaMesh depende de eso, el sustituto debe cubrirlo o el admin debe clasificar el documento antes de llamar al servicio externo.
- **Coste estimado para una organización media** (10.000 docs/mes, 10 páginas c/u = 100.000 páginas): **$150/mes** en cualquier hyperscaler; **$2.850/mes** en Unstructured.io. Por encima de 1 M páginas/mes, el coste se mantiene ~lineal en AWS/Azure pero **Google sube hasta 5 M** sin descuento.
- **Implicación de diseño**: el cliente Tika actual (`TikaClient.Extract`) tendría que sustituirse por una interfaz `Extractor` con implementaciones por proveedor. La interfaz HTTP-text-plain de Tika es muy simple — los hyperscalers devolverían JSON, no texto, así que el chunker (`RecursiveChunk` en `extraction/tika.go:124`) tendría que aceptar ambos formatos.

### Candidatos para object storage (sustituto de SeaweedFS)

SeaweedFS ya es S3-compatible, así que **cualquier S3-API encaja sin tocar el cliente**, solo cambiando `S3_ENDPOINT` / deshabilitando `S3_FORCE_PATH_STYLE`.

| Proveedor | Storage $/GB-mes | Egress | S3-compatible | Notas |
|---|---|---|---|---|
| **AWS S3 Standard** (us-east-1) | $0.023 (≤50 TB) → $0.021 (>500 TB) | $0.09/GB tras 100 GB free | Nativo | Egress es el killer — 10 TB/mes de lectura ≈ **$900**. Usar CloudFront para servir público. |
| **Cloudflare R2** | $0.015 Standard · $0.01 Infrequent Access | **$0** | Sí (API completa) | 10 GB + 1 M Class A + 10 M Class B gratis/mes. Reads $0.36/M. **El más interesante para servir attachments/branding al frontend.** |
| **Backblaze B2** | $0.00695 (~$7/TB) | $0.01/GB (gratis hasta 3× el almacenamiento medio; gratis total vía Bandwidth Alliance con Cloudflare) | Sí | **Storage más barato**, ideal si se saca por CDN Cloudflare. B2 Overdrive ($15/TB-mes) añade throughput alto y egress ilimitado. |
| **MinIO** (self-hosted) | coste del disco del nodo | coste del egress del cluster | Nativo (es el SDK que usa GratiaMesh) | Sustituye SeaweedFS 1:1 pero con mejor soporte de versioning, KMS, lifecycle. No aplica al análisis "externo PAYG". |
| **Hetzner Storage Box** | €3.81/TB-mes (BX/FSN) | depende del plan; 1 TB incluido en BX | Solo SFTP/WebDAV, **no S3** nativo | Descartado: necesita s3proxy encima para encajar. |

**Observaciones para el backlog:**

- **Si GratiaMesh sirve archivos al frontend** (logo de branding, attachments de chat, avatares de agentes, knowledge previsualizado): **R2 es el candidato natural** (egress = $0). Coste típico de 100 GB + 1 TB/mes de egress: **~$1.50/mes** en R2 vs **~$92/mes** en S3.
- **Si GratiaMesh es puro backend** (la UI no descarga binarios, todo se procesa server-side): **S3 + Glacier para归档** o **B2** son las opciones más baratas. 1 TB almacenado + 100 GB/mes egress: **~$23/mes** S3 vs **~$7/mes** B2.
- **Azure Blob queda fuera** de este análisis: su API nativa no es S3, requiere un adapter ([s3proxy](https://github.com/gaul/s3proxy), [Azure Blob S3 adapter](https://github.com/Azure/azure-sdk-for-go)) que añade un punto de fallo y complejidad operativa. Si el cliente está en Azure y quiere blob nativo, el sustituto correcto es **reescribir el cliente storage** para usar `azblob` SDK; eso ya es otra historia.
- **Implicación de diseño**: hoy el chart monta SeaweedFS con 5 Gi PVC. Sustituirlo es solo `S3_ENDPOINT=<url>` + deshabilitar el Deployment (`seaweedfs.enabled: false` en `values-prod.yaml`). **No requiere cambio de código**, solo un toggle en Helm y una entry en el admin UI para que el operador configure endpoint/bucket/keys sin tocar YAML.

### Sizing delta — qué cambia si Tika y/o SeaweedFS son externos

Asumiendo el mismo baseline `values-prod.yaml` (2× api + 2× worker, postgres in-cluster):

| Escenario | Pods quitados | Recursos liberados (límite) | Almacenamiento liberado | Delta coste vs baseline |
|---|---|---|---|---|
| **Solo SeaweedFS externo** (Tika interno) | 1× seaweedfs | 300 m / 384 Mi | 5 Gi PVC | **−$0–$5/mes** en compute del cluster (el PVC es pequeño); **−$1–$50/mes** en storage externo dependiendo del tier elegido (R2 barato, S3 caro). |
| **Solo Tika externo** (SeaweedFS interno) | 1× tika | 500 m / 768 Mi (era el más pesado en RAM) | — | **−$5–$10/mes** en compute (los pods se reparten mejor en nodos pequeños). + coste externo por página (ver tabla de extracción). |
| **Ambos externos** | 1× seaweedfs + 1× tika | **800 m / ~1.1 Gi** | 5 Gi PVC | **Nodos pueden ser ~1 vCPU / ~1 Gi más pequeños** → el cluster mínimo baja de "3 × D2ds_v5 / m6i.large" a "3 × B2ms / t4g.small" en AKS/EKS (~$150/mes menos en compute cloud). En VPS, el `CX22` (2 vCPU / 4 Gi) puede sustituir al `CX32` (4 vCPU / 8 Gi) si se externaliza Tika (~$10/mes menos en Hetzner). |

**Implicación mayor de externalizar Tika:** el cuello de botella RAM del nodo baja de ~3 Gi a ~2 Gi de servicios de cluster, lo que abre la puerta a nodos **2 vCPU / 4 Gi** en lugar de 2 vCPU / 8 Gi. Eso en AKS D2ds_v5 son los mismos $99/mes/nodo, pero en EKS m6i.large (2/8) frente a t4g.small (2/2) la diferencia es **$78 vs ~$30/mes/nodo** → un cluster de 3 nodos ahorra **~$145/mes**.

**Implicación mayor de externalizar SeaweedFS:** desaparece el PVC de 5 Gi, así que el cluster mínimo en disco baja de **20 Gi libres** a **15 Gi libres**. En cloud, esto apenas se nota (el Premium SSD v2 / gp3 de OS es siempre ≥64 Gi). En VPS, sí permite elegir un plan con 40 Gi en lugar de 80 Gi si el resto cabe (Hetzner `CX21` con 40 Gi NVMe vs `CX32` con 80 Gi: €5.99 vs €14.99/mes).

### Tabla resumen — sizing final con externos PAYG

| Escenario | AKS 3 nodos | EKS 3 nodos | Hetzner 3 VPS | Notas |
|---|---|---|---|---|
| **Todo interno (referencia)** | 3 × D2ds_v5 ≈ $400–450 | 3 × m6i.large ≈ $300–350 | 3 × CX32 ≈ $50 | Postgres + Bifrost + Tika + SeaweedFS dentro del cluster. |
| **Solo Tika externo** | 3 × D2ds_v5 ≈ $400; +$0.15/1k pág | 3 × m6i.large ≈ $300; +$0.15/1k pág | 3 × CX22 ≈ $30; +$0.15/1k pág | Baja CPU/RAM, pero el coste por página externo escala con uso. |
| **Solo SeaweedFS externo** | 3 × D2ds_v5 ≈ $400; +storage externo | 3 × m6i.large ≈ $300; +storage externo | 3 × CX22 ≈ $30; +storage externo | Ahorras el PVC 5 Gi. R2 ≈ $1.50/mes para 100 GB; S3 ≈ $92/mes para 100 GB. |
| **Ambos externos** | 3 × D2pds_v5 / t4g equivalente ≈ $200–250; +uso | 3 × t4g.small ≈ $150–200; +uso | 3 × CX21 / CCX13 ≈ $25–35; +uso | Nodos más pequeños gracias a la liberación de ~1 Gi RAM y 800 m CPU. |

> **Decisión sugerida para el backlog:** externalizar **SeaweedFS → Cloudflare R2** es la palanca con mejor $/valor (egress gratis, baja el PVC y mantiene el código intacto). Externalizar **Tika → AWS Textract / Azure Document Intelligence** solo si el coste operativo de mantener Tika (`apache/tika:latest-full`, 1 Gi RAM, OCR pesado) pesa más que el coste por página — para cargas bajas (<10 k páginas/mes) probablemente **no compensa**.

### Escalado

1. **Horizontal estático**: `api.replicas` / `worker.replicas` en `values-prod.yaml`.
2. **Autoscaler interno (recomendado OSS / air-gapped):** `app_settings.autoscaling_config` (Settings → Autoscaling). Job `AutoscaleReconcileJob` escala **worker** (cola), **sandbox** (invokes) y **api** (HTTP p95/RPS/5xx). Default **off + dry_run**. Plan: [`PLAN_INTERNAL_AUTOSCALER.md`](PLAN_INTERNAL_AUTOSCALER.md).
3. **HPA CPU (api, legacy Helm):** `api.autoscaling.enabled: true` → `HorizontalPodAutoscaler`. **No combinar** con `autoscaling_config.enabled` + `api.enabled` del autoscaler interno (dos control loops).
4. **KEDA (worker, legacy Helm):** `worker.autoscaling.enabled: true` → `ScaledObject` sobre `background_jobs`. **Requiere KEDA.** Preferir autoscaler interno si el cluster no tiene el CRD. **No combinar** con `autoscaling_config.worker.enabled`.
5. **Vertical**: subir `limits` de worker/bifrost antes de indexación masiva.
6. **Prod real**: Postgres y S3 externos.

> **Exclusión mutua:** si activas el autoscaler interno para un target, desactiva el homólogo Helm (`api.autoscaling` / `worker.autoscaling`). Sandboxes: autoscaling vía `sandboxes.config.autoscaling` (no KEDA).

#### Go runtime memory (GOMEMLIMIT)

Go’s GC can spike **RSS** under load even when the service is fine. Autoscalers that watch **memory utilization** then add pods and inflate cloud spend — often more than any language-speed gap. GratiaMesh avoids that path:

| Control | Metric | Notes |
|---------|--------|-------|
| Helm HPA (`api-hpa.yaml`) | **CPU only** | Do **not** add a memory metric. |
| KEDA worker | Postgres queue depth | Not RSS. |
| Autoscaler interno | cola / HTTP p95·RPS·5xx (+ CPU); sandbox may use mem as a secondary signal with active invokes | Prefer those over raw memory for api/worker. |

Pods set `GOMEMLIMIT` via Helm `api.go.memLimit` / `worker.go.memLimit` / `lite.go.memLimit` (~90% of `resources.limits.memory`). That soft-caps the heap so GC releases before cgroup OOM. Keep `memLimit` in sync when you change memory limits. Leave `GOGC` unset unless you have a profile that says otherwise (`api.go.gogc`).

#### Perfil HA (K3)

`values-prod-ha.yaml` hereda de `values-prod.yaml` y activa **HPA + KEDA + PodDisruptionBudget** para api y worker. Úsalo cuando ya validaste el baseline mínimo y necesitas escalar bajo carga real o garantizar disponibilidad durante `kubectl drain`/`node upgrade`.

```bash
helm upgrade --install gratiamesh-prod deploy/k3s-dev/helm/gratiamesh \
  --namespace gratiamesh-prod --create-namespace \
  -f deploy/k3s-dev/helm/gratiamesh/values.yaml \
  -f deploy/k3s-dev/helm/gratiamesh/values-prod.yaml \
  -f deploy/k3s-dev/helm/gratiamesh/values-prod-ha.yaml
```

Recursos que añade el perfil HA (verificado con `helm template`):

| Recurso | api | worker |
|---------|-----|--------|
| HorizontalPodAutoscaler | min 2, max 6, CPU 70% | — |
| ScaledObject (KEDA) | — | min 1, max 4, cola > 2 jobs/replica |
| TriggerAuthentication | — | reusa `<release>-api-secret` |
| PodDisruptionBudget | minAvailable: 1 | minAvailable: 1 |

#### Instalación de KEDA (para K2 y K3)

```bash
helm repo add kedacore https://kedacore.github.io/charts
helm repo update
helm install keda kedacore/keda --namespace keda --create-namespace
# Verifica: kubectl get crd | grep keda
```

Una vez KEDA está instalado, activa el escalado de workers con:

```bash
helm upgrade gratiamesh-prod deploy/k3s-dev/helm/gratiamesh \
  --namespace gratiamesh-prod \
  -f deploy/k3s-dev/helm/gratiamesh/values.yaml \
  -f deploy/k3s-dev/helm/gratiamesh/values-prod.yaml \
  --set worker.autoscaling.enabled=true
```

El `TriggerAuthentication` se monta con la `DB_PASSWORD` que ya existe en el Secret `<release>-api-secret` (misma fuente que el worker). No hace falta crear credenciales nuevas.

---

## Despliegue fuera de k3s-dev (manual)

Solo si **no** usas el chart Helm (VM, Docker suelto, K8s propio):

1. PostgreSQL 18+ con `pgvector`, `pg_trgm`, `pgcrypto` y schema `gratia` (imagen recomendada: `pgvector/pgvector:0.8.6-pg18`; ver [`PLAN_POSTGRES_18.md`](PLAN_POSTGRES_18.md)).
2. Bifrost OSS (`maximhq/bifrost:v2.1.1`) accesible vía `BIFROST_BASE_URL`.
3. Imagen `gratiamesh-api:[VERSION]` con variables mínimas:

```bash
DATABASE_URL=postgres://user:pass@host:5432/gratia?sslmode=require&search_path=gratia,public
BIFROST_BASE_URL=http://bifrost:8080
TIKA_BASE_URL=http://tika:9998   # omitir si tika.enabled=false y extraction_mode=internal
JWT_SECRET=<mínimo 32 caracteres>
S3_ENDPOINT=...
```

Las migraciones corren **al arrancar el binario** (no hace falta `goose` CLI). Ver `.env.example` para el listado completo.

---

## SSL/TLS (producción en internet)

GratiaMesh escucha HTTP en el pod. Terminar TLS en el ingress o reverse proxy. Para SSE (chat), desactivar buffering y alargar timeouts:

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

| Síntoma | Causa probable | Solución |
|---------|----------------|----------|
| Pod `CrashLoopBackOff` tras upgrade | Límite memoria bajo (Bifrost/Tika) | Subir `limits` en values |
| `db_error: connection refused` | Postgres no listo | `kubectl get pods -n gratiamesh` o `gratiamesh-prod` |
| Knowledge upload 503/500 | NetworkPolicy o ConfigMap desactualizado | `helm upgrade` + restart api |
| Login `root`/`root` falla | BD no migrada o hash corrupto | Logs del pod api; `make prod-clean` si drift |
| Bifrost connection refused | Bifrost crash/OOM | `kubectl logs -n gratiamesh-prod -l component=bifrost` |
| PVC no encoge tras bajar `persistence.size` | Limitación StatefulSet | `make prod-clean` y reinstalar |

Más operación: [`OPERATIONS.md`](OPERATIONS.md).
