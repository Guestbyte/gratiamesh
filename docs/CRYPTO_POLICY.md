# Crypto policy

How GratiaMesh seals secrets at rest. Complements [`PLAN_DATA_LAYER_STORAGE.md`](PLAN_DATA_LAYER_STORAGE.md) and [`PLAN_ENCRYPTION_AT_REST.md`](PLAN_ENCRYPTION_AT_REST.md).

## What is sealed

AES-256-GCM in the application process, key outside PostgreSQL:

- `llm_providers.api_key_enc` (legacy; prefer `vault_secret_id` → product Vault)
- `datasources.config_secret_enc` (legacy; prefer `vault_secret_id`)
- knowledge `*_inline_secret_enc` (S3, Drive, Git, web, Microsoft 365)
- webhook secrets, SMTP password (legacy; prefer Vault refs), OIDC client secrets, agent-memory root token

**Product Vault (WSE3):** named secrets in `gratia.vault_secrets` / `vault_secret_versions`, DEK wrapped with an independent Go CDK KEK (`GRATIA_VAULT_KEK_DIR`). Console: Manage → Vault. When a consumer `*_vault_secret_id` is set, Vault is the sole source (fail closed).

Public connection fields stay in JSON: host, port, bucket, tenant, site hostname. API responses and config export in `omit` mode never include the ciphertext or the opened secret.

User passwords and `sl_*` / `tk_*` API keys stay hashed. They are not encrypted.

Chat text, chunks, embeddings, extracted document text, and original objects are not column-encrypted. Disk encryption and TLS cover that data. Column encryption would disable `pg_trgm`, full-text search, and `pgvector`.

## Envelope

| Magic | Layout | When it is written |
|-------|--------|--------------------|
| `WSE2` | magic, 1-byte key id, 12-byte nonce, ciphertext+tag | `GRATIA_DATA_KEY` is set. Current key id is `1`. |
| `WSE1` | magic, 12-byte nonce, ciphertext+tag | Legacy. Derived from `WEBHOOK_SECRET_KEY`, else `JWT_SECRET`. |

Decrypt tries the data key, then `GRATIA_DATA_KEY_PREVIOUS`, then the legacy webhook and JWT keys. A boot and hourly job rewrites plaintext and `WSE1` rows to the current envelope.

## Rotation

1. Set `GRATIA_DATA_KEY` to the new material and `GRATIA_DATA_KEY_PREVIOUS` to the old material.
2. Restart api and worker so both can open existing blobs.
3. Wait until the seal backfill has rewritten rows (new writes already use key id `1` of the new key).
4. Remove `GRATIA_DATA_KEY_PREVIOUS`.

Rotating `JWT_SECRET` does not invalidate blobs written with `GRATIA_DATA_KEY`. It does invalidate `WSE1` blobs that were sealed with that JWT secret and have not been rewrapped.

Generate the key outside the database (`make secrets-init` or the cluster Secret). Do not put it in a ConfigMap or in git.

## Object storage

`S3_SSE=aes256` (also `on`, `true`, `1`) sends `x-amz-server-side-encryption: AES256` on `Put`. Leave it unset until the gateway has a key:

- SeaweedFS: `WEED_S3_SSE_KEK` (32-byte hex), the same value on every S3 gateway.
- Amazon S3: bucket default encryption (SSE-KMS or SSE-S3). SSE-C is not the default.

Settings shows the active seal mode: `data_key`, `legacy`, or `missing`.
