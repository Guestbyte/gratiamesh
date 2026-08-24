# Brand — GratiaMesh

| Path | Contents |
|------|----------|
| [`BRAND_GRATI.md`](./BRAND_GRATI.md) | Mascot definition (Grati, silk moth) |
| [`images/`](./images/) | Pose illustrations and favicon source art |
| [`favicon/`](./favicon/) | Favicon pack + `grati-default-avatar-256.png` |

**Runtime favicons** (served by the app): `gratia-frontend/public/`. Keep those in sync with `docs/brand/favicon/` when regenerating.

**Default system logo:** embedded in the Go binary from `gratia-backend/internal/handlers/assets/grati-default-avatar.png` (derived from `images/grati-favicon-source.png`). Served by `GET /api/v1/branding/avatar` when no custom avatar is configured.

Related: [`../brand-colors-gratia-mesh.md`](../brand-colors-gratia-mesh.md).
