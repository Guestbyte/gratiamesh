# Plan: tsvector / 3ª rama RRF en hybrid retrieval

> **Estado:** ✅ implementado y verificado (2026-10-11) · **Prioridad:** cerrado
> **Decisión:** 2026-08-10 — quick win lexical sin salir de PostgreSQL.  
> **No es:** BM25 Lucene/ParadeDB, metadata filters, Qdrant, reranker wiring (otros planes).

**Refs:** [`RAG_ARCHITECTURES_ANALYSIS.md`](RAG_ARCHITECTURES_ANALYSIS.md) § Hybrid Opción B · [`TODO.md`](../PUBLIC_ROADMAP.md) · código actual `internal/repository/vectorrepo/repo.go` `SearchHybridChunks` · tras bump PG: [`PLAN_POSTGRES_18.md`](PLAN_POSTGRES_18.md) §7 (columna **STORED**, no virtual).

---

## 1. Objetivo

Ampliar el hybrid actual:

```text
hoy:   vector (pgvector cosine)  ∪  trigram (pg_trgm)  → RRF
meta:  vector  ∪  trigram  ∪  full-text (tsvector / ts_rank_cd)  → RRF
```

**Beneficio:** mejor ranking léxico para códigos, SKUs, IDs, nombres raros y queries cortas tipo keyword, donde embeddings diluyen y `pg_trgm` solo aporta fuzzy.  
**No resuelve:** confusión estructural multi-marca/periodo (eso es metadata+filtro, siguiente ola).

| | |
|---|---|
| Complejidad | `S`–`M` |
| ~LOC | ~150–350 (migración + SQL + tests; +config UI opcional fuera de V1) |
| Riesgo | bajo |
| Superficie | `migrations/`, `vectorrepo/`, tests; sin cambiar contrato público del retriever en V1 |
| Verificación | `go test` vectorrepo/retrieval + smoke hybrid con query ID-like |

---

## 2. Estado actual (baseline)

Tabla `gratia.knowledge_chunks` (`00001_init.sql`):

- Columnas: `id`, `knowledge_id`, `ord`, `content`, `char_count`, `created_at`
- Índice: `gin (content gin_trgm_ops)`

`SearchHybridChunks` (`vectorrepo/repo.go`):

- CTE `vector_results` — `<=>` + `LIMIT k*2`
- CTE `trigram_results` — `similarity` + `content % query` + `LIMIT k*2`
- `FULL OUTER JOIN` + RRF `1/(60+rank)` por rama
- Filtro: `knowledge_id = ANY($3)`, `embedding_model = $2`

`EinoHybridRetriever` llama a ese método. Esta wave añade tests de integración en `vectorrepo/` para ID exacto fuera de los pools dense/trigram y para la rama léxica vacía.

---

## 3. Decisiones de diseño (V1)

| Decisión | Elección | Por qué |
|----------|----------|---------|
| Motor FTS | `to_tsvector('simple', content)` + `ts_rank_cd` | Sin extensión extra; idioma-agnóstico para códigos/IDs; no depender de `spanish`/`english` |
| Almacenamiento | Columna **GENERATED STORED** `search_vector` | Zero change en `CreateChunk` / reindex path; backfill automático al migrar |
| Índice | `GIN (search_vector)` | Path estándar Postgres FTS |
| Query parse | `plainto_tsquery('simple', $query)` | Seguro ante operadores raros del usuario; suficiente V1 |
| Ranking | `ts_rank_cd(search_vector, query)` ORDER BY DESC | Ranking léxico usable; no pretendemos BM25 Lucene |
| RRF | Misma constante **k=60** en las 3 ramas | Paridad con ramas actuales; no tuning en V1 |
| Pool | `LIMIT $k * 2` por rama (igual que hoy) | Sin cambiar semántica de candidate pool |
| Config UI / pesos | **Fuera de V1** | Evitar scope creep; defaults fijos |
| ParadeDB / `pg_search` | **No** | Rompe imagen PG vanilla / ops |

**Nombre de la rama en código/docs:** `fts_results` (no llamar “BM25” en logs/métricas — sería engañoso).

---

## 4. Migración Goose

**Fichero implementado:** `gratia-backend/migrations/00097_chunk_search_vector.sql` (siguiente migración disponible al implementar).

```sql
-- +goose Up
ALTER TABLE gratia.knowledge_chunks
  ADD COLUMN IF NOT EXISTS search_vector tsvector
  GENERATED ALWAYS AS (to_tsvector('simple', coalesce(content, ''))) STORED;

CREATE INDEX IF NOT EXISTS knowledge_chunks_search_vector_gin
  ON gratia.knowledge_chunks USING gin (search_vector);

COMMENT ON COLUMN gratia.knowledge_chunks.search_vector IS
  'FTS lexeme vector (simple) for hybrid RRF third branch; auto-maintained';

-- +goose Down
DROP INDEX IF EXISTS gratia.knowledge_chunks_search_vector_gin;
ALTER TABLE gratia.knowledge_chunks DROP COLUMN IF EXISTS search_vector;
```

**Notas ops:**

- En colecciones grandes, `GENERATED STORED` + GIN en `Up` puede bloquear un rato; aceptable en k3s-dev / migraciones al arranque.
- No requiere reindex de embeddings ni jobs async.
- Chunks nuevos: columna se rellena sola en INSERT/UPDATE de `content`.

---

## 5. Cambio SQL en `SearchHybridChunks`

Sustituir el cuerpo de la query en `internal/repository/vectorrepo/repo.go` por una CTE de **tres** ramas:

```sql
WITH vector_results AS (
  -- sin cambio de lógica (mismo WHERE / ORDER / LIMIT)
  ...
),
trigram_results AS (
  -- sin cambio de lógica
  ...
),
fts_results AS (
  SELECT kc.id, kc.knowledge_id, kc.content,
         ts_rank_cd(kc.search_vector, plainto_tsquery('simple', $5)) AS score,
         ROW_NUMBER() OVER (
           ORDER BY ts_rank_cd(kc.search_vector, plainto_tsquery('simple', $5)) DESC
         ) AS rank
  FROM gratia.knowledge_chunks kc
  WHERE ($3::uuid[] IS NULL OR kc.knowledge_id = ANY($3))
    AND kc.search_vector @@ plainto_tsquery('simple', $5)
  ORDER BY score DESC
  LIMIT $4 * 2
),
combined AS (
  SELECT
    id, knowledge_id, content,
    COALESCE(1.0 / (60 + vr.rank), 0)
      + COALESCE(1.0 / (60 + tr.rank), 0)
      + COALESCE(1.0 / (60 + fr.rank), 0) AS rrf_score,
    COALESCE(vr.score, 0) AS vector_score
  FROM vector_results vr
  FULL OUTER JOIN trigram_results tr USING (id, knowledge_id, content)
  FULL OUTER JOIN fts_results fr USING (id, knowledge_id, content)
)
SELECT id, knowledge_id, content, rrf_score, vector_score
FROM combined
ORDER BY rrf_score DESC
LIMIT $4
```

**Parámetros:** mismos `$1`…`$5` que hoy (`embedding`, `embedding_model`, `knowledgeIDs`, `k`, `query`).

**Edge cases:**

| Caso | Comportamiento |
|------|----------------|
| Query vacía / solo stopwords `simple` | `plainto_tsquery` puede ser vacío → `@@` no matchea → rama FTS vacía; RRF sigue con vector+trigram |
| Sin embeddings (degraded) | Vector vacío/ausente como hoy; FTS+trigram siguen aportando |
| Query muy corta (1 token) | FTS suele ayudar más que trigram `%` |
| Caracteres especiales | `plainto_tsquery` los ignora de forma segura |

**Firma Go:** **no cambiar** en V1:

```go
func (r *VectorRepo) SearchHybridChunks(ctx context.Context, embedding pgvector.Vector, embeddingModel string, knowledgeIDs []uuid.UUID, query string, k int) ([]Chunk, error)
```

Opcional (solo si hace falta debug): campo `FTSScore float64` en `Chunk` — **no** en V1 salvo tests internos con SQL crudo.

---

## 6. Tests

Añadir `gratia-backend/internal/repository/vectorrepo/repo_hybrid_test.go` (integration; skip si no hay `DATABASE_URL` / Postgres — mismo patrón que otros `*_test.go` del repo).

### Casos mínimos

1. **Setup:** knowledge + 3 chunks:
   - A: texto semántico genérico (“customer acquisition channels…”)
   - B: contiene código exacto `INV-9981` / `CVE-2024-1234`
   - C: marca/vocabulario similar a B pero **sin** el código
2. **Embed** (o insertar embeddings fake de dimensión fija si el test usa modelo stub) + buscar query = el código.
3. **Assert:** chunk B aparece en top resultados hybrid; idealmente rank mejor o al menos presente vs baseline solo-vector si se puede contrastar.
4. **Filtro knowledge_ids:** segunda knowledge no contaminada.
5. **Rama vacía:** query que no matchea FTS pero sí vector → no error, resultados no vacíos si hay vecinos.

Unit puro sin PG: opcional extraer builder SQL — no obligatorio V1.

**Comando:**

```bash
cd deploy/k3s-dev && make port-forward-postgres   # si hace falta
DATABASE_URL='postgres://…' make test-db
# o:
cd gratia-backend && go test ./internal/repository/vectorrepo/ -count=1
```

---

## 7. Métricas / observabilidad (opcional V1.1)

Si se toca `metrics` en el mismo PR y cabe en ~30 LOC:

- Counter o histogram label `branch=fts` no hace falta por query.
- Suficiente: log debug en retriever con `rrf_branches=3` una vez.

**Fuera de V1:** `rag_fts_hits_total`, weights configurables.

---

## 8. Fuera de alcance (explícito)

- [ ] Metadata JSONB + filtros exactos (plan aparte; ola siguiente)
- [ ] Pesos RRF por knowledge / UI admin
- [ ] `to_tsvector('spanish'|'english')` multi-config
- [ ] `websearch_to_tsquery` / phrase search
- [ ] ParadeDB / BM25 extensión
- [ ] Wiring reranker (`PLAN_RERANKER_WIRING.md`)
- [ ] Cambiar chunking / overlap
- [ ] Graph hybrid search (`HybridSearchGraphNodes`) — **no** en este PR; solo knowledge chunks

---

## 9. Checklist de implementación

```text
[x] 1. Crear migration `migrations/00097_chunk_search_vector.sql` (up/down)
[x] 2. Migrar Postgres de pruebas; columna generada + índice GIN presentes
[x] 3. Reescribir CTE en vectorrepo.SearchHybridChunks (3 ramas)
[x] 4. Tests integración `repo_hybrid_test.go` (ID exacto fuera de pools dense/trigram + rama lexical vacía; el filtro `knowledge_id` también aplica en la rama FTS)
[x] 5. `go test ./internal/repository/vectorrepo ./internal/retrieval -count=1` (serial, Postgres local)
[~] 6. Smoke manual API/agent no ejecutado; la integración repo prueba la búsqueda exacta por ID
[x] 7. Actualizar `RAG_ARCHITECTURES_ANALYSIS.md` (lexical = trgm + FTS)
[x] 8. Mover ítem a TODO_DONE y cerrar como próxima tarea
```

---

## 10. Criterios de aceptación

- Migración reversible (`goose down` limpia columna/índice).
- Insert de chunk nuevo rellena `search_vector` sin código Go extra.
- `SearchHybridChunks` sigue misma firma; callers (`eino_adapter`) sin cambios.
- Query con token raro presente en un solo chunk → ese chunk no queda fuera del top-k por culpa de vecinos semánticos.
- Sin regresión evidente en query semántica pura (smoke: “how do we acquire customers?” sigue trayendo chunk A).
- `make test` / tests del paquete verdes con Postgres.

---

## 11. Orden relativo a otras mejoras RAG

```text
1. tsvector 3ª rama — ✅ completada 2026-10-11
2. Metadata B0+B1 (document_id, page, filter API)
3. Reranker wiring (PLAN_RERANKER_WIRING)
4. Metadata tagging B2 / auto-filter B3
```

---

## 12. Historial

| Fecha | Cambio |
|-------|--------|
| 2026-08-10 | Plan creado; marcado como próxima tarea ejecutable en `TODO.md` |
| 2026-10-11 | Implementado como tercera rama de `SearchHybridChunks`; mig. 00097, tests Postgres y documentación RAG. Smoke manual de servicio queda fuera de esta verificación. |
