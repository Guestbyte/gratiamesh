# GratiaMesh CLI

kubectl-style HTTP client to operate GratiaMesh via REST API. Code lives in `gratiamesh-cli/` (separate Go module; **does not** import `gratia-backend`).

Contributor Cursor guide: `.cursor/skills/gratiamesh-cli/SKILL.md`.  
Operator skill (running instance, no repo): [`OPERATOR_SKILL.md`](OPERATOR_SKILL.md) · `GET /skills/gratia-operate/SKILL.md`.

## Install

```bash
make build-cli      # → bin/gratiamesh-cli (+ symlink bin/gratiamesh)
make install-cli    # → ~/.local/bin/gratiamesh (no sudo)
# optional system-wide:
make install-cli CLI_INSTALL_DIR=/usr/local/bin
make test-cli
```

Ensure `~/.local/bin` is on `PATH`. For local mkcert use `--insecure`.

## Auth

```bash
gratiamesh auth login --email root --password root \
  --server https://gratiamesh.local --insecure

gratiamesh auth whoami
gratiamesh auth refresh              # rotate access + refresh JWT
gratiamesh auth regenerate-api-key   # stores sl_* in profile
gratiamesh auth logout
```

YAML profile: `~/.config/gratiamesh/config.yaml` (`token`, `refresh_token`, `api_key`).  
Flags: `--server`, `--profile`, `--api-key`, `--insecure`, `-o table|json`.

Access JWT TTL ≈ 15m; `auth refresh` uses `POST /api/v1/auth/refresh`.

## List / watch

```bash
gratiamesh get agents|agent-channels|llms|llm-providers|knowledge|data-products|datasources|connections|data-retrievers|sql-ingest|tools|mcp|sandboxes|users|jobs
gratiamesh get llm-providers openrouter
gratiamesh llm catalog --provider openrouter --q deepseek
gratiamesh llm sync-status
gratiamesh llm reconcile --yes
gratiamesh llm test setup-gpt-4o          # POST /api/v1/llm/test-connection
gratiamesh llm providers list|get|create|update|delete …

# Azure OpenAI / Foundry (Bifrost): provider credential + LLM row
gratiamesh llm providers create -d '{
  "name":"azure","kind":"azure","upstream":"bifrost","api_key":"…",
  "config":{"base_url":"https://YOUR.openai.azure.com",
            "azure_deployments":{"gpt-4o":"gpt-4o"}}
}'
gratiamesh create llms -d '{
  "name":"foundry-gpt4o","provider":"azure","model_name":"gpt-4o",
  "base_url":"https://YOUR.openai.azure.com","enabled":true,
  "extra":{"azure_deployments":{"gpt-4o":"gpt-4o"},"gm":{"type":"llm"}}
}'
gratiamesh llm test foundry-gpt4o
gratiamesh chat --model foundry-gpt4o -m "ping"
gratiamesh get agents poc-echo
gratiamesh get agent-channels poc-echo
gratiamesh get jobs --status failed --watch --interval 5s
gratiamesh health --deep --watch
```

`get agent-channels <agent>` lists API/`web_embed` channels for the agent (no secrets). CRUD/rotate: `gratiamesh api`.

### Glossary, data products and data-level RBAC

```bash
gratiamesh get glossary [TERM|ID]                 # status=all by default
gratiamesh create glossary -d '{"term":"…","definition":"…"}'
gratiamesh update glossary TERM|ID -d '{"definition":"…"}'   # PATCH
gratiamesh glossary publish TERM|ID
gratiamesh delete glossary TERM|ID --yes

gratiamesh data-products create -f dp.json        # custom schema-first DP (draft); or -d JSON
gratiamesh data-products links DP
gratiamesh data-products link DP --knowledge KB_UUID [--extract-config JSON|@file] [--mat-on] [--force]
gratiamesh data-products unlink DP --knowledge KB_UUID
gratiamesh data-products materialize DP [--knowledge KB_UUID] [--dry-run]
gratiamesh data-products records …               # list/get/upsert/patch/delete records
gratiamesh data-products metric-contract DP …
gratiamesh data-products certify DP

gratiamesh acl rls get|set DP                    # row-level security rules
gratiamesh data-products pii list DP
gratiamesh data-products pii set DP COLUMN --handling allow|mask|redact|block [--unmask-groups a,b]
gratiamesh acl get|set|effective-access …        # resource ACL
```

`extract_config` keys: `target_fields`, `file_globs`, `filename_regex`, `extract_mode` (`auto|tabular_strict|llm_structured`), `match_hint`, `mode` (`upsert|enrich_only`), `key_normalize` (`none|trim_upper|trim_lower`).

Data product **records** over raw REST: use `gratiamesh api` — e.g. `GET /api/v1/data-products/{id}/records`, `POST …/records`, `POST …/search` (hybrid Knowledge search), `PUT /api/v1/knowledge/catalog/products/{id}/attribute-schema`, `POST …/materialize`. External reads require a `production` or `published` Data Product.

## CRUD + apply

```bash
gratiamesh create knowledge --name manuals
gratiamesh create agents -f agent.json
gratiamesh update llms my-llm -d '{"name":"my-llm","enabled":true,...}'
gratiamesh delete tools old-tool --yes

gratiamesh apply -f manifest.json
```

Manifest `gratia/v1` (object or array):

```json
{
  "apiVersion": "gratia/v1",
  "kind": "Knowledge",
  "metadata": { "name": "manuals" },
  "spec": { "description": "…", "source_type": "files" }
}
```

Kinds: `Agent`, `LLM`, `Knowledge`, `Tool`, `MCPServer`, `Sandbox`, `User`.  
If name exists → PUT; otherwise → POST.

## Vault

Store credentials without printing values. Create/rotate take **exactly one** of `--value-file PATH` (or `-` non-TTY stdin), `--value-env VAR`, or `--prompt`. There is **no** `--value` argv flag.

```bash
gratiamesh vault list
gratiamesh vault get NAME|ID
gratiamesh vault create --name stripe/prod --type bearer --value-file ./secret.txt
gratiamesh vault rotate NAME --value-env STRIPE_TOKEN
gratiamesh vault bind NAME --consumer-kind sandbox --consumer-id UUID --purpose http_outbound \
  --alias stripe --origin https://api.stripe.com:443 --method POST --path-prefix /v1/
gratiamesh vault unbind BINDING_ID
gratiamesh vault disable|enable NAME
gratiamesh vault delete NAME --yes   # must be disabled and unbound
```

## Sandboxes / knowledge / jobs / eval

```bash
gratiamesh sandbox list|publish|deploy|stop|restart|logs|commands|test …
gratiamesh sandbox runtime get|set|test …   # helpers allowlist + admin invoke test
gratiamesh knowledge upload|reindex|--wait|documents|index-runs|sync|create-sftp|test-sftp|di-run|rediscover-schema …
gratiamesh get data-products [--status in_review|production|rejected]
gratiamesh get data-products UUID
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
# Judges: exact_match, contains, not_contains (config.text), similarity,
#   tool_called (config.tool), tool_not_called (config.tool), llm_adherence, llm_relevance, llm_custom.
# Evidence: agent eval results store redacted response.evidence (tools, citations, knowledge_hits, quote_claims).
# Comparison: eval_runs.comparison lists newly_failed and newly_passed cases (max 50 + total);
#   prompt-improve automatically rejects any candidate with newly_failed > 0.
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

## For Cursor agents

1. Binary: `bin/gratiamesh` or `gratiamesh` after `make install-cli`.
2. Dev TLS: `--insecure` against `https://gratiamesh.local` / `.prod.local`.
3. Admin for sandbox/knowledge/jobs/CRUD.
4. Job IDs are numeric; UUID/name for everything else.
5. Prefer `-o json` when chaining.
6. Beyond shortcuts: `gratiamesh api` (providers/keys, backup, etc.).

## Connections & SQL Data Products

```bash
# Probe a Connection
gratiamesh connections probe meridian-sql --server "$BASE"

# Read or configure config.sql_access on a Postgres Connection
gratiamesh connections sql-access get meridian-sql --server "$BASE" -o json
gratiamesh connections sql-access set meridian-sql -d '{"enabled":true,"allowed_schemas":["meridian"],"max_rows":100,"statement_timeout_ms":5000}' --server "$BASE"

# Discover tables/views and create candidate sql_query Data Products (in_review)
gratiamesh connections discover-dp meridian-sql --schemas meridian --include-views --dry-run --server "$BASE" -o json
gratiamesh connections discover-dp meridian-sql --schemas meridian --include-views --server "$BASE" -o json

# Test a read-only preview query on a sql_query Data Product (applies caller PII/RLS)
gratiamesh data-products test-query meridian_sql_meridian_claims --sql "SELECT claim_id, status FROM meridian.claims LIMIT 5" --server "$BASE" -o json

# Manage Mode B direct SQL Connection bindings on an agent
gratiamesh agents sql-connections list support-hub --server "$BASE" -o json
gratiamesh agents sql-connections set support-hub --datasource meridian-sql --schemas meridian --max-rows 100 --timeout-ms 5000 --rate-per-min 20 --server "$BASE"
gratiamesh agents sql-connections remove support-hub --datasource meridian-sql --server "$BASE"
```
