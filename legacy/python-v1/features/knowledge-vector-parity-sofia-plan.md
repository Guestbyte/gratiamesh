# Informe: paridad Knowledge / vectores — SofIA completo vs SofIA Light (ChromaDB vs realidad)

**Fecha:** 2025-03-24  
**Objetivo:** Alinear el diseño de *knowledge* en `gratiamesh` con el comportamiento y modelo mental de SofIA “grande”, y planificar implementación por fases.

---

## 1. Aclaración importante: ChromaDB en SofIA completo

Tras revisar `libraries/sofia-core` y el backend admin:

| Tema | SofIA completo (producción) | Notas |
|------|-----------------------------|--------|
| **Almacén vectorial** | **Qdrant** | `VectorIndexer`, `QdrantManager`, `qdrant_client`; comentarios en factory: *“Vector algorithms (Qdrant-based)”*. |
| **ChromaDB** | **No aparece** en `sofia-core` | No hay referencias a `chromadb` en el código Python del core. |
| **Metadatos** | PostgreSQL (BD “admin” + BD dedicada *knowledge* vía env) | `KnowledgeManager` usa motor configurado por variables de entorno. |
| **Open WebUI / docs Light** | Chroma mencionado como **opción de mercado** | Ver `knowledge-sqlite-openwebui-research.md`: patrón “SQLite app + vector DB”; no implica que SofIA grande use Chroma. |

**Conclusión:** La paridad “con SofIA grande” para vectores debe apuntar a **Qdrant + mismo pipeline conceptual** (índice, embeddings, chunks, filtros). **ChromaDB** sería una alternativa solo si se prioriza simplicidad tipo Open WebUI y se acepta **desalineación** con el stack principal.

---

## 2. Cómo funciona Knowledge en SofIA grande (resumen técnico)

### 2.1 Entidades principales

1. **Index (`index`)**  
   - Tipo `vector` o SQL.  
   - Vector: `algorithm` (p. ej. `parent_child`, `simple_vector`), `fields_schema`, `embeddings_model_id` (FK a `llm` tipo embeddings).  
   - Colección Qdrant derivada del índice / knowledge.

2. **Knowledge (`knowledge`)**  
   - Referencia `index_id`.  
   - Tipos como `regular`, `file`, etc.  
   - Metadatos de seguridad: `ambit`, `roles`, `security_group`.  
   - Estado: `enabled`, `last_execution`, errores acumulados, sync manual vía API.

3. **Data retriever (`dataretriever`)**  
   - Conecta un **knowledge** con **fuentes** (SQL, ficheros, conector remoto, etc.).  
   - Define incremental vs full, columnas de contenido, etc.

4. **Conectores (`connector.py`)**  
   - Tipos: `sql`, `drive`, `sharepoint`, `git`, `s3`, `smb`, `sharepoint-graph`.  
   - `try_connection`, `download`, `check_files_available`.

5. **Ejecución**  
   - **`Runner.run(knowledge_id, last_execution)`**: orquesta retrievers → parse/chunk → **indexer vectorial** → upsert en **Qdrant**.  
   - **`FileRunner.run`**: flujo fichero → MinIO + indexación (admin `knowledge_file.py`).  
   - **`POST .../knowledge/sync?knowledge_id=`**: sync inmediato; errores → `increment_errors`, posible disable tras N fallos.

6. **Uso en chat / agentes**  
   - **RAG tool** (`rag_tool.py`): búsqueda en Qdrant con filtros por roles / índice; usa `KnowledgeManager` para resolver knowledges por índice.  
   - **Copilot / grafos**: `tool_ids` en configuración; `ToolManager` carga *knowledge tools* desde tabla `knowledge_tools`.  
   - Agentes (LangGraph) reciben `tool_ids` y ejecutan herramientas cargadas así.

En **SofIA Light** hoy **no** existen agentes ni tabla equivalente de *knowledge tools*; el TODO ya lo menciona.

---

## 3. Gap respecto a SofIA Light (estado actual)

| Capacidad SofIA grande | SofIA Light |
|------------------------|-------------|
| Qdrant + colecciones por índice | No (TODO: qdrant en `TODO.md`) |
| CRUD knowledge / index / datasource / retriever | Parcial / ausente; storage S3 por propósito sí |
| Conectores externos (Drive, Git, …) | No |
| `Runner` / sync programado o manual | Patrón reciente: *scheduled tasks* + `POST .../run` (replicable para “reindex”) |
| RAG en chat | Pendiente (TODO sección chat/tools) |
| Agentes + `tool_ids` | No |

---

## 4. Opciones de motor vectorial en Light

| Opción | Pros | Contras |
|--------|------|--------|
| **Qdrant** (recomendado para paridad) | Mismo modelo mental y código reusable conceptualmente; ya en roadmap docker | Operación + dimensión de embeddings alineada con `llm` |
| **Chroma embebido** | Rápido de prototipar; familiar si se mira Open WebUI | **No es** lo que usa SofIA grande; migración posterior |
| **sqlite-vec** | Un solo fichero | Menos paridad con Qdrant; límites multi-proceso |

**Recomendación:** Para **paridad con SofIA grande**, usar **Qdrant** en `docker-compose` (ya listado en TODO) y API thin en Light. Chroma solo como spike desechable si se necesita demo muy rápida **sin** compromiso de paridad.

---

## 5. Plan de implementación por fases

### Fase A — Fundamentos (hacer primero)

1. **Servicio Qdrant** en compose + variables (`QDRANT_URL` o host/puerto) y check en `/ready`.  
2. **Modelo de datos mínimo en SQLite (Light)** alineado conceptualmente:  
   - `knowledge` (nombre, `index_id` o nombre de colección, `embeddings_llm_id`, flags)  
   - `index` o convención de nombres de colección + schema simplificado  
3. **Un solo flujo vertical:** subida de fichero (o texto) → chunk → embeddings con LLM existente en Light → upsert Qdrant.  
4. **Endpoint admin:** “reindexar / sincronizar ahora” (análogo a `sync_knowledge`) y estado (`last_error`, etc.).  

*Sin* conectores externos ni agentes todavía.

### Fase B — Paridad “RAG en producto”

5. **Tool RAG** (o endpoint interno) que ejecute búsqueda vectorial + ensamblado de contexto (mismo contrato que se esperará del chat).  
6. Integración con **chat/completions** o `/raw` según diseño ya marcado en `llm-raw-chat-completions-parity-openai.md`.  
7. **Filtros** mínimos (p. ej. por `knowledge_id` / rol) para acercarse a `rag_tool.py`.

### Fase C — Fuentes y operación

8. **Conectores** priorizados (p. ej. `s3` + `git` primero si encajan con vuestro uso; el resto según demanda).  
9. **Tareas programadas** tipo “sync knowledge” (patrón ya usado en scheduled tasks).  
10. **Import/export** de definiciones de knowledge/index (alineado con JSON snapshot).

### Fase D — Agentes (post-paridad knowledge)

11. Entidad **agent/copilot** simplificada o enlazar `tool_ids` cuando exista tabla de tools.  
12. **Knowledge tools** registrados como en `KnowledgeToolManager` (nombre, binding a índice/knowledge).

---

## 6. Qué hacer primero (orden recomendado)

1. **Fijar motor: Qdrant** en Light y documentar que Chroma no es el target de paridad con SofIA grande.  
2. **Fase A completa**: un único flujo *file → chunks → embeddings → Qdrant* + API sync manual.  
3. **Fase B mínima**: una búsqueda RAG invocable desde backend (y luego chat).  
4. Deferir conectores multi-fuente y agentes hasta tener **búsqueda estable** y **un tipo de fuente** (fichero/S3) bien cerrado.

---

## 7. Referencias en el repo (lectura rápida)

- Vector / Qdrant: `libraries/sofia-core/src/sofia_core/knowledge/indexers/vector/base.py`  
- Factory indexers: `.../knowledge/indexers/factory.py`  
- Conectores: `.../knowledge/connector.py`  
- Runner sync: `.../knowledge/runner.py`  
- Admin sync: `backend/src/endpoints/admin/knowledge.py` (`POST /sync`)  
- RAG tool: `libraries/sofia-core/src/sofia_core/ai_components/tools/rag_tool.py`  
- Light investigación previa: `gratiamesh/features/knowledge-sqlite-openwebui-research.md`

---

*Fin del informe.*
