# Plan: Fuentes de Knowledge en GratiaMesh v2

> Última actualización: 2026-05-30  
> Relacionado: [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) (L3 Datos, L4 Conocimiento), [`LLM_PROVIDERS_PLAN.md`](LLM_PROVIDERS_PLAN.md) (patrón de plan por dominio)

Este documento define el **catálogo de fuentes de datos** para ingestión RAG, la **arquitectura de conectores**, el **roadmap por fases** y las **decisiones de producto** acordadas para GratiaMesh v2.

---

## 1. Principio arquitectónico

GratiaMesh indexa **contenido estable y trazable** en colecciones de knowledge. Las fuentes externas se conectan mediante dos capas:

```
┌─────────────────┐     ┌──────────────────┐     ┌─────────────────────┐
│  Datasource     │────▶│  Knowledge       │────▶│  Pipeline ingest    │
│  (credenciales) │     │  collection      │     │  Tika → chunk →     │
└─────────────────┘     │  source_type     │     │  embed → pgvector   │
                        └──────────────────┘     └─────────────────────┘
```

| Capa | Responsabilidad | Ejemplos |
|------|-----------------|----------|
| **Datasource** | Credenciales, probe, config reutilizable | Postgres, bucket S3, tenant M365 |
| **Knowledge collection** | Colección RAG + `source_type` + sync schedule | "Manuales HR", "Docs producto" |
| **Data retriever** (opcional) | Sync knowledge ↔ datasource con query/path | SQL incremental, carpeta Git |

**Contrato interno unificado** para todo conector (file-like o record-like):

```go
// Documento candidato a ingest — independiente del origen
type SyncDocument struct {
    SourceURI    string            // identificador estable (ej. s3://bucket/key, drive:fileId)
    ContentHash  string            // etag / sha256 / row version
    FileName     string
    ContentType  string
    Bytes        []byte            // o Text para record-like
    Metadata     map[string]any    // author, path, updated_at, acl_tags...
}
```

---

## 2. Dos familias de conectores

### 2.1 File-like (sync por objetos)

Listado remoto → comparación etag/mtime/hash → descarga → **Apache Tika** → chunk → embed.

| Fuente | `source_type` / `datasource.kind` | Sync incremental |
|--------|-----------------------------------|------------------|
| Upload manual | `files` | N/A (evento por upload) |
| S3 / MinIO / SeaweedFS | `s3` | ListObjects + ETag |
| Google Drive | `drive` | Drive API + modifiedTime |
| SharePoint / OneDrive | `microsoft365` (propuesto) | Graph API + delta tokens |
| SMB / CIFS | `smb` | mtime + size |
| Git | `git` | commit SHA + path filter |
| Azure Blob / GCS | `s3` (compatible) o alias | ETag |
| SFTP/FTP | `sftp` (propuesto) | mtime |
| Web crawl | `web` (propuesto) | content-hash por URL |

**Implementación v2 existente:** `files`, `s3`, `drive` — workers River `worker_sync_s3`, `worker_sync_drive`, `worker_ingest_document`.

### 2.2 Record-like (sync por registros)

Query o API → filas/páginas → texto (sin Tika salvo HTML embebido) → chunk → embed.

| Fuente | Mecanismo | Notas |
|--------|-----------|-------|
| SQL | **Data retriever** `type=sql` | Query + columna(s) de texto; incremental por `updated_at` |
| Confluence | REST API Atlassian | Una página = un documento |
| Jira / ServiceNow / Zendesk | REST API | Ticket cerrado = documento |
| Slack / Teams | Export API / webhooks | Hilos + permisos por canal |
| Notion | Notion API | Bloques → markdown |
| RSS/Atom | Feed parser | Variante ligera de `web` |

**Regla:** SQL **no** es un `source_type` de colección como S3. Usar **data retriever** (`gratia.data_retrievers`, migración 00004).

Compatibilidad v1 (Python): `_RETRIEVER_DS_COMPAT = {"sql": {"sql"}, "file": {"git", "sharepoint", "sharepoint-graph", "drive", "s3", "smb"}}`.

---

## 3. Estado actual (v2)

### 3.1 Implementado

| Fuente | `source_type` | Backend | UI |
|--------|---------------|---------|-----|
| Upload manual | `files` | ✅ upload + ingest | ✅ |
| S3 | `s3` | ✅ sync + schedule | ✅ |
| Google Drive | `drive` | ✅ sync + schedule | ✅ |

Constraint DB actual (`migrations/00015_knowledge_drive.sql`):

```sql
CHECK (source_type IN ('files', 's3', 'drive'))
```

### 3.2 Parcial / en curso

| Componente | Estado |
|------------|--------|
| Datasource probe SQL (Postgres) | ✅ |
| Datasource probe S3, Drive | ✅ |
| Data retrievers CRUD | ✅ schema + API |
| Data retriever sync SQL/file | ⏳ pendiente workers |
| MySQL probe | ❌ driver pendiente |

### 3.3 Paridad v1 (SofIA Python) — pendiente en v2

Tipos en `backend/domain/datasource_types.py`:

- `sql`, `git`, `sharepoint`, `sharepoint-graph`, `drive`, `s3`, `smb`

---

## 4. Catálogo acordado (núcleo)

Fuentes validadas como **core del producto**:

| Fuente | Familia | Edición | Prioridad |
|--------|---------|---------|-----------|
| **Files** | file-like | Core OSS | ✅ hecho |
| **S3** | file-like | Core OSS | ✅ hecho |
| **Google Drive** | file-like | Core OSS | ✅ hecho |
| **SharePoint** | file-like | Core OSS | P0 — fase 2 |
| **Git** | file-like | Core OSS | P0 — fase 2 |
| **SMB** | file-like | Core OSS | P0 — fase 2 |
| **SQL** | record-like | Core OSS | P0 — fase 2 (data retriever) |

---

## 5. Fuentes adicionales recomendadas

### 5.1 Fase 3 — alto ROI, esfuerzo moderado

| Fuente | Familia | Justificación |
|--------|---------|---------------|
| **Confluence** | record-like | Wiki enterprise; mucho conocimiento operativo |
| **Web crawl** (`web`) | file-like | Help centers, docs públicas, intranet estática |
| **Azure Blob / GCS** | file-like | Mismo patrón S3; clientes multi-cloud |
| **OneDrive** | file-like | Subconjunto M365; compartir auth Graph con SharePoint |
| **SFTP/FTP** | file-like | Intercambio B2B legacy |

### 5.2 Fase 4 — Enterprise / demand-driven

| Fuente | Familia | Justificación |
|--------|---------|---------------|
| **Slack / Teams** | record-like | Decisiones y runbooks en chat |
| **Jira / ServiceNow / Zendesk** | record-like | Tickets resueltos = knowledge operativo |
| **Notion** | record-like | Popular en scale-ups |
| **Box / Dropbox** | file-like | Alternativas a Drive |
| **IMAP / Exchange** | record-like | Archivo email — **alto riesgo PII** |
| **RSS/Atom** | record-like | Changelogs, boletines |
| **Salesforce** | record-like | CRM notes, knowledge articles |
| **REST/GraphQL genérico** | record-like | Enterprise upsell; conector configurable |

---

## 6. Web scraping (`web`)

**Sí como fuente acotada. No como búsqueda web en tiempo real.**

| Aspecto | Decisión |
|---------|----------|
| Alcance | Lista de URLs seed + sitemap opcional + profundidad máxima |
| Seguridad | Allowlist de dominios, rate limit, respetar `robots.txt` |
| Extracción | Tika para HTML; headless browser solo si SPA (fase posterior) |
| Sync | Re-crawl programado; hash de contenido para detectar cambios |
| ACLs | Sin ACL clara → no indexar contenido autenticado sin modelo de permisos |

**Config propuesta:**

```json
{
  "seed_urls": ["https://docs.example.com/"],
  "sitemap_url": "https://docs.example.com/sitemap.xml",
  "max_depth": 2,
  "allowed_domains": ["docs.example.com"],
  "respect_robots": true,
  "auth": "none",
  "sync_schedule": "0 3 * * *"
}
```

**No confundir con:** búsqueda web en vivo (Tavily, Serper, Bing) → es una **tool del agente**, no knowledge indexado.

---

## 7. Decisiones de producto

### 7.1 Microsoft 365 unificado

Agrupar **SharePoint + OneDrive** bajo datasource `microsoft365` (Graph API):

```json
{
  "tenant_id": "...",
  "client_id": "...",
  "client_secret": "...",
  "resource_type": "site | drive | folder",
  "site_hostname": "...",
  "folder_id": "..."
}
```

En v1 existían `sharepoint` (REST) y `sharepoint-graph` (Graph). **Preferir Graph** en v2.

### 7.2 Git como file-like

- Filtro de paths: `docs/**`, `*.md`, `*.pdf`
- Sync por commit SHA (no reindexar repo entero en cada push)
- `source_uri`: `git:{repo}:{commit}:{path}`

### 7.3 SQL vía data retriever

- Query explícita con preview en UI
- Incremental: `WHERE updated_at > :last_sync`
- Un documento por fila (o agregación configurable)
- Metadata: `table`, `pk`, `updated_at`

### 7.4 Knowledge indexado vs tools en vivo

| Patrón | Cuándo |
|--------|--------|
| **Knowledge source** | Contenido estable, sync periódico, citas en RAG |
| **Agent tool** | Consulta en tiempo real (SQL live, web search, API externa) |

### 7.5 Metadata y gobierno (Enterprise)

Todo documento indexado debe preservar:

- `source`, `source_uri`, `updated_at`, `author` (si disponible)
- Tags ACL cuando el origen los exponga (SharePoint, Drive)
- Campos OWL en metadata: `containsPII`, `SecurityLevel` (ver `OPEN_SOURCE_STRATEGY.md` §4)

---

## 8. Roadmap por fases

```
Fase 1 — actual ✅
├── files, s3, drive
├── Tika + chunking + embeddings + reindex
└── sync schedule (S3, Drive)

Fase 2 — paridad v1 + enterprise docs
├── SharePoint / M365 (Graph API)
├── Git
├── SMB
├── SQL data retriever (worker sync)
├── Extender CHECK source_type en migración Goose
└── UI: selector de source_type ampliado en /knowledge

Fase 3 — ampliar superficie
├── Confluence
├── web (crawl acotado)
├── Azure Blob / GCS (reutilizar cliente S3 o alias)
└── SFTP

Fase 4 — Enterprise / demand-driven
├── Slack / Teams, Jira, Notion
├── Generic REST connector
├── ACL-aware retrieval (filtrar chunks por permisos del usuario)
└── Email (IMAP) con clasificación PII obligatoria
```

---

## 9. Implementación técnica (v2)

### 9.1 Patrón worker (file-like)

Seguir el patrón existente en `internal/jobs/`:

```
worker_sync_<source>.go   → lista cambios, encola ingest
worker_ingest_document.go → descarga, Tika, chunk, embed
schedule_<source>.go      → River periodic jobs
```

Paquetes de dominio en `internal/knowledgesvc/`:

```
s3sync.go, drivesync.go     ← referencia
sharepointsync.go           ← fase 2
gitsync.go, smbsync.go      ← fase 2
webcrawl.go                 ← fase 3
```

### 9.2 Extensión schema

Cada nuevo `source_type` requiere:

1. Migración Goose: ampliar `knowledge_source_type_check`
2. Columnas JSONB de conexión (patrón `s3_inline_config`, `drive_inline_config`)
3. Handler validation en `handlers/knowledge_collections.go`
4. UI en `gratia-frontend/src/pages/knowledge.astro`

### 9.3 Datasources vs source_type

| Concepto | Tabla | Uso |
|----------|-------|-----|
| Datasource reutilizable | `gratia.datasources` | Credenciales compartidas entre retrievers/colecciones |
| Colección knowledge | `gratia.knowledge` | `source_type` + config inline o `datasource_id` |
| Data retriever | `gratia.data_retrievers` | Sync programado knowledge ↔ datasource |

Modos de conexión (patrón S3/Drive):

- `inline` — credenciales en la colección
- `datasource` — referencia a `gratia.datasources.id`

---

## 10. Referencias

| Recurso | Ubicación |
|---------|-----------|
| Tipos datasource v1 | `backend/domain/datasource_types.py` |
| Sync S3 v1 | `backend/services/knowledge_s3_sync.py` |
| Sync Drive v1 | `backend/services/knowledge_drive_sync.py` |
| Data retriever compat | `backend/services/data_retriever_crud.py` |
| Knowledge collections v2 | `internal/handlers/knowledge_collections.go` |
| Workers sync v2 | `internal/jobs/worker_sync_s3.go`, `worker_sync_drive.go` |
| Estrategia OSS L3/L4 | `docs/OPEN_SOURCE_STRATEGY.md` |
| Paridad SofIA | `PARITY_REPORT.md` §Datasources |

---

## 11. Checklist por nueva fuente

Antes de marcar una fuente como "done":

- [ ] Probe en `POST /api/v1/datasources/{id}/probe`
- [ ] Worker sync + schedule River
- [ ] Incremental sync (no full reindex salvo reindex manual)
- [ ] `source_uri` estable + deduplicación por hash
- [ ] Formatos soportados alineados con Tika (`knowledgesvc/formats.go`)
- [ ] UI create/edit collection + estado sync en `/knowledge`
- [ ] Tests unitarios del conector + E2E smoke si aplica
- [ ] Documentación en este plan (mover de "pendiente" a "implementado")
