# Plan: gestión de webhooks (inbound HMAC → agente; outbound firmado)

> **Documento vivo (modo D).** Diseño e investigación primero; se actualiza en cada decisión o corte de implementación.  
> **Primer corte (modo A):** solo **inbound**. Outbound queda **planeado en detalle** (§7–§8), sin código hasta promoción explícita.  
> **Estado:** plan funcional (2026-08-26) · **Backlog:** [`TODO_DEFERRED`](private/docs/TODO_DEFERRED.md) §2 “Hooks System” · **No está** en roadmap público #1–#6.  
> **Complejidad primer corte:** `M` / ~300–500 LOC (+ migración + UI mínima) / riesgo **alto** / `handlers`+`jobs`+`auth`+UI  
> **Complejidad outbound (planeado):** `L` / ~500–1k LOC / riesgo **alto** / jobs+ssrf+admin UI

**Relacionados:** [`PLAN_AGENT_IDENTITY.md`](PLAN_AGENT_IDENTITY.md) (modo autónomo / `ga_*`) · [`SANDBOX_PLAN.md`](SANDBOX_PLAN.md) (`POST /hooks/{trigger_id}` → workflows, diferido) · [`BACKGROUND_JOBS_QUEUE_PLAN.md`](BACKGROUND_JOBS_QUEUE_PLAN.md) · [`DATA_AGENT_PLAN.md`](DATA_AGENT_PLAN.md) (refresh event-driven) · [`GITOPS_PLAN.md`](GITOPS_PLAN.md) (webhook push opcional) · [`PARITY_REPORT.md`](../PARITY_REPORT.md) Guardrail D7 (POC: sin webhook engine)

---

## 0. Decisiones cerradas

| # | Decisión | Valor | Fecha |
|---|---------|-------|-------|
| D1 | Artefacto de trabajo | Documento vivo (`docs/WEBHOOKS_PLAN.md`); actualizar siempre antes/durante código | 2026-08-26 |
| D2 | Primer corte | **Solo inbound** HMAC → agente async | 2026-08-26 |
| D3 | Outbound | Planeado en detalle en este doc; **no implementar** en el primer corte | 2026-08-26 |
| D4 | Workflows / `workflow_triggers` | Fuera de alcance V1; reutilizar convención de URL cuando existan workflows | 2026-08-26 |
| D5 | Respuesta HTTP inbound | Siempre **202 Accepted** + enqueue; nunca bloquear en el grafo LLM | 2026-08-26 |
| D6 | Actor del run inbound | **Stub autónomo:** metadata `acting_mode=autonomous`; `user_id` = sponsor del agente o `created_by` del trigger solo como placeholder NOT NULL; migrar a `ga_*` / NHI (#3) sin cambiar el contrato del hook | 2026-08-26 |
| D7 | Motor de plantillas V1 | Solo `{{body}}`, `{{body_json}}` (si JSON válido), `{{header:Name}}` + `system_prefix` opcional; **sin** JSONPath ni `text/template` (JSONPath = 1b si UC) | 2026-08-26 |
| D8 | Eventos outbound V2 día 1 | `agent_run.completed`, `agent_run.failed`, `knowledge.reindex.finished`; `background_job.failed` y resto = ampliación posterior | 2026-08-26 |
| D9 | UI webhooks | `/admin/operate/webhooks` (pestañas inbound / outbound cuando exista Fase 2); deep-link desde ficha de agente = mejora posterior | 2026-08-26 |
| D10 | Firma inbound V1 | Solo esquema Gratia (`X-Gratia-Signature` + `X-Gratia-Timestamp`); adapters GitHub/GitLab (`X-Hub-Signature-256`, etc.) = **1b** si UC | 2026-08-26 |
| D11 | UX admin | §13 confirmado (A) · implementado | 2026-08-27 |

*Grill V1 + UX cerrado (D1–D11). Fase 1 inbound integrada 2026-08-28.*

---

## 1. Objetivo de producto

GratiaMesh como **plataforma de contexto gobernado** necesita un puente HTTP estándar con el mundo exterior:

1. **Inbound:** un sistema externo (GitHub, GitLab, Slack, Airflow, dbt, Stripe, …) hace `POST` a una URL de GratiaMesh; tras verificar HMAC, se dispara un **agente** con un prompt (o, más adelante, comando/tool) derivado del payload.
2. **Outbound (Fase 2+):** un evento interno (run completado, reindex finished, …) provoca un `POST` firmado a una URL del cliente, con reintentos y DLQ.

No es el microservicio SofIA `hooks` (runner K8s de imágenes). No es “subscriptions” SofIA (cron→URL, executor stub). Es un **webhook engine** de primera clase, alineado a cola PG + identidad de agente.

---

## 2. Investigación — estado actual (2026-08-26)

### 2.1 Qué existe hoy

| Pieza | Estado | Ruta / símbolo |
|-------|--------|----------------|
| Motor webhooks / HMAC payload | **Ausente** | — |
| Cola + DLQ | ✅ | `gratia.background_jobs`, `internal/jobs`, `DLQMiddleware` |
| Agent run async | ✅ | `POST /api/v1/agents/{id}/run` `async:true` → `agentrun.ScheduleAsyncRun` → `KindAgentRun` |
| Poll de run | ✅ | `GET /api/v1/agent-runs/{id}` |
| Auth usuario JWT / `sl_*` | ✅ | `internal/auth` |
| Auth agente `ga_*` / NHI | ❌ plan | Roadmap **#3** — [`PLAN_AGENT_IDENTITY.md`](PLAN_AGENT_IDENTITY.md) |
| Egress SSRF-safe | ✅ | `internal/ssrf` (`AssertSafeHTTPURL`, `SafeHTTPClient`) |
| Rate limit global | ✅ | `DynamicRateLimiter` — **salta** si hay cookie/Bearer válido (`validAuthTokenPresent`) |
| UI admin webhooks | ❌ | Solo mención histórica OpenSpec / SofIA |
| `POST /api/v1/hooks/{id}` | ❌ | Solo en [`SANDBOX_PLAN.md`](SANDBOX_PLAN.md) (→ workflow) |
| `tool_type=http` / invoke genérico | ❌ | Docs drift; schema tools ≠ executor HTTP |

### 2.2 Prior art en docs

| Doc | Relevancia |
|-----|------------|
| `PARITY_REPORT` §2.9 | POC: Guardrail **D7** = sin webhook engine / scheduler |
| `TODO_DEFERRED` §2 | “Hooks System (webhooks Fase 1)” — fuera de cola numerada |
| `SANDBOX_PLAN` | Hooks → workflow; `workflow_triggers.secret_hash`; no confundir con este plan |
| `PLAN_AGENT_IDENTITY` | Inbound autónomo = mismo modo que cron / MCP / `ga_*` |
| `DATA_AGENT_PLAN` | Refresh por evento (endpoint dedicado, idempotente) |
| `GITOPS_PLAN` §5.2 | Webhook push → import (Fase 3 si llega) |
| `DIFY_VS_GRATIAMESH` | Sobreestima “Custom HTTP/Webhook cubierto” — **no** refleja código |

### 2.3 Legacy SofIA (contexto, no portar)

- **hooks service:** orquestación K8s de contenedores Python — otro producto.
- **subscriptions:** tabla + admin API; executor `Not implemented yet`; sin HMAC ni SSRF.
- **scheduled_job `http`:** `requests.post(url)` crudo.

Paridad útil: outbound cron-firmado es lo que SofIA diseñó y no cerró; inbound→agente es **nuevo** en GratiaMesh.

---

## 3. Alcance por fases

| Fase | Nombre | Estado | Entrega |
|------|--------|--------|---------|
| **0** | Modelo + este doc | ✅ | Decisiones D1–D12 |
| **1** | **Inbound HMAC → agente** | ✅ implementado (2026-08-28) | CRUD trigger, endpoint público, deliveries, agent run async, UI `/admin/operate/webhooks` |
| **1a** | Tools `gm_*` del assistant | 🔲 pendiente | CRUD triggers, list/get deliveries, summary, `audit.Record` en mutaciones — ver §4.9 |
| **1b** | Acciones ricas inbound | ✅ parcial 2026-08-30 | `tool_invoke` sync → `tools.Invoke` · `agent_command` aún ⬜ |
| **2** | **Outbound** firmado + reintentos | 🔲 planeado §7–§8 | Subscriptions, delivery job, SSRF, DLQ, UI |
| **3** | Especializados | 🔲 opcional | Data-product refresh, gitops push (mismo patrón HMAC, workers distintos) |
| **4** | Hooks → workflow | 🔲 diferido | Unificar con `SANDBOX_PLAN` cuando existan workflows |

```mermaid
flowchart TB
  subgraph f1["Fase 1 — Inbound"]
    EXT["Sistema externo"] -->|"POST + HMAC"| EP["/api/v1/hooks/{id}"]
    EP --> VER["Verify HMAC + replay + rate limit"]
    VER --> DEL["webhook_deliveries"]
    DEL --> ENQ["ScheduleAsyncRun / AgentRunJob"]
    ENQ --> AG["Agente + tools del agente"]
  end

  subgraph f2["Fase 2 — Outbound (planeado)"]
    EVT["Evento plataforma"] --> MATCH["webhook_subscriptions"]
    MATCH --> JOB["WebhookDeliveryJob"]
    JOB --> SSRF["ssrf.SafeHTTPClient"]
    SSRF --> CB["URL del cliente + HMAC"]
  end
```

---

## 4. Fase 1 — Inbound (diseño detallado)

### 4.1 Modelo de datos (propuesto)

```sql
-- Pseudomigración Goose (nombre correlativo al implementar)

CREATE TABLE gratia.webhook_triggers (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name            TEXT NOT NULL,
    description     TEXT NOT NULL DEFAULT '',
    -- secret: plaintext solo al create/rotate; at rest = hash (mismo patrón que sl_*)
    secret_hash     TEXT NOT NULL,
    secret_prefix   TEXT NOT NULL,          -- e.g. whsec_ab12… para UI
    agent_id        UUID NOT NULL REFERENCES gratia.agents(id),
    action_type     TEXT NOT NULL DEFAULT 'agent_prompt'
                    CHECK (action_type IN ('agent_prompt','agent_command','tool_invoke')),
    -- agent_prompt: plantilla → message del run
    message_template TEXT NOT NULL DEFAULT '{{body}}',
    -- agent_command / tool_invoke: JSON de config (Fase 1b; V1 puede exigir agent_prompt)
    action_config   JSONB NOT NULL DEFAULT '{}',
    enabled         BOOLEAN NOT NULL DEFAULT true,
    -- anti-abuso
    max_body_bytes  INT NOT NULL DEFAULT 262144,  -- 256 KiB
    rate_limit_per_minute INT NOT NULL DEFAULT 60,
    ip_allowlist    INET[] NULL,                 -- NULL = any
    -- metadata
    created_by      UUID REFERENCES gratia.users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (name)
);

CREATE TABLE gratia.webhook_deliveries (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    trigger_id      UUID NOT NULL REFERENCES gratia.webhook_triggers(id) ON DELETE CASCADE,
    -- Idempotencia: header X-Gratia-Idempotency-Key o hash(body)+timestamp window
    idempotency_key TEXT NOT NULL,
    status          TEXT NOT NULL DEFAULT 'accepted'
                    CHECK (status IN ('accepted','rejected','running','succeeded','failed')),
    http_status     INT,                       -- status que devolvimos al caller (202/401/…)
    request_headers JSONB NOT NULL DEFAULT '{}',
    request_body    BYTEA,                     -- o TEXT; truncar si enorme
    error_message   TEXT,
    agent_run_id    UUID,                      -- FK lógica a agent_runs
    received_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at    TIMESTAMPTZ,
    UNIQUE (trigger_id, idempotency_key)
);

CREATE INDEX ON gratia.webhook_deliveries (trigger_id, received_at DESC);
```

**Secrets:** prefijo `whsec_`; almacenar solo hash (SHA-256 o Argon2id ligero); rotación invalida el anterior; plaintext en respuesta de create/rotate **una vez**.

### 4.2 API

| Método | Ruta | Auth | Descripción |
|--------|------|------|-------------|
| `POST` | `/api/v1/hooks/{id}` | **HMAC** (no JWT) | Recibe evento → 202 |
| `GET` | `/api/v1/webhooks/triggers` | Admin/JWT | List |
| `POST` | `/api/v1/webhooks/triggers` | Admin | Create (+ secret plaintext) |
| `GET` | `/api/v1/webhooks/triggers/{id}` | Admin | Get (sin secret) |
| `PATCH` | `/api/v1/webhooks/triggers/{id}` | Admin | Update plantilla/agent/enabled |
| `POST` | `/api/v1/webhooks/triggers/{id}/rotate-secret` | Admin | Nuevo secret |
| `DELETE` | `/api/v1/webhooks/triggers/{id}` | Admin | Soft o hard delete |
| `GET` | `/api/v1/webhooks/triggers/{id}/deliveries` | Admin | Historial |
| `GET` | `/api/v1/webhooks/deliveries/{id}` | Admin | Detalle + link a `agent_run` |

**Convención de URL pública:** `POST /api/v1/hooks/{id}` alinea con `SANDBOX_PLAN` para no romper clientes cuando lleguen workflows (mismo path; el registro decide agent vs workflow).

CRUD admin bajo `/api/v1/webhooks/…` para no mezclar el surface “público firmado” con el de gestión.

### 4.3 Firma HMAC (inbound)

Headers (propuesta canónica GratiaMesh):

| Header | Obligatorio | Semántica |
|--------|-------------|-----------|
| `X-Gratia-Signature` | sí | `sha256=<hex>` HMAC-SHA256 del **raw body** con el secret |
| `X-Gratia-Timestamp` | sí | Unix seconds; rechazo si `\|now - ts\| > 300` |
| `X-Gratia-Idempotency-Key` | no | Si falta: `sha256(timestamp + body)` truncado |

Verificación:

1. Leer body con límite `max_body_bytes`.
2. Parsear timestamp; ventana ±5 min (anti-replay).
3. `hmac.Equal` timing-safe contra firma esperada.
4. Opcional: IP allowlist.
5. Insert delivery idempotente; si conflicto UNIQUE → **200/202** con el delivery existente (no re-ejecutar).
6. Encolar run; responder:

```json
{
  "delivery_id": "…",
  "agent_run_id": "…",
  "status": "accepted"
}
```

Compat opcional (**1b**, D10 = A): aceptar `X-Hub-Signature-256` (GitHub) u otros perfiles vía `signature_profile` — **no** en V1.

### 4.4 Plantilla de mensaje (`agent_prompt`) — D7 = A

Motor mínimo **sin** JSONPath ni `text/template` en V1:

| Placeholder | Semántica |
|-------------|-----------|
| `{{body}}` | Body raw como string UTF-8 (si no es texto válido UTF-8: omitir o marcar `[binary]` — no base64 por defecto en V1) |
| `{{body_json}}` | Si `Content-Type` JSON y parse OK: JSON compacto del objeto; si no, cadena vacía |
| `{{header:Name}}` | Valor del header HTTP (canonicalización case-insensitive del nombre) |

Además: `action_config.system_prefix` (texto fijo del operador, prepend al mensaje renderizado).

**Fuera de V1 (1b si UC):** `{{json.path}}` / JSONPath, base64 del body, Go `text/template`.

Ejemplo:

```text
Evento {{header:X-GitHub-Event}}.
Payload:
{{body_json}}

Actúa según tus tools y la política del agente. No inventes datos fuera del payload.
```

**`agent_command` (1b):** ignora body libre; usa `action_config.command` fijo + subset whitelisted de campos del JSON (anti prompt-injection desde el emisor).

**`tool_invoke` (1b):** mapea args desde campos fijos → `tools.Invoke` (requiere runtime tools #2 + endpoint invoke).

### 4.5 Ejecución y actor

```mermaid
sequenceDiagram
  participant Ext as Emisor
  participant API as GratiaMesh hooks
  participant DB as Postgres
  participant W as AgentRunWorker
  participant Ag as Agent graph

  Ext->>API: POST /hooks/{id} + HMAC
  API->>API: verify + rate limit
  API->>DB: INSERT webhook_deliveries
  API->>DB: ScheduleAsyncRun
  API-->>Ext: 202 {delivery_id, agent_run_id}
  W->>Ag: ExecuteStoredRun
  W->>DB: update delivery status
```

**Actor (D6 = B, cerrado):**

- El run inbound es **modo autónomo** (mismo relato que cron / MCP / `ga_*` en [`PLAN_AGENT_IDENTITY.md`](PLAN_AGENT_IDENTITY.md)).
- V1: persistir en metadata del run / delivery `acting_mode=autonomous`, `trigger=webhook`, `webhook_delivery_id`.
- `user_id` en `agent_runs`: **placeholder** = sponsor del agente si existe; si no, `created_by` del trigger. No implica OBO ni grants del humano.
- Cuando aterrice #3 (`ga_*`, `user_id` nullable, grants del agente): migrar sin cambiar URL ni HMAC del hook.

### 4.6 Rate limit y abuso

El `DynamicRateLimiter` global **no basta**: las peticiones con JWT válido se saltan el límite, y el endpoint de hooks **no lleva JWT**.

Requisitos:

- Contador por `trigger_id` (+ opcionalmente IP) con techo `rate_limit_per_minute`.
- Fail closed en firma inválida con **mismo timing** aproximado (evitar oráculos); log audit sin body completo si secret leak sospechoso.
- Cap de body; rechazo 413.
- No loguear el secret ni la firma en claro en métricas de alta cardinalidad.

### 4.7 Paquetes Go (propuesta)

```
internal/webhooks/
  hmac.go           # sign/verify, timestamp window
  template.go       # message_template render
  trigger.go        # domain CRUD helpers
  delivery.go       # accept + idempotency
internal/handlers/
  webhooks_admin.go # CRUD (auth)
  hooks_inbound.go  # POST público
internal/jobs/
  (reusa KindAgentRun; opcional KindWebhookFinalize para status)
```

Boundary: `webhooks` **no** importa `agents` graph; solo encola vía `agentrun.ScheduleAsyncRun` / jobqueue.

### 4.8 UI (mínima) — D9 = A · detalle UX → §13 (D11)

- Ruta: **`/admin/operate/webhooks`** (rail Operate, entre Failed jobs y Autoscaling).
- V1: lista inbound, dialog create/edit, secret show-once, deliveries por trigger, tab Outbound disabled.
- Confirmaciones con `window.gmConfirm` (borrar / rotate).
- i18n en/es.
- Mejora posterior: deep-link desde ficha del agente.

### 4.9 Platform assistant (`gm_*`) — pendiente

El CRUD y la auditoría de webhooks inbound existen vía **REST** (`/api/v1/webhooks/…`) y **UI** (`/admin/operate/webhooks`), pero el copiloto **`agent:gratia-assistant`** aún **no** tiene tools `tool_type=platform` para operarlos. Hoy el escape hatch es `gratiamesh api` o la UI.

**Objetivo:** espejar la superficie admin de webhooks en `internal/tools/platform/`, mismo patrón que jobs/datasources/users ([`PLATFORM_ASSISTANT.md`](PLATFORM_ASSISTANT.md)).

| Tool (propuesta) | Action | Grupo | Qué hace |
|------------------|--------|-------|----------|
| `gm_webhooks_summary` | `webhooks.summary` | read | KPIs (`triggers_total`, `deliveries_24h`, …) |
| `gm_list_webhook_events` | `webhooks.events.list` | read | Catálogo outbound (+ `webhook.test`) |
| `gm_list_webhook_triggers` | `webhooks.triggers.list` | read | Lista triggers inbound |
| `gm_get_webhook_trigger` | `webhooks.triggers.get` | read | Trigger por id/name (sin secret) |
| `gm_list_webhook_deliveries` | `webhooks.deliveries.list` | read | Historial por `trigger_id` (paginado) |
| `gm_get_webhook_delivery` | `webhooks.deliveries.get` | read | Detalle delivery + `agent_run_id` |
| `gm_create_webhook_trigger` | `webhooks.triggers.create` | write | Alta; respuesta incluye secret **una vez** |
| `gm_update_webhook_trigger` | `webhooks.triggers.update` | write | Patch plantilla/agent/enabled/límites |
| `gm_delete_webhook_trigger` | `webhooks.triggers.delete` | write | Borra trigger + historial (`confirm=true`) |
| `gm_rotate_webhook_secret` | `webhooks.triggers.rotate_secret` | write | Nuevo secret show-once (`confirm=true`) |
| `gm_list_webhook_subscriptions` | `webhooks.subscriptions.list` | read | Outbound subscriptions |
| `gm_get_webhook_subscription` | `webhooks.subscriptions.get` | read | Subscription por id/name |
| `gm_create_webhook_subscription` | `webhooks.subscriptions.create` | write | Alta URL+eventos (SSRF) |
| `gm_update_webhook_subscription` | `webhooks.subscriptions.update` | write | Patch outbound |
| `gm_delete_webhook_subscription` | `webhooks.subscriptions.delete` | write | Borra subscription |
| `gm_rotate_webhook_subscription_secret` | `webhooks.subscriptions.rotate_secret` | write | Rota secret outbound |
| `gm_test_webhook_subscription` | `webhooks.subscriptions.test` | write | Encola `webhook.test` |
| `gm_list_webhook_outbound_deliveries` | `webhooks.outbound.list` | read | Historial outbound |
| `gm_get_webhook_outbound_delivery` | `webhooks.outbound.get` | read | Detalle + payload |
| `gm_retry_webhook_outbound_delivery` | `webhooks.outbound.retry` | write | Reencola delivery |
| `gm_emit_webhook_event` | `webhooks.emit` | write | Fan-out evento plataforma (o test a una sub) |

**Auditoría:** tras cada mutación exitosa, `audit.Record` con `resource_type=webhook_trigger` (y `webhook_delivery` en lecturas sensibles si aplica). Las tools de lectura no escriben audit salvo política futura de “access log”.

**Implementación (checklist):**

1. Handlers en `internal/tools/platform/` (reutilizar lógica de `handlers/webhooks_admin*.go` o extraer svc compartido).
2. Filas en `platformassist/catalog.json` + `bash scripts/sync-platform-assistant-catalog.sh`.
3. Membership en `gratia-platform-read` / `gratia-platform-write`.
4. Mención en system prompt del assistant (webhooks operables vía `gm_*`).
5. Tests unitarios de permisos (`requireAdmin`, `requireConfirm`) y happy path list/create.

**Estimación:** `M` / ~200–400 LOC / riesgo medio / `tools/platform` + `catalog.json` + tests / verificar: `gm_list_platform_actions` incluye `webhooks.*`; assistant crea trigger con confirmación.

**Estado:** ✅ implementado (`internal/tools/platform/manage_webhooks.go` + catalog). Incluye outbound: list/CRUD subscriptions, test, outbound deliveries/retry, y **`gm_emit_webhook_event`** (`webhooks.emit`) para disparar eventos del catálogo (o `webhook.test` a una subscription).

### 4.10 Verificación Fase 1

- Unit: HMAC valid/invalid, replay fuera de ventana, idempotency duplicate.
- Unit: template `{{body}}` / JSON path.
- Integration: POST hook → fila delivery + `AgentRunJob` claimed (mock LLM si hace falta).
- E2E: admin crea trigger → curl firmado → 202 → poll agent-run.
- Negativo: URL privada N/A en inbound; body oversized; IP deny.

---

## 5. Fase 1b — Acciones inbound ricas

| `action_type` | Input | Depende de | Notas |
|---------------|-------|------------|-------|
| `agent_prompt` | Plantilla | — | **V1** |
| `agent_command` | Comando fijo + campos whitelisted | — | Reduce prompt injection |
| `tool_invoke` | Tool id + args map | Roadmap **#2** | Sin LLM; barato; ideal para “refresh index” |
| `workflow` | workflow id | Workflows diferidos | Ver `SANDBOX_PLAN`; no duplicar tablas |

---

## 6. Endpoints especializados (no genéricos)

Reutilizar **biblioteca** HMAC + delivery, pero **rutas y workers propios**:

| Caso | Ruta orientativa | Worker |
|------|------------------|--------|
| Data product refresh | `POST /api/v1/data-products/{id}/refresh` | Federación / ingest (`DATA_AGENT_PLAN`) |
| GitOps push | `POST /api/v1/admin/gitops/webhook` | Import desired-state (`GITOPS_PLAN`) |

No meter estos flujos como `action_type` del trigger genérico en V1 (evita god-router).

---

## 7. Fase 2 — Outbound (planeado en detalle; sin implementar aún)

### 7.1 Objetivo

Cuando ocurre un **evento de plataforma**, GratiaMesh hace `POST` a URLs registradas por el admin, con body JSON + firma HMAC, reintentos y DLQ. Paridad con lo que SofIA llamó “subscriptions”, pero event-driven (no solo cron) y con SSRF+HMAC.

### 7.2 Modelo de datos (propuesto)

```sql
CREATE TABLE gratia.webhook_subscriptions (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name            TEXT NOT NULL UNIQUE,
    target_url      TEXT NOT NULL,              -- validar con ssrf.AssertSafeHTTPURL al save y al deliver
    secret_hash     TEXT NOT NULL,
    secret_prefix   TEXT NOT NULL,
    events          TEXT[] NOT NULL,            -- e.g. '{agent_run.completed,knowledge.reindex.finished}'
    filters         JSONB NOT NULL DEFAULT '{}', -- agent_id, knowledge_id, …
    enabled         BOOLEAN NOT NULL DEFAULT true,
    max_attempts    INT NOT NULL DEFAULT 8,
    created_by      UUID REFERENCES gratia.users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE gratia.webhook_outbound_deliveries (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    subscription_id  UUID NOT NULL REFERENCES gratia.webhook_subscriptions(id) ON DELETE CASCADE,
    event_type       TEXT NOT NULL,
    event_id         TEXT NOT NULL,             -- idempotency con subscription
    payload          JSONB NOT NULL,
    status           TEXT NOT NULL DEFAULT 'pending'
                     CHECK (status IN ('pending','delivering','succeeded','failed','dead')),
    attempt_count    INT NOT NULL DEFAULT 0,
    next_attempt_at  TIMESTAMPTZ,
    last_http_status INT,
    last_error       TEXT,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at     TIMESTAMPTZ,
    UNIQUE (subscription_id, event_type, event_id)
);
```

### 7.3 Catálogo de eventos — D8 = A (V2 día 1)

| Evento | `event_id` sugerido | Payload (campos) | V2 día 1 |
|--------|---------------------|------------------|----------|
| `agent_run.completed` | `agent_run_id` | run_id, agent_id, status, duration_ms, usage? | ✅ |
| `agent_run.failed` | `agent_run_id` | run_id, agent_id, error | ✅ |
| `agent_run.started` | `run_id:started` | run_id, agent_id, status=pending, trigger_kind? | ✅ |
| `knowledge.reindex.finished` | `index_run_id` | knowledge_id, status, chunks | ✅ |
| `background_job.failed` | `job_id:kind` | kind, error, attempts, dlq_id | ✅ (no emite WebhookDeliveryJob) |
| `schedule.tick` | uuid | knowledge_id, source, trigger=scheduled_sync | ✅ |
| `sandbox.deploy.finished` | uuid | sandbox_id, name, status, error? | ✅ |
| `autoscaling.scaled` | `as:{id}` | target_type, target_name, previous, desired, reason | ✅ |
| `audit.recorded` | audit_id | action, resource_type, resource_id, name, summary (sin detail) | ✅ |
| `usage.quota.exceeded` | uuid | subject, used, limit, period, message? | ✅ |
| `auth.login.failed` | uuid | outcome, user_id? (sin email/password) | ✅ |
| `user.api_key.rotated` | user_id:api_key:uuid | user_id | ✅ |
| `webhook.outbound.exhausted` | delivery_id | delivery_id, subscription_id, event_type, attempts, error? | ✅ (no recursivo) |
| `webhook.test` | delivery/test id | ping admin | ✅ (solo botón test / `gm_emit`; no catálogo de producto) |

Ampliar después: HITL/tool gates, bulletin apply, filtros ricos por action en `audit.recorded`.

**Emisión:** llamadas explícitas desde workers/handlers (`webhooks.Emit(ctx, event, id, payload)`), no bus genérico en V2.

### 7.4 Firma y HTTP outbound

Headers hacia el cliente:

| Header | Valor |
|--------|-------|
| `Content-Type` | `application/json` |
| `User-Agent` | `GratiaMesh-Webhook/1.0` |
| `X-Gratia-Event` | nombre del evento |
| `X-Gratia-Delivery-Id` | UUID delivery |
| `X-Gratia-Timestamp` | Unix seconds |
| `X-Gratia-Signature` | `sha256=<hex>` sobre raw body |

Cliente HTTP: **solo** `ssrf.SafeHTTPClient` (redirect re-check, dial pin). Timeout corto (ej. 10s). Rechazar URLs private/loopback/metadata en create **y** en cada attempt (DNS rebinding).

### 7.5 Job `WebhookDeliveryJob`

- Kind nuevo en `jobqueue` + worker dedicado (`worker_webhook_delivery.go`).
- Backoff exponencial + jitter; `max_attempts` desde subscription.
- Errores: 5xx/timeout → retry; 4xx (salvo 429) → permanent → DLQ/`dead`.
- Clasificar con el mismo espíritu que `classifyError` en `internal/jobs`.
- Tras agotar intentos: fila `dead` + entrada DLQ admin visible.

### 7.6 API admin outbound

| Método | Ruta | Descripción |
|--------|------|-------------|
| CRUD | `/api/v1/webhooks/subscriptions` | Alta URL + eventos + secret |
| `POST` | `…/subscriptions/{id}/test` | Ping firmado con evento `webhook.test` |
| `GET` | `…/subscriptions/{id}/deliveries` | Historial |
| `POST` | `…/deliveries/{id}/retry` | Reencolar |

### 7.7 UI outbound

Misma página **`/admin/operate/webhooks`** (D9): pestaña **Outbound**. Formulario URL (validación SSRF en cliente + server), multi-select eventos, rotate secret, deliveries + botón retry. Confirm danger en delete.

### 7.8 Cron outbound (opcional, Fase 2b)

SofIA tenía cron→URL. En GratiaMesh preferir **eventos**; si se necesita heartbeat periódico: `event_type=schedule.tick` + `cron_expr` en subscription **o** reutilizar schedulers de knowledge. No mezclar con inbound triggers.

### 7.9 Verificación outbound (cuando se implemente)

- Unit: sign headers; SSRF reject `http://127.0.0.1`, link-local, metadata.
- Integration: Emit → job → mock HTTP 200; retry on 503; permanent on 400; DLQ path.
- E2E: subscription test button → delivery succeeded.

### 7.10 Estimación (matriz repo)

`Outbound subscriptions + HMAC + DLQ` — `L` / ~500–1k LOC / riesgo alto / `webhooks`+`jobs`+`ssrf`+UI / verify: §7.9

---

## 8. Seguridad (checklist transversal)

| Riesgo | Mitigación |
|--------|------------|
| Firma falsa / replay | HMAC timing-safe + timestamp window + idempotency key |
| Secret leak | Hash at rest; show-once; rotate; no logs de secret |
| Flood inbound | Rate limit por trigger/IP; body cap |
| Prompt injection vía payload | Preferir `agent_command` / tools; system_prefix; grants del agente |
| SSRF outbound | `internal/ssrf` obligatorio; re-check DNS |
| Atribución incorrecta de runs | Alinear a NHI autónomo (#3); no OBO silencioso |
| Rate limit bypass | Hooks **sin** JWT; no depender del bypass de sesión |
| Workflows prematuros | No crear `workflow_triggers` hasta exista runtime |

---

## 9. Relación con roadmap

```
#3 NHI (ga_*)     ── refuerza ──► inbound agent attribution
#2 tools runtime  ── habilita ──► action_type=tool_invoke
#5 sandbox / wf   ── unifica ──► hooks → workflow (SANDBOX_PLAN)
background_jobs   ── ya listo ──► ambas fases
ssrf              ── ya listo ──► solo outbound
```

**Promoción a `TODO.md`:** solo con UC explícito o decisión de producto; hasta entonces vive en deferred + este plan.

---

## 10. Anti-patrones

- ❌ Bloquear el HTTP inbound esperando al LLM.
- ❌ `http.DefaultClient` para outbound (como hoy parte de MCP).
- ❌ Usar `window.confirm` en UI de rotate/delete.
- ❌ Atribuir el run inbound al admin que creó el trigger como si fuera OBO.
- ❌ Un solo endpoint mágico para data-refresh + gitops + agent (preferir especialización).
- ❌ Implementar outbound “de paso” en el PR de inbound.
- ❌ Confiar en docs que dicen que webhooks ya están cubiertos.

---

## 11. Changelog del plan

| Fecha | Cambio |
|-------|--------|
| 2026-08-26 | Creación: investigación + Fase 1 inbound detallada + outbound planeado; D1–D5 cerradas (A+D). |
| 2026-08-26 | D6 = B (stub autónomo + placeholder `user_id`; migrar a NHI #3). |
| 2026-08-26 | D7 = A (plantillas: `body` / `body_json` / `header:Name` + `system_prefix`). |
| 2026-08-26 | D8 = A (outbound V2: agent_run completed/failed + knowledge.reindex.finished). |
| 2026-08-26 | D9 = A (UI `/admin/operate/webhooks`). |
| 2026-08-26 | D10 = A (solo firma Gratia en V1; adapters GitHub/GitLab = 1b). Grill D1–D10 cerrado. |
| 2026-08-27 | D11 = A confirmado; **Fase 1 implementada** — `secret_enc` AES-GCM, routes, UI, delivery sync en agent run. |
| 2026-08-28 | Integración cerrada: sqlc, `registerWebhookRoutes`, `ScheduleAsyncRunInput`, tests unitarios verdes. |
| 2026-08-28 | **Fase 1a** documentada: tools `gm_*` del assistant para webhooks (CRUD, deliveries, audit) — pendiente de implementar. |

---

## 12. Grill — estado

| ID | Tema | Resolución |
|----|------|------------|
| D1 | Artefacto | Doc vivo |
| D2 | Primer corte | Solo inbound |
| D3 | Outbound | Planeado, no código |
| D4 | Workflows | Fuera de V1 |
| D5 | HTTP inbound | Siempre 202 |
| D6 | Actor | Stub autónomo (B) |
| D7 | Plantillas | `body` / `body_json` / `header` (A) |
| D8 | Eventos outbound | agent_run.* + reindex (A) |
| D9 | UI | `/admin/operate/webhooks` (A) |
| D10 | Firma | Solo Gratia V1 (A) |
| D11 | UX detallada | **Propuesta §13** (pendiente OK) |

**Siguiente:** confirmar §13 → cerrar D11; luego implementar o grill de schema.

---

## 13. UX admin — propuesta (D11, pendiente confirmación)

> Rol: **admin** (mismo gate que Jobs/DLQ). Shell: `AdminLayout` · Alpine · `g2-*` · `gmConfirm`.

### 13.1 Menú y navegación

**Top:** `Operate`  
**Rail izquierdo** (orden propuesto):

| # | Ítem | Ruta | Notas |
|---|------|------|-------|
| 1 | Overview | `/admin/operate/overview` | + card/KPI “Webhooks” (triggers enabled + deliveries 24h) |
| 2 | Jobs | `/admin/operate/jobs` | existente (incluye filtro `?status=failed` para fallidos) |
| 3 | **Webhooks** | `/admin/operate/webhooks` | **nuevo** · `available: true` al ship Fase 1 |
| 4 | Autoscaling | … | existente |
| 5 | Metrics | … | existente |

Footer / Home quick links: opcional enlace “Webhooks” junto a Jobs (misma oleada que overview).

**No** aparece en Build ni Manage en V1. Deep-link desde ficha de agente = mejora posterior (D9).

### 13.2 Página `/admin/operate/webhooks`

```
┌─ Webhooks ────────────────────────────────────── [Refresh] [+ New inbound trigger]
│  Receive signed HTTP events and run agents. (subtitle)
│
│  [ Inbound ]  [ Outbound ]     ← tabs; Outbound V1 = disabled + “Coming in Fase 2”
│
│  KPIs: Triggers · Enabled · Deliveries (24h) · Failed (24h)
│  Toolbar: search · filter status (all/enabled/disabled) · filter agent
│
│  Tabla inbound…
└──────────────────────────────────────────────────────────────
```

**Tab Outbound (Fase 1):** visible pero `disabled` / empty state (“Outbound subscriptions arrive in a later release”) — evita sorpresa cuando llegue Fase 2 en la misma URL.

### 13.3 Lista inbound (tabla)

| Columna | Contenido |
|---------|-----------|
| Name | nombre del trigger |
| Status | badge Enabled / Disabled |
| Agent | nombre + link a `/admin/build/agents` (o playground) |
| Endpoint | path corto `/api/v1/hooks/{id}` + botón **Copy URL** (URL absoluta del origin) |
| Secret | `whsec_ab12…` (prefix) · no plaintext |
| Last delivery | relative time + status badge |
| Actions | 👁 detalle/deliveries · ✎ edit · 🔑 rotate secret · ⏻ enable/disable · 🗑 delete |

Empty state: “No inbound triggers yet” + CTA New.

### 13.4 Crear / editar trigger (diálogo `g2-dialog--lg`)

Flujo create:

1. Admin pulsa **+ New inbound trigger**.
2. Formulario:
   - **Name** (único, obligatorio)
   - **Description** (opcional)
   - **Agent** (select de agentes enabled)
   - **Message template** (textarea; placeholders documentados: `{{body}}`, `{{body_json}}`, `{{header:Name}}`)
   - **System prefix** (opcional, textarea corta)
   - **Enabled** (toggle, default on)
   - Avanzado (collapsed): `rate_limit_per_minute`, `max_body_bytes`, IP allowlist (textarea CIDR, opcional)
3. **Create** → API crea trigger + genera secret.
4. **Diálogo “Save this secret”** (obligatorio, no cerrable sin confirmar):
   - Muestra `whsec_…` una vez + Copy
   - URL completa del hook + Copy
   - Snippet curl de ejemplo (firma Gratia) + Copy
   - Checkbox/botón “I have stored the secret” → cierra
5. Edit: mismos campos **sin** re-mostrar secret; rotate es acción aparte.

### 13.5 Rotar secret / borrar / disable

| Acción | UX |
|--------|-----|
| Rotate secret | `gmConfirm` danger → nuevo secret en diálogo “show once” (igual que create) |
| Disable | toggle en fila o edit; sin confirm si es disable; enable libre |
| Delete | `gmConfirm` danger (“Deliveries history will be removed / kept?” — ver grill schema; propuesta: **cascade delete deliveries**) |

### 13.6 Detalle del trigger + deliveries

Desde 👁 o click en name → **panel/dialog grande** o subvista `?trigger={id}`:

- Cabecera: name, status, agent, endpoint copy, secret prefix, Edit / Rotate / Disable.
- Sub-tabla **Deliveries:** received_at, status, http_status, agent_run (link), error.
- Filtros: status, rango tiempo.
- Click delivery → detalle: headers redactados, body truncado, link a agent run / jobs.

No hace falta página aparte `/deliveries` en V1: todo bajo el trigger.

### 13.7 Cómo configura el admin “todo” (guion funcional V1)

1. Va a **Operate → Webhooks**.
2. Crea un trigger eligiendo el **agente** y la **plantilla**.
3. Guarda el **secret** y la **URL** en el sistema emisor (CI, Airflow, script).
4. El emisor firma con HMAC Gratia y hace POST.
5. En la misma pantalla ve **deliveries** y abre el **agent run** si falla o para auditar.
6. Si compromete el secret → **Rotate**; si quiere pausar → **Disable**.

Outbound (Fase 2, misma página, tab):

1. Tab **Outbound** → **+ New subscription**.
2. URL destino + eventos (`agent_run.completed` / `failed` / `knowledge.reindex.finished`) + filtros opcionales.
3. Secret show-once + **Test** (evento `webhook.test`).
4. Historial de deliveries outbound + Retry.

### 13.8 Permisos

- CRUD + rotate: **admin** (igual que `/api/v1/admin/…` jobs).
- Endpoint público `POST /hooks/{id}`: sin sesión; solo HMAC.
- Lectura de deliveries: admin.

### 13.9 i18n / E2E

- Claves `webhooks.*` en `i18n-en.json` / `i18n-es.json`.
- E2E: rail item, create → secret dialog, copy URL, gmConfirm rotate/delete (`#app-confirm-ok`).

### 13.10 Alternativas descartadas (para el grill)

| Alt | Por qué no en V1 |
|-----|------------------|
| Wizard multi-step | Overkill; un dialog basta |
| Webhooks bajo Build/Agents | Config ops + deliveries viven mejor en Operate (D9) |
| Página solo “Deliveries” global | Útil después; V1 por trigger es suficiente |
| Outbound oculto del todo | Mejor tab disabled para anclar IA de producto |