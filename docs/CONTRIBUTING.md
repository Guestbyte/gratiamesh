# GratiaMesh — Contribution Guide

> How to add endpoints, workers, and Console pages.

**Just want to try the platform?** → [`ONBOARDING.md`](ONBOARDING.md) (Docker Compose; k3s not required).

## Open Source and license

- **GratiaMesh Core** is distributed under [Apache-2.0](../LICENSE).
- **Open Core** strategy (Core vs Enterprise): [OPEN_SOURCE_STRATEGY.md](OPEN_SOURCE_STRATEGY.md).
- Vulnerabilities: [SECURITY.md](../SECURITY.md) (do not open public issues for CVEs).

### Developer Certificate of Origin (DCO)

By contributing, you certify you have the right to submit the change under Apache-2.0. Include a sign-off on every commit:

```text
Signed-off-by: First Last <email@example.com>
```

You can add it with `git commit -s`.

Suggested PR/issue labels: `core` (OSS) or `enterprise` (commercial license).

## Local development environment

**Recommended for most contributions:** clone + **Compose / bare** on the host (`make bare-compose-up` or `make compose-up`). See [`ONBOARDING.md`](ONBOARDING.md).

**Advanced (Kubernetes, sandboxes operator, Helm chart):** **k3s-dev** (`deploy/k3s-dev/`).

**Backend hot reload:** edit `.go` in `gratia-backend/` — air in the pod recompiles (~2–5 s).

**UI hot reload:** `make frontend-embed` at repo root (syncs Astro → `go:embed` → air rebuild). Requires **Node ≥ 22.12**.

**Go tests from host:**

```bash
# Terminal 1
cd deploy/k3s-dev && make port-forward-postgres

# Terminal 2
DATABASE_URL='postgres://gratiamesh:gratiamesh@localhost:5432/gratiamesh?sslmode=disable&search_path=gratia,public' make test
```

**E2E:** `make port-forward-api` (k3s-dev) + `make frontend-embed test-e2e`.

Full guide: [`deploy/k3s-dev/README.md`](../deploy/k3s-dev/README.md).

## Philosophy: unified platform

GratiaMesh is a **Go monorepo** deployed by role (`GRATIA_ROLE=api|worker`):

- **Api pods** — public HTTP, embedded UI (`embed.FS`), SSE chat
- **Worker pods** — `background_jobs`, knowledge ingest, reconciles
- **MCP sandboxes** — isolated pods; invoke always via the platform (audit, RBAC, quotas)

Operational simplicity principles (no decoupled microservices for the core):

- **Zero Redis** (in-process cache with ristretto; queue in PostgreSQL)
- **Zero WebSocket** (native SSE for streaming)
- **Static frontend** embedded in the api image

## How to add an HTTP endpoint

### 1. Go handler

```go
// internal/handlers/my_feature.go
package handlers

import (
    "encoding/json"
    "net/http"
    "gratia/internal/db"
)

type MyFeatureRequest struct {
    Name string `json:"name"`
}

// MyFeatureHandler implements business logic.
func MyFeatureHandler(queries *db.Queries) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        var req MyFeatureRequest
        if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
            http.Error(w, `{"error":"Invalid request"}`, http.StatusBadRequest)
            return
        }
        
        // Business logic here
        // NEVER import pgx, repository, or db from internal/agents
        
        w.Header().Set("Content-Type", "application/json")
        _ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
    }
}
```

### 2. Register in router

```go
// internal/server/server.go
s.registerRoute(http.MethodPost, "/api/v1/my-feature", 
    withAuth(http.HandlerFunc(handlers.MyFeatureHandler(queries))), 
    &docs.Route{
        Summary:     "My new feature",
        Description: "Brief description.",
        OperationID: "myFeature",
        Tags:        []string{"Features"},
        RequestBody: &docs.RequestBody{
            Description: "Payload",
            Required:    true,
            Value:       &handlers.MyFeatureRequest{},
        },
        Responses: map[int]docs.Response{
            http.StatusOK:           {Description: "Success", Value: docs.GenericObject()},
            http.StatusUnauthorized: {Description: "Unauthorized", Value: docs.ErrorSchema()},
        },
    })
```

### 3. Tests

```go
// internal/handlers/my_feature_test.go
package handlers

import (
    "testing"
    "net/http"
    "net/http/httptest"
    "strings"
)

func TestMyFeatureHandler(t *testing.T) {
    req := httptest.NewRequest(http.MethodPost, "/api/v1/my-feature",
        strings.NewReader(`{"name":"test"}`))
    req.Header.Set("Content-Type", "application/json")
    
    rr := httptest.NewRecorder()
    handler := MyFeatureHandler(nil)
    handler.ServeHTTP(rr, req)
    
    if rr.Code != http.StatusOK {
        t.Errorf("expected 200, got %d", rr.Code)
    }
}
```

### 4. Open PR with checklist

- [ ] Code builds (`go build ./...`)
- [ ] Unit tests pass (`go test ./internal/handlers/...`)
- [ ] Lint clean (`go vet`, `staticcheck`, `golangci-lint run`)
- [ ] OpenAPI docs updated (auto-registers with `docs.Route`)
- [ ] If schema changed: new Goose migration
- [ ] If queries changed: `sqlc generate` run
- [ ] Boundary check: `go list -deps ./internal/agents/... | grep -vE 'memory' | grep -E 'pgx|sqlc|internal/db|internal/repository'` → empty

### PUT vs PATCH convention

GratiaMesh **does not** treat every `PUT` as a full RFC 7231-style replacement. When adding or changing HTTP mutations, follow this table:

| Method | Canonical use | Example |
|--------|---------------|---------|
| **Collection** `PUT` | Replace full set | `/agents/{id}/tools`, `/users/{id}/roles`, `/rbac/groups/{id}/members` |
| **Resource** `PUT` | Partial merge via pointers / `omitempty` on the request (`*string`, `json.RawMessage`, `Set` flags). Omitted field = no-op | `/agents/{id}`, `/knowledge/{id}`, `/llm/{id}` |
| `PATCH` | Explicit sparse update (few fields) | `/app-settings`, `/chat/sessions/{id}`, `/rbac/roles/{id}`, `/webhooks/triggers/{id}` |

Rules:

- Do not use `PUT` to “change a single field” when the handler already has (or should have) a dedicated `PATCH`.
- On resource `PUT`, **do not** set omitted fields to `null`: load current state and apply only what was sent (see `buildUpdateAgentParams`, `UpdateKnowledgeRequest`).
- The Console usually sends the full form on `PUT`; partial clients (CLI, `platform` tools, scripts) depend on merge behavior.
- **No** generic `ETag` / `If-Match` on admin CRUD today (single-tenant). Definition concurrency (import/GitOps) is handled in the import flow, not generic HTTP headers.
- **Effect** idempotency (retries that must not duplicate work) belongs in the queue: `jobqueue.EnqueueOpts.DedupeKey` (below), not a generic CRUD `Idempotency-Key`.
- Function URL exception: `POST /api/v1/t/{id}` accepts optional `Idempotency-Key` (24h cache; see tool handlers).

## How to add a background job worker

The operational queue is PostgreSQL (`gratia.background_jobs`), not River. See [`OPERATIONS.md`](OPERATIONS.md) (failed jobs, DLQ via `status=failed`).

### 1. Define the worker

```go
// internal/jobs/worker_my_job.go
package jobs

import "context"

type MyJobWorker struct {
    Queries *db.Queries
}

func (w *MyJobWorker) Work(ctx context.Context, job *Job) error {
    // Permanent errors: return fmt.Errorf("%w: ...", ErrPermanent, err)
    return nil
}
```

### 2. Register kind and runner switch

- Add constant in `internal/jobs/workers.go`.
- Add case in `workerFor` in `internal/jobs/runner.go`.

### 3. Enqueue

```go
err := jobs.Enqueue(ctx, queries, jobs.KindMyJob, args, maxAttempts)
```

Default priority per kind in `internal/jobqueue/priority.go` (re-exported via `jobs`).

If the same logical work can be enqueued twice (admin retry + schedule, webhook re-emit, extract same chunk), use dedupe:

```go
err := jobs.EnqueueWithOpts(ctx, queries, jobs.KindMyJob, args, maxAttempts, jobqueue.EnqueueOpts{
    DedupeKey: "myjob:" + resourceID.String(), // collapses while pending|running
})
```

Empty `DedupeKey` = legacy behavior (always insert). Conflict = no-op (`ID == 0`), not error. Reference call sites: webhooks (`webhook:{delivery_id}`), S3 sync (`s3:{knowledge_id}:{phase}`), extract (`extract:{graph}:{chunk}`).

## How to add an Astro page

### 1. Create `.astro` file

```astro
---
// src/pages/my-page.astro
import BaseLayout from '../layouts/BaseLayout.astro';
export const prerender = true;
---

<BaseLayout title="My Page" activeNav="my-page">
  <h2 class="text-2xl font-bold">My Page</h2>
  
  <div id="content"></div>
  
  <script is:inline>
    async function loadData() {
      const res = await fetch('/api/v1/my-feature', { credentials: 'include' });
      if (!res.ok) return;
      const data = await res.json();
      document.getElementById('content').textContent = JSON.stringify(data);
    }
    loadData();
  </script>
</BaseLayout>
```

### 2. Add to sidebar (if applicable)

```astro
<!-- BaseLayout.astro -->
<nav class="gm-sidebar">
  <a href="/" class="gm-sidebar__link">Dashboard</a>
  <a href="/my-page" class="gm-sidebar__link">My Page</a>
  <!-- ... -->
</nav>
```

### 3. Build and verify

```bash
cd gratia-frontend
npm run build
cd ../gratia-backend
go build ./...
# Verify web/dist/ contains my-page/index.html
```

### 4. E2E test with Playwright

```typescript
// e2e/my-page.spec.ts
import { test, expect } from '@playwright/test';

test.use({ storageState: 'e2e/.auth/user.json' });

test('loads my page', async ({ page }) => {
  await page.goto('/my-page');
  await expect(page.locator('h2')).toContainText('My Page');
  await expect(page.locator('#content')).toBeVisible();
});
```

## How to add an Eino agent

### Golden rule

Graphs in `internal/agents/*` **must NOT import** `pgx`, `sqlc`, `internal/db`, `internal/repository`. They use canonical interfaces.

### 1. Define the graph

```go
// internal/agents/my_agent.go
package agents

import (
    "context"
    "gratia/internal/retrieval"
    "github.com/cloudwego/eino/compose"
    "github.com/cloudwego/eino/schema"
)

type MyAgentConfig struct {
    Retriever retrieval.Retriever  // Interface, not concrete implementation
    Model     model.ChatModel      // Interface
}

func NewMyAgent(cfg MyAgentConfig) (*compose.Graph, error) {
    // Build DAG with eino compose
    // Use cfg.Retriever and cfg.Model (interfaces)
}
```

### 2. Implement adapters

```go
// internal/retrieval/eino_adapter.go
// ONLY place that crosses the agents/persistence boundary
```

### 3. Tests with mocks

```go
// internal/agents/my_agent_test.go
// Mock retrieval.Retriever and model.ChatModel
// Do NOT use real PostgreSQL in agent tests
```

## Code conventions

### Go
- Errors: `fmt.Errorf("context: %w", err)`
- `context.Context` always first parameter
- No panics outside `init()` and controlled async boundaries
- Interfaces in packages that consume them, not where they are implemented

### SQL
- CRUD goes in `queries/*.sql` (sqlc generates code)
- **NEVER** vector operators (`<=>`, `<->`, `<#>`) in `queries/*.sql`
- Vector ops go in `internal/repository/vectorrepo/` with pure pgx
- Migrations: `goose`, format `00001_description.sql`

### Astro
- Vanilla inline JS with `<script is:inline>`
- No React on client; layout with Astro + **Tailwind CSS v4** (`@tailwindcss/vite`)
- `prerender = true` on all pages
- Styles: `src/styles/global.css` + `src/lib/gratia-theme.css` + `src/lib/gratia-layout.css`
- Reusable components in `src/components/ui/` and `src/components/layout/`
- Confirmations: `window.gmConfirm()` → `#app-confirm-ok` / `#app-confirm-cancel`

## Recommended workflow

```
1. Plan: migration? sqlc generate? boundary crossing?
2. Implement backend (handler → tests)
3. Implement frontend (Astro page)
4. Run tests: go test + Playwright
5. Verify boundary: go list -deps
6. Document: update README.md + CHANGELOG.md
7. Commit: clear “why” message, not just “what”
```

## Documentation required per change

| Change type | Document to update |
|-------------|-------------------|
| New endpoint | `README.md` (endpoints table), OpenAPI auto |
| New UI page | `UI_PLAN.md` (page list) |
| DB schema | `migrations/NNNNN_*.sql` + `ARCHITECTURE.md` |
| New worker | `OPERATIONS.md` (Failed Jobs / DLQ section) |
| New configuration | `DEPLOY.md` (environment variables) |
| New architecture | `ARCHITECTURE.md` (decisions) |
| `platform` tool / assistant | [`PLATFORM_ASSISTANT.md`](PLATFORM_ASSISTANT.md) |

## How to add a platform tool

In-process tools (`tool_type=platform`) for the admin copilot or other agents. Guide and catalog: [`PLATFORM_ASSISTANT.md`](PLATFORM_ASSISTANT.md).

Summary:

1. Register `action` in `gratia-backend/internal/tools/platform/`.
2. Seed the `gm_*` tool in `fixtures/seed/dev-baseline.json` and binding in `agent_tools`.
3. Sync embedded boot catalog: `bash scripts/sync-platform-assistant-catalog.sh`.
4. Writes: admin + `confirm=true` + `audit.Record`.

The `gratia-assistant` agent is created/updated on every boot (`internal/platformassist`), not only with `make seed`.