# Índice vectorial: PostgreSQL+pgvector, DuckDB+VSS y LanceDB

> **Estado:** recomendación (sin implementación)
> **Fecha:** 2026-10-28
> **Audiencia:** decisión de arquitectura del RAG de knowledge
> **Relacionado:** [`DUCKDB_OPPORTUNITIES.md`](DUCKDB_OPPORTUNITIES.md) · [`PLAN_VECTOR_STORE_PROVIDERS.md`](PLAN_VECTOR_STORE_PROVIDERS.md) · [`PLAN_DATA_LAYER_STORAGE.md`](PLAN_DATA_LAYER_STORAGE.md) · [`PLAN_POSTGRES_18.md`](PLAN_POSTGRES_18.md)

La pregunta es si el retrieve de knowledge puede salir de `pgvector` y leerse desde un fichero Lance o DuckDB en S3, y si Lance aporta algo que Parquet + un índice de DuckDB no cubran.

**Decisión:** índice online en PostgreSQL + pgvector. Con **pocos knowledges grandes**, separación física = **HNSW parcial por `knowledge_id`** (denormalizar la columna; no particionar la tabla aún). **Lance** = snapshot/migración recuperable en S3 (float32 + manifest con gate de modelo); Parquet ZSTD solo si priorizas ~10–15 % menos disco frente a validar ANN. DuckDB+VSS no.

---

## 1. Qué hace Gratia hoy

El retrieve no es “un vector”. `SearchHybridChunks` (`gratia-backend/internal/repository/vectorrepo/repo.go`) abre una transacción, fija `hnsw.ef_search` y fusiona tres ramas con RRF (k = 60):

| Rama | Dónde | Filtro |
|------|--------|--------|
| Densa | `chunk_embeddings.embedding <=>` (coseno, pgvector) | `embedding_model` + `knowledge_id = ANY($3)` |
| Trigram | `pg_trgm` sobre `knowledge_chunks.content` | mismo `knowledge_id` |
| Léxica | `tsvector` (`simple`) + GIN | mismo `knowledge_id` |

El índice HNSW ya existe: parcial por `(embedding_model, embedding_dim)`, creado en background (`hnsw_sql.go`, `POST /api/v1/app-settings/hnsw-rebuild`). No está particionado por knowledge.

El texto del chunk, el ACL y el catálogo viven en las mismas tablas. Borrar o reindexar un documento es una transacción de Postgres.

DuckDB ya está, y no en el camino de RAG. El binario **api** es `CGO_ENABLED=0` (distroless static). El **worker** enlaza DuckDB con CGO (`//go:build duckdb`) para data agents: un fichero `.duckdb` por agente, materializado al arrancar desde Parquet/CSV o desde un `knowledge_id`, en disco local del pod (`emptyDir`), no en S3. Consultas de solo lectura. Ver `internal/dataagent/backend_duckdb.go` y `docs/RELEASE_BINARIES.md`.

SeaweedFS guarda el binario original (`knowledge/`, `userdocs/`). El embedding no está ahí: está en `chunk_embeddings`.

---

## 1.1 Separación por knowledge — lógica vs física

Hoy hay **separación lógica**, no física.

| Qué | Hoy |
|-----|-----|
| Filas | Un chunk pertenece a un `knowledge_id`. El embedding cuelga del chunk. |
| Búsqueda | `WHERE knowledge_id = ANY($3)` en las tres ramas. |
| Índice ANN | Un HNSW **parcial por `(embedding_model, embedding_dim)`**. Todos los knowledges del mismo modelo comparten el grafo. |
| Borrado | `ON DELETE CASCADE` limpia filas. El grafo HNSW no se “particiona”: se reescribe con el job de rebuild. |
| Disco / dump | Una sola tabla `chunk_embeddings` en el volumen de Postgres. |

El agente o el usuario pide “busca en esta colección”. Postgres filtra después de caminar el grafo compartido. Si la colección es pequeña frente al corpus, muchos vecinos del grafo no sirven y el recall cae. pgvector 0.8 mitiga eso con `hnsw.iterative_scan` (sigue siendo un grafo).

**Separación física** = cada knowledge tiene su propio almacén de vectores (partición, índice parcial propio, o fichero). Borrar la colección borra ese almacén. La búsqueda densa no mira vectores de otras colecciones.

### Opciones funcionales (qué ve el producto)

| Opción | Qué cambia para el usuario / operador | Separación física | Motor / formato | Complejidad |
|--------|----------------------------------------|-------------------|-----------------|-------------|
| **A. Como hoy + `iterative_scan`** | Mejor recall al filtrar por colección. Misma UI, mismo backup. | No | pgvector (ya) | `S` |
| **B. Índice HNSW parcial por knowledge** | Cada colección grande tiene su grafo. Rebuild y borrado por colección. Sigue en la misma base. | Sí, a nivel de índice | pgvector `WHERE knowledge_id = '…'` | `M` (pocas colecciones “grandes”; un índice por UUID no escala a miles) |
| **C. Particionar `chunk_embeddings` por `knowledge_id`** | Postgres guarda cada colección en su partición. Un `CREATE INDEX` en el padre crea un HNSW por partición. Dump/vacuum/borrar se aíslan. El chat y el híbrido no cambian de contrato. | Sí, en el volumen de PG | pgvector + `PARTITION BY LIST` (o hash de pocos buckets si hay demasiados UUID) | `L` (migración, PK, joins; el embedding hoy no lleva `knowledge_id` en la fila — hay que denormalizar o particionar vía join/tabla) |
| **D. Un dataset Lance por knowledge en S3** | Vectores (y opc. blobs) fuera de Postgres. Prefijo `knowledge/{id}/index.lance`. Borrar = borrar el prefijo. Reindex = reescribir el dataset. El chat sigue citando chunks desde PG (texto/ACL) o desde el dataset. | Sí, fuera de PG | **Lance** (formato). Motor de búsqueda: LanceDB en el worker, o DuckDB + extensión `lance` | `L` |
| **E. Un `.duckdb` por knowledge con VSS** | Misma idea de “fichero por colección”, peor índice: HNSW experimental, entero en RAM, no nativo en S3. | Sí, fichero local | DuckDB+VSS | `XL` y **no recomendado** |
| **F. Parquet por knowledge** | Sirve para SQL tabular (data agent). Sin ANN usable: o scan exacto o copiar a otro motor. | Sí, objetos | Parquet + DuckDB | Ya existe para data agents; **no** para RAG denso |

### Qué motor / formato usar si quieres separación física

1. **Sigue en Postgres y solo quieres aislamiento del grafo ANN** → opción **B** (pocos knowledges enormes) o **C** (muchos, con diseño de particiones). Mejor motor: **pgvector**. Sin segundo stack, sin CGO en el api, híbrido intacto.
2. **Quieres sacar el peso de los vectores del volumen de Postgres / dump** → opción **D**. Mejor formato: **Lance**, un dataset por `knowledge_id` en SeaweedFS. No Parquet (no lleva índice ANN). No DuckDB+VSS (persistencia experimental, RAM, un escritor local).
3. **Solo SQL sobre tablas** → Parquet + DuckDB del data agent (ya). No confundir con el índice del chat.

Regla práctica: separación física **dentro de PG** (B/C) mientras el problema sea recall o mantenimiento del índice; **Lance en S3** (D) cuando el problema sea tamaño de `chunk_embeddings`, multimodal, o coste de backup. No hace falta cambiar el motor del chat para “tener un fichero por knowledge”: primero B o C.

---

## 1.2 Cómo sacar partido de Lance sin mover el índice online

La combinación que más valor da con menos riesgo:

1. **Online:** pgvector (hoy + A; B o C cuando haga falta aislamiento físico).
2. **Offline / S3:** snapshot recuperable por knowledge en formato Lance.

Lance aquí no responde el chat. Es el artefacto versionado que el worker escribe a SeaweedFS. El índice que sirve el api sigue en Postgres.

### Qué resuelve el snapshot (y qué no)

| Caso de uso | ¿Lance snapshot? | Notas |
|-------------|------------------|-------|
| Restaurar una colección sin re-embeber (caro en tokens/tiempo) | Sí | Restore → `COPY`/`INSERT` a `chunk_embeddings` (+ chunks si van en el dataset) |
| Eval reproducible (`precision@k` contra un corpus fijo) | Sí | Mismo dataset, misma versión Lance |
| Archivar un knowledge frío y borrarlo de PG | Sí | El original en S3 ya está; el snapshot guarda vectores + ids |
| Acelerar el `pg_dump` global | Parcial | Solo si después se puede **excluir** o no reconstruir embeddings desde el dump; el dump de catálogo/ACL sigue siendo `pg_dump` ([`BACKUP_POLICY.md`](BACKUP_POLICY.md)) |
| Sustituir el backup de Postgres | No | Chats, jobs, RBAC, Bifrost no van en el dataset |
| RAG online desde el fichero | No (aún) | Eso es la opción D; otro salto |

### Por qué Lance y no otro formato para ese snapshot

| Formato | Recuperar a PG | Consultar ANN sin rehidratar | Versiones / time travel | Encaje worker |
|--------|----------------|-----------------------------|-------------------------|---------------|
| **Lance** | Sí (Arrow → filas) | Sí (DuckDB `lance_*` o LanceDB) | Sí (MVCC del dataset) | CGO en worker, escribe a `s3://` |
| Parquet | Sí | No (scan exacto o reindex) | No nativo | DuckDB ya lo escribe |
| `pg_dump` de partición | Sí | No | Un fichero por dump | Ops, no producto |
| `.duckdb` + VSS | Frágil | Experimental | Fichero monolítico | Un escritor local; malo en S3 |

Parquet basta si solo quieres “guardar floats y reinsertarlos”. Lance aporta: (1) poder **validar** el snapshot con una búsqueda densa sin tocar PG, (2) versiones al reindexar sin renombrar a mano, (3) camino futuro a spill online (D) sin cambiar de formato.

### Rutina mínima (producto)

```
prefijo S3:  knowledge/{knowledge_id}/snapshots/{embedding_model}/{version}.lance
trigger:     fin de reindex OK  ·  job cron nightly  ·  acción admin “snapshot”
contenido:   chunk_id, knowledge_id, embedding_model, embedding_dim, embedding, content?, ord?
metadatos:   manifest.json (model, dim, row_count, source_commit, created_at, sha)
restore:     worker lee Lance → BulkUpsertEmbeddings (+ chunks si hace falta) → encola hnsw-rebuild de esa partición/índice
```

- El **api** no abre Lance (`CGO=0`).
- Un knowledge = un árbol de objetos. Borrar la colección puede borrar el prefijo (retención aparte).
- El snapshot **no** sustituye el HNSW de PG: tras restore se reconstruye el índice parcial (B) o el de la partición (C).
- Cifrado: mismo SSE-S3 del bucket; el contenido de embeddings sigue en claro dentro del objeto (igual que en PG hoy — ver [`PLAN_DATA_LAYER_STORAGE.md`](PLAN_DATA_LAYER_STORAGE.md)).

### Orden de entrega recomendado

| Paso | Qué | Complejidad | Lance |
|------|-----|-------------|-------|
| 1 | `hnsw.iterative_scan` | `S` | no |
| 2 | Separación física en PG (B o C) | `M`–`L` | no |
| 3 | Job `knowledge_embedding_snapshot` → Lance en S3 + restore smoke | `M` | **sí** |
| 4 | UI Operate: listar / restaurar / borrar snapshots por knowledge | `M` | sí |
| 5 | (Opcional) spill online D reutilizando el mismo prefijo | `L` | sí, mismo formato |

Así Lance entra como **backup/snapshot recuperable y evaluable**, no como segundo índice de chat. La separación física en pgvector y el snapshot se refuerzan: partición o índice por knowledge hace el export/restore acotado; el dataset Lance hace el artefacto portable fuera del `pg_dump`.

---

## 1.3 Separación física en pgvector — pocos knowledges grandes

Perfil de producto asumido: **pocas colecciones, cada una grande** (manuales, corpus legales, wiki interna). No miles de tenants diminutos.

La doc de pgvector 0.8 encaja con eso: *“If filtering by only a few distinct values, consider partial indexing.”* Particionar la tabla entera por UUID es el camino cuando hay **muchos** valores; aquí sobra.

### Diseño objetivo

Un HNSW **parcial por `(knowledge_id, embedding_model, embedding_dim)`**. La query con `WHERE knowledge_id = $uuid AND embedding_model = $m` usa ese grafo. Cero vecinos de otras colecciones. Rebuild y `DROP INDEX` acotados a esa colección.

Hoy el índice es solo `(embedding_model, embedding_dim)` (`hnsw_sql.go`). El filtro de knowledge llega **después** del ANN.

### Bloqueo de schema

`chunk_embeddings` **no tiene** `knowledge_id`. Solo `chunk_id` → join a `knowledge_chunks`. Un `CREATE INDEX … WHERE knowledge_id = …` exige la columna en la misma tabla. No se puede hacer un partial HNSW sobre un join.

Paso obligatorio:

```sql
ALTER TABLE gratia.chunk_embeddings
  ADD COLUMN knowledge_id UUID REFERENCES gratia.knowledge(id) ON DELETE CASCADE;

-- backfill desde knowledge_chunks; NOT NULL después
-- índice de apoyo: (knowledge_id, embedding_model)
```

Al insertar (`BulkUpsertEmbeddings`) denormalizar el `knowledge_id` del chunk. El cascade al borrar knowledge ya limpia embeddings vía chunk; con la FK directa también se puede borrar por colección sin pasar por chunks.

### Cómo se construye el índice

Misma rutina que el rebuild actual (`POST …/hnsw-rebuild`), ampliada:

```sql
CREATE INDEX CONCURRENTLY IF NOT EXISTS chunk_emb_hnsw_<hash>
ON gratia.chunk_embeddings
USING hnsw ((embedding::vector(D)) vector_cosine_ops)
WITH (m = …, ef_construction = …)
WHERE knowledge_id = '<uuid>'
  AND embedding_model = '<key>'
  AND embedding_dim = D;
```

- Hash del nombre: `knowledge_id + model + dim` (hoy solo model+dim).
- Trigger: fin de reindex de **esa** knowledge; no rebuild global salvo admin.
- Knowledges **pequeños** (por debajo de un umbral, p. ej. &lt; 5k chunks): no crear partial; dejar el índice global por modelo + `hnsw.iterative_scan`. Evita proliferar índices vacíos.
- Knowledges **grandes** (el caso Gratia): un partial por colección.

### Query híbrida

La CTE densa debe llevar el predicado que el planner pueda igualar al índice:

- Un solo `knowledge_id` → `kc.knowledge_id = $id` **y** `ce.knowledge_id = $id` (tras denormalizar). El planner elige el partial.
- Varios IDs (`ANY($3)`, agente con N colecciones): un partial no cubre la lista. Opciones:
  1. `UNION ALL` de un ANN por id (N partials) + RRF después — correcto si N es 2–5.
  2. Caer al índice global por modelo + `iterative_scan` + filtro `ANY` — correcto si N es grande.
- `knowledgeIDs IS NULL` (búsqueda sin filtro): índice global por modelo; no se crea un partial “para todos”.

Mantener **dos clases de índice**: global `(model, dim)` para el path multi-colección / sin filtro, y partials por knowledge grande. El job de rebuild lista targets `(knowledge_id, model, dim)` con `COUNT(*) >= umbral`, más los globals `(NULL, model, dim)`.

### Por qué no particionar la tabla (en este perfil)

| | Partial HNSW (B) | `PARTITION BY LIST (knowledge_id)` (C) |
|--|------------------|----------------------------------------|
| Encaje “pocos grandes” | Sí — lo que recomienda pgvector | Sobredimensionado |
| Migración | `ADD COLUMN` + backfill + índices | Reescribir tabla, PK compuesta, detach/attach |
| Agente multi-knowledge | UNION de pocos partials o global | Merge Append de particiones |
| Complejidad | `M` | `L`–`XL` |
| DROP colección | `DROP INDEX` + `DELETE` filas | `DETACH` + `DROP` partición (más limpio en disco) |

Con pocas colecciones grandes, **B gana**. C solo si más adelante el vacuum/dump de la tabla única sigue doliendo con 1–2 corpus enormes.

### Complejidad B

| Pieza | Cambio |
|-------|--------|
| Migración Goose: columna + backfill | ~50 LOC SQL |
| `BulkUpsertEmbeddings` + callers | denormalizar `knowledge_id` |
| `hnsw_sql.go` / ensure: targets por knowledge | umbral + nombre de índice |
| `SearchHybridChunks`: predicado en `ce` + path 1-id vs N-ids | `S`–`M` |
| Job rebuild al cerrar reindex de una knowledge | cablear |
| Tests: EXPLAIN usa partial; multi-id no rompe | integration |

Total orientativo: **`M` / ~300–500 LOC** / riesgo medio (planner + prepared statements: el predicado del partial debe ser visible en el plan; evitar generic plans que pierdan la igualdad con el UUID).

---

## 1.4 Tamaño del snapshot: Lance vs Parquet vs DuckDB

Los embeddings float32 **casi no comprimen**. El tamaño lo marca `N × dim × 4` bytes, no el contenedor.

Fórmula: `bytes ≈ rows × dim × 4` (+ ids/texto). Ejemplos:

| Corpus | Dim | Raw float32 | Orden de magnitud |
|--------|-----|-------------|-------------------|
| 100k chunks | 1536 | ~586 MiB | un knowledge mediano |
| 1M chunks | 1536 | ~5.7 GiB | knowledge grande |
| 1M chunks | 768 | ~2.9 GiB | modelos más pequeños |

Benchmark público (10k × 1536, feb 2026): Lance **58.67 MB** ≈ Parquet LIST sin comprimir **58.65 MB**. Parquet LIST + byte-stream-split + ZSTD baja a **~50.8 MB** (~13 % menos). Lance gana en write/read de vectores; no en footprint raw. Fuentes: gist vector-test; discusión lance#3705 (“no compression of vector embeddings” en formatos 2.0/2.1); Lance v2.2 comprime mejor **texto/blobs**, no milagros en float32.

| Formato | Tamaño relativo (solo vectores f32) | ANN sin restore | Restore a PG | Notas |
|--------|-------------------------------------|-----------------|--------------|-------|
| Parquet f32 + ZSTD | **Más compacto** (~0.85–0.95×) | No | Sí | Mejor si el artefacto es solo archivo muerto |
| Lance f32 (datos) | ~1.0× raw | Sí (con índice IVF-PQ aparte) | Sí | Versiones; camino a spill |
| Lance + IVF-PQ (índice) | Códigos PQ ≪ f32 (orden 10–30× menos en el índice) | Sí | El índice PQ **no** restaura float32 fiel | PQ es para buscar, no para rehidratar PG |
| DuckDB `.duckdb` (+ VSS) | ≥ raw + overhead de base | Experimental | Posible | Fichero monolítico; malo como objeto S3 versionado |
| `pg_dump` custom de filas | Similar a COPY | No | Sí | Ops, no producto |

**Para snapshot recuperable (rehidratar PG sin re-embeber):** hace falta **float32 (o float16) completo**. Ahí Parquet ZSTD es un poco más pequeño; Lance cuesta ~igual y aporta validación ANN + versionado + migración (más abajo).

**Recomendación de artefacto:**

1. **Payload canónico:** Lance (o Parquet si se prioriza solo tamaño) con columnas float32 + ids + `embedding_model` + `embedding_dim` + manifest.
2. **No** sustituir el payload por solo IVF-PQ: no se puede restaurar el vector exacto a pgvector.
3. Opcional: segundo objeto “index-only” Lance con PQ para eval/búsqueda fría — no es el restore.
4. DuckDB compactado: no aporta frente a Parquet para este uso; añade CGO y un formato menos portable entre entornos.

Si el texto del chunk va en el snapshot, Lance v2.2 puede ganar a Parquet en la parte textual; los MiB dominantes siguen siendo los vectores.

---

## 1.5 Compatibilidad del modelo de embedding

Restaurar o migrar vectores a otro knowledge / entorno **solo es seguro** si el espacio embedding es el mismo. Mezclar modelos (o la misma familia con distinta dimensión) corrompe el ANN en silencio: cosenos entre vectores de espacios distintos.

### Qué ya fija Gratia

- Cada knowledge tiene `embedding_llm_id` (migración 00010 / 00029).
- `chunk_embeddings.embedding_model` = `StorageKey` (`provider/model`, a veces con sufijo).
- `embedding_dim` se guarda por fila.
- Un agente con varias colecciones exige el **mismo** `StorageKey` (`ResolveForAgentKnowledge`).

### Contrato del snapshot (manifest)

```json
{
  "schema_version": 1,
  "knowledge_id_source": "…",
  "embedding_model": "openrouter/openai/text-embedding-3-small",
  "embedding_dim": 1536,
  "distance": "cosine",
  "row_count": 125000,
  "content_included": true,
  "created_at": "…",
  "content_sha256": "…"
}
```

Reglas al **restore / import**:

1. Resolver el `embedding_llm_id` destino → `StorageKey` + dim esperada (probe o metadata del LLM).
2. Si `manifest.embedding_model != StorageKey` **o** `manifest.embedding_dim != dim` → **rechazar** (HTTP 409 / error de job). No re-embeber en silencio.
3. Si el destino no tiene ese LLM: o el operador lo crea/apunta, o el import solo materializa vectores y deja `embedding_llm_id` pendiente hasta bind — la búsqueda densa no se habilita hasta el bind compatible.
4. Cambiar el embedding LLM de un knowledge en UI = invalidar snapshots previos de ese modelo (o marcarlos `stale`); reindex genera un snapshot nuevo con otra clave de path (`…/snapshots/{model}/…`).

El path S3 ya particiona por modelo: un knowledge puede tener snapshots de modelos viejos tras un cambio de embedder; el restore elige versión + modelo explícitos.

---

## 1.6 Migración de knowledges entre entornos Gratia (sin re-embeber)

Sí, con el mismo artefacto de snapshot. Lance (o Parquet f32) es el vehículo; pgvector en el destino vuelve a ser la fuente online.

```
Entorno A                          Entorno B
─────────                          ─────────
knowledge + chunks + embeddings
        │
        ▼
export job → Lance + manifest
        + copia objetos originales (knowledge/… en SeaweedFS)
        │
        ▼ transfer (S3 sync / bundle)
        │
        ▼
import job → crea knowledge (nuevo UUID)
           → inserta chunks (nuevos UUIDs o remap)
           → BulkUpsertEmbeddings (mismos vectores)
           → bind embedding_llm compatible (gate §1.5)
           → rebuild HNSW partial de esa knowledge
           → (opc) copia originales a storage_key nuevos
```

### Qué hay que remapear

| Campo | Tratamiento |
|-------|-------------|
| `knowledge.id` | Nuevo UUID en B (o allowlist de “mismo id” en clones controlados) |
| `chunk.id` | Nuevos UUIDs; tabla de mapa viejo→nuevo en el job, o ids estables en el Lance |
| `embedding` | **Idéntico** byte-a-byte / float |
| `embedding_model` / dim | Iguales; gate estricto |
| `embedding_llm_id` | FK local: emparejar por `StorageKey` del LLM en B |
| Objetos S3 originales | Copiar y reescribir `storage_key`; sin eso hay texto/chunks pero no el binario |
| ACL / owner | Recrear en B; no viaja en el Lance de vectores |

### Sin re-embeber — cuándo se cumple

- Manifest compatible (§1.5).
- Vectores float completos en el artefacto (no solo PQ).
- Mismo espacio: mismo modelo lógico y dimensión. Un “text-embedding-3-small” en A vía OpenRouter y el mismo id en B cuenta como compatible si el `StorageKey` normalizado coincide.
- Si B no puede resolver ese modelo en Bifrost, los vectores pueden cargarse pero el **query embedding** de búsquedas nuevas fallará hasta configurar el LLM — el import debe dejarlo explícito (`status=needs_embedding_llm` o similar).

### Lance vs Parquet para migración

Ambos sirven para “copiar floats”. Lance gana si quieres: (1) smoke de ANN en B **antes** de escribir PG, (2) versionar exports, (3) un solo formato hacia spill futuro. Parquet ZSTD gana ~10–15 % de disco en el bundle. Producto: **Lance como formato de bundle de knowledge**; Parquet solo si el operador exige máximo compactado y acepta no validar ANN en frío.

Complejidad del flujo export/import entre entornos: **`L` / ~600–900 LOC** (job + manifest + remap UUIDs + storage copy + UI Operate) / riesgo medio (gate de modelo, ACL, objetos huérfanos).

---

## 2. Qué cambiaría “retrieve desde un fichero”

La presión es real. `chunk_embeddings` es de lo que más pesa en el clúster: alarga `pg_dump`, vacuum y el backup, y duplica el documento (objeto S3 + texto + vector). Un dataset por knowledge en el bucket aísla el coste y el borrado.

Eso no convierte el fichero en el índice del chat.

1. **Réplicas.** El chat lo sirve el api. Un fichero local lo ve un solo pod. N réplicas necesitan un almacén compartido (Postgres, o un objeto en S3 que cada pod sepa abrir).
2. **Binario.** LanceDB Go (`lancedb-go`, línea 0.1.x) y DuckDB son CGO. Meter cualquiera de los dos en el api rompe la imagen distroless static. El patrón que ya funciona es: el worker escribe e indexa; el api no abre el motor.
3. **Híbrido.** Si el vector se va y el trigram/FTS se quedan, la CTE única desaparece. La fusión pasa a Go (dos top-k, mismo RRF). Si el léxico también se va, hay un segundo stack (Tantivy dentro de Lance, o FTS de DuckDB) que mantener al lado de `pg_trgm`.
4. **Escritura.** El reindex es un job del worker mientras el api responde. Hace falta un solo escritor, o un dataset inmutable por versión de índice. Un fichero DuckDB no admite varios escritores. Un dataset Lance en S3 sí tiene transacción, y en SeaweedFS paga muchos GET/PUT de fragmentos.

---

## 3. Los tres motores

### 3.1 PostgreSQL + pgvector (lo que ya corre)

HNSW en proceso de Postgres, filtro SQL, join con el chunk, backup y réplica iguales que el resto de los datos. La imagen pin es `pgvector/pgvector:0.8.6-pg18`.

Límite práctico citado en [`PLAN_VECTOR_STORE_PROVIDERS.md`](PLAN_VECTOR_STORE_PROVIDERS.md): del orden de 10M vectores antes de que el HNSW y el tamaño de la tabla manden. El target de Gratia (integradores, edu, ONG) está por debajo.

Hueco concreto, y barato: el HNSW es global por modelo, y la query filtra por `knowledge_id` después. En un corpus grande con un knowledge pequeño, el índice devuelve vecinos que el filtro tira. pgvector 0.8 resuelve eso con `hnsw.iterative_scan` (`strict_order` o `relaxed_order`) en la misma transacción que `hnsw.ef_search`. Gratia todavía no lo fija. Eso es un cambio local en `vectorrepo`, no un motor nuevo.

### 3.2 DuckDB + extensión VSS

VSS añade un HNSW (usearch) sobre columnas `FLOAT[]` / `ARRAY`. La documentación vigente de DuckDB dice, literal, que no se use la persistencia en producción:

- Por defecto el HNSW solo se crea en una base **en memoria**.
- En disco hace falta `SET hnsw_enable_experimental_persistence = true`. El WAL de los índices de extensión no está cerrado: un cierre sucio puede corromper el índice o perder datos.
- No hay actualización incremental del índice persistido. Cada checkpoint reescribe el índice entero. Al reabrir, se deserializa entero a RAM.
- El índice no está buffer-managed: **tiene que caber en RAM**, y ese tamaño no cuenta para `memory_limit`.
- Los deletes se marcan; hay que `PRAGMA hnsw_compact_index` o recrear el índice.
- Solo `FLOAT` 32-bit.

Fuente: [Vector Similarity Search Extension](https://www.duckdb.org/docs/current/core_extensions/vss) (DuckDB Foundation, 2026).

El fichero `.duckdb` no es un objeto de lago. DuckDB lee Parquet en S3 (`httpfs`) con pushdown, pero el HNSW no vive dentro del Parquet: vive en el fichero de la base, en POSIX local. Copiar ese fichero al bucket y abrirlo desde cada réplica no es un modo soportado, y la carga a RAM en cada arranque es el coste.

Encaja en un lote: cargar un corpus, construir el índice, correr una evaluación, tirarlo. No encaja en un knowledge que se reindexa mientras hay chat, ni en varias réplicas del api.

`DUCKDB_OPPORTUNITIES.md` (junio 2026) decía que DuckDB no tenía HNSW. Ya lo tiene, y sigue sin ser un índice de servicio. Las tres oportunidades de aquel documento (SQL sobre Parquet/CSV, text-to-SQL a warehouses, OLAP de `usage_log`) no cambian: no usan VSS.

### 3.3 LanceDB / formato Lance

Lance es columnar (Arrow), como Parquet, con tres cosas que Parquet no tiene: acceso aleatorio, versiones (MVCC, time travel) e índices secundarios al lado de los datos (IVF-PQ, variantes HNSW, FTS, btree, bitmap). Una fila puede llevar texto, metadata, el embedding y el blob (imagen, audio) sin una segunda base.

El índice ANN está pensado para disco y para object storage: en IVF-PQ los centroides caben en RAM y los códigos se leen del objeto. No exige el grafo HNSW entero en memoria, que es el techo de VSS.

DuckDB puede usarlo sin convertirse en el índice. La extensión `lance` (anunciada por DuckDB el 21 de mayo de 2026, y por LanceDB el 12 de enero de 2026) deja `lance_vector_search`, `lance_fts` y `lance_hybrid_search` como funciones SQL, con el trabajo empujado a Lance. DuckDB sigue siendo el motor de la consulta; Lance es el almacén. Eso cabe en el worker, que ya tiene CGO, y no obliga a enlazar Lance en el api.

Límites para Gratia:

- Cliente Go oficial por CGO y binario nativo (`lancedb-go` 0.1.x, 2025–2026). Mismo corte api/worker que DuckDB.
- En S3-compatible (SeaweedFS: `allow_http`, path-style) funciona, y es hablador: muchos fragmentos pequeños. Bien para un dataset grande de lectura; caro si cada reindex de un PDF de 20 páginas reescribe el dataset.
- El FTS de Lance es otro léxico (Tantivy). No reemplaza `pg_trgm` ni el `tsvector` `simple` que ya usa el híbrido.
- Licencia del formato y de LanceDB OSS: Apache-2.0. El servicio LanceDB Enterprise es otro producto; no hace falta.

---

## 4. Comparación

| | PostgreSQL + pgvector | DuckDB + VSS | LanceDB |
|--|----------------------|--------------|---------|
| Papel | OLTP + índice online | OLAP in-process | Lago columnar con ANN |
| Dónde vive el índice | Tabla, compartida por todas las réplicas | Fichero local o RAM del proceso | Dataset (directorio) en disco o `s3://` |
| HNSW en producción | Sí (pgvector 0.8.6, ya cableado) | Experimental; la doc desaconseja persistirlo | IVF-PQ / IVF-HNSW en el formato, pensado para disco |
| RAM del índice | Buffer de Postgres | El índice entero, fuera de `memory_limit` | Centroides; el resto se lee del objeto |
| Filtro por knowledge | SQL en la misma CTE | SQL, si el texto está copiado dentro | Predicado sobre la columna, o un dataset por knowledge |
| Híbrido vector + léxico | RRF en una CTE (vector + trigram + FTS) | SQL, sin `pg_trgm` | `lance_hybrid_search` (vector + FTS Tantivy), no trigram |
| Multimodal (blob + vector) | El binario está en S3; el vector en PG | El blob no es el punto fuerte | Una fila: blob, texto, embedding |
| Escritores | Postgres | Uno | Uno recomendado; transacción por versión |
| Cabe en el api `CGO=0` | Sí | No | No |
| Sustituye a Parquet | No | No; lee Parquet, el índice no va dentro | Sí, cuando hace falta ANN o acceso aleatorio |
| Encaje Gratia hoy | Índice del chat | Data agents tabulares, sin VSS | Spill futuro, worker, un knowledge |

No hay cifras de latencia medidas en este clúster. La tabla es de encaje, no un benchmark.

---

## 5. Parquet, Lance y el índice de DuckDB no son lo mismo

| Necesidad | Formato |
|-----------|---------|
| `SUM` / `GROUP BY` sobre un CSV o un Parquet de ventas | Parquet (o CSV) leído por el DuckDB del data agent. Ya es el diseño de `backend_duckdb.go`. |
| Vecino más cercano sobre millones de embeddings, con el dato en S3 | Lance. Parquet obligaría a un scan o a copiar los vectores a una tabla DuckDB y construir un HNSW que luego vive en RAM. |
| KNN exacto de un data agent pequeño (decenas de miles de filas) | `array_cosine_distance` en DuckDB, sin VSS. Exacto, y no arrastra el flag experimental. |
| Retrieve del chat, con cita al chunk y filtro de colección | pgvector + la CTE híbrida. |

Lance compite con Parquet en el lago. No compite con Postgres en la fila de chat, el job o el permiso.

---

## 6. Oportunidades de Lance, en orden

1. **Nada en el hot path.** El HNSW parcial y la CTE híbrida cubren el RAG de texto. El siguiente ajuste, si un knowledge grande pierde recall por el filtro, es `hnsw.iterative_scan` en `SearchHybridChunks`. Complejidad `S` / ~20 LOC / riesgo bajo / `vectorrepo` / el test híbrido existente.

2. **Snapshot Lance por knowledge en S3 (§1.2).** Job de export/restore. Online sigue en pgvector. Complejidad `M`. Es el primer uso productivo de Lance.

3. **Spill opt-in (D), solo si el snapshot ya existe y el tamaño de PG sigue doliendo.** Reutilizar el mismo prefijo; el worker sirve la densa de esa colección. Complejidad `L`.

4. **No usar Lance como Parquet de los data agents.** Una agregación no gana nada con un índice vectorial.

5. **No activar VSS en el data agent** “por si hay embeddings”. Por debajo de ~100k filas el scan exacto basta. Por encima, el sitio del índice es Lance o pgvector, no el flag experimental.

---

## 7. Recomendación

Seguir con **un solo índice online: PostgreSQL + pgvector**. El diferencial del RAG de Gratia es la fusión híbrida y el filtro por colección dentro de la misma transacción, no el algoritmo ANN.

DuckDB se queda donde está: SQL sobre ficheros tabulares y, si algún día hace falta, cliente SQL de un dataset Lance. **VSS no se enciende en producción.**

Lance se reserva como **formato de spill del worker**, un dataset por knowledge en SeaweedFS, el día que el tamaño o el multimodal lo justifiquen. No como provider número nueve al lado de Qdrant y Milvus (ese catálogo de [`PLAN_VECTOR_STORE_PROVIDERS.md`](PLAN_VECTOR_STORE_PROVIDERS.md) §3 sigue sin construirse, y no es el siguiente paso).

| Ítem | Complejidad | Cambio | Riesgo | Superficie | Verificación |
|------|-------------|--------|--------|------------|--------------|
| Dejar pgvector como índice del chat | — | 0 | bajo | — | ya cubierto por `vectorrepo` + retrieval |
| `hnsw.iterative_scan` en la CTE híbrida | `S` | ~20 LOC | bajo | `vectorrepo` | test híbrido con filtro que deja fuera a los vecinos globales |
| HNSW parcial por knowledge (§1.3) | `M` | ~300–500 LOC | medio | migración `knowledge_id`, `vectorrepo`, rebuild | EXPLAIN usa partial; multi-id OK |
| Snapshot Lance + gate modelo (§1.2, §1.5) | `M` | ~300 LOC | bajo–medio | worker, manifest, storage | restore rechaza model/dim mismatch |
| Migración entre entornos (§1.6) | `L` | ~600–900 LOC | medio | export/import, remap UUID, S3 copy | import sin re-embed; search OK tras bind LLM |
| Spill Lance online (D) | `L` | ~600 LOC | medio | worker + RRF en Go | tras snapshot estable |
| DuckDB+VSS como índice de RAG | `XL` | ~1k+ | alto | — | no |

---

## 8. Fuentes

- DuckDB, *Vector Similarity Search Extension* (docs current, 2026): persistencia experimental, índice residente en RAM, sin updates incrementales del índice en disco. <https://www.duckdb.org/docs/current/core_extensions/vss>
- DuckDB, *Test-Driving the Lance Lakehouse Format in DuckDB* (21 mayo 2026): extensión `lance`, scan y funciones de búsqueda. <https://duckdb.org/2026/05/21/test-driving-lance>
- LanceDB, *Lance × DuckDB* (12 enero 2026): `lance_vector_search`, `lance_fts`, `lance_hybrid_search`, dataset en `s3://`. <https://www.lancedb.com/blog/lance-x-duckdb-sql-retrieval-on-the-multimodal-lakehouse-format>
- `lancedb-go`: bindings CGO, almacenamiento local y S3. <https://github.com/lancedb/lancedb-go>
- Código: `internal/repository/vectorrepo/repo.go`, `hnsw_sql.go`; `internal/dataagent/backend_duckdb.go`; `docs/RELEASE_BINARIES.md`.
