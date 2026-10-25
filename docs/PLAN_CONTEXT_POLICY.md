# Plan: Context policy (compactación de contexto)

> **Estado:** MVP cerrado (ago 2026) — F0–F3 en runtime · pendientes en §12  
> **Problema:** el contexto que ve el modelo (historial + resultados de tools + RAG + schemas de tools) crece sin una política explícita; hoy hay límites incompletos o incorrectos.  
> **Principio:** la compactación es **infraestructura de runtime** (como memoria, FinOps y RAG inject), no una tool de negocio que el modelo “decida” llamar.  
> **Referencias:** [`EINO_VS_GOOGLE_ADK.md`](EINO_VS_GOOGLE_ADK.md) (middleware ADK) · investigación Tool RAG [`TODO_INVESTIGATIONS/14_tool-rag-dynamic-retrieval.md`](private/docs/TODO_INVESTIGATIONS/14_tool-rag-dynamic-retrieval.md) · [`PLATFORM_ASSISTANT.md`](PLATFORM_ASSISTANT.md) · [`MARKDOWN_MEMORY_EVALUATION.md`](MARKDOWN_MEMORY_EVALUATION.md) · `internal/agents/memory/` · `internal/agentrun/tools.go` · `handlers/tool_driven_client_messages.go`

### Estado de implementación

| Fase | Estado | Notas |
|------|--------|-------|
| **F0** ventana últimos N + `ChatMemoryLimit` | ✅ | `ListChatMessagesForModel` · supervisor usa ficha |
| **F1** `context_policy` trim/prune/summary/RAG | ✅ | `internal/agents/contextpolicy` · mig `00054` · defaults en runtime |
| **F2** Tool RAG keyword/core | ✅ | `tool_retrieval` off\|core_only\|semantic (score léxico V1) |
| **F3** `gm_compact_session` | ✅ | `sessions.compact` · admin + confirm |

---

## 1. Objetivo

Dar a cada agente una **política de contexto** clara y observable: qué entra al prompt en cada turn, qué se recorta, qué se resume y (más adelante) qué tools se exponen.

**No es el objetivo** de este plan:

- Sustituir knowledge/RAG por “memoria Markdown” (ver evaluación No-Go en `MARKDOWN_MEMORY_EVALUATION.md`).
- Hacer que el copiloto admin (`gratia-assistant`) dependa de una tool `gm_compact_*` para no reventar la ventana.
- FinOps / quotas de tokens (ya viven en `run_budget` / `token_quota`; aquí se **reduce** el prompt, no se cobra).

---

## 2. Por qué importa (funcional)

Desde el punto de vista del **usuario / operador**:

| Síntoma | Qué percibe | Causa técnica hoy |
|---------|-------------|-------------------|
| El agente “olvida” lo reciente | Tras muchos turns, responde como si solo existiera el inicio del hilo | `ListChatMessages` carga los **N más antiguos** (`ORDER BY ord ASC LIMIT N`), no los recientes |
| El límite del agente no se nota | Cambiar `chat_memory_limit` en ficha no cambia el supervisor | `SupervisorGraph.Invoke` hardcodea `20` |
| Hilos con sandbox / MCP se degradan | Tras varias tools, alucinaciones o cortes por context length | Resultados de tool enteros en el ReAct (hasta `max_tool_rounds`) |
| Assistant “confundido” entre tools | Llama mal `gm_*` o ignora tools útiles | ~86 schemas en el prompt vía grupos platform (Tool RAG no existe) |
| RAG “context too long” | Fallos o respuestas pobres con colecciones densas | Pre-inject TopK=10 **sin** techo de chars/tokens |

Desde el punto de vista del **producto** (plataforma de contexto gobernado): gobernar *qué* contexto entra es tan parte del producto como gobernar knowledge y tools.

---

## 3. Cuatro técnicas — capas distintas

No son una sola feature ni una sola tool. Cada una ataca un **presupuesto** diferente del prompt.

```
┌─────────────────────────────────────────────────────────────┐
│  Prompt del modelo (por turn / por round ReAct)             │
│                                                             │
│  [system + agent prompt]                                    │
│  [tool definitions / schemas]     ← F2 Tool RAG             │
│  [RAG / retrieved chunks]         ← F1 selective budget     │
│  [historial user/assistant]       ← F0 ventana + F1 summary │
│  [tool_calls + tool results]      ← F1 pruning / trim       │
└─────────────────────────────────────────────────────────────┘
```

| Técnica (industria) | Pregunta funcional | Fase GM |
|---------------------|--------------------|---------|
| **Summarization / sliding window** | “¿Qué turns del hilo debe recordar el modelo?” | F0 (ventana correcta) + F1 (resumen de lo descartado) |
| **State trimming / message pruning** | “¿Hace falta el dump completo de la tool de hace 3 rounds?” | F1 |
| **Selective retrieval** | “¿Cuánto contexto RAG cabe sin ahogar la pregunta?” | F1 (presupuesto); retrieval ya existe (`rag_mode`, `search_knowledge`) |
| **Tool definition compression** | “¿Cuáles de las 80 tools son pertinentes a *esta* pregunta?” | F2 (Tool RAG / progressive disclosure) |

**Tool explícita de compactar (F3):** solo escape hatch humano/ops (“resume este hilo ahora”). Nunca el mecanismo primario.

### Decisión: ¿tool del modelo o runtime interno?

| Enfoque | Pros | Contras | Veredicto |
|---------|------|---------|-----------|
| Tool que el modelo llama (`compact_context`) | Control explícito; visible en traces | El modelo compacta tarde o nunca; gasta un turn; puede borrar hechos sin política | **No como primario** |
| Middleware / policy en `agentrun` | Determinista; umbral; auditable; paridad ADK | Menos “agentic” en apariencia | **Sí — F0/F1/F2** |
| Tool opcional sobre la misma policy | Admin pide compactar sin redeploy | Duplica superficie si se hace primero | **F3 opcional** |

---

## 4. Hoy vs objetivo

| Capacidad | Hoy | Objetivo |
|-----------|-----|----------|
| Ventana de historial | Count limit; Postgres = **más antiguos**; supervisor ignora ficha | Últimos N mensajes; respeta `chat_memory_limit` |
| Persistencia | Append completo; UI puede listar todo | Persistencia intacta; la policy solo afecta **lo que ve el modelo** |
| Compactación cliente tool-driven | `compactMessagesForToolDrivenClient` (1 user turn) | Se mantiene; playground/sesión usan policy de agente |
| Truncado de tool results | Ad-hoc (logs, algunos `gm_*`); no policy de ReAct | Caps + prune de resultados viejos entre rounds |
| Resumen LLM del hilo | No | Opt-in por umbral (`summarize_when_…`) |
| Techo RAG inject | TopK fijo; sin char budget | `max_rag_chars` (o tokens estimados) |
| Tools en prompt | Todas las effective tools | Core fijo + top-k semántico (F2) |
| Tool `compact_session` | No | Opcional F3 |

---

## 5. Modelo mental funcional (por fase)

### Fase 0 — “El agente recuerda lo reciente”

**Para quién:** cualquier chat multi-turn (playground, API agent, assistant).

**Qué cambia en la experiencia:**

1. Configuras `chat_memory_limit = 20` en el agente.
2. La sesión tiene 50 mensajes en DB (la UI sigue mostrando el hilo completo si el API de listado lo permite).
3. En el **siguiente** turn, el modelo solo recibe los **20 mensajes más recientes** (más system / RAG / tools según el resto de la pipeline).
4. Si subes el límite a 40, el modelo ve más pasado reciente — sin redeploy.

**Qué no hace F0:** no resume, no borra filas de `chat_messages`, no toca schemas de tools.

**Por qué va primero:** sin ventana correcta, summarization y pruning se apoyan en basura (resumirías lo viejo y tirarías lo nuevo).

**Tareas técnicas (detalle §7):**

- Query “últimos N” + reverse orden cronológico para el modelo.
- `SupervisorGraph` / leaf usan `agent.ChatMemoryLimit` (no hardcode).
- Tests: sesión con 5 msgs, limit 2 → modelo ve msgs 4–5, no 1–2.
- Corregir docs que afirman “sliding window ✅” (`PARITY_REPORT`, etc.) cuando se cierre.

**Estimación:** `M` / ~100–200 LOC / riesgo medio / `queries/chat_messages.sql`, `agents/memory`, `agents/supervisor.go`, `agentrun` / verificación: unit + smoke playground.

---

### Fase 1 — “El runtime compacta sin que el modelo lo pida”

**Para quién:** agentes con tools ruidosas (MCP, sandbox logs, platform lists) y hilos largos.

**Qué cambia en la experiencia:**

El admin define (ficha agente / JSON) una **context policy**, por ejemplo:

```json
{
  "max_tool_result_chars": 4000,
  "prune_tool_results_after_rounds": 2,
  "summarize_when_messages_gt": 40,
  "keep_recent_messages": 12,
  "max_rag_chars": 12000
}
```

**Comportamiento observable en un run:**

| Momento | Qué hace el runtime | Qué ve el modelo |
|---------|---------------------|------------------|
| Antes del LLM (historial) | Aplica ventana F0; si `len(history) > summarize_when…`, genera **un** resumen de lo antiguo | `system`/`assistant` “Session summary: …” + últimos `keep_recent_messages` turns literales |
| Tras cada tool result | Si el body > `max_tool_result_chars`, trunca con marcador (`…[truncated N chars]`) | Resultado usable, no dump de 50 KB |
| Entre rounds ReAct | Resultados de tools de rounds anteriores a `prune_tool_results_after_rounds` → stub (`[pruned: gm_sandbox_logs]`) | Menos tokens; el hecho “ya se llamó X” puede quedar en el summary del round si se desea |
| RAG pre-inject (`rag_mode=always/auto`) | Concatena chunks hasta `max_rag_chars`; corta el resto | Menos “context too long”; retrieval tool sigue disponible para más detalle |

**Funcional — summarization:**

- Trigger: umbral de mensajes **cargados para el modelo** (o estimación de tokens `runes/4`, reutilizar `guardrails.EstimateInputTokens`).
- Una llamada LLM (mismo modelo del agente o LLM “lite” configurable más adelante) con prompt fijo: hechos, decisiones, IDs/nombres citados, pendientes; sin reescribir la voz del usuario.
- El resumen **no sustituye** la DB: es solo input del turn (opcional: persistir como mensaje `role=system` marcado `kind=session_summary` para debug — decisión de implementación).
- Si la summarization falla: fallback a ventana dura (F0) sin tumbar el chat.

**Funcional — pruning de tools:**

- No es “el modelo llama compact”; es post-procesado del `[]*schema.Message` del loop.
- Stubs deben ser estables y cortos para no romper tool-calling (pares assistant/tool coherentes).
- Telemetría: contador `context_policy_truncated_tool_results`, `context_policy_summaries`.

**Qué no hace F1:** no reduce el número de **definiciones** de tools en el prompt (eso es F2).

**Estimación:** `L` / ~300–500 LOC / riesgo medio / `agentrun`, `agents`, migración/columna JSON, UI ficha agente / verificación: unit policy + integración leaf con tool result grande.

---

### Fase 2 — “Solo las tools relevantes entran en el prompt”

**Para quién:** `gratia-assistant`, agentes con muchos MCP, tool groups grandes.

**Qué cambia en la experiencia:**

1. El agente sigue teniendo bound 80 tools (permiso / catálogo efectivo).
2. En **cada** user turn, el runtime elige un subconjunto para `WithTools`:
   - **Core fijo** (5–8): p. ej. planning, `gm_list_platform_actions`, health, o las marcadas `core: true`.
   - **Top-k semántico** (3–5) según el texto del user turn (embeddings de `name+description(+schema)`).
3. Opcional progressive disclosure: tool `discover_tools` / `gm_discover_tools` para que el modelo pida más del catálogo permitido.

**Funcional — no confundir con F1:**

| | F1 pruning | F2 Tool RAG |
|--|------------|-------------|
| Recorta | Contenido de mensajes / results | **Schemas** enviados a `WithTools` |
| Momento | Durante el hilo / ReAct | Al montar el toolset del turn |
| Sintoma si falta | Context length / ruido en history | Tool confusion / tokens en system |

**Detonante de prioridad:** ya real en assistant (~86 `gm_*`); NN 14 lo situaba post-sandbox >20 tools.

**Dependencias:** embeddings (Bifrost/LLM embed ya usado en knowledge); tabla o índice `tool_embeddings`; admin gate MCP `allowed_tools` ya existe (prereq de catálogo).

**Estimación:** `L–XL` / ~500–1k LOC / medio-alto / `agentrun/tools.go`, migración embeddings, jobs reembed / verificación: accuracy tool-call con catálogo grande + latencia p95 BuildToolset.

---

### Fase 3 — “El humano (o el modelo) puede forzar un compact”

**Para quién:** ops / playground / API; casos “limpia este hilo y sigue”.

**Qué cambia en la experiencia:**

- Acción UI o tool `compact_session` / `gm_compact_session` que **invoca la misma policy de F1** (summarize + keep recent).
- Respuesta: resumen aplicado + confirmación de cuántos turns quedaron literales.
- Escritura: si se persiste summary en sesión, queda auditado; no borra historial UI salvo flag explícito `purge_model_window_only` vs `archive_messages` (este último **fuera** de V1 salvo requisito claro).

**Por qué al final:** sin F1 no hay nada reutilizable; si se implementa solo la tool, se reintroduce el antipatrón “el modelo debe acordarse de compactar”.

**Estimación:** `S` / ~50–150 LOC / bajo / platform tool + botón playground opcional.

---

## 6. Decisiones de diseño

| # | Decisión | Elección |
|---|----------|----------|
| D1 | Compactación primaria | Runtime / `context_policy`, no tool |
| D2 | Persistencia vs vista modelo | Policy afecta solo el prompt del run; DB conserva historial |
| D3 | Ventana | Últimos N por `ord` (F0); N = `chat_memory_limit` |
| D4 | Dónde vive la config F1 | `agents.context_policy JSONB` (nullable = defaults seguros) **o** anidar en `orchestration_config` — preferencia: columna dedicada para UI/API claros |
| D5 | Summarization model | V1: mismo LLM del agente; V1.1 opcional `summary_llm_id` / AI-Lite |
| D6 | Estimación de tokens | `EstimateInputTokens` (runes/4) suficiente para umbrales; no depender de tokenizer por provider en V1 |
| D7 | Tool RAG core set | Configurable por agente (`context_policy.tool_core` / tags `core`); default sensato para platform assistant en seed |
| D8 | Relación con `compactMessagesForToolDrivenClient` | Se mantiene para clientes OpenAI tool-declaring; no sustituye F0/F1 en path sesión |
| D9 | Relación con FinOps | Context policy reduce input; quotas siguen bloqueando runs — no mezclar responsabilidades |
| D10 | Borrado de mensajes | Fuera de alcance V1 (retention/jobs ya existen aparte) |

### Defaults sugeridos (V1 F1)

| Clave | Default | Notas |
|-------|---------|-------|
| `max_tool_result_chars` | `4000` | Alineado con usabilidad; sandbox ya trunca en algunos paths |
| `prune_tool_results_after_rounds` | `2` | `0` = no prune entre rounds |
| `summarize_when_messages_gt` | `0` (off) | Opt-in; activar en assistant con valor p.ej. `40` |
| `keep_recent_messages` | `12` | Solo si summarization on |
| `max_rag_chars` | `0` (off) | Opt-in; p.ej. `12000` cuando haya dolores de context length |
| Tool RAG | off hasta F2 | F1 no cambia BuildToolset |

---

## 7. Tareas por fase

### F0 — Ventana correcta

- [x] **T0.1** Query sqlc `ListChatMessagesForModel` (últimos N cronológicos); `ListChatMessages` sigue ASC+offset para UI.
- [x] **T0.2** `PostgresMessageStore.GetMessages` usa la query “for model”.
- [x] **T0.3** Supervisor + leaf: `agent.ChatMemoryLimit` (default 20).
- [ ] **T0.4** Tests integración supervisor; actualizar `PARITY_REPORT` (sliding window).
- [x] **T0.5** Smoke DEV: playground / assistant cita turns recientes.

### F1 — Context policy interna

- [x] **T1.1** Migración `00054` `context_policy JSONB` + API agents create/update + `platformassist` catalog.
- [x] **T1.2** Paquete `internal/agents/contextpolicy`: parse, defaults, `ApplyHistory` (extractivo), `TruncateToolResult`, `PruneOldToolResults`.
- [x] **T1.3** Enganche en `SupervisorGraph.Invoke` (pre-LLM) y post-tool en `supervisor_leaf`.
- [x] **T1.4** Presupuesto RAG (`max_rag_chars`) en pre-inject.
- [ ] **T1.5** Métricas Prometheus + log estructurado (`context_policy_*`).
- [ ] **T1.6** UI v2 ficha agente: sección “Context policy”; i18n EN/ES.
- [x] **T1.7** Tests unitarios `contextpolicy` + store window; falta integración tool result > cap con Postgres.
- [ ] **T1.8** Summarization **LLM** (hoy extractivo determinista); opcional `summary_llm_id` / AI-Lite.
- [ ] **T1.9** `gm_create/update_agent` acepta `context_policy` (hoy solo API REST + seed/catalog).

### F2 — Tool RAG

- [ ] **T2.1** Tabla `tool_embeddings` + job reembed al cambiar description/schema.
- [x] **T2.2** `BuildToolset(..., userQuery)` → core ∪ top-k; `tool_retrieval: off|core_only|semantic`.
- [x] **T2.3** `discover_tools` / `gm_discover_tools` para ampliar mid-run (inject schemas en el mismo ReAct).
- [x] **T2.4** Defaults seed/catalog `gratia-assistant` (`tool_core` + `semantic`, top-k 8).
- [ ] **T2.5** Eval harness: accuracy tool-call con catálogo ≥50 tools.

### F3 — Escape hatch

- [x] **T3.1** `gm_compact_session` → `sessions.compact` (admin + `confirm=true`).
- [ ] **T3.2** Botón playground “Compact context”.
- [x] **T3.3** Doc `PLATFORM_ASSISTANT` · `OPERATIONS` §4.2 · `TODO_DONE`.

---

## 8. Fuera de alcance (este plan)

- Quotas FinOps / pause-for-approval (roadmap #1 / `PLAN_FINOPS_*`).
- OWL / memory graph como sustituto de historial.
- Compaction job async de `messages_after` en Responses API (mencionado como futuro en `PLAN_RESPONSES_API.md`) — puede reutilizar F1 más adelante.
- Borrado GDPR de hilos / retention UI.
- Tokenizer exacto por provider.

---

## 9. Orden de entrega y criterios de hecho

| Fase | DoD funcional | Verificación |
|------|---------------|--------------|
| **F0** | Hilo largo: el modelo usa información de los turns **recientes**; cambiar `chat_memory_limit` se nota en supervisor | Tests + playground |
| **F1** | Tool result de 100 KB llega al modelo ≤ cap; con summarization on, turns antiguos colapsan a un summary + recent | Unit + métricas |
| **F2** | Assistant con 80+ tools bound: el prompt de tools del turn tiene core+k, no 80 schemas | Diff de tool count en log + eval |
| **F3** | Ops puede forzar compact sin redeploy; mismo resultado que umbral F1 | Tool/API smoke |

**Orden obligatorio:** F0 → F1 → (F2 en paralelo solo si el dolor de tool explosion supera al de historial) → F3.

---

## 10. Relación con roadmap / docs

| Doc | Relación |
|-----|----------|
| NN 14 Tool RAG | = **F2** de este plan; no mezclar con summarization |
| `PLATFORM_ASSISTANT` | Beneficiario principal de F1+F2; F3 opcional `gm_compact_session` |
| `EINO_VS_GOOGLE_ADK` | Gap “token reduction / summarization” → F1 |
| `PARITY_REPORT` sliding window | Corregir con F0 |
| Doom-loop / `max_tool_rounds` | Complementario: F1 reduce ruido; no sustituye anti-loop |

---

## 11. Resumen ejecutivo

1. **Relevante:** sí — contexto no gobernado degrada assistant, MCP y RAG.  
2. **Necesario como tool del modelo:** no.  
3. **Necesario como policy interna:** sí, empezando por **arreglar la ventana (F0)**.  
4. **Fases funcionales:** recordar lo reciente → compactar en runtime → elegir tools → (opcional) botón/tool humano.

---

## 12. Pendiente (post-MVP)

| Ítem | Estado | Notas |
|------|--------|-------|
| UI v2 `context_policy` en ficha agente (T1.6) | ✅ | campos clave + i18n en `/admin/build/agents` |
| Métricas `context_policy_*` (T1.5) | ✅ | `GET /metrics` · truncations, prunes, summaries, tools_in_prompt |
| Tool RAG **embeddings** ANN (T2.1) | ✅ | mig `00059` · lazy embed · fallback léxico |
| Eval tool selection ≥50 tools (T2.5) | ✅ | `contextpolicy/eval_test.go` |
| Summarization LLM vs extractivo (T1.8) | ✅ | `summarize_mode`: extractive\|llm |
| `gm_create/update_agent` + `context_policy` (T1.9) | ✅ | platform `manage_agents.go` |
| Botón playground compact (T3.2) | ✅ | `POST …/playground/sessions/{id}/compact` |
| E2E Playwright sesión larga + tool dumps | ⏳ | opcional; smoke manual playground |
| `discover_tools` mid-run (T2.3) | ✅ | `gm_discover_tools` en catalog + **inject mid-run** (`SupervisorGraph.applyDiscoverExpand`) |
| Unknown-tool call recovery (2026-09-10) | ✅ | tool call fuera del set activo → inject desde catálogo y re-run; si no existe en catálogo, nudge con lista de tools disponibles (ya no devuelve prose en silencio) |
| Embedding model para Tool RAG (2026-09-10) | ✅ | `embedding.ResolveForToolRAG`: prefiere un LLM embeddings habilitado (mismo que knowledge); evita el 400 permanente del default cuando el provider no está configurado en Bifrost |
| Stop-words ES/EN en ranking léxico (2026-09-10) | ✅ | `contextpolicy.tokenize` filtra filler tokens ("para", "mis", "esa", …) que inflaban scores de tools no relacionadas |

**No bloqueante hoy:** el assistant ya arranca con policy semantic + core; la compactación runtime aplica sin tool del modelo.
