# PgBouncer in GratiaMesh — Report and proposals (production K8s / Helm)

> **Status:** proposal (not implemented in the repo).  
> **Scope:** GratiaMesh v2 (Go + `pgxpool`), Bifrost OSS, shared PostgreSQL 17.  
> **Out of scope:** archived Python stack in `legacy/python-v1/`.

---

## 1. Executive summary

| Question | Answer |
|----------|--------|
| Does GratiaMesh use PgBouncer today? | **No.** Direct Postgres connection (`DATABASE_URL` → `gratia-db:5432`). |
| What pool is used? | **In application:** `pgxpool` (Go) + Bifrost pool (`max_open_conns: 20`). |
| Needed in dev / 1 replica? | **No** in typical practice. |
| Needed in prod K8s with HPA? | **Recommended** when `replicas × MaxConns` + Bifrost approaches Postgres `max_connections`. |
| Minimal alternative without PgBouncer | Set `MaxConns`/`MinConns` in `internal/db/connect.go` and in Helm values per replica. |

**Recommendation:** adopt PgBouncer as a **shared data-chart service** (not a Gratia sidecar per pod), **`session`** mode, and cap `pgxpool` per replica. Reserve `transaction` only after load tests with pgvector and long jobs.

**Session-scoped clients outside `pgxpool`:** job `LISTEN` and knowledge reindex advisory locks use dedicated `pgx.Conn` sessions (see `docs/OPERATIONS.md` §DB pool). They still need session affinity through any pooler.

---

## 2. Current state

### 2.1 PostgreSQL clients

| Client | Pool | Typical connections |
|--------|------|---------------------|
| **gratiamesh api** (×N) | `pgxpool` per process; `GRATIA_DB_POOL_MAX_CONNS` (default `NumCPU×4`) | See `docs/OPERATIONS.md` §DB pool |
| **gratiamesh worker** (×M) | Same `pgxpool` + **1** dedicated `pgx.Conn` for `LISTEN` (outside pool) | +1 PG backend per worker always |
| **reindex knowledge** | **1** dedicated `pgx.Conn` for advisory lock + embed duration | +1 PG backend per concurrent reindex (usually 0–1) |
| **bifrost** | `max_open_conns: 20` in the Bifrost config (Helm templates/bifrost-configmap.yaml, Compose bifrost_config) | Up to 20 per Bifrost instance |
| **Goose** (migrations on startup) | One-off connection | 1 per startup of each migrating pod |
| **background_jobs** | Shares worker process `pgxpool` (claim `SKIP LOCKED`) | Not River |

Pool knobs: `gratia-backend/internal/db/connect.go` (`GRATIA_DB_POOL_*`). LISTEN/advisory: outside pool since **0.8.5**.

### 2.2 Deployment

- **Dev:** `docker-compose.yml` — Postgres on `:5432`, no pooler.
- **Prod K8s:** no Helm chart in this repository; expected pattern is own chart or subchart in `sofia-helm` (or other platform chart) with `gratiamesh` Deployment, `DATABASE_URL` Secret, and optionally separate Bifrost Deployment.

`docs/DEPLOY.md` already mentions HA with multiple instances behind a load balancer; **does not** document PgBouncer.

---

## 3. Problem PgBouncer solves

On K8s, each api/worker replica opens its own `pgxpool` (limits via `GRATIA_DB_POOL_*`). There are also backends **outside the pool**:

```
connections ≈ (api_replicas + worker_replicas) × MaxConns_pgx
           + worker_replicas × 1              # dedicated LISTEN
           + concurrent_reindexes × 1         # dedicated advisory lock
           + bifrost_replicas × max_open_conns
           + admin / migrations / margin
```

Conservative example (pod `limits.cpu: 2` → default MaxConns = 8; 1 worker, 0 reindex):

| API replicas | MaxConns/pod | Worker (+LISTEN) | Bifrost (×1, 20) | Indicative total |
|--------------|--------------|------------------|------------------|------------------|
| 1 | 8 | 8+1 | 20 | ~37 |
| 3 | 8 | 8+1 | 20 | ~53 |
| 5 | 8 | 8+1 | 20 | ~69 |
| 10 | 8 | 8+1 | 20 | ~109 → risk with `max_connections=100` |
| 10 | 16 (CPU 4) | 16+1 | 20 | **~197** |

PgBouncer **multiplexes** many client connections (pods) onto **few** real server connections to Postgres.

---

## 4. Architecture options (K8s)

### Option A — PgBouncer as Deployment + Service (recommended)

```
┌─────────────┐     ┌─────────────┐
│ gratiamesh  │     │  bifrost    │
│  Pod × N    │     │  Pod × M    │
└──────┬──────┘     └──────┬──────┘
       │                   │
       └─────────┬─────────┘
                 ▼
        ┌────────────────┐
        │ Service        │
        │ pgbouncer:6432 │
        └────────┬───────┘
                 ▼
        ┌────────────────┐
        │ PostgreSQL     │
        │ (RDS / CNPG /  │
        │  StatefulSet)  │
        └────────────────┘
```

**Pros:** single tuning point; no multiplied sidecars; easy to observe and scale.  
**Cons:** single point of failure → at least 2 PgBouncer replicas + Service, or managed PgBouncer (RDS Proxy, Cloud SQL Auth proxy, etc.).

### Option B — PgBouncer sidecar in each Gratia pod

**Not recommended** for GratiaMesh: does not reduce server connections (each sidecar opens a pool to PG), adds complexity and RAM per pod.

### Option C — No PgBouncer; only `pgxpool` + Postgres tuning

Valid if the §3 budget (pool + LISTEN + reindex + Bifrost) is **always** &lt; 70–80% of `max_connections`.

Tuning already implemented (`GRATIA_DB_POOL_*` in `internal/db/connect.go`; see `docs/OPERATIONS.md` §DB pool). Set values per Deployment in Helm/Compose; no need for differently named knobs.

Helm: different `GRATIA_DB_POOL_MAX_CONNS` per environment/role; HPA max replicas capped by §3 formula.

---

## 5. Helm proposals (values and resources)

> Illustrative names; adapt to the real chart (`gratiamesh`, `gratia-data`, etc.).

### 5.1 Subchart or `pgbouncer` dependency

```yaml
# values.yaml (fragmento propuesto)
pgbouncer:
  enabled: true
  replicaCount: 2
  image:
    repository: edoburu/pgbouncer  # o bitnami/pgbouncer — pin digest en prod
    tag: "1.22.0"
  service:
    port: 6432
  poolMode: session          # see §6
  defaultPoolSize: 25        # server-side connections per (db,user)
  maxClientConn: 500
  maxDbConnections: 80       # global cap toward Postgres
  authType: scram-sha-256
  # Secret con userlist o auth_query contra PG
```

### 5.2 GratiaMesh — `DATABASE_URL` via PgBouncer

```yaml
gratiamesh:
  replicaCount: 3
  env:
    GRATIA_DB_POOL_MAX_CONNS: "10"
    GRATIA_DB_POOL_MIN_CONNS: "2"
  database:
    # Antes: gratia-postgres:5432
    host: gratia-pgbouncer
    port: 6432
    name: gratia
    user: gratia
    sslmode: require
    searchPath: "gratia,public"
  # Secret montado como DATABASE_URL completo, ej.:
  # postgres://gratia:***@gratia-pgbouncer:6432/gratia?sslmode=require&search_path=gratia,public
```

### 5.3 Bifrost — same front door

In the Bifrost config (Helm ConfigMap templates/bifrost-configmap.yaml or Compose config bifrost_config):

```json
"config_store": {
  "config": {
    "host": "gratia-pgbouncer",
    "port": "6432",
    "max_open_conns": 10,
    "max_idle_conns": 5
  }
}
```

Lower `max_open_conns` from 20 → 10 if everything goes through the same PgBouncer.

### 5.4 NetworkPolicy (opcional)

- Pods `gratiamesh` y `bifrost` → egress solo a `gratia-pgbouncer:6432`.
- Pods `pgbouncer` → egress solo a Postgres `:5432`.
- Postgres **not** exposed to application pods except via PgBouncer.

### 5.5 HPA and connection limits

Document in the chart:

```text
maxReplicas ≤ floor((max_db_connections - conns_bifrost - workers - reserva) / GRATIA_DB_POOL_MAX_CONNS)
# workers ≈ worker_replicas × (MaxConns + 1 LISTEN); reserve includes margin + occasional reindex
```

Example: Postgres `max_connections=100`, reserve 15, Bifrost 10, 1 worker (MaxConns 10 + LISTEN) → `GRATIA_DB_POOL_MAX_CONNS=10` → max ~6 API replicas from PG alone (PgBouncer eases the **server-side** bottleneck with `default_pool_size`).

---

## 6. Pool mode and GratiaMesh compatibility

| PgBouncer mode | Multiplexing | Risk with pgx + pgvector |
|----------------|--------------|--------------------------|
| **session** | Per client session | **Low** — prepared statements and `AfterConnect` (`vector` OID registration) per connection |
| **transaction** | Per transaction | **Medium/high** — may break prepared statements; try `default_query_exec_mode=simple_protocol` in pgx if used |
| **statement** | Very aggressive | **Not recommended** for this app |

**Proposal:** initial production with **`pool_mode = session`**. Revisit `transaction` only if metrics show server-side connection saturation and regression tests pass (chat SSE, RAG, reindex, migrations).

Specific considerations:

1. **`AfterConnect` + pgvector** — each backend connection must register the codec; in `session` mode the mapping lasts for the client↔server session lifetime.
2. **`search_path=gratia,public`** — keep in `DATABASE_URL` (already required in `DEPLOY.md`).
3. **Long queries** (Tika ingest, bulk embeddings) — hold a server slot while running; PgBouncer does not shorten duration.
4. **LISTEN/NOTIFY + advisory locks** — **in use** (job wake `LISTEN gratia_background_jobs`; reindex `pg_advisory_lock` on dedicated conn). Require **`session` mode**. `transaction` mode would break both.

---

## 7. PgBouncer configuration (reference)

`pgbouncer.ini` (orientation fragment):

```ini
[databases]
gratia = host=gratia-postgres port=5432 dbname=gratia

[pgbouncer]
listen_addr = 0.0.0.0
listen_port = 6432
auth_type = scram-sha-256
auth_file = /etc/pgbouncer/userlist.txt
pool_mode = session
default_pool_size = 25
max_client_conn = 500
max_db_connections = 80
server_reset_query = DISCARD ALL
ignore_startup_parameters = extra_float_digits
```

Dedicated users (proposal):

- `gratia_app` — apps (Gratia + Bifrost), permissions on schema `gratia`.
- `gratia_admin` — Goose migrations (optional: **bypass** PgBouncer, direct Postgres connection only from migration Job).

**Good practice:** Goose migrations from a **Kubernetes Job** with `DATABASE_URL` pointing at the **Postgres primary**, not PgBouncer (`pool_mode` and DDL do not mix well in some setups).

---

## 8. Phased adoption plan

| Phase | Action | Success criterion |
|-------|--------|-------------------|
| **0 — Baseline** | Metrics: `pg_stat_activity`, connections by `application_name`, alert if &gt; 80% `max_connections` | Dashboard or documented runbook query |
| **1 — Tuning without pooler** | `GRATIA_DB_POOL_MAX_CONNS` per role (api/worker) + Helm values; lower Bifrost `max_open_conns` | Stable nominal load; bounded connections |
| **2 — PgBouncer in staging** | Deploy PgBouncer; apps point to `:6432`; `pool_mode=session` | E2E + `make test` + smoke chat/RAG/reindex |
| **3 — Prod** | Cutover `DATABASE_URL`; migration Job direct to PG | No `too many connections`; stable p95 latency |
| **4 — Optimization** | Evaluate `transaction` + pgvector tests; HPA per §5.5 | Only if phase 3 insufficient and tests green |

---

## 9. Observability and operations

- **PgBouncer:** `SHOW POOLS;`, `SHOW STATS;`, `SHOW CLIENTS;` (admin console or Prometheus exporter if added).
- **Postgres:** `numbackends`, `max_connections`, waits en `pg_locks`.
- **Gratia:** `gratia_http_*` + `gratia_dbpool_*` (`internal/metrics/dbpool.go`: acquired/idle/empty_acquire/acquire_seconds).
- **Alertas:** conexiones PG &gt; 85%; `gratia_dbpool_empty_acquire_total` / acquired≈max; PgBouncer `cl_waiting` &gt; 0 sostenido; errores `53300` (too_many_connections).

Runbook pool: `docs/OPERATIONS.md` §DB pool. Rollback PgBouncer: volver `DATABASE_URL` al primario Postgres.

---

## 10. Risks and mitigations

| Risk | Mitigation |
|------|------------|
| PgBouncer waiting-client saturation | Raise `default_pool_size` or lower replicas / `MaxConns` |
| DDL/migrations via pooler | Goose Job direct to Postgres |
| Extra latency (hop) | Measure p95; same AZ is usually &lt; 1 ms |
| Misaligned auth / SCRAM | `userlist` or `auth_query` tested in staging |
| PgBouncer single point of failure | ≥2 replicas + PDB; or managed service |

---

## 11. Recommended decision

| Environment | Action |
|-------------|--------|
| **Dev / compose** | Do not deploy PgBouncer; optional `docker-compose.pgbouncer.yml` profile for QA only |
| **Prod K8s, 1–2 replicas, low traffic** | Phase 1 (`pgxpool` tuning) may suffice |
| **Prod K8s, HPA ≥ 3, active worker + jobs** | Phase 2–3 PgBouncer **`session`** + direct migrations |
| **Managed PG with included proxy** (RDS Proxy, etc.) | Evaluate provider proxy before operating own PgBouncer |

---

## 12. In-repo implementation tasks (backlog)

- [x] Variables `GRATIA_DB_POOL_*` + lifetimes en `internal/db/connect.go`
- [x] Metrics `gratia_dbpool_*` (`internal/metrics/dbpool.go`)
- [x] LISTEN + reindex advisory lock fuera de `pgxpool` (0.8.5); runbook en `OPERATIONS.md` §DB pool
- [ ] Document HPA formula in Helm chart (repo chart or `docs/DEPLOY.md`)
- [ ] PgBouncer manifests / subchart (`k8s/` or `helm/gratia-data/`) — **does not exist yet**
- [ ] Job `gratia-migrate` con URL directa al primario
- [ ] Actualizar el ConfigMap de Bifrost y `.env.example` con host pooler
- [ ] Optional integration test: compose profile with PgBouncer
- [ ] Alerta Prometheus `too many connections` / `empty_acquire` en chart observability

---

## 13. Referencias internas

- `gratia-backend/internal/db/connect.go` — pool pgx (`GRATIA_DB_POOL_*`)
- `gratia-backend/internal/jobs/runner.go` — LISTEN dedicado
- `gratia-backend/internal/knowledgesvc/reindex_lock.go` — advisory lock dedicado
- `docs/OPERATIONS.md` — §DB pool
- deploy/k3s-dev/helm/gratiamesh/templates/bifrost-configmap.yaml — `max_open_conns`
- `docs/DEPLOY.md` — `DATABASE_URL`, HA

---

*PgBouncer architecture proposal. Pool tuning + dedicated LISTEN/reindex sessions already in code (0.8.5); rest of backlog §12 still pending deploy.*
