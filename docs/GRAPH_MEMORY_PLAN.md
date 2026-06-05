# Plan: Memoria en grafo compartida (GratiaMesh)

> Última actualización: 2026-06-05 (Fases 1–3 implementadas; Fase 4 pendiente)  
> Relacionado: [`KNOWLEDGE_SOURCES_PLAN.md`](KNOWLEDGE_SOURCES_PLAN.md), [`RAG_ARCHITECTURES_ANALYSIS.md`](RAG_ARCHITECTURES_ANALYSIS.md), [`ARCHITECTURE.md`](../ARCHITECTURE.md)

## Resumen

Añadir **memoria en grafo compartida** como `source_type='graph'` en el modelo existente de knowledge collections, reutilizando `agents.knowledge_ids` para el vínculo multi-agente.

- **Lectura:** síncrona vía tools del agente + CTE recursivas en PostgreSQL 17 (sin Neo4j).
- **Escritura:** async directa mediante `GraphMutationJob` en la cola `background_jobs` (con auditoría).
- **Default de consulta:** tools bajo demanda (`search_graph_nodes`, `traverse_graph`); sin pre-inyección automática en MVP.

### Estado de implementación (2026-06-05)

| Fase | Estado | Commits / notas |
|------|--------|-----------------|
| **Fase 1** — Lectura (MVP) | ✅ | Migración `00023`, `graphrepo`, `graphsvc`, tools sync, API CRUD, UI wizard |
| **Fase 2** — Escritura async | ✅ | `mutate_graph`, `GraphMutationJob`, idempotency, UI mutaciones |
| **Fase 3** — Pulido operativo | ✅ | Retry mutaciones, métricas Prometheus, docs, tests integración + E2E básico |
| **Fase 4** — Opcional | ⬜ | Embeddings nodos, explorer visual, pre-inyección, import bulk LLM |

**Verificación rápida:** `make dev` → crear colección Graph en `/knowledge` → vincular en agente → tools `search_graph_nodes` / `traverse_graph` / `mutate_graph` (si `graph_write_enabled`). Métricas: `curl localhost:8080/metrics | grep graph_`. Tests: `go test ./internal/graphsvc/... ./internal/repository/graphrepo/...` (Postgres `:5432`).

**Desvíos respecto al borrador del plan:**

- Búsqueda de nodos: `ILIKE` case-insensitive (índice GIN trigram preparado; operador `%` opcional en entornos con `pg_trgm` activo).
- BFS: detección de ciclos vía array `walk_path` + `max_depth` (sin cláusula `CYCLE` de PG — evita ambigüedad en CTE).
- Constante job kind: `graphsvc.KindGraphMutation` (evita ciclo de imports `graphsvc ↔ jobs`).

### Decisiones de diseño finales

| Decisión | Opción elegida |
|----------|----------------|
| Modelo de dominio | Extender `gratia.knowledge` con `source_type='graph'`; reutilizar `agents.knowledge_ids` |
| Config del grafo | Columna `graph_config JSONB` + `graph_write_enabled BOOLEAN` (no `metadata.graph`) |
| Escritura por agentes | Async directa: tool encola mutación → worker aplica (sin staging admin) |
| Resolución de nodos | Dual: `node_id` (admin/API) o `name` (LLM); `name` único por `(knowledge_id, name)` |
| Edges duplicadas | Upsert: `ON CONFLICT DO UPDATE` de `properties` y `weight` |
| Idempotencia | `sha256(agent_id + run_id + canonical_json(ops))` — sin `tool_call_id` |
| Pre-inyección grafo | **No en MVP**; opt-in futuro vía `graph_config.pre_inject_enabled` (default `false`) |
| Partición runtime | `graphsvc.PartitionKnowledgeIDs` consumida por `agentrun` y handlers |

---

## Tareas

### Fase 1 — Fundamentos (MVP lectura)

- [x] **T1.1** Migración `00023_knowledge_graph.sql`:
  - `source_type='graph'` en CHECK
  - Columnas `graph_write_enabled`, `graph_config JSONB` en `gratia.knowledge`
  - Tablas `knowledge_graph_nodes`, `knowledge_graph_edges`, `knowledge_graph_mutations`
  - Índices bidireccionales + GIN en `properties` + `(rel_type, knowledge_id)`
  - `UNIQUE (knowledge_id, name)` en nodos
- [x] **T1.2** Paquete `internal/repository/graphrepo/`: BFS, search nodes, apply mutation batch (pgx puro)
- [x] **T1.3** Paquete `internal/graphsvc/`: CRUD, validación ops, traverse con timeout, `partition.go`
- [x] **T1.4** Particionar `knowledge_ids` en `vectorIDs` vs `graphIDs`; ajustar `BuildRetriever` y `BuildToolset`
- [x] **T1.5** Tools sync: `search_graph_nodes`, `traverse_graph`
- [x] **T1.6** API: crear colección graph + CRUD admin nodos/aristas + traverse probe
  - `embedding_llm_id` opcional para `graph`
  - Rama `ComputeKnowledgeDisplayStatus` → siempre `ready` para grafos
  - Extender validación `source_type` en handler (incluir `graph`)
- [x] **T1.7** Tests Fase 1 (ver § Plan de tests): `graphrepo`, `graphsvc`, handlers, `agentrun` partition
- [ ] **T1.8** *(deuda paralela, no bloquea MVP)* Refactor `CreateKnowledgeCollection` → `knowledgesvc.ValidateGraphCreateInput` + dispatcher por source_type

### Fase 2 — Escritura async

- [x] **T2.1** `GraphMutationJob` + `worker_graph_mutation.go`:
  - Aplicar batch ops en transacción
  - `ErrPermanent` para ops inválidas (no retry)
  - UPDATE `knowledge_graph_mutations` → `failed` + `error` antes de retornar error al runner
  - Upsert en `add_edge`
- [x] **T2.2** Tool async `mutate_graph` con idempotency hash (ver § Contrato de mutaciones)
- [x] **T2.3** Seed `GraphMutationJob` en `background_job_kind_policy`
- [x] **T2.4** UI: tipo “Graph” en wizard, badge distinto a documentos, toggle write, listado mutaciones
- [x] **T2.5** Tests Fase 2: worker mutación, tool `mutate_graph`, idempotency, E2E graph básico

### Fase 3 — Pulido operativo

- [x] **T3.1** Admin retry mutaciones failed: `POST /knowledge/{id}/graph/mutations/{mid}/retry`
- [x] **T3.2** Métricas Prometheus: `graph_mutations_applied_total`, `graph_mutations_failed_total`, `graph_traversal_duration_seconds`
- [x] **T3.3** Actualizar [`KNOWLEDGE_SOURCES_PLAN.md`](KNOWLEDGE_SOURCES_PLAN.md) § graph
- [x] **T3.4** Cross-link en [`RAG_ARCHITECTURES_ANALYSIS.md`](RAG_ARCHITECTURES_ANALYSIS.md) § GraphRAG P2
- [x] **T3.5** Tests Fase 3: retry mutación, métricas smoke, E2E (`e2e/knowledge-graph.spec.ts` — create + admin node; mutate async E2E opcional)

### Fase 4 — Opcional (futuro)

- [ ] **T4.1** Import bulk desde documentos (extracción entidades → nodos via LLM + job batch)
- [ ] **T4.2** Embeddings de `name + label` para hybrid graph+vector en el mismo agente
- [ ] **T4.3** Explorer visual (Cytoscape o similar) en frontend
- [ ] **T4.4** Pre-inyección opt-in: `graph_config.pre_inject_enabled=true` + heurística/LLM NER (solo si métricas lo piden)

---

## Contexto en GratiaMesh hoy

| Tipo | Alcance | Mecanismo |
|------|---------|-----------|
| **Chat memory** | Por sesión | `memory.Store` → `chat_messages` |
| **Knowledge (RAG)** | Compartida vía `agents.knowledge_ids[]` | Hybrid pgvector + trigram en `vectorrepo` |
| **Graph memory** *(nuevo)* | Compartida vía `agents.knowledge_ids[]` | Property graph en PG + tools + cola async |

El grafo compartido es un **tercer tipo de knowledge collection**. No sustituye la memoria conversacional por sesión ni el pipeline Tika/chunk/embed.

---

## Modelo de dominio

Un **grafo compartido** = una fila `gratia.knowledge` con `source_type = 'graph'`. Nodos y aristas en tablas dedicadas.

```mermaid
erDiagram
    agents ||--o{ knowledge : "knowledge_ids UUID[]"
    knowledge ||--o{ knowledge_graph_nodes : "1:N"
    knowledge ||--o{ knowledge_graph_edges : "1:N"
    knowledge_graph_nodes ||--o{ knowledge_graph_edges : "source"
    knowledge_graph_nodes ||--o{ knowledge_graph_edges : "target"
    agents ||--o{ knowledge_graph_mutations : "writer"
    background_jobs ||--o| knowledge_graph_mutations : "applies"
```

### Configuración por colección grafo

Columnas en `gratia.knowledge`:

| Columna | Tipo | Default | Descripción |
|---------|------|---------|-------------|
| `graph_write_enabled` | `BOOLEAN` | `false` | Admin habilita escritura por agentes vinculados |
| `graph_config` | `JSONB` | `{}` | Config queryable del grafo (ver schema abajo) |
| `status` | `TEXT` | `'ready'` | Sin pipeline ingest; siempre `ready` al crear |

**Schema `graph_config` (JSONB):**

```json
{
  "allowed_rel_types": ["KNOWS", "PART_OF", "REPORTS_TO", "USES"],
  "max_traversal_depth": 5,
  "schema_hint": "Organigrama de personas y roles. Usa label Person, Role, Team.",
  "pre_inject_enabled": false
}
```

| Campo | Tipo | Default | Uso |
|-------|------|---------|-----|
| `allowed_rel_types` | `string[]` | `[]` (vacío = permitir cualquiera) | Validación worker + tool |
| `max_traversal_depth` | `int` | `5` | Cap en `traverse_graph` y CTE |
| `schema_hint` | `string` | `""` | Inyectar en system prompt del agente si tiene grafo vinculado |
| `pre_inject_enabled` | `bool` | `false` | Reservado T4.4; no implementar en MVP |

**Display status UI:** grafos siempre muestran `ready` vía rama temprana en `ComputeKnowledgeDisplayStatus` (no dependen de `knowledge_documents`).

---

## Esquema SQL (migración `00023_knowledge_graph.sql`)

### 1. Extender `knowledge`

```sql
-- Actualizar CHECK source_type (reemplazar constraint existente)
ALTER TABLE gratia.knowledge
  ADD COLUMN IF NOT EXISTS graph_write_enabled BOOLEAN NOT NULL DEFAULT false,
  ADD COLUMN IF NOT EXISTS graph_config JSONB NOT NULL DEFAULT '{}';

-- Constraint source_type: incluir 'graph' junto a files,s3,drive,git,web,rss
-- (drop + recreate CHECK en migración up)
```

### 2. Tablas de grafo

```sql
CREATE TABLE gratia.knowledge_graph_nodes (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    knowledge_id    UUID NOT NULL REFERENCES gratia.knowledge(id) ON DELETE CASCADE,
    label           TEXT NOT NULL DEFAULT 'Entity',
    name            TEXT NOT NULL,
    properties      JSONB NOT NULL DEFAULT '{}',
    version         INT NOT NULL DEFAULT 1,
    source_agent_id UUID REFERENCES gratia.agents(id) ON DELETE SET NULL,
    source_run_id   UUID REFERENCES gratia.agent_runs(id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (knowledge_id, name)
);

CREATE TABLE gratia.knowledge_graph_edges (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    knowledge_id    UUID NOT NULL REFERENCES gratia.knowledge(id) ON DELETE CASCADE,
    source_node_id  UUID NOT NULL REFERENCES gratia.knowledge_graph_nodes(id) ON DELETE CASCADE,
    target_node_id  UUID NOT NULL REFERENCES gratia.knowledge_graph_nodes(id) ON DELETE CASCADE,
    rel_type        TEXT NOT NULL,
    properties      JSONB NOT NULL DEFAULT '{}',
    weight          REAL NOT NULL DEFAULT 1.0,
    source_agent_id UUID REFERENCES gratia.agents(id) ON DELETE SET NULL,
    source_run_id   UUID REFERENCES gratia.agent_runs(id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (knowledge_id, source_node_id, target_node_id, rel_type)
);

-- Índices traversal y búsqueda
CREATE INDEX knowledge_graph_nodes_knowledge_idx
    ON gratia.knowledge_graph_nodes (knowledge_id);
CREATE INDEX knowledge_graph_nodes_name_trgm_idx
    ON gratia.knowledge_graph_nodes USING gin (name gin_trgm_ops);
CREATE INDEX knowledge_graph_nodes_properties_gin_idx
    ON gratia.knowledge_graph_nodes USING gin (properties);

CREATE INDEX knowledge_graph_edges_source_idx
    ON gratia.knowledge_graph_edges (knowledge_id, source_node_id);
CREATE INDEX knowledge_graph_edges_target_idx
    ON gratia.knowledge_graph_edges (knowledge_id, target_node_id);
CREATE INDEX knowledge_graph_edges_rel_type_idx
    ON gratia.knowledge_graph_edges (rel_type, knowledge_id);
CREATE INDEX knowledge_graph_edges_properties_gin_idx
    ON gratia.knowledge_graph_edges USING gin (properties);

CREATE INDEX knowledge_graph_collections_idx
    ON gratia.knowledge (source_type) WHERE source_type = 'graph';
```

### 3. Auditoría de mutaciones

```sql
CREATE TABLE gratia.knowledge_graph_mutations (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    knowledge_id      UUID NOT NULL REFERENCES gratia.knowledge(id) ON DELETE CASCADE,
    agent_id          UUID REFERENCES gratia.agents(id) ON DELETE SET NULL,
    run_id            UUID REFERENCES gratia.agent_runs(id) ON DELETE SET NULL,
    background_job_id UUID,
    idempotency_key   TEXT NOT NULL UNIQUE,
    ops               JSONB NOT NULL,
    status            TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'applied', 'failed')),
    error             TEXT,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    applied_at        TIMESTAMPTZ
);

CREATE INDEX knowledge_graph_mutations_knowledge_idx
    ON gratia.knowledge_graph_mutations (knowledge_id, created_at DESC);
```

---

## Contrato de mutaciones (`ops` JSONB)

### Formato del batch

El campo `ops` es un **array JSON** de operaciones aplicadas en orden dentro de una transacción:

```json
[
  {"op": "add_node", "name": "Alice", "label": "Person", "properties": {"title": "Engineer"}},
  {"op": "add_node", "name": "Platform Team", "label": "Team", "properties": {}},
  {"op": "add_edge", "source_name": "Alice", "target_name": "Platform Team",
   "rel_type": "MEMBER_OF", "properties": {}, "weight": 1.0},
  {"op": "update_node", "node_id": "550e8400-e29b-41d4-a716-446655440000",
   "properties": {"title": "Senior Engineer"}, "expected_version": 2}
]
```

### Operaciones soportadas

| `op` | Campos | Resolución | Comportamiento |
|------|--------|------------|----------------|
| `add_node` | `name`, `label?`, `properties?` | Por nombre | Insert; si existe `(knowledge_id, name)` → `ErrPermanent` |
| `add_edge` | `source_name`/`source_node_id`, `target_name`/`target_node_id`, `rel_type`, `properties?`, `weight?` | Dual | Upsert en UNIQUE edge; actualiza `properties`, `weight` |
| `update_node` | `node_id` o `name`, `properties`, `expected_version?` | Dual | Optimistic lock si `expected_version` presente |
| `delete_node` | `node_id` o `name` | Dual | CASCADE edges vía FK |
| `delete_edge` | `edge_id` o tupla `(source_*, target_*, rel_type)` | Dual | Delete |

### Reglas de validación (worker + tool, antes de encolar)

1. `rel_type` debe estar en `graph_config.allowed_rel_types` si la lista no está vacía.
2. `name`, `label`, `rel_type`: trim, max 256 chars; sin caracteres de control.
3. `properties`: objeto JSON plano; profundidad máx 3; tamaño máx 4 KB por op.
4. Máximo **20 ops** por batch (configurable en `app_settings` futuro).
5. Agente debe tener `knowledge_id` en `agents.knowledge_ids` y `graph_write_enabled=true`.

### Idempotencia

`agents.Tool.Run` no recibe `tool_call_id`. Clave determinística:

```go
func MakeGraphMutationIdempotencyKey(agentID, runID uuid.UUID, ops []GraphOp) string {
    h := sha256.New()
    h.Write(agentID[:])
    h.Write(runID[:])
    b, _ := json.Marshal(ops) // JSON canonical: keys sorted en encode custom si necesario
    h.Write(b)
    return hex.EncodeToString(h.Sum(nil))
}
```

- Mismos args reintentados → INSERT en `knowledge_graph_mutations` falla por UNIQUE → tool devuelve `mutation_id` existente (200/409 según convención API).
- Args distintos en mismo run → nueva mutación.

---

## Consultas con `WITH RECURSIVE`

Paquete `internal/repository/graphrepo/` — **pgx puro** (prohibido en `queries/` sqlc). Patrón idéntico a `vectorrepo`.

| Operación | SQL | Tool |
|-----------|-----|------|
| Buscar nodos | `name % $query` trigram + `knowledge_id = ANY($ids)` | `search_graph_nodes` |
| Vecinos BFS | `WITH RECURSIVE` + `SEARCH BREADTH FIRST` + `CYCLE` | `traverse_graph` |
| Camino corto | BFS con `path uuid[]`, depth cap | API probe / futuro tool |
| Subgrafo filtrado | Filtrar `e.rel_type = ANY($types)` en paso recursivo | `traverse_graph` param |

Ejemplo BFS (PostgreSQL 14+):

```sql
WITH RECURSIVE walk AS (
    SELECT n.id, n.name, n.label, 0 AS depth, ARRAY[n.id] AS path
    FROM gratia.knowledge_graph_nodes n
    WHERE n.knowledge_id = $1 AND n.id = $2
  UNION ALL
    SELECT n2.id, n2.name, n2.label, w.depth + 1, w.path || n2.id
    FROM walk w
    JOIN gratia.knowledge_graph_edges e
      ON e.source_node_id = w.id AND e.knowledge_id = $1
    JOIN gratia.knowledge_graph_nodes n2 ON n2.id = e.target_node_id
    WHERE w.depth < $3
      AND ($4::text[] IS NULL OR e.rel_type = ANY($4))
)
SEARCH BREADTH FIRST BY depth SET depth
CYCLE id SET is_cycle USING path
SELECT id, name, label, depth FROM walk WHERE NOT is_cycle;
```

**Timeouts:** `context.WithTimeout(ctx, 30*time.Second)` en tools y handlers.

---

## Integración con agentes

### Partición `knowledge_ids`

```go
// internal/graphsvc/partition.go
func PartitionKnowledgeIDs(ctx context.Context, q *db.Queries, ids []uuid.UUID) (vectorIDs, graphIDs []uuid.UUID, err error)
```

Consumidores:
- `internal/agentrun/retriever.go` — solo `vectorIDs` → `BuildRetriever`
- `internal/agentrun/tools.go` — graph tools si `len(graphIDs) > 0`
- `internal/handlers/knowledge_graph.go` — validar acceso agente↔grafo

Reglas:
- Solo grafos → `retriever = nil`, sin error de embedder.
- Mezcla vector + graph → RAG híbrido + graph tools coexisten.
- `schema_hint` de cada grafo vinculado → append opcional al system prompt (sin pre-inyección de datos).

### Tools del agente

| Tool | Sync/Async | Parámetros clave | Descripción |
|------|------------|------------------|-------------|
| `search_graph_nodes` | Sync | `query`, `knowledge_id?`, `limit?` | Trigram search en grafos vinculados |
| `traverse_graph` | Sync | `start_name`/`start_node_id`, `depth?`, `rel_types?` | BFS desde nodo |
| `mutate_graph` | Async | `knowledge_id`, `ops[]` | Encola job; retorna `{mutation_id, status:"queued"}` |

`mutate_graph` **nunca escribe síncrono** en DB.

**Boundary:** tools en `internal/tools/graph.go`; wiring en `agentrun/`; lógica en `graphsvc/` + `graphrepo/`. `internal/agents/*` no importa pgx.

### System prompt enrichment (MVP)

Si el agente tiene grafos vinculados, añadir al system prompt (sin LLM extra):

```
Linked graph memories: [{name}, ...]
Schema hints: {graph_config.schema_hint from each graph}
Use search_graph_nodes and traverse_graph to query; use mutate_graph to write (if enabled).
```

---

## Worker `GraphMutationJob`

### Registro

```go
// internal/jobs/workers.go
KindGraphMutation = "GraphMutationJob"
```

Archivos: `worker_graph_mutation.go`, `graphsvc/enqueue_mutation.go`.

### Payload

```json
{
  "mutation_id": "uuid",
  "knowledge_id": "uuid",
  "agent_id": "uuid",
  "run_id": "uuid"
}
```

### Flujo

```mermaid
sequenceDiagram
    participant Tool as mutate_graph
    participant DB as PostgreSQL
    participant Q as background_jobs
    participant W as GraphMutationWorker

    Tool->>DB: INSERT mutation pending + idempotency_key
    Tool->>Q: Enqueue GraphMutationJob
    Tool-->>Tool: return mutation_id
    Q->>W: claim
    W->>DB: BEGIN
    W->>DB: Apply ops batch
    alt success
        W->>DB: UPDATE mutation status=applied
        W->>DB: COMMIT
    else permanent error
        W->>DB: UPDATE mutation status=failed, error=...
        W->>DB: COMMIT
        W-->>Q: return ErrPermanent wrapped
    else transient error
        W->>DB: ROLLBACK
        W-->>Q: return err (retry)
    end
```

### Política de cola

| Aspecto | Valor | Notas |
|---------|-------|-------|
| Prioridad | `0` | Igual que ingest; no compite con `AgentRunJob` (5) |
| max_attempts | `5` | |
| DLQ | Sí | `dlq_middleware.go`; dominio ya en `failed` vía UPDATE explícito |
| pg_notify | Hereda | Sin cambios en runner |

### Edge upsert (definitivo)

```sql
INSERT INTO gratia.knowledge_graph_edges (...)
VALUES (...)
ON CONFLICT (knowledge_id, source_node_id, target_node_id, rel_type)
DO UPDATE SET
    properties = EXCLUDED.properties,
    weight = EXCLUDED.weight,
    source_agent_id = EXCLUDED.source_agent_id,
    source_run_id = EXCLUDED.source_run_id;
```

### Errores permanentes (`ErrPermanent`)

Devolver `fmt.Errorf("...: %w", jobs.ErrPermanent)` para:
- `rel_type` fuera de allowlist
- `add_node` con name duplicado
- `update_node` con `expected_version` mismatch
- Op desconocida o JSON inválido
- Agente sin permiso de escritura (validación defensiva en worker)

---

## API HTTP

### Knowledge collection

| Método | Ruta | Notas |
|--------|------|-------|
| POST | `/api/v1/knowledge` | `source_type=graph`; **sin** `embedding_llm_id` obligatorio |
| PATCH | `/api/v1/knowledge/{id}` | `graph_write_enabled`, `graph_config` |
| GET | `/api/v1/knowledge/{id}` | Incluye counts: `node_count`, `edge_count` (nuevo) |

**Handler changes (`knowledge_collections.go`):**

```go
// Valid source types incluye "graph"
if sourceType != "graph" {
    // embedding_llm_id required + ValidateEmbeddingLLMID
}
// graph: status='ready', graph_config default {}, sin sync jobs
```

**Display status (`knowledgesvc/status_display.go`):**

```go
if in.SourceType == "graph" {
    if strings.EqualFold(in.StoredStatus, "error") {
        return "error"
    }
    return "ready"
}
```

### Graph CRUD + ops

| Método | Ruta | Propósito |
|--------|------|-----------|
| GET | `/api/v1/knowledge/{id}/graph/nodes` | Listar/buscar (`?q=`, `?limit=`, `?offset=`) |
| POST | `/api/v1/knowledge/{id}/graph/nodes` | Crear nodo (admin, sync) |
| PUT | `/api/v1/knowledge/{id}/graph/nodes/{node_id}` | Actualizar nodo |
| DELETE | `/api/v1/knowledge/{id}/graph/nodes/{node_id}` | Borrar nodo (CASCADE edges) |
| GET | `/api/v1/knowledge/{id}/graph/edges` | Listar aristas |
| POST | `/api/v1/knowledge/{id}/graph/edges` | Crear arista (sync) |
| DELETE | `/api/v1/knowledge/{id}/graph/edges/{edge_id}` | Borrar arista |
| POST | `/api/v1/knowledge/{id}/graph/traverse` | Probe BFS (admin/debug) |
| GET | `/api/v1/knowledge/{id}/graph/mutations` | Auditoría (`?status=`) |
| POST | `/api/v1/knowledge/{id}/graph/mutations/{mid}/retry` | Re-encolar job failed (T3.1) |

Rutas en `routes_knowledge.go`; handlers en `knowledge_graph.go`.

---

## Frontend (`knowledge.astro`)

- Wizard: tipo **Graph** (sin selector embedding)
- Detalle colección graph:
  - Tabs: **Nodes**, **Edges**, **Mutations** (no Documents)
  - Badge status siempre “Ready” para grafos vacíos
  - Toggle **Allow agent writes** → `graph_write_enabled`
  - Editor `graph_config` (allowed_rel_types, max_depth, schema_hint)
- `/agents`: multi-select knowledge sin cambio; badge “Graph” junto al nombre de colección
- Confirmaciones: `window.sofiaConfirm` (no `window.confirm`)

Tras cambios: `make frontend-embed`.

---

## Estructura de archivos

```
gratia-backend/
├── migrations/00023_knowledge_graph.sql
├── queries/knowledge_graph.sql          # CRUD plano sqlc (sin CTE)
├── internal/
│   ├── repository/graphrepo/
│   │   ├── repo.go                    # BFS, search, apply batch (pgx)
│   │   ├── models.go                  # Node, Edge, GraphOp
│   │   └── repo_test.go               # integración Postgres
│   ├── graphsvc/
│   │   ├── crud.go
│   │   ├── mutate.go                  # ApplyMutationBatch, enqueue
│   │   ├── traverse.go                # wrappers + timeout
│   │   ├── validate.go                # ops schema, rel_type allowlist
│   │   ├── partition.go               # PartitionKnowledgeIDs
│   │   ├── enqueue_mutation.go
│   │   ├── validate_test.go           # unit
│   │   ├── mutate_test.go             # unit idempotency
│   │   └── partition_test.go          # unit
│   ├── jobs/
│   │   ├── worker_graph_mutation.go
│   │   ├── worker_graph_mutation_test.go
│   │   └── workers.go                 # + KindGraphMutation; runner switch
│   ├── agentrun/
│   │   ├── retriever.go               # usa PartitionKnowledgeIDs
│   │   ├── tools.go                   # graph tools wiring
│   │   └── tools_graph_test.go
│   ├── tools/
│   │   ├── graph.go
│   │   └── graph_test.go
│   └── handlers/
│       ├── knowledge_graph.go
│       ├── knowledge_graph_test.go
│       └── knowledge_collections.go   # rama graph
gratia-frontend/
├── e2e/knowledge-graph.spec.ts
└── src/pages/knowledge.astro
```

---

## Checklist de integración (verificado codebase 2026-06-05)

| Sistema | Estado | Notas |
|---------|--------|-------|
| Goose migrations 00022 → 00023 | ✅ | `00023_knowledge_graph.sql` |
| `background_jobs` + `workerFor` switch | ✅ | `KindGraphMutation` |
| `background_job_kind_policy` | ✅ | Seed GraphMutationJob |
| DLQ + `ErrPermanent` | ✅ | Worker UPDATE dominio antes de fail |
| agent boundary (no pgx en agents/) | ✅ | tools en `internal/tools/` |
| sqlc boundary (no CTE en queries/) | ✅ | graphrepo pgx puro |
| `agents.knowledge_ids` | ✅ | Sin migración |
| `ComputeKnowledgeDisplayStatus` | ✅ | Rama `graph` → `ready` |
| `CreateKnowledgeCollection` | ✅ | graph sin embedding obligatorio |
| `ListKnowledge` counts | ✅ | `node_count` / `edge_count` para graph |
| Métricas `/metrics` | ✅ | `graph_mutations_*`, `graph_traversal_duration_seconds` |
| Pre-inyección automática | ⬜ Fase 4 | T4.4 opt-in |

---

## Riesgos y mitigaciones

| Riesgo | Mitigación |
|--------|------------|
| `BuildRetriever` falla con solo grafos | `PartitionKnowledgeIDs`; skip retriever |
| Handler monolítico (~670 LOC) | T1.8 refactor paralelo; tests por source_type |
| Nombres duplicados en ops LLM | `UNIQUE (knowledge_id, name)` + error claro |
| Ciclos en traversal | `walk_path` + `max_depth` (sin `CYCLE` PG) |
| Mutación colgada en `pending` | Worker UPDATE `failed` siempre antes de return err |
| Grafos grandes en tools | Limit default 20 nodos; paginación API |
| Colisión idempotency | Mismo ops = dedup; aceptable MVP |

---

## Ventajas vs Neo4j

| Ventaja | Detalle |
|---------|---------|
| Cero infra extra | Postgres 17 existente |
| Joins nativos | agents, runs, jobs, users |
| Ops simple | Goose, backup, un solo datastore |
| CTE recursivas | BFS/caminos acotados suficientes para multi-agente |
| Alineado RAG roadmap | Complemento P2 en [`RAG_ARCHITECTURES_ANALYSIS.md`](RAG_ARCHITECTURES_ANALYSIS.md) |

| Límite | Detalle |
|--------|---------|
| Sin PageRank / community detection nativo | Fuera de scope |
| Sin global search estilo Microsoft GraphRAG | T4.x si se necesita |
| Profundidad acotada | `max_traversal_depth` 5–10 |

---

## Plan de tests

Convenciones GratiaMesh ([`AGENTS.md`](../AGENTS.md) §11):

- **Go unit:** sin DB; `go test ./internal/graphsvc/...`
- **Go integración:** requieren Postgres `:5432` (`make dev`); skip si no hay conexión
- **Handlers:** `httptest` + DB real o fixtures mínimos (patrón `handlers_test.go`)
- **E2E:** Playwright con `auth.setup.ts`; confirmaciones vía `#app-confirm-ok` (no `window.confirm`)
- **CI local:** `make test` + `make test-e2e-targeted E2E_ARGS='e2e/knowledge-graph.spec.ts'` tras `frontend-embed`
- **Concurrencia:** `make test-race` si se toca worker/col concurrent writes

### Mapa tests ↔ criterios de aceptación

| Criterio MVP | Tests que lo cubren |
|--------------|---------------------|
| CA-1 Crear graph sin embedding | `TestCreateKnowledgeCollection_graph_*`, E2E create graph |
| CA-2 CRUD admin + counts | `TestKnowledgeGraph_*` handlers, `graphrepo` CRUD |
| CA-3 Tools en agente | `TestBuildToolset_includesGraphTools`, tool unit |
| CA-4 Agente solo-grafos | `TestBuildRetriever_graphOnly_*` |
| CA-5 mutate → applied | `TestGraphMutationWorker_success`, E2E write |
| CA-6 Idempotency | `TestMakeGraphMutationIdempotencyKey_*`, worker dedup |
| CA-7 ErrPermanent | `TestGraphMutationWorker_permanentFail_*` |
| CA-8 make test verde | todos los anteriores |

---

### Fase 1 — Tests a crear

#### Unitarios (sin Postgres)

| Archivo | Test | Qué verifica |
|---------|------|--------------|
| `internal/graphsvc/validate_test.go` | `TestValidateGraphOp_addNode_ok` | Op mínima válida |
| | `TestValidateGraphOp_relTypeNotAllowed` | Allowlist en `graph_config` |
| | `TestValidateGraphOp_batchTooLarge` | Máx 20 ops |
| | `TestValidateGraphOp_propertiesDepth` | Profundidad/tamaño JSON |
| `internal/graphsvc/mutate_test.go` | `TestMakeGraphMutationIdempotencyKey_stable` | Mismo input → misma key |
| | `TestMakeGraphMutationIdempotencyKey_diffOps` | Ops distintas → keys distintas |
| `internal/graphsvc/partition_test.go` | `TestPartitionKnowledgeIDs_mixed` | Mock queries o stub rows vector+graph |
| | `TestPartitionKnowledgeIDs_empty` | Arrays vacíos |
| `internal/knowledgesvc/status_display_test.go` | `TestComputeKnowledgeDisplayStatus_graph` | Siempre `ready`; grafo vacío no `pending` |
| `internal/handlers/knowledge_collections_test.go` | `TestCreateKnowledgeCollectionRequest_graph_json` | Body sin `embedding_llm_id` |
| `internal/tools/graph_test.go` | `TestSearchGraphNodesTool_invalidArgs` | JSON malformado |
| | `TestTraverseGraphTool_respectsMaxDepth` | Cap depth desde config |

#### Integración Postgres (`graphrepo`)

| Archivo | Test | Qué verifica |
|---------|------|--------------|
| `internal/repository/graphrepo/repo_test.go` | `TestGraphRepo_createNodeAndEdge` | INSERT + FK |
| | `TestGraphRepo_uniqueNamePerKnowledge` | UNIQUE `(knowledge_id, name)` |
| | `TestGraphRepo_searchNodes_trigram` | `%` operator devuelve matches |
| | `TestGraphRepo_traverseBFS_depth2` | BFS 2 saltos, orden breadth-first |
| | `TestGraphRepo_traverseBFS_cycle` | Grafo cíclico no loop infinito (`CYCLE`) |
| | `TestGraphRepo_traverseBFS_relTypeFilter` | Solo `PART_OF` etc. |
| | `TestGraphRepo_edgeUpsert` | ON CONFLICT actualiza weight/properties |
| | `TestGraphRepo_applyBatch_addNodeEdge` | Batch ops en transacción |
| | `TestGraphRepo_deleteNode_cascadesEdges` | ON DELETE CASCADE |

**Fixture helper** (recomendado en `repo_test.go`):

```go
func setupGraphTest(t *testing.T) (pool *pgxpool.Pool, knowledgeID uuid.UUID, cleanup func())
// INSERT knowledge source_type=graph; defer DELETE CASCADE
```

#### Handlers HTTP (Postgres + httptest)

| Archivo | Test | Qué verifica |
|---------|------|--------------|
| `internal/handlers/knowledge_graph_test.go` | `TestCreateGraphCollection_noEmbedding` | POST 201, status ready |
| | `TestCreateGraphCollection_rejectsEmbeddingRequired` | files sigue exigiendo embedding |
| | `TestGraphNodesCRUD` | POST/GET/PUT/DELETE nodo |
| | `TestGraphEdgesCRUD` | POST/DELETE arista |
| | `TestGraphTraverseProbe` | POST traverse devuelve nodos |
| | `TestGraphMutations_list` | GET mutations vacío inicial |
| `internal/handlers/knowledge_graph_test.go` | `TestGraphNodes_unauthorized` | 401 sin cookie |

#### Agentrun (Postgres)

| Archivo | Test | Qué verifica |
|---------|------|--------------|
| `internal/agentrun/retriever_integration_test.go` | `TestBuildRetriever_graphOnly_returnsNil` | Sin error 503; retriever nil |
| | `TestBuildRetriever_mixedVectorAndGraph` | Retriever solo sobre vectorIDs |
| `internal/agentrun/tools_graph_test.go` | `TestBuildToolset_includesGraphTools` | graphIDs > 0 → 3 tools |
| | `TestBuildToolset_noGraphToolsWithoutGraph` | Solo vector → sin graph tools |

#### Boundary (sin regresión)

| Archivo | Test | Qué verifica |
|---------|------|--------------|
| `internal/agents/boundary_test.go` | *(existente)* | `internal/agents/*` no importa pgx/db salvo `memory/` |

#### Migración

| Verificación | Comando |
|--------------|---------|
| Up/down limpio | `goose up` + `goose down` en dev DB con 00023 |
| Constraint source_type | INSERT `graph` OK; tipo inválido falla |

---

### Fase 2 — Tests a crear

#### Worker + cola

| Archivo | Test | Qué verifica |
|---------|------|--------------|
| `internal/jobs/worker_graph_mutation_test.go` | `TestGraphMutationWorker_applySuccess` | mutation → `applied`, nodos en DB |
| | `TestGraphMutationWorker_permanentInvalidRelType` | `failed` + `ErrPermanent`; no retry |
| | `TestGraphMutationWorker_duplicateNodeName` | `failed` permanente |
| | `TestGraphMutationWorker_rollbackOnTransient` | Error DB → mutation sigue `pending` |
| | `TestGraphMutationWorker_idempotentReplay` | Segundo job mismo mutation_id no duplica |
| `internal/jobs/runner_test.go` | *(extender)* | Claim + complete `GraphMutationJob` en batch |

#### Tool async

| Archivo | Test | Qué verifica |
|---------|------|--------------|
| `internal/tools/graph_test.go` | `TestMutateGraphTool_enqueuesJob` | INSERT mutation + job; respuesta `queued` |
| | `TestMutateGraphTool_writeDisabled` | 403 si `graph_write_enabled=false` |
| | `TestMutateGraphTool_agentNotLinked` | Agente sin knowledge_id en array |
| | `TestMutateGraphTool_idempotentSecondCall` | Misma key → mismo mutation_id |

#### Integración multi-agente (opcional P2, recomendado)

| Archivo | Test | Qué verifica |
|---------|------|--------------|
| `internal/repository/graphrepo/repo_test.go` | `TestGraphRepo_concurrentEdgeUpsert` | Dos workers upsert misma edge (`-race`) |

---

### Fase 3 — Tests a crear

| Archivo | Test | Qué verifica |
|---------|------|--------------|
| `internal/handlers/knowledge_graph_test.go` | `TestGraphMutationRetry_failed` | POST retry re-encola job |
| `internal/jobs/worker_graph_mutation_test.go` | `TestGraphMutationWorker_retryAfterFail` | Segundo run aplica tras fix |
| Observabilidad | Manual / smoke | `/metrics` expone counters graph_* |

---

### E2E Playwright

Nuevo fichero: `gratia-frontend/e2e/knowledge-graph.spec.ts`

| Test | Pasos | Fase |
|------|-------|------|
| `loads graph option in create modal` | `/knowledge` → New → select `graph` → embedding field hidden/disabled | 2 |
| `creates empty graph collection` | name + graph → submit → lista muestra badge Ready | 2 |
| `graph detail shows nodes tab not documents` | Abrir colección → tab Nodes visible; Documents ausente | 2 |
| `admin adds node via UI` | Create node form → aparece en tabla | 2 |
| `toggle allow agent writes` | PATCH toggle → UI refleja estado | 2 |
| `links graph to agent` | `/agents` → knowledge multi-select incluye graph collection | 2 |
| `agent run uses graph tool` *(opcional, requiere LLM)* | Chat con agente graph-linked → log/tool call o respuesta coherente | 3 |
| `delete node confirms modal` | Delete → `#app-confirm-ok` → nodo desaparece | 2 |

**data-testid recomendados** (añadir en `knowledge.astro` durante T2.4):

- `knowledge-source-graph`, `graph-nodes-tab`, `graph-edges-tab`, `graph-mutations-tab`
- `graph-node-create`, `graph-write-toggle`, `graph-node-row-{id}`

---

### Comandos de verificación por fase

```bash
# Fase 1
make dev   # Postgres :5432
cd gratia-backend && go test ./internal/graphsvc/... ./internal/repository/graphrepo/... -v
cd gratia-backend && go test ./internal/handlers/... -run Graph -v
cd gratia-backend && go test ./internal/agentrun/... -run 'Graph|graphOnly' -v

# Fase 2
cd gratia-backend && go test ./internal/jobs/... -run GraphMutation -v
make test-race   # tras worker concurrente

# E2E (tras frontend-embed)
make test-e2e-targeted E2E_ARGS='e2e/knowledge-graph.spec.ts'

# Regresión completa pre-merge
make test
make test-e2e-targeted E2E_ARGS='e2e/knowledge.spec.ts e2e/knowledge-graph.spec.ts e2e/agents.spec.ts'
```

---

### Tests explícitamente fuera de scope MVP

| Test | Motivo | Fase |
|------|--------|------|
| Pre-inyección grafo en SupervisorGraph | T4.4 opt-in | 4 |
| Bulk import LLM entities | T4.1 | 4 |
| Graph+vector hybrid embeddings | T4.2 | 4 |
| Neo4j / segundo datastore | No planificado | — |
| Benchmark traversal >10k nodos | Performance; post-MVP | 4 |

---

## Criterios de aceptación (MVP Fase 1–2)

1. Admin crea colección `source_type=graph` sin embedding; UI muestra status **Ready**.
2. Admin CRUD nodos/aristas vía API; counts visibles en detalle.
3. Agente con `knowledge_ids` incluyendo grafo recibe tools `search_graph_nodes` y `traverse_graph`.
4. Agente solo-grafos funciona sin error 503 de embedder.
5. Agente con `graph_write_enabled=true` invoca `mutate_graph` → mutación `pending` → job `applied`.
6. Reintento idempotente mismo ops → misma `mutation_id`, sin duplicados.
7. Op inválida → mutación `failed`, job no reintenta (`ErrPermanent`).
8. `make test` pasa incluyendo suite § Plan de tests Fase 1–2.
9. E2E `knowledge-graph.spec.ts` verde (create graph + nodes tab + toggle write).

---

## Historial de revisiones

| Fecha | Cambio |
|-------|--------|
| 2026-06-05 | Plan inicial |
| 2026-06-05 | Revisión codebase integrada: schema ops, graph_config, idempotency, API CRUD, worker failed UPDATE, eliminación T3.1 pre-inject MVP, UNIQUE name, estructura archivos definitiva |
| 2026-06-05 | § Plan de tests: unit, integración, handlers, worker, E2E; tareas T1.7, T2.5, T3.5 |
