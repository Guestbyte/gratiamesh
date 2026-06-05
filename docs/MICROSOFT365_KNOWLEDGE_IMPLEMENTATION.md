# Implementación técnica: Knowledge Microsoft 365 / SharePoint

> **Proyecto:** GratiaMesh v2  
> **Fecha:** 2026-06-05  
> **Estado:** MVP implementado (2026-06-05) — migración `00024`, sync/probe/UI  
> **Relacionado:** [`KNOWLEDGE_SOURCES_PLAN.md`](KNOWLEDGE_SOURCES_PLAN.md), [`STATUS.md`](../STATUS.md)

---

## 1. Resumen ejecutivo

Este documento define la implementación de colecciones knowledge de tipo **`microsoft365`** en GratiaMesh v2 para sincronizar documentos desde **SharePoint** mediante **Microsoft Graph API**.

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
| API | **Microsoft Graph only** | Paridad con `sharepoint-graph` de SofIA; REST legacy (`sharepoint`) no se porta |
| `source_type` | **`microsoft365`** | Preparado para OneDrive futuro; alineado con [`KNOWLEDGE_SOURCES_PLAN.md`](KNOWLEDGE_SOURCES_PLAN.md) §7.1 |
| Arquitectura | **2 capas** (datasource + collection) | Gratia no usa `data_retriever` para file-like; parámetros de carpeta van en la colección |
| Cliente Go | **REST directo** + `azidentity` | Más ligero que `msgraph-sdk-go`; patrón análogo a `driveclient.go` |
| Vector store | **pgvector** (no Qdrant) | Arquitectura nativa GratiaMesh |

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
| Schema datasource | `backend/src/schemas/admin/datasource.py` → `DataSourceSharepointGraphConnectionModel` |
| Schema retriever | `backend/src/schemas/admin/dataretriever.py` → `folder_path`, `file_pattern`, `recursive` |
| Runner sync | `libraries/sofia-core/src/sofia_core/knowledge/runner.py` |
| Trigger schedule | `vector/src/main.py` (cron: daily/weekly/monthly) |
| Admin UI | `admin/src/app/views/datasource/`, `admin/src/app/views/knowledge/` |

**Flujo SofIA:**

1. Admin crea datasource `sharepoint-graph` → probe en create (`_get_site_id()`)
2. Admin crea knowledge + data retriever `file` con `folder_path`, `file_pattern`, `recursive`
3. Vector CronJob o `POST /admin/knowledge/sync` ejecuta `Runner.run()`
4. Connector descarga archivos a `/tmp/knowledge/{uuid}/`
5. Parser → Chunker → IndexerFactory → Qdrant

### 2.2 GratiaMesh — estado actual

| Fuente | `source_type` | Probe | Sync worker | Schedule | Vector |
|--------|---------------|-------|-------------|----------|--------|
| Upload manual | `files` | — | upload directo | — | pgvector |
| S3 / MinIO | `s3` | `s3-probe` | `SyncKnowledgeS3Job` | ticker 60s | pgvector |
| Google Drive | `drive` | `drive-probe` | `SyncKnowledgeDriveJob` | ticker 60s | pgvector |
| Git | `git` | `git-probe` | `SyncKnowledgeGitJob` | ticker 60s | pgvector |
| Web crawl | `web` | `web-probe` | `SyncKnowledgeWebJob` | ticker 60s | pgvector |
| RSS/Atom | `rss` | `rss-probe` | `SyncKnowledgeRSSJob` | manual (gap schedule) | pgvector |
| **Microsoft 365** | `microsoft365` | ✅ probe + sync | ✅ worker | ✅ ticker 60s | pgvector |

**Patrón de referencia:** `internal/knowledgesvc/drivesync_run.go` — fases `list → tombstone → finalize`, index lock, `source_uri` estable, `IngestKnowledgeDocumentJob` por documento.

**Diferencia arquitectónica clave:** Gratia **aplana** datasource + retriever en la colección knowledge. Los parámetros `folder_path`, `file_pattern`, `recursive` de SofIA se almacenan como columnas en `gratia.knowledge`.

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
5. **API permissions** → Add permission → Microsoft Graph → Application permissions:
   - `Sites.Read.All`
   - `Files.Read.All`
6. **Grant admin consent** para el tenant
7. Anotar:
   - **Tenant ID** (Directory ID)
   - **Client ID** (Application ID)
   - **Client Secret**

### 3.3 Identificación del site SharePoint

| Campo Gratia | Ejemplo | Notas |
|--------------|---------|-------|
| `site_hostname` | `empresa.sharepoint.com` | Solo hostname, sin `https://` |
| `site_path` | `/sites/recursoshumanos` | Path desde raíz del tenant; default `/` para site raíz |

**Lookup Graph:** `GET /sites/{hostname}:{site_path}`  
Ejemplo: `GET /sites/empresa.sharepoint.com:/sites/recursoshumanos`

### 3.4 Semántica de `folder_path`

Portado de SofIA `SharepointGraphConnector._get_folder_item_id`:

| Valor | Resolución Graph |
|-------|------------------|
| `root`, `/`, `.`, vacío | Raíz del drive por defecto del site |
| `HR/Policies` (relativo) | `GET /drives/{driveId}/root:/HR/Policies:` |
| `/sites/mysite/Shared Documents/HR` (completo) | Recomendado si el relativo falla |

> En bibliotecas en español el nombre suele ser `Documentos compartidos` en lugar de `Shared Documents`.

### 3.5 Rotación de secretos

- Rotar `client_secret` cada 12 meses (recomendación Microsoft)
- Gratia permite actualizar vía `PUT /api/v1/knowledge/{id}` o `PUT /api/v1/datasources/{id}`
- El secret **nunca** se devuelve en GET (mask `***`)

---

## 4. Modelo de datos

### 4.1 Migración `00023_knowledge_microsoft365.sql`

```sql
-- +goose Up
-- +goose StatementBegin

ALTER TABLE gratia.knowledge
    DROP CONSTRAINT IF EXISTS knowledge_source_type_check;

ALTER TABLE gratia.knowledge
    ADD CONSTRAINT knowledge_source_type_check
        CHECK (source_type IN (
            'files', 's3', 'drive', 'git', 'web', 'rss', 'microsoft365'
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
    ADD COLUMN IF NOT EXISTS microsoft365_last_delta_token TEXT;

CREATE INDEX IF NOT EXISTS knowledge_microsoft365_sync_schedule_idx
    ON gratia.knowledge (next_sync_at)
    WHERE source_type = 'microsoft365'
      AND sync_schedule IS NOT NULL
      AND sync_schedule <> '';

ALTER TABLE gratia.datasources
    DROP CONSTRAINT IF EXISTS datasources_kind_check;

ALTER TABLE gratia.datasources
    ADD CONSTRAINT datasources_kind_check
        CHECK (kind IN (
            'postgres', 'mysql', 'sqlserver', 'oracle',
            's3', 'minio', 'drive', 'git', 'microsoft365'
        ));

-- +goose StatementEnd
```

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

**Validación (Go):**

| Campo | Regla |
|-------|-------|
| `tenant_id` | UUID no vacío |
| `client_id` | UUID no vacío |
| `client_secret` | String no vacío |
| `site_hostname` | Strip `https://` y `http://`; rechazar paths (`/` en hostname) |
| `site_path` | Prefijo `/`; default `/` |

### 4.3 Datasource `kind=microsoft365`

Mismo JSON en `gratia.datasources.config`. Permite reutilizar credenciales entre varias colecciones (patrón Drive).

### 4.4 Identidad de documentos: `source_uri`

```text
microsoft365-inline:{knowledgeId}:{driveItemId}
microsoft365-datasource:{datasourceId}:{driveItemId}
```

- `driveItemId`: ID estable del item en Graph (no cambia al renombrar)
- Metadata adicional en documento: `file_name`, `eTag`, `last_modified`, `web_url`

### 4.5 Formatos indexables

Alineados con `knowledgesvc/formats.go` (`IsSyncableKey`):

```
.txt, .md, .markdown, .pdf, .json, .html, .htm, .docx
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

### 5.2 Diagrama de secuencia: Probe

```mermaid
sequenceDiagram
  participant UI as knowledge.astro
  participant API as handlers/knowledge_collections
  participant SVC as microsoft365probe
  participant Graph as Microsoft Graph

  UI->>API: POST /knowledge/microsoft365-probe
  API->>SVC: ProbeMicrosoft365Connection(...)
  SVC->>Graph: POST oauth2/token (client_credentials)
  Graph-->>SVC: access_token
  SVC->>Graph: GET /sites/{hostname}:{path}
  Graph-->>SVC: site.id
  SVC->>Graph: GET /sites/{siteId}/drive
  Graph-->>SVC: drive.id
  SVC->>Graph: GET /drives/{driveId}/items/{folder}/children?$top=20
  Graph-->>SVC: files[]
  SVC-->>API: {ok, sample: {file_names, file_count}}
  API-->>UI: 200 JSON
```

### 5.3 Diagrama de secuencia: Sync + Ingest

```mermaid
sequenceDiagram
  participant Sched as schedule_microsoft365
  participant Worker as worker_sync_microsoft365
  participant Sync as microsoft365sync_run
  participant Graph as Microsoft Graph
  participant Jobs as background_jobs
  participant Ingest as worker_ingest_document
  participant Tika as Apache Tika
  participant Vec as pgvector

  Sched->>Jobs: Enqueue SyncKnowledgeMicrosoft365Job
  Jobs->>Worker: claim job
  Worker->>Sync: RunKnowledgeMicrosoft365Sync
  Sync->>Graph: list children (paginated)
  loop cada archivo nuevo/cambiado
    Sync->>Jobs: Enqueue IngestKnowledgeDocumentJob
  end
  Sync->>Sync: tombstone (borrar ausentes)
  Sync->>Sync: finalize + next_sync_at
  Jobs->>Ingest: claim ingest job
  Ingest->>Graph: GET /items/{id}/content
  Ingest->>Tika: extract text
  Ingest->>Vec: chunk + embed + upsert
```

### 5.4 Fases del sync job

Copia del patrón `drivesync_run.go`:

| Fase | Descripción |
|------|-------------|
| `list` | Resolver site → drive → folder; listar hijos con paginación `@odata.nextLink`; BFS si `recursive=true`; crear/actualizar `knowledge_documents`; encolar ingest |
| `tombstone` | Eliminar documentos cuyo `source_uri` no está en `seenItemIDs` |
| `finalize` | `finalizeKnowledgeIndexRun`, actualizar `last_synced_at`, calcular `next_sync_at` |

**Index lock owner:** `microsoft365_sync` (nueva constante en `index_lock.go`).

**Límites:** Reutilizar `appsettings.ResolveS3SyncLimits` (`MaxEnqueue`, `EnqueueBatch`, `MaxPending`).

---

## 6. Cliente Microsoft Graph (Go)

### 6.1 Dependencias

```go
// go.mod
github.com/Azure/azure-sdk-for-go/sdk/azidentity v1.x
```

Estrategia: token vía `azidentity.NewClientSecretCredential` + HTTP REST a `https://graph.microsoft.com/v1.0`.

### 6.2 Archivos nuevos

| Archivo | Responsabilidad |
|---------|-----------------|
| `microsoft365config.go` | Structs, parse JSON, validación |
| `microsoft365connection.go` | `ResolveMicrosoft365Connection` (inline / datasource) |
| `microsoft365client.go` | Auth, site/drive resolve, list, download, 429 backoff |
| `microsoft365probe.go` | Probe pre-creación |
| `microsoft365sync.go` | `EnqueueKnowledgeMicrosoft365Sync` |
| `microsoft365sync_run.go` | Orquestación fases list/tombstone/finalize |

### 6.3 Endpoints Graph (MVP)

| Operación | Método | Endpoint |
|-----------|--------|----------|
| Token | POST | `https://login.microsoftonline.com/{tenant}/oauth2/v2.0/token` |
| Resolver site | GET | `/sites/{hostname}:{site_path}` |
| Drive default | GET | `/sites/{siteId}/drive` |
| Resolver carpeta | GET | `/drives/{driveId}/root:/{path}:` |
| Listar hijos | GET | `/drives/{driveId}/items/{folderId}/children` |
| Descargar | GET | `/drives/{driveId}/items/{itemId}/content` |

### 6.4 Rate limiting (portado de SofIA)

```go
// Pseudocódigo — microsoft365client.go
func retryWithBackoff(fn func() error) error {
    for attempt := 0; attempt < 5; attempt++ {
        err := fn()
        if err == nil { return nil }
        if is429(err) {
            delay := parseRetryAfter(err) ?? (1.0 * math.Pow(2, attempt))
            time.Sleep(delay)
            continue
        }
        return err
    }
    return ErrMaxRetries
}
```

### 6.5 Dedup incremental (MVP)

En fase `list`, comparar `eTag` o `lastModifiedDateTime` del item Graph con metadata del documento existente:

- Si igual → skip ingest
- Si distinto o doc nuevo → encolar `IngestKnowledgeDocumentJob`

> Fase 2: usar **delta query** (`microsoft365_last_delta_token`) para listados incrementales más eficientes.

---

## 7. API REST

### 7.1 Endpoints nuevos

| Método | Path | Descripción |
|--------|------|-------------|
| POST | `/api/v1/knowledge/microsoft365-probe` | Probe pre-creación |
| POST | `/api/v1/knowledge/{id}/sync-microsoft365` | Sync manual |

**Extensión existente:**

| Método | Path | Cambio |
|--------|------|--------|
| POST | `/api/v1/datasources/{id}/probe` | Soporte `kind=microsoft365` |
| POST | `/api/v1/knowledge` | Validación `source_type=microsoft365` |
| PUT | `/api/v1/knowledge/{id}` | Editar folder_path, pattern, schedule |

### 7.2 Request: crear colección

```json
{
  "name": "Manuales HR SharePoint",
  "description": "Políticas y procedimientos RRHH",
  "source_type": "microsoft365",
  "embedding_llm_id": "uuid-del-modelo-embeddings",
  "microsoft365_connection_mode": "external_inline",
  "microsoft365_inline_config": {
    "tenant_id": "a1b2c3d4-...",
    "client_id": "b2c3d4e5-...",
    "client_secret": "s3cr3t~...",
    "site_hostname": "empresa.sharepoint.com",
    "site_path": "/sites/recursoshumanos"
  },
  "microsoft365_folder_path": "Documentos compartidos/Politicas",
  "microsoft365_file_pattern": "*",
  "microsoft365_recursive": true,
  "sync_schedule": "1h"
}
```

**Modo datasource:**

```json
{
  "source_type": "microsoft365",
  "microsoft365_connection_mode": "external_datasource",
  "datasource_id": "uuid-datasource-microsoft365",
  "microsoft365_folder_path": "Documentos compartidos/Politicas",
  "microsoft365_file_pattern": "*.pdf",
  "microsoft365_recursive": false,
  "sync_schedule": "24h",
  "embedding_llm_id": "uuid-..."
}
```

### 7.3 Request: probe

```json
{
  "microsoft365_connection_mode": "external_inline",
  "microsoft365_inline_config": { "...": "..." },
  "microsoft365_folder_path": "Documentos compartidos",
  "microsoft365_file_pattern": "*",
  "microsoft365_recursive": true
}
```

### 7.4 Response: probe

```json
{
  "ok": true,
  "message": "connected",
  "sample": {
    "site_id": "empresa.sharepoint.com,abc123,def456",
    "drive_id": "b!xyz...",
    "folder_path": "Documentos compartidos",
    "file_count_sample": 8,
    "truncated": true,
    "file_names": [
      "politica-vacaciones.pdf",
      "onboarding.docx",
      "faq-rrhh.md"
    ]
  }
}
```

**Error:**

```json
{
  "ok": false,
  "message": "Could not resolve folder 'Politicas/INEXISTENTE'. Folder not found. Use full path from site root, e.g. '/sites/yoursite/Documentos compartidos/folder'"
}
```

### 7.5 Ejemplos curl

```bash
# Probe
curl -X POST http://localhost:8080/api/v1/knowledge/microsoft365-probe \
  -H "Content-Type: application/json" \
  -b "gratia_session=..." \
  -d '{
    "microsoft365_connection_mode": "external_inline",
    "microsoft365_inline_config": {
      "tenant_id": "...",
      "client_id": "...",
      "client_secret": "...",
      "site_hostname": "empresa.sharepoint.com",
      "site_path": "/sites/recursoshumanos"
    },
    "microsoft365_folder_path": "Documentos compartidos",
    "microsoft365_file_pattern": "*",
    "microsoft365_recursive": true
  }'

# Crear colección
curl -X POST http://localhost:8080/api/v1/knowledge \
  -H "Content-Type: application/json" \
  -b "gratia_session=..." \
  -d '{ ... }'

# Sync manual
curl -X POST http://localhost:8080/api/v1/knowledge/{id}/sync-microsoft365 \
  -b "gratia_session=..."

# Búsqueda RAG (verificar indexación)
curl -X POST http://localhost:8080/api/v1/knowledge/{id}/search \
  -H "Content-Type: application/json" \
  -b "gratia_session=..." \
  -d '{"query": "política de vacaciones", "limit": 5}'
```

### 7.6 Schedule presets

Reutilizar `s3schedule.go`:

| Valor `sync_schedule` | Intervalo |
|-----------------------|-----------|
| (vacío) | Solo manual |
| `2m` | 2 minutos |
| `15m` | 15 minutos |
| `1h` | 1 hora |
| `6h` | 6 horas |
| `24h` | 24 horas |

Ticker: `ScheduleKnowledgeMicrosoft365SyncEvery(ctx, q, 60*time.Second)` en `server.go`.

---

## 8. UI

### 8.1 `knowledge.astro` — crear colección

Bloque `create-microsoft365-fields` (estructura análoga a `create-drive-fields`):

| Campo UI | API field |
|----------|-----------|
| Source type selector | `microsoft365` (label: "SharePoint / Microsoft 365") |
| Connection mode | `microsoft365_connection_mode` |
| Tenant ID | `microsoft365_inline_config.tenant_id` |
| Client ID | `microsoft365_inline_config.client_id` |
| Client Secret | `microsoft365_inline_config.client_secret` (password input) |
| Site hostname | `microsoft365_inline_config.site_hostname` |
| Site path | `microsoft365_inline_config.site_path` |
| Datasource selector | `datasource_id` (filtrar `kind=microsoft365`) |
| Folder path | `microsoft365_folder_path` |
| File pattern | `microsoft365_file_pattern` |
| Recursive | `microsoft365_recursive` |
| Sync schedule | `sync_schedule` |
| Test connection | → `microsoft365-probe` |
| Preview file names | muestra `sample.file_names` del probe |

### 8.2 `knowledge.astro` — detalle colección

- KPIs: `last_synced_at`, `next_sync_at`, document count, index status
- Botón **Sync now** → `sync-microsoft365`
- Barra progreso sync (patrón drive)
- Historial index runs (`GET /knowledge/{id}/index-runs`)

### 8.3 `datasources.astro`

Formulario CRUD para `kind=microsoft365` con los 5 campos de credenciales + site. Botón probe vía `POST /datasources/{id}/probe`.

---

## 9. Mapeo SofIA → Gratia

| SofIA (3 capas) | Gratia (2 capas) | Notas |
|-----------------|------------------|-------|
| Datasource `tenant_id` | `microsoft365_inline_config.tenant_id` o `datasources.config` | |
| Datasource `client_id` | idem | |
| Datasource `client_secret` | idem (masked en GET) | |
| Datasource `site_hostname` | idem | Validación strip protocol |
| Datasource `site_path` | idem | Default `/` |
| Retriever `folder_path` | `microsoft365_folder_path` | Columna en knowledge |
| Retriever `file_pattern` | `microsoft365_file_pattern` | Default `*` |
| Retriever `recursive` | `microsoft365_recursive` | Default `true` |
| Knowledge `cron` | `sync_schedule` | Más granular en Gratia |
| Vector CronJob | `background_jobs` + ticker | Interno al monolito |
| Qdrant | pgvector | `chunk_embeddings` |
| Probe en create DS | Probe dedicado + DS probe | Mejor UX pre-creación |

**No portar:**

- REST legacy `sharepoint` (`site_url` + Office365-REST-Python-Client)
- Modelo `data_retriever` separado para file sources
- Cron expressions (`daily`/`weekly`/`monthly`) — Gratia usa presets granulares

---

## 10. Manejo de errores

| Código Graph | Mensaje usuario | Acción |
|--------------|-----------------|--------|
| 401 | Invalid credentials or expired secret | Verificar tenant/client/secret |
| 403 | Insufficient permissions. Grant admin consent for Sites.Read.All and Files.Read.All | Azure Portal → API permissions |
| 404 (folder) | Folder not found. Use full path from site root | Sugerir path completo |
| 404 (site) | SharePoint site not found. Verify hostname and site_path | Verificar URL del site |
| 429 | Rate limited. Retrying automatically | Backoff interno |
| 5xx | Microsoft Graph temporarily unavailable | Requeue job |

Portar mensajes de `libraries/sofia-core/src/sofia_core/knowledge/datasource_error_messages.py`.

---

## 11. Algoritmo sync (pseudocódigo)

### Fase `list`

```
function RunMicrosoft365Sync(args):
    conn = ResolveMicrosoft365Connection(knowledge)
    client = NewGraphClient(conn)
    siteID = client.ResolveSite(conn.SiteHostname, conn.SitePath)
    driveID = client.GetDefaultDrive(siteID)
    folderID = client.ResolveFolder(driveID, knowledge.FolderPath)

    queue = [folderID]
    seenItemIDs = args.SeenItemIDs

    while queue not empty AND enqueued < MaxEnqueue:
        currentFolder = queue.pop()
        for page in client.ListChildren(driveID, currentFolder):
            for item in page.Items:
                if item.IsFolder AND knowledge.Recursive:
                    queue.push(item.ID)
                    continue
                if not MatchPattern(item.Name, knowledge.FilePattern):
                    continue
                if not IsSyncableKey(item.Name):
                    continue

                sourceURI = BuildSourceURI(conn, item.ID)
                seenItemIDs.add(item.ID)

                existing = FindDocumentBySourceURI(sourceURI)
                if existing AND existing.ETag == item.ETag:
                    continue  // skip unchanged

                UpsertKnowledgeDocument(sourceURI, item.Name, item.ETag)
                EnqueueIngestKnowledgeDocumentJob(docID)

    if more pages OR queue not empty:
        RequeueJob(args with continuation)
        return

    args.Phase = "tombstone"
    EnqueueJob(args)
```

### Fase `tombstone`

```
for doc in ListDocumentsWithPrefix("microsoft365-"):
    if doc.SourceURI itemID not in seenItemIDs:
        DeleteDocumentAndChunks(doc)
```

### Fase `finalize`

```
finalizeKnowledgeIndexRun(knowledge, owner="microsoft365_sync")
knowledge.LastSyncedAt = now()
knowledge.NextSyncAt = ComputeNextSyncAt(knowledge.SyncSchedule)
ReleaseIndexLock(knowledge)
```

---

## 12. Indexación vectorial

El pipeline de indexación **no cambia**. SharePoint es file-like:

```
IngestKnowledgeDocumentJob
  → extract.go: LoadDocumentBytesFromMicrosoft365 (Graph download)
  → Tika: extraer texto
  → reindex.go: chunk 800 chars / overlap 100
  → embedding/knowledge.go: Bifrost embed
  → vectorrepo: BulkUpsertEmbeddings → pgvector
  → status: ready | degraded | error
```

**Búsqueda:** `POST /knowledge/{id}/search` — RRF híbrido (cosine + pg_trgm).

**Agent RAG:** `internal/agentrun/retriever.go` → `EinoHybridRetriever` (sin cambios).

---

## 13. Tests

| Tipo | Archivo | Casos |
|------|---------|-------|
| Unit config | `microsoft365config_test.go` | hostname strip, path normalize, glob pattern |
| Unit client | `microsoft365client_test.go` | mock HTTP: token, site, pagination, 429 |
| Unit sync | `microsoft365sync_run_test.go` | tombstone, requeue MaxPending |
| Unit probe | `microsoft365probe_test.go` | ok/error paths |
| Handler | `handlers_test.go` | probe endpoint |
| Integration | `microsoft365sync_integration_test.go` | httptest fake Graph → N docs |

**Criterio:** `make test` pasa sin tenant M365 real (mocks).

---

## 14. Checklist de implementación

### Nuevos archivos

- [ ] `migrations/00023_knowledge_microsoft365.sql`
- [ ] `internal/knowledgesvc/microsoft365config.go`
- [ ] `internal/knowledgesvc/microsoft365connection.go`
- [ ] `internal/knowledgesvc/microsoft365client.go`
- [ ] `internal/knowledgesvc/microsoft365probe.go`
- [ ] `internal/knowledgesvc/microsoft365sync.go`
- [ ] `internal/knowledgesvc/microsoft365sync_run.go`
- [ ] `internal/jobs/schedule_microsoft365.go`
- [ ] `internal/jobs/worker_sync_microsoft365.go`
- [ ] `internal/datasources/microsoft365_probe.go`

### Archivos a modificar

- [ ] `queries/knowledge.sql` — CRUD + `ListKnowledgeDueForMicrosoft365Sync`
- [ ] `handlers/knowledge_collections.go` — create, probe, sync
- [ ] `handlers/datasources.go` — kind `microsoft365`
- [ ] `server/routes_knowledge.go` — rutas nuevas
- [ ] `server/server.go` — ticker schedule
- [ ] `knowledgesvc/extract.go` — download path
- [ ] `knowledgesvc/index_lock.go` — `IndexOwnerMicrosoft365Sync`
- [ ] `gratia-frontend/src/pages/knowledge.astro`
- [ ] `gratia-frontend/src/pages/datasources.astro`
- [ ] `docs/KNOWLEDGE_SOURCES_PLAN.md` — estado implementado
- [ ] `STATUS.md` — feature matrix

---

## 15. Criterios de aceptación (Definition of Done)

- [ ] Crear colección `microsoft365` con credenciales inline o datasource
- [ ] Probe devuelve sample de archivos antes de crear
- [ ] Sync manual importa `.pdf`, `.docx`, `.txt`, `.md`, `.html`, `.json`
- [ ] Schedule `1h` ejecuta sync automático
- [ ] Documentos buscables vía `POST /knowledge/{id}/search`
- [ ] Tombstone elimina docs borrados en SharePoint
- [ ] `client_secret` enmascarado en respuestas API
- [ ] Tests unitarios pasan con `make test`
- [ ] `make frontend-embed` + UI funcional en `/knowledge`

---

## 16. Estimación de esfuerzo

| Bloque | Días (~) |
|--------|----------|
| Migración + sqlc + config/connection | 1 |
| Graph client (auth, list, download, backoff) | 2–3 |
| sync_run + worker + schedule | 1.5 |
| Handlers probe/sync + extract path | 1 |
| UI knowledge.astro + datasources.astro | 1.5 |
| Tests | 1 |
| **Total MVP** | **~8–9 días** |

---

## 17. Roadmap fase 2

| Feature | Descripción | Esfuerzo |
|---------|-------------|----------|
| Delta query | `microsoft365_last_delta_token` para sync incremental eficiente | +2 días |
| Dedup eTag en list | Evitar re-ingest de archivos sin cambios (gap actual en S3/Drive) | +0.5 días |
| OneDrive | `resource_type: drive` en config; mismo conector Graph | +2 días |
| ACL tags | Metadata `acl_tags` desde permisos Graph; filtrado en retrieval | +3 días (Enterprise) |
| Office native | Export `.docx`/`.xlsx` vía Graph si no descargable directo | +1 día |
| Schedule RSS | Paridad: ticker para RSS (gap existente) | +0.5 días |

---

## 18. Análisis de implementabilidad — revisión codebase (2026-06-05)

> Revisado contra: migraciones `00022_*`, modelo `GratiaKnowledge`, job runner (`internal/jobs/runner.go`)
> patrón Drive (`drivesync_run.go`, `driveclient.go`, `driveconnection.go`, `driveprobe.go`),
> extract pipeline (`extract.go`), handlers (`knowledge_collections.go`, `datasources.go`, `routes_datasources.go`),
> index lock (`index_lock.go`), schedule tickers (`server.go`), `formats.go`, `background_job_kind_policy`.

### Veredicto general

El plan es **sólido y consistente con los patrones existentes** (Drive, S3, Git, Web). La arquitectura 2-capas (datasource + collection) está bien adaptada al modelo GratiaMesh. El pipeline de indexación (Tika → chunk → embed → pgvector) se reutiliza sin cambios.

**Estado: PREPARADO para implementación con ajustes.**

---

### Ajustes obligatorios antes de codificar

#### 1. Número de migración: CONFLICTO con `00023_knowledge_graph.sql`

El plan usa `00023_knowledge_microsoft365.sql`. En el repo existe `docs/GRAPH_MEMORY_PLAN.md` que **también** propone `00023_knowledge_graph.sql` como su migración T1.1.

**La última migración real en `gratia-backend/migrations/` es `00022_knowledge_rss.sql`.**

Si ambos planes se implementan, habrá conflicto en el número correlativo.

**Acción requerida:** La migración de Microsoft 365 debe ser **`00024_knowledge_microsoft365.sql`** (o coordinar con el equipo que el graph plan use `00023` y este `00024`).

#### 2. `datasources_kind_check` — el constraint NO EXISTE en el schema actual

La migración propuesta en §4.1 añade un CHECK a `gratia.datasources`:
```sql
CHECK (kind IN ('postgres', 'mysql', ..., 'microsoft365'))
```

Verificación: `handlers/datasources.go:36-60` (`CreateDatasource`) **NO valida el kind contra un CHECK de DB**. Inserta directamente `req.Kind` sin filtrar. El `ProbeDatasource` delega a `datasources.Probe` que es un switch Go.

**Acción requerida:** Decidir:
- **A)** Añadir el CHECK en esta migración (protege integridad pero requiere que todos los `kind` existentes estén listados, incluyendo los que ya hay en producción).
- **B)** Omitir el CHECK de la migración y mantener validación en código (como está hoy).

Recomendación **B**: No añadir CHECK ahora. Mantener consistente con el resto del sistema. La validación vive en `datasources.Probe` y en los handlers de creación de knowledge.

#### 3. `microsoft365_inline_config` como JSONB vs `drive_inline_config` como `[]byte`

En el modelo actual `GratiaKnowledge`:
- `DriveInlineConfig` es `[]byte` (lineal, igual que `S3InlineConfig`, `GitInlineConfig`, `WebInlineConfig`).
- El plan propone `microsoft365_inline_config JSONB`.

Esto introduce **inconsistencia de tipo** en la misma tabla. sqlc generará `[]byte` para los campos `[]byte` y `pgtype.FlatArray[byte]` o similar para JSONB dependiendo de la versión.

**Acción requerida:** Mantener consistencia. Usar `[]byte` (BYTEA) para `microsoft365_inline_config`, igual que los demás inline configs. El parseo a structs se hace en el paquete `microsoft365config.go` con `json.Unmarshal`.

Si se quiere JSONB por queryability, se debería migrar TODOS los inline configs a JSONB en una migración separada. No mezclar tipos.

#### 4. `ListKnowledge` — query acumulativa de document counts fallará para microsoft365

En `handlers/knowledge.go:165-175`, `ListKnowledge` hace:
```sql
SELECT knowledge_id, COUNT(*) ... FROM gratia.knowledge_documents WHERE knowledge_id = ANY($1)
```

Microsoft 365 creará `knowledge_documents` como las demás fuentes. Esto funcionará correctamente porque `knowledge_documents.knowledge_id` es FK a `knowledge.id` sin filtro por `source_type`.

Sin embargo, el status display (`handlers/knowledge.go:220`) invoca `knowledgesvc.ComputeKnowledgeDisplayStatus` que espera documentos en pipeline. Para Microsoft 365 esto es correcto (sí hay pipeline de ingest con `pending` → `extracting` → `embedding` → `ready`).

**Sin acción requerida** — el pipeline existente se reutiliza.

#### 5. `extract.go` — download path para Microsoft 365

`knowledgesvc/extract.go:19-26` tiene el dispatcher de `source_uri`:
```go
if strings.HasPrefix(uri, "s3:") { ... }
if strings.HasPrefix(uri, "drive-datasource:") || strings.HasPrefix(uri, "drive-inline:") { ... }
if strings.HasPrefix(uri, "git-datasource:") || strings.HasPrefix(uri, "git-inline:") { ... }
if strings.HasPrefix(uri, "web:") { ... }
```

Falta la rama para Microsoft 365. El plan lo menciona como modificación pero no especifica el código.

**Acción requerida:** Añadir:
```go
if strings.HasPrefix(uri, "microsoft365-datasource:") || strings.HasPrefix(uri, "microsoft365-inline:") {
    return LoadDocumentBytesFromMicrosoft365(ctx, doc, microsoft365ItemIDFromURI(uri))
}
```

E implementar `LoadDocumentBytesFromMicrosoft365` que reutilice el `Microsoft365Connection` + `Microsoft365Client` para download.

#### 6. `background_job_kind_policy` — falta seed

`migrations/00021_background_job_kind_policy.sql` lista los kinds permitidos. Falta añadir:
```sql
('SyncKnowledgeMicrosoft365Job', 'Microsoft 365 SharePoint sync list/enqueue/tombstone/finalize')
```

#### 7. `server.go` — ticker schedule

`gratia-backend/internal/server/server.go:184-187` ya tiene 4 tickers:
```go
jobs.ScheduleKnowledgeS3SyncEvery(ctx, queries, 60*time.Second)
jobs.ScheduleKnowledgeDriveSyncEvery(ctx, queries, 60*time.Second)
jobs.ScheduleKnowledgeGitSyncEvery(ctx, queries, 60*time.Second)
jobs.ScheduleKnowledgeWebSyncEvery(ctx, queries, 60*time.Second)
```

Añadir el quinto:
```go
jobs.ScheduleKnowledgeMicrosoft365SyncEvery(ctx, queries, 60*time.Second)
```

Consideración: 5 tickers × 60s × 32 collections max = 160 queries/minuto. Es aceptable.

---

### Mejoras recomendadas (no bloquean)

#### 8. Considerar `source_type = 'sharepoint'` en vez de `'microsoft365'`

Microsoft 365 es la plataforma, SharePoint es el producto. El plan dice "Preparado para OneDrive futuro" pero el conector Graph para OneDrive usa endpoints distintos (`/me/drive` vs `/sites/{id}/drive`).

**Recomendación:** Mantener `'microsoft365'` como está, pero documentar explícitamente que el MVP solo soporta SharePoint document libraries. OneDrive personal (`/me/drive`) requiere **Delegated permissions** (user auth) vs Application permissions, lo cual cambia completamente el flujo de OAuth.

#### 9. `microsoft365_last_delta_token` — naming

La columna `microsoft365_last_delta_token` está preparada para fase 2 (delta query). Pero en el MVP no se usa. Considerar si añadirla en la migración inicial o diferirla a una migración futura cuando se implemente delta query.

Recomendación: **Mantener en migración inicial** — es una columna nullable que no afecta el MVP y evita migración adicional luego.

#### 10. Rate limiting de Microsoft Graph

El plan menciona 429 backoff (§6.4) pero no es suficiente. Microsoft Graph tiene **throttling global por tenant** con políticas que varían por endpoint. El header `Retry-After` es obligatorio respetarlo.

**Recomendación:** Implementar un backoff **con respeto a `Retry-After`** (no solo exponential backoff). Si Graph devuelve 429 con `Retry-After: 60`, esperar 60 segundos exactos, no `2^attempt`.

Ejemplo:
```go
if resp.StatusCode == 429 {
    retryAfter := resp.Header.Get("Retry-After")
    if retryAfter != "" {
        if secs, err := strconv.Atoi(retryAfter); err == nil {
            time.Sleep(time.Duration(secs) * time.Second)
            continue
        }
    }
    // fallback exponential
}
```

#### 11. Filtro de formatos en fase `list`

`formats.go` (`isSyncableKey`) filtra por extensión de archivo: `.txt`, `.md`, `.markdown`, `.pdf`, `.json`, `.html`, `.htm`, `.docx`.

Sin embargo, SharePoint/Graph devuelve items con `name` (nombre visible) y `file` (metadata del archivo). Si el item es una **carpeta**, no tiene extensión. Si es un archivo nativo de Office Online (`.docx` en SharePoint), el `name` incluye la extensión.

Pero hay un caso edge: archivos sin extensión en SharePoint que son realmente Office documents. El filtro por sufijo los descartaría.

**Recomendación:** En `microsoft365client.go`, además de `IsSyncableKey(name)`, verificar `item.File.MimeType` contra una allowlist de MIME types si la extensión no coincide:
```
application/pdf, text/plain, text/markdown, application/json,
text/html, application/vnd.openxmlformats-officedocument.wordprocessingml.document
```

#### 12. `datasource` probe para `kind=microsoft365`

`handlers/datasources.go:148` (`ProbeDatasource`) delega a `datasources.Probe(ctx, ds.Kind, ds.Config)`. El plan menciona soporte para `kind=microsoft365` en el datasource probe.

El paquete `internal/datasources/` tiene `probe.go` con un switch:
```go
func Probe(ctx context.Context, kind string, config []byte) ProbeResult { ... }
```

**Recomendación:** Añadir caso `microsoft365` al switch. Pero considerar que un probe de datasource sin `folder_path`, `file_pattern`, ni `recursive` solo puede validar conectividad básica (site + drive resolve). El probe de knowledge (con folder_path) es más útil.

#### 13. Auth: `azidentity` vs `net/http` + `x/oauth2`

El plan menciona `github.com/Azure/azure-sdk-for-go/sdk/azidentity v1.x`. Para simple client_credentials, esto añade una dependencia pesada. La alternativa es hacer POST manual al token endpoint de AAD y manejar el `access_token`:

```
POST https://login.microsoftonline.com/{tenant}/oauth2/v2.0/token
Content-Type: application/x-www-form-urlencoded

client_id=...&client_secret=...&scope=https://graph.microsoft.com/.default&grant_type=client_credentials
```

Respuesta: `{"access_token":"...","expires_in":3599,...}`

Cachear el token hasta `expires_in - 60s`.

**Recomendación:** Considerar implementar auth manual primero (2-3 días menos de trabajo con dependencias). Migrar a `azidentity` solo si se necesita soporte de Managed Identity, Certificate auth, o Conditional Access en el futuro.

---

### Checklist de integración con el resto del sistema

| Sistema | Estado | Notas |
|---------|--------|-------|
| Goose migrations | OK pero **CONFLICTO** | 00022 última; graph plan también quiere 00023. Este plan usar 00024 |
| `background_jobs` queue | OK | `runner.go:workerFor` switch extensible. Añadir `KindSyncKnowledgeMicrosoft365` |
| `background_job_kind_policy` | **NECESITA AJUSTE** | Seed en 00021; falta `SyncKnowledgeMicrosoft365Job` |
| Index lock (`index_lock.go`) | **NECESITA AJUSTE** | Falta `IndexOwnerMicrosoft365Sync` constant |
| `ClaimNextBackgroundJob` | OK | SKIP LOCKED, hereda sin cambios |
| `pg_notify` trigger | OK | Hereda sin cambios |
| `extract.go` dispatcher | **NECESITA AJUSTE** | Falta rama `microsoft365-inline/datasource` |
| `formats.go` | OK | Reutilizable sin cambios |
| `ComputeKnowledgeDisplayStatus` | OK | Pipeline de ingest existente funciona |
| `ListKnowledge` doc counts | OK | Query genérica por `knowledge_id`, funciona |
| `CreateKnowledgeCollection` | **NECESITA AJUSTE** | Añadir rama `microsoft365` en validación y filtrado |
| `server.go` tickers | **NECESITA AJUSTE** | Añadir `ScheduleKnowledgeMicrosoft365SyncEvery` |
| Datasource probe | **NECESITA AJUSTE** | `datasources.Probe` switch necesita caso `microsoft365` |
| `knowledge.sql` queries | **NECESITA AJUSTE** | Falta `ListKnowledgeDueForMicrosoft365Sync` |
| `IngestKnowledgeDocumentJob` | OK | Reutiliza sin cambios |
| `Tombstone` pipeline | OK | Patrón `runDriveTombstone` copiable |

---

### Riesgo residual más alto identificado

#### 13. Rotación de secretos y `client_secret` en `[]byte`

El `microsoft365_inline_config` contendrá `client_secret` en texto plano dentro de la columna de la DB (ya sea `[]byte` o `JSONB`). El plan dice "El secret **nunca** se devuelve en GET (mask `***)" pero esto requiere implementación explícita en handlers.

En `handlers/knowledge.go:ListKnowledge` y `handlers/knowledge_collections.go:GetKnowledgeDetail`, el modelo `GratiaKnowledge` se serializa directamente a JSON. Si `microsoft365_inline_config` está en el struct, se devolverá **sin enmascarar** a menos que el handler haga ceroing manual.

**Mitigación requerida:** En handlers de GET, **siempre** limpiar el campo antes de serializar:
```go
k.Microsoft365InlineConfig = nil // o mask en struct de respuesta
```

O mejor: usar un DTO de respuesta separado para knowledge detail que excluya campos sensibles. Esto es una deuda técnica general que afecta también a Drive (`drive_inline_config` contiene service account JSON completo con private keys).

---

### Estructura de archivos ajustada

```
gratia-backend/
├── migrations/00024_knowledge_microsoft365.sql     # NOTA: 00024, no 00023
├── internal/
│   ├── knowledgesvc/
│   │   ├── microsoft365config.go       # structs, parse, validate
│   │   ├── microsoft365connection.go   # ResolveMicrosoft365Connection
│   │   ├── microsoft365client.go       # HTTP client, auth, list, download
│   │   ├── microsoft365probe.go        # ProbeMicrosoft365Connection
│   │   ├── microsoft365sync.go         # EnqueueKnowledgeMicrosoft365Sync
│   │   ├── microsoft365sync_run.go     # RunKnowledgeMicrosoft365Sync
│   │   └── extract.go                  # + LoadDocumentBytesFromMicrosoft365
│   ├── datasources/
│   │   └── microsoft365_probe.go       # Probe para kind=microsoft365
│   ├── jobs/
│   │   ├── schedule_microsoft365.go
│   │   └── worker_sync_microsoft365.go
│   ├── handlers/
│   │   ├── knowledge_collections.go    # + rama microsoft365
│   │   └── datasources.go              # ProbeDatasource ya cubierto
│   └── server/
│       ├── server.go                   # + ticker microsoft365
│       └── routes_knowledge.go         # + rutas /microsoft365-probe, sync
```

---

### Estado de aprobación

| Elemento | Estado |
|----------|--------|
| Arquitectura general (2 capas, pipeline reuse) | Aprobado |
| Patrón sync (list/tombstone/finalize) | Aprobado |
| Schema SQL | **Aprobado con ajustes** (1: número migración, 2: sin CHECK datasources, 3: []byte en vez de JSONB) |
| Cliente Graph (REST + auth) | **Aprobado con mejora** (13: considerar auth manual vs azidentity) |
| API endpoints MVP | Aprobado |
| Integración extract/job/runner | Aprobada con ajustes (5, 6, 7) |
| UI plan | Aprobado (paridad con Drive) |
| Tests plan | Aprobado |
| Roadmap fase 2 (delta, OneDrive, ACL) | Aprobadas en principio |

**Plan listo para implementación tras:**
1. Resolver número de migración (00024).
2. Decidir tipos de columna (`[]byte` consistente vs `JSONB`).
3. Aplicar ajustes obligatorios 3, 5, 6, 7.
4. Decidir auth approach (mejora 13).

---

## Consideraciones, recomendaciones y dudas detalladas del agente

> Sección añadida tras revisión completa del codebase y del plan. Contiene observaciones que no son bloqueantes pero pueden evitar retrabajo significativo.

---

### 1. La dualidad `microsoft365` como nombre abarca demasiado

El nombre `microsoft365` como `source_type` es técnicamente correcto (la plataforma subyacente es Graph API de Microsoft 365), pero introduce una ambigüedad de producto que ya se está notando en discrepancias internas del propio plan:

- El MVP habla de **SharePoint document libraries** (`/sites/{site-id}/drive`).
- La fase 2 habla de **OneDrive** (`/me/drive` o `/users/{id}/drive`).
-sharepoint y OneDrive personales usan el **mismo endpoint base** (`graph.microsoft.com/v1.0`) pero **diferentes rutas de autorización**.

**El problema real no técnico sino de permisos:** SharePoint document libraries en modo App-only requieren `Sites.Read.All`. OneDrive personal en modo App-only con `Files.Read.All` **no permite leer OneDrive personal de usuarios** a menos que la app tenga consentimiento admin de todo el tenant. Para OneDrive personal realmente funcional se necesita **Delegated auth** (OAuth on-behalf-of o auth code flow), lo cual implica:
- Un frontend de autorización OAuth2 de Microsoft.
- Manejo de `refresh_token` por usuario.
- Una tabla `user_microsoft365_tokens` separada.
- Probablemente un flujo PKCE.

Esto no es un "+2 días" en la fase 2. Es un **+5-7 días** y un cambio arquitectónico de autenticación.

**Recomendación:** Renombrar el `source_type` a `'sharepoint'` en el MVP. Si en el futuro se añade OneDrive, puede ser un `source_type = 'onedrive'` separado con su propia tabla de tokens. Esto evita que dentro de 6 meses tengamos código con `if source_type == "microsoft365" && config.resource_type == "onedrive"` — un anti-patrón que ya sufren otros productos que intentaron abstraer todo bajo "Microsoft 365".

---

### 2. La estimación de 8-9 días para MVP es optimista

El plan estima "8-9 días persona" para el MVP completo (backend + tests + tests E2E básicos + UI). Tras revisar el patrón Drive (`drivesync_run.go`, `driveclient.go`, `driveprobe.go`), mi evaluación desglosada:

| Tarea | Estimación plan | Mi estimación realista | Diferencia |
|-------|---------------|----------------------|------------|
| Migración SQL + sqlc generate | 0.5 días | 0.5 días | Ok |
| Paquete `microsoft365config` + validación | 1.0 días | 1.5 días | El schema de Graph tiene más variantes que Drive |
| Paquete `microsoft365client` + auth | 1.0 días | 2.0 días | OAuth client_credentials con token cache no trivial |
| `sync_run` + `sync_batch` | 1.0 días | 1.5 días | Paginación `@odata.nextLink` es distinta a Drive |
| `extract.go` + download | 0.5 días | 1.0 días | Office native files requieren lógica de export vía Graph |
| Worker + schedule + runner | 0.5 días | 1.0 días | + debug de DLQ |
| Probe connection + probe handler | 1.0 días | 1.0 días | Ok |
| API handlers + routes | 0.5 días | 1.0 días | Validación de permisos admin |
| Tests unitarios + integración | 1.0 días | 2.0 días | Necesita mock de Graph API real |
| Tests E2E + Playwright | 0.5 días | 1.0 días | Requiere tenant de test real |
| UI wizard + list + table | 1.0 días | 1.5 días | Paridad con Drive requiere más estados |
| **TOTAL** | **~9 días** | **~13 días** | **+44%** |

**Por qué es más lento que Drive:** El cliente de Google Drive tiene una SDK oficial (`google.golang.org/api/drive/v3`) que maneja paginación, retries y auth automáticamente. Microsoft Graph para Go no tiene SDK de primer nivel comparable; el `msgraph-sdk-go` es pesado, inestable y orientado a CRUD de directory, no a bulk file listing. El equipo probablemente terminará usando `net/http` + JSON manual, lo cual significa paginación, deserialización de `@odata.nextLink`, y manejo de errores Graph a mano.

**Recomendación:** Ajustar la estimación a **12-14 días** en el plan, o definir un MVP reducido (sin probe datasource, sin tests E2E, sin wizard UI completo) que quepa en 9 días.

---

### 3. Dudas sobre la descarga de archivos Office nativos

El plan menciona "binary download" como opción 1 y "export vía Graph" como opción 2. Esto es más complejo de lo que parece:

SharePoint almacena archivos Office de dos formas:

- **File real subido:** `driveItem` con `@microsoft.graph.downloadUrl` disponible. Se descarga el `.docx` o `.xlsx` binario. Esto funciona.
- **Documento creado en línea:** El archivo existe como `driveItem` pero la descarga directa puede ser un ZIP con estructura OpenXML, no un `.docx` limpio. Graph ofrece `?format=pdf` para exportar a PDF, pero no ofrece `?format=txt` ni `?format=md`.

**Esto significa que Tika recibirá archivos `.docx` o `.xlsx` binarios, no texto plano.** Tika sí puede extraer texto de `.docx`, pero el plan debería explicitar que Tika es el responsable del parseo, no un export de Graph a texto.

**Duda abierta:** ¿Qué pasa con archivos de SharePoint que son **listas** (no document libraries) o **pages**? El plan asume que todo es `driveItem` dentro de un `drive`. SharePoint también tiene `listItems` y `sitePages` que no son `driveItems`. El conector de SofIA (`connector.py`) probablemente maneja esto. Sería útil revisar si el scope real son solo document libraries o también listas.

**Recomendación:** Aclarar en el plan que el MVP solo soporta **document libraries** (archivos subidos), no listas, no site pages, no wikis.

---

### 4. La columna `microsoft365_site_url` es un riesgo de normalización

El plan propone almacenar `site_url TEXT` en la tabla `knowledge`. Esto es consistente con `drive_folder_id` en la tabla Drive, pero introduce un punto débil:

SharePoint URLs son human-friendly pero **no inmutables**. Si un admin renombra el site de "HR" a "Human-Resources", la URL cambia. El Graph API identifica sites por `site-id` (UUID), no por URL. Si se almacena URL como clave de lookup:
- URL cambia → sync falla → necesita re-configuración manual por admin.
- URL contiene caracteres especiales → parsing impredecible.

**Recomendación:** Almacenar **tanto** `site_url` (display) como `site_id` (Graph UUID). El `site_id` es inmutable y se usa para todas las llamadas API. El `site_url` es solo para display en UI. El probe debería resolver `site_url` → `site_id` vía Graph `GET /sites?search=...` y almacenar ambos.

Esto añade ~0.3 días al probe pero elimina un class de bugs de soporte.

---

### 5. La falta de `etag`/`last_modified` en `knowledge_documents` es deuda técnica

El plan menciona `dedup eTag` como feature de fase 2. Pero el problema es más profundo: **la tabla `gratia.knowledge_documents` no tiene columna `source_etag` ni `source_modified_at`**.

En `drivesync_run.go`, cada sync re-ingesta **todos** los archivos que pasan el filtro de tamaño. No hay deduplicación por hash ni por timestamp. Esto es cierto para **todas** las fuentes (S3, Drive, Git, Web), no solo M365.

Significado práctico: Un sync de una colección Drive con 500 archivos → 500 jobs de ingest cada vez que corre el ticker, aunque ningún archivo haya cambiado. Con 32 colecciones × 60s intervalo = 960 sync runs/hora potenciales. Si cada uno encola 500 ingests, eso es **480,000 jobs/hora** en el peor caso.

Para Microsoft 365 esto es aún peor porque Graph tiene rate limiting más agresivo que Drive.

**Recomendación:** Considerar añadir `source_etag TEXT` y `source_modified_at TIMESTAMPTZ` a `knowledge_documents` en esta misma migración (o en la 00023 si es compartida). Esto permite dedup en la fase `list`:
```go
if existingDoc != nil && existingDoc.SourceEtag == item.ETag {
    // skip: no changes
    continue
}
```

Esto reduce la carga de jobs en un 90+% para colecciones estables. Implementarlo ahora para M365 y aplicarlo retroactivamente a Drive/Git/Web es un win grande.

---

### 6. El naming de `microsoft365_inline_config` y `drive_inline_config` es un lío de seguridad

A nivel de codebase, tenemos una deuda técnica general: **todos los inline configs contienen secretos en texto plano en PostgreSQL**.

- `s3_inline_config`: `secret_key`
- `drive_inline_config`: service account JSON completo con `private_key`
- `git_inline_config`: posiblemente `password` o `token`
- `web_inline_config`: menos sensible, pero podría tener `authorization`
- `microsoft365_inline_config`: `client_secret`

El plan propone enmascarar `client_secret` en respuestas GET. Esto está bien, pero no resuelve el problema de **encriptación en reposo**. PostgreSQL no encripta columnas específicas por defecto. Si alguien hace `pg_dump`, obtiene los secrets.

**Recomendación:** Documentar explícitamente en el plan que **la seguridad en reposo depende del cifrado a nivel de volumen/storage de PostgreSQL** (ya debería estar en prod). A largo plazo, considerar encriptar todos los `*_inline_config` con `BIFROST_ENCRYPTION_KEY` igual que hace Bifrost para sus propias credenciales. Esto es un proyecto separado (~3 días) que afecta a todas las fuentes.

---

### 7. Orden de implementación: ¿M365 o Graph Memory primero?

Ambos planes compiten por la migración `00023` (o `00024`). Si el equipo puede priorizar, considerar:

**Microsoft 365 SharePoint:**
- Impacto: Alto para usuarios enterprise que usan SharePoint.
- Riesgo: Medio. Depende de infraexterna (tenant M365), rate limits, auth.
- Tiempo: 12-14 días realistas.
- Complejidad: Afuera (API externa con docs cambiantes).

**Graph Memory (knowledge graph):**
- Impacto: Alto para agentes multi-turno con memoria compartida.
- Riesgo: Bajo. Todo es código interno + PostgreSQL CTEs.
- Tiempo: 8-10 días (Fase 1 MVP lectura).
- Complejidad: Adentro (lógica de dominio + CTEs SQL).

**Recomendación:** Si hay que elegir uno para el próximo sprint, **Graph Memory primero**. Es puramente interno, no depende de infraexterna, no tiene rate limits, y el riesgo de "no funciona por culpa de Microsoft" es cero. Luego M365 con la infra Graph Memory ya establecida.

---

### 8. Dudas sobre el campo `file_size_bytes` en Graph

El plan menciona `file_size_bytes` como límite de descarga. Graph API devuelve `size` en bytes para `driveItem`, pero:

- Para archivos nativos de Office Online (creados en la web), el tamaño puede ser `0` hasta que se genere una versión binaria.
- Para archivos grandes (>60MB en SharePoint Online), Graph puede devolver `size` pero el `@microsoft.graph.downloadUrl` requiere un flujo de descarga chunked (`Range` headers).

El plan no menciona chunked download. Si un usuario sincroniza una biblioteca con videos de 500MB, el worker se quedará esperando un `io.ReadAll` de 500MB en memoria.

**Recomendación:** Añadir un límite de tamaño estricto en la fase `list` (igual que Drive hace `maxFileSizeMB`): si `item.Size > maxFileSize*1024*1024`, loggear `SkippedOverLimit` y no encolar ingest. Esto ya existe en Drive; reutilizar la misma constante. Pero además, considerar usar `io.LimitReader` en el download para evitar OOM si Graph miente sobre el tamaño.

---

### 9. Recomendación: no implementar el datasource probe `kind=microsoft365` en MVP

El plan propone un probe para `kind=microsoft365`. Pero para datasource inline (`external_inline`), el probe de knowledge (`POST /api/v1/knowledge/{id}/microsoft365-probe`) es suficiente y más útil porque:
- Valida site + drive + folder + permisos de lectura.
- Devuelve sample de archivos filtrados por `file_pattern`.
- Chequea que los secrets funcionen.

El probe de datasource (`/api/v1/datasources/{id}/probe`) sin folder_path solo puede checklist:
- ¿Puedo autenticarme? (POST a token endpoint)
- ¿Puedo listar sites? (requiere `Sites.Read.All`)

Esto es menos útil para el usuario porque un datasource puede estar "connected" pero no tener acceso al site específico que quiere indexar.

**Recomendación:** Omitir el probe de datasource para M365 en MVP. Implementarlo solo en fase 2 si hay demanda real. Esto ahorra 0.5 días.

---

### 10. Consideración sobre el UI y la experiencia de usuario

El plan menciona "paridad con Drive" para UI. Pero SharePoint tiene conceptos que Drive no tiene:

| Concepto Drive | Concepto SharePoint | Complejidad UI |
|----------------|---------------------|----------------|
| `folder_id` | `site` + `drive` + `folder_path` | Alta: 3 niveles de selección |
| Lista plana de archivos | Document libraries + Lists + Pages | Media: necesita tabs |
| Descarga directa | Export + versión + checkout | Alta: estados de file |

Un wizard que copie exactamente el de Drive puede ser confuso para el usuario. El usuario de SharePoint espera:
1. Seleccionar Site (o pegar URL).
2. Seleccionar Document Library (un site puede tener varias).
3. Opcionalmente seleccionar subcarpeta dentro de la library.
4. Configurar si incluye subcarpetas (recursive).

El campo `microsoft365_folder_path` en el modelo sugiere que esto ya se contempla, pero la UI necesitará probablemente 2-3 steps en el wizard en vez de 1 (como Drive que solo pide `folder_id`).

**Recomendación:** En lugar de un wizard idéntico a Drive, diseñar un wizard de **3 steps**:
1. Credentials (tenant, client_id, client_secret).
2. Site selection (URL o dropdown de sites accesibles vía probe).
3. Library + folder configuration.

Esto aumenta la estimación de UI de 1.5 a 2.5 días.

---

### 11. El problema del `source_uri` para Microsoft 365

Todas las fuentes usan un `source_uri` como clave de enrutamiento en `extract.go`:
- S3: `s3://bucket/prefix/filename`
- Drive: `drive-datasource:{datasource_id}:{file_id}` o `drive-inline:{knowledge_id}:{file_id}`
- Git: `git-datasource:{datasource_id}:{commit}:{path}`
- Web: `web:{url}`

Para M365, el plan debería definir el formato exacto:

**Opción A (file-centric):**
```
microsoft365-inline:{knowledge_id}:{drive_id}:{item_id}
microsoft365-datasource:{datasource_id}:{drive_id}:{item_id}
```

**Opción B (path-centric):**
```
microsoft365-inline:{knowledge_id}:{site_id}:{drive_id}:{folder_path}/{filename}
```

Opción A es mejor porque `item_id` es inmutable (el file puede renombrarse pero el ID se mantiene). Opción B se rompe si el archivo se mueve.

**Recomendación:** Usar **Opción A** con `driveItem.id` como identificador final. El `source_uri` debe ser:
```
microsoft365-inline:{knowledge_id}:{drive_item_id}
```

No necesita `drive_id` ni `site_id` en el URI porque eso se resuelve desde `knowledge_id` → `knowledge` record → `site_id`/`drive_id`. Esto mantiene los URIs cortos y evita duplicación.

---

### 12. La fase 2 (OneDrive) probablemente nunca debería implementarse en `source_type='microsoft365'`

Ya mencionado brevemente pero merece profundidad. OneDrive personal tiene dos variantes:

**OneDrive for Business (OD4B):**
- Endpoint: `/users/{user-id}/drive`
- Permisos: `Files.Read.All` + consentimiento admin
- Cada usuario tiene un `drive`. Para indexar todo el tenant necesitas iterar `/users` primero.
- Esto es factible con App-only auth pero requiere iteración sobre usuarios.

**OneDrive Personal (consumer):**
- Endpoint: `/me/drive` (pero no hay "me" en App-only)
- Requiere Delegated auth (user interactive).
- Nada que ver con SharePoint/OD4B.

Si el futuro plan es soportar OD4B, podría ser un flag dentro de `microsoft365` config (`"resource_type": "onedrive_business"`).
Si el futuro plan es soportar OneDrive Personal, debería ser un `source_type = 'onedrive'` completamente separado.

**Recomendación:** En fase 2, restringir el scope a **OD4B tenant-wide** con App-only. Documentar explícitamente que OneDrive Personal (consumer) está **fuera de scope** y requeriría autenticación delegada con flujo OAuth interactivo.

---

### 13. Dudas sobre `skipped_count` y `failed_count` en el response

El worker de sync retorna `SyncMicrosoft365Result`. El plan menciona `skipped_count` y `failed_count`. Pero:

- ¿Qué cuenta como "skipped"? ¿Archivos que exceden `maxFileSize`? ¿Archivos que no pasan `IsSyncableKey`? ¿Carpetas?
- ¿Qué cuenta como "failed"? ¿Fallo de descarga? ¿Fallo de encolado de ingest job? ¿Fallo de auth en mitad del sync?

En `drivesync_run.go` no hay tracking de skipped/failed count granular. Se loguea pero no se acumula.

**Recomendación:** Definir semántica exacta en el plan:
- `skipped_count`: archivos que existen pero no pasan filtros (formato, tamaño).
- `failed_count`: errores de red/Graph durante listado o descarga.
- `error_count`: jobs de ingest encolados que luego fallan (esto no se sabe en el momento del sync; es un contador eventual consistente).

Añadir estos campos al struct de resultado para consistencia con futuras métricas.

---

### 14. Consideración sobre tests: necesitamos un tenant de prueba real

Los tests de integración para Microsoft 365 **no se pueden mockear con credenciales reales** de forma fiable. Microsoft Graph tiene comportamientos que cambian:
- El formato de `@odata.nextLink` varía entre versiones beta y v1.0.
- El campo `@microsoft.graph.downloadUrl` tiene una expiry (1h típicamente).
- Los permisos `Sites.Read.All` requieren consentimiento admin en el tenant de test.

**Recomendación:** Para tests E2E y de integración, configurar:
1. Un **tenant de Azure AD de desarrollo** (gratis hasta 50 usuarios).
2. Una app registration con secret rotado manualmente (no usable en CI público).
3. Documentar en `CONTRIBUTING.md` cómo setear `MICROSOFT365_TEST_TENANT`, `MICROSOFT365_TEST_CLIENT_ID`, `MICROSOFT365_TEST_CLIENT_SECRET`.
4. Marcar los tests como `t.Skip()` si las variables de entorno no están seteadas.

No intentar mockear la API Graph con un servidor HTTP de test; la complejidad de `@odata` y paginación no justifica el esfuerzo comparado con usar un tenant real.

---

### Resumen de recomendaciones con impacto

| # | Recomendación | Impacto | Esfuerzo |
|---|--------------|---------|----------|
| 1 | Renombrar `source_type` a `'sharepoint'` | Alto (evita deuda de nomenclatura) | 0.2 días |
| 2 | Ajustar estimación a 13-14 días | Medio (expectativas realistas) | 0 días (doc) |
| 3 | Almacenar `site_id` + `site_url` | Medio (robustez) | +0.3 días |
| 4 | Añadir `source_etag` a `knowledge_documents` | Alto (reduce jobs 90%) | +1 día |
| 5 | Implementar auth manual (POST token) primero | Medio (menos deps) | -1 día (ahorro) |
| 6 | Omitir probe de datasource en MVP | Bajo | -0.5 días |
| 7 | Wizard UI de 3 steps | Medio (UX) | +1 día |
| 8 | Usar `driveItem.id` en `source_uri` | Medio (evita rotura por rename) | 0 días |
| 9 | Documentar que OD Personal está fuera de scope | Bajo | 0 días |
| 10 | Definir semántica de skipped/failed count | Bajo | 0.2 días |
| 11 | Tenant de test real para integración | Alto (testabilidad) | 0.5 días setup |

---

## 18. Referencias

| Recurso | Ubicación |
|---------|-----------|
| Conector Graph SofIA | `libraries/sofia-core/src/sofia_core/knowledge/connector.py` |
| Schema Graph SofIA | `backend/src/schemas/admin/datasource.py` |
| Sync Drive Gratia (patrón) | `gratiamesh/gratia-backend/internal/knowledgesvc/drivesync_run.go` |
| Cliente Drive Gratia | `gratiamesh/gratia-backend/internal/knowledgesvc/driveclient.go` |
| Plan fuentes knowledge | `gratiamesh/docs/KNOWLEDGE_SOURCES_PLAN.md` |
| Microsoft Graph Sites API | https://learn.microsoft.com/en-us/graph/api/resources/sharepoint |
| Microsoft Graph DriveItems | https://learn.microsoft.com/en-us/graph/api/resources/driveitem |
| App-only auth | https://learn.microsoft.com/en-us/graph/auth-v2-service |
