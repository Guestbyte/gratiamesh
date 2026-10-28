# DuckDB en GratiaMesh — análisis de oportunidades

> **Estado:** análisis (sin plan de acción)
> **Fecha:** 2026-06-29
> **Vector / RAG:** no usar la extensión VSS como índice de knowledge. Decisión y comparación con Lance y pgvector en [`VECTOR_INDEX_LANCE_DUCKDB.md`](VECTOR_INDEX_LANCE_DUCKDB.md) (2026-10-28).
> **Audiencia:** decisiones de arquitectura OSS / agente IA
> **Relacionado:** [`ARCHITECTURE.md`](../ARCHITECTURE.md) §1 (principios), [`AGENTS.md`](../AGENTS.md) §1–§7, [`docs/RAG_ARCHITECTURES_ANALYSIS.md`](RAG_ARCHITECTURES_ANALYSIS.md) §RAG Estructurado, [`docs/KNOWLEDGE_SOURCES_PLAN.md`](KNOWLEDGE_SOURCES_PLAN.md), [`docs/EINO_RESEARCH_AND_PLAN.md`](EINO_RESEARCH_AND_PLAN.md) §E5, [`TODO.md`](../PUBLIC_ROADMAP.md).

---

## Resumen ejecutivo

DuckDB es un motor SQL analítico in-process, columnar, OLAP-optimized, OSS Apache-2.0. No es un reemplazo de PostgreSQL ni de SeaweedFS, pero cubre tres huecos concretos que GratiaMesh **no cierra** con el stack actual:

1. **SQL sobre knowledge files tabulares (Parquet/CSV/JSONL en S3)** — explotar la estructura de los datos que hoy se pierde al pasar por Tika → chunks → embeddings.
2. **Text-to-SQL sobre data warehouses externos** — Snowflake/BigQuery/Databricks sin construir un conector por proveedor.
3. **OLAP in-process sobre datos propios** — agregaciones pesadas sobre `usage_log` / `chat_messages` que PostgreSQL resuelve caro y lento.

Las tres oportunidades comparten la misma **garantía arquitectónica**: DuckDB queda como **capa analítica adyacente** (in-process), PostgreSQL sigue siendo el único datastore transaccional. No rompe el principio "PostgreSQL único" del `AGENTS.md` §1 porque los datos primarios siguen en PG; DuckDB solo lee proyecciones o ficheros externos.

**Sinergia con `background_jobs`:** la cola persistente del monolito (`background_jobs` + SKIP LOCKED + DLQ) cubre todo el trabajo async de DuckDB (refresh nightly, introspección al subir, cache de queries pesadas) **resolviendo gratis el problema de HA multi-réplica** que tenía la Opción A in-process. Ver la sección "Coordinación con `background_jobs`" para el desglose por caso de uso.

---

## Estado actual del stack (lo que ya cubre cada capa)

| Capa | Tecnología | Cubre | Hueco que deja |
|------|-----------|-------|----------------|
| Datos + vectores + cola | PostgreSQL 17 + pgvector + pg_trgm | CRUD, búsqueda híbrida RRF, `usage_log`, `chat_messages`, embedding store | OLAP columnar sobre millones de filas; agregaciones pesadas; SQL sobre ficheros externos sin cargar a memoria |
| Knowledge extraction | Tika → chunk 800/100 → embed | PDF/DOCX/HTML/imagenes/CSV/XLSX | Pierde estructura tabular: columnas, tipos, joins, particiones. Solo lo embebe y lo indexa por similitud. |
| Object storage | SeaweedFS (S3-compatible) | Knowledge sources, branding, adjuntos | Sin querying in-place sobre Parquet/CSV/JSONL ya en el bucket |
| Datasources | `internal/datasources/` (probe.go + git/s3/drive) | Conexión a SQL sources externos con probe | Sin Text-to-SQL real (TODO L70, `docs/RAG_ARCHITECTURES_ANALYSIS.md` §RAG Estructurado). Snowflake/BigQuery/Databricks pendientes. |
| Tools (agentes) | `internal/tools/{graph,search}.go` + MCP | GraphRAG (mutate/traverse) + tools externos | Ningún tool OLAP. Nada para "pregunta sobre tu CSV de 2 GB sin cargarlo entero". |
| Background jobs | `background_jobs` + DLQ + reaper | Cola durable con SKIP LOCKED | Sin un runner analítico periódico (cohorts, p95, drift detection). |
| Usage / métricas | `usage_log` + `metrics/*.go` + Prometheus `/metrics` | KPIs en tiempo real + counters | Agregaciones sobre grandes volúmenes (`recent_activity` 90d, cohort retention, top-N por ventana larga) son lentas en PG. |

---

## Por qué DuckDB encaja (y por qué no rompe los principios)

DuckDB en 2026 es un motor maduro (v1.2+) con:

- **OSS Apache-2.0**, mismo license que el resto de la stack.
- **Binding Go oficial** (`github.com/marcboeker/go-duckdb`, ~3 años de estabilidad).
- **Lectura nativa de Parquet/CSV/JSONL** sin ETL intermedio.
- **Extensiones `httpfs` + `aws`** que permiten `SELECT * FROM read_parquet('s3://bucket/key')` con predicate pushdown sobre S3 (filtros se aplican antes de transferir).
- **Cliente SQL excelente contra warehouses analíticos** (drivers oficiales Snowflake, BigQuery, Databricks, MotherDuck).
- **In-process o fichero local** → no añade un servicio distribuido que mantenga estado autoritativo.
- **OLAP columnar + vectorizado** → 10–100× más rápido que PG para agregaciones sobre >1M filas.

Por qué **no** reemplaza lo que ya tienes:

- No es transaccional (no reemplaza `usage_log` ni `chat_sessions` ni `background_jobs`).
- No es concurrente multi-writer (no sirve como datastore compartido).
- La extensión VSS añade HNSW, pero la persistencia es experimental y el índice tiene que caber en RAM. No es un sustituto de pgvector; ver [`VECTOR_INDEX_LANCE_DUCKDB.md`](VECTOR_INDEX_LANCE_DUCKDB.md).
- No es server-side (si quieres servir queries analíticas a varios procesos, necesitas sidecar o replicar el fichero).
- Es OLAP, no OLTP: consultas que tocan una fila son **más lentas** que en PG.

**Conclusión:** encaja como **capa de proyección analítica**, no como datastore. Cumple el principio "PG único" del `AGENTS.md` §1 porque DuckDB nunca es la fuente de verdad — o lee ficheros externos (casos 1 y 2) o lee proyecciones explícitas de tablas PG (caso 3), sin reemplazar nada.

---

## Oportunidad 1 — SQL sobre knowledge files tabulares (Parquet/CSV/JSONL en S3)

### Qué problema resuelve

Hoy GratiaMesh trata todos los knowledge sources igual: Tika extrae texto plano → chunker 800/100 → embeddings → pgvector. Esto funciona para PDFs y HTML, pero **destruye información estructural** en datasets tabulares:

- Un CSV con 50 columnas y 5M filas → se convierte en N chunks de texto (`"col1: value, col2: value..."`) que el agente no puede consultar como tabla.
- Un XLSX con varias hojas → se aplana en texto; pierde la noción de hoja, fórmulas, relaciones entre tablas.
- Un Parquet particionado por fecha → se carga como texto y se pierde el partitioning.

El agente termina haciendo "búsqueda por similitud" sobre lo que era una query SQL obvia. Coste: latencia, gasto de tokens del LLM (rellenar contexto), y respuestas imprecisas cuando la pregunta es analítica.

### Cómo DuckDB cambia esto

DuckDB lee Parquet/CSV/JSONL directamente desde S3 (vía extensión `httpfs` + `aws`) con predicate pushdown: los filtros WHERE se aplican antes de transferir datos, así que solo llegan las filas que coinciden.

**Caso de uso representativo:**

> Un usuario sube `ventas_2025.parquet` (500 MB, particionado por mes) a un knowledge de tipo `parquet`. Pregunta al agente: *"¿Cuál fue el total de ventas de la región EMEA en Q4, excluyendo devoluciones?"*
>
> **Hoy (GratiaMesh actual):** Tika extrae texto plano → 8.000 chunks → embeddings → RRF → top-K al LLM → respuesta aproximada con riesgo de alucinar números.
>
> **Con DuckDB:** el agente reconoce la pregunta como analítica (heurística: contiene agregaciones, rangos, filtros numéricos) → genera SQL `SELECT SUM(amount) FROM read_parquet('s3://gratia/ventas_2025.parquet') WHERE region='EMEA' AND quarter=4 AND type='sale'` → DuckDB ejecuta con pushdown sobre S3 → devuelve el número exacto + las filas top-K como evidencia → el LLM redacta la respuesta citando el resultado.

### Encaje con lo que ya existe

- **Knowledge source model**: encaja como nuevo `source_type = 'parquet'` (o `csv-tabular`). Migración Goose añade la columna/atributo; sin romper `files`, `s3`, `drive`, `git`, `web`, `rss`, `graph`, `microsoft365` actuales.
- **Pipeline de extracción**: Tika se mantiene para PDF/HTML/DOCX. Los nuevos tipos `parquet`/`csv-tabular` saltan Tika y registran `s3_key + schema_inferido + row_count + last_refreshed_at` directamente.
- **Tools de agente**: nuevo tool `internal/tools/parquet_query.go` que expone `query_parquet(knowledge_id, sql, limit)` con validación de SQL (read-only, LIMIT obligatorio ≤10k, sin ATTACH/DETACH) — mismo patrón de seguridad que `internal/datasources/probe.go` ya hace.
- **Storage**: cero impacto en SeaweedFS. Los Parquet/CSV siguen donde están; DuckDB los lee in-place.

### Cuándo aporta valor

- Datasets tabulares ≥50 MB donde la pregunta típica es "filtrar / agrupar / unir" (no búsqueda libre).
- Onboarding de datos analíticos sin pasar por Tika.
- Auditoría: el agente puede devolver el SQL exacto ejecutado (vs el chunk textual), más defendible en entornos regulados.

### Limitaciones honestas

- Solo sirve para **preguntas analíticas estructuradas** — para búsqueda libre sigue ganando RAG vectorial.
- Necesita una heurística de routing: ¿cuándo el agente decide usar SQL vs RAG? Hoy no existe; habría que añadirla en el middleware Eino (probablemente una `agents/routing_mode.go` paralela a `agents/rag_mode.go`).
- Validar SQL generado por LLM es **no trivial**. Los modelos actuales (incluso `minimax-m3`) producen SQL casi siempre correcto pero con bugs sutiles (joins cruzados, alias perdidos). El validador necesita AST parsing, no regex.
- Latencia de cold-start: la primera query Parquet contra S3 paga el listado del bucket y la descarga del footer (~1–3s). Queries subsiguientes con cache de metadatos caen a <500ms.

---

## Oportunidad 2 — Text-to-SQL sobre data warehouses externos

### Qué problema resuelve

`docs/RAG_ARCHITECTURES_ANALYSIS.md` línea 337 y 502 marca Text-to-SQL como **pendiente**. `TODO.md` L70 (Knowledge RAG Agéntico) y L88 (RAG Estructurado/Relacional Text-to-SQL) describen el caso: el agente recibe una pregunta de negocio → decide que necesita datos relacionales → genera SQL → ejecuta → redacta respuesta con evidencia.

Hoy GratiaMesh tiene `internal/datasources/` con `probe.go` que conecta a **Postgres y SQL Server** únicamente. Para Snowflake/BigQuery/Databricks no hay nada.

### Por qué DuckDB es el conector ideal

Construir un conector por warehouse es trabajo serio:
- Snowflake: protocolo propietario sobre HTTP, autenticación OAuth/JWT con key-pair rotation.
- BigQuery: Storage API + OAuth service account + cost-based query planning.
- Databricks: Databricks SQL endpoint + PAT/token rotation.
- MotherDuck: HTTP API.

Cada uno tiene su driver Go, su gestión de credenciales, su modelo de errores, su formato de telemetría. **Cinco conectores = cinco mantenimientos**.

DuckDB ya habla SQL con Snowflake, BigQuery, Databricks y MotherDuck a través de extensiones oficiales (mismo dialecto PostgreSQL-flavored que GratiaMesh ya soporta para el probe). La traducción queda delegada a DuckDB, que se encarga del protocolo nativo:

- `ATTACH 'snowflake://account.snowflakecomputing.com' AS sf (TYPE snowflake);` → `SELECT * FROM sf.database.schema.table;`
- `INSTALL bigquery; LOAD bigquery; ATTACH 'project=my-project' AS bq (TYPE bigquery);`
- `INSTALL databricks; LOAD databricks; ATTACH 'databricks://token@host:443' AS dbx (TYPE databricks);`

**Resultado:** un único `Engine.Query(ctx, sql)` en `internal/duckdbsvc/` sirve para los cuatro proveedores. La capa de agente no cambia.

### Encaje con lo que ya existe

- **Datasources table**: encaja como nuevo `datasource_type = 'snowflake' | 'bigquery' | 'databricks' | 'motherduck'` reutilizando la tabla `datasources` existente (que ya guarda `connection_url`, `credentials_ref`, `last_probe_at`). El `probe.go` se especializa con un `driver_duckdb.go` que delega al motor.
- **Tools**: un único tool `internal/tools/sql_query.go` que toma `datasource_id + sql` (con las mismas validaciones anti-injection que el probe) — el tool no sabe ni necesita saber qué proveedor hay detrás.
- **Routing agente**: el middleware Eino detecta pregunta analítica → elige datasource según metadatos del agente (mismo patrón que `rag_mode`) → genera SQL → ejecuta → redacta.
- **Secretos**: `internal/storage/` (S3) ya tiene el patrón de secretos. Las credenciales Snowflake/BigQuery/Databricks se guardan en una nueva tabla `datasource_credentials` o en variables de entorno según el segmento (OSS = env vars; Enterprise = vault).

### Cuándo aporta valor

- Equipos con data warehouse existente (Snowflake/BigQuery/Databricks son los 3 dominantes del mercado analítico 2026).
- Agentes que respondan preguntas tipo *"ventas Q3"* con datos reales de producción sin construir un pipeline ETL.
- Sustituye lo que el `TODO.md` L88 llama "RAG Estructurado o Relacional (Text-to-SQL / Text-to-Cypher)" sin tener que implementar Cypher por separado (Cypher se cubre más adelante con el GraphRAG MVP ya en PG).

### Limitaciones honestas

- Las extensiones DuckDB para Snowflake/BigQuery/Databricks son **más nuevas y menos battle-tested** que el core. Snowflake y BigQuery están estables; MotherDuck y Databricks han tenido regresiones en 2025–2026.
- Coste: cada `ATTACH` puede cobrar conexión permanente contra el warehouse. Para evitar conexiones zumbis, pool + close tras query, con timeout duro.
- DuckDB no abstrae el dialecto — un `SELECT TOP 10` de SQL Server no funciona igual en Snowflake. El prompt del LLM tiene que saber qué dialecto generar; mejor fijar `dialect = 'duckdb'` (que es PostgreSQL-flavored) y mapear después.
- **No sustituye al probe existente.** El probe sigue siendo útil para validar conectividad, schema discovery, latency baseline. DuckDB entra cuando ya hay un datasource saneado.

---

## Oportunidad 3 — OLAP in-process sobre datos propios

### Qué problema resuelve

`gratia.usage_log` es la fuente de verdad para tokens, latencias, costes, modelos y usuarios. Crece rápido: cada `/v1/chat/completions`, cada `agent_run`, cada request registrado suma una fila. Después de meses en producción, son decenas de millones de filas.

Las queries típicas del dashboard (`/api/v1/dashboard/stats`, `/api/v1/users/{id}/usage`, `/api/v1/llm/{id}/usage`) hacen agregaciones sobre ventanas (`GROUP BY user_id, model_id WHERE created_at > now() - interval '30 days'`). PostgreSQL las resuelve, pero con costo:

- Índices sobre `(user_id, created_at)` y `(model_id, created_at)` son útiles pero no cubren todas las combinaciones de GROUP BY.
- `recent_activity` con filtros `user + model + status` puede escanear millones de filas si la ventana es larga.
- Cohorts (retention por semana de signup), p95 latency por agente, top-N de consumo por organización — son queries que en PG tardan segundos; en DuckDB tardan milisegundos porque el engine es vectorizado y columnar.

### Cómo DuckDB cambia esto

Patrón: **replicación periódica** desde `usage_log` (PG) a un fichero `usage_log_olap.duckdb` o a DuckDB in-memory (`?memory=true`), refrescado por un job nocturno o cada N minutos. Las queries pesadas (`/usage/olap/*`) atacan DuckDB; las queries transaccionales siguen atacando PG.

**Alternativa más simple:** DuckDB in-process con attach a Postgres vía `postgres_scanner` (extensión oficial). Cero replicación; el agente de DuckDB lee directamente de PG con predicate pushdown. Trade-off: no es tan rápido como un fichero local, pero **es instantáneo** (sin ETL) y suficiente para la mayoría de queries.

### Encaje con lo que ya existe

- **`internal/metrics/`**: añadir `WriteUsageOLAP(w, query)` que escribe counters + response time específico del endpoint analítico. Cero cambio en Prometheus existente.
- **`background_jobs`**: añadir un job `usage_log_olap_refresh` (cron nightly vía `internal/jobs/scheduler.go`) que vuelca `usage_log` → `usage_log.duckdb` en SeaweedFS o en un volume. Reemplazo indoloro: si el job falla, el endpoint sigue funcionando con la última versión cacheada.
- **`internal/handlers/dashboard.go`**: nuevos endpoints `GET /api/v1/usage/olap/{cohort,top-users,p95-latency,token-drift}` que delegan a DuckDB. Mantienen la misma auth + rate limiting + observabilidad que el resto.
- **Frontend `/metrics`**: cards adicionales "OLAP" en el dashboard Segmento D (FinOps). Consumo por organización, p95 latency p99 por agente, drift detection (semana actual vs media móvil 4 semanas).

### Cuándo aporta valor

- **No aporta** si el dashboard actual responde en <100ms. Medir primero.
- **Aporta mucho** cuando hay >10M filas en `usage_log` y los usuarios del Segmento D piden cohorts/p95 que PG resuelve en >2s.
- **Aporta estructuralmente** cuando GratiaMesh se ofrece Enterprise multi-tenant: las queries OLAP por organización no pueden permitirse escanear tablas globales; necesitan proyecciones particionadas que DuckDB materializa naturalmente.

### Limitaciones honestas

- **Replicación añade un lag** entre PG y DuckDB. Para "ahora mismo, ¿cuánto llevo gastado hoy?" hay que seguir preguntando a PG. Solución: hybrid — `/usage/olap/*` para histórico/pesado, `/usage/*` existente para tiempo real.
- **In-process significa por-réplica.** Si GratiaMesh corre con N réplicas detrás de un balanceador, cada una tiene su propio DuckDB in-memory (datos potencialmente desincronizados). Para Enterprise multi-réplica, usar sidecar con fichero compartido en SeaweedFS o MotherDuck.
- **`postgres_scanner` no es gratis**: cada query paga un round-trip a PG + planificación DuckDB. Si la query no es realmente pesada, sale peor que PG directo. Hay que perfilar antes de mover nada.
- **El "lag de replicación" choca con la transparencia de FinOps**: si un usuario ve "tu consumo hoy: 0€" durante 6 horas después de su última query, va a abrir ticket. Hay que diseñar el UX explícitamente.

---

## Modo de ejecución — por qué in-process (Opción A) y cuándo migrar

Esta sección describe **cómo** correr DuckDB dentro de GratiaMesh (la pregunta del "dónde"), no el "qué" ni el "por qué" ya cubiertos arriba. Es un anexo operativo que se puede leer de forma independiente.

### El dato que condiciona la elección

`gratia-backend/Dockerfile` compila con `CGO_ENABLED=0` y produce un binario static que corre en `gcr.io/distroless/static-debian12:nonroot` (sin shell, sin gestor de paquetes, sin libs dinámicas). Esto descarta `github.com/marcboeker/go-duckdb` (el binding Go oficial) tal cual, porque requiere CGO. La consecuencia arquitectónica es que **la elección Opción A implica romper el static-build**.

No es rotura destructiva: el binario y la imagen cambian de forma conocida y reproducible. Pero hay que ser consciente antes de implementarla.

### Las tres opciones concretas de despliegue

#### Opción A — In-process dentro del binario `gratiamesh`

```
┌──────────────────────────────────────────────┐
│ Pod gratiamesh                               │
│  ┌────────────────────────────────────────┐  │
│  │ binario static-linked + DuckDB linked  │  │
│  │ CGO=1, base-debian12 (no static)       │  │
│  │  - PostgreSQL/pgx (datastore principal)│  │
│  │  - DuckDB in-process (?memory=true     │  │
│  │    o ./olap.duckdb en PVC)             │  │
│  └────────────────────────────────────────┘  │
└──────────────────────────────────────────────┘
```

- **Cómo se monta**: `go.mod` añade `github.com/marcboeker/go-duckdb`. El `Dockerfile` stage 1 pasa a `golang:1.25-bookworm` con `gcc libc6-dev` y se compila con `CGO_ENABLED=1`. El stage 3 pasa a `gcr.io/distroless/base-debian12:nonroot` (en lugar de `static-debian12`) para tener `libstdc++` y glibc disponibles en runtime.
- **API interna**: `internal/duckdbsvc/engine.go` con `Engine.Query(ctx, sql, args)` y `Engine.Exec(ctx, sql, args)`. Singleton por proceso, `db.SetMaxOpenConns(1)`.
- **Persistencia**: volumen `./.docker-volumes/duckdb/olap.duckdb` (dev) o PVC + ConfigMap (K8s). Lazy load: el binario no carga DuckDB hasta que algo llama `New()`.
- **Tamaño final**: binario ~40–55 MB (vs ~16 MB static). Imagen ~70–90 MB (vs ~40 MB). Sigue siendo un único artefacto desplegable.
- **Cambio al `AGENTS.md`**: añadir nota explícita de que el "target ~25 MB" se revisó a "~50 MB" por la introducción de DuckDB.

**Cuándo encaja:**
- Single-replica (`make dev`, K3s con un pod activo, deploy monolítico).
- Multi-réplica **solo si** las queries OLAP son one-shot sobre S3 (no comparten estado entre pods) o si la materialización se hace en un único pod vía lease / `background_jobs`.
- Cualquier entorno donde la latencia inline es preferible a un hop de red.

#### Opción B — Sidecar `pg_duckdb` en compose / K8s

```
┌────────────────────────────┐    ┌─────────────────────────────┐
│ Pod gratiamesh             │    │ Pod duckdb-olap             │
│  (static, sin CGO)         │───▶│  pgduckdb/pgduckdb:latest   │
│  pgx: postgresql://gratia  │    │  PostgreSQL protocol:5432   │
│  pgx: postgresql://duckdb  │    │  volumen DuckDB compartido  │
│     @duckdb-olap:5433      │    │  via PVC                    │
└────────────────────────────┘    └─────────────────────────────┘
```

- **Cómo se monta**: imagen `pgduckdb/pgduckdb` (extensión `pg_duckdb` compilada dentro de Postgres). Expone protocolo Postgres estándar. `gratiamesh` abre otra conexión `pgx` paralela a la de `gratia-db`. Mismo `internal/duckdbsvc/engine.go`, distinto DSN.
- **Cambio al Docker**: ninguno (gratia sigue static). Solo se añade `duckdb-olap` a `docker-compose.yml` y un deployment al chart Helm.
- **Tamaño gratia**: sin cambio (sigue ~16 MB).
- **Coste operativo**: +1 contenedor / +1 Deployment.

**Cuándo encaja:**
- HA multi-réplica con estado OLAP compartido (las 3 condiciones que se mencionan abajo se cumplen).
- Cuando el target "~25 MB" del binario es dogma innegociable.
- Cuando se quiere que un equipo de datos opere el cluster DuckDB independientemente del monolito.

#### Opción C — Servicio K8s propio (Deployment + Service + PVC)

Idéntica a la B pero formalizada en chart Helm. Hoy no justificada: el chart `sofia-helm` aún no tiene `gratia-db` formalizado, así que saltar a chart Helm para DuckDB cuando el monolito es **el** servicio de IA es prematuro. Volver a evaluar si A y B no dan abasto en producción real.

### Cuándo escala sin problemas (A) y cuándo se rompe (migrar a B)

La Opción A **se rompe** solo si se cumplen **simultáneamente** estas 3 condiciones:

1. **HA real con N ≥ 2 pods activos** detrás de un balanceador (no réplicas stand-by).
2. **OLAP con estado compartido**: un fichero materializado (ej. vista pre-calculada de `usage_log`) que varios pods tienen que leer consistentemente.
3. **Escritura concurrente entre pods** sobre ese estado.

Las tres juntas son un anti-patrón que se evita por diseño: el job de materialización (cron nightly) corre **una sola vez** vía lease distribuido, el fichero `.duckdb` resultante se monta read-only en los demás pods. Esto sí funciona con A.

Si no se puede evitar el escenario (1)+(2)+(3), se migra a B. La migración es **no-destructiva para el código de aplicación**: el `Engine.Query/Exec/Attach` no cambia, solo cambia el DSN. Mismas tools (`parquet_query.go`, `sql_query.go`, etc.), misma auth, mismas métricas.

### Fricciones concretas de A en multi-réplica y cómo mitigarlas

| # | Fricción | Mitigación desde el día 1 |
|---|----------|---------------------------|
| 1 | Cada pod tiene su propio DuckDB. Réplica A responde "última materialización hace 5 min", réplica B responde "hace 7 min". | Los endpoints OLAP declaran freshness: `?freshness=realtime` → PG; `?freshness=cached` → DuckDB. Default = `realtime`. El cliente decide. |
| 2 | Query pesada se ejecuta hasta N veces (cada pod intenta materializar). | Rate-limit ya existente en `internal/middleware/dynamic_ratelimit.go` extendido con dimensión `duckdb_*_queries_per_minute`. |
| 3 | Job de replicación PG → DuckDB se ejecuta una vez por pod → 3× cómputo. | Lease distribuido en `internal/jobs/scheduler.go`. Alternativa más simple: ejecutar el job en el pod que arranca primero y montar el `.duckdb` resultante vía PVC read-only en los demás. Esta segunda opción ya exige Opción B, así que si la replica es HA real, plantea directamente migrar. |
| 4 | Cold-start multiplicado por N pods rotando (Air rollout, HPA, kubectl rollout). | Pre-warm en `internal/duckdbsvc/init.go` con `extension_loader.go` que llama `INSTALL httpfs; LOAD httpfs;` etc. al primer uso y cachea. Coste amortizado. |
| 5 | CGO rompe el static-build original. | Documentar la excepción en `AGENTS.md` §1: target revisado de ~25 MB a ~50 MB. Aceptable en 2026; no en 2023. |

### Patrón de migración A → B (sin reescribir código)

```go
// internal/duckdbsvc/engine.go
type Config struct {
    Mode       string  // "inproc" | "sidecar"
    DSN        string  // "?memory=true" o "./olap.duckdb" o "postgres://duckdb:..."
    Extensions []string
}

func New(ctx context.Context, cfg Config) (*Engine, error) {
    switch cfg.Mode {
    case "inproc":
        return newInProcess(ctx, cfg)
    case "sidecar":
        return newSidecar(ctx, cfg)
    }
}
```

Migrar de A a B = cambiar `DUCKSVC_MODE=inproc` a `DUCKSVC_MODE=sidecar` + `DUCKSVC_DSN=postgres://…` + arrancar el sidecar. Cero recompilación de las tools.

### Veredicto

| Fase | Modo de ejecución | Razón |
|------|-------------------|-------|
| **1 — Text-to-SQL sobre Parquet/CSV/JSONL en S3** | **A in-process** (queries interactivas) + **cola** para introspección/materialización al subir | Queries interactivas son sync; la introspección al subir va async vía `background_jobs`. |
| **2 — Text-to-SQL sobre warehouses externos** | **A in-process** (queries cortas) + **cola** para cache de queries largas | Snowflake/BigQuery/Databricks por-proceso sin estado compartido. Queries >5s se encolan y cachean. |
| **3 — OLAP usage_log** | **A in-process** + **cola** con lease distribuido | SKIP LOCKED ya garantiza un único escritor. HA multi-réplica ya cubierta sin sidecar. |

K8s propio (Opción C) queda descartado por ahora: no hay chart Helm formalizado para los servicios actuales de gratiamesh, así que añadir uno para DuckDB sería prematuro.

---

## Coordinación con `background_jobs` — cuándo sí y cuándo no, por caso de uso

Esta subsección concreta la sinergia entre DuckDB in-process (Opción A) y la cola persistente `background_jobs` del monolito. Es un refinamiento del veredicto anterior —no lo contradice— y concreta **qué tipo de trabajo va por cada camino**.

### El patrón general

```
                     ┌──────────────────────────────────────┐
                     │ background_jobs + SKIP LOCKED        │
                     │  - OlapRefreshUsageLogJob (lease)    │
                     │  - ParquetIngestInspectJob (al subir)│
                     │  - WarehouseQueryCacheJob            │
                     └────────────────┬─────────────────────┘
                                      │ escribe
                                      ▼
                     ┌──────────────────────────────────────┐
                     │ DuckDB in-process                    │
                     │  - olap.usage_log                    │
                     │  - olap.parquet_inspect              │
                     │  - olap.warehouse_cache              │
                     │  - read_parquet('s3://...') directo  │
                     └────────────────┬─────────────────────┘
                                      ▲
                                      │ lectura sync
                                      │
                     ┌──────────────────────────────────────┐
                     │ handlers + tools de agente           │
                     │  - GET /api/v1/usage/olap/*          │
                     │  - tool parquet_query                │
                     │  - tool warehouse_query              │
                     └──────────────────────────────────────┘
```

El **modelo mental** es el mismo que ya sigue el monolito en otras áreas:

- **Cola (`background_jobs`)** para trabajo **async** que no bloquea al usuario: refresh, ingest, materialización, cache.
- **In-process directo** para trabajo **sync** que decide dinámicamente el middleware Eino dentro del flujo de chat.

### Caso A — Replicación periódica PG → DuckDB (Fase 3) → **por la cola, sí**

`OlapRefreshUsageLogJob` es el caso estrella. Encaja con el patrón existente (`SyncKnowledgeS3Job`, `SyncKnowledgeDriveJob`, `ReindexEmbeddingsJob`):

- `kind = 'OlapRefreshUsageLogJob'` se registra en `migrations/00021_background_job_kind_policy.sql`.
- Trigger: cron vía `internal/jobs/scheduler.go` (mismo mecanismo de `SyncKnowledgeS3Job`).
- Worker `worker_olap_refresh.go`:
  ```go
  func (j *OlapRefreshJob) Run(ctx context.Context) error {
      engine := duckdbsvc.Get()
      sql := `COPY olap.usage_log FROM postgres_scan(
          'SELECT user_id, model_id, prompt_tokens, completion_tokens,
                  latency_ms, created_at, source
             FROM gratia.usage_log
            WHERE created_at > now() - interval ''30 days''')`
      return engine.Exec(ctx, sql)
  }
  ```
- Beneficio crítico: **SKIP LOCKED ya garantiza un único escritor entre las N réplicas del monolito**. Esto convierte la Opción A en viable en HA multi-réplica **sin sidecar**. La fricción #3 de la sección anterior (job nocturno ejecutado 3×) desaparece con la cola.

### Caso B — Introspección de archivos Parquet al subir (Fase 1) → **por la cola, sí**

Cuando el usuario sube `ventas_2025.parquet` (2 GB) a knowledge, no quieres ejecutar el `DESCRIBE + SUMMARIZE` durante el request HTTP. Materializa el schema, row_count y column stats una vez:

- `kind = 'ParquetIngestInspectJob'`.
- Worker `worker_parquet_inspect.go` ejecuta el DESCRIBE y guarda el resultado en `parquet_knowledge_files.columns_json + row_count + last_refreshed_at`.
- Es **idempotente y retry-safe**: re-ejecutable tras crash sin corromper estado. La cola lo da gratis.
- Mismo patrón que `IngestKnowledgeDocumentJob` (Tika extract + chunk) pero para el path "Parquet".

### Caso C — Cache de queries pesadas a warehouses (Fase 2) → **por la cola, sí para cache, NO para la query directa**

Si una consulta a Snowflake tarda 30s y el usuario la pide a menudo, encolar y cachear elimina latencias absurdas:

- `kind = 'WarehouseQueryCacheJob'`.
- Worker `worker_warehouse_cache.go` ejecuta el SQL pesado contra Snowflake/BigQuery/Databricks y vuelca el resultado a `olap.warehouse_cache`.
- Endpoint OLAP sirve desde DuckDB en lugar de pegarle al warehouse en cada request.
- Las queries cortas a warehouses siguen yendo inline (siguiente caso).

### Caso D — Queries interactivas durante chat (Fase 1 + Fase 2) → **NO por la cola**

Esto es lo que **no** debe ir por la cola. Tres razones:

1. **El usuario espera respuesta inmediata.** El chat no puede esperar a un job + polling. UX exige sync dentro del flujo de generación.
2. **El middleware Eino decide qué ejecutar.** `adk_rag.go` decide en cada prompt si necesita RAG vector, RAG estructurado, otra tool. Esa decisión es dinámica, no planificable.
3. **La latencia es la métrica.** Un SQL de 200ms a Snowflake no gana nada encolándolo — solo añade overhead (escribir a PG, esperar pick-up, ejecutar, devolver al handler).

Estas queries van **inline** desde `internal/tools/parquet_query.go` y `internal/tools/warehouse_query.go`, ejecutan contra el `Engine` singleton (in-process), y devuelven directo al flujo del agente.

### Limitaciones honestas del enfoque "cola"

1. **SKIP LOCKED da "al menos uno", no "exactamente uno durante toda la vida del job".** Si el job dura 5 min y otro runner arranca a los 4:55, puede intentar agarrarlo y bloquearse esperando. Para evitar duplicación real, hay que añadir el patrón `UPDATE ... SET locked_until = now() + interval 'X min'` con guardas. Es el mismo patrón que ya se usa en `internal/jobs/runner.go` para jobs largos.
2. **El DLQ guarda resultados grandes.** Si un query OLAP devuelve 100k filas y falla, el DLQ las guarda en JSON. Para jobs pesados conviene escribir el resultado a `olap_*` y dejar al DLQ solo el puntero.
3. **El job runner consume memoria del proceso.** Queries OLAP pesadas (cargar 1M filas en heap) comparten memoria con el binario. Si el job peta con OOM, el monolito cae. Opciones: workers con `runtime.GOMAXPROCS` cap, o ejecutar el worker como proceso aparte (`cmd/olap-worker/main.go`). Esto último ya sería Opción C.
4. **El reaper tiene que limpiar resultados antiguos.** Si no, `background_jobs` crece sin parar con caches/materializaciones obsoletas.

### Cambios concretos en el repo cuando se implemente

| Archivo | Cambio |
|---|---|
| `migrations/00021_background_job_kind_policy.sql` | Añadir `OlapRefreshUsageLogJob`, `ParquetIngestInspectJob`, `WarehouseQueryCacheJob` |
| `internal/jobs/worker_olap_refresh.go` | Worker con `COPY FROM postgres_scan(...)` |
| `internal/jobs/worker_parquet_inspect.go` | Worker de introspección |
| `internal/jobs/worker_warehouse_cache.go` | Worker de cache de warehouses |
| `internal/jobs/scheduler.go` | Cron para `OlapRefreshUsageLogJob` (nightly) + `ParquetIngestInspectJob` (on upload) |
| `internal/duckdbsvc/engine.go` | Singleton con `sync.Once` para que cualquier worker lo use |
| `internal/tools/{parquet_query,warehouse_query}.go` | Sync in-process, sin cola |
| `internal/handlers/` | Endpoints OLAP con `?freshness=realtime|cached` |

### Veredicto consolidado

| Caso | Por la cola | Por qué |
|------|-------------|---------|
| Refresh nightly PG → DuckDB | ✅ | SKIP LOCKED resuelve HA. DLQ gratis. |
| Introspección de Parquet al subir | ✅ | Materialización async del schema. Retry-safe. |
| Cache de query pesada a Snowflake/BigQuery | ✅ | Para queries >5s; las cortas van inline. |
| Query interactiva del agente a Parquet en S3 | ❌ | Sync, decisión dinámica del Eino, latencia importa. |
| Query interactiva del agente a Snowflake/BigQuery | ❌ | Sync, decisión dinámica, latencia importa. |

La combinación "Opción A in-process + cola para materialización" **convierte HA multi-réplica en problema resuelto sin sidecar**. Refuerza la Opción A y la hace más atractiva que lo que la sección de "Modo de ejecución" pintó inicialmente.

---

## Lo que las tres oportunidades NO son

| Tentación común | Por qué rechazarla |
|----------------|--------------------|
| "Reemplazar PostgreSQL por DuckDB" | PG es transaccional + vector store + cola de jobs. DuckDB es mono-writer y OLAP-only. Rompe `AGENTS.md` §1. |
| "Migrar embeddings a DuckDB" | pgvector con HNSW + RRF + `pg_trgm` está maduro. Cambiar rompe `EinoHybridRetriever` y el PR `feat/rag-fase2-adk-streaming`. |
| "Migrar Bifrost ConfigStore a DuckDB" | Bifrost OSS guarda su config en PG compartido. Sacarlo rompe DLQ + reconciler. |
| "Usar DuckDB como event store" | `background_jobs` con SKIP LOCKED es el patrón pedido. DuckDB no es server-side. |
| "DuckDB para serving crítico en runtime" | Sumar ~30 MB al binario distroless (si CGO) o perder Parquet streaming (si pure-Go). Coste > beneficio si no es analítico. |
| "Una mega-función que cubra las 3 a la vez" | Cada oportunidad tiene un perfil de riesgo distinto (seguridad SQL, cold-start S3, replicación). Mejor tratar cada una como capacidad separada con su propia adopción. |

---

## Riesgos comunes a las tres oportunidades

1. **Tamaño del binario**: el binding Go oficial (`github.com/marcboeker/go-duckdb`) requiere CGO. Alternativa pure-Go (`pure-go-duckdb`) existe pero sin Parquet streaming. Decisión binario: 25 MB más (CGO) vs perder feature 1.
2. **Cold-start**: la primera query carga extensiones (`httpfs`, `aws`, `postgres_scanner`), compila planes y materializa catálogos. En sidecar in-process es despreciable; en sidecar remoto hay que pre-warm.
3. **Seguridad SQL**: los LLMs actuales generan SQL casi siempre correcto pero con bugs sutiles (joins cruzados, alias perdidos, comentarios SQLi). Validación **con AST parser**, no regex. Misma lección que el `probe.go` actual.
4. **Coste operacional**: si el agente aprende a lanzar queries pesadas "porque puede", un Snowflake con coste-por-segundo se desangra. Necesario: rate limit por datasource + budget por organización + circuit breaker.
5. **Operación multi-réplica**: in-process significa estado por réplica. Para producción Enterprise, el camino es sidecar (imagen oficial `duckdb/duckdb`) o MotherDuck gestionado.
6. **Observabilidad**: las queries DuckDB no entran en `pg_stat_statements` ni en `pg_stat_activity`. Hay que añadir tracing OTel específico (las extensiones DuckDB exponen `EXPLAIN ANALYZE` parseable).

---

## Cómo encaja con el principio ético

`docs/OPEN_SOURCE_STRATEGY.md` §0 fija IA centrada en la persona + anti-monopolio + transparencia. Las tres oportunidades refuerzan esa dirección:

- **Oportunidad 1 (Parquet/CSV)** democratiza el acceso a datos tabulares que antes requerían un data engineer (ETL + warehouse + BI). El agente hace de capa de accesibilidad.
- **Oportunidad 2 (Text-to-SQL)** reduce dependencia de proveedores únicos de BI. Snowflake, BigQuery o Databricks son intercambiables desde el punto de vista del agente; el usuario no queda atado.
- **Oportunidad 3 (OLAP propio)** devuelve al operador visibilidad real de coste/latencia/uso sin enviar telemetría a un SaaS externo. Compatible con el segmento "Self-hosted / Soberanía".

Las tres también respetan el principio de subsidiariedad: cada capability se activa solo si el operador lo configura (las extensiones de DuckDB se cargan bajo demanda; un GratiaMesh sin configurar DuckDB no las carga).

---

## Resumen de una línea por oportunidad

| # | Oportunidad | Una línea |
|---|-------------|-----------|
| 1 | SQL sobre Parquet/CSV/JSONL en S3 | El agente responde preguntas analíticas sobre datasets tabulares sin perder la estructura y sin ETL. |
| 2 | Text-to-SQL sobre warehouses externos | Un único motor cubre Snowflake + BigQuery + Databricks + MotherDuck sin construir cinco conectores. |
| 3 | OLAP in-process sobre datos propios | Agregaciones pesadas sobre `usage_log` y `chat_messages` que PG resuelve caro, DuckDB resuelve en milisegundos. |

---

## Referencias cruzadas en el repo

- `AGENTS.md` §1 — principio "PostgreSQL único datastore" (compatible con DuckDB como capa adyacente).
- `docs/RAG_ARCHITECTURES_ANALYSIS.md` §RAG Estructurado (L337, L468, L502) — demanda explícita de Text-to-SQL.
- `docs/KNOWLEDGE_SOURCES_PLAN.md` L33 — roadmap de conectores; Snowflake/BigQuery/Databricks listados como objetivo.
- `docs/EINO_RESEARCH_AND_PLAN.md` §E5 — `rag_mode` per-agent; inspiración para `query_mode` (sql | vector | graph | hybrid).
- `TODO.md` L70, L88 — Text-to-SQL pendiente.
- `STATUS.md` §Operativa dev — sitio natural para añadir la nota sobre DuckDB.
- `gratia-backend/internal/tools/{graph,search}.go` — patrón de tool de agente con validación + métricas + trazas.
- `gratia-backend/internal/datasources/probe.go` — patrón de validación SQL + lectura segura.

---

*Sin plan de acción. Este documento describe el "qué" y el "por qué"; el "cómo" y el "cuándo" van en otro sitio.*
