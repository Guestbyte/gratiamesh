# Plan: aislamiento físico de embeddings por knowledge + snapshot Parquet

> **Estado:** plan (sin implementar)  
> **Fecha:** 2026-10-28  
> **Prioridad:** Media  
> **Decisión de arquitectura:** [`VECTOR_INDEX_LANCE_DUCKDB.md`](VECTOR_INDEX_LANCE_DUCKDB.md)  
> **Perfil:** pocos knowledges **grandes**  
> **Fuera de alcance:** Lance, DuckDB+VSS, spill online del RAG, particionar `chunk_embeddings` por LIST

Índice online sigue en **PostgreSQL + pgvector**. Separación física = **HNSW parcial por `knowledge_id`**. Snapshot / migración = **un Parquet ZSTD por knowledge** + `manifest.json`.

| | |
|---|---|
| Complejidad total | `L` (fases 0–4); fase 2 sola es `M` |
| ~LOC | ~1.2–1.8k (backend + jobs + tests; UI Operate fase 4) |
| Riesgo | medio (planner HNSW, gate de modelo, remap UUID) |
| Superficie | `migrations/`, `vectorrepo/`, `jobs/`, `knowledgesvc/` o `storage/`, handlers Operate, E2E smoke |
| Verificación | `go test` vectorrepo + job smoke restore; EXPLAIN usa partial; import rechaza model mismatch |

---

## 0. Principios

1. El chat **no** lee Parquet. Solo pgvector + CTE híbrida.
2. Un knowledge grande = un grafo HNSW propio. Los pequeños siguen en el índice global por modelo.
3. Snapshot = floats completos (restore fiel). No IVF-PQ como payload.
4. Migrar entre entornos = mismo Parquet; gate estricto `embedding_model` + `embedding_dim`.
5. Sin Lance. DuckDB en el worker solo como **herramienta** opcional para `COPY` Parquet (ya existe con build tag `duckdb`); no como store vectorial.

---

## 1. Baseline (código hoy)

| Pieza | Estado |
|-------|--------|
| `SearchHybridChunks` | RRF: vector + trigram + FTS; filtro `knowledge_id` vía join a `knowledge_chunks` |
| HNSW | Parcial por `(embedding_model, embedding_dim)` — **no** por knowledge (`hnsw_sql.go`) |
| `chunk_embeddings` | `(chunk_id, embedding_model, embedding_dim, embedding)` — **sin** `knowledge_id` |
| Rebuild | `KindRebuildHNSW` + `EnsureHNSWIndexes` / `ListEmbeddingTargets` |
| Reindex | `ReindexEmbeddingsJob` / `ReindexKnowledgeJob` |
| Data agent | DuckDB+Parquet en worker (`dataagent/backend_duckdb.go`) — reutilizable para I/O Parquet |
| Última migración | `00109_…` → siguientes: `00110+` |

---

## 2. Fases

```text
F0  iterative_scan (puente)          S
F1  schema knowledge_id + writes     M
F2  HNSW parcial por knowledge       M   ← núcleo del aislamiento
F3  snapshot Parquet + restore       M
F4  migración entre entornos         L
F5  (no) Lance / VSS / particiones   —
```

Cada fase es entregable y mergeable sola. No abrir F3 sin F1 (el export necesita `knowledge_id` en fila o join fiable; F1 lo deja trivial).

---

## Fase 0 — `hnsw.iterative_scan` (puente)

**Objetivo:** mejorar recall con filtro `knowledge_id` **antes** de tener partials.  
**Complejidad:** `S` / ~20–40 LOC / riesgo bajo.

### Pasos

1. En `SearchHybridChunks`, dentro de la misma transacción que ya hace `set_config('hnsw.ef_search', …)`:
   ```sql
   SELECT set_config('hnsw.iterative_scan', 'relaxed_order', true);
   ```
2. Documentar en Settings o comentario: `relaxed_order` (mejor recall); si hace falta orden estricto de distancia, CTE materializada + re-sort (doc pgvector).
3. Test: knowledge pequeño dentro de corpus grande; top-k no se queda corto por filtro post-ANN.

### Archivos

- `internal/repository/vectorrepo/repo.go`
- `repo_hybrid_test.go` (caso filtro selectivo)

### Criterio de cierre

- `EXPLAIN (ANALYZE)` sigue usando índice HNSW; con filtro selectivo devuelve `LIMIT` completo más a menudo que sin iterative_scan.

---

## Fase 1 — Schema: `knowledge_id` en `chunk_embeddings`

**Objetivo:** columna denormalizada para predicados de índice parcial y export.  
**Complejidad:** `M` / ~150–250 LOC / riesgo medio (backfill + writers).

### Migración `00110_chunk_embeddings_knowledge_id.sql`

```sql
-- +goose Up
ALTER TABLE gratia.chunk_embeddings
  ADD COLUMN IF NOT EXISTS knowledge_id UUID;

UPDATE gratia.chunk_embeddings ce
SET knowledge_id = kc.knowledge_id
FROM gratia.knowledge_chunks kc
WHERE kc.id = ce.chunk_id
  AND ce.knowledge_id IS NULL;

-- Filas huérfanas (chunk borrado): borrar embedding
DELETE FROM gratia.chunk_embeddings WHERE knowledge_id IS NULL;

ALTER TABLE gratia.chunk_embeddings
  ALTER COLUMN knowledge_id SET NOT NULL;

ALTER TABLE gratia.chunk_embeddings
  ADD CONSTRAINT chunk_embeddings_knowledge_id_fkey
  FOREIGN KEY (knowledge_id) REFERENCES gratia.knowledge(id) ON DELETE CASCADE;

CREATE INDEX IF NOT EXISTS chunk_embeddings_knowledge_model_idx
  ON gratia.chunk_embeddings (knowledge_id, embedding_model);

-- +goose Down
DROP INDEX IF EXISTS gratia.chunk_embeddings_knowledge_model_idx;
ALTER TABLE gratia.chunk_embeddings DROP CONSTRAINT IF EXISTS chunk_embeddings_knowledge_id_fkey;
ALTER TABLE gratia.chunk_embeddings DROP COLUMN IF EXISTS knowledge_id;
```

### Escritura

1. Extender `BulkUpsertEmbeddings` (y sqlc `InsertChunkEmbedding` si aplica) con `knowledge_id`.
2. Callers del reindex: resolver `knowledge_id` del batch (ya conocen la colección) y pasarlo; no hacer N lookups por chunk si el job es por knowledge.
3. Regenerar sqlc si hay queries en `queries/*.sql` que inserten embeddings.

### Lectura

- En `SearchHybridChunks`, añadir `ce.knowledge_id = ANY($3)` (o `= $id`) **además** del filtro en `kc`, para que el planner pueda atar el partial en F2.

### Criterio de cierre

- Backfill: 0 filas con `knowledge_id IS NULL`.
- Reindex de una knowledge escribe `knowledge_id` correcto.
- Tests `vectorrepo` verdes.

---

## Fase 2 — HNSW parcial por knowledge (núcleo)

**Objetivo:** un grafo ANN por knowledge grande.  
**Complejidad:** `M` / ~300–500 LOC / riesgo medio (nombres de índice, planner, multi-id).

### 2.1 Modelo de targets

```go
type EmbeddingTarget struct {
    KnowledgeID *uuid.UUID // nil = índice global (model, dim)
    Model       string
    Dim         int
    ChunkCount  int // para umbral
}
```

- **Global:** `WHERE embedding_model = $m AND embedding_dim = $d` (como hoy).
- **Partial knowledge:** `WHERE knowledge_id = $kid AND embedding_model = $m AND embedding_dim = $d`.
- **Umbral** (Settings o const): p. ej. `hnsw_partial_min_chunks = 5000`. Por debajo → no crear partial; basta global + F0.

### 2.2 SQL de índice

```sql
CREATE INDEX CONCURRENTLY IF NOT EXISTS chunk_emb_hnsw_<hash16>
ON gratia.chunk_embeddings
USING hnsw ((embedding::vector(D)) vector_cosine_ops)
WITH (m = …, ef_construction = …)
WHERE knowledge_id = '<uuid>'
  AND embedding_model = '<safe_key>'
  AND embedding_dim = D;
```

- `IndexName`: hash de `knowledge_id\0model\0dim` (globals: `_\0model\0dim` o prefijo `g_`).
- Validar UUID y `modelPattern` antes de interpolar (mismo patrón que hoy).
- `CREATE INDEX CONCURRENTLY` **fuera** de transacción (igual que `ensureOne`).

### 2.3 Listado y rebuild

1. `ListEmbeddingTargets`:  
   - globals: `GROUP BY model, dim`;  
   - partials: `GROUP BY knowledge_id, model, dim HAVING COUNT(*) >= umbral`.
2. `EnsureHNSWIndexes`: crear missing; `rebuild=true` drop+create.
3. Tras `ReindexEmbeddingsJob` / `ReindexKnowledgeJob` OK → encolar ensure **solo** para ese `knowledge_id` (no rebuild global).
4. `POST /api/v1/app-settings/hnsw-rebuild` sigue reconstruyendo todos los targets.
5. Al borrar knowledge: FK CASCADE borra filas; job o trigger best-effort `DROP INDEX CONCURRENTLY` del partial (si no, índice vacío hasta el próximo rebuild global).

### 2.4 Query path

| Filtro | Plan deseado |
|--------|----------------|
| Un `knowledge_id` | Partial de esa knowledge |
| `ANY(ids)` con 2–5 ids | `UNION ALL` de ramas densas por id + RRF con trigram/FTS, **o** global + iterative_scan |
| `NULL` (sin filtro) | Índice global |

V1 recomendado:  
- `len(knowledgeIDs)==1` → predicado igualdad + partial.  
- `len!=1` → índice global + `iterative_scan` (F0). Evitar UNION en V1 salvo que EXPLAIN lo pida.

Prepared statements: el UUID debe aparecer como literal o parámetro que el planner pueda igualar al predicado del partial. Verificar con `EXPLAIN` en test de integración; si el generic plan pierde el partial, forzar plan custom o SQL con UUID inlined tras validar.

### Archivos

- `vectorrepo/hnsw_sql.go`, `hnsw_ensure.go`, tests
- `vectorrepo/repo.go` (predicado `ce.knowledge_id`)
- `jobs/worker_reindex*.go`, `RebuildHNSWWorker`
- `app_settings` (opcional: `hnsw_partial_min_chunks`)
- migración no nueva si F1 ya corrió; solo código

### Criterio de cierre

- `EXPLAIN` con un knowledge grande: `Index Scan using chunk_emb_hnsw_*` del partial de ese UUID.
- Reindex de knowledge A no rebuild-ea el partial de B.
- Búsqueda multi-knowledge de agente no regresa vacío ni panic.
- `go test ./internal/repository/vectorrepo/ …`

---

## Fase 3 — Snapshot Parquet + restore

**Objetivo:** artefacto recuperable por knowledge sin re-embeber.  
**Complejidad:** `M` / ~300–450 LOC / riesgo bajo–medio.

### 3.1 Layout S3

```text
knowledge/{knowledge_id}/snapshots/{embedding_model_slug}/{version}/
  embeddings.parquet
  manifest.json
  chunks.parquet          # opcional V1.1; V1 puede omitir si chunks siguen en PG
```

`version` = timestamp UTC `YYYYMMDDTHHMMSSZ` o uuidv7.  
`embedding_model_slug` = StorageKey sanitizado para path.

### 3.2 `manifest.json`

```json
{
  "schema_version": 1,
  "knowledge_id": "…",
  "embedding_model": "openrouter/openai/text-embedding-3-small",
  "embedding_dim": 1536,
  "distance": "cosine",
  "row_count": 125000,
  "content_included": false,
  "created_at": "2026-10-28T11:00:00Z",
  "content_sha256": "…"
}
```

### 3.3 Parquet `embeddings.parquet`

Columnas mínimas:

| Columna | Tipo |
|---------|------|
| `chunk_id` | UUID / string |
| `knowledge_id` | UUID / string |
| `ord` | int32 (si se conoce) |
| `embedding_model` | string |
| `embedding_dim` | int32 |
| `embedding` | `list<float>` o fixed_size_list(dim) |

Compresión: **ZSTD**. Escritura en worker: DuckDB `COPY (SELECT …) TO '…' (FORMAT PARQUET, COMPRESSION ZSTD)` vía pool PG o export por lotes; alternativa Go `parquet-go` si se quiere evitar DuckDB en este path — preferir **DuckDB ya linkado** en worker para no sumar dep.

### 3.4 Jobs

| Kind | Payload | Acción |
|------|---------|--------|
| `KnowledgeEmbeddingSnapshotJob` | `knowledge_id`, opcional `model` | Lee PG → escribe prefijo S3 |
| `KnowledgeEmbeddingRestoreJob` | `knowledge_id`, `version` o URI | Lee Parquet → gate manifest → `BulkUpsertEmbeddings` → ensure HNSW partial |

Triggers snapshot:

- Fin OK de reindex embeddings (best-effort enqueue).
- Admin: `POST /api/v1/knowledge/{id}/snapshots`.
- Cron opcional nightly (Settings).

### 3.5 Gate de modelo (restore)

1. Cargar manifest.
2. `ResolveForKnowledge` → `StorageKey` + dim esperada.
3. Si `manifest.embedding_model != StorageKey` **o** dim ≠ → error permanente del job (`ErrPermanent`), no re-embeber.
4. Si OK → upsert vectores; rebuild partial.

### 3.6 API / UI (mínimo F3)

- `GET /api/v1/knowledge/{id}/snapshots` — lista versiones.
- `POST …/snapshots` — encolar export.
- `POST …/snapshots/{version}/restore` — encolar restore + `gmConfirm` en UI.
- Permiso: `knowledge.update` o `settings.manage` (decidir uno; documentar en RBAC).

### Criterio de cierre

- Reindex → aparece objeto en SeaweedFS.
- Restore sobre knowledge vacía (mismo modelo) recupera búsqueda densa.
- Restore con manifest de otro modelo → 409 / job failed permanente.
- Api binario sigue `CGO=0` (I/O Parquet solo en worker).

---

## Fase 4 — Migración entre entornos

**Objetivo:** mover una knowledge A→B sin re-embeber.  
**Complejidad:** `L` / ~600–900 LOC / riesgo medio.

### Pasos funcionales

1. **Export bundle** en A: snapshot Parquet + manifest + lista de `storage_key` de documentos (y opcionalmente tar del prefijo `knowledge/{id}/…` originales).
2. **Transfer:** sync S3 o descarga del tar del snapshot (+ objetos).
3. **Import** en B:
   - Crear `knowledge` (nuevo UUID).
   - Crear/remap chunks (nuevos UUIDs; mapa old→new en memoria o tabla temp).
   - `BulkUpsertEmbeddings` con vectores del Parquet y nuevo `knowledge_id`.
   - Bind `embedding_llm_id` por `StorageKey` (gate §3.5); si no hay LLM → status `needs_embedding_llm`, sin búsqueda densa.
   - Copiar objetos originales a nuevos keys; actualizar `storage_key`.
   - Ensure HNSW partial.
4. ACL / owner: recrear en B (no viajan en el Parquet).

### API

- `POST /api/v1/knowledge/import` (multipart bundle o prefijo S3 firmado).
- CLI opcional: `gratiamesh knowledge export|import` (fase posterior; escape hatch `api` primero).

### Criterio de cierre

- Dos stacks Compose/dev: export en A, import en B, misma query semántica top-1 estable (fixture golden).
- Gate model mismatch falla limpio.
- Sin llamar al provider de embeddings en el import path (assert / mock).

---

## Fase 5 — Explicitamente no hacer

| Ítem | Motivo |
|------|--------|
| Lance | No aporta compactación f32 ni hace falta para migrar |
| DuckDB+VSS | Persistencia experimental; índice en RAM |
| `PARTITION BY LIST (knowledge_id)` | Sobredimensionado para pocos grandes; F2 basta |
| Leer Parquet desde el api | Rompe `CGO=0` / distroless |
| Sustituir `pg_dump` | Snapshot ≠ backup de plataforma |

---

## 3. Orden de PRs / commits sugerido

| # | Entrega | Depende |
|---|---------|---------|
| 1 | F0 iterative_scan | — |
| 2 | F1 migración + writers | — |
| 3 | F2 partial HNSW + query 1-id | F1 |
| 4 | F3 snapshot/restore jobs + API lista | F1 (F2 recomendado) |
| 5 | F3 UI Operate snapshots | F4 API |
| 6 | F4 import/export entre entornos | F3 |

Convención: Conventional Commits + `Signed-off-by`. En este repo el destino de merge es `main` (ver `.cursor/rules/git-main-direct.mdc`).

---

## 4. Matriz de complejidad (resumen)

| Fase | Complejidad | ~LOC | Riesgo | Verificación |
|------|-------------|------|--------|--------------|
| F0 iterative_scan | `S` | ~30 | bajo | hybrid test filtro selectivo |
| F1 `knowledge_id` | `M` | ~200 | medio | backfill 0 null; reindex escribe kid |
| F2 partial HNSW | `M` | ~400 | medio | EXPLAIN partial; rebuild por kid |
| F3 Parquet snapshot | `M` | ~350 | bajo–medio | restore + gate 409 |
| F4 migración entornos | `L` | ~750 | medio | A→B sin embed API calls |

---

## 5. Riesgos y mitigaciones

| Riesgo | Mitigación |
|--------|------------|
| Planner no usa partial con prepared statement | Test EXPLAIN; igualdad UUID visible; fallback iterative_scan |
| Proliferación de índices | Umbral `hnsw_partial_min_chunks`; drop orphan en rebuild |
| Snapshot sin chunks en Parquet y PG truncado | V1 restore asume chunks vivos; V1.1 añade `chunks.parquet` |
| Model id distinto entre OpenRouter path y LLM local | Normalizar con `StorageKey` / `NormalizeBifrostEmbeddingModel` en manifest |
| Job Parquet OOM en knowledge enorme | Export por batches / DuckDB spill a disco local del worker luego `Put` S3 |
| Índices parciales huérfanos tras DELETE knowledge | CASCADE filas + `DROP INDEX IF EXISTS` best-effort en handler delete |

---

## 6. Checklist de implementación (F1+F2 mínimo viable)

- [ ] Migración `00110` aplicada en dev
- [ ] `BulkUpsertEmbeddings` con `knowledge_id`
- [ ] `SearchHybridChunks` filtra `ce.knowledge_id`
- [ ] `CreateIndexSQL` / `IndexName` soportan knowledge
- [ ] `ListEmbeddingTargets` + umbral
- [ ] Reindex encola ensure partial de esa knowledge
- [ ] F0 `iterative_scan` en la tx de búsqueda
- [ ] Test EXPLAIN / integración partial
- [ ] Documentar umbral y Settings en `docs/` o UI Settings

F3+:

- [ ] Kind jobs snapshot/restore registrados en `jobcontrol` + runner
- [ ] Prefijo S3 + manifest gate
- [ ] API list/create/restore + `gmConfirm` en UI
- [ ] Import A→B sin llamadas embed

---

## 7. Refs

- [`VECTOR_INDEX_LANCE_DUCKDB.md`](VECTOR_INDEX_LANCE_DUCKDB.md) — decisión y comparativa  
- [`BACKUP_POLICY.md`](BACKUP_POLICY.md) — snapshot ≠ backup de plataforma  
- [`PLAN_DATA_LAYER_STORAGE.md`](PLAN_DATA_LAYER_STORAGE.md) — embeddings en claro en volumen/S3  
- Código: `vectorrepo/repo.go`, `hnsw_sql.go`, `hnsw_ensure.go`, `embedding/resolve.go`, `jobs/worker_reindex*.go`  
- pgvector 0.8: partial indexes + `hnsw.iterative_scan`
