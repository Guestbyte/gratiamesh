# Informe: vectores, SQLite y Knowledge (referencia Open WebUI → SofIA Light)

**Objetivo del documento:** investigar cómo encajan **vectores**, **SQLite** y patrones tipo **Open WebUI** para diseñar en SofIA Light una **página Knowledge** donde se vectoricen documentos (PDF, TXT, etc.), existan **“conocimientos”** (colecciones) configurables, cada uno con **API externa** opcional y **LLM de embeddings** asociado para consultas semánticas.

**Audiencia:** arquitectura y producto; no es una especificación de implementación cerrada.

---

## 0. Decisiones validadas (SofIA Light)

Las siguientes decisiones están **confirmadas para el diseño e implementación** (revisión alineada con producto):


| Decisión                            | Detalle                                                                                                                                                                                                                                                                                                     |
| ----------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Almacén vectorial por Knowledge** | Cada conocimiento tiene **su propia** configuración de backend: no hay un único motor global impuesto por instalación.                                                                                                                                                                                      |
| **Instalación limpia (default)**    | **Chroma embebido / persistencia local** (equivalente a la opción **A** del análisis): mismo espíritu que Open WebUI por defecto, sin exigir otro servicio. Almacenar de forma organizada con y como sqlite.                                                                                                |
| **Opciones adicionales por UI**     | Además del default: **Chroma como servicio externo** (HTTP) y **pgvector en Postgres externo**. Credenciales y URL guardadas en **BD (cifrado)** y editables desde la UI; la elección del motor **no** depende de variables de entorno por conocimiento.                                                    |
| **Fuera de alcance**                | **sqlite-vec** y “vectores solo dentro del SQLite de app” (**opción D**): **no** se implementan en esta fase; solo aparecen como **contexto de mercado** en §3.1.                                                                                                                                           |
| **Chat en admin (fase 1)**          | Chat **simplificado** en el **menú superior** del admin, con selector de **modelo de chat** (y hueco para **agente** cuando exista integración clara). La consulta a las bases de conocimiento sigue el **pipeline RAG en servidor** descrito en §5.5 (no exclusivamente vía agente en la primera entrega). |
| **Reranking**                       | Opcional por Knowledge (config UI), etapa posterior al retrieval ancho (véase paso 6 en §4 y fila “Calidad RAG” en §6); detalle de implementación en roadmap §8.                                                                                                                                            |
| **Import / export (Settings)**      | Todo lo nuevo de Knowledge debe **integrarse** en la feature de **importación/exportación JSON** de SofIA Light (snapshot lógico con selección granular), incluyendo **replicación de bases, documentos y, según modo, vectores**; ver §5.6.                                                                |


*Nota de plataforma:* la URL/credenciales de la **base de datos principal** de SofIA Light (SQLite/Postgres de la app) puede seguir siendo un asunto de despliegue; lo que queda **100 % por UI por conocimiento** es el **vector store** (Chroma local vs Chroma remoto vs pgvector) y secretos asociados.

---

## 1. Resumen ejecutivo


| Tema                                    | Conclusión breve                                                                                                                                                                                                                                                                                                                           |
| --------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| **Open WebUI y “SQLite para vectores”** | Open WebUI **no** guarda los embeddings en el mismo fichero SQLite de metadatos de app de forma nativa “solo SQL”. Por defecto usa **ChromaDB** (a menudo **persistido con SQLite por debajo**) para vectores, y **SQLite/Postgres** para datos de aplicación. Permite **VECTOR_DB** externo (pgvector, Qdrant, Milvus, OpenSearch, etc.). |
| **SofIA Light (decidido)**              | **Chroma local por defecto** en instalación limpia; **por Knowledge** se puede elegir **Chroma remoto** o **pgvector externo**. Metadatos de app en el SQLite (o Postgres) actual del proyecto. **sqlite-vec no** entra en alcance.                                                                                                        |
| **Patrón Knowledge (Open WebUI)**       | *Knowledge bases*, subida de ficheros, chunking, RAG en chat (#nombre), modelo de **embeddings** configurable, modo **retrieval** vs **full context**, y en modo agente **herramientas** (`query_knowledge_bases`, etc.).                                                                                                                  |
| **Tu visión (SofIA Light)**             | Entidad **Knowledge** + documentos/chunks + **embedding LLM** por conocimiento + **vector backend** por conocimiento + **API externa** opcional + UI **Knowledge** + **chat admin** con RAG servido por backend + **export/import** para clonar o mover instalaciones.                                                                     |


---

## 2. Cómo lo hace Open WebUI (referencia)

### 2.1 Separación datos de app vs almacén vectorial

Según documentación y discusiones del proyecto:

- **Datos relacionales** (usuarios, workspace, etc.): **SQLite** (o Postgres en despliegues mayores).
- **Embeddings / búsqueda semántica**: por defecto **ChromaDB** (persistencia local; internamente puede usar SQLite).
- **Configurable en UI**:  para usar **pgvector**, **Qdrant**, **Milvus**, **OpenSearch**, **Chroma** (remoto o embebido), etc.

**Implicación:** “Como Open WebUI” en producción suele ser **SQLite + motor vectorial dedicado** (p. ej. Chroma), no un único fichero relacional para todo el RAG.

### 2.2 Flujo Knowledge / RAG

De la documentación pública de Open WebUI ([Knowledge](https://docs.openwebui.com/features/ai-knowledge/knowledge/)):

1. **Knowledge bases** como contenedores de información.
2. **Documentos** subidos (API: `POST /api/v1/files/`, luego asociación a knowledge `POST /api/v1/knowledge/{id}/file/add`).
3. **Procesamiento asíncrono** de ficheros (hay que esperar a que termine el procesado antes de usar el contenido).
4. **Modo de uso en chat:** referencia con `#` + nombre; **Focused retrieval** (RAG por chunks) vs **full document**.
5. **Modelo de embeddings** configurable (admin; referencias a modelos tipo sentence-transformers u otros vía Ollama/OpenAI según despliegue).
6. **Modo agente:** herramientas nativas para listar/buscar knowledge bases y archivos (`query_knowledge_bases`, `list_knowledge_bases`, etc.).

**Implicación para SofIA Light:** puedes copiar el **modelo mental** (colección → ficheros → chunks → embed → consulta), adaptando stack y APIs.

---

## 3. Almacenes vectoriales en SofIA Light (alcance acordado)

Cada **Knowledge** referencia **un** backend entre los tres siguientes (configuración en UI, persistida en BD):


| Código                      | Modo                                                              | Uso                                                                                                           |
| --------------------------- | ----------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------- |
| **A — `chroma_local`**      | Chroma **embebido** con persistencia en disco junto al despliegue | **Default en instalación limpia.** Mínima fricción operativa; mismo patrón mental que Open WebUI por defecto. |
| **B — `chroma_remote`**     | Chroma como **servicio HTTP** (instancia externa)                 | Varios workers de API, HA del índice, o separación de recursos. URL/auth en UI (cifrado).                     |
| **C — `pgvector_external`** | **Postgres + pgvector** ajeno al SQLite de app (DSN dedicado)     | Equipos que ya operan Postgres; concurrencia y backup familiares. Conexión en UI (cifrado).                   |


**Reglas:**

- **Un índice lógico por Knowledge** (colección / tabla namespaced por `knowledge_id`); no mezclar en el mismo índice embeddings de **dos modelos** distintos sin re-indexar.
- Si el despliegue usa **varios workers** y un Knowledge sigue en `chroma_local`, hay riesgo de contención; la UI puede **avisar** o **restringir** según política del producto (recomendación: en multi-worker fuerte, migrar ese Knowledge a **B** o **C**).

### 3.1 Contexto de mercado (no implementar en esta fase)

- **sqlite-vec** y embeddings como **BLOB** naive: referencia de ecosistema; **no** entran en el MVP.

### 3.2 Comparación breve A vs B vs C


| Criterio                     | A Chroma local | B Chroma remoto            | C pgvector externo                          |
| ---------------------------- | -------------- | -------------------------- | ------------------------------------------- |
| Ops                          | Mínimas        | Servicio Chroma que operar | Postgres que operar                         |
| Multi-worker API             | Limitado       | Adecuado                   | Adecuado                                    |
| Paridad Open WebUI “default” | Alta           | Alta (sigue siendo Chroma) | Distinto motor, misma API interna abstracta |


### 3.3 Otros almacenes vectoriales del mercado (post-MVP)

**¿Vale la pena añadirlos ya en código?** **No como conjunto:** multiplican dependencias, contratos de autenticación, límites de cuota y pruebas. **Sí vale la pena** mantener el diseño actual (`VectorStoreAdapter` + config por Knowledge en UI) para que **cada nuevo motor sea un adaptador aislado** cuando haya demanda clara.

Ejemplos **frecuentes** en productos RAG y en documentación tipo Open WebUI (además de Chroma y pgvector, ya cubiertos):


| Familia                                                                 | Notas breves                                                                                             |
| ----------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------- |
| **Qdrant** (self-hosted o Qdrant Cloud)                                 | Muy usado en stacks OSS; API HTTP/gRPC clara; encaja bien como “D” futuro.                               |
| **Pinecone**                                                            | SaaS gestionado; modelo por índice y API key; buen candidato si el público prioriza “sin operar índice”. |
| **Weaviate**                                                            | Self-hosted o cloud; esquema y GraphQL/REST; más superficie de integración.                              |
| **Milvus / Zilliz Cloud**                                               | Orientado a volumen y búsqueda ANN; útil en equipos que ya lo usan en datos.                             |
| **Elasticsearch / OpenSearch**                                          | Vectores vía `dense_vector` / kNN; encaja donde ya hay cluster de búsqueda.                              |
| **Azure AI Search**, **Vertex AI Vector Search**, **Amazon OpenSearch** | Típicos en clientes “todo en la nube del proveedor”; integración fuerte con IAM y costes.                |


**Criterio para priorizar el siguiente adaptador:** (1) peticiones reales de despliegue, (2) posibilidad de probar en CI sin credenciales opacas, (3) alineación con **import/export** (modos `reindex` y `embeddings_bundle` suelen bastar; los **dumps nativos** del proveedor serían el análogo de la opción 3 por servicio).

---

## 4. Pipeline típico: PDF, TXT → base → pregunta

1. **Ingesta:** subida de fichero (PDF, TXT, MD, etc.).
2. **Extracción de texto:** librerías según tipo (p. ej. PDF: pypdf, pdfplumber; evitar OCR salvo requisito).
3. **Chunking:** tamaño y solapamiento (p. ej. 512–1024 tokens, overlap 10–20%).
4. **Embedding:** llamada al **modelo de embeddings** elegido (OpenAI, local, etc.) → vector por chunk.
5. **Persistencia:** insertar en almacén vectorial + metadatos (knowledge_id, source_file, offset, etc.).
6. **Consulta (RAG):** embed de la pregunta → top-k chunks por similitud → opcional re-ranking → prompt al LLM de chat.

**Paridad conceptual con Open WebUI:** mismo pipeline; la diferencia es **qué adaptador** persiste el vector (**A/B/C** por Knowledge).

---

## 5. Propuesta alineada con tu visión (SofIA Light)

### 5.1 Entidad “Conocimiento” (Knowledge)

Cada **conocimiento** podría incluir:


| Campo conceptual                | Descripción                                                                                                                                     |
| ------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------- |
| `id`, `name`, `description`     | Identificación y UI.                                                                                                                            |
| `embedding_llm_id`              | FK a `llms` donde `type = embeddings` (o convención similar). **Un conocimiento → un modelo de embed** para consistencia del espacio vectorial. |
| `external_api_base` / `webhook` | URL base o endpoint para **API externa**: pregunta enriquecida, autorización, o delegación (según diseño).                                      |
| `external_api_auth`             | API key / ninguno — **preferencia: secreto cifrado en BD**, configurable solo desde UI (no por ENV por conocimiento).                           |
| `vector_backend` + conexión     | Una de: **chroma_local** (default), **chroma_remote** (base URL + auth), **pgvector_external** (DSN + opciones de esquema).                     |
| Estado                          | `draft` / `ready` / `error` según indexación.                                                                                                   |


**Regla importante:** no mezclar en el mismo índice vectores de **dos modelos de embedding distintos** sin re-indexar. Hacer reindexación automatica cuando se edita el modelo de embed de un indice. 

### 5.2 API externa por conocimiento

Patrones posibles:

1. **Enriquecimiento:** antes del RAG, llamar a tu API con `query + knowledge_id`; la API devuelve contexto extra que se concatena al prompt.
2. **Delegación:** la UI o el backend envían solo a la API externa (menos RAG local); útil si el conocimiento vive fuera.
3. **Híbrido:** RAG local + snippet de API externa.

Contrato sugerido (ejemplo): `POST {base}/query` body `{ "question": "...", "knowledge_id": "..." }` → `{ "context": "...", "citations": [] }`.

### 5.3 Página UI “Knowledge”

- Listado de conocimientos, crear/editar, asignar **LLM embed**, **backend vectorial (A/B/C)** y credenciales, configurar **API externa**.
- Dentro de cada conocimiento: **documentos**, estado de indexación, prueba de pregunta (“Ask”).
- Permisos: coherente con usuarios admin de SofIA Light.

### 5.4 Relación con LLMs existentes

En SofIA Light ya existe CRUD de **LLMs**; habría que:

- Marcar o filtrar por **tipo** `embeddings` para el selector de “modelo de embed del conocimiento”.
- Reutilizar la misma infraestructura de claves / `base_url` que para otros proveedores.

### 5.5 Chat en admin (fase 1, simplificado) — ¿cómo consulta las bases?

**Objetivo UX:** entrada en el **menú superior** del admin: chat con selector de **modelo de chat** (LLM ya dado de alta) y, cuando exista, selector de **agente**; además, selector multivalor de **Knowledge** activos para la conversación (equivalente simplificado al `#nombre` de Open WebUI).

**Propuesta validada — RAG orquestado en el backend (no exclusivamente por agente en v1):**


| Pregunta                                              | Respuesta                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| ----------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| ¿El LLM de chat “ve” el vector DB solo?               | **No.** El modelo de chat no accede al almacén vectorial por sí mismo.                                                                                                                                                                                                                                                                                                                                                                                               |
| ¿Se consulta la base “directamente” desde el cliente? | **No.** El cliente envía mensaje + ids de Knowledge (+ id de LLM). El **servidor** ejecuta retrieval.                                                                                                                                                                                                                                                                                                                                                                |
| ¿Hace falta un agente para leer Knowledge?            | **No en la primera entrega.** Un **servicio de RAG** en el backend es más simple, determinista y testeable: embed de la pregunta con el `**embedding_llm_id` de cada Knowledge** (o regla explícita si varias bases con distinto embed), búsqueda en el **adaptador** de ese Knowledge (**A/B/C**), fusión de resultados si hay varias bases, **rerank opcional**, inyección de contexto + instrucciones de cita, y **una** llamada al **LLM de chat** seleccionado. |
| ¿Dónde encaja el “agente”?                            | **Evolución:** cuando SofIA Light exponga agentes con herramientas, se puede añadir una tool `search_knowledge` que **reutilice el mismo servicio de RAG** (una sola implementación). El chat podrá elegir “modo pipeline” vs “modo agente”; la fase 1 se centra en **pipeline**.                                                                                                                                                                                    |


**Flujo resumido (fase 1):** `UI → POST /admin/chat (o ruta equivalente) → [embed + vector query por Knowledge] → [opcional rerank] → construir mensajes → LLM chat → respuesta`.

### 5.6 Integración con Import / Export (replicación)

SofIA Light ya define una feature de **snapshot JSON** desde **Settings** (selección de recursos vía OpenAPI, export/import vía CRUD); véase `features/import-export-json-snapshot-selection-swagger.md`. **Knowledge** debe formar parte de ese mismo producto, no como un flujo aislado.

**Qué debe cubrir la integración:**


| Capa                  | Export                                                                                                                                                                                                                                                         | Import                                                                                               |
| --------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------- |
| **Metadatos**         | Definición de cada Knowledge (nombre, descripción, `embedding_llm_id` o resolución por nombre, parámetros de chunking/rerank, `vector_backend`, URLs/DSN **sin secretos en claro** o con el mismo criterio de cifrado/portabilidad que el resto del snapshot). | Crear o actualizar Knowledge; mapear referencias a LLMs importados o existentes (p. ej. por `name`). |
| **Secretos**          | Misma política que `llms.api_key` en el snapshot actual: incluir solo si el operador elige exportar credenciales; advertir riesgo.                                                                                                                             | Restaurar credenciales cifradas en destino.                                                          |
| **Documentos**        | Lista + contenido o **referencia a blob** (p. ej. fichero en almacenamiento de SofIA Light si existe objeto por documento). Sin binarios, el import debe poder **volver a subir** o embeber `base64` según tamaño máximo acordado.                             | Recrear filas de documentos y disparar **ingest** o restaurar estado `ready`.                        |
| **Vectores / índice** | Ver modos abajo.                                                                                                                                                                                                                                               | Alinear con el modo elegido en export.                                                               |


**Modos de replicación de vectores (decisión de producto a exponer en UI del export):**

1. `**reindex`** (recomendado por defecto para portabilidad): el snapshot lleva **metadatos + documentos (o hashes + contenido)**; en destino se ejecuta el **pipeline de ingest completo** (mismo `embedding_llm` o equivalente). *Ventaja:* coherencia con el modelo de embed en destino; *coste:* tiempo y llamadas al proveedor de embeddings.
2. `**embeddings_bundle`:** incluir en el snapshot (o anexo) **chunks de texto + vectores + ids** para **upsert** directo en el adaptador del Knowledge de destino. *Ventaja:* restauración rápida y determinista del índice; *riesgos:* tamaño del JSON, **misma dimensión y modelo** de embedding, y que el backend destino sea compatible (**A/B/C**).
3. `**vector_store_dump` (operaciones avanzadas):** réplica **específica del motor** entre entornos homogéneos:
  - **Chroma local:** carpeta de persistencia o backup del servidor Chroma.
  - **pgvector:** `pg_dump` / restore lógico de las tablas de vectores.
  - **Servicios gestionados del mercado** (Pinecone, Qdrant Cloud, Weaviate Cloud, etc.): no hay un estándar único; suele usarse la **herramienta de backup/snapshot/export** del proveedor, o bien limitarse a los modos **1 y 2** (reindex / bundle vía la aplicación). Añadir “dump” por proveedor **solo** cuando exista adaptador de ese backend en el producto y un flujo operativo claro.

**Orden de import sugerido:** dependencias primero (`llms` tipo embeddings ya presentes en snapshot), luego **Knowledge**, luego **documentos** y jobs de indexación, por último verificación de estado `ready`.

**Extensibilidad:** los nuevos endpoints CRUD/list de Knowledge y documentos deben seguir el patrón **GET list + POST create** (y variantes necesarias) para que el descubrimiento OpenAPI los incorpore automáticamente; las operaciones que no encajen en CRUD puro (p. ej. bundle de vectores, `reindex` masivo) pueden exponerse como **recursos adicionales** en el mismo área de Settings o como acciones dedicadas documentadas en OpenAPI.

---

## 6. Consideraciones de despliegue


| Tema                      | Nota                                                                                                                                                                                             |
| ------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| **Multi-worker / Docker** | SQLite tiene límites de concurrencia de escritura; Chroma embebido tampoco es ideal multi-proceso. Para escalar: Postgres + pgvector o vector DB externo, o un solo worker + cola de indexación. |
| **Seguridad**             | PDFs pueden tener contenido sensible; ACL por conocimiento; no loguear chunks en claro en producción.                                                                                            |
| **Coste**                 | Embeddings de muchos documentos implica llamadas al proveedor; opción modelos locales para reducir coste.                                                                                        |
| **Calidad RAG**           | Chunking, umbral de similitud, re-ranking (como hace Open WebUI con opciones avanzadas) marcan la diferencia.                                                                                    |


---

## 7. Mapa “Open WebUI vs propuesta SofIA Light”


| Aspecto                | Open WebUI (referencia)                   | SofIA Light (validado)                                                                                                     |
| ---------------------- | ----------------------------------------- | -------------------------------------------------------------------------------------------------------------------------- |
| Metadatos app          | SQLite / Postgres                         | SQLite actual del proyecto (+ migraciones)                                                                                 |
| Vectores               | Chroma por defecto; otros via `VECTOR_DB` | **Chroma local por defecto**; **por Knowledge**: Chroma remoto o **pgvector** externo (UI). **Sin sqlite-vec en alcance.** |
| Knowledge              | Workspace → Knowledge, # en chat          | Página **Knowledge** + entidad por conocimiento                                                                            |
| Embeddings             | Config global / modelos varios            | **Por conocimiento** → `embedding_llm_id`                                                                                  |
| API                    | REST para ficheros y knowledge            | REST propio + **API externa por conocimiento**                                                                             |
| Chat                   | RAG integrado al producto                 | **Chat admin** (menú superior): selector LLM (+ agente futuro) + Knowledge; **RAG en servidor** (fase 1)                   |
| Clonar / mover entorno | Depende del despliegue                    | **Import/export JSON** (+ modos opcionales de vectores) para Knowledge, documentos e índices; ver §5.6                     |


---

## 8. Próximos pasos (implementación)

1. **Abstracción `VectorStoreAdapter`:** implementaciones **chroma_local**, **chroma_remote**, **pgvector_external**; naming de colección/tabla por `knowledge_id`.
2. **Esquema BD app:** `knowledges` (incl. `vector_backend`, credenciales cifradas, `embedding_llm_id`, flags rerank), `knowledge_documents`, jobs de ingest, metadatos de chunks si hace falta fuera del motor vectorial.
3. **Pipeline ingest:** extracción, chunking, embed, upsert al adaptador del Knowledge; estados `draft` / `ready` / `error`.
4. **Servicio RAG:** consulta unificada usada por “Ask” en Knowledge y por **chat admin**; política cuando el usuario selecciona **varias** bases (embeddings compatibles o rechazo explícito).
5. **Contrato API externa** por conocimiento (OpenAPI mínimo) y timeouts.
6. **UI:** pantalla Knowledge (backends A/B/C) + **chat simplificado** en cabecera con selectores LLM y Knowledge.
7. **Import/export:** extender el snapshot de **Settings** con recursos **Knowledge** y **documentos** (y acciones `reindex` / bundle de embeddings según §5.6); tests de ida y vuelta entre dos bases limpias.
8. **Prototipo de aceptación:** Knowledge en **A** + PDF corto + pregunta en chat admin con citas; segundo Knowledge en **B** o **C** con la misma API de producto; **export → import** y comprobar RAG equivalente (modo `reindex` mínimo).
9. **Fase 2 (opcional):** herramienta de agente `search_knowledge` que llame al mismo servicio RAG; modos avanzados tipo Open WebUI (full document vs chunks); dumps de vector store para réplica infra homogénea; **nuevos `VectorStoreAdapter`** según demanda (inventario en §3.3: Qdrant, Pinecone, Weaviate, Milvus, OpenSearch, etc.).

---

## 9. Referencias

- Open WebUI – **Knowledge:** [https://docs.openwebui.com/features/ai-knowledge/knowledge/](https://docs.openwebui.com/features/ai-knowledge/knowledge/)
- GitHub Discussion – **RAG / embeddings / SQLite vs Chroma:** [https://github.com/open-webui/open-webui/discussions/8991](https://github.com/open-webui/open-webui/discussions/8991)
- Open WebUI – **Scaling / vector DB** (documentación avanzada): [https://docs.openwebui.com/getting-started/advanced-topics/scaling/](https://docs.openwebui.com/getting-started/advanced-topics/scaling/)

---

*Documento generado para el proyecto SofIA Light; revisar periódicamente si cambian versiones de Open WebUI o de los clientes Chroma/pgvector usados en implementación.*