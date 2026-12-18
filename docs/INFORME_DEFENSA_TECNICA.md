# Technical defense — GratiaMesh

How to answer a customer who asks about performance, security, scale, memory, and cost. This is the product posture of a **self-hosted, single-instance** platform. It is not a measured SLO report.

Related: [`SECURITY.md`](../SECURITY.md) · [`OPERATIONS.md`](OPERATIONS.md) · [`DEPLOY.md`](DEPLOY.md) · [`PGBOUNCER_PRODUCTION_K8S.md`](PGBOUNCER_PRODUCTION_K8S.md) · [`CRYPTO_POLICY.md`](CRYPTO_POLICY.md) · [`BENCHMARK_VPS_OVH.md`](BENCHMARK_VPS_OVH.md).

## 1. What the product is

GratiaMesh is one Go deployment (API + worker) in front of PostgreSQL, Bifrost, SeaweedFS, and Tika. The cheap part is the Go plane. The questions that matter in a review are: one Postgres, no SaaS multi-tenant isolation, document ACL still open, and LLM token spend.

## 2. Performance

There is **no published SLO** with measured p50/p95/p99 for this release. Do not quote invented numbers.

What exists:

- Harness: `scripts/load_test.py`, `scripts/load_test_chat.py`. Output goes to `test-results/load/`, which is not versioned.
- Public VPS HTTP/Postgres notes: [`BENCHMARK_VPS_OVH.md`](BENCHMARK_VPS_OVH.md). Those runs do not call an LLM.
- Chat latency is dominated by the model provider. Ingest runs on the worker. RAG runs in PostgreSQL (pgvector + trigram + RRF).

`load_test_chat.py` mentions `GRATIA_LOAD_TEST_MOCK_LLM` and `make docker-run-load`. Neither exists. A real SLO campaign has to add a platform mock or measure without live chat, then publish `docs/INFORME_SLO.md`.

## 3. Security

Already in the product:

- Argon2id passwords, JWT access TTL 15 minutes, `SameSite` session cookie.
- Admin-only catalog mutations. Register is admin-only.
- Invalid `Authorization: Bearer` does **not** skip the HTTP rate limit.
- SSRF guard on user-influenced outbound fetches.
- Knowledge inline secrets are split out of `*_inline_config` into `*_inline_secret_enc` ([`CRYPTO_POLICY.md`](CRYPTO_POLICY.md)).

HTTP rate limit (see §6): anonymous callers and valid sessions are both limited. `GRATIA_RATE_LIMIT_ENABLED=false` turns the limiter off even when Settings has it enabled. Compose defaults that env to `false` so local load tests are not capped. The public VPS deploy sets it to `true`.

Open items, not done in this note:

| ID | Item | Priority |
|----|------|----------|
| S-PAR | Document and chunk ACL (PAR). Retrieval does not filter chunks by a per-document grant. | Roadmap |
| S-JWT | Logout clears the cookie. It does not revoke the access or refresh JWT before expiry. | P2 |
| S-INLINE | Confirm no remaining secret still lives in a public `*_inline_config` JSON after the seal split. New writes seal secrets. | P1 review |
| SLO-1 | Measured load campaign and `docs/INFORME_SLO.md`. | Doc |
| PG-1 | PgBouncer only when several API replicas share one Postgres. | When HPA / multi-host |

OIDC is paused on the public roadmap. Local RBAC exists.

## 4. Scale

API and worker can be replicated. Postgres, Bifrost, Tika, and SeaweedFS are one replica in the default Compose/VPS shape. The ceiling that shows up first is **PostgreSQL**: connections, HNSW search, and ingest writes.

Pool: `pgxpool`, `GRATIA_DB_POOL_MAX_CONNS` default `4 × NumCPU`. The public VPS override uses 48. Bifrost keeps its own pool (`max_open_conns` 20). Details: [`OPERATIONS.md`](OPERATIONS.md) §6.

**PgBouncer is not used, and a 1 API + 1 worker host does not need it.** It multiplexes connections. It does not speed up HNSW. Add it when `replicas × MaxConns` approaches Postgres `max_connections`. Session mode is required (LISTEN and advisory locks). See [`PGBOUNCER_PRODUCTION_K8S.md`](PGBOUNCER_PRODUCTION_K8S.md).

The rate-limit counters live in process memory. That matches one API process. Several API replicas need a limit at the edge (Caddy, Traefik, or a WAF), because each process would otherwise count alone.

## 5. Memory and cost

Idle memory depends on the deploy profile. [`DEPLOY.md`](DEPLOY.md) records k3s-dev measurements (air reload), not a universal constant. Distroless production images are smaller than the air dev pods.

Infrastructure cost of one VPS is small next to LLM tokens. HTTP rate limit and `token_quota` are different controls: the first caps requests, the second caps model spend.

## 6. Rate limit

| Caller | Key | Ceiling |
|--------|-----|---------|
| Anonymous, login, register, invalid token | Client IP + path | `rate_limit_per_minute` (default 250) |
| Valid JWT, session cookie, `sl_*`, or channel key | User id | `max(4 × anonymous, 1000)` per minute |
| `/health`, `/livez`, `/ready`, `/docs`, `/openapi.json`, `/_astro` | — | Exempt |

A channel key shares the owning user's bucket. SSE counts the connection start, not each event. Over the limit the API returns **429** and `Retry-After: 60`. Prometheus: `gratia_http_rate_limited_total{bucket="anon|auth"}`.

`X-Forwarded-For` is trusted only when the direct peer is a private, loopback, or link-local proxy, and the bucket uses the rightmost hop (the address Caddy accepted). A public client cannot choose another bucket by sending that header.

Settings → Rate limit stores the anonymous ceiling. The authenticated ceiling is derived; there is no second settings field.

## 7. How to answer the review

- Performance: point at the harness and the VPS benchmark, and say a numbered SLO is not published yet.
- Security: local auth and admin gates are in place; document ACL, JWT revocation on logout, and OIDC are the open items.
- Scale: one Postgres is the design; PgBouncer is a later multi-replica step.
- Rate limit: it exists, it applies to signed-in callers, and the public host must leave `GRATIA_RATE_LIMIT_ENABLED` on.
