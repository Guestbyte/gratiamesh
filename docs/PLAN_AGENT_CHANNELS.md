# Plan técnico — Canales de agente (API + Embed)

> Estado: **implementado (MVP)** · 2026-11-17 · API `ch_*` + web embed.  
> Contexto: [`CHANNELS_RESEARCH.md`](CHANNELS_RESEARCH.md) · webhooks ya en producto (`Operate → Webhooks`, [`FLOWS.md`](FLOWS.md)).

## 0. Canal “webhook” vs lo que ya existe

**No hay un plan pendiente de webhooks.** El producto ya está:

| Ya existe | Dónde |
|-----------|--------|
| Inbound trigger (`agent_prompt` / `tool_invoke`) | `POST /api/v1/hooks/{id}` · HMAC · rate · allowlist |
| UI admin | `/admin/operate/webhooks` · “+ New inbound trigger” |
| Outbound subscriptions | mismos flujos / worker `WebhookDeliveryJob` |
| Platform tools | `gm_create_webhook_trigger`, etc. |

Lo que el research llamó “canal 3” **no es trabajo nuevo de motor**: sería como mucho un atajo en la ficha del agente (“Crear trigger inbound para este agente”) que reutiliza el CRUD actual con `agent_id` pre-relleno.

| | Webhooks (hoy) | “Canal webhook” (idea) |
|--|----------------|------------------------|
| Motor | Completo | El mismo |
| UX | Operate → Webhooks (global) | Entrada desde el agente |
| Valor | Gobernanza eventos | Descubribilidad |
| ¿MVP canales? | **Fuera** — ya resuelto | Opcional UX later, no bloquea 1–2 |

---

## 1. Canal API — plan técnico

### 1.1 Objetivo funcional

Admin, desde el agente, obtiene en un clic:

- URL (`/v1/responses` o `/v1/chat/completions`)
- `model` = id público del agente (ya resuelve `resolveChatTarget`)
- credencial usable
- snippet curl / ejemplo mínimo
- poder **pausar** o **rotar** esa credencial sin tocar el agente

Hoy: `sl_*` es **por usuario** (Manage → Users), no “canal del agente”. El tubo HTTP ya existe.

### 1.2 Alcance MVP (recomendado)

**Opción A — Pack UI only (mínimo)**  
Sin migración. En ficha agente → pestaña Canales → “API”:

- Muestra base URL + `model=<agent public id>`
- Botón “usar / regenerar mi `sl_*`” (flujo user key existente) **o** “pegar key de un service user”
- Snippet curl + link a docs
- Estado: “documentado / listo para integrar” (no objeto `channel` en DB)

Complejidad: **S** · ~80–150 LOC (UI + i18n + E2E smoke) · riesgo **bajo** · superficie `gratia-frontend` agents UI.

**Opción B — Channel credential scoped (producto real)**  
Tabla ligera `agent_channels` (o `agent_api_channels`):

| Campo | Nota |
|-------|------|
| `id`, `agent_id`, `name` | |
| `kind` = `api` | |
| `key_hash` / `key_prefix` | show-once al crear/rotar |
| `enabled`, `created_by`, timestamps | |
| opcional `expires_at`, `last_used_at` | |

Auth: middleware de `/v1/*` acepta `ch_*` (o reusa `sl_*` con claim `agent_id`) y **rechaza** si el `model` pedido ≠ agente del canal (o no es LLM permitido).

Complejidad: **M** · ~250–400 LOC (migración + auth + handlers + UI + tests) · riesgo **medio** (auth path) · superficie `migrations/`, `auth/middleware`, `handlers/responses*`, `handlers/chat_completions*`, UI agent.

### 1.3 Decisión plan

**MVP = Opción A ahora; B cuando haga falta aislar claves por agente/integrador.**  
A desbloquea “admin crea canal API” sin tocar trust boundary. B es el upgrade cuando varios integradores no deben compartir `sl_*` de un user.

### 1.4 Fuera de alcance (API)

- Rate limit por canal distinto del global  
- Quotas FinOps por canal  
- OAuth client credentials  
- Proxy CORS browser→`/v1` (el browser no debe llevar secret; eso es Embed)

### 1.5 Verificación

- E2E: abrir agente → Canales → copiar snippet visible  
- Manual: curl con `sl_*` + `model=<agent>` → 200 en `/v1/responses`  
- Si B: test auth “key del agente A no puede llamar modelo agente B”

---

## 2. Canal Embed — plan técnico

### 2.1 Objetivo funcional

Admin obtiene un **snippet HTML** (iframe) para pegar en otra web. El visitante chatea con ese agente sin entrar a la Console. Branding reusa brand pack / avatar del agente.

### 2.2 Piezas

```
Sitio externo
  └─ <iframe src="https://<host>/embed/{channel_id}?…">
        └─ shell mínimo (composer + hilos)
              └─ API chat (sessions/run SSE) autenticada por token de canal
```

### 2.3 Modelo de datos

Tabla `agent_channels` (compartible con API B) o solo embed:

| Campo | Nota |
|-------|------|
| `id` (uuid público en URL) | |
| `agent_id` | fijo; el embed no deja cambiar de agente |
| `kind` = `web_embed` | |
| `name`, `enabled` | |
| `token_hash` / secret | para mint de session tokens |
| `allowed_origins` | lista; validar `Origin`/`Referer` o CSP `frame-ancestors` |
| `require_auth` | MVP: `false` = guest token; `true` = exige sesión Gratia (fase 2) |
| branding overrides opcionales | título, welcome; color desde brand pack |

### 2.4 Auth (MVP seguro mínimo)

1. Admin crea canal → recibe `channel_id` + **secret** (show-once) **o** solo URL firmada.  
2. Página embed pública **no** lleva el secret en el HTML.  
3. Flujo:
   - iframe carga `/embed/{id}` (HTML estático)
   - JS pide `POST /api/v1/embed/{id}/session` (sin secret en browser)
   - API emite JWT/cookie de **guest de canal** de corta vida si:
     - canal `enabled`
     - origen en `allowed_origins` (si la lista no está vacía)
     - rate limit OK
   - Ese token solo puede: crear sesión **de ese agent_id**, enviar mensajes, SSE

Misma lección que Copilot Studio Direct Line: **secret server-side / token corto**, no secret en el iframe.

Variante aún más lazy (demo only): URL con token opaco en query, rotable, sin `allowed_origins`. Documentar como **inseguro para internet público**.

### 2.5 UI shell

- Ruta Astro `src/pages/embed/[id].astro` (prerender + JS inline) **o** ruta servida por API con SPA mínima.
- Reusar composer/SSE de `/app` lo mínimo (no AdminLayout, no selector multi-agente).
- `X-Frame-Options` / CSP: permitir frame solo si orígenes OK.

### 2.6 Admin UX

Ficha agente → Canales → Embed:

1. Nombre + allowed origins  
2. Crear → mostrar iframe snippet + “copiar”  
3. Enable/disable · rotar token · ver last_used  

### 2.7 Complejidad

| Slice | Complejidad | ~LOC | Riesgo | Superficie |
|-------|-------------|------|--------|------------|
| 2a Datos + mint session + deny cross-agent | **M** | ~300–450 | medio (auth guest) | migration, auth, handlers embed |
| 2b Shell `/embed` + snippet admin | **M** | ~250–400 | medio (XSS/clickjacking) | frontend embed + agent UI + CSP |
| 2a+2b juntos (MVP usable) | **L** | ~550–850 | medio | lo anterior + E2E |
| SSO en embed / users reales | **L+** | — | alto | OIDC + deep link | **fuera MVP** |

### 2.8 Fuera de alcance (Embed MVP)

- Teams / Slack  
- Adaptive cards  
- Selector de varios agentes en el iframe  
- HITL inbox  
- Anonymous sin rate limit ni origins (prod)

### 2.9 Verificación

- Unit: mint token; origen no permitido → 403; canal disabled → 404/403  
- E2E: crear canal → abrir `/embed/{id}` → enviar mensaje → SSE responde  
- Manual: página HTML local con iframe + origin allowlist  

---

## 3. Orden de implementación

| Paso | Qué | Complejidad / ~LOC / riesgo |
|------|-----|------------------------------|
| **P0** | Canal API Opción A (pack UI en ficha agente) | **S** / ~100 / bajo |
| **P1** | Canal Embed 2a+2b | **L** / ~600–800 / medio |
| **P2** | API Opción B (keys `ch_*` scoped) si A no basta | **M** / ~300 / medio |
| **—** | Atajo webhook desde agente | **S** / ~50 UI / bajo — **no bloquea**; webhooks ya viven en Operate |

Tabla entidad única `agent_channels` desde P1 evita dos esquemas; P0 puede vivir sin tabla.

## 4. Criterio de hecho

1. Admin copia curl del canal API y obtiene respuesta del agente.  
2. Admin pega iframe en una página de prueba y chatea (solo ese agente).  
3. Disable del canal corta embed y (si B) la key API del canal.  
4. Webhooks siguen en Operate; no se duplica el motor.

## 5. Relación con Azure / Foundry

No requiere recursos Azure. El paralelismo es de **producto** (Studio Channels / Foundry publish), no de landing zone. Teams = fase posterior (Activity + Entra).

---

## 6. Huecos post-MVP (obs / KPIs / Grafana / assistant / CLI) — 2026-11-17

Investigación tras el ship. **Motor + UI admin OK**; falta cableado “de plataforma”.

### Ya cubierto (indirecto)

| Área | Qué pasa hoy |
|------|----------------|
| Uso tokens / runs | `ch_*` y embed usan `/v1` o `agents/.../run` → `usage_log` / agent runs como siempre (`responses_agent`, runs). No hay serie *por channel_id*. |
| Grafana Agent / FinOps / Overview | Ven tokens/requests del **agente**; no distinguen canal. |
| RBAC | Reusa `agents.read` / `agents.update` (CRUD admin). |
| OpenAPI | Rutas registradas en Chi docs. |
| `last_used_at` | Se toca en auth/bootstrap. |

### Falta

| Área | Hueco | Prioridad | Complejidad |
|------|--------|-----------|-------------|
| **KPIs / Dashboard** | `platform.api_keys` = solo `gratia.api_keys` (`sl_*`). **No cuenta** `agent_channels`. Overviews Manage/Operate no muestran canales. | should | **S** (`CountAgentChannels` + campo KPI) |
| **Prometheus** | Sin counters `channel_*` (create/auth/embed_boot/deny). Webhooks tampoco tienen panel Prom dedicado fuerte; chat sí tiene rates genéricos. | nice | **S** |
| **Grafana** | Sin panel “channels enabled / last_used”. CISO audita `api_key.*` user keys, no `agent_channel.*`. | nice | **S–M** (SQL view + panel) |
| **Audit** | Create/rotate/delete channel **no** llama `audit.Record` (webhooks sí). | should | **S** |
| **Assistant `gm_*`** | Hay suite completa de webhooks; **cero** tools de channels. `gm_get_agent` no lista canales. | should | **M** (list/get/create/rotate + summary) |
| **CLI** | `get agents` no muestra canales; no hay `channels` / subcomando. Escape hatch: `gratiamesh api`. | should (atajo) / nice | **S** list bajo agent · **M** CRUD |
| **Usage attribution** | Embed sessions van como usuario = **owner** del canal; metadata `source: web-embed` en sesión, pero usage_log **no** lleva `channel_id`. FinOps no separa embed vs Console. | should (si hay multi-tenant embed) | **M** |
| **PRODUCT_MAP / CLI.md / PLATFORM_ASSISTANT** | Docs de cobertura no mencionan channels. | nice | **S** docs |

### Recomendación ponytail (siguiente ola, si se pide)

1. **Audit** create/rotate/delete + **KPI** `channels` / `channels_enabled` en overview.  
2. **Assistant:** `gm_list_agent_channels`, `gm_create_agent_channel`, `gm_rotate_agent_channel_key` (espejo mínimo de webhooks).  
3. **CLI:** `gratiamesh get agent-channels <agent>` o columna en `get agents -o wide` + `api` para el resto.  
4. Grafana/Prom solo si ops lo pide tras ver tráfico real.
