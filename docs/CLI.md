# GratiaMesh CLI

Cliente HTTP estilo kubectl para operar GratiaMesh vía API REST. Código en `gratiamesh-cli/` (módulo Go aparte; **no** importa `gratia-backend`).

Guía de agentes / Cursor: skill [`.cursor/skills/gratiamesh-cli/SKILL.md`](../.cursor/skills/gratiamesh-cli/SKILL.md).

## Install

```bash
make build-cli      # → bin/gratiamesh-cli (+ symlink bin/gratiamesh)
make install-cli    # → ~/.local/bin/gratiamesh (sin sudo)
# opcional sistema:
make install-cli CLI_INSTALL_DIR=/usr/local/bin
make test-cli
```

Asegura `~/.local/bin` en `PATH`. Para mkcert local usa `--insecure`.

## Auth

```bash
gratiamesh auth login --email root --password root \
  --server https://gratiamesh.local --insecure

gratiamesh auth whoami
gratiamesh auth refresh              # rota access + refresh JWT
gratiamesh auth regenerate-api-key   # guarda sl_* en el perfil
gratiamesh auth logout
```

Perfil YAML: `~/.config/gratiamesh/config.yaml` (`token`, `refresh_token`, `api_key`).  
Flags: `--server`, `--profile`, `--api-key`, `--insecure`, `-o table|json`.

Access JWT TTL ≈ 15m; `auth refresh` usa `POST /api/v1/auth/refresh`.

## List / watch

```bash
gratiamesh get agents|agent-channels|llms|llm-providers|knowledge|tools|mcp|sandboxes|users|jobs
gratiamesh get llm-providers openrouter
gratiamesh llm catalog --provider openrouter --q deepseek
gratiamesh llm sync-status
gratiamesh llm reconcile --yes
gratiamesh llm providers list|get|create|update|delete …
gratiamesh get agents poc-echo
gratiamesh get agent-channels poc-echo
gratiamesh get jobs --status failed --watch --interval 5s
gratiamesh health --deep --watch
```

`get agent-channels <agent>` lista canales API/`web_embed` del agente (sin secretos). CRUD/rotate: `gratiamesh api`.

## CRUD + apply

```bash
gratiamesh create knowledge --name manuals
gratiamesh create agents -f agent.json
gratiamesh update llms my-llm -d '{"name":"my-llm","enabled":true,...}'
gratiamesh delete tools old-tool --yes

gratiamesh apply -f manifest.json
```

Manifest `gratia/v1` (objeto o array):

```json
{
  "apiVersion": "gratia/v1",
  "kind": "Knowledge",
  "metadata": { "name": "manuals" },
  "spec": { "description": "…", "source_type": "files" }
}
```

Kinds: `Agent`, `LLM`, `Knowledge`, `Tool`, `MCPServer`, `Sandbox`, `User`.  
Si el name existe → PUT; si no → POST.

## Sandboxes / knowledge / jobs / eval

```bash
gratiamesh sandbox list|publish|deploy|stop|restart|logs|commands|test …
gratiamesh knowledge upload|reindex|--wait|documents|index-runs …
gratiamesh jobs failed|retry|cancel|bulk-retry --ids 1,2

gratiamesh eval datasets list|get|template [--format csv|jsonl]
gratiamesh eval datasets export DATASET VERSION [--format csv|jsonl]
gratiamesh eval suites list|get|run NAME [--wait] [--timeout 30m]
gratiamesh eval suites schedule NAME --enable|--disable [--cron 7d]
gratiamesh eval runs list [--suite NAME] [--status running]
gratiamesh eval runs get|progress|results|report|wait|cancel ID
# report writes PDF: --out path.pdf (default eval-run-<id>.pdf)
gratiamesh eval prompt-improve start SUITE [--cycles 3] [--researcher-llm UUID] [--wait]
gratiamesh eval prompt-improve list|get|cancel|accept ID
# accept: [--prompt TEXT] [--cycle N] [--force]  # --force overrides eval hard gate (audited)

# Hard gate (Manage → Settings → eval_hard_gate_enabled):
# - Blocks agent Update (409 code=eval_hard_gate) when linked suite soft-gate fails
# - Blocks prompt-improve accept unless --force / body.force=true
gratiamesh api GET /api/v1/app-settings   # inspect eval_hard_gate_enabled
gratiamesh api PUT /api/v1/app-settings -d '{"eval_hard_gate_enabled":true}'
# accept: applies best_prompt to agent (or --prompt / --cycle N)
```

## Config export / import

Admin-only config bundles (`POST /api/v1/admin/config-exports` / `config-imports`).

```bash
# Scope from file, or --include agents,llms,…
gratiamesh config export --scope-file scope.json --out ./bundle.tar.gz
gratiamesh config export --include agents,tools --secrets encrypted_payload \
  --passphrase '…' --out ./bundle.tar.gz.enc

# Dry-run (default) prints create/update/skip counts; --apply writes changes
gratiamesh config import --in ./bundle.tar.gz
gratiamesh config import --in ./bundle.tar.gz.enc --passphrase '…' --apply \
  --replacements-file remap.json
```

Flags of note: export `--wait` (default true), `--timeout` (5m), optional `--mirror-datasource` / `--mirror-prefix`; import `--dry-run` vs `--apply`.

## Metrics / chat

```bash
gratiamesh metrics              # overview
gratiamesh metrics chat
gratiamesh metrics footer
gratiamesh metrics prometheus   # GET /metrics (admin)

gratiamesh chat --model poc-echo --message "4+8"
gratiamesh chat --model gpt-4o-mini -m "hola" --stream
```

## Escape hatch

```bash
gratiamesh api GET /api/v1/agents
gratiamesh api POST /api/v1/knowledge/ID/search -d '{"query":"foo","limit":5}'
```

## Para agentes Cursor

1. Binario: `bin/gratiamesh` o `gratiamesh` tras `make install-cli`.
2. Dev TLS: `--insecure` contra `https://gratiamesh.local` / `.prod.local`.
3. Admin para sandbox/knowledge/jobs/CRUD.
4. Job IDs numéricos; UUID/name para el resto.
5. Preferir `-o json` al encadenar.
6. Fuera de atajos: `gratiamesh api` (providers/keys, backup, etc.).
