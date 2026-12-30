# Updating GratiaMesh

Standard procedure for upgrading a Docker Compose deployment safely, with backup, verification, and rollback steps.

## 1. Pre-flight check

1. Review [`CHANGELOG.md`](../CHANGELOG.md) for the target release, paying special attention to **Migrations**, **Security**, and any new `.env` variables.
2. Verify free disk space on the host (`df -h`) — leave enough room for a full PostgreSQL dump plus the new container images.
3. Record the currently running image tags/digests so you can roll back cleanly:

```bash
docker compose images > pre-update-images.txt
```

## 2. Back up before changing anything

Always take a logical PostgreSQL dump before applying a release with migrations:

```bash
TS=$(date -u +%Y%m%dT%H%M%SZ)
mkdir -p backups
chmod 700 backups
docker compose exec -T postgres pg_dump -U gratiamesh -d gratiamesh -Fc > "backups/gratiamesh-${TS}.dump"
cp .env "backups/env-${TS}.bak"
cp docker-compose.yml "backups/docker-compose-${TS}.yml"
```

If your deployment stores critical files in SeaweedFS, sync or snapshot the object bucket according to [`BACKUP_POLICY.md`](./BACKUP_POLICY.md).

## 3. Pull and deploy

1. Pin the target version tags in `.env` (e.g. `GRATIA_API_IMAGE`, `GRATIA_WORKER_IMAGE`, `GRATIA_SANDBOX_OPERATOR_IMAGE`).
2. Pull the new images:

```bash
docker compose pull api worker
```

3. Recreate the services:

```bash
docker compose up -d api worker
```

On startup, `api` acquires a PostgreSQL advisory lock and runs any pending Goose migrations automatically (using `MIGRATE_DATABASE_URL` if configured, otherwise `DATABASE_URL`).

## 4. Verify

1. Check container status and logs:

```bash
docker compose ps
docker compose logs --tail=80 api worker
```

2. Confirm the health endpoint responds `200 OK`:

```bash
curl -fsS http://127.0.0.1:8080/health
```

3. Verify the append-only audit hash chain:

```bash
docker compose exec -T api /bin/gratia audit-verify
```

4. Open `/admin` and `/app`, sign in, and run a quick smoke query or document check.

## 5. Rollback

If verification fails:

1. Restore the previous image tags in `.env` (from `pre-update-images.txt`).
2. If the failed release applied schema migrations that are incompatible with the previous version:
   - Stop `api` and `worker`: `docker compose stop api worker`
   - Restore the pre-update dump:
     ```bash
     docker compose exec -T postgres pg_restore -U gratiamesh -d gratiamesh --clean --if-exists < "backups/gratiamesh-${TS}.dump"
     ```
3. Start the previous containers:

```bash
docker compose up -d api worker
```

4. Re-run step 4 to confirm service health. Keep the previous image tags on the host until the new release has been stable in production.
