# Plan: Alertas globales (plataforma)

> Canal de **notificación / alerting** compartido: firings de primera clase + entrega por canal (SMTP → Slack).  
> **Estado:** ✅ MVP fases 0–2a + **UI-O** + **packs 4 (Knowledge), 5 (Security), 6 (Reliability)** implementados · Slack/quiet hours/Pack Data pendientes · **Actualizado:** 2026-09-06  
> **Encaje roadmap:** stack Grafana **#14 cerrado** ([`PLAN_PROMETHEUS_GRAFANA.md`](PLAN_PROMETHEUS_GRAFANA.md); anomaly ROI diferido) · FinOps [`PLAN_FINOPS_TOKEN_QUOTAS.md`](PLAN_FINOPS_TOKEN_QUOTAS.md) · eval [`PLAN_AGENT_EVALUATION.md`](PLAN_AGENT_EVALUATION.md) (S1 → aquí) · ARS [`PLAN_ARS_PRODUCT.md`](PLAN_ARS_PRODUCT.md) · outbound [`WEBHOOKS_PLAN.md`](WEBHOOKS_PLAN.md) · Marimo admin descartado [`PLAN_MARIMO_ADMIN.md`](PLAN_MARIMO_ADMIN.md)

---

## 0. Decisiones cerradas (grill 2026-09-05)

| # | Tema | Decisión |
|---|------|----------|
| **D1** | Qué es una alerta | **B — Firing de plataforma + canal.** Se persiste `alert_firing` (recurso auditado, listable); luego se entrega por canal. No es “solo SMTP sin historial” ni alias de outbound. |
| **D2** | Dónde viven las reglas | **C — Híbrido.** Canales / quiet hours / defaults en settings de instancia; umbrales y destinatarios **embebidos en el recurso** (suite eval, cuota FinOps, …). Firings siempre globales. |
| **D3** | Relación con outbound webhooks | **B — Sin mirror.** Crear un firing **no** emite `webhooks.Emit`. Outbound = hechos de dominio; alertas = política de aviso a humanos. Integradores usan subscriptions; humanos usan canales. |
| **D4** | MVP de producto | **C — Infra + A-EVAL + A-FINOPS soft-warn** (umbral ~80% / pause-for-approval deps). |
| **D5** | Catálogo amplio vs MVP | **A — MVP estricto.** Solo EVAL + FinOps soft-warn activos. Resto = **packs documentados** (§6); registry de kinds = constantes Go / docs, no CRUD UI de monitores. |
| **D6** | FinOps soft-warn vs HITL pause | **C — Firing+mail primero; pause HITL después.** Fase 2a = `usage.quota.warning` / % spend_cap → firing+notify (run sigue hasta hard-kill). Fase 2b = `awaiting_approval` ([`PLAN_FINOPS`](PLAN_FINOPS_TOKEN_QUOTAS.md) §6.1) reutilizando el mismo kind/umbral. |
| **D7** | UI firings: Settings vs Operate | **B′ — Complementarias, escalonadas.** MVP = **Settings → SMTP** (canal + últimas N entregas). Reglas FinOps soft-warn en **Settings → Token quotas**; reglas eval en **Operate → suite**. **Operate → Alerts** inbox en **UI-O**. Ver §7.2. |
| **D8** | Destinatarios | **C — Híbrido.** Roles RBAC (`admin`, …) **y/o** emails explícitos; unión + dedupe al enviar. Default suite sugerido: rol `admin` (o vacío = notify off hasta configurar). |
| **D9** | Hard `usage.quota.exceeded` vs mail | **A — Solo soft-warn humano en MVP.** Hard block: outbound Emit + 403 UI; **sin** firing/mail adicional. Pack posterior puede añadir digest hard si hace falta. |
| **D10** | Quiet hours | **C — Solo Fase 3** (con Slack). MVP sin campo ni lógica; no stub en settings. |
| **D11** | Permiso lectura firings | **A — Reusar.** Settings recent / API status → `settings.read`; firings en contexto eval → `eval.read`; listado API global MVP → `settings.read` **o** `eval.read`. Canal write → `settings.manage`. Config notify suite → `eval.manage`. **Sin** `alerts.read` por ahora. |

### Tres planos (no mezclar)

| Plano | Destino | Estado |
|-------|---------|--------|
| **Outbound webhooks** | Sistemas (SIEM, n8n) vía `webhooks.Emit` | ✅ implementado |
| **Prometheus / Grafana** | On-call ops (scrape + dashboards) | ✅ #14 cerrado · [`PLAN_PROMETHEUS_GRAFANA.md`](PLAN_PROMETHEUS_GRAFANA.md) · anomaly F8 diferido |
| **Señales in-app** | Usuario en pantalla (soft gate eval, badges) | Parcial |
| **Alertas (este plan)** | Humanos (email/Slack) + firings | 📋 backlog |

**No confundir con:** inbound `webhook_triggers` (HMAC → agente) · NHI *Trigger user* ([`PLAN_AGENT_IDENTITY.md`](PLAN_AGENT_IDENTITY.md)).

---

## 1. Objetivo

Un **único plano de alertas** (no SMTP ad-hoc por feature):

1. **Canales** de instancia (SMTP MVP; Slack/webhook delivery fase posterior).
2. **Reglas tipadas** ancladas al dominio (híbrido D2).
3. **Firings** con dedupe, quiet hours, audit mínimo, deep-link a UI.
4. Features (**Eval**, **FinOps**, luego packs) **consumen** el plano; no implementan mailer propio.

---

## 2. Modelo técnico (borrador)

```
Dominio (eval run completed / quota %)
    → evalúa regla embebida + defaults instancia
    → INSERT alert_firings (dedupe key)
    → NotificationChannel.Send (SMTP…)
    → audit.Record (resource_type=alert_firing)
```

| Pieza | Rol |
|-------|-----|
| `NotificationChannel` | Interface `Send(ctx, msg)`; impl SMTP; luego Slack |
| `app_settings` | SMTP host/from/user/pass (secret), quiet hours, flags |
| Reglas | Embebidas: suite JSON notify; FinOps warning % / recipients en settings o subject |
| `alert_firings` | id, kind, resource_type, resource_id, severity, payload JSON, status (`pending`/`sent`/`skipped`/`failed`), dedupe_key, created_at |
| Dedupe | `(kind, resource_id, window)` — p.ej. 1 firing por suite+run; cuota por subject+hora |
| Fallo canal | Log + firing `failed`/`skipped`; **no** hard-fail del job de dominio (eval run sigue OK) |

**Schema exacto / migración:** al implementar Fase 0 (no inventar CRUD genérico tipo PagerDuty).

**Permisos (D11):** canal/settings → `settings.manage` (write) / `settings.read` (recent, status); config notify en suite → `eval.manage`; leer firings en eval → `eval.read`; listado API global MVP → `settings.read` **o** `eval.read`. Sin `alerts.read`. No bastar `ui.admin_access`.

---

## 3. MVP (activo)

### 3.1 Infra (Fase 0)

- Contrato canal + settings SMTP.
- Tabla/API mínima de firings (crear + listar).
- Dedupe + “sin SMTP → skip + hint UI”.
- Quiet hours: **no** (D10 → Fase 3).

### 3.2 A-EVAL (ex S1 eval)

Configurable **en la suite** (+ defaults instancia):

| Campo | Descripción |
|-------|-------------|
| Destinatarios | **Híbrido (D8):** roles y/o emails; unión dedupe. Default sugerido: rol `admin` |
| Triggers | `pass_rate < pass_rate_min` · `comparison.regression` · opcional “solo schedule” |
| Canal | SMTP instancia |
| Payload | Suite name, run id, pass_rate, delta, link `/admin/operate/eval-runs?run_id=` |

**Deps:** summary/comparison ya en `eval_runs`.  
**Complejidad:** `L` / ~400 LOC (suite + hook post-run + settings SMTP) / riesgo medio.

### 3.3 A-FINOPS soft-warn (MVP, no anomaly ROI)

| Campo | Descripción |
|-------|-------------|
| Trigger | Uso ≥ umbral % de cuota de periodo (default **80%**) y/o acercamiento a `spend_cap` de run |
| Comportamiento MVP (D6 / 2a) | Firing + notify; el run **continúa** hasta hard-kill / `usage.quota.exceeded` |
| Post-MVP (2b) | Mismo umbral → `awaiting_approval` + notify ([`PLAN_FINOPS_TOKEN_QUOTAS.md`](PLAN_FINOPS_TOKEN_QUOTAS.md) §6.1) |
| Señal hoy | `usage.quota.exceeded` ya es **Emit outbound** (hard block); warning % **no existe** |
| Fuera de MVP | Pause HITL (2b) · anomaly ROI / Grafana (#14) |

**Complejidad conjunta MVP (infra+EVAL+FinOps warn):** `L`–`XL` / ~800–1.2k LOC / riesgo medio–alto · superficie: `notify/` o `alerts/`, settings, eval hook, guardrails/quota, UI suite + settings, tests.

---

## 4. Fases

| Fase | Ítem | Estado | Complejidad | Riesgo |
|------|------|--------|-------------|--------|
| **0** | Canal SMTP + firings + settings + dedupe | ✅ MVP | M | medio |
| **1** | A-EVAL on completed run | ✅ MVP | M–L | medio |
| **2a** | A-FINOPS soft-warn: firing + mail al % cuota / spend_cap (D6) | ✅ MVP | M–L | medio |
| **2b** | A-FINOPS pause HITL `awaiting_approval` (mismo umbral; post-MVP slice) | ⬜ | L | medio–alto |
| **3** | Quiet hours (D10) · Slack delivery · quiet hours endurecidos | ⬜ | M | bajo |
| **UI-O** | Operate `/admin/operate/alerts` inbox (§7.2) — trigger: Slack **o** primer pack Security/Reliability | ✅ impl | M | bajo | · oportunidad documentada también en [`PLAN_PROMETHEUS_GRAFANA` §3.6](PLAN_PROMETHEUS_GRAFANA.md) (B · superficie Alertas; sin dashboard Official de firings) |
| **4** | Pack **Knowledge** (A-KNOW) | ✅ impl | M | medio |
| **5** | Pack **Security** (opt-in) | ✅ impl | M | medio (ruido) |
| **6** | Pack **Reliability** (digests / umbrales) | ✅ impl | M | medio |
| **7** | Grafana stack opt-in (#14) → [`PLAN_PROMETHEUS_GRAFANA`](PLAN_PROMETHEUS_GRAFANA.md) · anomaly ROI diferido | ✅ stack · ⏸️ F8 | L | medio (ops/Helm) |

Fases **0–2a** = **MVP D4+D6+D7 (Settings)**. **2b** = HITL pause. **3 / UI-O** = Slack + Operate inbox (D7). **4+** = packs (§6).

---

## 4.1 Plan de implementación funcional (por fases)

Enfoque **qué puede hacer el usuario / ops** al cerrar cada fase. Sin estimación temporal (matriz §4: complejidad / riesgo).

### Fase 0 — Infra del plano Alertas

**Resultado:** existe el motor; nadie recibe mail de producto aún.

| Capacidad | Detalle |
|-----------|---------|
| Canal SMTP | Admin configura host/port/TLS/from/credenciales en **Settings → SMTP** (`settings.manage`) |
| Test canal | Botón “Send test email” → OK/error sin crear firing de dominio |
| Firings | Tabla + API `GET/POST` interna; status `sent` / `skipped` / `failed` |
| Dedupe | Clave `(kind, resource, window)` lista para consumidores |
| Sin SMTP | Cualquier notify futuro → firing `skipped` + hint UI; dominio no falla |
| Permisos | D11: `settings.read` / `settings.manage` |
| Quiet hours | No (D10) |

**Hecho cuando:** Test SMTP verde en k3s-dev; API lista firings vacía; E2E Settings panel smoke.

---

### Fase 1 — A-EVAL (notify humano)

**Resultado:** al fallar umbral o regresión, ops recibe **1** email con link al run.

| Capacidad | Detalle |
|-----------|---------|
| Config en suite | Toggle notify + triggers (threshold / regression / schedule-only) + recipients roles+emails (D8) |
| Al completar run | Si regla dispara → 1 firing + 1 mail (no por caso) |
| Banner en run | `sent` / `skipped (no SMTP)` / `failed` |
| Recent en Settings | Aparecen firings `eval.run.*` |
| Outbound | Sin `Emit` de alerta (D3) |

**Hecho cuando:** checklist §9 MVP ítems eval; suite con umbral bajo → 1 mail.

---

### Fase 2a — A-FINOPS soft-warn (MVP cierra aquí)

**Resultado:** al cruzar ~80% cuota (o % spend_cap), aviso humano; el trabajo **sigue**.

| Capacidad | Detalle |
|-----------|---------|
| Umbral | Setting instancia (default 80%) + recipients híbridos |
| Al cruzar % | Firing `usage.quota.warning` + mail (dedupe por subject+ventana) |
| UI | Banner/toast en flujo afectado; run **no** pausa |
| Hard 100% | Sigue 403 + outbound `usage.quota.exceeded`; **sin** mail (D9) |

**Hecho cuando:** checklist §9 soft-warn; MVP funcional completo (0+1+2a).

---

### Fase 2b — Pause HITL FinOps *(post-MVP)*

**Resultado:** mismo umbral puede **pausar** el run hasta aprobación.

| Capacidad | Detalle |
|-----------|---------|
| Estado | Run → `awaiting_approval` + notify owner/admin |
| UI | Approve / Abort en detalle de run (`gmConfirm`) |
| Relación | Reutiliza umbral/kind de 2a ([`PLAN_FINOPS`](PLAN_FINOPS_TOKEN_QUOTAS.md) §6.1) |

---

### Fase 3 — Slack + quiet hours

**Resultado:** segundo canal de entrega; silencio nocturno.

| Capacidad | Detalle |
|-----------|---------|
| Slack (o webhook chat) | URL/token en Settings; misma cola de firings |
| Quiet hours | Timezone + ventana; fuera de horario → `skipped` o diferido |
| Columna Channel | smtp / slack en historial |

---

### Fase UI-O — Operate inbox

**Resultado:** ops trabaja firings cross-domain sin abrir Settings. ✅ **Implementado (2026-09-06)** — rail + página + KPIs + detalle + tools `gm_*`.

| Capacidad | Detalle |
|-----------|---------|
| Rail | **Operate → Alerts** `/admin/operate/alerts` (§7.3) |
| Lista | Filtros kind/status/recurso/rango; detalle + deep-links |
| Overview | KPI firings 24h |
| Trigger ship | Slack (Fase 3) **o** primer pack Security/Reliability (D7) |
| Tools | `gm_list_alert_firings`, `gm_alerts_status`, … |

---

### Fase 4 — Pack Knowledge (A-KNOW) ✅ impl

**Resultado:** aviso si knowledge se degrada o reindex falla.

| Capacidad | Detalle |
|-----------|---------|
| Kinds | `knowledge.degraded` (Emit en transición), `knowledge.reindex.failed` — **hooks** `alerts.MaybeKnowledgeDegradedAlert` (transición ready/degraded) y `alerts.MaybeKnowledgeReindexAlert` (index run `failed`) |
| Config | Por colección o default instancia |
| ARS | Alimenta dimensión contexto ([`PLAN_ARS_PRODUCT`](PLAN_ARS_PRODUCT.md) A3.3) |

---

### Fase 5 — Pack Security ✅ impl *(opt-in)*

**Resultado:** avisos de seguridad sin inundar (ventanas/digests).

| Capacidad | Detalle |
|-----------|---------|
| Kinds | `auth.login.failed_burst` (ventana 10 min, umbral 5, dedupe/hora), `user.api_key.rotated` (info, dedupe segundo), `rbac.denied` digest interno (ventana 30 min, umbral 10 → `rbac.denied_digest`), role/group change (audit existente) |
| Gap previo | ✅ Audit/Emit en HTTP `CreateUser` (`user.create` en `handlers/users.go`) |
| Default | Opt-in; no mail 1:1 por cada deny (contador interno `StatusSkipped`/`ChannelInternal`) |

---

### Fase 6 — Pack Reliability ✅ impl *(digests)*

**Resultado:** resúmenes de fallos ops, no un mail por job.

| Capacidad | Detalle |
|-----------|---------|
| Kinds | `agent_run.failed` (Emit+firing por run), `background_job.failed` (DLQ, excluye webhook deliveries), `sandbox.deploy.failed`, `webhook.outbound.exhausted` (meta-alerta integraciones) — **hooks** en `agentrun/async.go`, `jobs/dlq_middleware.go`, `handlers/sandbox_operator.go`, `jobs/worker_webhook_delivery.go` |
| UX | Firing por evento con dedupe por recurso; digest RBAC/login usan ventana/umbral |
| Preferencia | Spikes grandes → Prometheus si es solo infra |

---

### Fase 7 — Grafana / anomaly (#14)

**Resultado:** ✅ stack Prometheus+Grafana **opt-in** cerrado 2026-09-07. Anomaly ROI (**F8**) diferido. Detalle: [`PLAN_PROMETHEUS_GRAFANA.md`](PLAN_PROMETHEUS_GRAFANA.md).

| Capacidad | Detalle |
|-----------|---------|
| Deploy | ✅ Helm `observability.enabled` · scrape Bearer · Official ×6 · ops alert seed |
| Docs | ✅ Rules seed + runbook en `OPERATIONS.md` |
| Producto | ⏸️ Anomaly spend = Grafana F8 (o pack FinOps-ext); Custom folder libre hoy |
| No-go | Notebooks Marimo embebidos en admin — descartados; ver [`PLAN_MARIMO_ADMIN.md`](PLAN_MARIMO_ADMIN.md) |

---

### Orden de dependencia

```
0 (SMTP + firings)
 └─► 1 (A-EVAL)
      └─► 2a (FinOps soft-warn)  ★ MVP
           ├─► 2b (HITL pause)
           ├─► 3 (Slack + quiet hours) ──► UI-O
           └─► 4 / 5 / 6 (packs; UI-O si 5/6 antes que 3)
                └─► 7 (Grafana stack — PLAN_PROMETHEUS_GRAFANA)
```

---

## 5. Fuera de alcance (por ahora)

- Alerting multi-tenant SaaS.
- PagerDuty / Opsgenie nativos (webhook genérico / Slack basta).
- Continuous-eval sampling alerts (espera Fase 4 eval).
- CRUD global de monitores tipo Datadog (D2/D5).
- Mirror automático firing → outbound (D3).
- Slack delivery + quiet hours (Fase 3).
- Pack Data / gold (§6.6) y Pack Platform health ops-only (§6.7).

---

## 6. Backlog — packs de oportunidades

Inventario de kinds útiles. **No implementar en MVP** salvo los de §3.  
Señal: **Emit** = outbound ya existe · **audit** · **DB/status** · **metric** · **planned**.

### 6.1 Pack Eval *(MVP §3.2)*

| kind | Trigger | Señal | Notas |
|------|---------|-------|-------|
| `eval.run.threshold_failed` | `pass_rate < pass_rate_min` | DB summary | Dedupe: `suite_id\|run_id` |
| `eval.run.regression` | `comparison.regression` | DB comparison | |
| `eval.run.failed` | Run/job failed | metric / DLQ | P1 post-MVP; solapa `background_job.failed` |
| `eval.continuous_sampling` | Drift continuous | planned | Fuera hasta eval Fase 4 |

### 6.2 Pack FinOps *(soft-warn = MVP §3.3; resto no)*

| kind | Trigger | Señal | Notas |
|------|---------|-------|-------|
| `usage.quota.warning` | ≥ N% cuota periodo | **planned** | MVP |
| `agent.spend_cap.pause_approval` | Cerca spend_cap → pause | planned + HITL | MVP si se cierra HITL |
| `usage.quota.exceeded` | Hard block | **Emit** + metric | **D9:** no firing humano en MVP; solo outbound |
| `agent.spend_cap.hit` / `max_retries` | Hard kill run | metric only | P1 |
| `finops.spend_anomaly` | ROI / baseline task | planned #14 | Grafana-first |

### 6.3 Pack Knowledge *(Fase 4 / A-KNOW · ARS A3.3)*

| kind | Trigger | Señal | Notas |
|------|---------|-------|-------|
| `knowledge.degraded` | Status → `degraded` | **DB only** hoy | Falta Emit en transición; dedupe hasta recover |
| `knowledge.reindex.failed` | Index run failed | **Emit** `knowledge.reindex.finished` + filter | |
| `knowledge.error` | Colección en error | DB | |
| `knowledge.ingest.tika_down` | Tika active-but-down | planned MIME router | Distinguir Tika off intencional |
| `rag.reranker.degraded` | Fallback RRF | metric | ops-only Prometheus |

### 6.4 Pack Security *(Fase 5 · opt-in · alto ruido)*

| kind | Trigger | Señal | Notas |
|------|---------|-------|-------|
| `auth.login.failed` | Login fallido | **Emit** | Burst → ventana / rate; no 1 mail por intento |
| `user.api_key.rotated` | Key regenerada | **Emit** | |
| `rbac.denied` | Deny sensible | **Emit** + audit | SIEM vía outbound; mail solo digest |
| `rbac.role.changed` / `rbac.user.roles` / `rbac.group.changed` | Mutaciones RBAC | audit → `audit.recorded` | Filtrar action |
| `user.created` | Alta usuario | **Gap:** tool platform audita; **HTTP CreateUser sin audit/Emit** | Cerrar gap antes de alertar |

### 6.5 Pack Reliability *(Fase 6 · digests, no 1:1)*

| kind | Trigger | Señal | Notas |
|------|---------|-------|-------|
| `agent_run.failed` | Run falla | **Emit** | |
| `background_job.failed` | Job → DLQ | **Emit** | |
| `sandbox.deploy.failed` | Deploy failed | **Emit** filter status | Mejorar dedupe id |
| `sandbox.crash_loop` | CrashLoop post-running | **none** | Hay que instrumentar |
| `dlq.spike` / `jobs.reaper.reclaimed` | Agregados | partial metric | Prometheus-first OK |
| `webhook.outbound.exhausted` | Delivery outbound muerta | **Emit** | Meta-alerta integraciones |
| `autoscaling.scaled` | Cambio réplicas | **Emit** | Digest ops, no mail default |

### 6.6 Pack Data / gold *(P2)*

| kind | Trigger | Señal | Notas |
|------|---------|-------|-------|
| `datasource.probe.failed` | Probe error | DB `last_probe_error` | Sin Emit |
| `discovery.finding.pii` | Hallazgo PII | DB findings | |
| `discovery.finding.data_product` | Candidato DP | DB | |
| `data_product.refresh.failed` | Refresh fail | planned Data Agent | |
| `org.bulletin.drift` | Local ≠ bulletin | planned | |

### 6.7 Pack Platform health *(ops-only — no SMTP)*

| kind | Trigger | Señal | Notas |
|------|---------|-------|-------|
| `platform.health.degraded` | `/health` | HTTP | Uptime / Prom |
| `platform.ready.failed` | `/ready` 503 | HTTP | K8s |
| `bifrost.unavailable` / `storage.unavailable` | Nested health | HTTP + DLQ reconcile | |

### 6.8 No alertar sin filtro (ruido)

`audit.recorded` genérico · `agent_run.completed` · `schedule.tick` · `knowledge.reindex.completed` rutinario · autoscaling dry_run.

**Regla:** hecho → outbound; política humana → firing; infra → Grafana.

### 6.9 Remaining backlog *(post P0–P2 — documented, not scheduled)*

Shipped through P2: fixed-rule catalog + packs for knowledge/security/reliability/data digests
(`agent_run.failed` sync path, Tika/error/graph/PII/data_product, probe, eval failed, spend/retries,
RBAC/user lifecycle, webhook auth burst, config import/export, autoscaling.scaled, dlq.spike,
jobs.reaper.reclaimed, mcp.invoke.error_burst). UI: Operate → Alerts (Rules + Firings).

| Kind / tema | Por qué queda | Dependencia |
|-------------|---------------|-------------|
| `sandbox.crash_loop` | Sin señal de CrashLoop post-running | Instrumentación K8s / operator |
| `agent.spend_cap.pause_approval` | Soft→HITL pause | Flujo `awaiting_approval` (FinOps 2b) |
| `eval.continuous_sampling` | Drift continuous | Eval Fase 4 |
| `data_product.refresh.failed` | Refresh Data Agent | Feature planned |
| `org.bulletin.drift` | Local ≠ bulletin | Feature planned |
| `usage.quota.exceeded` mail | Hard block ya notifica vía outbound | **D9** — sin firing/mail humano |
| Pack platform health (`platform.health.degraded`, `platform.ready.failed`, `bifrost.unavailable`, `storage.unavailable`) | Ops-only | Grafana / Prometheus ([`PLAN_PROMETHEUS_GRAFANA`](PLAN_PROMETHEUS_GRAFANA.md)); no SMTP |
| `rag.reranker.degraded` | Fallback RRF | Metric ops-only |
| `finops.spend_anomaly` | ROI / baseline | Grafana-first (#14) |

**No alertar sin filtro:** `audit.recorded` genérico · `agent_run.completed` · `schedule.tick` · reindex OK rutinario · autoscaling dry_run.

---

## 7. UI / UX

Confirmaciones: `window.gmConfirm` (nunca `window.confirm`). Tras cambios Astro: `make frontend-embed`.

### 7.1 Superficies por fase

| Superficie | Fase | Rol |
|------------|------|-----|
| **Settings → SMTP** | MVP (0–2a) | Solo canal de entrega + preview de entregas |
| **Settings → Token quotas** | MVP | Soft-warn % + recipients FinOps (política, no canal) |
| **Eval suite (Operate)** | MVP | Config notify de la suite |
| **Eval suite / run** | MVP | Config notify + banner sent/skipped |
| **FinOps UI** (users/agents/settings cuota) | 2a | Soft-warn visible |
| **Operate → Alerts** | **UI-O** (D7) | Inbox ops de firings |
| **Operate overview** KPI | UI-O | Card “Alerts 24h” (sent / skipped / failed) |
| **Grafana** | Fase 7 | ✅ Stack opt-in ([`PLAN_PROMETHEUS_GRAFANA`](PLAN_PROMETHEUS_GRAFANA.md)); anomaly F8 diferido; no UI Prom rules *dentro* de Gratia |

**Complemento Settings ↔ Operate (D7):**

| | Settings → SMTP | Operate → Alerts (UI-O) |
|--|-------------------|------------------|
| Pregunta | ¿El canal funciona? | ¿Qué pasó en la plataforma? |
| Contenido | SMTP, Test, últimas entregas | Lista filtrable, detalle, deep-links |
| Volumen | Bajo (debug canal) | Alto (packs + Slack) |
| MVP | **Sí** | **No** (API sí desde Fase 0) |

Reglas de producto **no** van en SMTP: eval → ficha suite; FinOps soft-warn → Token quotas.

### 7.2 Settings → SMTP (MVP)

Panel / acordeón en settings (v2), id `section-smtp`:

1. **Channel — SMTP:** host, port, TLS, from, user; password write-only; estado `configured` / `missing`.
2. **Test channel:** envía mail de prueba → toast OK/error.
3. **Recent deliveries** (read-only, últimos **20–50**): time, kind, resource link, delivery status.
4. Hint si SMTP missing.

FinOps soft-warn % + recipients: sección **Token quotas** (misma página Settings, otra nav).

Eval notify: **Operate → Eval suites** (no Settings).

### 7.3 Operate → Alerts (Fase UI-O) — especificación

**Trigger de ship (cualquiera):** ✅ **cerrado** — se activó el primer kind de pack **Security/Reliability** junto con el slip de **UI-O** (2026-09-06). Rail Operate → **Alerts** activo.

#### 7.3.1 Rail y overview

| # | Ítem Operate | Notas |
|---|--------------|-------|
| … | Webhooks | existente |
| … | **Alerts** | nuevo · `available: true` solo al ship UI-O |
| … | Autoscaling | existente |

Ruta: **`/admin/operate/alerts`**.  
Overview: KPI **Firings 24h** (sent / skipped / failed) + link a la página.

Patrón visual: mismo shell que [`/admin/operate/webhooks`](WEBHOOKS_PLAN.md) (KPIs + toolbar + tabla + empty state).

#### 7.3.2 Wireframe

```
┌─ Alerts ──────────────────────────────────── [Refresh]
│  Platform alert firings (email/Slack delivery).
│  Channel config → Settings → SMTP          [link]
│
│  KPIs: Sent (24h) · Skipped · Failed · By kind (top)
│  Toolbar: search · kind · status · resource type · range (24h/7d/30d)
│
│  Tabla firings…
│  Click fila → panel detalle
└──────────────────────────────────────────────
```

Empty state: “No firings in this range” + si SMTP missing, CTA → Settings.

#### 7.3.3 Tabla

| Columna | Contenido |
|---------|-----------|
| Time | relative + tooltip absolute |
| Kind | badge (`eval.run.regression`, `usage.quota.warning`, …) |
| Severity | info / warning / critical (del firing) |
| Resource | type + name/id + **deep-link** (eval run, user, knowledge, …) |
| Delivery | `sent` / `skipped` / `failed` (+ reason: `no_smtp`, `quiet_hours`, `deduped`) |
| Channel | `smtp` / `slack` / — |
| Actions | Open resource · Copy firing id |

Sin CRUD de “reglas” aquí (D2/D5): las reglas se editan en el recurso (suite) o Settings (canal).

#### 7.3.4 Detalle (panel / `?firing={id}`)

- Cabecera: kind, severity, status, created_at, dedupe_key.
- **Payload** JSON legible (pass_rate, delta, subject, used/limit, …).
- **Recipients** resueltos (emails; no secretos).
- **Delivery attempts** (si hay reintentos): timestamp, error.
- Links: recurso origen, Settings canal.
- Acciones futuras (no MVP UI-O): “Resend” (re-encolar notify) — solo si canal OK; `gmConfirm`.

#### 7.3.5 API (desde Fase 0; UI-O consume)

| Método | Path | Uso |
|--------|------|-----|
| `GET` | `/api/v1/alerts/firings` | Lista paginada + filtros `kind`, `status`, `resource_type`, `since` |
| `GET` | `/api/v1/alerts/firings/{id}` | Detalle + payload |
| `GET` | `/api/v1/alerts/status` | SMTP configured?, quiet hours, counts 24h (Settings + overview) |
| `POST` | `/api/v1/alerts/channel/test` | Test SMTP (`settings.manage`) |

Permisos lectura firings: **D11** (`settings.read` y/o `eval.read`). Mutación canal: `settings.manage`.

#### 7.3.6 Guion funcional (UI-O)

1. Ops abre **Operate → Alerts**.
2. Filtra `failed` / `skipped` últimas 24h.
3. Abre firing → ve “skipped: no_smtp” → link **Settings → SMTP** → configura → Test.
4. Filtra `eval.run.regression` → deep-link al run → acepta/mejora prompt.
5. Con Slack activo: misma tabla; columna Channel distingue smtp/slack.

#### 7.3.7 Qué no es Operate Alerts

- No sustituye **Webhooks** (hechos máquina).
- No es rule builder / monitor CRUD.
- No muestra health Bifrost/Postgres (→ metrics / Grafana / overview health).
- No es el soft-gate banner del agente (in-app).

### 7.4 Eval / FinOps (MVP, sin Operate)

- **Suite:** toggle “Notify on threshold / regression / schedule-only” + recipients (roles multi-select + emails chips, D8).
- **Run:** banner “Alert: sent | skipped (no SMTP) | failed” + link Settings si skipped.
- **FinOps 2a:** toast/banner al cruzar %; recipients desde settings FinOps/defaults instancia (mismos roles/emails); no pause (D6).

### 7.5 Tools plataforma (`gm_*`)

| Tool | Fase | Acción |
|------|------|--------|
| `gm_alerts_status` | ✅ | Canal + counts 24h |
| `gm_list_alert_rules` | ✅ | Catálogo fijo + config resuelta (**default opt-in / off**) |
| `gm_update_alert_rules` | ✅ | PATCH `alert_rules` / `reset=true` (`confirm`) |
| `gm_list_alert_firings` | ✅ | Lista filtrada |
| `gm_get_alert_firing` | ✅ | Detalle |
| `gm_delete_alert_firings` | ✅ | Bulk delete por ids (`confirm`) |
| `gm_test_alert_channel` | ✅ | Test SMTP (`confirm`) |

**Default de packs:** `ResolveRuleConfig` / `RuleEnabled` arrancan con `enabled=false` (opt-in). Vacío `{}` = ninguna regla dispara hasta activarla en UI o vía `gm_update_alert_rules`.

Mutar notify de suite: preferir tools eval existentes (`gm_schedule_eval_suite` / update suite) antes de `gm_update_alert_*`.

---

## 8. Decisiones abiertas

| ID | Estado |
|----|--------|
| **O1–O6** | ✅ cerradas → **D8, D6, D7, D10, D11, D9** |

Ramas menores al implementar (no bloquean diseño): retención/purge de firings; “Resend” en UI-O; secret SMTP en `.secrets` vs `app_settings` cifrado; default exacto `%` soft-warn (80).

---

## 9. Verificación

### MVP (0–2a)

- [ ] Suite umbral bajo + run failing → **1** firing + **1** email (no spam por caso).
- [ ] Regresión vs baseline → email con link al run.
- [ ] Sin SMTP → firing `skipped` + UI hint en Settings/run; eval run **no** falla.
- [x] Soft-warn FinOps al cruzar % → firing + mail; run **no** se pausa en 2a (D6); hard exceed → 403 + outbound **sin** mail humano (D9).
- [x] Dedupe: segundo evento misma clave en ventana → no segundo mail.
- [x] Settings → SMTP: canal + recent deliveries + Test (sin reglas FinOps mezcladas).
- [x] Settings → Token quotas: soft-warn % + recipients FinOps.
- [x] **Rail Operate → Alerts** activo (D7 / UI-O ship).
- [x] Permisos: `eval.manage` / `settings.manage`; no solo `ui.admin_access`.
- [x] Ningún `Emit("alert.fired")` automático (D3).

### UI-O (§7.3) ✅ impl

- [x] `/admin/operate/alerts` lista + filtros + detalle + deep-links.
- [x] Rules + Firings: KPI filter cards, multi-select, bulk actions (enable/disable/severity/reset; delete firings).
- [x] Overview KPI firings 24h.
- [x] Link Settings ↔ Operate bidireccional.
- [x] E2E smoke: firing skipped visible en Operate tras SMTP missing (spec `operate-alerts.spec.ts`).

### Packs 4–6 ✅ impl

- [x] `alerts.Maybe*` hooks en rutas naturales (auth, rbac, users, agentrun, DLQ, sandbox, knowledgesvc, webhook delivery).
- [x] Burst/digest con ventana+umbral (login 10 min/5; rbac 30 min/10) sin mail 1:1 por evento.
- [x] Contadores internos (firings `skipped`/`internal`) no envían email.
- [x] Gap `user.create` auditable en HTTP API.
- [x] `go test -race` verde en `alerts`, `rbac`, `tools/platform`; `go vet` limpio.

---

## 10. Referencias

- Roadmap privado `docs/private/TODO.md` (#14 Grafana · NN 06 ROI alerts)
- [`PLAN_FINOPS_TOKEN_QUOTAS.md`](PLAN_FINOPS_TOKEN_QUOTAS.md) §6.1 soft-warn
- [`PLAN_AGENT_EVALUATION.md`](PLAN_AGENT_EVALUATION.md) — S1 movido
- [`PLAN_ARS_PRODUCT.md`](PLAN_ARS_PRODUCT.md) A3.3
- [`WEBHOOKS_PLAN.md`](WEBHOOKS_PLAN.md) catálogo Emit + patrón UI Operate §13
- [`OPERATIONS.md`](OPERATIONS.md) Prometheus rules recomendadas
- Código: `internal/webhooks/events.go`, `EmitUsageQuotaExceeded`, eval summary/comparison en `eval_runs`
