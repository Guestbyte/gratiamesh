# Backlog legacy (Python v1 — deprecado)

> **Desarrollo activo:** [`v2/`](v2/). Etiquetar trabajo nuevo como `core` (OSS) o `enterprise` según [`v2/docs/OPEN_SOURCE_STRATEGY.md`](v2/docs/OPEN_SOURCE_STRATEGY.md).

---

# SofIA Light - TODO (paridad funcional con SofIA) — archivo historico

Este TODO sirve como "backlog" para reproducir en `gratiamesh` las funcionalidades del sistema Sofia completo (`backend` + `proxy` + `hooks` + `admin` + UI), manteniendo la idea de *una sola imagen Docker* con SQLite como persistencia.

**No usar para roadmap publico.** La linea Python en la raiz esta deprecada; ver [`legacy/README.md`](legacy/README.md).

## 2. Seguridad y control (equivalente al `proxy`)

> El `proxy` actual centraliza auth (Keycloak), permisos por modelo y enrutado a LiteLLM/backend/hooks. En `gratiamesh` hay que emularlo o integrarlo.

- Implementar validación de credenciales (API key -> Keycloak JWT) para las rutas de IA (chat, embeddings, speech, transcriptions, moderations, etc.).
- Implementar `model_access` (permisos por modelo) para devolver `403/404` cuando aplique.
- Soportar mapeo/normalización de roles y permisos (claims -> roles) para que `admin` tenga equivalente en `gratiamesh`.
- Hacer compatible el estilo OpenAI (`/v1/...`) en el backend de `gratiamesh` (aunque sea un único servidor).
- Soportar streaming (SSE o chunked) en el endpoint principal de chat para igualar el comportamiento del proxy.
- Añadir rate limiting y límites por usuario/modelo (más allá del rate limit genérico actual), siguiendo el enfoque del proxy.
- 2.1 Login/Auth con cookies (admin-only) + CRUD de usuarios
  - Documento feature: `gratiamesh/features/auth-login-cookies-admin-user-management.md`
  - UI con menú superior (Home, Subscriptions, LLMs, Settings); gestión de usuarios en Settings (primer acordeón). `/admin/users` → redirect a `/settings?panel=users`.
  - CRUD simplificado de usuarios con `enabled` e indicador `isAdmin` (campos: `username`, `nombre completo`, `isAdmin`).
  - Control de password: guardar en DB cifrada/hasheada (no en claro).
  - Página de login simple en UI con `user`/`password`.
  - Inicio pública; las demás rutas requieren que el usuario sea admin.
  - Seed por defecto para pruebas:
    - `admin/admin` (isAdmin=true)
    - `user/user` (isAdmin=false)

## 3. Gestión de LLMs (y configuración para IA)

- **Paridad inferencia `/raw` + chat completions (OpenAI MVP):** ✅ F1 implementado — ver `gratiamesh/features/llm-raw-chat-completions-parity-openai.md` (`POST /raw/v1/chat/completions`, `model` = `llms.name`, SDK `openai` + orquestación mínima **LangGraph**). Auth: `SOFIA_LIGHT_RAW_API_KEY` (Bearer) o cookie admin.
- Completar el modelo de "LLM config" para soportar proveedores, modelo, parámetros y flags necesarios para chat/embeddings/speech/etc. (equivalente a lo que usa el proxy).
- CRUD completo de LLMs con validación (campos requeridos por proveedor, defaulting de parámetros).
- Implementar gestión/activación "por usuario/rol" si SofIA lo soporta (permisos que antes resuelve el proxy).
- Integrar `moderations` (endpoint + wiring al proveedor subyacente).

## 4. Chat & Router (equivalente al enrutado del stack)

- Implementar el "router" de SofIA (selección de camino/indicador) dentro del servidor de `gratiamesh`.
- Implementar endpoints/CRUD de "routers" (config de enrutado) si SofIA lo gestiona vía `admin`.
- Implementar ejecución del flujo de chat (LLM + herramientas + knowledge tool) para reproducir `chat/completions`.
- Implementar "tools" y "supertools" (incluyendo el contrato por nombre + parámetros extra) y su resolución contra knowledge/indexes.
- Implementar "agents/camino" si SofIA lo utiliza (autogen/teams/otros) según lo soportado por el router actual.

## 5. Agents

- Definir esquema en SQLite para agents (config, prompts, herramientas asignadas, estado/metadata). ✅ Tabla `agents`, tipos alineados con CopilotPath.
- CRUD de agents + validación. ✅ `/api/v1/agents`, avatar, 409 si LLM en uso por agente.
- Wiring para que los agents se ejecuten desde el flujo de chat (endpoint compatible con SofIA). ✅ `model: agent:{indicator}` o `agent` en JSON; `GET /raw/v1/models` incluye agentes; `external_agent` → 501 en Light.
- (Si aplica) persistencia de sesiones/historial de conversación (SQLite) o estrategia equivalente. Pendiente (fuera de este incremento).

## 6. Indexes (vector store) y búsqueda semántica

- Definir esquema en SQLite para indexes (nombre, tipo, proveedor/vector store, parámetros).
- Implementar creación/actualización/borrado de indexes (endpoints de gestión).
- Implementar búsqueda semántica contra indexes desde tools/knowledge (con thresholds).
- Implementar estrategia de embeddings (qué modelo usar por defecto y por index, focus embeddings, etc.).

## 9. Hooks y Orchestrator (equivalente a `hooks`)

- Definir esquema en SQLite para hooks (tipos, triggers cron, payload, target/orquestador).
- Implementar endpoints de gestión de hooks.
- Implementar orquestación "orchestrator-command" para ejecutar comandos vía hooks (paso previo a cron real).
- Implementar scheduler interno (si SofIA lo requiere): cron/planificación de ejecución dentro del contenedor.
- Implementar ejecución idempotente/segura y almacenamiento de ejecuciones (logging + estado).

## 10. Multimodal (si SofIA lo soporta en el stack)

- Implementar endpoints de transcripción (STT) equivalentes a `/transcriptions`.
- Implementar endpoints de speech/TTS equivalentes a `/speech`.
- Implementar endpoints de visión (análisis de imagen, y generación si aplica).
- Implementar wiring de inputs (base64/url/archivos) y normalización de outputs.

## Datasources y Data Retrievers (paridad SofIA)

- [x] **Phase 1:** DB model `dataretrievers` creado (`backend/models/data_retriever.py`)
- [x] **Phase 2:** Pydantic schemas (`backend/schemas/data_retriever.py`)
- [x] **Phase 3:** CRUD service (`backend/services/data_retriever_crud.py`)
- [x] **Phase 4:** Connector + Sync pipeline (`backend/services/data_retriever_sync.py`)
- [x] **Phase 5:** API routes (`backend/api/data_retriever_routes.py`)
- [x] **Phase 6:** Scheduled sync integration (`backend/services/data_retriever_task.py` + `backend/main.py` lifespan)
- [x] **Phase 7:** Auditoría (`backend/services/datasources_crud.py` + `data_retriever_crud.py` emiten `append_audit_event`)
- [x] **Phase 8:** Frontend UI DataRetrievers (`frontend/src/pages/data-retrievers.astro`, link in `AppTopNav.astro`, panel in `knowledge.astro`)
- [x] **Phase 9:** UX Datasources per-type forms (`frontend/src/pages/datasources.astro`)
- [x] **Phase 10:** Secret masking (`backend/schemas/datasource.py` hides sensitive keys in responses)
- [x] **Phase 11:** Tests (`backend/tests/test_api_data_retrievers.py`, `frontend/e2e/dataretrievers.spec.ts`)
- [x] **Phase 12:** Import/Export (`backend/services/data_retriever_import_sofia.py` + `POST /api/v1/data-retrievers/import-sofia`)

## IDEAS PARA FUTURAS ITERACIONES:

- extración de los data products de los knowledges y mostrarlos en la UI, registralos en la BD, y se gestionan como un activo transversal a los knowledges. se podrá crear/extraer un data product desde la UI de knowledges, aplicar reglas de ENS (esquema nacional de seguridad) como obfuscar, aplicar reglas de proteccion de datos, etc. y se podrá publicar  un data product como un knowledges, y vincularlo a agentes y llms.
- OWL (Ontology Web Language) para la gestion de los knowledges y data products.
- https://agentskills.io/client-implementation/adding-skills-support https://skills.sh/official
- integracion con litellm
- integracion con qdrant
- integracion con redis
- integracion con keycloak
- integracion con sqlite external
- listado de llms publicos, buscar por fuente publica, por povider
- marketplace de agentes recomendados,
  https://github.com/msitarzewski/agency-agents
- planear guardrail para llms, agentes, knowldge, badasoruce
- planear control de tokens y costes por llms,agentes, usuarios, apit9kens,
- planer c9ntrol de limits de coste
- adding schedules, Schedule future tasks and let llm Agent handle your tasks on time.
- https://llmstxt.org/
- https://github.com/authlib/authlib
- en astro, investigar si es mejor usar un framework de UI o seguir usando js puro. veo el codigo js de las paginas sucias y con poco mantenimiento y desacoplamiento. 
- aplicar nueva estructura de menus segun plan. 
- investigar el uso de asyncpg para la conexion a la base de datos pg. 
- 
