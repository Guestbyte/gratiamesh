# Plan de ejecución — Memorias compartidas de agente

> **Producto:** [`PLAN_SHARED_AGENT_MEMORY.md`](PLAN_SHARED_AGENT_MEMORY.md) · **Motor:** [`PLAN_AI_MEMORY.md`](PLAN_AI_MEMORY.md) (sidecar + MCP).  
> **Estado D0:** ✅ compose `memory`, `make memory-up`, VPS probado.  
> **Convención estimación:** Complejidad `S|M|L|XL` · ~LOC · riesgo · superficie · verificación (sin plazos).

---

## 0. Gates (no avanzar sin cumplir)

| Gate | Criterio | Fase que desbloquea |
|------|----------|-------------------|
| **G0** | `make memory-up` + `docker exec gratiamesh-ai-memory ai-memory status` OK | D1 |
| **G1** | Cliente MCP: 401 sin Bearer, 406 sin Accept dual, 200 con ambos (httptest + contenedor real) | D2 |
| **G2** | `make memory-smoke` 6/6 escenarios §10 `PLAN_AI_MEMORY` adaptados a **memoria nombrada** + 2 agentes | D3 producto |
| **G3** | API CRUD memorias + bind N:N + provisión `ready` en staging | D4 UI |
| **G4** | E2E Playwright memoria + regresión login/RAG | Release UX |

---

## 1. Mapa de dependencias

```text
D0 deps ──► D1 MCP transport + bearer ──► D2 PoC manual/smoke
                                              │
                    ┌─────────────────────────┘
                    ▼
              D3 schema + agentmemory + jobs + agentrun tools
                    │
        ┌───────────┴───────────┐
        ▼                       ▼
   D4 Console UI            D5 gobierno + Operate
        │
        └──► (paralelo menor) Helm aiMemory + MEMORY_ADMIN.md
```

**Paralelizable con D1–D2 (sin bloquear):** copy i18n pilares UX, esqueleto rutas Astro vacías, métricas stub.

---

## 2. Epica D1 — Cliente MCP Streamable HTTP (ex MEM-1)

**Objetivo:** api/worker pueden llamar `POST https://…/mcp` a ai-memory (y cualquier MCP bearer) sin 406/401.

| # | Paso | Entregable | Superficie | Verificación |
|---|------|------------|------------|--------------|
| D1.1 | Extraer transporte HTTP MCP | `internal/tools/mcp_transport.go`: headers `Accept: application/json, text/event-stream`, POST body JSON-RPC | `mcp.go` refactor | `go test ./internal/tools/ -run MCP -count=1` |
| D1.2 | Bearer desde config servidor | Reutilizar `auth_type` / secret en JSON `mcp_servers.config` **o** mig `00100_mcp_server_auth.sql` si hace falta columna `auth_secret_enc` (AES-GCM vía helper compartido con webhooks) | `mcp_auth.go`, `queries/mcp*.sql`, sqlc | Tests regresión MEM-0 + bearer a URL externa |
| D1.3 | Parser SSE | Si `Content-Type: text/event-stream`, acumular `data:` hasta JSON-RPC del `id` | `mcp_transport.go` | Test con fixture SSE |
| D1.4 | Sesión MCP | `Mcp-Session-Id` tras `initialize`; `notifications/initialized`; cache init key = `url\|hash(secret)` | idem | Test 404 sesión → re-init |
| D1.5 | UI MCP (opcional en D1, obligatorio antes D4) | `/admin/build/tools` MCP: Auth none / platform key / bearer, secret write-only, `has_secret` en GET | frontend + handler | Smoke manual |
| D1.6 | Registro servidor ai-memory interno | Seed o doc: URL `http://127.0.0.1:49374/mcp` (host) / `http://ai-memory:49374/mcp` (compose), `auth_type=bearer`, secret desde env admin | `fixtures/` o Settings | `curl` manual con token |

**Complejidad:** `M` / ~250–350 LOC / riesgo **medio** (regresión MCP sandbox) / `internal/tools/` / `make test` + `make fuzz` en parser SSE.

**Gate G1:** test de integración opcional `//go:build integration` contra contenedor `make memory-up`.

---

## 3. Epica D2 — PoC funcional (gate de valor)

**Objetivo:** demostrar memoria **nombrada** compartida sin schema GM (provisión manual ai-memory + 2 MCP servers o tools dinámicas mínimas).

| # | Paso | Entregable | Verificación |
|---|------|------------|--------------|
| D2.1 | Script `deploy/bare/scripts/memory-smoke.sh` | Orquesta: health → admin CLI en contenedor → 2 usuarios `agent-*` → proyecto `memory-poc-soporte` restricted → grants | Exit 0 en CI opcional (job manual) |
| D2.2 | Escenario 1–2 | Agente A escribe `memory_write_page`; A nueva sesión lee `memory_query` | Assert texto ACME |
| D2.3 | Escenario 3–4 | Agente B sin grant: 0 hits / denegado | Sin fuga |
| D2.4 | Escenario 5–6 | Grant read/write equipo; B lee regla publicada por A | 6/6 PASS |
| D2.5 | Métrica tokens (baseline) | Log comparativo 1 run con/sin memory tools (opcional) | Nota en script output |
| D2.6 | `make memory-smoke` en Makefile raíz | Delega a script | Documentado en README bare |

**Complejidad:** `S` / ~150 LOC script + doc / riesgo **bajo** / `deploy/bare/scripts/`.

**Gate G2:** obligatorio antes de migraciones producto.

---

## 4. Epica D3 — Backend producto (recurso nombrado)

### 4.1 Datos y migraciones

| # | Paso | SQL / modelo | Notas |
|---|------|--------------|-------|
| D3.1 | Mig `00100_mcp_server_auth.sql` | Solo si D1.2 no basta con JSON config; si no, **omitir** y documentar | Evitar colisión con histórico 00097 chunk |
| D3.2 | Mig `00101_agent_memories.sql` | `gratia.agent_memories`, `gratia.agent_memory_members`, índices slug, FK cascade | |
| D3.3 | Mig `00102_agent_memory_bindings.sql` | `gratia.agent_memory_bindings(memory_id, agent_id PK, backend, workspace, project, principal, api_key_enc, status, last_error, rotated_at)` — credencial **por par agent+memory** o por agente (decisión: **una key aim_ por agente**, N grants) | Alinear con spike |
| D3.4 | `app_settings` keys | `memory.enabled`, `memory.backend_url`, `memory.root_token_enc` | Patrón existente settings |
| D3.5 | sqlc | `queries/agent_memories.sql` → CRUD + list members + list by agent | `make sqlc-generate` |
| D3.6 | Agent versioning | Incluir `memory_ids` o members snapshot en `agent_versions` payload (mig `00095` extend) | Eval de agentes no pierde memoria |

### 4.2 Paquete `internal/agentmemory`

| # | Paso | Fichero | Detalle |
|---|------|---------|---------|
| D3.7 | Interfaz | `backend.go` | `Backend` Provision/Deprovision/SyncGrants/Tools/Health |
| D3.8 | Config | `config.go` | Validación write_budget, allowed_tools enum |
| D3.9 | Cliente admin | `aimemory/admin.go` | Root token: create project, user, grant, rotate |
| D3.10 | Tool factory | `aimemory/tools.go` | `memory_query`, `memory_write_page`, `memory_recent`; schema con `memory_id` enum server-side |
| D3.11 | Envelope | `envelope.go` | `untrusted_memory` + truncado |
| D3.12 | Budget | `budget.go` | Por run, por agente, contador en `agentrun` |
| D3.13 | Jobs | `provision_job.go` | Kinds `agent_memory_provision`, `agent_memory_sync_grants`, `agent_memory_deprovision` |
| D3.14 | Métricas | `metrics.go` | Prometheus counters/histograms §7.2 PLAN_AI_MEMORY |

### 4.3 API HTTP

| # | Ruta | Handler |
|---|------|---------|
| D3.15 | `GET/POST /api/v1/agent-memories` | List/create |
| D3.16 | `GET/PUT/DELETE /api/v1/agent-memories/{id}` | CRUD |
| D3.17 | `PUT /api/v1/agent-memories/{id}/members` | Bulk bind agents + access |
| D3.18 | `GET /api/v1/agents/{id}/memories` | Vista agente |
| D3.19 | `GET /api/v1/admin/memory/health` | Sidecar + `memory.enabled` |
| D3.20 | Settings PUT | Extender `app_settings` handler (memory block) |

Permisos: reutilizar admin / `knowledge.*` hasta RBAC fino (`memory.read`, `memory.write` en mig RBAC futura).

### 4.4 Runtime

| # | Paso | Fichero | Detalle |
|---|------|---------|---------|
| D3.21 | Cargar memberships | `agentrun/tools.go` o `memory_tools.go` | Tras graph tools: si `memory.enabled` && len(memberships)>0 → append tools |
| D3.22 | Read vs write | Filtrar tools: `write_page` solo si access=write | |
| D3.23 | Prompt routing | `supervisor.go` / system prompt builder | Párrafo §4 PLAN_SHARED (RAG vs graph vs memory) |
| D3.24 | Auditoría | `ToolExecMeta.Backend = "memory"` | Ya existe patrón tool_invocations |
| D3.25 | Kill-switch | Skip bind si settings off | Fail-closed |

### 4.5 Provisión (flujo admin → sidecar)

```text
POST agent-memories
  → row status=pending
  → job: create project memory-<uuid>, restricted
  → on member add: ensure agent user agent-<uuid>, grant read|write
  → status=ready | failed + last_error
```

| # | Trigger | Job |
|---|---------|-----|
| D3.26 | Create memory | Provision project |
| D3.27 | Add/replace member | Sync grant |
| D3.28 | Remove member / delete memory | Revoke + optional purge policy |
| D3.29 | Agent delete | Deprovision orphan keys |

**Complejidad epica:** `L` / ~1.2–1.8k LOC / riesgo **medio-alto** / handlers, jobs, agentmemory, migrations / `make test` + integración compose `memory` + cobertura ≥80% en `agentmemory`.

**Gate G3:** API + un agente con membership `ready` invoca tool contra sidecar en dev.

---

## 5. Epica D4 — Console (UX §8.3)

| # | Paso | Ruta / artefacto | Detalle |
|---|------|------------------|---------|
| D4.1 | Navegación | `AdminLayout` / Discover | Entrada **Memorias** (`/admin/discover/memories`) |
| D4.2 | Lista | `memories.astro` + `public/lib/admin/memories.js` | KPIs: total, agentes, estado sidecar, última actividad |
| D4.3 | Crear/editar | Modal o página | name, slug, description, write_budget_per_run, TTL optional |
| D4.4 | Detalle tabs | **Agentes** (grid bind R/W), **Contenido** (iframe/link RO a `/web` vía proxy admin si hace falta), **Probar** (P4) |
| D4.5 | Agent editor | `agent-edit.js` + astro | Sección **Memorias compartidas** separada de Knowledge; modal vincular |
| D4.6 | Pilares copy | i18n `agents.helpMemoryShared`, `knowledge.pillarRag` | P1 tres pilares |
| D4.7 | Settings | `settings.astro` + JS | Memory: URL, enabled, health, root token write-only |
| D4.8 | OpenAPI | Auto vía Chi | Verificar tags en handlers |
| D4.9 | E2E | `e2e/console/memories.spec.ts` | CRUD + bind + smoke playground 2 pasos (mock o VPS) |
| D4.10 | `make frontend-embed` | Obligatorio al cerrar | Regla repo |

**Complejidad:** `M` / ~600–900 LOC / riesgo **bajo-medio** / `gratia-frontend/` / E2E + manual VPS.

**Gate G4:** Playwright verde contra `GRATIA_PUBLIC_URL` o `127.0.0.1:8080`.

---

## 6. Epica D5 — Gobierno y operación

| # | Paso | Entregable |
|---|------|------------|
| D5.1 | TTL default por memoria | Campo + passthrough ai-memory store options cuando API lo exponga |
| D5.2 | Purga al borrar memoria | Job deprovision con confirmación UI (`gmConfirm`) |
| D5.3 | Export DSAR | Admin export proyecto (backup tar) + audit log |
| D5.4 | Operate KPIs | `/admin/operate/…` o dashboard existente: `gratiamesh_agent_memory_*` |
| D5.5 | Alert sidecar down | Integrar health en alerts plan §PLAN_ALERTS o badge Settings |
| D5.6 | HITL escrituras (opcional) | Enlazar L2 gates: write team memory requiere aprobación — **solo si roadmap #1 activo** |
| D5.7 | Doc ops | `docs/MEMORY_ADMIN.md` | backup, rotate pepper, upgrade 2.6.x digest |
| D5.8 | Helm | `templates/ai-memory.yaml`, `values.yaml` `aiMemory.enabled` | Recreate strategy, NetworkPolicy |
| D5.9 | Eval suite | Template dataset “memory isolation” en `fixtures/eval/` | Regresión CI |

**Complejidad:** `M` / ~500 LOC + chart / riesgo **medio** / deploy + docs.

---

## 7. Orden de implementación recomendado (sprints lógicos)

Cada bloque es mergeable con gates propios.

### Bloque A — Conectividad (D1 + G1)

1. D1.1 → D1.4 tests unitarios.  
2. D1.2 bearer + regresión MEM-0.  
3. D1.6 servidor MCP interno documentado.  
4. Integración manual: tool MCP genérico contra ai-memory `tools/list`.

### Bloque B — Prueba de valor (D2 + G2)

1. D2.1–D2.6 script smoke.  
2. Revisión PO: ¿sigue ai-memory o pivot PG? (solo si smoke falla criterios).

### Bloque C — Núcleo backend (D3.1–D3.25 + G3)

1. Migraciones + sqlc.  
2. `agentmemory` sin UI (API only).  
3. Jobs provisión.  
4. `BuildToolset` memory tools.  
5. Tests integración compose profile `memory`.

### Bloque D — UX admin (D4 + G4)

1. Settings Memory (health visible).  
2. CRUD Memorias + bind.  
3. Agent editor sección.  
4. Playground 2 pasos.  
5. E2E.

### Bloque E — Ops (D5)

1. MEMORY_ADMIN.md + backup CronJob bare.  
2. Helm opt-in.  
3. Métricas Operate.

---

## 8. Checklist de verificación por entorno

| Entorno | Comandos |
|---------|----------|
| Dev laptop | `make bare-compose-up` o `bare-dev` + `make memory-up` |
| VPS OVH | `make vps-sync` + `make memory-up` + `make bare-host-restart` |
| CI | `make test` (sin sidecar) + job manual/nightly `memory-smoke` con service container |
| E2E | `make frontend-embed test-e2e-targeted E2E_ARGS='e2e/console/memories.spec.ts'` |

---

## 9. Riesgos y mitigaciones (ejecución)

| Riesgo | Mitigación en plan |
|--------|-------------------|
| Mig number clash | Usar `00100+` (00097–00099 ya ocupados) |
| api host vs docker network URL | `GRATIA_AI_MEMORY_URL` distinto bare-host vs compose; Settings override |
| RAM VPS | `AI_MEMORY_EMBEDDING_PROVIDER=none` |
| Poisoning | envelope + presupuesto + RO admin |
| Scope LLM | enum `memory_id` inyectado; rechazar workspace/project en args |
| Beta ai-memory | pin digest; `make memory-smoke` antes upgrade imagen |

---

## 10. Fuera de alcance (explicit defer)

- Memoria particionada por `user_id` end-user (P6 fase posterior).  
- Auto-resumen fin de run (F4 PLAN_AI_MEMORY).  
- Consolidación LLM / `auto_improve` ai-memory.  
- Wiki M2 / graph extraction como memoria.  
- Backend PG nativo (opción C) salvo fallo gate G2.

---

## 11. Referencias cruzadas

| Documento | Uso en ejecución |
|-----------|------------------|
| [`PLAN_SHARED_AGENT_MEMORY.md`](PLAN_SHARED_AGENT_MEMORY.md) | Modelo producto + UX Foundry |
| [`PLAN_AI_MEMORY.md`](PLAN_AI_MEMORY.md) | Sidecar, tools allowlist, §10 escenarios smoke |
| [`deploy/bare/README.md`](../deploy/bare/README.md) | `memory-up` |
| [`docs/TEST_VPS_OVH.md`](TEST_VPS_OVH.md) | Validación remota |
| [`gratia-frontend/public/lib/admin/agent-edit.js`](../gratia-frontend/public/lib/admin/agent-edit.js) | Patrón knowledge_ids → memory members |

---

## 12. Definition of Done (release MVP memorias)

- [ ] Admin crea memoria, vincula ≥2 agentes (R/W mixto).  
- [ ] Agente con RAG + memoria en mismo run (tools distintas).  
- [ ] Escritura solo vía tool; sin ingest en UI de memoria.  
- [ ] Aislamiento: agente no miembro no lee.  
- [ ] Settings kill-switch probado.  
- [ ] Sidecar documentado bare + Helm opt-in.  
- [ ] E2E Console + smoke script en docs.  
- [ ] `STATUS.md` / roadmap público actualizado.
