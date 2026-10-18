## ADDED Requirements

### Requirement: Knowledge page provides full document management
The `/knowledge` page SHALL display a grid of knowledge cards (3 columns desktop, 1 column mobile). Each card SHALL show: document name, size, chunk count, content type icon, and a `StatusBadge` with status (`pending`, `extracting`, `ready`, `error`). The page SHALL include a toolbar with search input and filter dropdown (All | Ready | Extracting | Error | Pending). A "Upload Document" button SHALL open a modal with a dropzone (drag & drop area) and file input. After upload, the UI SHALL poll status every 2 seconds until the document reaches `ready` or `error`. Clicking a card SHALL open a detail modal with tabs: Info (metadata), Text (extracted text with copy button), Chunks (paginated table of chunks), and Settings (reindex button, delete button).

#### Scenario: Upload PDF and track progress
- **WHEN** the user drags a PDF into the dropzone and submits
- **THEN** the modal shows a progress bar, calls `POST /api/v1/knowledge/upload`, and polls status every 2s until `ready`

#### Scenario: View document chunks
- **WHEN** the user clicks a knowledge card and selects the "Chunks" tab
- **THEN** the modal calls `GET /api/v1/knowledge/{id}` and renders a paginated table of chunks (ord, char_count, preview)

#### Scenario: Reindex document
- **WHEN** the user clicks "Reindex" in the detail modal
- **THEN** the UI calls `POST /api/v1/knowledge/{id}/reindex` and shows a toast "Reindex started"

### Requirement: Knowledge page handles empty and error states
When no knowledge documents exist, the page SHALL show an empty state illustration/message with a "Upload Document" CTA. When the API returns an error, the page SHALL show an inline error alert instead of a blank grid.

#### Scenario: Empty knowledge
- **WHEN** the user visits `/knowledge` and the API returns an empty list
- **THEN** the page displays "No documents. Upload the first one." with an upload button
