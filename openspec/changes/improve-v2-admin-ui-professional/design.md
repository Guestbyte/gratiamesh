## Context

GratiaMesh v2 is a Go monolith (Chi + eino + Bifrost + PostgreSQL 17) with an Astro static frontend embedded in the binary via `embed.FS`. The frontend lives in `v2/gratia-frontend/` and builds into `v2/gratia-backend/web/dist/`. Currently v2 has 11 Astro pages, a `BaseLayout.astro` with sidebar, and a comprehensive `UI_PLAN.md` (14 pages + 7 shared components), but the implementation is partial:

- **Complete**: `/` (dashboard basics), `/agents` (CRUD + modals), `/users` (CRUD), `/llms` (tabs + playground), `/chat` (sessions + messages), `/login`, `/admin/dlq`
- **Stubs/minimal**: `/settings` (2 cards only), `/knowledge` (not found or minimal), `/datasources` (not found or minimal), `/metrics` (not found or minimal)
- **Missing components**: No shared `DataTable`, `Modal`, `Toast`, `ConfirmDialog`, `StatusBadge`, `LoadingSpinner`

The existing pages use inline `div` modals with `style="display:none"`, inline `confirm()` calls, and repetitive table markup. The `UI_PLAN.md` already specifies the target design (corporate Ant Design style: squared, dense, flat) but it has not been implemented.

## Goals / Non-Goals

**Goals:**
- Extract 6 shared UI components from `UI_PLAN.md` into actual Astro files.
- Refactor the 4 most complex existing pages (`/agents`, `/users`, `/llms`, `/chat`) to use shared components and eliminate inline modal/confirm patterns.
- Build the 4 stub pages (`/knowledge`, `/datasources`, `/settings`, `/metrics`) to match `UI_PLAN.md` specs.
- Enhance `/` (dashboard) with recent activity, health strip, and quick actions.
- Enhance `/admin/dlq` with detail panel and filters.
- Ensure all pages respect the existing dark/light theme toggle and responsive breakpoints.

**Non-Goals:**
- No new backend endpoints or Go code changes.
- No new npm dependencies (vanilla JS only, zero hydration islands).
- No WebSocket or real-time push (polling is acceptable per `UI_PLAN.md`).
- No changes to the v1 codebase (root `frontend/`, `backend/`).

## Decisions

### 1. Component Architecture: Astro + Vanilla JS
- **Decision**: Components are `.astro` files that render static HTML + CSS. Interactive behavior is added via `<script is:inline>` on each page, not via React/Vue islands.
- **Rationale**: Matches the existing v2 pattern (`BaseLayout.astro` uses inline scripts). Keeps bundle size near zero (no JS framework). Astro static build means no hydration overhead.
- **Alternative considered**: React islands — rejected because it would require adding `@astrojs/react` and a React runtime, contradicting the v2 philosophy of a minimal embedded UI.

### 2. Modal Pattern: `<dialog>` Element
- **Decision**: The `Modal.astro` component renders a native `<dialog>` element with `::backdrop` styling, not a custom `div` overlay.
- **Rationale**: `<dialog>` provides built-in accessibility (focus trap, Escape to close, aria roles) and requires less JS than a custom overlay. The existing inline modals use `div` overlays; migrating to `<dialog>` improves a11y.
- **Alternative considered**: Keep custom `div` overlays — rejected because `<dialog>` is now supported in all target browsers and reduces code.

### 3. Confirm Dialog: Global `window.sofiaConfirm`
- **Decision**: `ConfirmDialog.astro` is mounted once in `BaseLayout.astro` and exposed as `window.sofiaConfirm({ message, danger }) -> Promise<boolean>`.
- **Rationale**: Replaces all `window.confirm()` calls (which block the main thread and look native) with a styled async promise-based modal. This is explicitly required by the `.cursor/rules/ui-confirm-modals.mdc` rule.
- **Alternative considered**: Inline confirm on each page — rejected because it duplicates markup and violates the project rule.

### 4. Toast Stack: Fixed Top-Right
- **Decision**: `Toast.astro` is mounted once in `BaseLayout.astro` and exposed as `window.sofiaToast({ message, type, duration })`. Toasts stack top-right with auto-dismiss.
- **Rationale**: Centralizes user feedback (success/error) without `alert()`. The `UI_PLAN.md` specifies max 5 toasts and progress bar.

### 5. DataTable: Astro Wrapper + JS Sort
- **Decision**: `DataTable.astro` accepts `columns[]` and `rows[]` props and renders a semantic `<table>`. Sorting is done in JS on click (client-side) for small datasets; server-side pagination is not needed for POC scale.
- **Rationale**: Most v2 tables show <100 items. Client-side sort keeps the component simple and server-agnostic.

### 6. Theme CSS Extension
- **Decision**: Extend `v2/gratia-frontend/src/lib/gratia-theme.css` with component-specific utility classes (`.data-table`, `.modal-backdrop`, `.toast-stack`) rather than using Tailwind arbitrary values.
- **Rationale**: The existing theme file already defines the full design token system. Adding a few structural classes there keeps styling centralized and theme-aware.

### 7. Chat SSE: EventSource for Streaming
- **Decision**: The chat page uses `EventSource` to consume SSE from `/raw/v1/chat/completions?stream=true` when the user selects "streaming" mode, falling back to standard `fetch` for non-streaming.
- **Rationale**: The backend already supports SSE via Chi `http.Flusher`. `EventSource` is the standard browser API for SSE. The current chat page uses `POST /agents/{id}/run` which does not stream; adding SSE improves UX significantly.

## Risks / Trade-offs

- **[Risk] Backend endpoint gaps**: `/api/v1/llm` handlers are missing in v2 (per `STATUS.md`). The `/llms` page currently calls them but they may 404. → **Mitigation**: The UI will handle 404 gracefully (empty state + message). The backend gap is documented as T6-completo and is out of scope for this UI change.
- **[Risk] Knowledge/Datasources pages call endpoints that return stubs**: Knowledge upload works but search/retrieval is stubbed. → **Mitigation**: UI shows status badges (`pending`, `extracting`, `ready`, `error`) based on actual API responses. No fake data.
- **[Risk] Build integration**: `npm run build` in `gratia-frontend` must output to `gratia-backend/web/dist/`. → **Mitigation**: Verify build path in `astro.config.mjs`; the existing config already outputs to `../gratia-backend/web/dist`.
- **[Risk] Large refactor touches many files** → **Mitigation**: Changes are additive (new components + page enhancements). Existing pages continue to work during migration because `BaseLayout` props are backward-compatible.

## Migration Plan

1. Create shared components (`components/ui/`).
2. Update `BaseLayout.astro` to mount `ConfirmDialog` and `Toast` once.
3. Refactor `/agents` as the pilot page to use new components.
4. Refactor `/users`, `/llms`, `/chat` in parallel.
5. Build `/knowledge`, `/datasources`, `/settings`, `/metrics` from stubs.
6. Enhance `/` (dashboard) and `/admin/dlq`.
7. Run `cd v2/gratia-frontend && npm run build` and verify output in `gratia-backend/web/dist/`.
8. Run `cd v2 && make build` to verify Go binary compiles with embedded UI.
9. Rollback: revert commit; no DB or backend changes.

## Open Questions

- Should `/chat` use `EventSource` for SSE or the existing `fetch` + `ReadableStream` pattern? `EventSource` is simpler for SSE but does not support POST headers natively; we may need a workaround (stream via `fetch` with reader). → **Decision deferred**: Use `fetch` + `ReadableStream` reader (already working in `/llms` playground) for consistency.
- Should the dashboard auto-refresh KPIs every 30s? `UI_PLAN.md` says yes. → **Accepted**: `setInterval(loadStats, 30000)`.
