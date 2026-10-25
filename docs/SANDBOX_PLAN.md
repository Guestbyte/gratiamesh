# SANDBOX_PLAN.md — Sandboxes + MCP Builder (plan unificado)

> **Estado (2026-08-25):** **Modo B script-based + operator K8s multi-lenguaje están en producción local** (Python/Node/Go, admin UI v1+v2, CLI, seed PoC). El diseño largo de este documento sigue siendo la referencia; la tabla de fases §14 refleja el avance real. **Hardening runner cerrado local (P0–P2 + policy estructural + MCP admin gate)**; residual gVisor/Kata · egress FQDN ⏸.
>
> **TL;DR:** una sola `Tool` con dos modos de ejecución. Modo A = "image-based" (sandbox clásica, caso workflow/batch). Modo B = "script-based" (admin builder UI, MCP-wrapped, caso LLM interactivo). El pod implementa **siempre JSON-RPC MCP** como contrato estándar. El monolito proxy-translate, mantiene auditoría, RBAC, cuotas.
>
> **Sandboxing alone is not enough (2026-08-11):** aislamiento (seccomp/gVisor) es necesario pero no suficiente. En GratiaMesh “suficiente” = isolation **+** FinOps/policy/audit/MCP gate; en runtime K8s, isolation **+** densidad (no 1 pod idle por cada tool). Density CNCF (`agent-substrate`) queda **fuera del core** — ver scorecard en `TODO_INVESTIGATIONS/04_kagent-dapr-kelos.md` (privado). Defaults de densidad: §6.

### Implementado hoy (mapa rápido)

| Capacidad | Estado | Dónde |
|-----------|--------|--------|
| CRUD sandbox + commands + publish snapshot | ✅ | API + mig 00040+ |
| Operator Deploy/Stop/Restart/Logs/Undeploy | ✅ | `internal/sandbox/operator` |
| Runners Python / Node / Go | ✅ | `operator/assets` · Go prebuilt `gratiamesh-mcp-go` |
| Go: cache binarios por hash source | ✅ | runner `assets/main.go` |
| UI admin v1 `/admin/sandboxes` | ✅ | + E2E |
| UI admin v2 `/admin/build/sandboxes` | 🟡 | Alpine/`--g2-*`; parity en progreso |
| CLI `gratiamesh sandbox *` | ✅ | |
| Seed PoC multi-lang + `workload` bench | ✅ | `fixtures/seed/dev-baseline.json` |
| Publish-key hardening (constant-time, fail-closed, Secret) | ✅ | handlers + operator env |
| Pod PSS / securityContext / NP runner | ✅ local | non-root, drop ALL, RO rootfs, emptyDir `/tmp`, NP ingress API-only |
| Auth `POST /mcp` + source/timeout caps | ✅ local | `X-Gratia-MCP-Key` (= publish key); source ≤128 KiB; timeout ≤120s |
| `script_policy` + `egress` por sandbox | ✅ local | UI create/edit; NP + validador estructural |
| Egress host allowlist (FQDN) | ⏸ aplazado | Proxy/CNI; ver §13.4 + `SANDBOX_ADMIN` |
| MCP admin gate (`allowed_tools`) | ✅ | `mcp_servers.config.allowed_tools` |
| KEDA scale-to-zero | ⬜ / **alternativa** | §6 / Fase 4 · **o** autoscaler interno ([`PLAN_INTERNAL_AUTOSCALER.md`](PLAN_INTERNAL_AUTOSCALER.md) fase 2 ✅) |
| Workflows lineales | ⬜ | §5 |
| gVisor / Kata | ⬜ | fases futuras · `RUNTIME_SANDBOXING_PLAN.md` |
| MCP externo `mcp_source=external_server` | ⬜ | Fase 5 |

Ops day-to-day: [`docs/SANDBOX_ADMIN.md`](SANDBOX_ADMIN.md) · runtime status: [`STATUS.md`](../STATUS.md).

---

## 0. Resumen de cambios respecto a los planes anteriores

**Conflictos resueltos (unificación 2026-07-02):**

| Conflicto | Resolución |
|---|---|
| Naming `mcp` vs `mcp_script` | **Un solo `tool_type='mcp'` con sub-campo `mcp_source: 'admin_script' \| 'external_server'`** |
| Contrato del pod: `/run` vs JSON-RPC MCP | **JSON-RPC MCP siempre** (eliminado el contrato `/run` propio; el monolito sigue exponiendo `/run` hacia el agente) |
| Schema de input: en manifest vs en código | **En código** (decorador `@mcp_tool` o equivalente). El operator extrae schema en deploy time con AST |
| Validación: pre-deploy imagen vs runtime script | **Ambos modelos coexisten según `mcp_source`** |
| Cold start / scale-to-zero | **Solo para `mcp_source='admin_script'`**. Para image-based, replicas fijas |
| SDK unificado | **Un solo SDK (`gratia-sdk`) con todas las capabilities** (knowledge, storage, llm, http con allowlist, mcp nativo) |
| Versioning: semver vs incremental | **`sandbox_versions` (incremental inmutable) + semver como label humano** |
| UI: manifest YAML vs editor script | **Un solo UI `/admin/sandboxes` con toggle "image-based" \| "script-based"** |
| Out of scope mutuo | Compatibles. DAG visual sigue excluido en V1; MCP directo agent↔pod también |

**Lo que se preserva del `WORKFLOWS_SANDBOX_IMPLEMENTATION_PLAN.md` original:**

- §3 ciclo de vida (draft → deploying → running → stopped/failed/upgrading)
- §5 workflows lineales (`tool_type='workflow'`)
- §6 monolito unificado vs runner separado (decisión: monolito + operator opcional)
- §11 seguridad (capability JWT, network policy, sin docker.sock en API)
- §12 out of scope
- §15 imágenes Docker (matriz distroless vs operator)
- §16 runtime seccomp + gVisor (consolidado en §13)
- §17 SSRF Squid proxy (consolidado en §13)

**Lo que se añade del `SANDBOX_MCP_BUILDER_PLAN.md`:**

- §3 modo script-based (admin builder UI)
- §4 contrato del pod = JSON-RPC MCP (estándar)
- §6 cold-start con KEDA / Knative
- §7 SDK unificado
- §8 versioning inmutable

---

## TL;DR — Recomendación

**Una sola `Tool` con dos modos:**

| Modo | Caso de uso | Quién lo crea | Ciclo de vida | Cold start |
|---|---|---|---|---|
| **A. Image-based** | Workflows, batch, integración con sistemas externos (PDF transform, etc.) | Admin del tenant con un `manifest.yaml` | long-running, replicas fijas | N/A (replicas siempre) |
| **B. Script-based (MCP Builder)** | Custom tools rápidas que el admin escribe y el agente invoca al instante | Admin con el builder UI (Monaco editor) | scale-to-zero con KEDA, pre-warm opt-in | <5s p95 obligatorio |

**Decisiones arquitectónicas cerradas (unificación 2026-07-02):**

1. **El pod implementa siempre JSON-RPC MCP** (no `POST /run` propio). El monolito habla MCP contra el pod y expone `/api/v1/tools/{id}/invoke` (REST) al agente. **Traducción MCP↔interno en el monolito.**
2. **`tool_type='mcp'` unificado** con `mcp_source: 'admin_script' | 'external_server'`. El primero es este plan; el segundo es un plan futuro.
3. **Toda comunicación pasa por el monolito** (dogma §6 del plan antiguo, preservado). El agente NUNCA habla directo con el pod.
4. **`gratiamesh-api:[VERSION]` (api distroless, CGO=0) sigue siendo la imagen default en prod.** El deploy de pods lo hace el operator (`gratiamesh:operator` o servicio compose). Sin docker.sock en API.
5. **SDK unificado `gratia-sdk` (parte del core, OSS)** con capabilities de knowledge/storage/llm/http/mcp.

---

## 1. Objetivos

1. Permitir al admin definir **sandboxes** que ejecutan lógica propia en aislamiento, con ciclo de vida long-running (modo A) o interactivo (modo B).
2. Toda comunicación de datos, consumo, seguridad y auditoría pasa por **endpoints de Gratia**; la sandbox solo recibe configuración vía **ENV** (y cuerpo de invoke proxied).
3. Ofrecer **workflows lineales** deterministas (sin LLM por defecto) que encadenan tools, sandboxes y opcionalmente agentes.
4. Unificar el **plano de control** en el monolito Go; el despliegue de contenedores es un módulo opcional (operator), no un segundo producto obligatorio.
5. Imagen API de producción: **`gratiamesh-api:[VERSION]` distroless** (sin shell). Deploy automático de sandboxes: tag opcional **`gratiamesh:operator`** o servicio Compose `gratia-operator`.
6. **Builder UI para modo B:** admin escribe scripts en Python/Node/Go con SDK MCP-compatible, valida, testea, publica. El operator arranca el pod, el agente invoca via monolito.
7. **GratiaMesh como wrapper MCP** (per Fernando, 2026-07-02): cualquier cliente MCP externo (Claude Desktop, Cursor, Roo Code) puede hablar contra el monolito vía endpoint MCP-compat.

---

## 2. Modelo unificado: una sola Tool, dos modos

Extender `gratia.tools.tool_type`:

| `tool_type` | Rol | Ejecución | Modo |
|---|---|---|---|
| `http`, `api`, `sql`, `transform`, `notify` | Builtins declarativos | In-process en monolito (`internal/tools/exec`) | N/A (declarativo) |
| `rag` | Búsqueda knowledge | In-process | N/A |
| `workflow` | Secuencia lineal de otros tools/agentes | Motor `internal/workflow` (+ job async) | N/A |
| `agent` | Paso que delega a un agente | `agentrun.Run` | N/A |
| `mcp` con `mcp_source='admin_script'` | Custom tool del admin (script) | Pod con servidor MCP estándar, proxy via monolito | **B. Script-based (MCP Builder)** |
| `mcp` con `mcp_source='external_server'` | MCP server externo (Claude Desktop, etc.) | Cliente MCP en el monolito, habla JSON-RPC | C. Externo (futuro) |
| `sandbox` | Custom logic en pod con imagen pre-construida | Proxy Gratia → proceso listening | **A. Image-based** |

**Principio:** agentes, workflows y webhooks **no invocan sandboxes directamente**; invocan `POST /api/v1/tools/{tool_id}/invoke` (o el executor interno equivalente).

### 2.1 ¿Recurso CRUD `sandboxes` además de `tools`?

**Recomendación: sí, dos capas complementarias.**

| Capa | Tabla / recurso | Responsabilidad |
|------|-----------------|----------------|
| **Operacional** | `gratia.sandboxes` (+ versiones) | Manifest/imagen, réplicas, estado deploy, health, URL interna, límites |
| **Lógica** | `gratia.tools` (`tool_type=sandbox` o `tool_type=mcp`) | Nombre visible, JSON Schema in/out, capabilities, `sandbox_id` FK, asignación a agentes/workflows |

**Por qué no solo `tools`:** el ciclo de vida de deploy (running/stopped/failed, scale, rollout) y el CRUD de "qué hace el agente en chat" son concerns distintos. Una sandbox puede tener varias tools (versiones) o reutilizarse.

**Por qué no solo `sandboxes`:** workflows y agentes ya tienen `agent_tools`; reutilizar `tools` mantiene un solo registry de ejecutores.

```
sandboxes (deploy)  ──1:N──►  tools (tool_type=sandbox|mcp, sandbox_id)
                                    ▲
                                    │ steps[]
workflows (tool_type=workflow) ─────┤
agents (agent_tools) ───────────────┘
```

### 2.2 Diferencia entre los dos modos

| Aspecto | A. Image-based | B. Script-based (MCP Builder) |
|---|---|---|
| Qué publica el admin | `manifest.yaml` con `image: ...` | Script Python/Node/Go con `@mcp_tool` |
| Quién construye la imagen | El admin (CI propia) | El operator (imagen base del proyecto + script del admin inyectado) |
| Tiempo de iteración | Días (build + push + deploy) | Segundos (validate + save + reload pod) |
| Validación de seguridad | Trivy scan, deny `latest`, sign image | Whitelist de imports, deny `eval`/`subprocess` |
| Schema del tool | En el manifest (YAML) | En el código (decorador), extraído con AST en deploy |
| Cold start | N/A (replicas fijas) | KEDA scale-to-zero, pre-warm opt-in |
| Caso de uso típico | PDF transform, ETL workflow, integración legacy | Tools rápidas para LLM, conectores a APIs, calculadoras |
| Latencia esperada | Tolerable (batch o async) | <100ms p95, **<5s p95 cold start** |
| **Contrato del pod** | **HTTP+JSON plano** (define `POST /run` con JSON Schema, sin protocolo estándar) | **JSON-RPC MCP estándar** (compatible con ecosistema MCP externo) |
| **¿Cuándo se justifica MCP?** | **No.** Modo A es interno al monolito, no lo consume ningún cliente externo. HTTP+JSON es más simple y suficiente. | **Sí.** Modo B puede ser consumido por Claude Desktop, Cursor, Roo Code, etc. vía el endpoint `/mcp` del monolito (bonus de §5.3). |

> **Insight (KubeCon 2026-07, Broadcom):** "MCP es JSON bien formateado, no es magia. HTTP+JSON funciona igual. MCP solo aporta valor cuando hay **clientes externos** consumiendo el tool." Decisión: **modo A usa HTTP+JSON (más simple), modo B usa MCP estándar (compatibilidad con ecosistema).**

---

## 3. Sandbox: manifest (modo A) y script (modo B), ciclo de vida

### 3.1 Modo A — Image-based manifest

```yaml
apiVersion: gratia.dev/v1
kind: Sandbox
metadata:
  name: pdf-transformer
  version: "1.2.0"  # label humano, no es la clave de versionado
spec:
  runtime:
    image: registry.example/gratia-sandbox-pdf:1.2.0
    port: 8080
    health_path: /health
    mode: listening
    replicas: 1
    resources:
      cpu: "500m"
      memory: "512Mi"
      timeout_seconds: 120
  contract:
    input_schema: { ... }
    output_schema: { ... }
  capabilities:
    - knowledge:search
    - storage:write
    - http:get:allowlist
  env:
    static:
      LOG_LEVEL: info
    secrets:
      - name: WEBHOOK_SECRET
        ref: secret://org/default_webhook
  egress_allowlist:
    - https://api.example.com
```

Validación al publicar: schema, capabilities permitidas, scan Trivy de imagen, deny tag `latest` en prod.

### 3.2 Modo B — Script-based (MCP Builder)

El admin publica un script en uno de 3 lenguajes. El operator extrae el schema parseando el código.

**Python (usando SDK `gratia-sdk`):**

```python
from gratia_sdk import mcp_tool, env

@mcp_tool(
    name="sum_two",
    description="Suma dos números enteros y devuelve el resultado.",
    input_schema={
        "type": "object",
        "properties": {
            "a": {"type": "integer"},
            "b": {"type": "integer"}
        },
        "required": ["a", "b"]
    }
)
def sum_two(a: int, b: int) -> int:
    return a + b

@mcp_tool(
    name="get_weather",
    description="Devuelve el clima actual de una ciudad.",
    input_schema={
        "type": "object",
        "properties": {"city": {"type": "string"}},
        "required": ["city"]
    }
)
def get_weather(city: str) -> dict:
    response = env.http_get(
        f"https://api.weather.example/current?city={city}",
        # El SDK aplica allowlist del capability JWT automáticamente
    )
    return response.json()
```

**Node.js (TypeScript):**

```typescript
import { tool, env } from '@gratia/sdk';

tool({
  name: 'sum_two',
  description: 'Suma dos números enteros.',
  inputSchema: {
    type: 'object',
    properties: { a: { type: 'integer' }, b: { type: 'integer' } },
    required: ['a', 'b']
  }
}, async ({ a, b }: { a: number; b: number }) => a + b);
```

**Go:**

```go
package main

import (
    "github.com/gratiamesh/sdk-go/tool"
    "github.com/gratiamesh/sdk-go/env"
)

func init() {
    tool.Register("sum_two",
        tool.Def{
            Description: "Suma dos números enteros.",
            InputSchema: tool.Schema{
                Type: "object",
                Properties: map[string]tool.Prop{
                    "a": {Type: "integer"},
                    "b": {Type: "integer"},
                },
                Required: []string{"a", "b"},
            },
        },
        func(ctx *tool.Context, args Args) (any, error) {
            return args.A + args.B, nil
        })
}
```

**Decisión: el SDK del proyecto es OSS, parte del core (ahora acoplado, desacoplar en P3 si surge el caso).** Compatible con MCP estándar. Si el admin quiere usar FastMCP de terceros y el validador lo acepta, también funciona.

### 3.3 Validación de scripts (modo B)

**Validador estático por lenguaje** (rechaza ANTES de aceptar):

```python
# grants.toml — política de imports permitida
[python]
stdlib_allowed = true
third_party_allowed = [
    "requests", "httpx", "pydantic", "pandas", "numpy",
]
denied = [
    "subprocess",   # el admin no puede lanzar procesos
    "socket",       # el admin no puede abrir sockets directos
    "ctypes",       # evitar FFI
    "importlib",    # no imports dinámicos
]
# Funciones denegadas dentro de stdlib permitida:
forbidden_call_patterns = [
    "os.system", "os.popen", "os.exec*", "os.spawn*",
    "subprocess.*", "eval(", "exec(", "compile(",
    "__import__", "importlib.*",
]
```

**El validador corre antes de aceptar el script.** Doble capa: whitelist de imports + patrones de funciones prohibidas.

### 3.4 Ciclo de vida (común a los dos modos)

```
                ┌─────────┐
                │  draft  │ (manifest o script, sin deploy)
                └────┬────┘
                     │ admin publica / operator detecta
                     ▼
              ┌────────────┐
              │ deploying  │ (operator crea Deployment/Service/Compose)
              └─────┬──────┘
                    │ health OK
                    ▼
              ┌─────────┐         admin edita
              │ running │ ─────────────────────┐
              └────┬────┘                      ▼
                   │ admin stop           ┌────────────┐
                   ▼                       │ upgrading  │
              ┌─────────┐                  └─────┬──────┘
              │ stopped │ ◄──── admin stop         │ health OK
              └────┬────┘                          │
                   │ admin start                  │
                   └──────────────────────────────┘
                   
                   cualquier estado ──── error → ┌────────┐
                                                 │ failed │
                                                 └────────┘
```

| Estado | Comportamiento |
|--------|----------------|
| `draft` | Solo manifest/script en DB; sin workload |
| `deploying` | Operator crea Deployment/Compose service |
| `running` | Pod escucha en `port`; Gratia registra `internal_base_url` |
| `stopped` | Scale 0 / container stop; tool invoke devuelve 503 controlado |
| `upgrading` | Rollout de nueva versión (manifest o script) |
| `failed` | Rollout error; visible en UI + logs |

---

## 4. Contrato del pod: JSON-RPC MCP estándar

**Decisión unificada (2026-07-02): el pod implementa siempre JSON-RPC MCP**, sea modo A o modo B. El monolito habla MCP contra el pod y expone `/api/v1/tools/{id}/invoke` (REST) al agente.

**Por qué JSON-RPC MCP estándar y no `/run` propio:**

- El admin puede usar SDKs MCP del mercado (FastMCP, @modelcontextprotocol/sdk, etc.) si quiere.
- El ecosistema MCP (Claude Desktop, Cursor, Roo Code, Continue) puede hablar contra GratiaMesh como MCP server consumible desde fuera.
- Compatible con cualquier spec MCP que evolucione.

**Endpoints que el pod expone (modo A o B):**

```
GET  /health       → 200 OK   (liveness/readiness)
POST /mcp          → JSON-RPC MCP over HTTP
                    (o SSE según SDK del lenguaje)
```

**Operaciones MCP soportadas:**

- `initialize` — handshake, devuelve capabilities del server
- `tools/list` — lista de tools declaradas con su schema
- `tools/call` — invoca una tool con `arguments`
- `notifications/initialized` — confirmación de init

**No soportadas (en V1):**

- `resources/list`, `resources/read` (MCP resources — el admin no las necesita aún)
- `prompts/list`, `prompts/get` (MCP prompts — fuera de scope)
- Sampling (GratiaMesh ya tiene su LLM routing via Bifrost)

### 4.1 Protocolo en detalle

**Initialize handshake (cacheado):**

Request:
```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "method": "initialize",
  "params": {
    "protocolVersion": "2025-06-18",
    "capabilities": {},
    "clientInfo": {"name": "gratiamesh", "version": "2.0.0"}
  }
}
```

Response:
```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "result": {
    "protocolVersion": "2025-06-18",
    "capabilities": {"tools": {"listChanged": false}},
    "serverInfo": {"name": "mcp-tool-{id}", "version": "1.2.0"}
  }
}
```

**tools/list (cacheado):**

Request:
```json
{
  "jsonrpc": "2.0",
  "id": 2,
  "method": "tools/list"
}
```

Response:
```json
{
  "jsonrpc": "2.0",
  "id": 2,
  "result": {
    "tools": [
      {
        "name": "sum_two",
        "description": "Suma dos números enteros y devuelve el resultado.",
        "inputSchema": { "type": "object", "properties": {}, "required": [] }
      }
    ]
  }
}
```

**tools/call (cada invoke):**

Request (del monolito al pod):
```json
{
  "jsonrpc": "2.0",
  "id": 3,
  "method": "tools/call",
  "params": {
    "name": "sum_two",
    "arguments": {"a": 3, "b": 5}
  }
}
```

Response (del pod al monolito):
```json
{
  "jsonrpc": "2.0",
  "id": 3,
  "result": {
    "content": [{"type": "text", "text": "8"}],
    "isError": false
  }
}
```

---

## 5. Comunicación siempre detrás de Gratia (ENV + proxy)

### 5.1 Flujo de invoke (con diagrama)

```
Agent (en su pod)        Monolito Go             Pod MCP (mcp-runner-X)
       │                       │                          │
       │ 1. POST /api/v1/tools/{id}/invoke                │
       │    Authorization: Bearer {user_jwt}              │
       │    Body: { "input": {...} }                      │
       │ ──────────────────────►│                          │
       │                       │ 2. Auth + RBAC + quota    │
       │                       │ 3. Look up tool_id        │
       │                       │    → mcp_source           │
       │                       │    → sandbox_id           │
       │                       │ 4. Look up internal_base_url
       │                       │ 5. Mint capability JWT    │
       │                       │ 6. (cached) MCP initialize
       │                       │                          │
       │                       │ 7. JSON-RPC tools/call    │
       │                       │ ─────────────────────────►│
       │                       │  Header X-Capability-Token
       │                       │                          │
       │                       │ 8. Pod valida JWT         │
       │                       │ 9. dispatch al script     │
       │                       │                          │
       │                       │ 10. JSON-RPC response     │
       │                       │ ◄─────────────────────────│
       │                       │                          │
       │                       │ 11. Audit (tool_invocations)
       │                       │ 12. Return to agent       │
       │ ◄──────────────────────│                          │
       │ { "output": {...} }   │                          │
```

### 5.2 Variables de entorno (inyectadas por Gratia al pod)

| Variable | Cuándo | Contenido |
|----------|--------|-----------|
| `GRATIA_API_BASE` | Deploy + cada invoke | `http://gratia:8080` (interno) |
| `GRATIA_SANDBOX_ID` | Deploy | UUID sandbox |
| `GRATIA_TOOL_ID` | Deploy | UUID tool |
| `GRATIA_CAPABILITY_TOKEN` | **Por invoke** | JWT corto (TTL 5min), claims = capabilities del manifest |
| `GRATIA_RUN_ID` | Por invoke | `workflow_run_id` o `tool_invoke_id` |
| `GRATIA_STEP_ID` | Por invoke | paso workflow (si aplica) |
| `GRATIA_INVOKER_USER_ID` | Por invoke | usuario o sistema |
| `GRATIA_SCRIPT_PATH` | Deploy (modo B) | Path al script del admin en /app/script.py |

Secrets del manifest (`secret://...`) se resuelven en el **controller al deploy** o en **invoke** (nunca en UI en claro).

### 5.3 Endpoints Gratia (plano de control)

| Método | Ruta | Uso |
|--------|------|-----|
| CRUD | `/api/v1/sandboxes` | Manifest/script, deploy, stop, status, logs tail |
| CRUD | `/api/v1/sandboxes/{id}/versions` | Historial de versiones |
| POST | `/api/v1/sandboxes/{id}/deploy` | Aplica manifest/script → operator |
| POST | `/api/v1/sandboxes/{id}/stop` | Scale 0 (modo B) o replica=0 (modo A) |
| CRUD | `/api/v1/tools` | Incluye `sandbox`, `mcp`, builtins |
| POST | `/api/v1/tools/{id}/invoke` | **Única entrada** para ejecutar tool (lo que el agente llama) |
| CRUD | `/api/v1/workflows` | Definición lineal (UI builder) |
| POST | `/api/v1/workflows/{id}/run` | Disparo manual |
| POST | `/api/v1/hooks/{trigger_id}` | Webhook → workflow tool o workflow id |
| GET | `/api/v1/workflow-runs/{id}` | Timeline de pasos |
| POST | `/mcp` | **Endpoint MCP externo** — clientes MCP (Claude Desktop, Cursor) pueden hablar contra el monolito |

El endpoint `/mcp` es el bonus: el monolito expone JSON-RPC MCP estándar para clientes externos. **GratiaMesh como MCP server.**

### 5.3.1 Gobernanza MCP enterprise (modelo a implementar · 2026-08)

> Origen: Vertesia / *Past the Pilot* Ep.7 — “MCP: The USB-C Moment for Enterprise AI Agents”. Alinea roadmap **#1–#3** + guardrails G3 + #4 resource groups.

MCP da “manos” al LLM; **sin admin gate es Wild West** (pegar API key → 100 tools). Capas obligatorias en GratiaMesh:

| Capa | Qué | Estado / plan |
|------|-----|----------------|
| **0. USB-C** | Conectar MCP servers externos + pods MCP; monolito como cliente y (inbound) `/mcp` server | 🟡 CRUD `mcp_servers` · dial/filter incompleto · `SANDBOX` §5 |
| **1. Admin gate** | Admin elige **qué tools del catálogo MCP existen** para la org (p.ej. GitHub 91 → allow 57 **read-only**). Tool denegada **no aparece** en el world del agente (no solo “please don’t”) | ✅ `mcp_servers.config.allowed_tools` (NULL/omit = ungated; `[]` = none); enforce CreateTool/`BuildToolset`/`callMCPTool` |
| **1b. Scope por grupo** | Jira→eng, HubSpot→sales vía resource groups (#4) | ⬜ prereq #4 |
| **2. Progressive disclosure** | No cargar 400–600 tools: core pequeño + **descubrir** skills/tools bajo demanda (ToolRAG #1 / “skills” handbook) | 🔬 NN 14; evita context bloat + colisiones `get_user` Jira vs Salesforce |
| **3. OAuth-as-user** | Agente actúa **como el usuario** (OAuth delegation), no service account global; permisos ⊆ user ∩ admin allowlist | ⬜ no implementado; distinto de JWT cookie actual · detalle Obot + RFC 8693 → `TODO_INVESTIGATIONS/24_obot-mcp-k8s-idp-oauth.md` (privado) §8 |
| **4. Bidirectional** | Inbound: Cursor/Claude → `/mcp` Gratia; Outbound: agent → vendor MCP | 🟡 inbound planeado §5.3; outbound = #2 |
| **5. Browser use** | Last resort sin API/MCP | ❌ diferido / anti-patrón hasta ARS alto (`TODO_DEFERRED`) |

**SDK canónico:** [`modelcontextprotocol/go-sdk`](https://github.com/modelcontextprotocol/go-sdk) v1.7+ (`mcp`, `auth`, `extauth.EnterpriseHandler`). Plan de adopción por fases → NN 24 §5. Hosting K8s (namespace MCP, PSA, NetworkPolicy, shim) → NN 24 §6.

**Orden de build sugerido:** admin gate (1) → go-sdk dial + `/mcp` → ToolRAG/progressive (2) → OIDC (#5) → OAuth-as-user static per-user luego RFC 8693 shim (3) → browser last.

**Anti-patrón:** MCP consumer “paste URL + key” sin allowlist por tool = no enterprise.

### 5.4 MCP-wrapped proxy (la pieza que traduce)

`internal/tools/exec/mcp.go` (~500 LOC). Implementa la interfaz `ToolExecutor` y traduce REST↔JSON-RPC MCP.

```go
type MCPExecutor struct {
    mc *mcpbuilder.Client
}

func (e *MCPExecutor) Execute(ctx context.Context, tool *Tool, input json.RawMessage) (json.RawMessage, error) {
    // 1. Resolver sandbox.internal_base_url
    sandbox, _ := e.sandboxFor(ctx, tool.SandboxID)
    
    // 2. (cached) MCP initialize handshake
    if err := e.mc.Initialize(ctx, sandbox.InternalBaseURL); err != nil {
        return nil, err
    }
    
    // 3. tools/call con capability JWT
    result, err := e.mc.CallTool(ctx, mcpbuilder.CallParams{
        BaseURL:   sandbox.InternalBaseURL,
        ToolName:  tool.MCPToolName,  // nombre de la tool DENTRO del script
        Arguments: input,
        Capability: e.mintCapability(ctx, sandbox, tool),
    })
    
    // 4. Audit + return
    e.audit(ctx, tool, input, result, err)
    return result, nil
}
```

**Latencia añadida:** 1 RTT intra-cluster (~1-5ms en K8s) + ejecución. El LLM no lo nota.

### 5.5 Capability token (seguridad)

**Sigue el patrón del plan antiguo §4.2.** El monolito mintea un JWT corto (TTL 5min) con claims = capabilities del manifest/script. El pod lo valida con la clave pública del monolito (cacheada en ConfigMap montado).

```json
{
  "sub": "tool-invoke:{tool_invoke_id}",
  "iss": "gratiamesh",
  "aud": "mcp-pod",
  "sandbox_id": "uuid",
  "tool_id": "uuid",
  "capabilities": [
    "http:get:allowlist:api.weather.example",
    "knowledge:search"
  ],
  "iat": 1719988800,
  "exp": 1719989100
}
```

**El pod NO tiene API keys persistentes.** Cada capability está scoped (e.g. `http:get:allowlist:api.weather.example` = "puedes hacer GET solo a ese host"). El SDK aplica el scope automáticamente.

**Doble capa:** si el admin intenta `requests.get("https://evil.com")` (librería raw, fuera del SDK), la NetworkPolicy del pod bloquea el egress.

---

## 6. Cold-start y escalado

**Solo aplica a modo B (script-based).** Modo A mantiene replicas fijas.

### 6.0 Principio de densidad (2026-08-11)

Tesis de mercado (*Why sandboxing your agent is not enough*, CNCF/Solo.io): agentes/tools idle no deben equivaler a pods always-on. En GM:

| Modo | Capacidad | Default |
|------|-----------|---------|
| **A** image-based | Long-running / batch | Réplicas fijas (justificado por el UC) |
| **B** script-MCP | Invocación bajo demanda | **Capacidad compartida** vía KEDA; preferir scale-to-zero o `min=1` pre-warm **por familia de runner**, no un Deployment always-on por cada tool de bajo uso |
| Pre-warm pool (§6.4) | Latencia vs RAM | **Opt-in** — análogo ligero a “worker pool”; no default |

**Anti-patrón:** N tools admin → N Deployments idle 24/7. Preferir plantillas (`sandbox`/`tool`) + pool de runners (eco ActorTemplate + WorkerPool sin adoptar agent-substrate).

**Fuera de alcance de este plan:** control plane `agent-substrate` / kagent actors — scorecard NN 04 (**diferir** hasta detonante flota).

### 6.1 KEDA en producción

```yaml
apiVersion: keda.sh/v1alpha1
kind: ScaledObject
metadata:
  name: mcp-tool-{id}-scaler
spec:
  scaleTargetRef:
    name: mcp-tool-{id}
  minReplicaCount: 1     # default 1 (no scale-to-zero) por D5; tools de bajo uso → opt-in 0 (§6.0)
  maxReplicaCount: 3
  triggers:
    - type: prometheus
      metadata:
        serverAddress: http://prometheus.monitoring:9090
        metricName: mcp_tool_pending_requests
        threshold: "0.5"
        query: sum(rate(mcp_tool_invoke_total{sandbox_id="..."}[1m]))
```

**Decisión por defecto: `minReplicaCount: 1`** (mantiene 1 pod siempre encendido) para tools con tráfico regular. **Scale-to-zero (`min=0`) opt-in** para tools de bajo uso — alinear con §6.0 (densidad). Si el operador despliega muchas tools script, evaluar **runner pool compartido** (una imagen base, script inyectado) antes de N scalers independientes.

### 6.2 Knative en enterprise

Si el equipo ya usa Knative Serving, es más simple que KEDA. Mismas capacidades (scale-to-zero, pre-warm). **Decisión por defecto: KEDA. Knative si el equipo ya lo usa.**

### 6.3 Compose en dev

```yaml
services:
  mcp-tool-{id}:
    image: gratiamesh/mcp-runner-python:1.0.0
    volumes:
      - ./mcp-scripts/{id}:/app/script:ro
    environment:
      - GRATIA_API_BASE=http://gratia:8080
    deploy:
      replicas: 1   # en dev no scale to zero
```

### 6.4 Pre-warm pool (opcional)

Para tools con tráfico alto, mantener un pool de N pods "calientes" con la imagen base pero sin script. El operator inyecta el script on-demand vía downward API. Reduce cold start a ~1-2s.

**Trade-off:** N pods idle gastan memoria. Opt-in, no default.

### 6.5 Métricas Prometheus

| Métrica | Tipo | Descripción |
|---|---|---|
| `mcp_tool_cold_start_duration_seconds` | histogram | Latencia del primer invoke |
| `mcp_tool_invoke_duration_seconds` | histogram | Latencia por invoke (cold vs warm) |
| `mcp_tool_pod_running_total` | gauge | Pods corriendo ahora |
| `mcp_tool_pod_scale_zero_total` | counter | Cuántas veces se ha hecho scale 0 |
| `mcp_tool_invoke_cold_start_total` | counter | Invokes que fueron cold start |
| `mcp_tool_invoke_errors_total` | counter | Errores por invoke |
| `mcp_tool_capability_denied_total` | counter | Capabilities denegadas |

**Decisión:** si `mcp_tool_cold_start_duration_seconds` p95 > 5s sostenido, deshabilitar scale-to-zero (poner minReplicaCount=1) o matar la feature.

---

## 7. SDK unificado (`gratia-sdk`)

**Una sola librería con todas las capabilities** (knowledge, storage, llm, http con allowlist, mcp nativo).

**Diseño:** parte del core, OSS, sin publicar como paquete independiente aún. Cuando el proyecto madure, separar en `github.com/gratiamesh/gratia-sdk-{python,nodejs,go}` (3 paquetes). **Hoy acoplado al monorepo, mañana desacoplado si surge la necesidad.**

**Capabilities expuestas por el SDK:**

| Función del SDK | Capability token requerido | Descripción |
|---|---|---|
| `env.http_get(url)` | `http:get:allowlist:<host>` | HTTP GET con allowlist enforcement |
| `env.http_post(url, body)` | `http:post:allowlist:<host>` | HTTP POST con allowlist |
| `gratia.knowledge.search(query, top_k)` | `knowledge:search` | Búsqueda en knowledge del tenant |
| `gratia.knowledge.get(id)` | `knowledge:read` | Leer documento completo |
| `gratia.storage.put(key, data)` | `storage:write` | Escribir en storage del tenant |
| `gratia.storage.get(key)` | `storage:read` | Leer de storage |
| `gratia.llm_call(model, prompt)` | `llm_call:model:<name>` | Llamar a un LLM vía Bifrost |
| `mcp.list_tools()` | (interno) | Listar tools del script (en modo B) |
| `mcp.call_tool(name, args)` | (interno) | Llamar otra tool del mismo script (composición) |

**El SDK es compatible con MCP estándar.** Si el admin quiere usar FastMCP de terceros y pasa el validador, OK. El SDK es el camino feliz, no el único.

---

## 8. UI: builder unificado

**Un solo UI `/admin/sandboxes` con un toggle en la parte superior:**

```
┌─────────────────────────────────────────────────────────────────┐
│ Sandboxes  [+ New Sandbox]                                      │
│                                                                  │
│  Mode:  ( ) Image-based  ( ) Script-based (recommended)          │
└─────────────────────────────────────────────────────────────────┘
```

### 8.1 Modo Image-based

- Form con `image`, `port`, `replicas`, `resources`, `env.static`, `env.secrets`, `egress_allowlist`, `capabilities`.
- Subida de archivo `sandbox.manifest.yaml` opcional (autocompleta el form).
- Validación en cliente + servidor (Trivy scan se hace al deploy).
- Lista de sandboxes existentes con estado (draft, running, stopped, failed).

### 8.2 Modo Script-based (MCP Builder)

- Editor Monaco con resaltado por lenguaje (Python, Node, Go).
- Lista de tools declaradas (extraída del código en tiempo real).
- Validación en vivo (lint del script, preview de tools).
- Botón "Test" — crea sandbox efímero, invoca tool de ejemplo, muestra resultado.
- Botón "Publish" — crea/actualiza sandbox con nueva versión.
- Diff contra versión publicada (estilo git).
- Historial de versiones (`/admin/sandboxes/{id}/versions`).

### 8.3 Permisos

- Crear/editar/eliminar: rol `admin` (RBAC G1.x, plan `PLAN_RBAC_AND_KEYCLOAK.md`).
- Ver: cualquier user con acceso al tenant.
- Ejecutar (test): el admin que lo creó o user con `tools.invoke` permission.
- **D4 (Fernando): el admin SÍ puede ver el código de otros admins del mismo tenant** (config por tenant; default SÍ).

### 8.4 Anti-patrones del UI

- ❌ No es un IDE completo (no debugger, no test runner completo, no refactor). El admin escribe, testea con "Test", publica.
- ❌ No permite escribir un script que no declare tools MCP. Validación falla si no hay al menos un `@mcp_tool` (o equivalente).
- ❌ No permite imports fuera de la whitelist.
- ❌ No hay marketplace (D2: marketplace es futuro).

### 8.5 Escalado y recursos por sandbox (idea — Fase 3 operator)

> **Estado 2026-08-26:** operator K8s **sí** aplica `replicas` + `resources` desde `sandboxes.config` (UI deploy modal / v2). **Autoscaling:** KEDA Fase 4 ⬜; **autoscaler interno** (invokes/p95 + `config.autoscaling`) fase 2 ✅ — ver [`PLAN_INTERNAL_AUTOSCALER.md`](PLAN_INTERNAL_AUTOSCALER.md). Preferir uno u otro, no ambos.

**Objetivo:** el admin configura desde UI (o `sandboxes.config` JSON) por sandbox:

| Campo | Ejemplo | Efecto (operator) |
|-------|---------|-------------------|
| `replicas` | `1` → `3` | `Deployment.spec.replicas` |
| `resources.requests/limits` | `cpu: 500m`, `memory: 512Mi` | container resources |
| `timeout_seconds` | `120` | alineado con `tools.config.timeout_ms` |
| `autoscaling` (opt-in Fase 4) | KEDA min/max | `ScaledObject` por sandbox |

**Prerequisitos:** Fase 3 operator K8s (§14); opcional Fase 4 KEDA para scale-to-zero en modo B script-based (§6).

**Fuera de alcance inmediato:** no añadir targets `make` ad hoc por sandbox; el operator o Helm values unificados son el camino producto.

---

## 9. Versioning

### 9.1 Tabla `sandbox_versions` (incremental inmutable)

```sql
CREATE TABLE gratia.sandbox_versions (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    sandbox_id      UUID NOT NULL REFERENCES gratia.sandboxes(id) ON DELETE CASCADE,
    version         INT NOT NULL,           -- 1, 2, 3...
    script_hash     TEXT NOT NULL,
    script_content  TEXT NOT NULL,
    declared_tools  JSONB NOT NULL DEFAULT '[]',  -- lista de tools con schema
    changelog       TEXT,
    created_by      UUID REFERENCES gratia.users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (sandbox_id, version)
);
```

### 9.2 Semver como label humano

El `metadata.version: "1.2.0"` del manifest modo A es label libre, no es la clave de versionado. La clave es el `version INT` de `sandbox_versions`. Esto evita el conflicto entre "semver semántico" y "versionado incremental".

### 9.3 Pinning por tool

**D7 (Fernando): el agent PUEDE pinear a una versión específica.**

```sql
ALTER TABLE gratia.tools
    ADD COLUMN mcp_version INT,           -- NULL = latest
    ADD COLUMN mcp_tool_name TEXT;        -- nombre de la tool dentro del script
```

El agente referencia el tool por `tool_id`. La `mcp_version` indica qué versión del script usar. Default = latest. **El admin que cambia el script no rompe agentes pineados.**

### 9.4 Rollout y rollback

- Publicar nueva versión → `sandbox_versions[version=N+1]` se crea.
- Sandbox state pasa a `upgrading`.
- Operator hace rollout (K8s rolling update o `docker compose up --no-deps`).
- Health check OK → `running` con `active_version_id=N+1`.
- Si falla → rollback automático a versión anterior, `failed` con error en `sandbox_versions`.
- El admin puede forzar rollback manual cambiando `active_version_id`.

---

## 10. Esquema de datos (migración unificada)

```sql
-- Migration 00038_sandbox_mcp_unified.sql

-- 1. Extender el CHECK de tool_type
ALTER TABLE gratia.tools DROP CONSTRAINT IF EXISTS tools_tool_type_check;
ALTER TABLE gratia.tools ADD CONSTRAINT tools_tool_type_check
    CHECK (tool_type IN (
        'api','sql','rag',                       -- existentes
        'http','transform','notify',             -- del plan workflows_sandbox
        'sandbox','workflow','agent',            -- del plan workflows_sandbox
        'mcp'                                    -- unificado, con mcp_source sub-tipo
    ));

-- 2. Campos nuevos en tools
ALTER TABLE gratia.tools
    ADD COLUMN IF NOT EXISTS sandbox_id UUID REFERENCES gratia.sandboxes(id),
    ADD COLUMN IF NOT EXISTS mcp_source TEXT
        CHECK (mcp_source IS NULL OR mcp_source IN ('admin_script', 'external_server')),
    ADD COLUMN IF NOT EXISTS mcp_version INT,
    ADD COLUMN IF NOT EXISTS mcp_tool_name TEXT;

-- 3. Tabla sandboxes (del plan workflows_sandbox, sin cambios)
CREATE TABLE IF NOT EXISTS gratia.sandboxes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    manifest JSONB NOT NULL,
    source_type TEXT NOT NULL DEFAULT 'image'  -- 'image' | 'script'
        CHECK (source_type IN ('image', 'script')),
    script_language TEXT
        CHECK (script_language IS NULL OR script_language IN ('python', 'nodejs', 'go')),
    active_version_id UUID,  -- FK lógica a sandbox_versions.id
    status TEXT NOT NULL DEFAULT 'draft'
        CHECK (status IN ('draft','deploying','running','stopping','stopped','failed','upgrading')),
    internal_base_url TEXT,
    desired_replicas INT NOT NULL DEFAULT 1,
    min_replicas INT NOT NULL DEFAULT 1,   -- 0 = opt-in scale-to-zero
    last_deploy_error TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX ON gratia.sandboxes (name);

-- 4. Versiones del script/manifest (inmutable, incremental)
CREATE TABLE IF NOT EXISTS gratia.sandbox_versions (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    sandbox_id      UUID NOT NULL REFERENCES gratia.sandboxes(id) ON DELETE CASCADE,
    version         INT NOT NULL,
    script_hash     TEXT NOT NULL,
    script_content  TEXT NOT NULL,         -- o path/URL si fuera muy grande
    declared_tools  JSONB NOT NULL DEFAULT '[]',
    changelog       TEXT,
    created_by      UUID REFERENCES gratia.users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (sandbox_id, version)
);

-- 5. Capabilities declaradas (por sandbox, no por versión — la versión puede ampliar)
CREATE TABLE IF NOT EXISTS gratia.sandbox_capabilities (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    sandbox_id      UUID NOT NULL REFERENCES gratia.sandboxes(id) ON DELETE CASCADE,
    capability      TEXT NOT NULL,  -- 'http:get:allowlist:api.weather.example' | 'knowledge:search' | ...
    granted         BOOLEAN NOT NULL DEFAULT TRUE,
    granted_by      UUID REFERENCES gratia.users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (sandbox_id, capability)
);

-- 6. Imágenes base por lenguaje (modo B, config del operator)
CREATE TABLE IF NOT EXISTS gratia.mcp_runner_image (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    language        TEXT NOT NULL UNIQUE CHECK (language IN ('python', 'nodejs', 'go')),
    image_ref       TEXT NOT NULL,
    version         TEXT NOT NULL,
    digest          TEXT,
    enabled         BOOLEAN NOT NULL DEFAULT TRUE,
    notes           TEXT,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO gratia.mcp_runner_image (language, image_ref, version) VALUES
    ('python',  'ghcr.io/gratiamesh/mcp-runner-python:1.0.0',  '1.0.0'),
    ('nodejs',  'ghcr.io/gratiamesh/mcp-runner-nodejs:1.0.0',  '1.0.0'),
    ('go',      'ghcr.io/gratiamesh/mcp-runner-go:1.0.0',      '1.0.0')
ON CONFLICT (language) DO NOTHING;

-- 7. Workflows (del plan workflows_sandbox, sin cambios)
CREATE TABLE IF NOT EXISTS gratia.workflows (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    definition JSONB NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS gratia.workflow_triggers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workflow_id UUID NOT NULL REFERENCES gratia.workflows(id) ON DELETE CASCADE,
    trigger_type TEXT NOT NULL CHECK (trigger_type IN ('webhook','cron','manual')),
    secret_hash TEXT,
    cron_expr TEXT,
    next_run_at TIMESTAMPTZ,
    enabled BOOLEAN NOT NULL DEFAULT true
);

CREATE TABLE IF NOT EXISTS gratia.workflow_runs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workflow_id UUID NOT NULL REFERENCES gratia.workflows(id),
    trigger_id UUID REFERENCES gratia.workflow_triggers(id),
    status TEXT NOT NULL DEFAULT 'pending',
    input JSONB NOT NULL DEFAULT '{}',
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS gratia.workflow_run_steps (
    run_id UUID NOT NULL REFERENCES gratia.workflow_runs(id) ON DELETE CASCADE,
    step_id TEXT NOT NULL,
    tool_id UUID REFERENCES gratia.tools(id),
    status TEXT NOT NULL,
    input JSONB,
    output JSONB,
    error TEXT,
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    PRIMARY KEY (run_id, step_id)
);

-- 8. Tool invocations (audit, sin cambios del plan workflows_sandbox)
CREATE TABLE IF NOT EXISTS gratia.tool_invocations (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tool_id         UUID NOT NULL REFERENCES gratia.tools(id),
    sandbox_id      UUID REFERENCES gratia.sandboxes(id),
    user_id         UUID REFERENCES gratia.users(id),
    agent_id        UUID REFERENCES gratia.agents(id),
    workflow_run_id UUID REFERENCES gratia.workflow_runs(id),
    input           JSONB,
    output          JSONB,
    error           TEXT,
    duration_ms     INT,
    cold_start      BOOLEAN NOT NULL DEFAULT FALSE,
    capabilities_used TEXT[],
    started_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at     TIMESTAMPTZ
);
CREATE INDEX ON gratia.tool_invocations (tool_id, started_at DESC);
CREATE INDEX ON gratia.tool_invocations (sandbox_id, started_at DESC);
CREATE INDEX ON gratia.tool_invocations (user_id, started_at DESC);
```

**Nota sobre la migración:** combina las del `WORKFLOWS_SANDBOX_IMPLEMENTATION_PLAN.md` §7 (que las pone en 00020+) con las del `SANDBOX_MCP_BUILDER_PLAN.md` §4 (00038). El número real depende de qué migraciones ya estén aplicadas al implementar. **Decisión en OpenSpec.**

---

## 11. Código: paquetes nuevos

```
internal/
  mcpbuilder/
    builder.go            // orquestador: UI flow + deploy
    validator.go          // valida scripts contra whitelist
    proxy.go              // MCPProxyExecutor (JSON-RPC client)
    sdk_python.go         // genera requirements.txt para imagen python
    sdk_nodejs.go         // genera package.json para imagen node
    sdk_go.go             // genera go.mod para imagen go
  tools/
    registry.go           // ToolExecutor por tool_type (existente)
    exec/
      mcp.go              // MCPExecutor (MCP-wrapped proxy) ← NUEVO
      http.go             // builtin http (existente)
      sql.go              // builtin sql (existente)
      transform.go        // builtin transform (existente)
      notify.go           // builtin notify (existente)
    invoke.go             // InvokeTool (existente)
  sandbox/
    manifest.go           // validación YAML (del plan workflows_sandbox)
    proxy.go              // POST /run (legacy) — ya no es contrato del pod, es del monolito
    operator/
      register.go         // register-only
      docker.go           // compose dev
      k8s.go              // enterprise
      keda.go             // KEDA ScaledObject (modo B)
  workflow/
    executor.go           // del plan workflows_sandbox
    template.go           // {{ trigger }}, {{ steps }}
  handlers/
    sandboxes.go
    sandbox_versions.go
    tools_invoke.go
    workflows.go
    hooks.go
    mcp_external.go       // endpoint /mcp para clientes externos
  jobs/
    worker_sandbox_deploy.go
    worker_sandbox_stop.go
    worker_workflow_run.go
    worker_sandbox_run.go  // del plan workflows_sandbox §16.6
```

---

## 12. Monolito unificado vs Tool Runner separado

### 12.1 Decisión revisada

| Componente | Ubicación |
|------------|-----------|
| CRUD sandboxes, tools, workflows | **Monolito** |
| Invoke gateway, JWT, quotas, audit | **Monolito** |
| Motor workflow + jobs | **Monolito** |
| Builtins (`http`, `sql`, …) | **Monolito** |
| MCP-wrapped proxy | **Monolito** |
| Validación de scripts | **Monolito** |
| Deploy K8s/Docker (operator) | **Módulo opcional** `internal/sandbox/operator` en el mismo repo; build tag o proceso sidecar |
| SDK `gratia-sdk` (Python/Node/Go) | Repos OSS (acoplado al monorepo en V1) |

**No se requiere** un servicio `tool-runner` separado por defecto para OSS/PYME/educación.

### 12.2 Ventajas del monolito unificado

- Un solo despliegue (`make dev`, Helm chart existente).
- Invoke de sandbox = goroutine HTTP client + políticas en el mismo proceso (baja latencia).
- Auth JWT/cookies ya resueltos; no hay federación entre servicios.
- Alineado con "4 contenedores" del quickstart (las sandboxes son **servicios registrados**, no obligatoriamente generados por Gratia en V1).

### 12.3 Limitaciones

| Limitación | Mitigación |
|------------|-----------|
| Imagen distroless sin shell/Docker CLI | Operator de deploy **no** corre dentro del binario distroless de API |
| Contención CPU/RAM (invoke pesado vs API chat) | Rate limits por sandbox; timeouts; réplicas HPA del monolito; sandboxes en pods separados |
| Blast radius si el monolito tiene credencial K8s admin | RBAC mínimo; operator con SA dedicado; modo `register-only` sin deploy automático |
| Escalar API y operator juntos | Perfil Helm: `gratia.operator.enabled=true` despliega Deployment operator aparte, mismo código distinto role |

### 12.4 Perfiles de despliegue

| Perfil | Quién despliega sandboxes | Caso |
|--------|---------------------------|------|
| **register-only** (OSS default) | Admin aplica manifiesto K8s/Compose manualmente; Gratia solo registra `internal_base_url` | Máxima simplicidad, sin credenciales cluster en Gratia |
| **operator-docker** (Compose) | Servicio `sandbox-operator` con el socket; la API no lo monta. Controles de UI limitados a lo que Docker aplica. Diseño: [`PLAN_SANDBOX_OPERATOR_DOCKER.md`](PLAN_SANDBOX_OPERATOR_DOCKER.md) | VPS / Compose con perfil `sandbox` |
| **operator-k8s** (Enterprise) | Operator con client-go crea Deployment/Service + KEDA | Plataforma IA gestionada |

En los tres perfiles, **invoke y datos pasan siempre por el monolito API**.

### 12.5 Variante de imagen del monolito: distroless vs shell

Hoy el runtime de producción es `gcr.io/distroless/static-debian12:nonroot` (~25-40 MB). **Recomendación de producto:** mantener dos tags de imagen, no sustituir distroless por defecto:

| Tag / variante | Base | Uso |
|----------------|------|-----|
| `gratiamesh-api:[VERSION]` (default) | distroless nonroot | API en prod, educación, PYME |
| `gratiamesh-worker:[VERSION]` | debian-slim + libstdc++ | Worker con DuckDB (data agent) |
| `gratiamesh:operator` (opcional) | `debian:bookworm-slim` o `alpine` + nonroot | Solo nodos/Deployments con `GRATIA_SANDBOX_OPERATOR=docker\|k8s` |
| Compose dev | `gratia-backend/Dockerfile.dev` (ya Alpine) | Desarrollo local |

**No reemplazar** distroless por defecto en `gratiamesh-api:[VERSION]`. Si se quiere deploy integrado sin segundo servicio: build `gratiamesh:operator` con el mismo binario y flags distintos.

### 12.6 Conclusión para el plan

- **No reemplazar** distroless por defecto.
- Si quieres deploy integrado: build `gratiamesh:operator` (Debian slim, nonroot).
- **Fase 1 OSS** sigue con `register-only`; la variante con shell es opt-in para integradores.

---

## 13. Seguridad (consolidado)

### 13.1 Lo que se mantiene del plan antiguo

- Sin credenciales PG/S3 en ENV de sandbox; solo `GRATIA_CAPABILITY_TOKEN`.
- Invoke público solo vía Gratia; NetworkPolicy sandbox → solo gratia-api + allowlist.
- Cuotas: invocaciones/min, CPU time, bytes in/out por sandbox y por org.
- Audit: `tool_invocations` + `usage_log` por paso workflow.
- Guardrails: allowlist de tool types por rol estudiante, etc.

### 13.2 Lo que se añade (modo B)

- Validador estático del script (whitelist imports + patrones de funciones prohibidas).
- Whitelist de egress declarativa (NetworkPolicy K8s).
- Capability JWT corto por invoke (TTL 5min).
- SDK como única vía "oficial" para capabilities (FastMCP-compatible como bonus).

### 13.3 Runtime isolation (modo A, del plan antiguo §16)

Para modo A con código user-supplied, se recomienda **opción A (seccomp + chroot-like)** en V1 y **opción B (gVisor)** en V2 enterprise.

**V1 (recomendado):** seccomp + chroot-like en Go. Funciona en `make dev` y producción simple. Esfuerzo 4-6 semanas.

**V2:** gVisor en K8s (`runtimeClassName: gvisor`). Ofrece syscall interception nativa. Esfuerzo 8-12 semanas. Solo si ya hay cluster K8s.

### 13.6 Runtime hardening K8s (5 patrones para sandbox pods)

> **Origen (2026-07-02):** KubeCon talk "AI agents + MCP servers on K8s 101" (Broadcom). 5 patrones de defensa en profundidad que DEBEN aplicarse a cada pod de sandbox (modo A) o tool server (modo B).

**Principio:** el agente (o tool server) **NO habla nunca directo con el K8s API**. Siempre va через un tool server que tiene RBAC. La cell architecture del video Red Hat se materializa aquí como 2 pods separados + NetworkPolicy entre ellos.

#### Patrón 1 — NetworkPolicy restrictiva

El sandbox/tool-server SOLO acepta ingress del monolito. Todo lo demás se deniega por defecto.

```yaml
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: sandbox-{id}-ingress-only-from-gratia
  namespace: sandboxes
spec:
  podSelector:
    matchLabels:
      sandbox-id: "{sandbox_id}"
  policyTypes:
    - Ingress
    - Egress
  ingress:
    - from:
        - namespaceSelector:
            matchLabels:
              name: gratia
      ports:
        - port: 8080
          protocol: TCP
  egress:
    # Egress solo a la allowlist del manifest (NetworkPolicy generada por el operator)
    - to:
        - namespaceSelector:
            matchLabels:
              name: gratia
      ports:
        - port: 8080
          protocol: TCP
    # DNS interno
    - to:
        - namespaceSelector: {}
      ports:
        - port: 53
          protocol: UDP
```

#### Patrón 2 — RBAC en el tool server, no en el agente

```yaml
apiVersion: v1
kind: ServiceAccount
metadata:
  name: sandbox-{id}-tool-server
  namespace: sandboxes
```

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: sandbox-{id}-tool-readonly
  namespace: sandboxes
rules:
  # Read-only por defecto; las acciones de write requieren capability down-scoped
  - apiGroups: [""]
    resources: ["configmaps", "pods/log"]
    verbs: ["get", "list", "watch"]
  - apiGroups: ["apps"]
    resources: ["deployments/scale"]
    verbs: ["update"]   # solo si el tool tiene 'scale' capability
```

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: sandbox-{id}-tool-binding
  namespace: sandboxes
subjects:
  - kind: ServiceAccount
    name: sandbox-{id}-tool-server
    namespace: sandboxes
roleRef:
  kind: Role
  name: sandbox-{id}-tool-readonly
```

**Defense in depth:** el agent NUNCA tiene ServiceAccount con permisos. Solo el tool server. Si el agent se compromete, no puede tocar K8s directamente.

#### Patrón 3 — gVisor runtime class (V2 enterprise)

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: mcp-tool-{id}
  namespace: sandboxes
spec:
  template:
    spec:
      runtimeClassName: gvisor   # sandbox kernel-level
      containers:
        - name: mcp-runner
          image: ghcr.io/gratiamesh/mcp-runner-python:1.0.0
          # ... resto del spec
```

**V1 (recomendado para OSS/PYME/educación):** seccomp profile + chroot (ver §13.3). No requiere K8s modificado.
**V2 (enterprise):** gVisor. Esfuerzo 8-12 semanas. Requiere K8s cluster con runsc instalado.

#### Patrón 4 — Pod Security Standards (non-root, read-only FS, drop caps)

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: mcp-tool-{id}
  namespace: sandboxes
spec:
  template:
    spec:
      securityContext:
        runAsNonRoot: true           # UID != 0
        runAsUser: 1000
        runAsGroup: 3000
        fsGroup: 2000
        seccompProfile:
          type: RuntimeDefault       # o RestrictedProfile si se quiere más estricto
      containers:
        - name: mcp-runner
          image: ghcr.io/gratiamesh/mcp-runner-python:1.0.0
          securityContext:
            allowPrivilegeEscalation: false
            readOnlyRootFilesystem: true     # inmutable
            capabilities:
              drop: ["ALL"]                   # sin capabilities Linux
            # Si necesita escribir (logs, cache), montar volúmenes emptyDir
          volumeMounts:
            - name: tmp
              mountPath: /tmp
            - name: cache
              mountPath: /app/.cache
      volumes:
        - name: tmp
          emptyDir: {}
        - name: cache
          emptyDir: {}
```

**Apply al namespace:**
```bash
kubectl label namespace sandboxes \
  pod-security.kubernetes.io/enforce=restricted \
  pod-security.kubernetes.io/audit=restricted \
  pod-security.kubernetes.io/warn=restricted
```

#### Patrón 5 — Agent NO directo a K8s API

**Regla absoluta:** el agent pod **NO tiene** `ServiceAccount` con permisos sobre K8s. Si necesita interactuar con K8s (ej. para diagnóstico), llama a un tool server dedicado que tiene el RBAC del Patrón 2.

```yaml
# Agent pod: SIN ServiceAccount (o con uno vacío)
apiVersion: apps/v1
kind: Deployment
metadata:
  name: agent-{id}    # NO ServiceAccount
  namespace: agents
spec:
  template:
    spec:
      automountServiceAccountToken: false   # crítico
      containers:
        - name: agent
          image: ...
          # No volume mounts de K8s secrets
```

**Verificación en el operator:** antes de crear un pod de agent, el operator chequea que `automountServiceAccountToken: false` y que no hay `serviceAccountName` con permisos.

#### Orden de aplicación

| Prioridad | Patrón | Cuándo se implementa |
|---|---|---|
| P0 (Fase 1) | #4 Pod Security Standards | Antes de cualquier sandbox en producción |
| P0 (Fase 1) | #2 RBAC en tool server | Antes de cualquier tool que toque K8s |
| P1 (Fase 2) | #1 NetworkPolicy | Cuando operator esté en producción |
| P1 (Fase 2) | #5 Agent NO directo K8s | Ya implícito en arquitectura (operator-managed) |
| P2 (V2 enterprise) | #3 gVisor | Solo si hay cluster K8s dedicado |

#### Referencias cruzadas

- §13.3 Runtime isolation (modo A) — seccomp/chroot para V1
- §13.4 SSRF Proxy (Squid) — controla egress a internet
- §5.5 Capability token — el down-scope del JWT + RBAC K8s = defense in depth
- §12.4 Perfiles de despliegue (register-only vs operator-k8s)

---

**Matriz de cuándo se usa:**

| Caso de uso | ¿Necesita Squid? | Por qué |
|---|---|---|
| Sandbox user code (modo A o B) | SÍ | User code puede hacer `requests.get("http://internal-stripe")` |
| Knowledge URL fetch (`source_type=url`) | SÍ | El admin configura URL válida pero un user puede meter otra vía mutation |
| Tool HTTP genérico (`tool_type=http`) | SÍ | Body del tool puede llevar URLs arbitrarias |
| Bifrost LLM calls | NO | Bifrost es interno, no user-controlled |
| SeaweedFS S3 calls | NO | Endpoint fijo en config |
| Tika extraction | NO | Recibe paths internos |
| Tool MCP server externo (futuro) | SÍ | Es outbound, debe pasar por el filtro |
| Tool MCP server interno (modo B) | NO | Está en red privada, no alcanza internet |

**Regla operativa:** Squid se activa solo cuando el tool/sandbox se ejecuta, no es un sidecar global.

### 13.4.1 Egress host allowlist por sandbox (aplazado · 2026-08-25)

**Estado:** documentado; **no implementar** hasta detonante (cliente pide “solo estos hosts”).

Hoy `egress=internal|web` basta. `web` = TCP/443 **sin** filtro FQDN (límite de NetworkPolicy vanilla).

**Diseño cuando se reactive:**

1. Nuevo modo `egress: allowlist` + `egress_hosts: ["api.example.com", "*.github.com"]`.
2. Pods MCP no tienen 443 libre: egress solo al Service del **proxy** (Squid/Envoy) en el cluster.
3. El proxy aplica la allowlist (por sandbox id / SNI); logs de denegación.
4. Opcional: capa app en publish (`standard`/`strict`) rechazando URLs literales fuera de lista (best-effort; no sustituye al proxy).
5. Alternativas descartadas para el core OSS: resolver FQDN→IP al Deploy (frágil); exigir Cilium (no portable en k3s-dev).

Ops actuales: [`SANDBOX_ADMIN.md`](SANDBOX_ADMIN.md) § Guardrails.

### 13.4 SSRF Proxy (Squid, del plan antiguo §17)

---

## 14. Fases de implementación

> Estimaciones temporales históricas omitidas (política repo: complejidad / LOC / riesgo). Actualizado **2026-08-25**.

| Fase | Alcance | Estado | Complejidad residual | Notas |
|------|---------|--------|----------------------|-------|
| **Fase 1** | Image-based register-only (modo A) | 🟡 parcial | `L` | Operator despliega imagen; manifest YAML modo A no es el path principal |
| **Fase 2** | Script-based (modo B) | ✅ | — | Admin scripts Python/Node/Go vía commands + MCP |
| **Fase 3** | Operator K8s | ✅ | `S` polish | Deploy/stop/restart/logs/undeploy + RBAC Helm |
| **Fase 3b** | Hardening runner (P0–P2 + AST policy + MCP gate) | ✅ local | — | Cerrado. Residual: gVisor ⬜ · egress FQDN ⏸ |
| **Fase 4** | KEDA **o** autoscaler interno + workflows | 🟡 | `XL` | Autoscaler interno sandboxes ✅ (PLAN_INTERNAL_AUTOSCALER f2); KEDA ScaledObject ⬜; workflows lineales ⬜ |
| **Fase 5** | MCP externo | ⬜ | `L` | `mcp_source=external_server` |

### 14.1 Dependencias entre fases

- Fase 2 depende de Fase 1 (concepto de sandbox y tool_type extendido).
- Fase 3 depende de Fases 1 y 2 (operator unificado) — **cerrada en local**.
- Fase 3b (hardening) **cerrada en local** (2026-08-25). Residual gVisor/Kata y egress FQDN siguen siendo prereqs de multi-tenant / prod estricto.
- Fase 4: KEDA + workflow (multi-lenguaje ya no bloquea).
- Fase 5 es independiente (MCP externo no requiere sandbox).

### 14.2 Detonante para promover a P0/P1

- UC-01 confirma que custom tools son tracción → Fase 1 entra en P1.
- UC-02 (educación) necesita tools rápidas para aulas → Fase 1 entra en P1.
- UC-01 con cliente design partner pide scripts del admin → Fase 2 entra en P1.
- **2026-08:** hardening P0 (§13.6) promovido a trabajo activo en paralelo a UI v2.

---

## 15. Out of scope (consolidado)

- ❌ **DAG visual en v1.** Workflows lineales JSON, no editor visual de DAG.
- ❌ **Ejecutar código del admin dentro del contenedor API** (distroless o con shell). Es inaceptable.
- ❌ **Montar `/var/run/docker.sock`** en el pod/contenedor que sirve `/api/v1/*`.
- ❌ **Sustituir `gratiamesh-api:[VERSION]` distroless** por una imagen con shell como default de prod.
- ❌ **Exponer puerto de sandbox a Internet.** Solo red interna.
- ❌ **Marketplace de tools del admin.** D2 (Fernando): marketplace es futuro.
- ❌ **Auto-publicación de tools entre tenants.** Cada tenant tiene los suyos.
- ❌ **Usar agente `chain` como sustituto de workflow ETL.**
- ❌ **Servicio `tool-runner` obligatorio** como segundo producto en fase 1-4.
- ❌ **MCP directo agent↔pod** (siempre vía monolito, opción B consolidada).
- ❌ **Sandbox con persistencia local** (SQLite en el pod, etc.). El pod es stateless; el admin usa `gratia.storage.put` vía SDK.
- ❌ **WebSockets del agente al pod MCP.** SSE está bien.
- ❌ **Composición cross-pod de tools MCP** (un script A llamando a un script B en otro pod). Composición solo intra-script.

---

## 16. Decisiones cerradas (consolidado)

### 16.1 Decisiones arquitectónicas (de la unificación 2026-07-02)

| # | Decisión | Resolución | Justificación |
|---|---|---|---|
| 1 | Naming del `tool_type` MCP | Un solo `mcp` con `mcp_source` | Evita conceptos duplicados para el admin |
| 2 | Contrato del pod | JSON-RPC MCP estándar | Compatible con ecosistema MCP |
| 3 | Schema del tool | En código (decorador), extraído con AST | Una sola fuente de verdad |
| 4 | Validación de seguridad | Whitelist imports + capability JWT + NetworkPolicy | Defensa en profundidad |
| 5 | Cold start | Solo modo B, default `min_replicas=1`, opt-in scale-to-zero | D5 (Fernando) |
| 6 | SDK | Parte del core en V1, desacoplar en P3 si surge el caso | D6 (Fernando) |
| 7 | Versioning | `sandbox_versions` (incremental) + semver como label | Una sola clave de versionado |
| 8 | Pinning por tool | SÍ vía `mcp_version` en tools | D7 (Fernando) |
| 9 | Modo image-based coexiste con script-based | SÍ, ambos soportados | Casos de uso distintos |
| 10 | Endpoint `/mcp` externo | SÍ, monolito expone JSON-RPC MCP para clientes externos | Bonus: GratiaMesh como MCP server |

### 16.2 Decisiones del plan antiguo preservadas

- ✅ Sandbox: recurso `sandboxes` + tool `tool_type=sandbox|mcp`
- ✅ Modo A: listening (Deployment), no Job por invoke
- ✅ Comunicación: solo vía API Gratia + ENV
- ✅ Sin credenciales PG/S3 en ENV de sandbox
- ✅ Sin docker.sock en API
- ✅ Distroless en API, operator opcional
- ✅ Whitelist egress via NetworkPolicy
- ✅ Capability JWT por invoke
- ✅ Audit en `tool_invocations`

### 16.3 Decisiones de usuario (Fernando, 2026-07-02)

- **D1:** Nombre en UI: "MCP Tools"
- **D2:** Marketplace es futuro, no en V1
- **D3:** Lenguajes: Python primero, después Node, después Go
- **D4:** SÍ, el admin puede ver el código de otros admins del mismo tenant (config por tenant)
- **D5:** min_replicas=1 por defecto (no scale-to-zero)
- **D6:** SDK parte del core ahora, desacoplar en P3 si necesario
- **D7:** SÍ, pinning por versión disponible
- **Punto 7:** Fases tal cual (Fase 1 image-based primero, después script-based, etc.)
- **Punto 8:** GratiaMesh es **siempre un wrapper MCP** (el monolito habla MCP contra el pod; los clientes externos también pueden hablar MCP contra el monolito)

---

## 17. Referencias cruzadas

- `WORKFLOWS_SANDBOX_IMPLEMENTATION_PLAN.md` (ahora en `docs/_archive/`) — 929 líneas, 2026-06-01
- `SANDBOX_MCP_BUILDER_PLAN.md` (eliminado, contenido absorbido) — 831 líneas, 2026-07-02
- `migrations/00004_data_retrievers_tools_jobs.sql` — `tools.tool_type` base
- `migrations/00020_background_jobs_queue.sql` — patrón de jobs (cola custom, no River)
- `internal/agentrun/tools.go` — `BuildToolset` (extender con `mcp` y `sandbox`)
- `internal/jobs/runner.go` — patrón de worker
- `internal/llmgateway/reconciler.go` — patrón "desired state vs actual state" (Bifrost) aplicable al operator
- `PRODUCT_STRATEGY.md` §2-5 (principios, anti-patrones)
- `OPEN_SOURCE_STRATEGY.md` §3-4 (capas L1-L7, OWL)
- `PLAN_RBAC_AND_KEYCLOAK.md` (permisos `tools.invoke`, `sandbox:read/write`)
- `PLAN_GUARDRAILS_IMPLEMENTATION.md` G3 (tool_allowlist por rol)
- `FEDERATION_PLAN.md` (operador similar Bifrost-style; no conflita)
- `GITOPS_PLAN.md` (export/import de sandboxes + tools como bundle declarativo — futuro)

---

## 18. Veredicto (1 línea)

**Plan unificado: una sola `Tool` con dos modos de ejecución (image-based y script-based/MCP Builder), pod implementando siempre JSON-RPC MCP, monolito como proxy y como MCP server hacia el exterior. ~8.000 LOC en 5 fases, 10-14 semanas para V1+V2. Mantiene el dogma monolítico de GratiaMesh, preserva auditoría/RBAC/quotas, y abre el ecosistema MCP como bonus.**
