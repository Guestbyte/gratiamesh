# Gratia UI — Component Catalog

Gratia UI is the internal design system built on top of **Tailwind CSS v4** and shared brand tokens. It reduces boilerplate across CRUD pages by extracting recurring UI patterns into typed, reusable Astro components.

## Philosophy

- **No external UI library** — Tailwind utility classes + CSS custom properties.
- **Brand hex once** — `lib/theme/brand.css` (`--gm-deep-ocean`, …). Chat semantics: `theme/tokens.css`. Console semantics: `gratia-console-theme.css` (`--g2-*`).
- **Astro-first** — Server-rendered components with `is:inline` scripts for interactivity.
- **Slot-based** — Content passed via slots; behavior controlled by IDs for vanilla JS.

---

## Layout

### `PageShell.astro`
Container for page content inside `BaseLayout`. Provides consistent vertical padding and width constraints.

```astro
<BaseLayout title="Page">
  <PageShell>
    <!-- page content -->
  </PageShell>
</BaseLayout>
```

### `PageHeader.astro`
Standard page header with title, optional description, and action buttons slot.

```astro
<PageHeader title="LLMs">
  <div slot="description"><p>Configure models...</p></div>
  <div slot="actions">
    <button class="btn-primary">New</button>
  </div>
</PageHeader>
```

### `CrudPageLayout.astro`
Combines `BaseLayout > PageShell > PageHeader` with standard CRUD slots.

```astro
<CrudPageLayout
  title="LLMs"
  description="Configure models..."
  newId="btn-new"
  newLabel="New LLM"
  errorId="error"
  loadingId="loading"
>
  <div slot="filters">...</div>
  <div slot="table">...</div>
  <div slot="modals">...</div>
  <script slot="scripts" is:inline>...</script>
</CrudPageLayout>
```

---

## Data Display

### `DataTable.astro`
Styled table wrapper with checkbox column support.

```astro
<DataTable
  id="table"
  wrapId="table-wrap"
  tbodyId="tbody"
  showCheckbox
  checkboxId="select-all"
  emptyText="No items yet."
  columns={[
    { key: "status", label: "Status" },
    { key: "name", label: "Name", align: "left" },
    { key: "actions", label: "Actions", align: "right", nowrap: true, width: "min-w-[12rem]" },
  ]}
/>
```

**Props:**
| Prop | Type | Default | Description |
|------|------|---------|-------------|
| `id` | `string` | — | Table element ID |
| `wrapId` | `string` | — | Wrapper div ID (controls visibility) |
| `tbodyId` | `string` | — | tbody element ID |
| `columns` | `Column[]` | — | Column definitions |
| `showCheckbox` | `boolean` | `false` | Show select-all checkbox column |
| `checkboxId` | `string` | — | Checkbox input ID |
| `emptyText` | `string` | `"No items yet."` | Empty state message |

### `StatusBadge.astro`
Semantic status indicator with dot + label.

```astro
<StatusBadge status="active" />
<StatusBadge status="error" label="Failed" />
<StatusBadge status="warning" />
```

**Supported statuses:** `active`, `inactive`, `success`, `warning`, `error`, `info`, `pending`, or any custom string.

### `EmptyState.astro`
Empty state with icon, message, and optional CTA button.

```astro
<EmptyState
  id="empty"
  message="No LLMs yet."
  submessage="Create one to use chat completions."
  actionLabel="New LLM"
  actionId="btn-new"
  hidden
/>
```

### `LoadingState.astro`
Spinner + text loading indicator.

```astro
<LoadingState id="loading" text="Loading models..." />
```

---

## Forms

### `FormField.astro`
Unified input wrapper supporting text, password, number, select, textarea, checkbox, and hidden types.

```astro
<FormField id="name" label="Name *" type="text" required placeholder="my-model" />
<FormField id="provider" label="Provider *" type="select" required options={[{value:"openai", label:"OpenAI"}]} />
<FormField id="enabled" label="Enabled" type="checkbox" checked />
<FormField id="extra" label="Extra JSON" type="textarea" rows={5} hint="Additional provider-specific parameters." />
```

**Props:**
| Prop | Type | Default | Description |
|------|------|---------|-------------|
| `id` | `string` | — | Element ID |
| `label` | `string` | — | Label text |
| `type` | `string` | `"text"` | Input type |
| `placeholder` | `string` | — | Placeholder text |
| `required` | `boolean` | — | Required attribute |
| `hint` | `string` | — | Helper text below input |
| `options` | `{value, label}[]` | `[]` | For `type="select"` |
| `value` | `string` | — | Initial value |
| `checked` | `boolean` | — | For checkbox |
| `rows` | `number` | `5` | For textarea |
| `class` | `string` | — | Additional classes |

---

## Filters

### `CrudFilters.astro`
Panel containing filter form fields + clear button.

```astro
<CrudFilters
  id="filters"
  clearId="filter-clear"
  fields={[
    { id: "search", label: "Name", type: "search", placeholder: "Filter by name..." },
    { id: "status", label: "Status", type: "select", options: [{value:"", label:"All"}, {value:"active", label:"Active"}] },
  ]}
/>
```

---

## Modals

### `ModalDialog.astro`
Base modal wrapper. Content goes in the default slot.

```astro
<ModalDialog id="my-modal">
  <div class="card-body gm-modal-dialog-body">
    <h2 class="gm-modal-title">Title</h2>
    <!-- content -->
  </div>
</ModalDialog>
```

### `CrudModal.astro`
Pre-structured modal for CRUD operations.

```astro
<!-- Create/Edit -->
<CrudModal
  id="modal"
  title="New LLM"
  mode="create"
  formId="form"
  saveId="btn-save"
  cancelId="btn-cancel"
  testId="btn-test"
  showTest
>
  <!-- form fields inside -->
  <FormField id="name" label="Name *" required />
</CrudModal>

<!-- Delete -->
<CrudModal
  id="delete-modal"
  title="Delete LLM"
  mode="delete"
  cancelId="btn-cancel"
  deleteId="btn-confirm"
  messageId="delete-msg"
>
  <span slot="delete-message">Delete <strong id="delete-name"></strong>?</span>
</CrudModal>

<!-- Info/Alert -->
<CrudModal
  id="info-modal"
  title="Result"
  mode="info"
  okId="btn-ok"
  messageId="info-msg"
>
  <span slot="info-message">Operation completed.</span>
</CrudModal>
```

**Props:**
| Prop | Type | Default | Description |
|------|------|---------|-------------|
| `id` | `string` | — | Modal ID |
| `title` | `string` | — | Modal title |
| `mode` | `string` | `"create"` | `create`, `edit`, `delete`, `info` |
| `formId` | `string` | — | Form element ID |
| `saveLabel` | `string` | `"Save"` | Save button text |
| `cancelLabel` | `string` | `"Cancel"` | Cancel button text |
| `danger` | `boolean` | `false` | Style save button as danger |
| `showSave` | `boolean` | auto | Show save button |
| `showCancel` | `boolean` | auto | Show cancel button |
| `showDelete` | `boolean` | auto | Show delete button |
| `showOk` | `boolean` | auto | Show OK button |
| `showTest` | `boolean` | `false` | Show test button |

---

## Actions

### `ActionButton.astro`
Contextual action button with variant and size.

```astro
<ActionButton id="save" label="Save" variant="primary" />
<ActionButton id="delete" label="Delete" variant="danger" size="sm" />
<ActionButton id="cancel" label="Cancel" variant="ghost" />
```

**Variants:** `primary`, `secondary`, `danger`, `ghost`  
**Sizes:** `sm`, `md`

---

## Containers

### `Panel.astro`
Card-like container with optional padding.

```astro
<Panel padded class="px-4 py-4">
  <!-- content -->
</Panel>
```

---

## Usage in CRUD Pages

### Typical page structure

```astro
---
import CrudPageLayout from "@components/ui/CrudPageLayout.astro";
import CrudFilters from "@components/ui/CrudFilters.astro";
import DataTable from "@components/ui/DataTable.astro";
import CrudModal from "@components/ui/CrudModal.astro";
import FormField from "@components/ui/FormField.astro";
---

<CrudPageLayout
  title="Items"
  newId="btn-new"
  errorId="error"
  loadingId="loading"
>
  <CrudFilters slot="filters" id="filters" clearId="clear" fields={[...]} />
  <DataTable slot="table" id="table" columns={[...]} tbodyId="tbody" />
  <CrudModal slot="modals" id="modal" mode="create" formId="form" ...>
    <FormField id="name" label="Name *" required />
  </CrudModal>
  <script slot="scripts" is:inline>
    // Vanilla JS for interactivity
  </script>
</CrudPageLayout>
```

---

## Migration Guide

When refactoring an existing page:

1. **Identify patterns**: Look for repeated `rounded-xl border border-gm-border gm-surface-panel` wrappers.
2. **Replace table**: Swap inline `<table>` with `DataTable` (careful: only one `tbody` allowed, don't nest).
3. **Replace form fields**: Swap `label + input` pairs with `FormField`.
4. **Replace modals**: Use `CrudModal` for standard create/edit/delete/info patterns.
5. **Replace status text**: Swap inline color classes with `StatusBadge`.
6. **Keep scripts intact**: Inline scripts remain `is:inline`; update `getElementById` IDs if they changed.

---

## CSS Tokens Used

All components rely on the existing `gratia-theme.css` tokens:

- `gm-ocean` — primary text
- `gm-steel` — muted text
- `gm-ghost` — backgrounds
- `gm-teal` — accent / buttons
- `gm-border` — borders
- `gm-surface-panel` — panel background

Utility classes from Tailwind v4 (e.g., `rounded-xl`, `px-4`, `grid`, `gap-4`) compose the layout.
