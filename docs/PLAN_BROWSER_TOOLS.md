# Plan: Browser tool suite (sandbox headless)

> **Estado:** ⬜ pendiente · **Prioridad:** **media** (cola Sokai/COSMOS → GM)  
> **Inspiración:** Sokai `src/core/ai/browser-tools/` (~47 tools, snapshot → `el_N`)  
> **Informe:** [`INFORME_SOKAI_COSMOS_VS_GRATIAMESH.md`](INFORME_SOKAI_COSMOS_VS_GRATIAMESH.md) · **Backlog:** [`PUBLIC_ROADMAP.md`](../PUBLIC_ROADMAP.md) § *Sokai/COSMOS inspiration*

**Refs:** [`SANDBOX_PLAN.md`](SANDBOX_PLAN.md) · [`GUARDRAILS_RULES.md`](GUARDRAILS_RULES.md) · [`PLAN_TOOL_HITL_GATES.md`](PLAN_TOOL_HITL_GATES.md)

---

## 1. Objetivo

Exponer un **vocabulario gobernado de tools de página** (lectura DOM, interacción, forms) como `tool_group` `browser`, ejecutado en **sandbox Chromium/Playwright headless** — no extensión Chrome ni CUA vision-heavy.

Alternativa a Microsoft Foundry Computer Use: snapshot estructurado + IDs de elemento, al estilo Sokai.

| | |
|---|---|
| Complejidad | `L` |
| ~LOC | ~800–1.5k |
| Riesgo | alto (egress, XSS vía `evaluateJS`) |
| Superficie | `internal/tools/browser/`, sandbox runner, guardrails, admin UI v2 |
| Verificación | unit schemas · smoke headless · policy deny dangerous · audit log |

**Dependencias:** sandbox MCP operativo (#5) · admin gate (#4) · [`PLAN_TOOL_HITL_GATES.md`](PLAN_TOOL_HITL_GATES.md) para tools mutating/dangerous.

---

## 2. Problema que resuelve

| Sin esto | Con esto |
|----------|----------|
| Agente no puede operar portales legacy HTML sin CUA caro | Tools `readPageSnapshot`, `click`, `fillForm`, … vía `/v1` |
| Computer Use = screenshots + tokens altos | Snapshot textual + selectores/`el_N` |
| RPA como producto aparte | Capacidad **dentro** del mesh auditado |

**No es:** extensión Sokai, React Flow, autonomía L4 (UC-05), browser por defecto en agentes RAG.

---

## 3. Experiencia funcional (UX)

### 3.1 Admin — Build → Sandboxes (o Tools → Browser)

1. **Habilitar browser sandbox** — toggle “Browser automation (headless)” en sandbox existente o plantilla `browser-v1`.
2. **Allowlist de hosts** — lista de dominios permitidos (ej. `intranet.empresa.gov`, `portal.legacy.local`). Vacío = deny all. Mensaje claro: *“El agente solo navegará a estos hosts.”*
3. **Política de tools** — checkboxes por tier:
   - **Read** (default ON): `readPageSnapshot`, `getElement`, `getTable`, …
   - **Mutating** (default OFF): `click`, `typeText`, `fillForm`, …
   - **Dangerous** (default OFF, requiere HITL): `evaluateJS`, `injectHTML`, `readStorage`, …
4. **Asignar tool_group** al agente — en `/admin/build/agents`: sección “Browser tools” muestra sandbox + hosts efectivos.
5. **Preview de invocación** — en Operate → tool invocations: URL visitada, tool name, args redacted, screenshot thumbnail opcional (solo admin).

### 3.2 Operador — durante un run de agente

1. Agente pide `readPageSnapshot` → operador ve en trace del run el **resumen de página** (elementos interactivos con IDs), no HTML crudo completo.
2. Agente pide tool **mutating** → si HITL activo: chat/run entra en estado *“Esperando aprobación”* con diff legible (*“Click en #submit en https://…”*).
3. Operador **Aprueba / Rechaza** (`gmConfirm` en admin; en chat end-user solo si rol operador).
4. Tool **dangerous** bloqueado por defecto; desbloqueo solo con policy explícita + confirmación obligatoria.

### 3.3 Ciudadano / end-user (`/app`)

- **Por defecto:** sin browser tools en agentes públicos (UC sector público).
- Si un ayuntamiento habilita un subconjunto read-only: el ciudadano **no ve** el browser; solo la respuesta del agente (“según la web oficial…”).

### 3.4 Mensajes de error (copy)

| Situación | UX |
|-----------|-----|
| Host no allowlisted | *“Navegación bloqueada: el dominio no está en la lista permitida del agente.”* |
| Tool dangerous sin policy | *“Esta acción requiere política explícita del administrador.”* |
| Sandbox no disponible | *“Browser automation no configurado en esta instancia.”* |

---

## 4. Arquitectura (V1)

```text
Agente Eino → BuildToolset → browser_* tools
       → HTTP MCP sandbox (Chromium headless)
       → Playwright ejecuta tool (schema Zod-like en Go)
       → resultado JSON + audit row
```

**Fases**

| Fase | Entregable |
|------|------------|
| B1 | Schemas Go para 6 tools: `readPageSnapshot`, `getElement`, `click`, `typeText`, `wait`, `getPageInfo` |
| B2 | Runner headless en sandbox image; host allowlist en `script_policy` / egress |
| B3 | tool_group `browser-read` + `browser-mutating`; wire admin UI v2 |
| B4 | Audit + métricas; ampliar catálogo hasta ~20 tools útiles |
| B5 | Conformance básico ([`PLAN_RUNTIME_CONFORMANCE.md`](PLAN_RUNTIME_CONFORMANCE.md)) |

---

## 5. Avatares / UC

| Avatar / UC | Relevancia |
|-------------|------------|
| Platform IA | Tool gobernado en el mesh |
| CISO | Allowlist + audit |
| Integrador | Pack SOW portales legacy |
| Sector público (E) | Solo read + audit; mutating muy restringido |
| UC-01 | Portales internos legacy |
| UC-05 | **Conflicto** — no prometer autonomía |

---

## 6. Verificación

- [ ] Unit: validación schema por tool
- [ ] Integration: sandbox smoke `readPageSnapshot` + `click` en fixture HTML
- [ ] Policy: `evaluateJS` denied sin flag
- [ ] E2E: admin configura allowlist → agente invoca → audit visible
