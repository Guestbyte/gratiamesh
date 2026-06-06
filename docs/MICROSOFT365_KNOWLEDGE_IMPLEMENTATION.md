# Implementación técnica: Knowledge Microsoft 365 / SharePoint

> **Proyecto:** GratiaMesh v2  
> **Fecha:** 2026-06-05 (revisión consolidada)  
> **Estado:** MVP implementado — migración `00024`, sync/probe/UI  
> **Relacionado:** [`KNOWLEDGE_SOURCES_PLAN.md`](KNOWLEDGE_SOURCES_PLAN.md), [`STATUS.md`](../STATUS.md)

---

## 1. Resumen ejecutivo

Este documento define la implementación de colecciones knowledge de tipo **`microsoft365`** en GratiaMesh v2 para sincronizar documentos desde **SharePoint document libraries** mediante **Microsoft Graph API** (app-only / client credentials).

### Alcance MVP (confirmado)

| Incluido | Excluido |
|----------|----------|
| SharePoint **document libraries** (`/sites/{id}/drive`) | SharePoint **lists**, **site pages**, wikis |
| App-only auth (`Sites.Read.All` + `Files.Read.All`) | OneDrive **Personal** (requiere OAuth delegado) |
| Credenciales inline o datasource reutilizable | Export Graph a texto (`?format=pdf`); Tika parsea binarios |
| Probe pre-creación con sample de archivos | Probe de datasource (`POST /datasources/{id}/probe`) — fase 2 |
| Sync manual + schedule (`sync_schedule`) | Delta query incremental — fase 2 |
| Dedup por extensión/MIME en list | Dedup por `eTag` en list — **pendiente fase 2** |

### Objetivos

| Objetivo | Descripción |
|----------|-------------|
| Conexión | Configurar credenciales Azure AD (inline o datasource reutilizable) |
| Probe | Validar conectividad y listar muestra de archivos antes de crear la colección |
| Sync | Importar documentos desde una carpeta SharePoint con filtro de patrones |
| Schedule | Programar actualizaciones periódicas (`sync_schedule` / `next_sync_at`) |
| Indexación | Pipeline existente: Tika → chunk (800/100) → Bifrost embed → **pgvector** |

### Decisiones de diseño (confirmadas)

| Decisión | Elección | Motivo |
|----------|----------|--------|
| API | **Microsoft Graph only** | Paridad con `sharepoint-graph` de SofIA; REST legacy no se porta |
| `source_type` | **`microsoft365`** | Alineado con [`KNOWLEDGE_SOURCES_PLAN.md`](KNOWLEDGE_SOURCES_PLAN.md) §7.1; UI label "SharePoint / Microsoft 365" |
| Nomenclatura producto | **No renombrar a `sharepoint`** | Evita `if microsoft365 && resource_type==onedrive`; OneDrive futuro = `source_type` separado o fase 2 acotada |
| Arquitectura | **2 capas** (datasource + collection) | Gratia aplana datasource + retriever; `folder_path`, `file_pattern`, `recursive` en `gratia.knowledge` |
| Cliente Go | **REST directo** + OAuth manual | Sin `msgraph-sdk-go` ni `azidentity` en MVP; patrón análogo a `driveclient.go` |
| Inline config | **JSONB** en SQL → `[]byte` en sqlc | Igual que `drive_inline_config`, `git_inline_config` |
| Vector store | **pgvector** | Arquitectura nativa GratiaMesh |
| Migración | **`00024_knowledge_microsoft365.sql`** | `00023` reservado por Graph Memory (`00023_knowledge_graph.sql`) |

### Estimación de esfuerzo (referencia)

| Escenario | Días (~) |
|-----------|----------|
| MVP completo (backend + tests + UI + probe knowledge) | **12–14** |
| MVP reducido (sin probe DS, sin E2E tenant, UI simplificada) | **~9** |
| Implementación real (2026-06-05) | ~12 días equivalentes |

---

## 2. Contexto: SofIA vs GratiaMesh

### 2.1 SofIA — modelo actual (Python)

En SofIA, SharePoint **no es un knowledge type**. Es un conector de datasource enlazado a un data retriever de tipo `file`:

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
| Conector Graph | `libraries/sofia-core/src/sofia_core/knowledge/connector.py` → `SharepointGraphConnector` |
| Schema datasource | `backend/src/schemas/admin/datasource.py` |
| Schema retriever | `backend/src/schemas/admin/dataretriever.py` → `folder_path`, `file_pattern`, `recursive` |
| Runner sync | `libraries/sofia-core/src/sofia_core/knowledge/runner.py` |

**Flujo SofIA:** datasource `sharepoint-graph` → knowledge + retriever `file` → CronJob sync → descarga a `/tmp` → Qdrant.

SofIA **solo indexa document libraries** (`_get_drive_id` + `children`); no listas ni site pages.

### 2.2 GratiaMesh — estado actual

| Fuente | `source_type` | Probe | Sync worker | Schedule | Vector |
|--------|---------------|-------|-------------|----------|--------|
| Upload manual | `files` | — | upload directo | — | pgvector |
| S3 / MinIO | `s3` | `s3-probe` | `SyncKnowledgeS3Job` | ticker 60s | pgvector |
| Google Drive | `drive` | `drive-probe` | `SyncKnowledgeDriveJob` | ticker 60s | pgvector |
| Git | `git` | `git-probe` | `SyncKnowledgeGitJob` | ticker 60s | pgvector |
| Web crawl | `web` | `web-probe` | `SyncKnowledgeWebJob` | ticker 60s | pgvector |
| RSS/Atom | `rss` | `rss-probe` | `SyncKnowledgeRSSJob` | manual | pgvector |
| **Microsoft 365** | `microsoft365` | ✅ `microsoft365-probe` | ✅ `SyncKnowledgeMicrosoft365Job` | ✅ ticker 60s | pgvector |

**Patrón de referencia:** `internal/knowledgesvc/drivesync_run.go` — fases `list → tombstone → finalize`, index lock, `source_uri` estable, `IngestKnowledgeDocumentJob` por documento.

---

## 3. Requisitos Azure AD

### 3.1 Permisos de aplicación

La app registration debe usar **Application permissions** (app-only, sin usuario interactivo):

| Permiso Graph | Tipo | Uso |
|---------------|------|-----|
| `Sites.Read.All` | Application | Resolver site ID y acceder a bibliotecas |
| `Files.Read.All` | Application | Listar y descargar archivos del drive |

> **Admin consent obligatorio** en el tenant del cliente.

### 3.2 Configuración paso a paso

1. **Azure Portal** → Microsoft Entra ID → App registrations → New registration
2. Nombre: `GratiaMesh-SharePoint-Reader` (o convención del cliente)
3. Supported account types: *Single tenant* (típico enterprise)
4. **Certificates & secrets** → New client secret → copiar valor (solo visible una vez)
5. **API permissions** → Microsoft Graph → Application permissions: `Sites.Read.All`, `Files.Read.All`
6. **Grant admin consent**
7. Anotar: **Tenant ID**, **Client ID**, **Client Secret**

### 3.3 Identificación del site SharePoint

| Campo Gratia | Ejemplo | Notas |
|--------------|---------|-------|
| `site_hostname` (en inline config / datasource) | `empresa.sharepoint.com` | Solo hostname, sin `https://` |
| `site_path` | `/sites/recursoshumanos` | Prefijo `/`; default `/` para site raíz |
| `microsoft365_site_id` (columna knowledge) | UUID Graph | Resuelto en probe/primer sync; **inmutable**; usado en llamadas API |
| `microsoft365_drive_id` (columna knowledge) | `b!…` | Drive por defecto del site; cacheado en knowledge |

**Lookup Graph:** `GET /sites/{hostname}:{site_path}`  
Ejemplo: `GET /sites/empresa.sharepoint.com:/sites/recursoshumanos`

No almacenar `site_url` como clave de lookup (URLs cambian al renombrar sites). Usar `site_hostname` + `site_path` para configuración humana y `site_id`/`drive_id` para API.

### 3.4 Semántica de `folder_path`

Portado de SofIA `SharepointGraphConnector._get_folder_item_id`:

| Valor | Resolución Graph |
|-------|------------------|
| `root`, `/`, `.`, vacío | Raíz del drive por defecto del site |
| `HR/Policies` (relativo) | `GET /drives/{driveId}/root:/HR/Policies:` |
| `/sites/mysite/Documentos compartidos/HR` (completo) | Recomendado si el relativo falla |

> En bibliotecas en español el nombre suele ser `Documentos compartidos` en lugar de `Shared Documents`.

### 3.5 Rotación de secretos y seguridad en reposo

- Rotar `client_secret` cada 12 meses (recomendación Microsoft)
- Gratia permite actualizar vía `PUT /api/v1/knowledge/{id}` o `PUT /api/v1/datasources/{id}`
- El secret **nunca** se devuelve en GET: handlers exponen `microsoft365_inline_has_secret: true` y vacían `client_secret` (patrón Drive/S3/Git)
- **Cifrado en reposo:** los `*_inline_config` se almacenan en texto plano en PostgreSQL; la seguridad depende del cifrado de volumen/storage en producción. Cifrado por columna con `BIFROST_ENCRYPTION_KEY` (como Bifrost) es deuda técnica transversal (~3 días, todas las fuentes).

---

## 4. Modelo de datos

### 4.1 Migración `00024_knowledge_microsoft365.sql`

> **Nota:** `00023` = Graph Memory. M365 usa **`00024`**.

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

| Tema | Decisión |
|------|----------|
| `microsoft365_inline_config` | JSONB (sqlc → `[]byte`); consistente con Drive/Git |
| `datasources_kind_check` | **No ampliado en 00024**; validación en Go (`microsoft365connection.go` exige `kind=microsoft365`) |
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

**Validación (Go):** UUIDs para tenant/client; secret no vacío; hostname sin protocolo ni path; `site_path` con prefijo `/`.

### 4.3 Datasource `kind=microsoft365`

Mismo JSON en `gratia.datasources.config`. Permite reutilizar credenciales entre colecciones (patrón Drive). CRUD en UI; **probe de datasource diferido a fase 2** (el probe de knowledge es más útil: valida folder + sample).

### 4.4 Identidad de documentos: `source_uri`

```text
microsoft365-inline:{knowledgeId}:{driveItemId}
microsoft365-datasource:{datasourceId}:{driveItemId}
```

- `driveItemId`: ID estable en Graph (no cambia al renombrar/mover dentro del drive)
- No incluir `drive_id` ni `site_id` en el URI; se resuelven desde el registro `knowledge`
- Metadata en documento: `file_name`, `content_type`, `file_size`, `web_url` (si disponible)

### 4.5 Formatos indexables

Extensión vía `IsSyncableKey` **o** MIME si la extensión falta (`IsSyncableMicrosoft365Item`):

```
.txt, .md, .markdown, .pdf, .json, .html, .htm, .docx
application/pdf, text/plain, text/markdown, application/json,
text/html, application/vnd.openxmlformats-officedocument.wordprocessingml.document
```

Filtro adicional por `microsoft365_file_pattern` (glob, ej. `*.pdf` o `*`).

---

## 5. Arquitectura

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

Copia del patrón `drivesync_run.go`:

| Fase | Descripción |
|------|-------------|
| `list` | Resolver site → drive → folder; BFS si `recursive=true`; paginación `@odata.nextLink`; crear docs; encolar ingest |
| `tombstone` | Eliminar documentos cuyo `source_uri` no está en `seenItemIDs` |
| `finalize` | `finalizeKnowledgeIndexRun`, `last_synced_at`, `next_sync_at` |

**Index lock owner:** `microsoft365_sync` (`IndexOwnerMicrosoft365Sync`).

**Límites:** `appsettings.ResolveS3SyncLimits` (`MaxEnqueue`, `EnqueueBatch`, `MaxPending`).

**Descarga:** límite **8 MB** por archivo (`io.LimitReader`); archivos mayores se omiten en list o fallan en download.

### 5.3 Semántica de contadores (`SyncMicrosoft365Result`)

| Campo | Significado |
|-------|-------------|
| `skipped` | Archivos que no pasan filtro (formato/MIME/pattern) |
| `skipped_over_limit` | Límite `MaxEnqueue` alcanzado |
| `errors` | Fallos Graph o encolado de jobs durante sync |
| `enqueued` / `imported` | Jobs de ingest encolados en esta fase |
| `tombstoned` | Documentos eliminados en fase tombstone |

Los fallos de ingest **posteriores** al sync se reflejan en `knowledge_documents.error_count`, no en el resultado del sync.

---

## 6. Cliente Microsoft Graph (Go)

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
| `microsoft365config.go` | Structs, parse JSON, validación, `IsSyncableMicrosoft365Item` |
| `microsoft365connection.go` | `ResolveMicrosoft365Connection` (inline / datasource) |
| `microsoft365client.go` | Auth, site/drive resolve, list, download, 429 + Retry-After |
| `microsoft365probe.go` | Probe pre-creación; persiste `site_id`/`drive_id` |
| `microsoft365sync.go` | `EnqueueKnowledgeMicrosoft365Sync` |
| `microsoft365sync_run.go` | Orquestación list/tombstone/finalize |
| `microsoft365display.go` | Display location + redacción GET |
| `extract.go` | `LoadDocumentBytesFromMicrosoft365` |
| `jobs/schedule_microsoft365.go` | Ticker 60s |
| `jobs/worker_sync_microsoft365.go` | Worker background job |

### 6.3 Endpoints Graph (MVP)

| Operación | Método | Endpoint |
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
| Skip por extensión/MIME/tamaño en `list` | ✅ | — |
| Skip por `eTag`/`lastModifiedDateTime` | ❌ pendiente | Columnas `source_etag`, `source_modified_at` en `knowledge_documents` |
| Delta query | ❌ | `microsoft365_last_delta_token` |

> **Deuda compartida:** Drive/S3 tampoco deduplican por eTag hoy; M365 es más sensible por throttling Graph. Priorizar eTag en fase 2.

---

## 7. API REST

### 7.1 Endpoints

| Método | Path | Estado |
|--------|------|--------|
| POST | `/api/v1/knowledge/microsoft365-probe` | ✅ |
| POST | `/api/v1/knowledge/{id}/sync-microsoft365` | ✅ |
| POST | `/api/v1/knowledge` | ✅ validación `source_type=microsoft365` |
| PUT | `/api/v1/knowledge/{id}` | ✅ folder_path, pattern, schedule |
| POST | `/api/v1/datasources/{id}/probe` (`kind=microsoft365`) | ⏳ fase 2 |

### 7.2 Request: crear colección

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

Reutilizar `s3schedule.go`: `(vacío)` manual · `2m` · `15m` · `1h` · `6h` · `24h`.

Ticker: `ScheduleKnowledgeMicrosoft365SyncEvery(ctx, q, 60*time.Second)` en `server.go`.

---

## 8. UI

### 8.1 `knowledge.astro` — crear colección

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

**UX recomendada (mejora futura):** wizard de 3 pasos — (1) credenciales, (2) site, (3) library + folder. MVP actual: formulario único con probe (paridad funcional, menos guiado).

### 8.2 Detalle colección

KPIs sync, botón **Sync now**, barra progreso, historial index runs.

### 8.3 `datasources.astro`

CRUD `kind=microsoft365` (credenciales + site). Sin botón probe en MVP.

---

## 9. Mapeo SofIA → Gratia

| SofIA | Gratia | Notas |
|-------|--------|-------|
| Datasource `sharepoint-graph` | `kind=microsoft365` + inline config | Graph API |
| Retriever `folder_path` | `microsoft365_folder_path` | Columna knowledge |
| Retriever `file_pattern` | `microsoft365_file_pattern` | Default `*` |
| Retriever `recursive` | `microsoft365_recursive` | Default `true` |
| Cron daily/weekly/monthly | `sync_schedule` granular | `2m`…`24h` |
| Qdrant | pgvector | `chunk_embeddings` |
| Probe en create DS | Probe knowledge dedicado | Más útil (folder + sample) |

**No portar:** REST legacy `sharepoint`, modelo `data_retriever` separado para files.

---

## 10. Manejo de errores

| Código Graph | Mensaje usuario | Acción |
|--------------|-----------------|--------|
| 401 | Invalid credentials or expired secret | Verificar tenant/client/secret |
| 403 | Insufficient permissions. Grant admin consent | Azure Portal → API permissions |
| 404 (folder) | Folder not found. Use full path from site root | Sugerir path completo |
| 404 (site) | SharePoint site not found. Verify hostname and site_path | Verificar URL del site |
| 429 | Rate limited. Retrying automatically | Retry-After + backoff |
| 5xx | Microsoft Graph temporarily unavailable | Requeue job |

---

## 11. Algoritmo sync (pseudocódigo)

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

## 12. Indexación vectorial

```
IngestKnowledgeDocumentJob
  → extract.go: LoadDocumentBytesFromMicrosoft365 (Graph download, max 8 MB, LimitReader)
  → Tika: extraer texto de .docx/.pdf/… (binarios Office, no export Graph)
  → reindex.go: chunk 800/100
  → embedding → pgvector
```

**Búsqueda:** `POST /knowledge/{id}/search` — RRF híbrido. **Agent RAG:** sin cambios.

---

## 13. Tests

| Tipo | Archivo | Criterio |
|------|---------|----------|
| Unit config | `microsoft365config_test.go` | hostname, glob, MIME fallback |
| Unit client | `microsoft365client_test.go` | mock HTTP: token, pagination, 429 |
| Unit sync/probe | `*_test.go` | tombstone, requeue |
| CI | `make test` | **Sin tenant M365 real** (httptest mocks) |
| Integración manual | env vars opcionales | `MICROSOFT365_TEST_TENANT`, `_CLIENT_ID`, `_CLIENT_SECRET`; `t.Skip()` si ausentes |

Documentar tenant de desarrollo en `CONTRIBUTING.md` (fase 2).

---

## 14. Checklist de implementación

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
- [x] `handlers/knowledge_collections.go` — create, probe, sync, redacción secret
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

## 15. Criterios de aceptación (Definition of Done)

- [x] Crear colección `microsoft365` con credenciales inline o datasource
- [x] Probe devuelve sample de archivos antes de crear
- [x] Sync manual importa `.pdf`, `.docx`, `.txt`, `.md`, `.html`, `.json`
- [x] Schedule `1h` ejecuta sync automático
- [x] Documentos buscables vía `POST /knowledge/{id}/search`
- [x] Tombstone elimina docs borrados en SharePoint
- [x] `client_secret` enmascarado en respuestas API
- [x] Tests unitarios pasan con `make test`
- [x] UI funcional en `/knowledge`

---

## 16. Roadmap fase 2

| Feature | Descripción | Esfuerzo |
|---------|-------------|----------|
| **Dedup eTag** | `source_etag` + `source_modified_at` en `knowledge_documents`; skip ingest si sin cambios | +1 día |
| **Delta query** | `microsoft365_last_delta_token` | +2 días |
| **Probe datasource** | `POST /datasources/{id}/probe` para `kind=microsoft365` | +0.5 días |
| **OneDrive for Business** | `/users/{id}/drive` tenant-wide; App-only | +3–5 días |
| **OneDrive Personal** | OAuth delegado + `user_microsoft365_tokens` | **Out of scope** (+5–7 días) |
| **ACL tags** | Metadata desde permisos Graph; filtrado retrieval | +3 días (Enterprise) |
| **Wizard UI 3 pasos** | Site picker + library selector | +1 día |
| **Cifrado inline configs** | Todas las fuentes, no solo M365 | ~3 días transversal |
| **Retrofit eTag** | Drive/S3/Git sync | +1 día |

### Priorización sugerida (si hay conflicto de recursos)

1. **Dedup eTag** — reduce carga Graph y jobs (mayor ROI operativo)
2. **Delta query** — listados incrementales eficientes
3. **Probe datasource** — solo si hay demanda de reutilizar credenciales sin crear knowledge

Graph Memory (`00023`) puede implementarse en paralelo; no compite con M365 tras usar `00024`.

---

## 17. Referencias

| Recurso | Ubicación |
|---------|-----------|
| Conector Graph SofIA | `libraries/sofia-core/src/sofia_core/knowledge/connector.py` |
| Sync Drive Gratia (patrón) | `gratia-backend/internal/knowledgesvc/drivesync_run.go` |
| Cliente M365 Gratia | `gratia-backend/internal/knowledgesvc/microsoft365client.go` |
| Migración | `gratia-backend/migrations/00024_knowledge_microsoft365.sql` |
| Plan fuentes knowledge | `docs/KNOWLEDGE_SOURCES_PLAN.md` |
| Microsoft Graph Sites API | https://learn.microsoft.com/en-us/graph/api/resources/sharepoint |
| Microsoft Graph DriveItems | https://learn.microsoft.com/en-us/graph/api/resources/driveitem |
| App-only auth | https://learn.microsoft.com/en-us/graph/auth-v2-service |
