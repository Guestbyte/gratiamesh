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
4. Confirm: user opens `/v2/operate/metrics`, cannot create agents (`POST /api/v1/agents` → 403).

Alternative without groups: **Users** → edit user → assign role `analyst`.

## Who can edit what

| Action | Permission |
|--------|------------|
| View Users / Groups | `users.read` (Groups also: `rbac.assign` / `rbac.manage`) |
| Create/edit users, group members | `users.manage` **or** (groups) `rbac.manage` |
| Assign system roles to users | `rbac.assign` |
| Custom roles / permission matrix | `rbac.manage` |
| Enter `/v2` shell | `ui.admin_access` |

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
