# Estrategia Open Source — GratiaMesh

Este documento define el modelo comercial y de licencia de GratiaMesh (Go + Bifrost + PostgreSQL): **producto lo más abierto posible** + **ingresos por servicios** (instalación, implementación, soporte, operación). Es la referencia para GTM, licencias y contribuciones.

**Producto en alcance:** este repositorio (plataforma Go en la raíz). La línea Python está **archivada** en [`legacy/python-v1/`](../legacy/python-v1/) y no forma parte de releases públicos.

**North star de licencia (2026-07-20):** no *capamos* funcionalidades en el binario para monetizar. Quien clona el repo puede construir y operar el mismo software. Cobramos por **hacer que funcione en su organización** (consultoría, instalación, hardening, IdP/ENS, casos de uso) y, si aplica, por **soporte SLA** o **hosted gestionado**.

**North star de producto:** plataforma **generosa y auto-hospedable** de **contexto gobernado** — gateway LLM, RAG trazable, agentes con guardrails y FinOps nativo. Madurez prometida: **L1 → L2** — ver `PRODUCT_STRATEGY.md` (privado) §3.1 (privado). Complementario a IDP/ADP (§3.2–3.3). En lenguaje org (privado §3.4): el OSS habilita **adopción** (hub); los **servicios / packs UC** activan **fluidez** (spokes).

**Token rationing, not tokenmaxxing:** sin planes “tokens ilimitados”. Cuotas enforced, atribución por agente/sesión, kill-switch, camino a pause-for-approval (HITL al umbral), AI-Lite layer (format conversion / OCR tabular / formateo → script/parser, no LLM upstream). KPI = ROI por agente.

**The harness is the hard work:** el agente (prompt/Markdown) es commodity; el valor OSS+servicios es sandbox, policy, audit y FinOps en producción — complementario a IDP/ADP de delivery (Harness/GitHub/GitLab), no sustituto.

**Motor fino, presets generosos:** pocos mecanismos en código; packs en [`presets/education/`](../presets/education/) y enterprise.

---

## 0.5 Principio de posicionamiento: *experience first*

> "You've got to start with the customer experience and work backwards to the technology. You can't start with the technology and try to figure out where you're going to try and sell it." — Steve Jobs, WWDC 1997.

**Regla del repo:** el roadmap, la landing y el GTM **empiezan por la experiencia** que vive un usuario concreto y **descienden** a la tecnología que la sostiene. Nunca al revés: la tecnología (Go, PostgreSQL único, Bifrost, pgvector/RRF, sandboxes) **no es la tesis de venta**, es la **garantía** de que la experiencia prometida es real y soberana.

**Por qué encaja en GratiaMesh:** "contexto gobernado" es una *experiencia* que se siente — el agente responde bien, cita sus fuentes y gasta dentro de presupuesto —, no una feature que se liste. La tecnología se construye y se comunica solo si sostiene una de las experiencias heroicas de los públicos objetivo:

| Experiencia del usuario (el "porqué") | Tecnología que la sostiene (el "cómo") | Estado en repo |
|----------------------------------------|----------------------------------------|----------------|
| "Publico el conocimiento de mi equipo y el agente responde con citas verificables" | RAG híbrido (pgvector + pg_trgm + RRF) + `require_rag_citation` | ✅ |
| "Controlo cuánto gasta cada agente y quién lo usa, sin sorpresas en la factura" | FinOps: `token_quota`, `agents.run_budget`, `usage_log` por agente/usuario | ✅ |
| "Pruebo un agente contra un dataset antes de llevarlo a producción" | Agent/Model evaluation: suites, judges, runs async, soft gate — **mismo runtime** que producción (no un eval desacoplado) | ✅ MVP · GTM: [`GTM_POSITIONING.md`](GTM_POSITIONING.md) |
| "En 30 minutos tengo GratiaMesh corriendo en mi máquina sin clonar el repo" | `deploy/compose` + `install-compose.sh` + wizard (P0/P1) | 📋 [`PLAN_ADOPTION_ONE_COMMAND.md`](PLAN_ADOPTION_ONE_COMMAND.md) |
| "Un copiloto administra la plataforma, no solo chatea" | `gratia-assistant` + tools `tool_type=platform` (`gm_*`) + `audit_events` | ✅ |
| "Despliego en mi propio entorno sin depender de una nube ajena" | Self-host k3s-dev + plan bare-metal/binario (P0) | ⏳ |
| "Integro mis herramientas actuales como fuentes" | Conectores knowledge: files/s3/drive/git/web/rss/graph/microsoft365 | ✅ |

**Aplicación práctica (checklist para features y copy):**

1. **Cada feature del roadmap existe solo si sostiene una experiencia concreta** de un público (docente activo, CISO con evidencia, equipo de plataforma con control de gasto). Si una capacidad no traza a ninguna experiencia, se difiere.
2. **La tecnología se comunica como garantía, no como tesis.** En la landing y el pitch: primero el momento de uso, luego la arquitectura que lo hace posible (un solo PostgreSQL, un binario de ~25 MB, sin Redis) como *prueba* de soberanía y operación ligera.
3. **El riesgo al aplicar la cita mal:** "empezar por la tecnología" es el anti-patrón que ya heredamos en parte (Bifrost, graph memory o sandboxes pueden *buscar mercado*). El filtro §0.5 se usa también para **parar** — no para justificar construcción.
4. **Adopción ≠ fluidez:** en la fase de adopción (hub OSS) la experiencia vendida es *"controlo mi contexto"*; en la fase de fluidez (servicios/UC) es *"alguien responsable lo mantiene"*. El OSS máximo (Apache-2.0, sin feature-gating) sirve a ambas: baja la barrera de adopción y genera la confianza que paga los servicios.

---

## 0. Marco ético-operativo — IA centrada en la persona

Principios de **IA responsable** que ordenan roadmap, GTM y segmentación (ver [`PUBLIC_ROADMAP.md`](../PUBLIC_ROADMAP.md); backlog detallado en `docs/private/TODO.md`, privado). Marco **laico y operativo**. Detalle: [`ETHICAL_USE.md`](ETHICAL_USE.md).

| Principio | Implicación en GratiaMesh |
|-----------|---------------------------|
| Construcción compartida (no monopolio) | Self-host, responsabilidad distribuida; no nube única obligatoria |
| Soberanía y acceso equitativo | Apache-2.0, Bifrost multi-proveedor, datos en PG del cliente |
| IA ≠ juicio humano | HITL, límites del LLM documentados; sin decisiones críticas opacas |
| IA no neutral | Guardrails configurables por institución ([`GUARDRAILS_RULES.md`](GUARDRAILS_RULES.md)) |
| Ética participativa | Políticas exportables; gobernanza comunitaria OSS (DCO, issues) |
| Anti-lock-in y usos responsables | Sin dependencia de un solo vendor; sin usos bélicos/autónomos letales |
| Custodia de la persona | Segmento prioritario: educación, ONG, PYME ([`EDUCATION_QUICKSTART.md`](EDUCATION_QUICKSTART.md)) |

**Pregunta filtro:** *¿Este entregable hace el despliegue más humano, más participativo y menos dependiente de un monopolio?*

**Pregunta filtro de licencia:** *¿Estamos cobrando por valor humano (instalación, diseño, responsabilidad) o por *esconder* código que el cliente ya necesita?*

---

## 1. Modelo comercial: Open Max + Servicios (recomendado)

| Capa | Qué es | Licencia / contrato | Precio |
|------|--------|---------------------|--------|
| **Software (producto)** | Plataforma Go + UI + migraciones + presets + docs de producto | **Apache-2.0** | **€0** |
| **Comunidad** | Issues, PRs, CI público, runbooks base | Apache-2.0 / comunidad | **€0** |
| **Servicios profesionales** | Instalación, hardening, IdP, UC-01/02, ARS workshop, migración datos | SOW / proyecto | **Pago** |
| **Soporte** | SLA L2/L3, ventanas de respuesta, escalado a mantenedores | Contrato anual | **Pago** |
| **Managed (opcional)** | Hosting operado, backups, upgrades, observabilidad | Suscripción | **Pago** |
| **Marca** | Nombre **GratiaMesh**; “deployment certificado” | Trademark | Uso restringido (forks sin marca oficial) |

### 1.1 Principio: no feature-gate

| Hacer | No hacer |
|-------|----------|
| Publicar en Apache-2.0 lo que el repo implemente (incluido SSO, multi-tenant, motor OWL/SHACL cuando exista) | Build tag `enterprise` que quite features del binario público |
| Monetizar **tiempo experto**, riesgo operativo y **evidencia** (talleres ENS, informes firmados) | Vender “la misma feature” detrás de licencia comercial |
| Ofrecer packs de servicio por público (educación, regulado, integrador) | Capar cuotas, RAG o agentes en OSS “para que compren Enterprise” |
| Hosted como *conveniencia* (mismo software) | Forzar SaaS para features básicas |

**Legacy (superseded 2026-07-20):** el modelo *Open Core clásico* (Core OSS L1–L5 + **licencia Enterprise** que reservaba SSO/OWL/HA/multi-tenant) queda **descartado como estrategia de producto**. La matriz antigua “Core vs Enterprise *edition*” se reinterpreta como **software abierto vs oferta de servicios** (§3).

### 1.2 Por qué sigue siendo sostenible

En sectores regulados (CISO/GRC) no pagan por *compilar código*: pagan por **alguien responsable** de instalación, IdP, evidencias ENS, ARS pre-go-live y soporte cuando falla a las 3am. El OSS máximo **aumenta** confianza y embudo; el margen está en el proyecto y el SLA, no en un candado de features.

**Riesgo aceptado:** un integrador puede desplegar solo. Mitigación: marca, certificación partner, calidad de docs, velocidad de soporte, y profundidad en UC (presets + playbooks de servicio).

### 1.3 Segmento prioritario OSS: educación, ONG y PYME

| Necesidad | Abierto / gratis | Pagado (opcional) |
|-----------|------------------|-------------------|
| Despliegue soberano | `make dev`, Compose/k3s-dev, presets educación | Taller instalación in-situ / hardening |
| Aula con citas y cuotas | Guardrails + `usage_log` (roadmap G0–G2) | Diseño pedagógico + formación docentes |
| Alfabetización IA | Skills + docs + ETHICAL_USE | Curso empaquetado impartido |
| ENS / campus SSO | Código OIDC/RBAC cuando esté en repo | Integración Keycloak + informe compliance |

---

## 2. Stack y narrativa pública

- **Plataforma Go** (monorepo): pods **api** (~25 MB distroless) con REST `/api/v1`, inferencia `/v1/chat/completions` (OpenAI-compatible), orquestación **eino**, UI Astro embebida; pods **worker** para jobs background e ingest.
- **Bifrost OSS:** gateway LLM con PostgreSQL compartido.
- **PostgreSQL 18:** datos, pgvector, pg_trgm (RRF), cola, DLQ (pin `pgvector/pgvector:0.8.6-pg18`; ver [`PLAN_POSTGRES_18.md`](PLAN_POSTGRES_18.md)).
- **Apache Tika:** extracción de documentos (opcional; extracción interna en worker).
- **Despliegue típico:** api + worker + bifrost + postgres + tika + seaweedfs (+ sandboxes MCP bajo demanda).

Quickstart: ver `README.md` / `deploy/k3s-dev` → `make dev`.

---

## 3. Capas L1–L7: qué es gratis/abierto vs qué se cobra

Las capas describen **capacidades de producto**. Columna **Software** = disponible en el repo (Apache-2.0) cuando esté implementado. Columna **Servicio asociado** = lo que suele facturarse sin cerrar el código.

| Capa | Capacidades | Software (Apache-2.0) | Servicio asociado (pago) |
|------|-------------|----------------------|---------------------------|
| **L1 Plataforma** | Migraciones, health, OpenAPI, jobs, DLQ, métricas | Binario, Compose/k3s, runbooks `OPERATIONS.md` | Install prod, HA/DR design, backups gestionados, hardening imágenes, on-call |
| **L2 Inferencia** | Bifrost, `/v1`, catálogo LLM, rate limit, providers | Completo en Core | Diseño de routing/failover, FinOps workshop, keys/vault, **AI-Lite / no-LLM shortcut** (routing policy en `BuildToolset`) |
| **L3 Datos** | Datasources, probe, catálogo | CRUD + probe + conectores del repo | Conectores a medida, rotación secretos, aislamiento org |
| **L4 Conocimiento** | Knowledge, Tika, hybrid RAG, reindex | Ingestión, chunking, embeddings, búsqueda | Corpus golden, chunking tuning, clasificación PII operativa, **cost attribution por knowledge/equipo** |
| **L5 Orquestación** | Agents, chat SSE, hooks, supervisor/chain | CRUD agents, RAG modes, streaming, memoria PG | Diseño UC-01/02, prompts, evaluación ARS asistida |
| **L6 Gobernanza** | Auditoría, RBAC/OIDC, cuotas, guardrails, OWL | **Todo el código en repo** (OIDC, multi-tenant, OWL/SHACL cuando existan) | Integración IdP, políticas institucionales, **informe ENS**, auditoría acompañada |
| **L7 Experiencia** | Admin UI Astro | UI completa del repo, presets, dashboard | White-label/branding bajo contrato, formación admin, SSO UX |

### 3.1 Matriz por público

| Público | Usa gratis / abierto | Suele contratar |
|---------|----------------------|-----------------|
| **Comunidad / hobby** | Clone, `make dev`, presets, issues | — |
| **Educación / ONG / PYME** | Mismo software + EDUCATION_QUICKSTART | Taller 1–2 días, cuotas pedagógicas, formación |
| **Platform IA (empresa)** | Piloto self-host UC-01 | Implementación UC, IdP, FinOps G1.6, ARS go-live |
| **CISO / GRC** | Código + docs compliance base | Evidencias ENS, pen-test acompañado, runbooks firmados |
| **Integrador / partner** | Mismo binario para reventa de *servicio* | Certificación partner, deal registration, soporte backline |
| **Cliente managed** | — (consume SaaS/ops) | Suscripción hosting + SLA |

### 3.2 Priorización producto (independiente de licencia)

P0 guardrails + metadatos → P1 UC-01/UC-02 + ARS → P2 OIDC/compliance **en el mismo árbol OSS** → amplitud en `TODO_DEFERRED.md` (privado) (privado).

---

## 4. Frontera OWL y gobierno semántico

Basado en [`OWL.md`](OWL.md). OWL no sustituye la DB ni el LLM; es capa de significado y reglas.

### 4.1 En el software (OSS)

| Entregable | Descripción |
|------------|-------------|
| Ontología `gm:` publicada | Clases/relaciones documentadas en repo |
| Metadatos en API | `containsPII`, clasificación, owner, retención; en Gold: `kind`, `grain`, `formula` |
| Reglas ejecutables | Validación simple → motor SHACL/SWRL **cuando se implemente, en Apache-2.0** |
| Auditoría | Eventos de acceso/denegación; enriquecer con “regla aplicada” en el mismo producto |

### 4.2 En la oferta de servicios (pago)

| Entregable | Descripción |
|------------|-------------|
| Taller + informe ENS | Evidencias exportables firmadas por el proveedor de servicio |
| Diseño de políticas institucionales | Traducir reglamento interno → rules YAML / ontología |
| Soberanía operativa | Diseño regiones/modelos + runbooks; el código de enforcement sigue en OSS |
| Data products gobernados (proyecto) | Modelado, publicación, herencia de políticas *como trabajo de implementación* |
| Taller de definiciones canónicas | Acordar los ~10 conceptos que el negocio opera (quién own *revenue* / *churn* / *cliente activo*); traducir a filas Gold + `owner_function`. El software no sustituye esa pelea — ver [`OWL.md`](OWL.md) §10.3 |

### 4.3 Implementación en código

- Paquete previsto `internal/ontology` / governance en el codebase público.
- **No** usar `//go:build enterprise` para ocultar features. Si hace falta build opcional, que sea *modular* (menos deps), no *comercial*.

---

## 5. Dependencias upstream y marca

| Componente | Licencia típica | Rol |
|------------|-----------------|-----|
| Bifrost | OSS (ver upstream) | Gateway LLM |
| eino, Chi, pgx | Permisivas | Runtime |
| Apache Tika | Apache-2.0 | Extracción |

**Marca:** **GratiaMesh** es marca del proyecto; forks deben distinguirse ([`SECURITY.md`](../SECURITY.md)). No presentar un fork como “GratiaMesh certificado” sin acuerdo.

**Mantenimiento:** issues/CVEs del producto en este repo; Bifrost según upstream.

---

## 6. Contribuciones y gobernanza del repo

- Licencia: [`LICENSE`](../LICENSE) (Apache-2.0).
- Contribuir: [`CONTRIBUTING.md`](CONTRIBUTING.md) + DCO (`Signed-off-by:`).
- Seguridad: [`SECURITY.md`](../SECURITY.md).

---

## 7. Enlaces GTM

| Documento | Uso |
|-----------|-----|
| `PRODUCT_STRATEGY.md` (privado) | North star, madurez L1–L2, adopción→fluidez / hub-spoke §3.4, ICP (privado) |
| `PLAN_USE_CASES.md` (privado) | UC-01 / UC-02 — spokes (privado) |
| `informe-go-to-market-gratiamesh-paridad-sofia.md` (privado) | Escenarios comerciales · mensajería *adoption ≠ fluency* (privado) |

| | Software OSS | Con servicios | DIY multi-servicio |
|--|--------------|---------------|-------------------|
| Contenedores típicos | 4 | 4 + ops | 6–10+ |
| Time-to-piloto | Días (self) | Días + acompañamiento | Meses |
| Gobierno ENS | Código + docs | + informe y responsabilidad | A medida |

**Mensaje comercial:** *“Todo el producto es abierto. Pagáis por instalarlo bien, gobernarlo y mantenerlo — no por desbloquear botones.”* OSS = adopción (hub); servicios = fluidez (spokes / UC).

---

## 8. Implementación ética y gobernanza operativa

| Entregable | Descripción |
|------------|-------------|
| [`ETHICAL_USE.md`](ETHICAL_USE.md) | Uso responsable |
| [`GUARDRAILS_RULES.md`](GUARDRAILS_RULES.md) | Rules exportables |
| [`EDUCATION_QUICKSTART.md`](EDUCATION_QUICKSTART.md) | Centros educativos / ONG |
| [`presets/education/`](../presets/education/) | Packs tutor / alfabetización |
| [ARS](AGENT_RELIABILITY_SCORE_METODOLOGIA_GRATIAMESH.md) | Confiabilidad pre-producción |
| Telemetría | Opt-in; sin exfiltración obligatoria |

---

## 9. Checklist de publicación OSS

1. [x] `LICENSE` + `SECURITY.md` en la raíz
2. [x] README raíz = producto Go; Python en `legacy/python-v1/`
3. [ ] CI público: `make test`, `make lint`, imagen Docker
4. [ ] Backlog: etiquetas `software` / `services` (sustituye `core` / `enterprise` *edition*)
5. [ ] Release semver: notas de **producto** + catálogo de **packs de servicio** (no “edition Enterprise”)
6. [x] Estrategia Open Max + Servicios documentada (esta revisión)

### 9.1 Decisión grill GTM 2026-08-20 — separación público/privado

> El repo público lleva **solo narrativa + código**. La estrategia comercial y los planes de cliente viven en una **carpeta no trackeada** (fuera del repo público), hasta que la investigación de mercado valide el mensaje.

**Público (trackeado):** README, ARCHITECTURE, STATUS, SECURITY, CONTRIBUTING, LICENSE, `OPEN_SOURCE_STRATEGY.md`, código Go + frontend + deploy.

**Privado (no trackeado, no se publica):** `docs/private/` — `informe-go-to-market…`, `PRODUCT_STRATEGY.md`, `PLAN_USE_CASES.md`, `PLAN_MURCIA_AGENT_TOOLS.md`, `TODO.md`, `TODO_DEFERRED.md`, `TODO_INVESTIGATIONS/*`. El roadmap público se resume en [`PUBLIC_ROADMAP.md`](../PUBLIC_ROADMAP.md) sin fechas ni pricing.

**Pendiente antes de publicar:**
- Purgar ZIPs de mockups de la historia de git (`stitch_gratiamesh_unified_ai_runtime*.zip`, añadidos en `205f35f6`, mayo) → `.git` hoy 448 MB.
- Reubicar docs privados a carpeta no trackeada y ajustar referencias cruzadas (README, AGENTS.md, presets).
- Decidir si Murcia se menciona públicamente (anonimizado como "caso sector público" mientras no haya autorización del ayuntamiento).

---

## 10. Catálogo orientativo de packs de servicio

> No son SKUs de licencia de software. Son ejemplos de SOW para venta consultiva.

| Pack | Público | Incluye (ejemplos) |
|------|---------|-------------------|
| **Install & Harden** | PYME / educación | Prod Compose/k8s, TLS, secrets, backup smoke |
| **UC-01 Internal Help** | Platform IA | Knowledge pack, agente, citas, FinOps G1, ARS checklist |
| **Contract / Policy Assistant** | Legal / GRC / Platform IA | SOW sobre UC-01: intake docs → RAG con citas → checklist de compliance configurable + chat; **no** CLM enterprise completo (versioning comercial, BI vs SLA) |
| **UC-02 Tutor** | Educación / ONG | Presets, cuotas, formación docentes |
| **IdP & Access** | Empresa | OIDC/Keycloak, roles, API keys governance |
| **ENS / Compliance** | Regulado | Mapeo controles, evidencias, informe |
| **Support L2/L3** | Prod | SLA, canal, escalado |
| **Managed GratiaMesh** | Sin ops propias | Hosting + upgrades + observabilidad |
