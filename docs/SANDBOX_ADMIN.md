# MCP Sandbox Admin

Admin UI at `/admin/sandboxes` for MCP runner pods: CRUD sandboxes, edit Python commands, publish snapshots, deploy to Kubernetes, and create linked MCP tools.

## Concepts

| Entity | Table | Role |
|--------|-------|------|
| **Sandbox** | `sandboxes` | Logical MCP runner; links to `mcp_servers` row (internal URL, K8s name). |
| **Command** | `sandbox_commands` | Python `execute(input)` source + JSON Schema; included in publish snapshot. |
| **Tool** | `tools` (`tool_type=mcp`) | Agent-facing catalog entry; linked by `mcp_server_name` + `mcp_tool_name` in `config`. |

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

## Prod-like smoke (no Air)

Requires Postgres reachable from the host:

```bash
make port-forward-postgres   # k3s-dev (127.0.0.1:5432)
make docker-run-prod         # gratiamesh-api:latest on :8081 (host network on Linux)
GRATIA_URL=http://localhost:8081 make seed
curl -sf http://localhost:8081/health | jq .
```

On Linux, `docker-run-prod` uses `--network host` so the container can reach `kubectl port-forward` on `127.0.0.1`. Bifrost/storage stay degraded unless you port-forward those services too.

K8s deploy/publish from `docker-run-prod` alone requires in-cluster operator credentials; use k3s-dev for full operator flows.
