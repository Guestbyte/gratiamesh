# Plan: Login federado (OIDC) — Keycloak / Entra ID / IdP genérico

> **Estado:** propuesta P3 (no implementado) · **Fecha:** 2026-10-19  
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

**Riesgo de producto principal:** JIT vs allowlist (quién puede entrar la primera vez). Ver grill §12.

---

## 4. Principios de diseño (propuestos)

1. **OIDC Authorization Code + PKCE** (público o confidencial). Sin implicit, sin ROPC (Resource Owner Password) para humanos.  
2. **IdP autentica; GM autoriza.** Claims de grupos **sincronizan** membership; no saltan `RequirePerm`.  
3. **Identidad estable = `(issuer, sub)`**, no el email. El email puede cambiar; el `sub` no.  
4. **Login local no se apaga por defecto.** Seed `root` + `GRATIA_EMERGENCY_LOCAL_LOGIN=1` (o equivalente) si el IdP cae.  
5. **Un protocolo, N proveedores.** Adaptadores de *claim mapping* (Keycloak `groups`, Entra `groups` UUIDs / `roles`).  
6. **Secretos cifrados** en PG (`client_secret_enc`); nunca en `app_settings` JSON plano.  
7. **Un IdP habilitado para humanos en MVP**; schema listo para varios (`oidc_providers`).  
8. **API keys y MCP tools no usan OIDC de usuario.** Siguen `sl_*` / JWT de sesión ya emitido.

---

## 5. Modelo de datos

Migración correlativa (hoy último eval `00103` → **`00104_oidc_sso.sql`**). No reutilizar el nombre fantasma `00031_rbac_oidc`.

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
     • sync groups/roles si group_sync_mode ≠ off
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

## 7. Provisioning (alta de usuarios)

Tres modos, configurables por provider:

| Modo | `jit_enabled` | Quién entra |
|------|---------------|-------------|
| **Invite-only** | false | Solo emails ya en `users` (admin creó la cuenta). Primer SSO **vincula** `sub`. |
| **JIT + dominio** | true + `allowed_email_domains` | Crea `users` con rol `default_role` (típicamente `operator`) si el email es `@empresa.es` |
| **JIT abierto** | true + domains vacíos | **No recomendado** en internet; solo lab |

Alta JIT:

- `email` normalizado lower-case (como login local).  
- `name` de claim o parte local del email.  
- `auth_method='oidc'`, `password_hash=NULL`, `enabled=true`.  
- Assign `default_role` vía `user_roles`.  
- Audit `auth.oidc.provision`.

**Disable:** `users.enabled=false` sigue bloqueando JWT (middleware actual). Un admin GM puede desactivar aunque el IdP siga vivo.

**Deprovision:** P3 no consulta SCIM. Opción futura: job que marca disabled si el IdP userinfo falla (`invalid_grant`) N veces — **fuera de MVP**.

---

## 8. Mapeo de grupos y roles

```text
IdP token/userinfo  groups_claim
        │
        ▼
  filtrar group_prefix
        │
        ▼
  oidc_group_maps (idp_value → user_group | role)
        │
        ├─ map_kind=user_group → REPLACE membership de grupos *gestionados por este provider*
        └─ map_kind=role       → REPLACE user_roles *marcados federated* (no tocar roles assigned-in-GM)
```

**Regla crítica:** no borrar roles asignados a mano en Manage → Users salvo flag `oidc_managed` en `user_roles` (columna nueva `source TEXT DEFAULT 'local'` CHECK `local|oidc`).

**Keycloak:** claim `groups` o `realm_access.roles`.  
**Entra:** por defecto **object IDs** de grupos; o **App roles** (`roles` en el access token) más estables para mapear a roles GM (`developer`, `analyst`). Recomendación Entra: **App roles** → `roles` GM; grupos Entra → `user_groups` GM si el cliente insiste.

`group_sync_mode=off` (default): el admin asigna RBAC solo en GM (más simple, piloto más seguro).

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
| JIT | off / on + domains | igual |
| Default role | `operator` | `operator` |
| Group sync | off | `roles` (app roles) |
| Enabled | toggle | toggle |

Test button: `GET` discovery + JWKS (no login).

### 9.2 Env / Helm (override opcional)

No duplicar toda la config en env. Solo:

| Variable | Uso |
|----------|-----|
| `GRATIA_OIDC_ENABLED` | Force-disable (incidente) |
| `GRATIA_EMERGENCY_LOCAL_LOGIN` | Fuerza mostrar + aceptar password aunque `sso_only` |
| Redirect público | derivado de public URL de instancia (Caddy / `GRATIA_PUBLIC_URL`) |

Helm values `oidc:` para k3s-dev (IdP de lab).

### 9.3 Checklist IdP (ops)

**Keycloak**

1. Client confidential, Standard flow ON, Direct access grants OFF.  
2. Valid redirect URIs exactas.  
3. Mapper Group Membership → claim `groups`.  
4. Email as username o claim `email` verificado.

**Entra ID**

1. App registration (Web) + secret.  
2. Redirect URI.  
3. Token configuration: optional claim `email`; **App roles** en App manifest.  
4. Enterprise app: assign users/groups to app roles.  
5. *No* pedir `GroupMember.Read.All` en MVP (consent admin + tokens enormes).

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

## 12. Decisiones de grill (abiertas)

Recomendación entre paréntesis. Cerrar **en orden**; cada una condiciona schema/UI.

| # | Pregunta | Opciones | Recomendación |
|---|----------|----------|----------------|
| **1** | ¿Alta de usuarios SSO? | Invite-only · JIT+dominio · JIT abierto | **Invite-only en primer corte**; JIT+dominio como flag (educación/empresa) |
| **2** | ¿Apagar login password? | Siempre híbrido · `sso_only` opt-in · SSO-only sin emergency | **Híbrido default**; `sso_only` setting + emergency env |
| **3** | ¿Protocolo? | Solo OIDC · OIDC+SAML nativo | **Solo OIDC**; SAML vía Keycloak |
| **4** | ¿N IdPs? | 1 enabled · N simultáneos | Schema N; **UI 1 enabled** en MVP |
| **5** | ¿Sync grupos? | Off · groups → user_groups · app roles → roles | **Off en MVP**; mapas en P3.1 |
| **6** | ¿Link email existente? | Manual admin · auto si email_verified · siempre | **Auto si email_verified + mismo dominio allowlist**; si no, admin |
| **7** | ¿CLI? | Solo password · `--oidc` browser | Password ahora; `--oidc` justo después del browser |
| **8** | ¿Primer IdP de referencia en docs/dev? | Keycloak (compose) · Entra | **Keycloak en k3s-dev/bare**; guía Entra en el mismo doc |

---

## 13. Fases de implementación

| Fase | Scope | Complejidad / ~LOC / riesgo / verificación |
|------|--------|--------------------------------------------|
| **P3a** | Schema `oidc_*` + `password_hash` nullable + `auth_method` CHECK | `M` / ~200 SQL / medio / goose |
| **P3b** | `internal/oidc` discovery, PKCE, callback, mint JWT, audit outcomes | `L` / ~700 Go / alto / unit mock OIDC |
| **P3c** | Login UI botones + errors; settings CRUD provider | `M` / ~400 FE / medio / E2E Dex/Keycloak |
| **P3d** | JIT+domains + link email_verified | `M` / ~200 / alto (altas no deseadas) / tests dominio |
| **P3e** | `oidc_group_maps` + `user_roles.source` | `L` / ~400 / alto / tests replace vs local grants |
| **P3f** | CLI `--oidc`, RP logout, emergency `sso_only` | `M` / ~250 / medio / CLI smoke |

**Primera PR útil:** P3a+P3b+P3c con **invite-only** y **1 provider**, sin group sync.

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
