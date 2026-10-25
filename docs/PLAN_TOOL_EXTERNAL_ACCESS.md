# Plan: acceso HTTP externo a tools (Function URL)

> **Documento vivo (modo D).** Investigación y diseño primero; se actualiza en cada decisión o corte de implementación.  
> **Estado:** plan funcional + grill V1 **cerrado** · **Fases 1 + 1a + 1c(gm_*) + 2 implementadas** (2026-08-30) · **Idempotency-Key** ✅ (`00088`) · **Keys `tk_*`** ✅ (`00089`, 2026-09-07) · OpenAPI / MCP gateway aplazados  
> **Complejidad primer corte:** `M` / ~350–600 LOC (+ migración + UI en ficha de tool) / riesgo **alto** (invoke MCP con `sl_*`) / `handlers`+`tools`+UI  
> **Complejidad `tk_*`:** ✅ `M` / mig `00089` + auth + UI (2026-09-07) · **OpenAPI / MCP gateway / async poll:** `L` / aplazado

**Relacionados:** [`WEBHOOKS_PLAN.md`](WEBHOOKS_PLAN.md) (inbound HMAC → agente **async**; `action_type=tool_invoke` = 1b) · [`SANDBOX_PLAN.md`](SANDBOX_PLAN.md) (`POST /api/v1/tools/{id}/invoke` como entrada interna, **no implementado**) · [`PLAN_AGENT_IDENTITY.md`](PLAN_AGENT_IDENTITY.md) (actor autónomo / `ga_*`) · [`PLAN_TOOL_HITL_GATES.md`](PLAN_TOOL_HITL_GATES.md) · [`PLAN_CREDENTIAL_EGRESS_VAULT.md`](PLAN_CREDENTIAL_EGRESS_VAULT.md) · [`PLATFORM_ASSISTANT.md`](PLATFORM_ASSISTANT.md) · threat model [`THREAT_MODEL.md`](../THREAT_MODEL.md) · [`SECURITY.md`](../SECURITY.md)

---

## 0. Decisiones (propuestas — grill §12)

Hasta cerrar grill, las filas sin fecha son **recomendaciones**.

| # | Decisión | Valor | Fecha |
|---|---------|-------|-------|
| D1 | Artefacto | Este doc vivo | 2026-08-30 |
| D2 | Superficie | **Nueva** (`POST /api/v1/t/{id}`), no reusar `/hooks/{id}` | 2026-08-30 |
| D6 | Auth V1 | Bearer **`sl_*` del usuario** (misma key que el resto de la API). No `tk_*` en V1 | 2026-08-30 |
| D13 | Quién invoca | **Cualquier usuario habilitado** (no solo admin). Enable/disable = admin | 2026-08-30 |
| D9 | Actor | Usuario del Bearer (OBO). `tool_invocations` + audit con ese `user_id` | 2026-08-30 |
| D14 | Credencial en `/t/{id}` | **Solo `sl_*`**. No JWT / cookie de sesión | 2026-08-30 |
| D5 | Tipos V1 | **Solo `mcp`**. Prohibido `platform`. `api`/`sql`/`rag` fuera | 2026-08-30 |
| D12 | Stubs `api`/`sql`/`rag` | Fuera de V1 (sin executor hoy) | 2026-08-30 |
| D8 | UI | Sección **External access** colapsada en el **modal de edit** de `/admin/build/tools` (solo `mcp`). No página detalle ni Operate | 2026-08-30 |
| D11 | HMAC | **No en V1.** Auth = `sl_*` solamente. HMAC (si acaso) con `tk_*` §4.1 | 2026-08-30 |
| D7 | Contrato HTTP | Sync. Timeout **30s default / 60s max**. `200` éxito · `504` timeout · `502` MCP error. No 200+`ok:false` | 2026-08-30 |
| D10 | HITL | **Sin gate en V1.** Cualquier MCP opted-in es publicable. Sin columna `allow_unattended`. Revisitar con [`PLAN_TOOL_HITL_GATES`](PLAN_TOOL_HITL_GATES.md) | 2026-08-30 |
| D15 | Args / schema | **No exigir** schema para enable. Si hay `input_schema` → validar (422). Si no → solo objeto JSON | 2026-08-30 |
| D16 | Forma de `result` | **Siempre string** (texto MCP raw). Cliente parsea si quiere | 2026-08-30 |
| D17 | Idempotency | **Opcional en `/t/{id}`** (header `Idempotency-Key`; mig `00088`). Sin exigir en V1 | 2026-09-07 |
| D18 | 401 vs 404 | **401** auth (`sl_*` ausente/inválida/JWT). **404** endpoint missing/disabled | 2026-08-30 |
| D3 | Executor | Un solo `tools.Invoke` (agente · `/t/{id}` · webhook 1b) | 2026-08-30 |
| D4 | Opt-in | Default **OFF**; sin endpoint enabled → 404 | 2026-08-30 |

*Grill V1 **cerrado** (D1–D18). Listo para implementar cuando se priorice.*

---

## 1. Objetivo de producto

Hoy una tool de GratiaMesh **solo existe dentro del loop del agente** (LLM elige, Eino llama `Tool.Run`, MCP responde). Sistemas externos que ya saben *qué* ejecutar tienen tres malos caminos:

1. **Webhook inbound → agente → LLM interpreta el payload → quizá llama la tool.** Caro, lento, no determinista. 202, hay que pollear el run.
2. **`sl_*` contra `/api/v1/...`.** Puede listar tools pero **no hay invoke HTTP**; el privilegio es el de siempre (REST completa), no un RPC de una tool.
3. **Hablar MCP al sandbox** (si la red lo permite). Salta gobierno, audit de plataforma y rate limit.

**Objetivo:** el admin abre una tool, activa **acceso externo**, obtiene una URL. Un cliente hace `curl` con la **`sl_*` de un usuario** de la instancia; GratiaMesh ejecuta **la misma tool que el agente** (mismo MCP, mismo `input_schema`, misma fila `tool_invocations`) y **devuelve el resultado en esa petición**.

```text
Admin                    GratiaMesh                         Cliente externo
  │                          │                                    │
  │  enable external access  │                                    │
  │  + copy URL              │                                    │
  │─────────────────────────►│                                    │
  │                          │   POST /api/v1/t/{id}              │
  │                          │   Authorization: Bearer sl_…       │
  │                          │   {"query":"expediente-42"}        │
  │                          │◄───────────────────────────────────│
  │                          │   MCP tools/call (igual que agente)│
  │                          │───────────────────────────────────►│
  │                          │   200 {"ok":true,"result":"..."}   │
  │                          │───────────────────────────────────►│
```

**No es un webhook.** Un webhook *empuja un evento* y dispara un *agente*. Esto es una **Function URL**: RPC HTTP sobre una tool ya gobernada.

**Promesa de producto (L1→L2):** la organización publica *acciones* (no chat) con la misma auditoría, allowlist MCP y cuotas que el harness. El LLM queda fuera del camino caliente cuando el caller ya es determinista.

Pregunta filtro de [`PRODUCT_STRATEGY.md`](private/docs/PRODUCT_STRATEGY.md):

> ¿Hace un despliegue más fiable, explicable y asequible?

Sí, si se usa para **evitar** un agente donde no hace falta LLM (consultas, refresh, comandos de sandbox). No, si se convierte en iPaaS genérico o en API pública de `gm_*`.

---

## 2. Investigación — estado actual (2026-08-30)

### 2.1 Qué existe hoy

| Pieza | Estado | Ruta / símbolo |
|-------|--------|----------------|
| CRUD tools | ✅ | `GET/POST/PUT/DELETE /api/v1/tools` · admin write |
| UI tools | ✅ lista + modal create/edit | `/admin/build/tools` · **sin ficha de detalle**, sin invoke |
| Executor MCP | ✅ | `tools.MCPTool` → `Tool.Run` → JSON-RPC `tools/call` |
| Invoke MCP “admin test” | ✅ **sesión admin** | `POST /api/v1/sandboxes/{id}/commands/{id}/test` · `InvokeMCPToolAtURL` |
| `POST /api/v1/tools/{id}/invoke` | ❌ **documentado, no existe** | `SANDBOX_PLAN` §entrada única · `routes_tools.go` solo CRUD |
| `tool_type=platform` | ✅ in-process | `gm_*` — **ops de instancia**, no “tool de negocio” |
| `tool_type=api\|sql\|rag` | 🟡 schema + UI | `BuildToolset` hace `default: continue` — **no hay executor** |
| Audit invoke | ✅ | `gratia.tool_invocations` (hash + `args_json`/`result_text` opcionales) |
| API keys usuario | ✅ | prefijo `sl_*` · `gratia.api_keys` · **sin scopes** · `UserFromAPIKey` → usuario entero |
| Webhooks inbound | ✅ | `POST /api/v1/hooks/{id}` HMAC · **202 + agent run async** · IP allowlist · rate/min · secret `whsec_` AES-GCM |
| `action_type=tool_invoke` | 🟡 columna CHECK | Webhooks 1b **no implementado**; pensado async hacia tool |
| Rate limit global | ✅ | Salta si hay cookie/Bearer válido (`validAuthTokenPresent`) |
| MCP admin gate | ✅ | `mcp_servers.config.allowed_tools` en create + `BuildToolset` + invoke |
| Timeout MCP | ✅ | default 60s (`defaultMCPToolTimeoutMS`) |
| Identidad agente `ga_*` | ❌ plan #3 | Inbound autónomo hoy = stub `user_id` |
| HITL por tool | ❌ plan | [`PLAN_TOOL_HITL_GATES.md`](PLAN_TOOL_HITL_GATES.md) |
| Amenaza “anónimo” | Documentada | `THREAT_MODEL`: anónimo ≈ health/version/branding. **Esto amplia el perímetro.** |

### 2.2 Contrato webhook vs Function URL (no confundir)

| | Inbound webhook (hoy) | Tool externa (este plan) |
|--|----------------------|--------------------------|
| Quién decide la acción | El **agente** (LLM + tools) | El **caller** (args JSON) |
| Respuesta HTTP | **202** + `agent_run_id` | **200** + resultado de la tool |
| Auth | HMAC `whsec_` (+ timestamp) | Bearer **`sl_*`** (sin HMAC) |
| LLM | Sí | **No** |
| Coste | Tokens + latencia grafo | Solo tool (MCP/sandbox) |
| UI | Operate → Webhooks | Build → Tools → ficha |
| Uso típico | GitHub/Stripe “ocurrió X” | Zapier/Airflow/app “ejecuta Y y dame el JSON” |

Webhook 1b `tool_invoke` **debe llamar al mismo executor** (D3), no duplicar MCP. El HTTP del hook puede seguir siendo 202 (evento) o, en un corte posterior, 200 si el trigger está marcado sync — eso es grill aparte, no V1 de este plan.

### 2.3 Prior art interno

- **Sandbox command test:** ya es “curl interno” con JWT admin. Prueba de que el invoke síncrono MCP funciona. No sirve como API de integración (URL de sandbox, no de tool).
- **Platform assistant `gm_*`:** el peor candidato a publicar. Con `sl_*` el caller *ya* es un usuario de la instancia; igual se **prohíbe** enable de `platform` — el Function URL no debe ser un atajo a ops.
- **`SANDBOX_PLAN`:** el agente no debe hablar al pod; habla a `tools/{id}/invoke`. Ese invoke interno **falta**; este plan lo materializa y le pone una fachada HTTP opt-in.

### 2.4 Analogías de mercado (no copiar producto)

| Referencia | Qué tomar | Qué no |
|------------|-----------|--------|
| Cloudflare / AWS **Function URL** | URL opaca + auth token + sync | No somos FaaS; no desplegamos código del caller |
| Slack slash / GitHub Apps HTTP | Args + respuesta en el request | No chat protocol |
| n8n/Zapier **webhook wait** | iPaaS pega a una URL y usa el JSON | No construir iPaaS |
| Dify / Coze “API access” | App publica un endpoint | Ellos publican **agentes**; nosotros **tools** (más barato, más predecible) |
| OpenAI `/v1/responses` + tools | Cliente LLM | El cliente de *esto* no es un LLM |
| MCP Streamable HTTP público | Mismo executor, otro protocolo | Fase 2+ (clientes Cursor/Claude). V1 = REST+Bearer para `curl` |

### 2.5 Postura de seguridad actual

`SECURITY.md`: GratiaMesh se trata como **control plane single-tenant**. Con D6 = `sl_*`, el Function URL **no** abre un perímetro anónimo: el caller ya es un principal de la instancia (igual que `/v1/responses`). El cambio de amenaza es **nueva capacidad** (ejecutar una tool MCP sin LLM) para quien ya tiene key de usuario, no “cualquiera con un token opaco de una sola tool”.

Fail-closed: opt-in por tool, 404 si disabled, rate limit **por endpoint** (el limiter global **salta** si hay Bearer válido — no basta), schema, veto `platform`.

La fuga de `sl_*` sigue siendo compromiso de **toda** la API. Mitigación de producto (no V1): keys por tool (`tk_*`) — §4.1.

---

## 3. Viabilidad

**Viable en V1.** El 80 % del runtime ya existe: `MCPTool.Run`, audit, gate `allowed_tools`, `UserFromAPIKey` / `sl_*`, rate limiter por id (`webhooks.DefaultLimiter`), IP allowlist inbound.

| Pregunta | Respuesta |
|----------|-----------|
| ¿Hay que inventar un executor? | No para MCP. Sí para `api`/`sql`/`rag` (fuera). |
| ¿Auth nueva? | No en V1: reusa `sl_*` (`auth.UserFromAPIKey`). |
| ¿Ruta sin sesión cookie? | Sí: Bearer `sl_*` como `/v1/chat/completions`. No es anónimo tipo `/hooks`. |
| ¿Bloquea el pod API? | Sí — igual que sandbox `/test`. Timeout duro + límite de concurrencia. |
| ¿Traefik/ingress? | Alinear timeout del endpoint (propuesta 30s default, max 60s) con ingress. |
| ¿Rompe boundary `agents/`? | No: el handler llama `internal/tools`, no el grafo Eino. |
| ¿Migración? | Tabla `tool_http_endpoints` (knobs + opt-in). **Sin** `tool_http_keys` en V1. Goose correlativa (~00068). |
| ¿Dependencia #3 NHI? | No para V1: actor = usuario del `sl_*`. |
| ¿Dependencia HITL? | No para V1 si se niega unattended en tools mutating (D10). |

**No V1:** publicar `platform`; keys `tk_*` (sí documentado como oportunidad); executor `api`/`sql`/`rag`; HITL en el mismo `curl`; OpenAPI Zapier.

Estimación: `Function URL MCP + sl_* + UI toggle` — `M` / ~350–600 LOC / riesgo **alto** (invoke MCP con credencial de usuario) / `tools`+`handlers`+migración+`tools.astro` / verify: curl `Authorization: Bearer sl_…` → 200 + fila `tool_invocations`.

---

## 4. Oportunidades

Ordenadas por encaje con “contexto gobernado”, no por moda iPaaS.

| # | Oportunidad | Avatar | Por qué encaja |
|---|-------------|--------|----------------|
| 1 | **Sustituir webhook→agente** cuando la acción es determinista (`reindex`, `probe`, comando sandbox “consulta X”) | FinOps + Platform IA | Cero tokens, latencia de MCP, resultado usable en CI |
| 2 | **API de negocio del ayuntamiento / PYME** sin chat | Sector público | `POST …/t/{id}` “estado de expediente” con la misma tool que el agente de mostrador |
| 3 | **Glue iPaaS** (n8n, Make, Airflow, GitHub Actions) | Integrador | Un `curl` + key; no hace falta SDK ni MCP |
| 4 | **Backends y móviles** que no quieren `/v1/responses` | DevEx | RPC estable; schema = `input_schema` de la tool |
| 5 | **Unificar invoke interno** (cierra deuda de `SANDBOX_PLAN`) | Ingeniería | Agente, webhook 1b y HTTP externo = un `Invoke` |
| 6 | **Catálogo OpenAPI** de tools publicadas (fase 2) | Integrador | Zapier/Power Automate “custom connector” |
| 7 | **MCP gateway** (fase 2+): mismo executor, Bearer en Streamable HTTP | DevEx / ADP | Cursor/Claude contra tools gobernadas |
| 8 | **FinOps por invocación** (fase 2): cuota de llamadas, no de tokens | FinOps | Metering de acciones, no de LLM |
| 9 | **Pack de servicios** (install: publicar 3 tools) | OSS + Servicios | Ingreso por implementación, no feature-gate |
| 10 | **Key por tool `tk_*`** (no V1) | CISO + Integrador | Ver §4.1 |

**Anti-oportunidad:** “GratiaMesh como Zapier”. Profundidad > amplitud. V1 = publicar **unas** tools MCP de negocio, no el catálogo entero.

### 4.1 Oportunidad — API key por tool (`tk_*`)

V1 reutiliza `sl_*`: un partner, un job de Airflow o un backend móvil recibe la **misma** credencial que abre el resto de la API (agents, users, knowledge, `/v1/responses`). Eso es simple (cero tablas de keys, rotate ya existe en el usuario) y es **el hueco de gobierno**.

**Oportunidad (fase posterior, no bloquea V1):** keys acotadas `tk_*` (prefijo distinto, hash at rest, bound a `tool_http_endpoints.id`):

| Con `sl_*` (V1) | Con `tk_*` (oportunidad) |
|-----------------|--------------------------|
| Una key = usuario entero | Una key = **una** tool publicada |
| Rotar la key del CI tumba chat/CLI | Rotar `tk_*` no toca al admin ni al CLI |
| Revocar acceso al partner = disable user o rotar `sl_*` global | Revocar una tool / un partner sin tocar el resto |
| Audit: “user X invocó” | Audit: “key `tk_ab12` (partner-airflow) invocó” |
| No se puede dar Function URL a un tercero de confianza mínima | Se puede: URL + `tk_*`, sin REST |

Encaje: CISO (least privilege), integrador (CI/partner), FinOps (cuota por key), MCP gateway (no entregar `sl_*` a Cursor).

Diseño futuro (no implementar ahora): tabla `tool_http_keys` del §6.1 histórico; `POST /t/{id}` acepta `tk_*` **o** `sl_*` durante un periodo; UI show-once al enable; rotate por endpoint. No mezclar con `ga_*` (#3).

**No** es scopes genéricos sobre `gratia.api_keys` (RBAC #6). Es un secreto de **función**, no un recorte de la key de usuario.

---

## 5. Experiencia funcional (UX)

### 5.1 Admin — Build → Tools

Hoy: tabla + modal create/edit (nombre, tipo, grupo, config JSON). **Sin detalle.**

Propuesta V1: el modal de edit (o un panel al elegir la tool) gana una sección **External access** (colapsada, default off):

1. Toggle **Enable HTTP access** (off). Copy: *“Permite ejecutar esta tool con curl y la API key del usuario (`sl_*`). No usa el LLM.”*
2. Al activar → API crea fila de endpoint (enabled). Diálogo (no show-once de secreto nuevo):
   - URL absoluta (`https://gratiamesh.local/api/v1/t/{uuid}`) + Copy
   - Snippet curl con `Authorization: Bearer $GRATIA_API_KEY` (placeholder `sl_…`)
   - Nota: *“Usa la API key del usuario (Manage → Users / regenerate). Esta URL no crea una key nueva.”*
   - Enlace a rotar `sl_*` del usuario actual (ya existe)
3. Knobs (avanzado, collapsed):
   - Rate limit / min (default 60)
   - Max body bytes (default 64 KiB)
   - Timeout ms (default 30000, max 60000)
   - IP allowlist (CIDR, opcional)
4. Acciones: Copy URL · Copy curl · Disable (404 hacia fuera) · Ver últimas invocaciones (tabla corta: time, ok, latency, user)
5. Badge en la fila de la tabla: `HTTP` si enabled. Toggle **solo visible** si `tool_type=mcp`.

**No** en Operate/Webhooks. **No** en chat `/app`. **No** diálogo “save this `tk_*`” en V1 (eso es §4.1).

Confirmaciones: disable permanente → `window.gmConfirm`.

### 5.2 Caller externo

```bash
curl -sS -X POST 'https://gratiamesh.example/api/v1/t/3f2c…' \
  -H "Authorization: Bearer ${GRATIA_API_KEY}" \
  -H 'Content-Type: application/json' \
  -d '{"expediente":"2026-001"}'
```

Respuesta 200:

```json
{
  "ok": true,
  "invocation_id": "…",
  "tool": "consulta_expediente",
  "latency_ms": 412,
  "result": "{\"estado\":\"en_tramite\",\"updated_at\":\"…\"}"
}
```

`curl -f` / Airflow tratan 4xx/5xx como fallo. **Nunca** `200` con `{ok:false}`. `result` es **siempre string** (D16).

Errores:

| HTTP | Cuándo |
|------|--------|
| 401 | Bearer ausente, no `sl_*`, inválida o usuario disabled |
| 404 | endpoint inexistente **o** disabled |
| 403 | IP deny · tool `platform` |
| 413 | body > cap |
| 422 | args no validan `input_schema` (si hay schema) / body no es objeto |
| 429 | rate limit |
| 504 | timeout MCP |
| 502 | MCP error (`isError` / sandbox down) |

### 5.3 Operador / audit

- Cada llamada escribe `tool_invocations` con `agent_id` NULL, `run_id` NULL, metadata `trigger=tool_http` y el **user_id** del Bearer (columna nueva o `request_id` prefijado `thttp:{user}`).
- `audit.Record` en enable / disable (no en cada invoke de alta frecuencia; el invoke es la tabla de invocaciones).
- Platform assistant (fase 1c, no V1): `gm_list_tool_http_endpoints`, etc. — **después** del REST+UI.

### 5.4 End-user / ciudadano

Invisible. El ciudadano usa `/app` o la app del ayuntamiento que *por detrás* pega al Function URL con una `sl_*` de servicio. No hay UI de “keys de tool” en V1.

---

## 6. Diseño técnico (propuesto)

### 6.1 Modelo de datos

```sql
-- Pseudomigración Goose (número correlativo al implementar)

CREATE TABLE gratia.tool_http_endpoints (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tool_id                 UUID NOT NULL UNIQUE REFERENCES gratia.tools(id) ON DELETE CASCADE,
    enabled                 BOOLEAN NOT NULL DEFAULT false,
    rate_limit_per_minute   INT NOT NULL DEFAULT 60,
    max_body_bytes          INT NOT NULL DEFAULT 65536,
    timeout_ms              INT NOT NULL DEFAULT 30000,
    ip_allowlist            INET[] NULL,
    created_by              UUID REFERENCES gratia.users(id),
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (timeout_ms >= 1000 AND timeout_ms <= 60000)
);
```

**Auth V1:** no hay tabla de keys. Verificación = `auth.UserFromAPIKey` (mismo `gratia.api_keys` / `sl_*`). Sin HMAC (D11).

**No** añadir knobs en `gratia.tools.config` JSONB.

**Fase `tk_*` (§4.1):** entonces sí `tool_http_keys (endpoint_id, key_hash, key_prefix, name, …)`. No en V1.

### 6.2 API

| Método | Ruta | Auth | Descripción |
|--------|------|------|-------------|
| `POST` | `/api/v1/t/{id}` | Bearer **`sl_*` únicamente** (no JWT) | Ejecuta tool · sync |
| `GET` | `/api/v1/tools/{id}/http` | Admin | Estado endpoint (sin secrets) |
| `PUT` | `/api/v1/tools/{id}/http` | Admin | Enable / knobs |
| `GET` | `/api/v1/tools/{id}/http/invocations` | Admin | Últimas N (reuse list tool_invocations filtrado) |

URL corta `/api/v1/t/{id}` (paralela a `/hooks/{id}`): fácil de copiar, no se mezcla con CRUD `/tools`.

**Rate limit:** el middleware global **no cuenta** si el Bearer es válido. Este path **debe** usar un limiter propio por `endpoint_id` (mismo patrón que webhooks inbound).

Idempotencia: **no en V1** (D17).

### 6.3 Executor único

```
internal/tools/invoke.go
  Invoke(ctx, queries, toolID, args) (result string, inv db.GratiaToolInvocation, err)
```

1. Load tool; si `!enabled` → error.
2. Switch `tool_type`:
   - `mcp` → `MCPTool` + `Run` (ya registra invocation).
   - `platform` → **rechazar** en path HTTP externo (aunque el admin lo pida). Path interno agente sigue igual.
   - otros → `errNotImplemented`.
3. Validar args: si hay `input_schema` → JSON Schema (422); si no → body debe ser objeto JSON (D15).
4. `context.WithTimeout` = `timeout_ms` del endpoint (cap 60s).

El handler público **no** importa `internal/agents` graph. Boundary intacto.

Webhook 1b y un futuro invoke admin “Try” llaman el mismo `Invoke`. El Try de UI **no** usa `/t/{id}` (ese path es solo `sl_*`); usa ruta admin autenticada con JWT, p.ej. `POST /api/v1/tools/{id}/invoke`.

### 6.4 Flujo público

```mermaid
sequenceDiagram
  participant C as Caller
  participant API as GratiaMesh API
  participant DB as Postgres
  participant MCP as MCP sandbox

  C->>API: POST /api/v1/t/{id} + Bearer sl_*
  API->>API: body cap + IP allowlist + rate limit (por endpoint)
  API->>DB: UserFromAPIKey → endpoint enabled → tool
  alt unauth
    API-->>C: 401
  end
  alt disabled or type=platform
    API-->>C: 404 / 403
  end
  API->>API: JSON Schema validate
  API->>MCP: tools/call (mismo que agente)
  API->>DB: tool_invocations (trigger=tool_http)
  API-->>C: 200 {ok, result, invocation_id}
```

### 6.5 Paquetes Go

```
internal/tools/
  invoke.go              # Invoke unificado
  httpschema.go          # validación input_schema
internal/toolhttp/       # dominio (no handlers gordos)
  auth.go                  # resolve sl_* (reuse auth.UserFromAPIKey)
  ratelimit.go             # reusa webhooks.RateLimiter o instancia propia
internal/handlers/
  tool_http_public.go    # POST /t/{id}
  tool_http_admin.go     # GET/PUT endpoint
internal/server/
  routes_tools.go        # admin
  routes_tool_http.go    # invoke: auth sl_* , no cookie-only anónimo
```

### 6.6 Concurrencia y capacidad

El invoke síncrono **ocupa un worker HTTP del pod API** (no la cola `background_jobs`). Riesgo: N curls lentos a un sandbox frío saturan el API.

Mitigaciones V1:

- Timeout duro.
- Semáforo por `tool_id` (ej. max 8 in-flight) → 429.
- Reusar señales de autoscaling sandbox (ya hay `tool_invocations` → scale).
- **No** encolar en `background_jobs` en V1 (rompería “respuesta en la petición”).

Fase 2 si duele: `Prefer: respond-async` → 202 + poll invocación (mismo `sl_*`).

---

## 7. Seguridad

| Riesgo | Mitigación |
|--------|------------|
| `sl_*` es REST completa | **Aceptado en V1** (D6). Enable opt-in no reduce el blast radius de la key. Oportunidad `tk_*` §4.1 |
| Publicar `gm_*` | Reject `tool_type=platform` al enable (400) y al invoke (403) |
| Oráculo de IDs | **401** auth fail; **404** missing/disabled (D18). Usuario con `sl_*` ya puede listar tools |
| Replay | Header opcional `Idempotency-Key` (o `X-Gratia-Idempotency-Key`): misma clave + mismo body → respuesta cacheada 24h; body distinto → 409. Sin header = comportamiento V1 (cada POST ejecuta) |
| Flood | Rate/min **por endpoint** (el limiter global salta con Bearer válido) |
| Schema bypass | Validar `input_schema`; cap body |
| SSRF | MCP ya va a URL interna del sandbox. Tipo `api` **fuera de V1** |
| Confused deputy | La tool corre con credenciales del **sandbox/MCP**, no del caller |
| HITL eludido | V1 sin gate (D10). Cuando exista `risk_tier`, veto en enable |
| Secret en logs | No loguear `Authorization` ni `sl_*` |
| Rotate | Rotate de `sl_*` del usuario (existente). No hay rotate por tool en V1 |
| Dar `sl_*` a un partner | Copy de UI + `DEPLOY.md`: la key abre toda la API. Camino de salida = §4.1 |

Prefijos (V1 no emite `tk_*`):

| Prefijo | Uso |
|---------|-----|
| `sl_` | Usuario, REST completa **y** Function URL V1 |
| `whsec_` | HMAC webhook inbound (no se usa en `/t/{id}`) |
| `tk_` | **Reservado** oportunidad §4.1 (no emitir en V1) |
| `ga_` | Agente NHI (plan #3, no mezclar) |

---

## 8. Relación con roadmap y otros planes

```
SANDBOX_PLAN invoke interno  ── este plan lo crea ──► tools.Invoke
WEBHOOKS 1b tool_invoke      ── consume Invoke ──► no duplicar MCP
#3 NHI ga_*                  ── refuerza actor ──► después
HITL gates                   ── D10 allow_unattended ──► después o stub risk_tier
Credential vault             ── el caller nunca ve el secreto MCP
Autoscaling sandbox          ── invocaciones HTTP cuentan igual que agente
OpenAPI runtime              ── fase 2: publicar paths /t/{id} en /openapi.json
```

**No** entra en `PUBLIC_ROADMAP.md` hasta grill cerrado + UC explícito (mismo criterio que webhooks).

---

## 9. Fases

| Fase | Nombre | Entrega | Estado |
|------|--------|---------|--------|
| **0** | Este doc + grill D2–D11 | Decisiones cerradas | ✅ |
| **1** | Function URL MCP | Tabla endpoint, `POST /t/{id}` con `sl_*`, `tools.Invoke`, UI toggle + curl snippet, audit invocations, tests | ✅ 2026-08-30 |
| **1a** | Try in UI | Botón “Test with args” vía `POST /api/v1/tools/{id}/invoke` (JWT admin) → mismo `Invoke` — **no** `/t/{id}` | ✅ 2026-08-30 |
| **1b** | **Keys `tk_*` por tool** | §4.1 — least privilege para partners/CI · mig `00089` · CRUD `/tools/{id}/http/keys` · auth `sl_*`\|`tk_*` | ✅ 2026-09-07 |
| **1c** | Varias `tk_*` + caducidad | Incluido en 1b (`expires_at` + N keys por endpoint) | ✅ 2026-09-07 |
| **1c-idem** | **Idempotency-Key** en `POST /t/{id}` | Cache 24h · `Idempotency-Key` / `X-Gratia-Idempotency-Key` · 409 si body distinto · mig `00088` | ✅ 2026-09-07 |
| **1c** | `gm_*` de endpoints HTTP | `gm_list/get/update_tool_http` en assistant | ✅ 2026-08-30 |
| **2** | Webhook `action_type=tool_invoke` | Llama `Invoke`; respuesta **200 sync** + `result_text` en delivery | ✅ 2026-08-30 |
| **3** | OpenAPI de tools publicadas | Conectores | ⬜ |
| **4** | MCP gateway Bearer | Protocolo MCP además de REST (`sl_*` o `tk_*`) | ⬜ |
| **5** | `tool_type=api` vía egress vault | Solo con SSRF+vault | ⬜ |

V1 **no** incluye: platform tools, sql/rag executors, `tk_*`, async poll, OpenAPI Zapier.

---

## 10. Verificación (cuando se implemente)

- Unit: `sl_*` válida + endpoint enabled → ok; `sl_*` inválida → 401; platform enable → 400.
- Unit: schema reject extra/missing required; body cap; rate limit **aunque** el Bearer sea válido.
- Integration: MCP mock → `POST /t/{id}` 200 + fila `tool_invocations`.
- Negativo: disabled → 404; Bearer no `sl_*` (JWT) → 401; IP deny → 403.
- E2E: admin enable en `/admin/build/tools` → copy URL; curl con `sl_*` de fixture `root`.
- `go list -deps ./internal/agents/...` sigue sin `db` (handler/tools fuera del grafo).

---

## 11. Anti-patrones

- ❌ Reusar `POST /hooks/{id}` con 200 para tools (rompe clientes y D5 webhooks).
- ❌ Publicar `tool_type=platform`.
- ❌ Meter knobs en `tools.config` JSONB.
- ❌ Aceptar JWT/cookie en `/t/{id}` (D14 = solo `sl_*`; Try = `/tools/{id}/invoke`).
- ❌ Confiar en el rate limiter global (salta con Bearer válido).
- ❌ `window.confirm` en disable.
- ❌ Bloquear el HTTP *del webhook inbound* esperando MCP (el sync es **este** endpoint, no `/hooks`).
- ❌ Implementar executor `api`/`sql` “de paso” (SSRF / SQL injection).
- ❌ Documentar en README que “cualquier tool es invocable” — solo las opted-in.
- ❌ Tratar esto como ADP/iPaaS (PRODUCT_STRATEGY: profundidad > amplitud).
- ❌ Entregar `sl_*` a un partner sin advertir blast radius (copy UI + DEPLOY).

---

## 12. Grill — cerrado

| ID | Tema | Resolución |
|----|------|------------|
| D2 | Superficie | Nueva `POST /api/v1/t/{id}` |
| D6 | Auth | `sl_*` V1; `tk_*` = §4.1 |
| D13 | Quién | Cualquier usuario habilitado |
| D9 | Actor | OBO del Bearer |
| D14 | JWT | No; solo `sl_*` |
| D5 / D12 | Tipos | Solo mcp |
| D8 | UI | Modal edit colapsado |
| D11 | HMAC | No V1 |
| D7 | HTTP | 30s/60s · 200/504/502 |
| D10 | HITL | Sin gate V1 |
| D15 | Schema | No exigir; validar si hay |
| D16 | `result` | Siempre string |
| D17 | Idempotency | Opcional en `/t/{id}` (mig `00088`) |
| D18 | 401/404 | 401 auth · 404 missing/disabled |
| D3 / D4 | Invoke + opt-in | Executor único · default OFF |

---

## 13. Changelog del plan

| Fecha | Cambio |
|-------|--------|
| 2026-08-30 | Creación: investigación (webhooks vs invoke, MCP Run, `sl_*` sin scopes, tipos stub, SANDBOX_PLAN invoke ausente) + diseño Function URL + oportunidades + grill D2–D11 abiertos. |
| 2026-08-30 | Grill **D2 = superficie nueva** (`POST /api/v1/t/{id}`). Webhook 1b consume el mismo `Invoke`, no el mismo HTTP. |
| 2026-08-30 | Grill **D6 = `sl_*` de usuario** en V1. Keys por tool `tk_*` documentadas como oportunidad §4.1 (no V1). Actor propuesto = usuario del Bearer. |
| 2026-08-30 | Grill **D13 = cualquier usuario habilitado** (enable sigue admin). **D9 = actor OBO** del Bearer. |
| 2026-08-30 | Grill **D14 = solo `sl_*`** en `/t/{id}` (sin JWT/cookie). Try UI = ruta admin separada. |
| 2026-08-30 | Grill **D5 = solo mcp**; D12 = `api`/`sql`/`rag` fuera de V1. `platform` no publicable. |
| 2026-08-30 | Grill **D8 = sección colapsada en modal edit** `/admin/build/tools` (no detalle, no Operate). |
| 2026-08-30 | Grill **D11 = sin HMAC** en V1. Knobs: rate limit, IP allowlist, timeout, max body. |
| 2026-08-30 | Grill **D7 = 30s default / 60s max**; `200` éxito, `504` timeout, `502` error MCP. |
| 2026-08-30 | Grill **D10 = sin gate HITL** en V1 (sin `allow_unattended`). |
| 2026-08-30 | Grill **D15 = no exigir schema** para enable; validar si hay `input_schema`. |
| 2026-08-30 | Grill **D16 = `result` siempre string**. |
| 2026-08-30 | Grill **D17 = sin idempotency** en V1. |
| 2026-09-07 | **D17 reabierto parcialmente:** `Idempotency-Key` opcional en `POST /api/v1/t/{id}` (cache 24h, 409 si body distinto, mig `00088`). `tk_*` sigue en 1b. |
| 2026-09-07 | **Fase 1b+1c keys:** `tk_*` scoped keys (mig `00089`), caducidad, UI create/revoke, auth Function URL acepta `sl_*` o `tk_*`. |
| 2026-08-30 | Grill **D18 = 401 auth / 404 missing-disabled**. **D3/D4** cerrados. Grill V1 completo. |
| 2026-08-30 | **Fase 1 implementada:** migración `00068`, `tools.Invoke`, `POST /api/v1/t/{id}` (`sl_*`), admin `/tools/{id}/http`, UI modal External access. |
| 2026-08-30 | **Fases 1a+1c+2:** `POST /tools/{id}/invoke` + Try UI; `gm_list/get/update_tool_http`; webhook `tool_invoke` sync 200 + migración `00069` `result_text`. |
| 2026-08-30 | Cobertura tests: helpers HTTP/webhook (`tool_http_helpers_test`), scopes `Invoke`, `APIKeyOnly` whsec, platform `tools.http.*`, E2E `tools-http.spec.ts`. |
