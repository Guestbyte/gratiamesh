# MCP Sandbox Admin

Admin UI for MCP runner pods: CRUD sandboxes, edit commands (Python / Node.js / Go), publish snapshots, deploy to Kubernetes, and create linked MCP tools.

Compose puede desplegar runners con `GRATIA_SANDBOX_OPERATOR=docker` y el perfil Compose `sandbox` (servicio `sandbox-operator`). La consola oculta controles que Docker no aplica (réplicas, autoscale, URL remota, requests). Sin ese perfil, usa [Remote sandboxes](#remote-sandboxes-bare-metal-url--probe). Diseño: [`PLAN_SANDBOX_OPERATOR_DOCKER.md`](PLAN_SANDBOX_OPERATOR_DOCKER.md).

| UI | URL | Notas |
|----|-----|--------|
| **v2 (preferida)** | https://gratiamesh.local/admin/build/sandboxes | Alpine + tokens `--g2-*`; KPIs, bulk delete, logs, runtime % |
| **v1** | https://gratiamesh.local/admin/sandboxes | Monaco CDN; E2E `e2e/sandboxes.spec.ts` |

Confirmaciones destructivas: siempre `window.gmConfirm` (no `window.confirm`).

## Concepts

| Entity | Table | Role |
|--------|-------|------|
| **Sandbox** | `sandboxes` | Logical MCP runner; `runtime_language` selects image/command dialect; links to `mcp_servers`. |
| **Command** | `sandbox_commands` | Language-specific `execute` / `Execute` source + JSON Schema; `execution_timeout_sec`; optional source version history (mig 00049). |
| **Tool** | `tools` (`tool_type=mcp`) | Agent-facing catalog entry; linked by `mcp_server_name` + `mcp_tool_name` in `config`. |

## Runtime languages

| `runtime_language` | Default image | Entrypoint (ConfigMap) | Command contract |
|--------------------|---------------|------------------------|------------------|
| `python` (default) | `python:3.12-alpine` | `main.py` | `def execute(input: dict) -> dict` |
| `nodejs` | `node:22-alpine` | `main.js` | `function execute(input) { ... }` (async OK) |
| `go` | **`gratiamesh-mcp-go:local`** (prebuilt runner + toolchain) | `main.go` (audit only; not executed) | `func Execute(...)` — function-only **or** full `package main` + imports |

Override image via `sandboxes.config.image`. Changing language requires **redeploy**.

### Guardrails (`sandboxes.config`)

| Campo | Valores | Default si falta | Efecto |
|-------|---------|------------------|--------|
| `script_policy` | `open` · `standard` · `strict` | `open` (compat) | Validador estático al **guardar comando** y al **publish**. UI new sandbox: `standard`. |
| `egress` | `internal` · `web` | `web` (`egress_https` legacy) | NetworkPolicy: interno = DNS+API; web = + TCP/443. UI new sandbox: `internal`. Requiere **Deploy**. |

**Niveles de script:** `open` = contrato `execute`/`Execute`. `standard` = niega shells/eval/sockets crudos (permite `urllib`/`fetch`/`net/http`). `strict` = también niega clientes HTTP. Validación **estructural** (imports/calls tras strip de strings/comentarios; Go vía `go/parser`). No es sandbox kernel. **gVisor/Kata:** fases futuras.

Al **editar un comando**, la UI puede llamar `POST …/commands/validate` (dry-run) y el **save/publish** revalidan en servidor con el mismo mensaje en `{"error":"…"}`.

PoC seed (`fetch_post` / Murcia RSS): `standard` + `web`.

### Egress host allowlist fina (aplazado)

Hoy `egress=web` abre **TCP/443 a cualquier destino** (NetworkPolicy vanilla no entiende FQDN). Una allowlist por hostname requiere **proxy egress** (Squid/Envoy) o CNI con FQDN (Cilium) — no solo `netpol.go`.

**Diseño aplazado (no implementar aún):**

| Campo | Valores | Notas |
|-------|---------|--------|
| `egress` | `+ allowlist` | Además de `internal` / `web` |
| `egress_hosts` | FQDN / CIDR | Proxy enforce; NP solo al Service del proxy |

Hasta entonces: usar `internal` o `web`. Detalle en [`SANDBOX_PLAN.md`](SANDBOX_PLAN.md) §13.4 / tabla de fases.

**Go local image:** `make mcp-go-image` (o `make docker-build-mcp-go`) construye e importa en k3s-dev. Los targets `make` son **solo apoyo al entorno local**, no el pipeline de producción real. Tras cambiar `operator/assets/main.go`: rebuild imagen + redeploy sandbox.

**Go command binaries:** el runner cachea por hash de source en `/tmp/gratia-cmd-cache` (se pierde en restart de pod; el warm recompila).

Publishing a sandbox builds a snapshot consumed by the MCP pod (poll `GRATIA_SNAPSHOT_TTL_SEC`, default 30s). Creating a tool via the wizard does **not** auto-create commands — define commands first, then publish, then register the tool.

## MCP admin gate

`mcp_servers.config.allowed_tools` (también expuesto como `allowed_tools` en GET/PUT `/api/v1/mcp/servers`):

| Valor | Efecto |
|-------|--------|
| omitido / `[]` | Sin puerta (compat) |
| `["add","fetch_post"]` | Solo esos `mcp_tool_name` se pueden **crear**, **cargar en `BuildToolset`** o **invocar** |

UI v2 Tools: campo “Admin gate” al elegir servidor MCP; Save persiste la lista en el servidor. Tool denegada **no existe** para el agente (no es un “please don’t”).

## Seed PoC commands

`fixtures/seed/dev-baseline.json` — sandboxes `poc-python` / `poc-nodejs` / `poc-go` (live names may be `poc-node`):

| Command | Purpose |
|---------|---------|
| `add` / `sum` | Aritmética |
| `fetch_post` | HTTP demo JSONPlaceholder |
| `fibonacci` | CPU ligera (`n` 0..78) |
| `workload` | **Bench comparable:** mismo algoritmo `ops`+`mb` en los 3 runtimes → `elapsed_ms` + `sink` |

Comparar rendimiento con `workload` (trabajo fijo), no con `seconds` wall-clock.

## `sandboxes.config` JSON

Stored in `sandboxes.config` (JSONB). Operator and UI use these keys:

| Key | Type | Description |
|-----|------|-------------|
| `replicas` | int | Desired pod count (default `1`). |
| `k8s_name` | string | Kubernetes Deployment name (auto-generated if omitted). |
| `resources` | object | Pod limits/requests: nested `requests`/`limits` → `cpu`, `memory`. |
| `image` | string | Optional custom MCP runner image override. Legacy Go `golang:1.26-alpine` migrates to prebuilt. |
| `snapshot_ttl_sec` | int/string | Runner snapshot refresh TTL. |
| `network_policy` | bool | Create per-sandbox NetworkPolicy (default `true`). Ingress solo desde API; egress DNS+API (+HTTPS si aplica). |
| `egress_https` | bool | Permitir TCP/443 (default `true`, demos `fetch_post`). `false` = sin internet HTTPS. |

Example:

```json
{
  "replicas": 1,
  "k8s_name": "gratiamesh-mcp-poc-go",
  "network_policy": true,
  "egress_https": true,
  "resources": {
    "requests": { "cpu": "100m", "memory": "256Mi" },
    "limits": { "cpu": "1", "memory": "1Gi" }
  }
}
```

`internal_base_url` and `mcp_server_id` are managed by the backend/seed — the MCP URL is now also editable in the admin form for **remote sandboxes** (next section).

## Remote sandboxes (bare metal: URL + probe)

Sin operator K8s, un sandbox MCP se registra **por URL**: el operador levanta su
runner MCP (proceso propio, sidecar docker, otra VM…) y pega su URL MCP
(`http://host:port/mcp`) en el sandbox. El backend habla MCP igual que con los
pods K8s (`internal_base_url`), pero **no** adjunta `X-Gratia-MCP-Key` a hosts
arbitrarios (ver [Clave de plataforma en llamadas MCP](#clave-de-plataforma-en-llamadas-mcp-x-gratia-mcp-key)).
Si el runner remoto es el runner de GratiaMesh (valida la clave), añade su host a
`GRATIA_MCP_PLATFORM_KEY_HOSTS`.

- **Formulario:** en `/admin/build/sandboxes`, campo **Remote MCP URL (bare metal)**
  en New/Edit + botón **Probe** que hace un handshake MCP `initialize` (timeout 5 s)
  y muestra *Reachable (N ms)* / *Unreachable*. No adjunta autenticación aparte ni
  transmite `GRATIA_MCP_PUBLISH_KEY`; endpoints que la exijan no serán alcanzables
  hasta que exista un esquema seguro de credenciales por URL.
  El probe conserva la query de la URL al conectar: no incrustes tokens ni
  contraseñas en la URL, que también queda visible para lectores autorizados de sandboxes.
- **Probe persistido:** `POST /api/v1/sandboxes/{id}/probe` comprueba
  `internal_base_url` y guarda el resultado en `config.probe`:

```json
{
  "probe": {
    "url": "http://127.0.0.1:9100/mcp",
    "reachable": true,
    "latency_ms": 12,
    "last_checked": "2026-10-04T10:00:00Z",
    "error": ""
  }
}
```

- **Lista:** badge *Reachable* / *Unreachable* por sandbox (estado del último probe) + acción **Probe URL** en el menú.
- **Sin K8s:** el operator degrada a noop (`GRATIA_SANDBOX_OPERATOR` vacío) — Deploy/Stop/Logs responden `501` sin crashear ni spamear logs; el path por URL funciona igual.
- El probe es **on-demand** (no heartbeat continuo). Probe periódico ligero = P1 ([`PLAN_BARE_METAL_DEPLOY.md`](PLAN_BARE_METAL_DEPLOY.md) §9).

## Clave de plataforma en llamadas MCP (`X-Gratia-MCP-Key`)

`X-Gratia-MCP-Key` lleva el secreto de plataforma (`GRATIA_MCP_PUBLISH_KEY`) que
validan los runners de sandbox y el endpoint de snapshot. Desde **MEM-0
(2026-10-07)** el cliente MCP del api **solo** la envía a runners que opera la
propia plataforma; nunca a servidores MCP de terceros ni a URLs arbitrarias.

| Orden | Regla | Resultado |
|---|---|---|
| 1 | `mcp_servers.config.auth_type = "gratia_key"` | se envía |
| 1 | `auth_type` = `"none"`, `"bearer"` o cualquier otro valor | **no** se envía (fail-closed) |
| 2 | runner del operator: `http://<name>.<GRATIA_K8S_NAMESPACE>.svc[.cluster.local]:8080/…` (forma exacta de `operator.InternalMCPURL`; `ns` por defecto `gratiamesh`). Otros servicios del namespace en otros puertos/esquemas (p. ej. ai-memory en `:49374`) **no** cuentan | se envía |
| 2 | host listado en `GRATIA_MCP_PLATFORM_KEY_HOSTS` (lista separada por comas: `host`, `host:port`, `[ipv6]` o sufijo `.dominio`) | se envía |
| 3 | cualquier otro host | **no** se envía |

- Aplica a tools MCP de agentes (por `mcp_servers.config`) y a las invocaciones
  directas por URL (test de comandos de sandbox, asistente de plataforma), que
  usan solo la regla de host.
- Si un runner propio deja de responder con `401` tras el cambio, el log del api
  muestra una vez `event=platform_key_withheld mcp_server=… target=scheme://host`:
  añade `"auth_type": "gratia_key"` en la config del servidor MCP o su host a
  `GRATIA_MCP_PLATFORM_KEY_HOSTS`.
- Los servidores externos ya no necesitan que `GRATIA_MCP_PUBLISH_KEY` exista
  (la clave ni se resuelve si no se envía).
- **Sin redirecciones:** el cliente MCP no sigue `3xx` (Go reenvía cabeceras
  propias como `X-Gratia-MCP-Key` al destino de una redirección, incluso a otro
  host). Una respuesta `3xx` es un error `mcp http status 30x (redirects are not
  followed; register the final MCP URL)`: registra la URL final del servidor.
- Los logs solo muestran `scheme://host` (nunca usuario, path ni query de la URL).
- **SSRF / destinos privados:** las llamadas MCP se resuelven y fijan a IP; por defecto se bloquean loopback, LAN, link-local y metadata, y no se usa proxy ambiental. Solo el runner del operator (`http://<name>.<ns>.svc[.cluster.local]:8080`) está permitido automáticamente. Si un servidor propio necesita otro destino privado, configura `GRATIA_MCP_ALLOWED_PRIVATE_HOSTS` como lista separada por comas de entradas exactas `host:port` (sin sufijos/wildcards); es una excepción de red distinta de `GRATIA_MCP_PLATFORM_KEY_HOSTS` (autorización del secreto). No habilites rangos enteros.
- Respuestas MCP quedan limitadas a 4 MiB por llamada y 1 MiB por probe.
- Auth propia por servidor (`Authorization: Bearer`, cifrada) llega con MEM-1
  ([`PLAN_AI_MEMORY.md`](PLAN_AI_MEMORY.md) §7.1).

## Command ↔ tool sync

When a command is **updated** (`PUT /api/v1/sandboxes/{id}/commands/{cmdId}`), the API finds MCP tools with matching `mcp_server_name` and `mcp_tool_name` and updates:

- `input_schema`
- `timeout_ms` (from `execution_timeout_sec`)
- `description`

Response shape:

```json
{
  "command": { "...": "..." },
  "syncedTools": 1,
  "syncError": "optional error message"
}
```

## Operator behaviour

- **Deploy / Restart:** recreate strategy; ConfigMap = runner source (lang) + `seed.json` snapshot.
- **Delete sandbox:** Undeploy K8s resources (Deployment, Service, ConfigMap) then DB delete.
- **Logs:** pod logs; Go/Node/Python runners log `tools/call` with `args` + truncated `result`.
- **Publish key:** pods receive `GRATIA_MCP_PUBLISH_KEY` via Secret `secretKeyRef` when configured; API middleware compares with constant-time; fail-closed if unset outside `APP_ENV=dev|local|test`.

## UI features

- List + KPIs (status / published), search, bulk delete.
- Commands modal: source editor, schema, test invoke, timeout.
- Deploy modal: replicas + resources.
- Runtime load % (CPU/RAM vs limits) when metrics available.
- Linked MCP tool wizard.

## API (operator)

| Method | Path | Notes |
|--------|------|-------|
| GET/POST | `/api/v1/sandboxes` | List / create |
| GET/PUT/DELETE | `/api/v1/sandboxes/{id}` | CRUD (DELETE undeploys K8s) |
| POST | `/api/v1/sandboxes/probe-url` | Probe de URL MCP remota (sin persistir; form New sandbox) |
| POST | `/api/v1/sandboxes/{id}/probe` | Probe del sandbox remoto + persiste `config.probe` |
| POST | `/api/v1/sandboxes/{id}/deploy` | Start K8s deploy |
| POST | `/api/v1/sandboxes/{id}/publish` | Publish command snapshot |
| POST | `/api/v1/sandboxes/{id}/stop` \| `/restart` | Scale / rollout |
| GET/POST | `/api/v1/sandboxes/{id}/commands` | List / create commands |
| PUT/DELETE | `/api/v1/sandboxes/{id}/commands/{cmdId}` | Update (with tool sync) / delete |
| POST | `/api/v1/sandboxes/{id}/commands/{cmdId}/test` | Invoke via MCP |
| GET | `/api/v1/sandboxes/{id}/runtime` | Pod status + load |
| GET | `/api/v1/sandboxes/{id}/logs` | Pod logs |
| GET | `/api/v1/sandboxes/by-name/{name}/published` | Snapshot (header `X-Gratia-MCP-Key`) |

## CLI (local)

```bash
./bin/gratiamesh sandbox list|publish|deploy|restart|logs|commands|test NAME …
# ejemplo bench
./bin/gratiamesh sandbox test poc-go workload --args '{"ops":2000000,"mb":32}' \
  --server https://gratiamesh.local --insecure
```

## Local dev

```bash
cd deploy/k3s-dev && make dev
make seed   # demo sandboxes/tools
make mcp-go-image   # si usas sandboxes Go (imagen prebuilt)
make logs           # logs unidos ns gratiamesh
```

E2E v1: `make test-e2e-targeted E2E_ARGS='e2e/sandboxes.spec.ts'`

## Hardening (estado)

| Ítem | Estado |
|------|--------|
| Publish key constant-time + fail-closed | ✅ |
| Publish key via K8s Secret en runner | ✅ |
| Pod `securityContext` / readOnlyRoot + emptyDir `/tmp` | ✅ |
| NetworkPolicy ingress solo desde API | ✅ |
| Auth en `POST /mcp` (`X-Gratia-MCP-Key`, mismo Secret que publish) | ✅ |
| Cap `source_code` (128 KiB) + timeout max 120s | ✅ |
| Sin traceback en JSON de error Python MCP | ✅ |
| `script_policy` + `egress` configurables en create/edit | ✅ |
| Validador estructural + `POST …/commands/validate` + UI feedback | ✅ |
| MCP admin gate (`allowed_tools`) | ✅ |
| Egress host allowlist (FQDN) | ⏸ aplazado § Guardrails arriba |
| gVisor / Kata | ⬜ fases futuras [`RUNTIME_SANDBOXING_PLAN.md`](RUNTIME_SANDBOXING_PLAN.md) |

**Arco hardening runner (P0–P2 + policy + gate): cerrado en local (2026-08-25).**

**Decisión auth `/mcp`:** reutilizar el publish key (un solo Secret API↔runner). Defense-in-depth junto a NetworkPolicy. Health (`GET /health`) sin auth. Key de invoke separado solo si hace falta rotación/ACL distinta (multi-tenant).

Tras cambiar runners/API: `make restart-api` (o air), `make mcp-go-image` si tocas Go prebuilt, y **redeploy** de cada sandbox para refrescar ConfigMap/imagen.

## Prod-like smoke (k8s local, no Air)

```bash
cd deploy/k3s-dev
make mkcert-generate && make hosts-add
make prod   # incluye import de gratiamesh-mcp-go (solo local)
cd ../..
make seed GRATIA_URL=https://gratiamesh.prod.local
./scripts/smoke-prod-local.sh
```

Requires `api.sandboxOperator.enabled: true` in `values-prod.yaml`. NetworkPolicy must allow kube-apiserver via `ipBlock` (node IP).

See [`docs/PROD_LOCAL_SMOKE.md`](PROD_LOCAL_SMOKE.md).
