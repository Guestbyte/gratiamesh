# Tools, Skills y Knowledge Bases — vocabulario y mapeo en GratiaMesh

Referencia interna de producto y arquitectura (no material de marketing). Resume el marco de tres piezas que suelen usarse al diseñar agentes y cómo encaja — o no — con lo que GratiaMesh implementa hoy.

Documentación extendida de skills/tools puede mantenerse en copia local gitignored (`docs/private/`, solo mantenedores).

---

## 1. Definiciones de referencia

| Elemento | Uso recomendado |
|----------|-----------------|
| **Tools** | Consultar sistemas, ejecutar acciones, obtener datos en tiempo real. |
| **Skills** | Reglas, procedimientos, experiencia de dominio. |
| **Knowledge Bases** | Documentación, políticas, especificaciones y material de referencia. |

Intención del modelo mental:

- **Tools** = efectos y lecturas **en vivo** (APIs, MCP, SQL en el momento, acciones con side effects).
- **Skills** = **cómo** debe comportarse el agente (políticas, pasos, tono, criterios), no un PDF estático.
- **Knowledge Bases** = corpus **indexado** que se recupera por similitud o búsqueda, sin asumir que el modelo ya lo “sabe”.

---

## 2. Mapeo en GratiaMesh (implementación actual)

### 2.1 Tools — alineado, con matices

| Concepto de referencia | En GratiaMesh | Notas |
|------------------------|---------------|--------|
| Acciones y consultas en tiempo real | `tools` con `tool_type` **`mcp`** y **`platform`** | En el run del agente solo se montan estos dos tipos (`internal/agentrun/tools.go`). `mcp` llama sandboxes/servidores externos; `platform` ejecuta acciones `gm_*` in-process sobre la misma API/DB. |
| Búsqueda documental en el turno | Tool implícita **`search_knowledge`** | No es una fila del catálogo: se añade si el agente tiene colecciones RAG y hay retriever. Ver [`FLOWS.md`](FLOWS.md) §Tools. |
| Grafo sobre knowledge `graph` | Tools de grafo (`GraphTools`) | Lectura/escritura acotada según política del grafo. |
| Catálogo de datos gobernado | Tools de **`data_products`** / **`glossary`** | Si el agente tiene `data_product_ids` o `glossary_ids`, se inyectan tools de catálogo (definiciones, productos lógicos). Mezcla KB ligera + metadatos de dominio. |
| Memoria compartida entre sesiones | Tools runtime **`memory_*`** (sidecar ai-memory) | Páginas y mensajes de equipo; **no** es RAG de documentos. Ver [`MEMORY_HAPPY_PATH.md`](MEMORY_HAPPY_PATH.md). |
| Delegación a otro agente | Tool **`call_agent_*`** (supervisor) | El hijo corre con su propio prompt, RAG y tools. |

**Tipos en catálogo que no son tools de agente hoy**

En `gratia.tools` existen también `api`, `sql` y `rag` (migración `00050_tool_type_platform.sql`). Se pueden registrar, exportar e invocar por **HTTP** (`POST` tool invoke / webhooks `tool_invoke`), pero **no** entran en el grafo eino del chat (`default` en `BuildToolset` → `continue`).

| Tipo | Estado en run de agente |
|------|-------------------------|
| `api`, `sql`, `rag` | Catálogo + invoke HTTP; **no** tool-calling en el grafo leaf. |
| Data agent | Flujo aparte: `POST /api/v1/data-agents/{id}/ask` (SQL generado y validado), no sustituye a `tool_type=sql` en el agente. |

**Conclusión Tools:** GratiaMesh coincide con la definición para **MCP**, **platform** y **RAG bajo demanda** (`search_knowledge`). Amplía el concepto con **memoria de equipo**, **grafo**, **catálogo** y **sub-agentes**. Los tipos `api`/`sql`/`rag` del catálogo son **legado / integración HTTP**, no el camino principal del agente conversacional.

---

### 2.2 Skills — no hay entidad “Skill”; se reparte en varias capas

No existe tabla ni recurso de consola llamado **Skill**. Lo más cercano a “reglas y procedimientos” está repartido así:

| Rol tipo “Skill” | Dónde vive en GratiaMesh |
|------------------|---------------------------|
| Instrucciones de comportamiento | `agents.system_prompt` (+ borrador / versiones en `agent_versions`) |
| Orquestación (supervisor, cadena, pasos) | `agents.agent_type`, `orchestration_config` |
| Política de contexto y tools en el prompt | `context_policy` (poda, tool retrieval, ventana) |
| Guardrails y HITL | `guardrails`, `tool_hitl`, cuotas, PII |
| Reglas de citación RAG | `require_rag_citation`, `rag_mode` |
| “Procedimiento” de plataforma admin | Prompt del **`gratia-assistant`** + descubrimiento de tools `gm_*` ([`PLATFORM_ASSISTANT.md`](PLATFORM_ASSISTANT.md)); **sin** knowledge adjunto a propósito |
| Reglas de calidad / eval | Suites de eval, judges, `eval_prompt_accept_history` |
| Términos y definiciones de negocio | **`glossary`** (y tools de catálogo asociadas) — más KB de dominio que skill procedural |
| Skills del IDE (Cursor, `.cursor/skills`, etc.) | Solo desarrollo del repo; **no** son runtime de GratiaMesh |

**Conclusión Skills:** El producto **implementa** comportamiento gobernado, pero **no** modela “Skills” como paquetes reutilizables independientes del agente (no hay CRUD Skill ni binding agent↔skill). Hoy eso es **prompt + políticas + guardrails + eval**, opcionalmente **glosario** para vocabulario.

**Hueco de producto (si se quisiera paridad con el marco de tres piezas):** recurso first-class *Skill* (texto/procedimiento versionado, asignable a N agentes, sin side effects), distinto de `system_prompt` monolítico y distinto de knowledge indexado.

---

### 2.3 Knowledge Bases — alineado; conviene no mezclar con “memoria”

| Concepto de referencia | En GratiaMesh |
|------------------------|---------------|
| Documentación y políticas indexadas | Colecciones **`knowledge`** + `knowledge_documents` + chunks + vectores (y opcional grafo). Ingest: Tika, sync S3/Drive/Git/web/RSS/M365, reindex. Ver [`KNOWLEDGE_SOURCES_PLAN.md`](KNOWLEDGE_SOURCES_PLAN.md), [`FLOWS.md`](FLOWS.md) §Knowledge. |
| Material de referencia por usuario | Documentos personales / ACL en retriever (junto al knowledge del agente en el run). |
| Datasource vs colección | **Datasource** = credenciales y probe; **Knowledge** = colección RAG con `source_type`. |

**No es Knowledge Base en el sentido del cuadro**

| Recurso | Qué es en realidad |
|---------|-------------------|
| **ai-memory** (memorias compartidas) | Estado operativo y páginas de equipo entre sesiones → va con **Tools** (`memory_*`), no con RAG. |
| **Historial de chat** (`chat_messages`, memoria de sesión) | Contexto episódico del hilo; no sustituye KB ni Skill. |
| **`extracted_text` en Postgres** | Réplica de trabajo para búsqueda; el original suele estar en SeaweedFS (`knowledge/`). |

**Conclusión Knowledge:** La implementación RAG encaja con **Knowledge Bases**. El error habitual es tratar **memoria de agente** o el **system prompt** como si fueran KB.

---

## 3. Vista rápida: un turno de agente leaf

Orden conceptual (simplificado; ver código en `internal/agentrun` y [`FLOWS.md`](FLOWS.md) §Agentes):

1. Guardrails, cuota, PII.
2. **Skill-like:** `system_prompt` + políticas de contexto.
3. **Knowledge-like:** pre-inyección RAG opcional + tool `search_knowledge` si hay colecciones.
4. **Tools:** `mcp`, `platform`, grafo, catálogo, memoria ai-memory, sub-agentes (supervisor).
5. Persistencia del hilo en **memoria de sesión** (Postgres).

---

## 4. Guía práctica para diseñar en consola

| Necesidad del negocio | Dónde configurarlo en GratiaMesh |
|-----------------------|----------------------------------|
| “Que consulte Salesforce / Jira / un MCP propio” | Tool **`mcp`** + sandbox si aplica; asignar al agente. |
| “Que administre la instancia” | Agente con tools **`platform`** (`gm_*`), modelo `agent:gratia-assistant`. |
| “Que cite manuales, PDFs, políticas” | Colecciones **Knowledge** + `knowledge_ids` en el agente; revisar `rag_mode` y citas. |
| “Que siga el procedimiento de soporte / compliance” | **`system_prompt`** (+ versionado); eval suites para regresión; glosario si hace falta vocabulario fijo. |
| “Que recuerde decisiones del proyecto entre chats” | **Memorias** ai-memory + binding read/write en agentes (no subir eso como PDF a Knowledge). |
| “Que pregunte en lenguaje natural a un warehouse” | **Data agent** sobre datasource SQL (flujo dedicado), no confundir con tool `sql` del catálogo. |

---

## 5. Referencias en el repo

| Tema | Documento / código |
|------|---------------------|
| Flujos | [`FLOWS.md`](FLOWS.md) |
| Assistant y `gm_*` | [`PLATFORM_ASSISTANT.md`](PLATFORM_ASSISTANT.md) |
| Fuentes RAG | [`KNOWLEDGE_SOURCES_PLAN.md`](KNOWLEDGE_SOURCES_PLAN.md) |
| Memoria compartida | [`MEMORY_HAPPY_PATH.md`](MEMORY_HAPPY_PATH.md), [`MEMORY_ADMIN.md`](MEMORY_ADMIN.md) |
| Montaje de tools en runtime | `gratia-backend/internal/agentrun/tools.go` |
| Tipos `tool_type` | `gratia-backend/migrations/00050_tool_type_platform.sql` |
