## ADDED Requirements

### Requirement: Dashboard page provides at-a-glance system metrics
The admin dashboard (`/admin`) SHALL display a grid of stat cards showing: total users, total LLMs, total agents, total datasources, total subscriptions, and the primary database size. It SHALL also display the current API health status with a color-coded indicator (green for healthy, red for unhealthy). Below the stats grid, a "Recent activity" panel SHALL list the 5 most recent audit events with timestamp, kind, and action.

#### Scenario: Dashboard loads successfully
- **WHEN** an authenticated admin opens `/admin`
- **THEN** the dashboard calls `/api/v1/dashboard/stats`, `/api/v1/health`, and `/api/v1/audit-events?limit=5`, and renders the data within 2 seconds

#### Scenario: Dashboard API failure
- **WHEN** any of the dashboard endpoint calls fail
- **THEN** the dashboard shows an inline error alert in the affected panel instead of a blank area

### Requirement: Quick-action buttons on dashboard
The dashboard SHALL include quick-action buttons for the most common admin tasks: "New user", "Add LLM", "Create agent", and "Run replication". Each button SHALL navigate to the corresponding page or trigger the existing action.

#### Scenario: Quick action navigation
- **WHEN** the user clicks "New user"
- **THEN** the browser navigates to `/admin/users` and opens the new-user modal

### Requirement: Stat cards are theme-aware and responsive
Stat cards SHALL use the theme surface color, border, and text tokens. On narrow viewports they SHALL stack vertically (1 column); on medium viewports they SHALL use 2 columns; on large viewports they SHALL use 3 columns.

#### Scenario: Responsive stat grid
- **WHEN** the dashboard is viewed on a 1440 px wide monitor
- **THEN** the stat cards render in a 3-column grid with even spacing
