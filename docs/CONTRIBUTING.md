# Guía de Contribución

> GratiaMesh v2 — Cómo añadir nuevas funcionalidades

## Open Source y licencia

- **GratiaMesh Core** se distribuye bajo [Apache-2.0](../LICENSE).
- Estrategia **Open Core** (Core vs Enterprise): [OPEN_SOURCE_STRATEGY.md](OPEN_SOURCE_STRATEGY.md).
- Vulnerabilidades: [SECURITY.md](../SECURITY.md) (no abrir issues públicos para CVEs).

### Developer Certificate of Origin (DCO)

Al contribuir, certificas que tienes derecho a enviar el cambio bajo Apache-2.0. En cada commit incluye un sign-off:

```text
Signed-off-by: Nombre Apellido <email@ejemplo.com>
```

Puedes añadirlo con `git commit -s`.

Etiquetas sugeridas en PRs/issues: `core` (OSS) o `enterprise` (licencia comercial).

## Entorno de desarrollo local

El entorno recomendado es **k3s-dev** (`deploy/k3s-dev/`). Sustituye docker-compose.

```bash
cp .env.example .env
cd deploy/k3s-dev
make install                  # k3s (primera vez)
make mkcert-generate && make hosts-add
make dev                      # chart + air + bind-mount gratia-backend/
make seed                     # opcional: LLMs, knowledge, agentes demo
```

| URL | Uso |
|-----|-----|
| https://gratiamesh.local | API + UI |
| https://gratiamesh.local/v1 | OpenAI-compatible (Bearer `sl_*`) |
| https://gratiamesh.local/docs | Swagger |

**Hot reload backend:** editar `.go` en `gratia-backend/` — air en el pod recompila (~2–5 s).

**Hot reload UI:** `make frontend-embed` en la raíz (sincroniza Astro → `go:embed` → air rebuild). Requiere **Node ≥ 22.12**.

**Tests Go desde host:**

```bash
# Terminal 1
cd deploy/k3s-dev && make port-forward-postgres

# Terminal 2
DATABASE_URL='postgres://gratiamesh:gratiamesh@localhost:5432/gratiamesh?sslmode=disable&search_path=gratia,public' make test
```

**E2E:** `make port-forward-api` (k3s-dev) + `make frontend-embed test-e2e`.

Guía completa: [`deploy/k3s-dev/README.md`](../deploy/k3s-dev/README.md).

## Filosofía: plataforma unificada

GratiaMesh es un **monorepo Go** con despliegue por roles (`GRATIA_ROLE=api|worker`):

- **Pods api** — HTTP público, UI embebida (`embed.FS`), chat SSE
- **Pods worker** — `background_jobs`, ingest knowledge, reconciles
- **Sandboxes MCP** — pods aislados; invoke siempre vía la plataforma (auditoría, RBAC, cuotas)

Principios de simplicidad operativa (sin microservicios desacoplados para el core):

- **Cero Redis** (cache in-process con ristretto; cola en PostgreSQL)
- **Zero WebSocket** (SSE nativo para streaming)
- **Frontend estático** embebido en la imagen api

## Cómo añadir un Endpoint HTTP

### 1. Handler Go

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

// MyFeatureHandler implementa la lógica de negocio.
func MyFeatureHandler(queries *db.Queries) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        var req MyFeatureRequest
        if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
            http.Error(w, `{"error":"Invalid request"}`, http.StatusBadRequest)
            return
        }
        
        // Lógica de negocio aquí
        // NUNCA importar pgx, repository o db desde internal/agents
        
        w.Header().Set("Content-Type", "application/json")
        _ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
    }
}
```

### 2. Registrar en Router

```go
// internal/server/server.go
s.registerRoute(http.MethodPost, "/api/v1/my-feature", 
    withAuth(http.HandlerFunc(handlers.MyFeatureHandler(queries))), 
    &docs.Route{
        Summary:     "Mi nueva feature",
        Description: "Descripción breve.",
        OperationID: "myFeature",
        Tags:        []string{"Features"},
        RequestBody: &docs.RequestBody{
            Description: "Payload",
            Required:    true,
            Value:       &handlers.MyFeatureRequest{},
        },
        Responses: map[int]docs.Response{
            http.StatusOK:         {Description: "Éxito", Value: docs.GenericObject()},
            http.StatusUnauthorized: {Description: "Sin auth", Value: docs.ErrorSchema()},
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

### 4. Abrir PR con checklist

- [ ] Código compila (`go build ./...`)
- [ ] Tests unitarios pasan (`go test ./internal/handlers/...`)
- [ ] Lint limpio (`go vet`, `staticcheck`, `golangci-lint run`)
- [ ] Documentación OpenAPI actualizada (se registra automáticamente con `docs.Route`)
- [ ] Si cambió schema: migración Goose nueva
- [ ] Si cambió queries: `sqlc generate` ejecutado
- [ ] Boundary check: `go list -deps ./internal/agents/... | grep -vE 'memory' | grep -E 'pgx|sqlc|internal/db|internal/repository'` → vacío

### Convención PUT vs PATCH

GratiaMesh **no** trata todo `PUT` como reemplazo total al estilo RFC 7231 puro. Al añadir o cambiar mutaciones HTTP, sigue esta tabla:

| Método | Uso canónico | Ejemplo |
|--------|--------------|---------|
| `PUT` de **colección** | Replace del set completo | `/agents/{id}/tools`, `/users/{id}/roles`, `/rbac/groups/{id}/members` |
| `PUT` de **recurso** | Merge parcial vía pointers / `omitempty` en el request (`*string`, `json.RawMessage`, flags `Set`). Campo omitido = no-op | `/agents/{id}`, `/knowledge/{id}`, `/llm/{id}` |
| `PATCH` | Sparse update explícito (pocos campos) | `/app-settings`, `/chat/sessions/{id}`, `/rbac/roles/{id}`, `/webhooks/triggers/{id}` |

Reglas:

- No uses `PUT` para “cambiar un solo campo” si el handler ya tiene (o debería tener) un `PATCH` dedicado.
- En `PUT` de recurso, **no** pongas a `null` campos que el cliente omitió: carga el estado actual y aplica solo lo enviado (ver `buildUpdateAgentParams`, `UpdateKnowledgeRequest`).
- La Consola suele enviar el form completo en `PUT`; los clientes parciales (CLI, tools `platform`, scripts) dependen del merge.
- **No** hay `ETag` / `If-Match` en CRUD admin hoy (single-tenant). Concurrencia de definición (import/GitOps) se resuelve en el flujo de import, no con headers HTTP genéricos.
- Idempotencia de **efecto** (retries que no deben duplicar trabajo) va en la cola: `jobqueue.EnqueueOpts.DedupeKey` (ver abajo), no en `Idempotency-Key` genérico de CRUD creates.
- Excepción Function URL: `POST /api/v1/t/{id}` acepta `Idempotency-Key` opcional (cache 24h; ver `PLAN_TOOL_EXTERNAL_ACCESS.md`).

## Cómo añadir un background job worker

La cola operativa es PostgreSQL (`gratia.background_jobs`), no River. Ver [`docs/BACKGROUND_JOBS_QUEUE_PLAN.md`](BACKGROUND_JOBS_QUEUE_PLAN.md) y [`docs/PLAN_JOB_DEDUPE.md`](PLAN_JOB_DEDUPE.md).

### 1. Definir el worker

```go
// internal/jobs/worker_my_job.go
package jobs

import "context"

type MyJobWorker struct {
    Queries *db.Queries
}

func (w *MyJobWorker) Work(ctx context.Context, job *Job) error {
    // Errores permanentes: return fmt.Errorf("%w: ...", ErrPermanent, err)
    return nil
}
```

### 2. Registrar el kind y el switch del runner

- Añadir constante en `internal/jobs/workers.go`.
- Añadir case en `workerFor` en `internal/jobs/runner.go`.

### 3. Encolar

```go
err := jobs.Enqueue(ctx, queries, jobs.KindMyJob, args, maxAttempts)
```

Prioridad por defecto según kind en `internal/jobqueue/priority.go` (re-export vía `jobs`).

Si el mismo trabajo lógico puede encolarse dos veces (retry admin + schedule, webhook re-emit, extract del mismo chunk), usa dedupe:

```go
err := jobs.EnqueueWithOpts(ctx, queries, jobs.KindMyJob, args, maxAttempts, jobqueue.EnqueueOpts{
    DedupeKey: "myjob:" + resourceID.String(), // collapsa mientras pending|running
})
```

`DedupeKey` vacío = comportamiento legacy (siempre inserta). Conflicto = no-op (`ID == 0`), no error. Call sites de referencia: webhooks (`webhook:{delivery_id}`), S3 sync (`s3:{knowledge_id}:{phase}`), extract (`extract:{graph}:{chunk}`).

## Cómo añadir una Página Astro

### 1. Crear archivo `.astro`

```astro
---
// src/pages/my-page.astro
import BaseLayout from '../layouts/BaseLayout.astro';
export const prerender = true;
---

<BaseLayout title="My Page" activeNav="my-page">
  <h2 class="text-2xl font-bold">Mi Página</h2>
  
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

### 2. Añadir al sidebar (si aplica)

```astro
<!-- BaseLayout.astro -->
<nav class="gm-sidebar">
  <a href="/" class="gm-sidebar__link">Dashboard</a>
  <a href="/my-page" class="gm-sidebar__link">Mi Página</a>
  <!-- ... -->
</nav>
```

### 3. Build y verificar

```bash
cd gratia-frontend
npm run build
cd ../gratia-backend
go build ./...
# Verificar que web/dist/ contiene my-page/index.html
```

### 4. Test E2E con Playwright

```typescript
// e2e/my-page.spec.ts
import { test, expect } from '@playwright/test';

test.use({ storageState: 'e2e/.auth/user.json' });

test('loads my page', async ({ page }) => {
  await page.goto('/my-page');
  await expect(page.locator('h2')).toContainText('Mi Página');
  await expect(page.locator('#content')).toBeVisible();
});
```

## Cómo añadir un Agente Eino

### Regla de Oro

Los grafos en `internal/agents/*` **NO importan** `pgx`, `sqlc`, `internal/db`, `internal/repository`. Usan interfaces canónicas.

### 1. Definir el Grafo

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
    Retriever retrieval.Retriever  // Interfaz, no implementación concreta
    Model     model.ChatModel      // Interfaz
}

func NewMyAgent(cfg MyAgentConfig) (*compose.Graph, error) {
    // Construir DAG con eino compose
    // Usar cfg.Retriever y cfg.Model (interfaces)
}
```

### 2. Implementar Adapters

```go
// internal/retrieval/eino_adapter.go
// ÚNICO lugar que cruza el boundary agentes/persistencia
```

### 3. Tests con Mocks

```go
// internal/agents/my_agent_test.go
// Mockear retriever.Retriever y model.ChatModel
// NO usar PostgreSQL real en tests de agentes
```

## Convenciones de Código

### Go
- Errores: `fmt.Errorf("contexto: %w", err)`
- `context.Context` siempre como primer parámetro
- Sin panics fuera de `init()` y boundaries asincrónicos
- Interfaces en paquetes que las consumen, no en paquetes que las implementan

### SQL
- CRUD va en `queries/*.sql` (sqlc genera código)
- **NUNCA** operadores vectoriales (`<=>`, `<->`, `<#>`) en `queries/*.sql`
- Vectoriales van en `internal/repository/vectorrepo/` con pgx puro
- Migraciones: `goose`, formato `00001_descripcion.sql`

### Astro
- Vanilla JS inline con `<script is:inline>`
- Sin React en cliente; layout con Astro + **Tailwind CSS v4** (`@tailwindcss/vite`)
- `prerender = true` en todas las páginas
- Estilos: `src/styles/global.css` + `src/lib/gratia-theme.css` + `src/lib/gratia-layout.css`
- Componentes reutilizables en `src/components/ui/` y `src/components/layout/`
- Confirmaciones: `window.sofiaConfirm()` → `#app-confirm-ok` / `#app-confirm-cancel`

## Flujo de Trabajo Recomendado

```
1. Planificar: ¿Requiere migración? ¿sqlc generate? ¿Cruza boundary?
2. Implementar backend (handler → tests)
3. Implementar frontend (página Astro)
4. Ejecutar tests: go test + Playwright
5. Verificar boundary: go list -deps
6. Documentar: actualizar STATUS.md + README.md
7. Commit: mensaje claro del "por qué", no del "qué"
```

## Documentación Requerida para Cada Cambio

| Tipo de Cambio | Documento a Actualizar |
|----------------|----------------------|
| Nuevo endpoint | `README.md` (tabla de endpoints), OpenAPI auto |
| Nueva página UI | `UI_PLAN.md` (lista de páginas) |
| Schema DB | `migrations/NNNNN_*.sql` + `ARCHITECTURE.md` |
| Worker nuevo | `OPERATIONS.md` (sección Failed Jobs / DLQ) |
| Configuración nueva | `DEPLOY.md` (variables de entorno) |
| Arquitectura nueva | `ARCHITECTURE.md` (decisiones) |
| Tool `platform` / assistant | [`PLATFORM_ASSISTANT.md`](PLATFORM_ASSISTANT.md) |

## Cómo añadir una tool de plataforma

Tools in-process (`tool_type=platform`) para el copiloto admin u otros agentes. Guía y catálogo: [`PLATFORM_ASSISTANT.md`](PLATFORM_ASSISTANT.md).

Resumen:

1. Registrar `action` en `gratia-backend/internal/tools/platform/`.
2. Sembrar la tool `gm_*` en `fixtures/seed/dev-baseline.json` y el binding en `agent_tools`.
3. Sincronizar el catálogo embebido de boot: `bash scripts/sync-platform-assistant-catalog.sh`.
4. Escrituras: admin + `confirm=true` + `audit.Record`.

El agente `gratia-assistant` se crea/actualiza en cada arranque (`internal/platformassist`), no solo con `make seed`.
