# Plan: Prometheus + Grafana (stack opt-in de observabilidad)

> **Estado:** 🛠️ MVP F1–F2 + F3 (PG RO) + F4–F6 · grill cerrado 2026-09-05 · **Actualizado:** 2026-09-06 · §3.6 oportunidades Audit + Alertas (doc only)  
> **Encaje roadmap:** **#14** (Grafana / anomaly / ROI) · sustituye el alcance “solo docs” de [`PLAN_ALERTS.md`](PLAN_ALERTS.md) fase 7  
> **No confundir con:** plano de **alertas in-app** (SMTP/Slack + `alert_firings`) · Operate `/v2/operate/metrics` · Marimo ([`PLAN_MARIMO_ADMIN.md`](PLAN_MARIMO_ADMIN.md) — descartado)  
> **Refs:** [`OPERATIONS.md`](OPERATIONS.md) §2 · [`PLAN_RBAC_AND_KEYCLOAK.md`](PLAN_RBAC_AND_KEYCLOAK.md) §1 avatares · [`PLAN_CLI_PLATFORM_INSTALL.md`](PLAN_CLI_PLATFORM_INSTALL.md) · `deploy/k3s-dev/README.md` (próximos pasos)

---

## 0. Objetivo

Al instalar GratiaMesh (Helm / `platform install` / `make prod`), el admin puede **activar opcionalmente** un stack **Prometheus + Grafana** ya cableado a:

1. **Métricas de proceso** vía scrape de `GET /metrics` (API ± worker).
2. **Datos de negocio en PostgreSQL** (`usage_log`, jobs, eval, health agregados) vía datasource Grafana **read-only**.
3. **Dashboards provisionados** (uno base + variantes por **avatar GTM**).
4. **Alerting de ops** en Prometheus/Grafana, con libertad del admin para crear dashboards y alertas propios.
5. **SSO / RBAC alineado** con el IdP de la instancia cuando exista OIDC (P3); hasta entonces, acceso Grafana acotado + deep-link desde Operate.

**Default de producto:** stack **off** (RAM/CPU; OSS evaluators lite). Opt-in explícito.

---

## 1. Decisiones de diseño (recomendadas)

| # | Tema | Decisión recomendada | Alternativa descartada |
|---|------|---------------------|------------------------|
| **D1** | Qué desplegar | **Prometheus plain Deployment + Grafana** (mínimo). Sin Prometheus Operator / CRDs en el bundled (grill: A). Sin Alertmanager dedicado al inicio si Grafana Unified Alerting basta. | kube-prometheus-stack / Operator como default · node/kube exporters on por defecto |
| **D2** | Cómo se activa | **Off por defecto (grill A).** Opt-in: Helm `--set observability.enabled=true` / `make observability-up` / futuro flag CLI. Sin pregunta interactiva obligatoria en MVP Helm. | On por defecto en prod-local · compose profile |
| **D3** | Dónde vive | **Mismo namespace** del release (subchart / templates del chart `gratiamesh`) o namespace `*-obs` hermano | Cluster monitoring externo *obligatorio* (sigue permitido: “bring your own Prom”) |
| **D4** | Fuentes de datos | **MVP (grill A):** solo Prometheus. **Post-MVP (F3+):** + PostgreSQL rol RO + vistas (`usage_log`, jobs, eval…). | Solo PG · PG obligatorio en el primer ship del stack |
| **D5** | Auth scrape `/metrics` | Token `sl_*` (o JWT) con **solo** `metrics.view`, en Secret + `authorization: Bearer` del scrape config. Mantener `/metrics` autenticado. **MVP scrapea API y worker** (grill: puerto metrics en worker, p.ej. `:9091`). | Abrir `/metrics` sin auth · segundo puerto “insecure” sin NetworkPolicy estricta · solo API sin plan de worker |
| **D6** | SSO Grafana ↔ Gratia | **Fase SSO-A (grill):** un solo usuario **admin** Grafana (password en Secret); Viewer/Editor multi-user = SSO-B tras OIDC P3. Link desde Operate. | Cookie JWT Gratia en iframe · sync 1:1 roles GM→Grafana en MVP · usuarios Grafana de fábrica múltiples |
| **D7** | Motor de alertas ops | **Grafana Unified Alerting.** Seed = reglas de salud plataforma; en MVP el aviso se ve **en Grafana** (grill: A — sin email/Slack/webhook obligatorio). Contact point webhook = fase posterior documentada. No reutilizar SMTP de `PLAN_ALERTS`. | PagerDuty nativo · mirror a firings · SMTP producto en seed |
| **D8** | Relación con `PLAN_ALERTS` | **Planos distintos.** Firings SMTP = política humana de producto. Prom/Grafana = infra, rates, anomaly spend (F8), DLQ spikes. **Sin mirror** automático firing ↔ alerta Grafana. Seed F5 = salud plataforma (grill B). | Unificar todo en un solo motor · anomaly por agente en MVP del stack |
| **D9** | Libertad del admin | Folder **“GratiaMesh / Official”** (provisionado, read-only o overwrite-on-upgrade). Folder **“Custom”** (Editor libre: dashboards + alert rules). | Solo dashboards fijos sin edición |
| **D10** | Avatares | Dashboards por avatar GTM en el **roadmap**. **MVP (grill A):** un solo Official **Overview/Platform**; resto (CISO, FinOps, Education, PublicOps) post-MVP. Avatar ≠ rol RBAC. | Batería completa de avatares en el primer ship |

---

## 2. Contexto actual (investigación 2026-09-05)

| Pieza | Estado hoy |
|-------|------------|
| `GET /metrics` | ✅ texto Prometheus; gated por `metrics.view` ([`routes_system.go`](../gratia-backend/internal/server/routes_system.go)) |
| Contadores | ✅ uptime, mem, goroutines, queue, RAG, extraction, eval, autoscaling, guardrails, context_policy, … ([`handlers/metrics.go`](../gratia-backend/internal/handlers/metrics.go), `internal/metrics/`) |
| Operate metrics | ✅ parsea `/metrics` + overview API ([`/v2/operate/metrics`](../gratia-frontend/src/pages/v2/operate/metrics.astro)) |
| Helm chart | ❌ sin Prometheus/Grafana; README k3s-dev lista “añadir prometheus + grafana” como próximo paso |
| `make dev-observability` | ⚠️ citado en `STATUS.md` / `AGENTS.md`; **no existe** target en Makefile raíz — gap a cerrar al implementar |
| Tracing | ✅ OTLP LangSmith/Langfuse opt-in (independiente de este plan) |
| `#14` / fase 7 alerts | 📋 “docs scrape + anomaly ROI”; Marimo descartado en favor de Grafana |
| OIDC Gratia | 📋 P3 ([`PLAN_RBAC_AND_KEYCLOAK.md`](PLAN_RBAC_AND_KEYCLOAK.md)) — prerequisito SSO-B |
| KEDA sandbox | Plan menciona `http://prometheus.monitoring:9090` ([`SANDBOX_PLAN`](SANDBOX_PLAN.md) §6.1) — alinear URL interna del stack opt-in |

### Gap crítico para scrape

Prometheus no tiene cookie de sesión admin. Hace falta **credencial de scrape** (API key) o endpoint interno cluster-only. **D5** elige API key acotada: compatible con auth actual y auditable.

---

## 3. Arquitectura propuesta

```text
                    ┌──────────────────────────────┐
  Admin browser ───►│ Grafana (:3000 / Ingress)    │
                    │  DS: Prometheus              │
                    │  DS: Postgres (RO views)     │
                    │  Alerting + folders Avatar   │
                    └───────────┬──────────────────┘
                                │
              ┌─────────────────┴─────────────────┐
              ▼                                   ▼
     ┌─────────────────┐                 ┌────────────────┐
     │ Prometheus      │──scrape Bearer──►│ Gratia API     │
     │                 │   /metrics       │ (+ worker opt) │
     └─────────────────┘                 └───────┬────────┘
                                                 │
                                                 ▼
                                         ┌───────────────┐
                                         │ PostgreSQL    │
                                         │ gratia.*      │
                                         │ + views RO    │
                                         └───────────────┘

Planos de aviso (no mezclar):
  Dominio humano  → PLAN_ALERTS (SMTP/Slack + firings)
  Ops / rates     → Grafana / Prometheus Alerting
  Integraciones   → outbound webhooks
```

### 3.1 Componentes Helm (`observability.*`)

| Key | Default | Notas |
|-----|---------|-------|
| `observability.enabled` | `false` | Master switch |
| `observability.prometheus.enabled` | `true` si master | PVC pequeño; retención p.ej. 15d |
| `observability.grafana.enabled` | `true` si master | Ingress `grafana.<domain>` o path `/grafana` |
| `observability.grafana.adminPassword` | Secret generado | `make secrets-init` / CLI |
| `observability.scrape.apiKeySecret` | — | Referencia a Secret con `sl_*` |
| `observability.postgres.roUser` | `gratiamesh_grafana` | Password en Secret; grants solo vistas |
| `observability.dashboards.avatars` | lista | Qué folders provisionar |
| `observability.kubeMetrics` | `false` | Opt-in node/cadvisor (heavy) |

**Bring-your-own:** `observability.mode: bundled | external`. External = snippet de scrape job (plain Prometheus) + import de dashboards JSON (`deploy/observability/dashboards/`). **Sin** Prometheus Operator / `ServiceMonitor` como entregable (grill: A).

### 3.2 PostgreSQL read-only

No dar a Grafana la `DATABASE_URL` de escritura del api.

1. Migración Goose: rol/vistas (o doc SQL one-shot en chart Job) p.ej.:
   - `gratia_metrics.v_usage_daily` — tokens in/out por día, `user_id`, `agent_id`, `llm_id`
   - `gratia_metrics.v_jobs_status` — counts `background_jobs` por status/kind
   - `gratia_metrics.v_eval_runs_summary` — pass_rate, status
   - `gratia_metrics.v_knowledge_health` — status colecciones / index runs
2. **Prohibido** en vistas: secrets, `api_keys` plaintext, password hashes, bodies de chat, blobs branding.
3. Grafana datasource: user RO, `max open connections` bajo, timeout corto.

### 3.3 Dashboards por avatar

Fuente avatares: [`PLAN_RBAC` §1.2](PLAN_RBAC_AND_KEYCLOAK.md) + [`PRODUCT_STRATEGY`](private/docs/PRODUCT_STRATEGY.md) (privado).

| Folder / dashboard | Avatar | Cuándo | Paneles núcleo |
|--------------------|--------|--------|----------------|
| **Overview / Platform** | A — Platform IA (default MVP) | **MVP (grill)** | HTTP p95/error · agent runs · RAG counters · jobs queue · extraction errors · autoscaling · mem/goroutines |
| **CISO** | B — CISO/GRC | ✅ dashboard Prom (parcial) | Guardrail blocks · doom-loop · knowledge degraded · **audit = oportunidad §3.6-A** (hoy sin paneles `audit_events`) |
| **FinOps** | C — FinOps | ✅ Prom + **PG F3** | Tokens por agent/user/model (PG) · quota blocks · anomaly F8 pendiente |
| **Education** | D/G | ✅ Prom + PG carga aula | Cuotas pedagógicas · runs cortados · top users (PG) |
| **Data Engineer** | **DE** | ✅ MVP dashboard + gauges PG/S3 + alertas seed + **PG inventory** | Ingesta/sync/reindex · knowledge/embeddings · **tamaño PG+S3** · datasources · RAG/graph — [`PLAN_DATA_ENGINEER_DASHBOARD.md`](PLAN_DATA_ENGINEER_DASHBOARD.md) |
| **PublicOps** | P — UC-07 | post-MVP | Sandbox invokes · MCP errors · cold start |

JSON versionados en `deploy/observability/dashboards/*.json` + ConfigMap provisioning. Upgrade de chart puede **sobrescribir Official**; nunca tocar folder Custom.

### 3.4 SSO / RBAC

| Fase | Comportamiento |
|------|----------------|
| **SSO-A** (sin OIDC Gratia) | Grafana login local (admin + opcional viewers). Operate → Metrics: botón “Open Grafana” (URL + hint). Documentar: no hay sync de usuarios GM. |
| **SSO-B** (tras OIDC P3) | Mismo issuer Keycloak/Entra. Client Grafana separado (checklist Obot dual-app). Claim `groups` → Grafana org role. Recomendación: grupo IdP `gratiamesh-metrics-viewers` → Grafana Viewer; `gratiamesh-metrics-editors` → Editor. |
| **Authz fina** | Grafana **no** reutiliza `HasPermission` de GM. Aproximación: quien tiene `metrics.view` en GM debería estar en grupo Viewer; `settings.manage` o rol ops → Editor. Documentar matriz; automatizar sync groups solo si OIDC groups sync (P3) ya alimenta IdP. |

**No-go:** confiar en cookie JWT `SameSite=Strict` de Gratia dentro de iframe Grafana cross-subdomain sin reverse-proxy same-site y auth proxy bien diseñado.

### 3.5 Sistema de alertas (Prometheus / Grafana)

#### Seed (provisionado)

Migrar/ampliar rules de [`OPERATIONS.md`](OPERATIONS.md) §2 a:

- `deploy/observability/rules/gratiamesh.yml` (PrometheusRule o file_sd), **y/o**
- Grafana alert rules exportadas en provisioning.

Alertas seed mínimas:

| Alerta | Señal | Severidad |
|--------|-------|-----------|
| HighErrorRate | `rate(gratia_http_requests_total{status=~"5.."}[5m])` | warning |
| DLQGrowing | `gratia_failed_jobs_total` / gauge jobs failed | warning |
| MemoryHigh | `gratia_memory_alloc_bytes` | warning |
| AutoscalerDryRun / Applied | gauges 24h | info / warning |
| SpendAnomaly (MVP #14) | tokens/hora vs baseline (recording rule o Grafana math) | warning → contact point |

Contact points seed: **ninguno externo en MVP** (grill: el firing se consulta en Grafana UI). Webhook/Slack ops = fase posterior documentada; **no** reusar SMTP de Settings → Alerts.

#### Libertad del admin (D9)

- Rol **Editor**: crear dashboards, folders Custom, alert rules, contact points.
- Rol **Viewer**: solo lectura Official + Custom compartidos.
- Documentar en Operate / OPERATIONS: “alertas de producto (eval fail, soft-warn cuota) → Settings/Operate Alerts; alertas de infra/ROI time-series → Grafana”.

#### Anomaly ROI (`finops.spend_anomaly`)

- **No** es firing SMTP del MVP de [`PLAN_ALERTS`](PLAN_ALERTS.md).
- Implementación preferida: query PG/Prom en Grafana + alert rule; opcionalmente más adelante un pack FinOps-ext que *también* cree firing si el cliente quiere mail de negocio.
- Placeholder histórico `app_settings.cost_alerts_enabled` ([`OPERATIONS.md`](OPERATIONS.md) § token waste) → al implementar, preferir flag Helm/Grafana o setting “enlace a regla Grafana”, no un segundo motor ad-hoc.

### 3.6 Oportunidades abiertas (documentadas, sin implementar)

No hay Official dedicado ni UI Grafana “de alertas de producto”. Quedan como backlog consciente:

| Oportunidad | Hoy | Gap | Dependencias / notas |
|-------------|-----|-----|----------------------|
| **A · Dashboard Audit (Official / CISO+)** | CISO muestra guardrails/doom-loop/RAG/HTTP; **no** paneles de `audit_events`. No hay series `gratia_audit_*`. Trail vive en PG + `gm_audit_search` + webhooks `audit.recorded` / `rbac.denied`. | Vista time-series o tablas: denegaciones RBAC, mutaciones sensibles por action/actor, volumen audit. | Preferible **F3 PG RO** (`v_audit_*` segura) antes que inventar counters en `/metrics`. Ampliar CISO o JSON `audit.json`. Seguir aviso CISO: no priorizar audit si la cobertura de `Record` es parcial. |
| **B · Superficie Alertas (ops + producto)** | **Ops:** Grafana Unified Alerting con seed parcial (`MemoryHigh`, `JobsPendingHigh`, + DE: embed/ingest/pg size). **Producto:** firings SMTP en Settings + API `/api/v1/alerts/firings`; **sin** Operate `/v2/operate/alerts` (UI-O ⬜ en [`PLAN_ALERTS`](PLAN_ALERTS.md)). **Sin** dashboard Official “Alertas”. | (1) Completar seed ops (HighErrorRate, DLQGrowing, Autoscaler, SpendAnomaly). (2) UI-O inbox producto. (3) Opcional: panel Grafana de firings vía PG RO — **sin** mirror Grafana↔`alert_firings` (D8). | Planos separados (D7/D8). Contact points externos Grafana ≠ SMTP Settings. |

**No-go de estas oportunidades:** unificar motores de alerta; dashboard Audit sin vistas RO o sin política de retención; exponer `detail` crudo con PII en paneles públicos.

---

## 4. Fases de implementación

Formato AGENTS.md: Complejidad / ~LOC / riesgo / superficie / verificación. **Sin estimación temporal.**

| Fase | Entrega | Métrica | Deps |
|------|---------|---------|------|
| **0 · Diseño + repo layout** | Este plan · dirs `deploy/observability/{dashboards,rules,grafana}` · stub values | `S` / ~docs+dirs / bajo | — |
| **1 · Scrape path** | Secret API key scrape · doc curl · **metrics HTTP en worker** (`:9091`) · scrape jobs api+worker · NetworkPolicy | `M`–`L` / ~250 / medio (auth+surface worker) | API key `metrics.view` |
| **2 · Bundled Prom+Grafana** | Templates/subchart · Ingress · datasources Prom | `L` / ~400 Helm / medio (RAM) | F1 |
| **3 · PG RO + vistas** | ✅ Migración `00082` `gratia_metrics.*` · datasource Grafana · paneles Official | `M`–`L` / ~300 SQL+Helm / medio (seguridad datos) | F2 |
| **4 · Dashboards avatar** | JSON Official (Platform, FinOps, CISO mínimo; resto iterativo) | `M` / ~JSON / bajo | F2–F3 |
| **5 · Alerting seed** | Rules + contact point webhook · doc OPERATIONS | `M` / ~200 / bajo | F2 |
| **6 · UX Gratia** | Link Operate/Settings · `make observability-up` / CLI flag · fix `dev-observability` | `S`–`M` / ~FE+Make / bajo | F2 |
| **7 · SSO-B** | Grafana OAuth + matriz grupos · runbook IdP | `L` / ~docs+Helm / alto (auth) | OIDC P3 |
| **8 · Anomaly ROI** | Recording/alert FinOps + dashboard | `M` / ~150 / medio (falsos positivos) | F4–F5 |

**MVP instalable útil:** fases **1–2 + 4 (dashboards Prom) + 5–6** (stack on, scrape api+worker, dashboards pulso, rules seed, link Operate).  
**PG RO + FinOps panels + anomaly:** F3 → F4 ampliación → F8.  
**SSO:** F7.

### Orden

```text
0 → 1 (scrape api+worker) → 2 (Prom plain + Grafana) → 4 (dashboards pulso) → 5 (alert rules UI)
                                                      └→ 6 (link Operate / make)
         F3 (PG RO) → F4 ampliación FinOps panels → F8 anomaly
         OIDC P3 → F7 SSO
```

---

## 5. Encaje con instalación

| Camino | Cómo se activa |
|--------|----------------|
| `deploy/k3s-dev` | `helm upgrade --set observability.enabled=true` o `make observability-up` |
| `values-prod.yaml` / prod-local | Comentario + toggle documentado en [`DEPLOY.md`](DEPLOY.md) |
| `gratiamesh platform install` | Flag `--observability` (extiende [`PLAN_CLI_PLATFORM_INSTALL`](PLAN_CLI_PLATFORM_INSTALL.md) § resumen técnico) |
| External Prom | `observability.mode=external` + instructivo scrape + `kubectl apply -f dashboards` |

**Recursos orientativos (bundled, sin kubeMetrics):** +0.5–1.5 Gi RAM cluster. Documentar umbral en preflight CLI.

---

## 6. Seguridad

| Riesgo | Mitigación |
|--------|------------|
| `/metrics` filtrado a Internet | Auth obligatoria; NetworkPolicy scrape-only; no exponer Prom UI sin auth |
| Grafana → PG lee secretos | Solo vistas; deny tables sensibles; secret rotation |
| API key scrape con privilegios de más | Key dedicada **solo** `metrics.view`; rotación documentada |
| Alertas spam / solape SMTP producto | D8: planos separados; contact points ops ≠ firings eval |
| SSO mal mapeado → Editor a todos | Default Viewer; Editor opt-in por grupo IdP |
| PVC Prometheus llena disco | Retención corta + PVC size en values |

---

## 7. Fuera de alcance (explícito)

- Sustituir Operate metrics / overview in-app.
- Embeber Grafana en el binario distroless o en Astro.
- Marimo / notebooks SQL en admin.
- Multi-tenant Grafana orgs = multi-tenant Gratia SaaS.
- Sync bidireccional alertas Grafana ↔ `alert_firings`.
- Obligar kube-prometheus-stack completo en evaluadores OSS.
- Tracing Jaeger UI en este plan (OTLP sigue opt-in LangSmith/Langfuse).

---

## 8. Criterios de aceptación (MVP F1–F5)

- [ ] `observability.enabled=false` → cero pods Prom/Grafana.
- [ ] `enabled=true` → Prometheus scrapea `/metrics` con Bearer y aparece `gratia_uptime_seconds`.
- [ ] Grafana login admin local; datasource **Prometheus** verde (PG RO = post-MVP).
- [ ] ≥1 dashboard Official de **pulso** (Platform/Overview) con paneles vivos.
- [ ] ≥1 alert rule seed evaluable (puede estar en estado OK).
- [ ] Admin Editor puede crear dashboard en folder Custom y una alerta propia sin tocar Official.
- [ ] Documentado en `OPERATIONS.md` + enlace desde `PLAN_ALERTS` fase 7.
- [ ] No se exponen tablas con secretos vía datasource PG.

---

## 9. Relación con otros docs (actualizar al implementar)

| Doc | Cambio esperado |
|-----|-----------------|
| [`PLAN_ALERTS.md`](PLAN_ALERTS.md) fase 7 | Apuntar a **este plan**; “docs only” → “stack opt-in + dashboards” |
| [`PLAN_MARIMO_ADMIN.md`](PLAN_MARIMO_ADMIN.md) | Ya apunta a #14; mantener Grafana como camino |
| [`OPERATIONS.md`](OPERATIONS.md) | Sección “Bundled Prometheus/Grafana” + scrape key |
| [`DEPLOY.md`](DEPLOY.md) / k3s-dev README | Toggle + recursos |
| [`PLAN_CLI_PLATFORM_INSTALL.md`](PLAN_CLI_PLATFORM_INSTALL.md) | Flag `--observability` en resumen técnico |
| [`AGENTS.md`](../AGENTS.md) / `STATUS.md` | Corregir `make dev-observability` cuando exista |
| `SANDBOX_PLAN` KEDA | URL Prometheus del stack bundled |

---

## 10. Preguntas abiertas (no bloquean F0–F2)

1. ~~¿Ingress path `/grafana` vs subdominio?~~ → **Cerrado (grill): A — subdominio** `grafana.<domain>`.
2. ~~¿Scrape worker?~~ → **Cerrado (grill): B — MVP scrapea API + worker.** Worker expone HTTP metrics (p.ej. `:9091/metrics`) con el mismo Bearer `metrics.view`; Service + scrape job + NetworkPolicy. Superficie extra en F1–F2 (no defer).
3. ~~¿Prometheus Operator vs plain?~~ → **Cerrado (grill): A — Prometheus plain Deployment** en bundled (ConfigMap scrape, sin CRDs). External = BYO + snippet scrape + JSON dashboards; sin ServiceMonitor como entregable de producto.
4. ~~¿Spend anomaly en seed?~~ → **Cerrado (grill): B.** MVP salud plataforma; anomaly por agente = F8.
5. ~~¿Destino aviso Grafana?~~ → **Cerrado (grill): A.** MVP = visible en UI Grafana; sin email/Slack/webhook obligatorio. Webhook ops = posterior; no SMTP de producto.
6. ~~¿Quién edita en Grafana pre-SSO?~~ → **Cerrado (grill): A.** Un solo admin Grafana (Secret). Multi-usuario / Viewer = SSO-B (OIDC P3).
7. ~~¿Gráficos del primer ship?~~ → **Cerrado (grill): A.** MVP = dashboards de **pulso** (Prometheus). Datasource PG + paneles de gasto = F3+.
8. ~~¿Cuántos Official día 1?~~ → **Cerrado (grill): A.** Un solo dashboard Official Overview/Platform; avatares extra = post-MVP.
9. ~~¿Cómo se enciende?~~ → **Cerrado (grill): A.** Off por defecto; opt-in explícito (Helm/make/flag). Sin prompt interactivo obligatorio en MVP.

### Grill 2026-09-05 — resumen de cierres

| # | Decisión |
|---|----------|
| 1 | Grafana en **subdominio** `grafana.<domain>` |
| 2 | Scrape **API + worker** (puerto metrics worker en MVP) |
| 3 | Prometheus **plain Deployment** (sin Operator) |
| 4 | Anomaly FinOps por agente **después** (F8); seed = salud plataforma |
| 5 | Alertas Grafana MVP **solo UI** (sin mail/webhook) |
| 6 | Un **admin** Grafana hasta SSO |
| 7 | Primer ship = dashboards **pulso** (solo Prom); PG después |
| 8 | Un Official **Overview/Platform** día 1 |
| 9 | Stack **off** por defecto; opt-in explícito |

---

## 11. Resumen ejecutivo

GratiaMesh ofrecerá un **add-on de observabilidad opt-in (off por defecto)**: Prometheus plain scrapea API+worker, Grafana en subdominio con un admin y un dashboard Official de pulso, alertas de salud visibles en Grafana (sin mail en MVP), libertad de edición en folders Custom. Postgres RO, dashboards por avatar, anomaly FinOps y SSO llegan en fases posteriores. El plano de alertas humanas (`PLAN_ALERTS`) no se sustituye.
