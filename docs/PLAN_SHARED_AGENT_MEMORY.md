# Plan — Memorias compartidas de agente (recurso nombrado)

> **Estado:** investigación + decisión de producto (2026-10-18).  
> **Expectativa PO:** el admin crea **N memorias**, las **vincula a agentes**, los agentes las **leen y enriquecen solo con tools**. Convive con RAG vectorial. **No** se alimenta de ingest externo.  
> **Dep sidecar:** perfil compose `memory` (`make memory-up`) — listo en VPS; **aún no** hay tools en runtime.  
> Relacionado: [`PLAN_AI_MEMORY.md`](PLAN_AI_MEMORY.md) · [`GRAPH_MEMORY_PLAN.md`](GRAPH_MEMORY_PLAN.md) · [`MARKDOWN_MEMORY_EVALUATION.md`](MARKDOWN_MEMORY_EVALUATION.md)

---

## 1. Qué pediste (modelo de producto)

```
  Admin
    │  crea "Memoria Soporte", "Memoria Legal", …
    │  vincula agentes A,B → Soporte ; C → Legal
    ▼
  Recurso Memory (N)  ←── tools write/query ──  Agentes (M)
    │                      (solo agentes)
    │  NO: upload PDF, crawler, Tika, Graph extraction
    ▼
  Runtime del agente
    ├─ tools RAG / retriever   (hechos de documentos)
    └─ tools memory_*          (experiencia / decisiones / procedimientos)
```

| Requisito | Significado operativo |
|-----------|------------------------|
| Largo plazo | Sobrevive al `chat_memory_limit` y a sesiones nuevas |
| Compartida | Varios agentes leen y escriben **la misma** memoria |
| Muchas memorias | Recurso de primera clase (CRUD admin), no “un bucket por agente” |
| Vínculo admin | N:N `agents ↔ memories` (como `knowledge_ids`, pero tipo distinto) |
| Tools | Consulta + actualización en el run; el LLM no elige el scope |
| + vector | El agente sigue teniendo RAG de colecciones `knowledge` |
| Solo agentes | Sin pipeline de ingest; el admin **crea/vincula/purga**, no “sube corpus” |

Eso **no** es RAG y **no** es graph memory alimentado por extracción de documentos.

---

## 2. Qué hay hoy (y por qué no basta)

| Capa | Escritura | Compartir | Encaje |
|------|-----------|-----------|--------|
| Historial de chat | runtime | 1 sesión | Corto plazo |
| Knowledge / RAG | admin ingest | `knowledge_ids` | Datos **externos** — lo que quieres **evitar** para esta capa |
| Graph (`source_type=graph`) | `mutate_graph` **y** extracción LLM de docs | `knowledge_ids` | Casi el vínculo N:N, pero el grafo **también** se nutre de corpus |
| Wiki Markdown (eval) | job M2 sobre fuentes | — | RO, ingest; **no** memoria de agente |
| Plan MEM v2 (`PLAN_AI_MEMORY`) | tools MCP ai-memory | proyecto **por agente** + `team-*` | Compartir existe, pero el **recurso de producto** es el agente/equipo, no una memoria nombrada que el admin crea |

El plan MEM-1…7 sigue siendo útil como **infra** (sidecar, MCP bearer, envelope untrusted). Hay que **pivotar el modelo de dominio** respecto a §5 de ese plan.

---

## 3. Opciones

### A — Recurso `gratia.agent_memories` + sidecar **ai-memory** (recomendada)

Cada memoria admin = **un proyecto restricted** en ai-memory (`workspace=gratiamesh`, `project=memory-<uuid>`).

| GratiaMesh | ai-memory |
|------------|-----------|
| Fila `agent_memories` (nombre, slug, descripción) | Proyecto `restricted` creado por root |
| Binding `agent_memory_bindings(memory_id, agent_id, level read\|write)` | `project_grants` |
| Principal técnico por agente | usuario `agent-<uuid>` + key `aim_` (una key, N grants) |
| Tools `memory_query` / `memory_write_page` / `memory_recent` | MCP; **scope inyectado** (el LLM no manda workspace/project) |
| Admin UI: listar, crear, vincular, RO browser | `/web` interno + metadatos en PG |

**Pros:** retrieval FTS+vector local, supersesión, sanitizador de secretos, mensajería, spike ya validado, RAM baja.  
**Contras:** SQLite 1 réplica; releases rápidas; hay que completar MEM-1 (Accept + Bearer).  
**Lock-in:** interfaz `agentmemory.Backend` (ya prevista).

### B — Extender graph **sin extracción** (`source_type=agent_memory` o flag `ingest=off`)

Reutilizar `knowledge` + `knowledge_ids` + `mutate_graph` / search. Prohibir Tika, crawl y `enqueueGraphExtraction`.

**Pros:** todo en PG, HA, UI Knowledge casi lista.  
**Contras:** el grafo es relacional (nodos/aristas), no “páginas de experiencia”; Fase 5b (correcciones aditivas) sigue abierta; fácil que alguien reactive ingest; reinventas FTS/wiki/decay.

### C — Memoria nativa en Postgres (páginas markdown + FTS + embeddings)

Misma UX que A, sin sidecar.

**Pros:** un datastore, backup unificado.  
**Contras:** `L–XL` (~2–3k LOC) antes de igualar sanitizer, decay, grants.

### D — “Knowledge RO + solo mutate” sin tipo nuevo

Confundirías a ops y a eval (“¿esto es RAG o no?”). Descartada.

---

## 4. Decisión

**Implementar A** (ai-memory como motor) con el **modelo de producto de esta nota**, no el de “proyecto = agente”.

Regla de enrutamiento en prompt:

- Documentos / hechos del mundo → **RAG** (`knowledge_ids` vector).  
- Entidades de dominio certificadas → **graph** (si el agente lo tiene).  
- Experiencia, decisiones, procedimientos, “cómo lo resolvimos” → **agent memory** (solo tools).

Graph Fase 5b sigue para **calidad del grafo**, no como esta memoria compartida.

---

## 5. Modelo de datos (producto)

```
gratia.agent_memories (
  id, slug UNIQUE, name, description,
  write_budget_per_run, status, created_at
)
gratia.agent_memory_members (
  memory_id, agent_id, access CHECK (read|write), PRIMARY KEY (memory_id, agent_id)
)
```

Runtime: si el agente tiene ≥1 membership `write` o `read` → se enlazan tools de memoria.  
Varias memorias en un agente: tools reciben `memory_id` **de un enum fijado por el servidor** (lista de UUIDs vinculados), nunca un scope libre.

Kill-switch global `app_settings.memory.enabled` (fail-closed).

---

## 6. Fases (ajustadas a tu expectativa)

| Fase | Qué | Complejidad |
|------|-----|-------------|
| **D0 deps** | Perfil compose `memory`, secrets, sidecar en VPS | ✅ este cambio |
| **D1 cliente MCP** | `Accept` dual + `auth_type=bearer` (ex-MEM-1) | S–M |
| **D2 PoC** | Una memoria “soporte”, 2 agentes, smoke write/query/aislamiento | S |
| **D3 producto** | Tablas + jobs provisión/grants + tools + envelope untrusted + presupuesto | L |
| **D4 UI** | Console: Memorias (CRUD) + editor de agente (vincular) + Operate RO | M |
| **D5 gobierno** | TTL, purga, HITL writes de equipo, no consolidación LLM hasta explícito | M |

Wiki ingest (M2) y graph extraction **fuera** de este recurso.

---

## 7. VPS / bare (deps)

```bash
make memory-secrets   # idempotente, escribe deploy/bare/.env
make memory-up        # postgres/bifrost/seaweed + ai-memory :49374 loopback
make memory-status
```

Embeddings del sidecar: **`none` por defecto** en este VPS (4 Gi RAM). FTS sigue disponible. Pasar a `local` cuando haya ≥8 Gi.

Puerto `49374` **solo 127.0.0.1** — no publicar `/mcp` ni `/admin`.

Hasta D1, `curl :49374` sin Bearer → 401 (esperado). El stack api/worker **no** llama aún a ai-memory.
