## ADDED Requirements

### Requirement: All admin pages adopt AdminLayout
The following pages SHALL be refactored to use `AdminLayout`: `/admin/users`, `/admin/database`, `/admin/audit`, `/admin/alerts`, `/admin/scheduled`, `/admin/storage`, `/admin/snapshots`, `/admin/webhooks`, `/admin/observability`. Each page SHALL pass its page title to `AdminLayout` so the breadcrumb and document title are correct.

#### Scenario: Users page refactor
- **WHEN** the user visits `/admin/users` after the refactor
- **THEN** the page renders inside the admin shell with sidebar item "Users" highlighted and breadcrumb "Admin > Users"

### Requirement: Settings page adopts AdminLayout
`/settings` and `/settings?panel=*` SHALL be wrapped in `AdminLayout`. The sidebar SHALL highlight "Settings" and, when a panel query is present, the corresponding sub-item (e.g., "Application") SHALL be visually highlighted.

#### Scenario: Settings with panel query
- **WHEN** the user visits `/settings?panel=application`
- **THEN** the admin shell sidebar highlights "Settings → Application", the breadcrumb reads "Admin > Settings > Application", and the Application accordion is open

### Requirement: Existing functionality preserved after markup refactor
After refactoring, every admin page SHALL continue to perform identical API requests, handle identical response shapes, show identical modals, and emit identical error messages. No route definitions, API endpoints, or request/response contracts SHALL change.

#### Scenario: Database connection test still works
- **WHEN** the user clicks "Test" on the database connection form
- **THEN** the page still calls `POST /api/v1/database/test-connection` with the same payload and displays the same ok/warn/error hint

### Requirement: Graceful degradation for partially refactored pages
If an admin page has not yet been refactored, it SHALL still be accessible via the admin shell sidebar and render correctly (it may temporarily use the old `BaseLayout` directly until refactored).

#### Scenario: Unrefactored page access
- **WHEN** a sidebar link points to a page still using `BaseLayout` directly
- **THEN** the page loads without errors and the sidebar link still works
