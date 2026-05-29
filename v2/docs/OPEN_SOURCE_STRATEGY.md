# Estrategia Open Source — GratiaMesh v2

Este documento define el modelo **Open Core** para GratiaMesh v2 (Go + Bifrost + PostgreSQL), la repartición **Core (OSS)** vs **Enterprise**, y la frontera de gobierno semántico (OWL). Es la referencia para GTM, licencias y contribuciones.

**Producto en alcance:** solo [`v2/`](../). La línea Python en la raíz del repositorio está **deprecada** y no forma parte de releases OSS públicos.

**Premisa de producto:** GratiaMesh v2 se posiciona como plataforma **madura** (mesh enterprise en un monolito operable). La paridad con otras plataformas multi-servicio se usa solo como **benchmark interno** de madurez, sin relación comercial con productos externos.

---

## 1. Modelo comercial: Open Core (recomendado)

| Edición | Licencia | Audiencia |
|---------|----------|-----------|
| **GratiaMesh Core** | Apache-2.0 (código en `v2/`) | Equipos de plataforma, integradores, comunidad |
| **GratiaMesh Enterprise** | Licencia comercial + soporte | Producción regulada, multi-tenant, ENS, SSO federado, HA |

**Ingresos previstos:** licencia Enterprise, soporte L2/L3, servicios profesionales (IdP, ENS), despliegue gestionado opcional.

**Alternativa no recomendada:** OSS completo de todo el árbol v2 — reduce el upsell en sectores regulados (CISO/GRC pagan por evidencia y responsabilidad, no solo por compilar código).

---

## 2. Stack y narrativa pública

- **Binario Go** (~25MB): API REST `/api/v1`, inferencia `/v1/chat/completions` (OpenAI-compatible), orquestación **eino**, jobs **River**, UI Astro embebida.
- **Bifrost OSS:** gateway LLM con PostgreSQL compartido; reconciliación declarativa de providers.
- **PostgreSQL 17:** datos, pgvector, pg_trgm (RRF), cola River, DLQ.
- **Apache Tika:** extracción de documentos.
- **Despliegue:** 4 contenedores (`gratia`, `bifrost`, `postgres`, `tika`) — ver [`docker-compose.yml`](../docker-compose.yml).

Quickstart: `cd v2 && cp .env.example .env && make dev` → http://localhost:8080 y http://localhost:8080/docs (OpenAPI).

---

## 3. Capas L1–L7: matriz Core vs Enterprise

Las capas describen **capacidades de producto** (paridad mesh enterprise asumida). La columna Core indica qué se publica bajo Apache-2.0; Enterprise, qué requiere contrato.

| Capa | Capacidades | GratiaMesh Core (OSS) | GratiaMesh Enterprise |
|------|-------------|----------------------|------------------------|
| **L1 Plataforma** | Migraciones PG, health, version, OpenAPI, Compose, River, DLQ admin | Binario, `make dev`, métricas Prometheus/OTel opt-in, runbooks en `docs/OPERATIONS.md` | HA activo-activo, DR, backups gestionados, hardening de imágenes, SLA 24×7 |
| **L2 Inferencia** | Bifrost, `/v1/chat/completions`, catálogo LLM, rate limit, reconciliación providers | Completo | `model_access` ABAC avanzado, políticas por región/soberanía de modelo |
| **L3 Datos** | Datasources (SQL, Git, S3, SMB, SharePoint, Drive), probe, import/export catálogo | CRUD + probe + import (community) | Conectores certificados, rotación de secretos, aislamiento por tenant |
| **L4 Conocimiento** | Knowledge, upload, Tika, pgvector, búsqueda híbrida RRF, reindex, data retrievers | Ingestión, chunking, embeddings, búsqueda, reindex | Data products versionados, clasificación PII, masking declarativo, linaje ENS |

Roadmap detallado de conectores (file-like vs record-like, fases, web crawl): [`KNOWLEDGE_SOURCES_PLAN.md`](KNOWLEDGE_SOURCES_PLAN.md).
| **L5 Orquestación** | Agents (eino), chat/sesiones SSE, hooks/cron, routers | CRUD agents, RAG, streaming, hooks River, memoria en PG | Supervisores multi-agent premium, marketplace de agentes curado, políticas por agente |
| **L6 Gobernanza** | Auditoría, RBAC, límites de coste/tokens | Auditoría HTTP/raw, roles user/admin, JWT local, API keys, DLQ | OIDC/SAML (Keycloak), multi-tenant, **motor OWL/SHACL**, informes ENS, auditoría con regla aplicada |
| **L7 Experiencia** | Admin Astro embebido | UI según [`gratia-frontend/docs/UI_PLAN.md`](../gratia-frontend/docs/UI_PLAN.md), KPIs dashboard | White-label, SSO en UI, dashboards ARS/compliance |

### Principio de reparto

- **Core generoso (L1–L5):** adopción técnica, piloto en 48h, credibilidad frente a DIY (LiteLLM + scripts sueltos).
- **Enterprise (L6–L7 premium + operación L1):** monetización en sectores regulados y despliegues multi-tenant/HA.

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
| [`docs/informe-go-to-market-gratiamesh-paridad-sofia.md`](../../docs/informe-go-to-market-gratiamesh-paridad-sofia.md) | Escenarios A–D, KPIs community |
| Escenario D | Quickstart v2, Open Core, conversión a piloto enterprise |

| | Core | Enterprise | DIY multi-servicio |
|--|------|------------|-------------------|
| Contenedores típicos | 4 | + operación gestionada | 6–10+ |
| Time-to-piloto | Días | Días + compliance | Meses |
| Gobierno ENS/OWL | Metadatos + regla demo | Completo | A medida |

---

## 8. Checklist de publicación OSS

1. [ ] `LICENSE` + `SECURITY.md` en `v2/`
2. [ ] README raíz apunta a `v2/`; Python marcado legacy
3. [ ] CI público: `make test`, `make lint`, imagen Docker
4. [ ] Etiquetas en backlog: `core` / `enterprise`
5. [ ] Primera release semver desde `v2/VERSION` con notas Core vs Enterprise
