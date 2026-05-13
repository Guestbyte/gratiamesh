## Why

GratiaMesh v2 (Go monolítico + Astro embebido) tiene una base de UI funcional: `BaseLayout.astro` con sidebar, 11 páginas Astro, y un `UI_PLAN.md` de 14 páginas. Sin embargo, el estado actual del frontend es desigual: el dashboard (`/`) tiene KPIs básicos, `/agents` tiene CRUD completo con modales, pero `/settings` es solo dos cards, `/knowledge` y `/datasources` son stubs mínimos, y faltan componentes reutilizables (`DataTable`, `Modal`, `Toast`, `ConfirmDialog`) que el UI Plan ya documenta. Mejorar la UI a profesional y bonita en v2 significa: completar las páginas existentes, extraer componentes compartidos, y aplicar la paleta "Deep Mesh & Core Glow" con consistencia corporativa (squared, dense, flat).

## What Changes

- **Componentes UI compartidos**: Crear `DataTable.astro`, `Modal.astro`, `ConfirmDialog.astro`, `Toast.astro`, `StatusBadge.astro`, `LoadingSpinner.astro` en `v2/gratia-frontend/src/components/ui/`.
- **Refactor de páginas existentes**: Reemplazar modales inline (`style="display:none"`) en `/agents`, `/users`, `/llms` por el componente `Modal` reutilizable. Reemplazar `confirm()` nativo por `window.sofiaConfirm`.
- **Completar páginas stubs**:
  - `/knowledge`: grid de documentos con upload modal, detail modal (tabs: Info, Texto, Chunks), y status badges.
  - `/datasources`: tabla con create modal, test connection (probe), y status indicators.
  - `/settings`: expandir a tabs (General, LLM Defaults, Knowledge, Security, Branding, System) con formularios funcionales.
  - `/metrics`: parsear `/metrics` Prometheus y renderizar cards con uptime, memory, goroutines.
- **Dashboard mejorado**: Añadir "Recent Activity" con últimos eventos, "System Health Strip" con checks periódicos a PostgreSQL/Bifrost/Tika, y quick-action buttons.
- **Chat UI mejorado**: Añadir streaming SSE real (hoy usa `POST /agents/{id}/run` sin stream), burbujas con estilo consistente, y auto-resize textarea.
- **DLQ admin mejorado**: Añadir detail panel slide-in con stack trace, filtros por kind/date, y bulk actions.
- **Tema y responsive**: Asegurar que todas las páginas respeten dark/light toggle, sidebar collapse en mobile, y tablas con scroll horizontal.
- **Zero cambios backend**: Todo es frontend; los endpoints ya existen en v2.

## Capabilities

### New Capabilities
- `v2-ui-components`: Componentes Astro reutilizables (DataTable, Modal, ConfirmDialog, Toast, StatusBadge, LoadingSpinner).
- `v2-knowledge-ui`: Página completa de knowledge con grid, upload, detail, reindex.
- `v2-datasources-ui`: Página completa de datasources con tabla, probe, create/edit.
- `v2-settings-ui`: Settings con tabs funcionales (General, LLM Defaults, Knowledge, Security, Branding, System).
- `v2-metrics-ui`: Página de métricas parseando Prometheus.
- `v2-dashboard-enhanced`: Dashboard con recent activity, health strip, y quick actions.
- `v2-chat-sse`: Chat con streaming SSE real y mejoras de UX.
- `v2-dlq-enhanced`: DLQ con detail panel, filtros avanzados, y bulk actions.

### Modified Capabilities
- *(none at spec level — pure UI refactor/implement)*

## Impact

- **Frontend only**: Archivos en `v2/gratia-frontend/src/components/ui/`, `v2/gratia-frontend/src/pages/`, y posible extensiones a `gratia-theme.css`.
- **No cambios en Go backend, SQL, migrations, ni API contracts**.
- **Build**: `cd v2/gratia-frontend && npm run build` debe producir `web/dist/` válido; el binario Go lo embebe automáticamente.
- **Tests**: No hay tests E2E en v2 aún; se añadirán manualmente.
