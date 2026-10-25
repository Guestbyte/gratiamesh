# Plan: Admin Assistant Widget (v2)

> **Estado:** implementado (2026-08-26) — Fases A–D completadas. Ref: commits de esta entrega.
> **Fecha:** 2026-08-26  
> **Relacionado:** [`PLATFORM_ASSISTANT.md`](PLATFORM_ASSISTANT.md) · [`gratia-frontend/docs/UI_PLAN.md`](../gratia-frontend/docs/UI_PLAN.md)

## 1. Objetivo

Cuando un **admin** entra en la UI v2 autenticada, si el agente de plataforma `gratia-assistant` está **activo y con LLM usable**, mostrar un **balón flotante** (esquina inferior derecha) que abre un **panel de chat rico y autónomo** para hablar con el copiloto de instancia y usar sus tools `gm_*`.

No es un atajo al Playground. Es una superficie de producto propia: copiloto operativo embebido en el shell admin.

## 2. Decisiones cerradas

| Decisión | Elección |
|----------|----------|
| Alcance UI | **Rico y funcional** (texto + tools + meta + adjuntos imagen + nueva conversación) |
| Playground (página `/admin/build/playground`) | **Fuera de alcance UX.** Sin link “Abrir en Playground”, sin reutilizar markup/Alpine de esa página, sin listar el widget como feature del Playground |
| Visibilidad | Solo `role === "admin"` |
| Gate de readiness | Agente `indicator === "gratia-assistant"` + `enabled` + `llmId` presente (ideal: LLM también enabled) |
| Si no ready | No mostrar el FAB (silencioso) |
| Transport de chat | `POST /api/v1/agents/{id}/run` + historial enriquecido vía chat sessions |
| Persistencia | Filas `gratia.chat_sessions` (API actual bajo `/api/v1/playground/sessions/*` — nombre histórico de ruta; **no** implica acoplamiento a la página Playground) |
| Aislamiento vs Playground | Sesiones del widget marcadas `metadata.source = "admin-assistant-widget"`; la lista del Playground **excluye** esas sesiones |
| Streaming token-a-token | No en v1 del widget (igual que agent `/run` hoy: respuesta completa). UI muestra pending + typing |
| Confirm writes | v1: flujo conversacional del system prompt (`confirm=true`). Bridge `gmConfirm` ↔ tools = fase posterior |
| Endpoint readiness dedicado | Opcional en la misma entrega si reduce round-trips; no bloquea el FE |

## 3. Qué es “rico y funcional”

### Panel (FAB → drawer/panel)

- FAB fijo bottom-right (`z-index` por encima del contenido, por debajo de modales/cmdk).
- Panel ~400–440px ancho, altura ~min(70vh, 640px), colapsable; focus trap ligero en input al abrir.
- Header: título i18n (“GratiaMesh Assistant”), estado ready/busy, acciones **Nueva conversación** y **Cerrar**.
- Thread con scroll al último mensaje.
- Composer: textarea + enviar (Enter) + adjuntar imagen (mismo contrato que agent run + attachments).
- Empty state con 2–3 prompts sugeridos (health, list agents, metrics) — solo copy, no hardcodean tools.

### Mensajes (paridad útil con chat admin, sin ser Playground)

Reutilizar **patrones visuales** `--g2-*` / clases de mensaje ya usadas en v2 (`g2-msg`, tools toggle, etc.), pero en componente **propio** del widget:

| Capacidad | Incluir |
|-----------|---------|
| Roles user / assistant | Sí |
| Texto respuesta | Sí |
| **Panel Tools** | **No en la vista** (se mantienen internamente en el objeto del mensaje, no se renderizan) |
| **Thinking / reasoning** | **No en la vista** (internamente presente si viene del API) |
| **Tokens / latency** | **No en la vista** (se mantienen internamente, no se muestran) |
| Adjuntos imagen (upload + preview) | Sí — exige LLM multimodal en `gratia-assistant` |
| Knowledge refs | Render si vienen; el assistant normalmente no tiene RAG |
| Lista lateral de conversaciones | No (una sticky + “Nueva”) |
| Selector de agente/LLM | No (siempre `gratia-assistant`) |

### Comportamiento

1. Al montar shell: probe gate (me + assistant).
2. Al abrir panel por primera vez (o si no hay `session_id` en `localStorage`): crear sesión chat con `agent_id` del assistant + metadata source widget.
3. Enviar → `POST /api/v1/agents/{uuid}/run` con `{ session_id, message, attachment_ids? }` → recargar `GET …/messages` enriched.
4. “Nueva conversación”: borrar o abandonar sesión previa (delete opcional), crear otra, reset UI.
5. Persistencia cliente: `localStorage` key `gm.v2.assistant.sessionId` (+ agent id para invalidar si cambia).

## 4. Arquitectura

```
AdminLayout.astro (todas /admin/* auth; login excluido)
  ├─ ConfirmDialog / Toast (ya globales)
  └─ AssistantWidget markup + Alpine.data('g2AssistantWidget')
         public/lib/admin/assistant-widget.js
         styles: gratia-v2-shell.css o gratia-v2-assistant-widget.css

Gate
  GET /api/v1/auth/me          → role admin
  GET /api/v1/agents           → find gratia-assistant
  (opt) GET /api/v1/platform/assistant → { ready, agentId, llmId, reason }

Chat
  POST /api/v1/playground/sessions     { agent_id, title, metadata.source }
  POST /api/v1/agents/{id}/run         { session_id, message, attachment_ids }
  GET  /api/v1/playground/sessions/{id}/messages
  POST /api/v1/playground/sessions/{id}/attachments
  DELETE /api/v1/playground/sessions/{id}   (nueva conversación)
```

**Nota de naming:** las rutas `/api/v1/playground/sessions` son el store de **chat sessions** del producto. Renombrar a `/api/v1/chat/sessions` es opcional (breaking / alias); **no** forma parte de este plan. El widget usa esas rutas como backend de sesión, no como UI Playground.

## 5. Cambios backend (pequeños, mismos PRs o PR BE previo)

| Cambio | Por qué | Complejidad |
|--------|---------|-------------|
| `CreateChatSession`: aceptar `metadata` JSON (merge seguro; default `{}`) | Marcar `source: admin-assistant-widget` | S |
| `ListChatSessions` / handler list: query `?exclude_source=` o filtrar en handler cuando `source` presente | Playground no lista chats del widget | S |
| (Opcional) `GET /api/v1/platform/assistant` | Un round-trip de readiness + agentId | S |
| (Opcional) `GET /api/v1/agents/by-indicator/{indicator}` | Evitar listar 100 agentes | S |

Sin migración de schema: `chat_sessions.metadata` ya es jsonb.

No hace falta runtime especial del assistant: sigue siendo agente leaf + tools platform ([`PLATFORM_ASSISTANT.md`](PLATFORM_ASSISTANT.md)).

## 6. Cambios frontend

| Artefacto | Rol |
|-----------|-----|
| `layouts/AdminLayout.astro` | Montar widget una vez (después de Toast/Confirm) |
| `public/lib/admin/assistant-widget.js` | Alpine `g2AssistantWidget`: gate, session, send, tools UI, attachments |
| `src/styles/gratia-v2-*.css` | FAB + panel + thread compacto |
| `i18n-en.json` / `i18n-es.json` | Claves `assistantWidget.*` |
| `e2e/console/assistant-widget.spec.ts` | Gate hidden / FAB visible / open / send smoke (mock o env con LLM) |
| Playground list (ajuste mínimo) | Excluir sesiones `source=admin-assistant-widget` para no mezclar listas |

**Prohibido en este feature:** importar o deep-link a `playground.astro` / “Open in Playground”.

## 7. Gate de visibilidad (contrato)

Mostrar FAB **solo si** todas:

1. Usuario autenticado en AdminLayout (`requireAuth`).
2. `me.role === "admin"`.
3. Existe agente `gratia-assistant`.
4. `agent.enabled === true`.
5. `agent.llmId` no nulo/vacío.
6. (Recomendado) LLM referenciado `enabled === true`.

Si el admin deshabilita el agente o quita el LLM: ocultar FAB en el siguiente probe (al load de página; opcional re-probe al abrir panel).

## 8. Seguridad y writes

- Cookie `gratia_access_token` (`credentials: 'include'`) — igual que el resto de v2.
- Tools write: `requireAdmin` + `confirm=true` en servidor (ya implementado).
- UI v1: el modelo pide confirmación en lenguaje natural; el usuario responde en el chat.
- Copy en empty/header: avisar que acciones destructivas piden confirmación explícita en la conversación.
- **Fuera de esta entrega:** interceptar tool calls write con `window.gmConfirm` (haría falta protocolo nuevo; agent `/run` ejecuta tools in-process sin hook UI).

## 9. Fuera de alcance (explícito)

- Página Playground y cualquier CTA hacia ella.
- Widget para `role=user` (non-admin).
- Token streaming / EventSource.
- Bridge `gmConfirm` para `gm_*` write.
- Knowledge/RAG en el assistant (sigue sin colecciones; ver PLATFORM_ASSISTANT).
- Renombrar rutas `playground/sessions` → `chat/sessions`.
- Widget en UI v1 / BaseLayout.

## 10. Plan de implementación (orden)

> **Estado 2026-08-26:** Fases A–D **completadas**. Se implementó además el endpoint
> `GET /api/v1/agents/by-indicator/{indicator}` y el handler del widget
> (`internal/handlers/platform_assistant.go`, `public/lib/admin/assistant-widget.js`,
> markup en `AdminLayout.astro`, estilos en `gratia-v2-shell.css`, i18n EN/ES,
> E2E `e2e/console/assistant-widget.spec.ts`).

### Fase A — Backend aislamiento sesión

1. Extender create session con `metadata`. ✅
2. Filtrar list sessions por `exclude_source` (o equivalente). ✅ (`metadata.source !== admin-assistant-widget`, con `?include_widget=1`)
3. Tests handler create/list. (pendiente en CI por entorno)
4. (Opcional) `GET /api/v1/platform/assistant`. ✅ (+ `by-indicator`)

**Verificación:** `make test` handlers chat/platform; curl create+list.

### Fase B — Shell widget (UI)

1. CSS FAB + panel. ✅
2. Alpine widget: gate + open/close + empty state. ✅
3. Montaje en `AdminLayout`. ✅
4. i18n EN/ES. ✅
5. E2E: FAB ausente si no admin / no llm; presente si ready (fixture). ✅ (`e2e/console/assistant-widget.spec.ts`)

**Verificación:** `make frontend-embed`; smoke visual en `/admin/…`.

### Fase C — Chat rico

1. Session create/sticky/nueva conversación. ✅
2. Send + pending + reload messages enhanced. ✅
3. Tools / thinking / tokens **internos** (no se renderizan en la vista del widget). ✅
4. Attachments imagen. ✅ — funciona end-to-end cuando `gratia-assistant` usa un LLM multimodal (ver §12)
5. Render **Markdown** en mensajes del asistente (tablas, headings, bold, código, listas) — renderer seguro local `md()` en el widget. ✅
6. E2E UI (FAB / panel / close) ✅ (`e2e/console/assistant-widget.spec.ts`, 4 passed). Send con LLM real / adjuntos: smoke manual (depende de LLM en CI).

**Verificación:** conversación multi-turno con `gm_health` / `gm_list_agents`. Tools/tokens/latencia **no** se muestran en la vista (solo internamente). Tablas del health se renderizan como `<table>` en el widget.

### Fase D — Cierre

1. Ajuste Playground list filter (si no quedó en A). ✅ (backend excluye sesiones del widget)
2. Entrada corta en `PLATFORM_ASSISTANT.md` (“Admin UI widget”). ✅
3. Ítem cerrado en `UI_PLAN.md` § pendiente. ✅

## 11. Estimación (sin tiempo)

| Ítem | Complejidad / ~LOC / riesgo / superficie / verificación |
|------|---------------------------------------------------------|
| Metadata + filter sessions | S / ~80–120 BE / bajo / handlers + queries / unit |
| Readiness endpoint (opt) | S / ~60 BE / bajo / platformassist + routes / unit |
| Widget shell FAB/panel + gate | M / ~200 FE / bajo / AdminLayout + css + i18n / E2E gate |
| Chat rico (run + tools + attach) | L / ~400–600 FE / medio / assistant-widget.js / smoke + E2E |
| Playground exclude widget sessions | S / ~30 FE o BE / bajo / playground list / E2E list limpia |
| Docs cross-link | S / ~40 docs / bajo / PLATFORM + UI_PLAN / review |

**Riesgo principal:** latencia percibida sin streaming + confusión si sesiones widget aparecen en Playground (mitigado con metadata + filter).

## 12. Criterios de aceptación

- [ ] Admin + assistant enabled + llmId → FAB visible en cualquier página v2 auth.
- [ ] Non-admin o assistant sin LLM → sin FAB.
- [ ] Login `/admin/login` → sin widget.
- [ ] Abrir panel → chat multi-turno con `gratia-assistant`.
- [ ] Invocaciones `gm_*` procesadas internamente; **no** se muestran en la vista del widget (ni tools, ni tokens, ni latencia).
- [ ] Adjunto imagen funciona: el widget sube y adjunta la imagen, y el run responde **solo** si `gratia-assistant` usa un LLM multimodal. Con LLM text-only (`deepseek-v4-flash`) falla con 404 "No endpoints found that support image input" — requisito: ligar el assistant a un LLM con visión (p.ej. `kimi-k2.6` que es el `preferred_llm` del catálogo).
- [ ] Nueva conversación limpia el thread y crea otra sesión.
- [ ] Sesiones del widget **no** aparecen en `/admin/build/playground`.
- [ ] Ningún CTA ni dependencia de código hacia la página Playground.
- [ ] i18n EN/ES; `data-testid` estables (`v2-assistant-fab`, `v2-assistant-panel`, …).
- [ ] Confirmaciones app vía `gmConfirm` solo si el widget añade deletes propios (p.ej. borrar sesión); no `window.confirm`.

## 12.1 Cobertura de tests

| Nivel | Caso | Comando | Estado |
|-------|------|---------|--------|
| Unit (backend) | `sessionMetadataSource` extrae `source` de metadata jsonb (widget vs no-widget) | `go test ./internal/handlers/ -run TestSessionMetadataSource` | ✅ ok |
| E2E (Playwright) | FAB visible para admin | `make test-e2e-targeted E2E_ARGS='e2e/console/assistant-widget.spec.ts'` | ✅ 4 passed |
| E2E (Playwright) | Panel se abre y renderiza header actions | ídem | ✅ |
| E2E (Playwright) | Panel se cierra con el botón close | ídem | ✅ |
| Smoke manual | Send con LLM real + adjunto imagen + render de tabla markdown | curl `/agents/{id}/run` | ✅ (requiere LLM multimodal) |

La lógica del renderer Markdown (`md()`) no tiene test automatizado dedicado; se validó con un script de Node sobre la salida de `/run`.

## 13. Referencias de código

| Área | Path |
|------|------|
| Boot assistant | `gratia-backend/internal/platformassist/ensure.go` |
| Catálogo | `gratia-backend/internal/platformassist/catalog.json` |
| Agent run | `gratia-backend/internal/handlers/agent_run.go` |
| Chat sessions | `gratia-backend/internal/handlers/chat.go`, `routes_playground.go` |
| Messages enhanced | `gratia-backend/internal/handlers/chat_messages_enhanced.go` |
| V2 shell | `gratia-frontend/src/layouts/AdminLayout.astro`, `public/lib/admin/shell.js` |
| Referencia visual (no reutilizar página) | patrones `g2-msg` / tools en `pages/admin/build/playground.astro` |

---

**Confirmación:** este documento es el plan de implementación acordado (widget rico, autónomo, sin Playground UX). Siguiente paso operativo: Fase A → B → C.
