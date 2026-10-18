## ADDED Requirements

### Requirement: Metrics page parses Prometheus metrics
The `/metrics` page SHALL fetch `/metrics` (Prometheus text format), parse key metrics, and render them as stat cards: Uptime (from `process_uptime_seconds`), Memory Allocated (from `go_memstats_alloc_bytes`), Goroutines (from `go_goroutines`), and Health Status (from `/health`). It SHALL also display a raw text area with the full Prometheus output for debugging.

#### Scenario: Metrics load successfully
- **WHEN** the user visits `/metrics`
- **THEN** the page fetches `/metrics`, parses the text, and renders 4 cards with current values

#### Scenario: Metrics API unavailable
- **WHEN** `/metrics` returns 404 or network error
- **THEN** the page shows an error alert and hides the cards

### Requirement: Metrics page auto-refreshes
The metrics SHALL auto-refresh every 10 seconds via `setInterval`. A manual "Refresh" button SHALL be available for immediate update.

#### Scenario: Auto-refresh
- **WHEN** the user leaves the metrics page open
- **THEN** the values update every 10 seconds without page reload
