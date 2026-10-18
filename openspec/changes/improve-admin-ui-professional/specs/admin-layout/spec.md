## ADDED Requirements

### Requirement: Admin shell renders persistent sidebar and content area
The admin shell SHALL render a collapsible sidebar on the left and a content area on the right. The sidebar SHALL contain links to all admin sections (Users, Database, Audit, Alerts, Scheduled, Storage, Snapshots, Webhooks, Observability) and Settings sub-sections (Application, LLM Defaults, LiteLLM, Vector Stores). The content area SHALL scroll independently. On viewports narrower than 768 px the sidebar SHALL collapse to an overlay triggered by a hamburger button.

#### Scenario: Desktop viewport
- **WHEN** the user visits any `/admin/*` or `/settings` page on a viewport ≥ 768 px
- **THEN** the sidebar is visible and pinned, and the content area occupies the remaining width

#### Scenario: Mobile viewport
- **WHEN** the user visits any `/admin/*` or `/settings` page on a viewport < 768 px
- **THEN** the sidebar is hidden by default and can be toggled via a hamburger button in the top bar

### Requirement: Admin dashboard displays system overview
The admin dashboard page (`/admin`) SHALL display stat cards for: total users, total LLMs, total agents, total datasources, and database size. It SHALL also display the system health status (API liveness) and a short list of the 5 most recent audit events. Each stat card SHALL be clickable and navigate to its respective admin section.

#### Scenario: Admin lands on dashboard
- **WHEN** an authenticated admin navigates to `/admin`
- **THEN** the page loads aggregated stats from `/api/v1/dashboard/stats`, health from `/api/v1/health`, and the latest 5 audit events from `/api/v1/audit-events?limit=5`

#### Scenario: Stat card navigation
- **WHEN** the user clicks the "Users" stat card
- **THEN** the browser navigates to `/admin/users`

### Requirement: Reusable admin UI components
The system SHALL provide the following Astro components in `frontend/src/components/admin/`:
- `AdminCard`: bordered panel with optional title, padding, and hover shadow.
- `AdminSection`: titled section wrapper with a description slot and bottom border separator.
- `StatCard`: small card showing a label, a big numeric value, and an optional trend icon.
- `AdminBreadcrumb`: breadcrumb trail derived from the current URL path segments.
- `AdminDataTable`: table wrapper with themed header row, striped rows, hover highlight, empty-state message, and loading skeleton row.
- `StatusBadge`: colored badge for states (success, warning, error, info) using the theme badge system.

#### Scenario: Using AdminDataTable on Users page
- **WHEN** the admin users page renders the user list
- **THEN** it uses `AdminDataTable` with columns Username, Full name, isAdmin, enabled, and Actions, and displays "No users yet." when the list is empty

### Requirement: Settings page adopts admin shell
The `/settings` page SHALL be rendered inside the admin shell layout. The breadcrumb SHALL read "Admin / Settings" or "Admin / Settings / {panel}" when a panel query parameter is present. The accordion groups (Application, Vector Stores, LLM Provider Defaults, LiteLLM) SHALL keep their existing behavior.

#### Scenario: Settings inside admin shell
- **WHEN** the user clicks "Settings → Application"
- **THEN** the page displays the admin sidebar with "Application" highlighted, and the content area shows the existing settings accordion

### Requirement: Admin pages refactor preserves all existing functionality
Every refactored admin page SHALL preserve its existing API calls, form submissions, modals, filters, pagination, and error handling. The only permitted changes are markup structure (wrappers, components) and CSS class updates.

#### Scenario: Users CRUD after refactor
- **WHEN** the user creates, edits, or deletes a user on the refactored `/admin/users` page
- **THEN** the same fetch requests are issued and the same success/error messages are displayed
