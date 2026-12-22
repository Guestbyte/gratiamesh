# Sandbox runners

Production MCP sandbox runners for all three supported languages (**Python**, **Node.js**, and **Go**) live embedded in the backend at [`gratia-backend/internal/sandbox/operator/assets/`](../gratia-backend/internal/sandbox/operator/assets/) (`main.py`, `main.js`, `main.go`, and `gratia_client.py`). The sandbox operator injects them into Docker or Kubernetes runners on deploy, and Go/Node.js runner behavior is tested under [`gratia-backend/internal/sandbox/operator/`](../gratia-backend/internal/sandbox/operator/).

## What lives here

- `mcp-runner-py/`: reference Python runner (`main.py`) and Python unit tests (`test_execution_timeout.py`, `test_seed_commands.py`, `test_seed_format.py`) used by the backend test suite to validate the snapshot and command-execution contract.

For architecture, guardrails, and runtime helpers (`call_agent`, `call_tool`, `call_model`), see [`docs/SANDBOX_ADMIN.md`](../docs/SANDBOX_ADMIN.md).
