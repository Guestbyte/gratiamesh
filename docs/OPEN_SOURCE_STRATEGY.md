# Estrategia Open Source — GratiaMesh

Este documento define el modelo **Open Core** para GratiaMesh (Go + Bifrost + PostgreSQL), la repartición **Core (OSS)** vs **Enterprise**, y la frontera de gobierno semántico (OWL). Es la referencia para GTM, licencias y contribuciones.

**Producto en alcance:** este repositorio (monolito Go en la raíz). La línea Python está **archivada** en [`legacy/python-v1/`](../legacy/python-v1/) y no forma parte de releases OSS públicos.

**North star:** GratiaMesh Core es una plataforma **generosa y auto-hospedable** de **contexto gobernado** — gateway LLM, RAG trazable, agentes con guardrails y FinOps nativo (stack puntero sin lock-in de nube propietaria), manteniendo Open Core comercialmente sostenible. **Enterprise** cubre custodia institucional regulada (ENS, SSO, OWL completo, HA).

**Premisa de producto:** mesh enterprise en un monolito operable (4 contenedores, `make dev` en minutos). **Profundidad en casos de uso** (UC-01 conocimiento interno, UC-02 educación) antes que amplitud de catálogo de tools/agentes. Ver [`PRODUCT_STRATEGY.md`](PRODUCT_STRATEGY.md) y [`PLAN_USE_CASES.md`](PLAN_USE_CASES.md). La paridad con otras plataformas multi-servicio es solo **benchmark interno** de madurez.

**Motor fino, presets generosos:** pocos mecanismos en código (guardrails, tools, skills, import/export de políticas); despliegues educativos y ONG usan packs en [`presets/education/`](../presets/education/).

---

## 0. Marco ético-operativo — IA centrada en la persona

Principios de **IA responsable** que ordenan roadmap, GTM y segmentación (ver [`TODO.md`](../TODO.md)). Marco **laico y operativo**, alineado con buenas prácticas habituales (dignidad humana, transparencia, soberanía de datos, no concentración del poder). Detalle de uso: [`ETHICAL_USE.md`](ETHICAL_USE.md).

| Principio | Implicación en GratiaMesh |
|-----------|---------------------------|
| Construcción compartida (no monopolio) | Self-host, responsabilidad distribuida; no nube única obligatoria |
| Soberanía y acceso equitativo | Apache-2.0, Bifrost multi-proveedor, datos en PG del cliente |
| IA ≠ juicio humano | HITL, límites del LLM documentados; sin decisiones críticas opacas |
| IA no neutral | Guardrails configurables por institución ([`GUARDRAILS_RULES.md`](GUARDRAILS_RULES.md)) |
| Ética participativa | Políticas exportables; gobernanza comunitaria OSS (DCO, issues) |
| Anti-lock-in y usos responsables | Sin dependencia de un solo vendor; sin usos bélicos/autónomos letales en el producto |
| Custodia de la persona | Segmento prioritario: educación, ONG, PYME ([`EDUCATION_QUICKSTART.md`](EDUCATION_QUICKSTART.md)) |

**Pregunta filtro:** *¿Este entregable hace el despliegue más humano, más participativo y menos dependiente de un monopolio?*

---

## 1. Modelo comercial: Open Core (recomendado)

| Edición | Licencia | Audiencia |
|---------|----------|-----------|
| **GratiaMesh Core** | Apache-2.0 (código en la raíz del repo) | Equipos de plataforma, integradores, comunidad |
| **GratiaMesh Enterprise** | Licencia comercial + soporte | Producción regulada, multi-tenant, ENS, SSO federado, HA |

**Ingresos previstos:** licencia Enterprise, soporte L2/L3, servicios profesionales (IdP, ENS), despliegue gestionado opcional.

**Alternativa no recomendada:** OSS completo de todo el árbol v2 — reduce el upsell en sectores regulados (CISO/GRC pagan por evidencia y responsabilidad, no solo por compilar código).

### 1.1 Segmento prioritario OSS: educación, ONG y PYME

**Primer público del Core generoso:** centros formativos, ONG y PYME que necesitan IA útil **sin entregar datos ni discernimiento a un hiperescalador**.

| Necesidad | Core (OSS) | Enterprise |
|-----------|------------|------------|
| Despliegue soberano en 48h | `make dev`, presets `presets/education/` | + SSO, ENS, HA |
| Aula con citas y cuotas | Guardrails + `usage_log` (roadmap G0–G2 en TODO) | Auditoría con regla aplicada |
| Alfabetización IA | Skills + docs | Informes compliance |

Enterprise = custodia institucional cuando CISO/ENS lo exija; no es prerequisito para el primer taller con RAG.

---

## 2. Stack y narrativa pública

- **Binario Go** (~25MB): API REST `/api/v1`, inferencia `/v1/chat/completions` (OpenAI-compatible), orquestación **eino**, jobs **River**, UI Astro embebida.
- **Bifrost OSS:** gateway LLM con PostgreSQL compartido; reconciliación declarativa de providers.
- **PostgreSQL 17:** datos, pgvector, pg_trgm (RRF), cola River, DLQ.
- **Apache Tika:** extracción de documentos.
- **Despliegue:** 4 contenedores (`gratia`, `bifrost`, `postgres`, `tika`) — ver [`docker-compose.yml`](../docker-compose.yml).

Quickstart: `cp .env.example .env && make secrets-init && make dev` → http://localhost:8080 y http://localhost:8080/docs (OpenAPI).

---

## 3. Capas L1–L7: matriz Core vs Enterprise

Las capas describen **capacidades de producto** (paridad mesh enterprise asumida). La columna Core indica qué se publica bajo Apache-2.0; Enterprise, qué requiere contrato.

| Capa | Capacidades | Principio ético | GratiaMesh Core (OSS) | GratiaMesh Enterprise |
|------|-------------|-----------------|----------------------|------------------------|
| **L1 Plataforma** | Migraciones PG, health, version, OpenAPI, Compose, River, DLQ admin | Subsidiariedad, eficiencia | Binario, `make dev`, métricas Prometheus/OTel opt-in, runbooks en `docs/OPERATIONS.md` | HA activo-activo, DR, backups gestionados, hardening de imágenes, SLA 24×7 |
| **L2 Inferencia** | Bifrost, `/v1/chat/completions`, catálogo LLM, rate limit, reconciliación providers | Anti-monopolio | Completo | `model_access` ABAC avanzado, políticas por región/soberanía de modelo |
| **L3 Datos** | Datasources (SQL, Git, S3, SMB, SharePoint, Drive), probe, import/export catálogo | Bien común de datos | CRUD + probe + import (community) | Conectores certificados, rotación de secretos, aislamiento por tenant |
| **L4 Conocimiento** | Knowledge, upload, Tika, pgvector, búsqueda híbrida RRF, reindex, data retrievers | Verdad y trazabilidad | Ingestión, chunking, embeddings, búsqueda, reindex | Data products versionados, clasificación PII, masking declarativo, linaje ENS |

Roadmap detallado de conectores (file-like vs record-like, fases, web crawl): [`KNOWLEDGE_SOURCES_PLAN.md`](KNOWLEDGE_SOURCES_PLAN.md).

| **L5 Orquestación** | Agents (eino), chat/sesiones SSE, hooks/cron, routers | Prudencia | CRUD agents, RAG, streaming, hooks River, memoria en PG | Supervisores multi-agent premium, marketplace de agentes curado, políticas por agente |
| **L6 Gobernanza** | Auditoría, RBAC, límites de coste/tokens | Responsabilidad y accountability | Auditoría HTTP/raw, roles user/admin, JWT local, API keys, DLQ, guardrails declarativos | OIDC/SAML (Keycloak), multi-tenant, **motor OWL/SHACL**, informes ENS, auditoría con regla aplicada |
| **L7 Experiencia** | Admin Astro embebido | Custodia de la persona | UI según [`gratia-frontend/docs/UI_PLAN.md`](../gratia-frontend/docs/UI_PLAN.md), KPIs dashboard, presets educación | White-label, SSO en UI, dashboards ARS/compliance |

### Principio de reparto

- **Core generoso (L1–L5):** adopción técnica, piloto en 48h, **contexto gobernado** (guardrails, metadatos, ARS básico, citas RAG) — credibilidad frente a DIY (LiteLLM + scripts sueltos).
- **Enterprise (L6–L7 premium + operación L1):** monetización en sectores regulados y despliegues multi-tenant/HA.

**Priorización producto (2026-07):** P0 guardrails + metadatos → P1 casos de uso UC-01/UC-02 + ARS en producto → P2 OIDC/compliance → amplitud (tools, marketplace) en [`TODO_DEFERRED.md`](TODO_DEFERRED.md).

---

## 4. Frontera OWL y gobierno semántico

Basado en [`docs/OWL.md`](../../docs/OWL.md). OWL no sustituye la base de datos ni el LLM; es **capa de significado y reglas** encima del mesh.

### 4.1 GratiaMesh Core (OSS)

| Entregable | Descripción |
|------------|-------------|
| Ontología `gm:` publicada | Clases y relaciones documentadas (`LLM`, `Agent`, `Knowledge`, `Datasource`, `DataProduct`, `Policy`, …) en repo o sitio docs |
| Metadatos en API | Campos en knowledge/datasource: `containsPII`, `SecurityLevel`, `DataClassification`, retención, owner |
| Regla mínima de referencia | Ejemplo ejecutable: si `containsPII`, exigir masking antes de exponer a agente/LLM (implementación en Core como validación simple, no motor completo) |
| Auditoría base | Eventos de acceso/denegación sin motivo semántico detallado |

### 4.2 GratiaMesh Enterprise

| Entregable | Descripción |
|------------|-------------|
| Motor SHACL/SWRL (o equivalente) | Validación y reglas operativas en rutas críticas (knowledge, agent, tool, publicación data product) |
| Auditoría enriquecida | Campo “regla/política aplicada” en cada `AuditEvent` |
| Data products gobernados | CRUD, versionado, publicación desde knowledge, herencia de políticas |
| Informes ENS | Evidencias exportables para auditoría (clasificación, acceso, retención) |
| Soberanía y regiones | Bloqueo o redirección por combinación agente + LLM + clasificación |

### 4.3 Implementación prevista en v2 (Go)

- Paquete `internal/ontology` (o `internal/governance`): carga de ontología, validación pre-handler en Chi.
- Core: tipos + validación mínima; Enterprise: build tag `//go:build enterprise` o módulo opcional — un solo repo, sin duplicar mantenimiento.

---

## 5. Dependencias upstream y marca

| Componente | Licencia típica | Rol |
|------------|-----------------|-----|
| Bifrost | OSS (ver upstream) | Gateway LLM |
| eino, Chi, River, pgx | Permisivas | Runtime mesh |
| Apache Tika | Apache-2.0 | Extracción documentos |

**Marca:** el nombre **GratiaMesh** es marca del proyecto; forks deben distinguirse según [`SECURITY.md`](../SECURITY.md) y política de trademark (no usar “GratiaMesh Enterprise” para builds no oficiales).

**Mantenimiento:** issues y CVEs del **monolito GratiaMesh** en este repositorio; bugs de Bifrost pueden escalarse a upstream cuando corresponda.

---

## 6. Contribuciones y gobernanza del repo

- Licencia: [`LICENSE`](../LICENSE) (Apache-2.0).
- Contribuir: [`docs/CONTRIBUTING.md`](CONTRIBUTING.md) + DCO (sign-off en commits: `Signed-off-by:`).
- Seguridad: [`SECURITY.md`](../SECURITY.md).

---

## 7. Enlaces GTM y comparativa DIY

| Documento | Uso |
|-----------|-----|
| [`PRODUCT_STRATEGY.md`](PRODUCT_STRATEGY.md) | North star, pilares, ICP |
| [`PLAN_USE_CASES.md`](PLAN_USE_CASES.md) | UC-01 enterprise, UC-02 educación |
| [`docs/informe-go-to-market-gratiamesh-paridad-sofia.md`](../../docs/informe-go-to-market-gratiamesh-paridad-sofia.md) | Escenarios A–D, KPIs community |
| Escenario D | Quickstart v2, Open Core, conversión a piloto enterprise |

| | Core | Enterprise | DIY multi-servicio |
|--|------|------------|-------------------|
| Contenedores típicos | 4 | + operación gestionada | 6–10+ |
| Time-to-piloto | Días | Días + compliance | Meses |
| Gobierno ENS/OWL | Metadatos + regla demo | Completo | A medida |

---

## 8. Implementación ética y gobernanza operativa

| Entregable | Descripción |
|------------|-------------|
| [`ETHICAL_USE.md`](ETHICAL_USE.md) | Uso responsable (laico): humano responsable, prohibiciones, transparencia |
| [`GUARDRAILS_RULES.md`](GUARDRAILS_RULES.md) | Esquema de rules (`token_quota`, `tool_allowlist`, …) y precedencia user/role/group |
| [`EDUCATION_QUICKSTART.md`](EDUCATION_QUICKSTART.md) | Despliegue para centros educativos y ONG |
| [`presets/education/`](../presets/education/) | Packs precreados (agente tutor, alfabetización, exam-mode) |
| [ARS](../../docs/AGENT_RELIABILITY_SCORE_METODOLOGIA_GRATIAMESH.md) | Metodología de confiabilidad antes de producción |
| Telemetría | Opt-in; sin exfiltración obligatoria de datos de despliegue |

Políticas de guardrail deben ser **exportables/importables** (JSON/YAML) para que la ética no la imponga solo el vendor (gobernanza participativa).

---

## 9. Checklist de publicación OSS

1. [x] `LICENSE` + `SECURITY.md` en la raíz
2. [x] README raíz = producto Go; Python en `legacy/python-v1/`
3. [ ] CI público: `make test`, `make lint`, imagen Docker
4. [ ] Etiquetas en backlog: `core` / `enterprise`
5. [ ] Primera release semver desde `VERSION` con notas Core vs Enterprise
