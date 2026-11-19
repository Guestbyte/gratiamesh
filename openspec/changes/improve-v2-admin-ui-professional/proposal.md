## Why

GratiaMesh v2 (Go monolith + embedded Astro) has a functional UI base: `BaseLayout.astro` with sidebar, 11 Astro pages, and a 14-page `UI_PLAN.md`. However the current frontend is uneven: the dashboard (`/`) has basic KPIs, `/agents` has full CRUD with modals, but `/settings` is only two cards, `/knowledge` and `/datasources` are minimal stubs, and reusable components (`DataTable`, `Modal`, `Toast`, `ConfirmDialog`) documented in the UI Plan are missing. Making the v2 UI professional and polished means: completing existing pages, extracting shared components, and applying the "Deep Mesh & Core Glow" palette with corporate consistency (squared, dense, flat).

## What Changes

- **Shared UI components**: Create `DataTable.astro`, `Modal.astro`, `ConfirmDialog.astro`, `Toast.astro`, `StatusBadge.astro`, `LoadingSpinner.astro` in `gratia-frontend/src/components/ui/`.
- **Existing page refactor**: Replace inline modals (`style="display:none"`) on `/agents`, `/users`, `/llms` with the reusable `Modal` component. Replace native `confirm()` with `window.sofiaConfirm`.
- **Complete stub pages**:
  - `/knowledge`: document grid with upload modal, detail modal (tabs: Info, Text, Chunks), and status badges.
  - `/datasources`: table with create modal, test connection (probe), and status indicators.
  - `/settings`: expand to tabs (General, LLM Defaults, Knowledge, Security, Branding, System) with working forms.
  - `/metrics`: parse Prometheus `/metrics` and render cards with uptime, memory, goroutines.
- **Enhanced dashboard**: Add "Recent Activity" with latest events, "System Health Strip" with periodic checks to PostgreSQL/Bifrost/Tika, and quick-action buttons.
- **Improved chat UI**: Add real SSE streaming (today uses `POST /agents/{id}/run` without stream), consistent message bubbles, and auto-resize textarea.
- **Enhanced DLQ admin**: Add slide-in detail panel with stack trace, kind/date filters, and bulk actions.
- **Theme and responsive**: Ensure all pages respect dark/light toggle, sidebar collapse on mobile, and tables with horizontal scroll.
- **Zero backend changes**: Frontend only; endpoints already exist in v2.

## Capabilities

### New Capabilities
- `v2-ui-components`: Reusable Astro components (DataTable, Modal, ConfirmDialog, Toast, StatusBadge, LoadingSpinner).
- `v2-knowledge-ui`: Full knowledge page with grid, upload, detail, reindex.
- `v2-datasources-ui`: Full datasources page with table, probe, create/edit.
- `v2-settings-ui`: Settings with functional tabs (General, LLM Defaults, Knowledge, Security, Branding, System).
- `v2-metrics-ui`: Metrics page parsing Prometheus.
- `v2-dashboard-enhanced`: Dashboard with recent activity, health strip, and quick actions.
- `v2-chat-sse`: Chat with real SSE streaming and UX improvements.
- `v2-dlq-enhanced`: DLQ with detail panel, advanced filters, and bulk actions.

### Modified Capabilities
- *(none at spec level — pure UI refactor/implement)*

## Impact

- **Frontend only**: Files under `gratia-frontend/src/components/ui/`, `gratia-frontend/src/pages/`, and possible extensions to `gratia-theme.css`.
- **No changes to Go backend, SQL, migrations, or API contracts**.
- **Build**: `cd gratia-frontend && npm run build` must produce valid `web/dist/`; the Go binary embeds it automatically.
- **Tests**: No E2E tests in v2 yet; will be added manually.