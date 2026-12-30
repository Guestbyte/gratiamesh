# Data processing

What GratiaMesh stores, why, and how long. This is the product description an operator uses to write their own privacy notice. It is not a legal policy for a specific controller.

## Roles

The operator who installs GratiaMesh is the controller of the chats, documents, and directory data they load. GratiaMesh, as shipped, is the software. No telemetry leaves the instance unless the operator turns on an OTLP exporter (LangSmith, Langfuse, or a collector they configure).

## Categories

| Data | Where | Purpose |
|------|--------|---------|
| Account (email, password hash, roles) | `users` | Sign-in and authorization |
| OIDC client secret | sealed column | Login against the operator's IdP |
| Chat sessions, messages, attachments | Postgres + S3 | The end-user conversation |
| Usage rows (tokens, model, user) | `usage_log` | Quotas and the dashboard |
| Audit events | `audit_events` | Operator accountability |
| Documents, chunks, embeddings | Postgres + S3 | Retrieval |
| Datasource and connector secrets | sealed BYTEA; host and bucket stay in JSON | Sync and probe |
| LLM provider API keys | `api_key_enc` | Calls through Bifrost |
| Config export bundles | S3 `exports/` | Move configuration between instances |
| Background jobs | `background_jobs` | Async work and the failure log |

Business content (chats, chunks, extracted text, originals) is stored in plaintext inside the database and object store. Protect it with disk encryption, TLS, and access control. See [`CRYPTO_POLICY.md`](CRYPTO_POLICY.md).

## Retention

Settings → Concurrency stores four windows. `0` means keep the data. Any other value (1–3650 days) is applied by an hourly job:

- chats, including their S3 attachments
- usage rows
- audit events
- config exports, including the S3 object

Job rows follow `job_retention_days` (minimum 1 day).

Deleting a user removes their chat and upload objects from S3 after the SQL cascade. A separate job deletes S3 keys that no longer have a row, and reports keys that a row still names but the bucket no longer has.

Shortening a window deletes data on the next hourly run. Confirm that in the admin UI before saving.

## Subprocessors

Outbound calls happen only to systems the operator configures: the LLM providers behind Bifrost, Tika if it is remote, S3 if the endpoint is outside the cluster, and an OIDC issuer. The default k3s-dev stack keeps Postgres, SeaweedFS, Tika, and Bifrost inside the cluster.

## Access

Admin screens that show secrets are write-only after the first save. Export with secrets mode `omit` drops them. Export with `encrypted_payload` keeps them inside a passphrase-sealed bundle so a restore can probe the same datasource.

## EU alignment

Requirement-by-requirement status against the GDPR/LOPDGDD and the EU AI Act, with gaps and plan: [`PLAN_EU_COMPLIANCE.md`](PLAN_EU_COMPLIANCE.md).
