# CLI path

Use this file only when `gratiamesh` is on `PATH`. Always pass `--server "$BASE"`. Add `--insecure` only for lab TLS. Prefer `-o json` when parsing.

The CLI default server is `http://localhost:8080`. Override it every time.

## Session

```bash
# API key
gratiamesh auth whoami --server "$BASE" --api-key "$GRATIA_API_KEY" -o json

# Password (stores token in ~/.config/gratiamesh/config.yaml)
gratiamesh auth login --email "$EMAIL" --password "$PASSWORD" --server "$BASE"
gratiamesh auth whoami --server "$BASE" -o json
gratiamesh health --deep --server "$BASE"
# If CLI health prints DEGRADED, trust: curl -fsS "$BASE/health"
```

After ~15 minutes: `gratiamesh auth refresh --server "$BASE"`.

## Read

```bash
gratiamesh get agents|llms|knowledge|datasources|tools|mcp|sandboxes|users|jobs --server "$BASE" -o json
gratiamesh get agents NAME --server "$BASE" -o json
gratiamesh get jobs --status failed --server "$BASE" -o json
gratiamesh metrics overview --server "$BASE" -o json
gratiamesh knowledge documents NAME --server "$BASE"
gratiamesh eval suites list --server "$BASE" -o json
```

## Write (confirm first)

```bash
gratiamesh create knowledge --name manuals --server "$BASE"
gratiamesh apply -f manifest.json --server "$BASE"
gratiamesh knowledge upload --server "$BASE" …
gratiamesh knowledge reindex NAME --wait --server "$BASE"
gratiamesh jobs retry ID --server "$BASE"
gratiamesh delete tools NAME --yes --server "$BASE"   # only after the user confirmed
```

Vault create/rotate: exactly one of `--value-file`, `--value-env`, or `--prompt`. There is no `--value` argv flag. Never echo the secret.

## Escape hatch

```bash
gratiamesh api GET /api/v1/agents --server "$BASE"
gratiamesh api POST /api/v1/knowledge/ID/search -d '{"query":"foo","limit":5}' --server "$BASE"
```

Use `api` when a shortcut does not exist (channel CRUD, data-product records, Bifrost providers).

## Chat smoke

```bash
gratiamesh chat --model AGENT_OR_LLM --message "ping" --server "$BASE"
```
