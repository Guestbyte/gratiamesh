# k3s → bare migrate snapshot (2026-09-08)

Taken before `make dev-down` of the local k3s chart.

| File | Contents |
|------|----------|
| `gratiamesh.dump` | `pg_dump -Fc` full DB (gratia + Bifrost `public.config_*`) |
| `gratiamesh.sql.gz` | plain SQL gzip (fallback) |
| `config-bundle.tar.gz` | admin config export (defs; platform tools re-ensured on boot) |

Restore:

```bash
make bare-dev      # if not up
make bare-restore  # DROP/CREATE DB + pg_restore
```

Notes:

- Users travel with SQL dump (`root` / `root`).
- Knowledge object bytes in SeaweedFS are **not** copied.
- JWT for bare is `dev-secret-change-in-prod-xxxxxxxxxx` (≥32 chars) — login by password still works.
