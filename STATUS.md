# Estado Actual — GratiaMesh

> Última actualización: **2026-10-19**
- **Audit fixes:** `APP_ENV=production` no arranca si `root` sigue con contraseña `root`. El heartbeat de un job cancela el trabajo cuando la fila ya no es de ese worker. El tope OCR diario es por proceso worker. `make seed` termina con error si faltan credenciales de modelo.

- **Login seguro ✅:** al iniciar sesión correctamente, los hashes Argon2id antiguos se actualizan a la política vigente; una actualización concurrente de contraseña no se pisa. Pruebas de login válido/inválido y compare-and-swap.
- **Tool calls acotados ✅:** el agente valida argumentos con el schema registrado, limita payloads y rechaza números/schema extremos; las respuestas LLM streaming/no-streaming están limitadas y los errores SSE no se convierten en EOF limpio. Pruebas `internal/agents` y `internal/llmgateway` pasan; QA independiente aprobado. Sin rollout.
- **Auditoría de fiabilidad NASA/JPL — revisión parcial:** se confirmaron controles SSRF y varios límites de extracción en los paquetes focalizados; se registraron dos riesgos para seguimiento: `max_images` OCR sin techo administrativo y posible ejecución duplicada tras reclaim de jobs con lease perdido. No es auditoría completa ni declaración de conformidad; ver [`docs/PLAN_NASA_POWER_OF_TEN_GRATIAMESH.md`](docs/PLAN_NASA_POWER_OF_TEN_GRATIAMESH.md).
- **Estimador orientativo de costo por ejecución:** el editor muestra una proyección con precios exactos cargados por administración; requiere tope por ejecución y deja claro que no es tarifa en vivo. Sin precios configurados, no muestra un costo inventado.
- **Run-detail R4/R9 ✅ (2026-10-11):** `/admin/operate/runs` y API de listado/traza autenticadas por propietario; persistencia interna por ejecución de tools/knowledge/error class con redacción y límites · migración 00098 · export OTel de payloads sigue opt-in · suites Go focalizadas + build Astro (53 páginas) + Playwright de 1 test/1 worker pasan. Sin smoke de run fallido real.
- **RRF full-text ✅ (2026-10-11):** búsqueda híbrida incorpora FTS PostgreSQL (`search_vector` GENERATED + GIN, `plainto_tsquery('simple')`, `ts_rank_cd`) como tercera rama junto a pgvector y pg_trgm · migración 00097 · tests de repo/retrieval pasan.
- **Reasoning body passthrough ✅ (2026-10-11):** en el path de chat de agentes, el `reasoning` explícito del body gana; si se omite, se conserva agente > LLM. Aplica a streaming y no-streaming · tests focalizados pasan · commit `82d7ccb5`.
- **Auditoría seguridad — olas 1–2 / W4 tranche 2 + follow-up ✅ (2026-10-07):** authz chat/tools, JWT y XSS; DSN PostgreSQL read-only con timeout/dial SSRF-safe; secretos ligados al destino; límites multipart/S3 con `GetLimited` obligatorio; SSRF-safe MCP/S3; DuckDB fail-closed/path jail y bootstrap CSV/Parquet separado del runtime (external access apagado al consultar). QA independiente PASS, build estático de 4 binarios y API local health 200. Suite Go pasa salvo dos pruebas sensibles al estado/contención de la BD compartida (el paquete `jobs` pasó al reintentarlo completo); E2E import/export dirigido 2/2. Sin rollout Helm/producción. Riesgo residual: external access durante la lectura bootstrap allowlisted; egress completo y extract-schema siguen pendientes. Plan: [`docs/PLAN_SECURITY_REMEDIATION.md`](docs/PLAN_SECURITY_REMEDIATION.md).
- **MEM-0 seguridad MCP ✅ (2026-10-07):** el cliente MCP ya no envía `X-Gratia-MCP-Key` a servidores externos ni a sandboxes remotos por URL (solo runners del operator `http://*.<ns>.svc[.cluster.local]:8080`, `GRATIA_MCP_PLATFORM_KEY_HOSTS` o `auth_type=gratia_key`) · sin redirecciones · logs saneados · commit `c049315e` · QA independiente + smoke en stack bare · doc [`SANDBOX_ADMIN.md`](docs/SANDBOX_ADMIN.md) · contexto [`PLAN_AI_MEMORY.md`](docs/PLAN_AI_MEMORY.md) (MEM-1…7 solo propuestas)
- **R3 Kill-switch + circuit breaker ✅ (2026-10-04):** gate de ejecución fail-closed (`app_settings` runtime-config, `POST /api/v1/agents/{id}/run` → 503 disabled) + circuit breaker de Bifrost (open/half-open/closed, probe único, métricas `gratiamesh_bifrost_breaker_*`, config live por PATCH admin) · migración `00096` · UI Settings → Runtime · QA end-to-end aprobado
- **R3 follow-ups ✅ (2026-10-04):** códigos diferenciados disabled/unavailable (503 con mensajes distintos en todas las rutas de chat/responses) + fix nil chat model (`ErrNoChatModel`, sin panic) + auditoría de cambios de runtime/breaker + binarios regenerados
> Migraciones Goose: **00107** · Stack: Go 1.26 + Bifrost + PostgreSQL **18.6** (`0.8.6-pg18`, `io_method=worker`, uuidv7 defaults) + Tika + SeaweedFS

## TL;DR

- **Bare-metal F2 ✅ (2026-10-04):** sandboxes MCP remotos por URL + probe (`probe-url` / `{id}/probe`, estado en `config.probe`) · UI `/admin/build/sandboxes` campo "Remote MCP URL" + Probe · probe anónimo, sin transmitir el secreto MCP compartido · docs [`docs/SANDBOX_ADMIN.md`](docs/SANDBOX_ADMIN.md) · plan [`docs/PLAN_BARE_METAL_DEPLOY.md`](docs/PLAN_BARE_METAL_DEPLOY.md)
- **Fuzzing F1–F2 ✅ (2026-10-04):** property checks con `testing/quick` + fuzz targets Go para chat protocol, MIME/Tika y prioridades de jobs · `make fuzz` · sin deps nuevas ni cambios de runtime · [`docs/PLAN_FUZZING_PROPERTY_TESTS.md`](docs/PLAN_FUZZING_PROPERTY_TESTS.md). Run-detail (R4/R9) permanece como wave visible paralela.
- **Bare-metal F1 ✅ (2026-10-04):** `make build-binaries` genera binarios estáticos Linux amd64/arm64 de api+worker (`bin/gratia-*-linux-*`, CGO=0, versión `VERSION-gitsha` inyectada en `internal/build`) · docs [`RELEASE_BINARIES.md`](docs/RELEASE_BINARIES.md) · plan [`PLAN_BARE_METAL_DEPLOY.md`](docs/PLAN_BARE_METAL_DEPLOY.md)
- **Stack local:** `cd deploy/k3s-dev && make dev` → https://gratiamesh.local, login `root` / `root`
- **PostgreSQL 18:** fases A–C ✅ — [`docs/PLAN_POSTGRES_18.md`](docs/PLAN_POSTGRES_18.md) (`io_method=worker`, mig `00091` uuidv7)
- **Seed demo:** `make seed` (en `deploy/k3s-dev/`; requiere `OPENROUTER_API_KEY` en `.env`) — opcional; el copiloto `gratia-assistant` se asegura en cada arranque (`platformassist.Ensure`)
- **Plataforma Go** (pods api + worker, `GRATIA_ROLE`) con UI Astro embebida en api (`make frontend-embed` tras cambios en `gratia-frontend/src/`)
- **Agent / model evaluation (MVP cerrado · Épicas 0–6):** datasets versionados, suites, runs async (`KindEvalRun`), judges (exact/contains/similarity/`llm_adherence`), compare vs last success, schedule presets, soft gate en agente, UI Operate `/admin/operate/eval-*`. Plan: [`docs/PLAN_AGENT_EVALUATION.md`](docs/PLAN_AGENT_EVALUATION.md). E2E: `e2e/console/operate-eval.spec.ts`.
- **Alertas plataforma (MVP 0–2a ✅):** SMTP + `alert_firings` + A-EVAL email + FinOps soft-warn % · Settings → Alerts · suite notify · [`docs/PLAN_ALERTS.md`](docs/PLAN_ALERTS.md). Post-MVP: HITL pause, Slack, Operate inbox, packs Knowledge/Security/Reliability.
- **Autoscaler interno (MVP cerrado · fases 0–4):** job `AutoscaleReconcileJob` escala **worker** (cola), **sandbox** (invokes) y **api** (HTTP p95/RPS/5xx). Kill-switch + dry-run en Settings. Operate → eventos. Prometheus `gratiamesh_autoscaling_*`. Default **off**. **No combinar** con HPA/KEDA Helm. Tests: `go test ./internal/autoscaling/` (+ PG). Plan: [`docs/PLAN_INTERNAL_AUTOSCALER.md`](docs/PLAN_INTERNAL_AUTOSCALER.md). Fase 5 vertical aplazada (FinOps).
- **Gratia Console (UI admin):** shell Alpine + tokens `--g2-*` en `/admin/…`. Única UI admin; rutas legacy redirigen (Go + stubs). E2E `e2e/console/` · [`gratia-frontend/docs/UI_PLAN.md`](gratia-frontend/docs/UI_PLAN.md)
- **UI Console 2026-09:** paleta brand "Silk Moth" (miel/ocre, Plex) · **avatares** agentes+LLMs (SeaweedFS; mascota fija en `gratia-assistant`) · **editor de agentes dedicado** `/admin/build/agents/edit?id=…` (2 columnas, URL única, dirty tracking) · widget asistente redimensionable + fullscreen + avatar · sesión expirada avisa y vuelve a `?next=` · **página DLQ retirada** (fold en Jobs `?status=failed`)
- **MCP sandboxes (plataforma):** operator K8s + runners **Python / Node / Go** (Go con imagen prebuilt `gratiamesh-mcp-go:local`), publish/deploy/test/logs, undeploy al borrar, seed PoC (`add`/`fetch_post`/`fibonacci`/`workload`). Docs: [`SANDBOX_ADMIN.md`](docs/SANDBOX_ADMIN.md) · plan: [`SANDBOX_PLAN.md`](docs/SANDBOX_PLAN.md)
- **Hardening sandboxes (cerrado local · 2026-08-25):** P0–P2 ✅ (Secret, PSS, NP, auth `/mcp`, caps, `script_policy`/`egress`, validador estructural + `POST …/commands/validate`, MCP admin gate `allowed_tools`). **Aplazado:** egress FQDN allowlist. **Futuro:** gVisor/Kata ([`RUNTIME_SANDBOXING_PLAN`](docs/RUNTIME_SANDBOXING_PLAN.md)). Ops: [`SANDBOX_ADMIN.md`](docs/SANDBOX_ADMIN.md).
- **FinOps / guardrails:** `token_quota` (periodo, user∧agent∧llm) + `agents.run_budget` (spend_cap / max_retries por run) + `require_rag_citation`
- **Extracción interna (Fase 1–5c + Fase 4 ops):** toggle global `app_settings.extraction_mode` (tika | internal) + override per-knowledge + re-extract + MaxBytesReader. Mode `internal` extrae texto, DOCX/PPTX/XLSX, PDF digital (`pdfcpu`), y **imágenes** (png/jpeg/webp/gif → Markdown vía Bifrost vision cuando OCR está on). OCR también sobre imágenes embebidas en PDF. **Cost caps OCR:** `max_images_per_sync` / `max_images_per_day` / `skip_globs` + override `knowledge.extraction_ocr_mode` + métrica `gratia_extraction_ocr_images_total`. Upload ingest async en worker. **Tika opcional:** documentado en `DEPLOY.md` / `OPERATIONS.md` (`helm --set tika.enabled=false`); default Helm sigue `true`. Plan: [`docs/PLAN_EXTRACTION_INTERNAL.md`](docs/PLAN_EXTRACTION_INTERNAL.md)
- **Knowledge ingest:** upload, **Reindex all**, **delete document** (reindex) y sync S3/SharePoint/Drive/Git/Web/**RSS** encolan jobs en el worker. Extracción/OCR/chunk/embed **no** corren en el request path del API. Schedule RSS alineado con el resto de fuentes (tick 60s).
- **PDF escaneado (internal):** con OCR on y poco texto digital, páginas → PNG vía `pdftoppm` (poppler) → Bifrost vision. Worker image incluye `poppler-utils`.
- **Seguridad:** H8 (`/metrics` admin) + H9 (cookie Secure; `access_token` opt-in) cerrados
- **Knowledge:** `files`, `s3`, `drive`, **`git`**, **`web`**, **`rss`**, **`graph`**, **`microsoft365`**
- **Agentes:** tipos `leaf` / `chain` / `supervisor` / `external` + `orchestration_config` + `rag_mode` + Eino ADK
- **Observabilidad:** Langfuse/LangSmith OTLP (opt-in) · Prometheus `/metrics` · **Grafana stack opt-in cerrado (#14)** — Official ×6 + PG RO + 9 ops alert rules · `make observability-up` · plan [`docs/PLAN_PROMETHEUS_GRAFANA.md`](docs/PLAN_PROMETHEUS_GRAFANA.md)
- **Roadmap fuentes:** [`docs/KNOWLEDGE_SOURCES_PLAN.md`](docs/KNOWLEDGE_SOURCES_PLAN.md)
- **Copiloto admin:** agente `gratia-assistant` + tools `tool_type=platform` (CRUD tools/groups/tags/knowledge/MCP/sandboxes, métricas, reindex/jobs, `audit_events`). Doc: [`docs/PLATFORM_ASSISTANT.md`](docs/PLATFORM_ASSISTANT.md)

---

## Avance reciente (2026-09-09…10) — UI Console wave + DLQ fold

| Área | Entregado |
|------|-----------|
| **Brand "Silk Moth"** | Paleta miel/ocre derivada de la mascota Grati en tokens `--g2-*` (light+dark, WCAG AA) · IBM Plex Sans/Mono · commit `2058e147`, `b29a4b19` |
| **Avatares agentes/LLMs** | Upload PNG/JPEG/WebP ≤2 MB → SeaweedFS (`agents/`/`llms/`) · `avatarUrl` en DTOs · fallback iniciales · visible en listas, fichas, playground y chat `/app` · mascota fija no editable en `gratia-assistant` (embed, 403 en POST/DELETE, `DeleteAgent` protegido) · commits `3c2658f2`, `963e5524`, `9577eaa2` |
| **Editor agentes dedicado** | Modal → página `/admin/build/agents/edit?id=<uuid>` estilo WordPress (2 columnas: identidad/behavior vs publish/model/quota/danger) · dirty tracking + `gmConfirm` · duplicar vía `?from=` · deep-link legacy `?edit=` redirige · E2E `agent-edit.spec.ts` · commit `f3c6c1e5` |
| **Widget asistente** | Redimensionable con grip en esquina + tamaño persistido (`localStorage`) · fullscreen toggle · avatar + i18n resize/fullscreen · commits `9118472d`, `b52d68fc`, `f2b0f5b6` |
| **Sesión expirada** | Interceptor global `fetch` 401 → toast + redirect `/admin/login?next=<url>` · banner en login · commit `95ef6228` |
| **Página DLQ retirada** | Redundante con Jobs (misma API, menos acciones, permiso inconsistente) · links repoint a `/admin/operate/jobs?status=failed` · deep-link `?status=` + redirect 302 legacy · `-1.3k LOC` · commit `d2b68be3` |
| **Jobs fixes** | Stop double-marshaling args (`QualityCheckJob`/`EvalRunJob`/`ReembedGraphEntitiesJob`) · footer panel width · commit `0c019164`, `cf80c8e9` |
| **Mig 00092** | `bifrost_sync_state.entity_type` acepta `'llm'` (reconciler fallaba en cada sync) |

---

## Avance reciente (2026-09-08) — PostgreSQL 18 fases A–C

- Pin `0.8.6-pg18` · mount `/var/lib/postgresql` · **`io_method=worker`** · mig **00091** `uuidv7()` defaults (chat/usage/chunks/audit/tool_invocations)
- Verificado: `SHOW io_method` · Goose 91 · health · `TestUUIDV7Defaults` + claim jobs — [`docs/PLAN_POSTGRES_18.md`](docs/PLAN_POSTGRES_18.md)

## Avance reciente (2026-09-05) — Agent / model evaluation (MVP)

| Área | Entregado |
|------|-----------|
| **Datasets versionados** | `eval_datasets` + versions + rows JSONB · import JSONL/CSV · caps UI/API · mig **00072–00073** |
| **Eval suites** | Target agent, judges, budgets, thresholds, pin dataset, link agente `eval_suite_id` |
| **Eval runs** | Job `KindEvalRun` · ephemeral `agentrun` · results por caso · summary + baseline compare · mig **00074** |
| **Judges** | `exact_match`, `contains`, `similarity`, `llm_adherence` (+ judge LLM suite/settings) |
| **Schedule** | Presets `15m\|1h\|6h\|24h` + `next_run_at` ticker · mig **00075** |
| **Soft gate** | `evalWarning` en GET/PUT agente si suite falla `pass_rate_min` (no bloquea save) |
| **UI Operate** | `/admin/operate/eval-datasets`, `eval-suites`, `eval-runs` + overview shortcut · i18n |
| **Tests** | Unit judges/soft_gate · E2E `operate-eval.spec.ts` (6) · smoke LLM compare local |

Plan: [`docs/PLAN_AGENT_EVALUATION.md`](docs/PLAN_AGENT_EVALUATION.md). Post-MVP: target `llm`, judge catalog, continuous eval, CLI.

---

## Avance reciente (2026-08-27) — Chat end-user (MVP P0–P2) + alias API `/chat`

| Área | Entregado |
|------|-----------|
| **Chat end-user `/app`** | Primer shell ChatGPT-like para `role=user` (`/app`, `/app/login`, `/app/settings`): layout propio sin rail admin, historial de sesiones, composer con **streaming SSE**, selector de agente, preferencias (tema/locale/agente por defecto persistidas en `users.preferences`). Plan: [`docs/PLAN_END_USER_CHAT.md`](docs/PLAN_END_USER_CHAT.md). |
| **Gate por rol** | Login v1/v2 y shell `/admin` redirigen `role=user` → `/app`; admins pueden probar `/app` con banner. |
| **Brand pack (white-label)** | `app_settings.brand_theme` (accent/radius) + `show_powered_by` servidos por `GET /api/v1/branding`; login y `/app` aplican CSS vars; admin Settings UI permite editarlos. |
| **Alias API `/api/v1/chat/*`** | Alias estable de sessions/messages/run/attachments para que `/app` no filtre el nombre "playground" (D10). |
| **Adjuntos imagen** | Upload multipart en el composer de `/app` (`POST …/sessions/{id}/attachments`) con vista previa y `attachment_ids` en el run. |
| **E2E** | `e2e/end-user-chat.spec.ts`: shell `/app` carga, empty state, menú de perfil. |
| **Plan ampliado (2026-10-25)** | P2 marcado parcial; nueva fase **P2.5** (topbar agente/modelo, favoritos, pinned, deep-link `/app/c/{id}`, cerrar tokens branding). Decisiones D12–D15 y checklists en [`docs/PLAN_END_USER_CHAT.md`](docs/PLAN_END_USER_CHAT.md) · paridad G20–G24 en [`docs/PLAN_END_USER_CHAT_PARITY.md`](docs/PLAN_END_USER_CHAT_PARITY.md). |

---

## Avance reciente (2026-08-25) — Platform CRUD ampliado (assistant)

| Área | Entregado |
|------|-----------|
| **Tool groups** | `gm_*` list/get/create/update/delete + move tool + agent bind/unbind/set groups |
| **Tags** | `gm_list_tags`, `gm_list_tools_by_tag`, `gm_set_tool_tags` |
| **Knowledge** | create/update/delete/sync/documents; `gm_get_knowledge` con storage/vectores/grafo/cron/source |
| **MCP** | get/create/update/delete (+ `allowed_tools`) |
| **Sandboxes** | CRUD + publish/deploy/stop/restart + list commands |
| **Clasificación** | Heurística `gm_create_*`/`gm_publish_*`/… → `gratia-platform-write` |
| **Storage** | `gm_list_buckets` · `gm_list_bucket` · `gm_bucket_stats` (SeaweedFS/S3) |
| **Pendiente** | FinOps quotas · OWL plataforma |

## Avance reciente (2026-08-25) — GratiaMesh Assistant + platform tools

| Área | Entregado |
|------|-----------|
| **Agente** | Boot `platformassist.Ensure` → `agent:gratia-assistant` + `gm_*`; LLM preferido `kimi-k2.6` si existe |
| **Runtime** | `tool_type=platform` (migración 00050); registry in-process; mount en `agentrun` |
| **Métricas** | `dashboard.stats`, `metrics.overview`, `usage.by_*`, `usage.timeseries`, `tool_invocations.error_rate` |
| **Ops** | `knowledge.reindex`, `jobs.retry`, `jobs.cancel` (admin + `confirm=true`) |
| **Audit** | Tabla `audit_events` (00051); `audit.search`; hooks HTTP agents/LLMs/tools + reindex/jobs |
| **Tool groups** | Migración 00052: `tool_groups` + `agent_tool_groups`; seed read/write + ungrouped; picker v2 por grupo |
| **Doc** | [`docs/PLATFORM_ASSISTANT.md`](docs/PLATFORM_ASSISTANT.md) |

## Avance reciente (2026-08-24…25) — Sandboxes plataforma + UI v2 + hardening

| Área | Entregado / estado |
|------|-------------------|
| **Operator** | Deploy/Stop/Restart/Logs/Undeploy; delete sandbox → limpia Deployment+Service+ConfigMap |
| **Runtimes** | Python / Node / Go MCP runners embebidos; logs `tools/call` con args+result (parity) |
| **Go runtime** | Imagen prebuilt `gratiamesh-mcp-go:local` (`make mcp-go-image` / `docker-build-mcp-go`, **solo local**); Ready ~10s vs ~99s; cache binarios comando por hash de source |
| **Bench** | Comando seed `workload` (mismo algo ops+mb en 3 langs); PoC `fibonacci` / `fetch_post` multi-runtime |
| **CLI** | `gratiamesh sandbox publish\|deploy\|restart\|logs\|test\|commands` |
| **UI v2** | Páginas `/admin/build|discover|operate|manage/…` + Alpine + `--g2-*`; sandboxes/playground/tools/agents/models; confirmaciones `gmConfirm` |
| **UI v2 i18n** | EN/ES shell + home/hubs + list chrome + sandboxes/playground (~682 claves); E2E locale/confirm sandboxes+playground (`a09bce3f`, `f3aa49f5`). ⬜ formularios profundos · [`UI_PLAN.md`](gratia-frontend/docs/UI_PLAN.md) §0 |
| **UI v1** | `/admin/sandboxes` sigue válido (E2E); migración gradual a v2 |
| **Hardening P0+P1** | ✅ publish key Secret + CT compare · securityContext non-root/RO + emptyDir `/tmp` · NetworkPolicy · auth `/mcp` (reusa key) · source ≤128 KiB · timeout ≤120s · sin traceback JSON Python |
| **P2 guardrails** | ✅ `script_policy` + `egress` en create/edit |
| **Policy validate** | ✅ validador estructural + `POST …/commands/validate` + feedback UI (save/publish) |
| **MCP admin gate** | ✅ `mcp_servers.config.allowed_tools` (CreateTool / BuildToolset / invoke) |
| **Hardening arco** | ✅ **cerrado** (local). Residual no bloqueante: egress FQDN ⏸ · gVisor/Kata ⬜ |
| **Siguiente plan sandbox** | KEDA / workflows / MCP externo — [`SANDBOX_PLAN.md`](docs/SANDBOX_PLAN.md) §14 |

## Avance reciente (2026-08-22) — Refactor wave 1 + 2a (paralelo Murcia)

| Área | Entregado |
|------|-----------|
| **Wave 1** | Dead code `src/lib/chat/*`; `httpx.ParsePagination`; split `supervisor.go` + `knowledge_graph.go` (6 ficheros); playground → `public/lib/playground/page.js`. Plan: [`.omo/plans/gratiamesh-refactor-plan.md`](.omo/plans/gratiamesh-refactor-plan.md). |
| **Wave 2a** | Helpers `pgField` / `pgTime` / `formatDurationSecs` → `common.js`; `knowledge/page.js` **4.164 LOC** (split completo pospuesto); E2E `knowledge-detail.spec.ts`. |
| **Murcia** | Fases −1/0/1/2/3 ✅ (prod local validado). Capacidad sandbox/MCP cerrada como caso técnico; pack Murcia extra no priorizado. |
| **Sandbox multi-lang** | Runners embebidos Node (`main.js`) + Go (`main.go`) + Python; operator elige imagen/command por `runtime_language`; UI selector + Monaco dialect. |

## Avance reciente (2026-08-22) — MCP PoC Fase 1 + doom-loop

| Área | Entregado |
|------|-----------|
| **tool_invocations** | Migración 00041: auditoría PG por `tools/call` MCP (`args_hash`, latency, ok, agent/run/session/request ids). |
| **MCP executor** | Logs `event=call\|done`; propagación context desde `agentrun.Run` (fix `run_id` en agent/chat/responses handlers). |
| **Doom-loop** | `agents.run_budget.doom_loop_threshold` (0=off): N consecutivos mismo tool+args → tool result sintético `[gratia:doom_loop]` sin llamar MCP; métrica Prometheus. |
| **Tests** | `mcp_test.go`, `tool_loop_test.go`, `supervisor_doom_loop_test.go`, PoC echo golden (mock LLM). |
| **Plan** | [`docs/private/docs/PLAN_MURCIA_AGENT_TOOLS.md`](docs/private/docs/PLAN_MURCIA_AGENT_TOOLS.md) Fase 1 ✅ · Fase 2 ✅ · **Fase 3 MVP ✅** |

## Avance reciente (2026-08-08) — G1.6 + citation

| Área | Entregado |
|------|-----------|
| **G1.6 run budget** | Migración 00032: `agents.run_budget` JSONB (`max_tokens_per_run`, `max_llm_calls`, `max_tool_rounds`). ReAct leaf loop en `SupervisorGraph` con stop auditable + métricas `spend_cap` / `max_retries`. |
| **require_rag_citation** | Columna `agents.require_rag_citation`; post-respuesta reescribe a mensaje seguro si `KnowledgeHits` vacío. |
| **UI Agents** | Campos run budget + checkbox citation en create/edit. |
| **Presets** | `presets/enterprise/guardrails.run-budget.yaml` (doc/seed). |
| **Tests** | `internal/guardrails` + `TestSupervisorLeafMaxLLMCallsStops` / SpendCap / Citation. |

## Avance reciente (2026-08-07) — FinOps token quotas + H8/H9

| Área | Entregado |
|------|-----------|
| **token_quota** | Migración 00031; Settings defaults + Users/Agents/LLMs; 403 `token_quota_exceeded`; `usage_log.agent_id`. Pre-check `used + estimated_input` (`ceil(runes/4)`). |
| **H8** | `/metrics` admin-only; health/ready sin errores internos crudos. |
| **H9** | Cookie `Secure` detrás de TLS; `access_token` en JSON solo con header/query opt-in. |

---

## Avance reciente (2026-06-29) — Graph Fase 4 + RAG + ADK

| Área | Entregado |
|------|-----------|
| **Graph Fase 4 — pipeline E2E** | `ExtractEntitiesJob` registrado en runner · enqueue post-reindex (`knowledgesvc`) · Bifrost LLM en worker · `EnqueueAutoMutation` (sin `graph_write_enabled`) · `UpsertNodeEmbedding` + chunk_links post-mutación · `ReembedGraphEntitiesJob` · búsqueda híbrida `search_graph_nodes` |
| **RAG — Cohere reranker V1** | `COHERE_API_KEY` → `BuildRetriever` pool 50 (sin clave pool 20) |
| **RAG — eval harness** | `retrieval/eval_harness.go` + `RunEvalHarness` / `MeetsPrecisionThreshold` |
| **ADK leaf streaming** | `adk_runner` propaga `opts.Emit` en deltas assistant; router sin streaming (upstream tool_call) |
| **Graph UI/API** | Cytoscape graph view, extraction-config, render endpoints (`knowledge-graph-fase4.spec.ts`) |

---

## Avance reciente (2026-06-26) — RAG Fase 2 + métricas

| Área | Entregado |
|------|-----------|
| **RAG — métricas Prometheus** | `metrics/rag.go` expone `rag_retrieval_requests_total`, `rag_retrieval_errors_total`, `rag_reranker_requests_total`, `rag_reranker_errors_total`, `rag_reranker_degraded_total`, `rag_retrieval_doc_runs_total`, `rag_retrieved_docs_kept`, `rag_candidate_pool_docs_total` + `rag_avg_kept_per_run`, `rag_avg_pool_per_run`, `rag_avg_pool_to_kept_ratio`. `EinoHybridRetriever.Retrieve` los bump-ea en cada llamada (incl. fallback topK al fallar el reranker). `handlers/metrics.go` añade `WriteRAGPrometheus` al `/metrics`. |
| **RAG — helpers precision@k** | `retrieval/eval.go`: `PrecisionAtK`, `ContainsAnyGroundTruth`, `NormalizeGroundTruthTokens`. Harness base en `retrieval/eval_harness.go` (`RunEvalHarness`, `MeetsPrecisionThreshold`). |
| **ADK Streaming SSE** | `agentrun.Options.Stream` + `Emit` + `Result.Streamed`. Leaf ADK emite deltas vía `opts.Emit`; router single-frame por bug upstream tool_call fragments. `BifrostChatModel.Stream` propaga `tool_calls` en deltas. |
| **Login audit estructurado** | `middleware/auth_logger.go` envuelve `POST /api/v1/auth/login` y emite `login_audit outcome=… user_id=… latency_ms=… email=…`. Redactor anti log-injection en email. |

---

## Avance reciente (2026-08-26)

| Área | Entregado |
|------|-----------|
| **Context policy (F0–F3 MVP)** | Ventana últimos N (`ListChatMessagesForModel`), `agents.context_policy` (trim/prune/summary extractivo/RAG cap), Tool RAG keyword (`tool_retrieval`), `gm_compact_session`. Plan: [`docs/PLAN_CONTEXT_POLICY.md`](docs/PLAN_CONTEXT_POLICY.md). |

---

## Avance reciente (2026-06-23)

| Área | Entregado |
|------|-----------|
| **Chat multimodal (vision)** | `POST /v1/chat/completions` parsea `content` OpenAI-style (array con `text` + `image_url`) y lo propaga al LLM vía `UserInputMultiContent`. Soporta `image_url` con URL http(s) y `data:<mime>;base64,...`. Compatible con Roo Code, Open WebUI, etc. |
| **Tool-calling fallback (anti-loop)** | Cuando el agente devuelve texto pero el caller declaró tools, el handler inyecta un `attempt_completion` con el texto como `result` y fija `finish_reason=tool_calls` para evitar el loop "did not use a tool" en clientes tipo Roo Code ≥ 3.54. Si no hay tools declaradas, `finish_reason=stop` como antes. |
| **Agent empty-completion fallback** | Errores upstream del LLM (`no choices in completion response`, 502/504 de Bifrost/OpenRouter) ahora devuelven HTTP 200 con mensaje legible ("Chat Assistant could not answer…") en vez de 502, evitando retry-loop en Roo Code / Continue / aider. Sentinel errors nuevos: `agentrun.ErrEmptyCompletion`, `ErrLLMUpstream`. |
| **Usage tokens en agent path (dashboard)** | `UsageAccumulator` ahora se ata al ctx del handler principal, no dentro de `runAgentChatCompletions`. Las filas de `usage_log` con `source='agent'` ahora muestran `tokens_in`/`tokens_out` reales en Recent Activity (antes salían siempre 0). |
| **Chat logging enriquecido** | `logChatStart`, `logChatSuccess`, `logChatFailure`, `logChatAgentSuccess`, `logChatUpstreamIssue` loggean user/model/stream/messages/tools/temperature/max_tokens/user_agent/client_ip/preview del último user msg + finish_reason + tool_calls + response_preview. Actividad del chat ya era ruidosa; ahora es diagnóstica. |
| **Retriever logging mejorado** | `agents/supervisor` loggea `query_chars`, `docs`, `context_chars` y `knowledge_ids` por retrieval — base para diagnosticar "context too long" en RAG. |

### Migraciones nuevas

| ID | Contenido |
|----|-----------|
| **00025** | `chat_messages`: columnas de telemetría (kind, finish_reason, latency_ms, token counts, etc.) |
| **00026** | Enhanced chat telemetry (metadata + reasoning) |
| **00027** | `usage_log.source` admite `'agent'` (además de `'raw'` / `'session'`) |

---

## Avance reciente (2026-06-05)

| Área | Entregado |
|------|-----------|
| **Microsoft 365 / SharePoint** | Migración 00024, Graph client (app-only), probe + sync worker + schedule, UI wizard en `/knowledge` |
| **Graph memory (MVP)** | Migración 00023, tools + async mutations, UI Graph |
| **Fuente RSS** | Migración 00022 + 00036 (schedule idx), probe, sync worker + schedule 60s, sync manual 202 |
| **Tokens Bifrost → dashboard** | Parseo de `usage` en respuestas JSON y SSE; KPI `chat_tokens_24h` y Recent Activity con datos reales tras chat |
| **Fuente Git** | Migración 00018, probe, sync worker, handlers, UI en `/datasources` y `/knowledge` |
| **Orquestación agentes** | Migración 00017, supervisor/chain/leaf, delegación vía tools, prompts RAG |
| **Langfuse I/O** | Generaciones con input/output en chat completions y session run |
| **Index runs / degraded** | Historial de reindex (00013–00014), estado `degraded` en knowledge (00016) |

### Operativa dev
- Tras **nuevas migraciones** o cambios en `queries/*.sql`: `make sqlc-generate` y reinicio de `gratiamesh` (Air no recompila si sqlc queda desincronizado → endpoints nuevos pueden devolver **404**).
- UI en `:8080`: `make frontend-embed` (o `:4321` con proxy al API).
- Tokens en filas anteriores a 2026-06-23 pueden seguir en **0** (requests previas al fix SSE + fix accumulator); el tráfico nuevo registra counts correctos.
- **Métricas RAG** (`/metrics`): tras mergear `feat/rag-fase2-adk-streaming` aparecen `rag_retrieval_requests_total`, `rag_reranker_requests_total`, `rag_reranker_degraded_total`, `rag_avg_kept_per_run`, `rag_avg_pool_per_run`, `rag_avg_pool_to_kept_ratio`.
- **Login audit** (`login_audit` en stdout): cada `POST /api/v1/auth/login` emite una línea con `outcome=` (uno de 8 valores); monitorizar `outcome=invalid_password` y `outcome=user_not_found` para detectar brute force.

---

## Features por dominio

### Auth y usuarios

| Feature | Estado |
|---------|--------|
| Login JWT + cookie | ✅ |
| CRUD usuarios admin | ✅ |
| API key por usuario + regenerar | ✅ |
| Actividad chat por usuario (usage_log) | ✅ UI + API |
| `login_audit` estructurado (PR `feat/rag-fase2-adk-streaming`) | ✅ login + register + logout (7 outcomes cada uno, 2026-07-04) |

### LLM / Bifrost

| Feature | Estado |
|---------|--------|
| CRUD LLM + sync Bifrost | ✅ |
| Playground `/llms` (stream/non-stream via Responses API) | ✅ |
| Playground `/playground` sesiones (API interna) | ✅ sin cambio |
| Usage por LLM | ✅ API + acordeón UI |
| Embeddings vía Bifrost | ✅ |

### Chat y agentes

| Feature | Estado |
|---------|--------|
| Chat sesiones + adjuntos | ✅ |
| `POST /v1/responses` (OpenAI Responses — **recommended**) | ✅ LLM passthrough + native agents + conversations |
| `POST /v1/chat/completions` (OpenAI-compatible legacy) | ✅ |
| Multimodal `content` array (text + `image_url`) | ✅ base64 + http/https (vision requiere LLM con vision capability) |
| Tool-calling fallback (`attempt_completion` anti-loop) | ✅ Roo Code ≥ 3.54 / OpenAI tool semantics |
| Agent empty-completion fallback (HTTP 200, no 502) | ✅ ErrEmptyCompletion / ErrLLMUpstream |
| Agent run sync + SSE opcional | ✅ |
| **Widget assistant admin (UI v2)** | ✅ FAB en `AdminLayout` · gate admin+ready · chat rico + adjuntos imagen + render markdown · sesiones `metadata.source=admin-assistant-widget` excluidas del Playground · E2E 4 passed · [`ASSISTANT_WIDGET_PLAN.md`](docs/ASSISTANT_WIDGET_PLAN.md) |
| Supervisor / chain / leaf | ✅ |
| Eino ADK runtime (`ChatModelAgent + AgentTool`) | ✅ leaf + router; router sobre minimax-m3 |
| `rag_mode` per-agent (`always` / `tool_only` / `auto`) | ✅ migración 00028 |
| Usage tokens en agent runs | ✅ (acumulado por request; `usage_log.source='agent'`) |
| Streaming `usage` chunk en SSE (OpenAI-spec) | ✅ para agent path |
| Streaming token-by-token Eino ADK | 🟡 leaf OK; router single-frame por bug upstream en tool_call fragment re-assembly (PR `feat/rag-fase2-adk-streaming`) |

### Knowledge (RAG)

| `source_type` | Sync | Probe | UI |
|---------------|------|-------|-----|
| `files` | upload | — | ✅ |
| `s3` | ✅ schedule | ✅ | ✅ |
| `drive` | ✅ schedule | ✅ | ✅ |
| `git` | ✅ worker | ✅ | ✅ |
| `web` | ✅ worker | ✅ | ✅ |
| `rss` | ✅ worker + schedule | ✅ | ✅ |
| `graph` | — (CRUD + async mutations) | traverse probe | ✅ |
| `microsoft365` | ✅ worker + schedule | ✅ | ✅ |

Pipeline documentos: Tika → chunk 800/100 → embed → pgvector · reindex · index run history · status `degraded`.  
Pipeline graph: nodos/aristas en PG · tools sync + `GraphMutationJob` · sin Tika ni chunks.

Pipeline retrieval: `EinoHybridRetriever` con **búsqueda híbrida (vector + léxica) + fusión RRF** · `rag_mode` por agente (`always` / `tool_only` / `auto`) · reranker Cohere stub (no-op sin `COHERE_API_KEY`) instrumentado con counters Prometheus (`rag_*_total` + `rag_avg_*_per_run`). Helpers `PrecisionAtK` / `ContainsAnyGroundTruth` listos para evaluation harness (PR `feat/rag-fase2-adk-streaming`).

### Dashboard y métricas

| Endpoint / UI | Descripción |
|---------------|-------------|
| `GET /api/v1/dashboard/stats` | KPIs (incl. `chat_tokens_24h`, ventana configurable) |
| `GET /api/v1/dashboard/activity` | Recent Activity (filtros user/model/status) |
| `GET /api/v1/metrics/chat` | Agregados chat |
| `GET /api/v1/llm/{id}/usage` | Stats + últimas N filas de `usage_log` por LLM |
| `GET /api/v1/users/{id}/usage` | Stats + últimas N filas por usuario |

Fuente de verdad tokens: tabla **`gratia.usage_log`** (`source`: `raw` \| `session` \| `agent`). Bifrost `/api/usage` no está cableado al dashboard.

### Observabilidad

| Componente | Estado |
|------------|--------|
| OpenTelemetry + Prometheus + Grafana | ✅ (#14 cerrado · `make observability-up` · Official + ops alerts) |
| Langfuse OTLP | ✅ opt-in (`LANGFUSE_*`) |
| LangSmith OTLP | ✅ opt-in (`LANGSMITH_TRACING` + `LANGSMITH_API_KEY`; prioriza sobre Langfuse) |
| Trazas chat con prompt/completion | ✅ |

### Pendiente / diferido

- SMB, SQL data retriever sync workers · M365 fase 2 (delta query, datasource probe UI, eTag dedup)
- Import/export, API keys programáticas (fase gobierno). Audit trail de mutaciones: `gratia.audit_events` + `gm_audit_search` (cobertura parcial; no OWL de plataforma)
- Bifrost billing UI / agregación desde `/api/usage`

---

## Verificación rápida

```bash
cd deploy/k3s-dev && make dev

# Login
curl -sk -X POST https://gratiamesh.local/api/v1/auth/login \
  -H 'Content-Type: application/json' -d '{"email":"root","password":"root"}' -c /tmp/gm.txt

# Dashboard KPIs + actividad
curl -sk https://gratiamesh.local/api/v1/dashboard/stats -b /tmp/gm.txt | jq .
curl -sk https://gratiamesh.local/api/v1/dashboard/activity -b /tmp/gm.txt | jq '.items[:3]'

# Usage por usuario (root id desde /api/v1/users)
curl -sk "https://gratiamesh.local/api/v1/users/{user_id}/usage?limit=10" -b /tmp/gm.txt | jq .

# Usage por LLM
curl -sk "https://gratiamesh.local/api/v1/llm/{llm_id}/usage?limit=10" -b /tmp/gm.txt | jq .

# Knowledge search
curl -sk -X POST "https://gratiamesh.local/api/v1/knowledge/{id}/search" -b /tmp/gm.txt \
  -H 'Content-Type: application/json' -d '{"query":"test"}'

# RSS probe
curl -sk -X POST https://gratiamesh.local/api/v1/knowledge/rss-probe -b /tmp/gm.txt \
  -H 'Content-Type: application/json' -d '{"feed_url":"https://news.ycombinator.com/rss"}'

# RSS sync manual
curl -sk -X POST "https://gratiamesh.local/api/v1/knowledge/{id}/sync-rss" -b /tmp/gm.txt | jq .

# Git probe (colección git)
curl -sk -X POST https://gratiamesh.local/api/v1/knowledge/git-probe -b /tmp/gm.txt \
  -H 'Content-Type: application/json' -d '{"repo_url":"...","branch":"main"}'

# Graph: crear colección (POST /api/v1/knowledge con source_type=graph), luego nodos/aristas
curl -sk -X POST "https://gratiamesh.local/api/v1/knowledge/{id}/graph/nodes" -b /tmp/gm.txt \
  -H 'Content-Type: application/json' -d '{"name":"api-gateway","label":"Service"}'
curl -sk -X POST "https://gratiamesh.local/api/v1/knowledge/{id}/graph/traverse" -b /tmp/gm.txt \
  -H 'Content-Type: application/json' -d '{"start":"api-gateway","max_depth":3}'

# Métricas graph
curl -sk https://gratiamesh.local/metrics | grep graph_
```

**Tests:** `make port-forward-postgres` (k3s-dev) + `DATABASE_URL` + `make test` · E2E: `make port-forward-api` + `make frontend-embed test-e2e`

---

## Endpoints destacados (referencia)

| Método | Ruta | Notas |
|--------|------|-------|
| GET | `/api/v1/dashboard/stats` | KPIs admin |
| GET | `/api/v1/dashboard/activity` | Recent Activity |
| GET | `/api/v1/llm/{id}/usage` | Actividad por LLM |
| GET | `/api/v1/llm/{id}/references` | Agentes/knowledge enlazados |
| GET | `/api/v1/users/{id}/usage` | Actividad chat por usuario |
| POST | `/api/v1/knowledge/{id}/sync-s3` | Sync S3 |
| POST | `/api/v1/knowledge/{id}/sync-drive` | Sync Drive |
| POST | `/api/v1/knowledge/{id}/sync-git` | Sync Git |
| POST | `/api/v1/knowledge/{id}/sync-web` | Crawl web |
| POST | `/api/v1/knowledge/{id}/sync-rss` | Sync RSS feed (202, worker) |
| DELETE | `/api/v1/knowledge/{id}/documents/{docId}` | Borrar documento + encolar reindex (202) |
| POST | `/api/v1/knowledge/git-probe` | Probe repo Git |
| POST | `/api/v1/knowledge/web-probe` | Probe seed URL |
| POST | `/api/v1/knowledge/rss-probe` | Probe RSS feed URL |
| POST | `/api/v1/knowledge/microsoft365-probe` | Probe SharePoint Graph |
| POST | `/api/v1/knowledge/{id}/sync-microsoft365` | Sync SharePoint manual |
| GET/POST | `/api/v1/knowledge/{id}/graph/nodes` | Listar / crear nodos (graph) |
| GET/PUT/DELETE | `/api/v1/knowledge/{id}/graph/nodes/{node_id}` | CRUD nodo |
| GET/POST | `/api/v1/knowledge/{id}/graph/edges` | Listar / crear aristas |
| DELETE | `/api/v1/knowledge/{id}/graph/edges/{edge_id}` | Borrar arista |
| POST | `/api/v1/knowledge/{id}/graph/traverse` | BFS desde nodo (probe/admin) |
| GET | `/api/v1/knowledge/{id}/graph/mutations` | Historial mutaciones async |
| POST | `/api/v1/knowledge/{id}/graph/mutations/{mid}/retry` | Reintentar mutación failed |
| POST | `/api/v1/agents/{id}/run` | Ejecución agente (+ usage en log) |
| POST | `/v1/responses` | OpenAI Responses API — recommended (LLM + native agents) |
| POST/GET/DELETE | `/v1/conversations` | Conversation state for Responses |
| POST | `/v1/chat/completions` | OpenAI-compatible legacy (Bearer API key o sesión) |

OpenAPI runtime: https://gratiamesh.local/openapi.json · Swagger: https://gratiamesh.local/docs

---

## Documentación relacionada

| Doc | Contenido |
|-----|-----------|
| [`AGENTS.md`](AGENTS.md) | Guía para sesiones AI / convenciones dev |
| [`ARCHITECTURE.md`](ARCHITECTURE.md) | Decisiones de arquitectura |
| [`docs/KNOWLEDGE_SOURCES_PLAN.md`](docs/KNOWLEDGE_SOURCES_PLAN.md) | Roadmap conectores knowledge |
| [`docs/GRAPH_MEMORY_PLAN.md`](docs/GRAPH_MEMORY_PLAN.md) | Graph memory MVP (PG property graph) |
| [`docs/MICROSOFT365_KNOWLEDGE_IMPLEMENTATION.md`](docs/MICROSOFT365_KNOWLEDGE_IMPLEMENTATION.md) | SharePoint / M365 sync (Graph API) |
| [`docs/LLM_PROVIDERS_PLAN.md`](docs/LLM_PROVIDERS_PLAN.md) | Proveedores LLM / Bifrost |
| [`docs/OPERATIONS.md`](docs/OPERATIONS.md) | Runbooks, DLQ, métricas |
| [`docs/PLATFORM_ASSISTANT.md`](docs/PLATFORM_ASSISTANT.md) | Copiloto admin + catálogo `gm_*` |
| [`PARITY_REPORT.md`](PARITY_REPORT.md) | Paridad vs SofIA v1 (informe base 2026-05-12) |
