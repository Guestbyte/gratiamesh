# Deploy profiles

What runs in each supported local/production layout. Compose is the **default** path for trying GratiaMesh without cloning.

---

## Docker Compose (`deploy/compose/docker-compose.yml`)

| Profile | Services (typical) | Use when |
|---------|-------------------|----------|
| **(default)** | postgres, bifrost, seaweedfs, tika (optional off), api, worker | Core platform |
| **`memory`** | + ai-memory | MCP persistent memory features |
| **`public`** | + caddy | HTTPS on a public hostname |
| **all** (override file) | api container runs the worker image as HTTP + job runner; `worker` scaled to 0 | Small host, low traffic. `make compose-up-all` |

### Single container (`docker-compose.all.yml`)

Same Postgres, Bifrost, and SeaweedFS volumes as the split layout. The `api` service name stays, so Caddy still proxies `api:8080`. Switching does not delete database or object data. The separate `worker` service is on profile `split`, so a normal `up` does not start it. Expect a short restart while the new process boots. Do not use `docker compose down -v`.

The checkout deploy `make vps-compose-deploy` uses this profile on the test VPS: one `gratiamesh-worker` image, container name still `gratiamesh-api`. Split api+worker remains the Kubernetes / high-ingest layout.

### Minimal evaluation (core only)

Goal: lowest RAM, chat + knowledge + agents.

- Start with default services; set `app_settings.extraction_mode=internal` in Console if you disable Tika in compose.
- Skip `memory` and `public` until needed.
- Console: `/admin/login` — not legacy `/v2/*` (redirects exist for old bookmarks).

Environment template: [`deploy/compose/.env.example`](../deploy/compose/.env.example) and root [`.env.example`](../.env.example).

Helper: [`scripts/install-compose.sh`](../scripts/install-compose.sh) · `make compose-up` from a full clone.

---

## Bare Compose on developer host

From repo root:

```bash
make bare-compose-up
# or make compose-up
```

Same images as `deploy/compose/`; see [`ONBOARDING.md`](ONBOARDING.md) path B.

---

## k3s-dev (advanced)

Full Kubernetes chart: Traefik, mkcert, air hot reload, sandbox operator, optional observability.

- **Not** required for OSS evaluation.
- Guide: [`deploy/k3s-dev/README.md`](../deploy/k3s-dev/README.md)

---

## Production checklist (short)

1. Rotate seed `root` password; set `APP_ENV=production`.
2. Strong `JWT_SECRET`, Bifrost encryption key, S3 credentials (see [`DEPLOY.md`](DEPLOY.md)).
3. TLS termination (Caddy profile or your ingress).
4. Backups for PostgreSQL and SeaweedFS volumes.
5. Monitor failed jobs: Operate → Jobs (`status=failed`).

Security reporting: [`SECURITY.md`](../SECURITY.md).
