# Dify vs GratiaMesh — Análisis comparativo

> Comparativa estratégica entre **Dify** (OSS + planes de pago) y **GratiaMesh** (incluyendo roadmap planeado). Sin recomendación de compra ni juicio de valor: solo hechos, tablas y trade-offs.
> Fecha del análisis: 2026-06-29. Datos Dify recopilados de `dify.ai`, `github.com/langgenius/dify`, `docs.dify.ai` y GitHub Discussions.

---

## 1. Resumen ejecutivo

Dify y GratiaMesh **no son el mismo producto**, aunque se solapan en superficie. La diferencia clave es **público objetivo** y **modelo de entrega**:

- **Dify** es una **plataforma visual no-code/low-code** para que perfiles no-desarrolladores (PMs, citizen developers, equipos de operaciones) construyan aplicaciones LLM mediante drag-and-drop. Su valor principal es **velocidad de prototipado** y **productización inmediata** (publica como WebApp + API + MCP).
- **GratiaMesh** es un **monolito Go OSS + UI estática embebida** pensado para que **integradores y equipos de IA** construyan **backends de IA persistentes y gobernables** dentro de su propia infraestructura, con un modelo de datos y un pipeline opinados (Tika → chunk → embed → pgvector → agente con tools y grafo).

Dicho de otra forma: **Dify es el "Wordpress de los LLM apps"** (configurar visualmente y desplegar). **GratiaMesh es el "Rails / Django de los LLM backends"** (programáticamente extensible, opinionated, controlable).

---

## 2. Stack técnico lado a lado

| Capa | Dify | GratiaMesh |
|---|---|---|
| **Lenguaje backend** | Python 3.12 (Flask + Celery) | Go 1.25 (Chi + sqlc) |
| **Frontend** | Next.js 14 (App Router) | Astro 5 + Tailwind v4 (vanilla JS, sin React en cliente) |
| **Vector store** | Weaviate (default), Qdrant, Milvus, PGVector, OceanBase, Cassandra | PostgreSQL 17 + pgvector + pg_trgm + RRF |
| **DB primaria** | PostgreSQL 15 (Alpine) | PostgreSQL 17 (custom) |
| **Cache / cola** | Redis 6 | PostgreSQL `background_jobs` (sin Redis) |
| **Object storage** | Compatible S3 configurable | SeaweedFS (S3-compatible local) |
| **Extracción texto** | Unstructured + Tika + extracción interna | Apache Tika 2.x |
| **Orquestación agente** | LangChain-style, Function Calling / ReAct / Agentic RAG | Cloudwego Eino (DAG + ReAct + streaming) |
| **LLM gateway** | Propio (LangGenius) | Bifrost OSS (`maximhq/bifrost`) |
| **Sandbox código** | `dify-sandbox` propio (aislamiento Python/JS para ejecuciones inseguras) | Ninguno hoy (no soportamos user-uploaded code) |
| **SSRF protection** | `ubuntu/squid` proxy dedicado | No necesario (no expongo URLs arbitrarias a fetch) |
| **Single binary** | ❌ 13 contenedores Docker | ✅ 1 binario Go (16 MB) + UI estática embebida vía `go:embed` |
| **Hot reload / Dev** | Docker Compose | Docker Compose + Air (Go) |
| **Distribución** | Docker images (api, worker, web, plugin_daemon, sandbox) + Helm charts | Binario estático + distroless image (multi-stage) |
| **Imagen runtime** | Múltiples: langgenius/dify-api, langgenius/dify-web, plugin-daemon, sandbox, nginx, ssrf-proxy | `gcr.io/distroless/static-debian12:nonroot` (~25 MB target) |
| **Requisitos mínimos** | 2 vCPU + 4 GiB RAM | 1 vCPU + 2 GiB RAM (target), prod 4-8 GiB |
| **Count de contenedores** | 13 (5 core + 6 dependent + 2 complementarios) | 4 (gratia, postgres, tika, seaweedfs) + opcional bifrost |

### Implicación arquitectónica fundamental

Dify sigue la **arquitectura de microservicios** típica Python/Celery: api + worker + worker_beat + plugin_daemon + sandbox + ssrf_proxy + nginx, con Redis como broker. Esto le da flexibilidad y aislamiento, pero **sube mucho la superficie operativa** (más contenedores, más SPOFs, más CVE que seguir).

GratiaMesh sigue el **dogma monolítico** con un único binario Go static-build + embebido UI. Esto reduce la superficie operativa a costa de **menos flexibilidad para escenarios multi-tenant extremos** (el multi-tenant es por PostgreSQL row-level security, no por procesos separados).

---

## 3. Funcionalidades lado a lado

### 3.1 Build / Authoring

| Feature | Dify | GratiaMesh (actual) | GratiaMesh (roadmap) |
|---|---|---|---|
| Editor visual de workflows (drag-and-drop) | ✅ Canvas completo (Chatflow / Workflow / Agent) | ❌ (no hay editor visual) | ❌ (decisión consciente: API-first, no vendor lock-in) |
| Tipos de nodos | LLM, Knowledge Retrieval, HTTP Request, Code (Python/JS), Conditional, Iteration, Agent, Tool, Templating Transform, End | Agentes declarados en DB + tools via código Go | Igual |
| Prompt IDE con compare | ✅ Incluido | ❌ (prompts en texto plano en DB) | ⬜ Posible (Fase futura) |
| Versionado de apps | ✅ Incluido | ❌ (un agent = un registro) | ⬜ No planeado |
| Publicar como WebApp | ✅ Built-in (URL pública generada) | ✅ Astro estático embebido | ✅ |
| Publicar como API | ✅ Built-in (OpenAPI auto-generado) | ✅ OpenAPI runtime + Swagger UI | ✅ |
| Publicar como MCP server | ✅ Built-in (desde v1.6) | ❌ (no expuesto aún) | ⬜ Fase 4 graph memory expone grafo via MCP; no core |
| Marketplace de apps / templates | ✅ Dify marketplace | ❌ | ⬜ No planeado |
| Multi-tenant / Workspaces | ✅ Cloud: 1+ workspace; Self-host: single workspace (OSS) / multi-workspace (Enterprise) | ✅ Por `knowledge_id` + `user_id` (multi-tenant en PG) | ✅ |
| Role-based access control | ✅ Owner / Admin / Editor / Normal / Dataset Operator | ✅ Role `admin` (migración 00001) | ⬜ Granular por collection (Fase 4+) |

### 3.2 RAG / Knowledge

| Feature | Dify | GratiaMesh (actual) | GratiaMesh (roadmap) |
|---|---|---|---|
| Upload documentos | ✅ PDF, PPT, Word, Excel, HTML, Markdown, Notion, Confluence, Web pages, EPub | ✅ Tika (mismos formatos) | ✅ |
| Custom document extractors | ✅ Plugin SDK | ❌ (Tika fijo) | ⬜ Si surge necesidad |
| Chunking strategies | ✅ General / Parent-child / Q&A | ✅ Fixed 800/100 | ⬜ T4.x añade Recursive, Paragraph, Vector chunking |
| Embeddings providers | ✅ OpenAI, Cohere, Jina, Hugging Face, Replicate, Azure OpenAI, Voyage, Mistral, BGE-M3, etc. | ✅ Bifrost (OpenAI-compatible, todas las de arriba) | ✅ |
| Multiple embeddings por KB | ❌ (un embedding por KB) | ✅ Sí (configurable por `knowledge`) | ✅ |
| Vector store | ✅ 9 opciones (Weaviate default) | ✅ pgvector | ✅ |
| Hybrid search (vector + keyword) | ✅ (Qdrant, Elasticsearch, Weaviate con BM25) | ✅ pgvector + pg_trgm + RRF | ✅ |
| Reranker | ✅ Cohere, Jina, etc. (vía plugin) | 🟡 Cohere stub (commit `a60bcba0`), no wireado en BuildRetriever | ✅ (Fase 5) |
| Metadata filtering | ✅ v1.1+ | ❌ | ⬜ Fase 5 |
| Citation & attribution | ✅ Built-in | ❌ | ⬜ Posible |
| Parent-child retrieval | ✅ (v0.15) | ❌ | ⬜ No planeado |
| Knowledge pipeline visual | ✅ Desde v1.0 | ❌ | ❌ |
| External knowledge API (connect no migrate) | ✅ (Knowledge API external) | ❌ | ⬜ No planeado |
| Knowledge graph (entidades + relaciones) | ❌ (no automático) | 🟡 Manual via tools; **Fase 4 roadmap = auto-extracción + embeddings + viz** | ✅ (5-6 semanas roadmap) |
| Retrieval testing tool | ✅ Built-in | ❌ | ⬜ Posible |
| Storage quota | ✅ Por plan (50MB-20GB) | ⚠️ Solo el límite del filesystem SeaweedFS | ⬜ Configurable por workspace |

### 3.3 Agents

| Feature | Dify | GratiaMesh | Notas |
|---|---|---|---|
| Function Calling / ReAct | ✅ Ambos | ✅ Function Calling nativo + DAG eino | |
| Built-in tools | ✅ 50+ (Google Search, DALL-E, Stable Diffusion, WolframAlpha, Tavily, Slack, etc.) | ⚠️ ~10 (graph, search, code-graph, MCP) | Brecha grande. Dify tiene ecosistema; tú tienes menos cantidad pero más opinados |
| Custom tool SDK | ✅ Python / JS / plugin | ✅ Go (cualquier `agents.Tool` struct) | |
| MCP integration | ✅ Two-way (cliente y server) | ❌ Cliente (parcial) | ⬜ Roadmap pendiente |
| Multi-agent orchestration | ✅ Agent nodes que invocan agentes | 🟡 Multi-agent en código Go (eino DAG) | |
| Agentic RAG | ✅ Built-in (Agent Node workflows) | 🟡 Manual via tools + ReAct loop | Dify gana aquí en ergonomía |
| Iterative refinement loops | ✅ Strategy framework (Function Calling / ReAct) | ✅ Eino ReAct nativo | |
| Streaming | ✅ SSE nativo | ✅ SSE nativo (commit `8a02c273`) | Empate |
| Tool call fallback (anti-loop) | ✅ Built-in | ✅ `buildAttemptCompletionToolCall` en `chat_agent_proxy.go` | Empate |

### 3.4 Observability / LLMOps

| Feature | Dify | GratiaMesh |
|---|---|---|
| Logs de aplicación | ✅ 30 días (Sandbox) / unlimited (Pro+) | ✅ Por request, persistido en PG |
| Log retention configurable | ❌ | ✅ (admin lo define) |
| Métricas Prometheus | ❌ nativo (vía plugins comunitarios) | ✅ nativo (`internal/metrics/`) |
| Tracing (OpenTelemetry) | ❌ nativo | ✅ nativo (`internal/observability/`, opt-in con `--profile observability`) |
| Integrations Langfuse / Opik / Arize | ✅ Integraciones oficiales | ❌ (no expuesto) |
| Cost tracking per LLM | ✅ Token usage + cost | ✅ `usage_log` + `GET /api/v1/llm/{id}/usage` |
| Cost tracking per user | ✅ | ✅ `GET /api/v1/users/{id}/usage` |
| Conversation data export | ✅ | ✅ (SSE + REST) |
| Dataset / Annotation / feedback | ✅ Annotation + comments | ❌ |
| Latency per step | ✅ En el run log | ✅ `usage_log` con `latency_ms` |
| Debug mode | ✅ Step-by-step en el canvas | ⚠️ Logs estructurados + `agentrun` run_id |

### 3.5 Operations / DevOps

| Feature | Dify | GratiaMesh |
|---|---|---|
| Docker Compose dev | ✅ Oficial | ✅ Oficial (`make dev`) |
| Helm chart | ✅ Múltiples comunitarios | ⚠️ No oficial, pendiente (`docs/WORKFLOWS_SANDBOX_IMPLEMENTATION_PLAN.md`) |
| Terraform (AWS, Azure, GCP) | ✅ Mantenidos por Dify | ❌ |
| One-click deploy (Alibaba, AWS Marketplace) | ✅ | ❌ |
| Upgrade in place | ✅ (documentado) | ✅ (migraciones Goose) |
| Backup strategy | ✅ Postgres + Weaviate snapshots | ✅ `pg_dump` + SeaweedFS rsync |
| Multi-replica HA | ✅ Múltiples workers + LB | ✅ Múltiples pods + LB (HA viable desde `feat/rag-fase2-adk-streaming`) |
| Disaster recovery | ✅ Documentado en su enterprise plan | 🟡 Manual (`docs/OPERATIONS.md`) |
| Plugin SDK | ✅ 1ª clase | ❌ (extensión via Go) |

### 3.6 Auth / Security

| Feature | Dify | GratiaMesh |
|---|---|---|
| Auth local (email + password) | ✅ | ✅ Argon2id (PHC) + JWT en cookie `SameSite=Strict` |
| OAuth providers | ✅ Google / GitHub / SSO | ❌ (no en OSS) |
| SSO / SAML / OIDC | ✅ Solo Enterprise | ❌ (no en OSS) |
| RBAC granular | ✅ 5 roles | ⚠️ `admin` / `user` solamente |
| Audit log | ✅ (en plan Pro) | ✅ Login audit (commit `4a57ac98`) |
| API keys programáticas | ✅ | ✅ (CLI `gratiamesh auth regenerate-api-key`) |
| SOC2 / ISO27001 | ✅ SOC2 Type II | ❌ (OSS puro, sin certificación) |
| GDPR | ✅ Conforme | ✅ Conforme (cero telemetría, datos locales) |

---

## 4. Pricing lado a lado

### 4.1 Dify

| Tier | Modelo | Precio | Multi-tenant | Límites |
|---|---|---|---|---|
| **Cloud Sandbox** | SaaS (Dify Cloud) | Free (200 message credits one-time) | ❌ Single workspace | 1 user, 5 apps, 50 docs, 50MB KB, 30d logs, 5k API req/mes |
| **Cloud Professional** | SaaS | **$59/workspace/mes** | ❌ Single workspace | 3 users, 50 apps, 500 docs, 5GB KB, unlimited logs, sin rate limit |
| **Cloud Team** | SaaS | **$159/workspace/mes** | ❌ Single workspace | 50 users, 200 apps, 1k docs, 20GB KB, top priority |
| **Self-hosted Community** | Docker (your infra) | Free (Apache 2.0 + restricciones) | ❌ **Prohibido por licencia** sin Enterprise | Single workspace; el resto lo limita tu infra |
| **Self-hosted Premium** | AWS AMI (your VPC) | Paid (contact sales) | ❌ Single workspace | + WebApp branding + custom logo |
| **Self-hosted Enterprise** | Docker + License | Contact sales | ✅ **Multi-tenant habilitado** con license | SSO, advanced permissions, LB para model providers |
| **Education** | Cloud | Free para estudiantes/educadores | — | — |

**Restricción clave de la licencia OSS:** "you may not use the Dify source code to operate a multi-tenant environment" sin autorización escrita de Dify. Para un SaaS multi-cliente, **obligatorio comprar Enterprise**.

### 4.2 GratiaMesh

| Tier | Modelo | Precio |
|---|---|---|
| **OSS (todo el código actual)** | Apache-2.0, self-hosted (tu infra) | Free. Sin restricciones, sin tiers, sin telemetría |
| **CLI** | `gratiamesh-cli` Apache-2.0 | Free |
| **Roadmap: Plan "Cloud Hosted"** | No definido (sin producto en `OPEN_SOURCE_STRATEGY.md`) | — |

**Diferencia fundamental:** GratiaMesh **no tiene un modelo de monetización multi-tenant SaaS** todavía. La estrategia OSS (per `OPEN_SOURCE_STRATEGY.md`) es: el producto OSS es el producto; cualquier增值 se da por servicios / partners / enterprise features detrás de otra marca. No hay "Professional tier" ni "Enterprise tier" del producto OSS.

---

## 5. Público objetivo y casos de uso

### 5.1 Dify

| Segmento | Caso de uso típico | Por qué encaja |
|---|---|---|
| **Citizen developers / PMs** | Construir chatbot FAQ en una tarde sin tocar código | Drag-and-drop, RAG preconfigurado, publicar como WebApp |
| **Equipos de operaciones** | Automatizar ticket triage / soporte nivel 1 | Visual workflow + HTTP tool + Knowledge base |
| **PYMEs (< 50 personas)** | Customer support AI + internal Q&A portal | Sandbox gratis o $59/mes, deployment rápido |
| **Startups en validación** | MVP de producto AI en 1-2 semanas | Time-to-market, templates, comunidad |
| **Equipos de data science** | Experimentar con prompts y comparar LLMs | Prompt IDE, comparison view, múltiples providers |
| **Enterprise (con presupuesto)** | Despliegue en su VPC con SSO y compliance | Premium/Enterprise plan con SOC2 |

Casos confirmados públicos: Volvo Cars (AI & Data APAC), Ricoh (democratización de AI agents), Assessment Company (NLP pipelines), 19,000+ empleados en un Q&A bot corporativo.

### 5.2 GratiaMesh

| Segmento | Caso de uso típico | Por qué encaja |
|---|---|---|
| **Integradores / consultoras** (Segmento E) | Construir un backend de IA persistente para un cliente enterprise y mantenerlo años | Apache-2.0 puro, Go estático, predictable ops |
| **Equipos de platform / infra** | Plataforma AI-as-a-Service interna (multi-cliente, multi-equipo) | Multi-tenant en PG, `background_jobs`, SeaweedFS, Bifrost |
| **ONG / educación / PYME técnica** (Segmentos F + G) | Chatbot sobre knowledge local (papers, manuales, FAQs) sin enviar datos a la nube | 100% on-prem, sin telemetría, sin vendor lock-in |
| **Proyectos OSS-embebido** | Incluir GratiaMesh como dependencia / fork dentro de un producto mayor | Apache-2.0, monolito Go, deployment trivial |
| **Equipos que ya usan Bifrost** | Reutilizar el LLM gateway + añadir orchestration | Bifrost OSS, mismo modelo de despliegue |

**Lo que GratiaMesh NO intenta resolver** (honesto):
- No es una herramienta "para no-programadores". Requiere Go, Postgres, conocimiento de pgvector.
- No tiene un marketplace ni un editor visual. Es API-first, código-first.
- No es un SaaS. Cada instalación es self-hosted.

---

## 6. Análisis crítico — fortalezas y debilidades relativas

### 6.1 Donde Dify gana

1. **Time-to-prototype:** una hora desde cero hasta un chatbot RAG publicado como WebApp. GratiaMesh requiere un dev senior + 1-2 semanas para hacer un setup equivalente vía API.
2. **Ecosistema de tools y templates:** 50+ built-in tools, marketplace con apps compartidas, plantillas de community. GratiaMesh tiene ~10 tools opinados, no marketplace.
3. **Editor visual:** invaluable para workshops, demos ejecutivas, validación rápida. GratiaMesh no tiene nada equivalente.
4. **Versionado de apps y templates:** un workflow evoluciona por versiones. GratiaMesh trabaja con IDs inmutables.
5. **MCP two-way nativo:** Dify v1.6 expone apps como MCP servers. GratiaMesh no lo hace todavía (Fase 4 del roadmap de grafos lo haría solo para grafos).
6. **Observability integrations:** Langfuse, Opik, Arize Phoenix out-of-the-box. GratiaMesh tiene OTel nativo pero integrations nativas no.
7. **Multi-tenant legalizado:** Dify Enterprise permite operar como SaaS multi-workspace. GratiaMesh permite multi-tenant técnicamente, pero no tiene producto SaaS.
8. **Agnóstico al lenguaje de extensión:** plugins en Python y JS. GratiaMesh solo Go.

### 6.2 Donde GratiaMesh gana

1. **Costos de operación:** 1 binario Go + 4 contenedores vs 13 contenedores Python. Dify necesita mínimo 4 GiB RAM; GratiaMesh arranca con 2 GiB. En un K3s de 3 workers con 64 GB cada uno, GratiaMesh admite 10+ instancias; Dify admite 3-4 instancias.
2. **Costo de infraestructura en producción:** Dify sin caché: $24-180/mes (estimate de checkthat.ai). GratiaMesh: $5-10/mes (Binario + Postgres + Tika + SeaweedFS en una sola VM).
3. **Sin vendor lock-in:** Apache-2.0 puro (Dify OSS es Apache 2.0 + restricciones de multi-tenant). Cualquiera puede forkar y vender sin pedir permiso, en cualquier modelo.
4. **Single binary, sin estado distribuido complejo:** un deploy es un binario + un volume. Dify necesita coordinar 5 servicios.
5. **Stack opinionado y mínimo:** sin Redis, sin Weaviate obligatorio, sin Celery, sin broker. Solo PG. Esto baja drásticamente la superficie de CVE y la complejidad de operaciones.
6. **Gobernanza y control:** porque todo es código Go en el mismo repo, una sola persona puede auditar de punta a punta. Dify requiere leer Python + TypeScript + plugins.
7. **Multi-tenant real (en OSS):** la licencia OSS de Dify prohíbe multi-tenant sin comprar Enterprise. La de GratiaMesh (Apache-2.0) lo permite sin condiciones.
8. **Persistencia como ciudadano de primera clase:** `background_jobs` con DLQ + idempotency + audit en PG. Dify usa Celery + Redis para esto (otro servicio que mantener).
9. **Cumplimiento GDPR/soberanía de datos por construcción:** cero telemetría, cero SaaS, todos los datos locales. Dify Cloud no cumple esto out-of-the-box.
10. **Integración nativa con Bifrost:** un único LLM gateway ya en el stack; Dify tiene su propio gateway.
11. **Stack múltiple, single binary:** el binario sirve UI Astro estática embebida, API REST, SSE, y OpenAPI runtime. Dify separa web (Next.js) y api (Flask).
12. **Documentación operativa local:** `docs/OPERATIONS.md`, `docs/DEPLOY.md` redactados para on-prem. Dify tiene documentación más amplia pero más genérica.

### 6.3 Donde están parejos

- **Funcionalidad de agente (Function Calling + tools + streaming):** ambos tienen SSE, fallback anti-loop, multi-tool calls. Dify tiene +50 tools preconfigurados; GratiaMesh tiene -10 pero customizables en Go.
- **RAG básico (chunk + embed + vector + retrieve):** ambos cubren el 90%. Diferencias están en hybrid search, rerank, parent-child retrieval (Dify), vs graph memory + auto-extraction (GratiaMesh roadmap).
- **Multi-LLM providers:** ambos soportan OpenAI-compatible + Anthropic + Google + Azure. GratiaMesh vía Bifrost; Dify vía su propio gateway.
- **Soporte de formatos de documento:** ambos cubren PDF/DOCX/PPTX/XLSX/HTML/Markdown/EPUB.

---

## 7. Riesgos estratégicos identificados

### 7.1 Riesgos para GratiaMesh al comparar con Dify

1. **Time-to-value:** un cliente que necesita "un chatbot FAQ en 1 semana" no puede esperar 2 semanas para configurar GratiaMesh. Si tu segmento prioritario es citizen developers, Dify te gana siempre.
2. **Discoverability:** Dify tiene 147k stars + marketplace + comunidad Discord activa. GratiaMesh tiene una fracción minúscula de esa visibilidad. El "OSS mindshare" lo gana Dify por goleada.
3. **Ecosistema de tools:** Dify tiene 50+ tools; tú tienes ~10. Un usuario espera al menos Google Search, Tavily, Slack, Notion, GitHub out-of-the-box. Esto exige 4-6 semanas de trabajo adicional solo para ponerse al 80%.
4. **Editor visual:** sin esto, los talleres, demos ejecutivas y la retención de PMs/non-tech son mucho más difíciles.
5. **Velocidad de releases:** Dify v1.15 (jun 2026) con 11,378 commits, 1,364 contribuidores, 165 releases. GratiaMesh tiene una fracción del equipo y mucho menos throughput.

### 7.2 Riesgos para Dify que GratiaMesh mitiga

1. **Coste a escala:** Dify Pro a $59/mes × 50 clientes = $2,950/mes solo en licencias. En un SaaS con 500 clientes, $29,500/mes. GratiaMesh OSS elimina ese coste.
2. **Multi-tenant SaaS bloqueado por licencia:** para operar como SaaS con la licencia Dify, obligatorio Enterprise. GratiaMesh OSS lo permite.
3. **Vendor lock-in del data plane:** si LangGenius sube precios o cierra, los deploys de Dify en producción quedan con una decisión pendiente. GratiaMesh: si GratiaMesh desaparece mañana, el código sigue siendo tuyo bajo Apache-2.0.
4. **Stack overhead:** 13 contenedores en una VM pequeña. 5 minutos de cold start. 4 GiB mínimo. No apto para edge / on-prem restringido.
5. **Complejidad operativa:** Dify = Python + Celery + Redis + Weaviate + Postgres + plugin_daemon + sandbox. GratiaMesh = Go + Postgres.

---

## 8. Conclusiones y recomendaciones

### 8.1 Posicionamiento de mercado

- **Dify ocupa la categoría "AI App Builder"**: orientación a **construir y publicar aplicaciones** rápidamente. Su buyer es el **PM / citizen developer** o el equipo que quiere time-to-market.
- **GratiaMesh ocupa la categoría "AI Backend Platform"**: orientación a **operar y gobernar backends de IA** persistentes y a largo plazo. Su buyer es el **integrador / platform team / CTO** que necesita control, soberanía y extensibilidad.
- **Matiz crítico 2026**: **GratiaMesh SÍ atiende a enterprise** — pero en **gobierno, cumplimiento, operación optimizada y extensibilidad para desarrolladores**, no en low-code/no-code ni en time-to-market para perfiles no-técnicos. La diferencia con Dify no es "tamaño de cliente" sino **"qué necesita el cliente"**: Dify resuelve "quiero publicar una app AI en 1 semana"; GratiaMesh resuelve "necesito un backend AI persistente, gobernable, auditable, integrable con mi Keycloak, con compliance SOC2-ready, multi-tenant en mi propia infra, que pueda operar a 3 años vista sin vendor lock-in".
- **Cliente enterprise típico para GratiaMesh**: banca, gov, salud, utilities (Grupo Aguas, banca mediana, ayuntamientos grandes como Murcia) que ya tienen:
  - Keycloak / OIDC provider corporativo.
  - PostgreSQL corporativo (no SaaS).
  - Compliance officer pidiendo SOC2/ISO27001.
  - Equipo de platform que quiere extender y mantener.
  - Vocación de "build, no buy" para IA.
- **Cliente enterprise típico para Dify**: equipos de marketing, soporte, operaciones internas que necesitan prototipar y desplegar apps AI rápido, sin equipo de platform, sin compliance estricto.
- **Solapamiento real**: ambos soportan RAG + agentes + chat. En esos casos, la decisión suele caer en quién es el **integrador** (dev vs no-dev) y cuál es el **horizonte** (MVP semanas vs plataforma años).

### 8.2 Recomendaciones para GratiaMesh (estratégicas)

1. **No competir en la superficie de Dify (editor visual, marketplace web).** Es una batalla perdida en recursos y ecosistema. Tu diferenciador es la **profundidad operativa**, no la amplitud de UI.
2. **Acelerar el roadmap de Fase 4 (graph memory + extracción de entidades).** Es una **ventaja diferencial real** que Dify no tiene. Ningún Dify alternative (Flowise, Langflow, n8n) tiene grafo automático + búsqueda semántica por entidades + visualización por knowledge.
3. **Documentar y publicar la "diferencia operativa"**: 1 binario, 4 contenedores, 16 MB, $5-10/mes en infra, sin vendor lock-in. Es un mensaje potente para CTOs / SREs. Hacerlo visible en README y en talks.
4. **Construir las integraciones críticas que faltan (MCP server, integrations de observability).** Esto reduce el coste de adopción para integradores. 4-6 semanas de trabajo bien priorizado.
5. **No buscar convertirse en SaaS multi-tenant.** Tu modelo Apache-2.0 te da la libertad de que otros lo sean (partners / integradores). Mantenerse OSS puro es la fortaleza.
6. **Definir un "perfil de adopción claro"**: si GratiaMesh está dirigido a equipos de 3-10 personas que construyen backends de IA, el messaging debe ser claro sobre eso. Si está dirigido a PYMEs non-tech, falta el editor visual (y eso requiere otra estrategia).
7. **Atender a enterprise en gobierno/cumplimiento/operación** — los items §11.7 (RBAC+OIDC), §11.8 (SOC2/ISO27001), §11.4 (versionado de agents), §11.13 (vector stores alternativos), §11.9 (ecosistema de tools) son la base de credibilidad para el segmento enterprise. Sin OIDC, sin audit trail, sin compliance-friendly, no llegas a banca ni gov.
8. **Cerrar la brecha de ecosystem de tools en Q3-Q4 2026** — sin Google Search, sin email, sin Slack, un agente en GratiaMesh es un "query tu knowledge y nada más". Esto es lo que frena adopción enterprise real.

### 8.3 Recomendaciones para el roadmap inmediato

| Roadmap | Alineado con Dify? | Recomendación |
|---|---|---|
| **Fase 4 graph memory** (5-6 sem) | ❌ No lo tiene Dify | **Acelerar**. Es tu moat. |
| **MCP two-way** (2-3 sem) | ✅ Dify lo tiene en v1.6 | **Implementar para Fase 4 (grafo via MCP) + agentes tools via MCP** |
| **Editor visual de workflows** | ✅ Dify core | **NO hacer**. Es 6+ meses de trabajo y no es tu posicionamiento. |
| **Marketplace de tools/templates** | ✅ Dify core | **NO hacer un marketplace web**. Mejor **GitHub-as-marketplace con CLI** (2-3 sem). |
| **Búsqueda semántica por metadata** | ✅ Dify v1.1+ | **Implementar en Fase 4** (metadata sobre knowledge chunks). |
| **Integrations Langfuse / Opik** | ✅ Dify oficial | **Posponer**. Ya tienes OTel nativo. Si el cliente lo pide, se integra en 1-2 días. |
| **Build de un CLI más completo** | ⚠️ Ya tienes uno | **Seguir mejorándolo**. Es el "low-cost onboarding" para integradores. |
| **OIDC + Keycloak** (2-3 sem) | 🟡 Dify Pro/Enterprise | **Sí** — abre enterprise (banca, gov, salud). |
| **Compliance controls (SECURITY.md, threat model, SBOM, secret rotation)** (4-6 sem) | ❌ no es producto, es gogobierno | **Sí** — pre-requisito para SOC2 futuro. |
| **Ecosistema de tools (Google Search, SendGrid, Slack, GitHub, S3)** (6-8 sem) | ✅ Dify 50+ | **Sí** — cubre el 80% de la demanda enterprise. |
| **Chunking strategies (recursive + parent-child)** (4-5 sem) | ✅ Dify General/Parent-child | **Sí** — Q4 2026. |
| **Versionado de agents** (2-3 sem) | ✅ Dify Version Control | **Sí** — Q1 2027, para audit + rollback. |
| **Citation/attribution + Retrieval testing tool** (3-4 sem) | ✅ Dify | **Sí** — Q4 2026, alta utilidad. |
| **Dify Sandbox-like (WFS)** (4-6 sem) | ✅ Dify sandbox | **Sí** — Q1 2027, para custom scripts runtime. |
| **Vector store providers (Qdrant)** (2-3 sem) | ✅ Dify 9 opciones | **Diferido** — pgvector cubre 90%; solo si surge demanda. |
| **Multi-tenant workspaces explícitos** (4-6 sem) | ✅ Dify Enterprise | **Diferido** — solo si SaaS gestionado futuro. |
| **RBAC granular in-house** (3-4 sem) | 🟡 Dify 18m retrasado | **Diferido** — OIDC cubre el 80% de enterprise. |

### 8.4 Veredicto final

> **GratiaMesh y Dify sirven a compradores distintos.** Tu roadmap actual (Fase 4 graph memory + búsqueda semántica + visualización) **es el diferenciador correcto**: Dify no lo tiene, y construirlo internamente en Go (sin Python sidecar) te da un activo único en el ecosistema. **No hay razón estratégica de pivotar a competir con Dify**; hay razón estratégica de **profundizar en lo que Dify no hace** y hacer que el mensaje "GratiaMesh = backend de IA OSS sin vendor lock-in, 1 binario, 4 contenedores, graph memory automático" sea cristalino en README, docs y talks.

---

## 9. Resumen de una línea

> **Dify = WordPress de LLM apps (visual, no-code, multi-tenant SaaS de pago).** **GratiaMesh = Rails de LLM backends (programático, code-first, OSS puro, opinión fuerte sobre persistencia y multi-tenant en PG).** No compiten frontalmente; compiten en la fase de adopción (MVP rápido vs plataforma a 3+ años).

---

## 10. Roadmap comparativo (jun 2026 → próximos 12-24 meses)

> Roadmap Dify oficial: `https://roadmap.dify.ai/en/roadmap` (powered by Featurebase). Estado verificado: 2 items **Planned** + 8 **In Progress** + 35 **Completed**. Roadmap GratiaMesh: este análisis + `docs/GRAPH_MEMORY_PLAN.md` + `docs/RAG_ARCHITECTURES_ANALYSIS.md` + `docs/DUCKDB_OPPORTUNITIES.md` + `TODO.md`.

### 10.1 Roadmap Dify — qué viene (estado a 2026-06-29)

**Planned (2) — futuro:**

| # | Item | Descripción | Votos | Implicación para GratiaMesh |
|---|------|-------------|-------|------------------------------|
| P1 | **Skill Management** | "Extract business SOPs from agent prompts into centrally managed, versioned resources that any Agent can reuse. Edit once, apply everywhere." | 82 | Converge con tu idea de **prompts editables en admin** (T4.2-A del `GRAPH_MEMORY_PLAN.md`). Si Dify lo hace primero, **tu diferenciador es hacerlo open-source y programático** (no visual). |
| P2 | **Skill in Dify** | Capacidades de las apps Workflow expuestas como **CLI** para ser invocadas por runtimes externos (Agent Runtime). | 64 | Converge con tu `gratiamesh-cli` (Apache-2.0, scaffold inicial). Tu CLI ya está en este terreno; Dify aún lo está planeando. **Difieres 1-2 años por delante en CLI-first.** |

**In Progress (8) — ya en construcción:**

| # | Item | ETA original | Tag | Implicación para GratiaMesh |
|---|------|--------------|-----|------------------------------|
| IP1 | **Access control** (role + resource granular dentro del workspace) | Dec 30, 2024 ⚠️ (retrasado 18 meses) | Enterprise | Tu T4.6+ ya menciona RBAC granular por collection. **No compites aquí**: tu cliente objetivo no es enterprise. |
| IP2 | **Role management** | Dec 30, 2024 ⚠️ (retrasado 18 meses) | Enterprise | Mismo análisis que IP1. |
| IP3 | **New Agent Node** | n/a | Community | Converge con tu Eino ADK runtime (commit `847be13a`). Dify sigue mejorando su Agent Node. **Tu equivalente es un DAG declarativo en código Go**, no un canvas. |
| IP4 | **Dify CLI** | n/a | Community | Ver P2 arriba. **Tu CLI ya existe (v0.0+)**. |
| IP5 | **HITL IM Channel Integration** | n/a | Community | Human-in-the-loop sobre IM (Slack, Teams, etc.). Tu `TODO.md` no lo tiene. **Brecha real** si el cliente objetivo usa chat corporativo. |
| IP6 | **Subgraph expansion ability** | n/a | Community | Sub-grafos reutilizables. Dify lo construye como concepto visual; tú ya lo tienes con `compose.Graph` + `AgentTool` (sub-agentes como tools en Eino). |
| IP7 | **App Multi-Environment Deployment** | n/a | Enterprise | Dev/Staging/Prod. Converge con tu `WORKFLOWS_SANDBOX_IMPLEMENTATION_PLAN.md`. **No es prioridad para GratiaMesh OSS** (single-binary deploy es dogma). |
| IP8 | **Workflow Snippet** | n/a | Community | Snippets reusables de workflow. Dify lo construye como plantillas; tú lo construyes como **biblioteca de ejemplos Go** (más code, menos visual). |

**Completado (35) — relevante para no duplicar trabajo:**

Items ya en producto: **RAG 2.0 (pipeline orchestration)**, **MCP in Dify**, **Human-in-the-loop**, **File upload/transfer entre nodes**, **Elif/Loop/doc-extractor node**, **Custom branding & UI**, **Workflow async execute**, **Version Control**, **Parallel Execution**, **Structured output support**...

> **Observación importante:** Dify tiene **2 items Planned + 8 In Progress + 35 Completed = 45 items en roadmap público**. **Ninguno de ellos es "knowledge graph automático" o "extracción de entidades desde chunks"**. Tu Fase 4 (graph memory + extracción de entidades + búsqueda semántica) **no es territorio de Dify**.

### 10.2 Roadmap GratiaMesh — qué viene (resumen de los planes aprobados)

**Q3 2026 (en curso) — Fase 4 graph memory (5-6 semanas):**

| Tarea | Estado | Convergencia con Dify |
|-------|--------|------------------------|
| T4.1 — Migración `00029_graph_text_extraction.sql` | 🟡 sin commitear | ❌ Dify no lo tiene |
| T4.2 — `internal/textgraphsvc/` (extractor + prompt template + JSON Schema) | 🟡 sin commitear | ❌ |
| T4.3 — Worker `ExtractEntitiesJob` + wiring con ingest | ⬜ | ❌ |
| T4.4 — Embeddings sobre nodos + búsqueda semántica con RRF | ⬜ | ❌ |
| T4.5 — Endpoints `extraction-config` + `graph/render` | ⬜ | ❌ |
| T4.6 — UI `knowledge.astro` Graph view + Settings (Cytoscape.js) | ⬜ | ❌ |
| T4.7 — Tests E2E + merge + docs | ⬜ | ❌ |

**Q3-Q4 2026 (planeado) — DUCKDB Fase 1 (text-graph sobre Parquet/CSV en S3):**

| Tarea | Convergencia con Dify |
|-------|------------------------|
| Migración `00029_parquet_knowledge.sql` | ❌ Dify no indexa Parquet/CSV en S3 directamente (lo hace en su KB pero no con SQL) |
| `internal/duckdbsvc/` con `Engine` + `AttachS3` | ❌ |
| Tool `internal/tools/parquet_query.go` (sync, read-only) | ❌ |
| `source_type=parquet` y `csv-tabular` como tipos válidos | ❌ |

**Q4 2026 — Documentado pero no iniciado:**

- Text-to-SQL genérico sobre warehouses (Fase 2 DUCKDB) — `docs/DUCKDB_OPPORTUNITIES.md`
- Sandbox system (custom scripts runtime) — `docs/WORKFLOWS_SANDBOX_IMPLEMENTATION_PLAN.md`
- Guardrails system — `docs/GUARDRAILS_RULES.md`
- HITL sobre IM — **brecha real con Dify IP5** (ver §10.3)
- Workflows lineales (sin LLM) — mismo plan
- Computer use (Firecrawl, Tavily, Browserbase) — `TODO.md` L49

**Sin roadmap formal pero mencionado:**

- **MCP two-way (server side)** — Dify lo tiene (Completed). Tú tienes cliente parcial. Brecha real para Segmento A (integradores).
- **CLI CRUD completo** — scaffold inicial en `gratiamesh-cli/`. Por delante de Dify (que aún lo está planeando).
- **RBAC granular** — Dify lleva 18 meses de retraso. Tú no tienes nada en roadmap; bajo prioridad para tu segmento.
- **Vector store externo (Qdrant)** — TODO §Paridad v1. Opcional, no core.

### 10.3 Tabla comparativa de roadmaps

| Item futuro | Dify estado | GratiaMesh estado | Quién llega antes (estimación) | Quien lo hace OSS |
|-------------|-------------|-------------------|-------------------------------|---------------------|
| **Extracción entidades desde chunks** | ❌ no en roadmap | 🟡 **T4.2-T4.3 en curso** | **GratiaMesh (6 meses ventaja)** | Solo GratiaMesh |
| **Grafo de conocimiento visualizable** | ❌ no en roadmap | 🟡 T4.6 (mes 3) | **GratiaMesh** | Solo GratiaMesh |
| **Búsqueda semántica por entidades** | ❌ no en roadmap | 🟡 T4.4 (mes 4) | **GratiaMesh** | Solo GratiaMesh |
| **Prompts editables en admin** | 🟡 P1 (Skill Mgmt) Planned | 🟡 T4.6 Settings tab | Parejos; Dify va visual, tú programático | Dify NO OSS; GratiaMesh SÍ |
| **CLI para invocar apps** | 🟡 P2 Planned (Skill in Dify) | ✅ **gratiamesh-cli ya existe** (scaffold) | **GratiaMesh (1-2 años ventaja)** | Solo GratiaMesh |
| **Sub-grafos reusables** | 🟡 IP6 In Progress | ✅ **AgentTool en eino** (commit `847be13a`) | **GratiaMesh (12-18 meses ventaja)** | Solo GratiaMesh |
| **MCP two-way** | ✅ Completed v1.6 | 🟡 cliente parcial; server no en roadmap | **Dify (6-12 meses ventaja)** | Dify OSS (limitado) |
| **HITL sobre IM** | 🟡 IP5 In Progress | ❌ no en roadmap | **Dify (12+ meses ventaja)** | Dify OSS |
| **Multi-Environment Deploy** | 🟡 IP7 In Progress | ❌ contra dogma (single-binary) | Dify (pero no aplica a tu target) | Dify Enterprise |
| **RBAC granular / Role mgmt** | 🟡 IP1+IP2 In Progress (retrasado 18m) | ❌ no en roadmap | **Dify (cuando lo entregue)** | Dify Enterprise |
| **Custom branding & UI** | ✅ Completed | ✅ astro brand configs | Parejos | Ambos |
| **Workflow async execute** | ✅ Completed | ✅ (background_jobs) | Empate | Ambos |
| **Structured output support** | ✅ Completed | ✅ (JSON Schema en Bifrost) | Empate | Ambos |
| **Parallel Execution** | ✅ Completed | ✅ (errgroup) | Empate | Ambos |
| **Version Control de apps** | ✅ Completed | ❌ no en roadmap | Dify | Dify (limitado OSS) |
| **Sandbox seguro para user code** | ✅ (`dify-sandbox`) | ⬜ `WORKFLOWS_SANDBOX_IMPLEMENTATION_PLAN.md` | **Dify (ya en producto)** | Dify OSS |
| **RAG 2.0 pipeline orchestration visual** | ✅ Completed | ❌ (no hay editor visual) | **Dify** (categoría distinta) | Dify OSS |
| **OLAP / SQL sobre Parquet/CSV** | ❌ no en roadmap | 🟡 DUCKDB Fase 1 (Q3-Q4 2026) | **GratiaMesh** | Solo GratiaMesh |
| **Text-to-SQL warehouses** | ❌ no en roadmap | 🟡 DUCKDB Fase 2 (Q4 2026) | **GratiaMesh** | Solo GratiaMesh |

### 10.4 Convergencias (Dify hace → GratiaMesh debería reaccionar)

1. **MCP two-way** (Dify Completed). **Riesgo medio.** Si el ecosistema MCP se convierte en estándar (Claude Desktop, Cursor, Windsurf lo adoptan), tú quedas detrás sin server-side. **Recomendación:** priorizar MCP server para Fase 4 (grafo via MCP = 2-3 semanas extra; bajo coste). Valor estratégico alto para Segmento A.

2. **Skill Management / Prompts editables** (Dify Planned). **Riesgo bajo.** Dify lo construye visual; tú ya lo planeas programático (T4.6 Settings). Ventaja: tú eres OSS y puedes ser más flexible en la integración. **Recomendación:** asegurar que el plan T4.6 cubre "prompts editables" explícitamente, no solo "extraction prompt"; añadir "system prompt por agent" en la misma UI.

3. **HITL IM** (Dify In Progress). **Brecha real** si el cliente objetivo vive en Slack/Teams. **Recomendación:** puntuar bajo para tu target actual (integradores on-prem); no construir.

4. **RBAC granular** (Dify In Progress, 18 meses de retraso). **No es prioridad para GratiaMesh** (tu target no es enterprise con SSO+RBAC; tu modelo Apache-2.0 deja que integradores lo extiendan). **Recomendación:** no invertir; dejar como espacio abierto.

### 10.5 Divergencias (Dify no hace → GratiaMesh debería profundizar)

1. **Extracción de entidades + graph memory visualizable + búsqueda semántica por entidades.** **El activo único más defendible de GratiaMesh.** Dify no lo tiene en roadmap. Acelerar T4.1-T4.7.

2. **OLAP sobre Parquet/CSV en S3 + Text-to-SQL warehouses.** Dify no lo tiene. **Diferenciador para Segmento E (integradores con datos tabulares en S3)**. Acelerar DUCKDB Fase 1 (Q3-Q4 2026) y Fase 2 (Q4 2026).

3. **Monolito Go + UI embebida + distroless.** **No lo tiene nadie en la categoría "low-code AI builder"** (Dify es Python+Next.js+13 contenedores; Flowise es Node+TS; Langflow es Python). **Mensaje potente para CTOs/SREs.** Documentar y comunicar activamente.

4. **CLI-first operacional.** Dify apenas lo está planeando (Skill in Dify, IP4). Tú ya tienes `gratiamesh-cli`. **Mantenlo vivo, expándelo a CRUD completo, publica binarios en brew/deb/rpm.**

5. **100% Apache-2.0 + multi-tenant OSS sin restricciones.** Dify OSS prohíbe multi-tenant (licencia). Tú lo permites. **Para integradores que quieren ofrecer SaaS a sus clientes, esto es definitivo.** Comunicarlo en README, en la home del repo, en talks.

### 10.6 Riesgos de oportunidad (Dify no lo hace, pero alguien lo hará)

1. **LightRAG + KGGen + Microsoft GraphRAG** (Python OSS, distintos autores) están en el espacio de extracción de grafos. **Si GratiaMesh no entrega Fase 4, otros lo harán.** Acelerar T4.1-T4.7 reduce esta ventana de exposición a 6-12 meses.

2. **Microsoft GraphRAG** (Microsoft oficial) está tomando tracción en el segmento enterprise. Si Microsoft lo empuja como "default" en Power Platform / Fabric / Azure AI Foundry, **queda más lejos de tu target (GratiaMesh OSS = no Azure)**. Tu posicionamiento: "mismo resultado, sin vendor lock-in de Microsoft".

3. **El ecosistema MCP** se está moviendo rápido. Si Anthropic/Claude lanzan un "Knowledge Base MCP server" oficial, **el terreno de "extraer entidades y exponerlas como MCP" se llena desde arriba**. **Recomendación:** monitorizar; si pasa, exponer Fase 4 grafo como MCP server (T4.x extra, no rompe la timeline).

4. **El movimiento "agentic RAG"** (Dify blog enero 2026) está empujando a toda la industria. GratiaMesh ya está ahí (Eino ReAct + DAG + ADK). **Recomendación:** documentar el caso "agent decide entre grafo + vector + tool" como ejemplo canónico en el README de la Fase 4.

### 10.7 Implicaciones para la estrategia

| Decisión | Impacto |
|----------|---------|
| **Mantener Fase 4 (graph memory) como prioridad Q3 2026** | ✅ Ventaja diferencial real vs Dify. |
| **Acelerar MCP server-side (T4.8 opcional)** | ⚠️ Si MCP se vuelve estándar, no puedes quedarte atrás. 2-3 semanas de trabajo, alto valor. |
| **Construir editor visual (workflows drag-and-drop)** | ❌ **NO.** Categoría equivocada; Dify gana ahí por 5+ años de ventaja. Tu cliente objetivo no es el PM citizen developer. |
| **Construir marketplace de apps/templates** | ❌ **NO.** Dify lo tiene y es defensivo. Tu cliente objetivo es integrador que quiere ejemplos Go copy-paste. |
| **Acelerar OLAP / Text-to-SQL (DUCKDB)** | ✅ Diferenciador para Segmento E. Cero competidor OSS en la categoría. |
| **Acelerar CLI CRUD completo + brew/deb/rpm** | ✅ Diferenciador operacional. Dify aún en planning. |
| **Construir HITL sobre IM** | ⬜ Bajo. Tu target no lo pide. Dify lo hará antes. |
| **Invertir en RBAC/SSO** | ⬜ Bajo. Tu target OSS no lo necesita; Enterprise de Dify lo cubre. |
| **Sandbox seguro para user code (Python/JS)** | 🟡 **A medio plazo.** `WORKFLOWS_SANDBOX_IMPLEMENTATION_PLAN.md` ya documentado. 4-6 semanas, valor real para Segmento A. |

### 10.8 Resumen del roadmap comparativo

> **Dify viene fuerte en lo suyo (MCP, RBAC, multi-env, HITL) — todas cosas de enterprise / low-code que NO son el target de GratiaMesh.** GratiaMesh **viene más fuerte en lo suyo (graph memory, OLAP sobre Parquet/CSV, CLI operacional, monolito Go) — todas cosas de plataforma backend que Dify ni tiene en roadmap.** La **ventana competitiva** está abierta **12-18 meses** (Dify no lo está persiguiendo). Pasada esa ventana, alguno de los riesgos de oportunidad (§10.6) puede cerrarla.
>
> **Recomendación operativa:** ejecuta Fase 4 + DUCKDB Fase 1 + CLI completo en Q3-Q4 2026. Comunica el mensaje "GratiaMesh = backend de IA OSS sin vendor lock-in, con graph memory automático y OLAP sobre S3" en README, docs, y al menos 1 talk / 1 post. Esa es la posición defendible.

---

## 11. Análisis técnico profundo (conceptos que requieren explicación detallada)

Esta sección desglosa pieza por pieza los conceptos técnicos más relevantes del stack Dify, comparados con la implementación actual y roadmap de GratiaMesh. No es "qué tienen", es **cómo funciona internamente y qué implicaciones tiene para tu stack**.

### 11.1 Dify Sandbox — ejecución segura de código no confiable

**Qué es.** DifySandbox (`github.com/langgenius/dify-sandbox`, Apache-2.0 desde julio 2024) es un **runtime seguro para ejecutar código arbitrario** que el usuario final escribe dentro de los Code Nodes, Template Transform nodes, LLM nodes y Code Interpreter de los Tools. Es la respuesta a la pregunta: **"¿qué pasa si un usuario me envía un `os.system('rm -rf /')`?"**

**Cómo funciona internamente** (fuente: `dify.ai/blog/difysandbox-goes-open-source-secure-execution-of-code`):

| Capa | Técnica | Detalle |
|------|---------|---------|
| **System call filtering** | Seccomp (Linux) | Whitelist de syscalls permitidos; cualquier otro → killed. No es blacklisting. |
| **File system isolation** | chroot-like | El proceso se ejecuta en un FS confinado. No puede leer `/etc/passwd`, `/var/lib/...`, etc. |
| **Network isolation** | Red dedicada + proxy Squid (mismo `ssrf_proxy`) | El proceso solo puede salir a la red via el proxy, que aplica la whitelist SSRF. |
| **Permission isolation** | `setuid`/`setgid` al mínimo | Corre como usuario de privilegios cero. |
| **Lenguajes soportados** | Python 3 y Node.js | Cualquier dependencia se pre-instala en la imagen; el usuario no instala en runtime. |
| **Modelo de ejecución** | Single-container multi-task | Mismo contenedor maneja miles de ejecuciones; no es "un container por task" (eso es Docker-per-task, que Dify explícitamente descarta por overhead). |

**Por qué no usan WebAssembly, Docker, ni kernel extensions** (citado del blog):

- **WASM**: limitado, no soporta third-party deps fácilmente.
- **Docker per task**: ~1-2s de overhead por task, riesgo de escape del container.
- **Paquetes de sandbox por lenguaje** (Pyodide, etc.): solo un lenguaje.
- **Kernel extensions** (gVisor, Firecracker): config compleja, requiere privilegios de sistema.

**Lo que NO hace Dify Sandbox**:

- No previene un bucle infinito (necesitas timeout externo).
- No limita memoria (necesitas cgroup externo).
- No previene cryptomining (necesitas monitoring de CPU + alerting).
- No audita la ejecución (necesitas log structured con output capturado).

**Propuesta para GratiaMesh**:

Tu `WORKFLOWS_SANDBOX_IMPLEMENTATION_PLAN.md` ya documenta el plan. Lo que aporta este análisis son **3 decisiones técnicas** que no estaban explícitas:

1. **Mecanismo: NO Docker, NO Wasm, SÍ seccomp/chroot-like** — el mismo enfoque de Dify. Opciones concretas para Go:
   - **Opción A (más simple)**: ejecutar como subproceso Go con `syscall.SysProcAttr{NoNewPrivileges: true, Pdeathsig: SIGKILL}` + `seccomp-tools` para generar un BPF program. La librería `kelseyhightower/seccomp-go` (Apache-2.0, 1.4k stars) genera perfiles Go. Tu código orquesta con `os/exec` + `seccomp`. Ventaja: 100% Go, no suma runtimes.
   - **Opción B (más segura)**: gVisor (Google, Apache-2.0) en Kubernetes. Más seguro pero requiere K8s.
   - **Opción C (rechazada)**: Docker per task. Mismo problema que Dify descarta.

2. **Lenguaje: empezar por Python (subproceso) + Go (inline)**. Python porque es lo que tu target espera (data scientists). Go inline porque es nativo. **Node.js, NO** en V1 — no aporta nada que Python no cubra, y mantener dos runtimes es trabajo.

3. **Auditoría: capturar stdout/stderr a `background_jobs`** (ya tienes el mecanismo). Cada ejecución queda registrada con `user_id`, `tool_id`, código, output, latencia, exit_code. Esto te da audit trail enterprise.

**Esfuerzo**: 4-6 semanas. Tienes el plan base; este análisis refina las decisiones.

---

### 11.2 SSRF Proxy (Squid) — `ubuntu/squid` como filtro de salida

**Qué es.** Dify corre un `ssrf_proxy` (basado en Squid 5, `ubuntu/squid:latest`) entre todos los componentes Dify y el mundo externo. **Cualquier outbound HTTP** desde un Code node, Tool node, image download, knowledge URL fetch, etc. pasa por este proxy.

**Por qué existe** (fuente: `github.com/langgenius/dify/issues/25801`, `docs.dify.ai/en/self-host/deploy/configuration/environments`):

- Un usuario final puede poner una URL arbitraria en un tool. Sin filtro, podría pedir `http://169.254.169.254/latest/meta-data/iam/security-credentials/` (cloud metadata) y robar credenciales IAM.
- Un Code node puede hacer `requests.get("http://localhost:5432/")` para atacar la base de datos.
- Un knowledge URL fetch puede ser usado para SSRF internal port scanning.

**Qué reglas aplica Squid** (default):

- Deny `localhost`, `127.0.0.0/8`, `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `169.254.0.0/16` (link-local / metadata / RFC1918).
- Deny otros rangos privados según config.
- Allow lo que el admin permita explícitamente via whitelist.
- Logging estructurado de cada request (queda en logs Docker).

**Lo que NO es**:

- No es un WAF (no filtra payloads, solo destinos).
- No es un reverse proxy (no es accesible desde fuera).
- No es un TLS terminator (es transparente, solo forward proxy).

**¿Tiene sentido para GratiaMesh?**

**Respuesta corta: NO directamente, SÍ en algunos casos específicos.**

| Caso de uso en GratiaMesh | ¿SSRF proxy? | Justificación |
|--------------------------|--------------|---------------|
| **Code node de usuario (sandbox)** | ✅ SÍ | El user code puede hacer `requests.get("http://internal-stripe")`. Igual riesgo que Dify. Usar mismo Squid. |
| **Knowledge URL fetch** (web sources) | ✅ SÍ | El admin configura una URL (`https://docs.empresa.com`) y un user puede poner otra URL vía mutation. Riesgo medio. |
| **Tool HTTP genérico** (`tool_type=http`) | ✅ SÍ | Mismo riesgo. |
| **Bifrost LLM calls** | ❌ NO | Bifrost es tu servicio interno, no user-controlled. No necesita filtro SSRF. |
| **SeaweedFS S3 calls** | ❌ NO | Idem. Endpoint fijo en config. |
| **Tika extraction** | ❌ NO | Tika recibe paths internos, no URLs arbitrarias. |
| **Tool MCP server externo** | ⚠️ EVALUAR | Si el MCP server está en red privada, NO. Si es externo, SÍ (es un outbound). |

**Implementación**: NO agregar Squid como sidecar global (overhead innecesario). Activar **solo cuando** el user code o un tool HTTP se ejecuta. Mismo `ssrf_proxy` image de Dify, conectado solo a la red del sandbox.

**Esfuerzo**: 1 semana si reutilizas la imagen de Dify (es OSS Apache-2.0). Documentar en `WORKFLOWS_SANDBOX_IMPLEMENTATION_PLAN.md`.

---

### 11.3 Chunking strategies en Dify — análisis técnico

Dify ofrece dos modos principales de chunking (`docs.dify.ai/en/cloud/use-dify/knowledge/create-knowledge/chunking-and-cleaning-text`):

#### Modo 1: General

- **Cómo**: el documento se divide en chunks de **tamaño uniforme** según delimitador y max chunk length.
- **Parámetros**: delimiter (`\n\n`, `\n`, custom), max length (chars), **chunk overlap** (caracteres que se solapan entre chunks adyacentes para preservar contexto).
- **Pre-processing opcional**: limpiar URLs/emails, normalizar whitespace.
- **Cuándo**: contenido simple, FAQs, glosarios, documentos cortos autocontenidos.

#### Modo 2: Parent-child

- **Cómo**: dos niveles de chunks. **Child chunks** (pequeños, para retrieval) y **parent chunks** (grandes, para devolver al LLM).
- **Parent mode**: dos sub-modos:
  - **Paragraph**: el parent se divide por párrafos/secciones (bueno para manuales largos con secciones independientes).
  - **Full Doc**: el parent es el documento entero (bueno para documentos cortos cohesivos, limitado a 10.000 tokens).
- **Cuándo**: documentos densos (manuales técnicos, papers) donde el match debe ser preciso pero el LLM necesita contexto amplio.

#### Modo 3: Q&A (mencionado en la doc original, hoy descontinuado)

- **Cómo**: el documento se trata como pares pregunta-respuesta usando un LLM que extrae Q&A del texto.
- **Estado**: deprecated en v1.x, reemplazado por Parent-child.

**Lo que GratiaMesh tiene hoy** (commit actual en main):

- **`internal/extraction/` chunker 800/100** — implementación simple: tamaño fijo 800 chars con 100 chars de overlap, divisor por sentences.
- **No hay** Parent-child, Q&A, ni pre-processing configurable.
- **No hay** pre-processing de limpieza (URLs, emails).

**Propuesta concreta para GratiaMesh** (4-6 semanas, priorizado):

| Tarea | Esfuerzo | Valor | Plan |
|-------|---------|-------|------|
| **Pre-processing de limpieza** (URLs, emails, whitespace) | 2-3 días | medio | T-extra-1 — Añadir `extraction/cleaner.go` con regex configurables |
| **Configuración per-knowledge de chunker** (no global) | 3-5 días | medio | T-extra-2 — `knowledge.chunk_strategy` enum: `fixed`, `recursive`, `paragraph`, `parent_child` |
| **Recursive chunker** (LangChain-style: `\n\n` → `\n` → `.` → espacio) | 1 semana | alto | T-extra-3 — Reemplazar `chunker 800/100` con algoritmo recursivo (LangChain RecursiveCharacterTextSplitter port a Go) |
| **Parent-child chunking** | 1.5 semanas | alto | T-extra-4 — Nueva tabla `knowledge_chunks_parent`; embeddings solo en child; al recuperar se devuelve el parent |
| **Q&A mode** (deprecated en Dify) | 0 | bajo | NO hacer — Dify lo descontinuó por baja calidad |
| **Preview de chunks en admin** | 2-3 días | medio | T-extra-5 — UI `/knowledge/{id} → tab Content` con preview + edición manual |
| **Chunk metadata** (heading path, page number, source offset) | 1 semana | alto | T-extra-6 — Añadir columnas `heading_path TEXT[]`, `page_no INT`, `char_offset INT` a tabla de chunks; mejora citation |

**Decisión recomendada**: empezar por T-extra-1 + T-extra-3 + T-extra-6 (4-5 semanas). Dejar T-extra-4 (Parent-child) para Fase 5 si Fase 4 funciona bien. Dify descontinuó Q&A mode; no seguir ese camino.

**Razonamiento estratégico**: Parent-child es lo único que Dify tiene y tú no. Pero Parent-child añade complejidad (dos tablas, retrieval con dos niveles, embeddings duplicados). Si tu target son documentos densos (papers, manuales técnicos), vale la pena. Si son FAQs o documentos cortos, fixed/recursive cubre el 80% de los casos.

---

### 11.4 Version Control de Apps — concepto y cómo aplicarlo

**Qué hace Dify** (fuente: `docs.dify.ai/en/cloud/use-dify/build/version-control`):

- Cada Chatflow o Workflow app tiene un **Current Draft** (donde editas), un **Latest Version** (lo que ven los usuarios), y un historial de **Previous Versions** con nombre + release notes.
- Workflow: draft → publish → live → iterar en nuevo draft → publish → live...
- Acciones por versión: name, edit info, delete (excepto draft y live), **restore** (carga un histórico al draft).
- Solo Chatflow/Workflow apps. NO agents (Dify aún no lo hace para agents).

**Para GratiaMesh** — ¿qué sería el equivalente?

| Concepto Dify | Equivalente en GratiaMesh | Implementación propuesta |
|--------------|---------------------------|-----------------------------|
| **App (workflow)** | Agent | `agents` table ya tiene un solo registro por agent; necesitas añadir historial |
| **Current Draft** | "Working copy" del agent | Campo `agents.is_draft` o `agents.status` enum: `draft`, `live`, `archived` |
| **Latest Version** | "Live copy" | Mismo `status` |
| **Previous Versions** | Histórico | Nueva tabla `agent_versions(agent_id, version, name, release_notes, config_snapshot JSONB, created_at, created_by, is_archived)` |
| **Publish** | Action admin | `POST /api/v1/agents/{id}/publish` → snapshot al live |
| **Restore** | Action admin | `POST /api/v1/agents/{id}/restore/{version}` → carga config_snapshot al draft |
| **Name + release notes** | Metadata | Columnas en `agent_versions` |

**¿Vale la pena?** **Sí, en V2 del agent management** (no en V1). Razones:

1. **Auditoría**: saber "qué configuración de agent se ejecutó el 2026-06-30 a las 14:23" requiere snapshot inmutable. Sin versionado, no puedes reproducir un resultado.
2. **Rollback**: en producción, si publicas un agent con un prompt malo, necesitas volver a la versión anterior en 30 segundos, no en 30 minutos editando JSON.
3. **Compliance**: SOC2/ISO27001 pide "change management" con historial de quién cambió qué. Versionado es la respuesta nativa.
4. **Dify lo tiene, tú no** — una grieta más en "enterprise-grade" que tu target pide.

**Esfuerzo**: 2-3 semanas. Migración `00030_agent_versioning.sql` + endpoints + UI en `agents.astro` con tabs Draft/Live/History.

**Recomendación**: añadir como **investigación en TODO.md** con prioridad media; no arrancar implementación hasta terminar Fase 4 graph memory.

---

### 11.5 Citation/Attribution, Parent-child retrieval, Retrieval testing tool

**Citation/attribution** (Dify blog "Dify.AI's New Dataset Feature Enhancements: Citations and Attributions"):

- Cada chunk devuelto al LLM incluye metadatos: `document_id`, `segment_id`, `position`, `score`, `content`.
- En la respuesta generada, el LLM incluye referencias tipo `[1]`, `[2]` que el usuario puede hacer click para ver el chunk original.
- Esto resuelve "el LLM me dijo X, ¿de dónde lo sacó?".

**Lo que GratiaMesh tiene**: ❌ **Nada**. Los chunks se devuelven al LLM sin metadata visible al usuario final. El agente cita de memoria.

**Propuesta**: añadir campo `citations JSONB` en `chat_messages_enhanced` (migración 00026 ya lo tiene previsto, ver si está implementado). Si no, 1-2 semanas de trabajo (migración + endpoint + UI en `chat.astro` con render de citas).

---

**Parent-child retrieval** (explicado en §11.3 Modo 2): concepto ya descrito. Effort y decisión estratégica arriba.

---

**Retrieval testing tool** (fuente: `docs.dify.ai/en/use-dify/knowledge/test-retrieval`):

- Una página `/knowledge/{id}/retrieval-test` donde el admin puede escribir una query y simular el retrieval **antes** de gastar un LLM call.
- Muestra los top-K chunks devueltos, sus scores, y la query embedding generada.
- Permite ajustar retrieval settings en vivo (vector weight, BM25 weight, top-K) y ver el efecto inmediatamente.
- Log de todas las queries testeadas queda en `retrieval_test_records`.

**Lo que GratiaMesh tiene**: ❌ **Nada comparable**. Tu `internal/metrics/rag.go` (commit `a60bcba0`) tiene `precision@k` y helpers de evaluación programática, pero no una UI de testing.

**Propuesta**: añadir `/knowledge/{id}/retrieval-test` con similar UX. Es **el feature que más valor da a un admin** sin gastar tokens. 1-2 semanas.

**Esfuerzo combinado para 11.5**: 4-6 semanas (citations + retrieval-test UI). Parent-child es extra (ya estimado en §11.3).

---

### 11.6 Agentic RAG — por qué Dify gana y qué le falta a GratiaMesh

**Qué hace Dify exactamente** (fuente: `dify.ai/blog/agentic-rag-smarter-retrieval-with-autonomous-reasoning`, enero 2026):

Dify define "Agentic RAG" como retrieval **dentro de un loop de razonamiento del agente**, no como preprocessing one-shot. Componentes:

1. **Intent Analysis**: el agente interpreta la query, extrae conceptos clave, infiere el objetivo de búsqueda.
2. **Tool Selection & Query Construction**: el agente decide qué tool usar (vector search, hybrid, keyword, web) y construye la query optimizada para ese tool.
3. **Source/Collection Selection**: si hay múltiples knowledge bases, el agente elige cuál según metadata, schema, o experiencia previa.
4. **Query Execution**: ejecuta el retrieval con el tool elegido.
5. **Evaluation Loop**: el agente evalúa la calidad de los chunks. Si son insuficientes, refina la query, cambia de tool, o usa fallback (e.g. web search). Loop hasta que resultados sean satisfactorios o hasta N iteraciones.
6. **Grounded Answer Generation**: solo cuando la evidencia es fuerte, genera la respuesta.

**Comparado con RAG tradicional (one-shot)**: el agente puede iterar, lo que mejora grounding en queries multi-step o ambiguas.

**Lo que GratiaMesh tiene**:

- ✅ Eino ADK runtime (commit `847be13a`) con DAG, ReAct, Function Calling.
- ✅ `RAG middleware` (`adk_rag.go`) con `rag_mode`.
- ✅ Router agent que delega a RAG agents (commit `847be13a`).
- ✅ Vector + lexical retrieval con RRF (HNSW + pg_trgm).
- ✅ Tool de búsqueda semántica en entidades (T4.4 roadmap).
- ❌ **Evaluation loop en retrieval**: el agente no evalúa si los chunks son buenos y refina.
- ❌ **Multi-tool selection dinámico**: el agente puede usar vector O lexical, pero no decide entre los dos según la query.
- ❌ **Cross-collection selection**: si hay 5 knowledge bases, el agente no elige cuál usar; lo haces en config.
- ❌ **Refinement iterativo**: el agente hace 1 retrieval y para; no itera.

**Qué le falta a GratiaMesh para paridad con Dify Agentic RAG**:

| Feature | Effort | Valor |
|---------|--------|-------|
| **Evaluation loop** ("¿estos chunks son suficientes?") | 2-3 semanas | alto |
| **Refinement de query** (rewrite si resultados malos) | 1-2 semanas | alto |
| **Multi-tool selection** (vector vs lexical vs graph) | 2-3 semanas | medio (requiere T4.4) |
| **Cross-collection agent** (decide qué KB usar) | 2-3 semanas | medio |
| **Iteration limits + early-stop** | 1 semana | bajo |
| **Métricas de calidad** (p@k, nDCG, recall por retrieval) | 1-2 semanas | alto (ya tienes precision@k) |

**Esfuerzo total**: 8-14 semanas (Q1 2027 si arrancas en Q4 2026). **Posible hacerlo en paralelo con Fase 4 + DUCKDB.**

**Recomendación estratégica**: NO hacer "Agentic RAG v1" como feature aislado. Construirlo como **mejoras incrementales** sobre la pipeline existente:

1. T4.4 (embeddings en grafo) habilita multi-tool (vector + graph).
2. T-extra-7 (evaluation loop en retrieval) es Q1 2027.
3. T-extra-8 (refinement de query) es Q1 2027.

**Veredicto**: Dify tiene mejor ergonomía visual para Agentic RAG (Agent Node UI). Tú tienes mejor base técnica (DAG declarativo en Go). El gap se cierra con 1-2 trimestres de trabajo; no es un "missing feature" crítico.

---

### 11.7 RBAC Dify + comparación con Keycloak

**Dify tiene 5 roles** (Cloud Pro/Team): Owner, Admin, Editor, Normal, Dataset Operator. Roadmap (IP1+IP2 en `roadmap.dify.ai`) lleva **18 meses retrasado** el "Access control granular por recurso" (recurso = knowledge, app, tool específico). Estado actual: roles globales, no resource-scoped.

**Keycloak** (lo que ya usas en `pstd.ayto-murcia.es` según tu proyecto MURCIA):

- **RBAC** built-in: realm roles, client roles, groups, composite roles.
- **ABAC** (Attribute-Based) desde 26.2 con Fine-Grained Admin Permissions V2.
- **Authorization Services**: policy-based con reglas que combinan roles + attributes (resource owner, group membership, time of day, IP).
- **UMA 2.0**: owner-driven access (cada user controla acceso a sus recursos).

**Comparación**:

| Capacidad | Dify 2026 | Keycloak 26.2 | GratiaMesh 2026 |
|-----------|-----------|---------------|-----------------|
| **Roles globales** | ✅ 5 roles | ✅ ilimitados | ✅ 2 (admin/user) |
| **Resource-scoped RBAC** | 🟡 In Progress (retrasado 18m) | ✅ via Authorization Services | ❌ no planeado |
| **ABAC** | ❌ | ✅ V2 (mayo 2025) | ❌ |
| **Policy-based** | ❌ | ✅ | ❌ |
| **Multi-realm / multi-tenant** | ✅ (Enterprise, multi-workspace) | ✅ (realms) | ✅ (multi-tenant en PG row-level) |
| **OAuth/OIDC** | ✅ | ✅ (es el core) | ❌ (no en OSS) |
| **SAML** | 🟡 Enterprise | ✅ | ❌ |
| **LDAP/AD federation** | 🟡 Enterprise | ✅ | ❌ |

**¿Qué debería hacer GratiaMesh?**

Tres opciones por orden de esfuerzo/valor:

| Opción | Esfuerzo | Valor | Para quién |
|--------|---------|-------|------------|
| **A. RBAC granular in-house** (tabla `gratia_role_permissions`, middleware de check) | 3-4 semanas | medio | Target que no quiere Keycloak |
| **B. Integración con Keycloak/Auth0/Okta vía OIDC** | 2-3 semanas | alto | Target enterprise (que ya tiene Keycloak por otras razones) |
| **C. Ambas** (RBAC in-house + OIDC opcional) | 5-7 semanas | muy alto | Target enterprise + flexibilidad |

**Recomendación**: empezar por **B (OIDC)**, no A. Razón: ya tienes un target (Murcia, Grupo Aguas según tu memoria) que probablemente tiene Keycloak. Soportar OIDC te abre enterprise sin reescribir tu auth. RBAC in-house puede venir después.

**Esfuerzo B**: 2-3 semanas. Migración `00031_oidc_providers.sql` + middleware OIDC + UI en `/admin/oidc` con config por workspace. Esfuerzo similar a lo que ya hiciste con login audit.

**Limitación**: OIDC solo no te da ABAC. Si el cliente pide "este user solo puede ver apps de su grupo en horario laboral", necesitas Keycloak Authorization Services. Esto es una segunda capa.

**Cuándo**: añadir como investigación prioritaria en `TODO.md` (target enterprise).

---

### 11.8 Compliance — SOC2 / ISO27001 — qué implica

**Qué es SOC2** (Service Organization Control 2):
- Auditoría de 5 Trust Services Criteria: Security, Availability, Processing Integrity, Confidentiality, Privacy.
- Proceso: implementar controles → contratar auditor (Big 4 o similar) → esperar 3-12 meses → certificado.
- Coste: $30k-$200k para empresa pequeña; más para enterprise.
- Renovación anual.

**Qué es ISO27001**:
- Estándar internacional para Information Security Management System (ISMS).
- Proceso: gap analysis → implementar ISMS → auditoría stage 1 + 2 → certificado.
- Coste: $50k-$300k+ dependiendo de tamaño.
- Renovación cada 3 años con surveillance audits anuales.

**Lo que Dify tiene**: SOC2 Type II en planes Cloud (cubre el SaaS, no el código). El código OSS no está certificado porque cada self-hosted es una instancia separada.

**Lo que GratiaMesh tiene**: ❌ **Nada certificado**. Apache-2.0 sin certificación formal. El target enterprise (Grupo Aguas, banks, gov) típicamente pide alguna.

**¿Debería GratiaMesh certificarse?**

**Respuesta: NO directamente (cuesta millones), pero SÍ facilitar la certificación del integrador** que despliega.

**Acciones concretas que SÍ puedes hacer ahora** (sin certificación formal):

| Acción | Effort | Valor |
|--------|--------|-------|
| **Documentar controles de seguridad** en `SECURITY.md` | 1 semana | medio |
| **Threat model público** (STRIDE-style) | 1-2 semanas | alto |
| **Audit log estructurado** de operaciones críticas | ✅ ya tienes (login audit) | — |
| **Encryption at rest** (PostgreSQL TDE o filesystem) | 2-3 semanas | alto |
| **TLS 1.3 enforced** + certificados configurables | 1 semana | alto |
| **Secret rotation** (Bifrost API keys, JWT secret, DB passwords) | 1 semana | alto |
| **Dependency scanning** automatizado (Trivy ya está en el Makefile) | ✅ ya tienes | — |
| **SBOM** (Software Bill of Materials) generado en CI | 1 semana | alto |
| **Penetration test** anual por tercero | external | alto |
| **Compliance evidence collection** (Vanta, Drata, Comp AI) | 1 semana setup | alto |
| **GDPR compliance** (DPA, data export, right to delete) | 2-3 semanas | alto (ya cumples por diseño) |
| **SOC2** (implementar controles + auditor) | 6-12 meses | muy alto pero $ |
| **ISO27001** (ISMS + auditor) | 6-12 meses | muy alto pero $ |

**Comp AI** (`trycomp.ai`) es OSS-apache-2.0 para automatizar evidencia SOC2/ISO27001. Podrías integrar.

**Recomendación**:
1. Corto plazo (1-2 meses): SECURITY.md, threat model, SBOM, secret rotation.
2. Medio plazo (Q4 2026): encryption at rest, GDPR formal compliance, OIDC para enterprise.
3. Largo plazo (2027+): si tienes integradores que pidan SOC2, certifica a través de partner (no como GratiaMesh OSS, sino como servicio).

**Cuándo**: añadir como **investigación prioritaria en TODO.md**.

---

### 11.9 Ecosistemas de tools — qué tiene Dify y qué necesita GratiaMesh

**Dify tiene 50+ built-in tools** (fuente: `github.com/langgenius/dify` README). Categorías:

| Categoría | Dify tools | Tu estado (jun 2026) | Brecha |
|-----------|-----------|----------------------|--------|
| **Búsqueda web** | Google Search, Tavily, SerpAPI, Bing, DuckDuckGo, Serper, Brave Search | ❌ ninguno | **CRÍTICA** |
| **HTTP/API genérico** | HTTP Request (OAuth2, Bearer, etc.) | ✅ `tool_type=http` | Cubierto |
| **Productividad** | Slack, Notion, Confluence, Jira, Asana, Trello, Linear, Monday, ClickUp, Lark, DingTalk | ❌ ninguno | Media |
| **Communication** | Twilio (SMS), SendGrid/Mailgun/Resend (email), Discord, Telegram, WhatsApp Business | ❌ ninguno | Media |
| **Cloud** | AWS (Lambda, S3, SES, SNS, SQS), Azure (Blob, Functions, OpenAI), GCP (Storage, Functions) | 🟡 parcial (storage ya) | Media |
| **Code/Dev** | GitHub, GitLab, Bitbucket | 🟡 partial via knowledge sources | Baja |
| **Data** | PostgreSQL, MySQL, SQL Server, MongoDB, Notion DB, Airtable, Supabase | 🟡 `datasources` cubre Postgres | Media |
| **Math/Science** | WolframAlpha, Calculator | ❌ | Baja |
| **Media** | DALL-E, Stable Diffusion, Midjourney, Flux, Suno, Replicate (varios) | ❌ | Media |
| **Search engines** | Brave Search, Tavily, Exa, Kagi | ❌ | Baja |
| **Custom HTTP/Webhook** | Sí | ✅ | Cubierto |
| **MCP** | Sí (Two-way) | 🟡 cliente | Cubierto parcial |

**Gap crítico a cerrar primero** (por demanda real, no por tener 50 tools):

1. **Google Search o Tavily** (web search) — sin esto, un agente no puede responder "qué tiempo hace hoy". **1 semana** por integración.
2. **SendGrid o Resend (email)** — para flujos de soporte que notifican al cliente. **1 semana**.
3. **Slack o Teams** — para HITL (human-in-the-loop). **2 semanas** por integración + webhooks.
4. **GitHub API** — para developers. **1 semana** (ya tienes knowledge source de Git, solo es API calls).
5. **S3 genérico** (no solo SeaweedFS) — para integradores con AWS. **1 semana**.

**Total**: 6-8 semanas para cubrir el 80% de la demanda enterprise. Sin esto, un agente en GratiaMesh es un "query tu knowledge y nada más".

**Recomendación**: priorizar 1-2 (Google Search + SendGrid) en Q3 2026, 3-5 (Slack, GitHub, S3) en Q4 2026. El resto queda para 2027.

**Cuándo**: añadir como **investigación en TODO.md** con prioridad alta.

---

### 11.10 Matriz final — qué hacer con cada uno de los puntos del usuario

| Punto del usuario | Sección | Acción en GratiaMesh | Investigación TODO.md |
|-------------------|---------|---------------------|------------------------|
| Detallar Dify Sandbox | 11.1 | 4-6 sem Q1 2027 | No (ya documentado en WORKFLOWS_SANDBOX) |
| Explicar ubuntu/squid SSRF | 11.2 | 1 sem en sandbox V1 | No |
| Chunking strategies Dify | 11.3 | 4-5 sem Q4 2026 | **Sí — chunker recursive + parent-child** |
| Versionado de agents | 11.4 | 2-3 sem Q1 2027 | **Sí — investigación versionado de agents** |
| MCP server de GratiaMesh | §10.4 | 2-3 sem Q4 2026 | **Sí — investigación MCP server** |
| Marketplace público de agents/tools/knowledges | 11.11 (nueva) | n/a | **Sí — investigación marketplace** |
| Multi-tenant/workspaces enterprise | 11.12 (nueva) | depende | **Sí — investigación multi-tenant** |
| RBAC + Keycloak (OIDC) | 11.7 | 2-3 sem OIDC, 3-4 sem RBAC | **Sí — investigación RBAC + Keycloak** |
| SOC2 / ISO27001 | 11.8 | corto plazo 1-2 meses | **Sí — investigación compliance** |
| Otros providers de vector store | 11.13 (nueva) | depende | **Sí — investigación vector store providers** |
| Citation/attribution | 11.5 | 1-2 sem | No (cubierto por 11.13) |
| Parent-child retrieval | 11.3, 11.5 | 1.5 sem | Sí (mismo) |
| Retrieval testing tool | 11.5 | 1-2 sem | No (junto con citation) |
| Agentic RAG — qué falta | 11.6 | 8-14 sem Q1-Q2 2027 | No (cubierto por Fase 4 + extras) |
| Ecosistemas de tools | 11.9 | 6-8 sem Q3-Q4 2026 | **Sí — investigación ecosistema tools** |

**Cuándo**: los 9 items de "Sí — investigación" van a `TODO.md` con prioridad explícita.

---

### 11.11 Marketplace público de agents/tools/knowledges — análisis

**Qué tiene Dify**: marketplace web con 100+ apps/workflows/templates, contribución abierta, monetización opcional. Es defensivo: a más usuarios, más contenido, más lock-in.

**Lo que GratiaMesh necesita**: el equivalente para tu modelo OSS. Tres opciones:

| Opción | Esfuerzo | Valor | Compatible con Apache-2.0 |
|--------|---------|-------|---------------------------|
| **A. Repo `gratiamesh-marketplace` separado** (como n8n-templates) | 1 semana (repo + README) + curaduría | medio | ✅ |
| **B. Catálogo en docs.gratiamesh.com** (estilo Dify marketplace web) | 4-6 semanas (web + auth + upload) | alto | ✅ |
| **C. Reutilizar GitHub como marketplace** (cada agent en su repo, `gratiamesh-cli install owner/repo`) | 2-3 semanas (CLI ya existe, añadir install) | alto | ✅ |

**Recomendación**: **C (GitHub-as-marketplace)**. Razón: 
- Reutiliza el sistema de stars, forks, issues, code review que ya tiene GitHub.
- No necesitas mantener infraestructura de hosting.
- Es 100% compatible con Apache-2.0 (es solo una convención).
- Permite a la comunidad contribuir sin pedirte permiso.
- El CLI ya está ahí para conectarlo.

**Esfuerzo**: 2-3 semanas. `gratiamesh marketplace install <github-url>` + `gratiamesh marketplace publish` + repositorio de ejemplos con `gratiamesh.yaml` manifest.

**Cuándo**: añadir como **investigación en TODO.md**.

---

### 11.12 Multi-tenant / Workspaces — análisis

**Lo que Dify Enterprise tiene**: múltiples workspaces aislados, cada uno con sus apps, users, knowledge. Single-workspace en OSS (prohibido por licencia).

**Lo que GratiaMesh tiene**: multi-tenant a nivel de PostgreSQL row-level security (cada `knowledge` tiene `owner_id`, cada `user` pertenece a un tenant). Pero no hay concepto de "workspace" como entidad explícita.

**Diferencia conceptual**:

- **Multi-tenant** (lo que tú tienes): un solo `user` puede pertenecer a N tenants; cada `knowledge/agent` está asociado a un tenant via `owner_id`. Los datos están aislados por `WHERE tenant_id = X` en cada query.
- **Workspace** (lo que Dify tiene): un workspace es un "envoltorio" que contiene apps, knowledges, users, tools. Es un namespace explícito. Puedes tener 1 o N workspaces, cada uno con su billing, su SSO, su branding.

**¿Necesitas Workspace explícito?** Depende de tu modelo de SaaS:

| Si vendes... | Necesitas... |
|--------------|--------------|
| A un integrador que opera una sola instancia por cliente | ❌ Multi-tenant en PG basta |
| A un SaaS multi-cliente (varios clientes en una instancia) | ✅ Workspace explícito (con aislamiento de billing, branding) |
| Híbrido (algunos self-hosted, otros SaaS) | ✅ Workspace explícito |

**Recomendación**: NO construir ahora. Razón: tu modelo actual Apache-2.0 + multi-tenant en PG row-level es suficiente para tu target (integradores con 1 instancia por cliente). Si en el futuro ofreces SaaS gestionado, ahí sí.

**Esfuerzo si lo hicieras**: 4-6 semanas. Migración + endpoint + UI.

**Cuándo**: añadir como **investigación en TODO.md** con prioridad baja.

---

### 11.13 Otros providers de vector store — análisis

**Lo que Dify soporta**: 9 vector stores (Weaviate, Qdrant, Milvus, PGVector, OceanBase, Cassandra, Elasticsearch, OpenSearch, Chroma, otros).

**Lo que GratiaMesh soporta**: solo pgvector.

**¿Cuándo importa?**

| Caso | pgvector solo | Múltiples providers |
|------|---------------|---------------------|
| < 1M vectores, < 10GB | ✅ basta | over-engineering |
| 1M-10M vectores | 🟡 pgvector funciona, tuning HNSW | útil |
| > 10M vectores o latencia ultra-baja | ❌ pgvector sufre | Qdrant/Milvus ganan |
| Multi-tenant con aislamiento de coste | 🟡 | útil |
| Vector store gestionado (Pinecone, Weaviate Cloud) | 🟡 | útil |

**Proveedores a evaluar** (jun 2026):

| Provider | Tipo | License | Por qué considerarlo |
|----------|------|---------|----------------------|
| **Qdrant** | OSS self-hosted | Apache-2.0 | Mejor que pgvector a escala. Rust, rápido. Tiene Cloud gestionado. |
| **Milvus** | OSS self-hosted | Apache-2.0 | Escala a billones de vectores. Más complejo de operar. |
| **Weaviate** | OSS self-hosted | BSD-3 | Dify lo usa por defecto. Go client oficial. |
| **Chroma** | OSS self-hosted | Apache-2.0 | Simple, embebible. Buen DX. No escala tanto. |
| **Pinecone** | SaaS only | proprietary | No encaja con tu principio OSS. |
| **Vespa** | OSS | Apache-2.0 | Engine de búsqueda completo. Curva de aprendizaje alta. |
| **LanceDB** | OSS embedded | Apache-2.0 | Reciente, interesante para embedded. |
| **OpenSearch k-NN** | OSS | Apache-2.0 | Si ya usas OpenSearch para otra cosa. |

**Lo que Dify no soporta pero tú tienes como ventaja**:

- **DuckDB en proceso** (`docs/DUCKDB_OPPORTUNITIES.md`) — no es un vector store pero es una capa OLAP adyacente que Dify NO tiene.
- **Tu grafo en PG** (Fase 4) — vector + grafo en el mismo datastore, sin red hop.

**Recomendación**:
1. **Corto plazo**: NO añadir providers. pgvector cubre el 90%.
2. **Medio plazo** (si surge demanda): Qdrant primero (mejor balance OSS + escala + DX + Go client). Weaviate segundo (si el cliente lo pide).
3. **Largo plazo**: mantener pgvector como default, permitir override por knowledge via `knowledge.vector_store` enum.

**Esfuerzo de añadir Qdrant**: 2-3 semanas (driver Go, repo paralelo, `BuildRetriever` con switch).

**Cuándo**: añadir como **investigación en TODO.md** con prioridad media.

---

### 11.14 Reranker — por qué GratiaMesh no lo tiene "verde" todavía

**Qué es un reranker** (recordatorio). En una pipeline RAG:

```
[Consulta]
   ↓
[Búsqueda vectorial top-50]   ← recall alto, precisión baja
[Búsqueda léxica BM25 top-50] ← recall alto, precisión baja
   ↓
[Fusión RRF] → top-50 candidatos
   ↓
[Reranker cross-encoder] → top-5 finales con precisión milimétrica
   ↓
[LLM]
```

El reranker (cross-encoder tipo Cohere `/v1/rerank`, ColBERT, Jina, BGE-reranker) **re-scora cada documento candidato contra la query** usando un modelo que ve ambos a la vez (no embeddings precomputados). Es **el paso que más sube la precisión** del RAG (a cambio de +200-400ms latencia y coste API).

**Estado real de GratiaMesh** (jun 2026):

| Capa | Estado | Detalle |
|------|--------|---------|
| **Interfaz `Reranker`** | ✅ implementado | `gratia-backend/internal/retrieval/reranker.go` define `type Reranker interface { Rerank(ctx, query, docs, topN) ([]Scored, error) }` |
| **`NoopReranker`** | ✅ implementado | devuelve docs tal cual (trunca a topN). Tests cubren 3 casos (trunca, devuelve all, topN ≤ 0) |
| **`CohereReranker`** | ✅ implementado | `gratia-backend/internal/llmgateway/reranker_cohere.go` con `NewCohereRerankerFromEnv()` y `NewCohereRerankerForTest()`. Cuando falta `COHERE_API_KEY`, devuelve `NoopReranker{}` |
| **Tests Cohere** | ✅ 5 tests | no-key fallback, request/response roundtrip con httptest, 401, empty docs, malformed JSON |
| **Métricas** | ✅ | `rag_reranker_requests_total`, `rag_reranker_errors_total`, `rag_reranker_degraded_total` en `/metrics` |
| **Wiring en `BuildRetriever`** | 🟡 **NO HECHO** | El `EinoHybridRetriever` en `internal/retrieval/eino_adapter.go` tiene un campo `reranker Reranker` pero está `nil` por default |
| **Pool de candidatos ampliado** | 🟡 **NO HECHO** | Hoy top-20 → rerank → top-5. Debería ser top-50 → rerank → top-5 según `RAG_ARCHITECTURES_ANALYSIS.md` |
| **Demás providers** (Jina, BGE-reranker, ColBERT local) | ❌ no implementados | |

**Por qué no está verde** (en orden de prioridad):

1. **Decisión de scope**: la Fase 2 (commit `a60bcba0`) decidió "stub + métricas + precision@k helpers" como entregable, dejando el wiring para Fase 3. Esto fue explícito y consciente — el PR documenta el TODO.
2. **Dependencia de `BuildRetriever`**: el wiring requiere refactorizar `internal/retrieval/eino_adapter.go` para que `New(...)` acepte un `Reranker` opcional y lo use solo si se setea. Cambio de 30-50 líneas + tests, pero hay que decidir dónde se setea (config global, per-agent, per-knowledge). Esto requiere decisión de diseño.
3. **Riesgo de regresión**: el wiring cambia el comportamiento del retrieval. Si está mal, puede degradar la calidad del RAG en lugar de mejorarla. Por eso el equipo lo dejó para después de tener métricas y precision@k que permitan medir el impacto.
4. **Costo**: el reranker Cohere cuesta dinero. Sin haber wireado, no se sabe si vale la pena. Con métricas `rag_reranker_degraded_total` se puede medir el fallback.

**Cómo se cierra el gap** (3-5 días, una vez aprobado):

1. **Decisión de diseño**: ¿`Reranker` por-agent, por-knowledge, o global?
2. **Refactor `eino_adapter.go`**: añadir `WithReranker(r Reranker) Option`; si está set, ampliar pool a `min(topK*5, 100)`, llamar `Rerank(ctx, q, candidates, topK)`, devolver resultado.
3. **Test E2E con precision@k**: `Retieval` con reranker Cohere vs sin reranker. Umbral: reranker debe mejorar precision@5 ≥ 10% en test set.
4. **Wirear en `BuildRetriever` (server startup)**: leer `COHERE_API_KEY` del env, si existe → `NewCohereRerankerFromEnv()` → inyectar al retriever. Si no, `nil` → comportamiento actual.
5. **Documentar en README** que el reranker es opt-in via env var.

**Cuándo**: tras mergear `feat/rag-fase2-adk-streaming` a `main`, abrir un PR `feat/reranker-wiring` con los 5 puntos. Esfuerzo: 3-5 días.

**Veredicto**: la respuesta corta a tu pregunta es: **"GratiaMesh tiene el reranker al 70% — el stub funciona, los tests pasan, las métricas están, pero el wiring en el flujo principal del retrieval no se ha hecho todavía"**. Es un gap explícito y conocido. No es bug; es feature planeado.

---

## 12. Matriz estratégica revisada — qué cubre cada punto para GratiaMesh

| Punto | Status | Próximo paso |
|-------|--------|--------------|
| **Dify Sandbox** | documentado | Implementar V1 (4-6 sem Q1 2027) |
| **SSRF Proxy** | documentado | Incluir en sandbox V1 (1 sem extra) |
| **Chunking strategies** | T-extra-1 a T-extra-6 | Q4 2026 (4-5 sem) |
| **Versionado de agents** | investigación | 2-3 sem Q1 2027 |
| **MCP server** | investigación | 2-3 sem Q4 2026 |
| **Marketplace público** | investigación (opción C) | 2-3 sem Q1 2027 |
| **Multi-tenant / workspaces** | implícito en multi-tenant PG | construir si SaaS futuro |
| **RBAC + Keycloak (OIDC)** | investigación | OIDC 2-3 sem Q4 2026 |
| **SOC2 / ISO27001** | investigación | corto plazo 1-2 meses + medio plazo 6-12 meses |
| **Vector store providers** | investigación | Qdrant 2-3 sem si surge demanda |
| **Citation/attribution** | parcial | 1-2 sem Q4 2026 |
| **Parent-child retrieval** | no iniciado | 1.5 sem Q4 2026 (junto con chunker) |
| **Retrieval testing tool** | no iniciado | 1-2 sem Q4 2026 |
| **Agentic RAG** | parcial (Eino ADK) | 8-14 sem Q1-Q2 2027 |
| **Ecosistemas de tools** | investigación | 6-8 sem Q3-Q4 2026 |

**Cuándo** se aplican todos estos items a `TODO.md` con prioridad explícita se detalla en la próxima sección.

---

## 13. Fuentes y referencias

- `https://github.com/langgenius/dify` (147k stars, 1,364 contribuidores, 11,378 commits, 165 releases, v1.15.0)
- `https://dify.ai/` (overview, casos Volvo/Ricoh/Assessment Co.)
- `https://dify.ai/pricing` (planes Cloud y self-hosted)
- `https://docs.dify.ai/en/self-host/deploy/quick-start/docker-compose` (stack: api, worker, web, plugin_daemon, sandbox, ssrf_proxy, redis, postgres, weaviate, nginx)
- `https://docs.dify.ai/en/use-dify/knowledge/readme` (Knowledge/RAG)
- `https://dify.ai/blog/agentic-rag-smarter-retrieval-with-autonomous-reasoning` (Agentic RAG, enero 2026)
- `https://github.com/langgenius/dify/blob/main/LICENSE` (Apache 2.0 con restricciones multi-tenant)
- `https://github.com/langgenius/dify/discussions/32254` (Community vs Premium vs Enterprise)
- `https://checkthat.ai/brands/dify/pricing` (estimación $24-180/mes infra mínima self-hosted)
- `https://www.getdynamiq.ai/post/best-dify-alternatives-for-ai-workflow-automation` (alternatives overview)
- `https://www.reddit.com/r/n8n/comments/1q1dgg3/can_anyone_compare_n8n_vs_langflow_vs_dify_vs/` (comparativa Dify vs Flowise vs n8n vs Langflow)
- `https://medium.com/iris-by-argon-co/a-review-of-low-code-ai-agents-development-platforms-f68e837af190` (Dify vs Flowise vs Langflow)
- `https://roadmap.dify.ai/en/roadmap` (roadmap oficial Dify: 2 Planned + 8 In Progress + 35 Completed)
- `https://dify.ai/blog/difysandbox-goes-open-source-secure-execution-of-code` (DifySandbox internals: seccomp, chroot, single-container multi-task)
- `https://github.com/langgenius/dify-sandbox` (DifySandbox repo, Apache-2.0)
- `https://docs.dify.ai/en/cloud/use-dify/knowledge/create-knowledge/chunking-and-cleaning-text` (General + Parent-child chunking strategies)
- `https://dify.ai/blog/introducing-parent-child-retrieval-for-enhanced-knowledge` (Parent-child retrieval v0.15.0)
- `https://docs.dify.ai/en/cloud/use-dify/build/version-control` (Version control de apps: draft, latest, history, restore)
- `https://docs.dify.ai/en/use-dify/knowledge/test-retrieval` (Retrieval testing tool UI)
- `https://github.com/langgenius/dify/issues/25801` (SSRF proxy Squid default config)
- `https://docs.dify.ai/en/self-host/deploy/configuration/environments` (SSRF protection environment vars)
- `https://dify.ai/blog/dify-agent-node-introduction-when-workflows-learn-autonomous-reasoning` (Agent Node y Agentic RAG)
- `https://www.trycomp.ai/` y `https://www.helpnetsecurity.com/2026/04/07/comp-ai-open-source-compliance-platform/` (Comp AI — OSS para automatizar evidencia SOC2/ISO27001)
- `https://www.keycloak.org/2025/05/fgap-kc-26-2` (Keycloak 26.2 Fine-Grained Admin Permissions V2)
- `https://embesozzi.medium.com/keycloak-integration-with-openfga-based-on-zanzibar-for-fine-grained-authorization-at-scale-d3376de00f9a` (Keycloak + OpenFGA / Zanzibar)
- `https://sprinto.com/blog/soc-2-requirements/` (SOC2 Trust Services Criteria overview)

### Documentos internos de referencia

- `AGENTS.md` — arquitectura, stack, comandos
- `ARCHITECTURE.md` — decisiones técnicas
- `STATUS.md` — estado actual de features
- `docs/OPEN_SOURCE_STRATEGY.md` — estrategia OSS de GratiaMesh
- `docs/GRAPH_MEMORY_PLAN.md` — Fase 4 (graph memory + extracción + búsqueda semántica)
- `docs/DUCKDB_OPPORTUNITIES.md` — análisis de DuckDB como capa adyacente OLAP
- `docs/RAG_ARCHITECTURES_ANALYSIS.md` — comparativa arquitectónica RAG
