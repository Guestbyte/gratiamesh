# GratiaMesh — Plan de refactorización y desacople de ficheros grandes

> Estado: **en ejecución (wave 1 ✅ 2026-08-22)** · Fecha: 2026-08-22  
> **Paralelo:** se aplica **en paralelo** con Murcia Fase 2 (`PLAN_MURCIA_AGENT_TOOLS.md`) — PRs pequeños, sin tocar `knowledgesvc` sync (item 8) hasta estabilizar Murcia.  
> Alcance: `gratia-backend/` (Go) + `gratia-frontend/` (Astro + JS vanilla)  
> Objetivo: reducir ficheros no navegables, eliminar código muerto y homogeneizar patrones, **sin cambiar comportamiento**.  
> PR target: **`main`** (no `develop`).

---

## 0. Contexto

Análisis de tamaños y estructura realizado el 2026-08-22. Resultados clave:

| Área | Hallazgo |
|------|----------|
| Backend | 12 ficheros > 400 LOC (máx. `knowledge_graph.go` 874 LOC → **split 6 ficheros**) |
| Backend | Cluster sync `knowledgesvc/` ~**3.334 LOC** (no ~2.400) |
| Frontend | `playground.astro` 1.536 → **577 LOC**; script → `public/lib/playground/page.js` (958 LOC) |
| Frontend | `src/lib/chat/*` **eliminado** (−1.835 LOC; 0 refs verificado) |
| Backend | `supervisor.go` 668 LOC → split 4 ficheros (+ `tool_loop.go` ya existía) |
| Transversal | `httpx.ParsePagination` unifica graph + admin jobs; `httpx.WriteJSON` sustituye `writeJSON` local |

**Principios rectores (AGENTS.md):**
- Código, identificadores y commits en **inglés**; PRs y comunicación en español (este plan en español).
- No tocar `internal/db/*.go` (generado sqlc). No romper el boundary de `internal/agents/*` (solo `memory/` cruza a DB).
- Todas las páginas Astro: `prerender = true`; JS vanilla `<script is:inline>`; **sin React en cliente**.
- `internal/static/web/dist` es artefacto de build; la fuente es `gratia-frontend/src/` + `public/lib/`.
- Tras cambios en frontend: `make frontend-embed` (Node ≥ 22.12).
- Verificación: `make test`, `make lint`, `make test-race` (si toca concurrencia) y E2E puntual.

---

## 1. Inventario origen (medido)

### 1.1 Backend Go — ficheros > 350 LOC (sin `internal/db`, sin tests)

| Fichero | LOC | Rol |
|---|---|---|
| `internal/handlers/knowledge_graph.go` | 874 | CRUD grafo (nodes/edges/mutations/traverse/retry) + paginación |
| `internal/agents/supervisor.go` | 647 | eino: Invoke+RAG, routing, leaf loop, guardrails, recovery |
| `internal/handlers/tool_driven_client_messages.go` | 642 | Adaptador "tool-driven client": XML, workspace files, sanitizar, tool loops |
| `internal/handlers/knowledge.go` | 623 | CRUD knowledge + `CreateCollection` (~280 LOC) |
| `internal/handlers/chat_agent_proxy.go` | 559 | Proxy OpenAI-compatible (stream/no-stream) hacia agentes |
| `internal/handlers/knowledge_collections.go` | 555 | Detail/update/delete + index runs |
| `internal/knowledgesvc/webcrawl_run.go` | 553 | Sync web (motor) |
| `internal/handlers/agent_run.go` | 535 | RunAgent + streaming + telemetría + utilidades |
| `internal/knowledgesvc/rsssync.go` | 469 | Sync RSS + parseadores RSS2/Atom |
| `internal/llmmock/server.go` | 453 | Mock LLM (tests) |
| `internal/handlers/data_agents.go` | 441 | Invocaciones data-agent + helpers |
| `internal/responses/codec_input.go` | 433 | Parse/normalizar body Responses API |

### 1.2 Cluster sync en `knowledgesvc/` (~2.400 LOC)

| Fichero | LOC | Fases reimplementadas |
|---|---|---|
| `webcrawl_run.go` | 553 | list → enqueue → requeue → finalize |
| `rsssync.go` | 469 | lock/sync/status (único, **no** usa index-run) |
| `microsoft365sync_run.go` | 412 | ídem motor |
| `drivesync_run.go` | 378 | ídem + `enqueueFinalizeSyncJob` (**switch de 5 sources**) |
| `gitsync_run.go` | 350 | ídem + `IsFreshGitSyncStart` |
| `s3sync_run.go` | 310 | ídem |

Señal de duplicación: `enqueueFinalizeSyncJob` (`drivesync_run.go:337`) es un `switch` de 5 ramas sobre `source_type` con el mismo patrón. Cada motor reimplementa begin/list/tombstone/finalize/requeue con delta mínimo.

### 1.3 Frontend

| Fichero | LOC | Notas |
|---|---|---|
| `public/lib/knowledge/page.js` | **4.194** | CRUD + documentos + index-runs + grafo Cytoscape (L~2361-2601) |
| `src/pages/playground.astro` | 1.536 | **1.092 LOC son `<script is:inline>`** (L440-1533) — rompe el patrón `public/lib/*/page.js` |
| `public/lib/llms/page.js` | 1.094 | CRUD + secrets — dividible |
| `src/lib/chat/state.js` | 1.062 | ⚠️ **Sin referencias** (muerto) |
| `src/lib/chat/chat-page.js` | 725 | ⚠️ **Sin referencias** (muerto) |
| `public/lib/admin-jobs/page.js` | 706 | ok |
| `public/lib/agents/page.js` | 576 | ok |
| `public/lib/settings/page.js` | 564 | ok |
| `public/lib/index/page.js` | 411 | ok |
| `src/lib/chat/chat.css` | 48 | ⚠️ **Sin referencias** (muerto) |

Duplicación: `escapeHtml`/`escapeAttr` copiados en ≥7 `page.js` (17+ sitios); `common.js` solo tiene las 2 funciones de escape (14 LOC).

---

## 2. Oportunidades por fichero (detalle)

### B1 — `knowledge_graph.go` (874 → 6 ficheros) ✅ wave 1

| Nuevo fichero | Contenido |
|---|---|
| `knowledge_graph_shared.go` | `requireGraphKnowledge`, `parseKnowledgeID`, `graphPagination` → `httpx.ParsePagination`, `resolveGraphStartNode` |
| `knowledge_graph_nodes.go` | List/Create/Update/Delete node + search |
| `knowledge_graph_edges.go` | List/Create/Delete edge + traverse |
| `knowledge_graph_mutations.go` | ListMutations + RetryMutation |
| `knowledge_graph_extraction.go` | extraction-config GET/PUT/test (Fase 4) |
| `knowledge_graph_render.go` | GetGraphRender (Cytoscape payload) |

Respuestas JSON vía `httpx.WriteJSON(w, http.StatusOK, v)` (helper canónico existente).

### B2 — `internal/agents/supervisor.go` (668 → 4 ficheros) ✅ wave 1

| Nuevo fichero | Contenido |
|---|---|
| `supervisor.go` | Tipos, `Invoke`, helpers `knowledgeIDFromDocMeta`, `truncateForTelemetry` |
| `supervisor_guardrails.go` | `applyRequireRAGCitation`, `effectiveRunBudget`, `generateChecked`, `guardrailStopOutput` |
| `supervisor_router.go` | `invokeWithRouting`, `subAgentSummary`, `handleToolCalls` |
| `supervisor_leaf.go` | `invokeLeaf`, recovery, `executeToolRound`, nudges |
| *(ya existía)* `tool_loop.go` | doom-loop fingerprint + `CheckDoomLoop` |

### B3 — `internal/knowledgesvc/` — motor de sync genérico (XL, riesgo alto)

**Objetivo:** reducir ~2.400 LOC duplicados a ~1 motor + drivers.

1. **Fase 1 (segura):** extraer helpers compartidos:
   - `sync_phase.go`: `isFreshSyncStart` genérico, `enqueueNextPhase`, `requeueActive`, `finalizeJob`
   - `enqueueFinalizeSyncJob` unificado (ya es switch de 5) → convertir en tabla `source → jobKind` en `ingest_enqueue.go`
2. **Fase 2 (refactor posible):** definir interfaz `SyncDriver` en `sync_engine.go`:
   ```go
   type SyncDriver interface {
       ListFiles(ctx, conn, args) ([]FileEnt, error)
       ReadFile(ctx, ent) ([]byte, contentType, error)
       Tombstone(ctx, seen, k) (SyncResult, error)
   }
   ```
   - `git`, `drive`, `web`, `m365`, `s3` implementan el driver.
   - `rsssync.go` queda como caso aparte (no usa index-run locked).
3. **Fase 3:** migración incremental por driver + `make test` por cada fuente (tests existentes: rss, probe, …).

**No ejecutar junto a B1/B2**: item aparte, riesgo alto, última prioridad.

### B4 — Handlers miscelánea (S/M)

| Fichero | Acción |
|---|---|
| `tool_driven_client_messages.go` | split `_xmlextract.go`, `_workspace.go`, `_sanitize.go`, `_loopdetect.go` |
| `knowledge.go` | extraer `CreateCollection` → `knowledge_factory.go` (factory por `source_type`) |
| `chat_agent_proxy.go` | split `_parse.go`, `_agent_run.go`, `_marshal.go` |
| `agent_run.go` | `_telemetry.go`, `_stream.go`, `_helpers.go` |

### B5 — Código duplicado en handlers (S) ✅ wave 1 (parcial)

| Item | Cambio | Estado |
|---|---|---|
| `httpx.ParsePagination` | unifica `graphPagination` + `adminListPagination` | ✅ |
| `httpx.WriteJSON` | sustituye `writeJSON` local en graph handlers | ✅ |
| Resto handlers (`json.NewEncoder` inline) | migración incremental | ⬜ wave 2+ |

---

### F1 — Frontend: eliminar código muerto (S) ✅ wave 1

Eliminado `src/lib/chat/*` (−1.835 LOC). Verificado `grep` 0 refs.

### F2 — Frontend: script inline → `public/lib/playground/page.js` (M) ✅ wave 1

`playground.astro` 577 LOC; `public/lib/playground/page.js` 958 LOC. Patrón igual que `knowledge.astro`.

### F3 — Frontend: split `public/lib/knowledge/page.js` (M)

Dividir en módulos JS cargados secuencialmente (mismo patrón ACTUAL de `knowledge.astro`, que hoy sirve un solo script):

| Módulo | Aprox LOC | Contenido |
|---|---|---|
| `page.js` | ~1.600 | CRUD listado + create/edit: `buildGraphConfigFromForm` (L1417), `renderKnowledgeGrid` |
| `documents.js` | ~300 | `renderDocumentsTable` (L~2000-2200), borrado de docs |
| `index-runs.js` | ~200 | `renderIndexRuns` (L1683+) + historial/estats |
| `graph.js` | ~330 | Visor Cytoscape: `loadGraphView`, `renderCytoscape`, `graphCyInstance` (L2361-2601), tabs nodes/edges/mutations |

**Regla:** todas las funciones quedan **globales** (`function` declarations) con nombres únicos prefijados (`renderGraph*`, `renderDocs*`, `renderRuns*`) para que cualquier orden de carga funcione. Conservar el orden actual de `<script src>` en `knowledge.astro`.

**Verificación:** `make test` (API intacta) + E2E knowledge + chequeo visual de la pestaña grafo.

### F4 — Frontend: unificar utilidades (S)

1. Extender `public/lib/common.js` con: `htmlEscape` (actual), `attrEscape` (actual), `debounce`, `humanBytes`, `fetchJSON` (error uniforme), `fmtTime`, `getParams`, `sortBy`.
2. Eliminar las copias locales de `escapeHtml`/`escapeAttr`/`debounce` de los ≥7 `page.js` (17+ sitios). Cada página cargará `common.js` primero.
3. Verificación: `make frontend-embed` + `make test-e2e` (target llms, agents, tools, users, admin-jobs).

---

## 3. Matriz de priorización (orden de ejecución)

Orden recomendado (menor riesgo primero; cada ítem es un PR independiente a `develop`):

| # | Item | Estado |
|---|---|---|
| 1 | Eliminar `src/lib/chat/*` | ✅ wave 1 |
| 2 | `httpx` helpers (paginación, WriteJSON graph) | ✅ wave 1 |
| 3 | Split `supervisor.go` | ✅ wave 1 |
| 4 | Split `knowledge_graph.go` | ✅ wave 1 |
| 5 | Playground → `lib/playground/page.js` | ✅ wave 1 |
| 6 | Split `knowledge/page.js` | ⬜ wave 2 |
| 7 | Handlers varios (B4) | ⬜ wave 2 |
| 8 | Motor sync genérico (B3) | ⬜ pospuesto (post-Murcia estable) |

> Los items 7-8 (alargados) son de **riesgo alto** por tocar cronjobs/sync; se ejecutan últimos y solo con `make test` verde en cada driver.

---

## 4. Verificación general (por paquete)

| Paquete | Comando | Notas |
|---|---|---|
| Backend | `make test` | Requiere Postgres :5432 (via `make port-forward-postgres`) |
| Backend | `make lint` | go vet + staticcheck |
| Concurrencia | `make test-race` | si el cambio toca goroutines/errgroup |
| Frontend | `make frontend-embed` | tras tocar `gratia-frontend/src/` o `public/lib/` |
| E2E | `make test-e2e` / `make test-e2e-targeted E2E_ARGS='...'` | playground, knowledge, llms |
| Boundary agents | `go list -deps ./internal/agents/...` check AGENTS.md §7 | CI obligatorio antes de merge |

---

## 5. Conexión con AGENTS.md / reglas del repo

| Regla | Aplica |
|---|---|
| `internal/agents/*` NO importa `pgx/sqlc/db/repository` | Sí — el split de `supervisor.go` no cruza el boundary; `supervisor_rag.go` usa `retrieval` (canónico) |
| `queries/*.sql` sin operadores vectoriales | No se tocan (B1-8 sin SQL) |
| `make frontend-embed` tras tocar frontend | Aplica a F2, F3, F4 |
| `prerender = true` en todas las páginas | Se preserva |
| Confirmaciones con `window.sofiaConfirm` | No se tocan flujos |
| Commits en inglés, `-s` (DCO), sin `Co-Authored-By: AI` | Aplica a todos los PRs |

---

## 6. Ejecución propuesta por fases

- **Fase 1 (PR 1):** items 1-2 (código muerto + helpers) — base limpia.
- **Fase 2 (PR 2):** items 3-4 (splits backend puros, sin cambio de comportamiento).
- **Fase 3 (PR 3):** items 5-6 (frontend grandes: playground + knowledge).
- **Fase 4 (PR 4):** item 7 (handlers miscelánea).
- **Fase 5 (PR 5):** item 8 (motor de sync genérico; único incremento caro).

> Cada fase = PR a `develop`, commits conventional en inglés con `-s` (DCO), sin credenciales de IA en mensajes.

---

## 7. Riesgos y mitigaciones

| Riesgo | Mitigación |
|---|---|
| `src/lib/chat/*` referenciado desde `dist` embebido o E2E | grep paranoia previa (`grep -rl "state.js"` en todo el repo + `dist/`) antes de borrar; si hay ref, reubicar no borrar |
| Split `knowledge/page.js` rompe orden de inicialización (Cytoscape global) | mantener orden de `<script src>`; prefijos de nombre; test manual de pestañas graph |
| Motor sync rompe cron/requeues | fase `dry-run` por driver, comparar `background_jobs` antes/después, rollback trivial (ficheros solo nuevos) |
| Boundary de `internal/agents` violado | `go list -deps` oficial AGENTS.md §7 antes de cada merge |

---

## 8. Decisión abierta (a resolver antes de implementar)

- `playground.astro` usa helpers como `formatTime`, `debounce`, `humanBytes` internos: si se reutilizan en F4, conviene consolidarlo tras completar F2 (extracción), no antes, para no mezclar fuentes.
- `chat.css` legacy: comprobar que no haya estilos que el playground aún necesite vía `@import` (probado por grep, pero guardar backup de `chat.css` en rama antes del borrado definitivo).

---

## 9. Evidencias (recolectadas 2026-08-22)

- `wc -l` sobre `gratia-backend/internal/` y `gratia-frontend/src` + `public/lib`.
- `grep -rn "state.js\|chat-page\|/lib/chat"` → 0 referencias (playground, chat.astro, public/lib).
- `grep -c "escapeHtml("` vs contenido de `public/lib/common.js`.
- Tests existentes: `supervisor_*_test.go`, `rsssync_test.go`, `handlers` (16 tests).
- Patrón de referencia frontend: `knowledge.astro` carga `/lib/knowledge/page.js` separado del markup.