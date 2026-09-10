## 1. CSS Foundation

- [ ] 1.1 Add admin shell structural utilities to `frontend/src/lib/gratia-theme.css` (`.admin-shell`, `.admin-sidebar`, `.admin-content`, `.admin-sidebar-link`, `.admin-sidebar-section`, collapse breakpoints)
- [ ] 1.2 Verify dark/light theme parity for new admin utilities (no hardcoded colors, all tokens via `var(--*)`)
- [ ] 1.3 Run `cd frontend && npm run build` to confirm CSS compiles without errors

## 2. Admin Layout Component

- [ ] 2.1 Create `frontend/src/layouts/AdminLayout.astro` that wraps `BaseLayout` and renders sidebar + content area with named slots (`sidebar`, default `content`)
- [ ] 2.2 Define static sidebar navigation array (Admin sections + Settings sub-items) with active-state logic based on `Astro.url.pathname`
- [ ] 2.3 Implement mobile hamburger toggle and overlay behavior for viewports < 768 px
- [ ] 2.4 Implement desktop pin/collapse toggle so the sidebar can be narrowed to icon-only mode

## 3. Reusable Admin Components

- [ ] 3.1 Create `frontend/src/components/admin/AdminCard.astro` (title, padded, hoverShadow, class props)
- [ ] 3.2 Create `frontend/src/components/admin/AdminSection.astro` (title slot, description slot, bottom border separator)
- [ ] 3.3 Create `frontend/src/components/admin/StatCard.astro` (label, value, href?, trend? props)
- [ ] 3.4 Create `frontend/src/components/admin/AdminBreadcrumb.astro` (segments prop + auto-derive from URL fallback)
- [ ] 3.5 Create `frontend/src/components/admin/AdminDataTable.astro` (columns, rows, emptyText, loading props; themed header, zebra rows, hover highlight, skeleton, empty state)
- [ ] 3.6 Create `frontend/src/components/admin/StatusBadge.astro` (status, label props; maps to `.badge-*` classes)
- [ ] 3.7 Create `frontend/src/components/admin/EmptyState.astro` (message, icon? props for table and page empty states)

## 4. Admin Dashboard Page

- [ ] 4.1 Create `frontend/src/pages/admin.astro` (was non-existent or redirect) using `AdminLayout`
- [ ] 4.2 Implement stat cards grid (users, LLMs, agents, datasources, subscriptions, DB size) calling `/api/v1/dashboard/stats`
- [ ] 4.3 Implement health status indicator calling `/api/v1/health` with color-coded badge
- [ ] 4.4 Implement "Recent activity" panel calling `/api/v1/audit-events?limit=5` and rendering timestamp/kind/action rows
- [ ] 4.5 Add quick-action buttons (New user, Add LLM, Create agent, Run replication) with navigation
- [ ] 4.6 Handle loading and error states per panel (skeletons + inline alerts)

## 5. Refactor Existing Admin Pages

- [ ] 5.1 Refactor `/admin/users.astro` to use `AdminLayout` + `AdminCard` + `AdminDataTable`; preserve all CRUD modals and fetch logic
- [ ] 5.2 Refactor `/admin/database.astro` to use `AdminLayout` + `AdminCard` + `AdminDataTable`; preserve topology form, connection modal, and test logic
- [ ] 5.3 Refactor `/admin/audit.astro` to use `AdminLayout` + `AdminCard` + `AdminDataTable`; preserve filters, pagination, and retention accordion
- [ ] 5.4 Refactor `/admin/alerts.astro` to use `AdminLayout` + `AdminCard`; preserve email delivery form, rules table, and rule dialog
- [ ] 5.5 Refactor `/admin/scheduled.astro` to use `AdminLayout` + `AdminCard` + `AdminDataTable`
- [ ] 5.6 Refactor `/admin/storage.astro` to use `AdminLayout` + `AdminCard` + `AdminDataTable`
- [ ] 5.7 Refactor `/admin/snapshots.astro` to use `AdminLayout` + `AdminCard` + `AdminDataTable`
- [ ] 5.8 Refactor `/admin/webhooks.astro` to use `AdminLayout` + `AdminCard` + `AdminDataTable`
- [ ] 5.9 Refactor `/admin/observability.astro` to use `AdminLayout` + `AdminCard`; preserve Langfuse/LangSmith forms and test buttons

## 6. Settings Integration

- [ ] 6.1 Refactor `/settings.astro` to use `AdminLayout`; preserve all accordion groups and inline scripts
- [ ] 6.2 Ensure Settings sidebar sub-items (Application, Vector Stores, LLM Provider Defaults, LiteLLM) highlight correctly based on `?panel=` query
- [ ] 6.3 Update breadcrumb on Settings to show "Admin > Settings > {panel}" when a panel is open

## 7. Navigation Updates

- [ ] 7.1 Update `frontend/src/components/layout/AppTopNav.astro`: replace the "System" dropdown with a single "Admin" link pointing to `/admin`
- [ ] 7.2 Ensure the "Settings" dropdown remains in the top nav but also appears in the admin sidebar for context
- [ ] 7.3 Verify that non-admin pages (`/chat`, `/agents`, `/llms`, etc.) are unaffected by nav changes

## 8. QA & Polish

- [ ] 8.1 Run `make test-e2e` (requires `make dev-e2e`) and verify all admin functional flows pass
- [ ] 8.2 Visual smoke test: check each admin page in both dark and light theme for layout breaks, overflow, or color regressions
- [ ] 8.3 Run `cd frontend && npm run build` and confirm no Astro compilation errors
- [ ] 8.4 Run `make test-front` (Vitest) to confirm no unit test regressions
- [ ] 8.5 Verify admin dashboard responsive behavior on 375 px, 768 px, and 1440 px viewports
- [ ] 8.6 Check that `make docker-build` succeeds and the production image serves admin pages correctly
