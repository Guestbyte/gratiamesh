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
gratiamesh get agents|llms|knowledge|tools|mcp|sandboxes|users|jobs
gratiamesh get agents poc-echo
gratiamesh get jobs --status failed --watch --interval 5s
gratiamesh health --deep --watch
```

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

## Sandboxes / knowledge / jobs

```bash
gratiamesh sandbox list|publish|deploy|stop|restart|logs|commands|test …
gratiamesh knowledge upload|reindex|--wait|documents|index-runs …
gratiamesh jobs failed|retry|cancel|bulk-retry --ids 1,2
```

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
