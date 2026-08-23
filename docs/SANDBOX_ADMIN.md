# MCP Sandbox Admin

Admin UI at `/admin/sandboxes` for MCP runner pods: CRUD sandboxes, edit commands (Python / Node.js / Go), publish snapshots, deploy to Kubernetes, and create linked MCP tools.

## Concepts

| Entity | Table | Role |
|--------|-------|------|
| **Sandbox** | `sandboxes` | Logical MCP runner; `runtime_language` selects image/command dialect; links to `mcp_servers`. |
| **Command** | `sandbox_commands` | Language-specific `execute` / `Execute` source + JSON Schema; included in publish snapshot. |
| **Tool** | `tools` (`tool_type=mcp`) | Agent-facing catalog entry; linked by `mcp_server_name` + `mcp_tool_name` in `config`. |

## Runtime languages

| `runtime_language` | Default image | Entrypoint | Command contract |
|--------------------|---------------|------------|------------------|
| `python` (default) | `python:3.12-alpine` | `main.py` | `def execute(input: dict) -> dict` |
| `nodejs` | `node:22-alpine` | `main.js` | `function execute(input) { ... }` |
| `go` | `golang:1.25-alpine` | `main.go` | `func Execute(input map[string]interface{}) (interface{}, error)` |

Override image via `sandboxes.config.image`. Changing language requires **redeploy** so the operator remounts the matching runner.

Publishing a sandbox builds a snapshot consumed by the MCP pod. Creating a tool via the wizard does **not** auto-create commands — define commands first, then publish, then register the tool.

## `sandboxes.config` JSON

Stored in `sandboxes.config` (JSONB). Operator and UI use these keys:

| Key | Type | Description |
|-----|------|-------------|
| `replicas` | int | Desired pod count (default `1`). |
| `k8s_name` | string | Kubernetes Deployment name prefix (auto-generated if omitted). |
| `resources` | object | Pod limits/requests: `cpu`, `memory` (e.g. `"500m"`, `"512Mi"`). |
| `image` | string | Optional custom MCP runner image override. |
| `env` | object | Extra env vars for the MCP pod. |

Example:

```json
{
  "replicas": 1,
  "k8s_name": "mcp-demo",
  "resources": {
    "cpu": "500m",
    "memory": "512Mi"
  }
}
```

`internal_base_url` and `mcp_server_id` are managed by the backend/seed — not editable in the admin form.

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

## UI features

- **Monaco editor** (CDN) for command source, input schema, test args, and tool JSON fields.
- **Filters**: sandbox list (name, status, published); tool invocations (time, agent, tool, MCP server, latency, status).
- **Deploy modal**: replica count and resource hints; status `draft` → `deploying` → `running` / `failed`.
- **Load %**: CPU/RAM vs pod limits when runtime metrics are available.

## API (operator)

| Method | Path | Notes |
|--------|------|-------|
| GET/POST | `/api/v1/sandboxes` | List / create |
| GET/PUT/DELETE | `/api/v1/sandboxes/{id}` | CRUD |
| POST | `/api/v1/sandboxes/{id}/deploy` | Start K8s deploy |
| POST | `/api/v1/sandboxes/{id}/publish` | Publish command snapshot |
| GET/POST | `/api/v1/sandboxes/{id}/commands` | List / create commands |
| PUT/DELETE | `/api/v1/sandboxes/{id}/commands/{cmdId}` | Update (with tool sync) / delete |
| POST | `/api/v1/sandboxes/{id}/commands/{cmdId}/test` | Invoke via MCP |
| GET | `/api/v1/sandboxes/{id}/runtime` | Pod status + load |
| GET | `/api/v1/sandboxes/{id}/logs` | Pod logs |

## Local dev

```bash
cd deploy/k3s-dev && make dev
# UI: https://gratiamesh.local/admin/sandboxes
make seed   # optional demo sandboxes/tools
```

E2E: `make test-e2e-targeted E2E_ARGS='e2e/sandboxes.spec.ts'`

## Prod-like smoke (k8s, no Air)

```bash
cd deploy/k3s-dev
make mkcert-generate && make hosts-add
make prod
cd ../..
make seed GRATIA_URL=https://gratiamesh.prod.local
./scripts/smoke-prod-local.sh
```

Requires `api.sandboxOperator.enabled: true` in `values-prod.yaml` (Deploy / logs / runtime-stats). NetworkPolicy must allow kube-apiserver via `ipBlock` (node IP, not a pod).

See [`docs/PROD_LOCAL_SMOKE.md`](PROD_LOCAL_SMOKE.md).

`make docker-run-prod` is deprecated — do not use Docker-only API for prod smoke.
