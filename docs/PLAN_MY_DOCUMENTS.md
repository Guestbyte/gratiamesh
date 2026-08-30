# PLAN_MY_DOCUMENTS.md — RAG personal del usuario end-user (Q1.4 / G13)

> **Estado:** ✅ Decisiones cerradas (grill 2026-08-30) — listo para implementar. Entregable de paridad **Q1.4** del [`PLAN_END_USER_CHAT_PARITY.md`](PLAN_END_USER_CHAT_PARITY.md).
> **Objetivo:** que un usuario final pueda subir **sus propios documentos** en `/app` y que el retrieval de sus conversaciones incluya esos documentos, de forma **segura (solo suyos)** y **compatible con el RAG por agente existente**.
> **Contexto adicional del grill:** investigación de seguridad sobre SofIA (`/user/personal_space`) y de los avatares de GM (Ana/end-user, Legal-bot/NHI, Luis/sponsor, Admin, Analyst) → sección 0.

---

## 0. Decisiones de diseño cerradas (grill 2026-08-30)

Matriz validada en sesión de diseño con el usuario. Son el **contrato** para la implementación.

| # | Tema | Decisión | Detalle |
|---|------|----------|---------|
| **P1** | Modelo de interacción | **Integración en pipeline existente de agentes** | `POST /api/v1/agents/{id}/run` recibe (sin que el cliente lo mande) los docs del usuario vía `Options.ExtraUserKnowledgeIDs`. **No** se crea request-type nuevo como SofIA (`type=my_documents`). El RAG personal se combina con el RAG del agente, no es mutuamente excluyente. |
| **P2** | Modelo de datos | **Reutilizar `knowledge`** con `owner_user_id` | `NULL` = global/admin; `NOT NULL` = personal del usuario. Único pipeline de ingest/retrieval, filtrado en retriever. Sin tablas nuevas. |
| **P3** | Nivel de aislamiento | **N3 — privado estricto OBO + deny-by-default** | El retriever solo ve docs personales si el **trigger user es el owner** Y el agente **tiene grant de acceso** (intersección, alineado con `PLAN_AGENT_IDENTITY.md`). **Deny-by-default** en modo autónomo (el agente **no** accede a docs personales si el trigger es un usuario diferente del owner). Admin **no** ve los docs personales en listados globales. |
| **P4** | Almacenamiento físico | **A — prefijo `userdocs/` en el bucket único** | Claves `userdocs/{user_id}/{doc_id}/{filename}` en el bucket S3 actual (SeaweedFS). Aislamiento por `{user_id}` en la clave. Download `attachment` + preview `inline`. Reconciliación con `ListPrefix`. Bucket separado (`S3_BUCKET_USERDOCS`) queda como evolución opt-in documentada, no en el MVP. |

**De dónde sale cada decisión** (investigación SofIA → adaptación GM):
- P1: SofIA usa toggle + `docs_ids` + React agent dedicado; GM lo absorbe en `agentrun` (sin request type) porque el routing ya es por agente.
- P2: SofIA usa tablas separadas (`user_documents` + Qdrant índice dedicado); GM reutiliza `knowledge` por el pipeline único Tika+chunks+embeddings y el retriever híbrido.
- P3: previene confused-deputy (agente compartido que exponga docs del usuario A al usuario B); alineado con NHI (`Actor/Trigger/Sponsor`, OBO).
- P4: SofIA usa bucket S3 propio + prefijo `users/{uid}/personal/`; GM usa un único bucket con prefijos por propósito (`Knowledge`, `Chat`, `Agents`, `Branding`, `Exports`) → el patrón natural es **un prefijo más**, no un bucket nuevo (cero config extra; backup del bucket ya cubre todo).

---

## 1. Contexto y hallazgos (investigación 2026-08-27)

### 1.1 Cómo funciona el RAG hoy (sin scope de usuario)
- Tablas: `gratia.knowledge` (colección), `gratia.knowledge_chunks` (texto), `gratia.chunk_embeddings` (vector, por `embedding_model`). (`migrations/00001_init.sql:166-207`)
- **El RAG se ata a AGENTES**, no a usuarios: es el array `agents.knowledge_ids UUID[]` (línea 90). No hay tabla de join; el agente carga su slice de colecciones.
- **`GratiaKnowledge` NO tiene campo de owner** (`internal/db/models.go:472`). Es el gap fundamental.
- Retriever híbrido RRF (`internal/retrieval/eino_adapter.go`): `EinoHybridRetriever` guarda `knowledgeIDs []uuid.UUID` (scope fijo en construcción).
- CTE SQL (`internal/repository/vectorrepo/repo.go` `SearchHybridChunks`): filtra por `$3::uuid[] IS NULL OR kc.knowledge_id = ANY($3)`. El `knowledgeIDs` se pasa como parámetro `$3` (viene "precalculado" del agente).
- Construcción del retriever: `internal/agentrun/retriever.go` `BuildRetriever(ctx, queries, agent)` → usa `agent.KnowledgeIds`, particiona en vector/graph (`graphsvc.PartitionKnowledgeIDs`), resuelve modelo de embedding y arma el retriever.

### 1.2 Embedding: restricción CLAVE
`internal/embedding/resolve.go` `ResolveForAgentKnowledge` exige que **todas** las colecciones enlazadas al retriever usen el **mismo** `embedding_llm_id` (o el mismo default): `"all linked knowledge collections must use the same embedding model"`.
→ **Consecuencia de diseño:** los documentos del usuario deben embedearse con el **mismo modelo de embedding que el agente** que los use. Si se permite al usuario elegir modelo, un documento embebido con modelo A no se podrá fusionar con un agente embebido con B.

### 1.3 Cómo el chat `/app` dispara RAG de agente (confirmado)
- El frontend `/app` (`gratia-frontend/src/pages/app/index.astro`) resuelve el agente default desde `preferences.default_agent_id` (líneas 597-598).
- Al enviar: crea sesión con `{ agent_id }` en `/api/v1/chat/sessions` (líneas 717-722) y llama a **`/api/v1/agents/{id}/run?stream=1`** cuando hay `agentId` (línea 737) — NO a `RunChatSession`. Ese path dispara `agentrun.Run` (con RAG por `agent.KnowledgeIds`). → **El RAG de agente SÍ funciona hoy en `/app`.**
- El handler `RunChatSession` (`handlers/chat_session_run.go:35`) es **LLM-only** (rechaza `session is not an LLM chat`). Solo se usa cuando no hay agente. No toca para Q1.4.

### 1.4 Ownership por usuario que ya existe (para imitar)
- `chat_sessions.user_id` + `requireSessionOwner` (`handlers/chat_session_auth.go`).
- `resolveAgentSession` (`handlers/agent_run.go:466`) crea/valida la sesión asociándola al `user_id` autenticado.
- Otros recursos con `user_id`: attachments (`chat_media`), `usage_log`, `agent_runs`, `conversations`, `data_agents.created_by`.
- Auth middlewares: `auth.CurrentUserID(ctx)`, `withAuth`. El gate de knowledge upload es `withAdmin` (solo admin).

### 1.5 Pipeline de upload reutilizable
- `internal/handlers/knowledge_upload.go` `UploadKnowledge`: multipart `file,name,description[,knowledge_id]`; si no hay `knowledge_id`, crea colección `source_type='files'` + documento, sube a S3, encola `knowledgesvc.EnqueueDocumentIngest` (Tika + chunking + embedding async).
- Rutas de upload existen con `withAdmin`. Para usuario final hay que exponer un endpoint nuevo con `withAuth` (end-user).

### 1.6 Almacenamiento físico en GM (investigación P4)
- `internal/storage/store.go`: el store S3 abstrae un **único bucket** (`S3_BUCKET`, default `gratia`) y **prefijos por propósito**: `knowledge/`, `branding/`, `chat/`, `agents/`, `exports/`. La clave se construye con `storage.Key(prefix, id, filename)` que sanitiza el nombre.
- API del store: `Put` / `Get` / `Delete` / `EnsureBucket` (+ `ListPrefix` en `list.go` para listar objetos bajo un prefijo — útil para reconciliación/backup).
- **El stack actual no soporta multi-bucket**; SofIA sí usa bucket separado para `user_space`. En GM **no hace falta**: el prefijo aísla por usuario y el backup del bucket único ya cubre `userdocs/`.
- **Patrón de download/preview ya resuelto** en `handlers/chat_attachments.go` `GetChatAttachment`: ownership check → `storage.Get` → `Content-Disposition: inline; filename=...` (el browser renderiza imágenes/PDF en su sitio) + `?download=1` para `attachment`. Este patrón se clona para los ficheros personales.
- **Límite de tamaño** ya establecido en chat: `maxChatAttachmentBytes = 25 MiB` → mismo límite para `my-documents`.

---

## 2. Diseño propuesto

### 2.0 Almacenamiento físico: prefijo `userdocs/` en el bucket único (P4)
```
S3 bucket único (gratia)
└── userdocs/
    └── {user_id}/
        └── {knowledge_id}/
            └── {filename sanitizado}   # storage.Key(storage.PrefixUserDocs, userID+"/"+kID, filename)
```
- **Nuevo prefijo** `PrefixUserDocs = "userdocs"` en `internal/storage/store.go` (junto a `PrefixKnowledge`…).
- **Aislamiento por usuario** via `user_id` en la clave; ningún otro usuario/algoritmo colisiona.
- **Sin cambios de config**: el bucket actual `gratia` ya soporta el prefijo; backup/restore del bucket cubre todo.
- **Row en `knowledge`** guarda `storage_key` (como hoy `knowledge_documents.storage_key`) → download/preview no dependen de listar S3.
- **Reconciliación**: `storage.ListPrefix(ctx, store, "", "userdocs/{user_id}/", 1000)` para detectar huérfanos (objeto sin row en Postgres) y reindexarlos — robustez ante fallos de ingest y facilita restore.
- **Evolución opt-in (no MVP)**: bucket separado `S3_BUCKET_USERDOCS`. El `Config` de storage debería aceptar un segundo bucket; el `Store` ya recibe `bucket` en `ListPrefix` por llamada. Se documenta, no se implementa.

### 2.1 Datos: `owner_user_id` en `knowledge`
```
ALTER TABLE gratia.knowledge ADD COLUMN owner_user_id UUID NULL REFERENCES gratia.users(id) ON DELETE CASCADE;
CREATE INDEX ON gratia.knowledge (owner_user_id, status);
```
- `NULL` = colección **global/admin** (comportamiento actual: la ven todos los agentes que la enlazen).
- `NOT NULL` = colección **personal del usuario**; solo su owner la puede leer/usar.
- Los documentos personales se crean en colecciones `source_type='files'` con `owner_user_id` seed.
- No se mete una tabla nueva: se reutiliza `knowledge` con el campo de owner.

### 2.2 Scope en runtime: inyectar IDs del usuario al retriever
Se añade un campo `UserKnowledgeIDs []uuid.UUID` a `agentrun.Options` y se fusiona con `agent.KnowledgeIds` **antes** de `BuildRetriever`, solo en el **agente raíz** (no se propaga a subagentes para que un supervisor no filtre por los docs del usuario en cada hijo).

Detalle de implementación:
1. `agentrun/runner.go` `Options` → `ExtraUserKnowledgeIDs []uuid.UUID`.
2. `agentrun/modes.go` (runLeaf/runSupervisor) → fusionar: `effective := union(agent.KnowledgeIds, opts.ExtraUserKnowledgeIDs)` y pasar a `BuildRetriever` (firma ampliada) o a un helper que llame a `BuildRetriever` con ambos.
3. `BuildRetriever` también debe resolver embeddings del **conjunto** (todas train el mismo modelo) → `ResolveForAgentKnowledge(effective)`.
4. **Seguridad**: el handler **nunca recibe IDs del cliente** para scoping. Deriva la lista por `owner_id` del usuario autenticado (query `ListMyKnowledgeByOwner(userID)`). Así el usuario no puede leer/vincular docs ajenos.

### 2.3 Endpoints nuevos (todos `withAuth`, end-user)
| Método | Ruta | Handler | Notas |
|--------|------|---------|-------|
| `POST` | `/api/v1/chat/my-documents` | `UploadMyKnowledge` | multipart, crea colección `owner_id=user`, sube a `userdocs/`, encola ingest. Reutiliza pipeline de `knowledge_upload.go` con el `owner` seteado. Límite 25 MiB (igual que adjuntos de chat). |
| `GET` | `/api/v1/chat/my-documents` | `ListMyKnowledge` | lista colecciones `owner_id=user` (id, name, status, file_size, content_type, created_at, download_url, preview_url). |
| `GET` | `/api/v1/chat/my-documents/{id}/file` | `GetMyKnowledgeFile` | **download/preview**: ownership check (`owner_user_id == auth`), `storage.Get`, `Content-Disposition: inline` (preview PNG/PDF) o `attachment` con `?download=1`. Clona `GetChatAttachment`. |
| `DELETE` | `/api/v1/chat/my-documents/{id}` | `DeleteMyKnowledge` | borra fila **y** objeto `userdocs/` solo si `owner_id=user`. |
| `POST` | `/api/v1/chat/sessions/{id}/run` (o `{agent}/run`) | pasar implícito | si el usuario tiene docs, se incluyen; no cambia el contrato. |

> Alternativa: exponer bajo `/api/v1/my-documents`. Se elige `/api/v1/chat/my-documents` para agruparlo con el end-user chat y reutilizar middleware.

### 2.4 Habilitar "Mis Documentos" por defecto en `/app`
- El env o `app_settings` controla si el retriever agrega los docs del usuario. En el MVP, **siempre** se incluyen los `owner_id=user` (cuando existan y el agente use el mismo modelo). Umbral de configurabilidad opcional post-MVP.

### 2.5 UI `/app` "Mis Documentos"
- **Sección sidebar** en `src/app/index.astro`: botón de subir, lista de documentos con state (subiendo/índice_ready/error) y botón borrar con `window.sofiaConfirm`.
- Reutiliza `isAcceptedFile`/`isImageFile` (Q1.5) para validar; PDF/txt/md/docx/office.
- **Acciones por documento**: preview (`/file` inline, `target=_blank`) y descarga (`/file?download=1`).
- Al responder, las citas/fuentes (Q1.2) muestran esos docs por su `name` (vía `knowledges` ya persistidas por `agentrun`).
- Estado: `myDocs: []`, `myDocsLoaded: false`, `uploadingDoc: false`.

---

## 3. Slice de implementación (orden)

| # | Slice | Entregable | Ficheros |
|---|-------|-----------|----------|
| 1 | **Migración + sqlc** | `owner_id` en `knowledge` + queries `ListKnowledgeByOwner`, `GetKnowledgeByOwner(id, owner)`, `DeleteKnowledgeByOwner` | `migrations/00070_my_documents.sql`, `queries/knowledge.sql`, `internal/db/*` (regen `make sqlc-generate`) |
| 2 | **Backend handlers + storage** | `PrefixUserDocs` en `storage/store.go`; `UploadMyKnowledge` (sube a `userdocs/`), `ListMyDocuments`, `GetMyKnowledgeFile` (download/preview), `DeleteMyDocuments` (fila **+ objeto S3**) — todos con ownership check | `internal/storage/store.go`, `internal/handlers/chat_my_documents.go`, `internal/server/routes_chat.go` |
| 3 | **Scoping en agentrun** | `Options.ExtraUserKnowledgeIDs`, fuse + pass a `BuildRetriever` | `agentrun/runner.go`, `agentrun/modes.go`, `agentrun/embedder.go` |
| 4 | **Cablear `/app run`** | handler `RunAgent` carga `owner` docs del usuario y los interna en `Options.ExtraUserKnowledgeIDs` | `handlers/agent_run.go` |
| 5 | **UI `/app`** | sidebar "Mis Documentos" + upload/list/delete/preview/download + estado | `src/app/index.astro` |
| 6 | **Tests + E2E** | tests handlers (ownership + storage) + boundary `go list` + E2E `my-documents` spec | `internal/handlers/*_test.go`, `e2e/end-user-chat.spec.ts` |

---

## 4. Riesgos y mitigaciones

| Riesgo | Impacto | Mitigación |
|--------|---------|-----------|
| **Modelo embedding distinto** bloquea la fusión docs-usuario + agente | Alto | Obligar en upload a usar el `DefaultEmbeddingModel`, o el mismo del agente target; validación previa a la mezcla; error claro si diferestar |
| **Ownership leak** (usuario lee docs ajenos) | Alto | El scope jamás viene del cliente; siempre `owner_id` del `auth.CurrentUserID`; access checks en list/get/delete |
| **Retriever cofijo por agente** (sub-supervisors) | Medio | `ExtraUserKnowledgeIDs` solo en raíz; no propaga a hijos |
| **Ingest async race** (doc subido y consultado antes de estar ready) | Medio | status `pending/extracting/embedding` en lista; retriever usa `knowledge_chunks` (vacío hasta ready) — sin error, solo no hits |
| **Query que no tiene compatibility con las `seed`** | Medio | migrants `owner_id` nullable, no breaking para dato existente |
| **Orphan en S3 tras fallo de ingest** (objeto subido pero sin row, o row sin objeto) | Medio | `Delete` limpia objeto+row (fila primero, objeto después); `ListPrefix` detecta y reindexa huérfanos; `GetMyKnowledgeFile` con row sin objeto → 404 limpio |
| **Preview expone fichero a no-owner** | Alto | `GetMyKnowledgeFile` hace ownership check idéntico a `GetChatAttachment`; `inline` solo para tipos seguros (imagen/PDF), resto `attachment` |

---

## 5. Impacto / métricas de entrega

- **Complejidad:** `L` / ~700-1000 LOC (BE+FE+SQL+storage) / **riesgo medio-alto** (retrieval + permisos + ficheros).
- **Superficie:** `migrations/` · `queries/` + `internal/db/` (regen) · `internal/storage/` · `internal/handlers/` · `internal/agentrun/` · `gratia-frontend/src/pages/app/`.
- **Verificación:** `make test` (handlers ownership + unit retriever fuse) · boundary check (`go list -deps internal/agents`) · E2E `my-documents` (upload → list → preview → download → delete) · probe manual en `gratiamesh.local/app`.

---

## 6. Fuera de alcance (MVP)
- **RAG personal multi-modelo** — exige arquitectura de "pool de retrievers", gran cambio. No en esta iteración.
- **Compartir documentos entre usuarios / públicos (G17)** — requiere ACL, separado.
- **Carpetas / múltiples agrupaciones** de documentos del usuario.
- **Edición de texto del documento**; solo upload/re-upload delete.