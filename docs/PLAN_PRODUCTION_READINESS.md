# Plan: Producción readiness — gap analysis “9 reglas de ingeniería IA”

> **Estado:** gap analysis actualizado 2026-10-11 · **G-1/R3 cerrado** · **G-2/R4+R9 run-detail implementado** · quedan G-3/G-4/G-5 · **Fuente:** artículo de Divy Yadav — *“9 reglas de ingeniería de IA”* (demos impresionantes ≠ sistemas robustos en producción; las fallas vienen de la infraestructura, no del modelo).
> **Tesis aplicada a GratiaMesh:** producto = **plataforma de contexto gobernado** (madurez L1→L2); las 9 reglas no son requisito nuevo, sino criterio de auditoría de lo ya construido.
> **Veredicto global:** cobertura mayoritaria ya implementada; G-1 (kill-switch/breaker) y G-2 (run-detail + telemetría local por defecto) cerrados. Los gaps accionables restantes son proyección de costo (G-3), validación formal de tool calls (G-4) y continuous eval/ingest (G-5).
> **Referencias:** [`PLAN_AGENT_EVALUATION.md`](PLAN_AGENT_EVALUATION.md) · [`PLAN_CONTEXT_POLICY.md`](PLAN_CONTEXT_POLICY.md) · [`PLAN_ALERTS.md`](PLAN_ALERTS.md) · [`PLAN_INTERNAL_AUTOSCALER.md`](PLAN_INTERNAL_AUTOSCALER.md) · [`PLAN_AGENT_VERSIONING.md`](PLAN_AGENT_VERSIONING.md) · [`PLAN_PROMPT_AUTO_IMPROVE.md`](PLAN_PROMPT_AUTO_IMPROVE.md) · [`PLAN_RETRIEVAL_TESTING_TOOL.md`](PLAN_RETRIEVAL_TESTING_TOOL.md) · [`PLAN_PROMETHEUS_GRAFANA.md`](PLAN_PROMETHEUS_GRAFANA.md) · [`PLATFORM_ASSISTANT.md`](PLATFORM_ASSISTANT.md)

---

## 1. Objetivo

Convalidar cada una de las 9 reglas del artículo contra **lo implementado de verdad** en `gratia-backend/` (código + migraciones, no solo docs), identificar **qué falta** y priorizar el cierre de gaps en lenguaje de `AGENTS.md` §14 (Complejidad / ~LOC / riesgo / superficie / verificación).

**Qué NO es este plan:** re-evaluar lo ya cerrado (cada regla con referencias a su plan propio) ni inventar features fuera de la tesis del artículo.

---

## 2. Matriz resumen (9 reglas)

| # | Regla (artículo) | Veredicto | Estado concreto en GratiaMesh |
|----|------------------|-----------|-------------------------------|
| R1 | Eval primero, funcionalidad después | 🟢 Implementado | Eval Suite MVP cerrado (datasets versionados, judges, compare, soft/hard gate) |
| R2 | Contexto como presupuesto | 🟢 Implementado | Context policy F0–F3 cerrado (`internal/agents/contextpolicy`) |
| R3 | Límites de autonomía antes de producción | 🟢 Implementado (G-1) | Guardrails FinOps + doom-loop + DLQ + kill-switch global y circuit breaker Bifrost (`00096`) |
| R4 | Logging para debug a ciegas 2 a.m. | 🟢 Implementado (G-2) | Run-detail nativo `/admin/operate/runs` con tools, knowledge hits y error class; traza interna persistida por defecto · export OTel de payloads sigue opt-in por privacidad |
| R5 | Escalera prompt → RAG → fine-tune | 🟢 Implementado | Prompt auto-improve + RAG hybrid + harness `precision@k` · sin fine-tune por diseño |
| R6 | Cerebro separado de manos | 🟡 Parcial | Harness determinista ✅ · **sin contrato explícito ni validación formal de la tool call** |
| R7 | Versionar prompts como código | 🟢 Implementado | `agent_versions` (mig `00095`) + hard gate + sello `target_agent_version` |
| R8 | Costo por función antes de programarla | 🟡 Parcial | usage_log top-class ✅ · **sin proyección pre-build · `USDPerToken` hardcodeado** |
| R9 | Investigar fallos como detective | 🟢 Implementado (G-2) | Listado y traza por ejecución propia; reúne steps/tools, knowledge hits y clasificación de error en un escritorio |

---

## 3. Detalle de gaps por regla

### R1 — Eval antes de funcionalidad 🟢

**Cubierto (no es gap):** datasets versionados (`input`/`expected`/`metadata`, import JSONL/CSV, caps 5k/10MB) · judges `exact_match`/`contains`/`similarity`/`llm_adherence`/`llm_custom` (`internal/eval/judges.go`, `judge_llm.go`) · compare vs `last_success` (`internal/eval/compare.go`) · schedule presets `1d|2d|3d|7d|14d|30d` (`internal/eval/soft_gate.go:12-48`) · soft gate advisory + hard gate opcional 409 (`internal/eval/hard_gate.go`) · harness RAG independiente `precision@k` (`internal/retrieval/eval_harness.go`).

**Gaps detallados:**

| Gap | Detalle | Prioridad |
|-----|---------|-----------|
| **Continuous eval / CI gate** | No hay muestreo de interacciones reales en producción alimentando evals; no hay gate en CI sobre una suite (Fase 4 del plan eval queda 📋) | Alta |
| **Import de trayectorias reales → casos de eval** | El artículo recomienda justo esto (“aprende de fallos reales”). `eval_runs` guarda snapshots, pero no existe ingest de producción → dataset | Media |
| **Alerta email A-EVAL** | `alert_firings` y notify por suite existen parcialmente dentro del MVP; la pieza S1 email quedó migrada a `PLAN_ALERTS` (post-MVP) | Baja |

---

### R2 — Contexto como presupuesto 🟢

**Cubierto (no es gap):** `agents.context_policy` JSONB (mig `00054`) con `max_tool_result_chars` (4000), `prune_tool_results_after_rounds` (2), `summarize_when_messages_gt`, `keep_recent_messages` (12), `max_rag_chars` (`internal/agents/contextpolicy/policy.go:22-33`) · ventana `ChatMemoryLimit` (default 20) + sumarización `extractive|llm` (`internal/agents/memory/postgres_store.go`, `supervisor.go:107-123`) · Tool RAG `off|core_only|semantic` (mig `00059`) + `gm_discover_tools` + recovery de tool desconocida mid-run (`internal/agentrun/tools.go:200-224`) · escape hatch `gm_compact_session`.

**Gap:** E2E opcional de sesión larga (documentado en `PLAN_CONTEXT_POLICY.md` §12, no bloqueante). **Sin gaps funcionales.**

---

### R3 — Límites de autonomía 🟡

**Cubierto:** `run_budget` JSONB (`MaxToolRounds` default **10**, `MaxLLMCalls`, `MaxTokensPerRun`, `SpendCapMessage`/`MaxRetriesMessage`) (`internal/guardrails/run_budget.go:11-46`) · `token_quota` por **user ∧ agent ∧ llm** con periodos `hour|day|week|month|rolling_days` → 403 `token_quota_exceeded` (mig `00031`; `internal/guardrails/evaluate.go:100-171`, `handlers/token_quota.go`) · **doom-loop detector** por fingerprint SHA-256 de args → `[gratia:doom_loop]` sintético sin ejecutar tool (`internal/agents/doom_loop.go`) · DLQ + reaper + SKIP LOCKED + `max_attempts` (`internal/jobs/dlq_middleware.go`, `runner.go:235-254`) · timeouts MCP 60 s + backoff exponencial 90 s (`tools/mcp.go`, `llmgateway/bifrost.go:84-90`).

**Gaps detallados:**

| Gap | Detalle | Prioridad |
|-----|---------|-----------|
| **🔴 Kill-switch global (máster off)** | El frenado es **por-run** (guardrails) y **por-job** (DLQ/cancel). No existe un «stop global» de ejecuciones de agentes ante incidente. El único kill-switch real es el del **autoscaler** (`app_settings.autoscaling_config.enabled/dry_run`; `internal/autoscaling/policy.go`, `worker_autoscale.go`), que no frena agentes. | **Alta** |
| **🔴 Circuit breaker en la llamada a Bifrost** | `BifrostClient.executeHTTP` usa **retry + backoff exponencial** (`cenkalti/backoff/v4`, `MaxElapsedTime=90s`) pero **no hay breaker/bulkhead**: ante 5xx repetidas de Bifrost se reintenta hasta 90 s sin cortar. Candidato: config en `llmgateway` + estado en `app_settings`. | **Alta** |
| ⬜ HITL pause FinOps (post-MVP) | `usage.quota.warning` ≥80 % → firing + email; el hard-kill al 100 % es 403 directo. El estado `awaiting_approval` + Approve/Abort está planificado en `PLAN_ALERTS` (2b) | Baja |

---

### R4 — Logging para debug a ciegas 🟡

**Cubierto:** tracer OTLP con prioridad **LangSmith → Langfuse → OTLP → stdout** (`internal/observability/tracer.go:24-58`) · spans `Agent:`, `Supervisor:`, `Sub-agent:`, `tool.<name>`, `retriever.hybrid` (con `retriever.docs`/`retriever.context_chars`), `bifrost.request` (`agentrun/modes.go`, `supervisor.go:175-228`, `llmgateway/bifrost.go:52-69`) · `RunTrace` con `KnowledgeHit{score, via}` (umbrales 0.50/0.35) y `ToolExecutionHit{args, result, backend}` (`internal/agents/runtrace.go:19-47,66-190`) · logging MCP `args_hash`+`latency_ms` (`tools/mcp.go:266-277`) · auditoría: `tool_invocations` (cap 81 KB args / 16 KB result) + `audit_events` (mig `00051`).

**Gaps detallados:**

| Gap | Detalle | Prioridad |
|-----|---------|-----------|
| ✅ Run traces internos por defecto (G-2) | Los steps/tools/knowledge/error se persisten en `agent_run_traces` con redacción y límites. Exportar spans con prompts/payloads a stdout u OTLP continúa opt-in. | Cerrado; datos locales del run disponibles sin colector externo |
| ✅ Run-detail nativo (G-2, 2026-10-11) | `/api/v1/agent-runs` + `/api/v1/agent-runs/{id}/trace` y `/admin/operate/runs`; trazas limitadas/redactadas y filtradas por propietario. Queda pendiente un probe manual con un run fallido real en una instancia operativa. | Cerrado con residual de smoke |
| 🟡 Captura limitada de argumentos/resultados | Run-detail guarda args/results redactados y truncados (2 KiB por campo); el probe de reproducción del fallo sigue requiriendo un flujo manual. | Media |

---

### R5 — Escalera prompt → RAG → fine-tune 🟢

**Cubierto:** **peldaño prompt** = auto-mejora (`KindPromptImprove`, ciclos 1–8, estrategias `clarify_tool_use`/`tighten_rag_cite`…, **no muta sin Accept humano**, hard gate) (`PLAN_PROMPT_AUTO_IMPROVE.md` ✅) · **peldaño RAG** = híbrido vectores + trigram + reranker Cohere con fusión RRF en CTE SQL (`internal/repository/vectorrepo/repo.go:29-77`) + **harness `precision@k`** para decidir si el RAG basta (`internal/retrieval/eval_harness.go`, `eval.go: PrecisionAtK/ContainsAnyGroundTruth`) · **fine-tune = fuera de alcance** por diseño (el usuario nunca toca embeddings).

**Gaps detallados:**

| Gap | Detalle | Prioridad |
|-----|---------|-----------|
| 🟡 **Señal automática «RAG es suficiente»** | El harness mide `precision@k` pero la decisión de saltar de peldaño (prompt → RAG → fine-tune) es manual. Falta un umbral consultable (p. ej. en `retrieval-test`) | Media |
| ⬜ **Retrieval testing tool (P1)** | `PLAN_RETRIEVAL_TESTING_TOOL.md` propone `POST /api/v1/knowledge/{id}/retrieval-test` (settings ad-hoc, `retrieval_test_records`, side-by-side A/B, métricas `gratia_retrieval_tests_*`) — **diseño completo, sin implementar** (sin markers de cierre). Es el complemento natural del harness | Media |

---

### R6 — Cerebro separado de manos 🟡

**Cubierto:** harness determinista `SupervisorGraph.Invoke` (loop ReAct local con presupuesto, RAG pre-inject, nudges empty-turn, recovery de tool desconocida vía Tool RAG mid-run) (`internal/agents/supervisor.go`, `agentrun/modes.go`) · `tool_choice="required"` forzado en supervisores con hijos (`agentrun/modes.go:208-211`) · binding de parámetros a tools con **eino-contrib/jsonschema** (`agentrun/bind.go:44-59`) · errores del modelo tratados como datos (`ErrUpstreamEmptyCompletion` → 200 + anti-loop; `agentrun/errors.go:29-60`) · reintentos/backoff en el harness.

**Gaps detallados:**

| Gap | Detalle | Prioridad |
|-----|---------|-----------|
| **🔴 Sin contrato formal brain/hands** | No hay una capa declarada «el modelo decide, el harness ejecuta/valida». La orquestación, validación y ejecución conviven en `supervisor.go`; cualquier regresión a los límites (R3) o a la auditoría (R4) depende de convenciones, no de un contrato | **Alta** |
| **🔴 Validación formal de la tool call del modelo** | El JSON schema se usa para **bind** de parámetros (construir el tool); la **validación en call-time es de facto**: el argumento se deserializa en el struct y si falla, el error se devuelve al modelo como datos (`supervisor_leaf.go:310-330`). El modelo puede emitir un JSON bien formado pero **semánticamente inválido** y se ejecuta/malviaja sin rechazo formal contra el schema | **Alta** |

---

### R7 — Versionar prompts como código 🟢

**Cubierto:** `agent_versions` (mig `00095`): snapshots inmutables `config_snapshot` (incluye `system_prompt`, `run_budget`, `context_policy`…), `source CHECK(publish|restore|create|prompt_improve)`, `draft_config` + `live_version_number`, restore 1-click; paquete `internal/agentversions/` con `SaveDraft/DiscardDraft/Publish/Restore/Snapshot/Diff(from,to) []FieldChange/LegacyUpdate` (+ errores sentinela) · **hard gate** sobre publish/accept: `HardGateAgainstRun` (409 salvo `force=true` auditado `HardGateOverride`; `internal/eval/promptimprove/accept.go`) · **sello `eval_runs.target_agent_version`**: la eval cita la versión del agente → comparar score entre versiones (`internal/eval/snapshot.go:23-27`, `queries/agent_versions.sql: ListAgentVersionEvals`) · E2E `agent-versions.spec.ts` 5/5.

**Gap:** 🟡 **no es revisión tipo Git/PR** — el versionado es en BD (correcto para runtime), pero `Diff` no tiene UI para revisar cambios de prompt antes de publicar (`PLAN_AGENT_VERSIONING.md` lo documenta como implementado; el flujo de review-visual de un `system_prompt` diff no existe). Baja prioridad.

---

### R8 — Costo por función antes de programarla 🟡

**Cubierto:** `usage_log` granular (`tokens_in/out`, `latency_ms`, `status_code`, source `raw|agent|eval`) (`internal/llmgateway/usage_parse.go:10-57`, `handlers/usage_log.go`) · proyecciones SQL `SumUsageTokensFor{User,Agent,LLM}Since`, `UsageStatsByLLM/User/ChatGlobal/ChatWindow`, `TopLLMsByUsageSince`, `UsageTokensByDaySince` (`queries/usage_log.sql`) · FinOps activo: `run_budget`/`token_quota`, `EstimateInputTokens` = ceil(runes/4) con reserva `Decision.Reserved` (`internal/guardrails/spec.go`, `estimate.go`, `handlers/token_quota.go`) · `total_cost_usd NUMERIC(12,6)` en `eval_runs`/`eval_run_results` (mig `00074`).

**Gaps detallados:**

| Gap | Detalle | Prioridad |
|-----|---------|-----------|
| **🔴 Sin proyección de costo por función pre-build** | No existe “¿cuánto costará este agente/tool por run?” en el **editor** (`/admin/build/agents/edit`). Hoy se estiman tokens de *input* en quota, pero no el cost/run proyectado en diseño (el artículo: “lo que en dev cuesta centavos, a escala arruina la viabilidad”) | **Alta** |
| 🟡 **Precios hardcodeados** | `const USDPerToken = 0.00001` en `internal/evalrunner/run.go` (usado en `run_case.go` para budgets `MaxCostUSD`). No es billing ni precio real por modelo; Bifrost billing UI pendiente | Media |
| ⬜ Spend anomaly alerting | F8 Grafana diferido (`PLAN_PROMETHEUS_GRAFANA.md`); alertas FinOps solo soft-warn ≥80 % | Baja |

---

### R9 — Investigar fallos como detective 🟢→🟡

**Cubierto (las 4 hipótesis del detective tienen herramienta):** *datos obsoletos* → vistas RO `v_usage_daily/v_jobs_status/v_knowledge_health/v_eval_runs_summary/v_audit_*` (mig `00082–00084`) + `rag_retrieval_*` · *tools que fallaron en silencio* → `ToolExecutionHit{Result,Backend}` + `tool_invocations` · *límites de reintentos* → `classifyError` (`transient_timeout|transient_connection|transient_rate_limit|transient_5xx|permanent_unsupported`) en DLQ (`internal/jobs/dlq_middleware.go:22-50`) + reaper · *evidencia antes de tocar prompt* → eval suite + compare + `gm_audit_search` (`PLATFORM_ASSISTANT.md`).

**Estado:** ✅ G-2 cerró el gap del escritorio único: `/admin/operate/runs` enlaza la ejecución con su traza y error class. No sustituye las vistas agregadas de Grafana/eval/jobs/usage.

---

## 4. Plan de acción priorizado (5 gaps accionables)

> Formato por ítem (`AGENTS.md` §14): Complejidad / ~LOC / riesgo / superficie / verificación.

**G-1 · Kill-switch global de ejecuciones + circuit breaker de Bifrost** — `M` / ~400–600 LOC / `medio` (toca runtime de agentes y gateway) / `internal/guardrails` + `internal/llmgateway` + `internal/appsettings` + handlers + UI Settings / `make test-race` + tests guardrails + smoke de corte manual.
- Kill-switch global: flag `app_settings.runtime_config.enabled` (patrón del autoscaler: `autoscaling_config.enabled/dry_run`); `SupervisorGraph.Invoke` y run async consultan el flag antes de iniciar; endpoint admin para activar/desactivar; UI ConfirmDialog (`gmConfirm`) en Settings.
- Circuit breaker: tri-state cerrado/abierto/media-open en `llmgateway` ante 5xx/timeouts de Bifrost (p. ej. `sony/gobreaker` o custom con ventana deslizante), umbral en `app_settings`, métrica Prometheus `gratiamesh_bifrost_breaker_*`, alerta opcional.

**G-2 · Agent run-detail nativo (escritorio del detective) — ✅ cerrado 2026-10-11** — Complejidad `M` / backend + Astro / riesgo medio.
- Persistencia `agent_run_traces`: hasta 50 tools, args/result truncados y redaccionados, knowledge hits y `error_class`; límite de almacenamiento conservador.
- API autenticada y filtrada por propietario: `GET /api/v1/agent-runs` + `GET /api/v1/agent-runs/{id}/trace`; UI `/admin/operate/runs` con paginación y modal de detalle.
- Las trazas nativas del run se guardan localmente por defecto. Exportar spans que pueden contener prompts/args/resultados a stdout u OTLP sigue opt-in para evitar exposición accidental en logs.
- Verificación: suites Go focalizadas pasan en serie; `npm run build` genera 53 páginas; Playwright `operate-runs.spec.ts` pasa con 1 worker. Smoke de un run fallido real no ejecutado.

**G-3 · Proyección de costo por función en el editor de agente** — `S–M` / ~200–300 LOC / `bajo` / `frontend agent-edit` + endpoint `POST /api/v1/agents/estimate-cost` (usa `EstimateInputTokens` + tabla de precios por modelo) / verificación: manual + E2E `agent-edit.spec.ts`.
- Tabla de precios por modelo en `app_settings` (sustituye `USDPerToken` como *default*, sin romper `evalrunner`).
- En el editor: estimador “cost/run esperado” al cambiar `run_budget`/`token_quota`/modelo.

**G-4 · Validación formal de tool calls del modelo** — `M` / ~200 LOC / `medio` (cambia el flujo de error del ReAct) / `agentrun/bind.go` + `supervisor_leaf.go` / verificación: unit tests de args inválidos + E2E tool-calling.
- Validar el JSON de la tool call contra el schema (eino-contrib/jsonschema ya disponible) **antes** de ejecutar; error → feedback estructurado al modelo + contador (alimenta doom-loop/`MaxToolRounds`) y log de auditoría.

**G-5 · Continuous eval + ingest de trayectorias reales** — `L` / ~500+ LOC / `alto` (toca eval + pipeline de producción; evita doble-escritura con `usage_log`) / `internal/eval` + `internal/jobs` + handler admin / verificación: unit + run de eval real con dataset importado desde trace.
- Muestreo de runs reales (flag por agente, p. ej. `sampling_rate` en suite) → dataset versionado `stage=import`.
- Gate CI opcional: suite marcada `ci_gate=true` falla el job al regresar por debajo de umbral.

**No hacer ahora:** alerts Slack/quiet-hours y HITL pause FinOps (`PLAN_ALERTS` 2b/3), F8 SpendAnomaly, retrieval testing tool (P1 plan propio), fase 5 autoscaler, import desde traces + continuous eval ya parcialmente cubiertos por G-5.

---

## 5. Lo que NO hay que reinventar (ya cerrado)

| Regla | Qué está cerrado y por qué no tocarlo |
|-------|----------------------------------------|
| R1 | Eval Suite completo (datasets/judges/compare/schedule/hard gate) — solo faltan los puentes de §4 G-5 |
| R2 | Context policy F0–F3 — no tocar sin caso real de regresión |
| R3 (base) | Guardrails FinOps + doom-loop + DLQ/reaper — los gaps G-1 **añaden** capa, no reescriben |
| R5 | Prompt auto-improve + harness `precision@k` — el fine-tune queda fuera por decisión de producto |
| R7 | `agent_versions` + hard gate + sello `target_agent_version` |
| R8 (base) | usage_log + proyecciones SQL + quotas — solo falta precio/proyección (G-3) |

---

## 6. Verificación de cierre del plan

- G-1: `make test-race` + test unitario de breaker (abre/cierra/media-open) + smoke: cortar Bifrost → runs fallan con error clasificado, no 90 s de backoff ciego.
- G-2: ✅ cerrado 2026-10-11 — tests Go owner/persistencia/redacción/clasificación; Astro build; Playwright `operate-runs.spec.ts` (1 worker). Smoke live de run fallido queda pendiente.
- G-3: E2E `agent-edit.spec.ts` (estimador visible) + manual: crear agente con run_budget alto y ver cost proyectado real por modelo.
- G-4: unit test: tool call con `{"q": 123}` → rechazo formal + feedback al modelo (sin ejecutar).
- G-5: run de eval con dataset importado desde trace real + suite `ci_gate` en CI local.
- Deploy: `cd deploy/k3s-dev && make dev` + healthcheck `curl -fsSk https://gratiamesh.local/health`.