# MCP Sandbox Admin

Admin UI for MCP runner pods: CRUD sandboxes, edit commands (Python / Node.js / Go), publish snapshots, deploy to Kubernetes, and create linked MCP tools.

Compose can deploy runners with `GRATIA_SANDBOX_OPERATOR=docker` and the Compose `sandbox` profile (`sandbox-operator` service). The console hides controls Docker does not support (replicas, autoscale, remote URL, requests). Without that profile, use [Remote sandboxes](#remote-sandboxes-bare-metal-url--probe). Design: `PLAN_SANDBOX_OPERATOR_DOCKER.md`.

| UI | URL | Notes |
|----|-----|-------|
| **v2 (preferred)** | https://gratiamesh.local/admin/build/sandboxes | Alpine + `--g2-*` tokens; KPIs, bulk delete, logs, runtime % |
| **v1** | https://gratiamesh.local/admin/sandboxes | Monaco CDN; E2E `e2e/sandboxes.spec.ts` |

Destructive confirmations: always `window.gmConfirm` (not `window.confirm`).

## Runtime helpers (`call_agent` / `call_tool` / `call_model`)

Operated sandboxes (K8s/Docker runners) can call Gratia agents, tools, and LLMs from untrusted `Execute` code **without** secrets in the child env.

| Piece | Behavior |
|-------|----------|
| Allowlist | `sandboxes.config.runtime.{agents,tools,llms}` (UI / `PUT …/runtime` / `gm_set_sandbox_runtime`). Empty = helpers off. |
| Identity | Per-sandbox `sb_*` minted on **Deploy** (host-only). Execute never sees it. |
| Host | Loopback `127.0.0.1:$GRATIA_RUNTIME_PORT` proxies to `POST /api/v1/sandbox-runtime/invoke`. |
| SDK (Python) | `from gratia_client import Gratia; Gratia.runtime().call_agent(...)` (`/app/gratia_client.py`). |
| Reentry | Max depth 2 for same-sandbox nested Execute. |
| Remote URL sandboxes | Helpers not available (no trusted host). |

Threat model: MCP command source is untrusted; allowlist is the blast-radius control; `call_agent` runs the agent’s full toolset.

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

| Field | Values | Default if missing | Effect |
|-------|--------|-------------------|--------|
| `script_policy` | `open` · `standard` · `strict` | `open` (compat) | Static validator on **save command** and **publish**. New sandbox UI: `standard`. |
| `egress` | `internal` · `web` | `web` (`egress_https` legacy) | NetworkPolicy: internal = DNS+API; web = + TCP/443. New sandbox UI: `internal`. Requires **Deploy**. |

**Script levels:** `open` = `execute`/`Execute` contract. `standard` = deny raw shells/eval/sockets (allows `urllib`/`fetch`/`net/http`). `strict` = also deny HTTP clients. **Structural** validation (imports/calls after strip strings/comments; Go via `go/parser`). Not kernel sandbox. **gVisor/Kata:** future phases.

When **editing a command**, the UI may call `POST …/commands/validate` (dry-run) and **save/publish** revalidate server-side with the same message in `{"error":"…"}`.

PoC seed (`fetch_post` / external RSS): `standard` + `web`.

### Fine-grained egress host allowlist (deferred)

Today `egress=web` opens **TCP/443 to any destination** (vanilla NetworkPolicy does not understand FQDN). Hostname allowlist requires **egress proxy** (Squid/Envoy) or FQDN-capable CNI (Cilium) — not `netpol.go` alone.

**Deferred design (do not implement yet):**

| Field | Values | Notes |
|-------|--------|-------|
| `egress` | `+ allowlist` | In addition to `internal` / `web` |
| `egress_hosts` | FQDN / CIDR | Proxy enforces; NP only to proxy Service |

Until then: use `internal` or `web`. Detail in `SANDBOX_PLAN.md` §13.4 / phase table.

**Go local image:** `make mcp-go-image` (or `make docker-build-mcp-go`) builds and imports in k3s-dev. `make` targets are **local environment support only**, not the real production pipeline. After changing `operator/assets/main.go`: rebuild image + redeploy sandbox.

**Go command binaries:** runner caches by source hash in `/tmp/gratia-cmd-cache` (lost on pod restart; warm recompiles).

Publishing a sandbox builds a snapshot consumed by the MCP pod (poll `GRATIA_SNAPSHOT_TTL_SEC`, default 30s). Creating a tool via the wizard does **not** auto-create commands — define commands first, then publish, then register the tool.

## MCP admin gate

`mcp_servers.config.allowed_tools` (also exposed as `allowed_tools` on GET/PUT `/api/v1/mcp/servers`):

| Value | Effect |
|-------|--------|
| omitted / `[]` | No gate (compat) |
| `["add","fetch_post"]` | Only those `mcp_tool_name` can be **created**, **loaded in `BuildToolset`**, or **invoked** |

UI v2 Tools: “Admin gate” field when choosing MCP server; Save persists the list on the server. Denied tool **does not exist** for the agent (not a “please don’t”).

## Seed PoC commands

`fixtures/seed/dev-baseline.json` — sandboxes `poc-python` / `poc-nodejs` / `poc-go` (live names may be `poc-node`):

| Command | Purpose |
|---------|---------|
| `add` / `sum` | Arithmetic |
| `fetch_post` | HTTP demo JSONPlaceholder |
| `fibonacci` | Light CPU (`n` 0..78) |
| `workload` | **Comparable bench:** same `ops`+`mb` algorithm on all 3 runtimes → `elapsed_ms` + `sink` |

Compare performance with `workload` (fixed work), not `seconds` wall-clock.

## `sandboxes.config` JSON

Stored in `sandboxes.config` (JSONB). Operator and UI use these keys:

| Key | Type | Description |
|-----|------|-------------|
| `replicas` | int | Desired pod count (default `1`). |
| `k8s_name` | string | Kubernetes Deployment name (auto-generated if omitted). |
| `resources` | object | Pod limits/requests: nested `requests`/`limits` → `cpu`, `memory`. |
| `image` | string | Optional custom MCP runner image override. Legacy Go `golang:1.26-alpine` migrates to prebuilt. |
| `snapshot_ttl_sec` | int/string | Runner snapshot refresh TTL. |
| `network_policy` | bool | Create per-sandbox NetworkPolicy (default `true`). Ingress from API only; egress DNS+API (+HTTPS if applicable). |
| `egress_https` | bool | Allow TCP/443 (default `true`, demos `fetch_post`). `false` = no HTTPS internet. |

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

Without a K8s operator, an MCP sandbox is registered **by URL**: the operator runs
their MCP runner (own process, Docker sidecar, another VM…) and pastes the MCP URL
(`http://host:port/mcp`) on the sandbox. The backend speaks MCP like with K8s pods
(`internal_base_url`), but does **not** attach `X-Gratia-MCP-Key` to arbitrary hosts
(see [Platform key on MCP calls](#platform-key-on-mcp-calls-x-gratia-mcp-key)).
If the remote runner is GratiaMesh’s runner (validates the key), add its host to
`GRATIA_MCP_PLATFORM_KEY_HOSTS`.

- **Form:** on `/admin/build/sandboxes`, **Remote MCP URL (bare metal)** field on
  New/Edit + **Probe** button runs MCP `initialize` handshake (5 s timeout) and
  shows *Reachable (N ms)* / *Unreachable*. Does not attach separate auth or
  transmit `GRATIA_MCP_PUBLISH_KEY`; endpoints that require it are unreachable until
  a secure per-URL credential scheme exists.
  The probe preserves the URL query when connecting: do not embed tokens or
  passwords in the URL, which is also visible to authorized sandbox readers.
- **Persisted probe:** `POST /api/v1/sandboxes/{id}/probe` checks
  `internal_base_url` and stores the result in `config.probe`:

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

- **List:** *Reachable* / *Unreachable* badge per sandbox (last probe state) + **Probe URL** menu action.
- **Without K8s:** operator degrades to noop (empty `GRATIA_SANDBOX_OPERATOR`) — Deploy/Stop/Logs return `501` without crash or log spam; URL path works the same.
- Probe is **on-demand** (no continuous heartbeat). Light periodic probe = P1 (`PLAN_BARE_METAL_DEPLOY.md` §9).

## Platform key on MCP calls (`X-Gratia-MCP-Key`)

`X-Gratia-MCP-Key` carries the platform secret (`GRATIA_MCP_PUBLISH_KEY`) validated
by sandbox runners and the snapshot endpoint. Since **MEM-0 (2026-10-07)** the API
MCP client **only** sends it to runners operated by the platform; never to third-party
MCP servers or arbitrary URLs.

| Order | Rule | Result |
|-------|------|--------|
| 1 | `mcp_servers.config.auth_type = "gratia_key"` | sent |
| 1 | `auth_type` = `"none"`, `"bearer"`, or any other value | **not** sent (fail-closed) |
| 2 | operator runner: `http://<name>.<GRATIA_K8S_NAMESPACE>.svc[.cluster.local]:8080/…` (exact `operator.InternalMCPURL` form; default `ns` `gratiamesh`). Other namespace services on other ports/schemes (e.g. ai-memory on `:49374`) **do not** count | sent |
| 2 | host in `GRATIA_MCP_PLATFORM_KEY_HOSTS` (comma-separated: `host`, `host:port`, `[ipv6]`, or `.domain` suffix) | sent |
| 3 | any other host | **not** sent |

- Applies to agent MCP tools (via `mcp_servers.config`) and direct URL invocations
  (sandbox command test, platform assistant), which use only the host rule.
- If an own runner stops responding with `401` after the change, the API log shows
  once `event=platform_key_withheld mcp_server=… target=scheme://host`: add
  `"auth_type": "gratia_key"` in MCP server config or its host to
  `GRATIA_MCP_PLATFORM_KEY_HOSTS`.
- External servers no longer need `GRATIA_MCP_PUBLISH_KEY` to exist (key is not
  resolved if not sent).
- **No redirects:** MCP client does not follow `3xx` (Go forwards headers like
  `X-Gratia-MCP-Key` to redirect targets, even other hosts). A `3xx` response is
  error `mcp http status 30x (redirects are not followed; register the final MCP URL)`:
  register the server’s final URL.
- Logs only show `scheme://host` (never user, path, or query).
- **SSRF / private destinations:** MCP calls resolve and pin to IP; by default loopback, LAN, link-local, and metadata are blocked, and no ambient proxy is used. Only the operator runner (`http://<name>.<ns>.svc[.cluster.local]:8080`) is allowed automatically. If an own server needs another private destination, set `GRATIA_MCP_ALLOWED_PRIVATE_HOSTS` as comma-separated exact `host:port` entries (no suffixes/wildcards); this is a network exception distinct from `GRATIA_MCP_PLATFORM_KEY_HOSTS` (secret authorization). Do not enable whole ranges.
- MCP responses capped at 4 MiB per call and 1 MiB per probe.
- Per-server auth (`Authorization: Bearer`, encrypted) arrives with MEM-1
  (`PLAN_AI_MEMORY.md` §7.1).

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
| POST | `/api/v1/sandboxes/probe-url` | Remote MCP URL probe (no persist; New sandbox form) |
| POST | `/api/v1/sandboxes/{id}/probe` | Remote sandbox probe + persists `config.probe` |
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
# example bench
./bin/gratiamesh sandbox test poc-go workload --args '{"ops":2000000,"mb":32}' \
  --server https://gratiamesh.local --insecure
```

## Local dev

```bash
cd deploy/k3s-dev && make dev
make seed   # demo sandboxes/tools
make mcp-go-image   # if using Go sandboxes (prebuilt image)
make logs           # combined logs ns gratiamesh
```

E2E v1: `make test-e2e-targeted E2E_ARGS='e2e/sandboxes.spec.ts'`

## Hardening (status)

| Item | Status |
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
| Egress host allowlist (FQDN) | ⏸ deferred § Guardrails above |
| gVisor / Kata | ⬜ future phases `RUNTIME_SANDBOXING_PLAN.md` |

**Runner hardening arc (P0–P2 + policy + gate): closed locally (2026-08-25).**

**`/mcp` auth decision:** reuse publish key (single API↔runner Secret). Defense-in-depth with NetworkPolicy. Health (`GET /health`) without auth. Separate invoke key only if different rotation/ACL is needed (multi-tenant).

After changing runners/API: `make restart-api` (or air), `make mcp-go-image` if touching Go prebuilt, and **redeploy** each sandbox to refresh ConfigMap/image.

## Prod-like smoke (k8s local, no Air)

```bash
cd deploy/k3s-dev
make mkcert-generate && make hosts-add
make prod   # includes gratiamesh-mcp-go import (local only)
cd ../..
make seed GRATIA_URL=https://gratiamesh.prod.local
./scripts/smoke-prod-local.sh
```

Requires `api.sandboxOperator.enabled: true` in `values-prod.yaml`. NetworkPolicy must allow kube-apiserver via `ipBlock` (node IP).

See [`docs/PROD_LOCAL_SMOKE.md`](PROD_LOCAL_SMOKE.md).

## Agent Linux Workspace Sandboxes (Phase 2 Simplified, v0.41.0)

In addition to admin-authored MCP runner sandboxes, GratiaMesh supports ephemeral per-conversation Linux workspaces for agents (`agents.sandbox_config.enabled = true`).

### Single Minimal Image & Security Defaults
- **Image:** single minimal template `default` (`docker.io/guestbyte/gratiamesh-agent-sandbox:0.42.0`) with Bash, Python 3.12 + `pip`, Git, `curl`, and basic CLI utilities (no Node.js, no heavy preinstalled data libraries). Legacy agent configs referencing `general` or `python-data` automatically map to `default`.
- **Non-root & immutable rootfs:** UID/GID `10001:10001`, `--cap-drop=ALL`, `no-new-privileges:true`, read-only rootfs. `pip install` writes to `/workspace/.local` (`PYTHONUSERBASE=/workspace/.local`, `PIP_USER=1`, `PIP_CACHE_DIR=/workspace/.cache/pip`).
- **Resource limits:** `0.5 CPU`, `512 MB RAM` (no swap), `128 PIDs`, `/tmp` 64 MB tmpfs, `/workspace` 512 MB, `/data` 256 MB (read-only for the agent).
- **Quotas (VPS default):** 2 concurrent workspaces globally, 1 per user, 15 min idle timeout, 60 min max TTL, 30-day artifact retention in SeaweedFS (1 GB cap).

### All-or-Nothing Internet Access (Admin-Controlled, No Vault)
- **Global switch:** `agent_sandbox_settings.internet_enabled` (default `false`), controlled in **Build → Sandboxes → Entornos de agentes**.
- **Agent opt-in:** `agents.sandbox_config.network.mode` (`none` | `internet`). Effective only when the global admin switch is enabled. Turning the global switch off immediately closes active internet sessions and forces new sessions to `none`.
- **No Vault / credentials:** no secrets are injected into the sandbox; only public `git clone` and public package installs (`pip install`) are supported.
- **HITL classifier:** without internet, network and package install commands are blocked with a clear message. With internet enabled, `pip install`, `git clone`, `curl`, etc. require owner HITL approval in both `balanced` and `strict` modes; privilege escalation commands remain always blocked.
- **Docker egress isolation:** internet-enabled containers attach to the dedicated bridge `gratiamesh_agent_sandbox_web` (interface `br-gratia-asb`, `enable_icc=false`, public DNS `1.1.1.1`/`8.8.8.8`). Run `sudo ./deploy/compose/agent-sandbox-firewall.sh apply` on the Docker host to enforce `DOCKER-USER` and `INPUT` iptables rules blocking private ranges (`10/8`, `172.16/12`, `192.168/16`, `100.64/10`, `169.254/16`, `127/8`) and host ports.
- **Kubernetes egress isolation:** namespace `gratia-agent-sandboxes` applies `default-deny-all` plus `allow-agent-sandbox-internet` NetworkPolicy (DNS + `0.0.0.0/0` excluding private/loopback/metadata CIDRs) scoped to pods with label `gratiamesh.io/agent-sandbox-network: internet`.

### Internet or Private Data, Never Both (Lethal Trifecta)
- A sandbox session with effective network `internet` never loads private Gratia sources into `/data`: Knowledge, Data Products and My Documents are skipped even if configured. If the model requests them via `inputs` of `sandbox_exec` / `sandbox_list_files`, the tool returns: "este entorno tiene internet; las fuentes privadas de Gratia (Knowledge, Data Products, My Documents) no se pueden cargar aquí...".
- Chat attachments uploaded by the user in that conversation are still loaded (`sources.attachments`), because the user provides them explicitly. Treat them as data that can leave to the internet.
- The network mode is fixed in the session snapshot at creation. Reusing a session never changes its network, and hydration decides by the session snapshot, not by the current agent config. A session created without internet keeps its private data and never gains network; a session created with internet never receives private sources.
- Config validation: saving an agent (`POST`/`PUT /api/v1/agents`), saving a draft, publishing or restoring a version with `sandbox_config.network.mode=internet` plus `sources.my_documents`, `sources.knowledge_ids` or `sources.data_product_ids` is rejected with HTTP 400. The agent editor clears those private sources when Internet is selected, disables "Montar My Documents" and shows an explanation.
- Audit: rejections are recorded as `agent_sandbox.private_sources_denied` (resource `agent_sandbox_session` for tool requests, `agent` for config save/publish/restore).
- Why: with all-or-nothing internet, one session could otherwise combine private data, untrusted content and outbound internet (Simon Willison's "lethal trifecta"). The HITL classifier only inspects command text, so a Python script could open sockets without approval; the exclusion is enforced in the infrastructure instead.

### Security Doctor
- `sudo -E make sandbox-doctor` (or `sudo -E sandbox/agent-workspace/doctor.sh`) starts `guestbyte/gratiamesh-agent-sandbox` with the operator's own Docker spec (`buildDockerWorkspaceSpec`) in modes `none` and `internet` and checks: write `/workspace`, read `/data`, denied writes to `/data` and `/` (EROFS/EACCES), no Docker socket, SSH keys or credentials, non-root and `CapEff=0`, only `lo` and `ENETUNREACH` in mode `none`, public HTTPS reachable in mode `internet`, and private ranges, metadata IP and the Docker host denied, proven by the DROP counters of `GRATIA-AGENT-SANDBOX` and `INPUT`.
- Requires Docker, Go, root (iptables counters) and `deploy/compose/agent-sandbox-firewall.sh apply`. If the firewall chain cannot be read, the network checks are reported as SKIP and the script exits 2 (never a silent pass).
- Not wired into GitHub Actions yet: adding a workflow needs a token with `workflow` scope.

### Environment Variables
- `GRATIA_SANDBOX_OPERATOR=docker|k8s` (must be set on both `api` and `worker` so HITL resume works).
- `GRATIA_SANDBOX_OPERATOR_URL=http://sandbox-operator:8090` and `GRATIA_SANDBOX_OPERATOR_TOKEN`.
- `GRATIA_AGENT_SANDBOX_ROOT=/var/lib/gratiamesh/agent-sandboxes` (mounted on `sandbox-operator`).
- `GRATIA_AGENT_SANDBOX_IMAGE` (optional image/digest override; defaults to `docker.io/guestbyte/gratiamesh-agent-sandbox:0.42.0`).
- `GRATIA_AGENT_SANDBOX_DOCKER_NETWORK=gratiamesh_agent_sandbox_web` (Docker internet bridge).
- `GRATIA_AGENT_SANDBOX_NAMESPACE=gratia-agent-sandboxes` (Kubernetes).

### Admin Controls & Audit
- **Build → Sandboxes → Entornos de agentes:** enable globally, toggle global internet access, adjust quotas, inspect/close active sessions, or trigger global **Emergency Stop** (`PUT /api/v1/admin/agent-sandboxes/settings`).
- **RBAC:** enabling or expanding an agent's sandbox configuration (including enabling internet) requires `sandboxes.agent_enable`.
- **Audit:** `agent_sandbox.settings_updated` records internet toggle changes and closed sessions; `agent_sandbox.session_created` records `network_mode` and `internet_enabled`.

---

## v0.43.0 — Egress Allowlist Proxy, Context-Leak Prevention, Persistence, Quotas & Costs (Docker only)

> **Runtime scope:** Egress allowlist proxy, persistent workspace snapshots, and container cgroup usage/cost sampling are implemented **for Docker only**. On Kubernetes, `network.mode=internet` and `lifecycle=persistent` are rejected with explicit errors.

### 1. Egress Allowlist Proxy (`GRATIA_ROLE=egress-proxy`)
- Sessions with `network.mode=internet` attach to the `agent_sandbox_web` Docker bridge configured as **`internal: true`** (no direct route to the internet).
- The standalone `egress-proxy` service (`GRATIA_ROLE=egress-proxy`, no Docker socket, no DB access) connects to `agent_sandbox_web` (proxy listener `:3128`), `agent_sandbox_out` (outbound internet), and `app` (authenticated control API `:8091` with `X-Gratia-Operator-Token`).
- Only HTTP/HTTPS (`:80`, `:443`) to domains in `agent_sandbox_settings.egress_allowlist` (exact hosts or leading `*.` subdomain wildcards) are permitted. Default allowlist: `pypi.org`, `files.pythonhosted.org`, `github.com`, `codeload.github.com`, `objects.githubusercontent.com`.
- The proxy performs its own DNS lookup, rejects any host resolving to private/loopback/link-local/CGNAT/metadata IPs via `internal/ssrf`, and pins the validated public IP on dial to mitigate DNS rebinding.
- Every decision is audited (`agent_sandbox.egress_allowed` / `agent_sandbox.egress_denied`, host and port only, no paths/bodies) and counted in `gratiamesh_agent_sandbox_egress_total{decision}`.
- Keep `deploy/compose/agent-sandbox-firewall.sh apply` active on the host as defense-in-depth (allows intra-bridge `:3128` to the proxy, drops all other private ranges and host `INPUT`).

### 2. Context-Leak Closure (Lethal Trifecta)
- Creating, updating, drafting, publishing, or restoring an agent with `network.mode=internet` returns HTTP 400 (`agent_sandbox.private_sources_denied`) if the agent (or any orchestrated `supervisor`/`chain` sub-agent up to depth 4) has any private data path:
  - `sandbox_config.sources` (`my_documents`, `knowledge_ids`, `data_product_ids`)
  - Linked Knowledge/RAG (`knowledge_ids`), Data Products (`data_product_ids`), or Glossary (`glossary_ids`)
  - Direct SQL connections (`context_policy.sql_connections`)
  - Shared agent memories (`agent_memory_members`)
  - Linked `mcp` or `platform` tools (public `web_search` is allowed)
- The same check runs at runtime in `GetOrCreateSession` before starting a container.

### 3. Optional Per-User Persistence (`lifecycle=persistent`, Docker only)
- Migration `00140_agent_sandbox_persistence.sql` adds `gratia.agent_sandbox_snapshots`, referenced in `ListReferencedStorageKeys` and `ListUserStorageKeys`.
- On session close/expiry, `/workspace` (excluding `.cache`, preserving `/workspace/.local`) is archived as `tar.gz` and stored in SeaweedFS under `sandbox-snapshots/<agent_id>/<user_id>/workspace.tar.gz`, bounded by `max_snapshot_bytes` (default 256 MB) and `snapshot_retention_days` (default 30 days).
- **Security rule:** changing an agent's `network.mode` immediately invalidates and deletes all snapshots for that agent; runtime restore also discards any snapshot whose `network_mode` differs from the session's mode.
- Users can clear their own snapshot via `DELETE /api/v1/chat/sessions/{id}/sandbox/persistent`; admins can list/delete via `GET /api/v1/admin/agent-sandboxes` and `DELETE /api/v1/admin/agent-sandboxes/snapshots/{id}`.

### 4. Quotas & FinOps Costs
- Migration `00141_agent_sandbox_usage.sql` records `active_seconds`, `cpu_seconds`, `peak_memory_bytes`, `artifact_bytes`, and `snapshot_bytes` per session.
- Admin settings support `daily_active_minutes` (default 120), `max_persistent_bytes_per_user` (default 512 MB), per-RBAC-role overrides (`role_quotas`), and optional `pricing` (`currency`, `per_hour`, `per_gb_month`).
- Usage and estimated costs appear in `Build → Sandboxes → Entornos de agentes` (by user and by agent) and in `GET /api/v1/metrics/costs` under `sandbox_costs` (separate from LLM costs).
- Low-cardinality Prometheus counters: `gratiamesh_agent_sandbox_egress_total{decision}`, `gratiamesh_agent_sandbox_active_seconds_total`, and `gratiamesh_agent_sandbox_quota_exceeded_total{kind}`.

---

## Phase 3 — gVisor (`runsc`), Custom Image Templates, Scheduled Routines, and Vault Git Proxy (Docker)

### 1. gVisor (`runsc`) OCI Runtime Isolation
- `sandbox-operator` supports `GRATIA_AGENT_SANDBOX_DOCKER_RUNTIME=runsc` (empty = default `runc`) and `GRATIA_AGENT_SANDBOX_RUNTIME_FALLBACK=true|false` (default `true`).
- On container create and via `GET /v1/workspaces/health` (surfaced as `oci_runtime` in `GET /api/v1/admin/agent-sandboxes`), the operator inspects Docker's registered runtimes (`docker info`):
  - If `runsc` is present: containers start with `HostConfig.Runtime = "runsc"` and label `gratiamesh.agent-sandbox.oci-runtime=runsc`.
  - If `runsc` is missing and fallback is `true`: logs a warning, starts with default `runc`, and reports `fallback_active: true`.
  - If `runsc` is missing and fallback is `false`: fails closed with a clear error listing available host runtimes.

#### VPS Host Installation Steps for gVisor (Ubuntu/Debian, Docker only)
Do **not** run on the host without explicit operator approval, because restarting Docker briefly interrupts running containers:
1. Install official gVisor apt repository key and source:
   ```bash
   curl -fsSL https://gvisor.dev/archive.key | sudo gpg --dearmor -o /usr/share/keyrings/gvisor-archive-keyring.gpg
   echo "deb [arch=$(dpkg --print-architecture) signed-by=/usr/share/keyrings/gvisor-archive-keyring.gpg] https://storage.googleapis.com/gvisor/releases release main" | sudo tee /etc/apt/sources.list.d/gvisor.list > /dev/null
   ```
2. Install `runsc`:
   ```bash
   sudo apt-get update && sudo apt-get install -y runsc
   ```
3. Register `runsc` in `/etc/docker/daemon.json` (using `sudo runsc install` or merging `"runtimes": {"runsc": {"path": "/usr/bin/runsc"}}`).
4. Restart Docker daemon (**impact:** brief downtime of all containers on the host while Docker restarts, typically 5–15 seconds):
   ```bash
   sudo systemctl restart docker
   ```
5. Verify on the host:
   ```bash
   docker info --format '{{json .Runtimes}}'
   docker run --rm --runtime=runsc hello-world
   ```
6. Enable in Gratia Compose `.env` (`GRATIA_AGENT_SANDBOX_DOCKER_RUNTIME=runsc`, optionally `GRATIA_AGENT_SANDBOX_RUNTIME_FALLBACK=false` once verified) and recreate `sandbox-operator`.

### 2. Custom Image Templates
- Admins register custom templates in `PUT /api/v1/admin/agent-sandboxes/settings` via:
  - `images`: map of template slug (`^[a-z0-9][a-z0-9_-]{0,31}$`) to validated Docker image reference (e.g. `{"python-ml": "ghcr.io/org/sandbox-ml:1.0"}`).
  - `allowed_templates`: list of enabled slugs (e.g. `["default", "python-ml"]`).
  - `template_descriptions`: optional human-readable descriptions per slug.
- `ResolveImage` resolves custom templates from `images[template]` first (so `GRATIA_AGENT_SANDBOX_IMAGE` only overrides `default`).
- `GET /api/v1/admin/agent-sandboxes` returns `templates` (`name`, `image`, `description`, `allowed`).

### 3. Sandboxes from Scheduled Agent Routines
- Migration `00142_agent_routines.sql` adds `gratia.agent_routines` with presets `15m|1h|6h|24h` and explicit `allow_sandbox_exec` opt-in (requires `sandboxes.agent_enable`).
- Admin API: `GET/POST /api/v1/admin/agent-routines`, `PUT/DELETE /api/v1/admin/agent-routines/{id}`, `POST /api/v1/admin/agent-routines/{id}/run-now`.
- Ticker `jobs.ScheduleAgentRoutinesEvery` (advisory-locked, 60s interval) creates a dedicated `chat_sessions` row and enqueues `AgentRunJob` with `trigger="routine"`.
- Headless safety: `DecisionBlock` commands remain blocked; `DecisionApprove` commands never park indefinitely in HITL (auto-approved only when `allow_sandbox_exec=true` and agent `approval_mode=balanced`); ephemeral sandbox sessions are automatically closed when the routine run finishes.

### 4. Vault Proxy for Private Git Clones (HTTPS)
- Agents with `network.mode="internet"` can configure `sandbox_config.git_vault_bindings` (`host`, `vault_secret_id`, optional `username`, `allowed_prefixes`, `allow_push` default `false`). Changing bindings requires `sandboxes.agent_enable`.
- On session start, `workspace.Manager` resolves each `vault_secret_id` fail-closed via `vaultresolve.OpenRef`, pushes ephemeral in-memory rules to `egress-proxy` (`PUT /v1/vault-sessions/{session_id}`), and injects only an ephemeral per-session proxy token via `GIT_CONFIG_COUNT` (`url.http://sess-<id>:<token>@egress-proxy:3128/vault-git/<host>/.insteadOf=https://<host>/`) + `GIT_TERMINAL_PROMPT=0`.
- **Zero Vault credentials enter the sandbox.** `egress-proxy` restricts `/vault-git/<host>/...` strictly to Git Smart HTTP endpoints (read-only `git-upload-pack` unless `allow_push=true`), enforces allowlist + SSRF IP pinning, blocks cross-host redirects, redacts secrets from errors, and revokes rules immediately on session close (`DELETE /v1/vault-sessions/{session_id}`).
