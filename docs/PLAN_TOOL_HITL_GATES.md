# Plan: Tool gates (mutating / dangerous) + HITL L2

> **Estado:** V1 opt-in implementado (2026-10-19) · **Prioridad:** **media**  
> **Ajuste al ejecutar:** el plan pedía dangerous siempre ON. Eso pararía `gratia-assistant` y cualquier run desatendido. V1 deja `tool_hitl` **apagado por defecto** y, si el editor lo activa, pausa **mutating y dangerous** hasta 2 minutos (`POST /api/v1/hitl-requests/{id}`). La cola vive en Manage → Audit.  
> **Inspiración:** Sokai `MUTATING_TOOLS` / `DANGEROUS_TOOLS` + confirmación (`ai-tools-bridge.ts`)  
> **Informe:** [`INFORME_SOKAI_COSMOS_VS_GRATIAMESH.md`](INFORME_SOKAI_COSMOS_VS_GRATIAMESH.md) · **Backlog:** [`PUBLIC_ROADMAP.md`](../PUBLIC_ROADMAP.md) § *Sokai/COSMOS inspiration*

**Refs:** [`PLAN_GUARDRAILS_IMPLEMENTATION.md`](PLAN_GUARDRAILS_IMPLEMENTATION.md) · [`GUARDRAILS_RULES.md`](GUARDRAILS_RULES.md) · [`PLAN_BROWSER_TOOLS.md`](PLAN_BROWSER_TOOLS.md) · [`PLAN_FINOPS_TOKEN_QUOTAS.md`](PLAN_FINOPS_TOKEN_QUOTAS.md)

---

## 1. Objetivo

Clasificar **todas** las tools (builtin, HTTP, MCP, browser, platform) en tiers de riesgo y exigir **Human-in-the-Loop (L2)** antes de ejecutar acciones mutantes o peligrosas — alineado con madurez L1→L2, no autonomía L4.

| | |
|---|---|
| Complejidad | `S`–`M` |
| ~LOC | ~100–350 |
| Riesgo | medio |
| Superficie | `internal/guardrails/`, `agentrun/`, handlers SSE pause, UI v2 agents/tools |
| Verificación | unit policy · E2E approve/reject · audit event |

**Relación con roadmap #1:** extiende G3 `tool_allowlist` + pause-HITL FinOps; este plan cubre **clasificación por riesgo** y UX de aprobación por tool call.

---

## 2. Problema que resuelve

| Sin esto | Con esto |
|----------|----------|
| `tool_denylist` binario (sí/no) | Tiers: read / mutating / dangerous |
| Agente ejecuta `DELETE` o `evaluateJS` sin freno | Pausa → humano aprueba → continúa o aborta |
| Difícil vender L2 al CISO | Evidencia auditable: quién aprobó qué tool |

**Inspiración Sokai**

- **Mutating:** click, type, navigate, fillForm, …
- **Dangerous:** evaluateJS, injectHTML, readStorage, …
- Default: dangerous requiere confirmación; mutating configurable.

---

## 3. Experiencia funcional (UX)

### 3.1 Admin — Agent / Tool policy

En `/admin/build/agents` → pestaña **Governance**:

| Control | Comportamiento UX |
|---------|-------------------|
| **Tool risk profile** | Preset: `strict` (solo read) · `standard` (mutating con HITL) · `custom` |
| **HITL on mutating** | Toggle + tooltip: *“Pausa el agente antes de modificar sistemas externos o páginas.”* |
| **HITL on dangerous** | Siempre ON, no desactivable en UI (solo bypass admin con `force` auditado) |
| **Approvers** | Por ahora: mismo usuario admin de sesión; futuro: rol `operator` (#6 RBAC) |

En **Settings → Guardrails** (global default para agentes nuevos).

### 3.2 Operador — pausa en chat / run trace

1. Agente emite `tool_calls` mutating → stream SSE envía evento `hitl_required`:
   ```json
   { "type": "hitl_required", "tool": "browser_click", "summary": "Click #enviar en https://…", "run_id": "…" }
   ```
2. UI muestra **tarjeta de aprobación** (no `window.confirm`):
   - Título: *“El agente quiere ejecutar una acción”*
   - Cuerpo: nombre tool + args sanitizados + enlace a política del agente
   - Botones: **Aprobar** (`btn-primary`) · **Rechazar** (`btn-danger`)
3. **Aprobar** → run continúa; evento audit `hitl_approved` con user id.
4. **Rechazar** → agente recibe error tool; mensaje al usuario: *“Acción cancelada por el operador.”*
5. **Timeout** (opcional V1: 15 min) → run `cancelled` + audit.

### 3.3 Chat end-user (`/app`)

- Usuario final **no aprueba** tools peligrosos salvo rol elevado.
- Agente público sector público: HITL solo en consola admin (operador del ayuntamiento ve cola).

### 3.4 FinOps — pause at spend cap (sin confundir)

- **Spend cap HITL** ([`PLAN_FINOPS_TOKEN_QUOTAS.md`](PLAN_FINOPS_TOKEN_QUOTAS.md)): pausa por presupuesto.
- **Tool HITL** (este plan): pausa por riesgo de acción.
- UX distinta: tarjeta “presupuesto” vs tarjeta “acción del agente”.

---

## 4. Modelo de datos (V1)

```text
tools.risk_tier: read | mutating | dangerous  (default por tool_type/name)
agents.tool_hitl: { mutating: bool, dangerous: always true }
agent_runs.pending_hitl: { tool_call_id, summary, expires_at }
audit_log: hitl_requested | hitl_approved | hitl_rejected
```

Registro estático en código para builtin/browser; MCP/HTTP heredan de metadata admin al publicar comando.

---

## 5. Fases

| Fase | Entregable |
|------|------------|
| H1 | Enum `risk_tier` + mapa builtin/MCP/browser |
| H2 | Hook pre-invoke en `agentrun`; SSE `hitl_required` |
| H3 | API `POST /api/v1/agent-runs/{id}/hitl` approve/reject |
| H4 | UI v2 tarjeta aprobación + audit |
| H5 | Preset `strict` en seed sector público |

---

## 6. Avatares / UC

| Avatar | Mensaje |
|--------|---------|
| CISO | “Garbage-in ya no es solo un PDF: es una acción automática con freno humano.” |
| Educación | Docente/operador en el circuito antes de tools externas |
| Sector público (E) | Transparencia: acciones sensibles revisadas |
| FinOps | Evita bucles caros de browser/API sin humano |

---

## 7. Verificación

- [ ] Mutating tool pausa run hasta approve
- [ ] Dangerous denied si policy strict
- [ ] Reject no deja run colgado
- [ ] Audit row con actor + tool + decision
