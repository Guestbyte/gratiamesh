# Plan: chat end-user (ChatGPT-style) — instancia white-label

> **Documento vivo.** Diseño e investigación del chat para **usuarios finales** (empleados / ciudadanos / alumnos), **no** el Playground admin.  
> **Decisión de producto (2026-08-26):** modelo **1 marca = 1 despliegue** (opción A). No multi-tenant SaaS en este plan.  
> **Estado:** MVP **P0–P2.5 implementado (2026-10-25)** ✅ · P3–P6 sin cambio (registro, gobernanza P4, Responses API, SSO)  
> **Complejidad MVP:** `L` / ~1.5–2.5k LOC (FE dominante + glue BE) / riesgo **medio** / `gratia-frontend` + auth redirects + preferences  
> **Fuera de alcance MVP:** multi-empresa en una DB, knowledge ACL por usuario, OIDC (ver [`PLAN_RBAC_AND_KEYCLOAK.md`](PLAN_RBAC_AND_KEYCLOAK.md))

**Relacionados:** [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) L7 · [`gratia-frontend/docs/UI_PLAN.md`](../gratia-frontend/docs/UI_PLAN.md) · [`PLAN_RESPONSES_API.md`](PLAN_RESPONSES_API.md) · [`PLAN_FINOPS_TOKEN_QUOTAS.md`](PLAN_FINOPS_TOKEN_QUOTAS.md) · [`PLAN_RBAC_AND_KEYCLOAK.md`](PLAN_RBAC_AND_KEYCLOAK.md) · [`FEDERATION_PLAN.md`](FEDERATION_PLAN.md) · [`docs/brand/BRAND_GRATI.md`](brand/BRAND_GRATI.md) · `PRODUCT_STRATEGY.md` / `PLAN_USE_CASES.md` (privado) · **Paridad con chat SofIA:** [`PLAN_END_USER_CHAT_PARITY.md`](PLAN_END_USER_CHAT_PARITY.md)

---

## 0. Decisiones cerradas

| # | Decisión | Valor | Fecha |
|---|---------|-------|-------|
| D1 | Modelo de despliegue | **Una empresa por instalación** de GratiaMesh; branding singleton actual | 2026-08-26 |
| D2 | Relación con Playground | **Superficie distinta.** Playground = harness admin (`/playground`, `/admin/build/playground`). Chat end-user = producto final | 2026-08-26 |
| D3 | Relación con clientes `/v1` | El chat nativo **no sustituye** Open WebUI / SDKs; es el **cliente de referencia** embebido en el binario | 2026-08-26 |
| D4 | Posicionamiento | Capa **L7 experiencia end-user** encima del core de contexto gobernado; **no** pivot a “clon de ChatGPT” | 2026-08-26 |
| D5 | White-label | Self-host branded (nombre, logo, theme pack). White-label profundo / CSS custom = servicio (`OPEN_SOURCE_STRATEGY` L7) | 2026-08-26 |
| D6 | Auth MVP | Login existente; usuarios creados por admin. Self-register / invites = fase P3 | 2026-08-26 |
| D7 | Prefijo de rutas UI | Propuesto **`/app/*`** (chat) vs **`/admin/*`** (admin). `/chat` hoy redirige a playground — **no** reutilizar sin romper | 2026-08-26 |
| D8 | Path de conversación canónico (MVP) | Reutilizar **sesiones playground + agent/session run con streaming**; UI nueva. Convergencia a `/v1/responses` = evolución opcional (P5) | 2026-08-26 |

*Pendientes al implementar (actualizar tabla):* path exacto login unificado vs `/app/login` (D9), rename API `playground/sessions` → alias `chat/sessions` (D10), flag “Powered by GratiaMesh” (D11).

**Cerradas (2026-08-27):**
| D10 | Alias API productivo | **`/api/v1/chat/sessions`** alias estable para el shell `/app` (list/get/messages/run/attachments); handler compartido con playground | 2026-08-27 |
| D11 | Powered by | **`show_powered_by`** en `app_settings` (default true) servido por `GET /api/v1/branding` y mostrado en `/app` | 2026-08-27 |
| D9 | Login del shell | **`/app/login`** dedicado con branding (no unificar aún); `/login` admin queda como está | 2026-08-27 |
| D12 | Selector agente/modelo | **Barra superior persistente** en `/app` (no solo empty state); modelo visible (desde agente o selector LLM si instancia lo permite) | 2026-10-25 |
| D13 | Favoritos | Persistidos en **`users.preferences`** (`favorite_agent_ids`, `favorite_llm_ids`; hilos vía `pinned` en sesión o `favorite_session_ids`) — sin tabla nueva en MVP P2.5 | 2026-10-25 |
| D14 | Deep-link hilo | Ruta canónica **`/app/c/{sessionId}`** (prerender + hydrate); `/app` sin id = nuevo chat o último contexto | 2026-10-25 |
| D15 | Orden post-MVP | Tras P0–P2: **cerrar P2 (tokens)** + **P2.5 (shell)** en paralelo FE; **P4** antes de catálogo amplio en producción; paridad SofIA vía [`PLAN_END_USER_CHAT_PARITY.md`](PLAN_END_USER_CHAT_PARITY.md) Q0–Q2 | 2026-10-25 |

---

## 1. Objetivo de producto

Una empresa despliega GratiaMesh y ofrece a sus usuarios finales una interfaz de chat **familiar (estilo ChatGPT)** con:

1. Login (y más adelante registro/invites).
2. Historial de conversaciones propio (“user space” de chats).
3. Conversación con agentes (y opcionalmente modelos) configurados por el admin.
4. Preferencias personales (tema, idioma, agente por defecto).
5. Apariencia de **marca de la empresa** (nombre, logo, colores), no de “panel GratiaMesh admin”.

El admin sigue usando `/admin/…` para agentes, knowledge, usuarios, settings y branding.

```text
┌──────────────────────────────────────────────────────────┐
│  Instancia GratiaMesh (1 empresa)                        │
│                                                          │
│   /app/*          Chat end-user (NUEVO)                  │
│   /admin/*           Admin / operador (existente)           │
│   /v1/*           API OpenAI-compatible (existente)      │
│   /api/v1/*       API REST plataforma (existente)        │
└──────────────────────────────────────────────────────────┘
```

### 1.1 Criterio de éxito del MVP

Un usuario con `role=user`:

1. Entra por login con logo/nombre de la empresa.
2. Aterriza en `/app` (no ve Build / Discover / Operate / Manage).
3. Crea y retoma chats con streaming.
4. Cambia tema e idioma en preferencias.
5. Respeta cuotas de tokens ya configuradas.

Un `role=admin` puede seguir entrando a `/admin` y, opcionalmente, abrir `/app` para probar la experiencia.

### 1.2 Anti-objetivos

| No es | Por qué |
|-------|---------|
| Extensión del Playground | El Playground expone tools panel, deep-links a editar agentes, chrome Build |
| ChatGPT multi-tenant SaaS | Exige workspaces/tenants; ver `FEDERATION_PLAN` / RBAC |
| Sustituto obligatorio de Open WebUI | `/v1` sigue siendo el contrato para clientes externos |
| Knowledge “Drive personal” por usuario | ACL retrieval = fase posterior / otro plan |

---

## 2. Investigación — estado actual (2026-08-26)

### 2.1 Chat UX existente

| Pieza | Estado | Notas |
|-------|--------|-------|
| `/chat` | Redirect | `gratia-frontend/src/pages/chat.astro` → `/playground/` |
| `/playground` | Admin chat v1 | Split-pane harness |
| `/admin/build/playground` | Admin chat v2 | Alpine + i18n; bajo rail **Build** |
| SSE en UI Playground | Parcial | API soporta stream; UI usa sobre todo `POST …/run` sync JSON |
| Cliente de referencia end-user | **Ausente** | Estrategia asume clientes `/v1` (Open WebUI, etc.) |

**APIs de sesión (auth required):**

| Método | Ruta |
|--------|------|
| `GET/POST` | `/api/v1/playground/sessions` |
| `GET/PATCH/DELETE` | `/api/v1/playground/sessions/{id}` |
| `GET` | `…/messages`, `…/messages/raw` |
| `POST` | `…/messages`, `…/attachments`, `…/run` |
| `POST` | `/api/v1/agents/{id}/run` (opcional `stream`) |

Handlers: `handlers/chat_sessions.go`, `chat_session_run.go`, `chat_messages*.go`, `chat_attachments.go`, `agent_run.go`.  
Tablas: `gratia.chat_sessions`, `gratia.chat_messages` (ownership por `user_id`).

**API OpenAI-compatible (paralela):**

| Ruta | Uso |
|------|-----|
| `POST /v1/chat/completions` | Legacy; multimodal; agentes como model names |
| `POST /v1/responses` | Preferido Responses API |
| `/v1/conversations` | Hilos server-side (`00039_conversations.sql`) |

El Playground **no** llama a `/v1/chat/completions`; usa sesiones + agent/session run.

### 2.2 Auth

| Pieza | Estado |
|-------|--------|
| Login / logout / refresh / me | ✅ público o auth |
| `POST /api/v1/auth/register` | ✅ **solo admin** (sin self-signup abierto) |
| Roles DB `admin` \| `user` | ✅ |
| UI filtrada por rol | ❌ (sidebar admin visible a todos los autenticados) |
| OIDC / Keycloak | ❌ plan [`PLAN_RBAC_AND_KEYCLOAK.md`](PLAN_RBAC_AND_KEYCLOAK.md) |
| Cookie JWT `SameSite=Strict` + Bearer / `sl_*` | ✅ |

### 2.3 Branding / white-label

| Pieza | Estado |
|-------|--------|
| `app_settings.branding_name` | ✅ |
| Avatar/logo (SeaweedFS o BYTEA) | ✅ `GET /api/v1/branding`, `/branding/avatar` (público) |
| Admin PATCH settings + upload avatar | ✅ |
| Colores / CSS vars / favicon upload | ❌ |
| Multi-marca en una instancia | ❌ (singleton `app_settings`) |
| Tema dark/light | Solo `localStorage` (`gratia-mesh-theme`) |

### 2.4 Preferencias / user space

| Pieza | Estado |
|-------|--------|
| Sesiones de chat por usuario | ✅ |
| Conversations `/v1` por usuario | ✅ |
| `GET/PATCH /api/v1/users/me` (perfil self) | ❌ (CRUD users = admin) |
| Preferences API | ❌ |
| Avatar de usuario | ❌ |
| Locale EN/ES v2 | Client i18n; no persistido en servidor |
| Allowlist agentes por usuario | ❌ (catálogo global si auth) |
| Knowledge ACL por usuario | ❌ (binding por agente) |

### 2.5 Encaje con estrategia

| Doc | Lectura |
|-----|---------|
| `PRODUCT_STRATEGY` (privado) | Norte = contexto gobernado; L1 chat vía `/v1` y clientes; no “ChatGPT clone” como core |
| `PLAN_USE_CASES` (privado) | UC-01 help interno, UC-02 educación, UC-07 ciudadano: “en chat o `/v1`” — UI puede ser nativa o externa |
| `OPEN_SOURCE_STRATEGY` | L7 = Admin UI OSS; white-label bajo contrato/servicio |
| `UI_PLAN` | Plan temprano `/chat` absorbido por Playground; checklist histórico desfasado |
| `PUBLIC_ROADMAP` | No lista un chat end-user de primera clase |

**Conclusión de investigación:** construir el chat end-user es **nueva superficie L7**, justificada como cliente de referencia self-host branded (D1–D5), no como cambio de north star.

---

## 3. Arquitectura propuesta

```mermaid
flowchart LR
  subgraph ui["Frontend Astro"]
    APP["/app/* End-user shell"]
    ADM["/admin/* Admin shell"]
    LOGIN["Login branded"]
  end

  subgraph api["API"]
    SESS["playground/sessions + run"]
    AGENT["agents/{id}/run?stream"]
    BRAND["GET /branding"]
    ME["users/me + preferences NEW"]
    AUTH["auth/login|me"]
  end

  subgraph data["PostgreSQL"]
    CS["chat_sessions / messages"]
    US["users + preferences JSON"]
    AS["app_settings branding"]
  end

  LOGIN --> AUTH
  LOGIN --> BRAND
  APP --> SESS
  APP --> AGENT
  APP --> ME
  APP --> BRAND
  ADM --> AS
  SESS --> CS
  ME --> US
  BRAND --> AS
```

### 3.1 Separación de shells

| | End-user `/app` | Admin `/admin` |
|--|-----------------|-------------|
| Audiencia | `role=user` (+ admin en modo prueba) | `role=admin` |
| Nav | Sidebar hilos + docs; **topbar agente/modelo (P2.5)**; Preferencias | Build · Discover · Operate · Manage |
| Composer | Streaming, adjuntos; agente vía sesión + default | Playground + paneles debug |
| Branding | Nombre + logo + theme tokens (`--app-*`) | Mismos tokens + edición en Settings |

### 3.2 Post-login routing

| Rol | Destino por defecto |
|-----|---------------------|
| `user` | `/app` |
| `admin` | `/admin` (enlace “Abrir chat” → `/app`) |
| No auth | `/login` (o `/app/login` si se unifica — D9) |

Si un `user` navega a `/admin/*` → redirect a `/app` (o 403 + mensaje).  
Si un `admin` navega a `/app` → permitido.

### 3.3 Path de runtime (MVP, D8)

1. `POST /api/v1/playground/sessions` con `agent_id` (o `llm_id` si se permite).
2. Mensajes vía list/create existentes.
3. Generación: preferir `POST /api/v1/agents/{id}/run?stream=1` (o session run con stream si se homogeneiza).
4. Adjuntos: endpoints playground attachments existentes.

**Evolución (P5, opcional):** migrar UI a `/v1/responses` + `/v1/conversations` para un solo modelo mental API-first; no bloquea MVP.

**Alias API (D10, opcional P0/P1):** exponer `/api/v1/chat/sessions` como alias de playground sessions para no filtrar el nombre “playground” al cliente end-user; mismo handler.

---

## 4. Matriz: existe / acoplar / construir

| Capacidad pedida | Acción | Detalle |
|------------------|--------|---------|
| UI estilo ChatGPT | **Construir** | Shell `/app`, no extender playground |
| Login | **Acoplar** | Auth existente + branding + redirect por rol |
| Registro | **Construir (P3)** | Flag o invites; hoy solo admin register |
| Preferencias | **Construir (P1)** | API + UI; dejar de depender solo de `localStorage` |
| User space (chats) | **Acoplar** | Sesiones por `user_id` |
| User space (perfil) | **Construir (P1)** | `/users/me` |
| Brand nombre/logo | **Acoplar** | APIs branding públicas |
| Brand colores/favicon | **Construir (P2)** ⏳ parcial | Extender `app_settings` + Settings UI |
| Header agente/modelo + favoritos | **Construir (P2.5)** | Topbar + `preferences` + pinned sessions |
| Deep-link hilo | **Construir (P2.5)** | `/app/c/{sessionId}` |
| Streaming UX | **Construir (P0)** ✅ | Consumir SSE que el backend ya puede emitir |
| Allowlist agentes | **Construir (P4)** | Gobernanza chat |
| Multi-tenant | **Fuera** | Otro plan |
| OIDC | **Fuera MVP** | `PLAN_RBAC_AND_KEYCLOAK` |

---

## 5. Fases de implementación

Estimaciones según convención del repo: **complejidad / ~LOC / riesgo / superficie / verificación**. Sin plazos temporales.

### Fase P0 — Chat shell end-user (MVP núcleo)

**Entrega:** primera UI usable para `role=user`.

| Ítem | Descripción |
|------|-------------|
| P0.1 | Layout `/app`: sidebar historial, área de mensajes, composer |
| P0.2 | CRUD sesiones vía API existente (list/create/rename/delete) |
| P0.3 | Envío de mensaje + **streaming SSE** en UI |
| P0.4 | Selector de agente (lista `GET /api/v1/agents` filtrada luego en P4) |
| P0.5 | Branding en header + login (`GET /api/v1/branding`) |
| P0.6 | Redirect post-login por rol; bloquear `/admin` a `user` |
| P0.7 | Adjuntos básicos (reusar upload playground) |
| P0.8 | E2E Playwright: login user → chat → mensaje (mock o stack) |
| P0.9 | i18n EN/ES del shell `/app` (claves nuevas, no mezclar copy admin) |

- **Complejidad:** `L` / ~1–1.5k LOC FE + ~50–150 BE glue / **medio** / `gratia-frontend`, middleware/redirect, opcional alias routes  
- **Verificación:** `make frontend-embed` + E2E targeted; smoke manual k3s-dev  
- **Dependencias:** ninguna migración obligatoria si se reusan tablas actuales

### Fase P1 — User space / preferencias

**Entrega:** perfil y preferencias persistidas.

| Ítem | Descripción |
|------|-------------|
| P1.1 | Migración: `users.preferences` JSONB (o tabla `user_preferences`) |
| P1.2 | `GET/PATCH /api/v1/users/me` — nombre display, password change, preferences |
| P1.3 | UI `/app/settings` o panel: tema, locale, agente default |
| P1.4 | Hidratar tema/locale desde servidor (fallback `localStorage`) |
| P1.5 | Mostrar uso/cuota restante si API de usage del user lo permite |

- **Complejidad:** `M` / ~400–600 / **bajo** / handlers + sqlc + UI  
- **Verificación:** unit handlers + E2E prefs round-trip  
- **Dependencias:** Goose correlativa + `make sqlc-generate`

### Fase P2 — Brand pack (white-label instancia)

**Entrega:** la empresa se siente “dueña” de la UI sin CSS custom a mano.

| Ítem | Descripción | Estado |
|------|-------------|--------|
| P2.1 | Campos settings: primary/accent (o token set limitado), favicon URL/upload | ⏳ **parcial:** solo `accent` + `radius` en `brand_theme`; sin `primary`/`secondary` ni favicon |
| P2.2 | Login + `/app` aplican CSS variables desde branding público | ⏳ **parcial:** `--accent`, `--app-radius` vía `branding.js`; falta mapa completo `--app-*` |
| P2.3 | Admin Settings UI: editar theme pack + preview | ⏳ **parcial:** color accent + radius en `/admin/manage/settings`; sin preview `/app` |
| P2.4 | Flag opcional `show_powered_by` (default true en OSS) | ✅ |

- **Complejidad:** `M` / ~250–400 / **bajo** / app_settings + branding handlers + UI  
- **Verificación:** cambiar branding → login/`/app` sin hard refresh roto  
- **Nota OSS:** CSS totalmente arbitrario / domain pack = servicio (L7), no gate de código

**Token set objetivo (cerrar P2.1–P2.2):**

| Token `brand_theme` | CSS var sugerida | Uso en `/app` |
|---------------------|------------------|---------------|
| `primary` | `--app-primary` | Botones primarios, links, focus |
| `secondary` | `--app-secondary` | Chips, badges, acentos secundarios |
| `accent` | `--app-accent` (alias existente `--accent`) | Composer, highlights |
| `surface` | `--app-surface` | Paneles, sidebar |
| `on_primary` | `--app-on-primary` | Texto sobre primary |
| `radius` | `--app-radius` | ✅ ya aplicado |

Validación servidor: hex `#RRGGBB` o vacío; rechazar `url()` / `expression()` / CSS crudo.

### Fase P2.5 — Shell de producto (UX mercado + configuración admin)

**Entrega:** `/app` deja de parecer MVP interno: header tipo ChatGPT/Claude, favoritos, branding completo y navegación de hilos alineada con [`PLAN_END_USER_CHAT_PARITY.md`](PLAN_END_USER_CHAT_PARITY.md) (D12–D14).

| Ítem | Descripción |
|------|-------------|
| P2.5.1 | **Topbar persistente:** menú + **selector de agente** (avatar, nombre, búsqueda); **modelo** mostrado (nombre LLM del agente) o selector LLM si `app_settings.chat_allow_direct_llm` (opcional, default false) |
| P2.5.2 | Cambio de agente con hilo abierto: política documentada — **nuevo hilo** por defecto al cambiar agente; aviso `gmConfirm` si hay mensajes sin enviar |
| P2.5.3 | **Favoritos** en `PATCH /api/v1/users/me` → `preferences.favorite_agent_ids[]`, `favorite_llm_ids[]`; UI estrella en dropdown del header |
| P2.5.4 | **Hilos destacados:** `PATCH …/chat/sessions/{id}` campo `pinned` (o `metadata.pinned`); sección “Pinned” / “Favorites” en sidebar encima del listado |
| P2.5.5 | **Cerrar P2:** primary/secondary/surface en admin + `gmApplyBranding`; favicon `GET /api/v1/branding/favicon`; preview embebido o enlace “Open chat preview” |
| P2.5.6 | Ruta **`/app/c/[sessionId].astro`** + sincronizar URL al abrir hilo (`history.pushState`) |
| P2.5.7 | Sidebar: agrupación **Hoy / Esta semana / Anteriores**; paginación infinita `GET /api/v1/chat/sessions?limit=&offset=` (extender list si hace falta) |
| P2.5.8 | Empty state reducido (marca + hint); chips de agente **opcionales** si el header ya lista el catálogo |
| P2.5.9 | E2E: cambiar agente en topbar, pin hilo, branding primary visible, deep-link abre hilo |

- **Complejidad:** `L` / ~800–1.2k LOC (FE dominante) + ~150–300 BE (pinned, list pagination, favicon, theme validation) / **medio** / `gratia-frontend/src/pages/app/*`, `handlers/branding.go`, `chat_sessions`  
- **Verificación:** `make frontend-embed` + `e2e/end-user-chat.spec.ts` ampliado  
- **Dependencias:** P2.1–P2.3 recomendado antes o en el mismo PR que P2.5.5; **P4** recomendado antes de desplegar muchos agentes a usuarios finales  
- **Fuera de P2.5:** selector LLM “crudo” sin agente → **P5.1** (Responses/conversations) salvo flag explícito `chat_allow_direct_llm`

### Fase P3 — Auth producto (registro / invites)

**Entrega:** onboarding sin que el admin cree cada user a mano (opcional).

| Ítem | Descripción |
|------|-------------|
| P3.1 | `app_settings.allow_public_registration` (default **false**) |
| P3.2 | Página `/app/register` si flag on; o flujo **invite token** (preferible en enterprise) |
| P3.3 | Rate limit + captcha/honeypot mínimo en register público |
| P3.4 | Email verification — **opcional / diferido** (deps SMTP) |

- **Complejidad:** `M` / ~300–500 / **medio** / auth + settings  
- **Verificación:** flag off → 403 register; invite válido → user `role=user`  
- **Recomendación enterprise:** invites antes que open signup

### Fase P4 — Gobernanza de chat

**Entrega:** no todos los usuarios ven todos los agentes.

| Ítem | Descripción |
|------|-------------|
| P4.1 | Modelo: allowlist agente↔user o agente↔grupo |
| P4.2 | Filtrar list agents en contexto end-user |
| P4.3 | Enforce en `run` / session create (no solo UI) |
| P4.4 | Admin UI Manage: asignar agentes a usuarios/grupos |
| P4.5 | Default agent por instancia o por user (prefs P1) |

- **Complejidad:** `L` / ~500+ / **medio** / SQL + handlers + Manage UI  
- **Verificación:** user sin grant → 403 en run  

### Fase P5 — Convergencia API / polish (opcional)

| Ítem | Descripción |
|------|-------------|
| P5.1 | Evaluar migrar composer a `/v1/responses` + conversations |
| P5.2 | Alias estable `/api/v1/chat/sessions` (si no se hizo en P0) |
| P5.3 | Share link read-only / export markdown |
| P5.4 | Mobile polish, PWA opcional |

- **Complejidad:** `M`–`L` según ítems / riesgo medio en P5.1  

### Fase P6 — Fuera de este plan (enlaces)

| Tema | Doc |
|------|-----|
| OIDC / RBAC granular | [`PLAN_RBAC_AND_KEYCLOAK.md`](PLAN_RBAC_AND_KEYCLOAK.md) |
| Multi-tenant / federation branding | [`FEDERATION_PLAN.md`](FEDERATION_PLAN.md) |
| Permission-aware retrieval | PRODUCT_STRATEGY §7 (privado) + knowledge plans |
| Widget embed iframe | No planificado; posible extensión P5+ |

---

## 6. Diseño UI (MVP)

### 6.1 Pantallas

| Ruta | Contenido |
|------|-----------|
| `/login` (o `/app/login`) | Branding, email/password, link a register si P3 |
| `/app` | Chat activo o empty state “Nuevo chat” |
| `/app/c/{sessionId}` | Hilo concreto (deep-link) |
| `/app/settings` | Preferencias + perfil (P1) |

### 6.2 Empty state / primer uso

- Si hay **un** agente permitido → auto-seleccionar.  
- Si hay **varios** → pedir elección antes del primer mensaje.  
- Si **ninguno** → mensaje “Contacta al administrador” (P4 hará esto frecuente si mal configurado).

### 6.3 Convenciones FE

- Astro `prerender = true` + JS vanilla / Alpine (`is:inline` / `public/lib/app/…`).
- **Sin React** en cliente (igual que resto del producto).
- Confirmaciones: `window.gmConfirm` (nunca `window.confirm`).
- Tokens: reutilizar `--g2-*` o set `--app-*` derivado del brand pack (P2).
- Tras cambios: `make frontend-embed`.

### 6.4 Topbar persistente (P2.5 — wireframe)

```text
┌─────────────────────────────────────────────────────────────────┐
│ [≡]  │ ▼ Asistente RRHH (avatar)  │  gpt-4o-mini ▼ │  ★ │ Título hilo… │
└─────────────────────────────────────────────────────────────────┘
```

| Control | Comportamiento |
|---------|----------------|
| Selector agente | Lista filtrada (P4); favoritos arriba; búsqueda; al elegir → `default_agent_id` + sesión nueva si ya hay hilo con otro `agent_id` |
| Modelo | Solo lectura si el agente fija LLM; dropdown si `chat_allow_direct_llm` y sesión admite `llm_id` |
| ★ Favorito | Toggle agente/LLM actual en `preferences` |
| Título | Nombre de sesión; click → rename inline (misma lógica que sidebar) |

En **móvil**: agente + modelo en una sola fila colapsable; título truncado.

### 6.5 Sidebar hilos (P2.5)

1. **Pinned** (orden manual o por `updated_at`).  
2. **Hoy** / **Esta semana** / **Anteriores** (agrupación cliente; API puede seguir devolviendo lista plana).  
3. **My documents** — mantener bloque actual o mover a `/app/settings` / drawer si el sidebar queda denso (decisión implementación).

### 6.6 Diferencias explícitas vs Playground

| Playground | `/app` |
|------------|--------|
| Tools / debug panels | Ocultos |
| Deep-link editar agente | No |
| Elegir LLM crudo | Opcional (P5 / flag P2.5); default solo agentes |
| Sync JSON run | Streaming obligatorio en UX |
| Vive bajo Build | Shell propio |

---

## 7. Backend — contratos propuestos

### 7.1 Existentes (P0)

Sin cambio de contrato obligatorio; documentar consumo desde `/app`.

### 7.2 Nuevos (P1)

```http
GET  /api/v1/users/me
PATCH /api/v1/users/me
Content-Type: application/json

{
  "display_name": "Ana",
  "preferences": {
    "theme": "dark",
    "locale": "es",
    "default_agent_id": "uuid-or-null"
  }
}
```

Cambio de password: campo dedicado o sub-ruta `POST /api/v1/users/me/password` (preferible no mezclar con PATCH genérico).

### 7.3 Brand pack (P2) — extensión `app_settings` / branding público

Ejemplo de respuesta ampliada `GET /api/v1/branding`:

```json
{
  "name": "Acme Asistente",
  "avatar_url": "/api/v1/branding/avatar",
  "theme": {
    "primary": "#0F766E",
    "accent": "#F59E0B",
    "radius": "md"
  },
  "favicon_url": "/api/v1/branding/favicon",
  "show_powered_by": true
}
```

Validar colores (hex) en servidor; rechazar CSS libre en MVP.

### 7.4 Register (P3)

- Si `allow_public_registration=false` → `403` en register público.  
- Invites: tabla `user_invites (token_hash, email, expires_at, created_by)`.

### 7.5 Allowlist (P4)

Pseudomodelo:

```sql
CREATE TABLE gratia.agent_user_grants (
  agent_id UUID NOT NULL REFERENCES gratia.agents(id) ON DELETE CASCADE,
  user_id  UUID NOT NULL REFERENCES gratia.users(id) ON DELETE CASCADE,
  PRIMARY KEY (agent_id, user_id)
);
-- o agent_group_grants + membership
```

Enforce en create session / run.

### 7.6 Favoritos y pinned (P2.5)

Extensión de `preferences` en `PATCH /api/v1/users/me` (whitelist de claves en handler):

```json
{
  "preferences": {
    "theme": "dark",
    "locale": "es",
    "default_agent_id": "uuid",
    "favorite_agent_ids": ["uuid", "uuid"],
    "favorite_llm_ids": ["uuid"]
  }
}
```

Sesión (ejemplo `PATCH /api/v1/chat/sessions/{id}`):

```json
{ "pinned": true, "title": "Renombrado" }
```

Límites sugeridos: máx. 20 favoritos por tipo; validar UUIDs existen y agente/LLM habilitado (403 si P4 deniega).

---

## 8. Seguridad y privacidad

| Riesgo | Mitigación |
|--------|------------|
| User accede a UI admin | Redirect/403 por rol en FE **y** ya gated en mutaciones admin BE |
| User enumera agentes ajenos | P4 enforce en API; hasta P4 asumir catálogo visible = riesgo aceptado MVP interno |
| Open registration abuse | Default off; rate limit; prefer invites |
| Branding XSS via CSS | Solo tokens hex / enum; no CSS arbitrario en OSS MVP |
| Session IDOR | Ya ownership `user_id` en handlers playground — mantener tests |
| Cookie Strict | Sin cambios; mismo origen admin+chat |

---

## 9. Testing

| Capa | Qué |
|------|-----|
| Go | Handlers `/users/me`, branding theme validation, grants 403 |
| E2E | `e2e/app/*.spec.ts`: login user, nuevo chat, stream chunk visible, settings |
| Regresión | Playground v2 sigue verde; `/chat` redirect documentado o actualizado a `/app` **solo** tras decisión D7 explícita |
| Boundary | Sin cambios agents↔db |

---

## 10. OSS vs servicio

| En software (Apache-2.0) | Suele ser servicio |
|--------------------------|--------------------|
| Shell `/app`, prefs, brand pack tokens, invites flag | Diseño visual custom, dominio/email templates, SSO UX, formación admin |
| Una marca por deploy | Operar N marcas / multi-tenant managed |

Alineado a [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) §3 L7.

---

## 11. Checklists de implementación

### P0 — Chat shell ✅ (2026-08-27)

- [x] Crear páginas `gratia-frontend/src/pages/app/**`
- [x] Layout end-user sin rail admin
- [x] Cliente JS `public/lib/app/chat.js` (sesiones + SSE)
- [x] Post-login redirect por `role` en login v1/v2
- [x] Guard en shell `/admin` para `role=user`
- [x] Aplicar branding existente en `/app`
- [x] E2E mínimo · `make frontend-embed`
- [x] Alias `/api/v1/chat/*` (D10)

### P1 — User space ✅

- [x] `users.preferences` + `GET/PATCH /api/v1/users/me`
- [x] `/app/settings` (tema, locale, agente default)

### P2 — Brand pack ✅ (2026-10-25)

- [x] P2.4 `show_powered_by`
- [x] P2.1 `primary`, `secondary`, `surface`, `on_primary`, favicon upload
- [x] P2.2 Mapa `--app-*` en `branding.js` + login + `/app`
- [x] P2.3 Preview enlace “Preview chat” en admin Settings

### P2.5 — Shell de producto ✅ (2026-10-25)

- [x] P2.5.1 Topbar: selector agente + etiqueta modelo (`llmDisplayName`)
- [x] P2.5.2 Cambio de agente con hilo → `gmConfirm` + nuevo chat
- [x] P2.5.3 Favoritos agente en `preferences.favorite_agent_ids`
- [x] P2.5.4 Hilos `pinned` en metadata + sección sidebar
- [x] P2.5.5 Favicon API + admin upload
- [x] P2.5.6 URL canónica `/app/c/{sessionId}` (history + pathname hydrate; SPA fallback)
- [x] P2.5.7 Agrupación Hoy/Semana/Anteriores + scroll infinito sesiones
- [x] P2.5.8 Topbar visible en desktop; empty state conserva chips opcionales
- [x] P2.5.9 E2E `app-agent-picker`

### P3–P6

Sin checklist detallado aquí; ver tablas §5.

**Nota:** paridad SofIA (editar mensaje, markdown, export, etc.) — estado en [`PLAN_END_USER_CHAT_PARITY.md`](PLAN_END_USER_CHAT_PARITY.md) §8–9.

---

## 12. Resumen ejecutivo de fases

| Fase | Nombre | MVP? | Complejidad | Qué sale |
|------|--------|------|-------------|----------|
| **P0** | Chat shell | **Sí** ✅ | `L` | `/app` + SSE + gate por rol |
| **P1** | User space | **Sí** ✅ | `M` | Perfil + preferencias persistidas |
| **P2** | Brand pack | **Sí** ⏳ | `M` | Tokens de marca + favicon + preview |
| **P2.5** | Shell de producto | **Recomendado** | `L` | Header agente/modelo, favoritos, deep-link, sidebar |
| **P3** | Auth producto | No | `M` | Invites / self-register opcional |
| **P4** | Gobernanza | No | `L` | Allowlist agentes |
| **P5** | Convergencia / polish | No | `M`–`L` | Responses API, LLM directo, share, PWA |
| **P6** | SSO / multi-tenant | No | `XL` | Otros docs |

**Orden recomendado (2026-10-25):** cerrar **P2** + **P2.5** (experiencia white-label y UX mercado) → **P4** si hay catálogo multi-agente → **P3** o **P5** según onboarding vs API-first → paridad **Q0–Q2** en paralelo según [`PLAN_END_USER_CHAT_PARITY.md`](PLAN_END_USER_CHAT_PARITY.md).
