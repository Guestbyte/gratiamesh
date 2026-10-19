# Backup policy

What a restore must bring back, and what a backup must not leak. Operational companion to [`PLAN_DATA_LAYER_STORAGE.md`](PLAN_DATA_LAYER_STORAGE.md).

## Scope

| Store | What to back up | What a dump still needs |
|--------|-----------------|-------------------------|
| PostgreSQL | Logical dump of database `gratiamesh` (schema `gratia` plus `public` extensions) | `GRATIA_DATA_KEY` (and the previous key until rewrap finishes) to open sealed secrets |
| SeaweedFS / S3 | Bucket objects: knowledge originals, chat attachments, branding, avatars, config exports | The same application identity that can `Get` them; SSE-S3 needs the gateway KEK or the cloud key |
| Kubernetes Secret / `.secrets/` | `GRATIA_DATA_KEY`, `JWT_SECRET`, S3 credentials, Bifrost encryption key | Stored separately from the SQL dump |

A volume snapshot of Postgres or SeaweedFS is not a tested restore. Take a logical dump and a bucket copy, restore them on a scratch instance, and open one sealed provider key plus one object.

## Cadence and retention

- Take a full logical backup at least daily in any environment that holds data you cannot recreate.
- Keep backups at least as long as the longest retention window in Settings (`chat`, `usage`, `audit`, `export`). `0` means the product keeps that data; the backup set still needs its own expiry.
- Encrypt the dump at rest (age, gpg, or the cloud KMS on the backup bucket). The dump contains sealed blobs and all plaintext business content.
- Do not log `pg_dump` output or `INSERT` statements (`log_statement=all` is for dev only).

## Restore order

1. Restore Postgres and the extensions (`vector`, `pg_trgm`).
2. Restore the object bucket, or point `S3_*` at a copy.
3. Install `GRATIA_DATA_KEY` before starting api or worker.
4. Start the process so Goose migrations run, then confirm `/health` and one datasource probe.

HNSW indexes are rebuilt by the `RebuildHNSWIndexJob` if a restore lands without them. Search still works with a sequential scan until the job finishes; it is slower.

## What backups do not replace

- Point-in-time deletion from the retention job. A backup taken before the purge still contains the rows.
- Object Lock. Enable it only for a dedicated audit or legal-export bucket when a contract requires it. Do not enable it on the knowledge prefix.
