# Plan: Login federado (OIDC) — Keycloak / Entra ID / IdP genérico

> **Estado:** login híbrido implementado (2026-10-19): Authorization Code + PKCE, JIT por dominio, sync de grupos/roles por nombre (solo añade). SAML/LDAP/ROPC/SCIM siguen fuera. · **Fecha:** 2026-10-19 · **Grill:** JIT+dominio · login **híbrido** · **sync grupos/roles IdP → RBAC GM**  
> **Encaje:** amplía [`PLAN_RBAC_AND_KEYCLOAK.md`](PLAN_RBAC_AND_KEYCLOAK.md) §10. RBAC local **ya es** el motor de autorización; este plan **no** lo sustituye.  
> **No es** [`FEDERATION_PLAN.md`](FEDERATION_PLAN.md) (federación **entre instancias** GratiaMesh). Aquí *federar* = **identidad humana** vía IdP externo.

**Complejidad:** `XL` · **~LOC:** ~1.5k–2.5k (backend + migración + UI login/settings) · **Riesgo:** alto (auth, lock-out, cookies) · **Superficie:** `internal/auth`, `handlers/auth*`, `migrations`, login `/v2` `/app`, settings, CLI · **Verificación:** unit OIDC mock + E2E IdP de prueba + break-glass local

---

## 1. Objetivo

Permitir que un humano inicie sesión en GratiaMesh **sin contraseña local**, redirigiendo a un **IdP OIDC** (Keycloak, Microsoft Entra ID, Auth0, Google Workspace, Okta, …). Tras el callback, GratiaMesh emite **el mismo JWT de sesión** que hoy (`gratia_access_token`) y aplica **el mismo RBAC** (`HasPermission`).

El producto sigue siendo **una instancia, un datastore PostgreSQL, un plano de control**. El IdP no autoriza APIs de Gratia; solo **autentica** y opcionalmente **alimenta** grupos/roles vía claims.

---

## 2. As-is (código, 2026-10)

| Pieza | Dónde | Implicación para SSO |
|-------|--------|----------------------|
| Password Argon2id (PHC) | `internal/auth/password.go` | Login local intacto; usuarios OIDC-only no deben tener hash usable |
| Login JSON | `POST /api/v1/auth/login` · `handlers/auth.go` | Sigue para CLI, seed `root`, break-glass |
| Register | `POST /api/v1/auth/register` + `users.manage` | **Sin self-signup**; JIT SSO es un segundo camino de alta |
| JWT HS256 propio | `internal/auth/jwt.go` · claims `sub`=user UUID, `email`, `role`, `use` | **No** usar tokens del IdP como cookie; mint GM JWT en callback |
| Cookie `gratia_access_token` | `SameSite=Strict`, `HttpOnly`, `Secure` detrás de TLS | **Strict rompe** el cookie de *state* OIDC al volver del IdP → cookie de handshake `Lax` aparte |
| Authz | `internal/rbac` + `RequirePerm`; JWT `role` **no** es fuente de verdad | Tras SSO, grants siguen en `user_roles` / `user_groups` |
| `/auth/me` | permissions, groups, `role` derivado | Añadir `auth_method`, `oidc_issuer` (read) |
| `users.auth_method` | migración `00071` DEFAULT `'local'` | Ya existe; falta CHECK + uso en login |
| `password_hash` | `NOT NULL` | OIDC-only: sentinel no verificable (`*` / vacío con CHECK) |
| API keys `sl_*` | independientes del IdP | **No** federar; siguen impersonando al user GM |
| CLI | `gratiamesh auth login` email/password | Device-code o “open browser” en fase 1.5 |
| UI login | `/v2/login`, `/app/login` email+password | Botón “Continuar con {IdP}” |
| Auditoría login | `LoginAuditLogger` + webhooks + alerts | Nuevos outcomes `oidc_*` |
| Secrets | `JWT_SECRET` archivo; SMTP cifrado | Client secret OIDC cifrado (mismo patrón SMTP / `PLAN_ENCRYPTION_AT_REST`) |

```text
HOY
  Browser ──POST /auth/login {email,password}──► GM
                Argon2id ──► JWT HS256 ──► cookie Strict
                RBAC HasPermission(user_id)

OBJETIVO
  Browser ──GET /auth/oidc/start──► GM ──302──► IdP (Keycloak/Entra)
  IdP ──302 /auth/oidc/callback?code──► GM
                code+PKCE ──► token IdP ──► userinfo
                upsert users + oidc_user_links
                mint JWT GM ──► cookie Strict (sesión)
                RBAC igual
```

---

## 3. Viabilidad

**Viable y alineado con producto.** OSS Open Max: el código OIDC va **en el mismo árbol** (`OPEN_SOURCE_STRATEGY.md` L6). El pack comercial “IdP & Access” es **integración + mapeo**, no un binario cerrado.

| Pregunta | Respuesta |
|----------|-----------|
| ¿Hay que rehacer RBAC? | **No.** P0–P2 ya cubren authz. SSO solo cambia **cómo nace la sesión**. |
| ¿SAML nativo? | **No en P3.** Keycloak/Entra hablan OIDC. SAML entra vía IdP broker (Keycloak como SP SAML hacia ADFS, OIDC hacia GM). |
| ¿LDAP nativo? | **No.** Mismo patrón: IdP delante. |
| ¿Validar JWT Entra en cada request? | **No (recomendado).** GM sigue siendo STS de sesión. Evita depender de JWKS en caliente, clock skew, y mezcla de `tid`/`oid` con `users.id`. |
| ¿Multi-tenant SaaS (`tid` Entra)? | **Fuera.** Instancia single-tenant; un issuer (o N IdPs **de esa instancia**, no tenants de producto). |
| ¿Casbin / Keycloak Authorization Services? | **No.** Authz permanece `HasPermission`. |

**Riesgo técnico principal:** cookie `SameSite=Strict` + redirect cruzado. Mitigación obligatoria en §6.

**Riesgo de producto (cerrado):** primer acceso = **JIT si el email pertenece a un dominio allowlist** del provider (§7). Sin dominio configurado el provider **no se puede habilitar**.

---

## 4. Principios de diseño (propuestos)

1. **OIDC Authorization Code + PKCE** (público o confidencial). Sin implicit, sin ROPC (Resource Owner Password) para humanos.  
2. **IdP autentica; GM autoriza.** Claims de grupos **sincronizan** membership; no saltan `RequirePerm`.  
3. **Identidad estable = `(issuer, sub)`**, no el email. El email puede cambiar; el `sub` no.  
4. **Login híbrido (grill 2026-10-19):** SSO y contraseña local **coexisten siempre**. No hay `sso_only` en el MVP. Seed `root` sigue entrando con password si el IdP cae.  
5. **Un protocolo, N proveedores.** Adaptadores de *claim mapping* (Keycloak `groups`, Entra `groups` UUIDs / `roles`).  
6. **Secretos cifrados** en PG (`client_secret_enc`); nunca en `app_settings` JSON plano.  
7. **Un IdP habilitado para humanos en MVP**; schema listo para varios (`oidc_providers`).  
8. **API keys y MCP tools no usan OIDC de usuario.** Siguen `sl_*` / JWT de sesión ya emitido.

---

## 5. Modelo de datos

Migración aplicada: `00105_sponsor_acl_oidc.sql` (sponsor, `resource_acl` y OIDC juntos). No reutilizar el nombre fantasma `00031_rbac_oidc`.

```sql
-- providers configurados en la instancia (MVP: 1 enabled para login UI)
CREATE TABLE gratia.oidc_providers (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name            TEXT NOT NULL UNIQUE,           -- 'keycloak-prod', 'entra-corp'
    issuer          TEXT NOT NULL UNIQUE,           -- discovery: {issuer}/.well-known/openid-configuration
    client_id       TEXT NOT NULL,
    client_secret_enc BYTEA,                        -- NULL si public + PKCE only
    redirect_uri    TEXT NOT NULL,                  -- https://<host>/api/v1/auth/oidc/callback
    scopes          TEXT NOT NULL DEFAULT 'openid email profile',
    enabled         BOOLEAN NOT NULL DEFAULT false,
    -- mapping
    email_claim     TEXT NOT NULL DEFAULT 'email',
    name_claim      TEXT NOT NULL DEFAULT 'name',
    groups_claim    TEXT NOT NULL DEFAULT 'groups',  -- Entra: 'groups' o 'roles'
    -- provisioning
    jit_enabled     BOOLEAN NOT NULL DEFAULT false,
    default_role    TEXT NOT NULL DEFAULT 'operator', -- seed role name
    allowed_email_domains TEXT[] NOT NULL DEFAULT '{}',
    -- group sync
    group_sync_mode TEXT NOT NULL DEFAULT 'off'
        CHECK (group_sync_mode IN ('off', 'groups', 'roles', 'groups_and_roles')),
    group_prefix    TEXT NOT NULL DEFAULT '',       -- opcional: solo claims que empiezan por 'gm-'
    extra           JSONB NOT NULL DEFAULT '{}',    -- Entra: { "tenant": "...", "use_app_roles": true }
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE gratia.oidc_user_links (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       UUID NOT NULL REFERENCES gratia.users(id) ON DELETE CASCADE,
    provider_id   UUID NOT NULL REFERENCES gratia.oidc_providers(id) ON DELETE CASCADE,
    issuer        TEXT NOT NULL,
    subject       TEXT NOT NULL,                    -- IdP `sub`
    email_at_link TEXT,
    last_login_at TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (issuer, subject),
    UNIQUE (user_id, provider_id)
);

CREATE TABLE gratia.oidc_group_maps (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    provider_id  UUID NOT NULL REFERENCES gratia.oidc_providers(id) ON DELETE CASCADE,
    idp_value    TEXT NOT NULL,                     -- group name o Entra object id
    map_kind     TEXT NOT NULL CHECK (map_kind IN ('user_group', 'role')),
    target_id    UUID NOT NULL,                     -- user_groups.id o roles.id
    UNIQUE (provider_id, idp_value, map_kind, target_id)
);

-- handshake CSRF/PKCE (alternativa a cookie: fila efímera)
CREATE TABLE gratia.oidc_auth_states (
    state         TEXT PRIMARY KEY,
    provider_id   UUID NOT NULL REFERENCES gratia.oidc_providers(id) ON DELETE CASCADE,
    nonce         TEXT NOT NULL,
    code_verifier TEXT NOT NULL,
    redirect_after TEXT NOT NULL DEFAULT '/v2/',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- reaper: DELETE WHERE created_at < now() - interval '10 minutes'
```

**Users:**

```sql
ALTER TABLE gratia.users
    ALTER COLUMN password_hash DROP NOT NULL;

ALTER TABLE gratia.users
    ADD CONSTRAINT users_auth_method_check
    CHECK (auth_method IN ('local', 'oidc', 'local_and_oidc'));

-- OIDC-only: password_hash IS NULL
-- local: password_hash PHC required (enforce in app)
```

**No** guardar access/refresh del IdP salvo que se implemente *logout federado* (end_session). MVP: no persistir tokens IdP.

---

## 6. Flujo de autenticación

### 6.1 Human (browser)

```text
1. GET /api/v1/auth/oidc/start?provider=<id|name>&next=/v2/
     • elige provider enabled
     • genera state, nonce, PKCE verifier
     • persiste oidc_auth_states (+ cookie Lax `gratia_oidc_state` = state, TTL 10m, Path=/api/v1/auth/oidc)
     • 302 → authorization_endpoint
       ?client_id&redirect_uri&response_type=code&scope&state&nonce&code_challenge=S256

2. Usuario autentica en IdP (MFA, etc.)

3. GET /api/v1/auth/oidc/callback?code&state
     • valida state vs cookie + fila
     • intercambia code (token_endpoint) + code_verifier
     • valida id_token (iss, aud, exp, nonce) con JWKS del discovery
     • extrae sub, email, name, groups
     • resolve/create user (§7)
     • SyncFederatedGrants (§8) — claims IdP → roles/grupos GM
     • mint JWT GM (igual que LoginHandler) + SetAuthCookie Strict
     • borra state
     • 302 next (allowlist paths /v2 /app)

4. Peticiones posteriores: middleware JWT actual. El IdP ya no participa.
```

**Cookie dual:**

| Cookie | SameSite | Uso |
|--------|----------|-----|
| `gratia_oidc_state` | **Lax** | Solo handshake (10 min) |
| `gratia_access_token` | **Strict** (sin cambio) | Sesión GM |

### 6.2 Logout

- MVP: igual que hoy (borra cookie GM).  
- P3.1: si el provider tiene `end_session_endpoint`, opcional `POST /auth/oidc/logout` → RP-initiated logout (Entra `post_logout_redirect_uri`).

### 6.3 CLI / API

| Cliente | P3 | Notas |
|---------|----|--------|
| Browser Console / `/app` | OIDC + local | Botón SSO |
| `gratiamesh auth login` | **Fase 1.5:** `login --oidc` abre URL + pega code, o device authorization si el IdP lo soporta | No bloquear CLI password |
| `sl_*` | Sin cambio | Automatización / agentes |
| Grafana SSO-B | **Fuera** (plan observabilidad F7) | Mismo issuer *después* de GM OIDC estable |

### 6.4 Account linking

Si llega `sub` nuevo con email que ya existe (`auth_method=local`):

| Política | Comportamiento |
|----------|----------------|
| **A (recomendada MVP)** | 409 / página “cuenta local existente: un admin debe vincular” — o auto-link si `email_verified=true` **y** `jit_link_verified_email=true` |
| **B** | Auto-link siempre por email (peligroso: IdP malicioso / colisión) |
| **C** | Forzar usuario a login local una vez para vincular |

Tabla `oidc_user_links` UNIQUE `(issuer,sub)` evita dos GM users para el mismo IdP subject.

---

## 7. Provisioning — JIT + dominio (decisión B, grill 2026-10-19)

**Cerrado:** el primer login SSO **crea** el usuario GratiaMesh si, y solo si, el email del `id_token`/`userinfo` pertenece a `allowed_email_domains` del provider. No hay JIT abierto (cualquier cuenta del IdP). Invite-only queda como modo **interno de lab** (`jit_enabled=false`) pero **no es el default de producto**.

Consecuencia de producto: cualquiera con cuenta en el IdP **y** correo `@dominio-permitido` obtiene fila `users` + rol `default_role` (default `operator` → `/app`, sin `ui.admin_access`). Los admins de consola se promocionan **después** en Manage → Users / Groups, no al nacer.

### 7.1 Invariantes (fail-closed)

1. Un provider **no puede** `enabled=true` si `jit_enabled=true` y `allowed_email_domains` está vacío.  
2. Dominios se guardan **normalizados** (lowercase, sin `@`, sin espacios). PUT settings rechaza `*`, `*.tld`, IPs, punycode raro.  
3. El email **debe** existir en claims (`email` o mapper configurado). Sin email → `oidc_error=email_missing`, no se crea user.  
4. `email_verified` debe ser `true` (claim boolean o string `"true"`). Si el IdP no lo manda → **rechazar** (Keycloak/Entra lo emiten si el mapper está bien). Override `require_email_verified=false` solo en extra JSON de lab.  
5. Matching de dominio: **exacto al host del email**, no sufijo. `mail.empresa.es` no entra con allowlist `empresa.es` salvo que se liste explícito.  
6. Identidad canónica de link: `(issuer, sub)`. El email es **filtro de alta y de colisión**, no PK.  
7. `default_role` debe ser un rol **system existente** (`operator` por defecto). Prohibido JIT directo a `superadmin` / `admin` (CHECK en app: denylist).  
8. Alta JIT es **una transacción**: `INSERT users` + `INSERT oidc_user_links` + `INSERT user_roles`. Si choca UNIQUE email, se reintenta el camino “link existente” (§7.4).

### 7.2 Normalización

```text
NormalizeEmail(raw):
  s = trim(lower(raw))
  reject if no exactly one '@'
  local, host = split
  strip dots? NO (Gmail-style) — no reescribir local-part
  ignore +tags? NO en MVP (ana+ops@empresa.es ≠ ana@empresa.es)
  return s

EmailDomain(email) = host after last '@'   # already lowercased

DomainAllowed(host, list):
  for d in list:
    if host == d: return true
  return false
```

UI: chips `empresa.es`, `filial.com`. Mostrar preview “entran `*@empresa.es`”.

### 7.3 Algoritmo `ResolveOrProvision` (callback)

Entrada: provider P, claims `{sub, iss, email, email_verified, name}`.

```text
email = NormalizeEmail(claims.email)
if email == "": fail email_missing
if P.require_email_verified && !claims.email_verified: fail email_unverified
if P.jit_enabled && !DomainAllowed(EmailDomain(email), P.allowed_email_domains):
    fail domain_blocked          # no crear, no filtrar “user not found” ambiguo
                                 # mensaje UI: “Tu dominio no está autorizado”

BEGIN
  link = SELECT oidc_user_links WHERE issuer=P.issuer AND subject=claims.sub
  if link:
      user = GetUser(link.user_id)
      if !user.enabled: fail user_disabled
      UPDATE link.last_login_at
      SyncFederatedGrants(user, P, claims)  -- §8 cada login (altas y repetidos)
      COMMIT; return user

  existing = GetUserByEmail(email)   -- UNIQUE
  if existing:
      goto LinkExisting(existing)    -- §7.4
  if !P.jit_enabled:
      fail not_provisioned           -- invite-only lab

  -- JIT create
  user = INSERT users (
      email,
      name = nonempty(claims.name, local-part),
      password_hash = NULL,
      auth_method = 'oidc',
      role = derived_from(default_role),  -- sync legacy column: operator → 'user'
      enabled = true
  )
  INSERT oidc_user_links (user_id, provider_id, issuer, subject, email_at_link)
  INSERT user_roles (user_id, role_id=P.default_role, source='oidc')  -- floor; §8 puede añadir más
  audit oidc_provision
  SyncFederatedGrants(user, P, claims)   -- §8, cada login
COMMIT
return user
```

**Carrera dos callbacks:** segundo `INSERT users` pega UNIQUE(email) → rollback y `GetUserByEmail` + LinkExisting.

### 7.4 Vincular cuenta ya existente (mismo email)

| `existing.auth_method` | Acción |
|------------------------|--------|
| `local` / `local_and_oidc` | Si dominio allowlist **y** `email_verified`: INSERT link, set `auth_method='local_and_oidc'`. No tocar `password_hash`. Luego `SyncFederatedGrants`. |
| `oidc` sin link de **este** issuer | INSERT segundo link (otro IdP) si UNIQUE (user, provider) libre; si otro `sub` mismo issuer → fail `sub_conflict`. |
| disabled | `user_disabled` (admin GM manda, no el IdP) |

**No** auto-link si el email existente está **fuera** del allowlist (cuenta seed `root@…` o partner). `root` local no se fusiona por accidente.

Columna `user_roles.source`: el floor JIT y los roles mapeados del IdP nacen `oidc`; grants del admin en Manage quedan `local` y **no** los borra el sync (§8.4).

### 7.5 Qué **no** hace el JIT

- No asigna permisos atómicos (`agents.create`) desde un claim Entra: solo **roles** / **user_groups** GM (§8).  
- No emite `sl_*`.  
- No envía email de bienvenida.  
- No desactiva al user si desaparece del IdP (sin SCIM). Un admin pone `enabled=false`. El sync **sí** quita roles `source=oidc` si el grupo IdP ya no viene en el token.  
- No actualiza el nombre en cada login en MVP.

### 7.6 Login local vs JIT

| User | Password login | SSO |
|------|----------------|-----|
| JIT `auth_method=oidc`, hash NULL | 401 igual que credenciales inválidas (no leak) | sí |
| Local preexistente, luego linked | sí | sí |
| Híbrido (cerrado) | sí (si hay hash) | sí |

`POST /auth/login` si `password_hash IS NULL`: mismo 401 `Invalid credentials` que user not found (timing aproximado: hash dummy opcional).

### 7.7 Redirect post-login

Tras mint JWT, `next` allowlist. Default:

- si `HasPermission(ui.admin_access)` → `/v2/`  
- else → `/app/`

Igual que el login local actual (`role` derivado). Un JIT `operator` cae en chat end-user, no en Console.

### 7.8 Paquete Go (propuesto)

```text
gratia-backend/internal/oidc/
  discovery.go     // ProviderConfig from issuer; cache JWKS
  pkce.go
  start.go         // BuildAuthURL
  callback.go      // Exchange + VerifyIDToken
  claims.go        // email, verified, groups, roles; Entra vs Keycloak
  provision.go     // ResolveOrProvision (§7)
  sync.go          // SyncFederatedGrants (§8)
  domain.go        // NormalizeEmail, DomainAllowed
  errors.go        // typed: ErrDomainBlocked, ErrEmailUnverified, …
handlers/oidc_login.go
handlers/oidc_admin.go
jobs/worker_oidc_state_reaper.go   // 10 min
```

Dependencias: `github.com/coreos/go-oidc/v3`, `golang.org/x/oauth2`. Sin SDK Entra específico.

### 7.9 Errores de callback → UI

Redirect `/v2/login?oidc_error=<code>` (nunca tokens). Códigos estables i18n:

| code | Cuándo |
|------|--------|
| `state` | CSRF / TTL |
| `token` | exchange o id_token inválido |
| `email_missing` | sin claim email |
| `email_unverified` | verified ≠ true |
| `domain_blocked` | host ∉ allowlist |
| `not_provisioned` | jit off y user no existe |
| `user_disabled` | enabled=false |
| `sub_conflict` | mismo email, otro sub ya linkado |
| `denied` | IdP `error=access_denied` |

Logs: `user_id` si existe, `email_domain` (no local-part si se puede evitar PII en INFO), `provider_id`, `outcome`.

### 7.10 Tests mínimos (P3d sube a MVP, no fase tardía)

| Caso | Esperado |
|------|----------|
| Email `@empresa.es`, allowlist `[empresa.es]`, user nuevo | INSERT user operator + link |
| Email `@gmail.com`, allowlist empresa | `domain_blocked`, 0 users nuevas |
| Allowlist vacía + jit true | PUT provider 422; no enable |
| `email_verified=false` | `email_unverified` |
| Segundo login mismo `sub` | 0 INSERT users |
| Email ya local + verified + dominio | link + `local_and_oidc` |
| Email ya local **fuera** de dominio | no link |
| Dos requests paralelos mismo email | un user, un link (UNIQUE) |
| `default_role=admin` en PUT | 422 denylist |
| User JIT `enabled=false` | no JWT |

---

## 7bis. Schema extra respecto al borrador §5

```sql
-- JIT no se habilita sin dominios (constraint defensivo + validación app)
ALTER TABLE gratia.oidc_providers
  ADD CONSTRAINT oidc_jit_requires_domains CHECK (
    NOT jit_enabled OR cardinality(allowed_email_domains) >= 1
  );

-- user_roles: origen del grant (P3a, barato ahora)
ALTER TABLE gratia.user_roles
  ADD COLUMN IF NOT EXISTS source TEXT NOT NULL DEFAULT 'local'
  CHECK (source IN ('local', 'oidc'));

ALTER TABLE gratia.oidc_providers
  ADD COLUMN IF NOT EXISTS require_email_verified BOOLEAN NOT NULL DEFAULT true;
```

Default de producto al crear provider en UI: `jit_enabled=true`, `default_role=operator`, `require_email_verified=true`, `group_sync_mode=groups_and_roles`, `allowed_email_domains` obligatorio antes de Enable.

---

## 8. Mapeo IdP → RBAC Gratia (grill 2026-10-19: sí)

**Sí: el SSO tiene en cuenta grupos/roles del IdP.** No se copian permisos sueltos (`agents.create`) desde Entra. Se mapean **claims del token** a **roles GM** (y opcionalmente `user_groups`). El permiso efectivo sigue siendo la **unión** `HasPermission` de siempre.

```text
  Entra / Keycloak                         GratiaMesh
  ────────────────                         ──────────
  App role / grupo / realm role            role (admin, developer, …)
        │                                        │
        │  oidc_group_maps                         ├── role_permissions
        └──────────────────────────────────────────┤
                                                   └── HasPermission (sin cambios)

  Grupo Entra (object id)  ──map──►  user_group (auditors, aula-3b)
                                         └── user_group_roles → más permisos
```

Glosario (no mezclar):

| En el IdP | En Gratia | Qué implica |
|-----------|-----------|-------------|
| Entra **App role** (`roles` en el token) | `gratia.roles` | Capa preferida: estable, cabe en el token, sin Graph |
| Entra **grupo de seguridad** (claim `groups` = GUIDs) | `user_groups` y/o `roles` vía tabla de mapas | Útil para “departamento”; hay que pegar el Object ID en el mapa |
| Keycloak **realm/client role** o **group path** | igual | Mapper “Group Membership” / “realm roles” |
| Permiso GM (`metrics.view`) | **nunca** un claim IdP | Se hereda del *rol* GM al que mapeaste |

Ejemplo Entra:

| Usuario en Entra | Mapa en GM | Efecto en Gratia |
|------------------|------------|------------------|
| App role `Gratia.Developer` | `map_kind=role` → `developer` | Build agents/knowledge; `/v2` |
| App role `Gratia.Analyst` | → `analyst` | Metrics/jobs read |
| Grupo `sg-gratia-auditors` (GUID `aaaaaaaa-…`) | → user_group `auditors` (rol `analyst`) | Igual vía grupo |
| Ningún mapa | solo `default_role=operator` | Solo `/app` |

Un usuario puede llevar **varios** app roles; la unión de permisos es la misma que multi-rol local.

### 8.1 Cuándo corre el sync

**En cada callback SSO exitoso** (alta JIT y logins siguientes), dentro de la misma transacción que el user:

```text
SyncFederatedGrants(user, provider, claims):
  tokens = ExtractClaimValues(claims, provider.groups_claim)
           ∪ ExtractClaimValues(claims, extra.roles_claim)  # Entra: "roles"
  if provider.group_prefix != "":
      tokens = filter hasPrefix
  desired_roles, desired_groups = LookupMaps(provider.id, tokens)

  -- floor JIT
  desired_roles += { provider.default_role }

  -- ROLES source=oidc
  current = user_roles WHERE user_id AND source='oidc'
  DELETE those not in desired_roles
  INSERT missing desired_roles with source='oidc'

  -- GROUPS source=oidc (si map_kind=user_group)
  current_g = user_group_members WHERE user_id AND source='oidc'
  DELETE memberships oidc not in desired_groups
  INSERT missing with source='oidc'

  NEVER delete user_roles/members where source='local'
```

Si el usuario **pierde** el app role en Entra, el siguiente SSO le quita `developer` federado. Si un admin le había puesto `developer` a mano (`source=local`), **se queda**.

Login **solo password** (híbrido) **no** re-sincroniza grupos IdP (no hay token). El grant federado queda como en el último SSO hasta el próximo.

### 8.2 Extraer claims (Keycloak vs Entra)

```text
ExtractClaimValues(token, path):
  # path "groups" | "roles" | "realm_access.roles"
  value = nested JSON
  if string: [value]
  if []string: value
  if []any: stringify
  else: []
```

| IdP | Dónde mirar | Valor que va a `oidc_group_maps.idp_value` |
|-----|-------------|--------------------------------------------|
| **Entra App roles** | access token o id_token `roles` | valor del app role (`Gratia.Developer`) **recomendado** |
| **Entra groups** | id_token `groups` (Token configuration → Group claims) | **Object ID** del grupo (`xxxxxxxx-xxxx-…`). Nombres display no son estables |
| **Keycloak groups** | `groups` (path `/plataforma/builders`) | string tal cual el mapper; conviene paths cortos |
| **Keycloak realm roles** | `realm_access.roles` | `offline_access` se ignora; mapear solo roles de negocio |

**Entra — no usar Microsoft Graph en MVP.** Configurar *Group membership claims* (Security groups) o, mejor, **App roles** asignados a grupos Entra (el grupo da el app role; el token lleva `roles`, no 200 GUIDs).

Límite Entra: si hay demasiados grupos, el token trae `_claim_names` + overage. Sin Graph, **fail-open al floor operator** + log `groups_overage` (no adivinar). Mitigación: App roles.

### 8.3 Tabla de mapas (UI Manage → OIDC → Mappings)

`PUT /api/v1/admin/oidc/providers/{id}/maps` (`rbac.manage`):

```json
{
  "maps": [
    { "idp_value": "Gratia.Developer", "map_kind": "role", "target": "developer" },
    { "idp_value": "Gratia.Admin", "map_kind": "role", "target": "admin" },
    { "idp_value": "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", "map_kind": "user_group", "target": "auditors" }
  ]
}
```

`target` se resuelve por **nombre** de rol/grupo GM. Prohibido mapear a `superadmin` (denylist: solo asignación local). `admin` sí se puede mapear si el cliente lo pide (documentar riesgo).

`group_sync_mode`:

| Valor | Efecto |
|-------|--------|
| `off` | Solo floor `default_role` (lab) |
| `roles` | Solo `map_kind=role` (Entra app roles — **default recomendado Entra**) |
| `groups` | Solo `user_group` |
| `groups_and_roles` | ambos — **default de producto** |

### 8.4 Qué no se pisa

| Grant | `source` | ¿El SSO lo borra? |
|-------|----------|-------------------|
| Floor JIT `operator` | `oidc` | No, mientras el provider tenga ese default |
| Rol mapeado desde IdP | `oidc` | Sí, si el claim ya no viene |
| Rol puesto en Users UI | `local` | **Nunca** |
| Membership grupo UI | `local` | **Nunca** |
| Membership grupo mapeado | `oidc` | Sí, si el grupo IdP desaparece |

Hace falta `user_group_members.source` (`local`\|`oidc`), análogo a `user_roles.source`.

### 8.5 Permisos resultantes

No hay tabla “Entra group → permission code”. Cadena:

```text
App role Gratia.Analyst
  → role GM analyst
    → permissions seed (ui.admin_access, metrics.view, jobs.read, …)
      → nav /v2 Operate Metrics
```

Un custom role GM (`finops`) también es `target` válido: se crea en Manage → RBAC y se pega el `idp_value` Entra.

### 8.6 Tests de sync

| Caso | Esperado |
|------|----------|
| JIT sin mapas | solo `operator` oidc |
| Token con `Gratia.Developer` mapeado | `operator` ∪ `developer`; entra `/v2` |
| Segundo login sin ese app role | se quita `developer` oidc; `operator` queda |
| Admin local había dado `developer` | no se quita al perder el app role |
| Mapa a `superadmin` | PUT maps 422 |
| Entra overage `_claim_names` | log + no añadir roles de grupos; floor intacto |
| Login password (híbrido) | no cambia grants oidc |

---

## 9. Configuración (ops)

### 9.1 UI Manage → Settings / OIDC (`settings.manage`)

Campos del formulario (espejo de `oidc_providers`):

| Campo | Ejemplo Keycloak | Ejemplo Entra |
|-------|------------------|---------------|
| Name | `keycloak` | `entra` |
| Issuer | `https://idp.ejemplo/realms/gratia` | `https://login.microsoftonline.com/<tenant>/v2.0` |
| Client ID | `gratiamesh` | App (client) ID |
| Client secret | confidential client | confidential (web) |
| Redirect URI | `https://gratia.ejemplo/api/v1/auth/oidc/callback` | igual (registrar en IdP) |
| Scopes | `openid email profile groups` | `openid email profile` (+ `GroupMember.Read.All` solo si groups Graph — **evitar en MVP**) |
| Email / name / groups claims | `email`, `name`, `groups` | `email`/`preferred_username`, `name`, `roles` |
| JIT | **on** + domains obligatorios | igual (decisión B) |
| Default role | `operator` (denylist admin/superadmin) | igual |
| Group sync | `groups_and_roles` + tabla mapas | Entra: preferir App roles → `roles` |
| Enabled | toggle | toggle |

Test button: `GET` discovery + JWKS (no login).

### 9.2 Env / Helm (override opcional)

No duplicar toda la config en env. Solo:

| Variable | Uso |
|----------|-----|
| `GRATIA_OIDC_ENABLED` | Force-disable SSO (incidente); el login local híbrido sigue |
| Redirect público | derivado de public URL de instancia (Caddy / `GRATIA_PUBLIC_URL`) |

Helm values `oidc:` para k3s-dev (IdP de lab).

### 9.3 Checklist IdP (ops)

**Keycloak**

1. Client confidential, Standard flow ON, Direct access grants OFF.  
2. Valid redirect URIs exactas.  
3. Mapper Group Membership → claim `groups`.  
4. Email as username o claim `email` verificado.

**Entra ID (mapeo recomendado)**

1. App registration (Web) + secret + redirect URI.  
2. Token: claim `email` + **App roles** en el manifiesto (`Gratia.Developer`, `Gratia.Analyst`, `Gratia.Admin`, …).  
3. Enterprise application: asignar **grupos Entra a app roles** (el usuario hereda el role en el token `roles`).  
4. En GM: mapas `Gratia.Developer` → rol `developer`, etc.  
5. Groups claim (GUIDs) solo si hace falta `user_groups`; *no* `GroupMember.Read.All` / Graph.  
6. Si el token trae overage de grupos, usar solo App roles.

---

## 10. API (propuesta)

| Método | Ruta | Auth | Función |
|--------|------|------|---------|
| GET | `/api/v1/auth/oidc/providers` | público (solo `id,name,enabled` de enabled) | Botones login |
| GET | `/api/v1/auth/oidc/start` | público | 302 IdP |
| GET | `/api/v1/auth/oidc/callback` | público | 302 app + cookie |
| POST | `/api/v1/auth/oidc/logout` | sesión | opcional RP logout |
| GET/PUT | `/api/v1/admin/oidc/providers` | `settings.manage` | CRUD |
| PUT | `/api/v1/admin/oidc/providers/{id}/maps` | `rbac.manage` | group maps |
| POST | `/api/v1/admin/oidc/providers/{id}/test` | `settings.manage` | discovery |

Login local: si `sso_only` (setting) **y** no emergency → `POST /auth/login` 403 `local_login_disabled` excepto `auth_method=local` seed / emergency flag.

---

## 11. UI

- `/v2/login` y `/app/login`: si hay provider enabled → botón primario SSO; formulario password colapsable (“Usar cuenta local”).  
- Error callback: query `?oidc_error=` mapeado a i18n (state inválido, email no permitido, usuario deshabilitado, link required).  
- Users: badge `OIDC` / `Local`; no pedir password reset a OIDC-only.  
- Confirms: `gmConfirm` / toasts, no `alert`.  
- Tras UI: **`make frontend-embed`**.

E2E: mock OIDC (Dex/Keycloak testcontainers **o** httptest discovery) — no depender de Entra real en CI.

---

## 12. Decisiones de grill

| # | Pregunta | Estado | Resolución |
|---|----------|--------|------------|
| **1** | ¿Alta de usuarios SSO? | **Cerrado** | **B — JIT + dominio.** §7 |
| **2** | ¿Apagar login password? | **Cerrado 2026-10-19** | **Híbrido siempre.** SSO + password local. Sin `sso_only` en MVP. |
| **5** | ¿Sync grupos/roles IdP? | **Cerrado 2026-10-19** | **Sí.** Claims → roles GM y/o `user_groups` cada SSO. No mapear permisos atómicos. Entra: App roles. §8 |
| **6** | ¿Link email existente? | **Cerrado** | Auto-link si verified + dominio allowlist. §7.4 |
| **3** | ¿Protocolo? | Abierto | Rec: solo OIDC; SAML vía Keycloak |
| **4** | ¿N IdPs? | Abierto | Rec: schema N; UI 1 enabled en MVP |
| **7** | ¿CLI? | Abierto | Rec: password ahora; `--oidc` después |
| **8** | ¿IdP de referencia lab? | Abierto | Rec: Keycloak en k3s-dev/bare; guía Entra en el mismo doc |

---

## 13. Fases de implementación

| Fase | Scope | Complejidad / ~LOC / riesgo / verificación |
|------|--------|--------------------------------------------|
| **P3a** | Schema `oidc_*` + `password_hash` nullable + `auth_method` CHECK | `M` / ~200 SQL / medio / goose |
| **P3b** | `internal/oidc` discovery, PKCE, callback, mint JWT, audit outcomes | `L` / ~700 Go / alto / unit mock OIDC |
| **P3c** | Login UI botones + errors; settings CRUD provider | `M` / ~400 FE / medio / E2E Dex/Keycloak |
| **P3d** | JIT+domains + link email_verified (**MVP, no diferible**) | `M` / ~250 / alto / tests §7.10 |
| **P3e** | `SyncFederatedGrants` + mapas UI + `user_roles.source` / `user_group_members.source` | `L` / ~450 / alto / tests §8.6 |
| **P3f** | CLI `--oidc`, RP logout opcional | `M` / ~250 / medio / CLI smoke |

**Primera entrega útil:** P3a–**P3e** (OIDC + JIT dominio + **híbrido** + **mapas grupo/rol IdP**). P3e no se difiere: sin sync, Entra no gobierna permisos GM.

---

## 14. Seguridad

| Riesgo | Mitigación |
|--------|------------|
| CSRF en callback | `state` opaco + cookie Lax + TTL 10m one-time |
| Code interception | PKCE S256 obligatorio |
| Mix-up (token de otro issuer) | Validar `iss` + `aud` = client_id; link `(issuer,sub)` |
| Account takeover por email | No auto-link sin `email_verified`; allowlist dominio |
| Lock-out IdP caído | Login local + `GRATIA_EMERGENCY_LOCAL_LOGIN` |
| Secret en logs | Nunca loguear `code`, tokens IdP, client_secret |
| Redirect open | `next` allowlist `/v2`, `/app`, paths relativos |
| Cookie Strict sesión | No reutilizar para state |
| Groups Entra overflow | App roles, no Graph groups en MVP |
| JWT IdP como sesión GM | Prohibido en este plan |

Auditoría: outcomes `oidc_start`, `oidc_success`, `oidc_denied`, `oidc_provision`, `oidc_link`, `oidc_domain_blocked`. Webhook `auth.login` existente con `method=oidc`.

---

## 15. Relación con otros planes

| Plan | Relación |
|------|----------|
| `PLAN_RBAC_AND_KEYCLOAK` | P3 de ese doc **se desglosa aquí**; P0–P2 prerrequisito **ya hecho** |
| `FEDERATION_PLAN` | Otro problema (N instancias GM) |
| `PLAN_AGENT_IDENTITY` | NHI `ga_*` ≠ SSO humano |
| `PLAN_PROMETHEUS_GRAFANA` SSO-B | Después; mismo issuer opcional |
| `PLAN_ENCRYPTION_AT_REST` | Cifrar `client_secret_enc` |
| Open Max / pack IdP & Access | Código en repo; servicio = wire Keycloak/Entra + mapas |

---

## 16. Out of scope (explícito)

- SAML/LDAP nativos.  
- SCIM inbound.  
- Validar Bearer Entra en `/v1` (pasar por GM JWT o `sl_*`).  
- Impersonación IdP → tool MCP “on behalf of”.  
- Multi-tenant `tid` como `tenant_id` de producto.  
- Keycloak Authorization Services / FGAP.  
- Password grant / ROPC.  
- Social login (Google personal) como primer IdP de referencia.

---

## 17. Referencias

- Código: `internal/auth/{jwt,middleware,password}.go`, `handlers/auth.go`, `routes_auth.go`, `migrations/00071` (`auth_method`)  
- UI: `gratia-frontend/src/pages/v2/login.astro`, `src/pages/app/login.astro`  
- [`docs/RBAC.md`](RBAC.md) · [`PLAN_RBAC_AND_KEYCLOAK.md`](PLAN_RBAC_AND_KEYCLOAK.md) §10  
- `coreos/go-oidc/v3` + `golang.org/x/oauth2`  
- [Microsoft identity platform — OIDC](https://learn.microsoft.com/en-us/entra/identity-platform/v2-protocols-oidc)  
- Keycloak OIDC well-known: `{issuer}/.well-known/openid-configuration`
