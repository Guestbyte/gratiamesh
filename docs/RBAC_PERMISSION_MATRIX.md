# RBAC — Permission matrix (resources × roles × forms)

> **Living document** (grill 2026-08-30: option **B**). Source of truth for the expanded catalog and **form/action → permission** mapping.  
> Parent plan: [`PLAN_RBAC_AND_KEYCLOAK.md`](PLAN_RBAC_AND_KEYCLOAK.md).  
> **Scope:** permissions **per resource type** (global on the instance), not ACL per `resource_id` (#6).

**Status:** complete draft for P0 seed + high-risk splits; refine field-by-field during P0b.

---

## 0. How to read this matrix

| Symbol | Meaning |
|---------|-------------|
| ✓ | Included in system role seed |
| · | Not included (custom role may add it) |
| R | Read-only via `*.read` / `metrics.view` |
| UI | Affects disable/hide in forms (not API only) |

**System roles (columns):** `SA` = superadmin · `Ad` = admin · `Dv` = developer · `An` = analyst · `Ro` = readonly · `Op` = operator  

**User groups (P1):** do not add new permissions; they assign these roles to memberships (`platform-team`, `builders`, `auditors`, …). See plan §1.3.

---

## 1. Catalog by domain (resource → permissions)

### 1.1 Shell & identity

| Code | What it authorizes |
|--------|----------------|
| `ui.admin_access` | Enter `/admin` |
| `users.read` | List/view users |
| `users.manage` | CRUD users, enable/disable |
| `rbac.assign` | Assign **system** roles to users (Users UI) |
| `rbac.manage` | Create custom + edit matrix (Manage/RBAC) |
| `platform_assistant.use` | Open assistant widget (tools = other perms) |
| `audit.read` | List `audit_events` / `audit.search` (incl. `rbac.denied`) |
| `chat.execute` | Chat `/app` and playground with model |
| `chat.view_own_history` | Own history |
| `chat.view_all_history` | Other users' history |

### 1.2 Discover — data / knowledge

| Code | What it authorizes |
|--------|----------------|
| `knowledge.create` | New collection |
| `knowledge.read` | View knowledge + docs + findings (read) |
| `knowledge.update` | Collection metadata (name, embedding, extraction, schedule, discovery_profile, graph JSON) |
| `knowledge.delete` | Delete collection |
| `knowledge.upload` | Upload / delete docs in collection |
| `knowledge.sync` | Sync remote source |
| `knowledge.reindex` | Reindex |
| `knowledge.probe` | Probe source connection |
| `knowledge.test_retrieval` | Test RAG / search |
| `knowledge.discovery_scan` | Launch Data Intelligence scan |
| `knowledge.findings_manage` | Validate / reject / promote findings (glossary, DP candidates, PII) |
| `knowledge.graph_write` | Mutate graph (nodes/edges / agent writes) |
| `datasources.create` / `read` / `update` / `delete` / `probe` | Connections + secrets on create/update |
| `data_retrievers.create` / `read` / `update` / `delete` / `sync` | SQL ingest pipelines (Knowledge → Ingest; Connection↔collection) + sync-now |
| `data_agents.create` / `read` / `update` / `delete` / `invoke` | Data agents + Ask/run |

### 1.3 Build — agents / tools / sandboxes / models

| Code | What it authorizes |
|--------|----------------|
| `agents.create` / `read` / `update` / `delete` | Agent CRUD (“basic” fields: prompt, LLM, knowledge bind, tools bind, RAG flags) |
| `agents.quota` | Edit agent token budgets / max rounds / FinOps (**UI split**) |
| `agents.publish` | Reserved (UI v2 not yet); seed SA/Ad |
| `llms.create` / `read` / `update` / `delete` | Models / LLM configs |
| `tools.create` / `read` / `update` / `delete` | CRUD tool + config JSON / MCP gate |
| `tools.invoke` | Try invoke |
| `tools.http_expose` | Function URL / HTTP expose settings |
| `sandboxes.create` / `read` / `update` / `delete` | CRUD + metadata (name, runtime) |
| `sandboxes.commands` | Commands: schema, **source code**, timeout, enabled |
| `sandboxes.security` | `script_policy` (esp. open) + `egress=web` |
| `sandboxes.publish` | Publish MCP snapshot |
| `sandboxes.deploy` | Deploy: replicas, CPU/mem, autoscale |
| `sandboxes.runtime` | Stop / restart pods |
| `sandboxes.invoke` | Test command / MCP invoke |
| `sandboxes.logs` | Pod logs |

### 1.4 Operate & Manage

| Code | What it authorizes |
|--------|----------------|
| `jobs.read` / `jobs.manage` | View jobs / retry-cancel-delete (Jobs page with `?status=failed`) |
| `webhooks.read` / `webhooks.manage` | Webhooks |
| `autoscaling.read` / `autoscaling.manage` | Autoscaling |
| `metrics.view` | Metrics dashboards |
| `settings.read` / `settings.manage` | App settings / branding |
| `providers.manage` | Bifrost providers |
| `import_export.manage` | Import / export |

---

## 2. Seed matrix: permission × system role

Legend: ✓ seed · empty = no.

### 2.1 Shell, users, RBAC, chat, assistant

| Permission | SA | Ad | Dv | An | Ro | Op |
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

| Permission | SA | Ad | Dv | An | Ro | Op |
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

| Permission | SA | Ad | Dv | An | Ro | Op |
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

*Note:* `developer` **does not** have `sandboxes.security`, `agents.quota`, or `tools.http_expose` by default (high risk / cost). Custom role or admin may grant them.

### 2.4 Operate & Manage

| Permission | SA | Ad | Dv | An | Ro | Op |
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

## 3. Custom role templates (Manage/RBAC UI)

Pre-ticks + preview + disclaimer: *“Apply to **all** resources of that type on the instance.”*

| Template | Core permissions | Avatar / use |
|-----------|-----------------|--------------|
| **Agents builder** | `ui.admin_access` + `agents.*` (no quota) + `knowledge.read` + `llms.read` + `tools.read` + `chat.execute` | “Agent admin” (type) |
| **Sandbox operator** | `ui.admin_access` + `sandboxes.read/create/update/commands/publish/deploy/runtime/invoke/logs` (**no** `security`) + `tools.read` | Sandbox tools ops |
| **Tools / commands only** | `ui.admin_access` + `tools.*` + `sandboxes.read/commands/invoke` | Developer tools only |
| **Knowledge / data steward** | `ui.admin_access` + all `knowledge.*` + `datasources.*` + `data_retrievers.*` + `data_agents.*` | Data steward UC-01 |
| **Read-only auditor** | `ui.admin_access` + all `*.read` + `metrics.view` + `jobs.read` + `audit.read` + `chat.view_all_history` | CISO / An |

No template “this sandbox id=…” (grill A).

---

## 4. Form / action → permission map (P0 high risk)

UI convention (**grill C**):
- **Nav / hubs:** without minimum permission → **hide** item.
- **Inside an already-open resource:** without permission for action/field → control **disabled** + tooltip `Requires \`code\`` (i18n). Do not hide the field: user sees the privilege ceiling.
- **Save:** one button; serializes only enabled fields; server re-validates. Dedicated actions (Reindex, Publish, Deploy, Sync) = own button disabled if that action's permission is missing.

### 4.1 Knowledge (`knowledge.js` / discover/knowledge)

| UI section / action | Permission |
|---------------------|---------|
| View list / detail | `knowledge.read` |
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
| Test retrieval (when in v2) | `knowledge.test_retrieval` |
| Inline secrets on create (S3/Git/M365/Drive) | `knowledge.create` (rotate secret = `knowledge.update` + same form) |

### 4.2 Sandboxes (`sandboxes.js`)

| UI section / action | Permission |
|---------------------|---------|
| View list / detail / invocations (read) | `sandboxes.read` |
| Create / rename / runtime select | `sandboxes.create` / `update` |
| Delete | `sandboxes.delete` |
| **Commands** (code, schema, timeout) | `sandboxes.commands` |
| script_policy / egress (esp. open / web) | `sandboxes.security` |
| Publish snapshot | `sandboxes.publish` |
| Deploy replicas / CPU / mem / autoscale | `sandboxes.deploy` |
| Stop / restart | `sandboxes.runtime` |
| Test invoke | `sandboxes.invoke` |
| Logs | `sandboxes.logs` |

Example: user with `deploy` but not `commands` → replicas editable; code editor **disabled**.

### 4.3 Tools

| Section / action | Permission |
|------------------|---------|
| CRUD + config JSON / MCP gate | `tools.create/update/delete` |
| Try invoke | `tools.invoke` |
| HTTP expose / Function URL | `tools.http_expose` |

### 4.4 Agents

| Section / action | Permission |
|------------------|---------|
| Basic CRUD (prompt, LLM, knowledge, tools bind, flags) | `agents.create/update/delete` |
| Agent token budget / max rounds / spend caps | `agents.quota` |
| Playground run | `chat.execute` (+ `agents.read`) |

### 4.5 Datasources / data retrievers / data agents

| Resource | Actions → permission |
|---------|-------------------|
| Datasources | CRUD → `datasources.*`; Probe → `datasources.probe` |
| Data retrievers | CRUD → `data_retrievers.*`; Sync now → `data_retrievers.sync` |
| Data agents | CRUD → `data_agents.*`; Ask → `data_agents.invoke` |

### 4.6 Users / RBAC UI

| Action | Permission |
|--------|---------|
| View Users | `users.read` |
| Create/edit user | `users.manage` |
| Multi-select roles on user page | `rbac.assign` |
| View Manage/RBAC page (read) | `rbac.assign` **or** `rbac.manage` |
| Create custom / edit matrix / templates | `rbac.manage` |
| Assistant asks to change roles | **No tool** → link to `/admin/manage/rbac` or Users |

---

## 5. Nav `/admin` ↔ minimum permission

| Nav item | Show if |
|----------|------------|
| Discover/Knowledge | `knowledge.read` |
| Discover/Datasources | `datasources.read` |
| Discover/Data Retrievers (page removed; SQL ingest on Knowledge) | `data_retrievers.read` |
| Build/Models | `llms.read` |
| Build/Agents | `agents.read` |
| Build/Data Agents | `data_agents.read` |
| Build/Tools | `tools.read` |
| Build/Sandboxes | `sandboxes.read` |
| Build/Playground | `chat.execute` ∧ `ui.admin_access` |
| Operate/Jobs | `jobs.read` (manage: `jobs.manage`) |
| Operate/Webhooks | `webhooks.read` |
| Operate/Autoscaling | `autoscaling.read` |
| Operate/Metrics | `metrics.view` |
| Manage/Users | `users.read` |
| Manage/RBAC | `rbac.assign` ∨ `rbac.manage` |
| Manage/Groups | P1: `rbac.manage` ∨ `users.manage` |
| Manage/Settings | `settings.read` |
| Manage/Import-Export | `import_export.manage` |
| Product / My Documents | **Does not** require `ui.admin_access` — entry from `/app` |

Without `ui.admin_access` → hard redirect out of `/admin` (except agreed end-user routes).

---

## 6. “Resource × user type” view (executive summary)

| Resource (type) | Op (employee/student) | An / Ro (CISO/FinOps) | Dv (builder) | Ad | SA |
|----------------|:--------------------:|:---------------------:|:------------:|:--:|:--:|
| Chat `/app` + My Documents | use | use* | use | use | use |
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

\*Analyst/readonly: chat per seed (`chat.execute` no; all history yes on An/Ro).

---

## 7. Remaining work (P0b checklist)

- [ ] Audit each remaining v2 modal (webhooks, autoscaling, settings, models) line by line and add rows to §4.
- [ ] Tests: `developer` without `sandboxes.security` cannot PATCH policy=open.
- [ ] Tests: `developer` without `agents.quota` → budget fields disabled + API 403.
- [ ] CI: every mutating route and every `gm_*` mapped to a code in this matrix.
- [ ] Seed SQL aligned 1:1 with §2.
- [ ] i18n tooltips `Requires …`.

---

## 8. References

- [`PLAN_RBAC_AND_KEYCLOAK.md`](PLAN_RBAC_AND_KEYCLOAK.md) — grill decisions + phases  
- UI: `gratia-frontend/public/lib/admin/{shell,knowledge,sandboxes}.js` · pages `admin/discover/*` · `admin/build/*`  
- Avatars: plan §1 · GTM §2.1  