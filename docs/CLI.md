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
gratiamesh auth regenerate-api-key   # guarda sl_* en el perfil
gratiamesh auth logout
```

Perfil YAML: `~/.config/gratiamesh/config.yaml`. Flags: `--server`, `--profile`, `--api-key`, `--insecure`, `-o table|json`.

## Alta prioridad (listados + sandboxes)

```bash
gratiamesh get agents
gratiamesh get llms
gratiamesh get knowledge
gratiamesh get tools
gratiamesh get mcp
gratiamesh get sandboxes
gratiamesh get users
gratiamesh get jobs --status failed --limit 20

# resolución por name o UUID (también prefijo 8 chars)
gratiamesh get agents poc-echo
gratiamesh get sandboxes poc-python

gratiamesh sandbox list
gratiamesh sandbox publish poc-python
gratiamesh sandbox deploy poc-python
gratiamesh sandbox stop poc-python
gratiamesh sandbox restart poc-python
gratiamesh sandbox logs poc-python --tail 100
gratiamesh sandbox commands poc-python
gratiamesh sandbox test poc-python add --args '{"a":2,"b":3}'
```

## Media prioridad (knowledge + jobs)

```bash
gratiamesh knowledge list
gratiamesh knowledge upload ./doc.pdf --name my-kb
gratiamesh knowledge upload ./extra.txt --knowledge my-kb
gratiamesh knowledge documents my-kb
gratiamesh knowledge reindex my-kb --wait --timeout 15m
gratiamesh knowledge index-runs my-kb

gratiamesh jobs failed
gratiamesh jobs retry 42
gratiamesh jobs cancel 43
gratiamesh jobs bulk-retry --ids 42,45,46
```

No hay API DLQ separada: jobs fallidos = `background_jobs` con `status=failed`.

## Escape hatch

```bash
gratiamesh api GET /api/v1/agents
gratiamesh api POST /api/v1/knowledge/ID/search -d '{"query":"foo","limit":5}'
```

## Health / version

```bash
gratiamesh health --server https://gratiamesh.local --insecure
gratiamesh version
```

## Para agentes Cursor

1. Preferir el binario: `bin/gratiamesh` o `gratiamesh` en PATH tras `make install-cli`.
2. Dev TLS: siempre `--insecure` contra `https://gratiamesh.local` / `.prod.local`.
3. Operaciones de sandbox/knowledge/jobs requieren rol **admin** (o API key de admin).
4. Si no hay atajo, usar `gratiamesh api`.
5. No inventar endpoints: OpenAPI en `/openapi.json` o `docs/CLI.md` / `AGENTS.md` §13.
