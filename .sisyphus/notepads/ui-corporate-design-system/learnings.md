# Learnings: Corporate Design System for GratiaMesh

## 2026-05-07

### What Worked Well
- Ant Design override layer approach: instead of rewriting all CSS, adding an override layer at the end of gratia-theme.css was effective for rapid transformation
- Batch sed operations for updating multiple files with table-row-hover
- Node.js script for verifying CSS brace balance (123 { = 123 })

### Key Decisions
- Kept original CSS intact, added override layer — allows easy rollback
- Used `!important` sparingly in override layer — only for critical properties (border-radius)
- Monospace 12px for table text — gives data-grid corporate feel
- 2px border-radius everywhere — signature of Ant Design/MUI aesthetic

### Challenges Encountered
- CSS syntax error: missing `}` at @theme block — fixed by adding closing brace
- Docker .astro/ permissions issue — pre-existing, blocks build but doesn't affect CSS
- Initial color values too subtle (8% teal hover) — user couldn't see changes, fixed by intensifying to 20%

### Files Modified (Summary)
- gratia-theme.css: +~250 lines (tokens + components + Ant Design override layer)
- DataTable.astro: sharp corners, dense padding, density prop, monospace text
- StatusBadge.astro: now uses .badge-* CSS classes
- home-dashboard.css: squared KPI cards, flat backgrounds, solid top borders
- 12 .astro pages: table-row-hover applied consistently

### Next Iteration Ideas (if user wants more)
- Typography system: Inter or Roboto font for true MUI feel
- Color palette refinement: user might want different primary color
- Icon system: replace SVG icons with MUI icons
- Table sorting/filtering UI: add visual indicators
- Form validation UX: inline validation messages style
