# Plan: Azure knowledge + LLM (Blob, AI Search / Foundry IQ, Azure OpenAI)

> **Status:** approved via grill (2026-11-21) · **Product home:** Proyecto 2 — internal support RAG  
> **Sibling thread:** Análisis de proyectos Gratia (`bc-d2e64494`) · `docs/private/PLAN_SIX_PROJECTS_VIABILITY.md`  
> **Ship:** single release (Blob + Search + Azure LLM)

## 1. Goal

Let an admin wire Microsoft Azure into GratiaMesh without leaving the Console:

1. **Ingest** documents from **Azure Blob** into the normal RAG pipeline (pgvector).
2. **Query** an existing **Azure AI Search** index or **Foundry IQ Knowledge Base** at runtime (no local re-index).
3. **Call** **Azure OpenAI / Foundry model deployments** via Bifrost (`kind=azure`).

## 2. Grill decisions (locked)

| # | Topic | Decision |
|---|--------|----------|
| 1 | Release scope | Blob + Search + Azure LLM together |
| 2 | Search API | UI toggle `index` \| `knowledge_base` |
| 3 | Auth | API key/SAS **and** Entra |
| 4 | Remote citations | Minimal: `title` + `document_id` + `index`/`kb` |
| 5 | `require_rag_citation` | Applies to remote hits (id/title enough) |
| 6 | Azure LLM | Same epic — Build → Providers/LLMs |
| 7 | Credentials | Inline on collection **and** reusable datasource |
| 8 | Multi-KB retrieve | Parallel pgvector + each remote; merge top-K |
| 9 | Index field map | Admin sets `id_field`, `title_field`, `content_fields[]` |
| 10 | Search detail UX | Dedicated remote panel + Test query (no Documents) |
| 11 | Blob | Full S3 parity (schedule, pattern, sync, tombstone, reindex, probe) |
| 12 | Entra | Client credentials **and** managed identity |

**Default (not grilled):** per-source min-max score normalization before merge.

## 3. Source types

| `source_type` | Behavior | Vectors |
|---------------|----------|---------|
| `azure_blob` | Sync → SeaweedFS → extract → chunk → embed | **pgvector** |
| `azure_ai_search` | Runtime HTTP to Search / KB retrieve | **None** (remote) |

Do **not** overload `s3` for Blob.

## 4. UX (Console)

### Discover → Knowledge

- New options: **Azure Blob**, **Azure AI Search / Foundry IQ**.
- Blob form: connection (inline | datasource), account URL, container, prefix/pattern, auth (key/SAS | Entra client | managed identity), schedule. Detail = Documents + Sync + Reindex (like S3).
- Search form: mode `index` | `knowledge_base`, endpoint, index or KB name, field map, auth. Detail = remote panel + **Test query**; no Documents; Reindex hidden. Badge `remote`.

### Discover → Datasources

- Kinds: `azure_blob`, `azure_ai_search` (shared credentials).

### Build → Models / Providers

- `kind=azure`: endpoint + deployment aliases + key or Entra / MI; Bifrost `azure_key_config` + `aliases`.

### Agent

- Attach any mix of Blob / Search / existing KBs.
- `search_knowledge` / pre-RAG fan-out; `require_rag_citation` accepts remote minimal citations.

## 5. Architecture

```
agent.knowledge_ids
  → PartitionKnowledgeIDs
       graph | vector (pg) | remote (azure_ai_search)
  → MultiRetriever: parallel Retrieve → normalize scores → topK
```

Blob job: `SyncKnowledgeAzureBlobJob` (list → ingest → tombstone → finalize), same phases as S3.

Search: `retrieval.AzureAISearchRetriever` (index search **or** KB retrieve by config).

LLM: existing Bifrost `azure` provider; Console must persist endpoint + deployment map on provider/LLM sync.

## 6. Schema

Migration `00124_knowledge_azure.sql` (illustrative):

- Extend `knowledge_source_type_check` with `azure_blob`, `azure_ai_search`.
- Blob: `azure_blob_connection_mode`, `azure_blob_inline_config`, `azure_blob_secret_enc`, pattern/prefix fields as needed.
- Search: `azure_search_connection_mode`, `azure_search_inline_config` (includes `mode`, field map), `azure_search_secret_enc`.
- Datasource `kind` check: add `azure_blob`, `azure_ai_search`.
- Job policy row for `SyncKnowledgeAzureBlobJob`.

Secrets: seal with existing knowledge secret helpers (same as M365/S3).

## 7. Code surfaces

| Area | Work |
|------|------|
| `migrations/00124_*` | Schema |
| `queries/knowledge.sql` + sqlc | CRUD fields |
| `knowledgesvc/` | Blob client + sync; Search client + probe |
| `retrieval/` | Azure retriever + multi merge |
| `graphsvc.PartitionKnowledgeIDs` | `remoteIDs` |
| `agentrun.BuildRetriever` | Wire multi |
| `handlers/knowledge_*` | Validate create/update/sync/probe |
| `llmgateway` + `models.astro` | Azure endpoint/deployments |
| `discover/knowledge.astro` | Forms + remote detail |
| `discover/datasources.astro` | New kinds |
| E2E / unit | Mock Search; Blob sync smoke if creds |

## 8. Non-goals

- Hosting agents inside Foundry Agent Service.
- Pushing Gratia chunks *into* Azure AI Search.
- Replacing SeaweedFS with Azure Blob as platform object store.
- Literal-quote G7 overlap checks on remote snippets (citations stay minimal).

## 9. Verification

- Create Blob KB → sync → documents → agent RAG citations from pgvector.
- Create Search KB (index + KB modes) → Test query → agent with only remote KB cites id/title.
- Mixed agent: files + Search → merged hits.
- Provider `azure` → chat completions via Bifrost deployment.
- Probe fails closed on bad key (no 500 on chat).
- `make frontend-embed`; version bump; `make vps-compose-deploy`.

## 10. Complexity

| Slice | Complexity / ~LOC / risk |
|-------|--------------------------|
| Blob sync + UI | `L` / ~400 / medium |
| Search remote + MultiRetriever + UI | `L` / ~600 / high |
| Azure LLM Console | `M` / ~200 / medium |
| Entra (client + MI) | `M` / ~200 / medium (ops) |
