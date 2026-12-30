# Least-Privilege PostgreSQL Roles

By default, Docker Compose connects `api`, `worker`, and `bifrost` to PostgreSQL using the single `gratiamesh` owner role. For production deployments, you can isolate each process with its own non-superuser role while keeping full backward compatibility.

## Roles

| Role | Process | Privileges |
|------|---------|------------|
| `gratiamesh` (owner) | Schema migrations & maintenance | Owner of `gratia`, `gratia_metrics`, `gratia_records`. Used only via `MIGRATE_DATABASE_URL` (or manual migration runs). |
| `gratia_api` | `api` | `SELECT, INSERT, UPDATE, DELETE` on `gratia`, `gratia_metrics`, `gratia_records` and sequence `USAGE`. No DDL, no superuser. `UPDATE/DELETE/TRUNCATE` revoked on `gratia.audit_events`. |
| `gratia_worker` | `worker` | Same runtime DML grants as `gratia_api`, `GRATIA_AUTO_MIGRATE=false`. `UPDATE/DELETE/TRUNCATE` revoked on `gratia.audit_events`. |
| `gratia_bifrost` | `bifrost` | `USAGE, CREATE` on `bifrost` and `public` for Bifrost's own config store. No access to `gratia`, `gratia_metrics`, or `gratia_records`. |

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
