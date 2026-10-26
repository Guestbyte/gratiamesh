# Plan: Hermes worker efímero (lecciones COSMOS)

> **Estado:** ⬜ pendiente · **Prioridad:** **media**  
> **Arquitectura base:** [`arquitectura-hermes-v3.md`](arquitectura-hermes-v3.md) (cerebro Go, brazo efímero)  
> **Inspiración:** COSMOS `images/hermes/`, skills apply, vault egress, env passthrough  
> **Informe:** [`INFORME_SOKAI_COSMOS_VS_GRATIAMESH.md`](INFORME_SOKAI_COSMOS_VS_GRATIAMESH.md) · **Backlog:** [`PUBLIC_ROADMAP.md`](../PUBLIC_ROADMAP.md) § *Sokai/COSMOS inspiration*

**Refs:** [`PLAN_CREDENTIAL_EGRESS_VAULT.md`](PLAN_CREDENTIAL_EGRESS_VAULT.md) · [`PLAN_ORG_SKILLS_BULLETIN.md`](PLAN_ORG_SKILLS_BULLETIN.md) · [`SANDBOX_PLAN.md`](SANDBOX_PLAN.md)

---

## 1. Objetivo

Integrar **Hermes upstream** como **Job K8s / proceso efímero** que ejecuta tareas de última milla (I/O, SharePoint, SMB, scripts con skills) bajo orquestación Go/Eino — **sin** pod long-lived ni WebUI por usuario (contraste COSMOS).

| | |
|---|---|
| Complejidad | `XL` |
| ~LOC | ~2k+ |
| Riesgo | alto |
| Superficie | `internal/jobs/`, K8s Job template, imagen adapter, Bifrost inject, skills mount |
| Verificación | Job smoke SharePoint/S3 fixture · logs unificados · no secretos en PVC |

---

## 2. Problema que resuelve

| Sin esto | Con esto |
|----------|----------|
| Go monolito hace I/O pesado en-process | Delegación a worker especializado |
| Skills de integración mezcladas en repo Go | Skills Hermes versionadas + apply |
| Secretos en env del Job | Vault egress ([`PLAN_CREDENTIAL_EGRESS_VAULT.md`](PLAN_CREDENTIAL_EGRESS_VAULT.md)) |

**Lecciones COSMOS (mecanismo, no ciclo de vida)**

- Adapter fino `FROM nousresearch/hermes-agent`
- Skills org en volumen read-only + apply idempotente
- Proxy MITM para credenciales; LLM vía Bifrost en NO_PROXY
- `env_passthrough` si sandbox interno limpia env

---

## 3. Experiencia funcional (UX)

### 3.1 Admin — Jobs / Integrations

1. **Nueva acción “Run Hermes task”** en Operate → Background jobs (o Knowledge → Reindex avanzado):
   - Selector **Skill pack** (desde org bulletin)
   - Selector **Target** (datasource SharePoint, path S3, …)
   - **No campo API key** — copy: *“Las credenciales se inyectan vía bóveda; no se almacenan en el Job.”*
2. **Estado del Job** — timeline: `queued` → `running` → `completed` / `failed` con enlace a logs agregados en UI (un solo run id).
3. **Agent binding** — en agente leaf: flag “Use Hermes worker for tool X” (avanzado; V1 manual desde admin).

### 3.2 Operador — monitoreo

- Dashboard job: duración, exit code, **tokens LLM del worker** (si aplica) atribuidos al run padre.
- Error claro: *“Hermes worker failed: skill `ingest-sharepoint` — ver logs Job `hermes-abc123`.”*

### 3.3 Integrador

- Pack declarativo YAML: skills + imagen pin + política egress → desplegar en N clientes sin fork.

### 3.4 Lo que el usuario final NO ve

- Sin WebUI Hermes embebida.
- Chat `/app` no lanza Jobs directamente en V1.

---

## 4. Flujo técnico

```text
Trigger (API / cron / agent tool)
  → Backend Go planifica (Eino)
  → Crea Job K8s hermes-worker
       env: BIFROST_*, HERMES_HOME, COSMOS_SKILLS_ORG (read-only)
       HTTPS_PROXY → credential vault (API calls only)
  → Hermes ejecuta skill
  → Callback / poll status → Postgres background_jobs
  → Logs → usage_log + centralized view
```

---

## 5. Fases

| Fase | Entregable |
|------|------------|
| HW0 | Imagen adapter + pin versión; smoke `hermes --version` |
| HW1 | Job template + `background_jobs` kind `hermes_worker` |
| HW2 | Skills org mount + apply ([`PLAN_ORG_SKILLS_BULLETIN.md`](PLAN_ORG_SKILLS_BULLETIN.md)) |
| HW3 | Vault egress para worker |
| HW4 | Tool agent `hermes_run_task` (opcional) + UI Operate |
| HW5 | Conformance Job lifecycle |

---

## 6. Avatares / UC

| Avatar / UC | Uso |
|-------------|-----|
| Platform IA | Última milla sin ensuciar monolito |
| CISO | Secretos fuera del filesystem del worker |
| Integrador | Pack repetible |
| UC-01 | Ingesta SharePoint/git vía worker |
| Sector público (E) | Ingesta fuentes abiertas; sin twin |

---

## 7. Anti-patrones

- Hermes como servicio 24/7 por usuario (COSMOS twin).
- Fork de upstream Hermes en el monolito Go.
- WebUI Hermes en Astro embed.

---

## 8. Verificación

- [ ] Job completa ingest fixture sin secret en logs
- [ ] Failed Job → DLQ / retry policy
- [ ] Skills apply idempotente (2× apply = mismo estado)
