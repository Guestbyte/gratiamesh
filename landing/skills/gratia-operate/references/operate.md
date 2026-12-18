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
