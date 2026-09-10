## Why

The current admin interface feels fragmented and utilitarian: each admin page reinvents its own layout with inline Tailwind classes, lacks a cohesive visual hierarchy, and provides no administrative overview dashboard. Improving the admin UI to be more professional and visually polished raises user trust and operational clarity, especially as GratiaMesh positions itself as an enterprise-grade AI-mesh platform.

## What Changes

- **Unified admin layout**: Replace the generic top-nav-only layout with a persistent admin shell that combines a collapsible sidebar navigation (admin sections + settings) and a dedicated content area. This matches the mental model of professional admin consoles (e.g., AWS Console, Vercel Dashboard).
- **Admin dashboard (`/admin`)**: Introduce an overview landing page with stat cards (users count, LLMs, agents, DB size, system health), quick-action buttons, and recent audit events. Currently `/admin` redirects or is empty.
- **Reusable admin UI component library**: Create high-level Astro components—`AdminCard`, `AdminSection`, `StatCard`, `AdminBreadcrumb`, `AdminDataTable`, `StatusBadge`—to eliminate repetitive inline markup across all admin pages.
- **DataTable upgrade**: Replace raw HTML tables with a styled, responsive table component that includes column alignment helpers, empty-state placeholder, loading skeleton, and row hover consistent with the corporate theme.
- **Visual polish across all admin pages**: Consistent panel borders, improved spacing via the 8px spacing scale, subtle shadows for elevation, empty-state illustrations/messages, and improved modal styling (larger touch targets, clearer titles).
- **Settings unification**: Move the existing `/settings` page into the same admin shell so that Application, LLM Defaults, LiteLLM, and Vector Stores feel like part of one admin experience rather than a separate page.
- **Dark/light theme parity**: Ensure all new admin components respect the existing `data-theme` toggle and the `gratia-theme.css` token system.
- **Zero backend/API changes**: This is a pure frontend refactor; all existing fetch logic and API contracts remain untouched.

## Capabilities

### New Capabilities
- `admin-layout`: Admin shell with sidebar navigation, content area, and responsive collapse behavior.
- `admin-dashboard`: Overview page with stat cards, quick actions, and mini audit feed.
- `admin-ui-components`: Reusable Astro components for admin panels (cards, tables, badges, breadcrumbs, empty states).
- `admin-pages-refactor`: Refactor existing `/admin/*` and `/settings` pages to use the new layout and components without changing API contracts.

### Modified Capabilities
- *(none — this is a pure UI refactor; no spec-level behavior changes)*

## Impact

- **Frontend only**: New/modified `.astro` files under `frontend/src/pages/admin/`, `frontend/src/pages/settings.astro`, and new components under `frontend/src/components/admin/`.
- **CSS**: Extends `frontend/src/lib/gratia-theme.css` with admin-specific utilities (no breaking changes to existing tokens).
- **No API, database, or dependency changes**.
- **A11y**: Improved keyboard navigation via sidebar links and focus-visible states in new components.
