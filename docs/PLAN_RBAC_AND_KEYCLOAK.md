# Plan: RBAC local + Integración con Keycloak (OIDC)

> Plan detallado para implementar RBAC granular in-house y/o integración con Keycloak/Auth0/Okta via OIDC, alineado con `DIFY_VS_GRATIAMESH_ANALYSIS.md` §11.7 y `TODO.md` (investigación #5).
>
> **Referencia Obot (2026-08):** checklist de Auth Providers, dual-app (OIDC + M2M/groups), email-domain allowlist, bootstrap token y linking `(issuer, sub)` — [`TODO_INVESTIGATIONS/24_obot-mcp-k8s-idp-oauth.md`](TODO_INVESTIGATIONS/24_obot-mcp-k8s-idp-oauth.md) §7. OAuth-as-user / RFC 8693 hacia MCP vendors → misma NN §8 (post-IdP).
>
> **Identidad de agente (NHI, ago 2026):** el agente **no** es un rol humano de esta tabla. Es un principal `kind=agent` con Sponsor accountable, grants NHI (subset de este catálogo) y credenciales `ga_*`. Ver [`PLAN_AGENT_IDENTITY.md`](PLAN_AGENT_IDENTITY.md) · NN 25. El catálogo §2.2 debe marcar cada permission `assignable_to=user|agent|both` cuando se implemente.

**Estado:** investigación (jun 2026; enriquecido ago 2026) · **Prioridad:** 🟢 Alta · **Esfuerzo:** 5-7 semanas (Opción C combinada) · **Target:** Q4 2026

---

## 1. Contexto y motivación

**Pregunta del usuario**: ¿Vale la pena integrar Keycloak desde el principio y quitar el login built-in local? Lo ideal es opción C, detallar en el plan.

**Respuesta corta**: SÍ vale la pena integrar Keycloak **desde el principio** (Q4 2026), pero NO quitar el login local built-in. La opción C es la correcta: **Keycloak/OIDC como SSO principal + login local como fallback opcional**.

Razones:

1. **Tu target enterprise (banca, gov, salud) ya tiene Keycloak** (Murcia, Grupo Aguas, etc.). Integrar OIDC te abre ese mercado sin reescribir auth.
2. **El login local sigue siendo útil** para dev, demo, self-hosted simple, y para usuarios que no están en ningún SSO corporativo.
3. **Quitar el login local sería un breaking change** que rompe instalaciones existentes. Mismo principio que Dify: deja el local, añade SSO como opción.

---

## 2. Decisión: Opción C (RBAC in-house + OIDC opcional)

### 2.1 Lo que se construye

| Componente | Cubre | Para quién |
|-----------|-------|-----------|
| **A. Login local Argon2id + JWT** (lo que ya tienes) | Auth básica + 2 roles (`admin`, `user`) | Dev, demo, self-hosted simple |
| **B. OIDC client** (nuevo) | SSO via Keycloak/Auth0/Okta/Azure AD | Enterprise con SSO corporativo |
| **C. RBAC granular in-house** (nuevo) | Roles custom + permisos por recurso | Multi-tenant SaaS o enterprise complejo |
| **D. Integración Keycloak groups** (nuevo) | Mapeo de realm roles + groups → permisos GratiaMesh | Enterprise que ya tiene grupos en Keycloak |

Los 4 componentes son **composables** y **opt-in**. El admin configura qué providers están activos.

### 2.2 RBAC granular: roles propuestos

| Rol | Scope | Permisos | Quién lo usa |
|-----|-------|----------|--------------|
| **`superadmin`** | global | Todo: gestión de tenants, billing, settings globales | El operador de la instancia |
| **`admin`** | tenant | CRUD de users, agents, knowledge, tools del tenant; ver métricas | IT manager, platform team |
| **`developer`** | tenant | CRUD de agents, knowledge, tools; ver logs; ejecutar chat | Devs internos |
| **`analyst`** | tenant | Ver chat history, métricas, runs; sin modificar | Data analysts, auditores |
| **`operator`** | tenant | Ejecutar chat; ver sus propios runs; sin acceso a configuración | End users, soporte |
| **`readonly`** | tenant | Ver (read) sin ejecutar | Stakeholders, demos |

**Permisos granulares** (no solo roles):

```yaml
permissions:
  agents:
    - create
    - read
    - update
    - delete
    - publish
    - rollback
  knowledge:
    - create
    - read
    - update
    - delete
    - reindex
    - test_retrieval
  tools:
    - create
    - read
    - update
    - delete
    - invoke
  chat:
    - execute
    - view_own_history
    - view_all_history
  metrics:
    - view_own
    - view_tenant
    - view_global
  admin:
    - manage_users
    - manage_tenants
    - manage_oidc_providers
    - manage_rbac
```

Cada `role` = un **set de permissions**. Los roles custom del admin pueden ser combinaciones.

---

## 3. Modelo de datos

### 3.1 Tablas nuevas

```sql
-- Migration 00031_rbac_oidc.sql

-- === RBAC ===
CREATE TABLE gratia.roles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,  -- multi-tenant
    name VARCHAR(64) NOT NULL,
    description TEXT,
    is_system BOOLEAN NOT NULL DEFAULT FALSE,  -- roles built-in (no editables)
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, name)
);

CREATE TABLE gratia.permissions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(64) NOT NULL UNIQUE,  -- 'agents.create', 'chat.execute', etc.
    description TEXT
);

CREATE TABLE gratia.role_permissions (
    role_id UUID NOT NULL REFERENCES gratia.roles(id) ON DELETE CASCADE,
    permission_id UUID NOT NULL REFERENCES gratia.permissions(id) ON DELETE CASCADE,
    PRIMARY KEY (role_id, permission_id)
);

CREATE TABLE gratia.user_roles (
    user_id UUID NOT NULL REFERENCES gratia.users(id) ON DELETE CASCADE,
    role_id UUID NOT NULL REFERENCES gratia.roles(id) ON DELETE CASCADE,
    granted_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    granted_by UUID REFERENCES gratia.users(id),
    PRIMARY KEY (user_id, role_id)
);

-- Seed de roles system
INSERT INTO gratia.permissions (code, description) VALUES
    ('agents.create', 'Crear agents'),
    ('agents.read', 'Ver agents'),
    ('agents.update', 'Modificar agents'),
    ('agents.delete', 'Borrar agents'),
    ('agents.publish', 'Publicar versión de agent'),
    -- ... (todos los de §2.2)
    ;

-- === OIDC providers ===
CREATE TABLE gratia.oidc_providers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    name VARCHAR(64) NOT NULL,  -- 'Keycloak corporativo', 'Auth0 prod', etc.
    issuer_url TEXT NOT NULL,  -- 'https://keycloak.acme.com/realms/prod'
    client_id VARCHAR(255) NOT NULL,
    client_secret_encrypted BYTEA NOT NULL,  -- cifrado con clave de app
    scopes TEXT[] NOT NULL DEFAULT ARRAY['openid', 'profile', 'email'],
    claim_mapping JSONB NOT NULL DEFAULT '{}'::jsonb,  -- mapeo de claims a roles
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE gratia.oidc_user_links (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES gratia.users(id) ON DELETE CASCADE,
    provider_id UUID NOT NULL REFERENCES gratia.oidc_providers(id) ON DELETE CASCADE,
    subject_claim TEXT NOT NULL,  -- 'sub' del JWT, único por provider
    last_login_at TIMESTAMPTZ,
    UNIQUE (provider_id, subject_claim)
);

-- === Auth audit ===
CREATE TABLE gratia.auth_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NULL,
    tenant_id UUID NULL,
    event_type VARCHAR(32) NOT NULL,  -- 'login_success', 'login_failure', 'oidc_link', 'role_grant', etc.
    auth_method VARCHAR(16) NOT NULL,  -- 'local', 'oidc', 'api_key'
    ip_address INET NULL,
    user_agent TEXT NULL,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX auth_events_user_id_idx ON gratia.auth_events (user_id, created_at DESC);
CREATE INDEX auth_events_event_type_idx ON gratia.auth_events (event_type, created_at DESC);
```

### 3.2 Modificaciones a tablas existentes

```sql
-- users: añadir campos para OIDC
ALTER TABLE gratia.users
    ADD COLUMN auth_method VARCHAR(16) NOT NULL DEFAULT 'local',  -- 'local' | 'oidc'
    ADD COLUMN disabled_at TIMESTAMPTZ NULL,
    ADD COLUMN disabled_reason TEXT NULL;
```

---

## 4. API HTTP

### 4.1 RBAC endpoints

| Método | Path | Descripción |
|--------|------|-------------|
| `GET` | `/api/v1/rbac/roles` | Lista roles del tenant actual |
| `POST` | `/api/v1/rbac/roles` | Crear rol custom |
| `PATCH` | `/api/v1/rbac/roles/{id}` | Editar rol (no system) |
| `DELETE` | `/api/v1/rbac/roles/{id}` | Borrar rol custom (no system) |
| `POST` | `/api/v1/rbac/roles/{id}/permissions` | Asignar permisos |
| `DELETE` | `/api/v1/rbac/roles/{id}/permissions/{perm_id}` | Quitar permiso |
| `GET` | `/api/v1/rbac/permissions` | Lista todos los permisos disponibles |
| `POST` | `/api/v1/users/{id}/roles` | Asignar rol a user |
| `DELETE` | `/api/v1/users/{id}/roles/{role_id}` | Quitar rol |
| `GET` | `/api/v1/users/{id}/permissions` | Permisos efectivos del user (resueltos) |

### 4.2 OIDC endpoints

| Método | Path | Descripción |
|--------|------|-------------|
| `GET` | `/api/v1/oidc/providers` | Lista providers configurados |
| `POST` | `/api/v1/oidc/providers` | Crear provider (admin) |
| `PATCH` | `/api/v1/oidc/providers/{id}` | Editar (admin) |
| `DELETE` | `/api/v1/oidc/providers/{id}` | Borrar (admin) |
| `GET` | `/api/v1/oidc/login/{provider_id}` | Inicia flow: redirige al IdP |
| `GET` | `/api/v1/oidc/callback` | Callback del IdP: intercambia code por token, crea/vincula user, redirige a UI |
| `POST` | `/api/v1/oidc/link/{provider_id}` | Vincula provider a user actual (sin crear nuevo) |
| `DELETE` | `/api/v1/oidc/link/{provider_id}` | Desvincula |

### 4.3 Modificaciones a endpoints existentes

Todos los handlers existentes necesitan un check de permisos adicional. Patrón:

```go
// Antes
func (h *AgentHandler) Create(w http.ResponseWriter, r *http.Request) {
    var agent Agent
    json.NewDecoder(r.Body).Decode(&agent)
    h.repo.Save(agent)
    json.NewEncoder(w).Encode(agent)
}

// Después
func (h *AgentHandler) Create(w http.ResponseWriter, r *http.Request) {
    user := auth.UserFromContext(r.Context())
    if !rbac.HasPermission(r.Context(), user, "agents.create") {
        h.respondError(w, 403, "forbidden", "missing permission: agents.create")
        return
    }
    var agent Agent
    json.NewDecoder(r.Body).Decode(&agent)
    h.repo.Save(agent)
    json.NewEncoder(w).Encode(agent)
}
```

`rbac.HasPermission` consulta `user_roles` + `role_permissions` en una sola query, con cache en memoria (TTL 60s).

### 4.4 Contrato de error 403

```json
{
  "error": "forbidden",
  "message": "Missing permission: agents.publish",
  "required_permissions": ["agents.publish"],
  "user_id": "uuid",
  "tenant_id": "uuid"
}
```

---

## 5. UI (gratia-frontend)

### 5.1 `/admin/rbac`

```
┌──────────────────────────────────────────────────────────┐
│  RBAC — Roles & Permissions                              │
│                                                           │
│  Roles:                  [+ New Role]                    │
│  ┌─────────────────────────────────────────────────────┐ │
│  │ superadmin (system)           [view]                │ │
│  │ admin (system)                [view]                │ │
│  │ developer (system)            [view]                │ │
│  │ analyst (system)              [view]                │ │
│  │ support-custom-1 (custom)     [edit] [delete]      │ │
│  └─────────────────────────────────────────────────────┘ │
│                                                           │
│  Permissions catalog: [expand ▾]                          │
│  50+ permissions across 6 domains (agents, knowledge, ...)│
└──────────────────────────────────────────────────────────┘
```

Click en un rol → matrix de checkboxes (perm × rol).

### 5.2 `/admin/oidc`

```
┌──────────────────────────────────────────────────────────┐
│  OIDC Providers                                            │
│                                                           │
│  [+] Add Provider                                         │
│                                                           │
│  ┌─────────────────────────────────────────────────────┐ │
│  │ Keycloak Acme (enabled)              [test] [edit] │ │
│  │   issuer: https://keycloak.acme.com/realms/prod    │ │
│  │   client_id: gratiamesh                             │ │
│  │   scopes: openid profile email groups              │ │
│  │   claim_mapping:                                    │ │
│  │     email → users.email                             │ │
│  │     realm_access.roles → user_roles                 │ │
│  │                                                     │ │
│  │   Test: GET /api/v1/oidc/login/abc123               │ │
│  │   Last user linked: john@acme.com (3 days ago)      │ │
│  └─────────────────────────────────────────────────────┘ │
│                                                           │
│  Auth Events (audit):                                     │
│  2026-06-29 14:23 login_success john@acme.com oidc 1.2.3.4│
│  2026-06-29 14:20 login_failure  bad@example.com local    │
│  ...                                                      │
└──────────────────────────────────────────────────────────┘
```

### 5.3 Banner de login UI

En `/login`:
- Si hay OIDC providers configurados → botones "Sign in with Keycloak Acme", "Sign in with Auth0".
- Si no → formulario local con email + password (como hoy).
- Si solo OIDC → mensaje "Contact your admin for credentials" (configurable).

### 5.4 First-time OIDC login

Cuando un user entra via OIDC por primera vez:
1. Se crea el user en `gratia.users` con `auth_method='oidc'`.
2. Se aplica el claim_mapping para asignar roles automáticamente.
3. Si no tiene rol asignado → rol `operator` por default.
4. Redirect a UI con sesión activa.

---

## 6. Integración con Keycloak (específico)

### 6.1 Configuración en Keycloak (lado admin de Keycloak)

El admin de Keycloak debe:
1. Crear un client `gratiamesh` en el realm.
2. Configurar `Valid Redirect URIs`: `https://gratia.acme.com/api/v1/oidc/callback`.
3. Asignar realm roles: `gratiamesh-admin`, `gratiamesh-developer`, etc.
4. Mapear esos roles en el client scope (opcional).

### 6.2 Configuración en GratiaMesh (lado admin de GratiaMesh)

El admin de GratiaMesh:
1. Crea un OIDC provider con `issuer_url`, `client_id`, `client_secret`.
2. Configura `claim_mapping`:
   ```json
   {
     "email": "email",
     "name": "name",
     "groups": "realm_access.roles",
     "role_mapping": {
       "gratiamesh-admin": "admin",
       "gratiamesh-developer": "developer",
       "gratiamesh-viewer": "readonly"
     }
   }
   ```
3. Activa el provider.
4. (Opcional) Sincroniza grupos via `/api/v1/oidc/sync/{provider_id}`.

### 6.3 Flujo de login

```
1. User → GET /login → click "Sign in with Keycloak"
2. Browser → 302 https://keycloak.acme.com/auth?client_id=gratiamesh&...
3. Keycloak autentica (login + MFA si configurado)
4. Keycloak → 302 https://gratia.acme.com/api/v1/oidc/callback?code=xxx&state=yyy
5. GratiaMesh intercambia code por tokens (POST a Keycloak /token endpoint)
6. Valida id_token (firma, exp, aud, iss)
7. Extrae claims según claim_mapping
8. Busca user por subject_claim; si no existe, lo crea
9. Asigna roles según role_mapping
10. Crea sesión JWT (mismo flujo que login local)
11. 302 → https://gratia.acme.com/ con cookie de sesión
```

---

## 7. Cifrado de client_secret

**Crítico**: `client_secret` no puede ir en plaintext en la DB. Usar encryption at rest:

```go
// internal/oidc/secret.go
import "github.com/xxx/aes-gcm"

func encryptSecret(plaintext string) ([]byte, error) {
    key := os.Getenv("GRATIA_OIDC_KEY")  // 32 bytes, derivado de JWT secret + salt
    block, _ := aes.NewCipher(key)
    gcm, _ := cipher.NewGCM(block)
    nonce := make([]byte, gcm.NonceSize())
    rand.Read(nonce)
    return gcm.Seal(nonce, nonce, []byte(plaintext), nil), nil
}
```

La `GRATIA_OIDC_KEY` se genera en `make secrets-init` (ya tienes el flujo para JWT secret).

---

## 8. Librerías Go recomendadas

- **OIDC client**: [`coreos/go-oidc/v3`](https://github.com/coreos/go-oidc) (Apache-2.0) — el más maduro y mantenido.
- **JWT validation**: el propio que ya usas.
- **RBAC middleware**: custom (no hay librería dominante en Go para RBAC in-house simple; casbin es overkill).

---

## 9. Tests

### 9.1 Unit

- `rbac_test.go`: cada rol tiene los permisos esperados; `HasPermission` resuelve correctamente.
- `oidc_test.go`: mock IdP; flow completo; claims parsing; role mapping.
- `secret_encryption_test.go`: encrypt/decrypt roundtrip.

### 9.2 Integration (requieren DB)

- `TestRoleCRUD`: crear, listar, editar, borrar.
- `TestUserRoleAssignment`: asignar rol, verificar permisos efectivos.
- `TestOIDCProviderCRUD`: configurar, listar, borrar.
- `TestOIDCLoginFlow`: mock IdP, login, verificar sesión.
- `TestOIDCLoginFailsWithInvalidSignature`: 401.

### 9.3 E2E (Playwright)

- `e2e/rbac.spec.ts`: admin crea rol custom → asigna permisos → user sin ese rol recibe 403.
- `e2e/oidc_login.spec.ts`: simular IdP mock → click "Sign in with Keycloak" → callback → sesión activa.

---

## 10. Plan de implementación (5-7 semanas)

| Semana | Tarea | Commit |
|--------|-------|--------|
| 1 | Migración 00031 + seeds de roles/permissions | `feat(db): RBAC schema + seed permissions` |
| 1 | `internal/rbac/`: modelo, `HasPermission`, cache | `feat(rbac): permission resolver with cache` |
| 2 | 6 endpoints RBAC + tests | `feat(handlers): RBAC API` |
| 2 | Modificar ~30 handlers existentes con check de permisos | `refactor(handlers): enforce RBAC permissions` |
| 3 | `internal/oidc/`: provider model, encryption, claim mapping | `feat(oidc): provider model and encryption` |
| 3 | Login flow + callback + user linking | `feat(oidc): OIDC login flow` |
| 4 | UI `/admin/rbac` + `/admin/oidc` + banner de login | `feat(frontend): RBAC + OIDC admin UI` |
| 4 | Tests E2E | `test(e2e): RBAC + OIDC flows` |
| 5 | Audit events + métricas Prometheus | `feat(metrics): auth metrics` |
| 5 | Documentación: `docs/AUTH.md`, `docs/OIDC_SETUP.md`, `docs/RBAC.md` | `docs: RBAC + OIDC setup guides` |
| 6-7 | Polish, edge cases, docs OPERATIONS.md | `feat: RBAC + OIDC polish` |

**Entregable**: 1 PR `feat/rbac-oidc` con 8-10 commits, 2000-3000 LOC, tests pasando.

---

## 11. Riesgos y mitigaciones

| Riesgo | Mitigación |
|--------|-----------|
| **Perder acceso admin** (admin de Keycloak cae, no puede entrar) | **Recovery mode**: env var `GRATIA_EMERGENCY_ADMIN` que crea un admin local si no existe. Documentado. |
| **OIDC provider caído** | Fallback a login local si `enabled_local_login=true`. |
| **Claim mapping mal configurado** | "Test login" button en UI que ejecuta el flow con un user de prueba y muestra los roles que se asignarían. |
| **RBAC en cada handler = performance hit** | Cache en memoria (TTL 60s) con invalidation al cambiar roles. |
| **Audit log crece sin parar** | Reaper con `auth_events.created_at < now() - interval '180 days' → delete`. Configurable. |
| **Conflicto entre roles de Keycloak y roles locales** | Mapeo explícito via `role_mapping` en el provider. Sin auto-magic. |
| **Cliente pide "OIDC pero los grupos se sincronizan cada X"** | Endpoint `POST /api/v1/oidc/sync/{provider_id}` (job async via `background_jobs`). |
| **Migración: instancias existentes con admin/user hardcodeados** | Migration crea roles `superadmin` y `user` y asigna el admin existente a `superadmin`. Sin breaking change. |

---

## 12. Out of scope (explícito)

Lo que **NO** se hace en V1:

- **SAML**: el target enterprise (Murcia, Grupo Aguas) usa OIDC via Keycloak. SAML es para IdPs legacy (ADFS) — V2 si surge demanda.
- **LDAP federation directo**: va via Keycloak.
- **Multi-realm Keycloak**: si el cliente tiene 2 realms, hay que crear 2 providers. No es problema, pero se documenta.
- **ABAC completo** (atributos + policies estilo Keycloak Authorization Services): V2 si RBAC in-house no es suficiente.
- **Audit log export a SIEM** (Splunk, ELK): V2 con un exporter dedicado.

---

## 13. Referencias cruzadas

- `DIFY_VS_GRATIAMESH_ANALYSIS.md` §11.7 — análisis del gap con Dify y Keycloak.
- `internal/auth/` — login local existente (Argon2id + JWT).
- `internal/middleware/auth_logger.go` — login audit (commit `4a57ac98`).
- `TODO.md` (investigación #5) — entrada con este plan.
- Keycloak 26.2 FGAP V2: `https://www.keycloak.org/2025/05/fgap-kc-26-2` (referencia externa).
- coreos/go-oidc: `https://github.com/coreos/go-oidc` (librería OIDC).
