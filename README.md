# GratiaMesh

**Connect your knowledge. Govern your AI.**

GratiaMesh is an **open-source platform** you run yourself. It lets teams use AI agents on **their own documents and tools**, with clear rules for cost, access, and what the agent is allowed to do — without locking your data into someone else’s cloud.

> Govern in production. Prove with your data before you ship.

**License:** [Apache-2.0](LICENSE) · **Site:** [gratiamesh.com](https://gratiamesh.com) · **Start:** [docs/ONBOARDING.md](docs/ONBOARDING.md)

---

## Who it is for

| You care about… | GratiaMesh helps you… |
|-----------------|------------------------|
| **Education, NGOs, SMEs** | Self-host a tutor or help desk that cites *your* materials |
| **Platform / IT / security** | Keep knowledge and traces in **your** PostgreSQL; set quotas and audit |
| **Product / ML teams** | Run the **same** agents in chat and in evaluation suites before go-live |
| **Developers** | One self-hosted stack with an OpenAI-compatible API |

It is **not** “another ChatGPT clone.” The product is **governed context**: answers grounded in your knowledge, spending under control, and evaluation on datasets you define.

---

## What you can do

1. **Upload knowledge** (files, web, Drive, Git, …) and ask agents that **cite sources**.
2. **Build agents** with models, tools, and guardrails (quotas, policies).
3. **Chat** in the Console (`/admin`) or end-user app (`/app`), or call **`POST /v1/responses`**.
4. **Evaluate** agents on your own datasets before trusting them in production.
5. **Operate** jobs, usage, and runs from one place — same database as runtime.
6. **External agents** install `gratia-operate` from `GET /skills/gratia-operate/SKILL.md` (CLI if present, else REST). See [`docs/OPERATOR_SKILL.md`](docs/OPERATOR_SKILL.md).

More detail: [docs/PRODUCT_MAP.md](docs/PRODUCT_MAP.md) · [STATUS.md](STATUS.md) · [PUBLIC_ROADMAP.md](PUBLIC_ROADMAP.md)

![GratiaMesh architecture overview](docs/assets/c4-containers.png)

---

## Try it in minutes (Docker Compose)

No need to clone the repo or compile anything. On a machine with Docker Compose v2:

**Local (HTTP on your computer):**

```bash
curl -fsSL https://raw.githubusercontent.com/Guestbyte/gratiamesh/main/deploy/compose/docker-compose.yml -o docker-compose.yml

cat << EOF > .env
JWT_SECRET=$(openssl rand -base64 32)
GRATIA_MCP_PUBLISH_KEY=$(openssl rand -hex 24)
AI_MEMORY_ROOT_TOKEN=aim_$(openssl rand -hex 24)
AI_MEMORY_TOKEN_PEPPER=$(openssl rand -base64 32)
GRATIA_COOKIE_SECURE=false
GRATIA_PUBLIC_BASE_URL=http://127.0.0.1:8080
EOF
chmod 600 .env

docker compose --profile memory up -d
```

Open the Console: [http://127.0.0.1:8080/admin/login](http://127.0.0.1:8080/admin/login)

On a **new empty install**, the bootstrap admin is `root` / `root`. **Change that password before any real use.** It is not a public demo login. With `APP_ENV=production`, the API will not start while that password is still `root`.

**First value after login:** Discover → Knowledge (upload a document) → Build → Agents / Playground → ask a question that needs the document.

Full Compose guide (including a public VPS with HTTPS): [deploy/compose/README.md](deploy/compose/README.md).  
Step-by-step paths: [docs/ONBOARDING.md](docs/ONBOARDING.md).

Keep your `.env`. Regenerating secrets breaks sessions and volumes.

```bash
docker compose --profile memory --profile public down   # stop; volumes kept
```

---

## Documentation map

| I want to… | Go here |
|------------|---------|
| Install / try the product | [docs/ONBOARDING.md](docs/ONBOARDING.md) · [deploy/compose/README.md](deploy/compose/README.md) |
| Understand the product (non-dev) | [docs/PRODUCT_MAP.md](docs/PRODUCT_MAP.md) · [docs/EDUCATION_QUICKSTART.md](docs/EDUCATION_QUICKSTART.md) |
| Deploy / operate | [docs/DEPLOY.md](docs/DEPLOY.md) · [docs/OPERATIONS.md](docs/OPERATIONS.md) |
| Contribute code | [docs/CONTRIBUTING.md](docs/CONTRIBUTING.md) · [docs/TESTING.md](docs/TESTING.md) |
| Security / ethics | [SECURITY.md](SECURITY.md) · [docs/ETHICAL_USE.md](docs/ETHICAL_USE.md) · [docs/INFORME_DEFENSA_TECNICA.md](docs/INFORME_DEFENSA_TECNICA.md) |
| Strategy (OSS + services) | [docs/OPEN_SOURCE_STRATEGY.md](docs/OPEN_SOURCE_STRATEGY.md) |
| Why the name / learn-it-all | [docs/WHY_GRATIAMESH.md](docs/WHY_GRATIAMESH.md) |
| Full index | [docs/README.md](docs/README.md) |

Architecture diagrams: [docs/C4.md](docs/C4.md). API docs appear on a running instance at `/docs` (OpenAPI).

---

## For contributors

```bash
git clone https://github.com/Guestbyte/gratiamesh.git
cd gratiamesh
cp .env.example .env
make compose-up          # or: make bare-compose-up — see `make help`
```

- **UI changes:** edit `gratia-frontend/`, then `make frontend-embed` (Node ≥ 22.12). The Go binary embeds the built UI.
- **Tests:** `make test` needs Postgres; CI also runs vet/tests without a DB (DB cases skip). Details: [docs/TESTING.md](docs/TESTING.md).
- **Advanced local cluster:** [deploy/k3s-dev/README.md](deploy/k3s-dev/README.md) (k3s + hot reload) — not required to evaluate the product.
- **Commands:** `make help` (public) · `make help-advanced` · `make help-maintainer` (remote staging).

Contributions use [DCO](https://developercertificate.org/) (`git commit -s`).

---

## How it is built (technology as guarantee)

You do not need this to *use* GratiaMesh. It explains why self-hosting stays operable:

| Piece | Role |
|-------|------|
| **One PostgreSQL** | App data, vectors, job queue — no Redis required for the core |
| **Go api + worker** | Same codebase; HTTP/UI vs background jobs |
| **Bifrost** | Multi-provider LLM gateway (OpenAI-compatible) |
| **RAG** | Hybrid search (vectors + text) with citation-oriented agents |
| **Astro UI** | Console and chat embedded in the api binary |
| **Optional** | Tika (documents), SeaweedFS (files), MCP sandboxes |

Stack keywords for searchers: Go, Chi, Eino, Bifrost, PostgreSQL, pgvector, Astro.  
Deeper: [ARCHITECTURE.md](ARCHITECTURE.md).

---

## Security

- Report vulnerabilities privately — see [SECURITY.md](SECURITY.md).
- Rotate the bootstrap `root` password on every new install.
- Set a strong `JWT_SECRET` (≥ 32 random bytes) in `.env`.

---

## Name and intent

**Gratia** (Latin: *gratitude*) — the project is a way to give back: experience dumped into one self-hostable platform anyone can use for free. The working habit is **learn-it-all**: what we learn, we try to leave as something that *runs* here. Full note: [docs/WHY_GRATIAMESH.md](docs/WHY_GRATIAMESH.md).

---

## License and model

Software in this repository is **[Apache-2.0](LICENSE)**. There is **no feature gate** that hides capabilities behind a paid binary: the same software is what you run.

Optional paid offerings are **services** (install, hardening, support, managed hosting) — see [docs/OPEN_SOURCE_STRATEGY.md](docs/OPEN_SOURCE_STRATEGY.md).

---

## Status

GratiaMesh is under active development. What works today vs what is next: [STATUS.md](STATUS.md) · [PUBLIC_ROADMAP.md](PUBLIC_ROADMAP.md).
