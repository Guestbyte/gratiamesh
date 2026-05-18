# Theme CSS partials

Entry point: `../gratia-theme.css` (import order matters).

| File | Responsibility |
|------|----------------|
| `tokens.css` | `:root`, light theme variables, `@theme`, body |
| `pages.css` | Page shell, panels, inline code |
| `modals.css` | `dialog`, overlay modals, dark Tailwind fixes |
| `forms.css` | Inputs, buttons, form layout |
| `surfaces.css` | Cards, alerts, toolbar, row icon buttons |
| `tables.css` | `gm-table`, DataTable density |
| `components.css` | Accordion, badges, skip link |

Semantic tokens (`--input-bg`, `--badge-*-bg`, etc.) are set in `tokens.css` for both themes so component files avoid scattered `html[data-theme="light"]` overrides.
