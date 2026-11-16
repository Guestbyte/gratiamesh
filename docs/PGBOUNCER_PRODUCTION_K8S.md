# PgBouncer en GratiaMesh — Informe y propuestas (producción K8s / Helm)

> **Estado:** propuesta (no implementado en el repo).  
> **Ámbito:** GratiaMesh v2 (Go + `pgxpool`), Bifrost OSS, PostgreSQL 17 compartido.  
> **Fuera de alcance:** stack Python archivada en `legacy/python-v1/`.

---

## 1. Resumen ejecutivo

| Pregunta | Respuesta |
|----------|-----------|
| ¿Usa GratiaMesh PgBouncer hoy? | **No.** Conexión directa a Postgres (`DATABASE_URL` → `gratia-db:5432`). |
| ¿Qué pool usa? | **En aplicación:** `pgxpool` (Go) + pool de Bifrost (`max_open_conns: 20`). |
| ¿Hace falta en dev / 1 réplica? | **No** en la práctica habitual. |
| ¿Hace falta en prod K8s con HPA? | **Recomendable** cuando `réplicas × MaxConns` + Bifrost se acerque a `max_connections` de Postgres. |
| Alternativa mínima sin PgBouncer | Fijar `MaxConns`/`MinConns` en `internal/db/connect.go` y en values Helm por réplica. |

**Recomendación:** adoptar PgBouncer como **servicio compartido del chart de datos** (no sidecar por pod de Gratia), modo **`session`**, y acotar `pgxpool` por réplica. Reservar `transaction` solo tras pruebas de carga con pgvector y jobs largos.

**Session-scoped clients outside `pgxpool`:** job `LISTEN` and knowledge reindex advisory locks use dedicated `pgx.Conn` sessions (see `docs/OPERATIONS.md` §DB pool). They still need session affinity through any pooler.

---

## 2. Situación actual

### 2.1 Clientes de PostgreSQL

| Cliente | Pool | Conexiones típicas |
|---------|------|--------------------|
| **gratiamesh api** (×N) | `pgxpool` por proceso; `GRATIA_DB_POOL_MAX_CONNS` (default `NumCPU×4`) | Ver `docs/OPERATIONS.md` §DB pool |
| **gratiamesh worker** (×M) | Mismo `pgxpool` + **1** `pgx.Conn` dedicada `LISTEN` (fuera del pool) | +1 backend PG por worker siempre |
| **reindex knowledge** | **1** `pgx.Conn` dedicada mientras dura advisory lock + embed | +1 backend PG por reindex concurrente (suele ser 0–1) |
| **bifrost** | `max_open_conns: 20` en `bifrost_config.json` | Hasta 20 por instancia Bifrost |
| **Goose** (migraciones al arranque) | Conexión puntual | 1 por arranque de cada pod que migre |
| **background_jobs** | Comparte el `pgxpool` del proceso worker (claim `SKIP LOCKED`) | No es River |

Pool knobs: `gratia-backend/internal/db/connect.go` (`GRATIA_DB_POOL_*`). LISTEN/advisory: fuera del pool desde **0.8.5**.

### 2.2 Despliegue

- **Dev:** `docker-compose.yml` — Postgres expuesto en `:5432`, sin pooler.
- **Prod K8s:** no hay chart Helm en este repositorio; el patrón esperado es chart propio o subchart en `sofia-helm` (u otro chart de plataforma) con Deployment `gratiamesh`, Secret `DATABASE_URL`, y opcionalmente Bifrost como Deployment separado.

`docs/DEPLOY.md` ya menciona HA con múltiples instancias detrás de un load balancer; **no** documenta PgBouncer.

---

## 3. Problema que resuelve PgBouncer

En K8s, cada réplica api/worker abre su propio `pgxpool` (límites vía `GRATIA_DB_POOL_*`). Además hay backends **fuera del pool**:

```
conexiones ≈ (api_replicas + worker_replicas) × MaxConns_pgx
           + worker_replicas × 1              # LISTEN dedicado
           + concurrent_reindexes × 1         # advisory lock dedicado
           + bifrost_replicas × max_open_conns
           + admin / migrations / margen
```

Ejemplo conservador (pod `limits.cpu: 2` → default MaxConns = 8; 1 worker, 0 reindex):

| Réplicas api | MaxConns/pod | Worker (+LISTEN) | Bifrost (×1, 20) | Total orientativo |
|--------------|--------------|------------------|------------------|-------------------|
| 1 | 8 | 8+1 | 20 | ~37 |
| 3 | 8 | 8+1 | 20 | ~53 |
| 5 | 8 | 8+1 | 20 | ~69 |
| 10 | 8 | 8+1 | 20 | ~109 → riesgo con `max_connections=100` |
| 10 | 16 (CPU 4) | 16+1 | 20 | **~197** |

PgBouncer **multiplexa** muchas conexiones de cliente (pods) sobre **pocas** conexiones reales al servidor Postgres.

---

## 4. Opciones de arquitectura (K8s)

### Opción A — PgBouncer como Deployment + Service (recomendada)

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

**Ventajas:** un solo lugar para tuning; no multiplica sidecars; fácil de observar y escalar.  
**Inconvenientes:** punto único de fallo → al menos 2 réplicas de PgBouncer + Service, o PgBouncer gestionado (RDS Proxy, Cloud SQL Auth proxy, etc.).

### Opción B — Sidecar PgBouncer en cada pod Gratia

**No recomendada** para GratiaMesh: no reduce conexiones al servidor (cada sidecar abre pool al PG), añade complejidad y RAM por pod.

### Opción C — Sin PgBouncer; solo tuning `pgxpool` + Postgres

Válida si el presupuesto de §3 (pool + LISTEN + reindex + Bifrost) **siempre** &lt; 70–80% de `max_connections`.

Tuning ya implementado (`GRATIA_DB_POOL_*` en `internal/db/connect.go`; ver `docs/OPERATIONS.md` §DB pool). Fijar valores por Deployment en Helm/Compose; no hace falta otro knobs con nombres distintos.

Helm: `GRATIA_DB_POOL_MAX_CONNS` distinto por entorno/rol; HPA max replicas acotado por fórmula de la §3.

---

## 5. Propuestas Helm (valores y recursos)

> Nombres ilustrativos; adaptar al chart real (`gratiamesh`, `gratia-data`, etc.).

### 5.1 Subchart o dependencia `pgbouncer`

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
  poolMode: session          # ver §6
  defaultPoolSize: 25        # conexiones server-side por (db,user)
  maxClientConn: 500
  maxDbConnections: 80       # techo global hacia Postgres
  authType: scram-sha-256
  # Secret con userlist o auth_query contra PG
```

### 5.2 GratiaMesh — `DATABASE_URL` vía PgBouncer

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

### 5.3 Bifrost — mismo front door

En `bifrost_config.json` (ConfigMap o init que genera el fichero):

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

Bajar `max_open_conns` de 20 → 10 si todo pasa por el mismo PgBouncer.

### 5.4 NetworkPolicy (opcional)

- Pods `gratiamesh` y `bifrost` → egress solo a `gratia-pgbouncer:6432`.
- Pods `pgbouncer` → egress solo a Postgres `:5432`.
- Postgres **no** expuesto a pods de aplicación salvo vía PgBouncer.

### 5.5 HPA y límites de conexión

Documentar en el chart:

```text
maxReplicas ≤ floor((max_db_connections - conns_bifrost - workers - reserva) / GRATIA_DB_POOL_MAX_CONNS)
# workers ≈ worker_replicas × (MaxConns + 1 LISTEN); reserva incluye margen + reindex ocasional
```

Ejemplo: Postgres `max_connections=100`, reserva 15, Bifrost 10, 1 worker (MaxConns 10 + LISTEN) → `GRATIA_DB_POOL_MAX_CONNS=10` → máx. ~6 réplicas api solo por PG (PgBouncer relaja el cuello **server-side** con `default_pool_size`).

---

## 6. Modo de pool y compatibilidad con GratiaMesh

| Modo PgBouncer | Multiplexado | Riesgo con pgx + pgvector |
|----------------|--------------|---------------------------|
| **session** | Por sesión de cliente | **Bajo** — prepared statements y `AfterConnect` (registro OID `vector`) por conexión |
| **transaction** | Por transacción | **Medio/alto** — puede romper prepared statements; probar con `default_query_exec_mode=simple_protocol` en pgx si se usa |
| **statement** | Muy agresivo | **No recomendado** para esta app |

**Propuesta:** producción inicial con **`pool_mode = session`**. Reevaluar `transaction` solo si métricas muestran saturación de conexiones server-side y las pruebas de regresión (chat SSE, RAG, reindex, migraciones) pasan.

Consideraciones específicas:

1. **`AfterConnect` + pgvector** — requiere que cada conexión de backend registre el codec; en `session` mode el mapping se mantiene en la vida de la sesión cliente↔server.
2. **`search_path=gratia,public`** — mantener en `DATABASE_URL` (ya es obligatorio en `DEPLOY.md`).
3. **Queries largas** (Tika ingest, embeddings bulk) — ocupan un slot server mientras corren; PgBouncer no acorta su duración.
4. **LISTEN/NOTIFY + advisory locks** — **en uso** (job wake `LISTEN gratia_background_jobs`; reindex `pg_advisory_lock` en conn dedicada). Obligan **`session` mode**. `transaction` mode rompería ambos.

---

## 7. Configuración PgBouncer (referencia)

`pgbouncer.ini` (fragmento orientativo):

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

Usuario dedicado (propuesta):

- `gratia_app` — apps (Gratia + Bifrost), permisos en schema `gratia`.
- `gratia_admin` — migraciones Goose (opcional: **bypass** PgBouncer, conexión directa a Postgres solo desde Job de migración).

**Buena práctica:** migraciones Goose desde un **Kubernetes Job** con `DATABASE_URL` apuntando al **primario Postgres**, no a PgBouncer (`pool_mode` y DDL no mezclan bien en algunos setups).

---

## 8. Plan de adopción por fases

| Fase | Acción | Criterio de éxito |
|------|--------|-------------------|
| **0 — Baseline** | Métricas: `pg_stat_activity`, conexiones por `application_name`, alerta si &gt; 80% `max_connections` | Dashboard o query documentada en runbook |
| **1 — Tuning sin pooler** | `GRATIA_DB_POOL_MAX_CONNS` por rol (api/worker) + values Helm; bajar Bifrost `max_open_conns` | Carga nominal estable; conexiones acotadas |
| **2 — PgBouncer en staging** | Deploy PgBouncer; apps apuntan a `:6432`; `pool_mode=session` | E2E + `make test` + smoke chat/RAG/reindex |
| **3 — Prod** | Cutover `DATABASE_URL`; Job migraciones directo a PG | Sin `too many connections`; latencia p95 estable |
| **4 — Optimización** | Evaluar `transaction` + pruebas pgvector; HPA según §5.5 | Solo si fase 3 insuficiente y tests verdes |

---

## 9. Observabilidad y operación

- **PgBouncer:** `SHOW POOLS;`, `SHOW STATS;`, `SHOW CLIENTS;` (admin console o exporter Prometheus si se añade).
- **Postgres:** `numbackends`, `max_connections`, waits en `pg_locks`.
- **Gratia:** `gratia_http_*` + `gratia_dbpool_*` (`internal/metrics/dbpool.go`: acquired/idle/empty_acquire/acquire_seconds).
- **Alertas:** conexiones PG &gt; 85%; `gratia_dbpool_empty_acquire_total` / acquired≈max; PgBouncer `cl_waiting` &gt; 0 sostenido; errores `53300` (too_many_connections).

Runbook pool: `docs/OPERATIONS.md` §DB pool. Rollback PgBouncer: volver `DATABASE_URL` al primario Postgres.

---

## 10. Riesgos y mitigaciones

| Riesgo | Mitigación |
|--------|------------|
| Saturación de waiting clients en PgBouncer | Subir `default_pool_size` o bajar réplicas / `MaxConns` |
| DDL/migraciones vía pooler | Job Goose directo a Postgres |
| Latencia extra (hop) | Medir p95; en misma AZ suele ser &lt; 1 ms |
| Auth / SCRAM desalineado | `userlist` o `auth_query` probado en staging |
| Single point of failure PgBouncer | ≥2 réplicas + PDB; o servicio gestionado |

---

## 11. Decisión recomendada

| Entorno | Acción |
|---------|--------|
| **Dev / compose** | No desplegar PgBouncer; opcional documentar perfil `docker-compose.pgbouncer.yml` solo para QA |
| **Prod K8s, 1–2 réplicas, tráfico bajo** | Fase 1 (tuning `pgxpool`) puede bastar |
| **Prod K8s, HPA ≥ 3, worker + jobs activos** | Fase 2–3 PgBouncer **`session`** + migraciones directas |
| **Managed PG con proxy incluido** (RDS Proxy, etc.) | Evaluar proxy del proveedor antes de operar PgBouncer propio |

---

## 12. Tareas de implementación en el repo (backlog)

- [x] Variables `GRATIA_DB_POOL_*` + lifetimes en `internal/db/connect.go`
- [x] Métricas `gratia_dbpool_*` (`internal/metrics/dbpool.go`)
- [x] LISTEN + reindex advisory lock fuera de `pgxpool` (0.8.5); runbook en `OPERATIONS.md` §DB pool
- [ ] Documentar fórmula HPA en chart Helm (repo chart o `docs/DEPLOY.md`)
- [ ] Manifests / subchart PgBouncer (`k8s/` o `helm/gratia-data/`) — **no existe aún**
- [ ] Job `gratia-migrate` con URL directa al primario
- [ ] Actualizar `bifrost_config.json` ejemplo y `.env.example` con host pooler
- [ ] Prueba de integración opcional: compose profile con PgBouncer
- [ ] Alerta Prometheus `too many connections` / `empty_acquire` en chart observability

---

## 13. Referencias internas

- `gratia-backend/internal/db/connect.go` — pool pgx (`GRATIA_DB_POOL_*`)
- `gratia-backend/internal/jobs/runner.go` — LISTEN dedicado
- `gratia-backend/internal/knowledgesvc/reindex_lock.go` — advisory lock dedicado
- `docs/OPERATIONS.md` — §DB pool
- `bifrost_config.json` — `max_open_conns`
- `docs/DEPLOY.md` — `DATABASE_URL`, HA

---

*Propuesta de arquitectura PgBouncer. Pool tuning + sesiones dedicadas LISTEN/reindex ya en código (0.8.5); el resto del backlog §12 sigue pendiente de deploy.*
