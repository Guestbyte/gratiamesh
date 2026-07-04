# Guía de Despliegue

> Despliegue local oficial: **k3s + Helm** (`deploy/k3s-dev/`). No usar docker-compose (retirado).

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

**No hace falta** crear la BD a mano, ejecutar `goose up` ni `docker run` del monolito si usas k3s-dev.

### Pasos manuales (solo estos)

| Paso | Cuándo | Comando / acción |
|------|--------|------------------|
| `/etc/hosts` + TLS local | Primera vez en la máquina | `make hosts-add` · `make mkcert-generate` |
| Rotar secretos | Antes de exponer fuera de localhost | Editar `values-prod.yaml` (`jwt.secret`, `bifrost.encryptionKey`, S3 keys) |
| Seed demo (LLMs, knowledge, agentes) | Opcional | `make seed` o `make seed GRATIA_URL=https://prod.gratiamesh.local` |
| Proveedores LLM | Para chat real | Configurar API keys en Bifrost (`https://bifrost*.gratiamesh.local`) |
| Prod en internet | TLS público + secretos fuertes | Reverse proxy (Nginx/Traefik) + Postgres/S3 gestionados (ver abajo) |

Tras `make prod`: **https://prod.gratiamesh.local** · login `root` / `root`.

### Roles de pod (`GRATIA_ROLE`)

El chart Helm pasa `GRATIA_ROLE=api` a los pods `api` y `GRATIA_ROLE=worker` a los pods `worker` (ver `deploy/k3s-dev/helm/gratiamesh/templates/`). Desde R13, **`GRATIA_ROLE` es obligatorio**: el binario falla con `[boot] FATAL: roles: GRATIA_ROLE is required` si la env no está seteada o tiene un valor distinto a `api|worker`. El chart también rompe en render si `values.api.role` o `values.worker.role` están vacíos.

| `GRATIA_ROLE` | HTTP público | Job runner | Uso |
|---------------|--------------|------------|-----|
| `api` | sí | no | API + UI + chat, no compite por jobs |
| `worker` | no (solo gRPC health) | sí | Procesa `background_jobs` y reconciles |
| `all` (default si vacío) | sí | sí | Monolito (compatibilidad transitoria; warning en log) |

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
| `dev` | `values.yaml + values-dev.yaml` | `golang:1.25-alpine` (runtime) + bind-mount del código | Sin imagen custom. Compila en el pod. Sin live-reload (vía `go run`/`go build` cacheado en `/tmp`). |
| `dev + air` (live-reload) | `values.yaml + values-dev.yaml` + `gratiamesh-dev:dev` | `gratiamesh-dev:dev` (Dockerfile.dev) + bind-mount del código | Imagen local con air pre-instalado. Requiere `sudo ./import-image.sh gratiamesh-dev:dev`. |

**Tamaños típicos** (medidos con `make docker-build` en k3s-dev, 2026-07-04):

| Imagen | Tamaño medido | Notas |
|--------|---------------|-------|
| `gratiamesh-api:[VERSION]` | **63 MB** | `gcr.io/distroless/static-debian12:nonroot` + UI Astro embebida. CGO=0, `-tags api`. Build con `golang:1.25-alpine`. |
| `gratiamesh-worker:[VERSION]` | **146 MB** | `debian:bookworm-slim` + libstdc++6. CGO=1, `-tags worker`. Build con `golang:1.25-bookworm` (glibc) para coherencia con el runtime. ~80 MB extra vienen del base image, no del binario. |
| `gratiamesh-dev:dev` | **~300 MB** | `golang:1.25-alpine` + air + binario cacheado. |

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
| Imágenes k3s (containerd) | ~2–3 Gi | `golang:1.25-alpine`, `pgvector`, Bifrost, SeaweedFS, Tika |
| Bind-mount `~/go/pkg/mod` | 2–7 Gi en host | Compartido api/worker; crece con dependencias |
| Bind-mount `~/.cache/go-build` | 0.5–1 Gi en host | Cache compilación Go |
| Fuente `gratia-backend/` | ~200 Mi | Repo en host |

```bash
kubectl get pvc -n gratiamesh
kubectl exec -n gratiamesh gratiamesh-dev-postgres-0 -- du -sh /var/lib/postgresql/data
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
kubectl exec -n gratiamesh-prod gratiamesh-prod-postgres-0 -- du -sh /var/lib/postgresql/data
kubectl exec -n gratiamesh-prod gratiamesh-prod-seaweedfs-0 -- du -sh /data
```

### Almacenamiento (PVC)

| Volumen | PVC (greenfield) | Vacío | Tras `make seed` |
|---------|------------------|-------|------------------|
| PostgreSQL | 5 Gi | ~50–150 Mi | crece con embeddings |
| SeaweedFS | 10 Gi | ~10–50 Mi | crece con uploads (demo: varios Gi) |

**Disco nodo recomendado:** ≥20 Gi libres (PVC + imágenes + margen). Los PVC **no se reducen** in-place; `make prod-clean` + reinstalar para cambiar tamaño.

### Escalado

1. **Horizontal estático**: `api.replicas` / `worker.replicas` en `values-prod.yaml`.
2. **HPA CPU (api, K1)**: `api.autoscaling.enabled: true` activa un `HorizontalPodAutoscaler` con target CPU configurable (`targetCPUUtilizationPercentage`, por defecto 70%). Verificado en dev: 1 → 3 réplicas tras generar carga sintética con `dd if=/dev/urandom` dentro del pod. k3s trae `metrics-server` por defecto; no requiere instalación extra.
3. **KEDA (worker, K2)**: `worker.autoscaling.enabled: true` activa un `ScaledObject` (KEDA) que escala los workers en función de la profundidad de la cola `background_jobs`. Trigger: `SELECT COUNT(*) FROM gratia.background_jobs WHERE status IN ('pending','queued','running')` con `targetQueryValue: 2` (jobs por worker). **Requiere KEDA instalado** (ver `Instalación de KEDA` más abajo); sin KEDA el ScaledObject queda en `no matches for kind` y los workers no escalan, pero el chart sigue funcionando con `replicas` estáticos.
4. **Vertical**: subir `limits` de worker/bifrost antes de indexación masiva.
5. **Prod real**: Postgres y S3 externos.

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

1. PostgreSQL 17+ con `pgvector`, `pg_trgm`, `pgcrypto` y schema `gratia`.
2. Bifrost OSS (`maximhq/bifrost:v1.5.0`) accesible vía `BIFROST_BASE_URL`.
3. Imagen `gratiamesh-api:[VERSION]` con variables mínimas:

```bash
DATABASE_URL=postgres://user:pass@host:5432/gratia?sslmode=require&search_path=gratia,public
BIFROST_BASE_URL=http://bifrost:8080
TIKA_BASE_URL=http://tika:9998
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
