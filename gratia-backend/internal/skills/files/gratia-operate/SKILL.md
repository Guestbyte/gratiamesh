---
name: gratia-operate
description: >-
  Connect an external agent to a running GratiaMesh instance and operate it
  (health, agents, knowledge, glossary, data products, data-level RBAC, jobs, users, eval). Use when the user wants to
  administer or inspect a deployed Gratia environment. Prefer the gratiamesh
  CLI when it is on PATH; otherwise use REST. Do not use this skill to change
  the GratiaMesh source tree.
license: Apache-2.0
compatibility: Requires network access to the target GratiaMesh URL. Optional gratiamesh CLI.
metadata:
  author: gratiamesh
  version: "0.31.0"
---

# Operate a GratiaMesh instance

This skill is for an **external** agent (Cursor, Claude Code, or similar) talking to a **running** instance. It is not a contributor guide and not the in-product `gratia-assistant`.

## When to use

- Connect to a Gratia URL, check health, list or change instance resources.
- Admin, builder, analyst, or end-user credentials — stay inside that caller's permissions.

## When not to use

- Editing `gratia-backend/`, Astro, migrations, or `make` targets in the GratiaMesh repo.
- Invoking the CLI from inside a Gratia agent runtime.

## Load order

1. Read [references/connect.md](references/connect.md) and complete the handshake.
2. If `command -v gratiamesh` succeeds, follow [references/cli.md](references/cli.md).
3. If the CLI is missing, follow [references/rest.md](references/rest.md). Do not install the CLI unless the user asks.
4. For resource playbooks, read [references/operate.md](references/operate.md).

Fetch those files from the **same origin** as this `SKILL.md` (the instance `/skills/gratia-operate/…`, or the matching folder on the public site). Prefer the instance copy: it matches `/api/v1/version`.

## Hard rules

- Ask for the base URL if the user did not give one. Never assume `https://gratiamesh.local`.
- Prefer a user API key `sl_*` over a password. Never print keys, JWTs, vault values, or datasource secrets.
- Call `GET /api/v1/auth/me` before writes. If `ui.admin_access` is absent, only chat / own-history flows.
- Probe the CLI once per session. CLI present → CLI. CLI absent → REST (`curl` + `/openapi.json`). Same outcome either way.
- Confirm destructive or mutating actions with the user before running them. Do not pass `--yes` unless the user already confirmed.
- Pin docs to the instance: `GET /api/v1/version` and `GET /openapi.json`. Do not follow `main` on GitHub for API shape.
- `--insecure` / `curl -k` only when the user says the host uses a lab or mkcert certificate.
- Job IDs are numeric. Other resources resolve by UUID, 8-char prefix, or exact name.

## Handshake (always)

```bash
BASE="${GRATIA_URL:?set GRATIA_URL}"
curl -fsS "$BASE/health"
curl -fsS "$BASE/api/v1/version"
curl -fsS "$BASE/skills/gratia-operate/SKILL.md" | head
command -v gratiamesh && gratiamesh version --server "$BASE" || true
```

Then authenticate and `GET /api/v1/auth/me` (CLI: `gratiamesh auth whoami`). Report version, identity, and whether this session will use CLI or REST.
