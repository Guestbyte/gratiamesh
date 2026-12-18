# GratiaMesh — Completado (archivo)

> **Closed** items moved from the active backlog.  
> **Active:** [`TODO.md`](../PUBLIC_ROADMAP.md) · **Diferido:** `TODO_DEFERRED.md` (privado) · **Estado runtime:** [`STATUS.md`](../STATUS.md)

**Rule:** when closing a block in `TODO.md`, move a summary here (table + commit if any). Do not duplicate long plans — link to the plan.

---

## Tools runtime A–C — closed 2026-11-17

| Item | Note |
|------|------|
| **A — Doom-loop usable** | `doom_loop_threshold` in agent editor (Run budget); flag `doom_loop` in run trace; badge Operate → Runs · commit `663e22f1` |
| **B — Invocaciones cross-session** | Console `/admin/operate/invocations` sobre `GET /api/v1/tool-invocations` · commit `e24beb92` |
| **C — Allow/deny per agent** | Migration **00115** `agents.tool_policy`; filtro en `BuildToolset`; UI allow/deny; preset exam-mode · commit `e24beb92` |
| **Deployment** | `main` + `make vps-compose-deploy` → `https://gratiamesh.com` (v0.9.0) |
| **Deferred** | Bandeja HITL Operate / confirmation in chat thread; **agent blueprints** (duplicate via `?from=`); egress FQDN; gVisor/Kata |
| **Verification** | Tests Go `guardrails`/`agentrun`; smoke API local+VPS; UI manual staging |

---

## Agent run-detail — detective desktop R4/R9 — closed 2026-10-11

| Item | Note |
|------|------|
| UI / API | `/admin/operate/runs`, `GET /api/v1/agent-runs`, `GET /api/v1/agent-runs/{id}/trace`; authenticated owner runs only |
| Traza | Migration 00098; tools y knowledge hits con args/result truncados y secretos redactados; error classification; conservative DB limit |
| Verification | Focused Go suites pass with `-p 1`; `server` package compiles; Astro build 53 pages; Playwright `operate-runs.spec.ts` passes with 1 worker · real failure smoke not performed |
| Plan | [`PLAN_PRODUCTION_READINESS.md`](PLAN_PRODUCTION_READINESS.md) G-2 |

---

## tsvector — third RRF FTS branch — closed 2026-10-11

| Item | Note |
|------|------|
| `SearchHybridChunks` | Added branch PostgreSQL FTS con `tsvector` generated (`simple`), GIN y `ts_rank_cd` en RRF junto a pgvector + pg_trgm · migration 00097 |
| Verification | Tests de ID exacto fuera de pools dense/trigram y empty lexical branch; `go test -p 1` en `vectorrepo` + `retrieval` pasa con Postgres · API smoke not performed |
| Plan | [`PLAN_TSVECTOR_RRF.md`](PLAN_TSVECTOR_RRF.md) |

---

## MEM-0 — platform MCP key only to own runners — closed 2026-10-07

| Item | Note |
|------|------|
| `X-Gratia-MCP-Key` no longer sent a external MCP servers / remote sandboxes by URL | `internal/tools/mcp_auth.go` · rule: operator runner (`http`, `:8080`, `*.<ns>.svc[.cluster.local]`), `GRATIA_MCP_PLATFORM_KEY_HOSTS`, o `config.auth_type=gratia_key`; otherwise fail-closed · commit `c049315e` |
| MCP client without redirects | Go forwards own headers en 302/307/308 cross-host (verified by QA) |
| Verification | unit + test e2e `MCPTool→callMCPTool` contra Postgres · smoke en stack bare (external without key, `gratia_key` con clave, 307 not followed) · QA independiente (4 SHOULD-FIX resolved) |
| Plan | [`PLAN_AI_MEMORY.md`](PLAN_AI_MEMORY.md) §7.1 / §12 (MEM-1…7 siguen propuestas) |

---

## Reasoning effort (LLM + Agent + request passthrough) — closed 2026-10-11

| Item | Note |
|------|------|
| `reasoning_effort` en LLM + Agent (agent > LLM > omit; NULL ≠ `none`) | Implementado (mig `00053`, `llmgateway`, UI v2 models/agents) |
| Smoke manual (2026-10-05) | ✅ contra OpenRouter `openai/gpt-oss-20b`: low=289 vs high=718 completion tokens (identical prompt) — effort reaches upstream; agent override `none` → 400 upstream ("Reasoning is mandatory") — override effective |
| Follow-on finding | Corregido: `reasoning` from body takes precedence en el path `agent:` streaming/no-streaming; sin body keeps agent > LLM · tests focalizados · commit `82d7ccb5` |

---

## Security (audit 2026-07-16)

*Report:* [`audits/security-audit-2026-07-16.md`](audits/security-audit-2026-07-16.md)

### Critical + High

| Item | Ref | Commit / nota |
|------|-----|---------------|
| Auth + `requireAdmin` en `/v1/providers*` | C1 | `57049a49` |
| Admin-only users; do not accept `role` from non-admin | C2 | `57049a49` |
| Strip `passwordHash` en login | C3 | `57049a49` |
| Fail-closed `JWT_SECRET` empty/weak | C4 | `57049a49` (Helm placeholders → H7 deferred) |
| `requireSessionOwner` chat | H1 | `788f875c` |
| Admin en `/api/v1/admin/background-jobs*` | H2 | `788f875c` |
| Redactar `apiKey` en `GetLLM` | H3 | `788f875c` |
| Catalog mutations admin only; register without self-signup | H5 | ✅ |
| SSRF unificado (`internal/ssrf`) | H6 | ✅ (+ M8 webcrawl) |
| Gate `/metrics`; health/ready limpio | H8 | ✅ |
| Cookie `Secure`; no `access_token` JSON browser por defecto | H9 | ✅ |

### Medium (closed)

| Item | Ref | Note |
|------|-----|------|
| Rate limit login/register + cookie | M1 | `57049a49` |
| Login rechaza `enabled=false` | M2 | ✅ |
| Security headers (CSP, XFO, HSTS, nosniff) | M5 | ✅ |
| Redactar passwords datasources | M6 | ✅ |

H4 (seed `root`/`root`) y H7 (Helm secrets/Ingress) → TODO_DEFERRED.md (privado) §6.

---

## Contexto gobernado / FinOps / Guardrails

| Item | Plan | Note |
|------|------|------|
| Motor `token_quota` (user ∧ agent ∧ llm, periodos) | FINOPS + GUARDRAILS G1 | ✅ |
| UI Settings + overrides Users/Agents/LLMs | FINOPS §3 | ✅ |
| `spend_cap` + `max_retries` per run (`agents.run_budget`) | GUARDRAILS G1.6 | ✅ migration **00032** |
| `require_rag_citation` post-response | GUARDRAILS G2 | ✅ + preset education |
| `rate_limit_per_minute` HTTP | middleware | ✅ anonymous IP+path; valid session limited per user (2026-12-18) |

G1.6 detail: in-run counters en `SupervisorGraph`, metric `gratiamesh_guardrail_blocks_total`, preset `presets/enterprise/guardrails.run-budget.yaml`, UI Agents. Tests: `TestSupervisorLeafMaxLLMCallsStops`, `TestSupervisorLeafSpendCapStops`, `TestRequireRAGCitationWithoutHits`.

---

## Internal extraction / async knowledge

| Item | Plan | Note |
|------|------|------|
| Fase 1 toggle + per-knowledge + re-extract | PLAN_EXTRACTION_INTERNAL §1 | ✅ |
| Fase 2 Office parsers | §2 | ✅ |
| Fase 3 PDF pdfcpu + OCR Bifrost | §3 | ✅ |
| Fase 4 ops Tika opcional | §4 | ✅ |
| Fase 5a/5b imagen + RAG md + upload async | §5 | ✅ |
| Fase 5c OCR cost caps | §5c | ✅ |
| Reindex all async + PDF escaneado `pdftoppm` | follow-up | ✅ |
| Delete doc → enqueue `ReindexKnowledgeJob` | worker offload | ✅ `e5abbea0` |
| Sync RSS manual + schedule | worker offload | ✅ `e5abbea0` + mig 00036 |
| MIME router `extraction_mode=auto` (core) | PLAN_EXTRACTION_MIME_ROUTER | ✅ parcial 2026-08-23 · `00044` + RouteAuto + skipped + UI; pause/ticker ⬜ |

## Data Intelligence / golden corpus (docs + fixtures)

| Item | Note |
|------|------|
| Corpus golden Acme (+ PII/glosario inventarios) | ✅ `fixtures/golden/` · [`PLAN_GOLDEN_DATASETS.md`](PLAN_GOLDEN_DATASETS.md) · mirror Seaweed `s3://gratia/golden/` |
| Plan discovery / Data Intelligence | ✅ I1–I4 (2026-08-23) · [`PLAN_KNOWLEDGE_DISCOVERY.md`](PLAN_KNOWLEDGE_DISCOVERY.md) · promote Gold + agent catalog ids · I4+ **records OLTP** [`PLAN_DATA_PRODUCT_RECORDS.md`](PLAN_DATA_PRODUCT_RECORDS.md) ✅ · **DI+DP candidates (planned)** [`PLAN_DATA_INTELLIGENCE_DP.md`](PLAN_DATA_INTELLIGENCE_DP.md) · Parquet/DuckDB analytics ⬜ |

---

## Observabilidad LangSmith / OTEL

| Item | Note |
|------|------|
| Export OTLP via `LANGSMITH_*` | ✅ `09ae8011` |
| Threads: `langsmith.metadata.thread_id` / `session_id` (no `trace.session_id`) | ✅ `29de9fae` |
| Spans agente: retriever / tool / delegate / bifrost + usage tokens | ✅ `29de9fae` |
| Mute `scheduled_task` (opt-in `GRATIA_TRACE_SCHEDULED_TASKS`) + skip HTTP GET | ✅ `29de9fae` |
| Headers/body thread en `/v1/chat/completions` + resource metadata path | ✅ |

Docs: [`OPERATIONS.md`](OPERATIONS.md) §1.1.

---

## Platform api/worker / Helm

| Bloque | Estado |
|--------|--------|
| Split `GRATIA_ROLE` R1–R13 (api no jobs / worker without HTTP; gRPC health; NetworkPolicy; smoke kill) | ✅ (R12.1 `integration` tests and R12b prod smoke → active/deferred per [`TODO.md`](../PUBLIC_ROADMAP.md)) |
| KEDA/HPA K1–K3 (opt-in values) | ✅ |
| Dockerfile multi-rol api/worker W1–W8 (build + Helm render + sizes) | ✅ |
| C2 / C2.b worker sin UI embebida | ⛔ descartado (Δ ~1 MB; no vale la pena) |
| C6.a/b pgxpool env + Prometheus metrics | ✅ |
| C6.c reindex advisory lock + job LISTEN fuera de `pgxpool` (conn dedicada; 0.8.5) | ✅ |
| C10.a DuckDB real (`duckdb` build tag) | ✅ |
| Auth audit register/logout | ✅ |
| Logging Sentry (`SENTRY_DSN`) | ✅ 2026-07-04 |
| UC-02 G0 1ª clase RAG citado | ✅ |
| Datasources GIT probe (TEST) | ✅ |

Partial closure pending (W9/W10 import k3s, C10.b E2E DuckDB, R12.1) → active backlog or deferred, not here.

---

## Tool-declaring clients (RooCode) — code

Fixes A/B/C + system prompt `code-assistant` (2026-07-02): fill empty `attempt_completion` args, empty compaction, `ensureAgentCompletionTool`. **Prod verification / streaming path** remains in [`TODO.md`](../PUBLIC_ROADMAP.md) P1.

---

## OpenAI Responses API nativa (W1–W4)

| Item | Note |
|------|------|
| `POST/GET/DELETE /v1/responses` | LLM passthrough Bifrost + agentes nativos Eino |
| `POST/GET/DELETE /v1/conversations` | Historial server-side + `previous_response_id` |
| FinOps `token_quota` | Mismo pool que chat completions |
| Playground `/llms` tab | Migrado a `POST /v1/responses` (embed dist) |
| Tests | `make test` (handlers + `internal/responses`) · `e2e/responses*.spec.ts` |

Commits: `168bb85a` (W1–W4 backend+frontend fuente) · `7f52c438` (embed dist playground)

Plan: [`PLAN_RESPONSES_API.md`](PLAN_RESPONSES_API.md) · manual: [`PLAYGROUND_RESPONSES_MANUAL_TEST.md`](PLAYGROUND_RESPONSES_MANUAL_TEST.md)

> Tras cambios en `gratia-frontend/src/` o `public/lib/`: `make frontend-embed` (**Node ≥ 22.12**).

---

## MCP PoC / Demo — Fase 1 runtime (2026-08-22)

| Item | Plan | Note |
|------|------|------|
| PG audit `tool_invocations` | [`PLAN_DEMO_AGENT_TOOLS`](SANDBOX_PLAN.md) §1.1 | ✅ migration **00041**; args SHA-256 hash |
| Logs MCP estructurados (`event=call\|done`) | §1.2 | ✅ `internal/tools/mcp.go` |
| Tests unitarios MCP client (mock HTTP) | §1.3 | ✅ `internal/tools/mcp_test.go` |
| Propagation `agent_id` / `run_id` / `session_id` | §1.5 | ✅ `agentrun` + handlers agent/chat/responses |
| Doom-loop detection | §1.7 · NN 26 | ✅ `doom_loop_threshold` en `run_budget` (default 0=off); metric `gratiamesh_agent_doomloop_detected_total`; tests `tool_loop_test.go`, `supervisor_doom_loop_test.go` |
| UI invocaciones cross-session (1.6) | §1.6 | ⬜ deferred Fase 3 (playground covers current turn) |

Fases −1/0 PoC Echo: ver mismo plan · seed `dev-baseline.json` · tests `poc_echo_orchestration_test.go`.

## Platform sandbox + UI v2 + hardening (2026-08-24…25)

| Item | Note |
|------|------|
| Operator Undeploy + clean delete K8s | ✅ |
| Go prebuilt image `gratiamesh-mcp-go` + cache hash comandos | ✅ local (`make mcp-go-image`) |
| Logs tools/call parity Node/Go (= Python args+result) | ✅ |
| Seed `workload` / `fibonacci` / `fetch_post` multi-lang | ✅ |
| CLI sandbox ops | ✅ |
| UI v2 shell + sandboxes/playground/discover/… | 🟡 in progress · [`gratia-frontend/docs/UI_PLAN.md`](../gratia-frontend/docs/UI_PLAN.md) |
| UI v2 i18n chrome (home/hubs/lists/sandboxes/playground) + E2E locale/confirm | ✅ `a09bce3f` · `f3aa49f5` · ⬜ formularios profundos |
| Publish-key constant-time + fail-closed + Secret mount | ✅ |
| Pod securityContext / RO rootfs / emptyDir `/tmp` | ✅ |
| NetworkPolicy ingress API-only (+ egress DNS/API/HTTPS) | ✅ |
| Auth `POST /mcp` (`X-Gratia-MCP-Key`, mismo Secret que publish) | ✅ |
| Cap `source_code` 128 KiB + timeout max 120s (API + runners) | ✅ |
| Sin traceback en JSON de error Python MCP | ✅ |
| UI timeout max 120s (admin + v2 sandboxes) | ✅ |
| `script_policy` + `egress` en create/edit sandbox | ✅ |
| Validador estructural `script_policy` + `POST …/commands/validate` + feedback UI | ✅ |
| MCP admin gate `mcp_servers.config.allowed_tools` | ✅ |
| Egress host allowlist (FQDN) | ⏸ postponed [`SANDBOX_PLAN`](SANDBOX_PLAN.md) §13.4.1 |
| gVisor / Kata | ⬜ future phases [`RUNTIME_SANDBOXING_PLAN`](RUNTIME_SANDBOXING_PLAN.md) |

Docs ops: [`SANDBOX_ADMIN.md`](SANDBOX_ADMIN.md) · plan fases: [`SANDBOX_PLAN.md`](SANDBOX_PLAN.md) §14.

**Status:** runner hardening arc **closed locally** (2026-08-25). Residual no bloqueante: egress FQDN ⏸ · gVisor/Kata ⬜.

---

## MCP PoC / Demo — Phase 2 ✅ (2026-08-22)

| Item | Note |
|------|------|
| Sandbox `demo-sandbox` + pod MCP dedicado | ✅ |
| Comandos `demo_events`, `demo_attractions` | ✅ |
| Agente `demo-events` (Demo Tourism) | ✅ |

**Next:** UI v2 i18n formularios + E2E breadth · luego [`SANDBOX_PLAN.md`](SANDBOX_PLAN.md) Fase 4 (KEDA / workflows) o Fase 5 (MCP externo) · gVisor/Kata. Pack Demo extra no priorizado. **Hardening sandboxes cerrado** (P0–P2 + policy validate + MCP gate ✅ local, 2026-08-25).

## MCP PoC / Demo — Phase 3 polish (2026-08-22)

| Item | Note |
|------|------|
| Monaco editor (command source, schema, test args, tool JSON) | ✅ `public/lib/ui/code-editor.js` |
| Sync MCP tool al editar command | ✅ `sandbox_tool_sync.go` + respuesta `syncedTools` |
| Filtro invocations por MCP server | ✅ `ToolInvocationsPanel` |
| E2E `/admin/sandboxes` | ✅ `e2e/sandboxes.spec.ts` |
| Docs admin + `sandboxes.config` | ✅ [`docs/SANDBOX_ADMIN.md`](docs/SANDBOX_ADMIN.md) |
| Smoke prod k8s (`gratiamesh.prod.local`) + operator enable | ✅ NetworkPolicy ipBlock + deploy validado |
| Tests operator Deploy/Stop/Restart/Logs (fake clientset) | ✅ `internal/sandbox/operator/k8s_test.go` |

| Item | Note |
|------|------|
| Operator K8s (`GRATIA_SANDBOX_OPERATOR=k8s`) | ✅ `internal/sandbox/operator` + Helm RBAC + runtime load % |
| API deploy/stop/restart/logs + test command | ✅ status `deploying`/`running`/`failed` |
| List tool invocations | ✅ `GET /api/v1/tool-invocations` + tab admin |
| Admin UI `/admin/sandboxes` | ✅ CRUD sandbox/command, publish, deploy modal, wizard MCP tool, test, Actions dropdown |
| Filtros sandboxes + tools | ✅ name, status, published; type, enabled, MCP server |
| `def execute` validation on commands | ✅ create/update sandbox command |
| Playground scroll sesiones | ✅ |
| PoC Echo prompts (add + fetch_post obligatorio) | ✅ seed `dev-baseline.json` |

**Pending post Demo Phase 3:** ninguno bloqueante · plataforma sandbox + **hardening closed** ✅ local · siguiente = UI v2 parity/E2E · luego SANDBOX_PLAN Fase 4/5 / gVisor.

---

## Refactor wave 1 — file splits + dead code (2026-08-22)

| Item | Note |
|------|------|
| Dead code `src/lib/chat/*` | ✅ −1.835 LOC |
| `httpx.ParsePagination` + graph `WriteJSON` | ✅ |
| Split `supervisor.go` → guardrails/router/leaf | ✅ + `tool_loop.go` |
| Split `knowledge_graph.go` → 6 ficheros | ✅ |
| Playground → `public/lib/playground/page.js` | ✅ |

Plan: `.omo/plans/gratiamesh-refactor-plan.md` · **Paralelo con Demo Fase 2** · wave 2a (helpers + E2E) ✅ · split completo item 6 ⬜.

---

## Refactor wave 2a — knowledge helpers (2026-08-22)

| Item | Note |
|------|------|
| `pgField` / `pgTime` / `formatDurationSecs` → `common.js` | ✅ reusable on other pages |
| `knowledge/page.js` | ✅ split en `public/lib/admin/knowledge/*` + `common.js`; `sandboxes/*`, `chat-markdown.js`, settings partials |
| E2E `knowledge-detail.spec.ts` | ✅ docs + reindex confirm + graph nodes tab |

---

## Platform assistant CRUD extended (2026-08-25)

| Item | Note |
|------|------|
| Tool groups `gm_*` CRUD + agent bind/set | ✅ `manage_groups.go` |
| Tags list / by-tag / set | ✅ `manage_tags.go` |
| Knowledge create/update/delete/sync/documents + get enriquecido | ✅ storage/vectores/grafo/cron |
| MCP get/create/update/delete | ✅ `manage_mcp.go` |
| Sandbox CRUD + publish/deploy/stop/restart | ✅ `manage_sandboxes.go` |
| Seed + docs | ✅ `dev-baseline.json` · `PLATFORM_ASSISTANT.md` · `STATUS.md` |
| Siguiente | FinOps quotas · OWL plataforma |

---

## Platform storage inspect (2026-08-25)

| Item | Note |
|------|------|
| `gm_list_buckets` / `gm_list_bucket` / `gm_bucket_stats` | ✅ SeaweedFS/S3 via `internal/storage` |
| Doc + seed | ✅ `PLATFORM_ASSISTANT` · `STATUS` |

---

## Context policy F0–F3 (2026-08-26)

| Item | Note |
|------|------|
| F0 sliding window (last N) + `ChatMemoryLimit` | ✅ `ListChatMessagesForModel` · supervisor |
| F1 `agents.context_policy` trim/prune/summary/RAG | ✅ `internal/agents/contextpolicy` · mig `00054` |
| F2 Tool RAG core + keyword top-k | ✅ `tool_retrieval` · assistant semantic |
| F3 `gm_compact_session` | ✅ `sessions.compact` |
| Plan + pendientes post-MVP | [`PLAN_CONTEXT_POLICY.md`](PLAN_CONTEXT_POLICY.md) §12 |

---

## Platform assistant on every deploy (2026-08-25)

| Item | Note |
|------|------|
| Boot `platformassist.Ensure` | ✅ tools `gm_*` + agente + grupos tras migraciones |
| Embedded catalog | ✅ `internal/platformassist/catalog.json` · `make sync-platform-assistant-catalog` |
| Without depending on `make seed` / OpenRouter | ✅ LLM opcional si ya existe en DB |
| Validated prod-local | ✅ `make prod-clean` → `make prod` → seed → smoke + chat/sandbox (2026-08-25) |

---

## Internal autoscaler — **plan closed (MVP fases 0–4 · 2026-08-27)**

| Item | Note |
|------|------|
| Phase 0 foundations | ✅ `operator.Scale`/`GetReplicas` · `DecideWorker` · mig `00055` · `autoscaling_events` |
| Fase 1 worker | ✅ cola+edad · `AutoscaleReconcileJob` · settings JSONB + UI kill-switch/dry-run · Helm SA/RBAC worker |
| Fase 2 sandbox | ✅ agg `tool_invocations` · `DecideSandbox` · `config.autoscaling` · scale-to-zero opt-in · UI Deploy · mig `00057` |
| Phase 3 API | ✅ `HTTPLoadSampler` · `autoscaling_live_signals` (mig `00058`) · `DecideAPI`/`ReconcileAPI` · mutual HPA exclusion on DEPLOY |
| Fase 4 hardening | ✅ Operate UI `/admin/operate/autoscaling` · `GET /api/v1/admin/autoscaling/events` · Prom `gratiamesh_autoscaling_*` · purge · runbook OPERATIONS |
| Tests | ✅ unit `Decide*` + policy · integration `Reconcile*DryRun*` (PG) · handlers/metrics · E2E Operate |
| Smoke | ✅ dry-run worker/sandbox/API · list events API · gauges Prom 24h |
| Plan | [`PLAN_INTERNAL_AUTOSCALER.md`](PLAN_INTERNAL_AUTOSCALER.md) — **MVP cerrado** |

**Aplazado (no bloquea cierre):** fase 5 vertical (requests/limits) — backlog FinOps, fuera de MVP.

---

## Admin assistant widget UI v2 (2026-08-26)

| Item | Note |
|------|------|
| Gate (admin + assistant ready + LLM) | ✅ FAB en `AdminLayout` · `GET /api/v1/platform/assistant` |
| Rich chat (sticky session, send, new conversation) | ✅ `public/lib/admin/assistant-widget.js` · `POST /agents/{id}/run` |
| Sesiones widget excluidas del Playground | ✅ `metadata.source=admin-assistant-widget` + filtro list |
| Image attachments | ✅ upload/attach; requires multimodal LLM (catalog `preferred_llm=kimi-k2.6`; `deepseek-v4-flash` text-only → 404) |
| Render Markdown (tablas/headings/code/lists) | ✅ renderer seguro `md()` en el widget · `x-html` |
| Tools/tokens/latencia ocultos en la vista | ✅ se procesan internamente, no se renderizan |
| E2E | ✅ `e2e/admin/assistant-widget.spec.ts` (4 passed) |
| Unit | ✅ `TestSessionMetadataSource` |
| Plan | [`ASSISTANT_WIDGET_PLAN.md`](ASSISTANT_WIDGET_PLAN.md) |

---

---

## End-user chat (MVP P0–P2 · 2026-08-27)

| Item | Plan | Note |
|------|------|------|
| Shell `/app` (layout propio, sesiones, composer SSE) | P0.1–P0.4 | ✅ `AppLayout` + `/app/index.astro` |
| Branding header + login | P0.5 | ✅ `GET /api/v1/branding` + `/app/login` |
| Redirect por rol + bloqueo `/admin` a user | P0.6 | ✅ login v1/v2 + `AdminLayout` |
| Adjuntos imagen | P0.7 | ✅ upload multipart + preview + `attachment_ids` |
| Alias API `/api/v1/chat/*` | D10 / P5.2 | ✅ `routes_chat.go` (sessions/messages/run/attachments) |
| E2E `/app` | P0.8 | ✅ `e2e/end-user-chat.spec.ts` |
| `users.preferences` + `PATCH /users/me` | P1.1–P1.2 | ✅ mig `00056` + `handlers/me.go` |
| UI `/app/settings` (tema/locale/agente default) | P1.3–P1.4 | ✅ hidrata desde servidor |
| Brand pack tokens + show_powered_by | P2.1–P2.4 | ✅ mig `00056` + public branding + admin Settings UI |

**Pendiente (post-MVP):** P3 auth producto (invites/self-register), P4 gobernanza (allowlist agentes), P5 convergencia `/v1/responses` / share / PWA.

---

## Prometheus + Grafana (#14 · MVP closed · 2026-09-07)

| Item | Note |
|------|------|
| Opt-in Helm Prom + Grafana | ✅ `observability.enabled` · `make observability-up` · scrape API+worker Bearer |
| Official dashboards (6) | ✅ Overview · Security & Audit · FinOps · Education · Data Engineer · Agent(+PublicOps) |
| PG RO + vistas | ✅ `gratia_metrics` · mig `00082`–`00084` · datasource provisionado |
| Ops alert seed (§3.6-B) | ✅ 9 rules Unified Alerting · ref `deploy/observability/rules/gratiamesh-platform-health.yml` |
| UX / password | ✅ Settings → Observability · admin-pass-sync · `make observability-grafana-reset-password` |
| Fresh-install parity | ✅ verify ConfigMap + live SQLite en `observability-up` |

Plan: [`PLAN_PROMETHEUS_GRAFANA.md`](PLAN_PROMETHEUS_GRAFANA.md). **Diferido:** F7 SSO-B · F8 SpendAnomaly · contact points Slack/webhook.

---

## Agent / model evaluation (MVP Epics 0–6 · 2026-09-05)

| Item | Plan | Note |
|------|------|------|
| Datasets versionados + publish JSONL/CSV | E0 | ✅ mig `00072–00073` · API `/api/v1/eval/datasets` |
| Eval suites + link agente | E1 | ✅ CRUD + `eval_suite_id` |
| Runs async + judges + summary/compare | E2–E3 | ✅ `KindEvalRun` · mig `00074` · compare same-suite |
| Schedule presets + soft gate | E4 / E6 | ✅ mig `00075` · `evalWarning` en agente |
| UI Operate + E2E | E5 | ✅ `/admin/operate/eval-*` · `e2e/admin/operate-eval.spec.ts` (6) |

Plan: [`PLAN_AGENT_EVALUATION.md`](PLAN_AGENT_EVALUATION.md). **Post-MVP:** target `llm`, judge catalog, continuous eval, CLI `eval run`.

---

## Job enqueue dedupe (`dedupe_key` · 2026-09)

| Item | Note |
|------|------|
| Column + partial index `pending\|running` | ✅ mig `00086_job_dedupe_key.sql` |
| `EnqueueBackgroundJobDedupe` + `jobqueue.EnqueueOpts.DedupeKey` | ✅ conflicto = no-op (`ID==0`) |
| Call sites webhook / S3 / extract | ✅ `webhook:{id}` · `s3:{kid}:{phase}` · `extract:{g}:{c}` |
| Tests | ✅ `jobqueue/enqueue_test.go` · `webhooks/dedupe_e2e_test.go` |

Plan: [`PLAN_JOB_DEDUPE.md`](PLAN_JOB_DEDUPE.md). Commit: `83c1ae51`.

---

## Tool HTTP keys + import conflict (API contract · 2026-09-07)

| Item | Note |
|------|------|
| Idempotency-Key `/t/{id}` | ✅ mig `00088` · commit `4de1a482` |
| Keys `tk_*` + caducidad + UI | ✅ mig `00089` · CRUD `/tools/{id}/http/keys` |
| Import `fail_on_conflict` | ✅ mig `00090` · 409 si plan.update nonempty |
| Import `If-Unmodified-Since` | ✅ watermark config → 412 |

---

## PostgreSQL 18 — upgrade + AIO + uuidv7 (2026-09-08)

| Item | Note |
|------|------|
| Imagen pin | ✅ `pgvector/pgvector:0.8.6-pg18` (PG **18.6**) |
| Mount | ✅ `/var/lib/postgresql` (PG18+ docker requirement) |
| AIO (fase B) | ✅ `postgres.ioMethod=worker` → `SHOW io_method` = worker |
| uuidv7 (fase C) | ✅ mig `00091` defaults en chat/usage/chunks/audit/tool_invocations |
| Docs | ✅ `PLAN_POSTGRES_18` · `OPERATIONS` § AIO · chart/DEPLOY/STATUS |
| Tests | ✅ `TestUUIDV7Defaults` · db · vectorrepo · claim/reclaim |

Plan: [`PLAN_POSTGRES_18.md`](PLAN_POSTGRES_18.md).

---

## UI Console wave — brand + avatars + agent editor + widget (2026-09-09…10)

| Item | Note |
|------|------|
| Brand "Silk Moth" | ✅ paleta miel/ocre en `--g2-*` (light+dark, WCAG AA) + IBM Plex · `2058e147`, `b29a4b19` |
| Avatares agentes/LLMs | ✅ SeaweedFS + `GET/POST/DELETE /api/v1/{agents,llm}/{id}/avatar` · mascota fija en `gratia-assistant` · `3c2658f2`, `963e5524`, `9577eaa2` |
| Dedicated agent editor | ✅ `/admin/build/agents/edit?id=…` 2 columns, single URL, dirty tracking · E2E `agent-edit.spec.ts` · `f3c6c1e5` |
| Widget asistente | ✅ resize con grip persistido + fullscreen + avatar · `9118472d`, `b52d68fc`, `f2b0f5b6` |
| Session expired → login `?next=` | ✅ interceptor 401 global + banner login · `95ef6228` |
| DLQ page removed (fold en Jobs) | ✅ redundante (misma API, menos acciones); links → `/admin/operate/jobs?status=failed` + redirect 302 + `?status=` deep-link · `d2b68be3` |
| Jobs double-marshal fix | ✅ enqueuers pasan struct/map (no `[]byte`) · `0c019164` |

---

## Fuzzing / property testing F1–F2 (2026-10-04)

| Superficie | Entregado | Verification |
|---|---|---|
| Chat protocol | `testing/quick` + transcript sanitization fuzz target | 1,000 deterministic iterations + Go fuzz campaign |
| MIME / Tika | Case-insensitive MIME routing, UTF-8 text extractor and Tika responses | deterministic property + fuzz with binary/HTTP error responses |
| Jobs | Stable bounded default priority | 1,000 deterministic iterations + Go fuzz campaign |
| Integration | `make fuzz`; `test-all` includes target | Go suite, build, and vet verified |

No new dependencies or runtime changes. Remaining F3+ plan items were out of scope for this wave. Plan: [`PLAN_FUZZING_PROPERTY_TESTS.md`](PLAN_FUZZING_PROPERTY_TESTS.md).

---

## Archive history

| **2026-09-10** | UI Console wave (brand Silk Moth · avatares agentes/LLMs · editor agentes dedicado · widget resize/fullscreen · DLQ page removed) |
| **2026-09-08** | PostgreSQL 18 fases A–C (pin + AIO + uuidv7 defaults) |
| **2026-09-07** | Tool HTTP tk_* + import fail_on_conflict / If-Unmodified-Since |
| **2026-09-07** | PUT/PATCH convention + job dedupe archive in CONTRIBUTING / TODO_DONE |
| **2026-09-07** | Roadmap #14 Prometheus+Grafana MVP cerrado |
| **2026-08-18** | Responses API W1–W4 archived in `TODO_DONE` |
| **2026-08-26** | Autoscaler interno fases 0–3 |
| **2026-08-27** | Autoscaler interno MVP cerrado (fase 4 + tests/smoke verificados) |
| **2026-08-26** | Admin assistant widget UI v2 |
| **2026-08-27** | End-user chat MVP P0–P2 + alias API `/chat` |
| **2026-09-05** | Agent/model evaluation MVP (Epics 0–6) |