# Informe Comparativo: SofIA vs GratiaMesh

> **Tipo:** comparativa competitiva de funcionalidades y características, por grupo.
> **Fecha:** 2026-09-07 · **Estado de fuentes:** Platino (código + migraciones + docs de ambos lados; retirada Grafana #14 y alertas 100% el 2026-09-07).
> **Marco:** ambas plataformas son **competencia** hoy. Se compara la superficie funcional de SofIA (ecosistema multi-servicio: backend, proxy, connectors, bots, messenger, cosmos-core) contra GratiaMesh (monolito Go OSS), con el backlog de GratiaMesh tratado como **WIP** (`⬜`) en la tabla. **Sokai queda excluido de la comparativa** (decisión de producto: GratiaMesh no compite en automatización visual / browser).
> **Relacionados:** [`PARITY_REPORT.md`](PARITY_REPORT.md) · [`STATUS.md`](STATUS.md) · [`docs/private/TODO.md`](docs/private/TODO.md) · [`docs/PLAN_ALERTS.md`](PLAN_ALERTS.md) · [`docs/PLAN_PROMETHEUS_GRAFANA.md`](PLAN_PROMETHEUS_GRAFANA.md) · [`docs/INFORME_SOKAI_COSMOS_VS_GRATIAMESH.md`](INFORME_SOKAI_COSMOS_VS_GRATIAMESH.md)

---

## 1. Resumen ejecutivo

SofIA y GratiaMesh han dejado de ser "producto a sustituir vs sustituto" para convertirse en **dos candidatos competidores** sobre el mismo terreno (orquestación de agentes + RAG + gobernanza + gateway LLM). La comparativa se desglosa en 12 grupos funcionales (G1–G12) y 6 dimensiones no funcionales.

**Conclusión de línea:**

- **SofIA gana en amplitud de ecosistema y madurez de conectores**: bots de canal (Slack/Teams/Google Chat/WhatsApp), centralita, Messenger (traces), hooks WebSocket, scheduler con actions, deployments K8s gestionados vía API, memoria Graphiti/Neo4j, MCP multi-transporte (SSE/Streamable HTTP/WebSocket), import/export cifrado, y una capa Cosmos (runtime por usuario, Agent Vault, catálogo de software) que GratiaMesh **no tiene**. (Sokai queda fuera de la comparativa por decisión de producto.)
- **GratiaMesh gana en gobernanza y coste de operación**: FinOps (`token_quota`, `spend_cap`, pause-HITL en WIP), guardrails (`require_rag_citation`, `doom_loop_threshold`), RBAC granular (migración `00071`/`00080`), **alertas plataforma 100%** (MVP fases 0–2a + UI-O Operate Alerts + packs Knowledge/Security/Reliability + reglas configurables `alert_rules` mig `00085`, con SMTP + `alert_firings`), **stack Grafana #14 cerrado** (Prometheus + Grafana opt-in + 6 dashboards Official), autoscaler interno (worker/sandbox/api), eval de agentes (datasets/suites/runs + judges), DLQ con clasificación de errores, todo sobre **PostgreSQL único** (datos + vectores + cola) con despliegue de **8 pods / ~1.2 Gi RAM** en prod local y imágenes de **63 MB (api)** / **146 MB (worker)**.
- **Punto crítico para la tabla:** gran parte de lo que SofIA hace *hoy* (MCP, eval, RBAC, alertas, autoscaler, citación verificable, webhooks outbound, Tool RAG) ya está **implementado** en GratiaMesh; el resto (ACL por documento #6, pause-HITL #1, vault/bulletin prioridad media, chat end-user P3–P5, canales out-of-scope) permanece en el **backlog WIP / fuera de alcance** (`docs/private/TODO.md` roadmap #1–#14 + prioridad media Cosmos + § *Outside competitive scope*). Eso significa que la comparación "hoy vs hoy" sigue mostrando a SofIA líder en varios grupos, pero **no como ventaja estructural**: es deuda de roadmap de GratiaMesh o decisión de producto, no ausencia de diseño.

---

## 2. Metodología y leyenda

**Fuentes verificadas (2026-09-06):**

| Lado | Fuente |
|------|--------|
| SofIA | Código `backend/`, `proxy/`, `hooks/`, `scheduler/`, `messenger/`, `vector/`, `admin/`, `frontend-react/`, `cosmos-core/`; migraciones Alembic; wiki `wiki/`; `plans/` |
| GratiaMesh | Código `gratia-backend/` (migraciones Goose **00085**, routers, handlers), `STATUS.md`, `ARCHITECTURE.md`, `docs/DEPLOY.md`, `docs/OPERATIONS.md`, `docs/private/TODO.md` (backlog), `docs/PLAN_ALERTS.md` (**alertas 100%**), `docs/PLAN_PROMETHEUS_GRAFANA.md` (**#14 cerrado**), `PARITY_REPORT.md`, `INFORME_SOKAI_COSMOS_VS_GRATIAMESH.md` |

**Leyenda de estados (por plataforma):**

| Símbolo | Significado |
|---------|-------------|
| ✅ | Implementado y operativo (código + migraciones + UI si aplica) |
| 🟡 | Parcial / en curso / operativo pero con limitaciones conocidas |
| ⬜ | No implementado / WIP (en GratiaMesh: ítem en backlog privado = WIP, no "no planeado") |
| 📋 | Diferido / fuera de roadmap (ver TODO_DEFERRED) |

> **Nota de lectura:** en la columna **GratiaMesh**, `⬜` **no significa ausencia de producto**: indica que está en el backlog activo (`docs/private/TODO.md`) como WIP. El lector debe cruzar cada `⬜` con la sección §8 (roadmap) para saber si es "planeado" o "diferido".

---

## 3. Comparativa funcional por grupo

### G1 — Autenticación, usuarios y RBAC

| Funcionalidad | SofIA | GratiaMesh | Notas |
|---------------|-------|------------|-------|
| Login / sesión | ✅ Keycloak (OIDC, PKCE, roles realm) | ✅ Argon2id + JWT HS256 cookie `SameSite=Strict` | GM self-contained; SofIA externaliza IdP |
| Registro / logout / perfil | ✅ | ✅ (`/auth/register`, `/auth/logout`, `/auth/me`) | |
| Roles (admin / user / servicio) | ✅ Realm roles Keycloak + roles por tool/copilot | ✅ campo `role` binary + **RBAC granular** mig `00071` (`user_roles`, permisos) | GM P0 RBAC ya cerrado en migs `00071`+`00080` |
| Grupos de usuarios | ✅ (vía Keycloak) | ✅ `user_groups` mig `00080` (P1 RBAC) | GM recién cerrado |
| Permisos por endpoint (middleware) | ✅ `has_role` + routes settings | ✅ `RequirePerm` / `withPerm("settings.read")` en routers (mig `00071`+`00080`) | GM grano más fino |
| API keys por usuario | ✅ (`sl_*` vía proxy) | ✅ API key por usuario + regenerar | |
| OAuth2/OIDC federado (Google, etc.) | ✅ Keycloak | ⬜ **RBAC P3 (OIDC/Keycloak)** — WIP backlog | SofIA líder por madurez IdP |
| Gate UI por rol (admin vs user) | ✅ completo | 🟡 `/admin` gate por login; **RBAC nav filter** en WIP P0 | |
| Impersonación / SSO corporativo | ✅ Keycloak | ⬜ WIP | |

**Observación G1:** GratiaMesh acaba de cerrar la **brecha más crítica** (RBAC granular + grupos, migs `00071`/`00080`) y de registrar `withPerm` en los routers de settings. SofIA mantiene ventaja en **IdP corporativo** (Keycloak OIDC es producción real, con roles por ámbito y ACL por documento en RAG). El P3 (OIDC) de GrafiaMesh está en backlog WIP.

---

### G2 — Gestión de LLMs y gateway

| Funcionalidad | SofIA | GratiaMesh | Notas |
|---------------|-------|------------|-------|
| CRUD proveedores/modelos | ✅ vía proxy LiteLLM | ✅ vía Bifrost + reconciler declarativo | GM patrón GitOps (ReconcileBifrostJob cada 5 min) |
| Listar modelos | ✅ | ✅ `GET /v1/models` | |
| Keys por provider | ✅ | ✅ `/v1/providers/{p}/keys` | |
| **Reconciliación declarativa** | ❌ manual | ✅ controller-style (reconcile job) | GM superior |
| Fallback de modelos | ✅ (`fallbacks` en llm) | ✅ Bifrost multi-provider | |
| Embeddings | ✅ vía proxy (modelo embedding) | ✅ vía Bifrost (particionado por modelo en pgvector) | GM versionado por modelo |
| Usage por LLM | ✅ `usage_records` + `llm_price_history` | ✅ `usage_log` + `GET /llm/{id}/usage` + dashboard | |
| Precio/coste por modelo | ✅ `llm_price_history` + `apply-price` + `models-dev-price` | 🟡 Precio por modelo en UI v2 (WIP) | SofIA tiene gestión de precios admin dedicada |
| Prueba de conectividad | ✅ `test-connectivity-stream` (SSE) | ✅ `GET /v1/models` probe | |
| Regex de modelo / capacidad | ✅ params avanzados | ✅ `reasoning_effort` (mig `00053`), vision capability | |
| **AI-Lite / routing no-LLM** | ❌ | ⬜ WIP (#2 tools runtime + NN 06) | SofIA tampoco |

**Observación G2:** ambos son gateways maduros. GratiaMesh **supera** en reconciliación declarativa (Bifrost) y en particionado de embeddings por modelo. SofIA es más rico en capa de precios/coste por modelo (`llm_price_history`, `apply-price`).

---

### G3 — Agentes (orquestación)

| Funcionalidad | SofIA | GratiaMesh | Notas |
|---------------|-------|------------|-------|
| CRUD agentes (copilots) | ✅ | ✅ `/api/v1/agents` | |
| Tipos de grafo | ✅ supervisor / chain / leaf / external (LangGraph) | ✅ supervisor / chain / leaf / external (Eino ADK) | equivalencia arquitectónica |
| Graph persistente / reanudable | ✅ `dynamic` + `persistent` (checkpointer Redis) | ✅ Eino ADK streaming + `agentrun` | |
| Streaming SSE | ✅ | ✅ Eino + SSE; router single-frame por bug upstream | |
| Multi-agente (delegación) | ✅ LangGraph `Command` + llamadas a otros agentes | ✅ Eino branching + `call_agent` tool | |
| Tools en runtime | ✅ tools API/custom/RAG/SQL/MCP + `support_client_tools` | ✅ tools runtime (HTTP/MCP/rag/delegate) — **#2 WIP para BuildToolset invocador** | GM tiene PoC MCP ✅ + gate MVP ✅ pero runtime completo #2 en backlog |
| Tool-calling cliente (Roo Code) | ✅ vía proxy | ✅ `attempt_completion` anti-loop + fallback | GM explícito |
| Context policy (ventana/prune) | ✅ sesiones persistentes + memoria | ✅ F0–F3 (window, trim/prune/summary, Tool RAG) mig `00054` | GM más sistematizado |
| Memory (conversacional) | ✅ Postgres JSONB `message_store` + Graphiti/Neo4j | ✅ Postgres `chat_messages` + `PostgresMessageStore` | |
| **HITL / pause** | ✅ checkpointer + `Command(resume=...)` HITL en tools | ⬜ WIP L2 (#1 pause-HITL + G3 tool_allowlist) | SofIA líder hoy |
| **Doom-loop detection** | ❌ | ✅ `doom_loop_threshold` + métrica Prometheus + tests | GM superior |
| Razonamiento (reasoning blocks) | ✅ `reasoning_llm` + blocks thinking | ✅ `reasoning_effort` (mig `00053`) | |
| Structured output | ✅ schemas JSON dinámicos | ✅ vía Responses API / tool schemas | |
| Agent run budget (spend_cap / max_iterations) | ✅ recursion_limit + usage | ✅ `run_budget` (mig `00032`) + `spend_cap`/`max_retries` | GM más fino (FinOps) |
| Versionado de agentes | ✅ export/import + publish version | ⬜ WIP (agent versioning post-eval) | |
| **Autonomía NHI / identidad de agente** | ❌ | ⬜ WIP #3 (NHI A+B, `ga_*`, actor=agente) | |

**Observación G3:** núcleo equivalente. GratiaMesh destaca en **doom-loop** y **run budget**; SofIA destaca en **HITL real** (checkpointer + resume). El **runtime de tools completo (#2)** y el **HITL L2 (#1)** son los WIP de GratiaMesh que hoy le restan competitividad en "agentes que hacen cosas".

---

### G4 — Knowledge y RAG

| Funcionalidad | SofIA | GratiaMesh | Notas |
|---------------|-------|------------|-------|
| CRUD knowledge / upload | ✅ | ✅ | |
| Extracción texto | ✅ pypdf/docx + OCR LLM + Tika opcional | ✅ Tika + **extracción interna** (PDF `pdfcpu`, Office, vision OCR, MIME router `auto`) | GM con MIME router 🟡 |
| Chunking | ✅ simple / parent-child / md-structure | ✅ 800/100 + internal + re-extract | |
| Embeddings | ✅ vía proxy | ✅ vía Bifrost (pgvector particionado) | |
| Vector store | ✅ **Qdrant** (externo) | ✅ **pgvector** (integrado en PG) | GM sin dependencia extra |
| **Retrieval híbrido** | ✅ `simple_vector` / `parent_child` / `parent_child_context` (Qdrant) | ✅ **RRF (pgvector + pg_trgm)** + 3rd FTS branch ⬜ (tsvector WIP) | GM RRF ya ✅; tsvector WIP |
| **Reranker** | ✅ cross-encoder en Graphiti; Cohere en Qdrant opcional | ✅ Cohere V1 (sin clave pool 20) + `rag_reranker_*` métricas | |
| **ACL por documento (permission-aware)** | ✅ **Sí**: filtros `document_user`, `inherit_permissions`, `hide_chunks_without_acl` en Qdrant | ⬜ WIP **#6** (PAR L1→L2 doc ACL) | **SofIA líder** — GM solo `agents.knowledge_ids` |
| **Citas** | ✅ dedupe + `enable_citations` por copilot + `<structured_data>` en ToolMessage | ✅ `require_rag_citation` (enforced hits) ; **cita verificable %** ⬜ WIP | SofIA cita real; GM enforce hits |
| Datasource por tipo | ✅ files, S3, **Drive/SharePoint (+Graph+ACL)**, **Git**, **SQL**, **SMB** | ✅ files, S3, Drive, **Git**, **Web**, **RSS**, **graph**, **microsoft365** | GM no tiene SMB; SofIA no tiene web/RSS como fuente |
| Index runs / estado | ✅ task runs + logs + WS | ✅ index runs + `degraded` + reindex all | |
| **Data Intelligence (descubrimiento → catálogo)** | ❌ | ✅ I1–I4 (PII/glossary/data_products, promote Gold) | GM superior |
| Golden corpus / eval retrieval | ❌ solo fixtures en tests | ✅ `fixtures/golden/` + harness `PrecisionAtK` | |

**Observación G4:** grupo donde SofIA **gana en profundidad RAG** (parent-child con contexto, ACL por documento, citas reales) y **GratiaMesh gana en arquitectura** (pgvector integrado, RRF, Data Intelligence, golden corpus). La **ACL por documento (#6)** y la **cita verificable (#1/G2)** son WIP clave de GratiaMesh: sin ellas, no compite en entornos regulados que SofIA ya cubre.

---

### G5 — Datasources (conectores)

| Funcionalidad | SofIA | GratiaMesh | Notas |
|---------------|-------|------------|-------|
| SQL (probe + extract-schema) | ✅ PG/MySQL + probe + extract-schema | ✅ PG/MySQL + probe (`statement_timeout` WIP) | |
| S3 | ✅ | ✅ (SeaweedFS cliente) | |
| Git | ✅ | ✅ probe + sync worker | |
| SharePoint / Drive | ✅ SharePoint, SharePoint-Graph (+ACL), Google Drive (+ACL) | ✅ microsoft365 (Graph, app-only); **SharePoint Phase 2** ⬜ WIP | SofIA más profundo (ACL) |
| SMB | ✅ | ❌ no | |
| RSS | ❌ | ✅ probe + sync + schedule | GM único |
| Web crawler | ❌ | ✅ probe + sync web | GM único |
| Probe de conectividad | ✅ | ✅ | |
| Retriever de datos (RAG sobre SQL/tablas) | ✅ `data_retriever` (SQL/file) | ✅ `data_retrievers` (SQL probe WIP #9) | **SofIA líder** (data_retriever SQL/file operativo) |

**Observación G5:** **SofIA tiene más conectores maduros y con ACL** (SharePoint Graph, Drive, SMB, data_retriever). GratiaMesh aporta **web y RSS** (que SofIA no tiene) y microsoft365. La brecha está en SMB y en data_retriever.

---

### G6 — Memoria

| Funcionalidad | SofIA | GratiaMesh | Notas |
|---------------|-------|------------|-------|
| Memoria conversacional (sliding window) | ✅ Postgres JSONB `message_store` / `SuperPostgresChatMessageHistory` | ✅ Postgres `chat_messages` + `ListChatMessagesForModel` (F0) | |
| **Memoria graph (Graphiti)** | ✅ **Neo4j** + hybrid search (RRF, MMR, cross-encoder) + comunidades + ingest async vía Redis Streams | ⬜ **WIP #11** (Knowledge Wiki / Graph memory MVP ya tiene graph PG + mutations) | **SofIA líder** — GM tiene graph knowledge (nodos/aristas PG) pero no "grafo de memoria episódica" |
| Memoria por sesión persistente | ✅ sesiones + threads + checkpoints Redis | ✅ sesiones + `conversations` (Responses) | |
| Compactación / pruning | ✅ (contexto por threads) | ✅ F3 `gm_compact_session` | |

**Observación G6:** SofIA tiene la **única memoria graph real** (Graphiti/Neo4j con comunidades y reranker). GratiaMesh tiene graph knowledge (mig `00023`) y memoria conversacional, pero el equivalente a Graphiti como memoria episódica es WIP (#11).

---

### G7 — Chat, sesiones y streaming

| Funcionalidad | SofIA | GratiaMesh | Notas |
|---------------|-------|------------|-------|
| Sesiones / threads / hilos compartidos | ✅ threads + miembros + tags + **compartidos read/write** (Mongo) | ✅ sesiones + messages + attachments; share WIP post-MVP | **SofIA líder** (hilos compartidos) |
| Streaming SSE | ✅ | ✅ (Chi + SSE) | |
| **Chat multimodal (vision)** | ✅ detección `image_url` + vision vía proxy | ✅ `content` array (text + image_url base64/http) + attachments | |
| Adjuntos de archivo | ✅ upload + documentos | ✅ upload + attachments (imagen/archivo) | |
| **Chat end-user white-label** | ✅ frontend-react completo (chat + hilos + voz + compartir) | ✅ `/app` MVP P0–P2 (shell + branding + composer SSE) + **P3/P4/P5 WIP** (invites, allowlist, share) | SofIA más maduro hoy; GM en WIP |
| Conversación con memoria/razonamiento | ✅ | ✅ | |
| Tool calls en mensajes | ✅ schema JSONB | ✅ schema + streaming usage | |

**Observación G7:** SofIA es **líder en UX de chat end-user** (hilos compartidos, voz, compartir, madurez). GratiaMesh tiene P0–P2 del shell `/app` ✅ pero P3–P5 (invites, allowlist de agentes, convergencia `/v1/responses` + share) en WIP.

---

### G8 — Ejecución, sandboxes y MCP

| Funcionalidad | SofIA | GratiaMesh | Notas |
|---------------|-------|------------|-------|
| Cliente MCP | ✅ multi-servidor, transports **SSE / Streamable HTTP / WebSocket**, discovery + cache Redis | ✅ cliente MCP (SSE) + opcional WebSocket; sandboxes MCP ✅ | |
| Sandbox MCP (runners) | ✅ vía Cosmos (pod por usuario) | ✅ operator K8s + runners **Python/Node/Go** + publish/deploy/test/logs + hardening P0–P2 + gate `allowed_tools` | **GM muy sólido hoy** |
| **Agent Vault / credenciales fuera del pod** | ✅ **Cosmos**: Agent Vault (Infisical MITM) por usuario + proxy inyecta credencial | ⬜ WIP (credential egress proxy) | **SofIA líder** |
| **Runtime aislado por usuario (K8s)** | ✅ **Cosmos**: CRD `CosmosRuntime`, pod privado + PVC + NetworkPolicy default-deny + upgrade/rollback | ❌ (worker efímero en WIP Hermes) | **SofIA líder** (aunque choca con FinOps/densidad) |
| Catálogo de software/skills org | ✅ **Cosmos**: Discover (app store) + skills por rol + pins sha256 | ⬜ WIP (org skills bulletin + apply) | SofIA líder |
| **HITL gates (mutating/dangerous)** | ✅ (Cosmos aporta gates de tools) | 🟡 WIP (tool gates + HITL L2 → **#1**, absorbido 2026-09-07) | GM en backlog #1 |
| Shell scripts / comandos custom | ✅ deployments + commands | ✅ sandbox commands + herramienta `def execute` | |
| Conformance specs (contratos runtime) | ✅ Cosmos `specs/` + suite conformance | ⬜ WIP (runtime specs + conformance) | SofIA líder |

**Observación G8:** SofIA aporta con **Cosmos** (runtime por usuario, Agent Vault, app-store de skills, conformance) una capa de ejecución aislada que GratiaMesh no tiene hoy — su equivalente (credential egress, org bulletin, Hermes worker) está en backlog WIP de prioridad media. GratiaMesh ya responde con el **sandbox MCP multi-lenguaje + hardening + gate `allowed_tools`** operativo. *(Browser tools / RPA / workflows visuales quedan fuera de la comparativa por decisión de producto: GratiaMesh no compite con Sokai.)*

---

### G9 — Automatización, scheduler y webhooks

| Funcionalidad | SofIA | GratiaMesh | Notas |
|---------------|-------|------------|-------|
| Scheduler (cron) | ✅ Celery beat + croniter + `scheduled_job` + actions (command) + subscriptions + timezone | ✅ `background_jobs` + cron (SKIP LOCKED) + schedule presets eval | |
| **Webhooks outbound** | ✅ hooks conectados a tools/copilots (fire-and-forget) | ✅ mig `00066`/`00069` (webhook outbound + tool invoke) — **verificado en routers** (`routes_webhooks.go`) | GM recién cerrado |
| Webhooks inbound | ✅ hooks service | ✅ `hooks_inbound.go` (HMAC → agente) | |
| Hooks en admin (CRUD + enable/disable) | ✅ | ✅ | |
| **Acciones programadas hacia deployments (ejecutar scripts)** | ✅ scheduler→action→deployment K8s | 🟡 WIP (workflows post-#5) | SofIA líder |
| **Comandos `/` (plugins)** | ✅ plugin system (`feedback→email`, `get_token`, `transcribe`, `mib`) + commands en BD | ❌ (no existe plugin system) | SofIA único |
| DLQ con reintento | ✅ Celery retries + failed queue | ✅ **DLQ propia + clasificación transient/permanent + admin endpoints** | **GM superior** |

**Observación G9:** SofIA tiene el **plugin system de comandos** y scheduler con actions hacia deployments; GratiaMesh tiene **DLQ superior** y webhooks outbound ya cerrados (mig `00066`–`00069`).

---

### G10 — Dashboard, observabilidad y alertas

| Funcionalidad | SofIA | GratiaMesh | Notas |
|---------------|-------|------------|-------|
| Dashboard KPIs admin | ✅ (admin Angular) | ✅ `/api/v1/dashboard/stats` + activity | |
| **ROI / coste por consulta** | 🟡 `usage_records` + price history pero sin dashboard ROI | 🟡 Grafana stack ✅ pero **anomaly F8 diferido** (F8 = parte del #14 aún en backlog) | ambos incompletos |
| Prometheus / métricas | ✅ OTel + Jaeger + Langfuse; `/metrics` custom | ✅ `/metrics` (admin) + stack Prometheus+Grafana opt-in + **6 dashboards Official (Overview/CISO/FinOps/Education/Data Engineer/Agent)** (source+Helm) | GM más rico en dashboards |
| **Informes prelistos (dashboards Official)** | ❌ (sin dashboards por rol) | ✅ **6 por perfil**: `overview` (ops general) · `ciso` (Security & Audit, uid `gratiamesh-ciso`) · `finops` (coste/uso) · `education` (cuotas pedagógicas) · `data-engineer` (RAG/índices) · `agent` (runs/tools) — provisionados desde Helm (`allowUiUpdates:false`), 4 carpetas-fuente `deploy/observability/dashboards/*.json` | **GM diferenciador**: informes por avatar sin montarlos a mano |
| **Alertas plataforma** | ❌ (sin mail/alerting propio) | ✅ **100%**: MVP fases 0–2a + UI-O (**Operate → Alerts** `/admin/operate/alerts` + KPIs + `gm_*` tools) + **packs 4–6** (Knowledge/Security/Reliability con hooks `alerts.Maybe*` en auth/rbac/users/agentrun/DLQ/sandbox/knowledge/webhook) + **reglas configurables `alert_rules` (mig `00085`, toggle+severity+ventana+umbral)** + SMTP + `alert_firings` (dedupe/status) + A-EVAL + A-FINOPS soft-warn 80% | **GM superior** |
| **Grafana stack (#14)** | ❌ | ✅ **cerrado 2026-09-07**: `make observability-up` · Helm `observability.enabled` · scrape Bearer · dashboards Official ×6 · vista PG `gratia_metrics.*` (mig `00082`–`00084`) · botón Operate Grafana | **GM superior** |
| Trazas LLM / Langfuse / LangSmith | ✅ Langfuse + OTEL + próxima LangSmith | ✅ Langfuse OTLP + **LangSmith OTLP** (operativo, prioriza sobre Langfuse) + threads | paridad |
| Auditoría de acceso | ✅ auditoría Redis (`trace_manager`) + login_audit | ✅ `audit_events` (mig `00051`) + login audit estructurado | paridad |
| **Autoscaler** | ❌ (deployments manuales) | ✅ **autoscaler interno** (worker/sandbox/api, MVP fases 0–4 cerrado, kill-switch + dry-run) | **GM superior** |

**Observación G10:** GratiaMesh **domina la observabilidad operativa**: dashboard de firmings en Operate con deep-links + KPIs 24h, packs de alertas con ventana/umbral (login 10 min/5, rbac 30 min/10, reindex failed, DLQ, sandbox deploy), reglas configurables en Settings (mig `00085`), **6 informes prelistos por perfil (Overview/CISO/FinOps/Education/Data Engineer/Agent)** provisionados desde Helm, y stack Grafana cerrado. SofIA aporta trazabilidad Langfuse/Grafana vestida y auditoría, pero **sin alertas, sin autoscaler y sin informes por rol propios**. Solo quedan de alertas: Fase 2b (pause-HITL FinOps) y Fase 3 (Slack + quiet hours), ambas post-MVP.

---

### G11 — Operación, despliegue y mantenimiento (no-funcional)

| Característica | SofIA (ecosistema) | GratiaMesh | Notas |
|----------------|--------------------|------------|-------|
| Servicios / contenedores | **~12+ servicios** (backend, proxy, hooks, scheduler, messenger, vector, admin, frontend-react, keycloak, qdrant, redis, neo4j, bots, cosmos…) | **8 pods prod local** (2×api + 2×worker + postgres + bifrost + seaweedfs + tika) | GM 1 orden de magnitud menor |
| Datastores | **Polyglot**: PostgreSQL multi-schema + MongoDB + Redis + Qdrant + Neo4j + MinIO | **PostgreSQL único** (datos + vectores + cola) + SeaweedFS (S3) | GM mucho más simple |
| Tamaño imagen / huella memoria | Python ~800 MB imagen (backend) + Angular + React; variedad | **63 MB api / 146 MB worker** (distroless/debian-slim); RAM idle prod ~17 Mi/pod · total requests ~450m CPU / ~1.2 Gi | **GM superior** |
| Despliegue | Docker Compose + Helm (sofia-helm) + deployments gestionados vía API | **Helm k3s** + modos prod/lite/dev + roles api/worker (`GRATIA_ROLE`) + autoscaler | GM automatizado; SofIA más flexible en orquestación own |
| Migraciones | Alembic multi-schema (84 rev admin) + Mongo + Redis + versionado por servicio | **Goose embebido** (85 migs, corre al arrancar) + sqlc generado | paridad en práctica; GM más simple |
| Mantenimiento | multi-servicio: actualiza N servicios versionados por tag; submodulos | un binario + 2 imágenes; chart Helm | **GM superior en mantenibilidad** |
| Test / CI | pytest (backend), Jest (frontend), Playwright, per servicio | `go test` + E2E Playwright + `make test-all` + boundary checks | paridad |
| Instalación OSS | `make submodules-init` + compose/helm (más piezas) | `make dev` / `make prod` → https://gratiamesh.local | **GM más rápido** (48h claim) |
| Escalado vertical | por servicio (K8s deployments vía API) | autoscaler interno (worker/sandbox/api) + HPA/KEDA opt-in | GM más sistematizado |
| **Coste de operación cloud** | no medido; N servicios + N datastores (más $$) | **AKS: ~$400–450/mes** baseline HA (3× D2ds_v5) · ~$500–700 con HA reservada | GM sustancialmente más barato |

**Observación G11:** el **costo operativo es la ventaja estructural de GratiaMesh**: menos servicios, un datastore, menos RAM, imágenes 63/146 MB, despliegue Helm automatizado y autoscaler. SofIA, al ser un ecosistema de 12+ servicios con 5+ datastores, tiene coste de operación y mantenimiento notablemente mayor.

---

### G12 — Madurez de producto y ecosistema

| Dimensión | SofIA | GratiaMesh | Notas |
|-----------|-------|------------|-------|
| Estado de release | v1.58 backend (CHANGELOG 2026-07) + cosmos piloto | OSS Apache-2.0, informe GTM, roadmap #1–#14, eval MVP ✅ | SofIA más años de producción |
| Licencia | privada/corporativa (repo privado, submodulos) | **Apache-2.0 Open Max** | GM libre |
| Comunidad / OSS | interna | objetivo community (GTM) | GM camino nuevo |
| **Superficie competitiva unificada** | backend + 12 servicios + cosmos | monolito único | SofIA = ecosistema; GM = plataforma |
| Documentación | wiki amplia + ADRs + manuales | docs + runbooks + UI_PLAN + PLAN_* | paridad |
| Backlog / roadmap | planes en `plans/` + wiki, sin roadmap priorizado privado | **TODO.md privado priorizado #1–#14 + RBAC P0 + scheduler + medium queue** | GM explícito y priorizado |

**Observación G12:** SofIA es **un ecosistema amplio y maduro**; GratiaMesh es **una plataforma pequeña, abierta y gobernada**, con roadmap explícito. La decisión no es "cuál tiene más features" sino "qué necesitas".

---

## 4. Tabla no-funcional resumen (costes, escala, riesgos)

| Dimensión | SofIA | GratiaMesh |
|-----------|-------|------------|
| **Despliegue** | Multi-servicio (compose/helm) + deployments propios | Helm k3s (8 pods), modos prod/lite/dev |
| **Mantenibilidad** | N servicios, N datastores, N versionados | 1 binario + 2 imágenes + 1 PG |
| **Coste operación** | No medido; más piezas y más RAM | AKS ~$400–450/mes baseline HA |
| **Escalabilidad** | Por servicio (K8s) + Qdrant/Neo4j a parte | Autoscaler interno + HPA/KEDA opt-in + PG único |
| **Riesgos principales** | Complejidad de ecosistema, coste, lock-in privado, dependencia de 5 datastores | Curva Eino (comunidad menor), brecha RAG ACL por doc, roadmap aún WIP en #1–#14, single PG como punto único |
| **Soberanía / residencia** | Self-host pero privado | **Open source Apache-2.0 self-host** |

---

## 5. Observaciones por grupo (síntesis)

1. **G1 Auth/RBAC:** GratiaMesh cerró la brecha (mig `00071`/`00080`), SofIA conserva ventaja en IdP federado.
2. **G2 LLM:** GratiaMesh superior en reconciliación y embeddings; SofIA más rica en precios.
3. **G3 Agentes:** núcleo equivalente; GM mejor en FinOps/doom-loop; SofIA mejor en HITL. El runtime tools completo (#2) es WIP de GM.
4. **G4 Knowledge/RAG:** la brecha más sensible — **SofIA tiene ACL por documento y citas reales**; GM tiene RRF/Data Intelligence pero PAR (#6) y cita verificable (#1) en WIP.
5. **G5 Datasources:** SofIA líder (SMB, SharePoint Graph+ACL, data_retriever); GM aporta web/RSS.
6. **G6 Memoria:** SofIA líder con Graphiti/Neo4j; GM tiene graph knowledge pero no memoria episódica (WIP #11).
7. **G7 Chat:** SofIA más maduro en UX end-user (hilos compartidos, voz); GM en WIP P3–P5.
8. **G8 Sandbox/MCP:** GM ya tiene sandbox MCP multi-lang + gate ✅; pero vault/bulletin/conformance (Cosmos) son **WIP prioridad media**; los **HITL gates mutating/dangerous suben a roadmap #1** (L2, 2026-09-07). *(Browser/RPA/workflows visuales quedan fuera de alcance: no se compite con Sokai.)*
9. **G9 Scheduler/Webhooks:** GM conforme con DLQ superior + webhooks outbound cerrados; SofIA única con plugin system.
10. **G10 Observabilidad/Alertas:** **GM claramente superior** (alertas 100% con packs + `alert_rules` mig `00085`, Grafana #14 cerrado, autoscaler).
11. **G11 Coste/Despliegue:** **GM golpe de gracia** — mucho menor coste e infraestructura.
12. **G12 Madurez/Ecosistema:** SofIA ecosistema ancho; GM plataforma gobernada y abierta con roadmap explícito.

---

## 6. Matriz de riesgos

| Riesgo | SofIA | GratiaMesh |
|--------|-------|------------|
| **Vendor lock-in** | Alto (privado, submodulos, repos internos) | Bajo (Apache-2.0, self-host) |
| **Riesgo de arquitectura** | Complejidad de N servicios + N datastores (cualquiera puede fallar) | PG único (bottleneck); Eino (comunidad menor) |
| **Riesgo de deuda funcional** | Ecosistema maduro, pero roadmap poco priorizado | Brechas (ACL doc, HITL, vault) en WIP #1–#14 |
| **Riesgo de coste** | Alto (Qdrant, Neo4j, Redis, Mongo, MinIO + servicios) | Bajo (8 pods, 1 PG + S3) |
| **Riesgo de adopción** | Depende de Keycloak/privacidad | OSS pero Eino nicho; necesita OSS adoption |

---

## 7. Recomendación por caso de uso

| Caso de uso | Mejor opción | Razón |
|-------------|--------------|-------|
| **Asistente enterprise con gobernanza/FinOps/coste** | **GratiaMesh** | FinOps, guardrails, alertas 100% + informes por rol, autoscaler, RBAC, coste $400–450/mes, OSS |
| **Entorno regulado con ACL por documento y citas** | **SofIA** (hoy) | PAR #6 y cita verificable #1 son WIP en GM |
| **Chat end-user white-label rico (hilos, voz, share)** | **SofIA** (hoy) | GM en P3–P5 WIP |
| **Automatización browser / RPA / workflows visuales** | **Fuera de alcance** | Sokai **excluido** de la comparativa por decisión de producto (GratiaMesh no compite en ese dominio) |
| **Multi-usuario high-density con secretos por usuario (Agent Vault)** | **SofIA (Cosmos)** | GM vault egress WIP |
| **Despliegue rápido de plataforma de conocimiento interno** | **GratiaMesh** | `make dev` → 48h; imagen pequeña; 1 PG |
| **Futuro cercano (post-roadmap GM #1–#14)** | **GratiaMesh** | una vez cierre PAR#, HITL#, vault#, GM cubre casi todos |

---

## 8. Estado del backlog de GratiaMesh (WIP fuente de la tabla)

Ítems del roadmap con impacto competitivo directo (ver [`docs/private/TODO.md`](docs/private/TODO.md)):

| # | Bloque | Impacto competitivo |
|---|--------|---------------------|
| **#1** | L2 gates (pause-HITL + ARS-1 + G3 tool_allowlist + tool risk-tier HITL) | cierra HITL/cita verificable/ARS (G3/G4/G10) |
| **#2** | Tools runtime (BuildToolset HTTP/MCP + agent↔tools) | cierra runtime tools completo (G3/G8) |
| **#3** | NHI A+B (identidad agente) | cierra autonomía agéntica (G3) |
| **#4** | Dynamic MCP + admin gate | cierra MCP completo (G8) |
| **#5** | Sandbox V1 + custom scripts | ya casi cerrado (G8) |
| **#6** | Groups / PAR + NHI C grants | **cierra ACL por documento** (G4) |
| **#7** | Tokens `/v1` multi-token + tenant | FinOps por tenant (G2/G10) |
| **#8** | Guardrails content + Judge | cierra content filter (G3/G10) |
| **#9** | Data agent + OWL + PII + semantic layer | cierra data_agent/OWL (G4/G5) |
| **#10** | CLI + Cursor skill | cierra CLI (G11) |
| **#11** | Knowledge Wiki (memoria sin vector RAG) | cierra memoria episódica (G6) |
| **#12** | GitOps (export/import) | cierra import/export (G1/G12) |
| **#13** | Hub-spoke federation | multi-instancia (G12) |
| **#14** | Prometheus + Grafana en Helm | ✅ **cerrado 2026-09-07** — observabilidad productiva (G10): stack opt-in + 6 dashboards Official + vistas PG `gratia_metrics.*` + alertas 100% (MVP 0–2a + UI-O + packs 4–6 + `alert_rules` mig `00085`) |

**Prioridad media (Cosmos inspiration):** conformance specs, org bulletin, credential vault egress, Hermes worker efímero — todos ⬜ WIP en la tabla G8. *(Tool gates HITL movidos a roadmap #1 el 2026-09-07; browser tool suite fuera de alcance, no se compite con Sokai.)*

---

## 9. Estrategia de defensa competitiva (GratiaMesh)

> **Objetivo:** cerrar, en el orden correcto, las brechas donde SofIA lidera hoy (G3 HITL, G4 ACL/citas, G5 SMB/data_retriever, G6 memoria episódica, G7 chat rico, G8 vault/bulletin/conformance), **sin replicar la amplitud del ecosistema SofIA**. Sokai (browser/RPA/workflows visuales) queda **fuera de alcance** por decisión de producto. Fuente: [`docs/private/TODO.md`](docs/private/TODO.md) + [`INFORME_SOKAI_COSMOS_VS_GRATIAMESH.md`](INFORME_SOKAI_COSMOS_VS_GRATIAMESH.md).
> **Principio rector:** competir en **profundidad de gobernanza**, no en catálogo. Cada ítem cierra una brecha concreta de la comparativa con criterio verificable.

### 9.1 Mapa brecha → ítem de backlog

| Brecha (SofIA lidera hoy) | Ítem GratiaMesh | Complejidad / riesgo | Criterio de cierre |
|---------------------------|------------------|----------------------|--------------------|
| **G3** HITL en tools | **#1** L2 gates (pause-HITL + ARS-1 + G3 `tool_allowlist` + tool risk-tier HITL) | `L` / medio | run `awaiting_approval` + approve/reject E2E + audit |
| **G4** ACL por documento | **#6** Groups / PAR L1→L2 (+ NHI C) | `XL` / alto | chunk filtrado por principal; E2E 2 usuarios |
| **G4** citas verificables (no solo hits) | **#1** G2 follow-on (`require_rag_citation` + log de cita) | `M`–`L` / medio | % citas verificables en log ≥ umbral |
| **G5** SMB / data_retriever | **#9** Data agent (PII/OWL/semantic layer) + conector SMB horizontal | `L` / medio | probe SMB + retriever SQL operativo |
| **G6** memoria episódica (Graphiti) | **#11** Knowledge Wiki (memoria sin vector RAG) + Graph memory MVP | `L` / medio | pregunta cross-sesión respondida con grafo |
| **G7** chat rico (share/invites) | P3–P5 end-user (invites, allowlist, share, convergencia `/v1/responses` — [`PLAN_END_USER_CHAT.md`](docs/PLAN_END_USER_CHAT.md) + paridad [`PLAN_END_USER_CHAT_PARITY.md`](docs/PLAN_END_USER_CHAT_PARITY.md)) | `M`–`L` / bajo | share + invites E2E |
| **G8** credential vault (Cosmos) | Med. queue: credential egress proxy (patrón Vault, vendor-agnostic) | `L`–`XL` / alto | no secret en env del pod; revoke corta acceso |
| **G8** org skills bulletin (Cosmos) | Med. queue: org skills bulletin + `apply` idempotente | `L` / medio | double-apply idempotente; local preservado |
| **G8** HITL gates mutating/dangerous | **#1** L2 (tool risk-tier + HITL, absorbido 2026-09-07) | `S`–`M` / medio | approve/reject E2E + tarjeta admin + audit |
| **G8** conformance specs (Cosmos) | Med. queue: runtime specs + conformance | `M` / bajo | `make conformance` en CI en PRs runtime |

### 9.2 Orden de ejecución propuesto (priorizado por impacto competitivo + dependencias de `TODO.md`)

**Fase A — "gobernanza que SofIA no puede imitar ya" (inmediata):**
1. **#1** L2 gates (pause-HITL + ARS-1 + G3 `tool_allowlist` + tool risk-tier HITL) — cierra G3 HITL (incl. mutating/dangerous) y G4 citas; habilita el argumento compliance frente a SofIA.
2. **#2** Tools runtime (`BuildToolset` HTTP/MCP + agent↔tools) — convierte "agente que hace cosas" en feature de producto (precisa #4 MCP después).
3. **#6** PAR L1→L2 (ACL por documento) — la brecha más cara; permite competir en entornos regulados.
4. **#9** Data agent + OWL + PII + semantic layer + conector SMB — cierra G5 (data_retriever).

**Fase B — "paridad de canales y memoria":**
5. **#3** NHI A+B (identidad de agente) — autonomía auditada (precede a MCP inbound #4 y cron).
6. **#11** Knowledge Wiki (memoria episódica sin vector RAG) — cierra G6.
7. **P3–P5** chat end-user (share / invites / allowlist) — cierra G7.

**Fase C — "capa Cosmos como tool groups gobernados" (prioridad media, orden sugerido en `TODO.md`):**
8. Conformance specs (paralelo) → org bulletin → credential vault → Hermes worker efímero. *(Tool gates HITL ya en Fase A / roadmap #1, 2026-09-07.)*
   - **Vault** = egress proxy vendor-agnostic, **no** Infisical como dependencia core.
   - **Hermes** = worker efímero bajo Go/Eino, **no** twin long-lived tipo Cosmos.

**Fase D — "escalado y operación":**
9. **#7** tokens multi-tenant · **#10** CLI + Cursor skill · **#12** GitOps export/import · **#13** hub-spoke federation · ~~**#14** Grafana/alertas en Helm~~ ✅ **cerrado 2026-09-07** (G10 ya cubierto por alertas 100% + stack Grafana).

### 9.3 Qué NO defender (anti-patterns frente a SofIA)

| Anti-pattern | Motivo (fuente) |
|--------------|-----------------|
| Pod-por-usuario tipo Cosmos | Choca con FinOps/densidad del monolito (INFORME_SOKAI_COSMOS §5.2) |
| Editor visual tipo Sokai como producto | Fuera de alcance — Anti low-code factory (PRODUCT_STRATEGY) |
| Replicar el plugin system de comandos de SofIA | Menor impacto competitivo; mejor HITL + tool gates |
| Precios por modelo como feature core | Ya hay `usage_log`/`price_history`; demanda real = ROI por agente (capa B/C) |
| Autonomía L4 / "el agente mejora el KPI solo" | Fuera de madurez L1→L2; no competir ahí |

### 9.4 KPI de cierre de brechas (para el scorecard GTM §2.1)

- **ARS ≥ 18/28** pre-go-live (cierra #1 ars-1).
- **% citas verificables** en log con umbral por UC-01 (cierra #1 G2 follow-on).
- **ACL por documento visualizable en UI** con 2 usuarios distintos (cierra #6).
- **Vault revoke test** corta acceso sin redeploy (cierra med. queue vault).

---

## 10. Notas metodológicas y limitaciones

- Estado funcional de SofIA basado en lectura de código + migraciones Alembic + wiki + `plans/`; no se ejecutó la plataforma (requiere Keycloak + Qdrant + Neo4j + Mongo + Redis; no disponible en esta sesión).
- Estado funcional de GratiaMesh basado en código + migraciones Goose **00085** + `STATUS.md` + `TODO.md` + `PLAN_ALERTS.md` (alertas 100%, 2026-09-07) + `PLAN_PROMETHEUS_GRAFANA.md` (#14 cerrado); el working tree tiene cambios sin commitear (alertas/packs, app_settings, object_storage) que reflejan la cola de trabajo **más reciente** (mig `00085`).
- La **superficie competitiva de SofIA** incluye cosmos-core como parte del ecosistema; cosmos es proyecto hermano, no el core. **Sokai queda excluido** por decisión de producto del lado GratiaMesh.
- Los números de coste de GratiaMesh (AKS ~$400–450/mes) son **orientativos** del `docs/DEPLOY.md` y no incluyen egress, proveedores LLM ni logs.
- SofIA no dispone de backlog privado priorizado comparable a `TODO.md`; su dirección está en `plans/` + wiki.