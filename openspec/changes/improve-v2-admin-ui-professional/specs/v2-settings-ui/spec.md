## ADDED Requirements

### Requirement: Settings page has functional tabs
The `/settings` page SHALL display a tabbed interface with 6 tabs: General, LLM Defaults, Knowledge, Security, Branding, System. Each tab SHALL load and save independently via `GET/PATCH /api/v1/app-settings`.

- **General**: Application name display, version, API docs links, theme toggle, logout button.
- **LLM Defaults**: Default provider selector, default model input, `max_concurrent_upstream` slider (1-10000), and a "Save" button.
- **Knowledge**: Default chunk size input, overlap input, embedding model selector.
- **Security**: Session timeout (hours) input, password policy checkbox (min length), rate limit settings.
- **Branding**: Logo upload (drag & drop or file input), primary color picker (select from preset brand colors).
- **System**: Log level selector (INFO/DEBUG), audit retention days input, "Prune now" button, and a "Save" button.

#### Scenario: Change log level
- **WHEN** the user selects "DEBUG" in the System tab and clicks Save
- **THEN** the UI calls `PATCH /api/v1/app-settings` with `{ application_log_level: "DEBUG" }` and shows a toast "Settings saved"

#### Scenario: Upload brand logo
- **WHEN** the user drags a PNG into the Branding dropzone
- **THEN** the UI previews the image and calls `POST /api/v1/app-settings/branding/avatar` on save

### Requirement: Settings page validates inputs client-side
All numeric inputs SHALL enforce min/max ranges. Required fields SHALL show visual feedback when empty on submit attempt. No form SHALL submit with invalid data.

#### Scenario: Invalid session timeout
- **WHEN** the user enters "0" in Session Timeout and clicks Save
- **THEN** the input highlights red and the form does not submit
