# PLAN_POSTGRES_18.md — Upgrade a PostgreSQL 18 + adopción de features

> **Estado:** **fases A–C ✅** (2026-09-08) — pin `0.8.6-pg18`, mount `/var/lib/postgresql`, `io_method=worker`, defaults `uuidv7()` en tablas append-heavy. Fase D = planes tsvector/HNSW aparte.  
> **Decisión:** 2026-09-08 — alinear el datastore único con **PostgreSQL 18** (imagen `pgvector/pgvector:0.8.6-pg18`, pin exacto).  
> **No es:** migrar vectores fuera de PG, introducir Redis/Qdrant, ni reescribir el schema de Bifrost.

**Refs:** [`DEPLOY.md`](DEPLOY.md) · [`PLAN_BARE_METAL_DEPLOY.md`](PLAN_BARE_METAL_DEPLOY.md) · [`PLAN_TSVECTOR_RRF.md`](PLAN_TSVECTOR_RRF.md) · [`PGBOUNCER_PRODUCTION_K8S.md`](PGBOUNCER_PRODUCTION_K8S.md) · [`OPERATIONS.md`](OPERATIONS.md) · Helm `deploy/k3s-dev/helm/gratiamesh/values.yaml`

---

## TL;DR

| Hoy (runtime) | Docs | Target |
|---------------|------|--------|
| `pgvector/pgvector:**0.8.6-pg18**` (PG **18.6**) | PostgreSQL **18** | ✅ alineado (fase A) |

- App Go + Goose + `pgx` + Bifrost (≥16) **ya son compatibles** con 18.
- El upgrade es **ops + docs**; no requiere refactor de schema.
- Feature de producto a adoptar después: **`uuidv7()`** en tablas append-heavy.
- Free lunch de 18: **async I/O**, **skip scan**, GIN parallel build, stats en `pg_upgrade`.
- Gap **paralelo** (no es PG18): índice **HNSW** real en embeddings (knobs en `app_settings` sin índice).

```text
Fase A — bump + smoke          → imagen pin, wipe/dev o dump/restore, docs
Fase B — AIO + medición        → io_method, EXPLAIN, vacuum/jobs/hybrid
Fase C — uuidv7 (opcional)     → defaults SQL + Go NewV7 en hot paths
Fase D — producto RAG (otro)   → tsvector RRF (STORED) + HNSW (pgvector)
```

| | |
|---|---|
| Complejidad | `S` (fase A) · `M` (fase C uuidv7) |
| ~LOC | ~50–150 config/docs (A) · ~200–500 migración+Go (C) |
| Riesgo | **bajo** greenfield/wipe · **medio** si hay datos a conservar (major upgrade) |
| Superficie | Helm values, Grafana `postgresVersion`, docs, (C) migrations + `uuid.New` call sites |
| Verificación | migraciones Goose, claim jobs, hybrid search, Bifrost health, `make test` con port-forward |

---

## 1. Motivación

GratiaMesh trata PostgreSQL como **único datastore** (CRUD + pgvector + `pg_trgm` + cola `background_jobs` + DLQ + ConfigStore Bifrost + vistas Grafana). Eso encaja con PG 18 como plataforma de propósito general (cola, FTS, documentos, cache-of-last-resort) hasta que alguna carga **genuinamente** lo desborde.

Hoy hay **drift**:

1. Documentación y `STATUS`/`AGENTS` hablan de **17**.
2. El chart despliega **`pg16`**.
3. Grafana datasource hardcodea `postgresVersion: 1700`.

Subir a **18** corrige el drift, aprovecha AIO/skip-scan en el workload real, y deja el path bare (`PLAN_BARE_METAL_DEPLOY`) con una baseline moderna.

---

## 2. Baseline técnico (2026-09-08)

### 2.1 Imagen y extensiones

| Pieza | Valor |
|-------|--------|
| Chart | `deploy/k3s-dev/helm/gratiamesh/values.yaml` → `postgres.image.tag: "0.8.6-pg18"` |
| STS vivo | tras fase A: `pgvector/pgvector:0.8.6-pg18` |
| Init | `templates/postgres.yaml` ConfigMap: `vector`, `pg_trgm`, `pg_stat_statements`, `pgcrypto` + schemas `gratia`, `bifrost` |
| Migración | `gratia-backend/migrations/00001_init.sql` (mismas extensiones) |
| Cliente | `pgx/v5` + `AfterConnect` codec pgvector (`internal/db/connect.go`) |
| Bifrost | ConfigStore en el mismo PG; requisito upstream **≥ 16** |

### 2.2 Patrones SQL relevantes

| Patrón | Dónde | Nota vs PG18 |
|--------|-------|--------------|
| `FOR UPDATE SKIP LOCKED` | `queries/background_jobs.sql` | Sin cambio |
| PK `BIGSERIAL` en jobs | `00004_…` / cola | Ya monotonic; **no** uuidv7 |
| PK `gen_random_uuid()` | Casi todas las tablas | Candidato → `uuidv7()` |
| GIN `gin_trgm_ops` | `knowledge_chunks.content`, names | Reindex tras upgrade si collation no-libc |
| Hybrid RRF | `internal/repository/vectorrepo/` | Se beneficia de AIO en bitmap/heap |
| Knobs HNSW sin índice | `app_settings.hnsw_*` | Gap **pgvector**, no major PG |
| `RETURNING *` | ~50 queries sqlc | OLD/NEW (18) solo si se quiere audit before/after |
| Plan tsvector | [`PLAN_TSVECTOR_RRF.md`](PLAN_TSVECTOR_RRF.md) | Debe seguir **`GENERATED … STORED`** (virtual no indexable en GIN) |

### 2.3 Imagen target

Tags oficiales Docker Hub (verificados 2026-09-08; `0.8.6-pg18*` publicados **2026-08-13**):

| Tag | Uso |
|-----|-----|
| **`0.8.6-pg18`** | **Pin recomendado** (prod/dev) |
| `pg18` | Flotante — evitar en chart |
| `0.8.6-pg18-bookworm` / `-trixie` | Si se fija distro base |

---

## 3. Decisiones

| # | Tema | Decisión |
|---|------|---------|
| D1 | Versión mínima documentada | **PostgreSQL 18 + pgvector** (imagen pin `0.8.6-pg18`) |
| D2 | Compatibilidad hacia atrás | App no exige features 18 en compile-time; bare/managed **pueden** seguir en 16/17 hasta que se documente “mínimo 18” en release notes OSS |
| D3 | k3s-dev con PVC existente | **Wipe** (`make postgres-clean` / borrar PVC) o dump→restore. **No** cambiar solo el tag sobre data dir 16 |
| D4 | Pin de imagen | Exacto `0.8.6-pg18`, no `pg18` |
| D5 | AIO | Activar tras smoke; default chart: documentar `io_method=worker` (probar `io_uring` en bare Linux moderno) |
| D6 | uuidv7 | **Fase C** separada; no bloquea el bump |
| D7 | HNSW / tsvector | Planes propios; no mezclar en el PR del bump |
| D8 | Auth app vs PG | Argon2id+JWT siguen en app; roles PG → SCRAM (evitar MD5 deprecated) |
| D9 | Grafana | `postgresVersion: 1800` al alinear imagen |
| D10 | Docs | Oleada de “17 → 18” en `AGENTS`, `STATUS`, `README`, `DEPLOY`, bare plan, fixtures FAQ |

---

## 4. Fase A — Upgrade de imagen (ejecutable)

### 4.1 Cambios de ficheros

1. `deploy/k3s-dev/helm/gratiamesh/values.yaml`  
   - `postgres.image.tag: "0.8.6-pg18"`
2. `deploy/k3s-dev/helm/gratiamesh/templates/postgres.yaml`  
   - `volumeMounts[].mountPath: /var/lib/postgresql` (**obligatorio** en imágenes oficiales 18+; no `/var/lib/postgresql/data`)
3. `deploy/k3s-dev/helm/gratiamesh/templates/observability-grafana.yaml`  
   - `postgresVersion: 1800`
4. `docker/postgres/Dockerfile` → `FROM pgvector/pgvector:0.8.6-pg18`
5. Docs D10 (lista en §8).

### 4.2 Procedimiento k3s-dev (datos desechables)

```bash
cd deploy/k3s-dev
# 1. Parar consumidores o aceptar downtime corto
# 2. Borrar PVC/data de postgres (destructivo — confirmar)
make postgres-clean   # o equivalente documentado en Makefile k3s-dev
# 3. Aplicar values con tag 0.8.6-pg18
make dev
# 4. Esperar Ready + migraciones Goose en logs-api
make logs-api
curl -fsSk https://gratiamesh.local/health
curl -fsSk https://gratiamesh.local/api/v1/ready
```

Verificar versión:

```bash
kubectl -n gratiamesh exec -it sts/gratiamesh-dev-postgres -- \
  psql -U gratiamesh -d gratiamesh -c 'SHOW server_version;'
# Esperado: 18.x
```

### 4.3 Procedimiento con datos a conservar

1. `pg_dump` / `pg_dumpall` desde 16 (o 17).
2. Cluster nuevo 18 **con checksums** (default `initdb` 18) o `--no-data-checksums` solo si se usa `pg_upgrade` desde cluster sin checksums.
3. Restore + `ANALYZE` (si no se usó `pg_upgrade` con preservación de stats).
4. Si collation default **no-libc**: `REINDEX` de índices `pg_trgm` / FTS (release notes 18).
5. Smoke Bifrost (schema `bifrost`) y Gratia (schema `gratia`).

### 4.4 Checklist de verificación (fase A)

- [ ] Pod postgres `Ready`; `server_version` 18.x
- [ ] Extensiones: `\dx` → `vector`, `pg_trgm`, `pgcrypto`, `pg_stat_statements`
- [ ] API migraciones Goose OK; `/api/v1/ready` verde
- [ ] Bifrost health (ConfigStore PG)
- [ ] Encolar + claim un job (`background_jobs`)
- [ ] Knowledge search híbrido (trigram + vector) smoke
- [ ] Login UI + chat corto
- [ ] Grafana (si observability on): datasource PG conecta
- [ ] `cd deploy/k3s-dev && make port-forward-postgres` + `make test` (raíz) con `DATABASE_URL` habitual

---

## 5. Fase B — Async I/O y free lunch del planner

### 5.1 Qué aporta PG18 sin cambiar SQL

| Feature | Efecto esperado en Gratia |
|---------|---------------------------|
| **AIO** (`io_method`) | Vacuum y seq/bitmap scans más rápidos en cola churn + GIN/trigram + heaps grandes |
| **Skip scan** | Mejor uso de índices `(user_id, created_at)`, `(llm_id, created_at)`, `(agent_id, created_at)`, claim jobs |
| **GIN parallel build** | Migraciones/reindex FTS/trigram más rápidos |
| **EXPLAIN ANALYZE** | Buffers por defecto → runbooks ops más legibles |
| **Vacuum proactivo (freeze)** | Menos picos de vacuum agresivo en tablas calientes |

### 5.2 Tuning sugerido (documentar en chart / bare)

Valores orientativos (ajustar a RAM de la VM):

```text
# postgresql.conf / command args del container
io_method = worker          # o io_uring en bare con kernel reciente
# shared_buffers / effective_io_concurrency: seguir guía PG + tamaño PVC
```

Medición:

1. Antes/después: tiempo de `VACUUM ANALYZE` en `background_jobs` y `knowledge_chunks`.
2. `EXPLAIN (ANALYZE, BUFFERS)` de `SearchHybridChunks` y `ClaimNextBackgroundJob`.
3. `pg_stat_statements` top por `total_exec_time`.

### 5.3 Qué no hacer en fase B

- No reescribir queries “por si skip scan”.
- No activar features experimentales de wire protocol 3.2 (esperar `pgx`/poolers).

---

## 6. Fase C — Adopción `uuidv7()` (producto)

### 6.1 Por qué

`gen_random_uuid()` (v4) dispersa inserts en el B-tree del PK. UUIDv7 es **time-ordered** → mejor localidad de caché en tablas append-only.

### 6.2 Candidatas (alta)

| Tabla | Motivo |
|-------|--------|
| `gratia.chat_messages` | Append chat |
| `gratia.usage_log` | FinOps continuo + índices por tiempo |
| `gratia.knowledge_chunks` | Bulk ingest |
| `gratia.audit_events` | Trail append-only |
| `gratia.tool_invocations` | Telemetría tools |

### 6.3 Excluidas / baja prioridad

| Tabla / path | Motivo |
|--------------|--------|
| `background_jobs` | PK ya `BIGSERIAL` |
| Tablas de configuración raras | Bajo volumen de insert |
| IDs públicos de Responses API | Revisar contrato externo antes de cambiar formato |

### 6.4 Enfoque de migración

1. Nueva migración Goose:  
   `ALTER TABLE … ALTER COLUMN id SET DEFAULT uuidv7();`  
   (solo defaults; **no** reescribir filas existentes salvo decisión explícita).
2. Call sites Go que usan `uuid.New()` / `uuid.NewString()` para esas entidades → `uuid.NewV7()` (paquete `google/uuid` o equivalente ya en módulo).
3. Tests: inserts + orden aproximado por tiempo en PK (smoke).
4. Documentar: PKs nuevos son v7; filas antiguas siguen siendo v4 (mezcla OK).

Complejidad `M` · riesgo bajo · no bloquea fase A.

### 6.5 Opcional relacionado

- **`RETURNING OLD/NEW`**: solo si se diseña audit de UPDATE before/after sin triggers (settings/agents). Fuera del MVP uuidv7.
- **Virtual generated columns**: útiles para derivados no indexados; **prohibido** como sustituto de `search_vector` STORED del plan tsvector.

---

## 7. Fase D — Trabajo relacionado (planes existentes)

No forma parte del PR del bump, pero se secuencia **después** de A (o en paralelo consciente):

| Trabajo | Plan | Nota PG18 |
|---------|------|-----------|
| 3ª rama RRF tsvector | [`PLAN_TSVECTOR_RRF.md`](PLAN_TSVECTOR_RRF.md) | Columna **`GENERATED … STORED`** + GIN; AIO ayuda builds |
| Índice HNSW en `chunk_embeddings` / tools | Gap documentado en ARCHITECTURE/STATUS | Knobs `hnsw_*` ya en `app_settings`; crear índice pgvector |
| PgBouncer | [`PGBOUNCER_PRODUCTION_K8S.md`](PGBOUNCER_PRODUCTION_K8S.md) | Session mode por LISTEN/NOTIFY + advisory locks; ortogonal a 18 |

---

## 8. Inventario de documentación a alinear (D10)

Tras fase A, actualizar menciones “PostgreSQL 17” / “PG 17” al menos en:

- [`AGENTS.md`](../AGENTS.md) (overview + stack)
- [`STATUS.md`](../STATUS.md) (cabecera stack)
- [`README.md`](../README.md)
- [`ARCHITECTURE.md`](../ARCHITECTURE.md) (si aplica)
- [`DEPLOY.md`](DEPLOY.md) (§ requisitos)
- [`PLAN_BARE_METAL_DEPLOY.md`](PLAN_BARE_METAL_DEPLOY.md) (`DATABASE_URL`, deps)
- [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md)
- [`PGBOUNCER_PRODUCTION_K8S.md`](PGBOUNCER_PRODUCTION_K8S.md)
- Fixtures FAQ (`fixtures/golden/…`, seed playbooks) si afirman “17”
- Grafana template `postgresVersion`

Mantener nota: **mínimo runtime validado = 18** tras el bump; managed PG 16/17 siguen siendo “posible” hasta que el release OSS fije mínimo.

---

## 9. Riesgos y mitigaciones

| Riesgo | Mitigación |
|--------|------------|
| PVC 16 + imagen 18 no arranca | Wipe o dump/restore; nunca solo retag |
| Collation / `pg_trgm` tras upgrade | Reindex GIN trigram si provider ≠ libc |
| Checksums: `pg_upgrade` desde cluster sin checksums | Cluster 18 con `--no-data-checksums` o re-init + restore |
| Bifrost sorpresa en 18 | Smoke ConfigStore; Bifrost solo exige ≥16 |
| Pin flotante `pg18` | Usar `0.8.6-pg18` |
| Mezclar HNSW/tsvector en el mismo PR | Fases D separadas; D7 |

---

## 10. Fuera de alcance (explícito)

- OAuth 2.0 **del servidor PostgreSQL** (auth de producto = Argon2id + JWT).
- Temporal constraints SQL (`WITHOUT OVERLAPS`) para cuotas (siguen en JSON/Go).
- `JSON_TABLE` / reescritura de blobs JSONB.
- UNLOGGED tables / materialized views para Grafana.
- Wire protocol 3.2 forzado.
- Sacar la cola o vectores de Postgres.

---

## 11. Orden de ejecución recomendado

1. **PR1 — Fase A:** tag imagen + Grafana 1800 + docs D10 + smoke k3s-dev (wipe).  
2. **PR2 — Fase B (opcional mismo release):** args AIO documentados + nota en `OPERATIONS.md`.  
3. **PR3 — Fase C:** migración `uuidv7` defaults + Go hot paths.  
4. **Después:** tsvector RRF y/o HNSW según prioridad producto.

---

## 12. Criterio de cierre

| Fase | Cerrada cuando |
|------|----------------|
| A | STS en `0.8.6-pg18`, `server_version` 18.x, checklist §4.4 verde, docs alineadas |
| B | `io_method` documentado en chart/bare; al menos una medición before/after anotada en OPERATIONS o este plan |
| C | Defaults uuidv7 en tablas candidatas + tests; mezcla v4/v7 documentada |
| D | Planes tsvector/HNSW con su propio cierre (no bloquean A–C) |

### 12.1 Verificación fases A–C (2026-09-08, k3s-dev)

| Check | Resultado |
|-------|-----------|
| Imagen STS | `pgvector/pgvector:0.8.6-pg18` |
| `mountPath` | `/var/lib/postgresql` |
| `SHOW server_version` | `18.6` |
| `SHOW io_method` | **`worker`** (fase B) |
| Goose | **91** (`00091_uuidv7_defaults`) |
| Defaults `id` | `uuidv7()` en chat_messages, usage_log, knowledge_chunks, audit_events, tool_invocations |
| Insert smoke audit | PK version nibble **7** |
| `/health` | bifrost+db+storage ok |
| Go tests | `TestUUIDV7Defaults` ✅ · db ✅ · vectorrepo ✅ · claim/reclaim ✅ |

**Gotcha:** montar en `/var/lib/postgresql/data` con PG18+ aborta el contenedor (docker-library/postgres#1259).

**Nota fase C:** los INSERT sqlc de esas tablas **no pasan `id`** → el default DB basta. No hace falta `uuid.NewV7()` en Go salvo call sites futuros que generen PK en cliente.

---

## 13. Referencias externas

- [PostgreSQL 18 release announcement](https://www.postgresql.org/about/news/postgresql-18-released-3142/)
- [PostgreSQL 18 release notes](https://www.postgresql.org/docs/18/release-18.html)
- [pgvector Docker tags](https://hub.docker.com/r/pgvector/pgvector/tags) — pin `0.8.6-pg18`
- Bifrost: PostgreSQL **≥ 16**, encoding UTF8
