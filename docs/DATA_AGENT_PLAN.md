# DATA_AGENT_PLAN.md — Self-contained data agents + capa semántica de knowledges

> **Estado:** Plan de diseño. Investigación 2026-07-02.
> **Triggers (origen):**
> 1. QCon India talk "Building self-service platform for stateful data agents" (Palo Alto Networks) — self-contained data agents con DuckDB/CHDB.
> 2. Petición de Fernando (2026-07-02) — capa semántica sobre knowledges con glosario técnico, entidades, data products versionados, capa medallion.
>
> **Relación con otros planes:**
> - `DUCKDB_OPPORTUNITIES.md` — ya documenta DuckDB como OLAP. Este plan es la V2 (data agent engine).
> - `OPEN_SOURCE_STRATEGY.md` §3 L4 (Conocimiento) — menciona "Data products versionados" como Enterprise. Este plan es el detalle.
> - `PRODUCT_STRATEGY.md` §2 — "P0 metadatos, citas, chunking" ya en P0. Este plan añade la capa semántica.
> - `SANDBOX_PLAN.md` — el data agent usa el modo A image-based (DuckDB como sidecar) o modo B script-based (DuckDB como SDK).

---

## TL;DR

**Recomendación:** introducir un **nuevo tipo de artefacto** en GratiaMesh, el **Data Agent**, que combina:

1. **Un agente conversacional** (LLM + reasoning loop) que responde preguntas en lenguaje natural sobre un dataset.
2. **Una base de datos local** (DuckDB in-process o sidecar volume) que contiene el dataset pre-cargado, sin network hop a PG.
3. **Una capa semántica** (medallion) que enriquece el dataset con:
   - **Bronze**: dataset crudo (Parquet, CSVs, etc).
   - **Silver**: dataset limpio + entidades detectadas + relaciones.
   - **Gold**: data products versionados, con glosario, con PII tagging.

**El admin gestiona los data products en una UI dedicada. Los usuarios invocan el data agent con preguntas en lenguaje natural. La latencia es ~miliseconds (no segundos como en RAG tradicional).**

**3 niveles de madurez:**

| Nivel | Qué es | Latencia | Effort |
|---|---|---|---|
| **V1 — Data agent simple** | DuckDB in-process con un Parquet cargado al boot. LLM genera SQL, DuckDB ejecuta. | ~10-50ms | 2-3 sprints |
| **V2 — Capa semántica + medallion** | Bronze→Silver→Gold pipeline, glosario automático, data products versionados, PII tagging | ~10-50ms query, ~minutos index | 4-6 sprints |
| **V3 — Multi-data-agent + sharded fleet** | Master agent que distribuye queries a N data agents (cada uno con su shard) | ~10-50ms + routing | 3-4 sprints |

---

## 1. Por qué self-contained data agent

### 1.1. El problema

Un agente que hace RAG tradicional hoy:

```
User → agente → monolito → PG (knowledge_chunks + embeddings) → top-5 chunks → LLM
```

Esto tiene 3 problemas:

1. **Round trip a PG en cada retrieval** — ~50-200ms por retrieval. En un agentic loop multi-step (5-10 iteraciones), se acumulan 250ms-2s solo de PG.
2. **Solo retorna texto, no datos** — RAG devuelve chunks de texto. El agente no puede hacer "suma estos valores" o "agrupa por categoría" sin que el LLM se lo invente.
3. **No hay razonamiento sobre los datos** — el LLM solo resume lo que el chunk dice. No puede decir "esta columna tiene N outliers" o "el 80% se concentra en X categoría".

### 1.2. Lo que el video aporta

Un data agent con DuckDB local:

```
User → agente → DuckDB (in-memory) → resultados SQL → LLM → respuesta
```

**Beneficio:** latencia milisegundos (sin network hop a PG), razonamiento verdadero sobre datos (SQL aggregations), cero ambigüedad (la respuesta es un valor exacto, no una paráfrasis del LLM).

### 1.3. Lo que NO es self-contained

Importante distinguir (del QCon talk):

| Tipo | Qué es | Estado | Caso |
|---|---|---|---|
| **Stateless** | El user provee el context cada vez. | Agente clásico | Simple queries |
| **Stateful** | Mantiene state across sessions (caches, memoria). | Agent multi-turn | Conversaciones largas |
| **Self-contained** | **DB + engine DENTRO del agente.** | **Este plan** | Dashboards dinámicos, real-time analytics |
| **Hybrid** | Self-contained + algo de state externo. | Variante | El más común en producción |

Self-contained **no es** lo mismo que stateful. Self-contained es "el agente tiene la DB local" (sin estado persistente). Stateful es "mantiene memoria entre sesiones".

### 1.4. Por qué DuckDB (no CHDB, no PG, no ClickHouse)

| Opción | Pros | Contras | Veredicto |
|---|---|---|---|
| **DuckDB in-process** | In-process, embedido, ~50MB, SQL completo, Parquet nativo, perfecto para OLAP local | No escala a >100GB | ✅ **Default para V1** |
| **CHDB (ClickHouse embedido)** | Columnar, rápido para analytics pesados | Menos maduro que DuckDB, memoria mayor | Backup para casos columnar |
| **ClickHouse externo** | Escala a TB | Latencia de network hop (mata el agente) | ❌ Contradice el principio |
| **PG externo** | Ya existe | Mismo problema de network hop + no es OLAP | ❌ Contradice el principio |
| **Polars/Rust in-process** | Muy rápido | Menos SQL-like, ecosistema Python | Considerar V3 si hay presión de performance |

**Decisión cerrada:** DuckDB. Ya tienes `DUCKDB_OPPORTUNITIES.md` que cubre la base. Este plan es la extensión.

---

## 2. Concepto 1 — Self-contained data agent (punto 1 del video)

### 2.1. El agente (V1)

**Componentes mínimos:**

```go
// internal/dataagent/agent.go
package dataagent

type DataAgent struct {
    ID          string
    Name        string
    Indicator   string  // unique
    LLM         *BifrostClient  // for SQL generation
    DuckDB      *sql.DB         // in-memory, per-agent
    ParquetPath string          // dataset to load on boot
    Schema      string          // SQL schema (auto-extracted from Parquet)
    CreatedAt   time.Time
}

func (a *DataAgent) Boot(ctx context.Context) error {
    // 1. Descargar Parquet a un path local (emptyDir montado en /tmp del pod)
    //    Esto evita el round-trip a S3 en cada query y permite que DuckDB
    //    procese los datos a velocidad de vértigo desde archivo local.
    if err := a.downloadToLocal(ctx); err != nil {
        return err
    }

    // 2. Abrir DuckDB apuntando a un archivo WAL local (no :memory:).
    //    Ventaja: si el proceso muere a mitad de un query, el WAL se
    //    recupera. Con :memory: perderíamos el estado completo.
    db, err := sql.Open("duckdb", "/tmp/data-agent.duckdb")
    if err != nil { return err }

    // 3. Crear VIEW (no TABLE) sobre el Parquet local.
    //    Ventaja: DuckDB no duplica los datos en RAM. Lee del archivo
    //    y solo cachea en memoria lo que necesita (índices, agregaciones).
    //    Antes con CREATE TABLE AS SELECT * FROM read_parquet(...) duplicábamos
    //    el consumo: Parquet comprimido en /tmp + tabla descomprimida en RAM.
    _, err = db.ExecContext(ctx,
        fmt.Sprintf("CREATE VIEW data AS SELECT * FROM read_parquet('/tmp/data.parquet')"))
    if err != nil { return err }

    // 4. Extraer schema (LLM o heurística)
    a.Schema = a.ExtractSchema(ctx, db)
    a.DuckDB = db
    return nil
}

func (a *DataAgent) downloadToLocal(ctx context.Context) error {
    // Descargar Parquet de SeaweedFS/S3 al emptyDir /tmp del pod.
    // El emptyDir vive en la RAM del nodo (medium: Memory), lo que hace
    // que el acceso sea aún más rápido que disco.
    // Implementación: GET al endpoint SeaweedFS, write a /tmp/data.parquet.
    // ... (código específico de SeaweedFS client)
    return nil
}

func (a *DataAgent) Answer(ctx context.Context, question string) (string, error) {
    // 1. LLM genera SQL basado en schema + question
    sql := a.LLM.GenerateSQL(ctx, question, a.Schema)
    // 2. Validar SQL (whitelist de operaciones: solo SELECT, no DROP/DELETE)
    if err := validateSQL(sql); err != nil { return "", err }
    // 3. Ejecutar en DuckDB local
    rows, _ := a.DuckDB.QueryContext(ctx, sql)
    // 4. LLM formatea respuesta en lenguaje natural
    return a.LLM.NaturalLanguage(ctx, question, rows), nil
}
```

**Latencia esperada:**
- Boot: ~200-500ms (cargar Parquet de 100MB).
- Query: ~5-20ms (DuckDB in-memory, sin network).
- LLM (SQL generation + natural language): ~1-3s.
- **Total: ~1-3s** (vs ~3-6s con RAG tradicional + multiple retrievals).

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

**Qué hace cada flag:**

| Flag | Qué bloquea | Por qué |
|---|---|---|
| `enable_external_access = false` | `read_csv('file:///etc/passwd')`, `read_parquet('s3://...')` desde el LLM, `INSTALL` extensions, `LOAD` extensions, `COPY` a filesystem, `SELECT * FROM glob(...)` | El LLM no puede tocar nada fuera del proceso. La única fuente de datos es la tabla `data` que el admin creó. |
| `lock_configuration = true` | Cualquier `SET` posterior (incluso del LLM) | Aunque el LLM alucine `SET enable_external_access = true`, no se aplica. |
| `memory_limit = '80% del pod'` | Query que consume más de lo asignado al motor | DoS protection. Calculado al boot desde `K8S_POD_MEMORY_LIMIT_BYTES * 0.8`. Configurable por data agent. |
| `SetMaxOpenConns(8)` en Go | N conexiones DuckDB simultáneas (cada goroutine abre 1) | Connection pool cap. Queries sobrantes hacen **cola en Go** (no en DuckDB). Default 8 = 1 conexión por core en pods típicos. Configurable. |
| `max_expression_depth = 1000` | Expresiones recursivas infinitas | DoS protection. |
| `threads = N (del pod, no del nodo)` | Default DuckDB usa todos los cores del nodo físico → context-switching brutal si el pod tiene limit `1 CPU` y el nodo tiene 32 cores | Alinea paralelismo del motor con el límite de CPU del pod. Detectado via env vars (Downward API) o cgroup. Default conservador 2. Configurable. |

**Test adversarial (qué intentamos romper):**

| Intento del LLM | Bloqueado por |
|---|---|
| `SELECT * FROM read_parquet('/etc/passwd')` | `enable_external_access = false` |
| `INSTALL httpfs; LOAD httpfs; SELECT * FROM 'https://evil.com'` | `enable_external_access = false` |
| `SET enable_external_access = true; SELECT ...` | `lock_configuration = true` |
| `SELECT * FROM (SELECT 1) t1, (SELECT 1) t2, ... t100` (cross join) | `max_memory` + `max_expression_depth` |
| `SELECT generate_series(1, 1000000000)` (DoS) | `max_memory` + `max_expression_depth` + `LIMIT` del validator |
| `ATTACH '/tmp/evil.duckdb'; SELECT * FROM evil.something` | `enable_external_access = false` |

**Defense in depth — el orden importa:**

1. **Capa 1: SQL validator de Go** (parser ANTLR, whitelist de keywords, max rows, max time).
2. **Capa 2: Hardening del motor DuckDB** (los 4 SET de arriba).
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

**Implementación:** el `DataAgent` tiene un `Boot()` que carga el Parquet de SeaweedFS al inicio. Si el container muere y se recrea (scale-to-zero), el nuevo hace fetch again.

**Pro:** simple, sin state externo.
**Contra:** si el Parquet es >500MB, el boot tarda. **Para >500MB → sidecar.**

**Caso real para GratiaMesh:** UC-04 text-to-SQL. Un agente tiene un Parquet con la metadata de las tablas de un cliente (10K tablas, ~200MB). Al boot, el agente carga el Parquet. El LLM puede hacer queries sobre el schema ("dame las tablas que tengan 'customer' en el nombre"). Sin network hop durante el query.

### 3.2. Sidecar volume (V1.5, con SANDBOX)

**Implementación:** modo A image-based del SANDBOX_PLAN. El data agent es una imagen Docker con:
- El binario Go de GratiaMesh.
- Un volume mount con el dataset (Parquet, CSV, etc).
- DuckDB carga del volume al boot (network = 0).

**Pro:** instant boot, datasets grandes OK.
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

---

## 4. Concepto 3 — Capa semántica (medallion) sobre knowledges (la idea de Fernando)

> **Esta es la parte que no está en el video. Es la propuesta de Fernando (2026-07-02) que conecta los data agents con la metadata de los knowledges existentes.**

### 4.1. La idea

Hoy un `gratia.knowledge` es: un source (file, s3, git, drive) + extracción con Tika + chunks + embeddings. Es **datos crudos sin semántica**.

La capa semántica añade:

```
┌─────────────────────────────────────────────────────────────┐
│ GOLD LAYER  (data products versionados)                    │
│  - data_product_001: "Ventas mensuales consolidadas"       │
│  - data_product_002: "Inventario por categoría"            │
│  - data_product_003: "Tickets PII" (mascarado)              │
│  - Cada uno con: schema, glosario, linaje, PII tags        │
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
    name            TEXT NOT NULL,           -- "ventas_mensuales"
    display_name    TEXT NOT NULL,           -- "Ventas Mensuales"
    description     TEXT,
    version         TEXT NOT NULL DEFAULT '1.0.0',  -- semver
    status          TEXT NOT NULL DEFAULT 'draft'
        CHECK (status IN ('draft', 'published', 'deprecated', 'archived')),
    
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
    approved_by     UUID REFERENCES gratia.users(id),
    approved_at     TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, term)
);
```

**El admin edita y aprueba el glosario. Es la fuente de verdad semántica del tenant.**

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
```

**Jobs en background (siguiendo el patrón `gratia.background_jobs` del proyecto):**

| Job | Cuándo | Qué hace |
|---|---|---|
| `DetectEntitiesJob` | Al reindexar un knowledge | NER + relation extraction sobre los chunks |
| `RefreshGlossaryJob` | Periódico (semanal) | LLM sugiere términos nuevos basándose en queries del user |
| `PiiScanJob` | Al crear data_product | Regex + LLM detecta PII en columnas |
| `DataProductRefreshJob` | Periódico (configurable) | Re-ejecuta el source del data product si es dinámico |

### 4.4. UI del admin — crear un data product

```
┌──────────────────────────────────────────────────────────────┐
│ Data Products > Nuevo                                        │
│                                                                │
│ Nombre: [ventas_mensuales          ]                         │
│ Display: [Ventas Mensuales           ]                        │
│ Descripción: [Consolidado de ventas por mes y categoría   ]  │
│                                                                │
│ Source:                                                       │
│   ( ) Parquet path  [____________________]                    │
│   ( ) SQL query    [____________________]                     │
│   ( ) Entity query [____________________]                     │
│   ( ) From entities (auto-build)  [auto-detect ▼]            │
│                                                                │
│ PII handling: ( ) allow  ( ) mask  ( ) redact  ( ) block     │
│ Auto-detect PII: [✓]                                         │
│                                                                │
│ Glossary:                                                     │
│   [+] Add term                                                │
│   - "monto": Importe total en euros, sin IVA                  │
│              Synonyms: [importe, total, valor]                │
│              [✓] Auto-approved                              │
│                                                                │
│ Preview (read-only):                                         │
│   ┌─────────────┬──────┬────────┐                           │
│   │ mes         │ monto│ region │                           │
│   ├─────────────┼──────┼────────┤                           │
│   │ 2026-01     │ 12000│ Norte  │                           │
│   │ 2026-02     │ 15000│ Sur    │                           │
│   │ ...         │ ...  │ ...    │                           │
│   └─────────────┴──────┴────────┘                           │
│   Row count: 24     Sample detected entities: [mes, monto]   │
│                                                                │
│ [Cancel]                          [Save as draft] [Publish]  │
└──────────────────────────────────────────────────────────────┘
```

**3 formas de crear un data product:**

1. **Manual**: el admin define name, source, glossary, PII handling.
2. **Auto-build from entities**: el admin selecciona entidades detectadas, el sistema genera un data product que las une.
3. **LLM-assisted**: el admin da una descripción ("quiero ventas mensuales por categoría"), el LLM sugiere schema, source, glossary. El admin revisa y aprueba.

### 4.5. UI del admin — crear un data agent

```
┌──────────────────────────────────────────────────────────────┐
│ Data Agents > Nuevo                                          │
│                                                                │
│ Indicator: [sales_qa_assistant]                              │
│ Name: [Sales QA Assistant]                                    │
│ Description: [Responde preguntas sobre ventas]                │
│                                                                │
│ Source:                                                       │
│   ( ) Data product   [ventas_mensuales ▼]                    │
│   ( ) Knowledge      [____________________]                   │
│   ( ) Custom Parquet [____________________]                   │
│   ( ) SQL query      [____________________]                   │
│                                                                │
│ LLM:           [openai-gpt4-corporate ▼]                     │
│ Boot strategy: ( ) fetch on boot  ( ) sidecar ( ) sharded    │
│                                                                │
│ SQL Validator:                                                 │
│   Max rows: [10000]                                           │
│   Max time (ms): [5000]                                       │
│   Allowed functions: [SELECT, AGGREGATES, JOINS ▼]            │
│                                                                │
│ Warm pool: [✓ enabled]  Size: [1]                           │
│                                                                │
│ [Cancel]                          [Test]  [Save]  [Publish]  │
└──────────────────────────────────────────────────────────────┘
```

**Botón "Test"**: el admin puede hacer una pregunta de prueba. El sistema bootea el data agent, ejecuta la pregunta, muestra el SQL generado y el resultado. Antes de publicar.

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

---

## 5. Decisiones cerradas

### 5.1. Decisiones arquitectónicas

| # | Decisión | Resolución |
|---|---|---|
| 1 | **Engine del data agent** | DuckDB in-process. CHDB como backup. |
| 2 | **Source del data agent** | Data product (recomendado) o knowledge directo o Parquet custom. |
| 3 | **Validación de SQL** | Whitelist + LIMIT + max query time. Bloquea DROP/DELETE/etc. |
| 4 | **Capa semántica** | Medallion Bronze→Silver→Gold. Entities + relations + data products + glossary + PII registry. |
| 5 | **NER default** | GLiNER (zero-shot, configurable, sin coste). LLM-as-ner opt-in. |
| 6 | **Cold start del data agent** | Fetch on boot default. Sidecar para >500MB. Sharded V3. |
| 7 | **PII handling** | 4 modos: allow/mask/redact/block. Auto-detect con regex + LLM. |
| 8 | **Glosario** | El admin edita y aprueba. Es la fuente de verdad semántica. |
| 9 | **Data products versionados** | Sí, semver. Permite evolución sin romper data agents viejos. |
| 10 | **Linaje** | Tabla `gratia.data_lineage` para ENS compliance. |

### 5.2. Decisiones de planes anteriores referenciadas

- `DUCKDB_OPPORTUNITIES.md` §X — DuckDB como OLAP. Este plan es DuckDB como **data agent engine**.
- `OPEN_SOURCE_STRATEGY.md` §3 L4 — "Data products versionados, clasificación PII, masking declarativo, linaje ENS". Este plan es el detalle.
- `PRODUCT_STRATEGY.md` §2 — "P0 metadatos, citas, chunking". Este plan es la capa semántica sobre eso.
- `SANDBOX_PLAN.md` — Data agent usa modo A image-based (DuckDB en sidecar).

### 5.3. Decisiones del usuario (Fernando, 2026-07-02)

- **Capa semántica sobre knowledges, no separada.** Los data products derivan de knowledges existentes, no de silos paralelos.
- **Capa medallion (Bronze→Silver→Gold).** Reutiliza la metáfora de medallion architecture de data engineering.
- **Glosario técnico + entidades + PII tagging.** Es el "compilador" del dato: parsing + análisis léxico + sintáctico + tipos.
- **Gestión del admin en UI.** No es automático; el admin edita, aprueba, gestiona.
- **Prioridad ALTA** (a confirmar con detonante).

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

## 7. Plan de implementación (orden recomendado)

### 7.1. FASE 0 — Concepto 1 (V1 data agent simple, sin capa semántica)

- [ ] Migration 00039 (`gratia.data_agents`, `gratia.data_agent_schemas`, `gratia.data_agent_invocations`).
- [ ] `internal/dataagent/agent.go` con Boot + Answer.
- [ ] `internal/dataagent/sql_validator.go` con whitelist.
- [ ] Endpoints CRUD + boot + ask.
- [ ] UI básica: `/admin/data-agents` con form + test button.
- [ ] UI user: `/data-agents/{indicator}/ask` con chat simple.
- [ ] Tests E2E: 5 preguntas tipo sobre un Parquet de ejemplo.

**Criterio de éxito:** admin crea un data agent desde un Parquet, user pregunta en lenguaje natural, recibe respuesta con SQL + datos en <2s. **Effort: 2-3 sprints. ~1200 LOC backend + 500 LOC UI.**

### 7.2. FASE 1 — Concepto 2 (Silver layer: entities + relations)

- [ ] Migration 00040 (`gratia.entities`, `gratia.entity_relations`).
- [ ] `internal/semantics/ner.go` con GLiNER como default.
- [ ] Job `DetectEntitiesJob` (background) que corre al reindexar un knowledge.
- [ ] UI: `/admin/semantics/entities` para ver/editar entidades detectadas.
- [ ] UI: `/admin/semantics/relations` para ver/editar relaciones.

**Criterio de éxito:** al reindexar un knowledge, el sistema detecta entidades y relaciones, las muestra en UI, el admin puede editar/aprobar. **Effort: 2 sprints. ~800 LOC backend + 400 LOC UI.**

### 7.3. FASE 2 — Concepto 3 (Gold layer: data products + glossary + PII)

- [ ] Migration 00041 (`gratia.data_products`, `gratia.data_lineage`, `gratia.pii_registry`, `gratia.glossary`).
- [ ] `internal/dataproducts/service.go` con CRUD.
- [ ] UI: `/admin/data-products` con form de creación (manual + auto-build from entities + LLM-assisted).
- [ ] PII detection: regex + LLM (en background).
- [ ] Glossary UI: editar/aprobar términos.
- [ ] Data agent binding: en `/admin/data-agents`, el source ahora puede ser "Data product".

**Criterio de éxito:** admin crea un data product desde entidades detectadas, define glossary y PII handling, lo publica. Data agent se bind al data product. **Effort: 3-4 sprints. ~1500 LOC backend + 800 LOC UI.**

### 7.4. FASE 3 — Multi-data-agent, sharded fleet (P3)

- [ ] Master agent con router.
- [ ] Sharding por hash o por partition key.
- [ ] Combinar resultados cross-shard.
- [ ] UI: configurar shards.

**Criterio de éxito:** un solo data agent lógico con N workers, cada uno con su shard. **Effort: 3-4 sprints. ~1000 LOC backend + 200 LOC UI.**

### 7.5. Resumen de effort total V1+V2

- **Fase 0** (data agent simple): 2-3 sprints
- **Fase 1** (Silver): 2 sprints
- **Fase 2** (Gold): 3-4 sprints
- **Total V1+V2**: **7-9 sprints (~3-5 meses)**.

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

---

## 10. Referencias

- **QCon India talk** (Palo Alto Networks, principal engineer, "Building self-service platform for stateful data agents") — self-contained data agent con DuckDB/CHDB.
- `DUCKDB_OPPORTUNITIES.md` — DuckDB como OLAP.
- `OPEN_SOURCE_STRATEGY.md` §3 L4 — "Data products versionados, PII, masking, linaje ENS".
- `PRODUCT_STRATEGY.md` §2 — "P0 metadatos, citas, chunking".
- `SANDBOX_PLAN.md` — Data agent puede usar modo A image-based.
- `PLAN_AGENTIC_RAG.md` — RAG multi-step (el data agent es un caso específico de RAG donde el retrieve es SQL).
- `RAG_ARCHITECTURES_ANALYSIS.md` — análisis de arquitecturas RAG.
- `MICROSOFT365_KNOWLEDGE_IMPLEMENTATION.md` — ejemplo de fuente externa con metadata.
- `OWL.md` — motor de reglas (potencialmente útil para validar PII handling).
- `GRAPH_MEMORY_PLAN.md` — graph-based retrieval (alternativa a SQL retrieval).

---

## 11. Veredicto (1 línea)

**El data agent con DuckDB (V1) + capa semántica medallion (V2) son un avance natural del proyecto: convierte knowledges pasivos (texto + embeddings) en artefactos activos (data products queryables) con linaje y PII governance. Total V1+V2: 7-9 sprints. Detonante: cliente con datos estructurados (UC-04 text-to-SQL) que necesita razonar sobre los datos con un LLM.**
