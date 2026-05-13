## 1. Foundation — Shared UI Components

- [ ] 1.1 Create `v2/gratia-frontend/src/components/ui/Modal.astro` with `<dialog>`, title/body/footer slots, size prop, Escape/overlay close
- [ ] 1.2 Create `v2/gratia-frontend/src/components/ui/ConfirmDialog.astro`, mount in `BaseLayout.astro`, expose `window.sofiaConfirm`
- [ ] 1.3 Create `v2/gratia-frontend/src/components/ui/Toast.astro`, mount in `BaseLayout.astro`, expose `window.sofiaToast`
- [ ] 1.4 Create `v2/gratia-frontend/src/components/ui/StatusBadge.astro` with status prop, pulse prop, theme tokens
- [ ] 1.5 Create `v2/gratia-frontend/src/components/ui/LoadingSpinner.astro` with inline and overlay modes
- [ ] 1.6 Create `v2/gratia-frontend/src/components/ui/DataTable.astro` with columns/rows props, hover, stripe, empty state, client-side sort
- [ ] 1.7 Extend `v2/gratia-frontend/src/lib/gratia-theme.css` with `.data-table`, `.modal-backdrop`, `.toast-stack`, `.slide-in-panel` utilities
- [ ] 1.8 Verify `npm run build` in `v2/gratia-frontend` produces valid output

## 2. Refactor Existing Pages to Use Shared Components

- [ ] 2.1 Refactor `/agents.astro`: replace inline `div` modals with `Modal.astro`, replace `confirm()` with `window.sofiaConfirm`, use `DataTable.astro`
- [ ] 2.2 Refactor `/users.astro`: replace inline modals with `Modal.astro`, replace `confirm()` with `window.sofiaConfirm`, use `DataTable.astro`
- [ ] 2.3 Refactor `/llms.astro`: replace inline modals with `Modal.astro`, replace `confirm()` with `window.sofiaConfirm`, use `DataTable.astro` for LLM and provider tables
- [ ] 2.4 Refactor `/chat.astro`: add SSE streaming support (`fetch` + `ReadableStream` reader), add auto-resize textarea, add message timestamps, add "Clear chat" button
- [ ] 2.5 Add `window.sofiaToast` calls to all existing pages on CRUD success/error

## 3. Build Missing Core Pages

- [ ] 3.1 Create `/knowledge.astro`: grid cards with status badges, toolbar with search/filter, upload modal with dropzone, detail modal with tabs (Info, Text, Chunks, Settings)
- [ ] 3.2 Implement knowledge upload polling: poll `GET /api/v1/knowledge/{id}` every 2s after upload until status is `ready` or `error`
- [ ] 3.3 Create `/datasources.astro`: `DataTable` with Name/Type/Config/Status/Last Probe/Actions, create modal with dynamic fields per type, inline probe button
- [ ] 3.4 Create `/settings.astro` with 6 tabs: General, LLM Defaults, Knowledge, Security, Branding, System; each tab loads/saves via `PATCH /api/v1/app-settings`
- [ ] 3.5 Create `/metrics.astro`: fetch and parse `/metrics` Prometheus text, render 4 stat cards (Uptime, Memory, Goroutines, Health), add raw output text area, auto-refresh every 10s

## 4. Enhance Dashboard and DLQ

- [ ] 4.1 Enhance `/index.astro` (dashboard): expand to 8 KPI cards, add click navigation, add System Health Strip with 4 services, add "Recent Activity" table (last 10 events), add Quick Actions bar
- [ ] 4.2 Implement dashboard health polling: check `/health` and `/api/v1/ready` every 10s, update colored dots
- [ ] 4.3 Enhance `/admin/dlq.astro`: add advanced filters (kind, date range, status), add detail slide-in panel with JSON formatter, add bulk actions (checkboxes + retry/delete selected)
- [ ] 4.4 Verify sidebar DLQ badge polling (already in BaseLayout) works with enhanced DLQ page

## 5. Polish, Responsive, and QA

- [ ] 5.1 Test dark/light theme toggle on all pages; ensure no hardcoded colors remain in page-specific styles
- [ ] 5.2 Test mobile responsive: sidebar collapse <768px, tables scroll horizontally, modals go full-screen
- [ ] 5.3 Add empty states and loading skeletons to all pages (dashboard, knowledge, datasources, settings, metrics)
- [ ] 5.4 Add keyboard shortcuts: Escape closes modals, Enter submits forms, Ctrl+K focuses global search (if search exists)
- [ ] 5.5 Run `cd v2/gratia-frontend && npm run build` and confirm no errors; verify `web/dist/` has all pages
- [ ] 5.6 Run `cd v2 && make build` and confirm Go binary compiles with embedded UI
- [ ] 5.7 Smoke test: start stack with `cd v2 && make dev`, verify each page loads and basic flows work
