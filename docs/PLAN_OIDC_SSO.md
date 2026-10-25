# Plan: Login federado (OIDC) — Keycloak / Entra ID / IdP genérico

> **Estado:** P3a–P3e implementado (schema, PKCE start/callback/resume, JIT+dominio, SyncFederatedGrants, login híbrido + skip-form, Manage → Identity). P3f CLI `--oidc` / RP logout y P3g refresh cookie **pendientes**. · **Fecha:** 2026-10-19 · **Grill:** JIT+dominio · **híbrido** · **sync IdP→RBAC** · **N IdPs** · sesión GM + SSO silencioso · **Keycloak OP (no Gatekeeper)**
> **Encaje:** amplía [`PLAN_RBAC_AND_KEYCLOAK.md`](PLAN_RBAC_AND_KEYCLOAK.md) §10. RBAC local **ya es** el motor de autorización; este plan **no** lo sustituye.  
> **No es** [`FEDERATION_PLAN.md`](FEDERATION_PLAN.md) (federación **entre instancias** GratiaMesh). Aquí *federar* = **identidad humana** vía IdP externo.

**Complejidad:** `XL` · **~LOC:** ~1.5k–2.5k (backend + migración + UI login/settings) · **Riesgo:** alto (auth, lock-out, cookies) · **Superficie:** `internal/auth`, `handlers/auth*`, `migrations`, login `/admin` `/app`, settings, CLI · **Verificación:** unit OIDC mock + E2E IdP de prueba + break-glass local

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
| UI login | `/admin/login`, `/app/login` email+password | Botón “Continuar con {IdP}” |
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
7. **N IdPs simultáneos** (grill 2026-10-19): varios `enabled=true`; la UI lista todos. Hint de último IdP + dominio de email para no adivinar.  
8. **API keys y MCP tools no usan OIDC de usuario.** Siguen `sl_*` / JWT de sesión ya emitido.

---

## 5. Modelo de datos

Migración aplicada: `00105_sponsor_acl_oidc.sql` (sponsor, `resource_acl` y OIDC juntos). No reutilizar el nombre fantasma `00031_rbac_oidc`.

```sql
-- N proveedores simultáneos; la UI lista todos los enabled.
CREATE TABLE gratia.oidc_providers (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name            TEXT NOT NULL UNIQUE,           -- 'keycloak-prod', 'entra-corp'
    display_name    TEXT NOT NULL DEFAULT '',       -- botón: "Microsoft 365", "Keycloak Corp"
    issuer          TEXT NOT NULL UNIQUE,           -- discovery: {issuer}/.well-known/openid-configuration
    client_id       TEXT NOT NULL,
    client_secret_enc BYTEA,                        -- NULL si public + PKCE only
    redirect_uri    TEXT NOT NULL,                  -- https://<host>/api/v1/auth/oidc/callback
    scopes          TEXT NOT NULL DEFAULT 'openid email profile',
    enabled         BOOLEAN NOT NULL DEFAULT false,
    is_default      BOOLEAN NOT NULL DEFAULT false, -- a lo sumo uno; botón primario (no auto-redirect)
    sort_order      INT NOT NULL DEFAULT 0,
    -- Home Realm Discovery: dominio de email → este IdP (hint en el form)
    email_domains   TEXT[] NOT NULL DEFAULT '{}',   -- {'contoso.com','corp.contoso.com'}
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

-- A lo sumo un default (estilo de botón; silent SSO usa hint, no este flag).
CREATE UNIQUE INDEX oidc_providers_one_default
    ON gratia.oidc_providers ((true)) WHERE is_default;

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
    redirect_after TEXT NOT NULL DEFAULT '/admin/',
    prompt_none   BOOLEAN NOT NULL DEFAULT false, -- silent SSO; callback no reintenta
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

-- Grants federados aislados por IdP (N providers).
ALTER TABLE gratia.user_roles
    ADD COLUMN IF NOT EXISTS oidc_provider_id UUID
        REFERENCES gratia.oidc_providers(id) ON DELETE CASCADE;
ALTER TABLE gratia.user_group_members
    ADD COLUMN IF NOT EXISTS oidc_provider_id UUID
        REFERENCES gratia.oidc_providers(id) ON DELETE CASCADE;
```

**No** guardar access/refresh del IdP salvo que se implemente *logout federado* (end_session). MVP: no persistir tokens IdP.

---

## 6. Flujo de autenticación

### 6.0 Tres “sesiones” (no confundir)

La página de login de Gratia **no puede leer** cookies de Entra/Keycloak (otro origen). “¿El navegador ya tiene sesión?” son **capas distintas**:

| Capa | Dónde vive | ¿La página `/admin/login` la ve? | Confiar |
|------|------------|--------------------------------|---------|
| **A. Sesión Gratia** | cookie `gratia_access_token` (HttpOnly, SameSite=**Strict**, hoy TTL **15 min**) | Solo vía `GET /api/v1/auth/me` (`credentials: include`) | **Sí.** Si `/me` = 200, **no mostrar formulario**: redirect `/admin` o `/app` según `ui.admin_access`. |
| **B. Refresh Gratia** | hoy el refresh JWT **no** va en cookie de browser (sí en body para CLI) | No | Plan P3: cookie `gratia_refresh_token` HttpOnly **Lax o Strict**, rotación; el login page / shell llama `POST /auth/refresh` si access caducó. |
| **C. Sesión IdP** | cookies de `login.microsoftonline.com` / Keycloak | **No.** JS de GM no las ve | **No confiar a ciegas.** Se **pregunta** al IdP con OIDC (`prompt=none` o redirect normal). Si el IdP aún tiene SSO, el usuario no ve password de GM ni a veces ni la del IdP. |

**Hoy (hueco):** `AdminLayout` sí usa `/auth/me` y redirige a login si 401. **`/admin/login` no llama `/auth/me` al cargar**: si el user abre `/admin/login` con cookie válida, **vuelve a ver el formulario**. Eso hay que cerrar independientemente del IdP.

```text
GET /admin/login  o  GET /app/login
        │
        ├─ GET /api/v1/auth/me
        │     200 → redirect destino (confiar sesión GM). Fin.
        │     401 → intentar POST /auth/refresh (si hay refresh cookie)
        │             200 → set access cookie → /me → redirect. Fin.
        │
        ├─ si hay cookie Lax `gratia_oidc_hint` = provider_id
        │     y no hay ?force_login=1
        │     →  GET /auth/oidc/start?provider=…&prompt=none&next=…
        │           IdP silent OK → callback → sesión GM. Fin.
        │           IdP login_required → volver a /login con botones (no loop)
        │
        └─ mostrar UI híbrida: N botones IdP + formulario local
```

`?force_login=1` / “Usar otra cuenta” borra hint y no hace `prompt=none` (logout de GM ya borró access cookie; el IdP puede seguir logado — el user elige otro IdP o cuenta).

**No** hacer `prompt=none` contra **todos** los IdPs a la vez (N round-trips, loops, mix-up). Solo el hint o el que el user acaba de pulsar.

### 6.1 Human (browser) — N proveedores

```text
1. GET /api/v1/auth/oidc/start?provider=<id|name>&next=/admin/[&prompt=none]
     • `provider` obligatorio si hay N enabled (o se usa `default` / hint)
     • 404/400 si provider desconocido o disabled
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
     • set cookie Lax `gratia_oidc_hint`=<provider_id> Max-Age=90d Path=/
     • borra state
     • 302 next (allowlist paths /admin /app)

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

### 6.5 N IdPs simultáneos (grill 2026-10-19)

**Cerrado:** una instancia admite **varios** `oidc_providers` con `enabled=true` a la vez (Entra + Keycloak + un segundo tenant). No hay “un solo enabled en UI”.

#### Routing

| Entrada | Comportamiento |
|---------|----------------|
| User pulsa botón | `GET /auth/oidc/start?provider=<name\|id>` |
| Deep link / bookmark | `/admin/login?idp=entra` o start directo (intranet, “Login with Microsoft”) |
| Cookie `gratia_oidc_hint` | Tras sesión GM caducada: silent `prompt=none` **solo** ese provider |
| Email tipeado (HRD) | Dominio ∈ `email_domains` del provider → resaltar botón o auto-start **si** el user pulsa continuar (no redirigir al primer keystroke) |
| `is_default=true` | Botón primario visual. **No** auto-redirect en visita fría (híbrido: hay que ver el form local) |
| Varios enabled, sin hint | Mostrar **todos** los botones; no `prompt=none` contra la lista |

Un usuario puede tener **varios** `oidc_user_links` (mismo `users.id`, distinto `provider_id`). El `(issuer, sub)` sigue siendo único global.

`email_domains` **no se solapan** entre providers `enabled`: PUT 422 `oidc_domain_conflict`. Es Home Realm Discovery, no allowlist JIT (`allowed_email_domains` sigue siendo el filtro de alta, por provider).

Callback **único** `/api/v1/auth/oidc/callback`: el `state` lleva `provider_id`. Cada IdP registra **la misma** redirect URI (Entra/Keycloak lo permiten). No hace falta `/callback/{id}` en MVP.

Maps de grupos/roles son **por provider**: `oidc_group_maps.provider_id`. Un `Gratia.Developer` de Entra no aplica al token de Keycloak.

`SyncFederatedGrants` solo toca grants `source=oidc` de **ese** `provider_id`. Si el user también entra por Keycloak, los grants del otro IdP no se borran en este login. Modelo: grants oidc etiquetados por provider (columna `user_roles.oidc_provider_id` nullable; `NULL` = legado / floor JIT del último provider). Alternativa más simple MVP: un user “principalmente” de un IdP; el segundo link no reescribe roles del primero — **documentar**: sync del login actual reemplaza solo filas `source=oidc AND oidc_provider_id = current`. Floor `default_role` se asigna al provider que hizo el JIT.

#### Límites de producto

- Sin tope duro; UI de settings lista + form. 10 IdPs es más que suficiente.  
- IdP-initiated *protocolo* (unsolicited `code`/`id_token` POST al ACS) **fuera de MVP** — solo SP-initiated (§6.1). El atajo de usuario “abro Keycloak y pincho Gratia” **sí** entra: es un deep link a `start` (§6.6).  
- Mix-up: validar `iss` del `id_token` = `oidc_providers.issuer` de la fila del state.

### 6.6 Usar el login de Keycloak para entrar en Gratia (recomendado)

**Sí se puede. Es el camino enterprise recomendado** cuando el cliente ya tiene Keycloak (o Entra) como IdP corporativo.

El usuario **autentica en la página de Keycloak** (password, MFA, tema, políticas, sesión SSO del realm). Gratia **no** ve esa contraseña. Tras el callback, GM mint su JWT y aplica RBAC local. Eso **es** “aprovechar el login de Keycloak”.

```text
Recomendado (OIDC Authorization Code + PKCE, SP-initiated)
  User → https://gratia.ejemplo/admin/login  (botón Keycloak)
       o  https://gratia.ejemplo/api/v1/auth/oidc/start?provider=keycloak&next=/admin/
       o  tile "GratiaMesh" en Keycloak Account Console (Root URL = esa start)
            → 302 authorize Keycloak
            → si ya hay SSO del realm: Keycloak NO pide password otra vez
            → callback GM → cookie gratia_access_token
```

Si el usuario **ya está logado en Keycloak** (intranet, otras apps del mismo realm), el round-trip suele ser invisible: no hay segundo password. Eso cubre “el navegador ya tiene sesión del IdP” (§6.0 capa C) **sin** leer cookies ajenas.

| Cómo lo pide el cliente | ¿Hacerlo? | Cómo |
|-------------------------|-----------|------|
| “Que entren con usuario/clave de Keycloak” | **Sí, default** | Provider OIDC + botón / `?idp=keycloak` |
| “Que no vean el form de Gratia; van al tile de Keycloak” | **Sí** | Client Keycloak: *Root URL* / *Home URL* / *Base URL* = `https://<gm>/api/v1/auth/oidc/start?provider=keycloak&next=/admin/`. El form híbrido sigue existiendo para `root` / break-glass. |
| “Si ya abrí el correo/intranet Keycloak, Gratia no pregunte” | **Sí** | SSO del realm + `prompt=none` con hint tras la primera vez (§6.0) |
| “Poner oauth2-proxy / Gatekeeper / Traefik forward-auth **delante** de GM y fiar `X-Forwarded-User`” | **No** | Doble sesión, rompe JWT GM, CLI, `sl_*`, cookie Strict, JIT/RBAC, emergency `root`. El IdP no debe autorizar APIs de Gratia. |
| “Validar el access_token de Keycloak en cada request GM” | **No** | GM es el STS (§3). Keycloak no sustituye `HasPermission`. |
| “SAML IdP-initiated (POST unsolicited al ACS)” | **No en P3** | OIDC no tiene ese flujo; el tile → `start` lo cubre en UX. |

**Keycloak Authorization Services / FGAP / fine-grained admin:** no. Los grupos/roles del realm **alimentan** `user_roles` / `user_groups` (§8); la decisión de “¿puede abrir Jobs?” sigue en GM.

Checklist extra (ops, encima de §9.3):

1. Client type **confidential** (o public + PKCE), Standard flow ON, Implicit OFF, Direct access grants OFF.  
2. Valid redirect URI **exacta**: `https://<gm>/api/v1/auth/oidc/callback`.  
3. *Root URL* = start URL de GM (tile del account console).  
4. Web origins: origen de GM (CORS no aplica al code flow de browser redirect, pero evita líos de JS).  
5. Mapper **email** + **email verified**; Group Membership → `groups` y/o realm roles → `realm_access.roles`.  
6. No usar *Identity Brokering* de Keycloak **hacia** GM (GM es el RP, Keycloak es el OP). Broker sí es válido **delante** de Keycloak (ADFS/SAML → Keycloak → GM OIDC).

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

- si `HasPermission(ui.admin_access)` → `/admin/`  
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

Redirect `/admin/login?oidc_error=<code>` (nunca tokens). Códigos estables i18n:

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
| App role `Gratia.Developer` | `map_kind=role` → `developer` | Build agents/knowledge; `/admin` |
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

Hace falta `user_group_members.source` (`local`\|`oidc`), análogo a `user_roles.source`, más `oidc_provider_id` para no pisar grants del otro IdP.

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
| Token con `Gratia.Developer` mapeado | `operator` ∪ `developer`; entra `/admin` |
| Segundo login sin ese app role | se quita `developer` oidc; `operator` queda |
| Admin local había dado `developer` | no se quita al perder el app role |
| Mapa a `superadmin` | PUT maps 422 |
| Entra overage `_claim_names` | log + no añadir roles de grupos; floor intacto |
| Login password (híbrido) | no cambia grants oidc |

---

## 9. Configuración (ops)

### 9.1 UI Manage → Identity (`/admin/manage/identity`, `settings.manage`)

No meter N IdPs en Settings. Página dedicada (§11.3). Campos del formulario (espejo de `oidc_providers`):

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

1. Client confidential, Standard flow ON, Direct access grants OFF, Implicit OFF.  
2. Valid redirect URI exacta: `https://<gm>/api/v1/auth/oidc/callback`.  
3. *Root URL* / Home URL = `https://<gm>/api/v1/auth/oidc/start?provider=keycloak&next=/admin/` (tile “entrar a Gratia”).  
4. Mapper Group Membership → claim `groups`; email + email verified.  
5. No Gatekeeper / oauth2-proxy delante de GM (§6.6).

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
| GET | `/api/v1/auth/oidc/providers` | público (solo `id,name,display_name,is_default,sort_order,email_domains` de enabled) | Botones + HRD |
| GET | `/api/v1/auth/oidc/start` | público | 302 IdP |
| GET | `/api/v1/auth/oidc/callback` | público | 302 app + cookie |
| POST | `/api/v1/auth/oidc/logout` | sesión | opcional RP logout |
| GET/PUT | `/api/v1/admin/oidc/providers` | `settings.manage` | CRUD |
| PUT | `/api/v1/admin/oidc/providers/{id}/maps` | `rbac.manage` | group maps |
| POST | `/api/v1/admin/oidc/providers/{id}/test` | `settings.manage` | discovery |

Login local: si `sso_only` (setting) **y** no emergency → `POST /auth/login` 403 `local_login_disabled` excepto `auth_method=local` seed / emergency flag.

---

## 11. UI

### 11.1 Login: no volver a pedir credenciales si ya hay sesión GM

Hoy `AdminLayout` / `AppLayout` llaman `GET /api/v1/auth/me` y, si 401, mandan a `/admin/login`. **El propio login no hace `/me`**: abrir `/admin/login` con cookie viva muestra el formulario otra vez.

P3c **obligatorio** en `g2Login` / `appLogin` `init()`:

1. `fetch('/api/v1/auth/me', { credentials: 'include' })`  
2. Si 200 → `location` = `safeNextUrl()` o `/admin/` / `/app/` según `ui.admin_access`. **No pintar el form.**  
3. Si 401 y existe refresh cookie → `POST /auth/refresh`; si 200, repetir (2).  
4. Si sigue 401 y hay `gratia_oidc_hint` y **no** `?force_login=1` ni `sessionExpired` recién marcado → `location = /api/v1/auth/oidc/start?provider=…&prompt=none&next=…`  
5. Si el IdP responde `login_required` / `interaction_required` → volver a `/login?oidc_error=sso_silent_failed` **sin** reintentar silent. Pintar botones + form.  
6. `?idp=<name>` → start inmediato (sin silent); el user eligió.

El usuario **no** “confía el navegador” leyendo cookies del IdP. Confía **solo** cookie GM (capa A/B) o un **round-trip OIDC** (capa C).

### 11.2 Login híbrido con N IdPs

- Lista `GET /auth/oidc/providers` → un botón por provider (`display_name`, `is_default` = estilo primario).  
- Formulario password **siempre visible** (híbrido); no colapsar tanto que `root` no se vea.  
- Al tipear email: si el dominio coincide `email_domains`, highlight del botón IdP (“Continuar con Microsoft 365”).  
- “Usar otra cuenta” → `?force_login=1` (no silent).  
- Error callback: `?oidc_error=` i18n (`state` inválido, email no permitido, usuario deshabilitado, link required, `sso_silent_failed`).  
- Users: badge `OIDC` / `Local`; no pedir password reset a OIDC-only.  
- Confirms: `gmConfirm` / toasts, no `alert`.  
- Tras UI: **`make frontend-embed`**.

E2E: mock OIDC (Dex/Keycloak testcontainers **o** httptest discovery) — no depender de Entra real en CI. Dos providers fake en el mismo test de picker.

### 11.3 Admin UX — Manage → Identity (SSO)

OIDC **no** va como un bloque más en Settings (ese scroll ya cubre runtime, SMTP, quotas…). N providers + mapas de grupos es CRUD, como Groups/RBAC.

**Navegación:** rail Manage → **Identity** (`/admin/manage/identity`). Permiso: `settings.manage` para mutar; `settings.read` ve la lista. Mapas IdP→rol/grupo: también `rbac.manage` (el PUT maps ya lo exige). Settings gana un enlace corto “SSO providers → Identity” + kill switch de incidente (`GRATIA_OIDC_ENABLED` reflejado, no editable ahí si viene de env).

**Lista**

| Columna | Comportamiento |
|---------|----------------|
| Display name | Botón de login |
| `name` (slug) | `?idp=` / `provider=` |
| Issuer | truncado |
| Enabled | switch; **fail-closed**: no se puede enable si JIT on y `allowed_email_domains` vacío |
| Default | radio (a lo sumo uno); solo estilo de botón |
| Test | “Discovery OK” / error JWKS |
| Acciones | Edit, maps, delete (`gmConfirm` danger) |

**Alta / edición (wizard 4 pasos, un `<dialog>` grande, no `window.confirm`)**

1. **Issuer** — pegar discovery URL o issuer; botón **Test** (`POST …/test`) rellena authorization/token/jwks. Copy-paste de redirect URI fija `https://<public>/api/v1/auth/oidc/callback`.  
2. **Client** — client id, secret (write-only; “••••” si ya hay), scopes, claims (`email`/`name`/`groups`). Checklist Keycloak Root URL = start URL (§6.6).  
3. **Provisioning** — JIT on + chips de `allowed_email_domains` (obligatorio para enable). `default_role` select de roles system **excepto** admin/superadmin. HRD `email_domains` (no solapar).  
4. **Maps** — tabla `idp_value` → `map_kind` (role \| user_group) → picker de **roles GM** o **grupos GM existentes**. Empty state: “Crea el grupo `eval-operators` en Groups y el rol custom en RBAC, luego mapea el grupo Keycloak aquí.” Preview: “Keycloak `/eval-builders` → grupo GM `eval-operators` → rol `eval-operators` → `eval.manage`”. Denylist `superadmin`.  

**Preview login:** strip de botones como se verán en `/admin/login` (orden `sort_order`, default resaltado).

**Users:** columna/badge `OIDC` / `Local` / `local_and_oidc`; deshabilitar “reset password” si no hay hash.

No mezclar secretos en `app_settings` JSON. Todo en `oidc_providers`.

### 11.4 Capacidades admin por grupo (ya existe; receta)

Los grupos **no** tienen permisos atómicos. Cadena:

```text
IdP group/app role
  → oidc_group_maps (role | user_group)
    → GM role o GM group (que hereda roles)
      → permissions (eval.manage, metrics.view, …)
        → nav / botones / API
```

Receta en [`RBAC.md`](RBAC.md): rol custom `eval-operators` vs `eval-viewers` (`eval.read` + `metrics.view`). La UI de Groups muestra **Effective permissions**. Eval oculta crear/ejecutar sin `eval.manage`.

---

## 12. Decisiones de grill

| # | Pregunta | Estado | Resolución |
|---|----------|--------|------------|
| **1** | ¿Alta de usuarios SSO? | **Cerrado** | **B — JIT + dominio.** §7 |
| **2** | ¿Apagar login password? | **Cerrado 2026-10-19** | **Híbrido siempre.** SSO + password local. Sin `sso_only` en MVP. |
| **5** | ¿Sync grupos/roles IdP? | **Cerrado 2026-10-19** | **Sí.** Claims → roles GM y/o `user_groups` cada SSO. No mapear permisos atómicos. Entra: App roles. §8 |
| **6** | ¿Link email existente? | **Cerrado** | Auto-link si verified + dominio allowlist. §7.4 |
| **3** | ¿Protocolo? | Abierto | Rec: solo OIDC; SAML vía Keycloak |
| **4** | ¿N IdPs? | **Cerrado 2026-10-19** | **N simultáneos.** Botones + `?idp=` + hint + HRD por dominio. Sync grants aislado por `provider_id`. §6.5 |
| **7** | ¿CLI? | Abierto | Rec: password ahora; `--oidc` después |
| **8** | ¿IdP de referencia lab? | Abierto | Rec: Keycloak en k3s-dev/bare; guía Entra en el mismo doc |
| **9** | ¿Saltar el form si hay sesión? | **Cerrado 2026-10-19** | **Sí, sesión GM** (`/auth/me` + refresh). IdP solo con `prompt=none` + hint, nunca oliendo cookies ajenas. §6.0 §11.1 |
| **10** | ¿Login Keycloak como puerta? | **Cerrado 2026-10-19** | **Sí, recomendado** OIDC SP-initiated (+ tile Root URL). No proxy/Gatekeeper ni Bearer Keycloak en APIs GM. §6.6 |

---

## 13. Fases de implementación

| Fase | Scope | Complejidad / ~LOC / riesgo / verificación |
|------|--------|--------------------------------------------|
| **P3a** | Schema `oidc_*` + `password_hash` nullable + `auth_method` CHECK | `M` / ~200 SQL / medio / goose |
| **P3b** | `internal/oidc` discovery, PKCE, callback, mint JWT, audit outcomes | `L` / ~700 Go / alto / unit mock OIDC |
| **P3c** | Login UI: `/me` skip-form + N botones + HRD + hint silent; **Manage → Identity** CRUD N providers + maps | `M` / ~600 FE / medio / E2E Dex + 2 fake IdPs |
| **P3d** | JIT+domains + link email_verified (**MVP, no diferible**) | `M` / ~250 / alto / tests §7.10 |
| **P3e** | `SyncFederatedGrants` + mapas UI + `user_roles.source` / `user_group_members.source` | `L` / ~450 / alto / tests §8.6 |
| **P3f** | CLI `--oidc`, RP logout opcional | `M` / ~250 / medio / CLI smoke |
| **P3g** | Refresh JWT en cookie browser (TTL sesión real > 15 min access) | `S` / ~80 / medio / no 401 a los 15 min con refresh vivo |

**Primera entrega útil:** P3a–**P3e** + el skip-form de P3c (OIDC + JIT + **híbrido** + **N IdPs** + **mapas** + no re-pedir login si `/me` es 200). P3e no se difiere. Silent `prompt=none` puede ir en el mismo P3c. P3g es higiene de sesión actual (independiente del IdP).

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
| Redirect open | `next` solo `/admin/`, `/app/` o el path exacto; `path.Clean`; rechaza `..`, `\` y controles. `redirect_uri` siempre el ACS canónico (`CanonicalRedirectURI`), ignorando el valor guardado |
| Issuer claro / metadata | `https` por defecto. `GRATIA_OIDC_ALLOW_HTTP_ISSUER` solo para laboratorio. Discovery bloquea link-local, `169.254.169.254`, hostname `localhost` y metadata; RFC1918 sigue permitido (Keycloak interno) |
| SSRF en Test | Cliente con DNS pin, sin proxy, ≤3 redirects, timeout 10s. El 502 dice `discovery failed` (sin cuerpo del IdP) |
| Access token sin firma | Grupos del access token solo si el JWT verifica con JWKS (`SkipClientIDCheck` + `SkipIssuerCheck` para Entra). Token opaco o firma inválida: se ignoran |
| `preferred_username` como email | No hay fallback. Solo si el admin fija `email_claim=preferred_username` |
| Allowlist al volver | Si `allowed_email_domains` no está vacía, se aplica en cada login, también con JIT apagado |
| Cookie Strict sesión | No reutilizar para state |
| Groups Entra overflow | App roles, no Graph groups en MVP |
| JWT IdP como sesión GM | Prohibido en este plan |
| Silent SSO loop | `prompt_none` + no retry si `login_required`; `force_login` |
| Mix-up N IdPs | `state.provider_id` + `iss` exacto |
| HRD dominio solapado | PUT 422 |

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
- oauth2-proxy, Keycloak Gatekeeper, Traefik forward-auth o validar Bearer Keycloak en `/api` / `/v1`.  
- Password grant / ROPC.  
- Social login (Google personal) como primer IdP de referencia.

---

## 17. Referencias

- Código: `internal/auth/{jwt,middleware,password}.go`, `handlers/auth.go`, `routes_auth.go`, `migrations/00071` (`auth_method`)  
- UI: `gratia-frontend/src/pages/admin/login.astro`, `src/pages/app/login.astro`  
- [`docs/RBAC.md`](RBAC.md) · [`PLAN_RBAC_AND_KEYCLOAK.md`](PLAN_RBAC_AND_KEYCLOAK.md) §10  
- `coreos/go-oidc/v3` + `golang.org/x/oauth2`  
- [Microsoft identity platform — OIDC](https://learn.microsoft.com/en-us/entra/identity-platform/v2-protocols-oidc)  
- Keycloak OIDC well-known: `{issuer}/.well-known/openid-configuration`
