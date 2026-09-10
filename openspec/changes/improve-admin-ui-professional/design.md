## Context

GratiaMesh's admin UI is currently rendered as a collection of standalone Astro pages (`/admin/users`, `/admin/database`, `/admin/audit`, …) that reuse `BaseLayout` and `PageShell` but have no dedicated admin navigation shell. Each page reinvents its own table markup, panel wrappers, and action buttons with inline Tailwind classes. The result is a functional but visually uneven experience that lacks the density, hierarchy, and polish expected of an enterprise operations console.

The existing design system (`gratia-theme.css`) already provides color tokens, spacing scale, elevation shadows, and form/button components. This refactor leverages those tokens and adds admin-specific structural components without breaking the current theme contract.

## Goals / Non-Goals

**Goals:**
- Deliver a cohesive admin experience with a persistent sidebar, content area, and breadcrumb bar.
- Provide an admin dashboard landing page (`/admin`) with at-a-glance system stats and quick actions.
- Reduce inline markup duplication by introducing reusable admin components (`AdminCard`, `AdminDataTable`, `StatCard`, etc.).
- Improve visual hierarchy on every admin page: clearer section titles, consistent panel padding, empty states, and loading skeletons.
- Ensure full dark/light theme parity using existing CSS custom properties.

**Non-Goals:**
- No changes to backend APIs, auth rules, or database schemas.
- No new JavaScript frameworks; continue with vanilla JS inside Astro pages and existing `is:inline` scripts.
- No redesign of non-admin pages (`/chat`, `/agents`, `/llms`, etc.) outside of the shared `BaseLayout` nav (which only gets minor admin-link updates).
- No WebSocket or real-time updates; the dashboard loads data on mount via existing REST endpoints.

## Decisions

### 1. Admin Shell as a Layout Component
- **Decision**: Create a new `AdminLayout.astro` that wraps `BaseLayout` and renders the sidebar + content area.
- **Rationale**: Keeps the admin chrome in one place. Individual pages only render content inside `<AdminLayout>`, avoiding duplication of sidebar markup. Astro slots make this trivial.
- **Alternative considered**: Inline sidebar on every page — rejected because it would duplicate ~60 lines of nav markup per page and drift out of sync.

### 2. Sidebar Navigation Data-Driven
- **Decision**: The sidebar link list is defined as a const array inside `AdminLayout.astro` (not fetched from the server).
- **Rationale**: Admin sections are static. A hardcoded array is simpler, zero latency, and avoids an unnecessary API call.
- **Alternative considered**: `GET /api/v1/admin/navigation` — rejected because the nav structure changes only with code deployments, not runtime config.

### 3. Vanilla JS Over Islands
- **Decision**: Continue using `<script is:inline>` for page logic; do not introduce React/Vue/Svelte islands for admin tables.
- **Rationale**: The existing admin pages already use vanilla JS successfully. Adding islands increases bundle size and hydration complexity for no functional gain. The refactor is visual, not architectural.

### 4. Component Granularity
- **Decision**: Build medium-grained Astro components (`AdminSection`, `AdminDataTable`) rather than atom-level primitives.
- **Rationale**: Admin pages are mostly tables + forms inside panels. Medium components reduce copy-paste without over-fragmenting the markup. Fine-grained atoms (individual table cells) are still styled via Tailwind + theme tokens.

### 5. Dashboard Data Sources
- **Decision**: The dashboard calls existing public endpoints (`/api/v1/dashboard/stats`, `/api/v1/audit-events?limit=5`, `/api/v1/health`) on mount.
- **Rationale**: Reuses existing backend surface; no new endpoints required. Stats endpoint already returns aggregated counts.

### 6. CSS Extension Strategy
- **Decision**: Add admin-specific utility classes (e.g., `.admin-sidebar`, `.admin-content`) into `gratia-theme.css` inside a new `/* Admin Shell */` comment block.
- **Rationale**: Centralizes theme-aware styling. Using inline Tailwind for structural layout (sidebar width, collapse breakpoints) would require arbitrary values and repeated breakpoints. CSS is more maintainable for structural chrome.

## Risks / Trade-offs

- **[Risk] Sidebar takes horizontal space on small laptops** → **Mitigation**: Sidebar is collapsible (hamburger on mobile, pin toggle on desktop). Content area has `min-width: 0` and horizontal scroll for tables.
- **[Risk] Refactor touches many files and may introduce visual regressions** → **Mitigation**: Change is scoped to `frontend/src/pages/admin/*` and `frontend/src/pages/settings.astro`. Existing E2E tests (Playwright) validate functional flows; a quick visual smoke test of each admin page is required before merge.
- **[Risk] Theme token drift if `gratia-theme.css` changes later** → **Mitigation**: New admin utilities use the same token variables (`--bg`, `--surface`, `--border`, etc.) as the rest of the app. No hardcoded colors.
- **[Trade-off] Settings moved into admin shell may feel “different” to users used to the old top-nav-only settings** → **Mitigation**: Settings link in the top nav still works; the admin shell simply wraps the page. Users get a breadcrumb (`Admin / Settings / Application`) for orientation.

## Migration Plan

1. Merge new components and layout.
2. Update `BaseLayout` top nav: replace the “System” dropdown with a single “Admin” link pointing to `/admin`.
3. Refactor each admin page to use `AdminLayout` (can be done incrementally; fallback to old layout is not needed because `AdminLayout` is opt-in per page).
4. Build production image (`make docker-build`) and run `make test-e2e` to verify flows.
5. Rollback: revert the commit; no database migration or data loss risk.

## Open Questions

- Should the dashboard auto-refresh stats every 30 s, or is manual refresh sufficient? (Decision deferred to implementation; default to manual + a refresh button to avoid polling noise.)
