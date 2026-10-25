# RBAC runbook (control plane)

Local roles, permissions, and user groups. OIDC/Keycloak is **P3** (see [`PLAN_RBAC_AND_KEYCLOAK.md`](PLAN_RBAC_AND_KEYCLOAK.md)).

## Concepts

| Term | Meaning |
|------|---------|
| **Permission** | Atomic capability (`agents.create`, `ui.admin_access`, …) |
| **Role** | Named set of permissions (`admin`, `developer`, custom) |
| **User roles** | Direct assignment on **Manage → Users** |
| **Group** | Team container: members + inherited roles (**Manage → Groups**) |
| **Effective perms** | Union of direct roles ∪ group roles |

Authz never trusts JWT `role` alone. `/auth/me` returns `permissions`, `roles` (effective names), `groups`, and a **derived** `role` (`admin` iff `ui.admin_access`) for login redirect compat. Column `users.role` is sync-only (P2).

## CISO read-only in ~2 minutes

1. Open **Manage → Groups** → **New group** → name `auditors`.
2. Check role **`analyst`** (or `readonly`).
3. Select member users → **Save**.
4. Confirm: user opens `/admin/operate/metrics`, cannot create agents (`POST /api/v1/agents` → 403).

Alternative without groups: **Users** → edit user → assign role `analyst`.

## Eval operators vs FinOps / eval viewers

Groups **do not** carry permission codes. They inherit **roles**. The admin path is: **RBAC → custom role (permission matrix) → Groups → attach that role → members**.

| Team | Custom role (example name) | Permissions | What they see in `/admin` |
|------|----------------------------|-------------|------------------------|
| **A — Eval operators** | `eval-operators` | `ui.admin_access`, `eval.read`, `eval.manage` | Operate → Eval datasets / suites / runs. Create, import, run, schedule, cancel, prompt-improve. |
| **B — Eval + FinOps viewers** | `eval-viewers` (or `finops`) | `ui.admin_access`, `eval.read`, `metrics.view` | Eval **results** (runs, PDF) + Operate → **Metrics**. No create/run/delete (those buttons hide without `eval.manage`). |

Seed shortcuts (no custom role):

- `developer` already includes `eval.read` + `eval.manage` **and** Build write — too wide for “only evals”.
- `analyst` / `readonly` already include `eval.read` + `metrics.view` — close to team B, but they also get jobs/agents **read**. Use a custom role if you need a tighter FinOps-only surface.

SSO: map the IdP group/app role → this **GM group** (`oidc_group_maps`, `map_kind=user_group`) or directly to the custom **role** (`map_kind=role`). See [`PLAN_OIDC_SSO.md`](PLAN_OIDC_SSO.md) §8 and §11.3.

The Groups form shows **Effective permissions** (union of the checked roles) so you can confirm `eval.manage` vs `metrics.view` before saving.

## Who can edit what

| Action | Permission |
|--------|------------|
| View Users / Groups | `users.read` (Groups also: `rbac.assign` / `rbac.manage`) |
| Create/edit users, group members | `users.manage` **or** (groups) `rbac.manage` |
| Assign system roles to users | `rbac.assign` |
| Custom roles / permission matrix | `rbac.manage` |
| Enter `/admin` shell | `ui.admin_access` |

## UI behaviour

- Nav hides entries the user cannot access.
- Deep-link without `*.read` shows an empty state with the missing permission.
- Locked form controls use tooltip `Requires \`code\``.
- Platform assistant lists only actions the caller may invoke (`platform.actions` filtered).

## API (summary)

- `GET/POST /api/v1/rbac/groups`
- `GET/PATCH/DELETE /api/v1/rbac/groups/{id}`
- `GET/PUT /api/v1/rbac/groups/{id}/members`
- `PUT /api/v1/rbac/groups/{id}/roles`
- Roles/permissions: `/api/v1/rbac/roles`, `/api/v1/rbac/permissions`
- User roles: `PUT /api/v1/users/{id}/roles`
