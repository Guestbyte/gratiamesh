# Operate

Use after connect + `/auth/me`. CLI or REST, same jobs.

## Permission gate

| Caller | Allowed |
|--------|---------|
| Has `ui.admin_access` | Console-equivalent ops the permission list allows |
| `operator` / chat-only | `/v1/responses` and own history. No admin CRUD |
| Missing a `*.read` | That list returns 403 — do not retry with another identity |

Writes need the matching `*.create` / `*.update` / `*.delete` / `jobs.manage` / `eval.manage`. The API is the authority.

## Playbooks

**Health / incident**

1. `/health`, `/api/v1/ready`, `/api/v1/version`
2. Failed jobs (`status=failed`)
3. Metrics overview if `metrics.view`

**Knowledge**

1. List collections, get one, list documents
2. Upload or reindex only after confirm
3. Search to verify retrieval

**Agents**

1. List / get (prompt, LLM, knowledge, tools)
2. Create/update from user-supplied JSON
3. Optional smoke: one `/v1/responses` turn

**Glossary**

1. List/get terms (`status=all` includes drafts)
2. Create, update, publish or delete only after confirm; a metric data product needs a glossary link to certify in production

**Data products (custom, multi-KB)**

1. Create a draft DP with its `attribute_schema` (schema-first), or start from discovery
2. Link each KB with its own `extract_config`: `target_fields` it owns (keep them disjoint across KBs), file filters, `mode` (`enrich_only` never creates rows), `key_normalize`
3. Preview with `materialize --dry-run`; then materialize. Rows merge on the normalized natural key; conflicts are last-write-wins
4. Certify separately; the physical records table is created at certification

**Data-level RBAC V2**

Row rules (RLS) and column PII rules (`mask|redact|block`) on data products, plus per-document ACL on knowledge. Read before changing; writes need confirm. Results a caller sees depend on their identity — do not treat a filtered result as the full dataset.

**Platform assistant**

`gratia-assistant` (`agent:gratia-assistant`) is the in-product admin copilot with the `gm_*` platform tools (glossary CRUD, data products, PII/RLS). This skill drives the instance from outside; do not confuse the two.

**Jobs**

1. List failed
2. Retry or cancel by numeric id after confirm
3. Re-list to verify

**Users / RBAC**

Only with `users.read` / `users.manage`. Creating a user may return an API key once — show it to the user, do not store it in skill files or git.

**Eval**

List datasets/suites/runs with `eval.read`. Start/cancel/schedule needs `eval.manage` and confirm.

**Vault**

List/get metadata only. Never ask the API to print secret values into the chat. Create/rotate from a file or env the user already has.

## Reporting

Return: instance version, identity, transport (cli|rest), what changed, and any 403. Keep secrets out of the summary.
