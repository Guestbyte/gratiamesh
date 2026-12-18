# Connect

## Inputs

| Need | Source |
|------|--------|
| Base URL | User, or `GRATIA_URL`. Strip a trailing `/`. |
| Credential | `sl_*` API key (preferred) or email + password |
| TLS | Public CA: default verify. Lab mkcert: CLI `--insecure`, curl `-k` |

Ask for missing URL or credential. Do not guess passwords. New installs may still use `root` / `root`; production refuses that password.

## Public probes (no auth)

```bash
curl -fsS "$BASE/health"
curl -fsS "$BASE/api/v1/ready"
curl -fsS "$BASE/api/v1/version"
curl -fsS "$BASE/openapi.json" | head -c 200
curl -fsS "$BASE/skills"
```

`/health` covers process + Postgres/storage/Bifrost as reported by that version. `/api/v1/version` is the pin for docs and OpenAPI.

If `/skills/gratia-operate/SKILL.md` 404s, the instance is older than this skill. Fall back to `/openapi.json` and tell the user the embedded skill is missing.

## Auth

Preferred: `Authorization: Bearer sl_…`

Password login (token in body — required for scripts):

```bash
curl -fsS -X POST "$BASE/api/v1/auth/login" \
  -H 'Content-Type: application/json' \
  -H 'X-Gratia-Token-In-Body: 1' \
  -d '{"email":"…","password":"…"}'
```

Use `access_token` as Bearer. Access JWT TTL is about 15 minutes; refresh with `POST /api/v1/auth/refresh` or log in again. CLI: `gratiamesh auth login` then `gratiamesh auth refresh`.

Then:

```bash
curl -fsS "$BASE/api/v1/auth/me" -H "Authorization: Bearer $TOKEN"
```

Read `permissions`, `roles`, `role`. `role=admin` means `ui.admin_access`. An `operator` typically has `chat.execute` and `chat.view_own_history` only.

## Transport choice

```bash
if command -v gratiamesh >/dev/null 2>&1; then
  echo cli
else
  echo rest
fi
```

Do not `make build-cli` on an operator laptop unless the user asked to install the CLI. REST is a first-class path.

## Out of scope on connect

- Do not open the Console unless the user wants UI steps.
- Do not clone the GratiaMesh repository to operate an instance.
- Do not send `X-Gratia-MCP-Key` or vault values to third-party hosts.
