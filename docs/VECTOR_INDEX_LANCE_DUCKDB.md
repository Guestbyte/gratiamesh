# Índice vectorial: PostgreSQL+pgvector, DuckDB+VSS y LanceDB

> **Estado:** recomendación (sin implementación)
> **Fecha:** 2026-10-28
> **Audiencia:** decisión de arquitectura del RAG de knowledge
> **Relacionado:** [`DUCKDB_OPPORTUNITIES.md`](DUCKDB_OPPORTUNITIES.md) · [`PLAN_VECTOR_STORE_PROVIDERS.md`](PLAN_VECTOR_STORE_PROVIDERS.md) · [`PLAN_DATA_LAYER_STORAGE.md`](PLAN_DATA_LAYER_STORAGE.md) · [`PLAN_POSTGRES_18.md`](PLAN_POSTGRES_18.md)

La pregunta es si el retrieve de knowledge puede salir de `pgvector` y leerse desde un fichero Lance o DuckDB en S3, y si Lance aporta algo que Parquet + un índice de DuckDB no cubran.

**Decisión:** el índice online del RAG sigue en PostgreSQL + pgvector. Separación física por knowledge primero **dentro de PG** (B/C). **Lance** entra como snapshot recuperable por knowledge en S3 (y solo después, si hace falta, como spill online). DuckDB+VSS no.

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
| Separación física en PG (B o C) | `M`–`L` | ~200–800 LOC | medio | migraciones, `vectorrepo`, job HNSW | search filtrado + rebuild por knowledge |
| Snapshot Lance por knowledge (§1.2) | `M` | ~300 LOC | bajo–medio | worker, `storage`, job, smoke restore | export tras reindex; restore a PG vacío; `precision@k` opcional |
| Spill Lance online (D) | `L` | ~600 LOC | medio | worker + fusión RRF en Go | solo tras snapshot estable |
| DuckDB+VSS como índice de RAG | `XL` | ~1k+ y cambio de imagen | alto | api/worker, jobs, backups, E2E | no |

---

## 8. Fuentes

- DuckDB, *Vector Similarity Search Extension* (docs current, 2026): persistencia experimental, índice residente en RAM, sin updates incrementales del índice en disco. <https://www.duckdb.org/docs/current/core_extensions/vss>
- DuckDB, *Test-Driving the Lance Lakehouse Format in DuckDB* (21 mayo 2026): extensión `lance`, scan y funciones de búsqueda. <https://duckdb.org/2026/05/21/test-driving-lance>
- LanceDB, *Lance × DuckDB* (12 enero 2026): `lance_vector_search`, `lance_fts`, `lance_hybrid_search`, dataset en `s3://`. <https://www.lancedb.com/blog/lance-x-duckdb-sql-retrieval-on-the-multimodal-lakehouse-format>
- `lancedb-go`: bindings CGO, almacenamiento local y S3. <https://github.com/lancedb/lancedb-go>
- Código: `internal/repository/vectorrepo/repo.go`, `hnsw_sql.go`; `internal/dataagent/backend_duckdb.go`; `docs/RELEASE_BINARIES.md`.
