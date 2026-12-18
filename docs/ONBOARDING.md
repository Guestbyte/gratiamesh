# GratiaMesh — Start here

**Evaluators:** try the product with Docker Compose (no clone). **Contributors:** clone and change code.  
Product story in plain language: root [`README.md`](../README.md). Feature depth: [`PRODUCT_MAP.md`](PRODUCT_MAP.md) · [`STATUS.md`](../STATUS.md).

---

## Path A — Try GratiaMesh (Docker Compose, no clone)

**Recommended** for OSS evaluation and small VPS installs.

1. Follow [`deploy/compose/README.md`](../deploy/compose/README.md) or the Compose block in the root [`README.md`](../README.md).
2. Open **Gratia Console**: `http://127.0.0.1:8080/admin/login` (local) or `https://<your-host>/admin/login` (public profile).
3. Default seed user on **new installs**: `root` / `root` — **change the password** before any real use; with `APP_ENV=production` the API refuses to start while `root` still has that password.
4. Optional: configure an LLM provider in Console → Build → Models (OpenRouter/OpenAI keys via Bifrost).
5. First value: upload a document (Discover → Knowledge), attach it to an agent, run chat from Build → Playground or `/app`.
6. Optional: point an external agent at the instance skill `GET /skills/gratia-operate/SKILL.md` ([`OPERATOR_SKILL.md`](OPERATOR_SKILL.md)).

Deploy profiles (what runs in each Compose profile): [`DEPLOY_PROFILES.md`](DEPLOY_PROFILES.md).

---

## Path B — Contribute (git clone)

### Minimal backend + UI (bare Compose on the host)

```bash
git clone https://github.com/Guestbyte/gratiamesh.git
cd gratiamesh
cp .env.example .env
make bare-compose-up   # or: make compose-up — see Makefile help
```

API health: `curl -fsS http://127.0.0.1:8080/health`  
Console: http://127.0.0.1:8080/admin/login

Run Go tests (needs Postgres on `:5432`):

```bash
DATABASE_URL='postgres://gratiamesh:gratiamesh@localhost:5432/gratiamesh?sslmode=disable&search_path=gratia,public' make test
```

See [`TESTING.md`](TESTING.md) for targets and prerequisites.

### Advanced: k3s + hot reload

For Helm, mkcert, and air bind-mount: [`deploy/k3s-dev/README.md`](../deploy/k3s-dev/README.md). Use this when you work on Kubernetes charts or sandbox operators — **not** required to evaluate the product.

---

## UI changes (contributors)

Production UI is **embedded** in the Go binary (`gratia-backend/internal/static/web/dist/`). After editing `gratia-frontend/src/` or `gratia-frontend/public/lib/`:

```bash
make frontend-embed
```

Requires **Node ≥ 22.12**. Without embed, the running API serves an older built UI.

---

## API discovery

| Resource | URL |
|----------|-----|
| Health | `GET /health` |
| Ready | `GET /api/v1/ready` |
| Version | `GET /api/v1/version` |
| OpenAPI | `/openapi.json` |
| Swagger UI | `/docs` |
| OpenAI-compatible | `POST /v1/responses` (preferred), `POST /v1/chat/completions` |

Auth: JWT cookie or `Authorization: Bearer` with API key `sl_*`.

---

## What to read next

| Audience | Document |
|----------|----------|
| Deploy / prod | [`DEPLOY.md`](DEPLOY.md), [`OPERATIONS.md`](OPERATIONS.md) |
| Extend agents & handlers | [`CONTRIBUTING.md`](CONTRIBUTING.md), [`EXTENDING_AGENTS.md`](EXTENDING_AGENTS.md) |
| Architecture | [`C4.md`](C4.md), [`FLOWS.md`](FLOWS.md), [`ARCHITECTURE.md`](../ARCHITECTURE.md) |
| OSS scope | [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) |
| CLI | [`CLI.md`](CLI.md) |

Internal feature plans are **not** published in this repository; see [`private/README.md`](private/README.md) (local only, gitignored).
