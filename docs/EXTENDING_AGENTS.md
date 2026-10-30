# Extending agents and the API

Short map for contributors. Full handler conventions: [`CONTRIBUTING.md`](CONTRIBUTING.md).

---

## Request flow (agent chat)

1. HTTP → Chi router (`internal/server/routes_*.go`)
2. Handler (`internal/handlers/chat_agent_proxy.go`, agent run handlers)
3. Agent runtime (`internal/agentrun/`) → **eino** graph (`internal/agents/`)
4. LLM calls → **Bifrost** (`internal/llmgateway/`)
5. Retrieval → `internal/retrieval` → `internal/repository/vectorrepo` (pgx, not sqlc)

Streaming uses SSE; tool calling and usage parsing live in the chat proxy layer.

---

## Boundaries (do not break)

- Packages under `internal/agents/*` **must not** import `pgx`, sqlc `internal/db`, or `internal/repository` directly.
- Exception: `internal/agents/memory` talks to Postgres for message store.
- Vector SQL (`<=>`, RRF CTEs) stays in `vectorrepo`, not in `queries/*.sql`.

Run: `go test ./internal/agents/ -run TestBoundaryAgentsNoPersistence`

---

## Extension points

| Goal | Where |
|------|--------|
| Custom tool | `internal/tools/`, register in DB + agent config |
| MCP tool | Sandboxes / external MCP URLs — [`SANDBOX_ADMIN.md`](SANDBOX_ADMIN.md) |
| Retriever behavior | `internal/retrieval` implementing `retrieval.Retriever` |
| New REST endpoint | Handler + `routes_*.go` + OpenAPI via `internal/docs` |
| Platform assistant ops | `internal/tools/platform/` (`tool_type=platform`) |

---

## OpenAI-compatible surface

- Preferred: `POST /v1/responses`
- Legacy: `POST /v1/chat/completions` (multimodal, tools, SSE)

Models and keys are managed in Bifrost via Console or `/v1/providers`.

---

## Further reading

- Sequences: [`FLOWS.md`](FLOWS.md)
- C4: [`C4.md`](C4.md)
- Platform copilot tools: [`PLATFORM_ASSISTANT.md`](PLATFORM_ASSISTANT.md)
