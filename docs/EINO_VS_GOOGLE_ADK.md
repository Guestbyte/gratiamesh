# Eino (CloudWeGo) vs Google ADK — Informe comparativo

> Comparativa de capacidades entre **CloudWeGo Eino** (`github.com/cloudwego/eino`, usado en GratiaMesh) y **Google Agent Development Kit** ([adk.dev](https://adk.dev) / `google.golang.org/adk/v2`).
>
> Fecha: **2026-07-24**. Fuentes: docs oficiales Eino, adk.dev / ADK 2.0, `google/adk-go` AGENTS.md, `gratia-backend/go.mod` (eino **v0.8.13**), `docs/EINO_RESEARCH_AND_PLAN.md`, código en `internal/agentrun` / `internal/agents` / `internal/retrieval`.

---

## 1. Resumen ejecutivo

**No son el mismo producto**, aunque el nombre “ADK” se solapa y Eino declara inspiración explícita en Google ADK (y LangChain).

| | **Eino** | **Google ADK** |
|---|---|---|
| **Qué es** | Framework Go de aplicaciones LLM: componentes + orquestación Graph/Chain/Workflow + **paquete ADK propio** | Framework multi-lenguaje para construir, evaluar y desplegar agentes (Python, TypeScript, Go, Java, Kotlin) |
| **Módulo Go** | `github.com/cloudwego/eino` (+ `eino-ext`) | `google.golang.org/adk/v2` (GA Go 2.0 desde ~2026-06-30) |
| **Enfoque** | Abstracciones tipadas Go + streaming transparente + compose | Sesiones/eventos + Workflow Runtime 2.0 + tooling de producto (CLI, Web UI, deploy GCP) |
| **En GratiaMesh hoy** | Dependencia de producción: `schema`, `model`, `retriever`, `indexer`; orquestación **manual** (`SupervisorGraph`) | **No integrado** |

**Veredicto corto para GratiaMesh:** Eino encaja como **capa de tipos y contratos** (ChatModel / Retriever / Message) detrás de Bifrost + PostgreSQL. Google ADK es un **runtime de agentes + plataforma de desarrollo** más completo (sesiones, memoria a largo plazo, MCP toolset, A2A, CLI, deploy), pero migrar implicaría reescribir `agentrun` / adapters y diluir el modelo “un binario + Bifrost + PG”. Sustituir Eino por Google ADK no es drop-in; adoptar Google ADK *además* de Eino sería doble runtime.

---

## 2. Aclaración crítica: dos “ADK”

| Nombre | Origen | Paquete | Relación con GratiaMesh |
|--------|--------|---------|-------------------------|
| **Eino ADK** | CloudWeGo / ByteDance | `github.com/cloudwego/eino/adk` | Spike histórico (`AGENT_RUNTIME_ADK`, `ChatModelAgent` + `AgentTool`); **código `adk_*.go` no está en el árbol actual** — `agentrun.Run` usa solo `SupervisorGraph` |
| **Google ADK** | Google (adk.dev) | `google.golang.org/adk/v2` | No usado |

El README de Eino indica que el diseño toma inspiración de LangChain y **Google ADK**. Conceptualmente se solapan (ReAct, multi-agent, HITL, workflows), pero las APIs, el modelo de sesión/eventos y el ecosistema son distintos.

---

## 3. Stack y posicionamiento

| Dimensión | Eino | Google ADK |
|-----------|------|------------|
| **Lenguajes** | Go-first (core + eino-ext) | Python (referencia de features), Go, TypeScript, Java, Kotlin |
| **Licencia** | Apache-2.0 | Apache-2.0 |
| **Modelo LLM** | Agnóstico vía `ChatModel` / connectors en eino-ext | Agnóstico; **optimizado para Gemini**; adapters a otros providers / local |
| **Deploy** | Librería embebible en tu binario | Self-host + **deploy nativo GCP** (Agent Runtime / Cloud Run / GKE) sin cambiar código de agente |
| **DevUX** | Docs CloudWeGo, Eino Devops (visual), ejemplos | **Agents CLI**, ADK Web UI, skills para coding assistants, community calls |
| **Go mínimo** | Go 1.18+ (docs); GratiaMesh usa Go 1.25.7+ | Go **1.25+** (adk-go) |
| **Versión reciente** | GratiaMesh pin: **v0.8.13** (plan interno menciona bump a 0.9.x) | **ADK 2.0** (Workflow Runtime); Python GA 2026-05-19; Go GA 2026-06-30 |

### Implicación arquitectónica

- **Eino** se comporta como **SDK de orquestación LLM** que se embebe en un servicio propio (exactamente el patrón GratiaMesh: Chi + Bifrost + PG).
- **Google ADK** se comporta como **kit de producto de agentes**: runner + session service + memory + artifact + servers HTTP (REST / A2A) + CLI. Encaja más con “app de agentes” o microservicio ADK que con un monolito que ya tiene auth, RAG, jobs y UI propios.

---

## 4. Capacidades lado a lado

### 4.1 Orquestación y agentes

| Capacidad | Eino | Google ADK |
|-----------|------|------------|
| Agente ReAct / tool-calling | `adk.ChatModelAgent` | `llmagent` / `Agent` |
| Multi-agent (delegate) | `AgentAsTool` (recomendado), `SetSubAgents`, Supervisor / Deep / Plan-Execute | Sub-agents, Task API (delegación multi-turn / single-turn), collaborative workflows |
| Orquestación determinista | `compose.Chain`, `compose.Graph`, `compose.Workflow` (field mapping) | **Workflow Runtime 2.0**: nodos (agents/tools/functions), routing, fan-out/fan-in, loops, nested workflows |
| Patrones prebuilt | Deep Agent, Supervisor, Sequential / Parallel / Loop | Workflow agents + samples colaborativos |
| HITL interrupt/resume | `adk.Interrupt` + `CheckPointStore` + `Resume` | Pausa nativa (`RequestedInput` / HITL), retries (`RetryConfig`) |
| Streaming | 4 paradigmas Compose (Invoke / Stream / Collect / Transform); Runner con event iterator | Event stream (`iter.Seq2[*session.Event, error]` en Go) |
| Type safety en grafo | Compile-time type checking entre nodos | Graph engine; menos énfasis en generics tipados estilo Eino |

### 4.2 Componentes LLM / RAG

| Capacidad | Eino | Google ADK |
|-----------|------|------------|
| Abstracción ChatModel | ✅ First-class | ✅ `model/` (gemini, apigee, …) |
| Tool / Toolset | ✅ `components/tool` + ToolsNode | ✅ `tool` / `Toolset` + `functiontool` |
| Retriever / Indexer / Document loader | ✅ Componentes canónicos (+ eino-ext) | No es el foco; memoria/RAG vía MemoryService / integraciones ecosistema |
| Prompt / ChatTemplate | ✅ | Instruction / prompts en config de agente |
| Ecosistema connectors | eino-ext (OpenAI, Ollama, evaluators, …) | Partners (Pinecone, Qdrant, Chroma, MLflow, Arize, …) + MCP |

**GratiaMesh hoy:** implementa `model.ToolCallingChatModel` (Bifrost), `retriever.Retriever` (híbrido RRF), `indexer.Indexer` (chunks), y **no** usa `compose.*` ni el paquete `eino/adk` en el código actual.

### 4.3 Estado, contexto y memoria

| Capacidad | Eino | Google ADK |
|-----------|------|------------|
| Conversación / sesión | Mensajes `schema.Message`; memoria vía apps o stores custom; ADK Runner + TurnLoop | **SessionService** first-class (eventos versionados; schema 2.0 con `node_info`, `output`, `Routes`, …) |
| Memoria largo plazo | No productizada igual; app-owned | `MemoryService`: add/search across sessions; InMemory / Vertex / RAG-backed |
| Artifacts (ficheros/blobs) | App-owned (en GratiaMesh: SeaweedFS) | `artifact` service en el framework |
| Context engineering | Middleware ADK (p.ej. token reduction), rewrite al transferir sub-agents | Gestión de contexto como “código”: filtrado de eventos, summarization, lazy-load artifacts, tracking de tokens |

**GratiaMesh hoy:** `PostgresMessageStore` + límites de memoria en agente; no usa Session/Memory services de Google ADK ni CheckPointStore de Eino ADK.

### 4.4 Tools e integraciones

| Capacidad | Eino | Google ADK |
|-----------|------|------------|
| Function tools | ✅ | ✅ tipados (`functiontool.New[Args, Results]`) |
| MCP toolset | Posible vía wrappers / ecosistema; no tan central en docs core | ✅ `mcptoolset` (go-sdk MCP) + confirmación HITL opcional |
| Agent-as-tool | ✅ `adk.NewAgentTool` | ✅ (Task / subagent / remote agent) |
| Google Search / built-ins | Via connectors / custom | Built-ins (p.ej. Google Search en quickstarts) |
| A2A (Agent-to-Agent protocol) | No foco documentado | ✅ `adka2a` server + `remoteagent` |
| HTTP agent server | App-owned (Chi en GratiaMesh) | `adkrest`, `agentengine` |

### 4.5 Observabilidad, evaluación y DevOps

| Capacidad | Eino | Google ADK |
|-----------|------|------------|
| Callbacks / plugins | Callbacks OnStart/OnEnd/OnError + stream variants | Plugins `Before*` / `After*` (run/agent/model/tool) |
| Tracing | Callbacks + Eino Devops; OTel vía app | Cloud Trace en deploy GCP; partners OTel |
| Evaluation | eino-ext evaluators / prompt optimizers | Eval CLI / harness de producto (más maduro en Python) |
| Visual debug | Eino Devops (ecosistema ByteDance) | ADK Web |
| CLI scaffolding | Limitado vs Google | **Agents CLI** / `adkgo` |

### 4.6 Fiabilidad (ADK 2.0 vs Eino ADK)

| Capacidad | Eino ADK | Google ADK 2.0 |
|-----------|----------|----------------|
| Retries automáticos | `ModelRetryConfig` (usado en spike GratiaMesh) | Framework-level `RetryConfig`; no enmascarar excepciones en tools |
| Checkpoint / resume | Gob + CheckPointStore | Event schema + pause/resume HITL |
| Cancel / preempt multi-turn | TurnLoop + CancelMode (docs v0.9+) | Runner / workflow control |
| Determinismo en tests | Depende del store | `platform` time/UUID + httprr replay en adk-go |

---

## 5. Uso real en GratiaMesh (snapshot 2026-07-24)

### 5.1 Qué se usa de Eino

| Pieza Eino | Dónde | Rol |
|------------|-------|-----|
| `schema.Message` | handlers, agentrun, memory, tools | Tipo canónico de chat |
| `components/model` | `llmgateway/chatmodel*.go` | Bifrost → `ToolCallingChatModel` (Generate + Stream) |
| `components/retriever` | `retrieval/eino_adapter.go` | `EinoHybridRetriever` (vector + léxico + RRF + rerank) |
| `components/indexer` | `extraction/eino_adapter.go` | Indexación de chunks |
| Orquestación | `agents/supervisor.go`, `agentrun/modes.go` | **SupervisorGraph imperativo** (leaf / supervisor / chain), no `compose.Graph` |

### 5.2 Qué no se usa (aunque Eino lo ofrece)

- `compose.Graph` / `Chain` / `Workflow`
- Paquete `eino/adk` (`ChatModelAgent`, Runner, AgentTool, Checkpoint)
- Callbacks globales Eino
- Connectors eino-ext (modelos directos OpenAI/Anthropic — Bifrost cubre el gateway)

### 5.3 Historia ADK Eino en el repo

`docs/EINO_RESEARCH_AND_PLAN.md` documenta un runtime opt-in `AGENT_RUNTIME_ADK` (leaf + router con `ChatModelAgent` + AgentTool, RAG middleware, streaming leaf). El audit `docs/audits/ponytail-audit-2026-07-15.md` pedía **elegir un runtime y borrar el otro**. En el árbol actual **no hay** `adk_*.go` ni imports de `eino/adk`: el camino vivo es el SupervisorGraph legacy.

### 5.4 Encaje con principios de producto

GratiaMesh prioriza: **un binario**, PostgreSQL único, Bifrost, UI Astro embebida, sin Redis/microservicios de agentes. Eso empuja a:

1. **Mantener Eino** como contrato de componentes (barato, ya cableado).
2. **No adoptar Google ADK como runtime primario** sin un ADR que acepte: nueva superficie de sesión/eventos, posible sesgo Gemini/GCP, y solape con Bifrost / Chi / jobs propios.
3. Si se quiere “más ADK-like” sin Google: **profundizar en Eino ADK / compose** (como el spike ya validó parcialmente), no mezclar dos frameworks.

---

## 6. Matriz de decisión (cuándo usar cuál)

| Escenario | Preferible | Por qué |
|-----------|------------|---------|
| Monolito Go con gateway LLM propio (Bifrost) + RAG en PG | **Eino** (como hoy) | Embebible; tipado; no impone SessionService ni deploy GCP |
| Producto multi-lenguaje / equipos Python+TS+Go | **Google ADK** | Misma conceptual model; Python es source of truth de features |
| Deploy “one-command” a Vertex / Agent Platform | **Google ADK** | Integración nativa Cloud Trace, auth, Agent Runtime |
| Grafo tipado RAG → template → model → tools en Go | **Eino compose** | Type checking + stream boxing maduros |
| Workflow enterprise HITL + retries + nested graphs a escala producto | **Google ADK 2.0** Workflow Runtime | Productizado como feature estrella 2.0 |
| MCP tools out-of-the-box + A2A servers | **Google ADK** | `mcptoolset`, `adka2a` en el repo |
| Máximo control OSS sin vendor cloud | **Eino** o ADK self-host | Ambos OSS; Google ADK tienta más al stack GCP |
| Migrar GratiaMesh “tal cual” | **Seguir Eino** | Coste de reescritura XL; riesgo alto en chat SSE / tools / RAG |

### Estimación si se evaluara migración (dimensiones del repo, sin tiempo)

| Opción | Complejidad | ~LOC | Riesgo | Superficie | Verificación |
|--------|-------------|------|--------|------------|--------------|
| Profundizar Eino ADK/compose (sin Google) | L | ~500–1.5k | medio | `agentrun/`, `agents/`, tests SSE | smoke leaf/router + E2E chat |
| Sustituir Eino por Google ADK Go | XL | ~2–5k+ | alto | agentrun + llmgateway + memory + tools | rewrite adapters + parity chat/RAG |
| Dual runtime (flag Eino \| Google) | XL | ~1k+ flags | alto | doble path | audit anti-dual (ponytail) desaconseja |

---

## 7. Solapes conceptuales (mapa mental)

```mermaid
flowchart TB
  subgraph shared [Capacidades compartidas]
    ReAct[ReAct / tool calling]
    Multi[Multi-agent]
    Stream[Streaming events]
    HITL[HITL interrupt/resume]
    Graph[Graph / workflow]
  end

  subgraph eino [Eino]
    Comp[Components: ChatModel Retriever Tool]
    Compose[compose Graph/Chain/Workflow]
    EADK[eino/adk ChatModelAgent]
  end

  subgraph gadk [Google ADK]
    Sess[Session + Memory + Artifact]
    WF[Workflow Runtime 2.0]
    MCP[MCP + A2A + CLI + GCP deploy]
  end

  Comp --> ReAct
  EADK --> ReAct
  EADK --> Multi
  Compose --> Graph
  WF --> Graph
  Sess --> HITL
  EADK --> HITL
  EADK --> Stream
  WF --> Stream
  MCP --> Multi
```

---

## 8. Recomendaciones para GratiaMesh

1. **Documentar el naming** en onboarding: “ADK” en STATUS/EINO_RESEARCH = **Eino ADK**, no Google ADK.
2. **Mantener Eino v0.8.13+** como capa de contratos; planificar bump a 0.9.x cuando haya smoke de agents.
3. **No introducir `google.golang.org/adk/v2`** sin ADR que justifique valor frente a Bifrost + SupervisorGraph + jobs PG (riesgo alto, superficie grande).
4. Si se necesita más orquestación declarativa: reabrir el camino **Eino ADK / compose** (ya investigado) en lugar de un segundo framework.
5. Tomar de Google ADK **ideas** (Session/Event model, MCP toolset nativo, eval CLI), no necesariamente el runtime: mapear a features propias (sessions DB, MCP servers ya en producto, harness `precision@k`).

---

## 9. Fuentes

- Eino overview: https://www.cloudwego.io/docs/eino/overview/
- Eino ADK: https://www.cloudwego.io/docs/eino/core_modules/eino_adk/
- Google ADK: https://adk.dev/ · ADK 2.0: https://adk.dev/2.0/
- ADK Go: https://github.com/google/adk-go · `AGENTS.md` (layout, runner, MCP, sessions)
- Interno: [`docs/EINO_RESEARCH_AND_PLAN.md`](EINO_RESEARCH_AND_PLAN.md), [`docs/RUST_EVALUATION.md`](RUST_EVALUATION.md), [`STATUS.md`](../STATUS.md), `gratia-backend/go.mod`

---

## 10. Changelog del informe

| Fecha | Cambio |
|-------|--------|
| 2026-07-24 | Primera versión: comparación Eino vs Google ADK + snapshot GratiaMesh (SupervisorGraph, sin `eino/adk` en árbol). |
