## ADDED Requirements

### Requirement: AdminCard component provides consistent panel styling
`AdminCard` SHALL accept optional props: `title` (string), `padded` (boolean, default true), `hoverShadow` (boolean, default false), and `class` (string). It SHALL render a bordered panel with background `var(--surface)`, border `var(--border)`, and border-radius `var(--radius-lg)`. When `title` is provided, it SHALL render a header row with the title in `text-gm-ocean` font-semibold. When `hoverShadow` is true, the card SHALL gain a subtle shadow on hover.

#### Scenario: Card with title and padding
- **WHEN** an admin page renders `<AdminCard title="Database connections" padded={true}>`
- **THEN** the output is a panel with a title header and 1rem internal padding

### Requirement: AdminDataTable component replaces raw HTML tables
`AdminDataTable` SHALL accept `columns` (array of `{ key, label, align? }`), `rows` (array of objects or HTML string chunks), `emptyText` (string), and `loading` (boolean). It SHALL render a responsive table wrapper with overflow-x-auto. The header row SHALL use the theme ghost background and uppercase steel text. Body rows SHALL alternate subtly (zebra striping) and highlight on hover using the accent color at 10 % opacity. When `loading` is true, it SHALL render 3 skeleton rows. When `rows` is empty, it SHALL render a centered empty-state message.

#### Scenario: Table with actions column
- **WHEN** a page renders a table with an actions column containing buttons
- **THEN** the actions column aligns right and the buttons stay within the cell without overflow

### Requirement: StatCard component displays metric summaries
`StatCard` SHALL accept `label` (string), `value` (string|number), `href` (string, optional), and `trend` ("up" | "down" | "neutral", optional). It SHALL render a compact card with the label in muted text, the value in large bold text, and an optional trend arrow icon. If `href` is provided, the entire card SHALL be clickable and navigate to the href.

#### Scenario: Clickable stat card
- **WHEN** the card has `href="/admin/users"`
- **THEN** clicking anywhere on the card navigates to `/admin/users`

### Requirement: StatusBadge component displays semantic states
`StatusBadge` SHALL accept `status` ("success" | "warning" | "error" | "info") and `label` (string). It SHALL render a small inline badge with the corresponding semantic colors from the theme badge system (`.badge-success`, `.badge-warning`, `.badge-error`, `.badge-info`).

#### Scenario: Enabled badge
- **WHEN** a user row shows `enabled=true`
- **THEN** the badge renders green with text "Active"

### Requirement: AdminBreadcrumb component builds navigation trail
`AdminBreadcrumb` SHALL accept `segments` (array of `{ label, href? }`). It SHALL render a horizontal trail separated by chevron icons. The last segment SHALL be plain text (not a link). The component SHALL automatically derive segments from the current URL if no `segments` prop is passed.

#### Scenario: Automatic breadcrumb on /admin/database
- **WHEN** the component is rendered without props on `/admin/database`
- **THEN** it displays "Admin > Database" with "Admin" linking to `/admin`
