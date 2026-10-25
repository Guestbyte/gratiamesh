# Plan: RBAC local + grupos + gate Admin UI (+ OIDC Keycloak)

> Gestión de **quién** puede entrar al shell admin (`/admin`) y **qué** puede hacer (API + nav), más **grupos de usuarios** y roles/permisos in-house. OIDC/Keycloak queda como fase posterior opt-in, sin bloquear el MVP de permisos.
>
> Alineado con `DIFY_VS_GRATIAMESH_ANALYSIS.md` §11.7 · `docs/private/TODO.md` · NN 01 (PAR ≠ este plan) · NN 24 (checklist IdP) · [`PLAN_AGENT_IDENTITY.md`](PLAN_AGENT_IDENTITY.md) (NHI ≠ rol humano).

**Estado:** **P1 + P2 + UI polish** (user_groups, Groups UI, effective perms UNION, legacy `users.role` out of authz, tooltips/empty-state; 2026-09-05) · **reanálisis 2026-10-19: los roles no se reabren.** ACL opcional por agente/knowledge (`resource_acl`, abierta si no hay filas) y login OIDC híbrido están en producto. Export de auditoría: `GET /api/v1/audit-events/export` (el push sigue siendo el webhook `audit.recorded`).  
**Prioridad:** 🟡 **P3** IdP cuando piloto enterprise  
**Complejidad:** `L`–`XL` por fases (ver §11) · **Riesgo:** alto (authz en ~todas las rutas) · **Superficie:** `auth/`, `rbac/`, `handlers/`, `migrations/`, `v2` shell · platform tools · audit/webhooks  

---

## 0. Decisión de producto (2026-08-30)

| Pregunta | Decisión |
|----------|----------|
| ¿Prioridad ahora? | **Sí:** permisos de usuarios + grupos + control de acceso al UI admin y acciones dentro. |
| ¿OIDC/Keycloak en el mismo MVP? | **No.** Login local + RBAC primero. OIDC = fase **P3** (mismo plan, no otro doc). |
| ¿Permisos finos en mutaciones desde P0? | **Sí (grill).** `ui.admin_access` = solo gate `/admin`; cada write exige su permiso. |
| ¿Lecturas API en P0b? | **Híbrido (grill C):** Manage/Operate sensibles con `*.read`; listados Build/Discover siguen `withAuth` hasta P0.5. |
| ¿Rol system `teacher` en P0? | **No (grill C).** Docente = `developer` + recorte / custom; seed teacher opcional en P1/pack. |
| ¿Product / My Documents? | **Acceso desde `/app` sin `ui.admin_access` (grill C).** Nav `/admin` Product opcional; no atar end-user al shell admin. |
| ¿Multi-rol por usuario? | **Sí (grill A).** Unión de permisos vía `user_roles` N:N (+ grupos en P1). |
| ¿Quién hace `rbac.manage`? | **Híbrido (grill C):** `admin` = `rbac.assign` (roles system); `superadmin` = `rbac.manage` (custom/matriz). |
| ¿Último superadmin? | **Bloquear en API (grill A).** 409 si se intenta quitar el último; sin depender de emergency env para el camino feliz. |
| ¿Columna `users.role`? | **Deprecar en P0 con sync (grill C):** authz = permisos; `role` derivado en `/me` (`admin` si `ui.admin_access`); drop columna = P2. |
| ¿`platform_assistant.use`? | **También `developer` (grill B).** Discovery filter + execute deny. Mapa tool→perm = **mismo que API HTTP**; `platform_assistant.use` solo abre el widget (**grill C**). |
| ¿Admin de “un” sandbox/agente? | **No en P0/P1 (grill A).** Solo scopes **por tipo** (`sandboxes.*`, `agents.*` globales). ACL por `resource_id` = #6 / fase posterior. UI no promete “compartir este objeto”. |
| ¿UI rol custom? | **Plantillas + preview + disclaimer alcance global (grill C).** |
| ¿Assistant toca RBAC? | **No (grill).** Sin `gm_*` de roles/permisos/grupos. El assistant **redirige** al user a `/admin/manage/rbac` (y Groups en P1). |
| ¿Asignar rol a user? | **Solo en Users (grill A).** `/admin/manage/users` = multi-rol picker. Manage/RBAC = definir roles/matriz, no membership. |
| ¿Quién ve menú RBAC? | **`rbac.manage` o `rbac.assign` (grill B):** admin ve catálogo en read-only; solo superadmin edita matriz. |
| ¿Granularidad forms? | **Matriz obligatoria (grill B):** [`RBAC_PERMISSION_MATRIX.md`](RBAC_PERMISSION_MATRIX.md) — dominio datos ampliado + splits alto riesgo (sandbox commands≠deploy, findings, quota, …). |
| ¿UI sin permiso? | **Híbrido (grill C):** nav oculta secciones; dentro del modal, controles **disabled + tooltip** `Requires \`code\``. |
| ¿Deep-link sin `*.read`? | **Dentro de `/admin`: empty state (grill B)** con mensaje + permiso faltante + link atrás. Sin `ui.admin_access` → ya redirect `/app`. |
| ¿Save con campos mixtos? | **Disabled por campo + un Save (grill).** Payload solo lo permitido; acciones sueltas (Publish/Deploy) se desactivan enteras si falta su perm. |
| ¿Cuándo filtrar UI? | **Esperar `/me` + permissions (grill A).** Skeleton shell; sin FOUC de controles privilegiados. |
| ¿Audit al denegar RBAC? | **Híbrido (grill C)** + tools misma política + webhook `EventRbacDenied` opt-in + retención 90d. **Lectura:** permiso `audit.read` (**grill A**) — seed SA/Ad/An/Ro; gate de `audit.search` / API list. |
| ¿P1 user_groups? | **Solo roles + members (grill A).** Sin cost_center/ACL/default agent en P1. **CRUD grupos:** `users.manage` ∨ `rbac.manage` (cerrado 2026-09-05). |
| ¿Multi-tenant (`tenant_id`) en P0? | **No.** Instancia single-tenant. Schema *forward-compatible* (`tenant_id` nullable / default nil UUID) sin exponer multi-tenant SaaS. |
| ¿Casbin / Keycloak Authorization Services? | **No** en P0–P2. Resolver custom `HasPermission` + cache. |
| ¿PAR / ACL de documentos? | **Fuera de este plan.** Es roadmap **#6** (NN 01). Este plan es **plano de control** (API + UI), no filtro de chunks. |
| ¿NHI / `ga_*`? | **Fuera.** Principal `kind=agent` en [`PLAN_AGENT_IDENTITY.md`](PLAN_AGENT_IDENTITY.md). Catálogo de permisos marca `assignable_to=user\|agent\|both` para no contaminar roles humanos. |

**Opción C sigue vigente** (local + RBAC in-house + OIDC opcional), pero **orden de entrega cambiado**: C (RBAC) → grupos humanos → gate UI → OIDC (B/D).

**Fuentes de avatares (investigación 2026-08-30):**  
[`informe-go-to-market…`](private/docs/informe-go-to-market-gratiamesh-paridad-sofia.md) §1 + §2.1 · [`PLAN_USE_CASES.md`](private/docs/PLAN_USE_CASES.md) · [`EDUCATION_QUICKSTART.md`](EDUCATION_QUICKSTART.md) · [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) §10 (packs IdP & Access) · TODO § *GTM KPIs by avatar*.

---

## 1. Encaje con avatares GTM, UC y estructura de grupos

> **Objetivo de este apartado:** que roles / permisos / `user_groups` no nazcan como “lista de botones de admin”, sino como **cubiertas de los interlocutores que compran y usan** GratiaMesh. Documentación previa a implementación; no código.

### 1.1 Distinción crítica: avatar ≠ rol de producto

| Concepto | Qué es | Ejemplo |
|----------|--------|---------|
| **Avatar GTM** | Persona comercial / influencia en compra o adopción | Platform IA, CISO, FinOps, Educación |
| **Rol RBAC** | Set de permisos en la instancia | `admin`, `developer`, `operator` |
| **User group** | Contenedor operativo (equipo / aula / depto) | `platform-team`, `aula-3b`, `dept-hr` |
| **UC** | Caso de uso wedge | UC-01 interno, UC-02 tutor, UC-07 Murcia |

Un mismo avatar puede materializarse en **varios** roles según el cliente (el CISO a veces solo audita = `analyst`; a veces configura políticas = `admin`).  
Los **grupos** modelan la organización; los **roles** modelan capacidades. No inventar un rol por cada avatar si un rol existente + grupo basta.

### 1.2 Inventario de avatares (GTM §1 / §2.1) → necesidades de acceso

| ID | Avatar | Pregunta de éxito (GTM) | ¿Entra `/admin`? | Necesidades de permiso (plano de control) | Qué **no** resuelve solo RBAC |
|----|--------|-------------------------|---------------|-------------------------------------------|-------------------------------|
| **A** | **Platform IA** (primario) | Piloto → prod sin reescribir | **Sí** | CRUD agents/knowledge/tools/LLMs; sandboxes; jobs; settings; providers; import/export; `platform_assistant.use`; `rbac.manage` (o delegar) | Time-to-index KPI UI; ARS API (#1) |
| **B** | **CISO / GRC** | Auditar y frenar Shadow AI | **Sí** (a menudo read-heavy) | `metrics.view`; `jobs.read`; `agents.read` / `knowledge.read`; inventario modelos (`llms.read`); settings **read**; futuro `audit.read` / auth events; **no** suele necesitar `tools.invoke` libre | ACL documento (**#6 PAR**); % citas verificables; % tráfico Shadow AI fuera de `/v1` |
| **C** | **FinOps** | Gasto predecible + ROI | **Sí** (Operate/Metrics) | `metrics.view`; `jobs.read`; ver cuotas (`users.read` limitado o futuro `finops.view`); **no** Build write ni `rbac.manage` | Atribución $/equipo (**grupos** + usage rollup); pause-HITL presupuesto (#1); ROI dashboard (#14) |
| **N** | **Negocio / ops (UC-01)** | Dejar de buscar en 6 sitios | **No** (chat) | `chat.execute`; `chat.view_own_history`; sin `ui.admin_access` | Thumbs/CSAT; deflexión ITSM (fuera producto) |
| **D/G** | **Educación / ONG / PYME** | Despliegue + uso con criterio | Docente **sí** / alumno **no** | Docente ≈ Build knowledge + agents + cuotas; alumno = `operator` (+ cuota pedagógica) | Presets G2 import; `student` como rule de cuota (G1) |
| **I** | **Integrador / partner** | Repetir piloto en N clientes | **Sí** (en lab del cliente) | Como Platform IA en fase install; a menudo **sin** `rbac.manage` permanente tras handoff | ARS/golden set como pack servicios (capa B GTM) |
| **P** | **Sector público / Murcia (UC-07)** | Tools públicas gobernadas | Ops municipales **sí**; ciudadano **no** como user GM | Ops: sandboxes, tools, agents, audit jobs; ciudadano: `/v1` vía API key / canal externo | Ciudadano ≠ fila `users` típica; API keys heredan principal — ver §1.6 |

**Avatar “Negocio”** del scorecard GTM no es un rol admin: es el **empleado** que usa el asistente → rol system **`operator`**.

### 1.3 Casos de uso → grupos semilla recomendados

Convención de nombres: `kebab-case`, prefijo opcional de UC solo en docs (`uc01-…` no obligatorio en DB).

#### UC-01 — Asistente de conocimiento interno (wedge enterprise)

| Grupo sugerido | Roles tipicos | Quién | Para qué |
|----------------|---------------|-------|----------|
| `platform-team` | `admin` o `superadmin` | Platform IA + 1–2 ops | Dueños de la instancia, settings, providers |
| `builders` | `developer` | AI eng / knowledge eng | Agents, knowledge, tools, playground |
| `auditors` | `analyst` o `readonly` | CISO / GRC / auditoría interna | Ver métricas, jobs, configs; no mutar |
| `finops` | custom **o** `analyst` + perm métricas | FinOps | Operate/Metrics; sin Manage users |
| `employees` / `end-users` | `operator` | Empleados negocio | Solo `/app` chat |

**Encaje KPI GTM:** atribución “tokens por equipo” (capa B/C) → membership en `builders` / `employees` / futuros `dept-*`; el rollup de usage es **#6/#7 / dashboard**, no el motor RBAC, pero **los grupos son el eje de atribución**.

#### UC-02 — Tutor con citas (educación / ONG)

| Grupo sugerido | Roles | Quién | Notas |
|----------------|-------|-------|-------|
| `coordinators` | `admin` | Coordinador pedagógico / IT centro | 1–2 personas; IdP pack después |
| `teachers` | custom **`teacher`** (P1) o `developer` recortado | Docentes | `ui.admin_access` + knowledge/agents CRUD del curso; **sin** providers/Bifrost ni import global |
| `students` / `aula-*` | `operator` (+ etiqueta student) | Alumnos | Sin `/admin`; cuotas G1 por rol/grupo ([`EDUCATION_QUICKSTART`](EDUCATION_QUICKSTART.md) G1–G2) |

**Rol product `teacher` (recomendado P1, no P0 obligatorio):**

| Permiso | teacher | student (`operator`) |
|---------|:-------:|:--------------------:|
| `ui.admin_access` | ✓ | |
| `knowledge.create/read/update/reindex` | ✓ | |
| `agents.create/read/update` | ✓ | |
| `chat.execute` | ✓ | ✓ |
| `users.manage` / `rbac.manage` / `providers.manage` | | |
| `tools.invoke` amplio / sandboxes | | (exam-mode: aún más restringido vía agent config) |

Hasta existir rol `teacher`, un centro puede: grupo `teachers` + rol `developer` (aceptando exceso de poder) **o** rol custom desde UI Manage/RBAC (P0d).

**G2 aulas:** un `user_group` por aula (`aula-3b`) con rol `operator` + `token_quota` por grupo (guardrails) — RBAC da membership; la cuota es otro subsistema.

#### UC-07 — Asistente público gobernado (Murcia / ayuntamiento)

| Grupo sugerido | Roles | Quién |
|----------------|-------|-------|
| `public-ops` | `admin` / `developer` | Equipo que publica comandos MCP / sandboxes |
| `public-auditors` | `analyst` | Intervención / CISO municipal |
| *(sin grupo ciudadanos)* | — | El ciudadano **no** es usuario de consola; consume canal `/v1` o front propio |

FinOps municipal mira cuotas del **agente público** (`token_quota` / `spend_cap` del agente), no un grupo “ciudadanos” en RBAC.

#### UC-03 / UC-04 (P2 — solo anticipar)

- UC-03 soporte: grupo `cx-agents` (`operator` + futuros tools CRM) — no inventar permisos CRM en P0.  
- UC-04 text-to-SQL: grupo `data-analysts` con `datasources.read|probe` + `data_agents.*` — encaja con rol `developer` o custom cuando llegue el UC.

### 1.4 Matriz avatar → rol system (atajo de implantación)

| Avatar | Rol system por defecto | Alternativa | Grupo típico |
|--------|------------------------|-------------|--------------|
| Platform IA | `admin` | `superadmin` (dueño instancia) | `platform-team` |
| CISO (solo lectura) | `analyst` / `readonly` | `admin` si configura guardrails | `auditors` |
| FinOps | `analyst` | custom `finops` (P0d) | `finops` |
| Negocio / empleado | `operator` | — | `employees` |
| Docente | `developer` (interim) → rol **custom** / P1 | quitar providers/rbac a mano | `teachers` (P1) |
| Alumno | `operator` | — | `students` / `aula-*` |
| Integrador (durante SOW) | `admin` temporal | quitar `rbac.manage` al cerrar | `platform-team` (guest) |
| Ops UC-07 | `developer` / `admin` | — | `public-ops` |

### 1.5 Permisos: cobertura vs gaps por avatar

**Cubiertos en catálogo P0 (§4.3 del plan)** para avatares A/B/C/N/D:

- Gate admin: `ui.admin_access`  
- Build / Discover / Operate / Manage granulares  
- Chat end-user  

**Gaps conscientes (documentar; no bloquear P0):**

| Gap | Avatar | Mitigación | Cuándo |
|-----|--------|------------|--------|
| `finops.view` / usage por grupo | FinOps | Usar `metrics.view` + futuro rollup por `user_group_id` | Tras P1 + dashboard |
| `audit.read` (auth_events, tool invoke ledger) | CISO | Hoy logs/ops; tabla eventos en P3 OIDC / Murcia audit | P3 / plan Murcia |
| Rol system `teacher` / `student` | Educación | **Sin seed `teacher` (grill C):** `developer` + recorte / custom UI; alumnos = `operator` | P1 o pack UC-02 |
| Restringir “qué knowledge ve el user” | CISO + UC-01 multi-equipo | **PAR #6**, no este plan | Tras P1 |
| Ciudadano sin cuenta | UC-07 | API keys / canal externo; no `operator` masivo | Ya / Murcia |
| Quotas por rol `student` | Educación G1 | Guardrails rules referencian rol o group id | Tras RBAC P0 + guardrails |
| Integrador “break-glass” | Partner | Tiempo-limited role grant (futuro); hoy: quitar del grupo a mano | Post-P1 |

### 1.6 API keys (`sl_*`) y avatares

Las API keys son del **usuario** (o del agente NHI más adelante). Heredan el principal:

- Key de un `operator` → chat `/v1`, sin admin APIs.  
- Key de Platform IA → peligroso si se filtra (mismo poder que el user).  
- Ciudadano UC-07: preferible key de **servicio** / agente acotado (NHI) antes que key de admin.

P0 no rediseña API keys; P1+ documentar en UI: “esta key actúa como {user} con permisos X”.

### 1.7 UX por avatar (expectativa de consola)

| Avatar | Landing post-login | Nav que debe ver | Nav que no debe ver |
|--------|--------------------|------------------|---------------------|
| Platform IA | `/admin/` | Todo o casi | — |
| CISO | `/admin/operate/metrics` o overview | Discover read, Operate read, Manage settings **read** | Create agent, Delete user, Providers write |
| FinOps | `/admin/operate/metrics` | Metrics, Jobs read | Build writes, Users, RBAC |
| Negocio | `/app/` | Chat | Todo `/admin` |
| Docente | `/admin/discover/knowledge` o Build agents | Knowledge, Agents, Playground | Providers, Import/Export, Users (salvo coordinador) |
| Alumno | `/app/` | Chat tutor | `/admin` |
| Ops Murcia | `/admin/build/sandboxes` / tools | Sandboxes, Tools, Agents, Jobs | (opcional) RBAC |

Hard gate: sin `ui.admin_access` → nunca shell admin (cierra el gap actual).

### 1.8 Packs de servicio OSS ↔ RBAC

De [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) §10:

| Pack | Qué configura el servicio en RBAC |
|------|-----------------------------------|
| **IdP & Access** | P3 OIDC + mapeo groups IdP → `user_groups` / roles |
| **UC-01 Internal Help** | Seed grupos `platform-team`, `builders`, `employees`, `auditors` |
| **UC-02 Tutor** | Seed `teachers` / `students` (+ rol `teacher` si existe) |
| **ENS / Compliance** | Rol `readonly`/`analyst` para auditores externos; evidencia de grants |

El software OSS trae el **motor**; el pack trae el **seed organizacional** del cliente.

### 1.9 Decisiones de diseño derivadas de avatares (lock)

1. **`operator` sin `ui.admin_access`** — cubre Negocio, alumnos, y la mayoría de “users” legacy. **(grill 2026-08-30: gate `/admin` = solo este permiso.)**  
2. **`analyst` / `readonly` con admin UI** — cubre CISO/FinOps sin dar Build write. **(grill: sí llevan `ui.admin_access` en seed P0.)**  
3. **No crear rol `ciso` ni `finops` en seed P0** — se cubren con `analyst` + grupos; roles custom en UI si el cliente lo pide.  
4. **No rol system `teacher` en P0** — **(grill: opción C)** documentar “usar `developer` + quitar permisos / rol custom” hasta P1 o pack UC-02; no alias mágico en código.  
5. **Grupos `dept-*` / `aula-*` son convención**, no tipo distinto en schema — un solo `user_groups`. **(grill: `user_groups` = P1; P0 solo roles + asignación directa user→rol.)**  
6. **PAR y multi-tenant no se cuelan en P0** aunque CISO/FinOps los pidan en capa C del scorecard — mensaje GTM: no firmar como día 1.  
7. **Presets / seed demo** (post-P1): JSON o migración opcional `seed_rbac_uc01_groups` documentado en pack, no obligatorio en `make dev` mínimo.  
10. **Scopes por tipo, no por instancia de recurso (grill A)** — rol “sandbox operator” = todos los sandboxes; no “solo murcia-tour”. Documentar en UI Manage/RBAC. ACL por id → roadmap #6.  
11. **Manage/RBAC UX** — plantillas + preview + disclaimer global (**grill C**).  
12. **Assistant no gestiona RBAC** — redirige a `/admin/manage/rbac`; sin tools de permisos (**grill**).

### 1.10 Checklist de aceptación orientada a avatares (antes de cerrar P0–P1)

- [ ] Empleado (`operator`) no abre `/admin` (E2E).  
- [ ] Platform IA (`admin`) crea agent + knowledge.  
- [ ] Usuario en grupo `auditors` con rol `analyst` ve Metrics y no puede `POST /agents`.  
- [ ] FinOps en grupo `finops` ve Metrics; 403 en `/api/v1/users` manage.  
- [ ] Docente (custom o `developer`) gestiona knowledge; alumno solo `/app`.  
- [ ] `/auth/me` lista `permissions` y `groups` usados por la nav.  
- [ ] Documentado en runbook: “cómo dar acceso CISO read-only en 2 minutos” (grupo + rol).

---

## 2. As-is (código, ago 2026)

| Pieza | Estado |
|-------|--------|
| Auth local Argon2id + JWT cookie + `sl_*` | ✅ |
| `users.role` CHECK `admin` \| `user` | ✅ binario |
| `AdminMiddleware` / `withAdmin` / `requireAdmin` | ✅ writes + `/api/v1/admin/*` |
| Lecturas API (GET agents/knowledge/tools/…) | ⚠️ **cualquier autenticado** |
| Login redirect `user` → `/app`, else → `/admin` | ✅ soft |
| `AdminLayout` exige **solo** sesión, **no** rol admin | ❌ gap |
| Nav `/admin` filtrada por permiso | ❌ |
| Tablas `roles` / `permissions` / `user_roles` / `user_groups` | ❌ |
| `internal/rbac` + `HasPermission` | ❌ |
| OIDC / `tenant_id` en users | ❌ |
| `tool_groups` | ✅ **otro concepto** (toolbox agentes; no ACL humanos) |

Enforcement real = API. UI admin es **descubrible** por un `user` con cookie válida.

---

## 3. Tres “grupos” (glosario — no mezclar)

| Término | Qué es | Plan / roadmap |
|---------|--------|----------------|
| **`user_group`** | Conjunto de **humanos** (equipo IT, soporte, docentes…). Membresía + roles efectivos vía grupo. | **Este plan P1** |
| **`tool_group`** | Carpetas de tools para agentes / platform assistant. | Ya existe (`00052`) — **no tocar** como RBAC |
| **`resource_group` + PAR** | Scope de recursos + **qué chunks** ve el modelo. | Roadmap **#6** / NN 01 — **después** de este plan |

OIDC “groups” del IdP se **mapean** a `user_group` y/o roles en **P3**, no inventan un cuarto modelo.

---

## 4. Modelo mental: Capability → Permission → Role → Assignment

```text
Permission (código estable)     ej. agents.create, ui.admin_access, users.manage
       ↑
Role (system o custom)          ej. admin, developer, operator
       ↑
Assignment                      user_roles  ∪  user_group_roles → miembros
       ↑
Effective set                   UNION de permisos; deny solo vía “sin grant”
```

- **Deny-by-default** en acciones sensibles (writes, Manage, Operate mutante).
- Lecturas: **P0b híbrido (grill C)** — Manage/Operate sensibles (`users`, settings, jobs admin, …) ya con `*.read`; listados Build/Discover pueden seguir `withAuth` hasta **P0.5**.
- Un usuario puede tener **varios roles**; efectivo = unión.
- Rol legacy `users.role='admin'` → seed membership rol system `admin` (compat); columna se depreca tras P1.

### 4.1 Capacidad de shell Admin UI

Permiso atómico:

| Code | Efecto |
|------|--------|
| `ui.admin_access` | Puede cargar shell `/admin/*` (hard gate en layout + middleware SPA/API). Sin él → redirect `/app/` (o 403 API). |

Roles system con `ui.admin_access`: `superadmin`, `admin`, `developer`, `analyst`, `readonly` (si se quiere “ver admin sin mutar”).  
Rol `operator` (end-user / chat): **sin** `ui.admin_access` → solo `/app`.

### 4.2 Roles system (P0)

| Rol | `ui.admin_access` | Intención |
|-----|-------------------|-----------|
| `superadmin` | sí | Instancia: users, RBAC, settings, import/export, providers |
| `admin` | sí | Igual menos “romper RBAC system” / emergency |
| `developer` | sí | Build: agents, knowledge, tools, sandboxes, playground; sin Manage users/RBAC |
| `analyst` | sí | Operate/Discover read: métricas, jobs view, runs; sin mutate |
| `readonly` | sí | Solo lecturas admin |
| `operator` | **no** | Chat `/app` + APIs chat; sin shell admin |

Custom roles: combinaciones del catálogo (§4.3). Solo `superadmin` / `rbac.manage` editan roles system? **No** — roles `is_system` son **no editables**; custom sí.

### 4.3 Catálogo de permisos + mapeo nav `/admin`

> **Fuente de verdad ampliada:** [`RBAC_PERMISSION_MATRIX.md`](RBAC_PERMISSION_MATRIX.md) (recurso × rol × formulario). Resumen YAML histórico abajo; ante conflicto, gana la matriz.

```yaml
# assignable_to: user | both (agent subset → PLAN_AGENT_IDENTITY)
# Verbos knowledge/sandboxes/tools/data_* ampliados — ver MATRIX §1
permissions:
  ui:
    - admin_access
  users:
    - read | manage
  rbac:
    - assign | manage
  agents:
    - create | read | update | delete | publish | quota
  knowledge:
    - create | read | update | delete | upload | sync | reindex | probe
    - test_retrieval | discovery_scan | findings_manage | graph_write
  tools:
    - create | read | update | delete | invoke | http_expose
  sandboxes:
    - create | read | update | delete | commands | security
    - publish | deploy | runtime | invoke | logs
  llms:
    - create | read | update | delete
  datasources:
    - create | read | update | delete | probe
  data_retrievers:
    - create | read | update | delete | sync
  data_agents:
    - create | read | update | delete | invoke
  chat:
    - execute | view_own_history | view_all_history
  jobs:
    - read | manage
  webhooks:
    - read | manage
  autoscaling:
    - read | manage
  metrics:
    - view
  settings:
    - read | manage
  providers:
    - manage
  import_export:
    - manage
  platform_assistant:
    - use
  audit:
    - read                  # list audit_events + audit.search tool
```
**Nav ↔ permiso mínimo:** ver matriz §5 (Product/My Documents **sin** `ui.admin_access`).

---

## 5. Modelo de datos

Migración nueva correlativa (hoy último: `00070` → **`00071_rbac_user_groups.sql`**).  
**No** usar el nombre histórico `00031_rbac_oidc.sql` (00031 ya es token quotas).

### 5.1 Tablas P0–P1

```sql
-- permissions: catálogo global (seed)
CREATE TABLE gratia.permissions (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code        TEXT NOT NULL UNIQUE,           -- 'agents.create'
    description TEXT NOT NULL DEFAULT '',
    assignable_to TEXT NOT NULL DEFAULT 'user'
        CHECK (assignable_to IN ('user', 'agent', 'both'))
);

CREATE TABLE gratia.roles (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        TEXT NOT NULL UNIQUE,           -- single-tenant: unique global
    description TEXT NOT NULL DEFAULT '',
    is_system   BOOLEAN NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE gratia.role_permissions (
    role_id       UUID NOT NULL REFERENCES gratia.roles(id) ON DELETE CASCADE,
    permission_id UUID NOT NULL REFERENCES gratia.permissions(id) ON DELETE CASCADE,
    PRIMARY KEY (role_id, permission_id)
);

CREATE TABLE gratia.user_roles (
    user_id    UUID NOT NULL REFERENCES gratia.users(id) ON DELETE CASCADE,
    role_id    UUID NOT NULL REFERENCES gratia.roles(id) ON DELETE CASCADE,
    granted_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    granted_by UUID REFERENCES gratia.users(id),
    PRIMARY KEY (user_id, role_id)
);

-- P1: grupos de usuarios
CREATE TABLE gratia.user_groups (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        TEXT NOT NULL UNIQUE,
    description TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE gratia.user_group_members (
    group_id   UUID NOT NULL REFERENCES gratia.user_groups(id) ON DELETE CASCADE,
    user_id    UUID NOT NULL REFERENCES gratia.users(id) ON DELETE CASCADE,
    added_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    added_by   UUID REFERENCES gratia.users(id),
    PRIMARY KEY (group_id, user_id)
);

CREATE TABLE gratia.user_group_roles (
    group_id UUID NOT NULL REFERENCES gratia.user_groups(id) ON DELETE CASCADE,
    role_id  UUID NOT NULL REFERENCES gratia.roles(id) ON DELETE CASCADE,
    PRIMARY KEY (group_id, role_id)
);
```

**Efectivo:**

```sql
-- permisos del user = roles directos ∪ roles de grupos donde es miembro
```

### 5.2 Compat `users.role`

1. Seed roles system + permissions.  
2. `UPDATE … SET` / INSERT `user_roles`: todo `role='admin'` → rol `admin` (o `superadmin` solo para email seed `root`).  
3. Todo `role='user'` → rol `operator`.  
4. Mantener columna `users.role` **sincronizada** (write-path / derived):  
   - si tiene `ui.admin_access` → `admin`  
   - else → `user`  
5. **Authz no lee `users.role`** — solo permisos. `/me.role` = derivado para compat UI/login. **(grill C.)** Drop columna = P2.

### 5.3 OIDC (P3 only — schema diferido)

Tablas `oidc_providers`, `oidc_user_links`, `auth_events` como en diseño previo; **no** crearlas en `00071`. Ver §10.

Forward-compat opcional: `users.auth_method DEFAULT 'local'` en P0 (barato).

---

## 6. Backend

### 6.1 Paquete `internal/rbac`

```go
type Service interface {
    HasPermission(ctx context.Context, userID uuid.UUID, code string) (bool, error)
    ListEffective(ctx context.Context, userID uuid.UUID) ([]string, error)
    Invalidate(userID uuid.UUID) // tras grant/revoke / group membership
}
```

- Una query (UNION user_roles + group_roles) + **cache in-process TTL 60s** (invalidación explícita en writes RBAC).  
- **No** confiar en claim JWT de permisos (igual que hoy no se confía en `role` del token para authz).

### 6.2 Middleware

| Actual | Destino |
|--------|---------|
| `withAdmin` | **Eliminar:** cada ruta usa `RequirePermission("<recurso>.<acción>")`; el shell UI usa `ui.admin_access` aparte |
| `requireAdmin` en handlers | `RequirePermission(...)` específico |
| Nuevas rutas mutantes | permiso de dominio (`agents.create`, …) |

Patrón Chi:

```go
r.With(deps.RequirePerm("agents.create")).Post("/", h.Create)
r.With(deps.RequirePerm("agents.read")).Get("/", h.List)
```

**(grill 2026-08-30: opción B — fino desde P0b; no equivalencia gruesa `ui.admin_access` ≈ admin.)**

### 6.3 `/api/v1/auth/me` ampliado

```json
{
  "id": "...",
  "email": "...",
  "role": "admin",
  "permissions": ["ui.admin_access", "agents.read", "..."],
  "groups": [{ "id": "...", "name": "platform-team" }]
}
```

Frontend filtra nav con `permissions.includes(...)`.

### 6.4 API RBAC / groups

| Método | Path | Permiso |
|--------|------|---------|
| GET/POST | `/api/v1/rbac/roles` | `rbac.manage` (GET: también `users.manage` read-only?) |
| PATCH/DELETE | `/api/v1/rbac/roles/{id}` | `rbac.manage` · no system delete |
| PUT | `/api/v1/rbac/roles/{id}/permissions` | `rbac.manage` |
| GET | `/api/v1/rbac/permissions` | auth + `ui.admin_access` |
| PUT/DELETE | `/api/v1/users/{id}/roles` | `rbac.manage` |
| GET | `/api/v1/users/{id}/permissions` | self \| `users.manage` |
| CRUD | `/api/v1/user-groups` | `rbac.manage` |
| PUT/DELETE | `/api/v1/user-groups/{id}/members` | `rbac.manage` |
| PUT/DELETE | `/api/v1/user-groups/{id}/roles` | `rbac.manage` |

403 estable:

```json
{
  "error": "forbidden",
  "message": "missing permission: agents.create",
  "required_permissions": ["agents.create"]
}
```

Tras el 403, `RequirePerm` aplica la política de auditoría §6bis (log siempre; `audit_events` si el permiso denegado es sensible).

---

## 6bis. Auditoría de denegaciones RBAC (grill C)

Ya existe `gratia.audit_events` + `audit.Record` → `webhooks.EmitAuditRecorded`. Login audit = logs, no esa tabla.

| Capa | Qué | Cuándo |
|------|-----|--------|
| **Log** | `slog` con user_id, path, method, `required_permission`, status | **Siempre** en 403 de `RequirePerm` |
| **audit_events** | `action=rbac.denied`, `resource_type` del dominio, `detail` JSON `{permission, path, method}` | Solo denegaciones **sensibles**: mutaciones; `rbac.*` / `users.*`; `sandboxes.deploy\|commands\|security`; `providers.manage`; `import_export.manage`; intento API que exige `ui.admin_access` sin tenerlo |
| **Webhook outbound** | **Event type dedicado** `rbac.denied` / `EventRbacDenied` (**grill B**) — suscripción **opt-in** (CISO/SIEM). **No** reutilizar solo `EmitAuditRecorded` (evita inundar listeners de CRUD). La fila `audit_events` se inserta igual. |

**Tools platform (`gm_*`):** misma política que HTTP (**grill A**). En deny de execute: log siempre; `audit_events` si el permiso requerido es sensible; `detail` incluye `tool` (nombre `gm_…`) además de `permission` / path lógico.

**No** auditar en DB cada GET list denegado en P0.5 (ruido). UI disabled sin intento de API → no evento.

**Retención (grill B):** setting `audit_retention_days` (default **90**); job/reaper periódico borra `audit_events` (incl. `rbac.denied`) con `created_at` más antiguo. Misma familia que `job_retention_days`.

Permiso **`audit.read`** (**grill A**): listar/consultar `audit_events` (API y `audit.search`). Seed: `superadmin`, `admin`, `analyst`, `readonly`. No en `developer` / `operator` por defecto.

---

## 7. Frontend (admin UI)

### 7.1 Hard gate `/admin`

En `AdminLayout.astro` (y embed): tras `/auth/me`, si **no** `permissions` contiene `ui.admin_access` → `location = '/app/'` (o login).  
No basta el redirect de login.

**Deep-link a página sin `*.read` (grill):** si ya tiene `ui.admin_access` pero falta el permiso de esa ruta (ej. `sandboxes.read`) → **no** redirect genérico: mostrar **empty state** en la página (“Missing permission: `sandboxes.read`”) + link al hub `/admin/` o atrás. Motivo: debug de roles más claro que un bounce opaco.

### 7.2 Nav dinámica

`shell.js`: cada ítem declara `perm` (o lista OR). Filtrar **después** de `/auth/me` (skeleton hasta tener `permissions` — **grill A**, sin FOUC).  
Assistant widget: `platform_assistant.use` (no `role === 'admin'`).

### 7.3 Páginas nuevas (v2 Manage)

| Ruta | Contenido |
|------|-----------|
| `/admin/manage/rbac` | Roles system (view) + custom CRUD; matrix permiso × rol; **plantillas** (Agents builder, Sandbox operator, Read-only auditor, …); **preview** de capacidades; disclaimer: “aplican a **todos** los recursos de ese tipo en la instancia” (**grill C**) |
| `/admin/manage/groups` | User groups: members + roles del grupo (**P1**) |
| Users (existente) | **Único sitio P0** para asignar roles a un user (`rbac.assign`): multi-select roles + panel permisos efectivos (**grill A**) |

**Platform assistant y RBAC (grill):**  
No hay tools `gm_*` para listar/editar roles, permisos ni grupos. Si el user pide “dame acceso de developer” / “crea un rol”, el assistant **debe indicar** que vaya a **Manage → RBAC** (`/admin/manage/rbac`) — opcionalmente con link. Motivo: superficie de privilegio alta; mejor HITL humano en UI dedicada que tool-calling opaco.

Confirms: `window.gmConfirm` (nunca `window.confirm`).

### 7.4 UX operador

Login: si solo `operator` → `/app` (como hoy `user`).  
Deep-link `/admin/...` sin permiso → `/app` + toast opcional.

Tras cambios UI: **`make frontend-embed`**.

---

## 8. Matriz rol × capacidad (seed P0)

| Permiso \ Rol | superadmin | admin | developer | analyst | readonly | operator |
|---------------|:----------:|:-----:|:---------:|:-------:|:--------:|:--------:|
| `ui.admin_access` | ✓ | ✓ | ✓ | ✓ | ✓ | |
| `users.manage` | ✓ | ✓ | | | | |
| `rbac.assign` (poner roles **system** a users) | ✓ | ✓ | | | | |
| `rbac.manage` (custom + matriz) | ✓ | | | | | |
| Build writes (agents/tools/…) | ✓ | ✓ | ✓ | | | |
| Build/Discover reads | ✓ | ✓ | ✓ | ✓ | ✓ | |
| Operate manage (jobs/DLQ) | ✓ | ✓ | | | | |
| Operate/metrics read | ✓ | ✓ | ✓ | ✓ | ✓ | |
| `settings` / `providers` / import | ✓ | ✓ | | | | |
| `chat.execute` | ✓ | ✓ | ✓ | | | ✓ |
| `platform_assistant.use` | ✓ | ✓ | ✓ | | | |

\* **`admin`:** `rbac.assign` (roles system a users). **No** `rbac.manage` (custom/matriz) — eso es `superadmin`. **(grill C.)**  
`superadmin` = seed `root` (+ quien se asigne explícitamente).

**Platform assistant (grill B + doble capa):**  
1. **Build toolset:** solo se anuncian al LLM las `gm_*` cuyos permisos requeridos cumple el user (`HasPermission` por tool). Lo que no puedes usar **no existe** para el modelo (misma idea que MCP `allowed_tools`).  
2. **Execute:** la tool **vuelve a chequear** el mismo permiso del invocador antes de mutar. Nunca confiar solo en el filtro de discovery (prompt injection, race, cache stale, bug de mapping).  

Ej.: `developer` ve `gm_update_agent`; no ve (o no puede completar) `gm_deploy_sandbox` si falta `sandboxes.deploy`.  
Implementación: mapear cada `gm_*` → **el mismo permiso** que la ruta HTTP del recurso (`agents.update`, `sandboxes.deploy`, …). `platform_assistant.use` **no** se AND-ea en cada tool: solo controla widget/entrada al assistant (**grill C**).

**Riesgos residuales (aceptados / mitigar):**

| Riesgo | Mitigación |
|--------|------------|
| Cache de permisos TTL 60s → tool anunciada y luego revoke | Enforce en execute siempre; invalidar cache en grant/revoke |
| Mapping tool→perm incompleto | Test: toda `gm_*` tiene entrada en el mapa; CI falla si falta |
| Prompt injection pide tool no anunciada | Execute deny; no registrar éxito |
| Descripción de tools “filtra” pero agente hermano reusa toolset admin | Toolset se construye **por request** con el userID del contexto, nunca cache global de tools de otro user |

---

## 9. Relación con otros planes

| Plan / ítem | Relación |
|-------------|----------|
| Roadmap **#6** PAR / resource groups | Consume **membership** de `user_groups` (o mapeo posterior). No implementar PAR aquí. |
| Roadmap **#7** tokens/tenant | Tenant FinOps ≠ RBAC UI; OIDC groups sync puede alimentar ambos en P3. |
| **#3** NHI A+B / **#6** NHI C | Grants agente ⊂ catálogo `assignable_to`; no filas en `user_roles`. |
| `FEDERATION_PLAN` | Fase 0 tenant: este plan **no** exige tenant; federación sí más adelante. |
| `GITOPS_PLAN` | Import/export respeta `import_export.manage` (hoy admin-only). |
| End-user chat | Operators sin `ui.admin_access`; sin cambio de producto `/app`. |
| NN 24 Obot IdP checklist | Aplica en **P3** OIDC. |

---

## 10. OIDC / Keycloak (P3 — sin bloquear P0)

**Detalle operativo (2026-10-19):** [`PLAN_OIDC_SSO.md`](PLAN_OIDC_SSO.md) — viabilidad, schema, flujos, cookies, JIT vs invite, Keycloak/Entra.

Resumen:

- Libraries: `coreos/go-oidc/v3`; secrets cifrados (`PLAN_ENCRYPTION_AT_REST` / key en `make secrets-init`).
- Login **híbrido** (SSO + password local; grill 2026-10-19). Keycloak/Entra como **OP OIDC** (tile → `oidc/start`); no Gatekeeper delante de GM.
- **N IdPs** simultáneos; grants `source=oidc` aislados por `provider_id`.
- Identidad estable `(issuer, sub)`; JWT de sesión **sigue siendo GM** (HS256 cookie).
- Sesión: si `/auth/me` = 200, el login **no** muestra el form. IdP silencioso solo con `prompt=none` + hint (no se leen cookies de Entra/Keycloak).
- **JIT + dominio** y **sync de claims IdP → roles / user_groups GM** cada SSO (`PLAN_OIDC_SSO.md` §7–§8). No mapear permisos atómicos. Entra: App roles.
- Recovery: login local + `GRATIA_EMERGENCY_LOCAL_LOGIN` si IdP cae.
- UI: **Manage → Identity** (CRUD N IdPs + maps; no bloquear Settings) + botones en `/admin/login` y `/app/login`. Receta eval vs FinOps por grupo en [`RBAC.md`](RBAC.md).

**No estimar calendario**; disparador: piloto enterprise con Keycloak o Entra **después** de P0–P2 estables (RBAC ya cerrado).

---

## 11. Fases de implementación (orden de trabajo)

Formato AGENTS.md: Complejidad / ~LOC / riesgo / superficie / verificación.

| Fase | Scope | Métrica |
|------|-------|---------|
| **P0a** Schema + seed roles/permissions + migrate `users.role` → `user_roles` + sync legacy column | `M` / ~400 SQL+Go / medio / migrations+rbac / `make test` |
| **P0b** | `internal/rbac` + `RequirePerm` fino + matriz + **deny audit** (slog + `rbac.denied` sensible) | `L`–`XL` / ~800–1200 / alto / routes+forms+audit / matrix tests |
| **P0c** | `/auth/me` + permissions; **hard gate** `AdminLayout`; filtrar nav; widget | `M` / ~250 FE / medio / v2 shell / E2E login+forbidden |
| **P0d** | API + UI Manage/RBAC (roles custom + assign a users) | `L` / ~800 / medio / handlers+pages / E2E rbac |
| **P0.5** | Lecturas Build/Discover restantes: `withAuth` → `*.read`; cerrar enumeración por `operator` | `M` / ~400 / medio / routes_* / matrix tests |
| **P1** `user_groups` + members + group→roles + UI Groups | `M`–`L` / ~500 / medio / +E2E groups |
| **P2** Deprecar lectura de `users.role` en authz; docs `AUTH.md` / `RBAC.md` | `S` / ~150 / bajo | 
| **P3** OIDC Keycloak + audit events + sync groups | `XL` / ~1.5k+ / alto / oidc+UI / E2E mock IdP |

**Primera PR útil:** P0a+P0b+P0c (gate `/admin` + mutaciones ya finas; `analyst` no puede `POST /agents`).  
**Segunda:** P0d (gestión visible de roles).  
**Tercera:** P0.5 lecturas + **P1** grupos.  
**OIDC:** solo con detonante enterprise.

### Commits sugeridos (Conventional, inglés)

- `feat(db): RBAC permissions roles user_roles seed`
- `feat(rbac): HasPermission resolver and RequirePerm middleware`
- `feat(auth): expose effective permissions on /me`
- `feat(frontend): gate /admin and filter nav by permissions`
- `feat(handlers): RBAC roles API and manage UI`
- `feat(db): user_groups membership and group roles`
- `feat(oidc): …` (P3)

---

## 12. Tests

| Capa | Casos mínimos |
|------|----------------|
| Unit | Seed matrix §8; cache invalidate; system role immutable |
| Integration | Assign role → 403→200 en ruta; group role propagates |
| E2E | `operator` no entra `/admin`; `developer` no ve Manage/Users; `admin` assign custom role |

Playwright: `#app-confirm-ok` para deletes; no `page.on('dialog')` de app.

---

## 13. Riesgos

| Riesgo | Mitigación |
|--------|------------|
| Lock-out admin | Migración asigna roles; **API rechaza quitar el último `superadmin` (grill A)**; UI deshabilita la acción |
| Regresión APIs | Matriz de tests por ruta en P0b; `admin` seed debe conservar poder actual; `analyst` smoke 403 en writes |
| Performance | Cache 60s; una query UNION |
| Confundir tool_groups / user_groups / PAR | Glosario §3; nombres de tabla explícitos |
| Over-scope OIDC | P3 gated; P0 no crea tablas oidc |

---

## 14. Out of scope (explícito)

- SAML / LDAP directo (vía Keycloak en P3).  
- ABAC / Keycloak FGAP como motor de authz.  
- PAR L1/L2, resource_groups Azure-style (**#6**).  
- Multi-tenant SaaS billing.  
- NHI `ga_*` / agent_grants.  
- Export SIEM de audit (post P3).

---

## 15. Referencias

- Código: `internal/auth/admin_middleware.go`, `server/deps.go`, `routes_*.go`, `AdminLayout.astro`, `public/lib/admin/shell.js`
- `docs/private/TODO.md` — prioridad P0 RBAC (2026-08-30)
- `docs/private/docs/TODO_DEFERRED.md` — investigación Dify #5
- [`RBAC_PERMISSION_MATRIX.md`](RBAC_PERMISSION_MATRIX.md) — recurso × rol × formulario (grill B)
- `docs/private/docs/TODO_INVESTIGATIONS/01_resource-groups-azure.md` — PAR
- `docs/private/docs/TODO_INVESTIGATIONS/24_obot-mcp-k8s-idp-oauth.md` — IdP checklist
- `docs/PLAN_AGENT_IDENTITY.md` — NHI
- `docs/FEDERATION_PLAN.md` — prereq tenant (posterior)
- [`PLAN_AGENT_EVALUATION.md`](PLAN_AGENT_EVALUATION.md) — `eval.read` / `eval.manage` (mig 00072); handlers no deben usar `requireAdmin`/`ui.admin_access` encima de `withPerm`
- Keycloak / go-oidc — solo P3
