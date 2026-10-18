## ADDED Requirements

### Requirement: Datasources page provides connection management
The `/datasources` page SHALL display a `DataTable` with columns: Name, Type, Config summary, Status, Last Probe, Actions. The page SHALL include a "New Datasource" button that opens a modal with: type selector (PostgreSQL | MySQL), and dynamic fields (host, port, database, username, password, ssl_mode). A "Test Connection" button SHALL call `POST /api/v1/datasources/{id}/probe` (or inline probe for new connections) and display a badge result (green "Connected" or red with error detail). Each row SHALL have Edit and Delete actions.

#### Scenario: Create and test PostgreSQL datasource
- **WHEN** the user fills the create form and clicks "Test Connection"
- **THEN** the UI calls the probe endpoint and shows a green badge "Connected" or a red badge with the error message

#### Scenario: Delete datasource with confirmation
- **WHEN** the user clicks Delete on a datasource row
- **THEN** `window.sofiaConfirm` asks for confirmation, and on confirm calls `DELETE /api/v1/datasources/{id}`

### Requirement: Datasources page shows probe status inline
The Status column SHALL display a `StatusBadge` reflecting the last probe result: `success` (green), `failed` (red), or `unknown` (gray) if never probed. The Last Probe column SHALL show a human-readable relative time (e.g., "2h ago").

#### Scenario: Probed datasource
- **WHEN** a datasource was successfully probed 2 hours ago
- **THEN** the Status column shows a green "Connected" badge and Last Probe shows "2h ago"
