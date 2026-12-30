# Least-Privilege PostgreSQL Roles

By default, Docker Compose connects `api`, `worker`, and `bifrost` to PostgreSQL using the single `gratiamesh` owner role. For production deployments, you can isolate each process with its own non-superuser role while keeping full backward compatibility.

## Roles

| Role | Process | Privileges |
|------|---------|------------|
| `gratiamesh` (owner) | Schema migrations & maintenance | Owner of `gratia`, `gratia_metrics`, `gratia_records`. Used only via `MIGRATE_DATABASE_URL` (or manual migration runs). |
| `gratia_api` | `api` | `SELECT, INSERT, UPDATE, DELETE` on `gratia`, `gratia_metrics`, `gratia_records` and sequence `USAGE`. No DDL, no superuser. `UPDATE/DELETE/TRUNCATE` revoked on `gratia.audit_events`. |
| `gratia_worker` | `worker` | Same runtime DML grants as `gratia_api`, `GRATIA_AUTO_MIGRATE=false`. `UPDATE/DELETE/TRUNCATE` revoked on `gratia.audit_events`. |
| `gratia_bifrost` | `bifrost` | `USAGE, CREATE` on `bifrost` and `public`, plus read/write access to tables and sequences in those schemas (see below). No access to `gratia`, `gratia_metrics`, or `gratia_records`. |

## Legacy installations: Bifrost tables in `public`

On legacy installations, Bifrost stores its configuration tables in the `public` schema rather than `bifrost`. The bootstrap script therefore grants `gratia_bifrost` `USAGE` on `public`, `SELECT, INSERT, UPDATE, DELETE` on all existing tables in `public`, and `USAGE, SELECT` on all existing sequences there. Default privileges give it the same access to objects that the admin role creates later in `public`. After these grants, the script revokes all of `gratia_bifrost`'s privileges on `public.goose_db_version` (the Goose migration history) and its ID sequence, if that table exists. Do not store other application data in `public`, because the broad grants would expose it to Bifrost.

On a fresh installation, run the first migration before enabling the separate roles, or **rerun the bootstrap script after the first migration**. The migration owner creates `public.goose_db_version` during that migration, and the default privileges on `public` initially grant `gratia_bifrost` access to newly created objects. Rerunning the script removes that access. Also rerun it if the migration table is ever recreated.

`gratia_api` and `gratia_worker` receive only `USAGE` on `public` (needed for PostgreSQL extensions such as pgvector), with no table or sequence grants there and no access to `bifrost`.

If you already set up separate roles with an earlier version, update your `docker-compose.yml`, rerun the same idempotent bootstrap script, and recreate the Bifrost container. In the repository's `deploy/compose/docker-compose.yml`, the `bifrost` service sets `BIFROST_DB_USER` and the `config_store` section of `bifrost_config` uses `"user": "env.BIFROST_DB_USER"`. If `BIFROST_DB_USER` is unset, Bifrost keeps using the single default user.

## Setup (new or existing installation)

1. Run the idempotent bootstrap script against PostgreSQL using the admin role:

```bash
PGHOST=127.0.0.1 PGPORT=5432 PGDATABASE=gratiamesh PGADMIN_USER=gratiamesh PGPASSWORD=gratiamesh \
API_DB_PASSWORD='<strong-api-password>' \
WORKER_DB_PASSWORD='<strong-worker-password>' \
BIFROST_DB_PASSWORD='<strong-bifrost-password>' \
./deploy/compose/postgres/bootstrap-roles.sh
```

2. Add the role URLs to your `.env` file:

```env
API_DATABASE_URL=postgres://gratia_api:<strong-api-password>@postgres:5432/gratiamesh?sslmode=disable&search_path=gratia,public
WORKER_DATABASE_URL=postgres://gratia_worker:<strong-worker-password>@postgres:5432/gratiamesh?sslmode=disable&search_path=gratia,public
MIGRATE_DATABASE_URL=postgres://gratiamesh:<admin-password>@postgres:5432/gratiamesh?sslmode=disable&search_path=gratia,public
BIFROST_DB_USER=gratia_bifrost
BIFROST_DB_PASSWORD=<strong-bifrost-password>
```

3. Restart the application services:

```bash
docker compose up -d bifrost api worker
```

## Migrations

When `MIGRATE_DATABASE_URL` is set, `api` uses it only for Goose schema migrations at startup and uses `DATABASE_URL` (`gratia_api`) for all runtime traffic. If you prefer running migrations out-of-band during maintenance windows, set `GRATIA_AUTO_MIGRATE=false` and run migrations manually as the owner role before starting the new containers.

## Rollback

Remove the five variables above from `.env` and run `docker compose up -d bifrost api worker` to revert to the single default role.
