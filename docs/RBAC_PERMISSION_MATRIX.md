# RBAC — Permission matrix (resources × roles × forms)

> **Living document** (grill 2026-08-30: opción **B**). Fuente de verdad del catálogo ampliado y del mapeo **formulario/acción → permiso**.  
> Plan padre: [`PLAN_RBAC_AND_KEYCLOAK.md`](PLAN_RBAC_AND_KEYCLOAK.md).  
> **Alcance:** permisos **por tipo de recurso** (global en la instancia), no ACL por `resource_id` (#6).

**Estado:** borrador completo para P0 seed + splits alto riesgo; refinar campo a campo durante P0b.

---

## 0. Cómo leer esta matriz

| Símbolo | Significado |
|---------|-------------|
| ✓ | Incluido en seed del rol system |
| · | No incluido (custom role puede añadirlo) |
| R | Solo lectura vía `*.read` / `metrics.view` |
| UI | Afecta disable/hide en formulario (no solo API) |

**Roles system (columnas):** `SA` = superadmin · `Ad` = admin · `Dv` = developer · `An` = analyst · `Ro` = readonly · `Op` = operator  

**Grupos de usuarios (P1):** no añaden permisos nuevos; asignan estos roles a memberships (`platform-team`, `builders`, `auditors`, …). Ver plan §1.3.

---

## 1. Catálogo por dominio (recurso → permisos)

### 1.1 Shell & identidad

| Código | Qué autoriza |
|--------|----------------|
| `ui.admin_access` | Entrar a `/admin` |
| `users.read` | Listar/ver users |
| `users.manage` | CRUD users, enable/disable |
| `rbac.assign` | Asignar roles **system** a users (Users UI) |
| `rbac.manage` | Crear custom + editar matriz (Manage/RBAC) |
| `platform_assistant.use` | Abrir widget assistant (tools = otros perms) |
| `audit.read` | Listar `audit_events` / `audit.search` (incl. `rbac.denied`) |
| `chat.execute` | Chat `/app` y playground con modelo |
| `chat.view_own_history` | Historial propio |
| `chat.view_all_history` | Historial de otros |

### 1.2 Discover — datos / conocimiento

| Código | Qué autoriza |
|--------|----------------|
| `knowledge.create` | Nueva colección |
| `knowledge.read` | Ver knowledge + docs + findings (read) |
| `knowledge.update` | Metadata colección (nombre, embedding, extraction, schedule, discovery_profile, graph JSON) |
| `knowledge.delete` | Borrar colección |
| `knowledge.upload` | Subir / borrar docs en colección |
| `knowledge.sync` | Sync fuente remota |
| `knowledge.reindex` | Reindex |
| `knowledge.probe` | Probe conexión fuente |
| `knowledge.test_retrieval` | Test RAG / search |
| `knowledge.discovery_scan` | Lanzar Data Intelligence scan |
| `knowledge.findings_manage` | Validate / reject / promote findings (glossary, DP candidates, PII) |
| `knowledge.graph_write` | Mutar grafo (nodos/edges / agent writes) |
| `datasources.create` / `read` / `update` / `delete` / `probe` | Conexiones + secrets en create/update |
| `data_retrievers.create` / `read` / `update` / `delete` / `sync` | Bindings datasource↔knowledge + sync-now |
| `data_agents.create` / `read` / `update` / `delete` / `invoke` | Data agents + Ask/run |

### 1.3 Build — agents / tools / sandboxes / models

| Código | Qué autoriza |
|--------|----------------|
| `agents.create` / `read` / `update` / `delete` | CRUD agente (campos “básicos”: prompt, LLM, knowledge bind, tools bind, flags RAG) |
| `agents.quota` | Editar presupuestos token / max rounds / FinOps del agente (**split UI**) |
| `agents.publish` | Reservado (UI v2 aún no); seed SA/Ad |
| `llms.create` / `read` / `update` / `delete` | Models / LLM configs |
| `tools.create` / `read` / `update` / `delete` | CRUD tool + config JSON / MCP gate |
| `tools.invoke` | Try invoke |
| `tools.http_expose` | Function URL / HTTP expose settings |
| `sandboxes.create` / `read` / `update` / `delete` | CRUD + metadata (name, runtime) |
| `sandboxes.commands` | Comandos: schema, **source code**, timeout, enabled |
| `sandboxes.security` | `script_policy` (esp. open) + `egress=web` |
| `sandboxes.publish` | Publish snapshot MCP |
| `sandboxes.deploy` | Deploy: replicas, CPU/mem, autoscale |
| `sandboxes.runtime` | Stop / restart pods |
| `sandboxes.invoke` | Test command / MCP invoke |
| `sandboxes.logs` | Pod logs |

### 1.4 Operate & Manage

| Código | Qué autoriza |
|--------|----------------|
| `jobs.read` / `jobs.manage` | Ver jobs / retry-cancel-delete (Jobs page con filtro `?status=failed`) |
| `webhooks.read` / `webhooks.manage` | Webhooks |
| `autoscaling.read` / `autoscaling.manage` | Autoscaling |
| `metrics.view` | Metrics dashboards |
| `settings.read` / `settings.manage` | App settings / branding |
| `providers.manage` | Bifrost providers |
| `import_export.manage` | Import / export |

---

## 2. Matriz seed: permiso × rol system

Leyenda: ✓ seed · vacío = no.

### 2.1 Shell, users, RBAC, chat, assistant

| Permiso | SA | Ad | Dv | An | Ro | Op |
|---------|:--:|:--:|:--:|:--:|:--:|:--:|
| `ui.admin_access` | ✓ | ✓ | ✓ | ✓ | ✓ | |
| `users.read` | ✓ | ✓ | | ✓ | ✓ | |
| `users.manage` | ✓ | ✓ | | | | |
| `rbac.assign` | ✓ | ✓ | | | | |
| `rbac.manage` | ✓ | | | | | |
| `platform_assistant.use` | ✓ | ✓ | ✓ | | | |
| `chat.execute` | ✓ | ✓ | ✓ | | | ✓ |
| `chat.view_own_history` | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ |
| `chat.view_all_history` | ✓ | ✓ | | ✓ | ✓ | |
| `audit.read` | ✓ | ✓ | | ✓ | ✓ | |

### 2.2 Knowledge & data plane

| Permiso | SA | Ad | Dv | An | Ro | Op |
|---------|:--:|:--:|:--:|:--:|:--:|:--:|
| `knowledge.read` | ✓ | ✓ | ✓ | ✓ | ✓ | |
| `knowledge.create` | ✓ | ✓ | ✓ | | | |
| `knowledge.update` | ✓ | ✓ | ✓ | | | |
| `knowledge.delete` | ✓ | ✓ | ✓ | | | |
| `knowledge.upload` | ✓ | ✓ | ✓ | | | |
| `knowledge.sync` | ✓ | ✓ | ✓ | | | |
| `knowledge.reindex` | ✓ | ✓ | ✓ | | | |
| `knowledge.probe` | ✓ | ✓ | ✓ | | | |
| `knowledge.test_retrieval` | ✓ | ✓ | ✓ | ✓ | | |
| `knowledge.discovery_scan` | ✓ | ✓ | ✓ | | | |
| `knowledge.findings_manage` | ✓ | ✓ | ✓ | | | |
| `knowledge.graph_write` | ✓ | ✓ | ✓ | | | |
| `datasources.read` | ✓ | ✓ | ✓ | ✓ | ✓ | |
| `datasources.create/update/delete/probe` | ✓ | ✓ | ✓ | | | |
| `data_retrievers.read` | ✓ | ✓ | ✓ | ✓ | ✓ | |
| `data_retrievers.create/update/delete/sync` | ✓ | ✓ | ✓ | | | |
| `data_agents.read` | ✓ | ✓ | ✓ | ✓ | ✓ | |
| `data_agents.create/update/delete` | ✓ | ✓ | ✓ | | | |
| `data_agents.invoke` | ✓ | ✓ | ✓ | | | |

### 2.3 Build — agents, LLMs, tools, sandboxes

| Permiso | SA | Ad | Dv | An | Ro | Op |
|---------|:--:|:--:|:--:|:--:|:--:|:--:|
| `agents.read` | ✓ | ✓ | ✓ | ✓ | ✓ | |
| `agents.create/update/delete` | ✓ | ✓ | ✓ | | | |
| `agents.quota` | ✓ | ✓ | | | | |
| `agents.publish` | ✓ | ✓ | | | | |
| `llms.read` | ✓ | ✓ | ✓ | ✓ | ✓ | |
| `llms.create/update/delete` | ✓ | ✓ | ✓ | | | |
| `tools.read` | ✓ | ✓ | ✓ | ✓ | ✓ | |
| `tools.create/update/delete` | ✓ | ✓ | ✓ | | | |
| `tools.invoke` | ✓ | ✓ | ✓ | | | |
| `tools.http_expose` | ✓ | ✓ | | | | |
| `sandboxes.read` | ✓ | ✓ | ✓ | ✓ | ✓ | |
| `sandboxes.create/update/delete` | ✓ | ✓ | ✓ | | | |
| `sandboxes.commands` | ✓ | ✓ | ✓ | | | |
| `sandboxes.security` | ✓ | ✓ | | | | |
| `sandboxes.publish` | ✓ | ✓ | ✓ | | | |
| `sandboxes.deploy` | ✓ | ✓ | ✓ | | | |
| `sandboxes.runtime` | ✓ | ✓ | ✓ | | | |
| `sandboxes.invoke` | ✓ | ✓ | ✓ | | | |
| `sandboxes.logs` | ✓ | ✓ | ✓ | ✓ | | |

*Nota:* `developer` **no** tiene `sandboxes.security` ni `agents.quota` ni `tools.http_expose` por defecto (alto riesgo / coste). Custom role o admin puede otorgarlos.

### 2.4 Operate & Manage

| Permiso | SA | Ad | Dv | An | Ro | Op |
|---------|:--:|:--:|:--:|:--:|:--:|:--:|
| `jobs.read` | ✓ | ✓ | ✓ | ✓ | ✓ | |
| `jobs.manage` | ✓ | ✓ | | | | |
| `webhooks.read` | ✓ | ✓ | ✓ | ✓ | ✓ | |
| `webhooks.manage` | ✓ | ✓ | | | | |
| `autoscaling.read` | ✓ | ✓ | | ✓ | ✓ | |
| `autoscaling.manage` | ✓ | ✓ | | | | |
| `metrics.view` | ✓ | ✓ | ✓ | ✓ | ✓ | |
| `audit.read` | ✓ | ✓ | | ✓ | ✓ | |
| `settings.read` | ✓ | ✓ | | ✓ | ✓ | |
| `settings.manage` | ✓ | ✓ | | | | |
| `providers.manage` | ✓ | ✓ | | | | |
| `import_export.manage` | ✓ | ✓ | | | | |

---

## 3. Plantillas de rol custom (UI Manage/RBAC)

Pre-ticks + preview + disclaimer: *“Aplican a **todos** los recursos de ese tipo en la instancia.”*

| Plantilla | Permisos núcleo | Avatar / uso |
|-----------|-----------------|--------------|
| **Agents builder** | `ui.admin_access` + `agents.*` (sin quota) + `knowledge.read` + `llms.read` + `tools.read` + `chat.execute` | “Admin de agentes” (tipo) |
| **Sandbox operator** | `ui.admin_access` + `sandboxes.read/create/update/commands/publish/deploy/runtime/invoke/logs` (**sin** `security`) + `tools.read` | Ops Murcia tools |
| **Tools / commands only** | `ui.admin_access` + `tools.*` + `sandboxes.read/commands/invoke` | Developer solo tools |
| **Knowledge / data steward** | `ui.admin_access` + todo `knowledge.*` + `datasources.*` + `data_retrievers.*` + `data_agents.*` | Steward datos UC-01 |
| **Read-only auditor** | `ui.admin_access` + todos los `*.read` + `metrics.view` + `jobs.read` + `audit.read` + `chat.view_all_history` | CISO / An |

No hay plantilla “este sandbox id=…” (grill A).

---

## 4. Mapa formulario / acción → permiso (alto riesgo P0)

Convención UI (**grill C**):
- **Nav / hubs:** sin permiso mínimo → **ocultar** ítem.
- **Dentro de un recurso ya abierto:** sin permiso de la acción/campo → control **disabled** + tooltip `Requires \`code\`` (i18n). No ocultar el campo: el user ve el techo de privilegio.
- **Save:** un botón; serializa solo campos enabled; server re-valida. Acciones dedicadas (Reindex, Publish, Deploy, Sync) = botón propio disabled si falta el permiso de esa acción.

### 4.1 Knowledge (`knowledge.js` / discover/knowledge)

| Sección / acción UI | Permiso |
|---------------------|---------|
| Ver lista / detalle | `knowledge.read` |
| Create collection | `knowledge.create` |
| Edit name, slug, description, embedding, extraction, schedule, discovery_profile | `knowledge.update` |
| Delete collection | `knowledge.delete` |
| Upload / delete documents | `knowledge.upload` |
| Sync now | `knowledge.sync` |
| Reindex | `knowledge.reindex` |
| Snapshots create / restore / delete / import bundle | `knowledge.update` |
| Probe source | `knowledge.probe` |
| Run DI scan | `knowledge.discovery_scan` |
| Findings validate / reject / promote | `knowledge.findings_manage` |
| Graph mutate | `knowledge.graph_write` |
| Test retrieval (cuando exista en v2) | `knowledge.test_retrieval` |
| Inline secrets on create (S3/Git/M365/Drive) | `knowledge.create` (rotate secret = `knowledge.update` + mismo form) |

### 4.2 Sandboxes (`sandboxes.js`)

| Sección / acción UI | Permiso |
|---------------------|---------|
| Ver lista / detalle / invocations (read) | `sandboxes.read` |
| Create / rename / runtime select | `sandboxes.create` / `update` |
| Delete | `sandboxes.delete` |
| **Commands** (code, schema, timeout) | `sandboxes.commands` |
| script_policy / egress (esp. open / web) | `sandboxes.security` |
| Publish snapshot | `sandboxes.publish` |
| Deploy replicas / CPU / mem / autoscale | `sandboxes.deploy` |
| Stop / restart | `sandboxes.runtime` |
| Test invoke | `sandboxes.invoke` |
| Logs | `sandboxes.logs` |

Ejemplo: user con `deploy` pero sin `commands` → replicas editables; editor de código **disabled**.

### 4.3 Tools

| Sección / acción | Permiso |
|------------------|---------|
| CRUD + config JSON / MCP gate | `tools.create/update/delete` |
| Try invoke | `tools.invoke` |
| HTTP expose / Function URL | `tools.http_expose` |

### 4.4 Agents

| Sección / acción | Permiso |
|------------------|---------|
| CRUD básico (prompt, LLM, knowledge, tools bind, flags) | `agents.create/update/delete` |
| Token budget / max rounds / spend caps del agente | `agents.quota` |
| Playground run | `chat.execute` (+ `agents.read`) |

### 4.5 Datasources / data retrievers / data agents

| Recurso | Acciones → permiso |
|---------|-------------------|
| Datasources | CRUD → `datasources.*`; Probe → `datasources.probe` |
| Data retrievers | CRUD → `data_retrievers.*`; Sync now → `data_retrievers.sync` |
| Data agents | CRUD → `data_agents.*`; Ask → `data_agents.invoke` |

### 4.6 Users / RBAC UI

| Acción | Permiso |
|--------|---------|
| Ver Users | `users.read` |
| Crear/editar user | `users.manage` |
| Multi-select roles en ficha user | `rbac.assign` |
| Ver página Manage/RBAC (read) | `rbac.assign` **o** `rbac.manage` |
| Crear custom / editar matriz / plantillas | `rbac.manage` |
| Assistant pide cambiar roles | **Sin tool** → link a `/admin/manage/rbac` o Users |

---

## 5. Nav `/admin` ↔ permiso mínimo

| Nav item | Mostrar si |
|----------|------------|
| Discover/Knowledge | `knowledge.read` |
| Discover/Datasources | `datasources.read` |
| Discover/Data Retrievers | `data_retrievers.read` |
| Build/Models | `llms.read` |
| Build/Agents | `agents.read` |
| Build/Data Agents | `data_agents.read` |
| Build/Tools | `tools.read` |
| Build/Sandboxes | `sandboxes.read` |
| Build/Playground | `chat.execute` ∧ `ui.admin_access` |
| Operate/Jobs | `jobs.read` (gestión: `jobs.manage`) |
| Operate/Webhooks | `webhooks.read` |
| Operate/Autoscaling | `autoscaling.read` |
| Operate/Metrics | `metrics.view` |
| Manage/Users | `users.read` |
| Manage/RBAC | `rbac.assign` ∨ `rbac.manage` |
| Manage/Groups | P1: `rbac.manage` ∨ `users.manage` |
| Manage/Settings | `settings.read` |
| Manage/Import-Export | `import_export.manage` |
| Product / My Documents | **No** exige `ui.admin_access` — entrada desde `/app` |

Sin `ui.admin_access` → hard redirect fuera de `/admin` (salvo rutas end-user acordadas).

---

## 6. Vista “recurso × tipo de usuario” (resumen ejecutivo)

| Recurso (tipo) | Op (empleado/alumno) | An / Ro (CISO/FinOps) | Dv (builder) | Ad | SA |
|----------------|:--------------------:|:---------------------:|:------------:|:--:|:--:|
| Chat `/app` + My Documents | usar | usar* | usar | usar | usar |
| Knowledge metadata | — | R | R/W + DI | R/W | R/W |
| Knowledge secrets / upload | — | — | R/W | R/W | R/W |
| Datasources / retrievers | — | R | R/W | R/W | R/W |
| Agents (prompt/bind) | — | R | R/W | R/W | R/W |
| Agents quota | — | — | — | R/W | R/W |
| Tools CRUD / invoke | — | R | R/W | R/W | R/W |
| Tools HTTP expose | — | — | — | R/W | R/W |
| Sandbox code (commands) | — | R | R/W | R/W | R/W |
| Sandbox deploy/replicas | — | R | R/W | R/W | R/W |
| Sandbox security (egress/open) | — | — | — | R/W | R/W |
| Users / assign roles | — | R users | — | assign | full |
| RBAC matrix custom | — | — | — | read | edit |
| Providers / import / settings write | — | settings R | — | R/W | R/W |

\*Analyst/readonly: chat según seed (`chat.execute` no; historial all sí en An/Ro).

---

## 7. Trabajo restante (P0b checklist)

- [ ] Auditar cada modal v2 restante (webhooks, autoscaling, settings, models) línea a línea y añadir filas a §4.
- [ ] Tests: `developer` sin `sandboxes.security` no puede PATCH policy=open.
- [ ] Tests: `developer` sin `agents.quota` → campos budget disabled + API 403.
- [ ] CI: toda ruta mutante y toda `gm_*` mapeada a un código de esta matriz.
- [ ] Seed SQL alineado 1:1 con §2.
- [ ] i18n tooltips `Requires …`.

---

## 8. Referencias

- [`PLAN_RBAC_AND_KEYCLOAK.md`](PLAN_RBAC_AND_KEYCLOAK.md) — decisiones grill + fases  
- UI: `gratia-frontend/public/lib/admin/{shell,knowledge,sandboxes}.js` · pages `admin/discover/*` · `admin/build/*`  
- Avatares: plan §1 · GTM §2.1  
