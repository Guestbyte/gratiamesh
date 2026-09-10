# Informe Agent Reliability Score (ARS) — GratiaMesh

**Producto:** [GratiaMesh](https://gratiamesh.com) (`gratiamesh/` en este repositorio)  
**Fuente del marco:** [The agent reliability score: What your AI platform must guarantee before agents go live](https://platformengineering.org/blog/the-agent-reliability-score-what-your-ai-platform-must-guarantee-before-agents-go-live) (Platform Engineering; basado en el *ML Test Score* de Google).  
**Fecha del informe:** 29 abril 2026  
**Reevaluación:** 29 abril 2026 (último hito: presupuesto diario de tokens **`DailyTokenTotals` + límites en `app_settings`** **+** **rate limit** dedicado rutas cara de chat **`SOFIA_APP_CHAT_SURFACE_RATE_LIMIT`** **+** **pools duales upstream** chat vs trabajo embed/sync **…** tras **kill-switch**, RAG validado, **guardrails**, etc.).

---

## 1. Resumen ejecutivo

El **Agent Reliability Score** evalúa la preparación de la **capa de plataforma** para agentes de IA mediante **28 pruebas** en **cuatro dimensiones**, cada una con puntuación **0**, **0.5** (parcial) o **1** (implementación gobernada y monitorizada).

**Resultado para GratiaMesh (estado del código revisado):**

| Indicador | Valor |
|-----------|-------|
| **Score total** | **16.0 / 28** *(serie previa informada en repo: 15.0 · 14.5 · 12.0 · 11.5)* |
| **Nivel cualitativo (artículo)** | Dentro **Fundamentos de producción (15–21)**; el salto viene de **infra (19–20)** — coste/rudder y aislamiento de carga cara — sin cubrir canary/skew (**16–18**). |
| Mensaje principal | Hay **pasarela RAG** con políticas por base, **heurística anti–injection** en chunks, **mapa de dependencias** por turno (Logfire), **guardrails** de salida y **timeouts** upstream, **`enabled`** como **kill-switch** con **403** uniforme (`/raw` + knowledge chat) **y métrica Prometheus** por ruta de inferencia; **presupuestos diarios de tokens** opcionales (global/usuario/agente/modelo; `0` = sin límite), **métrica** de bloques **429**, **rate limit** adicional sobre superficie de chat y **semáforos upstream** separados (**chat** vs **embed/sync**). **Feedback** mínimo persistido y **ownership** plantillado. Siguen brechas: **test 2** (eval retrieval continua), **16–18** (canary/paridad/skew), **drift (26)**, **PII central (7)**, **tools** fuera de la ruta Knowledge. Subscription/plans (**19C**) fuera del alcance actual. |

La puntuación no mide la calidad del modelo, sino si la plataforma **garantiza** contratos sobre contexto, herramientas, configuración, incidentes y gobernanza — alineado con lo que describe el propio artículo.

Para la **escala**, la **lista de los 28 tests** y cómo **reproducir o comparar** una nueva evaluación, ver [`AGENT_RELIABILITY_SCORE_METODOLOGIA_GRATIAMESH.md`](./AGENT_RELIABILITY_SCORE_METODOLOGIA_GRATIAMESH.md).

---

## 2. Score por dimensión

| Dimensión | Tests | Score | Máximo |
|-----------|-------|-------|--------|
| 1 · Contexto e integridad de datos | 1–7 | **4.0** | 7 |
| 2 · Desarrollo del agente y arquitectura | 8–14 | **4.0** | 7 |
| 3 · Infraestructura y orquestación | 15–21 | **4.0** | 7 |
| 4 · Monitoreo y gobernanza | 22–28 | **4.0** | 7 |
| **Total** | 1–28 | **16.0** | **28** |

Un total **8–14** se interpreta, según el artículo, como fase **Desarrollo**; **15–21** como **Fundamentos de producción**. Con **16.0** el marcador cualitativo sigue en **Fundamentos**, ya con refuerzo claro en **coste/rudder y aislamiento de carga cara** (tests **19–20**).

---

## 3. Matriz de evidencia — 28 tests (GratiaMesh)

Interpretación corta por test y encaje con el código/documentación actual (`gratiamesh/`). Las puntuaciones son **deliberadamente conservadoras** donde el comportamiento depende del despliegue o no está codificado como contrato único.

| ID | Dimensión | Score | Lectura aplicada a GratiaMesh |
|----|-----------|-------|--------------------------------|
| 1 | Contexto | **1.0** | **Pasarela** `context_validation` + políticas por `knowledges` + API `context_rejections` + métrica rechazos. |
| 2 | Contexto | **0.0** | Sin **métrica de retrieval en producción** con alertas (golden set continuo). |
| 3 | Contexto | **0.5** | **Parcial:** TTL vía `indexed_at` + `context_max_age_hours`; bases antiguas pueden requerir reindex. |
| 4 | Contexto | **0.5** | API con Pydantic fuerte; **tubo completo** (tools + memorias heterogéneas) sin un solo esquema en todo borde no–Knowledge. |
| 5 | Contexto | **1.0** | Evento estructurado **`rag_context_dependency_map`** (Logfire: `knowledge_ids`, `document_ids`, `chunk_ids`, contadores) en chat RAG con knowledge. |
| 6 | Contexto | **0.5** | **Heurística** `context_poisoning` (patrones; no clasificador ni WAF). Rechazo `suspicious_rag_content`. |
| 7 | Contexto | **0.5** | Sin **pipeline central PII** pre–LLM. |
| 8 | Arquitectura | **0.5** | Sin versionado formal de schemas de **tools**. |
| 9 | Arquitectura | **1.0** | **`chat_guardrails`**: `clamp_max_output_tokens` (raw + knowledge chat) + **`SOFIA_APP_CHAT_*`** timeout en `AsyncOpenAI` + **`asyncio.wait_for`** en chat `/raw` no streaming. |
| 10 | Arquitectura | **0.0** | Frontera determinista plataforma/agente no formalizada. |
| 11 | Arquitectura | **0.5** | Sin catálogo de degradación por dependencia por tool. |
| 12 | Arquitectura | **0.5** | Estado multi-turn sin contrato cerrado tipo artículo. |
| 13 | Arquitectura | **1.0** | Auth/API keys bien acotadas al alcance actual. |
| 14 | Arquitectura | **0.5** | Replay forense completo aún manual/parcial. |
| 15 | Infra | **0.5** | Config mixta Git/BD. |
| 16 | Infra | **0.0** | Sin canary de config agente. |
| 17 | Infra | **0.5** | Rollback config completo aún limitado. |
| 18 | Infra | **0.0** | Sin skew eval–prod monitorizado. |
| 19 | Infra | **1.0** | **Presupuesto diario (UTC)** de tokens **`DailyTokenTotals`**: **`max_daily_tokens_*`** en **`app_settings`** (`0` = sin tope por ámbito), pre-check antes de llamar upstream **`/raw`** **y** **`POST …/knowledge/chat/completions`**, registro tras completion; **`gratiamesh_token_budget_blocks_total`**, **`gratiamesh_llm_completion_tokens_observed_total`**. (Planes/partners **`19C`** no implementados como producto aparte.) |
| 20 | Infra | **1.0** | **SlowAPI**: límite adicional **`SOFIA_APP_CHAT_SURFACE_RATE_LIMIT`** (default **45/min**) en completions **`/raw`** **y** knowledge chat; **`configure_upstream_pools(chat, embedding)`**: semáforo **inferencia cara** aparte del **pool de trabajo** (embed/sync/LiteLLM). |
| 21 | Infra | **1.0** | **`agents.enabled`** vía **`PATCH …/agents/{id}/enabled`**: inferencia rechazada con **403** en **`/raw`…/chat/completions** y **`POST …/knowledge/chat/completions`**; **`gratiamesh_agent_kill_switch_blocks_total{route}`** en Prometheus. |
| 22 | Gobernanza | **0.5** | Trazas opcionales; correlación completa “vió / hizo” variable por ruta. |
| 23 | Gobernanza | **0.5** | Tests en CI; sin eval e2e continua post–deploy. |
| 24 | Gobernanza | **0.5** | Alertas internas; SLI por tool no sistemático. |
| 25 | Gobernanza | **0.5** | **`POST /api/v1/knowledge/feedback`** + tabla `knowledge_chat_feedback` (thumbs mínimo; no CSAT/CRM). |
| 26 | Gobernanza | **0.0** | Sin drift programado. |
| 27 | Gobernanza | **1.0** | Auditoría y control de acceso razonables. |
| 28 | Gobernanza | **1.0** | Plantilla explícita [`docs/OWNER_AGENTS.md`](./OWNER_AGENTS.md) + enlace en README (completar nombres en despliegue). |

**Referencias rápidas en código (no exhaustivas):**

- **Contexto / poisoning / dependencias:** `backend/services/context_validation.py`, `backend/services/context_poisoning.py`, `backend/services/knowledge_rag.py`
- **Guardrails salida/tiempo:** `backend/services/chat_guardrails.py`, `backend/api/raw_chat.py`, `backend/services/langgraph_chat.py`, `backend/services/chat_tracing_openai.py`
- **Feedback outcome:** `backend/models/knowledge_feedback.py`, `backend/api/knowledge_routes.py` (`POST /feedback`)
- **Ownership:** [`docs/OWNER_AGENTS.md`](./OWNER_AGENTS.md)
- Métricas: `backend/core/sofia_metrics.py` (`gratiamesh_agent_kill_switch_blocks_total`, `gratiamesh_token_budget_blocks_total`, `gratiamesh_context_validation_rejections_total`, pools upstream…)
- Límites HTTP y coste: `backend/middlewares/rate_limit.py`, `backend/services/token_budget.py`, `backend/models/daily_token_totals.py`
- Concurrencia upstream: `backend/core/concurrency.py`

---

## 4. Interpretación según rangos del artículo

| Rango total | Etiqueta (artículo) | Lectura para GratiaMesh |
|-------------|---------------------|--------------------------|
| 0–7 | Experimentación | Prototipo sin contratos fuertes. |
| 8–14 | Desarrollo | Zona histórica del producto. |
| 15–21 | Fundamentos de producción | El total **15.0** entra en esta banda; siguen prioridades **2**, **16–18** y refuerzo **19–20**, **22**. |
| 22–28 | Madurez operativa | Largo plazo; el total **16.0** permanece dentro de **15–21** (Fundamentos). |

---

## 5. Prioridades recomendadas (actualizado)

1. **Test 2 · Medición de calidad de retrieval** — job con golden queries + alertas (complementa test 1 y 6).
2. **Test 16–17 · Canary / rollback** de configuración de agentes y prompts.
3. **Test 22** — correlación explícita traza ↔ contexto en **todas** las rutas productivas (`19–20` cubiertos; priorizar siguiente gap operativo mayor).

---

## 6. Validación reproducible tras cambios en el codebase

```bash
cd gratiamesh && make test-backend
```

---

## 7. Cierre

GratiaMesh combina **mesh operativo** con **contratos de contexto**, **guardrails de inferencia**, **rudder económico** (tokens diarios por ámbito, medido y bloqueante) y **respuesta rápida a incidentes sobre agentes** (kill-switch + métrica); siguen huecos (**retrieval** continuo eval, **canary**, **skew**, **plans** externos).

Documento relacionado para comparaciones futuras: **[`AGENT_RELIABILITY_SCORE_METODOLOGIA_GRATIAMESH.md`](./AGENT_RELIABILITY_SCORE_METODOLOGIA_GRATIAMESH.md)**.
