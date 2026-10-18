# Investigación y Plan: Eino en GratiaMesh

> **Estado:** Investigación completada (2026-06-22). **Runtime ADK E3–E5** tras flag `AGENT_RUNTIME_ADK` (default `false`). **Rerank Cohere V1** en `BuildRetriever` (2026-06-29). **Leaf streaming ADK** vía `opts.Emit` (2026-06-29). **Pendiente:** callbacks Eino nativos, upgrade eino, router streaming, dataset curated para harness `precision@k`.
> **Alcance:** Análisis de uso actual de Eino, identificación de oportunidades con Stream, Workflow, Callback, Middleware, Graph Tool, Memory, y EinoExt. Implementación progresiva según se valida con smoke tests reales.

## Historial de avance

| Fecha | Hito |
|-------|------|
| 2026-06-22 | Investigación completa: análisis de Eino v0.8.13, EinoExt, ADK. Documento de plan escrito. |
| 2026-06-23 | Spike callbacks + upgrade eino v0.9.9 (documentado; **go.mod sigue en v0.8.13** — ADK funciona en 0.8.13). |
| 2026-06-24 | E3 decisión: `ChatModelAgent + AgentTool` en lugar de `prebuilt/supervisor` (NOT RECOMMENDED upstream). Implementación ADK leaf + router. |
| 2026-06-25 | Router ADK end-to-end; fixes BifrostChatModel tool_calls/stream. Métricas RAG + `precision@k` helpers. Streaming SSE: handler + leaf ADK (`opts.Emit`); router single-frame. |
| 2026-06-29 | Reranker Cohere V1 global. `eval_harness.go` (`RunEvalHarness`). Leaf streaming ADK cableado en `adk_runner.go` + `adk_modes.go`. |

---

## 1. Estado Actual de Eino en GratiaMesh

GratiaMesh usa `cloudwego/eino v0.8.13` como core de orquestación. A continuación, el mapeo detallado de cada componente Eino y cómo está implementado hoy.

### 1.1 Componentes Eino en uso

| Componente | Archivo | Estado | Descripción |
|------------|---------|--------|-------------|
| `model.ToolCallingChatModel` | `llmgateway/chatmodel.go` | **Producción** | Adaptador Bifrost → Eino. Implementa `Generate()` (sync) y `Stream()` (SSE via `schema.Pipe`). |
| `retriever.Retriever` | `retrieval/eino_adapter.go` | **Producción** | `EinoHybridRetriever` que adapta `vectorrepo.SearchHybridChunks` a la interfaz `retriever.Retriever` de Eino. |
| `indexer.Indexer` | `extraction/eino_adapter.go` | **Producción** | `EinoChunkIndexer` adapta creación de chunks+embeddings a la interfaz `indexer.Indexer`. |
| `schema.Message` | Múltiples | **Producción** | Tipo canónico usado en toda la orquestación. |
| `memory.Store` | `agents/memory/postgres_store.go` | **Producción** | `PostgresMessageStore` implementa `Append` y `GetMessages` con sqlc + `chatmedia.EnrichEinoMessage`. |

### 1.2 Componentes Eino NO usados (oportunidades)

| Componente | Uso en GratiaMesh | Oportunidad |
|------------|-------------------|-------------|
| `compose.Graph` | ❌ No usado | Migrar `supervisor.go` a grafo declarativo |
| `compose.Chain` | ❌ No usado | Pipeline RAG como cadena tipada |
| `compose.Workflow` | ❌ No usado | Orquestación multi-step con field mapping |
| `callbacks.Handler` | ❌ No usado | Telemetría nativa (tokens, errores, spans) |
| `middleware` | ❌ No usado | Rate limiting, logging, compresión en pipeline IA |
| `Graph Tool` (agente como tool) | ❌ No usado | Sub-agentes invocables como tools de otro agente |
| `StateHandler` | ❌ No usado | Pre/post procesamiento de estado en nodos |
| EinoExt retrievers | ❌ No usado | Reemplazar `EinoHybridRetriever` custom |
| EinoExt models | ❌ No usado | Conectores directos a OpenAI/Anthropic sin Bifrost |

### 1.3 Análisis del código actual

#### `simple_chat.go` — Graph mínimo
```go
func BuildSimpleChatGraph(m model.ToolCallingChatModel) func(...) (*schema.Message, error) {
    return func(ctx context.Context, messages []*schema.Message) (*schema.Message, error) {
        return m.Generate(ctx, messages)
    }
}
```
**Diagnóstico:** Es un wrapper, no un grafo Eino real. No usa `compose.Graph`. Oportunidad: convertir a `compose.Chain` o `compose.Graph` para añadir nodos de pre/post-procesamiento.

#### `supervisor.go` — Orquestación manual
**Diagnóstico:** `SupervisorGraph` es una estructura Go con método `Invoke()` que orquesta manualmente:
1. Carga memoria (`MessageStore.GetMessages`)
2. Inyecta system prompt
3. Ejecuta retrieval (`Retriever.Retrieve`)
4. Decide routing (`invokeWithRouting`)
5. Delega a sub-agentes (`handleToolCalls`)

**Problemas identificados:**
- No usa `compose.Graph` — todo es código imperativo
- El routing se hace con `ChatModel.Generate` + parseo de `ToolCalls` manual
- No hay visibilidad del grafo de ejecución (no se puede visualizar)
- Difícil de testear unitariamente (requiere mock de todo el grafo)
- No aprovecha `StateHandler` para pre/post procesamiento

#### `rag.go` — Pipeline manual
```go
func BuildRAGGraph(r retriever.Retriever, m model.ToolCallingChatModel) func(...) {
    return func(ctx context.Context, query string, messages []*schema.Message) (*schema.Message, error) {
        docs, err := r.Retrieve(ctx, query)
        // ... append docs as system messages ...
        return m.Generate(ctx, messages)
    }
}
```
**Diagnóstico:** Pipeline RAG completamente manual. Oportunidad: migrar a `compose.Chain` con `AppendRetriever` + `AppendChatModel`.

#### `chatmodel_stream.go` — Streaming custom
**Diagnóstico:** Implementa `Stream()` manualmente con `schema.Pipe[*schema.Message]`. Funciona pero no usa mecanismos de streaming de Eino (como `StreamReader` con callbacks). Oportunidad: integrar `callbacks.OnEndWithStreamOutput` para telemetría de streaming.

---

## 2. Capacidades de Eino Investigadas

### 2.1 `compose.Graph` — Grafo declarativo

**Documentación:** `pkg.go.dev/github.com/cloudwego/eino/compose`

**Qué permite:**
- Definir nodos (`AddChatModelNode`, `AddRetrieverNode`, `AddLambdaNode`)
- Conectar nodos con edges tipados en compile-time
- Añadir branches condicionales (`AddBranch`)
- Añadir paralelismo (`AddParallel`)
- Visualizar el grafo (para debugging)

**Aplicación en GratiaMesh:**
```go
// Supervisor como grafo declarativo (conceptual)
graph := compose.NewGraph[*schema.Message, *schema.Message]()
graph.AddRetrieverNode("retrieve", retriever)
graph.AddChatModelNode("route", chatModel)
graph.AddBranch("decision", conditionFunc)
graph.AddChatModelNode("reply", chatModel)
graph.AddLambdaNode("delegate", delegateFunc)

graph.AddEdge("retrieve", "route")
graph.AddEdge("route", "decision")
graph.AddBranchEdge("decision", "direct", "reply")
graph.AddBranchEdge("decision", "delegate", "delegate")
```

**Complejidad:** Media-Alta. Requiere refactorizar `supervisor.go` completamente.
**Beneficio:** Grafo visible, testeable por nodos, type-safe en compile-time.

### 2.2 `compose.Chain` — Pipeline lineal

**Qué permite:** Pipeline de componentes donde output de uno es input del siguiente.

**Aplicación en GratiaMesh:**
```go
// RAG como cadena tipada
chain := compose.NewChain[string, *schema.Message]()
chain.AppendTemplate(templateNode)      // query → messages
chain.AppendRetriever(retrieverNode)    // messages + docs
chain.AppendChatModel(chatModel)        // → response
```

**Complejidad:** Baja. `rag.go` ya es lineal.
**Beneficio:** Type safety, menos código boilerplate, callbacks automáticos.

### 2.3 `compose.Workflow` — Orquestación con field mapping

**Qué permite:** Mapear campos específicos entre nodos sin crear structs intermedios.

**Aplicación en GratiaMesh:**
```go
// Workflow que mapea output del retriever al context del chat model
workflow := compose.NewWorkflow[UserQuery, AssistantResponse]()
workflow.AddRetrieverNode("retrieve", retriever,
    compose.WithOutputKey("context"))
workflow.AddChatModelNode("respond", chatModel,
    compose.WithInputKey("context"))
```

**Complejidad:** Media. Requiere entender field mapping.
**Beneficio:** Menos structs intermedios, más declarativo.

### 2.4 `callbacks.Handler` — Telemetría nativa

**Documentación:** Callbacks se ejecutan en 5 timings:
- `OnStart` — al entrar en un nodo
- `OnEnd` — al completar exitosamente
- `OnError` — al fallar
- `OnStartWithStreamInput` — streaming input
- `OnEndWithStreamOutput` — streaming output

**Aplicación en GratiaMesh:**
```go
// Handler global para logging de tokens
callbacks.AppendGlobalHandlers(callbacks.NewHandlerBuilder().
    OnEndFn(func(ctx context.Context, info *RunInfo, output CallbackOutput) {
        if out, ok := output.(*model.CallbackOutput); ok {
            RecordUsage(ctx, out.TokenUsage.PromptTokens, out.TokenUsage.CompletionTokens)
        }
    }).Build())
```

**Complejidad:** Baja. No requiere cambiar lógica de negocio.
**Beneficio:** Telemetría automática en TODOS los nodos Eino. Elimina `RecordUsage` manual en `chatmodel.go`.

### 2.5 `middleware` — Inyección cross-cutting

**Qué permite:** Añadir logging, rate limiting, retries, circuit breakers alrededor de componentes Eino.

**Aplicación en GratiaMesh:**
```go
// Middleware de rate limiting para Bifrost
limitedModel := middleware.WrapChatModel(chatModel,
    ratelimit.Middleware(ratelimit.Config{...}))
```

**Complejidad:** Media. Depende de qué middlewares existen en EinoExt.
**Beneficio:** Rate limiting, retries, timeouts sin tocar `BifrostChatModel`.

### 2.6 `Graph Tool` — Agente como Tool

**Qué permite:** Convertir un `compose.Graph` en una `schema.ToolInfo` que otro agente puede invocar.

**Aplicación en GratiaMesh:**
```go
// Sub-agent RAG como tool del supervisor
ragGraph := compose.NewGraph[...](...)
ragTool, _ := ragGraph.ToToolInfo("rag_agent", "Consulta knowledge base")

supervisorModel.WithTools([]*schema.ToolInfo{ragTool})
```

**Complejidad:** Alta. Requiere grafo declarativo primero.
**Beneficio:** Arquitectura multi-agent recursiva, composable.

### 2.7 `StateHandler` — Pre/post procesamiento

**Qué permite:** Modificar input/output de un nodo antes/después de ejecutarse, con acceso a un estado compartido.

**Aplicación en GratiaMesh:**
```go
// Inyectar system prompt dinámicamente
preHandler := func(ctx context.Context, input []*schema.Message, state *State) ([]*schema.Message, error) {
    sysPrompt := state.GetSystemPrompt()
    return append([]*schema.Message{{Role: schema.System, Content: sysPrompt}}, input...), nil
}
```

**Complejidad:** Media.
**Beneficio:** Elimina lógica de inyección de prompts manual en `supervisor.go`.

---

## 3. EinoExt — Extensiones del Ecosistema

### 3.1 Qué es EinoExt
Repositorio `cloudwego/eino-ext` que contiene:
- **Retrievers pre-construidos:** Elasticsearch, Milvus, Qdrant, Redis, etc.
- **Models pre-construidos:** OpenAI, Anthropic, Gemini, Ollama (sin necesidad de Bifrost)
- **Middlewares:** Rate limiting, circuit breaker, retry, logging
- **Tools:** Web search, calculator, etc.

### 3.2 Oportunidades para GratiaMesh

| Extensión | Uso en GratiaMesh | Evaluación |
|-----------|-------------------|------------|
| `eino-ext/retriever/pgvector` | Custom (`EinoHybridRetriever`) | **Evaluar:** ¿Soporta HNSW + RRF como nuestro hybrid? Si no, mantener custom. |
| `eino-ext/model/openai` | Via Bifrost | **Baja prioridad:** Bifrost ya abstrae providers. |
| `eino-ext/middleware/ratelimit` | Custom (`dynamic_ratelimit.go`) | **Alta prioridad:** Evaluar si reemplaza nuestro middleware custom. |
| `eino-ext/indexer/postgres` | Custom (`EinoChunkIndexer`) | **Evaluar:** ¿Soporta nuestro schema de chunks+embeddings? |

### 3.3 Decisión sobre EinoExt
**Estrategia:** Usar EinoExt como **referencia** para validar que nuestros adaptadores custom siguen las convenciones de Eino. No reemplazar componentes que funcionan bien (BifrostChatModel, EinoHybridRetriever) salvo que EinoExt ofrezca capacidades adicionales (ej. middleware de rate limiting).

---

## 4. Oportunidades Priorizadas

### Oportunidad 1: Callbacks para Telemetría ⭐ PRIORIDAD ALTA

**Descripción:** Implementar `callbacks.Handler` global para capturar uso de tokens, errores y spans en TODA la orquestación Eino.

**Estado actual:** `RecordUsage` se llama manualmente en `chatmodel.go:80` y `chatmodel_stream.go:68`. Los spans de Langfuse se crean manualmente en `supervisor.go:144`.

**Implementación propuesta:**
```go
// En init() del servidor
callbacks.AppendGlobalHandlers(
    NewTokenUsageHandler(),
    NewLangfuseSpanHandler(),
    NewErrorTrackingHandler(),
)
```

**Beneficios:**
- Elimina ~50 líneas de telemetría manual en `supervisor.go`
- Captura tokens en TODOS los modelos (no solo Bifrost)
- Funciona automáticamente para nuevos grafos

**Complejidad:** Baja (1-2 días)
**Riesgo:** Mínimo. Callbacks no afectan lógica de negocio.

---

### Oportunidad 2: `compose.Graph` para Supervisor ⭐ PRIORIDAD ALTA

**Descripción:** Migrar `SupervisorGraph` de código imperativo a `compose.Graph` declarativo.

**Estado actual:** `supervisor.go` tiene 277 líneas de orquestación manual.

**Grafo propuesto:**
```
[Input] → [Load Memory] → [Inject System Prompt] → [Retrieve Context]
                                               ↓
[Route Decision] ← [ChatModel with routing tools]
       ↓                    ↓
[Direct Reply]      [Delegate to Sub-Agent]
       ↓                    ↓
[Output] ← [Save Memory]
```

**Beneficios:**
- Grafo visible y documentado (se puede generar diagrama)
- Testeable por nodos individuales
- Type-safe en compile-time
- Habilita `Graph Tool` para recursividad

**Complejidad:** Alta (1-2 semanas)
**Riesgo:** Medio. Requiere refactor profundo. Necesita tests exhaustivos.

---

### Oportunidad 3: `compose.Chain` para RAG ⭐ PRIORIDAD MEDIA

**Descripción:** Migrar `BuildRAGGraph` a `compose.Chain` tipada.

**Estado actual:** `rag.go` es una función que orquesta manualmente retrieval + generation.

**Beneficios:**
- Type safety entre retriever y chat model
- Callbacks automáticos en cada paso
- Menos código (de ~25 a ~10 líneas)

**Complejidad:** Baja (2-3 días)
**Riesgo:** Mínimo. Cambio localizado.

---

### Oportunidad 4: StateHandler para Inyección de Prompts ⭐ PRIORIDAD MEDIA

**Descripción:** Usar `StatePreHandler` para inyectar system prompts y contexto de retrieval.

**Estado actual:** Inyección manual en `supervisor.go:81-87` (system prompt) y `supervisor.go:108-115` (retrieval context).

**Beneficios:**
- Separa lógica de prompt engineering de orquestación
- Reutilizable entre agentes
- Testeable independientemente

**Complejidad:** Media (3-4 días)
**Riesgo:** Bajo.

---

### Oportunidad 5: Graph Tool para Multi-Agent ⭐ PRIORIDAD MEDIA-BAJA

**Descripción:** Convertir agentes especializados (RAG, code, etc.) en tools invocables por el supervisor.

**Estado actual:** Sub-agentes se delegan manualmente en `handleToolCalls`.

**Beneficios:**
- Arquitectura recursiva (agentes que llaman agentes)
- Composición dinámica de equipos de agentes
- Habilita marketplace de agentes

**Complejidad:** Alta. Requiere Oportunidad 2 (Graph) primero.
**Riesgo:** Medio. Cambio arquitectónico.

---

### Oportunidad 6: Middleware de Rate Limiting ⭐ PRIORIDAD BAJA

**Descripción:** Evaluar `eino-ext/middleware/ratelimit` vs nuestro `dynamic_ratelimit.go`.

**Estado actual:** Rate limiting custom en middleware de Chi.

**Beneficios:**
- Rate limiting a nivel de modelo (no solo HTTP)
- Circuit breaker integrado
- Retry policies

**Complejidad:** Media. Requiere evaluación de EinoExt.
**Riesgo:** Bajo. Feature no crítica.

---

## 5. Plan de Acción (post-implementación)

### Fase E1 — Upgrade Eino a v0.9.9 ⬜ (diferido)
- [ ] `go.mod`: `eino v0.8.13` → `v0.9.9` (ADK leaf/router operan hoy en **v0.8.13**; upgrade cuando haya changelog/CI verde)
- [ ] Revalidar `adk_*` tras bump

### Fase E2 — Callbacks.Handler para telemetría ⬜
- [ ] `internal/llmgateway/eino_callbacks.go`: `RegisterEinoCallbacks()` — **no existe en `main`**
- [ ] Hoy: `RecordUsage` manual en `chatmodel.go` + spans manuales en legacy `supervisor.go`
- [ ] Beneficio sigue siendo alto (baja complejidad); no bloquea ADK

### Fase E3 — Leaf + Router ADK ✅ (flag `AGENT_RUNTIME_ADK=true`)
- [x] **Decisión arquitectónica:** `ChatModelAgent + AgentTool` en lugar de `prebuilt/supervisor` (NOT RECOMMENDED upstream)
- [x] `adk_leaf.go`: builder `BuildLeafADK` + `LeafConfig`
- [x] `adk_router.go`: builder `BuildRouterADK` + `RouterConfig`
- [x] `adk_agent_tool.go`: helper `subAgentAsTool` + `SubAgentToolName`
- [x] `adk_modes.go`: `runLeafADK`, `runSupervisorADK` con `AGENT_RUNTIME_ADK` flag
- [x] `adk_architecture_test.go`: guardian test `TestNoPrebuiltSupervisorImport`
- [x] `runner.go`: dispatch `adkRuntimeEnabled` env var
- [x] Smoke router end-to-end con `minimax-m3` (deepseek también OK)
- [x] Bugfixes BifrostChatModel: tool_call_id+name en Tool messages, assistant.tool_calls propagados, BifrostChatModel.Stream propaga tool_calls

### Fase E4 — ModelRetryConfig ✅
- [x] `adk_retry.go`: `defaultModelRetry()` con `IsRetryAble(ctx, err)` para 429/5xx/timeout
- [x] `adk_retry_test.go`: 4 unit tests cubre todos los casos苦笑

### Fase E5 — RAG Middleware ✅
- [x] `adk_rag.go`: `ragMiddleware` implementa `ChatModelAgentMiddleware` con `BeforeModelRewriteState`
- [x] `adk_rag_test.go`: 7 unit tests (rag_mode=always/tool_only/auto, queries con/sin pre-inject)
- [x] `agents/rag_mode.go`: `NormalizeRagMode`, `ShouldPreInjectRAG`, `autoModePrefersPreInject`
- [x] Migración 00028: `agents.rag_mode` columna + CHECK constraint

### Fase D — Streaming SSE 🟡 (leaf ✅ vía `opts.Emit`; router single-frame)
- [x] `runner.go`: `Options.Stream` + `Options.Emit`
- [x] `handlers/agent_run.go`: headers SSE + `streamEmitFunc`
- [x] `adk_runner.go`: reenvía deltas assistant → `opts.Emit` cuando `AGENT_RUNTIME_ADK=true`
- [x] Router ADK: sin streaming (`Options{}`) por bug upstream tool_call fragments
- [ ] Bifrost token-by-token nativo en todos los providers

### Fase B — Reranker Cohere ✅ (V1 global)
- [x] `llmgateway/reranker_cohere.go`: `CohereReranker` + `NewCohereRerankerFromEnv`
- [x] `agentrun/retriever.go`: wire cuando `COHERE_API_KEY` (pool 50 vs 20)
- [ ] V2 per-knowledge: ver `docs/PLAN_RERANKER_WIRING.md`

### Fase C — Métricas RAG + precision@k 🟡
- [x] `metrics/rag.go`: counters `rag_retrieval_requests_total`, `rag_reranker_*`, `rag_avg_*_per_run`
- [x] `metrics/rag_test.go`: 3 unit tests
- [x] `retrieval/eval.go`: `PrecisionAtK`, `ContainsAnyGroundTruth`, `NormalizeGroundTruthTokens`
- [x] `retrieval/eval_test.go`: 6 unit tests
- [x] `retrieval/eval_harness.go`: `RunEvalHarness`, `MeetsPrecisionThreshold` + tests
- [x] `eino_adapter.go`: instrumentación de `Retrieve()` con métricas
- [x] `handlers/metrics.go`: `WriteRAGPrometheus` en `/metrics`
- [ ] **Pendiente:** dataset curated de producción + umbral CI (helpers listos)

### Pendiente real (snapshot `main` 2026-06-29)

| Ítem | Prioridad | Notas |
|------|-----------|-------|
| Streaming ADK router | Media | Leaf ✅; router single-frame hasta fix upstream tool_call fragments |
| `RegisterEinoCallbacks` | Media | Elimina telemetría manual; no bloquea features |
| Upgrade `eino` 0.8.13 → 0.9.9+ | Baja | Cuando CI + ADK smoke verdes |
| Harness `precision@k` dataset | Media | `eval_harness.go` listo; falta golden set + gate CI |
| `compose.Graph` / `Chain` | Fuera v1 | ADK + RAG middleware cubren el caso |
| Activar ADK en dev/prod | Ops | `AGENT_RUNTIME_ADK=true` en compose cuando se quiera leaf streaming por defecto |

### Fuera de alcance (después de v1.0 OSS)
- ❌ `compose.Graph` para Supervisor — `SupervisorGraph` legacy sigue activo via `AGENT_RUNTIME_ADK=false`
- ❌ `compose.Chain` para RAG — RAG vive en `adk_rag.go` middleware (más simple)
- ❌ `eino-ext/retriever/pgvector` — nuestro `EinoHybridRetriever` ya cubre HNSW+RRF
- ❌ `eino-ext/middleware/ratelimit` — nuestro `dynamic_ratelimit.go` cubre el caso

---

## 6. Métricas de Éxito

| Métrica | Baseline | Target |
|---------|----------|--------|
| Líneas de orquestación manual | ~350 (supervisor+rag+simple_chat) | <150 |
| Cobertura de telemetría | ~60% (solo BifrostChatModel) | 100% (todos los nodos Eino) |
| Tests de orquestación | 0 (solo integración) | >10 tests unitarios por nodo |
| Tiempo de debugging (estimado) | Alto (código imperativo) | Medio (grafo visible) |

---

## 7. Riesgos y Mitigaciones

| Riesgo | Probabilidad | Impacto | Mitigación |
|--------|-------------|---------|------------|
| `compose.Graph` más lento que código manual | Media | Alto | Benchmark antes/después. Mantener fallback. |
| Curva de aprendizaje de Eino en equipo | Alta | Medio | Documentar con ejemplos. Pair programming. |
| Breaking changes en Eino v0.8.x → v1.x | Media | Alto | Pin versión. Seguir changelog. |
| Callbacks duplican telemetría existente | Baja | Medio | Feature flag. Validar en staging. |

---

## 8. Conclusión

GratiaMesh tiene una **base sólida** con Eino (interfaces `ChatModel`, `Retriever`, `Indexer`, `Memory`) pero no aprovecha la **orquestación declarativa** (`compose.Graph`, `Chain`, `Workflow`). La mayor oportunidad está en:

1. **Callbacks** — Baja complejidad, alto impacto inmediato (telemetría)
2. **Graph** — Complejidad alta pero transforma la arquitectura de agentes
3. **Chain RAG** — Quick win para simplificar pipeline RAG

La estrategia recomendada es **iterativa**: empezar con callbacks (sin cambiar lógica), luego migrar RAG a Chain (aprender patrones), finalmente refactorizar supervisor a Graph (aplicar conocimiento).

---

*Documento generado tras investigación de código fuente + documentación oficial de CloudWeGo Eino. No contiene implementación — solo análisis y plan.*
