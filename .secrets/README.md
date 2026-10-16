# Docker Compose secrets (v2)

Compose mounts these files as [Docker secrets](https://docs.docker.com/compose/how-tos/use-secrets/). **Do not commit** the real `*.txt` files.

| File | Used by | Must match |
|------|---------|------------|
| `db_password.txt` | PostgreSQL user `gratia` | `DATABASE_URL` in `.env` / `docker-compose` (`postgres://gratia:…`) |
| `bifrost_db_password.txt` | Bifrost `config_store` (user `bifrost`) | `docker/postgres/init-scripts/02-roles.sql` |

## First-time setup

```bash
# repo root
make secrets-init   # copies *.example → *.txt if missing
# or manually:
cp .secrets/db_password.txt.example .secrets/db_password.txt
cp .secrets/bifrost_db_password.txt.example .secrets/bifrost_db_password.txt
```

Each file must be a **single line** (no trailing spaces). Docker reads the full file contents as the password.

## OVH test VPS (SSH)

| File | Purpose |
|------|---------|
| `vps-ovh-test.env.example` | Template (committed) |
| `vps-ovh-test.env` | Real SSH/sudo passwords (**gitignored**) |

See [`docs/TEST_VPS_OVH.md`](../docs/TEST_VPS_OVH.md).

## Production

Generate strong random values, store via your secret manager, and never reuse dev passwords.
