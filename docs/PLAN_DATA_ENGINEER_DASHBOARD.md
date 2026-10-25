# Plan: Dashboard Data Engineer (Official Grafana)

> **Estado:** 🛠️ DE-A…E implementado en código (dashboard Official + gauges PG/S3 + counters + alertas + presets) · abierto: SLO stale / DuckDB / definición fina data products · **Actualizado:** 2026-09-06  
> **Encaje:** [`PLAN_PROMETHEUS_GRAFANA.md`](PLAN_PROMETHEUS_GRAFANA.md) F4 ampliación · F3 PG RO · avatar GTM **no formalizado aún** (propuesta: **DE — Data Engineer**)  
> **No confundir con:** Overview (pulso plataforma) · FinOps (tokens/$) · CISO (guardrails) · Operate `/admin/operate/metrics`  
> **Refs:** knowledge ingest jobs · RAG · graph · datasources · data agents / DuckDB (`DATA_AGENT_PLAN`, `DUCKDB_OPPORTUNITIES`) · SeaweedFS

---

## 0. Objetivo

Dotar a operadores de **datos / knowledge / vectores** de un dashboard Official **«GratiaMesh / Data Engineer»** que responda en una sola vista:

1. ¿La **ingesta** (sync + document ingest + reindex) fluye o se atasca?
2. ¿Qué estado tienen las **colecciones knowledge** y los **documentos**?
3. ¿Cuánto **espacio** ocupan PG (chunks/embeddings/grafo) y object storage?
4. ¿Los **datasources** y **data retrievers / data agents** están sanos?
5. ¿El **retrieval vectorial** (RAG + HNSW) degrada o falla?
6. ¿Hay **productos de datos** consumibles (colecciones listas, golden/eval corpora, exports) medibles?

**Audiencia:** data engineer / knowledge ops / integrador en fase de cablear fuentes — no FinOps ni CISO.

**Default de producto:** mismo folder Official; provisionado con `observability.enabled=true` junto a Overview/CISO/FinOps/Education.

---

## 1. Avatar y naming

| Campo | Propuesta |
|-------|-----------|
| Avatar GTM | **DE — Data Engineer** (añadir a matriz RBAC/GTM; hoy no existe como fila) |
| Grafana | Folder `GratiaMesh / Official` · uid `gratiamesh-data-engineer` · title `GratiaMesh / Data Engineer` |
| Archivo | `deploy/observability/dashboards/data-engineer.json` |
| Generador | extender `gen-official-dashboards.mjs` → `buildDataEngineer()` |
| Helm | `data-engineer.json` en ConfigMap dashboards (igual que ciso/finops/…) |
| Assistant | presets PromQL + sección prompt; opcional `gm_data_snapshot` (PG gauges) en fase 2 |

Permiso de consumo: quien ya tenga `metrics.view` / Viewer Grafana. No nuevo permiso RBAC en MVP.

---

## 2. Inventario: qué hay hoy vs qué falta

### 2.1 Ya existe en Prometheus (`GET /metrics`) — usable ya

| Dominio | Series | Uso en DE |
|---------|--------|-----------|
| Ingesta / cola | `background_jobs_pending`, `background_jobs_running`, `gratia_failed_jobs_total{kind,error_kind}`, `reaper_reclaimed_total` | Cola y DLQ; filtrar `kind=~"Ingest.*\|Sync.*\|Reindex.*\|ExtractEntities\|Discover.*\|Graph.*"` |
| Extracción | `gratia_tika_extraction_*`, `gratia_extraction_ocr_images_total{status}` | Pipeline Tika/OCR |
| RAG / vector query path | `rag_retrieval_*`, `rag_reranker_*`, `rag_avg_*` | Salud del **consumo** vectorial (no tamaño índice) |
| Grafo | `graph_extraction_jobs_total`, `graph_mutations_*`, `graph_extraction_tokens_total`, `graph_traversal_duration_seconds_*` | Entity extract + mutaciones |
| Pool PG (app) | `gratia_dbpool_*` | Presión de conexiones (no tamaño DB) |

### 2.2 Existe en PG / APIs — **no** en Prom hoy (necesita F3 vistas o gauges boot)

| Dominio | Fuente natural | Métrica deseada |
|---------|----------------|-----------------|
| Knowledge health | `gratia.knowledge` status | gauges por `status` (ready/indexing/error/…) |
| Documentos | `knowledge_documents` | counts por status; rate de skip/error |
| Chunks / embeddings | `knowledge_chunks`, `chunk_embeddings` | `count`, `sum(char_count)`, dims por modelo |
| Index runs | `knowledge_index_runs` | duración p50/p95, success rate, trigger |
| Sync sources | knowledge `source_type` + jobs Sync* | docs enqueued/tombstoned por fuente (web/git/s3/m365/rss/drive) |
| Datasources | `datasources` + probe history | last probe OK/latency; count by type/status |
| Data retrievers / agents | tablas data_agent / retrievers | runs, query errors, concurrency (ver plan DuckDB) |
| Tamaño DB | `pg_database_size`, `pg_total_relation_size` | bytes DB + top tablas (`chunk_embeddings`, `knowledge_chunks`, `graph_*`, `usage_log`) |
| Object storage | SeaweedFS / S3 list (costoso) | bytes/objetos por bucket knowledge (sample o stats cacheados) |
| Vector index | pgvector / HNSW | approx rows, index size; opcional `pg_stat_user_indexes` |
| Data products | *definir* (abajo) | readiness + freshness SLO |

### 2.3 Definición operativa de «data products» en GratiaMesh

No hay entidad `data_product` hoy. Para este dashboard, **producto de datos** = artefacto consumible por agentes:

| Producto | Señales |
|----------|---------|
| **Knowledge collection ready** | `status=ready` + docs>0 + embeddings≈chunks + last_index_ok |
| **Graph-enriched knowledge** | mutations aplicadas recientes + entities>0 |
| **Data retriever / data agent** | probe/query OK + latency SLO |
| **Golden / eval corpus** (opcional fila) | datasets versionados publicados |
| **Export / config snapshot** (secundario) | jobs `ExportConfig` OK |

El panel «Data products» es un **scorecard** (gauges derivados), no un CRUD nuevo.

---

## 3. Diseño del dashboard (layout)

Banner Markdown «How to read» (igual Overview): color pattern + qué indica saturación de ingesta vs retrieval.

### Row A — Scorecard (stats, h≈4)

| Panel | Fuente preferida | Normal / alerta |
|-------|------------------|-----------------|
| Knowledge ready / total | PG gauge | ready/total ≥ 0.9 |
| Docs processing | PG | bajo en régimen; rampa = backlog |
| Chunks total | PG | informativo |
| Embeddings coverage | PG `embeddings/chunks` | ≈1.0; &lt;0.95 amarillo |
| DB size | PG `pg_database_size` | tendencia; crit por umbral Helm |
| Ingest jobs pending (filtered) | Prom | &lt;10 verde; ≥50 rojo |
| Failed ingest (24h rate) | Prom `failed_jobs{kind=~…}` | ≈0 |
| RAG error rate | Prom | ≈0 |

### Row B — Ingesta & sync

- Timeseries: `rate(gratia_failed_jobs_total{kind=~"Ingest\|Sync\|Reindex…"}[5m])` by kind  
- Timeseries: pending/running **solo** kinds de datos (recording rule o `label_replace` + filtro)  
- Stat: reindex / sync en curso  
- Table (PG F3): últimas index runs (collection, trigger, duration, status)

### Row C — Extracción (Tika / OCR / mode)

- Tika avg latency + errors/s (ya en Overview; aquí con umbrales DE)  
- OCR ok/error/skipped  
- (Fase 2) extracción by `mode` (internal vs tika) si se instrumenta

### Row D — Vector store & RAG quality

- Embeddings coverage + chunk growth rate (PG)  
- Index / table size `chunk_embeddings` (PG)  
- RAG requests / errors / degraded (Prom)  
- Pool vs kept averages (Prom)  
- (Fase 2) histogram embedding job duration

### Row E — Knowledge graph

- Extraction outcomes ok/invalid/transient  
- Mutations applied vs failed  
- Tokens de extract (coste oculto; link FinOps)  
- Traversal latency summary

### Row F — Datasources & data agents

- Datasources by status (PG)  
- Probe success / latency (nueva métrica o vista)  
- Data agent concurrent queries / queue wait (si DuckDB path activo; senão placeholder “n/a”)  
- Retriever errors

### Row G — Storage & capacity

- `pg_database_size` + top 10 relations  
- (Opt) SeaweedFS bucket stats cacheados (evitar list S3 en scrape)  
- DB pool acquired ratio (enlace mental a Overview; no duplicar presión HTTP)

### Row H — Data products scorecard

- Ready collections  
- Stale collections (last_sync &gt; SLA, p.ej. 24h/7d configurable)  
- Graph-enriched %  
- Golden datasets published (opcional)

---

## 4. Instrumentación propuesta (gaps)

Ordenados por valor / complejidad (matriz AGENTS.md).

| Ítem | Complejidad / ~LOC / riesgo / superficie | Entrega |
|------|------------------------------------------|---------|
| **DE-0** Dashboard Prom-only (reusar series actuales + banner + filtros kind) | `S` / ~JSON+gen / bajo / `gen-official-dashboards` + Helm | Primera ship útil sin migración |
| **DE-1** Gauges process: knowledge by status, docs by status, chunks, embeddings, coverage | `M` / ~150 Go+sqlc / bajo / `metrics/` + queries | Scrape `/metrics` sin PG datasource Grafana |
| **DE-2** Gauges: `gratia_pg_database_bytes`, `gratia_pg_relation_bytes{relation}` (top N) | `S`–`M` / ~80 / medio (priv / load) / metrics + SQL | Tamaño DB en Prom |
| **DE-3** Counters ingest pipeline: docs ingested, skipped, sync enqueued/tombstoned by `source_type` | `M` / ~200 / bajo / knowledgesvc + jobs | Series nativas DE |
| **DE-4** Datasource probe metrics: `gratia_datasource_probe_total{status,type}`, latency histogram | `M` / ~120 / bajo / datasources | Row F viva |
| **DE-5** Vistas PG RO F3: `v_knowledge_health`, `v_index_runs_recent`, `v_relation_sizes`, `v_datasource_status` | `M` / ~250 SQL+Helm / medio / migrations + Grafana DS | Tablas / scorecards ricos |
| **DE-6** Storage stats job (periodic) → gauges SeaweedFS | `M` / ~150 / medio / jobs + storage | Sin list en scrape path |
| **DE-7** Assistant: presets DE + opcional `gm_data_snapshot` | `S`–`M` / ~100 / bajo / platform tools | Paridad con runtime_snapshot |
| **DE-8** Alert rules seed DE | `S` / ~rules / bajo / grafana alerting | IngestFailSpike, EmbeddingCoverageLow, DBSizeGrowth |

**MVP Data Engineer recomendado:** **DE-0 + DE-1 + DE-2 + DE-7 (presets)** · luego DE-3/4 · F3 DE-5 · DE-6/8.

---

## 5. Fases de implementación

| Fase | Entrega | Deps | Verificación |
|------|---------|------|--------------|
| **DE-A** | JSON Official Prom-only + Helm + gen script + banner/thresholds | Observability stack | Dashboard visible; paneles jobs/RAG/Tika/graph vivos |
| **DE-B** | Emitir gauges knowledge/docs/chunks/embeddings/coverage + DB size en `/metrics` | sqlc queries read-only | `curl /metrics` contiene series; stats cards verdes |
| **DE-C** | Counters sync/ingest + datasource probe | knowledgesvc/probe hooks | rate&gt;0 tras sync/reindex smoke |
| **DE-D** | Vistas PG RO + paneles table/scorecard en Grafana | F3 stack | datasource PG RO; sin secretos |
| **DE-E** | Storage gauges + alert rules + assistant presets/`gm_data_snapshot` | DE-B | assistant responde “cobertura embeddings / cola ingest” con tools |

Sin estimación temporal (política AGENTS.md §14).

---

## 6. PromQL / presets sugeridos (assistant)

Añadir a `gm_prometheus_query` presets:

| Preset | Expr (orientativa) |
|--------|--------------------|
| `ingest_fail` | `sum by (kind) (rate(gratia_failed_jobs_total{kind=~"Ingest.*\|Sync.*\|Reindex.*"}[5m]))` |
| `ingest_pending` | `background_jobs_pending` (complementar con gauge filtrado cuando exista) |
| `tika_errors` | `rate(gratia_tika_extraction_errors_total[5m])` |
| `rag_degraded` | `rate(rag_reranker_degraded_total[5m])` |
| `graph_extract` | `rate(graph_extraction_jobs_total[5m])` |
| `embed_coverage` | `gratia_knowledge_embedding_coverage` (tras DE-B) |
| `db_size` | `gratia_pg_database_bytes` (tras DE-B) |

---

## 7. Seguridad y anti-patrones

- No exponer nombres de documentos, URIs con secrets, ni bodies en labels Prom.  
- Labels permitidos: `status`, `kind`, `source_type`, `relation`, `datasource_type` — **no** `knowledge_id` de alta cardinalidad en series calientes (usar tablas PG para drill-down).  
- `pg_relation_size` top-N en scrape: cachear cada 60s para no martillar catalog.  
- SeaweedFS: **nunca** list recursivo en el handler `/metrics`; job periódico → gauge.  
- Vistas RO: mismo régimen F3 (sin `api_keys`, hashes, chat bodies).

---

## 8. Relación con otros dashboards

| Dashboard | Qué deja de duplicar DE |
|-----------|-------------------------|
| Overview | HTTP/goroutines genéricos; DE solo enlaza pool si capacity PG |
| FinOps | Tokens $; DE muestra tokens de **graph extract** como coste de pipeline, no ROI |
| CISO | Doom-loop/quotas; DE no entra |
| Education | Cuotas aula; fuera |

---

## 9. Criterios de aceptación (MVP DE-A+B)

- [x] Dashboard Official `GratiaMesh / Data Engineer` provisionado en install con observability on.  
- [x] Banner + descriptions + thresholds en stats clave.  
- [x] Paneles vivos con jobs ingest/sync/reindex, Tika/OCR, RAG, graph (series actuales).  
- [x] Knowledge ready, embedding coverage, **`gratia_pg_database_bytes` / relation top**, **`gratia_s3_bytes`/`objects`**.  
- [x] Documentado en `deploy/observability/README.md` + fila en `PLAN_PROMETHEUS_GRAFANA` §3.3.  
- [x] `make observability-sync-dashboards` incluye `data-engineer.json`.  
- [x] Presets assistant DE + `gm_runtime_snapshot` lista Official (incl. data-engineer).

---

## 10. Abierto (aplazado — no bloquea MVP)

1. Definición fina de «data product» en scorecard (¿solo knowledge+graph o también golden/eval?).  
2. Umbral de **stale** sync (24h / 7d / por `source_type`).  
3. Data agents / DuckDB como paneles vivos (hoy: fuera de MVP).  

**Cerrado por producto (2026-09-06):** tamaño **PG y S3** son ambos P0 en el dashboard (no solo PG).
