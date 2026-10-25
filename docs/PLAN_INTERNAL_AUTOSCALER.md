# PLAN_INTERNAL_AUTOSCALER.md — Autoscaler interno (api / worker / sandbox)

> **Estado:** **MVP cerrado** — fases **0–4 implementadas y verificadas** (2026-08-27) · fase 5 vertical **aplazada** (FinOps; fuera de MVP)  
> **Prioridad original:** sustituir dependencia de KEDA/HPA del cluster por un control loop de GratiaMesh — **cumplida** para escalado horizontal  
> **Complejidad global:** `L`–`XL` · **Riesgo:** medio (worker/sandbox) → alto (api + vertical)  
> **Superficie:** `internal/autoscaling/`, `internal/jobs/`, `internal/sandbox/operator/`, `app_settings`, UI Settings/Operate

### Estado de implementación

| Fase | Estado |
|------|--------|
| **0 · Fundamentos** | ✅ `Scale`/`GetReplicas`, `DecideWorker` + tests, mig `00055`, `autoscaling_events` |
| **1 · Worker** | ✅ signals cola+edad, `AutoscaleReconcileJob`, settings JSONB + UI kill-switch/dry-run, Helm SA/RBAC worker + `GRATIA_WORKER_DEPLOYMENT_NAME` |
| **2 · Sandbox** | ✅ agg `tool_invocations`, `DecideSandbox`, `ReconcileSandboxes`, `config.autoscaling`, scale-to-zero opt-in, UI Deploy + settings defaults, mig `00057` index |
| **3 · API** | ✅ middleware `HTTPLoadSampler` · flush `autoscaling_live_signals` · `DecideAPI`/`ReconcileAPI` · Settings API toggle · `GRATIA_API_DEPLOYMENT_NAME` · exclusión mutua documentada en DEPLOY |
| **4 · Hardening** | ✅ Operate `/admin/operate/autoscaling` · `GET /api/v1/admin/autoscaling/events` · Prometheus `gratiamesh_autoscaling_*` · purge events · runbook OPERATIONS |
| **5 · Vertical** | ⏸ aplazada | requests/limits + rollout — **fuera de MVP**; ver backlog FinOps |

### Verificación (cierre MVP · 2026-08-27)

| Capa | Qué | Cómo |
|------|-----|------|
| **Unit** | `DecideWorker` / `DecideSandbox` / `DecideAPI`, policy, HTTP load | `go test ./internal/autoscaling/ -run Decide` |
| **Integration** | dry-run reconcile worker / sandbox / API → `autoscaling_events` | `DATABASE_URL=… go test ./internal/autoscaling/` (3 tests `Reconcile*DryRun*`) |
| **Handlers / metrics** | DTO eventos admin, Prom counters + gauges 24h | `go test ./internal/handlers/ ./internal/metrics/ -run Autoscaling` |
| **E2E** | Operate UI eventos + rail | `e2e/console/operate-autoscaling.spec.ts`, `operate-overview.spec.ts` |
| **Smoke k3s-dev** | API events, `/metrics` gauges, Settings PATCH dry-run | manual / cluster dev (2026-08-26) |

Comando rápido (requiere Postgres `:5432`, p. ej. `make port-forward-postgres` en k3s-dev):

```bash
DATABASE_URL='postgres://gratiamesh:gratiamesh@localhost:5432/gratiamesh?sslmode=disable&search_path=gratia,public' \
  make test-v  # o: cd gratia-backend && go test ./internal/autoscaling/ ./internal/metrics/ ./internal/handlers/ -run Autoscaling
```

## 0. TL;DR

Autoscaler **en-proceso** (job recurrente + apply idempotente) que lee señales, calcula `desiredReplicas` y escala Deployments via client-go — **sin KEDA** y sin depender de CRDs del cluster para la lógica de decisión.

| Target | Señal primaria | Señales de apoyo |
|--------|----------------|------------------|
| **Worker** | profundidad + edad de `background_jobs` | CPU/RAM (solo refuerza scale-up) |
| **Sandbox** | invocaciones/min + latencia p95 (`tool_invocations`) | CPU/RAM % (`RuntimeStats`), error rate |
| **API** | latencia p95 + throughput / errores 5xx·429 | CPU/RAM % del Deployment |

**Decisión de producto (2026-08-26):** señales **ricas por target** (no solo CPU/RAM). CPU/RAM es apoyo y fallback cuando falten métricas de app; nunca la única señal del worker.

---

## 1. Motivación

Hoy el chart Helm ofrece:

| Componente | Mecanismo cluster | Fichero |
|------------|-------------------|---------|
| API | HPA CPU (`autoscaling/v2`) | `deploy/k3s-dev/helm/gratiamesh/templates/api-hpa.yaml` |
| Worker | KEDA ScaledObject + query PG | `…/templates/worker-keda.yaml` |
| Sandbox | Réplicas fijas en `sandboxes.config` | operator Deploy; KEDA planificado en `SANDBOX_PLAN` §6 / Fase 4 **no implementado** |

Problemas:

1. **KEDA** es un CRD + operador externo; clusters lite / on-prem / air-gapped no lo tienen.
2. **HPA** requiere metrics-server; la política vive en Helm, no en Settings de producto.
3. **Sandboxes** ya tienen `RuntimeStats` (CPU/RAM) y UI de load %, pero **no hay loop** que ajuste réplicas.
4. Producto OSS: el admin debería poder **activar/pausar/tunear** el scaler desde Settings, con auditoría.

Objetivo: un **reconciler Bifrost-style** (desired vs actual) sobre Deployments, configurable en `app_settings` + overrides por sandbox.

---

## 2. Matriz de señales (recomendada)

### 2.1 Por qué no solo CPU/RAM

| Escenario | Solo CPU/RAM | Con señales ricas |
|-----------|--------------|-------------------|
| Worker con cola grande y CPU baja | No escala | Escala por profundidad/edad de cola |
| API esperando Bifrost (I/O) | Parece idle | Escala por latencia p95 / backlog de requests |
| Sandbox en `fetch_post` (espera HTTP) | CPU baja | Escala por invocaciones/min + p95 latency |
| Scale-to-zero sandbox | Frágil | Idle = 0 invokes en ventana |
| Pico CPU corto sin tráfico | Oscila | Cooldown + señal de demanda real |

### 2.2 Política por target

```
worker:
  primary   = queue depth + age of oldest pending
  secondary = CPU/RAM (solo scale-up si queue > 0)
  formula   = clamp(ceil(queue / target_jobs_per_replica), min, max)

sandbox:
  primary   = invokes/min per replica + latency p95 (tool_invocations)
  secondary = CPU/RAM %, error_rate
  scale-to-zero = opt-in; idle_window sin invokes (default min=1)

api:
  primary   = latency p95 + request rate / in-flight (+ 5xx/429 rate)
  secondary = CPU/RAM %
  never scale-to-zero
```

### 2.3 Instrumentación mínima nueva

| Señal | ¿Existe hoy? | Qué falta |
|-------|--------------|-----------|
| Cola worker | Sí (`background_jobs`, Prometheus queue) | Query edad del pending más viejo |
| Sandbox CPU/RAM | Sí (`RuntimeStats`) | — |
| Tool invokes / latency | Sí (`tool_invocations`) | Agregados por sandbox/ventana (sqlc) |
| API latency / RPS / 5xx | Parcial (logs, health) | Contadores in-process o ventana rolling en middleware |

---

## 3. Arquitectura

```
                    ┌─────────────────────────┐
                    │  app_settings            │
                    │  (+ sandboxes.config)    │
                    └───────────┬─────────────┘
                                │
┌──────────────┐   schedule    │
│ API / Worker │──────────────►│  ScheduleAutoscaleEvery
│  (ticker)    │               ▼
└──────────────┘     Enqueue kind=autoscale_reconcile
                                │
                                ▼
                     ┌──────────────────────┐
                     │ jobs.Runner (worker) │
                     │ AutoscaleWorker      │
                     └──────────┬───────────┘
                                │
              ┌─────────────────┼─────────────────┐
              ▼                 ▼                 ▼
        signals.Worker    signals.API           signals.Sandbox
        (cola+edad)       (p95/RPS/5xx+CPU)     (invokes+p95+CPU)
              │                 │                 │
              └────────► decision.Decide ◄────────┘
                                │
                                ▼
                     operator.Scale(name, n)
                     + autoscaling_events (audit)
```

### 3.1 Paquetes nuevos

```
internal/autoscaling/
  policy.go          # structs + defaults + clamp
  signals.go         # interfaces Collector
  signals_worker.go  # queue depth + oldest pending age
  signals_api.go     # p95/RPS/5xx + RuntimeStats Deployment api
  signals_sandbox.go # tool_invocations agg + RuntimeStats
  decision.go        # pure: Signal + Policy → Desired
  apply.go           # Scale + write event
  enqueue.go         # EnqueueAutoscaleReconcile (at-most-one)

internal/jobs/
  worker_autoscale.go
  # ScheduleAutoscaleEvery en runner/bootstrap
```

### 3.2 Operator: API mínima nueva

Hoy: `Deploy` / `Stop` (scale 0) / `Restart` / `RuntimeStats`.  
Falta:

```go
Scale(ctx context.Context, k8sName string, replicas int32) error
```

- `Stop` = `Scale(..., 0)`.
- Cambios de réplica **no** deben pasar por `Deploy` (evita recreate + ConfigMap churn).
- Mismo client-go sirve para `*-api`, `*-worker` y MCP sandboxes (label/name target).

RBAC SA del API/operator: ya necesita `deployments` get/update para sandboxes; extender a Deployments de api/worker **solo si** el autoscaler corre con ese SA (doc en Helm).

### 3.3 Roles de pod

| `GRATIA_ROLE` | Scheduler (enqueue) | Apply (Scale) |
|---------------|---------------------|---------------|
| `api` | sí (ticker, como reconcile Bifrost) | no (salvo mode lite / flag) |
| `worker` | opcional | **sí** (job runner) |

Un solo job activo: `CountPending…ByKind` + fail extras (patrón `EnqueueReconcileBifrost`).

---

## 4. Señales concretas

### 4.1 Worker

```sql
SELECT COUNT(*) FROM gratia.background_jobs
WHERE status IN ('pending', 'running');

SELECT EXTRACT(EPOCH FROM (now() - MIN(scheduled_at)))
FROM gratia.background_jobs WHERE status = 'pending';
```

```
desired = clamp(ceil(queue / target_jobs_per_replica), min, max)
if oldest_pending_age_sec > age_threshold → desired = max(desired, current + 1)
if cpuPercent > scale_up_cpu AND queue > 0 → desired = max(desired, current + 1)
```

Defaults alineados con Helm KEDA: `target_jobs_per_replica=2`, `min=1`, `max=4|5`.

### 4.2 Sandbox

Por sandbox `running` con `autoscaling.enabled`:

```sql
-- ventana 1m / 5m, join tool → mcp_server → sandbox
SELECT count(*), percentile_cont(0.95) WITHIN GROUP (ORDER BY latency_ms),
       avg(CASE WHEN NOT ok THEN 1.0 ELSE 0.0 END)
FROM gratia.tool_invocations
WHERE mcp_server = $sandbox_mcp AND created_at > now() - interval '1 minute';
```

```
invokes_per_replica = invokes_per_min / max(ready_pods, 1)
scale up if invokes_per_replica > target OR p95 > latency_ms OR cpu/mem > umbral
scale down if ventana estable bajo umbrales
scale-to-zero opt-in: 0 invokes durante idle_window_sec (default min=1)
```

### 4.3 API

Necesita contadores rolling en el proceso API (middleware Chi o paquete `metrics`):

- requests/min, in-flight, p95 latency (grupos: chat / CRUD / health excl.), rate 5xx y 429
- + `RuntimeStats` del Deployment `…-api`

```
scale up if (p95 > target AND rps sostenido) OR cpu > umbral OR 5xx_rate > umbral
scale down solo con stabilization larga
never scale-to-zero
```

---

## 5. Configuración (Settings)

### 5.1 Global (`app_settings`)

Columnas o JSONB único `autoscaling_config` (preferido: **un JSONB** para no hinchar el flat schema):

```json
{
  "enabled": false,
  "dry_run": true,
  "poll_interval_sec": 30,
  "cooldown_sec": 120,
  "scale_down_stabilization_sec": 300,
  "scale_up_step": 1,
  "scale_down_step": 1,
  "worker": {
    "enabled": true,
    "min_replicas": 1,
    "max_replicas": 5,
    "target_jobs_per_replica": 2,
    "oldest_pending_age_sec": 120,
    "scale_up_cpu_percent": 80,
    "deployment_name": ""
  },
  "api": {
    "enabled": false,
    "min_replicas": 2,
    "max_replicas": 6,
    "target_p95_latency_ms": 800,
    "scale_up_5xx_rate": 0.02,
    "scale_up_cpu_percent": 70,
    "scale_down_cpu_percent": 30,
    "deployment_name": ""
  },
  "sandbox_defaults": {
    "enabled": false,
    "min_replicas": 1,
    "max_replicas": 3,
    "target_invocations_per_replica_per_min": 20,
    "target_p95_latency_ms": 2000,
    "scale_up_cpu_percent": 70,
    "scale_down_cpu_percent": 30,
    "idle_window_sec": 600
  }
}
```

`deployment_name` vacío → resolver por convención Helm (`{release}-api` / `{release}-worker`) + env `GRATIA_K8S_*`.

### 5.2 Override por sandbox (`sandboxes.config`)

```json
{
  "replicas": 1,
  "autoscaling": {
    "enabled": true,
    "min_replicas": 1,
    "max_replicas": 3,
    "target_invocations_per_replica_per_min": 20,
    "target_p95_latency_ms": 2000,
    "scale_up_cpu_percent": 70,
    "scale_down_cpu_percent": 25
  }
}
```

Si `autoscaling.enabled` y el loop aplica un scale, actualizar `config.replicas` al valor aplicado (desired state en DB = lo que el operator debe mantener en redeploy manual).

### 5.3 UI

- Settings → sección **Autoscaling**: kill-switch, dry-run, intervalos, bloques api/worker/defaults sandbox.
- Operate → eventos recientes (`autoscaling_events`).
- Sandbox deploy modal: checkbox autoscaling + min/max (opcional V1).

---

## 6. Auditoría

Migración Goose:

```sql
CREATE TABLE gratia.autoscaling_events (
    id              BIGSERIAL PRIMARY KEY,
    target_type     TEXT NOT NULL CHECK (target_type IN ('api','worker','sandbox')),
    target_id       UUID,          -- sandbox id; NULL para api/worker
    target_name     TEXT NOT NULL, -- k8s deployment name
    observed        JSONB NOT NULL DEFAULT '{}',
    previous_replicas INT,
    desired_replicas  INT NOT NULL,
    applied_replicas  INT,
    reason          TEXT NOT NULL,
    dry_run         BOOLEAN NOT NULL DEFAULT false,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ON gratia.autoscaling_events (created_at DESC);
CREATE INDEX ON gratia.autoscaling_events (target_type, target_name, created_at DESC);
```

Retention: reutilizar `job_retention_days` o campo propio; purge en ticker horario del runner.

---

## 7. Anti-flapping (obligatorio)

| Mecanismo | Default | Notas |
|-----------|---------|--------|
| Cooldown tras cualquier apply | 120 s | No scale up+down en ráfaga |
| Stabilization scale-down | 300 s | Todas las muestras en ventana bajo umbral |
| Step ±1 | 1 | Evitar saltos 1→max |
| Dry-run | true al activar feature | Solo escribe events |
| Kill-switch global | `enabled: false` | Default off en prod hasta smoke |
| Pause por kind | `jobcontrol` o flag en JSON | Ops |

Sin metrics-server: `MetricsAvailable=false` → **no** decidir scale por CPU; worker puede seguir por cola; api/sandbox skip con reason `metrics_unavailable`.

---

## 8. Relación con Helm HPA/KEDA

| Perfil | Recomendación |
|--------|---------------|
| `values-prod-ha.yaml` hoy | HPA + KEDA |
| Tras autoscaler interno estable | Documentar: **desactivar** `api.autoscaling` y `worker.autoscaling` del chart si `app_settings.autoscaling.enabled` — **nunca ambos activos** (conflicto de control) |
| Dev | Autoscaler off; réplicas fijas |

Doc cruzada: actualizar `docs/DEPLOY.md` §Escalado y `SANDBOX_PLAN` Fase 4 (“KEDA **o** autoscaler interno”).

---

## 9. Fases (con señales ricas)

| Fase | Alcance | Complejidad | ~LOC | Riesgo | Superficie | Verificación |
|------|---------|-------------|------|--------|------------|--------------|
| **0 · Fundamentos** | `Scale()` en operator; `decision.go` pure + tests; `autoscaling_events`; dry-run end-to-end sin apply real | `S` | ~150–250 | bajo | `sandbox/operator`, `autoscaling/`, mig | unit Decide + event insert |
| **1 · Worker** | Cola + edad pending; schedule/enqueue; settings JSONB; apply Scale worker; UI kill-switch/dry-run | `M` | ~350–500 | bajo | `jobs/`, `appsettings/`, Helm docs | backlog → replicas↑; vacía →↓ tras stabilization |
| **2 · Sandbox** | Agg `tool_invocations` por sandbox; CPU/RAM apoyo; `config.autoscaling`; scale-to-zero opt-in (idle invokes) | `L` | ~450–700 | medio | sqlc, handlers sandbox, UI v2 | invoke load →↑; idle window →0 si opt-in |
| **3 · API** | Middleware métricas p95/RPS/5xx; Scale api Deployment; exclusión mutua HPA | `L` | ~400–650 | medio–alto | middleware, metrics, docs DEPLOY | carga chat/synth →↑; HPA off documentado |
| **4 · Hardening** | Tuning umbrales, Operate events UI, métricas Prometheus del scaler, runbooks | `M` | ~200–350 | bajo | UI Operate, metrics | ✅ checklist ops + dry_run · `/admin/operate/autoscaling` · Prom counters |
| **5 · Vertical** | Ajuste requests/limits (rollout) | `XL` | ~800+ | **alto** | operator + policy | **fuera de MVP** |

**Orden:** `0 → 1 → 2 → 3 → 4`. La fase 5 solo con detonante FinOps fuerte.

### 9.1 Lectura de complejidad

| Escala | Significado en este plan |
|--------|--------------------------|
| `S` | Cambio localizado; pocos ficheros; tests unitarios bastan |
| `M` | Un módulo acotado (job + settings + un target); ~1 superficie clara |
| `L` | Varias capas: SQL/sqlc + signals + operator + UI/docs |
| `XL` | Schema + rollouts K8s + riesgo de regresión operativa alto |

**Por qué worker es `M` y sandbox/api son `L`:** worker reutiliza cola ya existente (casi drop-in de KEDA). Sandbox necesita agregados SQL + join MCP + overrides por config. API necesita **instrumentación nueva** de latencia/RPS (no existe hoy como señal lista).

### 9.2 Dependencias entre fases

```
0 (Scale + Decide + events)
 └── 1 Worker (primera utilidad real, sustituye KEDA)
      └── 2 Sandbox (reusa Scale + events + settings)
           └── 3 API (reusa loop; añade middleware métricas)
                └── 4 Hardening / UI Operate
```

Sin fase 0 no hay apply seguro. Sin fase 1 el producto no sustituye KEDA. Fase 3 puede retrasarse si api queda en HPA temporalmente.

---

## 10. Decisiones cerradas

| # | Decisión | Resolución |
|---|---------|------------|
| D1 | ¿Sustituir KEDA? | Sí; KEDA queda opcional Helm legacy |
| D2 | ¿Solo CPU/RAM? | **No.** Señales ricas por target (§2) |
| D3 | Worker | Cola + edad; CPU secundaria |
| D4 | Sandbox | Invokes/min + p95; CPU apoyo; min=1 default |
| D5 | API | p95 + RPS/5xx; CPU apoyo; nunca scale-to-zero |
| D6 | Vertical | Fuera de MVP (fase 5) |
| D7 | Config | JSONB `app_settings` + `sandboxes.config` |
| D8 | Apply | Worker job; scheduler enqueue en api |
| D9 | HPA + interno | Exclusión mutua documentada |

---

## 11. Referencias de código

| Pieza | Path |
|-------|------|
| Jobs runner + schedule | `gratia-backend/internal/jobs/runner.go` |
| Enqueue at-most-one | `gratia-backend/internal/jobs/reconcile_enqueue.go` |
| RuntimeStats CPU/RAM | `gratia-backend/internal/sandbox/operator/runtime.go` |
| Deploy / Stop | `gratia-backend/internal/sandbox/operator/k8s.go` |
| App settings | `gratia-backend/internal/appsettings/`, `handlers/app_settings.go` |
| Queue metrics | `gratia-backend/internal/metrics/prometheus_queue.go` |
| Tool invoke audit | `gratia.tool_invocations`, `internal/tools/mcp.go` |
| Helm HPA/KEDA | `deploy/k3s-dev/helm/gratiamesh/templates/api-hpa.yaml`, `worker-keda.yaml` |
| Plan sandbox cold-start | `docs/SANDBOX_PLAN.md` §6 |

---

## 12. Veredicto

Señales **por demanda real** (cola, invokes, latencia) + CPU/RAM como apoyo. Eso evita el falso idle I/O-bound y alinea worker con KEDA sin CRDs.

**MVP horizontal (fases 0–4): cerrado** — escalado worker/sandbox/api con auditoría, Settings, Operate UI, Prometheus y runbook. La fase 5 (vertical) queda **aplazada** hasta demanda FinOps explícita; no bloquea uso del autoscaler interno en producción con dry-run → apply.

Implementación: migraciones + tests pure/integration + smoke k3s-dev con `dry_run` antes de apply.
