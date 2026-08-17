# Plan funcional: identidad de agente (NHI) y Sponsor accountable

> **legal-bot es alguien. Luis responde por él. Ana a veces solo pulsa el botón.**
>
> El agente es un ciudadano de primera clase: identidad propia, permisos propios, trazas propias. Un humano **Sponsor** es accountable. El agente **no** hereda el IAM del sponsor.
>
> **Capa (Three Laws):** Ley / Autoridad — no negociable en create/run.
> **Investigación:** [`TODO_INVESTIGATIONS/25_agent-identity-sponsor.md`](TODO_INVESTIGATIONS/25_agent-identity-sponsor.md)
> **Estado:** plan funcional (ago 2026) · **Prioridad:** prereq blando de #4 PAR y #5 RBAC · **Complejidad:** `L`–`XL` / ~1k+ LOC / riesgo alto / `auth`+`agents`+audit+UI

---

## 1. Relato canónico (se usa en todo el plan, UI y tests)

Tres roles distintos. Hoy GratiaMesh los colapsa en quien llama la API.

| Rol | En el relato | Qué hace | Qué no es |
|-----|--------------|----------|-----------|
| **Actor** | `legal-bot` | Ejecuta: lee knowledge, llama tools | Quien pulsó Enviar |
| **Trigger** | Ana, o nadie si es un cron | Dispara el run | El accountable |
| **Sponsor** | Luis (jefe de Legal) | Accountable por propósito y ciclo de vida | Un proxy de permisos; no hace falta que sea admin de GitHub |

Recursos del relato:

| Recurso | Ana | legal-bot | Efecto OBO (Ana ∩ bot) | Efecto autónomo (solo bot) |
|---------|-----|-----------|------------------------|----------------------------|
| Knowledge `contratos` | sí | sí (`knowledge.read`) | permitido | permitido |
| Knowledge `faq-publica` | sí | no | **denegado** (el bot no la tiene) | denegado |
| Tool `search_graph` | sí | sí (`tools.invoke`) | permitido | permitido |
| Tool GitHub write | no | no | denegado | denegado |

Luis puede ser sponsor **sin** tener `tools.invoke` sobre GitHub. Los grants se asignan al agente; no se copian del humano.

Fixture de tests / E2E: users `luis`, `ana`, `marta`; agent `indicator=legal-bot`; knowledge `contratos` y `faq-publica`; tool `search_graph`.

---

## 2. Qué cambia para el usuario

Hoy: crear un agente es configurar un prompt. Quien lo *ejecuta* aparece en logs. Nadie queda responsable si el agente corre solo o si Ana se va.

Después:

- Al crear legal-bot **hay que nombrar un Sponsor** (default: yo; en el relato, Luis).
- La ficha muestra identidad (UUID + indicator), sponsor, modo de actuación, grants y credenciales `ga_*`.
- Un run autónomo (cron, inbound MCP, Bearer `ga_*`) se autoriza **con los grants de legal-bot**, no con los de Luis ni los de Ana.
- Un chat de Ana se autoriza **con la intersección** Ana ∩ legal-bot (modo on-behalf-of / OBO).
- Toda traza muestra el triple: **quién actuó** (legal-bot), **quién invocó** (Ana o vacío), **quién es accountable** (Luis, snapshot).
- Si Luis se va sin transferir, legal-bot queda **huérfano** y se apaga. No sigue operando bajo un accountable fantasma.

```mermaid
flowchart LR
  subgraph hoy["Hoy"]
    H1["Ana llama API"] --> H2["Actor = Ana"]
    H2 --> H3["Permisos = los de Ana"]
    H3 --> H4["Log: user_id = Ana"]
    H4 --> H5["Si Ana se va: traza huérfana<br/>cron no tiene modelo"]
  end

  subgraph despues["Después"]
    D1["Run con modo explícito"] --> D2["Actor = legal-bot"]
    D2 --> D3["Permisos = grants del bot<br/>o Ana ∩ bot si OBO"]
    D3 --> D4["Log: actor + trigger + sponsor"]
    D4 --> D5["Luis sigue accountable<br/>aunque Ana ya no esté"]
  end
```

---

## 3. Vocabulario (API / UI / código)

| Término | En el relato | Qué no es |
|---------|--------------|-----------|
| **Principal** | Sujeto de authz: `kind=user` (Ana) o `kind=agent` (legal-bot) | El JWT a secas, ni el `indicator` |
| **Actor** | legal-bot cuando ejecuta RAG/tools | Ana al pulsar Enviar |
| **Trigger user** | Ana en chat; vacío en cron | El sponsor |
| **Sponsor** | Luis. V2: también un grupo | Admin de plataforma; no implica permisos técnicos del agente |
| **Owner** (V2) | Humano técnico: credenciales, config, grants | En V1 = sponsor (colapsado: Luis hace las dos cosas) |
| **Grant** | `knowledge.read → contratos` | Rol humano `developer` |
| **Modo autónomo** | Cron / `ga_*` / MCP inbound. Efectivo = grants(legal-bot) ∩ admin_gate | “Corre como Luis” o “como admin” |
| **Modo OBO** | Chat de Ana. Efectivo = Ana ∩ legal-bot ∩ admin_gate | Service account global (NN 24 lo prohíbe) |

`OWNER_AGENTS.md` sigue siendo el runbook de on-call (ARS 28). El Sponsor en BD es la fuente; la tabla ops se rellena desde ahí.

---

## 4. Vista funcional (diagramas)

### 4.1 Quién es quién

```mermaid
flowchart TB
  subgraph humanos["Humanos"]
    Luis["Luis<br/>Sponsor accountable"]
    Ana["Ana<br/>Trigger: pulsa Enviar"]
  end

  subgraph nhi["Ciudadano NHI"]
    Bot["legal-bot<br/>id UUID · indicator legal-bot<br/>credencial ga_*"]
  end

  subgraph grants["Grants del agente (propios)"]
    G1["knowledge.read → contratos"]
    G2["tools.invoke → search_graph"]
  end

  subgraph recursos["Recursos"]
    K["Knowledge contratos"]
    T["Tool search_graph"]
    GH["Tool GitHub write<br/>SIN grant"]
  end

  Luis -->|"accountable por propósito y ciclo de vida"| Bot
  Bot --> G1 --> K
  Bot --> G2 --> T
  Bot -.->|"no hereda IAM de Luis<br/>no tiene este grant"| GH
  Ana -.->|"dispara un run OBO<br/>no es el actor"| Bot
```

### 4.2 Dos modos del mismo agente

La credencial decide el modo. No se adivina.

```mermaid
flowchart TB
  Start["Request llega a GratiaMesh"] --> Auth{"¿Qué credencial?"}

  Auth -->|"cookie / sl_* de Ana"| OBO["Modo OBO<br/>en nombre de Ana"]
  Auth -->|"ga_* / cron / MCP inbound"| AUT["Modo autónomo<br/>legal-bot por sí mismo"]

  OBO --> Inter["Efectivo =<br/>Ana ∩ legal-bot ∩ admin_gate"]
  AUT --> Only["Efectivo =<br/>legal-bot ∩ admin_gate"]

  Inter --> Act1["Actor = legal-bot<br/>Trigger = Ana<br/>Sponsor = Luis"]
  Only --> Act2["Actor = legal-bot<br/>Trigger = vacío<br/>Sponsor = Luis"]

  Act1 --> Audit["Misma tabla de audit<br/>triple actor / trigger / sponsor"]
  Act2 --> Audit
```

En OBO, si algo se deniega, no es “Ana no tiene permiso” a secas: es la **intersección**. En autónomo Ana no pinta: si legal-bot toca algo que no debía, la pregunta de gobierno es *“Luis, ¿por qué este agente tenía ese grant?”*, no *“¿quién pulsó el botón?”*.

### 4.3 Pipeline de un run

```mermaid
sequenceDiagram
  participant Caller as Caller<br/>Ana o cron
  participant Auth as Auth<br/>Principal
  participant Mode as Acting mode
  participant Grants as Grant checker
  participant Tools as Tools / RAG
  participant Log as Audit + usage_log

  Caller->>Auth: Bearer sl_* o ga_*
  Auth->>Mode: Principal kind=user o agent
  Mode->>Grants: obo o autonomous
  alt denegado
    Grants-->>Caller: 403 agent_grant_denied<br/>actor + sponsor + trigger
    Grants->>Log: outcome=denied
  else permitido
    Grants->>Tools: ejecutar con actor=legal-bot
    Tools->>Log: outcome=allowed<br/>snapshot sponsor=Luis
  end
```

### 4.4 Transferir sponsor no reescribe el pasado

```mermaid
sequenceDiagram
  participant Bot as legal-bot
  participant L as Luis sponsor
  participant M as Marta sponsor nueva
  participant Audit as agent_audit_events

  Note over Bot,Audit: t0 run autónomo
  Bot->>Audit: actor=bot trigger=vacío sponsor=Luis
  L->>M: POST /agents/id/sponsor
  Note over Bot,Audit: t1 en adelante
  Bot->>Audit: actor=bot trigger=vacío sponsor=Marta
  Note over Audit: fila t0 sigue diciendo Luis
```

Si Luis se deshabilita **sin** transferir:

```mermaid
flowchart LR
  A["Luis.enabled = false"] --> B["legal-bot huérfano"]
  B --> C["enabled=false<br/>kill-switch ARS 21"]
  C --> D["Banner: asignar sponsor para reactivar"]
  D --> E["Marta acepta sponsor"]
  E --> F["legal-bot se puede re-enable"]
```

No sigue operando bajo un accountable fantasma. Reactivar al user Luis **no** re-enable automático del bot.

---

## 5. Invariantes

1. **Todo agente tiene Sponsor humano** (`sponsor_id` NOT NULL → `users.id`). Create delegado sin body → caller (si Luis crea legal-bot, Luis es sponsor). Create app-only → hay que pasar sponsor; no se asigna al admin de plataforma.
2. **El agente no es un `users` row.** Kind distinto. legal-bot no tiene login UI, password, ni OIDC `(issuer,sub)` de persona.
3. **El agente nunca hereda el IAM completo del sponsor.** Grants se asignan a legal-bot. Luis responde; no es un proxy de permisos.
4. **Dos modos, nunca implícitos.** Cada run declara `acting_mode` (`autonomous` | `obo`). Default: chat UI de Ana = `obo`; cron / `ga_*` / inbound MCP = `autonomous`.
5. **OBO: efectivo = grants(Ana) ∩ grants(legal-bot) ∩ admin_gate.** Ana no obtiene `contratos` *solo* porque el bot las tenga, ni al revés (tabla §1).
6. **Autónomo: efectivo = grants(legal-bot) ∩ admin_gate.** Ana no amplía. Luis no amplía.
7. **Audit append-only con snapshot de sponsor.** Luis → Marta no reescribe eventos t0.
8. **Agente huérfano** (`users.disabled` o delete de Luis): legal-bot se **deshabilita** (`enabled=false`, kill-switch ARS 21) hasta reasignar. No se borra.
9. **Catálogo NHI ⊂ catálogo humano.** legal-bot no recibe `users.manage`, `rbac.manage`, `oidc.manage`, `tenants.manage`.
10. **Credenciales disjuntas.** `sl_*` = Ana. `ga_*` = legal-bot. Un Bearer no puede ser ambos.

---

## 6. Flujos funcionales

### 6.1 Crear legal-bot

Luis (o un developer autenticado) crea el agente. Sponsor por defecto = caller. Un admin de plataforma **no** se auto-asigna.

```
POST /api/v1/agents
  sponsor_id?: UUID              // default = caller; 400 si app-only y falta
  acting_mode_default: obo | autonomous
  grants?: [...]                 // default vacío = deny-by-default en autónomo
→ 201 { id, indicator, sponsor: Luis, grants }
→ audit: agent.created actor=user trigger=caller sponsor=Luis
```

UI:

- Campo **Sponsor** obligatorio (typeahead de users enabled).
- Aviso: “Este humano será accountable de las acciones del agente, aunque no las dispare.”
- Confirmación `sofiaConfirm` al crear con modo autónomo y grants de escritura.

Migración de agentes existentes: `sponsor_id` = primer admin habilitado o `root`, `sponsor_inferred=true`. Lista “Agentes sin sponsor real” (huérfanos inferidos).

### 6.2 Chat de Ana — modo OBO

```
Ana → POST /v1/chat/completions  Bearer sl_* o cookie
  acting_mode = obo
  actor      = legal-bot
  trigger    = Ana
  sponsor    = Luis (snapshot)
  efectivo   = Ana ∩ legal-bot ∩ admin_gate
```

Aplicar tabla §1: `contratos` sí; `faq-publica` 403 `obo_intersection`; GitHub write 403. El 403 lleva los tres IDs.

### 6.3 Cron / inbound MCP / `ga_*` — modo autónomo

```
Cron → POST /api/v1/agents/{id}/run  Bearer ga_*
  acting_mode = autonomous
  actor      = legal-bot
  trigger    = null
  sponsor    = Luis (snapshot)
  efectivo   = legal-bot ∩ admin_gate
```

`background_jobs` **no** reutiliza el `user_id` de Ana. `agent_runs.user_id` pasa a NULLABLE; `trigger_user_id` NULL; `sponsor_id` = Luis.

### 6.4 Transferir sponsor (Luis → Marta)

```
POST /api/v1/agents/{id}/sponsor
  { "sponsor_id": "<marta>", "reason": "Luis cambia de área" }
→ audit: agent.sponsor_transferred from=Luis to=Marta
```

Marta debe ser user enabled. No se transfiere a un agente ni a un disabled. Eventos t0 siguen diciendo Luis.

### 6.5 Luis se deshabilita o se borra

Job de app (no solo FK): agentes con `sponsor_id=Luis` → `enabled=false`. Banner: “Huérfano — asignar sponsor para reactivar.”

V1 (Owner=Sponsor): Luis **puede** disable y re-enable mientras sigue siendo sponsor. V2 (split Entra): el sponsor pierde re-enable y rotación de keys; eso pasa al Owner.

### 6.6 Rotar `ga_*`

```
POST /api/v1/agents/{id}/api-keys
→ plaintext ga_* una vez
→ audit: agent.credential_rotated  (nunca el secreto)
```

No se vuelve a mostrar. Revocar = disable row. Last-used en ficha. Confirmación `sofiaConfirm`.

### 6.7 Consultar auditoría

```
GET /api/v1/agents/{id}/audit
GET /api/v1/me/sponsored-audit    // Luis ve todo lo que legal-bot hizo
```

Cada fila: modo, actor, trigger, sponsor, verbo, recurso, outcome. Luis ve **sus** agentes sin ser admin global.

---

## 7. Modelo de datos

### 7.1 Principal en runtime (no tabla)

```go
type Principal struct {
    Kind      string    // "user" (Ana) | "agent" (legal-bot)
    ID        uuid.UUID
    SponsorID uuid.NullUUID // set iff Kind==agent → Luis
    Role      string        // solo Kind==user
}
```

Viaja en `context` desde middleware. PAR, guardrails, tools y `usage_log` leen esto, no `CurrentUserID` a ciegas.

### 7.2 Columnas en `agents`

```sql
ALTER TABLE gratia.agents
    ADD COLUMN sponsor_id UUID NOT NULL REFERENCES gratia.users(id),
    ADD COLUMN sponsor_inferred BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN acting_mode_default TEXT NOT NULL DEFAULT 'obo'
        CHECK (acting_mode_default IN ('obo', 'autonomous')),
    ADD COLUMN created_by UUID REFERENCES gratia.users(id) ON DELETE SET NULL;

CREATE INDEX agents_sponsor_id_idx ON gratia.agents (sponsor_id);
```

Backfill: `sponsor_id` + `created_by` = usuario seed admin; `sponsor_inferred=true`.

### 7.3 Grants NHI

```sql
CREATE TABLE gratia.agent_grants (
    agent_id     UUID NOT NULL REFERENCES gratia.agents(id) ON DELETE CASCADE,
    permission   TEXT NOT NULL,          -- 'knowledge.read' | 'tools.invoke' | ...
    resource_id  UUID NULL,              -- NULL = todas las del tipo
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by   UUID REFERENCES gratia.users(id),
    PRIMARY KEY (agent_id, permission, COALESCE(resource_id, '00000000-0000-0000-0000-000000000000'))
);
```

Permisos NHI iniciales (subset de `PLAN_RBAC` §2.2):

```
knowledge.read | knowledge.search
tools.invoke
datasources.probe | datasources.query
mcp.invoke
chat.execute          -- necesario para /v1 como actor
metrics.view_own
```

Grant vacío + modo autónomo ⇒ legal-bot existe y no toca recursos. Chat OBO necesita `chat.execute` + knowledge grants para RAG.

Hasta que exista `gratia.permissions` (RBAC), `permission` es TEXT con CHECK en Go. Luego FK al catálogo con `assignable_to='agent'|'user'|'both'`.

### 7.4 Credenciales de agente

```sql
CREATE TABLE gratia.agent_api_keys (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    agent_id     UUID NOT NULL REFERENCES gratia.agents(id) ON DELETE CASCADE,
    key_hash     TEXT NOT NULL UNIQUE,
    name         TEXT,
    enabled      BOOLEAN NOT NULL DEFAULT TRUE,
    last_used_at TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at   TIMESTAMPTZ,
    created_by   UUID REFERENCES gratia.users(id)
);
```

Prefijo `ga_`. Hash igual que `sl_*` (SHA-256 hex). Middleware: `ga_` → Principal agent (legal-bot); `sl_*` → Principal user (Ana).

### 7.5 Runs y usage (triple)

```sql
ALTER TABLE gratia.agent_runs
    ALTER COLUMN user_id DROP NOT NULL,           -- trigger; NULL en autónomo
    ADD COLUMN trigger_user_id UUID REFERENCES gratia.users(id) ON DELETE SET NULL,
    ADD COLUMN sponsor_id UUID NOT NULL REFERENCES gratia.users(id),
    ADD COLUMN acting_mode TEXT NOT NULL DEFAULT 'obo'
        CHECK (acting_mode IN ('obo', 'autonomous'));

ALTER TABLE gratia.usage_log
    ALTER COLUMN user_id DROP NOT NULL,
    ADD COLUMN actor_kind TEXT NOT NULL DEFAULT 'user'
        CHECK (actor_kind IN ('user', 'agent')),
    ADD COLUMN trigger_user_id UUID REFERENCES gratia.users(id) ON DELETE SET NULL,
    ADD COLUMN sponsor_id UUID REFERENCES gratia.users(id) ON DELETE SET NULL,
    ADD COLUMN acting_mode TEXT CHECK (acting_mode IN ('obo', 'autonomous'));
```

CHECK: `actor_kind='agent'` ⇒ `agent_id IS NOT NULL` AND `sponsor_id IS NOT NULL`.  
`actor_kind='user'` ⇒ `user_id IS NOT NULL` (path raw/playground sin agente).

Run OBO de Ana: `actor_kind=agent`, `agent_id=legal-bot`, `trigger_user_id=Ana`, `sponsor_id=Luis`.  
Run autónomo: igual, `trigger_user_id` NULL, `user_id` NULL.

### 7.6 Audit log de gobierno (no solo usage)

```sql
CREATE TABLE gratia.agent_audit_events (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    agent_id        UUID NOT NULL REFERENCES gratia.agents(id) ON DELETE RESTRICT,
    event_type      TEXT NOT NULL,
    acting_mode     TEXT,
    actor_kind      TEXT NOT NULL,
    actor_id        UUID NOT NULL,
    trigger_user_id UUID,
    sponsor_id      UUID NOT NULL,  -- snapshot (Luis en t0, Marta en t1)
    permission      TEXT,
    resource_id     UUID,
    outcome         TEXT NOT NULL,  -- allowed|denied|error
    metadata        JSONB NOT NULL DEFAULT '{}',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX agent_audit_agent_created_idx ON gratia.agent_audit_events (agent_id, created_at DESC);
CREATE INDEX agent_audit_sponsor_created_idx ON gratia.agent_audit_events (sponsor_id, created_at DESC);
```

`event_type`: `created` | `grant_changed` | `sponsor_transferred` | `credential_rotated` | `disabled` | `enabled` | `run_denied` | `tool_invoked` | …

C7 (PROV-O) leerá esta tabla + `usage_log`. No hace falta `prov_events` ahora.

**Decisión V1:** soft-delete del agente (`enabled=false`, `deleted_at`). FK audit `ON DELETE RESTRICT` (retención ENS). No CASCADE.

---

## 8. API HTTP

| Método | Path | Quién | Qué |
|--------|------|-------|-----|
| `POST` | `/api/v1/agents` | `agents.create` | Crea con `sponsor_id` (default caller → Luis) |
| `GET` | `/api/v1/agents/{id}` | read | Incluye `sponsor`, `acting_mode_default`, `grants`, `orphan` |
| `PUT` | `/api/v1/agents/{id}/grants` | admin o owner | Reemplaza grants; audit diff |
| `POST` | `/api/v1/agents/{id}/sponsor` | sponsor actual o admin | Luis → Marta + reason |
| `GET` | `/api/v1/agents/{id}/audit` | sponsor, owner, admin, analyst | Triple + filtros |
| `POST` | `/api/v1/agents/{id}/api-keys` | owner/admin | Emite `ga_*` |
| `DELETE` | `/api/v1/agents/{id}/api-keys/{kid}` | owner/admin | Revoca |
| `GET` | `/api/v1/me/sponsored-agents` | autenticado | Los agentes de Luis |
| `POST` | `/api/v1/agents/{id}/run` | `ga_*` o user+OBO | Respeta `acting_mode` |

Error (cron sin grant GitHub):

```json
{
  "error": "forbidden",
  "code": "agent_grant_denied",
  "acting_mode": "autonomous",
  "actor_id": "<legal-bot uuid>",
  "sponsor_id": "<luis uuid>",
  "trigger_user_id": null,
  "required": "tools.invoke",
  "resource_id": "<github-tool uuid>"
}
```

JWT agente (opcional V1.1):

```json
{ "sub": "<legal-bot uuid>", "kind": "agent", "sponsor_id": "<luis uuid>" }
```

Cookie de UI **nunca** es `kind=agent`.

---

## 9. UI

### 9.1 Ficha de agente (bloque Identidad, arriba)

```
Identidad
  ID        8f3c…   [copy]
  Indicator legal-bot
  Sponsor   Luis Pérez  [Transferir…]
  Modo def. ○ En nombre del usuario (OBO)   ● Por sí mismo (autónomo)
  Estado    enabled | huérfano | disabled
```

Copy del modo OBO: “Ana (u otro usuario) dispara; el agente actúa con la intersección de permisos.”  
Copy del modo autónomo: “El agente actúa solo. Luis sigue siendo accountable.”

### 9.2 Grants

Matrix recurso × verbo. Deny by default. `sofiaConfirm` al ampliar grants (danger si `tools.invoke` sobre tool write).

### 9.3 Credenciales

Lista `ga_*` (prefijo + last4 + last_used). Crear / revocar. Plaintext solo en el modal de creación.

### 9.4 Auditoría

Columnas: tiempo, modo, actor (`legal-bot`), trigger (`Ana` o —), sponsor (`Luis`), verbo, recurso, outcome. Filtro “solo denegados”. Export CSV = fase posterior.

### 9.5 `/me` → “Agentes que patrocino”

Luis ve legal-bot + kill-switch + audit. No ve el resto del tenant.

Estados: loading / vacío (“no patrocinas agentes”) / huérfanos (banner persistente).

---

## 10. Enforcement (dónde se decide)

```text
request
  → Auth middleware        Principal{kind,id,sponsor?}
                           sl_* de Ana → kind=user
                           ga_*      → kind=agent, sponsor=Luis
  → acting_mode resolver   ga_* fuerza autonomous
                           cookie/sl_* default obo
  → Grant checker          autonomous: grants(legal-bot)
                           obo: Ana ∩ legal-bot ∩ admin_gate
  → PAR (NN 01)            autónomo: principal = legal-bot
                           OBO: principal = Ana (ya intersectado)
  → Guardrails G3          tool_allowlist ⊆ grants tools.invoke
  → usage_log + agent_audit_events   triple snapshot
```

Hasta que PAR L1 exista, `knowledge.read` **restringe `knowledge_ids`** del agente (intersección). No espera ACL por documento.

---

## 11. Fases

| Fase | Alcance | Complejidad | Deps |
|------|---------|-------------|------|
| **A — Identidad + sponsor** | columnas, backfill, ficha con Luis, transfer a Marta, huérfano→kill-switch, audit create/transfer/disable | `M` / ~300 LOC | ninguna |
| **B — Principal + `ga_*` + runs autónomos** | `Principal` en context, agent_api_keys, trigger nullable, usage_log triple, cron como actor=legal-bot | `L` / ~400 LOC | A |
| **C — Grants NHI + checker** | `agent_grants`, deny-by-default autónomo, intersección OBO (tabla §1) | `L` / ~400 LOC | B; G3 allowlist se alimenta de aquí |
| **D — UI sponsor + me/sponsored** | Luis ve sus agentes; lista huérfanos | `M` / ~200 LOC frontend | A |
| **E — Owner ≠ Sponsor** | split Entra; Luis pierde re-enable y rotación de keys | `M` | C + RBAC roles |
| **F — IdP NHI** | sync Entra Agent ID / Keycloak service account opcional | `XL` | #5 OIDC, NN 24 |

**V1 de producto = A+B+C+D.** E y F no bloquean el relato CISO.

Orden respecto al roadmap: **A puede intercalarse** (no espera Tools). C **antes** de PAR L1. B **antes** de inbound MCP autónomo (#2). OAuth-as-user (NN 24) **después** de C.

---

## 12. Criterios de aceptación

Usar el fixture §1 (`luis`, `ana`, `marta`, `legal-bot`, `contratos`, `faq-publica`, `search_graph`).

- [ ] Crear legal-bot sin sponsor en UI no es posible (delegated: default caller; se ve el nombre).
- [ ] Create vía API app-only sin `sponsor_id` → 400.
- [ ] Autónomo, grants vacíos → no lee knowledge ni invoca tools (403 `agent_grant_denied`).
- [ ] OBO: Ana sin `contratos`, bot con `contratos` → Ana no recupera `contratos`.
- [ ] OBO: Ana con `faq-publica`, bot sin ella → Ana no recupera FAQ *vía legal-bot*.
- [ ] OBO: Ana y bot con `contratos` → RAG de contratos permitido.
- [ ] `ga_*` no autentica como user; `sl_*` no autentica como agent.
- [ ] Transfer Luis → Marta: audit histórico conserva Luis; runs nuevos llevan Marta.
- [ ] Disable de Luis → legal-bot `enabled=false`; re-enable de Luis **no** re-enable automático del bot.
- [ ] `usage_log` autónomo: `actor_kind=agent`, `user_id` NULL, `sponsor_id=Luis`, `agent_id=legal-bot`.
- [ ] Kill-switch existente sigue 403 en `/raw` y knowledge chat.
- [ ] E2E: crear + sponsor Luis + emitir `ga_*` + run autónomo denegado + grant `knowledge.read` contratos + run autónomo permitido + evento en `/agents/{id}/audit`.
- [ ] Confirmaciones con `window.sofiaConfirm` (transfer sponsor, revocar key, ampliar grant write).

---

## 13. Fuera de alcance V1

- Grupos como sponsor (Entra lo permite; V2).
- Manager jerárquico / access packages.
- SPIFFE/SPIRE, mTLS workload identity.
- Reescritura de `OWNER_AGENTS.md` a informe generado (bastante con “exportar sponsors”).
- Feature-gates. El modelo es OSS.
- Heredar grants del sponsor (anti-patrón, no se “deja para después”: se rechaza).

---

## 14. Relación con documentos

| Doc | Relación |
|-----|----------|
| [`PRODUCT_STRATEGY.md`](PRODUCT_STRATEGY.md) §3.3 | Esta es la “NHI ligera” |
| [`PLAN_RBAC_AND_KEYCLOAK.md`](PLAN_RBAC_AND_KEYCLOAK.md) | Roles humanos; catálogo compartido; NHI usa subset |
| [`TODO_INVESTIGATIONS/01_resource-groups-azure.md`](TODO_INVESTIGATIONS/01_resource-groups-azure.md) | PAR consume `Principal` |
| [`TODO_INVESTIGATIONS/24_obot-mcp-k8s-idp-oauth.md`](TODO_INVESTIGATIONS/24_obot-mcp-k8s-idp-oauth.md) | Modo OBO / RFC 8693 |
| [`TODO_INVESTIGATIONS/09_…c5-agent-contract.md`](TODO_INVESTIGATIONS/09_agentic-capability-stack-c5-agent-contract.md) | SoW encima de grants |
| [`TODO_INVESTIGATIONS/10_…c7-provenance.md`](TODO_INVESTIGATIONS/10_agentic-capability-stack-c7-provenance.md) | `wasAssociatedWith` = actor; accountable = sponsor |
| [`OWNER_AGENTS.md`](OWNER_AGENTS.md) | Runbook; se alimenta de `sponsor_id` |
| [`PLAN_FINOPS_TOKEN_QUOTAS.md`](PLAN_FINOPS_TOKEN_QUOTAS.md) | Cuota por agente ya existe; sujeto IAM ≠ sujeto FinOps (mismo `agents.id`) |
| [`PLAN_AGENT_VERSIONING.md`](PLAN_AGENT_VERSIONING.md) | Versiona config; el principal (id de legal-bot) es estable |

---

## 15. Estimación (matriz AGENTS.md §14)

| Ítem | Complejidad | ~LOC | Riesgo | Superficie | Verificación |
|------|-------------|------|--------|------------|--------------|
| Fase A sponsor | `M` | ~300 (SQL+handlers+UI) | medio (backfill huérfanos) | `agents`, migración, ficha UI | tests FK + E2E create con Luis |
| Fase B principal + `ga_*` | `L` | ~400 | alto (auth split) | `internal/auth`, runs, usage_log | tests Bearer ga_/sl_ + cron autónomo |
| Fase C grants + OBO ∩ | `L` | ~400 | alto (confused deputy) | grants, retriever list, tools | tabla §1 (contratos / FAQ / GitHub) |
| Fase D UI sponsor | `M` | ~200 frontend | bajo | agents page, me/sponsored | E2E audit + huérfano |
| V1 completa A–D | `XL` | ~1k+ | alto | auth+agents+audit+UI | checklist §12 |
