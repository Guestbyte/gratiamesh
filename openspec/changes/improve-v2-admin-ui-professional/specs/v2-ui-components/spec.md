## ADDED Requirements

### Requirement: Shared UI components exist and are reusable
The system SHALL provide the following Astro components in `v2/gratia-frontend/src/components/ui/`:
- `Modal.astro`: renders a native `<dialog>` with title slot, body slot, footer slot, and close button. Supports sizes `sm`, `md`, `lg`. Closes on Escape key and overlay click.
- `ConfirmDialog.astro`: mounted once in `BaseLayout`, exposes `window.sofiaConfirm({ message, title?, confirmText?, cancelText?, danger? }) -> Promise<boolean>`. Renders a modal with Cancel (ghost) and Confirm (primary or danger) buttons.
- `Toast.astro`: mounted once in `BaseLayout`, exposes `window.sofiaToast({ message, type?, duration? })`. Renders a fixed top-right stack of toasts with auto-dismiss and progress bar. Max 5 simultaneous.
- `StatusBadge.astro`: accepts `status` ("ready"|"error"|"extracting"|"pending"|"active"|"inactive") and optional `pulse` boolean. Renders a colored badge using theme tokens.
- `LoadingSpinner.astro`: renders an inline SVG spinner. Optional `overlay` prop for full-screen blocking overlay.
- `DataTable.astro`: accepts `columns[]` (with `key`, `label`, `align`, `sortable`) and `rows[]` (array of objects). Renders a semantic `<table>` with hover highlight, striped rows, empty state, and client-side sort on clickable headers.

#### Scenario: Modal opens and closes
- **WHEN** a page calls `document.getElementById('myModal').showModal()`
- **THEN** the modal appears centered with backdrop, and pressing Escape closes it

#### Scenario: Confirm dialog returns promise
- **WHEN** a page calls `window.sofiaConfirm({ message: 'Delete?', danger: true })`
- **THEN** a modal appears with "Cancel" and "Delete" buttons, and resolves `true` when Delete is clicked or `false` when Cancel is clicked

#### Scenario: Toast auto-dismisses
- **WHEN** a page calls `window.sofiaToast({ message: 'Saved', type: 'success', duration: 3000 })`
- **THEN** a toast appears top-right and disappears after 3 seconds

#### Scenario: DataTable sorts client-side
- **WHEN** the user clicks a sortable column header
- **THEN** the table rows reorder ascending; a second click reverses to descending
