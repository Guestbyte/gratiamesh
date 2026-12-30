# Encryption at Rest and Backup Policy

What a restore must bring back, what a backup must not leak, and where encryption at rest lives.

## Operator responsibility

Encryption at rest for host storage, database volumes, object storage, and backup archives — as well as scheduling, storing, and testing backups — is the **installation operator's responsibility**. GratiaMesh seals sensitive application credentials (such as LLM provider keys) in PostgreSQL using `GRATIA_DATA_KEY`, but business content in PostgreSQL and uploaded files in SeaweedFS rely on infrastructure-level encryption at rest.

## Scope

| Store | What to back up | What a dump still needs |
|--------|-----------------|-------------------------|
| PostgreSQL | Logical dump of database `gratiamesh` (schema `gratia` plus `public` extensions) | `GRATIA_DATA_KEY` (and the previous key until rewrap finishes) to open sealed secrets |
| SeaweedFS / S3 | Bucket objects: knowledge originals, chat attachments, branding, avatars, config exports | The same application identity that can `Get` them; SSE-S3/KMS also requires the encryption key |
| Secrets (`.env` / Vault / K8s Secret) | `GRATIA_DATA_KEY`, `JWT_SECRET`, S3 credentials, Bifrost encryption key | Stored separately from the SQL dump |

A raw volume snapshot of Postgres or SeaweedFS is not a tested restore. Take a logical dump and a bucket copy, restore them on a scratch instance, and verify one sealed provider key plus one stored object.

## Encryption at rest

### 1. Host and volume encryption (recommended baseline)

- **VPS / bare metal:** place Docker volumes (`/var/lib/docker/volumes` or dedicated data mounts for `pgdata` and `seaweed`) on a LUKS-encrypted filesystem (`dm-crypt`).
- **Cloud providers:** enable provider-managed or customer-managed disk encryption (AWS EBS KMS, Azure Managed Disk SSE, GCP CMEK, OVH encrypted volumes) on the volumes backing PostgreSQL and SeaweedFS.

### 2. Encrypted off-host backups

- Take a full logical PostgreSQL dump (`pg_dump -Fc`) at least daily in any environment holding data you cannot recreate.
- Encrypt every backup archive before it leaves the host (e.g. `age`, `gpg`, or `restic` with an encrypted remote repository). The dump contains sealed blobs plus plaintext business data.
- Store backup decryption keys and `GRATIA_DATA_KEY` separately from the backup destination.
- Keep backups at least as long as the longest retention window configured in Settings (`chat`, `usage`, `audit`, `export`). `0` means the product keeps that data; the backup set still needs its own expiry.
- Do not log `pg_dump` output or SQL `INSERT` statements (`log_statement=all` is for development only).

### 3. Optional SeaweedFS S3 Server-Side Encryption (SSE)

SeaweedFS S3 encryption is **off by default** in `deploy/compose/docker-compose.yml` so local and single-host installs stay zero-config. Operators who need object-level encryption in addition to disk encryption can enable SeaweedFS SSE in one of two ways:

- **Volume-level encryption (SeaweedFS native):** configure SeaweedFS filer encryption (`encryptVolumeData = true` in `filer.toml`) so volume chunks are encrypted on disk with per-file keys managed by the filer.
- **S3 SSE-KMS / SSE-S3:** configure a KMS provider (e.g. AWS KMS, Vault Transit, or local key config) in SeaweedFS S3/KMS configuration and enable default bucket encryption. Back up the KMS key material separately — losing it makes existing S3 objects unrecoverable.

If you replace SeaweedFS with an external S3-compatible service (AWS S3, Cloudflare R2, OVH Object Storage, MinIO), enable default bucket SSE-S3 or SSE-KMS on the bucket directly; GratiaMesh's S3 client works transparently without application changes.

## Restore order

1. Restore PostgreSQL and the extensions (`vector`, `pg_trgm`, `pgcrypto`).
2. Restore the object bucket, or point `S3_*` at the restored copy.
3. Install `GRATIA_DATA_KEY` (and other `.env` secrets) before starting `api` or `worker`.
4. Start `api` and `worker` so Goose migrations align, then verify `/health`, `gratia audit-verify`, and one datasource probe.

HNSW indexes are rebuilt by `RebuildHNSWIndexJob` if a restore lands without them. Vector search still works via sequential scan until the job finishes.

## What backups do not replace

- Point-in-time deletion from the retention job. A backup taken before the purge still contains the deleted rows until that backup expires.
- Object Lock. Enable it only for a dedicated audit or legal-export bucket when required by contract — do not enable it on the knowledge prefix.
