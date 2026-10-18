# DATA_AGENT_PLAN.md — Self-contained data agents + capa semántica de knowledges

> **Estado:** Plan de diseño. Investigación 2026-07-02.
> **Triggers (origen):**
> 1. QCon India talk "Building self-service platform for stateful data agents" (Palo Alto Networks) — self-contained data agents con DuckDB/CHDB.
> 2. Petición de Fernando (2026-07-02) — capa semántica sobre knowledges con glosario técnico, entidades, data products versionados, capa medallion.
> 3. Kanerika *Data Ontology for AI Agents* (2026-08-18) — Gold como catálogo de objetos de dominio (`kind` + owner + grain); tool de glosario. Canonical: [`OWL.md`](OWL.md) §10.
>
> **Relación con otros planes:**
> - `DUCKDB_OPPORTUNITIES.md` — ya documenta DuckDB como OLAP. Este plan es la V2 (data agent engine).
> - `OPEN_SOURCE_STRATEGY.md` §3 L4 (Conocimiento) — menciona "Data products versionados" como Enterprise. Este plan es el detalle.
> - `PRODUCT_STRATEGY.md` §2 — "P0 metadatos, citas, chunking" ya en P0. Este plan añade la capa semántica.
> - `SANDBOX_PLAN.md` — el data agent usa el modo A image-based (DuckDB como sidecar) o modo B script-based (DuckDB como SDK).
> - `OWL.md` §10 — ontología de plataforma vs dominio; gramática Gold; no runtime SPARQL.

---

## TL;DR

**Recomendación:** introducir un **nuevo tipo de artefacto** en GratiaMesh, el **Data Agent**, que combina:

1. **Un agente conversacional** (LLM + reasoning loop) que responde preguntas en lenguaje natural sobre un dataset.
2. **Una base de datos local** (DuckDB in-process o sidecar volume) que contiene el dataset pre-cargado, sin network hop a PG.
3. **Una capa semántica** (medallion) que enriquece el dataset con:
   - **Bronze**: dataset crudo (Parquet, CSVs, etc).
   - **Silver**: dataset limpio + entidades detectadas + relaciones.
   - **Gold**: data products versionados con `kind` ∈ {entity, event, metric, relationship, rule}, owner de negocio, glosario consultable (`lookup_definition`), PII tagging. Lo que no encaja en los cinco tipos no entra.

**El admin gestiona los data products en una UI dedicada. Los usuarios invocan el data agent con preguntas en lenguaje natural. La latencia es ~miliseconds (no segundos como en RAG tradicional).**

**3 niveles de madurez:**

| Nivel | Qué es | Latencia | Effort |
|---|---|---|---|
| **V1 — Data agent simple** | DuckDB in-process con un Parquet cargado al boot. LLM genera SQL, DuckDB ejecuta. | ~10-50ms | 2-3 sprints |
| **V2 — Capa semántica + medallion** | Bronze→Silver→Gold pipeline, glosario automático, data products versionados, PII tagging | ~10-50ms query, ~minutos index | 4-6 sprints |
| **V3 — Multi-data-agent + sharded fleet** | Master agent que distribuye queries a N data agents (cada uno con su shard) | ~10-50ms + routing | 3-4 sprints |

**Stack tecnológico:** DuckDB in-process (no PG/ClickHouse externo) por el principio "sin network hop". CHDB backup para casos columnar. SQL validator con whitelist + 5 flags de hardening del motor + readiness probe K8s. Self-contained ≠ stateful (data agent sin estado persistente entre sesiones).

---

## 2. Concepto 1 — Self-contained data agent (punto 1 del video)

### 2.1. El agente (V1) — Monorepo con 2 imágenes y 2 roles

> **Arquitectura consolidada (2026-07-02, Fernando):** 1 monorepo Go, 2 imágenes independientes vía build tags, 2 roles (`api` y `worker`), comunicación gRPC streaming, contratos Arrow/NDJSON.

**El data agent NO es un proceso físico dedicado.** Es una fila en `gratia.data_agents` + un Parquet en SeaweedFS. Los pods `gratiamesh-worker` son un **pool de cómputo stateless y genérico** que ejecuta cualquier data agent bajo demanda. Esto se alinea con `DEPLOY.md` §12.6 (variantes de imagen) y `SANDBOX_PLAN.md` §12.5 (operator).

**Las 2 imágenes del monorepo:**

| Imagen | Build tag | CGO | Base | Rol | Responsabilidad |
|---|---|---|---|---|---|
| `gratiamesh-api:[VERSION]` | `-tags api` | 0 | `gcr.io/distroless/static-debian12:nonroot` | `api` | HTTP server, UI, Eino, Bifrost, PG, validación de tokens. **NO carga DuckDB.** |
| `gratiamesh-worker:[VERSION]` | `-tags worker` | 1 | `debian:bookworm-slim` | `worker` | DuckDB in-process, pipeline medallion, sirve gRPC interno. **NO expone HTTP público.** |

**El flag `GRATIA_ROLE=api|worker|lite` controla el comportamiento del binario.** Mismo binario, 3 modos de despliegue.

**Diagrama de flujo de un `Ask`:**

```
User → gratiamesh-api (distroless, 256Mi, NO DuckDB)
        │  1. Authn + RBAC + rate limit
        │  2. LLM (Bifrost) genera SQL basado en schema
        │  3. POST grpc://gratiamesh-worker:8081/internal/duckdb-query
        │     Body: { sql: "SELECT ...", data_agent_id, user_id }
        │     Stream: Arrow RecordBatches (o NDJSON si dataset es chico)
        │     Response: { rows: [...], duration_ms, row_count }
        │  4. LLM (Bifrost) formatea respuesta en lenguaje natural
        ▼
      User recibe respuesta
```

**Componentes del API (rol `api`):**

```go
// internal/cmd/api.go
// +build api

package main

type DataAgentAPI struct {
    Bifrost       *llmgateway.BifrostClient
    WorkerClient   *workergrpc.Client
    SchemaCache    *schemacache.LRU  // cachea el schema por data_agent_id
    Validator      *sqlvalidator.Validator  // primera capa de defensa
    Healthz        *atomic.Bool
}

func (api *DataAgentAPI) Ask(ctx context.Context, agentID, userID, question string) (string, error) {
    // 1. Schema cache (LRU, evita pedir el schema al worker cada vez)
    schema, _ := api.SchemaCache.Get(agentID)
    if schema == nil {
        schema = api.fetchSchemaFromWorker(ctx, agentID)
        api.SchemaCache.Set(agentID, schema)
    }

    // 2. LLM genera SQL
    sql := api.Bifrost.GenerateSQL(ctx, question, schema)

    // 3. Validar SQL (defense in depth, antes de enviar al worker)
    if err := api.Validator.Check(sql); err != nil {
        return "", err
    }

    // 4. Ejecutar en el worker via gRPC
    rows, err := api.WorkerClient.Query(ctx, &worker.QueryRequest{
        Sql:         sql,
        DataAgentId: agentID,
        UserId:      userID,
    })
    if err != nil { return "", err }

    // 5. LLM formatea respuesta
    return api.Bifrost.NaturalLanguage(ctx, question, rows), nil
}
```

**Componentes del Worker (rol `worker`):**

```go
// internal/cmd/worker.go
// +build worker

package main

type WorkerServer struct {
    DuckDB          *sql.DB           // CGO, in-process
    SchemaCache     *schemacache.LRU
    LocalCache      *lru.LRU         // Parquet files en emptyDir Memory, LRU eviction
    Semaphore       chan struct{}    // throttle N queries concurrentes
    Healthz         *atomic.Bool
}

func (w *WorkerServer) Boot(ctx context.Context) error {
    // 1. Crear DuckDB file-backed en emptyDir Memory
    db, err := sql.Open("duckdb", "/tmp/worker.duckdb")
    if err != nil { return err }

    // 2. Aplicar los 5 flags de hardening (ver §2.6)
    if err := w.applyHardening(ctx, db); err != nil { return err }

    // 3. SetMaxOpenConns(8) en Go (queries sobrantes hacen cola)
    db.SetMaxOpenConns(8)
    db.SetMaxIdleConns(4)
    db.SetConnMaxLifetime(time.Hour)

    // 4. memory_limit = 80% del pod (Downward API)
    // 5. threads = K8S_POD_CPU_LIMIT_MILLICORES / 1000

    w.DuckDB = db
    w.LocalCache = lru.NewLRU(2*GB, lru.EvictionLRU)  // LRU con techo de memoria
    w.Semaphore = make(chan struct{}, 8)  // max 8 queries concurrentes
    w.Healthz.Store(true)
    return nil
}

func (w *WorkerServer) Query(ctx context.Context, req *worker.QueryRequest) (*worker.QueryResponse, error) {
    // 1. Throttle via semáforo (Go channels, no PG)
    select {
    case w.Semaphore <- struct{}{}:
        defer func() { <-w.Semaphore }()
    case <-ctx.Done():
        return nil, ctx.Err()
    }

    // 2. Resolver el Parquet: local cache o HTTP Range Request
    localPath, err := w.resolveParquet(ctx, req.DataAgentId)
    if err != nil { return nil, err }

    // 3. Ejecutar query en DuckDB
    // 4. Devolver rows como stream Arrow RecordBatches o NDJSON
    //    (la API solo actúa como puente, NO interpreta los datos)
    return w.executeAndStream(ctx, localPath, req.Sql)
}

func (w *WorkerServer) resolveParquet(ctx context.Context, agentID string) (string, error) {
    // LRU: si el Parquet está en emptyDir Memory, devolver path local
    if path, ok := w.LocalCache.Get(agentID); ok {
        return path, nil
    }

    // Tamaño del Parquet
    size, err := w.ParquetSize(ctx, agentID)

    // Estrategia por tamaño:
    if size < LRU_THRESHOLD {  // 1.5 GB
        // Descargar a emptyDir Memory
        path := w.downloadToEmptyDir(ctx, agentID)
        w.LocalCache.Set(agentID, path)  // LRU eviction automático
        return path, nil
    } else {
        // Demasiado grande para memoria. NO descargar. DuckDB hace
        // HTTP Range Requests directo a SeaweedFS (S3-compat).
        // Solo lee los row groups necesarios, no el Parquet entero.
        return w.ParquetURL(ctx, agentID)  // "s3://..." en vez de "/tmp/..."
    }
}
```

**gRPC contract (genérico, no atado al schema):**

```protobuf
// proto/worker.proto
syntax = "proto3";
package gratia.worker.v1;

service Worker {
    // Ejecuta query, devuelve stream de Arrow RecordBatches.
    rpc Query(QueryRequest) returns (stream QueryResponse) {}

    // Health check (usado por readinessProbe).
    rpc Healthz(Empty) returns (HealthResponse) {}
}

message QueryRequest {
    string sql = 1;
    string data_agent_id = 2;
    string user_id = 3;
    // El worker NO recibe schema (ya está en el agente).
    // El worker NO recibe el Parquet (lo resuelve solo).
}

message QueryResponse {
    // Arrow RecordBatch serializado (formato Arrow IPC).
    // O NDJSON comprimido si Arrow es overkill.
    bytes data = 1;
    string format = 2;  // "arrow" | "ndjson"
    int32 row_count = 3;
    int32 duration_ms = 4;
    Schema schema = 5;  // opcional, para que la API sepa qué columnas hay
}

message Schema {
    repeated Column columns = 1;
    message Column {
        string name = 1;
        string type = 2;  // "INTEGER", "VARCHAR", etc
    }
}
```

**Por qué gRPC streaming + Arrow:**
- **gRPC sobre HTTP/2 multiplexado**: múltiples queries en paralelo sobre la misma conexión.
- **Arrow RecordBatches**: formato columnar, cero-copy, eficiente para transferir a LLM.
- **Schema genérico en el contrato**: la API no necesita conocer las columnas, el worker las incluye en cada `QueryResponse` por si la API las cachea.
- **NDJSON como fallback**: si el dataset es chico, NDJSON es más simple (sin overhead de Arrow).

**Manejo de Parquets grandes (>1.5 GB):**

```go
// Estrategia: HTTP Range Requests directo a SeaweedFS
// Parquet tiene estructura columnar con footer + row groups.
// DuckDB puede leer solo los row groups necesarios con un HTTP range request
// por cada uno. NO descarga el Parquet entero.

func (w *WorkerServer) executeOnRemoteParquet(ctx context.Context, parquetURL, sql string) (*QueryResponse, error) {
    // DuckDB soporta HTTP range reads nativamente:
    // SELECT * FROM read_parquet('s3://bucket/path.parquet')
    // (configurando httpfs extension si no lo está)
    rows, err := w.DuckDB.QueryContext(ctx, fmt.Sprintf(
        "CREATE VIEW temp_data AS SELECT * FROM read_parquet('%s')",
        parquetURL,
    ))
    if err != nil { return nil, err }
    // Ahora ejecuta la query sobre la VIEW remota
    // ... el resto igual que con Parquet local
}
```

**Latencia esperada:**
- API procesa (Bifrost SQL gen): ~1-2s
- gRPC API → worker: ~1-5ms (HTTP/2 multiplexado en red interna)
- Worker DuckDB query: ~5-50ms (small) o ~50-200ms (large con range requests)
- gRPC worker → API: ~1-5ms
- API Bifrost format: ~1-2s
- **Total: ~2-4s** (vs ~1-3s con DuckDB in-process, +1s por la comunicación gRPC)

**El +1s es aceptable** porque el LLM domina la latencia total. La gRPC es despreciable comparada con el LLM.

**Las 5 flags de hardening del motor** (de §2.6) **se aplican al worker, no al API.** El API no tiene DuckDB.

**El SQL validator de §2.3 se aplica en el API antes de enviar la query al worker.** El worker NO valida (es trusted; el API ya validó). **Defense in depth en 3 capas:** API validator + gRPC transport + worker hardening.

**Motivación del rediseño (vs DuckDB in-process en monolito):**
- ✅ **distroless preservado en el API** (la imagen que sirve a usuarios sigue siendo minimal).
- ✅ **CGO=0 preservado en el API**.
- ✅ **Aislamiento de fallos**: si DuckDB segfault, muere el worker, el API sigue sirviendo.
- ✅ **Cold start del API**: 0ms (no carga DuckDB).
- ✅ **Update de DuckDB**: rebuild solo `gratiamesh-worker`, el API no se toca.
- ✅ **Resource isolation**: API 256Mi, worker 2Gi (con RAM para Parquets).
- ✅ **Lite (opt-in)**: `GRATIA_ROLE=lite` = API + worker en un solo pod con imagen `gratiamesh-worker:[VERSION]` (debian-slim + DuckDB). Para edge/educación.

### 2.2. Storage del Parquet

3 opciones:

| Opción | Pros | Contras | Caso |
|---|---|---|---|
| **SeaweedFS** (ya tienes) | Ya integrado, S3-compat | Network hop al cargar | Data agents con Parquet >50MB |
| **Sidecar volume K8s** | Sin network hop, instantáneo | Acoplado a K8s, no funciona en single-binary | Modo A image-based del SANDBOX |
| **Embedded en el binario** | Sin dependencias | Imagen Docker crece | Data agents pequeños (<10MB) |

**Recomendación:**
- **V1**: SeaweedFS (ya lo tienes). El agent carga el Parquet al boot. ~200ms de network al boot, OK.
- **V2 (con SANDBOX)**: sidecar volume. Sin network hop.
- **V3 (futuro)**: opcionales, configurable.

### 2.3. Validación de SQL (CRÍTICO)

El LLM puede generar SQL peligroso. Whitelist obligatoria:

```go
// internal/dataagent/sql_validator.go

var allowedKeywords = map[string]bool{
    "SELECT": true, "FROM": true, "WHERE": true, "GROUP": true,
    "ORDER": true, "BY": true, "LIMIT": true, "OFFSET": true,
    "JOIN": true, "LEFT": true, "RIGHT": true, "INNER": true,
    "ON": true, "AS": true, "AND": true, "OR": true, "NOT": true,
    "IN": true, "BETWEEN": true, "LIKE": true, "IS": true, "NULL": true,
    "COUNT": true, "SUM": true, "AVG": true, "MIN": true, "MAX": true,
    "CAST": true, "CASE": true, "WHEN": true, "THEN": true, "ELSE": true,
    "END": true,
}

var deniedKeywords = map[string]bool{
    "DROP": true, "DELETE": true, "UPDATE": true, "INSERT": true,
    "ALTER": true, "CREATE": true, "TRUNCATE": true, "GRANT": true,
    "REVOKE": true, "EXEC": true, "EXECUTE": true, "CALL": true,
    "COPY": true, "LOAD": true, "PRAGMA": true, "SET": true,
    "RESET": true, "ATTACH": true, "DETACH": true,
}

func validateSQL(sql string) error {
    // Parser SQL (pgsanity-style o ANTLR)
    // 1. Solo 1 statement
    // 2. Solo keywords permitidos
    // 3. Solo lectura del schema "data"
    // 4. LIMIT máximo configurable
    return nil  // simplified
}
```

**Defense in depth:** incluso si el LLM alucina un `DROP TABLE`, el validator lo bloquea.

### 2.4. Modelo de datos

```sql
-- Migration 00039_data_agents.sql
CREATE TABLE gratia.data_agents (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES gratia.tenants(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    indicator       TEXT NOT NULL UNIQUE,
    description     TEXT,
    source_type     TEXT NOT NULL CHECK (source_type IN ('parquet', 'csv', 'json', 'sqlite', 'knowledge')),
    source_config   JSONB NOT NULL DEFAULT '{}',
    -- source_config examples:
    -- parquet: {"path": "/data/sales.parquet", "compression": "snappy"}
    -- knowledge: {"knowledge_id": "uuid"}
    -- csv: {"path": "/data/sales.csv", "delimiter": ","}
    
    llm_id          UUID NOT NULL REFERENCES gratia.llms(id),
    sql_validator_config JSONB NOT NULL DEFAULT '{}',
    -- {"max_rows": 10000, "max_query_time_ms": 5000, "allowed_functions": [...]}
    
    boot_config     JSONB NOT NULL DEFAULT '{}',
    -- {"warm_pool_size": 1, "boot_timeout_ms": 10000, "idle_eviction_min": 30}
    
    status          TEXT NOT NULL DEFAULT 'draft'
        CHECK (status IN ('draft', 'ready', 'booting', 'running', 'failed', 'archived')),
    
    last_boot_at    TIMESTAMPTZ,
    last_error      TEXT,
    
    created_by      UUID REFERENCES gratia.users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX ON gratia.data_agents (tenant_id, status);
CREATE INDEX ON gratia.data_agents (indicator);

-- Schema detectado (se regenera en cada boot)
CREATE TABLE gratia.data_agent_schemas (
    data_agent_id   UUID PRIMARY KEY REFERENCES gratia.data_agents(id) ON DELETE CASCADE,
    schema_json     JSONB NOT NULL,  -- {"tables": [{"name": "data", "columns": [...]}]}
    row_count       BIGINT,
    detected_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Invocaciones (audit + métricas)
CREATE TABLE gratia.data_agent_invocations (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    data_agent_id   UUID NOT NULL REFERENCES gratia.data_agents(id) ON DELETE CASCADE,
    user_id         UUID REFERENCES gratia.users(id),
    question        TEXT NOT NULL,
    generated_sql   TEXT,
    sql_valid       BOOLEAN NOT NULL,
    sql_error       TEXT,
    result_rows     INT,
    result_columns  TEXT[],
    duration_ms     INT NOT NULL,
    error           TEXT,
    started_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at     TIMESTAMPTZ
);
CREATE INDEX ON gratia.data_agent_invocations (data_agent_id, started_at DESC);
CREATE INDEX ON gratia.data_agent_invocations (user_id, started_at DESC);
```

### 2.5. Endpoints API

```
# CRUD
POST   /api/v1/data-agents
GET    /api/v1/data-agents
GET    /api/v1/data-agents/{id}
PATCH  /api/v1/data-agents/{id}
DELETE /api/v1/data-agents/{id}

# Boot / lifecycle
POST   /api/v1/data-agents/{id}/boot
POST   /api/v1/data-agents/{id}/stop
GET    /api/v1/data-agents/{id}/status
GET    /api/v1/data-agents/{id}/schema    # muestra el schema detectado

# Invoke (lo que el usuario llama)
POST   /api/v1/data-agents/{indicator}/ask
       Body: { "question": "¿cuál es el margen promedio por categoría?" }
       Response: { "answer": "...", "sql": "...", "rows": [...], "duration_ms": 1234 }

# Audit
GET    /api/v1/data-agents/{id}/invocations
```

---

### 2.6 Concurrencia y hardening del motor DuckDB

> **Origen (2026-07-02):** Pregunta de Fernando sobre concurrencia + sugerencia adicional sobre hardening del motor DuckDB via `SET` flags.

#### 2.6.1. Modelo de concurrencia (lo que SÍ y NO es problema)

**Lo que NO es problema en V1:**

- Múltiples usuarios preguntan al MISMO data agent al MISMO tiempo.
- Todos hacen `SELECT` (gracias al validator de §2.3).
- DuckDB in-memory usa **MVCC + optimistic concurrency control** internamente.
- DuckDB paraleliza queries con múltiples threads dentro del mismo proceso.
- N lectores simultáneos = exactamente el caso para el que DuckDB está optimizado.

**Lo que SÍ es problema (3 escenarios):**

| Escenario | Por qué es problema | Mitigación |
|---|---|---|
| **Múltiples procesos abriendo el MISMO `.duckdb` en disco** (ej. SeaweedFS o NFS) | DuckDB tiene file locks que pueden fallar en network attached storage. Doc oficial lo advierte. | **NO persistir `.duckdb` en disco.** Solo in-memory. El Parquet source vive en S3. |
| **Múltiples procesos escribiendo al mismo DuckDB** | Transaction conflict (optimistic concurrency). | El SQL validator (§2.3) bloquea writes. No debería pasar. Pero si pasa, defense in depth en §2.6.2. |
| **DuckDB escribiendo a S3 mientras otro lee** | Race condition en el S3 object (no es problema de DuckDB, es eventual consistency de S3). | El validator bloquea `COPY ... TO`. No debería pasar. |

**Regla arquitectónica V1:** **1 proceso Go = 1 conexión DuckDB in-memory. N lectores concurrentes OK. N escritores NO permitidos.** Escala vertical (más CPU/RAM al pod), no horizontal en V1.

**Path a escala horizontal (V1.5):** KEDA con réplicas in-memory. Cada réplica descarga el Parquet de S3 al boot. Caches independientes. No file locks compartidos.

#### 2.6.2. Hardening del motor DuckDB (defense in depth)

> **Insight (2026-07-02, Fernando):** "No te fíes solo del validator de Go. En cuanto abras la conexión de DuckDB para el usuario, ejecuta inmediatamente `SET` flags para capar el motor."

**El validator de Go (§2.3) es la primera capa.** Si el LLM encuentra un bypass (parser bug, encoding truco, etc), queremos que el motor DuckDB también rechace la operación.

**Flags OBLIGATORIOS al abrir la conexión:**

```go
// internal/dataagent/engine.go
func (a *DataAgent) Boot(ctx context.Context) error {
    // 1. Descargar Parquet a /tmp/data.parquet (emptyDir montado en RAM).
    if err := a.downloadToLocal(ctx); err != nil { return err }

    // 2. Abrir DuckDB apuntando a archivo WAL local (no :memory:).
    db, err := sql.Open("duckdb", "/tmp/data-agent.duckdb")
    if err != nil { return err }

    // ===== HARDENING del motor (defense in depth) =====
    // 1. Desactivar acceso externo (file system, red, otros procesos)
    if _, err := db.ExecContext(ctx, "SET enable_external_access = false;"); err != nil {
        return fmt.Errorf("hardening 1: %w", err)
    }

    // 2. Lock de configuración: ningún `SET` posterior puede cambiar las settings
    if _, err := db.ExecContext(ctx, "SET lock_configuration = true;"); err != nil {
        return fmt.Errorf("hardening 2: %w", err)
    }

    // 3. Timeouts agresivos (en adición al del validator)
    //
    // 3a. memory_limit al 80% del límite del Pod de K8s.
    //     Si el pod tiene 1Gi limit, DuckDB usará 800Mi como techo.
    //     El 20% restante queda para Go runtime + metrics + OS del container.
    //     Cálculo: K8s_POD_MEMORY_LIMIT_BYTES * 0.8 / (1024^2) = MB.
    memoryLimitMB := calculateDuckDBMemoryLimit()
    if _, err := db.ExecContext(ctx, fmt.Sprintf("SET memory_limit = '%dMB';", memoryLimitMB)); err != nil {
        return fmt.Errorf("hardening 3a: %w", err)
    }
    // 3b. Connection pool cap en Go: las queries sobrantes hacen cola en Go
    //     en lugar de reventar el motor abriendo threads infinitos.
    db.SetMaxOpenConns(8)         // máximo 8 conexiones simultáneas por proceso Go
    db.SetMaxIdleConns(4)         // pool de idle para queries rápidas
    db.SetConnMaxLifetime(time.Hour) // reciclar conexiones cada 1h (memory leak protection)
    db.SetConnMaxIdleTime(10 * time.Minute)
    if _, err := db.ExecContext(ctx, "SET max_expression_depth = 1000;"); err != nil {
        return fmt.Errorf("hardening 4: %w", err)
    }

    // 4. Threads = nº de CPUs reales del pod (no del nodo).
    //    Por defecto DuckDB intenta usar todos los cores del node,
    //    causando context-switching brutal si el pod tiene 1 CPU limit
    //    pero el nodo tiene 32 cores. Detectamos el límite real del pod
    //    y lo aplicamos. Si no se puede detectar, default conservador = 2.
    threadCount := calculateDuckDBThreads()
    if _, err := db.ExecContext(ctx, fmt.Sprintf("SET threads = %d;", threadCount)); err != nil {
        return fmt.Errorf("hardening 5: %w", err)
    }

    // 4. Crear VIEW (no TABLE) sobre el Parquet local.
    //    Ventaja: DuckDB no duplica los datos en RAM. Lee del archivo
    //    y solo cachea en memoria lo que necesita.
    _, err = db.ExecContext(ctx,
        fmt.Sprintf("CREATE VIEW data AS SELECT * FROM read_parquet('/tmp/data.parquet')"))
    if err != nil { return err }

    a.DuckDB = db
    return nil
}
```

> **Estado de seguridad del backend experimental (2026-10-07):** `internal/dataagent/backend_duckdb.go` (build tag `duckdb`) deja `DUCKDB_ENABLE_EXTERNAL_ACCESS` apagado por defecto. Para cargar CSV/Parquet, el operador debe habilitarlo explícitamente y montar un árbol read-only en `DUCKDB_SOURCE_PATH`; el chart admite un PVC opcional con `workerConfig.duckdb.sourceVolume.enabled` y exige que `sourcePath` coincida con `mountPath`. Cada archivo se canonicaliza y debe quedar dentro de ese root. El bootstrap abre una conexión temporal con external access para materializar el archivo, la cierra y reabre el DuckDB con external access desactivado antes de servir consultas; el backend además revalida SQL (solo tabla `data`, sin subqueries ni funciones de fichero/red). Riesgo residual: la conexión de bootstrap del worker tiene acceso externo mientras lee el archivo allowlisted; no usar fuentes no confiables.

**6 flags / settings que se aplican al boot** (todos en el código de ejemplo arriba):

1. `enable_external_access = false` — bloquea filesystem, red, INSTALL/LOAD extensions, COPY, ATTACH.
2. `lock_configuration = true` — ningún SET posterior cambia las settings.
3. `memory_limit = '80% del pod'` — calculado desde `K8S_POD_MEMORY_LIMIT_BYTES * 0.8` (helper con 5 fuentes de fallback).
4. `SetMaxOpenConns(8)` en Go — queries sobrantes hacen cola en Go, no revientan el motor.
5. `max_expression_depth = 1000` — DoS protection (recursión infinita).
6. `threads = N (del pod)` — alineado con `K8S_POD_CPU_LIMIT_MILLICORES` (default 2, configurable). Sin esto, DuckDB usa todos los cores del nodo.

**Test adversarial (compactado):** `read_parquet('/etc/passwd')` → bloqueado por #1. `INSTALL httpfs` → bloqueado por #1. `SET enable_external_access=true` → bloqueado por #2. Cross join gigante / `generate_series(1,1e9)` → bloqueados por #3+#5. `ATTACH '/tmp/evil.duckdb'` → bloqueado por #1.

**Defense in depth — 4 capas (el orden importa):**

1. **Capa 1: SQL validator de Go** (parser ANTLR, whitelist de keywords, max rows, max time).
2. **Capa 2: Hardening del motor DuckDB** (los 6 flags de arriba).
3. **Capa 3: SQL whitelist ejecutada en `EXPLAIN` antes de ejecutar** (validar que el plan solo toca la tabla `data`).
4. **Capa 4: Audit** (cada query queda en `gratia.data_agent_invocations` con `generated_sql`, `sql_valid`, `result_rows`, `error`).

**Si una capa falla, las demás siguen activas.** Esto es el principio "no confíes en una sola capa".

#### 2.6.3. Path a escala horizontal (V1.5)

**V1.5 (post-MVP):** múltiples réplicas con caches in-memory independientes.

```
User A ─┐
User B ─┤
...     ├─→ KEDA load balancer ──→ Réplica 1 (DuckDB in-memory, 1GB cache)
User N ─┘                       → Réplica 2 (DuckDB in-memory, 1GB cache)
                                → Réplica 3 (DuckDB in-memory, 1GB cache)
```

**Cada réplica:**
- Bootea descargando el Parquet de SeaweedFS (200-500ms).
- Mantiene su cache in-memory (no persiste en disco).
- Sirve N queries concurrentes (multi-threaded interno).
- Si muere, KEDA crea nueva, re-descarga.

**Cache invalidation:**
- Cuando el admin hace "Refresh" en la UI, el sistema envía señal a todas las réplicas.
- Cada réplica re-bootea (mata su DuckDB, descarga Parquet nuevo, carga).
- Opcional: rolling update sin downtime (réplica por réplica).

**Por qué NO usar B (read-only mode con archivo en disco):**
- File locks en network storage (SeaweedFS, NFS) son problemáticos.
- El Parquet source es la fuente de verdad. El `.duckdb` es solo un cache.
- El modelo "cada réplica tiene su cache" es más simple y más escalable.

**Por qué NO usar DuckLake (multi-process read-write):**
- Es beta (DuckDB v1.5.2). Estable en v2.0 (otoño 2026). No para V1.
- Introduce un PostgreSQL catalog centralizado como dependencia.
- Overkill para nuestro caso (read-mostly).

#### 2.6.4. Métricas Prometheus para concurrencia

```go
// internal/dataagent/metrics.go
var (
    ConcurrentQueries = promauto.NewGauge(prometheus.GaugeOpts{
        Name: "data_agent_concurrent_queries",
        Help: "Número de queries ejecutándose en paralelo en este data agent",
    })

    QueryQueueWaitMs = promauto.NewHistogram(prometheus.HistogramOpts{
        Name: "data_agent_query_queue_wait_ms",
        Help: "Tiempo de espera en cola si DuckDB está saturado",
        Buckets: []float64{1, 5, 10, 50, 100, 500, 1000, 5000},
    })

    BootDurationMs = promauto.NewHistogram(prometheus.HistogramOpts{
        Name: "data_agent_boot_duration_ms",
        Help: "Tiempo de boot del data agent (descarga Parquet + carga DuckDB)",
        Buckets: []float64{100, 250, 500, 1000, 2500, 5000, 10000},
    })

    HardeningFlagsSet = promauto.NewCounter(prometheus.CounterOpts{
        Name: "data_agent_hardening_flags_set_total",
        Help: "Cuántas veces se aplicaron los flags de hardening al boot",
    })
)
```

**Dashboards Grafana:**
- `data_agent_concurrent_queries` por data agent. Si p99 > 8 (con 8 threads), CPU saturada, escala horizontal.
- `data_agent_query_queue_wait_ms` p99. Si > 100ms, considera warm pool.
- `data_agent_boot_duration_ms` p99. Si > 5s, validar tamaño del Parquet.
- `data_agent_hardening_flags_set_total` debe ser = número de boots. Si un boot no aplica los flags, alerta.

#### 2.6.5. Decisiones cerradas

| # | Decisión | Resolución |
|---|---|---|
| 1 | Modelo de concurrencia V1 | Single-proceso Go, DuckDB **file-backed en emptyDir Memory** (no `:memory:`), N lectores concurrentes OK. |
| 2 | Persistencia de DuckDB en disco | NO persistir en disco del nodo. Solo en `emptyDir` montado en `/tmp` (medium: Memory, vive en RAM del nodo). Sin file locks cross-node. |
| 3 | Defense in depth | 4 capas: SQL validator Go + SET flags DuckDB + EXPLAIN pre-execute + audit. |
| 4 | Flags de hardening obligatorios | `enable_external_access=false`, `lock_configuration=true`, `memory_limit=80% pod`, `max_expression_depth=1000`. |
| 5 | Connection pool cap | `SetMaxOpenConns(8)` en Go. Queries sobrantes hacen cola en Go, no revientan el motor. |
| 6 | Path a escala horizontal (V1.5) | KEDA con réplicas in-memory independientes. Cache invalidation por señal del admin. |
| 7 | ¿DuckLake para multi-process? | NO en V1. Es beta. Considerar en V2 con DuckDB 2.0. |
| 8 | Métricas de concurrencia | `concurrent_queries`, `queue_wait_ms`, `boot_duration_ms`, `hardening_flags_set`, `pool_wait_ms`. |
| 9 | Readiness probe K8s | Endpoint `/healthz` que devuelve 200 SOLO si `DataAgent.status == 'running'`. K8s no enruta tráfico hasta que el data agent esté completamente booteado. |
| 10 | Modelo de almacenamiento | Parquet source en S3 → emptyDir Memory (descargado al boot) → DuckDB con VIEW (no TABLE) sobre el Parquet local. |
| 11 | Alineación threads vs cores | `SET threads = N` calculado al boot desde `K8S_POD_CPU_LIMIT_MILLICORES`. Default 2 si no se detecta. Evita que DuckDB use 32 cores cuando el pod solo tiene 1. |

---

#### 2.6.6. Readiness probe con `/healthz` (K8s traffic gate)

> **Insight (2026-07-02, Fernando):** "Implementa un readinessProbe en Kubernetes apuntando a un endpoint de Go (ej: /healthz). Este endpoint solo debe responder 200 OK cuando DataAgent.status == 'running'."

**Por qué:** K8s no debería enrutar tráfico al pod hasta que el data agent esté **completamente booteado** (Parquet descargado, DuckDB inicializado, schema extraído, todos los flags de hardening aplicados). Si una request llega al pod mientras el boot está a mitad, falla con "tabla no existe" o "DuckDB no listo".

**Endpoint:**

```go
// internal/dataagent/health.go
package dataagent

import (
    "net/http"
    "sync/atomic"
)

// HealthState es el estado de readiness, actualizado atómicamente por el Boot
type HealthState struct {
    ready atomic.Bool
}

func (h *HealthState) MarkReady()    { h.ready.Store(true) }
func (h *HealthState) MarkNotReady()  { h.ready.Store(false) }
func (h *HealthState) IsReady() bool  { return h.ready.Load() }

// Handler: solo devuelve 200 si status == 'running' (no 'booting', 'failed', etc).
func (a *DataAgent) HealthzHandler(w http.ResponseWriter, r *http.Request) {
    if a.Status != "running" || !a.HealthState.IsReady() {
        w.WriteHeader(http.StatusServiceUnavailable)
        w.Write([]byte(`{"status":"not_ready","current_state":"` + a.Status + `"}`))
        return
    }
    w.WriteHeader(http.StatusOK)
    w.Write([]byte(`{"status":"ready","data_agent_id":"` + a.ID + `"}`))
}
```

**Integración con el Boot:**

```go
// En Boot(), al FINAL, después de aplicar todos los flags y crear la VIEW:
a.Status = "running"
a.HealthState.MarkReady()  // ahora el endpoint /healthz devuelve 200

// En caso de error en cualquier paso:
a.Status = "failed"
a.LastError = err.Error()
a.HealthState.MarkNotReady()  // /healthz devuelve 503
```

**Manifiesto K8s con readinessProbe:**

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: mcp-tool-{sandbox_id}
spec:
  template:
    spec:
      containers:
        - name: data-agent
          image: ghcr.io/gratiamesh/mcp-runner-python:1.0.0
          # ... resto del spec
          readinessProbe:
            httpGet:
              path: /healthz
              port: 8080
            initialDelaySeconds: 1    # el boot tarda 200-500ms, esperamos
            periodSeconds: 2          # check cada 2s
            timeoutSeconds: 1          # timeout corto
            failureThreshold: 3       # 3 fallos = not ready
            successThreshold: 1
          livenessProbe:
            httpGet:
              path: /healthz
              port: 8080
            initialDelaySeconds: 30   # 30s después del boot inicial
            periodSeconds: 10
            timeoutSeconds: 2
            failureThreshold: 3       # 3 fallos = reiniciar pod
```

**Estados y comportamiento:**

| Estado | `/healthz` | K8s routea tráfico? | Acción |
|---|---|---|---|
| `booting` | 503 | NO | K8s espera. El endpoint se actualiza cuando boot termina. |
| `running` | 200 | SÍ | Tráfico normal. |
| `failed` (boot error) | 503 | NO | K8s eventualmente reinicia el pod (liveness probe). |
| `running` → crash | 503 transitorio | NO (brevemente) | K8s marca como not ready, deja de rutear. |
| `stopping` (admin /stop) | 503 | NO | K8s drain antes de kill. |
| `archived` | 503 | NO | No se enrutaba de todas formas. |

**Diferencia entre readiness y liveness:**

- **readiness**: "¿estoy listo para recibir tráfico?" — el endpoint debe ser **barato** y **frecuente** (cada 2s). Solo checkea el estado.
- **liveness**: "¿estoy vivo o me reinicio?" — el endpoint puede ser más caro, menos frecuente. Si falla, K8s mata el pod.

**Por qué NO usar el mismo endpoint para ambos:**
- readiness debe actualizarse al instante cuando el boot termina.
- liveness debe fallar si el pod está colgado (deadlock en Go, OOM del motor, etc).

**Alternativa más simple (un solo endpoint):** usar `/healthz` para ambos con `failureThreshold: 3` para liveness. Si el endpoint no responde 3 veces, K8s reinicia. Más simple pero menos flexible. V1 puede usar esta versión; V1.5 separar.

#### 2.6.7. Cálculo del memory_limit y emptyDir Memory

**Problema:** si el pod tiene `resources.limits.memory: 1Gi`, queremos que DuckDB use como mucho 800Mi. ¿Cómo se calcula?

**Implementación del helper `calculateDuckDBMemoryLimit`:**

```go
// internal/dataagent/memory.go
package dataagent

import (
    "os"
    "strconv"
)

// calculateDuckDBMemoryLimit devuelve el memory_limit para DuckDB como el
// 80% del límite de memoria del pod de K8s.
//
// Fuentes (en orden de prioridad):
// 1. Variable de entorno K8S_POD_MEMORY_LIMIT_BYTES (inyectada por Downward API)
// 2. Variable de entorno K8S_CONTAINER_MEMORY_LIMIT_BYTES (específica del container)
// 3. Lectura de /sys/fs/cgroup/memory.max (cgroup v2)
// 4. Lectura de /sys/fs/cgroup/memory/memory.limit_in_bytes (cgroup v1, legacy)
// 5. Default conservador: 512MB (para dev local sin K8s)
func calculateDuckDBMemoryLimit() int {
    const defaultMB = 512
    const podLimitRatio = 0.8

    // Fuentes 1 y 2: env vars
    for _, env := range []string{"K8S_POD_MEMORY_LIMIT_BYTES", "K8S_CONTAINER_MEMORY_LIMIT_BYTES"} {
        if v := os.Getenv(env); v != "" {
            if bytes, err := strconv.ParseInt(v, 10, 64); err == nil && bytes > 0 {
                return int(float64(bytes) * podLimitRatio / (1024 * 1024))
            }
        }
    }

    // Fuentes 3 y 4: cgroup
    for _, path := range []string{
        "/sys/fs/cgroup/memory.max",                  // cgroup v2
        "/sys/fs/cgroup/memory/memory.limit_in_bytes", // cgroup v1
    } {
        if data, err := os.ReadFile(path); err == nil {
            s := strings.TrimSpace(string(data))
            if s == "max" {
                continue  // sin límite
            }
            if bytes, err := strconv.ParseInt(s, 10, 64); err == nil && bytes > 0 {
                return int(float64(bytes) * podLimitRatio / (1024 * 1024))
            }
        }
    }

    return defaultMB
}

// calculateDuckDBThreads devuelve el número de threads que DuckDB debe usar,
// alineado con el límite de CPU del pod (no del nodo físico).
//
// Por qué importa: por defecto DuckDB intenta usar todos los cores del
// nodo. Si el pod tiene `resources.limits.cpu: 1` pero el nodo tiene 32
// cores, DuckDB levanta 32 threads → context switching brutal → rendimiento
// destruido. Queremos que use SOLO los cores que el pod tiene asignados.
//
// Fuentes (en orden de prioridad):
// 1. Variable de entorno K8S_POD_CPU_LIMIT_MILLICORES (inyectada por Downward API)
// 2. Variable de entorno K8S_CONTAINER_CPU_LIMIT_MILLICORES (específica)
// 3. GOMAXPROCS (Go runtime ya detecta correctamente en cgroup-aware runtimes)
// 4. runtime.NumCPU() (último fallback, devuelve cores del nodo — puede ser excesivo)
// 5. Default conservador: 2
//
// Conversión: 1000 millicores = 1 CPU = 1 thread.
func calculateDuckDBThreads() int {
    const defaultThreads = 2

    // Fuentes 1 y 2: env vars en millicores
    for _, env := range []string{"K8S_POD_CPU_LIMIT_MILLICORES", "K8S_CONTAINER_CPU_LIMIT_MILLICORES"} {
        if v := os.Getenv(env); v != "" {
            if millicores, err := strconv.ParseFloat(v, 64); err == nil && millicores > 0 {
                // 1000 millicores = 1 thread. Mínimo 1.
                threads := int(millicores / 1000)
                if threads < 1 {
                    threads = 1
                }
                return threads
            }
        }
    }

    // Fuente 3: GOMAXPROCS (Go ya detecta el límite del cgroup en runtime modernos)
    if gomaxprocs := runtime.GOMAXPROCS(0); gomaxprocs > 0 {
        return gomaxprocs
    }

    // Fuente 4: runtime.NumCPU() — fallback que puede ser excesivo en K8s
    // sin Downward API configurada
    if n := runtime.NumCPU(); n > 0 {
        return n
    }

    return defaultThreads
}
```

**Manifiesto K8s con Downward API para inyectar el límite:**

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: mcp-tool-{sandbox_id}
spec:
  template:
    spec:
      containers:
        - name: data-agent
          env:
            - name: K8S_POD_MEMORY_LIMIT_BYTES
              valueFrom:
                resourceFieldRef:
                  resource: limits.memory
                  divisor: "1"
            # CPU en millicores (1000 = 1 CPU = 1 thread para DuckDB).
            - name: K8S_POD_CPU_LIMIT_MILLICORES
              valueFrom:
                resourceFieldRef:
                  resource: limits.cpu
                  divisor: "1"
          # ... resto
          resources:
            requests:
              memory: "256Mi"
              cpu: "250m"
            limits:
              memory: "1Gi"   # ← DuckDB usará 800Mi como techo
              cpu: "1000m"    # ← DuckDB usará 1 thread (1000 millicores / 1000)
          volumeMounts:
            - name: tmp-data
              mountPath: /tmp
      volumes:
        - name: tmp-data
          emptyDir:
            medium: Memory    # ← vive en RAM del nodo, NO en disco
            sizeLimit: "512Mi" # ← techo para el Parquet descargado
```

**¿Por qué `emptyDir: medium: Memory`?**

- `emptyDir` por defecto vive en disco del nodo (`/var/lib/kubelet/pods/...`).
- Con `medium: Memory`, vive en `tmpfs` (RAM del nodo).
- Acceso ~10-100x más rápido que disco.
- `sizeLimit` previene que un Parquet gigante haga OOM al nodo.

**Trade-off:**

| Opción | Velocidad | Memory | Disco | Caso |
|---|---|---|---|---|
| `emptyDir` (default, disco) | Moderada | Bajo | Alto | Datasets grandes, no críticos en latencia |
| `emptyDir: Memory` | Muy alta | Alto (RAM nodo) | Cero | Datasets pequeños-medianos, latencia crítica |
| Sin `emptyDir`, descargar a `/tmp` del container | Alta (si container tiene tmpfs) | Limitado por container | Bajo | Dev local, no K8s |

**Recomendación V1:** `emptyDir: medium: Memory` con `sizeLimit` para que un Parquet >512Mi no rompa el nodo.

**Métrica adicional Prometheus:**

```go
QueryPoolWaitMs = promauto.NewHistogram(prometheus.HistogramOpts{
    Name: "data_agent_pool_wait_ms",
    Help: "Tiempo de espera en el connection pool de Go (queries esperando SetMaxOpenConns)",
    Buckets: []float64{1, 5, 10, 50, 100, 500, 1000, 5000},
})
```

Si p99 > 100ms, considerar subir `SetMaxOpenConns` (más concurrencia) o subir la CPU del pod.

---

## 3. Concepto 2 — Los 3 patrones de data (punto 2 del video)

| Patrón | Tamaño | Cómo funciona | Caso GratiaMesh |
|---|---|---|---|
| **Fetch on boot** | Pocos MB-GB | Container arranca, descarga Parquet de SeaweedFS, carga en DuckDB. Imagen Docker pequeña (~100MB), data variable. | UC-02 educación (data del estudiante), UC-04 text-to-SQL (sample de DB) |
| **Sidecar volume** | Mediano | Volume mount externo con los datos. Container arranca, lee del sidecar. Network = 0 al boot. | Modo A image-based (SANDBOX_PLAN §3.1) con dataset mediano |
| **Sharded fleet** | Grande | Master agent + N workers, cada worker tiene un shard. Master routea. | Multi-tenant SaaS con data multi-GB (futuro V3) |

### 3.1. Fetch on boot (default V1)

**Implementación:** el worker (rol `worker`) tiene un `Boot()` que carga el Parquet de SeaweedFS al inicio en su emptyDir Memory. Si el pod muere y se recrea (scale-to-zero KEDA), el nuevo hace fetch again.

**Pro:** simple, sin state externo.
**Contra:** si el Parquet es >1.5GB, el boot tarda Y consume mucha RAM. **Para >1.5GB → patrón 3.4 (HTTP Range Requests).**

**Caso real para GratiaMesh:** UC-04 text-to-SQL. Un agente tiene un Parquet con la metadata de las tablas de un cliente (10K tablas, ~200MB). Al boot, el worker carga el Parquet en emptyDir Memory. La API hace query via gRPC. Sin network hop entre el worker y el Parquet local.

### 3.2. Sidecar volume (V1.5, con SANDBOX)

**Implementación:** modo A image-based del SANDBOX_PLAN. El worker tiene:
- El binario Go (con build tag `worker`, CGO=1).
- Un volume mount con el dataset (Parquet, CSV, etc).
- DuckDB carga del volume al boot (network = 0).

**Pro:** instant boot, datasets grandes OK, no consume emptyDir Memory.
**Contra:** requiere K8s (SANDBOX_PLAN). No funciona en single-binary.

### 3.3. Sharded fleet (V3, multi-tenant)

**Implementación:**
```
Master Agent
  ├─ Worker 1: shard 0-1000 (DuckDB in-memory)
  ├─ Worker 2: shard 1001-2000
  ├─ Worker 3: shard 2001-3000
  └─ ...
```

Master agent recibe query, identifica el shard relevante, delega al worker, combina resultados.

**Caso:** un cliente con 50M rows que no caben en 1 DuckDB (memoria del pod). Sharded fleet escala horizontal.

**Esfuerzo:** 3-4 sprints. **P3, no antes.**

### 3.4. HTTP Range Requests para Parquets grandes (>1.5 GB)

**Implementación:** el worker **NO descarga el Parquet**. En su lugar, DuckDB ejecuta queries que leen directo de la URL S3 con HTTP Range Requests, leyendo solo los row groups necesarios.

```go
// El worker recibe una query, la ejecuta sobre el Parquet remoto:
db.ExecContext(ctx, fmt.Sprintf(
    "CREATE VIEW data AS SELECT * FROM read_parquet('%s')", parquetURL,
))
// DuckDB internamente hace HTTP GET con Range: bytes=X-Y por cada row group
// que necesita. NO descarga el Parquet entero.
rows, _ := db.QueryContext(ctx, userSQL)
```

**Requisitos:** `httpfs` extension habilitada en DuckDB (viene por default).

**Cuándo aplica:** cuando el LRU cache rechaza un Parquet por tamaño (>1.5GB configurado). En vez de descargar, devuelve la URL S3 y DuckDB hace streaming de los row groups.

**Pro:**
- Sin boot time (no descarga).
- Sin consumo de RAM del pod (los row groups se cachean solo si el worker decide).
- Funciona con datasets arbitrariamente grandes (TB).
- Compatible con cualquier S3-compat (SeaweedFS, MinIO, AWS S3).

**Contra:**
- Latencia por query: cada row group requiere un HTTP round-trip (~10-50ms cada uno, 10-50ms por row group en LAN).
- DuckDB hace cache LRU de los row groups, pero no es persistente.
- Para queries que tocan muchos row groups, el tiempo total puede ser >500ms.

**Estrategia de selección en el worker:**

| Tamaño del Parquet | Patrón | Razón |
|---|---|---|
| < 50 MB | 3.1 Fetch on boot | Sin latencia de red por query. |
| 50 MB - 1.5 GB | 3.1 Fetch on boot (LRU cache) | Mejor balance memoria/latencia. |
| > 1.5 GB | 3.4 HTTP Range Requests | No se puede descargar entero. |

**Criterio de éxito:** un Parquet de 10GB se queryable en el worker sin OOM. Latencia p95 de queries < 2s para queries que tocan < 5 row groups.

**Esfuerzo:** 0 LOC extra. `httpfs` ya está en DuckDB-go (`marcboeker/go-duckdb`). Solo cambiar la resolución del path en `resolveParquet()`.

---

## 4. Concepto 3 — Capa semántica (medallion) sobre knowledges (la idea de Fernando)

> **Esta es la parte que no está en el video. Es la propuesta de Fernando (2026-07-02) que conecta los data agents con la metadata de los knowledges existentes.**

### 4.1. La idea

Hoy un `gratia.knowledge` es: un source (file, s3, git, drive) + extracción con Tika + chunks + embeddings. Es **datos crudos sin semántica**.

La capa semántica añade:

```
┌─────────────────────────────────────────────────────────────┐
│ GOLD LAYER  (data products versionados + catálogo de dominio) │
│  - kind=metric: "Ventas mensuales consolidadas" (formula+grain) │
│  - kind=entity: "Cliente canónico" (identidad estable)     │
│  - kind=rule:   "Definición de churn" (owner + versión)    │
│  - Cada uno con: schema, glosario, owner, linaje, PII tags │
│  - Lo que no encaja en entity|event|metric|rel|rule no entra │
├─────────────────────────────────────────────────────────────┤
│ SILVER LAYER  (entities + relations)                        │
│  - Entidades detectadas: cliente, producto, fecha, ...     │
│  - Relaciones: cliente COMPRA producto, producto TIENE ...  │
│  - Tabla maestra de entidades con sinonimias               │
├─────────────────────────────────────────────────────────────┤
│ BRONZE LAYER  (datos crudos del knowledge)                  │
│  - Chunks originales con embeddings                        │
│  - Texto extraído por Tika                                 │
│  - metadata básico (file_name, source_type, ...)            │
└─────────────────────────────────────────────────────────────┘
```

### 4.2. Componentes

#### 4.2.1. Bronze layer (ya existe)

Es el `gratia.knowledge` actual. No requiere cambios.

#### 4.2.2. Silver layer (NUEVO)

**Entidades detectadas automáticamente:**

```sql
-- Migration 00040_silver_layer.sql
CREATE TABLE gratia.entities (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES gratia.tenants(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    canonical_name  TEXT,                 -- nombre canónico (lowercase, sin acentos)
    description     TEXT,
    type            TEXT NOT NULL CHECK (type IN (
        'person', 'organization', 'product', 'date', 'location',
        'concept', 'metric', 'other'
    )),
    synonyms        TEXT[] NOT NULL DEFAULT '{}',
    knowledge_id    UUID REFERENCES gratia.knowledge(id) ON DELETE CASCADE,
    chunk_id        UUID REFERENCES gratia.knowledge_chunks(id) ON DELETE CASCADE,
    confidence      REAL NOT NULL DEFAULT 1.0 CHECK (confidence BETWEEN 0 AND 1),
    detected_by     TEXT NOT NULL DEFAULT 'ner' CHECK (detected_by IN ('ner', 'llm', 'manual', 'regex')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, canonical_name, knowledge_id, chunk_id)
);
CREATE INDEX ON gratia.entities (tenant_id, type);
CREATE INDEX ON gratia.entities USING gin (synonyms);

-- Relaciones entre entidades
CREATE TABLE gratia.entity_relations (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES gratia.tenants(id) ON DELETE CASCADE,
    source_entity_id UUID NOT NULL REFERENCES gratia.entities(id) ON DELETE CASCADE,
    target_entity_id UUID NOT NULL REFERENCES gratia.entities(id) ON DELETE CASCADE,
    relation_type   TEXT NOT NULL,        -- 'compras', 'pertenece_a', 'es_parte_de', etc
    knowledge_id    UUID REFERENCES gratia.knowledge(id) ON DELETE CASCADE,
    confidence      REAL NOT NULL DEFAULT 1.0,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ON gratia.entity_relations (tenant_id, relation_type);
```

**Detección automática:**

```go
// internal/semantics/ner.go
func DetectEntities(ctx context.Context, knowledgeID uuid.UUID) error {
    // 1. Leer todos los chunks del knowledge
    chunks := loadChunks(ctx, knowledgeID)
    
    // 2. Para cada chunk, ejecutar NER (spaCy, GLiNER, o LLM)
    for _, chunk := range chunks {
        entities := ner.Extract(ctx, chunk.Text)
        // 3. Insertar en gratia.entities
        for _, ent := range entities {
            insertEntity(ctx, ent, knowledgeID, chunk.ID)
        }
        // 4. Detectar relaciones (LLM o heurística)
        relations := relationExtraction.Extract(ctx, chunk.Text, entities)
        for _, rel := range relations {
            insertRelation(ctx, rel)
        }
    }
    return nil
}
```

**Opciones de NER:**

| Opción | Pros | Contras | Coste |
|---|---|---|---|
| **spaCy** (local) | Sin coste, rápido, multilingual | Modelo genérico (no domain-specific) | 0 |
| **GLiNER** (local) | State-of-art zero-shot, configurable | Más lento que spaCy | 0 |
| **LLM-as-ner** (Bifrost) | Domain-specific, alta calidad | Coste por chunk, latencia | $$ |
| **Regex + heurísticas** | Sin dependencias, deterministic | Bajo recall | 0 |

**Recomendación:** GLiNER como default (zero-shot, configurable, sin coste). LLM-as-ner opt-in para alta precisión.

#### 4.2.3. Gold layer (NUEVO)

**Data products versionados:**

```sql
-- Migration 00041_gold_data_products.sql
CREATE TABLE gratia.data_products (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES gratia.tenants(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,           -- slug; prefijo documentado: entity_|evt_|metric_|rel_|rules_
    display_name    TEXT NOT NULL,           -- "Ventas Mensuales"
    description     TEXT,
    version         TEXT NOT NULL DEFAULT '1.0.0',  -- semver
    -- L2 (NN 21): suggested → in_review → production / deprecated.
    -- `published` se trata como alias de `production` (compat. esquema 2026-07).
    status          TEXT NOT NULL DEFAULT 'draft'
        CHECK (status IN ('draft', 'suggested', 'in_review', 'production', 'published', 'deprecated', 'archived')),
    -- Gramática Gold (OWL.md §10.2). Lo que no encaja no entra en Gold.
    kind            TEXT NOT NULL DEFAULT 'entity'
        CHECK (kind IN ('entity', 'event', 'metric', 'relationship', 'rule')),
    owner_function  TEXT,                    -- función de negocio accountable ("Finance"), no solo created_by
    owner_user_id   UUID REFERENCES gratia.users(id),
    -- Métricas: formula + grain sagrado + anchors (entidades/eventos de los que parte).
    -- Eventos: occurred_at/recorded_at viven en source_config; corrección = fila nueva.
    formula         TEXT,                    -- required si kind=metric para certificar
    grain           TEXT,                    -- required si kind=metric: "una fila por pedido|día|cliente"
    anchors         JSONB NOT NULL DEFAULT '[]',  -- [{"kind":"entity","name":"customer"}, ...]
    
    -- Definición del data product
    source_type     TEXT NOT NULL CHECK (source_type IN (
        'parquet', 'csv', 'json', 'sql_query', 'entity_query', 'derived'
    )),
    source_config   JSONB NOT NULL,
    -- examples:
    -- parquet: {"path": "/data/ventas.parquet"}
    -- sql_query: {"query": "SELECT mes, SUM(monto) FROM ventas GROUP BY mes"}
    -- entity_query: {"entity_type": "cliente", "relation": "compras", "from": "..."}
    
    -- Metadata semántica
    glossary        JSONB NOT NULL DEFAULT '[]',
    -- [{"term": "monto", "definition": "Importe total en euros", "synonyms": ["importe", "total"]}]
    
    pii_tags        TEXT[] NOT NULL DEFAULT '{}',
    -- ["email", "dni", "telefono"]
    
    pii_handling    TEXT NOT NULL DEFAULT 'allow'
        CHECK (pii_handling IN ('allow', 'mask', 'redact', 'block')),
    
    lineage         JSONB NOT NULL DEFAULT '[]',
    -- [{"from": "knowledge_001", "to": "data_product_001", "transform": "aggregation"}]
    
    -- Quién lo creó
    created_by      UUID REFERENCES gratia.users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    
    UNIQUE (tenant_id, name, version)
);
CREATE INDEX ON gratia.data_products (tenant_id, status);
CREATE INDEX ON gratia.data_products (tenant_id, kind);

-- Tabla de linaje (para ENS compliance)
CREATE TABLE gratia.data_lineage (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    data_product_id UUID NOT NULL REFERENCES gratia.data_products(id) ON DELETE CASCADE,
    source_type     TEXT NOT NULL,        -- 'knowledge', 'data_product', 'external'
    source_id       UUID NOT NULL,
    transform       TEXT,                 -- descripción del transform
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- PII registry (para compliance)
CREATE TABLE gratia.pii_registry (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES gratia.tenants(id) ON DELETE CASCADE,
    data_product_id UUID NOT NULL REFERENCES gratia.data_products(id) ON DELETE CASCADE,
    column_name     TEXT NOT NULL,
    pii_type        TEXT NOT NULL,        -- 'email', 'dni', 'telefono', 'nombre', 'direccion', 'tarjeta'
    detected_by     TEXT NOT NULL,        -- 'regex', 'llm', 'manual'
    confidence      REAL NOT NULL DEFAULT 1.0,
    handling        TEXT NOT NULL DEFAULT 'mask',  -- inherited from data_product
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

**Glosario de términos:**

```sql
CREATE TABLE gratia.glossary (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES gratia.tenants(id) ON DELETE CASCADE,
    term            TEXT NOT NULL,
    definition      TEXT NOT NULL,
    synonyms        TEXT[] NOT NULL DEFAULT '{}',
    context         TEXT,                 -- ejemplo de uso
    data_product_id UUID REFERENCES gratia.data_products(id) ON DELETE SET NULL,
    owner_function  TEXT,                 -- misma regla: una definición, un owner
    status          TEXT NOT NULL DEFAULT 'draft'
        CHECK (status IN ('draft', 'in_review', 'production', 'deprecated')),
    approved_by     UUID REFERENCES gratia.users(id),
    approved_at     TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, term)              -- una definición canónica por término y tenant
);
```

**El admin edita y aprueba el glosario. Es la fuente de verdad semántica del tenant.** `UNIQUE (tenant_id, term)` es el enforcement de “una definición, un owner”: dos equipos no pueden publicar *revenue* en paralelo; el conflicto se resuelve en UI/servicios, no con dos filas.

**Companion opcional (no bloquea Gold):** `gratia.data_product_reconciliations` (pass/fail vs fuente de verdad externa, historial queryable). Convierte `certified` en propiedad del dato. Complejidad `M` / ~150 LOC; detonante: cliente pide cuadrar métrica certificada contra dashboard X.

#### 4.2.4. Gramática Gold — cinco tipos (2026-08-18)

> Canonical: [`OWL.md`](OWL.md) §10. Origen: Kanerika *Data Ontology for AI Agents*. Distingue semantic layer (cálculo) vs ontología (concepto + relaciones + reglas).

| `kind` | Obligatorio para `production` | No hacer |
|--------|-------------------------------|----------|
| `entity` | `canonical` vía Silver / `name` estable; synonyms | Tratar NER crudo como identidad canónica (hace falta ER, grafo Fase 5) |
| `event` | `occurred_at` + `recorded_at` en `source_config`; inmutable | Modelar eventos en UC-01/FAQ “porque el patrón existe” |
| `metric` | `formula`, `grain`, `anchors` no vacío, `owner_function` | Certificar una métrica flotante (sin ancla) o mezclar grains |
| `relationship` | dos extremos tipados (`entity`/`event`) | Dejar la relación solo como FK en Parquet invisible al agente |
| `rule` | predicado o texto versionado + owner | Enterrar churn/fraude en un job o en el system prompt |

Un objeto que no encaja en los cinco **no se inserta** en `data_products`. El knowledge (bronze) sigue existiendo sin esa restricción.

### 4.3. Pipeline medallion

```
   knowledge (Bronze)
        │
        │ DetectEntitiesJob (background)
        ▼
   entities + relations (Silver)
        │
        │ CreateDataProductFromEntities (UI manual + LLM-assisted)
        ▼
   data_products + glossary (Gold)
        │
        │ DataAgent binds to data_product
        ▼
   DataAgent operational (queries via DuckDB)

   # Ruta paralela (2026-08-09): datasource SQL → DP
   datasource (PostgreSQL externo)
        │
        │ SchemaExtractJob  [sesión: readonly + autocommit + statement_timeout=120s]
        ▼
   schema snapshot → data_product_candidate → L2 certify → Gold
```

**Jobs en background (siguiendo el patrón `gratia.background_jobs` del proyecto):**

| Job | Cuándo | Qué hace |
|---|---|---|
| `DetectEntitiesJob` | Al reindexar un knowledge | NER + relation extraction sobre los chunks |
| `RefreshGlossaryJob` | Periódico (semanal) | LLM sugiere términos nuevos basándose en queries del user |
| `PiiScanJob` | Al crear data_product | Regex + LLM detecta PII en columnas |
| `DataProductRefreshJob` | Periódico (configurable) | Re-ejecuta el source del data product si es dinámico |
| `SchemaExtractJob` (2026-08-09) | Tras probe OK / on-demand admin | Extrae catálogo semántico del datasource PG con sesión endurecida (§4.3.1); propone DP candidates |

#### 4.3.1 Hardening de sesión PostgreSQL (probe + extract → DP)

> **Origen (2026-08-09):** SchemaScribe / "AI Agents Can't Read Your Database". El discovery de DP desde un datasource **nunca** debe escribir ni dejar transacciones abiertas en la DB del cliente.
>
> **Estado actual (2026-10-07):** solo existe el probe PostgreSQL; `SchemaExtractJob` / `extract-schema` no está implementado en este árbol. Este contrato es requisito de aceptación si se agrega ese extractor, no una afirmación de cobertura actual.

Cuando `source_type` implica lectura de un **datasource PostgreSQL** externo (`sql_query` sobre datasource, o futuro `datasource_schema`), **tanto** `POST /datasources/{id}/probe` **como** `SchemaExtractJob` / `extract-schema` deben aplicar:

| Garantía | Equivalente SchemaScribe | Cómo en pgx / DSN | Por qué |
|----------|--------------------------|-------------------|---------|
| `readonly=True` | read-only session | `SET default_transaction_read_only = on` o `options=-c default_transaction_read_only=on` | Discovery de DP no muta datos del cliente |
| `autocommit=True` | no long txn | Queries sueltas; no `Begin` de larga duración | Evita bloquear vacuum en réplicas |
| `statement_timeout=120s` | statement timeout | `SET statement_timeout = '120s'` o `-c statement_timeout=120s` | Capar metadata/catalog queries |

**Requisitos de implementación:**

- Helper compartido en `internal/datasources/` (p.ej. `OpenPostgresReadOnly(ctx, config)`) usado por probe **y** extract — no duplicar DSN a mano.
- Tests: intento de `INSERT`/`UPDATE` en sesión de extract debe fallar; query que exceda 120s se cancela.
- Credenciales recomendadas en docs: rol solo-lectura en el lado cliente (defense in depth además del `default_transaction_read_only`).
- Tracked en P0 Seguridad ([`TODO.md`](../PUBLIC_ROADMAP.md)) y investigación NN 23 (`docs/private/docs/TODO_INVESTIGATIONS/23_schemascribe-datasource-grounding.md`, privado).

### 4.4. UI del admin — campos de formularios

**Form de crear un data product** (`/admin/data-products/new`):

| Sección | Campos |
|---|---|
| **Identidad** | `name` (slug), `display_name`, `description`, **`kind`** (entity/event/metric/relationship/rule) |
| **Gobierno** | `owner_function` (obligatorio para certificar), `owner_user_id` |
| **Métrica** (si `kind=metric`) | `formula`, `grain` (“una fila por…”), `anchors` |
| **Evento** (si `kind=event`) | `occurred_at` / `recorded_at` en `source_config`; corrección = nuevo evento |
| **Source** (radio) | Parquet path / SQL query / Entity query / From entities (auto-build) |
| **PII handling** | `allow` / `mask` / `redact` / `block` + checkbox "auto-detect PII" |
| **Glossary** (repeater) | term + definition + synonyms + owner; rechazo si el término ya existe en el tenant |
| **Preview** (read-only) | Top-N rows del dataset + row count + entities detectadas |
| **Acciones** | Save as draft / Submit review / Certify (`production`) |

**Form de crear un data agent** (`/admin/data-agents/new`):

| Sección | Campos |
|---|---|
| **Identidad** | `indicator` (slug), `name`, `description` |
| **Source** (radio) | **Data product `production`** (default Gold) / Knowledge (solo si Gold no está activo) / Custom Parquet / SQL query |
| **LLM** | dropdown `gratia.llms` (Bifrost-managed) |
| **Boot strategy** | fetch on boot / sidecar / sharded |
| **SQL Validator** | `max_rows` (default 10000), `max_time_ms` (default 5000), `allowed_functions` (multiselect) |
| **Warm pool** | enabled + size (default 1) |
| **Acciones** | Test (boot + pregunta de prueba antes de publicar) / Save / Publish |

**3 formas de crear un data product:**

1. **Manual**: el admin define `kind`, name, source, owner, glossary, PII handling (y formula/grain si métrica).
2. **Auto-build from entities**: el admin selecciona entidades detectadas; el sistema genera un DP `kind=entity` o `relationship` que las une.
3. **LLM-assisted**: el admin da una descripción ("quiero ventas mensuales por categoría"), el LLM sugiere `kind`, schema, source, glossary. El admin revisa y aprueba. El LLM **no** certifica.

**Botón "Test" en data agent**: el admin puede hacer una pregunta de prueba. El sistema bootea el data agent, ejecuta la pregunta, muestra el SQL generado y el resultado. Antes de publicar.

### 4.5. Tool de glosario — `lookup_definition` (2026-08-18)

> Enforcement mínimo de “meaning is data”. Sin SHACL. Detalle: [`OWL.md`](OWL.md) §10.4.

El data agent (y cualquier agente bound a DPs) **no afirma un término de negocio** sin consultar el catálogo:

| Tool | Input | Comportamiento |
|------|-------|----------------|
| `lookup_definition` | `term` | Devuelve fila `glossary` + DP `production` (definición, owner, synonyms, formula si métrica). Si no hay fila `production`: `{found:false}` — el agente **declara el hueco**, no elige el primer chunk. |
| `list_certified_objects` | `kind?`, `domain_path?` | Lista DPs `production` introspectables (NLQ, UI, otros agentes). |

**Reglas:**

- Binding: `agent.data_product_ids` (solo `production`). `knowledge_ids` crudos no son el bind cuando Gold está activo (NN 21).
- El system prompt **no** duplica definiciones; apunta al tool. Si la definición cambia, cambia la fila, no el prompt.
- Complejidad: `S`–`M` / ~120 LOC tools + tests / medio (el agente podría saltarse el tool) / `internal/tools` + agentrun allowlist / tests: término ausente → no afirma; término `deprecated` → no afirma.

### 4.6. Flujo end-to-end

**Admin path (crear un data product + data agent):**
```
1. Admin entra a /admin/data-products
2. Sube un Parquet o selecciona un knowledge existente
3. Define glossary (manual o auto-assist con LLM)
4. Marca PII handling
5. Publish (status='published')
6. Entra a /admin/data-agents
7. Selecciona el data product como source
8. Configura LLM, validator, warm pool
9. Test con una pregunta de prueba
10. Publish
```

**User path (usar el data agent):**
```
1. User entra a /chat (o /data-agents)
2. Selecciona el data agent "Sales QA Assistant"
3. Pregunta: "¿cuál fue el mes con más ventas en la región Norte?"
4. El sistema:
   - Busca el data agent bound
   - Lo bootea si está scale-0
   - LLM genera SQL basado en el schema
   - DuckDB ejecuta
   - LLM formatea respuesta
5. User recibe respuesta en milisegundos + puede ver el SQL generado (audit)
```

### 4.7. Diagrama de comunicación de un `Ask` (end-to-end)

> **Arquitectura:** 1 monorepo Go, 2 imágenes (api distroless + worker debian-slim con DuckDB), comunicación gRPC streaming sobre HTTP/2, contratos Arrow RecordBatches / NDJSON genéricos. **3 pods distintos** + LLM provider + storage S3-compatible.

```
                                                              ┌──────────────────────┐
                                                              │   LLM Provider       │
                                                              │   (Bifrost)          │
                                                              │   OpenAI / Anthropic  │
                                                              │   / Gemini / local   │
                                                              └──────────┬───────────┘
                                                                         ▲ ② Generate SQL
                                                                         │ ⑤ Format response
                                                                         │ (rows → NL)
   USER                                                                  │
    │                                                                    │
    │ ① POST /api/v1/data-agents/sales_qa/ask                           │
    │   { "question": "¿cuál fue el mes con más ventas en la región Norte?" } │
    ▼                                                                    │
┌─────────────────────────────────────────────────────────────────────────────┐
│  POD gratiamesh-api (distroless, CGO=0, 256Mi, NO DuckDB)                 │
│  ╔════════════════════════════════════════════════════════════════════╗     │
│  ║  HTTP Server (Eino + Bifrost + PG)                                ║     │
│  ║  ┌────────────────────────────────────────────────────────────┐  ║     │
│  ║  │  Step 1: Authn + RBAC + rate limit (token JWT)            │  ║     │
│  ║  │   • Valida user_id, tenant_id                              │  ║     │
│  ║  │   • Quota: tokens/mes del tenant                          │  ║     │
│  ║  └────────────────────────────────────────────────────────────┘  ║     │
│  ║                            │                                       ║     │
│  ║                            ▼                                       ║     │
│  ║  ┌────────────────────────────────────────────────────────────┐  ║     │
│  ║  │  Step 2: Schema cache (LRU)                                │  ║     │
│  ║  │   • Si cache miss → fetchSchemaFromWorker (gRPC)           │  ║     │
│  ║  └────────────────────────────────────────────────────────────┘  ║     │
│  ║                            │                                       ║     │
│  ║                            ▼                                       ║ ③ gRPC stream
│  ║  ┌────────────────────────────────────────────────────────────┐  ║  (HTTP/2)
│  ║  │  Step 3: SQL Validator (whitelist)                        │  ║ ──────────────────┐
│  ║  │   • DROP, DELETE, UPDATE → 400                              │  ║                   │
│  ║  │   • LIMIT ≤ 10000, max_time ≤ 5000ms                       │  ║                   │
│  ║  └────────────────────────────────────────────────────────────┘  ║                   │
│  ║                            │                                       ║                   │
│  ╚════════════════════════════════╬════════════════════════════════════╝     │
└───────────────────────────────────┼─────────────────────────────────────────┘
                                    │
                                    │ ④ gRPC streaming
                                    │  Body: { sql, data_agent_id, user_id }
                                    │  Stream: Arrow RecordBatches o NDJSON
                                    │
                                    ▼
┌─────────────────────────────────────────────────────────────────────────────┐
│  POD gratiamesh-worker (debian-slim, CGO=1, 2Gi, CON DuckDB)              │
│  ╔════════════════════════════════════════════════════════════════════╗     │
│  ║  gRPC server (HTTP/2)                                            ║     │
│  ║  ┌────────────────────────────────────────────────────────────┐  ║     │
│  ║  │  Step 1: Semaphore (Go channel, buffer=8)                 │  ║     │
│  ║  │   • Throttle: max 8 queries concurrentes                   │  ║     │
│  ║  │   • Queries sobrantes esperan en Go (no PG, no Redis)     │  ║     │
│  ║  └────────────────────────────────────────────────────────────┘  ║     │
│  ║                            │                                       ║     │
│  ║                            ▼                                       ║     │
│  ║  ┌────────────────────────────────────────────────────────────┐  ║     │
│  ║  │  Step 2: resolveParquet(data_agent_id)                    │  ║     │
│  ║  │   if size < 1.5GB:                                        │  ║     │
│  ║  │     LRU cache.get(agent) → return /tmp/data.parquet       │  ║     │
│  ║  │     LRU miss → download a emptyDir Memory (RAM)            │  ║     │
│  ║  │   else (>1.5GB):                                          │  ║     │
│  ║  │     return s3://bucket/path.parquet (HTTP range requests) │  ║     │
│  ║  └────────────────────────────────────────────────────────────┘  ║     │
│  ║                            │                                       ║     │
│  ║                            ▼                                       ║     │
│  ║  ┌────────────────────────────────────────────────────────────┐  ║     │
│  ║  │  Step 3: DuckDB (CGO, in-process)                         │  ║     │
│  ║  │   SET enable_external_access=false                         │  ║     │
│  ║  │   SET lock_configuration=true                              │  ║     │
│  ║  │   SET memory_limit=80%pod                                  │  ║     │
│  ║  │   SET max_expression_depth=1000                            │  ║     │
│  ║  │   SET threads=K8S_POD_CPU/1000                             │  ║     │
│  ║  │   SetMaxOpenConns(8) (Go)                                  │  ║     │
│  ║  │                                                            │  ║     │
│  ║  │   CREATE VIEW data AS SELECT * FROM read_parquet(...)      │  ║     │
│  ║  │   <user SQL>                                               │  ║     │
│  ║  │   → Arrow RecordBatches (o NDJSON)                        │  ║     │
│  ║  └────────────────────────────────────────────────────────────┘  ║     │
│  ║                            │                                       ║     │
│  ║                            ▼                                       ║     │
│  ║  ┌────────────────────────────────────────────────────────────┐  ║     │
│  ║  │  Step 4: Stream Arrow/NDJSON al API via gRPC               │  ║     │
│  ║  │   (la API solo es puente, NO interpreta los datos)        │  ║     │
│  ║  └────────────────────────────────────────────────────────────┘  ║     │
│  ║                            │                                       ║     │
│  ║                            ▼                                       ║     │
│  ║  ┌────────────────────────────────────────────────────────────┐  ║     │
│  ║  │  Step 5: Audit en gratia.data_agent_invocations           │  ║     │
│  ║  │   { user_id, data_agent_id, sql, duration_ms,              │  ║     │
│  ║  │     row_count, cold_start, error }                        │  ║     │
│  ║  └────────────────────────────────────────────────────────────┘  ║     │
│  ║                                                                    ║     │
│  ╚════════════════════════════════════════════════════════════════════╝     │
└─────────────────────────────────────────────────────────────────────────────┘
                                    │
                                    │ ⑥ Response stream
                                    │  { rows: [...], duration_ms, row_count }
                                    │
                                    ▼
   (back in POD api, step 4-5)
   ┌────────────────────────────────────────────────────────────┐
   │  Bifrost format (Bifrost)                                   │
   │   LLM recibe rows + question → respuesta en lenguaje natural│
   └────────────────────────────────────────────────────────────┘
                                    │
                                    ▼
                              ┌────────────┐
                              │   USER     │
                              │            │
                              │ ⑦ Response │
                              │ "El mes   │
                              │  con más  │
                              │  ventas   │
                              │  en la    │
                              │  región   │
                              │  Norte    │
                              │  fue      │
                              │  enero    │
                              │  2026     │
                              │  con     │
                              │  $15,000" │
                              └────────────┘
```

### Leyenda del diagrama

| # | Paso | Quién hace qué | Latencia |
|---|---|---|---|
| ① | User → API | POST `/api/v1/data-agents/X/ask` con la pregunta. | <10ms (red) |
| ② | API → LLM | Bifrost genera SQL basado en el schema del data agent. | 500-2000ms (LLM) |
| ③ | API → Worker | gRPC streaming con `{sql, data_agent_id, user_id}`. | 1-5ms (red interna) |
| ④ | Worker → Worker | Semaphore → resolveParquet → DuckDB → Arrow/NDJSON. | 5-200ms (DuckDB) |
| ⑤ | API → LLM | Bifrost recibe rows + question → respuesta NL. | 500-2000ms (LLM) |
| ⑥ | Worker → API | Stream gRPC con Arrow/NDJSON + row_count + duration. | 1-5ms (red interna) |
| ⑦ | API → User | HTTP response con la respuesta NL. | <10ms (red) |
| (audit) | Worker → PG | `data_agent_invocations` row con métricas. | 1-10ms (PG) |

**Total: ~2-4s** (vs ~3-6s con RAG tradicional + multiple retrievals). El LLM domina la latencia. La gRPC es despreciable.

### Componentes externos (no en el diagrama, pero críticos)

- **PostgreSQL** (gratia.tenants, gratia.users, gratia.data_agents, gratia.data_agent_invocations): el API lee metadata y RBAC; el worker escribe audit.
- **SeaweedFS** (S3-compatible): almacena los Parquets de los data products. El worker los lee con HTTP Range Requests.
- **LLM Provider** (Bifrost-mediated): OpenAI, Anthropic, Gemini, local. El API es el único que habla con el LLM; el worker es agnóstico al provider.
- **Cache distribuido** (futuro V2): el schema cache del API es local-in-memory. En V2 puede ser Redis para compartir entre pods.

### Diferencias con un sistema monolítico in-process

| | Monolito in-process (rechazado) | API + Worker separados (adoptado) |
|---|---|---|
| Distroless preservado en el API | ❌ roto (DuckDB CGO requiere libstdc++) | ✅ preservado |
| CGO=0 preservado en el API | ❌ roto | ✅ preservado |
| Latencia data agent | 0ms (in-process) | +1-5ms (gRPC interna) |
| Aislamiento de fallos | crash de DuckDB mata el API | crash de DuckDB solo mata el worker |
| Cold start API | +200-500ms (inicializa DuckDB) | 0ms (no carga DuckDB) |
| Update de DuckDB | rebuild monolito | rebuild solo worker |
| Memoria del pod API | +50-100MB (DuckDB embebido) | 256MB (sin DuckDB) |
| AISLAMIENTO DE FALLOS | ❌ | ✅ **punto crítico del rediseño** |

---

## 5. Decisiones arquitectónicas (resumen)

| # | Decisión | Resolución |
|---|---|---|
| 1 | Engine del data agent | DuckDB in-process en el **worker** (no en el API). CHDB backup. |
| 2 | Source del data agent | Data product (recomendado), knowledge directo, Parquet custom, o SQL query. |
| 3 | Validación de SQL | Whitelist (parser ANTLR) en el **API** antes de enviar al worker. Defense in depth. |
| 4 | Capa semántica | Medallion Bronze→Silver→Gold. Gold = catálogo `kind` ∈ {entity, event, metric, relationship, rule} + owner + glossary queryable (`lookup_definition`). PII registry. |
| 5 | NER default | GLiNER (zero-shot, configurable, sin coste). LLM-as-ner opt-in. |
| 6 | Cold start del data agent | Fetch on boot default. HTTP Range Requests para >1.5 GB. Sharded V3. |
| 7 | PII handling | 4 modos: allow/mask/redact/block. Auto-detect con regex + LLM. |
| 8 | Glosario | Per-tenant estricto (security B2B). Admin edita y aprueba. |
| 9 | Data products versionados | Sí, semver. Permite evolución sin romper data agents viejos. |
| 10 | Linaje | Tabla `gratia.data_lineage` con formato OpenLineage. Visualización en V2. |
| 11 | Concurrencia | Worker: `SetMaxOpenConns(8)` + Go channel semaphore. N lectores concurrentes OK. KEDA para escala. |
| 12 | Storage del Parquet | emptyDir Memory (`medium: Memory, sizeLimit`). DuckDB con VIEW (no TABLE). LRU eviction. |
| 13 | **Monorepo, 2 imágenes, 2 roles** | 1 monorepo Go, build tags `api` y `worker`. `gratiamesh-api` (distroless, CGO=0) y `gratiamesh-worker` (debian-slim, CGO=1). Mismo binario. |
| 14 | **Comunicación API ↔ worker** | gRPC streaming sobre HTTP/2 multiplexado. Contrato genérico: el worker devuelve Arrow RecordBatches o NDJSON, no columnas tipadas. |
| 15 | **Manejo de Parquets grandes** | >1.5 GB: HTTP Range Requests directo a S3 (DuckDB `httpfs`). No se descarga. Lee row groups por demanda. |
| 16 | **Throttle de queries en worker** | Go channels (`chan struct{}` con buffer = 8). No PG, no Redis. In-process. Cero latencia. |
| 17 | **LRU cache del Parquet** | emptyDir Memory con techo. Si llega un Parquet >techo, se evicta el menos usado recientemente. Background goroutine. |

**Decisiones detalladas:** §2.6.5 (concurrencia y hardening, 11 decisiones operacionales) y §9 (6 decisiones cerradas para OpenSpec, refresh/glosario/lineage/GLiNER/PII/SQL).

---

## 6. Out of scope (V1)

- ❌ Multi-data-agent con sharded fleet (V3, P3).
- ❌ PII detection con ML avanzado (V2). V1: regex + heurísticas.
- ❌ Streaming responses del data agent (V2). V1: response completa.
- ❌ Data products con transformaciones complejas (joins, ventanas, etc). V1: SELECT, aggregates, joins básicos.
- ❌ Auto-discovery de entidades cross-knowledge. V1: per-knowledge. V2: cross-knowledge.
- ❌ Marketplace de data products entre tenants. (D2 Federación).
- ❌ Export de data products como data sharing.

---

## 7. Plan de implementación

| Fase | Alcance | Effort | Criterio de éxito |
|---|---|---|---|
| **FASE 0** — V1 data agent simple | Migration 00039 (`data_agents`, `data_agent_schemas`, `data_agent_invocations`) + `internal/dataagent/` (Boot, Answer, SQL validator) + 5 flags hardening (incl. `enable_external_access`, `lock_configuration`, `memory_limit=80% pod`, `max_expression_depth`, `threads=N`) + emptyDir Memory con VIEW + readiness probe `/healthz` + `SetMaxOpenConns(8)` + endpoints CRUD/ask + UI admin con Test button. | ~1700 LOC backend + 500 UI, 2-3 sprints | Admin crea data agent desde Parquet, user pregunta en lenguaje natural, recibe respuesta con SQL + datos en <2s. |
| **FASE 0.8 (2026-07-05)** — DuckDB backend real | `internal/dataagent/backend_duckdb.go` (//go:build duckdb) + `backend_duckdb_nop.go` (stub para API) + `backend_factory.go` (dispatcher) + 4 tests + build tag `duckdb` para el binario worker. **Cierra el gap F0** que usaba MemoryBackend como placeholder. | ~340 LOC backend + 4 tests | Worker binario compila con `CGO=1 -tags duckdb`, hace `SELECT COUNT(*) FROM data` real contra un CSV, devuelve `int64(3)`. API binario (sin tag) sigue usando MemoryBackend. |
| **FASE 1** — Silver layer (entities + relations) | Migration 00040 (`entities`, `entity_relations`) + `internal/semantics/ner.go` con GLiNER + `DetectEntitiesJob` (background al reindexar knowledge) + UI `/admin/semantics/{entities,relations}`. | ~1200 LOC backend + 400 UI, 2 sprints | Al reindexar un knowledge, el sistema detecta entidades y relaciones, las muestra en UI, el admin puede editar/aprobar. |
| **FASE 2** — Gold layer (data products + glossary + PII) | Migration 00041 (`data_products` con `kind`/`owner`/`formula`/`grain`/`anchors`, `data_lineage`, `pii_registry`, `glossary`) + `internal/dataproducts/service.go` + UI `/admin/data-products` (3 modos) + PII scanner + glossary UI + tools `lookup_definition` / `list_certified_objects` + binding `data_product_ids` + refresh. Certificar métrica exige formula+grain+anchors+owner. | `L` / ~2500 backend + ~950 UI / medio / dataproducts+tools | Admin certifica un DP; data agent bound a `production`; pregunta por un término sin glosario → el agente declara el hueco (no afirma). |
| **FASE 3** — Sharded fleet (P3, futuro) | Master agent con router + sharding por hash/partition + combinar resultados cross-shard + UI configurar shards. | ~1000 LOC + 200 UI, 3-4 sprints | Un solo data agent lógico con N workers, cada uno con su shard. |

**Total V1+V2: ~5200 LOC, 7-9 sprints (~3-5 meses).** FASE 3 condicional.

---

## 8. Riesgos y mitigaciones

| Riesgo | Mitigación |
|---|---|
| **LLM genera SQL peligroso** (DROP, etc) | Whitelist de keywords + parser SQL + LIMIT forzado. Test exhaustivo con adversarial queries. |
| **DuckDB consume demasiada memoria** con Parquet >1GB | Validar tamaño al boot, rechazar >500MB, sugerir sidecar. |
| **GLiNER no detecta entidades del dominio** | LLM-as-ner opt-in por knowledge. El admin puede editar el output. |
| **PII detection falla (falso negativo)** | Doble capa: regex + LLM. Audit en `gratia.pii_registry`. ENS compliance requiere review manual también. |
| **Glosario inconsistente entre data products** | Tabla única `gratia.glossary` per tenant, con `data_product_id` opcional. El admin mantiene la coherencia. |
| **Data product con source dinámico (SQL query) rompe al cambiar schema** | Validar schema al boot. Si no coincide, marcar `status='failed'`. |
| **Cold start mata latencia del data agent** | Warm pool (config). Pre-boot al deploy. Cache del schema. |
| **NER/relation extraction consume muchos tokens** | Límite: máximo 1 entity cada 100 chars. Mostrar coste estimado antes de ejecutar. |

---

## 9. Decisiones cerradas para OpenSpec

> **Origen (2026-07-02):** Decisiones tomadas en este hilo con justificación detallada de Fernando. Antes eran "pendientes"; ahora son **cerradas** con criterios claros.

### 9.1. ¿Auto-refresh de data products?

**Decisión:** V1 = manual o basado en eventos (webhooks). V2 = cron.

**Por qué:** El Cron tradicional es peligroso en Big Data porque refresca datos incluso si el origen no ha cambiado, gastando cómputo. En V1, exponer un endpoint/webhook (`POST /api/v1/data-products/{id}/refresh`) para que el orquestador que actualiza el S3 (Airflow, Mage, GitHub Actions, dbt, Dagster, etc) notifique al sistema que hay un nuevo Parquet disponible.

**Flujo V1:**

```
Data orchestrator (Airflow, dbt, etc.)  →  actualiza Parquet en S3
                                            ↓
                                         POST /api/v1/data-products/{id}/refresh
                                            ↓
                                         Operator dispara FederationPullJob
                                         en TODAS las réplicas del data agent
                                         bound a ese data product.
```

**Beneficios:**
- **Solo se refresca cuando hay datos nuevos.** Cero cómputo wasted.
- **Compatible con cualquier orchestrator** (Airflow, Mage, Dagster, dbt cloud, GitHub Actions, scripts bash).
- **Idempotente**: si el webhook se dispara 2 veces, no hay problema (la versión del Parquet es la misma).

**V2 (cuando se necesite):**
- Cron-style en background (siguiendo el patrón `gratia.background_jobs`).
- Solo si el admin reporta "no quiero depender del orchestrator externo".
- Default: OFF. El admin opta-in.

### 9.2. ¿Glosario compartido entre tenants o per-tenant?

**Decisión:** Estrictamente per-tenant.

**Por qué:** La filtración de metadatos es un riesgo de seguridad crítico en arquitecturas B2B. El glosario de una empresa de salud contiene terminología confidencial (nombres de procedimientos, sistemas internos, jerga clínica) que otra empresa no debe ver. Compartir glosarios destruye tu frontera de multi-tenancy.

**Implementación:**
- La tabla `gratia.glossary` ya tiene `tenant_id` como parte de la UNIQUE constraint (definida en §4.2.3 del plan).
- Row-level security (RLS) en PG: `USING (tenant_id = current_setting('app.tenant_id')::uuid)`. O WHERE explícito en cada query (más simple, menos performante).
- **NO se permite** `SELECT * FROM gratia.glossary` sin `WHERE tenant_id = ?`.

**Excepción (Glosario Base de Sistema):**
- Se puede ofrecer un "Glosario Base de Sistema" con estándares de la industria (ISO 27001, ENS, RGPD terms, etc).
- Cada tenant **hereda una copia aislada** al crear su tenant. NO se comparte en vivo, se copia al provisioning.
- El admin del tenant puede editar/eliminar los términos heredados sin afectar a otros tenants.

**V3 (futuro, no antes):**
- Marketplace de glosarios: un tenant puede publicar un glosario (anonimizado) que otros pueden importar. Con approval flow. Multi-tenancy estricto se mantiene.

### 9.3. ¿Lineage graph visualizable en UI?

**Decisión:** V2 (P2). En V1 solo persiste el JSON del linaje.

**Por qué:** Construir interfaces de grafos interactivas consume muchísimo tiempo de frontend (D3.js, vis.js, react-flow, etc). En V1, asegurarse de que el motor registre el linaje en formato **OpenLineage (JSON)** en la base de datos. Con que el dato esté guardado y disponible en la API, se puede posponer la visualización estética para V2 sin acumular deuda técnica en el backend.

**V1: persistencia (lo que sí se hace):**
- Tabla `gratia.data_lineage` con `data_product_id`, `source_type`, `source_id`, `transform`, `created_at` (definida en §4.2.3).
- Cada vez que un data product se refresca, se registra una nueva fila de linaje.
- Endpoint `GET /api/v1/data-products/{id}/lineage` devuelve el JSON completo (compatible con OpenLineage spec).

**V2: visualización (lo que se pospone):**
- Endpoint `GET /api/v1/data-products/{id}/lineage/graph` devuelve nodos y edges para grafo (D3.js / vis.js).
- UI: componente `<LineageGraph>` que renderiza el DAG con colores por source_type.
- Interacción: click en nodo → detalle del recurso.

**Por qué OpenLineage spec:**
- Estándar open-source de la Linux Foundation.
- Compatible con Marquez, DataHub, OpenMetadata.
- Si el cliente ya usa una herramienta de governance, el JSON de GratiaMesh es importable.

**Criterio de éxito V1:**
- ✅ El linaje está guardado en `gratia.data_lineage` con formato OpenLineage.
- ✅ El endpoint `GET /api/v1/data-products/{id}/lineage` devuelve el JSON completo.
- ❌ NO hay UI de grafo (es V2).

### 9.4. (mantenido) ¿GLiNER default o LLM-as-ner?

**Decisión:** GLiNER como default. LLM-as-ner opt-in por knowledge.

### 9.5. (mantenido) ¿PII detection con LLM o solo regex?

**Decisión:** V1: regex + heurísticas. V2: añadir LLM opt-in por data product.

### 9.6. (mantenido) ¿Data product con SQL query editable?

**Decisión:** Editable con guardrails (admin puede tunear, pero con validación de solo-lectura).

### 9.7. ¿Ontología OWL runtime vs catálogo Gold? (2026-08-18)

**Decisión:** catálogo Gold con `kind` + owner + tool de glosario. **No** runtime OWL/SPARQL. Ontología de plataforma (`gm:`) sigue en [`OWL.md`](OWL.md); ontología de dominio del cliente = filas `data_products`/`glossary`. Eventos bi-temporales = opt-in (`kind=event`), no default. Reconciliación vs dashboard externo = companion opcional, no bloquea FASE 2.

**Por qué:** un agente amplifica la primera definición que encuentra. El contrato mínimo es “no afirmar sin fila `production`”. Un triple store rompe PostgreSQL único (C4 opción D).

---

## 10. Referencias

`DUCKDB_OPPORTUNITIES.md` (DuckDB como OLAP) · `OPEN_SOURCE_STRATEGY.md §3 L4` (data products, PII, linaje ENS) · `PRODUCT_STRATEGY.md §2` (P0 metadatos) · `SANDBOX_PLAN.md` (modo A image-based) · `PLAN_AGENTIC_RAG.md` (RAG multi-step) · `RAG_ARCHITECTURES_ANALYSIS.md` · `MICROSOFT365_KNOWLEDGE_IMPLEMENTATION.md` · `OWL.md` §10 (plataforma vs dominio; gramática Gold) · NN 21 (medallion) · `GRAPH_MEMORY_PLAN.md` (graph retrieval; ER Fase 5 = identidad de `entity`) · QCon India talk (Palo Alto Networks) · Kanerika *Data Ontology for AI Agents* (2026-08-06; absorbido 2026-08-18).

---

