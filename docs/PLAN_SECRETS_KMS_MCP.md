# Plan: Secrets Vault + KMS (Go CDK) + MCP sandbox consumption

> **Status:** design (full target, not an MVP stub)  
> **Scope:** product Vault KV, envelope encryption via **Go CDK** keepers (local file key + cloud KMS), ciphertext storage (Postgres and/or files/blob), and **MCP sandbox** consumption so Execute code never holds plaintext secrets.  
> **Out of scope:** Hermes workers, browser tools, OpenBao as default Compose dependency.  
> **Related:** [`CRYPTO_POLICY.md`](CRYPTO_POLICY.md) · [`SANDBOX_ADMIN.md`](SANDBOX_ADMIN.md) · private `PLAN_CREDENTIAL_EGRESS_VAULT.md` (egress pattern; this plan supersedes the product/KMS shape for OSS)

| | |
|---|---|
| Complexity | `XL` |
| ~LOC (full target) | ~2.5k–4k (backend + migrations + egress + UI + tests) |
| Risk | high (crypto, SSRF, MITM CA, key rotation) |
| Surface | `cryptoenvelope` → Keeper adapter, `secrets` domain, handlers/UI Manage→Vault, sandbox runtime helpers, egress proxy, `SANDBOX_ADMIN` |
| Verification | unit keeper round-trip · seal migrate · sandbox Execute cannot `printenv` a provider key · revoke cuts next `call_http` / proxy inject · cloud KMS smoke with LocalStack/fake |

---

## 1. Goal

1. Admin manages a **Vault** of named secrets (KV) in the Console.
2. Secrets bind to **agents**, **tools**, and **sandboxes** (MCP runners).
3. Untrusted MCP `Execute` / `Execute` source **never** receives provider API keys in env, args, logs, or filesystem.
4. Encryption uses a portable **KEK** layer: **Go CDK** `gocloud.dev/secrets` (local key from file, AWS KMS, GCP KMS, Azure Key Vault, HashiCorp/OpenBao **transit**).
5. Ciphertext can live in **Postgres** and/or **files** (directory or object blob via Go CDK `blob`).

---

## 2. What Go CDK is (and is not)

| Go CDK piece | Role in Gratia |
|--------------|----------------|
| `gocloud.dev/secrets` (`*secrets.Keeper`) | **KEK / envelope only**: `Encrypt` / `Decrypt` of small blobs (&lt; ~10 KiB) or of a DEK |
| Drivers | `localsecrets` (`base64key://`), `awskms://`, `gcpkms://`, `azurekeyvault://`, `hashivault://` (Vault/OpenBao **transit** engine) |
| `gocloud.dev/blob` | Optional **ciphertext object store**: `fileblob`, `s3blob`, `gcsblob`, `azureblob`, `memblob` |

**Not provided by Go CDK:** a named KV catalog, ACLs, rotation UI, consumer bindings, or “agent never sees secret”. Those are **Gratia product** concerns.

**OpenBao / Vault:** useful as an **optional KEK backend** (`hashivault://my-transit-key` + `VAULT_SERVER_URL` / token), or later as an external system of record via a dedicated adapter. Do **not** use OpenBao Agent Injector to drop files into the MCP pod — that puts secrets on the runner FS and contradicts the goal. Prefer OpenBao **transit** (encrypt DEK) or keep KV inside Gratia.

---

## 3. Threat model (MCP sandboxes)

| Asset | Attacker | Required control |
|-------|----------|------------------|
| Provider API key (Stripe, GitHub, …) | Malicious/compromised command source in sandbox | Never in Execute env; only platform resolve or egress inject |
| `sb_*` runtime identity | Same | Host-only today ([`SANDBOX_ADMIN`](SANDBOX_ADMIN.md)); keep |
| `GRATIA_MCP_PUBLISH_KEY` / platform key | Pod breakout | K8s Secret mount; not a Vault KV item |
| Ciphertext in PG / files | DB dump / volume copy | Useless without KEK; KEK in KMS or sealed file outside dump |
| Egress proxy | SSRF / open relay | Host allowlist; bind secret→host; NP only to proxy |
| LLM context | Prompt leak | Never pass plaintext into chat/tool JSON visible to the model |

Assumptions: MCP command source is **untrusted**; allowlists are blast-radius controls; remote URL sandboxes stay without privileged helpers (same as today).

---

## 4. Target architecture

```text
┌──────────── Console ────────────┐
│ Manage → Vault (KV UI)          │
│ Bind: agent | tool | sandbox    │
└───────────────┬─────────────────┘
                │ REST (write-once value)
                ▼
┌──────────── API / worker ───────────────────────────────┐
│ secretsvc: catalog + bindings + audit                   │
│ crypto: DEK + Go CDK Keeper (KEK)                       │
│ store: postgres BYTEA  and/or  blob/file ciphertext     │
└───────┬─────────────────────────────┬───────────────────┘
        │                             │
        │ call_http / MCP auth        │ HTTPS_PROXY
        ▼                             ▼
┌───────────────────┐         ┌─────────────────────┐
│ Runtime helpers   │         │ Egress vault proxy  │
│ (loopback+sb_*)   │         │ inject Authorization│
└─────────┬─────────┘         └──────────┬──────────┘
          │                              │
          ▼                              ▼
   ┌─────────────┐                 ┌───────────┐
   │ MCP Execute │ ──no secrets──▶ │ Ext. API  │
   │ (untrusted) │                 └───────────┘
   └─────────────┘
```

Two complementary consumption paths for sandboxes (both required in the **full** target):

| Path | When | How secret is used |
|------|------|--------------------|
| **A. Platform-mediated `call_http`** | Preferred for new commands; `script_policy=strict` can force it | Platform opens secret, performs HTTP, returns status/body; Execute never sees key |
| **B. Egress vault proxy** | Legacy/native `fetch`/`http.Client` must stay | Pod has only a short-lived **vault agent token** + `HTTPS_PROXY`; proxy injects headers; NetworkPolicy egress **only** to proxy (+ DNS + api) |

Existing helpers `call_agent` / `call_tool` / `call_model` already avoid secrets in child env — extend the same identity/`sb_*` pattern.

---

## 5. Data model

### 5.1 Tables (schema `gratia`)

**`vault_secrets`**

| Column | Type | Notes |
|--------|------|-------|
| `id` | UUID PK | |
| `name` | CITEXT UNIQUE | Stable ref: `stripe/prod`, `github/demo` |
| `display_name` | text | UI |
| `provider` | text | Template id: `bearer`, `header:X-Api-Key`, `basic`, `custom` |
| `description` | text | |
| `storage` | text | `postgres` \| `file` \| `blob` |
| `ciphertext` | BYTEA NULL | When `storage=postgres` |
| `blob_key` | text NULL | Relative path / object key when file/blob |
| `kek_url` | text | Go CDK keeper URL used at seal time (or config default) |
| `wrapped_dek` | BYTEA | DEK encrypted by Keeper (preferred) |
| `algo` | text | e.g. `AES256-GCM` for payload |
| `version` | int | Increment on rotate |
| `created_at` / `updated_at` / `rotated_at` | timestamptz | |
| `created_by` | UUID | users.id |
| `last_used_at` | timestamptz | From resolve/proxy |

**`vault_secret_bindings`**

| Column | Type | Notes |
|--------|------|-------|
| `id` | UUID PK | |
| `secret_id` | UUID FK | |
| `consumer_kind` | text | `agent` \| `tool` \| `sandbox` |
| `consumer_id` | UUID | |
| `purpose` | text | `mcp_auth` \| `http_outbound` \| `tool_config` \| … |
| `host_allowlist` | jsonb | For sandbox HTTP: `["api.stripe.com"]` |
| UNIQUE | `(secret_id, consumer_kind, consumer_id, purpose)` | |

**`vault_secret_versions`** (optional but in full target)

- Append-only history of `wrapped_dek` + ciphertext metadata for rollback window (not plaintext).

Indexes: name; bindings by consumer; partial on `last_used_at`.

### 5.2 Envelope format (WSE3)

Replace ad-hoc reliance on raw `GRATIA_DATA_KEY` SHA-256 for **new vault payloads** (keep WSE1/WSE2 for legacy columns until migrated):

```text
WSE3 || version(1) || kek_scheme_len || kek_scheme || wrapped_dek_len || wrapped_dek || nonce(12) || ciphertext+tag
```

| Layer | Algorithm | Key |
|-------|-----------|-----|
| Payload | AES-256-GCM | random DEK per secret version |
| DEK wrap | Go CDK `Keeper.Encrypt(DEK)` | KEK from keeper URL |

**Why DEK+wrap:** KMS latency and size limits; rotation of KEK rewraps DEKs without re-reading every consumer; matches Go CDK guidance for messages beyond tiny secrets.

Legacy `cryptoenvelope` WSE2 remains for existing columns until a migrate job rewraps them through the same Keeper (see §11).

### 5.3 Ciphertext storage backends

Configured globally (`GRATIA_VAULT_STORAGE=postgres|file|blob`) with optional per-secret override.

| Backend | Layout | Ops |
|---------|--------|-----|
| `postgres` | `vault_secrets.ciphertext` | Default single-node / Compose |
| `file` | Root dir `GRATIA_VAULT_FILE_ROOT` (e.g. `/var/lib/gratia/vault`); files `〈uuid〉/v〈n〉.bin` mode `0600` | Volume / PVC; metadata still in PG |
| `blob` | Go CDK bucket URL `GRATIA_VAULT_BLOB_URL` (`file://`, `s3://`, `gs://`, `azblob://`) | Same object layout; portable to cloud object stores |

**File storage is first-class**, not a stretch goal: air-gapped and regulated installs often want ciphertext off the DB dump path while keeping catalog/bindings in Postgres.

Backup rule: dump PG **and** vault file/blob volume; restore needs matching KEK (`CRYPTO_POLICY` / this plan §10).

---

## 6. KEK configuration (Go CDK)

### 6.1 Env contract

| Variable | Purpose |
|----------|---------|
| `GRATIA_KEK_URL` | Go CDK keeper URL (required for Vault writes when enabled) |
| `GRATIA_KEK_URL_PREVIOUS` | Optional previous keeper for rewrap |
| `GRATIA_VAULT_STORAGE` | `postgres` (default) \| `file` \| `blob` |
| `GRATIA_VAULT_FILE_ROOT` | Absolute dir when storage=file |
| `GRATIA_VAULT_BLOB_URL` | Bucket URL when storage=blob |
| `GRATIA_VAULT_ENABLED` | Feature flag; fail-closed for vault APIs if unset/false |

### 6.2 Example keeper URLs

```text
# Local / Compose: 32-byte key as base64url (material from file via secrets-init)
base64key://smGbjm71Nxd1Ig5FS0wj9SlbzAIrnolCz9bQQ6uAhl4=

# AWS
awskms://alias/gratiamesh-vault?region=eu-west-1&awssdk=v2

# GCP
gcpkms://projects/PROJECT/locations/REGION/keyRings/RING/cryptoKeys/KEY

# Azure
azurekeyvault://myvault.vault.azure.net/keys/gratiamesh-vault

# OpenBao / HashiCorp Vault transit (not KV)
hashivault://gratiamesh-transit
# + VAULT_SERVER_URL / VAULT_SERVER_TOKEN (or K8s auth later)
```

**File-sourced local key:** `make secrets-init` writes a 32-byte key file (e.g. `.secrets/gratia_kek_key`); entrypoint exports `GRATIA_KEK_URL=base64key://$(base64url &lt; file)`. Do not put KEK in ConfigMap or git. Docker/K8s: mount as Secret file.

### 6.3 Package shape

```text
internal/cryptoenvelope/     # keep WSE1/WSE2 for legacy
internal/secretskek/         # OpenKeeper from GRATIA_KEK_URL; EncryptDEK/DecryptDEK
internal/vaultstore/         # postgres | file | blob writers
internal/vaultsvc/           # catalog, bind, resolve, rotate, audit
```

Blank-import drivers behind build tags or a single `import_drivers.go` so OSS binaries can include cloud drivers (size trade-off acceptable) or split `gratia-kek-aws` later if binary size becomes an issue.

Dependency: add `gocloud.dev` (secrets + needed drivers + blob). Pin version in `go.mod`.

---

## 7. MCP sandbox consumption (full)

### 7.1 Path A — `call_http` runtime helper (primary)

Extend sandbox runtime invoke ([`SANDBOX_ADMIN`](SANDBOX_ADMIN.md) helpers):

| Piece | Behavior |
|-------|----------|
| Allowlist | `sandboxes.config.runtime.http_secrets` → list of `vault_secret` names **or** binding rows `consumer_kind=sandbox` |
| Host policy | Binding `host_allowlist` must match request URL host (exact / suffix rules documented; no `*`) |
| Identity | Existing `sb_*` on loopback; Execute never sees vault plaintext |
| SDK | `Gratia.runtime().call_http({ secret: "stripe/prod", method, url, headers?, body? })` |
| Server | Resolve secret → inject per `provider` template → perform request with SSRF guards (reuse MCP private-host denylist patterns) → return `{status, headers_redacted, body}` |
| Audit | `vault.resolve` + `sandbox.http` with secret name, host, status — never value |
| Policy | `script_policy=strict`: static validator **denies** raw HTTP clients; only `call_http` |

This is the clean fulfilment of “código tool no tiene el secreto” for operated sandboxes.

### 7.2 Path B — Egress vault proxy (native HTTP clients)

Completes the deferred FQDN allowlist in [`SANDBOX_ADMIN`](SANDBOX_ADMIN.md):

| Piece | Behavior |
|-------|----------|
| Deploy | Set `HTTPS_PROXY` / `HTTP_PROXY` to in-cluster proxy Service; `NO_PROXY` = api, Bifrost, metadata, DNS |
| NetworkPolicy | Egress TCP only to proxy (+ DNS + api). Remove open `web` 443 when mode=`vault_proxy` |
| Auth to proxy | Per-sandbox short-lived token (derived from `sb_*` or mint `vault_agent_*`); not the provider key |
| Inject | On CONNECT/HTTPS MITM **or** HTTP forward with absolute URL: match Host → load bindings → add `Authorization` / custom headers from vault |
| TLS MITM | Cluster-internal CA installed in runner trust store at deploy; document threat (CA compromise) |
| Fail closed | Unknown host → 403; revoked secret → 403; audit |

**MITM vs CONNECT-only:** Full header inject on HTTPS needs MITM (or HTTP/2 aware proxy). Document CA ops as mandatory for Path B. Path A needs no MITM.

### 7.3 MCP server `auth_secret`

Outbound MCP client already runs in **api** ([`mcp_transport`](../gratia-backend/internal/tools/mcp_transport.go)): migrate `auth_secret` → `auth_secret_ref` pointing at vault. Plaintext never returned (`has_auth_secret` unchanged). Execute code unaffected.

### 7.4 Agent / tool bindings

| Consumer | Use |
|----------|-----|
| Tool `web_search` / future HTTP tools | `api_key_ref` → vault resolve in tool executor |
| Agent | Optional outbound set for tools it may invoke; UI chips of refs |
| Sandbox | Bindings drive Path A allowlist and Path B inject map |

### 7.5 Explicitly forbidden

- Mounting vault plaintext into runner env / ConfigMap / seed.json  
- OpenBao/Vault Agent Injector files under `/vault/secrets` in MCP pods  
- Passing secrets through LLM tool arguments  
- Remote URL sandboxes getting Path A/B (no trusted loopback / NP)

---

## 8. Product UX / UI (complete)

### 8.1 Navigation

`AdminLayout` → **Manage → Vault** (group Platform, near Audit). Permission: `secrets.manage` / `secrets.read` (new RBAC perms).

### 8.2 Screens

| Screen | Behavior |
|--------|----------|
| List | Name, provider, storage, version, used-by counts, last used. **No values.** |
| Create | Name, provider template, paste value **once**, storage override, optional KEK URL override (default global). Confirm: cannot view again. |
| Detail | Metadata, bindings table, rotate / revoke / delete (`gmConfirm` danger). Version history metadata. |
| Bind | Modal: consumer kind + picker (agent/tool/sandbox) + purpose + host allowlist for HTTP. |
| Sandbox editor | Section **Outbound secrets**: multi-select vault names; egress mode `internal` \| `web` \| `vault_proxy` \| `helpers_only`. |
| Tool / MCP editor | “Use vault secret” select instead of paste; legacy paste still seals until migrated. |
| Settings → Data security | Show active `GRATIA_KEK_URL` scheme (not material), storage mode, seal health. |

Confirmations: `window.gmConfirm` only. Toasts: `gmToast`. After UI changes: `make frontend-embed`.

### 8.3 API (sketch)

```text
GET    /api/v1/vault/secrets
POST   /api/v1/vault/secrets          # body includes value once
GET    /api/v1/vault/secrets/{id}     # no value
POST   /api/v1/vault/secrets/{id}/rotate
POST   /api/v1/vault/secrets/{id}/revoke
DELETE /api/v1/vault/secrets/{id}
GET/POST/DELETE /api/v1/vault/secrets/{id}/bindings
POST   /api/v1/sandbox-runtime/invoke  # existing; add op=call_http
```

CLI: `gratiamesh get vault-secrets` + `gratiamesh api` escape; promote shortcuts when usage justifies.

Assistant: `gm_vault_*` platform tools (list/bind/rotate metadata only — never return plaintext).

---

## 9. Observability and governance

| Surface | Requirement |
|---------|-------------|
| Audit | `audit.Record` on create/rotate/revoke/bind/resolve (metadata only) |
| Prometheus | `gratiamesh_vault_resolve_total{result=}`, `gratiamesh_vault_proxy_inject_total`, `gratiamesh_vault_kek_errors_total` |
| Grafana | Panel on operate dashboard (or defer with explicit note in STATUS) |
| Usage | Runtime `call_http` attributed like other sandbox helpers |
| Export | Config export `secrets_mode=omit` (default); never ciphertext without separate encrypted backup channel |

Feature-surface checklist applies at implementation time ([`.cursor/skills/gratiamesh-feature-surface/SKILL.md`](../.cursor/skills/gratiamesh-feature-surface/SKILL.md)).

---

## 10. Ops: rotation, backup, multi-env

### 10.1 KEK rotation

1. Provision new KMS key / new local key file → `GRATIA_KEK_URL` + keep previous as `GRATIA_KEK_URL_PREVIOUS`.
2. Job `RewrapVaultSecretsJob`: Decrypt DEK with previous/current keepers → Encrypt with current → rewrite `wrapped_dek`.
3. Drop previous URL when job reports 0 remaining.

### 10.2 Secret rotation (provider key)

Admin rotate: new plaintext → new DEK version → bump `version` → old version retained per retention policy → bindings unchanged.

### 10.3 Backup

| Artifact | Contains |
|----------|----------|
| PG dump | Catalog, bindings, optional ciphertext |
| Vault file/blob volume | Ciphertext objects |
| Platform Secret | KEK material or cloud IAM binding — **separate** |

Restore test: open one vault secret after restore ([`BACKUP_POLICY.md`](BACKUP_POLICY.md) extension).

### 10.4 Compose / k8s

- Compose: optional profile `vault-files` mounts `GRATIA_VAULT_FILE_ROOT`; KEK from Docker secret file.  
- **No** OpenBao container in default profiles.  
- Optional maintainer profile `openbao-transit` for transit KEK smoke (not required for product).

---

## 11. Migration from today’s seal

| Today | Target |
|-------|--------|
| `cryptoenvelope` WSE2 + `GRATIA_DATA_KEY` | Still valid for non-vault columns during transition |
| `llm_providers.api_key_enc`, datasource/knowledge seals | Optional later: rewrap via Keeper or leave on WSE2 |
| `mcp` `auth_secret` in JSON | → `auth_secret_ref` + vault row |
| `web_search` sealed key in tool config | → `api_key_ref` |
| Sandbox `egress=web` open 443 | → prefer `helpers_only` / `vault_proxy` for production |

Job `MigrateInlineSecretsToVaultJob` (explicit, admin-triggered): copy sealed fields into vault + rewrite refs; do not auto-migrate without operator consent.

---

## 12. Implementation waves (full target — all in scope)

These are delivery slices of **one** complete design, not an MVP that stops early.

| Wave | Deliverable | Complexity / ~LOC / risk |
|------|-------------|---------------------------|
| **W0** | ADR in-repo (this doc) + threat model review + RBAC perm names | S / docs / low |
| **W1** | `secretskek` + `vaultstore` (postgres+file) + WSE3 + unit tests; `GRATIA_KEK_URL=base64key` | M / ~600 / medium |
| **W2** | `vaultsvc` CRUD/bind/rotate API + audit + Manage→Vault UI + embed | L / ~900 / medium |
| **W3** | MCP `auth_secret_ref` + `web_search` ref + backfill helpers | M / ~350 / medium |
| **W4** | Sandbox `call_http` helper + SDK + allowlist + SSRF tests + `strict` policy hook | L / ~700 / high |
| **W5** | Egress vault proxy + NP `vault_proxy` + CA inject + audit metrics | L–XL / ~800 / high |
| **W6** | Blob storage (`gocloud.dev/blob`) + AWS/GCP/Azure keeper drivers wired + docs smoke | M / ~400 / medium |
| **W7** | Optional OpenBao transit profile + rewrap job + BACKUP_POLICY/CRYPTO_POLICY updates | M / ~300 / medium |

**Stop-the-line for “MCP sandbox fulfilled”:** W1–W5. W6–W7 complete the KMS/file/cloud story.

---

## 13. Decisions locked by this plan

1. **Vault KV is Gratia product state** (PG catalog + bindings), not OpenBao KV.  
2. **Go CDK Keeper is the KEK portability layer** (file/local + cloud KMS + optional transit).  
3. **File/blob ciphertext storage is in scope**, not deferred forever.  
4. **MCP sandboxes:** Path A (`call_http`) + Path B (egress proxy); no plaintext in Execute.  
5. **Hermes / long-lived agent pods:** out of scope here.  
6. **OpenBao Agent Injector:** rejected for MCP runners.

---

## 14. Open questions (resolve before W4/W5 code)

1. HTTPS MITM CA distribution on Docker operator vs k8s only for Path B first?  
2. Exact RBAC: is `secrets.manage` admin-only or delegated to a “secret owner” role?  
3. Multi-tenant later: namespace vault by org — single-tenant schema first?  
4. Max secret size (recommend 8 KiB plaintext)?  

Recommended defaults: (1) k8s Path B first, Docker Path A only until CA story exists; (2) admin-only; (3) single-tenant; (4) 8 KiB.

---

## 15. References

- Go CDK secrets how-to: https://gocloud.dev/howto/secrets/  
- Go CDK blob: https://gocloud.dev/howto/blob/  
- [`CRYPTO_POLICY.md`](CRYPTO_POLICY.md) — current WSE1/WSE2  
- [`SANDBOX_ADMIN.md`](SANDBOX_ADMIN.md) — helpers + deferred egress allowlist  
- Private corpus: `PLAN_CREDENTIAL_EGRESS_VAULT.md`, `INFORME_SOKAI_COSMOS_VS_GRATIAMESH.md` (pattern inspiration only)
