# Technical implementation: Microsoft 365 / SharePoint knowledge

> **Project:** GratiaMesh v2  
> **Date:** 2026-06-05 (consolidated review)  
> **Status:** MVP implemented — migration `00024`, sync/probe/UI  
> **Related:** [`KNOWLEDGE_SOURCES_PLAN.md`](KNOWLEDGE_SOURCES_PLAN.md), [`STATUS.md`](../STATUS.md)

---

## 1. Executive summary

This document defines **`microsoft365`** knowledge collections in GratiaMesh v2 to sync documents from **SharePoint document libraries** via **Microsoft Graph API** (app-only / client credentials).

### MVP scope (confirmed)

| Included | Excluded |
|----------|----------|
| SharePoint **document libraries** (`/sites/{id}/drive`) | SharePoint **lists**, **site pages**, wikis |
| App-only auth (`Sites.Read.All` + `Files.Read.All`) | OneDrive **Personal** (requires delegated OAuth) |
| Inline credentials or reusable datasource | Export Graph a texto (`?format=pdf`); Tika parsea binarios |
| Pre-create probe with file sample | Datasource probe (`POST /datasources/{id}/probe`) — phase 2 |
| Sync manual + schedule (`sync_schedule`) | Incremental delta query — phase 2 |
| Dedup by extension/MIME in list | Dedup by `eTag` in list — **pending phase 2** |

### Objectives

| Objective | Description |
|----------|-------------|
| Connection | Configure Azure AD credentials (inline or reusable datasource) |
| Probe | Validate connectivity and list file sample before creating the collection |
| Sync | Import documents from a SharePoint folder with pattern filter |
| Schedule | Schedule periodic updates (`sync_schedule` / `next_sync_at`) |
| Indexing | Existing pipeline: Tika → chunk (800/100) → Bifrost embed → **pgvector** |

### Design decisions (confirmed)

| Decision | Choice | Rationale |
|----------|----------|--------|
| API | **Microsoft Graph only** | Parity with SofIA `sharepoint-graph`; legacy REST not ported |
| `source_type` | **`microsoft365`** | Aligned with [`KNOWLEDGE_SOURCES_PLAN.md`](KNOWLEDGE_SOURCES_PLAN.md) §7.1; UI label "SharePoint / Microsoft 365" |
| Product naming | **Do not rename to `sharepoint`** | Avoids `if microsoft365 && resource_type==onedrive`; future OneDrive = separate `source_type` or scoped phase 2 |
| Architecture | **2 layers** (datasource + collection) | Gratia flattens datasource + retriever; `folder_path`, `file_pattern`, `recursive` on `gratia.knowledge` |
| Go client | **Direct REST** + manual OAuth | No `msgraph-sdk-go` or `azidentity` in MVP; pattern analogous to `driveclient.go` |
| Inline config | **JSONB** in SQL → `[]byte` in sqlc | Same as `drive_inline_config`, `git_inline_config` |
| Vector store | **pgvector** | Native GratiaMesh architecture |
| Migration | **`00024_knowledge_microsoft365.sql`** `00023` reserved for Graph Memory (`00023_knowledge_graph.sql`) |

### Effort estimate (reference)

| Scenario | Days (~) |
|-----------|----------|
| Full MVP (backend + tests + UI + knowledge probe) | **12–14** |
| Reduced MVP (no DS probe, no E2E tenant, simplified UI) | **~9** |
| Actual implementation (2026-06-05) | ~12 days equivalentes |

---

## 2. Contexto: SofIA vs GratiaMesh

### 2.1 SofIA — current model (Python)

In SofIA, SharePoint **is not a knowledge type**. It is a datasource connector linked to a `file` data retriever:

```mermaid
flowchart LR
  DS["Datasource sharepoint-graph"] --> DR["Data retriever type=file"]
  DR --> KB["Knowledge regular"]
  KB --> RUN["Runner"]
  RUN --> VEC["vector CronJob"]
  VEC --> QD["Qdrant"]
```

**Referencias SofIA:**

| Componente | Archivo |
|------------|---------|
| Graph connector | `libraries/sofia-core/src/sofia_core/knowledge/connector.py` → `SharepointGraphConnector` |
| Schema datasource | `backend/src/schemas/admin/datasource.py` |
| Schema retriever | `backend/src/schemas/admin/dataretriever.py` → `folder_path`, `file_pattern`, `recursive` |
| Runner sync | `libraries/sofia-core/src/sofia_core/knowledge/runner.py` |

**SofIA flow:** datasource `sharepoint-graph` → knowledge + retriever `file` → CronJob sync → download to `/tmp` → Qdrant.

SofIA **only indexes document libraries** (`_get_drive_id` + `children`); not lists or site pages.

### 2.2 GratiaMesh — current state

| Source | `source_type` | Probe | Sync worker | Schedule | Vector |
|--------|---------------|-------|-------------|----------|--------|
| Upload manual | `files` | — | direct upload | — | pgvector |
| S3 / MinIO | `s3` | `s3-probe` | `SyncKnowledgeS3Job` | ticker 60s | pgvector |
| Google Drive | `drive` | `drive-probe` | `SyncKnowledgeDriveJob` | ticker 60s | pgvector |
| Git | `git` | `git-probe` | `SyncKnowledgeGitJob` | ticker 60s | pgvector |
| Web crawl | `web` | `web-probe` | `SyncKnowledgeWebJob` | ticker 60s | pgvector |
| RSS/Atom | `rss` | `rss-probe` | `SyncKnowledgeRSSJob` | manual | pgvector |
| **Microsoft 365** | `microsoft365` | ✅ `microsoft365-probe` | ✅ `SyncKnowledgeMicrosoft365Job` | ✅ ticker 60s | pgvector |

**Reference pattern:** `internal/knowledgesvc/drivesync_run.go` — phases `list → tombstone → finalize`, index lock, stable `source_uri`, `IngestKnowledgeDocumentJob` per document.

---

## 3. Azure AD requirements

### 3.1 Application permissions

La app registration must use **Application permissions** (app-only, sin usuario interactivo):

| Graph permission | Type | Use |
|---------------|------|-----|
| `Sites.Read.All` | Application | Resolve site ID and access libraries |
| `Files.Read.All` | Application | List and download drive files |

> **Admin consent required** in the customer tenant.

### 3.2 Step-by-step configuration

1. **Azure Portal** → Microsoft Entra ID → App registrations → New registration
2. Name: `GratiaMesh-SharePoint-Reader` (or customer convention)
3. Supported account types: *Single tenant* (typical enterprise)
4. **Certificates & secrets** → New client secret → copy value (visible only once)
5. **API permissions** → Microsoft Graph → Application permissions: `Sites.Read.All`, `Files.Read.All`
6. **Grant admin consent**
7. Anotar: **Tenant ID**, **Client ID**, **Client Secret**

### 3.3 SharePoint site identification

| Campo Gratia | Ejemplo | Notes |
|--------------|---------|-------|
| `site_hostname` (en inline config / datasource) | `empresa.sharepoint.com` | Hostname only, without `https://` |
| `site_path` | `/sites/recursoshumanos` | Prefix `/`; default `/` for site root |
| `microsoft365_site_id` (columna knowledge) | UUID Graph | Resolved on probe/first sync; **immutable**; used in API calls |
| `microsoft365_drive_id` (columna knowledge) | `b!…` | Default site drive; cached on knowledge |

**Lookup Graph:** `GET /sites/{hostname}:{site_path}`  
Ejemplo: `GET /sites/empresa.sharepoint.com:/sites/recursoshumanos`

Do not store `site_url` as lookup key (URLs change when sites are renamed). Use `site_hostname` + `site_path` for human configuration and `site_id`/`drive_id` for API.

### 3.4 `folder_path` semantics

Portado de SofIA `SharepointGraphConnector._get_folder_item_id`:

| Value | Graph resolution |
|-------|------------------|
| `root`, `/`, `.`, empty | Default site drive root |
| `HR/Policies` (relative) | `GET /drives/{driveId}/root:/HR/Policies:` |
| `/sites/mysite/Documentos compartidos/HR` (absolute) | Recommended if relative fails |

> In Spanish libraries the name is often `Documentos compartidos` instead of `Shared Documents`.

### 3.5 Secret rotation and security at rest

- Rotar `client_secret` cada 12 meses (Microsoft recommendation)
- Gratia allows updating via `PUT /api/v1/knowledge/{id}` o `PUT /api/v1/datasources/{id}`
- Secret **never** returned on GET: handlers expose `microsoft365_inline_has_secret: true` and clear `client_secret` (Drive/S3/Git pattern)
- **Encryption at rest:** los `*_inline_config` se almacenan en plaintext in PostgreSQL; la seguridad depends on volume/storage encryption in production. Per-column encryption with `BIFROST_ENCRYPTION_KEY` (like Bifrost) is cross-cutting tech debt (~3 days, all sources).

---

## 4. Data model

### 4.1 Migration `00024_knowledge_microsoft365.sql`

> **Note:** `00023` = Graph Memory. M365 usa **`00024`**.

```sql
-- +goose Up (extracto)
ALTER TABLE gratia.knowledge
    ADD CONSTRAINT knowledge_source_type_check
        CHECK (source_type IN (
            'files', 's3', 'drive', 'git', 'web', 'rss', 'graph', 'microsoft365'
        ));

ALTER TABLE gratia.knowledge
    ADD COLUMN IF NOT EXISTS microsoft365_connection_mode TEXT
        CHECK (microsoft365_connection_mode IS NULL OR microsoft365_connection_mode IN (
            'external_datasource', 'external_inline'
        )),
    ADD COLUMN IF NOT EXISTS microsoft365_inline_config JSONB,
    ADD COLUMN IF NOT EXISTS microsoft365_folder_path TEXT,
    ADD COLUMN IF NOT EXISTS microsoft365_file_pattern TEXT NOT NULL DEFAULT '*',
    ADD COLUMN IF NOT EXISTS microsoft365_recursive BOOL NOT NULL DEFAULT true,
    ADD COLUMN IF NOT EXISTS microsoft365_last_delta_token TEXT,
    ADD COLUMN IF NOT EXISTS microsoft365_site_id TEXT,
    ADD COLUMN IF NOT EXISTS microsoft365_drive_id TEXT;

INSERT INTO gratia.background_job_kind_policy (kind, description) VALUES
    ('SyncKnowledgeMicrosoft365Job', 'Microsoft 365 SharePoint sync list/enqueue/tombstone/finalize')
ON CONFLICT (kind) DO NOTHING;
```

**Decisiones de schema:**

| Topic | Decision |
|------|----------|
| `microsoft365_inline_config` | JSONB (sqlc → `[]byte`); consistente con Drive/Git |
| `datasources_kind_check` | **Not extended in 00024**; validation in Go (`microsoft365connection.go` requires `kind=microsoft365`) |
| `source_etag` en `knowledge_documents` | **Pendiente fase 2** — dedup eTag no implementado en MVP |
| `microsoft365_last_delta_token` | Columna nullable incluida; reservada para delta query fase 2 |

### 4.2 Schema JSON: `microsoft365_inline_config`

```json
{
  "tenant_id": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "client_id": "b2c3d4e5-f6a7-8901-bcde-f12345678901",
  "client_secret": "s3cr3t~value-from-azure-portal",
  "site_hostname": "empresa.sharepoint.com",
  "site_path": "/sites/recursoshumanos"
}
```

**Validation (Go):** UUIDs for tenant/client; non-empty secret; hostname without protocol or path; `site_path` with `/` prefix.

### 4.3 Datasource `kind=microsoft365`

Mismo JSON en `gratia.datasources.config`. Allows reusing credentials across collections (Drive pattern). UI CRUD; **datasource probe deferred to phase 2** (knowledge probe is more useful: validates folder + sample).

### 4.4 Identidad de documentos: `source_uri`

```text
microsoft365-inline:{knowledgeId}:{driveItemId}
microsoft365-datasource:{datasourceId}:{driveItemId}
```

- `driveItemId`: ID estable en Graph (no cambia al renombrar/mover dentro del drive)
- No incluir `drive_id` ni `site_id` en el URI; se resuelven desde el registro `knowledge`
- Metadata en documento: `file_name`, `content_type`, `file_size`, `web_url` (si disponible)

### 4.5 Formatos indexables

Extension via `IsSyncableKey` **or** MIME when extension missing (`IsSyncableMicrosoft365Item`):

```
.txt, .md, .markdown, .pdf, .json, .html, .htm, .docx
application/pdf, text/plain, text/markdown, application/json,
text/html, application/vnd.openxmlformats-officedocument.wordprocessingml.document
```

Filtro adicional por `microsoft365_file_pattern` (glob, ej. `*.pdf` o `*`).

---

## 5. Architecture

### 5.1 Diagrama general

```mermaid
flowchart TD
  UI["knowledge.astro"] --> Probe["POST /knowledge/microsoft365-probe"]
  UI --> Create["POST /knowledge source_type=microsoft365"]
  Create --> DB["gratia.knowledge"]
  Sched["schedule_microsoft365.go ticker 60s"] --> Enq["Enqueue SyncKnowledgeMicrosoft365Job"]
  Manual["POST /knowledge/id/sync-microsoft365"] --> Enq
  Enq --> List["Fase list: Graph children paginado"]
  List --> Docs["Create/update knowledge_documents"]
  Docs --> Ingest["IngestKnowledgeDocumentJob"]
  Ingest --> Tika["Apache Tika"]
  Tika --> Chunk["chunk 800/100"]
  Chunk --> Embed["Bifrost embeddings"]
  Embed --> PG["gratia.chunk_embeddings pgvector"]
  List --> Tomb["Fase tombstone"]
  Tomb --> Final["finalize: reindex + next_sync_at"]
```

### 5.2 Fases del sync job

Copy of `drivesync_run.go` pattern:

| Phase | Description |
|------|-------------|
| `list` | Resolve site → drive → folder; BFS if `recursive=true`; `@odata.nextLink` pagination; create docs; enqueue ingest |
| `tombstone` | Delete documents whose `source_uri` is not in `seenItemIDs` |
| `finalize` | `finalizeKnowledgeIndexRun`, `last_synced_at`, `next_sync_at` |

**Index lock owner:** `microsoft365_sync` (`IndexOwnerMicrosoft365Sync`).

**Limits:** `appsettings.ResolveKnowledgeSyncLimits` (`MaxEnqueue`, `EnqueueBatch`, `MaxPending`).

**Download:** **8 MB** limit per file (`io.LimitReader`); larger files skipped in list or fail on download.

### 5.3 Counter semantics (`SyncMicrosoft365Result`)

| Campo | Significado |
|-------|-------------|
| `skipped` | Archivos que no pasan filtro (formato/MIME/pattern) |
| `skipped_over_limit` | `MaxEnqueue` limit reached |
| `errors` | Fallos Graph o encolado de jobs durante sync |
| `enqueued` / `imported` | Jobs de ingest encolados en esta fase |
| `tombstoned` | Documentos eliminados en fase tombstone |

Los fallos de ingest **posteriores** al sync se reflejan en `knowledge_documents.error_count`, no en el resultado del sync.

---

## 6. Microsoft Graph client (Go)

### 6.1 Auth (MVP)

OAuth2 **client_credentials** manual — sin `azidentity`:

```
POST https://login.microsoftonline.com/{tenant}/oauth2/v2.0/token
Content-Type: application/x-www-form-urlencoded

client_id=...&client_secret=...&scope=https://graph.microsoft.com/.default&grant_type=client_credentials
```

Cachear `access_token` hasta `expires_in - 60s`. Migrar a `azidentity` solo si se necesita Managed Identity o cert auth.

### 6.2 Archivos implementados

| Archivo | Responsabilidad |
|---------|-----------------|
| `microsoft365config.go` | Structs, parse JSON, validation, `IsSyncableMicrosoft365Item` |
| `microsoft365connection.go` | `ResolveMicrosoft365Connection` (inline / datasource) |
| `microsoft365client.go` | Auth, site/drive resolve, list, download, 429 + Retry-After |
| `microsoft365probe.go` | Pre-create probe; persists `site_id`/`drive_id` |
| `microsoft365sync.go` | `EnqueueKnowledgeMicrosoft365Sync` |
| `microsoft365sync_run.go` | list/tombstone/finalize orchestration |
| `microsoft365display.go` | Display location + GET redaction |
| `extract.go` | `LoadDocumentBytesFromMicrosoft365` |
| `jobs/schedule_microsoft365.go` | Ticker 60s |
| `jobs/worker_sync_microsoft365.go` | Worker background job |

### 6.3 Endpoints Graph (MVP)

| Operation | Method | Endpoint |
|-----------|--------|----------|
| Token | POST | `https://login.microsoftonline.com/{tenant}/oauth2/v2.0/token` |
| Resolver site | GET | `/sites/{hostname}:{site_path}` |
| Drive default | GET | `/sites/{siteId}/drive` |
| Resolver carpeta | GET | `/drives/{driveId}/root:/{path}:` |
| Listar hijos | GET | `/drives/{driveId}/items/{folderId}/children` |
| Descargar | GET | `/drives/{driveId}/items/{itemId}/content` |

### 6.4 Rate limiting

Priorizar header **`Retry-After`** en respuestas 429; fallback exponencial (portado de SofIA `SharepointGraphConnector._retry_with_backoff`).

### 6.5 Dedup incremental

| Capa | Estado MVP | Fase 2 |
|------|------------|--------|
| Skip by extension/MIME/size in `list` | ✅ | — |
| Skip por `eTag`/`lastModifiedDateTime` | ❌ pendiente | Columnas `source_etag`, `source_modified_at` en `knowledge_documents` |
| Delta query | ❌ | `microsoft365_last_delta_token` |

> **Shared debt:** Drive/S3 also do not dedupe by eTag today; M365 is more sensitive to Graph throttling. Prioritize eTag in phase 2.

---

## 7. REST API

### 7.1 Endpoints

| Method | Path | Status |
|--------|------|--------|
| POST | `/api/v1/knowledge/microsoft365-probe` | ✅ |
| POST | `/api/v1/knowledge/{id}/sync-microsoft365` | ✅ |
| POST | `/api/v1/knowledge` | ✅ `source_type=microsoft365` validation |
| PUT | `/api/v1/knowledge/{id}` | ✅ folder_path, pattern, schedule |
| POST | `/api/v1/datasources/{id}/probe` (`kind=microsoft365`) | ⏳ fase 2 |

### 7.2 Request: create collection

```json
{
  "name": "Manuales HR SharePoint",
  "source_type": "microsoft365",
  "embedding_llm_id": "uuid-del-modelo-embeddings",
  "microsoft365_connection_mode": "external_inline",
  "microsoft365_inline_config": {
    "tenant_id": "...",
    "client_id": "...",
    "client_secret": "...",
    "site_hostname": "empresa.sharepoint.com",
    "site_path": "/sites/recursoshumanos"
  },
  "microsoft365_folder_path": "Documentos compartidos/Politicas",
  "microsoft365_file_pattern": "*",
  "microsoft365_recursive": true,
  "sync_schedule": "1h"
}
```

### 7.3 Schedule presets

Reuse `sync_schedule.go`: `(empty)` manual · `2m` · `15m` · `1h` · `6h` · `24h`.

Ticker: `ScheduleKnowledgeMicrosoft365SyncEvery(ctx, q, 60*time.Second)` en `server.go`.

---

## 8. UI

### 8.1 `knowledge.astro` — create collection

Bloque `create-microsoft365-fields` con probe integrado:

| Campo UI | API field |
|----------|-----------|
| Source type | `microsoft365` (label: "SharePoint / Microsoft 365") |
| Connection mode | `microsoft365_connection_mode` |
| Tenant / Client / Secret | `microsoft365_inline_config.*` |
| Site hostname / path | `microsoft365_inline_config.site_hostname` / `site_path` |
| Datasource selector | `datasource_id` (`kind=microsoft365`) |
| Folder path / pattern / recursive | `microsoft365_folder_path`, `microsoft365_file_pattern`, `microsoft365_recursive` |
| Sync schedule | `sync_schedule` |
| Test connection | → `microsoft365-probe` |

**UX recomendada (mejora futura):** wizard de 3 pasos — (1) credenciales, (2) site, (3) library + folder. MVP actual: formulario single con probe (paridad funcional, menos guiado).

### 8.2 Collection detail

Sync KPIs, **Sync now** button, progress bar, index run history.

### 8.3 `datasources.astro`

CRUD `kind=microsoft365` (credentials + site). No probe button in MVP.

---

## 9. SofIA → Gratia mapping

| SofIA | Gratia | Notes |
|-------|--------|-------|
| Datasource `sharepoint-graph` | `kind=microsoft365` + inline config | Graph API |
| Retriever `folder_path` | `microsoft365_folder_path` | Columna knowledge |
| Retriever `file_pattern` | `microsoft365_file_pattern` | Default `*` |
| Retriever `recursive` | `microsoft365_recursive` | Default `true` |
| Cron daily/weekly/monthly | `sync_schedule` granular | `2m`…`24h` |
| Qdrant | pgvector | `chunk_embeddings` |
| Probe on create DS | Dedicated knowledge probe | More useful (folder + sample) |

**No portar:** REST legacy `sharepoint`, modelo `data_retriever` separado para files.

---

## 10. Error handling

| Graph code | User message | Action |
|--------------|-----------------|--------|
| 401 | Invalid credentials or expired secret | Verificar tenant/client/secret |
| 403 | Insufficient permissions. Grant admin consent | Azure Portal → API permissions |
| 404 (folder) | Folder not found. Use full path from site root | Sugerir path completo |
| 404 (site) | SharePoint site not found. Verify hostname and site_path | Verificar URL del site |
| 429 | Rate limited. Retrying automatically | Retry-After + backoff |
| 5xx | Microsoft Graph temporarily unavailable | Requeue job |

---

## 11. Sync algorithm (pseudocode)

```
function RunMicrosoft365Sync(args):
    conn = ResolveMicrosoft365Connection(knowledge)
    client = NewGraphClient(conn)
    siteID, driveID = resolveOrLoadCached(knowledge.microsoft365_site_id, microsoft365_drive_id)
    folderID = client.ResolveFolder(driveID, knowledge.FolderPath)

    queue = [folderID]; seenItemIDs = args.SeenItemIDs

    while queue not empty AND enqueued < MaxEnqueue:
        for page in client.ListChildren(driveID, currentFolder):
            for item in page.Items:
                if item.IsFolder AND recursive: queue.push(item.ID); continue
                if not MatchPattern OR not IsSyncableItem: skipped++; continue
                if item.Size > maxDownloadBytes: skipped++; continue

                sourceURI = BuildSourceURI(conn, item.ID)
                seenItemIDs.add(item.ID)

                existing = FindDocumentBySourceURI(sourceURI)
                // Fase 2: if existing.SourceEtag == item.ETag: continue

                UpsertKnowledgeDocument(...); EnqueueIngestJob(docID)

    if more pages OR queue not empty: RequeueJob; return
    args.Phase = "tombstone"; EnqueueJob(args)
```

---

## 12. Vector indexing

```
IngestKnowledgeDocumentJob
  → extract.go: LoadDocumentBytesFromMicrosoft365 (Graph download, max 8 MB, LimitReader)
  → Tika: extraer texto de .docx/.pdf/… (binarios Office, no export Graph)
  → reindex.go: chunk 800/100
  → embedding → pgvector
```

**Search:** `POST /knowledge/{id}/search` — hybrid RRF. **Agent RAG:** unchanged.

---

## 13. Tests

| Tipo | Archivo | Criterio |
|------|---------|----------|
| Unit config | `microsoft365config_test.go` | hostname, glob, MIME fallback |
| Unit client | `microsoft365client_test.go` | mock HTTP: token, pagination, 429 |
| Unit sync/probe | `*_test.go` | tombstone, requeue |
| CI | `make test` | **Sin tenant M365 real** (httptest mocks) |
| Manual integration | optional env vars | `MICROSOFT365_TEST_TENANT`, `_CLIENT_ID`, `_CLIENT_SECRET`; `t.Skip()` if absent |

Document development tenant in `CONTRIBUTING.md` (phase 2).

---

## 14. Implementation checklist

### Nuevos archivos

- [x] `migrations/00024_knowledge_microsoft365.sql`
- [x] `internal/knowledgesvc/microsoft365config.go`
- [x] `internal/knowledgesvc/microsoft365connection.go`
- [x] `internal/knowledgesvc/microsoft365client.go`
- [x] `internal/knowledgesvc/microsoft365probe.go`
- [x] `internal/knowledgesvc/microsoft365sync.go`
- [x] `internal/knowledgesvc/microsoft365sync_run.go`
- [x] `internal/knowledgesvc/microsoft365display.go`
- [x] `internal/jobs/schedule_microsoft365.go`
- [x] `internal/jobs/worker_sync_microsoft365.go`
- [ ] `internal/datasources/microsoft365_probe.go` — fase 2

### Archivos modificados

- [x] `queries/knowledge.sql` — CRUD + `ListKnowledgeDueForMicrosoft365Sync`
- [x] `handlers/knowledge_collections.go` — create, probe, sync, secret redaction
- [x] `server/routes_knowledge.go` — rutas probe/sync
- [x] `server/server.go` — ticker schedule
- [x] `knowledgesvc/extract.go` — download path
- [x] `knowledgesvc/index_lock.go` — `IndexOwnerMicrosoft365Sync`
- [x] `internal/jobs/runner.go` — worker kind
- [x] `gratia-frontend/src/pages/knowledge.astro`
- [ ] `gratia-frontend/src/pages/datasources.astro` — probe DS (fase 2)
- [ ] `docs/KNOWLEDGE_SOURCES_PLAN.md` — estado implementado
- [ ] `STATUS.md` — feature matrix

---

## 15. Acceptance criteria (Definition of Done)

- [x] Create `microsoft365` collection with inline or datasource credentials
- [x] Probe devuelve sample de archivos antes de crear
- [x] Sync manual importa `.pdf`, `.docx`, `.txt`, `.md`, `.html`, `.json`
- [x] `1h` schedule runs automatic sync
- [x] Documentos buscables via `POST /knowledge/{id}/search`
- [x] Tombstone elimina docs borrados en SharePoint
- [x] `client_secret` enmascarado en respuestas API
- [x] Tests unitarios pasan con `make test`
- [x] UI funcional en `/knowledge`

---

## 16. Phase 2 roadmap

| Feature | Description | Effort |
|---------|-------------|----------|
| **Dedup eTag** | `source_etag` + `source_modified_at` en `knowledge_documents`; skip ingest if unchanged | +1 day |
| **Delta query** | `microsoft365_last_delta_token` | +2 days |
| **Probe datasource** | `POST /datasources/{id}/probe` para `kind=microsoft365` | +0.5 days |
| **OneDrive for Business** | `/users/{id}/drive` tenant-wide; App-only | +3–5 days |
| **OneDrive Personal** | OAuth delegado + `user_microsoft365_tokens` | **Out of scope** (+5–7 days) |
| **ACL tags** | Metadata desde permisos Graph; filtrado retrieval | +3 days (Enterprise) |
| **3-step wizard UI** | Site picker + library selector | +1 day |
| **Cifrado inline configs** | Todas las fuentes, no solo M365 | ~3 days transversal |
| **Retrofit eTag** | Drive/S3/Git sync | +1 day |

### Suggested prioritization (if resource conflict)

1. **Dedup eTag** — reduce carga Graph y jobs (mayor ROI operativo)
2. **Delta query** — listados incrementales eficientes
3. **Probe datasource** — solo si hay demanda de reutilizar credenciales sin crear knowledge

Graph Memory (`00023`) puede implementarse en paralelo; no compite con M365 tras usar `00024`.

---

## 17. References

| Resource | Location |
|---------|-----------|
| Conector Graph SofIA | `libraries/sofia-core/src/sofia_core/knowledge/connector.py` |
| Gratia Drive sync (pattern) | `gratia-backend/internal/knowledgesvc/drivesync_run.go` |
| Cliente M365 Gratia | `gratia-backend/internal/knowledgesvc/microsoft365client.go` |
| Migration | `gratia-backend/migrations/00024_knowledge_microsoft365.sql` |
| Plan fuentes knowledge | `docs/KNOWLEDGE_SOURCES_PLAN.md` |
| Microsoft Graph Sites API | https://learn.microsoft.com/en-us/graph/api/resources/sharepoint |
| Microsoft Graph DriveItems | https://learn.microsoft.com/en-us/graph/api/resources/driveitem |
| App-only auth | https://learn.microsoft.com/en-us/graph/auth-v2-service |
