# k3s-dev — Entorno de desarrollo GratiaMesh sobre Kubernetes

> Entorno de desarrollo local oficial. Sustituye **docker-compose** (deprecado). Cluster **k3s** single-node con Helm, Traefik ingress y TLS local (`*.gratiamesh.local`).

## Componentes del cluster (modo dev)

- **k3s** single-node (usa containerd embebido).
- **Helm** para instalar/upgrade del chart de gratia.
- **MetalLB** deshabilitado por defecto (k3s single-node no necesita LoadBalancer).
- **Traefik** (ingress controller por defecto de k3s) para acceso HTTP a `api`.

## Componentes instalados por el chart

- **PostgreSQL** (con pgvector para embeddings).
- **Bifrost** (LLM gateway, si `bifrost.enabled=true`).
- **SeaweedFS** (S3-compatible para Parquets).
- **MinIO** (alternativa S3, opcional).
- **Tika** (extracción de texto de knowledge).
- **Redis** (opcional, para V2).
- **gratiamesh-api** (Deployment con air + bind-mount de `gratia-backend/`)
- **gratiamesh-worker** (mismo binario en dev; air + bind-mount)
- **gratiamesh-lite** (opcional, `GRATIA_ROLE=lite`, todo en uno).

## Modos de instalación

| Modo | Comando | Imágenes | Volúmenes | RAM por pod | Uso |
|---|---|---|---|---|---|
| **dev** | `make dev` | `golang:1.26-alpine` + air | bind-mount del código, hot-reload | ~1 vCPU req · ~1.5 Gi req | Editar código y ver cambios al instante |
| **dev + air (live-reload)** | `make dev-air` | `gratiamesh-dev:dev` (Dockerfile.dev) | bind-mount del código | igual que dev | Live-reload con air (requiere `sudo ./import-image.sh gratiamesh-dev:dev`) |
| **prod** | `make prod` | `gratiamesh-api:[VERSION]` (distroless) + `gratiamesh-worker:[VERSION]` (debian-slim) | image-only, ns `gratiamesh-prod` | 2× api + 2× worker (~128Mi req c/u) | Prod local mínimo con HA (2 réplicas) |
| **prod-api** | `make prod-api` | alias de `make prod` | image-only | 2× api + 2× worker | Idem prod local |
| **prod-worker** | `make prod-worker` | alias de `make prod` | image-only | 2× api + 2× worker | Idem prod local |
| **lite** | `make lite` | `gratiamesh-worker:[VERSION]` (debian-slim, single-binary) | image-only | 1Gi lite | Probar single-binary con DuckDB |

**Nomenclatura de imágenes (ver `docs/DATA_AGENT_PLAN.md` §2.1 y `docs/DEPLOY.md` §3):**

| Imagen | Build tag | CGO | Base | Rol |
|--------|-----------|-----|------|-----|
| `gratiamesh-api:[VERSION]` | `-tags api` | 0 | `gcr.io/distroless/static-debian12:nonroot` | API (HTTP) |
| `gratiamesh-worker:[VERSION]` | `-tags worker` | 1 | `debian:bookworm-slim` | Worker (DuckDB) |
| `gratiamesh-dev:dev` | — | — | `golang:1.26-alpine` + air | Dev con live-reload (opcional) |

## Quick start

```bash
# 1. Instalar k3s (single-node, sin LoadBalancer)
cd deploy/k3s-dev
make install

# 2. Instalar mkcert (cert autofirmado para *.gratiamesh.local)
make mkcert-install

# 3. Añadir entradas a /etc/hosts
make hosts-add

# 4. Generar cert + crear Secret en k3s
make mkcert-generate

# 5. Instalar chart de gratia en modo dev (con air + hot-reload)
make dev

# 6. (Opcional) Seed demo: LLMs, knowledge y agentes
make seed

# 7. Ver logs del api
make logs-api

# 8. Ver logs del worker
make logs-worker

# 9. Cuando termines
make dev-down
```

### Production local (paralelo a dev)

Mismo cluster k3s, namespace y release separados (`gratiamesh-prod`). No interfiere con `make dev`.

```bash
cd deploy/k3s-dev
make mkcert-generate    # TLS en gratiamesh + gratiamesh-prod (incluye gratiamesh.prod.local)
make hosts-add          # incluye gratiamesh.prod.local
make prod-clean         # wipe ns + PVs (solo prod; no toca dev)
make mkcert-generate    # TLS secret de nuevo en gratiamesh-prod
make prod               # build imagen + helm install (2× api, 2× worker, recursos mínimos)
make prod-status
make seed GRATIA_URL=https://gratiamesh.prod.local   # desde raíz del repo
./scripts/smoke-prod-local.sh
make prod-down          # desinstalar solo prod
```

- **API + UI**: `https://gratiamesh.prod.local`
- **OpenAI-compatible**: `https://gratiamesh.prod.local/v1`
- **Checklist funcional** (assistant boot, sandboxes, chat): [`docs/PROD_LOCAL_SMOKE.md`](../../docs/PROD_LOCAL_SMOKE.md)
- Al arrancar, `platformassist.Ensure` crea `gratia-assistant` + tools `gm_*` sin necesidad de seed.

Consumo del cluster: [`docs/DEPLOY.md`](../../docs/DEPLOY.md) (secciones **dev** y **prod**).

### Dimensionamiento dev (`values-dev.yaml`)

Namespace `gratiamesh` · 1× api + 1× worker · imagen `golang:1.26-alpine` + air (bind-mount del código).

| Pod | Request | Límite | Uso idle típico |
|-----|---------|--------|-----------------|
| api (air) | 100m / 256Mi | 1 CPU / 1Gi | ~15m · ~83Mi |
| worker (air) | 500m / 512Mi | 2 CPU / 2Gi | ~21m · ~162Mi |
| postgres | 100m / 256Mi | 500m / 1Gi | ~1m · ~155Mi |
| bifrost | 100m / 128Mi | 500m / 512Mi | ~100m · ~133Mi |
| seaweedfs | 100m / 128Mi | 500m / 512Mi | ~2m · ~137Mi |
| tika | 100m / 256Mi | 500m / 1Gi | ~3m · ~165Mi |

**Suma requests:** ~1 vCPU · ~1.5 Gi RAM · **Uso real idle:** ~0.8–1 Gi en pods  
**Nodo recomendado (solo dev):** 2 vCPU · **6 Gi RAM** · ≥25 Gi disco  
**Disco extra en el host (bind-mounts):** `~/go/pkg/mod` (~2–7 Gi) + `~/.cache/go-build` (~0.5–1 Gi) + fuente `gratia-backend/` (~200 Mi)

Si **dev + prod** corren en el mismo k3s, sumar ambos perfiles (~1.5 + ~1.2 Gi requests ≈ **2.7 Gi** scheduling + overhead k3s).

### Dimensionamiento prod (`values-prod.yaml`)

Un solo perfil prod: **requests bajos + 2 réplicas** api/worker para probar balanceo sin sobre-dimensionar.

| Capa | Mecanismo | Notas |
|------|-----------|-------|
| HTTP (UI, REST, `/v1`) | Ingress → Service `api` → round-robin | Escalar con `api.replicas` |
| Jobs (`background_jobs`) | `SKIP LOCKED` en cada pod | Escalar con `worker.replicas`; pendiente split `GRATIA_ROLE` |
| Postgres / Bifrost / Tika / SeaweedFS | 1 réplica cada uno | Vertical o servicios gestionados en prod real |

**Nodo mínimo recomendado:** 2 vCPU · 4 Gi RAM · ≥20 Gi disco libre (ver DEPLOY.md para desglose PVC + imágenes).

**SeaweedFS (dev):** PVC `5Gi`, `-volumeSizeLimitMB=512` (ficheros `*.dat` más pequeños). Un PVC Bound **no** se reduce in-place: `make recover-disk` o `make dev-clean && make dev`.

**DiskPressure / pods Evicted:** el soft eviction por defecto de kubelet (`nodefs <15%`) dispara el taint con poco espacio en `/`. Ajusta umbrales y recrea SeaweedFS con `make recover-disk` (pide sudo).

## Endpoints locales (después de `make dev` + `make mkcert-generate`)

- **API + UI (HTTPS)**: `https://gratiamesh.local`
- **OpenAI-compatible API**: `https://gratiamesh.local/v1` (Bearer `sl_*` API key)
- **Login seed**: `root` / `root`

Servicios internos al cluster (acceso vía `kubectl port-forward` si hace falta): PostgreSQL, worker gRPC.

Hosts opcionales en Ingress (debug HTTP, tras `make hosts-add`):

| Host | Servicio |
|------|----------|
| `https://gratiamesh.local` | API + UI |
| `https://bifrost.gratiamesh.local` | Bifrost LLM gateway |
| `https://seaweedfs.gratiamesh.local` | SeaweedFS S3 API |
| `https://tika.gratiamesh.local` | Apache Tika |

## TLS (HTTPS local)

El entorno dev usa **mkcert** para generar un cert autofirmado válido en `*.gratiamesh.local`. Sigue el mismo patrón que el chart Helm de referencia de SofIA (proyecto externo).

**Workflow:**

```bash
# 1. Instalar mkcert (descarga binario a /usr/local/bin)
make mkcert-install

# 2. Generar cert autofirmado para gratiamesh.local, *.gratiamesh.local, localhost, 127.0.0.1
#    Output: ~/certs/gratiamesh.pem + gratiamesh-key.pem
make mkcert-generate

# 3. Configurar /etc/hosts (debe tener 127.0.0.1 gratiamesh.local, etc.)
make hosts-add   # idempotente: añade las entradas que falten

# 4. Cuando instales el chart (make dev), Traefik usará el Secret gratiamesh-local-tls
make dev
```

**El Secret `gratiamesh-local-tls` se crea en el namespace `gratiamesh`.** El Ingress del chart (`values-dev.yaml`) lo referencia automáticamente. **No necesitas hacer nada más.**

**Si Traefik se queja de cert mismatch:** ejecuta `make mkcert-generate` de nuevo (sobrescribe el Secret).

**Limpiar:** `make tls-clean` (borra el Secret de K8s, los archivos en `~/certs/` se conservan).

## Estructura

```
deploy/k3s-dev/
├── README.md                # este archivo
├── Makefile                 # comandos dev/prod/lite
├── install.sh               # instala k3s + configura kubectl
├── uninstall.sh             # destruye el cluster
├── k3s-config.yaml          # config de k3s (traefik, sin servicelb)
└── helm/
    └── gratiamesh/
        ├── Chart.yaml
        ├── values.yaml              # defaults
        ├── values-dev.yaml          # modo dev (golang + air + bind mounts)
        ├── values-prod-api.yaml     # API production-like
        ├── values-prod-worker.yaml  # Worker production-like
        ├── values-lite.yaml         # Single-binary con DuckDB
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

`make dev` inyecta rutas de bind-mount vía `--set` (repo `gratia-backend/`, cache Go del host). No hay paths de máquina en git.

## Diferencias con `docker-compose`

| Aspecto | docker-compose | k3s-dev |
|---|---|---|
| Runtime | Docker Compose | k3s (k8s) |
| Prod-like | No (overlays, network names) | Sí (mismas primitivas K8s) |
| Network policy | No | Sí (NetworkPolicy K8s) |
| Resource limits | Opcionales | Estricto (CPU/memoria) |
| HPA | No | Sí (con metrics-server) |
| Ingress | Traefik container | Traefik ingress controller |
| Rollout | recreate | rolling update |
| Health checks | Opcionales | readiness + liveness probes |
| Live reload | docker volumes | k8s volumes + air (Go) o vite watch (UI) |
| HTTPS/TLS | Manual | cert-manager (opcional) |
| Multi-cluster | No | Sí (puedes añadir más nodos a k3s) |

## Troubleshooting

- **`make install` falla con "k3s already running"**: ejecuta `make uninstall` primero.
- **`make dev` falla con "namespace not found"**: ejecuta `make install` primero.
- **No puedo hacer `kubectl`**: necesitas `export KUBECONFIG=~/.kube/config` o usar `k3s kubectl` directamente.
- **El hot-reload de air no detecta cambios**: verifica el bind-mount (`kubectl exec` en el pod api, `ls /app`). `make dev` monta `$(REPO_ROOT)/gratia-backend`.
- **El pod api se queda en `CrashLoopBackOff`**: probablemente las migraciones no se han ejecutado. `make logs-api` para ver el error.
- **`make dev-down` deja dangling volumes**: ejecuta `make dev-clean` para limpiar volúmenes huérfanos.
- **k3s consume demasiada RAM**: puedes desactivar servicios opcionales (bifrost, minio, tika) en `values-dev.yaml`. Para Tika en prod/demo internal-only, ver checklist en `docs/DEPLOY.md` (§ Tika opcional) — primero `extraction_mode=internal`, luego `--set tika.enabled=false`.
- **Shared agent memory (ai-memory)**: opt-in con `aiMemory.enabled=true` y tokens `aiMemory.rootToken` / `aiMemory.tokenPepper` (mismos que `make memory-secrets` en bare). El worker provisiona vía HTTP (`GRATIA_MEMORY_PROVISION_MODE=http_admin`). Ver `docs/MEMORY_ADMIN.md`.

## Próximos pasos

- Añadir `cert-manager` para TLS en dev (opcional).
- ~~Añadir `prometheus + grafana` para métricas (opcional).~~ → `make observability-up` ([`PLAN_PROMETHEUS_GRAFANA.md`](../../docs/PLAN_PROMETHEUS_GRAFANA.md)).
- Añadir `k6` o `locust` para load testing.
- Migrar de `make dev` a `tilt` o `skaffold` (live reload más rico).
