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

## Glossary, data products and data-level RBAC

```bash
# Glossary (full CRUD + publish)
gratiamesh get glossary [TERM|ID] --server "$BASE" -o json
gratiamesh create glossary -d '{"term":"Annual Premium","definition":"…"}' --server "$BASE"
gratiamesh update glossary TERM|ID -d '{"definition":"…"}' --server "$BASE"   # PATCH
gratiamesh glossary publish TERM|ID --server "$BASE"
gratiamesh delete glossary TERM|ID --yes --server "$BASE"

# Custom schema-first data products and KB links
gratiamesh get data-products [ID] --server "$BASE" -o json
gratiamesh data-products create -f dp.json --server "$BASE"          # draft; attribute_schema declared up front
gratiamesh data-products links DP --server "$BASE" -o json
gratiamesh data-products link DP --knowledge KB_UUID --extract-config '{"mode":"enrich_only"}' --mat-on --server "$BASE"
gratiamesh data-products unlink DP --knowledge KB_UUID --server "$BASE"
gratiamesh data-products materialize DP --dry-run --server "$BASE"   # preview, writes nothing
gratiamesh data-products materialize DP [--knowledge KB_UUID] --server "$BASE"
gratiamesh data-products certify DP --server "$BASE"
# Hybrid Knowledge search (production/published DPs): use gratiamesh api with POST /api/v1/data-products/{id}/search

# Data-level RBAC V2
gratiamesh acl rls get|set DP --server "$BASE"                       # row-level rules
gratiamesh data-products pii list DP --server "$BASE"
gratiamesh data-products pii set DP COLUMN --handling mask|redact|block --server "$BASE"
gratiamesh acl get|set … --server "$BASE"                           # resource ACL (agent, knowledge, data_product)
```

`extract_config` keys: `target_fields`, `file_globs`, `filename_regex`, `extract_mode` (`auto|tabular_strict|llm_structured`), `match_hint`, `mode` (`upsert|enrich_only`), `key_normalize` (`none|trim_upper|trim_lower`; empty = `trim_upper` when the DP has more than one linked KB, else `none`). `{}` keeps legacy single-KB behavior. `link --force` overrides the `key_normalize` conflict check.

## Escape hatch

```bash
gratiamesh api GET /api/v1/agents --server "$BASE"
gratiamesh api POST /api/v1/knowledge/ID/search -d '{"query":"foo","limit":5}' --server "$BASE"
```

Use `api` when a shortcut does not exist (channel CRUD, data-product records, knowledge document ACL, Bifrost providers).

## Chat smoke

```bash
gratiamesh chat --model AGENT_OR_LLM --message "ping" --server "$BASE"
```

## SQL Connections & SQL Data Products

```bash
# Connections: probe, sql_access, discover candidate sql_query Data Products
gratiamesh connections probe NAME|ID --server "$BASE"
gratiamesh connections sql-access get NAME|ID --server "$BASE" -o json
gratiamesh connections sql-access set NAME|ID -d '{"enabled":true,"allowed_schemas":["meridian"],"max_rows":100}' --server "$BASE"
gratiamesh connections discover-dp NAME|ID --schemas meridian --include-views --dry-run --server "$BASE" -o json
gratiamesh connections discover-dp NAME|ID --schemas meridian --include-views --server "$BASE" -o json

# Preview a sql_query Data Product (read-only, applies caller PII/RLS)
gratiamesh data-products test-query DP [--sql "SELECT ... LIMIT 5"] --server "$BASE" -o json

# Mode B: direct SQL connection bindings on an agent (context_policy.sql_connections)
gratiamesh agents sql-connections list AGENT --server "$BASE" -o json
gratiamesh agents sql-connections set AGENT --datasource NAME|ID --schemas meridian [--tables meridian.claims] [--max-rows 100] [--timeout-ms 5000] [--rate-per-min 20] --server "$BASE"
gratiamesh agents sql-connections remove AGENT --datasource NAME|ID --server "$BASE"
```

## Model Pools (Phase 1)

```bash
gratiamesh llm pool health POOL_ID --server "$BASE" -o json
gratiamesh llm pool simulate POOL_ID --fail MEMBER_LLM_ID --cap tools --server "$BASE" -o json
gratiamesh llm pool pin POOL_ID --member MEMBER_LLM_ID --effort high --server "$BASE"
gratiamesh llm pool pin POOL_ID --clear --server "$BASE"
```
