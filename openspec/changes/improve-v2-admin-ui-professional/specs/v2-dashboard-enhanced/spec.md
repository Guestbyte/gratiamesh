## ADDED Requirements

### Requirement: Dashboard displays enhanced KPIs and health strip
The `/` (dashboard) page SHALL display 8 stat cards in a responsive grid: Users, Agents, LLMs, Knowledge items, Datasources, Chat Sessions, Messages, Failed Jobs. Each card SHALL show the current count from `GET /api/v1/dashboard/stats` and SHALL be clickable to navigate to its respective page. Below the KPIs, a "System Health Strip" SHALL show 4 status indicators (PostgreSQL, Bifrost, Tika, App) with colored dots (green=ok, red=down, blue=pulsing=checking). Health SHALL auto-check every 10s via `/health` and `/api/v1/ready`.

#### Scenario: Dashboard loads with all KPIs
- **WHEN** an authenticated user visits `/`
- **THEN** the page loads stats and health in parallel, renders all cards, and starts the 10s health polling

#### Scenario: Click KPI card
- **WHEN** the user clicks the "Agents" card
- **THEN** the browser navigates to `/agents`

### Requirement: Dashboard shows recent activity
Below the health strip, the dashboard SHALL display a "Recent Activity" table with the last 10 events. Events SHALL be loaded from `GET /api/v1/admin/dlq?limit=10` or a new audit endpoint if available. Each row SHALL show: Timestamp, User/Kind, Action, Entity, Status badge.

#### Scenario: Recent activity loads
- **WHEN** the dashboard renders
- **THEN** a table appears with the last 10 events, each with a `StatusBadge`

### Requirement: Dashboard has quick-action buttons
A "Quick Actions" bar SHALL provide buttons for: "New Agent" (→ `/agents`), "Upload Document" (→ `/knowledge`), "New User" (→ `/users`), "Run Replication" (calls existing endpoint if available or shows toast).

#### Scenario: Quick action navigation
- **WHEN** the user clicks "New Agent"
- **THEN** the browser navigates to `/agents`
