## ADDED Requirements

### Requirement: DLQ page has detail panel and advanced filters
The `/admin/dlq` page SHALL display a `DataTable` with filters: Kind selector (IngestKnowledgeJob | AgentRunJob | ReconcileBifrostJob | All), date range (from/to), and status (failed | retried | all). Clicking a row SHALL open a detail panel (slide-in from the right) showing: full job args (formatted JSON), complete error message, stack trace, attempt history, and timestamps. The detail panel SHALL have a "Retry" button (`POST /api/v1/admin/dlq/{id}/retry`) and a "Delete" button.

#### Scenario: Open detail panel
- **WHEN** the user clicks a DLQ row
- **THEN** a panel slides in from the right with the job details formatted

#### Scenario: Retry from detail panel
- **WHEN** the user clicks "Retry" in the detail panel
- **THEN** the UI calls the retry endpoint, shows a toast, and refreshes the table

### Requirement: DLQ page supports bulk actions
The `DataTable` SHALL support row selection via checkboxes. When one or more rows are selected, a bulk action bar SHALL appear with "Retry Selected" and "Delete Selected" buttons. Bulk retry SHALL call the retry endpoint for each selected job sequentially.

#### Scenario: Bulk retry
- **WHEN** the user selects 3 jobs and clicks "Retry Selected"
- **THEN** the UI calls retry for each job, shows a toast "3 jobs retried", and refreshes the table

### Requirement: DLQ badge in sidebar updates dynamically
The sidebar DLQ badge SHALL poll `GET /api/v1/admin/dlq?limit=1` every 30 seconds. If `total > 0`, the badge SHALL display the count in red. If `total == 0`, the badge SHALL be hidden.

#### Scenario: Failed jobs appear
- **WHEN** a job fails and appears in the DLQ
- **THEN** within 30 seconds the sidebar badge updates to show the count in red
