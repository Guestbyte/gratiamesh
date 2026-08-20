# Plan de implementación: Workflows lineales + Sandboxes (custom tools)

**Estado:** diseño acordado (2026-06-01, revisión imágenes Docker)  
**Relacionado:** [`TODO.md`](../../PUBLIC_ROADMAP.md) (L6–7, L18, L33–37), [`STATUS.md`](../STATUS.md), [`DEPLOY.md`](DEPLOY.md), [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md)

Este documento fija decisiones de arquitectura acordadas en la iteración del plan. Es la **fuente de verdad** para implementación futura.

---

## 1. Objetivos

1. Permitir al admin definir **sandboxes** (manifest + despliegue en K8s/Docker) que ejecutan lógica propia en aislamiento, con ciclo de vida **long-running** (escuchan peticiones).
2. Toda comunicación de datos, consumo, seguridad y auditoría pasa por **endpoints de Gratia**; la sandbox solo recibe configuración vía **ENV** (y cuerpo de invoke proxied).
3. Ofrecer **workflows lineales** deterministas (sin LLM por defecto) que encadenan tools, sandboxes y opcionalmente agentes.
4. Unificar el **plano de control** en el monolito Go; el despliegue de contenedores es un módulo opcional (operator), no un segundo producto obligatorio.
5. Imagen API de producción: **`gratiamesh:latest` distroless** (sin shell). Deploy automático de sandboxes: tag opcional **`gratiamesh:operator`** o servicio Compose `gratia-operator` — nunca docker.sock en el pod API por defecto.

---

## 2. Modelo unificado: todo es una `Tool`

Extender `gratia.tools.tool_type` (hoy: `api`, `sql`, `rag`, `mcp`):

| `tool_type` | Rol | Ejecución |
|-------------|-----|-----------|
| `http`, `api`, `sql`, `transform`, `notify` | Builtins declarativos | In-process en monolito (`internal/tools/exec`) |
| `sandbox` | Custom logic en pod/container | Proxy Gratia → proceso listening |
| `workflow` | Secuencia lineal de otros tools/agentes | Motor `internal/workflow` (+ job async) |
| `agent` | Paso que delega a un agente | `agentrun.Run` (consume tokens; explícito) |
| `rag` | Búsqueda knowledge | Ya existe como builtin runtime |
| `mcp` | Llamada MCP externa | Fase posterior (cliente MCP) |

**Principio:** agentes, workflows y webhooks **no invocan sandboxes directamente**; invocan `POST /api/v1/tools/{tool_id}/invoke` (o el executor interno equivalente).

### 2.1 ¿Recurso CRUD `sandboxes` además de `tools`?

**Recomendación: sí, dos capas complementarias.**

| Capa | Tabla / recurso | Responsabilidad |
|------|-----------------|-----------------|
| **Operacional** | `gratia.sandboxes` (+ versiones) | Manifest, imagen, réplicas, estado deploy, health, URL interna, límites |
| **Lógica** | `gratia.tools` (`tool_type=sandbox`) | Nombre visible, JSON Schema in/out, capabilities, `sandbox_id` FK, asignación a agentes/workflows |

**Por qué no solo `tools`:** el ciclo de vida de deploy (running/stopped/failed, scale, rollout) y el CRUD de “qué hace el agente en chat” son concerns distintos. Una sandbox puede tener varias tools (versiones) o reutilizarse.

**Por qué no solo `sandboxes`:** workflows y agentes ya tienen `agent_tools`; reutilizar `tools` mantiene un solo registry de ejecutores.

```
sandboxes (deploy)  ──1:N──►  tools (tool_type=sandbox, sandbox_id)
                                    ▲
                                    │ steps[]
workflows (tool_type=workflow) ─────┤
agents (agent_tools) ───────────────┘
```

---

## 3. Sandbox: manifest, ciclo de vida y modo listening

### 3.1 Manifest (`sandbox.manifest.yaml`)

El admin crea/actualiza el manifest vía API (`POST /api/v1/sandboxes`) o sube archivo en UI.

```yaml
apiVersion: gratia.dev/v1
kind: Sandbox
metadata:
  name: pdf-transformer
  version: "1.2.0"
spec:
  runtime:
  image: registry.example/gratia-sandbox-pdf:1.2.0
  port: 8080
  health_path: /health
  mode: listening          # listening | batch (fase 2)
  replicas: 1              # K8s Deployment; Compose: 1 container
  resources:
    cpu: "500m"
    memory: "512Mi"
    timeout_seconds: 120   # por request proxied
  contract:
    input_schema: { ... }   # JSON Schema
    output_schema: { ... }
  capabilities:             # qué puede pedir vía API Gratia (ENV token)
    - knowledge:search
    - storage:write
    - http:get:allowlist
  env:
    static:
      LOG_LEVEL: info
    secrets:                  # resueltos por Gratia al deploy/invoke
      - name: WEBHOOK_SECRET
        ref: secret://org/default_webhook
  egress_allowlist:           # opcional NetworkPolicy hint
    - https://api.example.com
```

Validación al publicar: schema, capabilities permitidas, scan Trivy de imagen, deny tag `latest` en prod.

### 3.2 Ciclo de vida (long-running)

```mermaid
stateDiagram-v2
  [*] --> draft: create manifest
  draft --> deploying: deploy requested
  deploying --> running: health OK
  deploying --> failed: health timeout
  running --> stopping: stop/scale 0
  stopping --> stopped
  running --> upgrading: new version
  upgrading --> running: rollout OK
  failed --> deploying: retry
  stopped --> deploying: start
```

| Estado | Comportamiento |
|--------|----------------|
| `draft` | Solo manifest en DB; sin workload |
| `deploying` | Operator crea Deployment/Compose service |
| `running` | Pod escucha en `port`; Gratia registra `internal_base_url` |
| `stopped` | Scale 0 / container stop; tool invoke devuelve 503 controlado |
| `failed` | Rollout error; visible en UI + logs |

**Modo `listening` (v1):** el proceso sandbox expone `POST /run` (contrato estándar). Gratia **no** crea un Job por invocación; reutiliza el servicio vivo.

**Modo `batch` (fase 2, opcional):** Job efímero por invoke (mayor aislamiento, mayor latencia).

### 3.3 Contrato HTTP en la sandbox (dentro del cluster)

La sandbox implementa (lenguaje libre):

```
GET  /health     → 200
POST /run        → body: { "input": {...}, "run_context": { "run_id", "step_id", "invoker" } }
                 ← { "output": {...}, "artifacts": [...] }
                 ← 4xx/5xx + { "error": { "code", "message", "retryable" } }
```

La sandbox **no** expone este puerto al público. Solo la red interna cluster/compose.

---

## 4. Comunicación siempre detrás de Gratia (ENV + proxy)

### 4.1 Flujo de invoke

```mermaid
sequenceDiagram
  participant WH as Webhook/Agent/Workflow
  participant G as Gratia API monolith
  participant S as Sandbox pod listening
  participant R as Recursos Gratia

  WH->>G: POST /api/v1/tools/{id}/invoke
  G->>G: auth RBAC, quota, guardrails
  G->>G: mint capability JWT scoped
  G->>S: POST /run + headers (internal)
  Note over S: ENV GRATIA_API_BASE, GRATIA_CAPABILITY_TOKEN
  S->>G: GET/POST /api/v1/... (SDK)
  G->>R: knowledge, s3, etc.
  G-->>S: respuesta recurso
  S-->>G: output JSON
  G->>G: audit, usage_log
  G-->>WH: output redacted
```

### 4.2 Variables de entorno (inyectadas por Gratia)

| Variable | Cuándo | Contenido |
|----------|--------|-----------|
| `GRATIA_API_BASE` | Deploy + cada invoke | `http://gratia:8080` (interno) |
| `GRATIA_SANDBOX_ID` | Deploy | UUID sandbox |
| `GRATIA_TOOL_ID` | Deploy | UUID tool |
| `GRATIA_CAPABILITY_TOKEN` | **Por invoke** | JWT corto, claims = capabilities del manifest |
| `GRATIA_RUN_ID` | Por invoke | `workflow_run_id` o `tool_invoke_id` |
| `GRATIA_STEP_ID` | Por invoke | paso workflow (si aplica) |
| `GRATIA_INVOKER_USER_ID` | Por invoke | usuario o sistema |

Secrets del manifest (`secret://...`) se resuelven en el **controller al deploy** o en **invoke** (nunca en UI en claro).

### 4.3 Endpoints Gratia (plano de control)

| Método | Ruta | Uso |
|--------|------|-----|
| CRUD | `/api/v1/sandboxes` | Manifest, deploy, stop, status, logs tail |
| CRUD | `/api/v1/tools` | Incluye `sandbox`, `workflow`, builtins |
| POST | `/api/v1/sandboxes/{id}/deploy` | Aplica manifest → operator |
| POST | `/api/v1/sandboxes/{id}/stop` | Scale 0 |
| POST | `/api/v1/tools/{id}/invoke` | **Única entrada** para ejecutar sandbox tool |
| CRUD | `/api/v1/workflows` | Definición lineal (UI builder) |
| POST | `/api/v1/workflows/{id}/run` | Disparo manual |
| POST | `/api/v1/hooks/{trigger_id}` | Webhook → workflow tool o workflow id |
| GET | `/api/v1/workflow-runs/{id}` | Timeline de pasos |

SDK mínimo (`gratia-sdk`, Python/Go): wrapper sobre `GRATIA_API_BASE` + token; métodos `knowledge.search`, `storage.put`, etc.

---

## 5. Workflow lineal como `tool_type=workflow`

### 5.1 Dos representaciones, un motor

| Representación | Uso |
|----------------|-----|
| Tabla `gratia.workflows` | CRUD, UI constructor lineal, historial |
| Fila `gratia.tools` con `tool_type=workflow` y `config.workflow_id` | Referenciable en agentes y como paso de otro workflow |

Opcional: workflow **inline** en `tools.config.definition` para tools plantilla (presets).

### 5.2 Definición lineal (JSON v1)

```json
{
  "version": 1,
  "on_error": "stop",
  "steps": [
    {
      "id": "fetch",
      "tool_id": "uuid-http-downloader",
      "input": { "url": "{{ trigger.body.url }}" }
    },
    {
      "id": "transform",
      "tool_id": "uuid-sandbox-pdf",
      "input": { "bytes": "{{ steps.fetch.output.body_base64 }}" }
    },
    {
      "id": "notify",
      "tool_id": "uuid-notify-slack",
      "input": { "text": "{{ steps.transform.output.summary }}" }
    },
    {
      "id": "optional_summary",
      "tool_id": "uuid-agent-step",
      "input": { "agent_id": "...", "message": "Resume: {{ steps.transform.output.summary }}" }
    }
  ]
}
```

Plantillas: `{{ trigger.* }}`, `{{ steps.<id>.output.<path> }}` (motor seguro, sin código arbitrario).

### 5.3 Ejecución

1. Invoke de tool `workflow` o trigger webhook → `workflow_run` + `KindWorkflowRun` en `background_jobs`.
2. Worker recorre pasos; por cada paso llama al **mismo** `ToolExecutorRegistry` (builtin / sandbox proxy / nested workflow / agent).
3. Persistencia en `workflow_run_steps` para UI timeline.
4. **Sin LLM** salvo paso explícito `tool_type=agent`.

### 5.4 Workflow anidado

Un paso puede referenciar otra tool `workflow` (composición). Límite de profundidad configurable (p. ej. 3) para evitar loops.

---

## 6. Monolito unificado vs Tool Runner separado

### 6.1 Decisión revisada

| Componente | Ubicación |
|------------|-----------|
| CRUD sandboxes, tools, workflows | **Monolito** |
| Invoke gateway, JWT, quotas, audit | **Monolito** |
| Motor workflow + jobs | **Monolito** |
| Builtins (`http`, `sql`, …) | **Monolito** |
| Deploy K8s/Docker (operator) | **Módulo opcional** `internal/sandbox/operator` en el mismo repo; puede ser el **mismo binario** con build tag o proceso sidecar |

**No se requiere** un servicio `tool-runner` separado por defecto para OSS/PYME/educación.

### 6.2 Ventajas del monolito unificado

- Un solo despliegue (`make dev`, Helm chart existente).
- Invoke de sandbox = goroutine HTTP client + políticas en el mismo proceso (baja latencia).
- Auth JWT/cookies ya resueltos; no hay federación entre servicios.
- Alineado con “4 contenedores” del quickstart (añadir sandboxes como **servicios registrados**, no obligatoriamente generados por Gratia en v1).

### 6.3 Limitaciones si todo va en el monolito

| Limitación | Mitigación |
|------------|------------|
| Imagen **distroless** sin shell/Docker CLI | Operator de deploy **no** corre dentro del binario distroless de API; ver 6.4 |
| Contención CPU/RAM (invoke pesado vs API chat) | Rate limits por sandbox; timeouts; réplicas HPA del monolito; sandboxes en pods separados (carga aislada en el worker, no en API) |
| Blast radius si el monolito tiene credencial K8s admin | RBAC mínimo; operator con SA dedicado; modo `register-only` sin deploy automático |
| Escalar API y operator juntos | Perfil Helm: `gratia.operator.enabled=true` despliega Deployment operator aparte **mismo código**, distinto role |

### 6.4 Perfiles de despliegue

| Perfil | Quién despliega sandboxes | Caso |
|--------|---------------------------|------|
| **register-only** (OSS default) | Admin aplica manifiesto K8s/Compose manualmente; Gratia solo registra `internal_base_url` | Máxima simplicidad, sin credenciales cluster en Gratia |
| **operator-docker** (dev Compose) | Binario `gratia-operator` o contenedor con socket Docker montado | `make dev` local |
| **operator-k8s** (Enterprise) | Operator con client-go crea Deployment/Service | Plataforma IA gestionada |

En los tres perfiles, **invoke y datos pasan siempre por el monolito API**.

### 6.5 Cuándo sí tendría sentido un proceso separado

- Multi-tenant fuerte con miles de sandboxes y control plane sharded.
- Equipo distinto opera el data plane.
- Requisito de no tener ningún cliente K8s en el namespace de la API.

No es el target de la fase 1–2 de GratiaMesh v2.

### 6.6 Variante de imagen del monolito: distroless vs shell (Alpine/Debian slim)

Hoy el runtime de producción es [`gcr.io/distroless/static-debian12:nonroot`](Dockerfile) (~25–40 MB). La pregunta: ¿pasar el **mismo** contenedor API a una base con `/bin/sh`, `curl`, o incluso cliente `docker`/`kubectl` embebido?

**Recomendación de producto:** mantener **dos tags de imagen**, no sustituir distroless por defecto:

| Tag / variante | Base | Uso |
|----------------|------|-----|
| `gratiamesh:latest` (default) | distroless nonroot | API en prod, educación, PYME |
| `gratiamesh:operator` (opcional) | `debian:bookworm-slim` o `alpine` + nonroot | Solo nodos/Deployments con `GRATIA_SANDBOX_OPERATOR=docker\|k8s` |
| Compose dev | `gratia-backend/Dockerfile.dev` (ya Alpine) | Desarrollo local |

El **invoke proxy y workflows** no necesitan shell; solo el **deploy de sandboxes** podría beneficiarse de CLI.

#### Ventajas de imagen **con shell** (Alpine ~5–8 MB extra, Debian slim ~20–40 MB extra)

| Ventaja | Detalle |
|---------|---------|
| `docker` / `kubectl` en el mismo pod | Operator integrado sin segundo Deployment; `deploy` desde UI en compose/K8s simple |
| Debug operativo | `kubectl exec` + `sh` para inspeccionar red, DNS, certs, `wget` a sandboxes internas |
| Scripts de entrypoint | Hooks de arranque (migraciones auxiliares, wait-for-it) sin recompilar Go |
| Menos fricción en dev | Misma imagen en dev y “prod lite” para ONG que despliegan un solo VPS |
| Herramientas de red | `curl` para healthchecks ad hoc documentados en runbooks |

#### Desventajas de imagen **con shell** (frente a distroless)

| Desventaja | Detalle |
|------------|---------|
| **Superficie de ataque** | Si alguien logra RCE en la API (bug, dependencia), hay shell y utilidades para pivotar, exfiltrar, escanear red interna |
| **Tamaño y CVEs** | Más paquetes → más findings en Trivy; más parches de seguridad recurrentes |
| **Anti-patrón “docker in docker”** | Montar `/var/run/docker.sock` en el **mismo** pod que la API une el blast radius: quien compromete API controla el host de contenedores |
| **Privilegios** | Cliente Docker/K8s suele exigir RBAC amplio o grupo `docker`; difícil de justificar en CISO / segmento C |
| **Mezcla de roles** | API HTTP + orquestador de contenedores en un proceso: escalar réplicas API replica también “derecho a crear pods” |
| **No alinea con GTM** | Paridad y narrativa OSS (“binario mínimo ~25 MB”) se debilita |
| **Compliance** | Distroless es estándar en entornos regulados; shell facilita auditorías negativas si no está endurecido |

#### Qué **no** resuelve** cambiar a shell en el monolito API

- **Ejecutar código del admin** dentro del contenedor API sigue siendo inaceptable (no es sandbox; es el plano de control).
- El **proxy invoke** a sandboxes listening no necesita shell: solo `net/http` en Go.
- **Distroless no impide** operator: basta otro contenedor en el Pod (sidecar) o imagen `gratiamesh:operator` separada con el **mismo binario** y flags distintos.

#### Matriz de decisión

| Objetivo | Mejor opción |
|----------|----------------|
| Máxima seguridad prod | API **distroless** + sandboxes en pods aparte + operator opcional aparte |
| `make dev` con deploy automático de sandboxes | **Compose**: servicio `gratia-operator` (Alpine + socket Docker) o `Dockerfile.dev` |
| Un solo VPS ONG sin K8s | Imagen **slim** con operator **o** register-only + compose manual |
| Evitar socket Docker en API | **Nunca** montar docker.sock en el contenedor que sirve `/api/v1/*` |

#### Conclusión para el plan

- **No reemplazar** distroless por defecto en `gratiamesh:latest`.
- Si se quiere deploy integrado sin segundo servicio: build **`gratiamesh:operator`** (Debian slim, nonroot, sin shell interactivo en prod si se puede usar solo binarios estáticos `docker`/`kubectl` copiados desde builder).
- Fase 1 OSS sigue con **register-only**; la variante con shell es opt-in para integradores, no el camino feliz del quickstart educativo.

---

## 7. Esquema de datos (borrador migración `00020`)

```sql
-- Sandboxes (deploy / runtime)
CREATE TABLE gratia.sandboxes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    manifest JSONB NOT NULL,
    status TEXT NOT NULL DEFAULT 'draft'
        CHECK (status IN ('draft','deploying','running','stopping','stopped','failed','upgrading')),
    internal_base_url TEXT,          -- http://sandbox-pdf.default.svc:8080
    desired_replicas INT NOT NULL DEFAULT 1,
    last_deploy_error TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Workflows (definición UI)
CREATE TABLE gratia.workflows (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    definition JSONB NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE gratia.workflow_triggers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workflow_id UUID NOT NULL REFERENCES gratia.workflows(id) ON DELETE CASCADE,
    trigger_type TEXT NOT NULL CHECK (trigger_type IN ('webhook','cron','manual')),
    secret_hash TEXT,
    cron_expr TEXT,
    next_run_at TIMESTAMPTZ,
    enabled BOOLEAN NOT NULL DEFAULT true
);

CREATE TABLE gratia.workflow_runs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workflow_id UUID NOT NULL REFERENCES gratia.workflows(id),
    trigger_id UUID REFERENCES gratia.workflow_triggers(id),
    status TEXT NOT NULL DEFAULT 'pending',
    input JSONB NOT NULL DEFAULT '{}',
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ
);

CREATE TABLE gratia.workflow_run_steps (
    run_id UUID NOT NULL REFERENCES gratia.workflow_runs(id) ON DELETE CASCADE,
    step_id TEXT NOT NULL,
    tool_id UUID REFERENCES gratia.tools(id),
    status TEXT NOT NULL,
    input JSONB,
    output JSONB,
    error TEXT,
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    PRIMARY KEY (run_id, step_id)
);

CREATE TABLE gratia.tool_invocations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tool_id UUID NOT NULL REFERENCES gratia.tools(id),
    run_id UUID,                      -- workflow_run o null
    status TEXT NOT NULL,
    input JSONB,
    output JSONB,
    duration_ms INT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Extender tools
ALTER TABLE gratia.tools DROP CONSTRAINT IF EXISTS tools_tool_type_check;
ALTER TABLE gratia.tools ADD CONSTRAINT tools_tool_type_check
    CHECK (tool_type IN (
        'api','sql','rag','mcp',
        'http','transform','notify',
        'sandbox','workflow','agent'
    ));

ALTER TABLE gratia.tools ADD COLUMN IF NOT EXISTS sandbox_id UUID REFERENCES gratia.sandboxes(id);
ALTER TABLE gratia.tools ADD COLUMN IF NOT EXISTS workflow_id UUID REFERENCES gratia.workflows(id);
```

`background_jobs`: nuevo kind `WorkflowRun`.

---

## 8. Código: paquetes nuevos en monolito

```
internal/
  tools/
    registry.go          # ToolExecutor por tool_type
    exec/                # http, sql, transform, notify
    invoke.go            # InvokeTool(ctx, toolID, input) → audit
  sandbox/
    manifest.go          # validación YAML
    proxy.go             # POST internal /run + ENV headers
    operator/
      register.go        # register-only
      docker.go          # compose dev (build tag operator)
      k8s.go             # enterprise (build tag operator)
  workflow/
    executor.go
    template.go          # {{ trigger }}, {{ steps }}
  handlers/
    sandboxes.go
    tools_invoke.go
    workflows.go
    hooks.go
  jobs/
    worker_workflow_run.go
```

Conectar [`BuildToolset`](gratia-backend/internal/agentrun/tools.go) a `ListToolsForAgent` + executors (incl. `workflow` y `sandbox` vía invoke interno).

---

## 9. UI (constructor lineal)

Páginas sugeridas:

| Ruta | Contenido |
|------|-----------|
| `/sandboxes` | CRUD manifest, deploy/stop, estado, logs |
| `/tools` | Ampliar tipos; enlace a sandbox/workflow |
| `/workflows` | Lista ordenada de pasos (drag), triggers, runs timeline |

Patrón modal: `window.sofiaConfirm` (regla UI del repo).

---

## 10. Fases de implementación

### Fase 1 — Workflows + builtins (sin deploy automático)

- Migración tablas workflow + tool types.
- Builtins: `http`, `transform`, `notify`.
- `tool_type=workflow` + motor + UI workflows.
- Webhook hooks → workflow.
- Modo sandbox: **register-only** (admin pega `internal_base_url`).

**Criterio de éxito:** webhook → 3 pasos builtin → timeline en UI; 0 tokens.

### Fase 2 — Sandbox listening + proxy invoke

- CRUD `sandboxes` + manifest schema.
- `tool_type=sandbox` + `POST /tools/{id}/invoke`.
- ENV + capability JWT por invoke.
- SDK Python mínimo.
- UI sandboxes + ejemplo imagen reference en `examples/sandbox-python/`.

**Criterio de éxito:** sandbox running en compose; workflow llama sandbox; sandbox llama `knowledge/search` vía API Gratia.

### Fase 3 — Operator deploy

- Imagen **`gratiamesh:operator`** (`debian:bookworm-slim` + mismo binario, flags `GRATIA_SANDBOX_OPERATOR=docker|k8s`) o servicio Compose `gratia-operator` (socket Docker **solo** en ese servicio).
- `operator-docker` / `operator-k8s` en `internal/sandbox/operator` (build tags).
- Deploy/stop sandboxes desde UI (no sustituir `gratiamesh:latest` distroless).
- Trivy gate en publish de imágenes sandbox.
- Pasos `agent` en workflow; guardrails `tool_allowlist`.

### Fase 4 — Enterprise

- Cron triggers; `batch` mode; MCP step; métricas Prometheus por sandbox.

---

## 11. Seguridad (resumen)

- Sin credenciales PG/S3 en ENV de sandbox; solo `GRATIA_CAPABILITY_TOKEN`.
- Invoke público solo vía Gratia; NetworkPolicy sandbox → solo gratia-api + allowlist.
- Cuotas: invocaciones/min, CPU time, bytes in/out por sandbox y por org.
- Audit: `tool_invocations` + `usage_log` por paso workflow.
- Guardrails ([`GUARDRAILS_RULES.md`](GUARDRAILS_RULES.md)): allowlist de tool types por rol estudiante, etc.

---

## 12. Qué no hacer

- Ejecutar código del admin dentro del contenedor **API** (distroless o con shell).
- Montar **`/var/run/docker.sock`** en el pod/contenedor que sirve `/api/v1/*`.
- Sustituir **`gratiamesh:latest` distroless** por una imagen con shell como default de prod.
- Exponer puerto de sandbox a Internet.
- Usar agente `chain` como sustituto de workflow ETL.
- Servicio **tool-runner** obligatorio como segundo producto en fase 1.
- DAG visual en v1.

---

## 13. Referencias en código actual

| Archivo | Relevancia |
|---------|------------|
| [`migrations/00004_*.sql`](../gratia-backend/migrations/00004_data_retrievers_tools_jobs.sql) | `tools`, `background_jobs` |
| [`internal/jobs/runner.go`](../gratia-backend/internal/jobs/runner.go) | Patrón worker |
| [`internal/agentrun/tools.go`](../gratia-backend/internal/agentrun/tools.go) | Extender toolset |
| [`internal/handlers/tools.go`](../gratia-backend/internal/handlers/tools.go) | CRUD tools |

---

## 14. Decisiones cerradas (checklist)

- [x] Sandbox: recurso `sandboxes` + tool `tool_type=sandbox`
- [x] Modo v1: **listening** (Deployment), no Job por invoke
- [x] Comunicación: **solo vía API Gratia** + ENV
- [x] Workflow: recurso `workflows` + tool `tool_type=workflow`
- [x] Plano de control: **monolito unificado**; operator deploy opcional
- [x] UI: constructor **lineal**
- [x] Imágenes Docker: API **`gratiamesh:latest` distroless**; operator **`gratiamesh:operator`** opt-in; Fase 1 **register-only**
- [ ] Implementación código (pendiente)

---

## 15. Imágenes Docker (matriz de producto)

| Imagen / servicio | Base runtime | Expone API | Deploy sandboxes | Cuándo |
|-------------------|--------------|------------|------------------|--------|
| `gratiamesh:latest` | `distroless/static-debian12:nonroot` | Sí | No (solo proxy invoke) | Prod, educación, PYME |
| `gratiamesh:operator` | `debian:bookworm-slim` (nonroot) | Opcional / solo health | Sí (docker o k8s client) | Enterprise, VPS gestionado |
| `gratia-operator` (Compose) | Alpine o slim | No | Sí (socket en **este** servicio) | `make dev` con auto-deploy |
| `gratiamesh:dev` | `Dockerfile.dev` (Alpine + Air) | Sí | Manual / compose sidecar | Desarrollo local |

**Implementación pendiente en repo:**

- Mantener [`Dockerfile`](Dockerfile) stage 3 = distroless (sin cambios en Fase 1–2).
- Añadir `Dockerfile.operator` + target `make docker-build-operator` (Fase 3).
- Documentar en [`DEPLOY.md`](DEPLOY.md) y variables `GRATIA_SANDBOX_OPERATOR`, `GRATIA_SANDBOX_MODE=register-only|managed`.

**Anti-patrón explícito:** unificar API + docker.sock en una sola imagen “con shell” para prod — solo perfil documentado `all-in-one` para laboratorio/VPS sin requisitos compliance (fuera del quickstart OSS).

---

## 16. Mecanismo de aislamiento del sandbox (opciones A y B)

> Esta sección decide **cómo se ejecuta el código de usuario no confiable** dentro de la sandbox. Hay dos opciones viables para el stack Go de GratiaMesh; ambas usan Linux primitives, ninguna usa Docker-per-task ni Wasm.

### 16.1 Por qué no Docker-per-task ni WebAssembly

- **Docker-per-task**: 1-2s de overhead por task, riesgo de container escape, requiere Docker daemon (mala superficie en distroless). Dify lo descartó explícitamente (fuente: `dify.ai/blog/difysandbox-goes-open-source-secure-execution-of-code`).
- **WebAssembly (WASM)**: limitado, no soporta third-party deps fácilmente, ej. `numpy`, `pandas` no caben. Dify también lo descartó.
- **Kernel extensions (gVisor, Firecracker)**: config compleja, requiere sysadmin, no encaja con "single binary distroless" de GratiaMesh.

### 16.2 Opción A — Seccomp + chroot en proceso Go (recomendada para V1)

**Cómo se implementa en Go puro:**

```go
// internal/sandbox/exec.go
import (
    "syscall"
    "github.com/seccomp/libseccomp-golang"  // libseccomp-go wrapper
)

func RunPythonUntrusted(ctx context.Context, code string, stdin io.Reader) (stdout, stderr []byte, err error) {
    cmd := exec.CommandContext(ctx, "python3", "-c", code)
    cmd.Stdin = stdin
    cmd.SysProcAttr = &syscall.SysProcAttr{
        // chroot-like: Pdeathsig mata el proceso si el padre muere
        Pdeathsig:  syscall.SIGKILL,
        // NoNewPrivileges: no permite setuid
        NoNewPrivileges: true,
        // Cloneflags: NEWNS (mount namespace propio) + NEWPID (PID namespace)
        Cloneflags: syscall.CLONE_NEWNS | syscall.CLONE_NEWPID,
    }
    cmd.Env = []string{} // sin env vars del parent
    return cmd.CombinedOutput()
}
```

**Librería recomendada**: [`kelseyhightower/seccomp-go`](https://github.com/kelseyhightower/seccomp-go) (Apache-2.0). API para generar perfiles BPF y aplicarlos al proceso:

```go
// 1. Definir whitelist de syscalls (no blacklist)
allowed := []string{
    "read", "write", "open", "close", "fstat", "mmap", "mprotect",
    "brk", "rt_sigaction", "rt_sigprocmask", "ioctl", "access",
    "exit_group", "exit", "futex", "set_robust_list", "set_tid_address",
    "clock_gettime", "getrandom", "arch_prctl",
}
filter, _ := seccomp.NewFilter(seccomp.ActAllow)
for _, sc := range allowed {
    seccomp.ScmpSyscall(sc) // solo permitidos
}
// Aplicar al proceso antes de exec
seccomp.LoadFilter(filter)
```

**Por qué es la opción A** (recomendada V1):

| Ventaja | Detalle |
|---------|---------|
| **100% Go** | No suma runtimes, encaja con binario static-build |
| **Compatible con distroless** | No requiere Docker, no requiere qemu, no requiere K8s |
| **Probada en Dify** (mismo enfoque) | Seccomp + chroot-like + low-perm es exactamente lo que Dify Sandbox usa |
| **NoNewPrivileges + NEWPID + NEWNS** | Tres flags que combinados dan chroot-like + PID isolation + mount isolation, sin necesidad de ser root en el host (con CAP_SYS_ADMIN o vía user namespace) |
| **Auditable** | El perfil BPF es texto declarativo; se commitea en el repo, se revisa en PR |

**Limitaciones honestas de la opción A**:

- **No previene OOM**: un user code con `x = [0]*10**9` consume RAM hasta matar el host. Necesitas cgroup externo (systemd-run con MemoryMax) o monitoring + kill.
- **No previene infinite loop**: necesitas `exec.CommandContext` con `context.WithTimeout` (que ya tienes en `agentrun`).
- **No previene fork-bomb**: seccomp no lo evita. Se mitiga con PID namespace + cgroup PIDsMax.
- **No previene cryptomining**: monitoring externo (Prometheus + alerting de CPU).
- **No aisla la red**: si python hace `requests.get("http://internal-stripe")`, sale. Por eso necesitas Squid (ver §17).

### 16.3 Opción B — gVisor (runsc) en Kubernetes (para V2 enterprise)

**Qué es**: gVisor es una aplicación de Google (Apache-2.0) que intercepta syscalls de la aplicación y los traduce a llamadas al host kernel. Es un "user-space kernel" — la app cree que habla con el kernel, pero habla con gVisor. Reduce enormemente la superficie de ataque.

**Cómo se usa en K8s**:

```yaml
# sandbox-pod.yaml
apiVersion: v1
kind: Pod
metadata:
  name: user-code-runner
spec:
  runtimeClassName: gvisor  # <- activa runsc
  containers:
  - name: runner
    image: gratiamesh/sandbox-runner:v1
    resources:
      limits:
        memory: "512Mi"
        cpu: "1"
```

**Por qué es la opción B** (recomendada V2 enterprise):

| Ventaja | Detalle |
|---------|---------|
| **Más seguro que A** | syscalls interceptados, surface de ataque mínima |
| **Aislamiento de red built-in** | Las políticas de red K8s aplican igual |
| **Aislamiento de filesystem built-in** | Volume mounts por pod, no se ve nada del host |
| **Compliance-friendly** | SOC2/ISO27001 auditor lo prefiere (reconocido por auditores) |
| **Resource limits built-in** | memory/CPU/PIDs por pod, sin código extra |

**Limitaciones**:

- **Requiere K8s** (no funciona en `make dev` con Compose). Es V2 enterprise-only.
- **Overhead**: ~10-20% latencia en I/O intensive workloads (Python con pandas, etc.).
- **Más complejo de operar**: gVisor necesita configuración kernel-side, runsc como RuntimeClass, imagen sandbox custom.

### 16.4 Comparativa A vs B

| Criterio | Opción A (seccomp + chroot) | Opción B (gVisor en K8s) |
|----------|----------------------------|--------------------------|
| **Esfuerzo V1** | 4-6 semanas | 8-12 semanas (sin K8s) |
| **Runtime** | Go binary, sin runtime extra | K8s + runsc + RuntimeClass |
| **Seguridad** | medio-alto (4 capas: seccomp, chroot, NEWPID, NoNewPrivileges) | muy alto (gVisor intercepta syscalls) |
| **Operación** | simple (perfil BPF en repo) | media (necesita K8s cluster con gVisor) |
| **Auditoría** | media (no es standard) | alta (gVisor reconocido por auditores SOC2) |
| **Dev local** | funciona en `make dev` | NO funciona (necesita K8s) |
| **Coste de operación** | ~0 | suma K8s + runsc overhead |
| **Compliance ready** | necesita complementarse (Squid, cgroup) | listo out-of-the-box |
| **Idiomático en Go** | sí | necesita cliente K8s |

### 16.5 Recomendación

**V1 (Q1 2027)**: opción A (seccomp + chroot-like en Go) + Squid proxy (§17). Funciona en `make dev` y producción simple. Encaja con el principio "single binary".

**V2 (Q3 2027)**: opción B (gVisor) como alternativa para deployments enterprise en K8s. Se activa via `GRATIA_SANDBOX_MODE=gvisor` en env. A sigue siendo el default.

**Razón del doble approach**: A es el 80% del valor con 20% del esfuerzo, B es el 20% del valor restante con 80% del esfuerzo (y solo aporta si ya tienes K8s). Mantener ambas opciones es lo correcto: A para dev/prod simple, B para enterprise K8s.

### 16.6 Plan de implementación V1 (4-6 semanas)

| Semana | Tarea |
|--------|-------|
| 1 | Añadir `internal/sandbox/exec.go` con `RunPythonUntrusted` + tests con código benigno y malicioso |
| 1 | Perfil seccomp en `internal/sandbox/profile.go` con whitelist de syscalls (revisar con `strace` qué necesita Python 3.11) |
| 2 | Worker `internal/jobs/worker_sandbox_run.go` que encola ejecuciones async (usa `background_jobs` ya existente) |
| 2 | Auditoría: capturar stdout/stderr + exit code + walltime + max RSS → tabla `sandbox_run_log` |
| 3 | cgroup enforcement: integrar con `systemd-run --scope --property=MemoryMax=512M` (Linux-only) o fallback timeout+kill si no hay systemd |
| 3 | Timeout enforcement: `context.WithTimeout` con cancelación que mata el proceso |
| 4 | Endpoint `POST /api/v1/sandbox/run` con auth (admin o user con scope `sandbox:run`) |
| 4 | Tests E2E: benigno OK, `os.system('rm -rf /')` bloqueado por seccomp, infinite loop matado por timeout, OOM matado por cgroup |
| 5 | Squid proxy configurado (§17) + tests de outbound bloqueado vs permitido |
| 5 | UI admin `/admin/sandbox` con log de ejecuciones, métricas, kill switch |
| 6 | Documentación OPERATIONS.md, SECURITY.md, README |

**Entregable V1**: 1 PR (`feat/sandbox-v1`) con todo lo anterior + tests pasando + docs actualizados.

---

## 17. SSRF Proxy (Squid) — configuración detallada

> Esta sección documenta la **configuración concreta de Squid** que se usaría para filtrar las salidas de red desde el sandbox y desde los tools HTTP de usuario. Reutiliza la imagen OSS `ubuntu/squid` que Dify ya mantiene (Apache-2.0).

### 17.1 Cuándo se usa (matriz de casos de uso)

| Caso de uso en GratiaMesh | ¿Necesita Squid? | Por qué |
|---------------------------|-------------------|---------|
| **Sandbox user code** (Python/Go ejecutado) | ✅ **SÍ** | El user code puede hacer `requests.get("http://internal-stripe")`. Riesgo de exfiltración o ataque lateral. |
| **Knowledge URL fetch** (`source_type=url`) | ✅ **SÍ** | El admin configura una URL válida pero un user puede meter otra vía mutation. Riesgo medio. |
| **Tool HTTP genérico** (`tool_type=http`) | ✅ **SÍ** | Igual al sandbox: el body del tool puede llevar URLs arbitrarias. |
| **Bifrost LLM calls** | ❌ NO | Bifrost es tu servicio interno, no user-controlled. Añadir Squid añade 5ms de latencia por nada. |
| **SeaweedFS S3 calls** | ❌ NO | Endpoint fijo en config (`S3_ENDPOINT`). Sin riesgo. |
| **Tika extraction** | ❌ NO | Tika recibe paths internos (`http://tika:9998`), no URLs de user. |
| **Tool MCP server externo** (no interno) | ✅ **SÍ** | Es outbound, debe pasar por el filtro. |
| **Tool MCP server interno** (en mismo K8s namespace) | ❌ NO | Está en red privada, no alcanza internet. |

**Regla operativa**: Squid se activa **solo cuando el tool/sandbox se ejecuta**, no es un sidecar global. La conexión se establece on-demand, se cierra al terminar.

### 17.2 Configuración Squid (squid.conf)

Esta es la configuración mínima viable, basada en el `ssrf_proxy` de Dify pero adaptada a GratiaMesh:

```squid.conf
# /etc/squid/squid.conf
# === Configuración base ===
http_port 3128
visible_hostname gratia-squid
coredump_dir /var/cache/squid

# === ACL: rangos privados y de loopback (denegados por defecto) ===
acl local_dst dst 127.0.0.0/8
acl local_dst dst 0.0.0.0/8
acl local_dst dst 10.0.0.0/8
acl local_dst dst 172.16.0.0/12
acl local_dst dst 192.168.0.0/16
acl linklocal dst 169.254.0.0/16
acl multicast dst 224.0.0.0/4
acl ssrf_rfc1918 dst 100.64.0.0/10  # CGNAT
acl ssrf_metadata dst 169.254.169.254/32  # AWS/GCP metadata
acl ssrf_metadata dst metadata.google.internal/32
acl ssrf_metadata dst 169.254.170.2/32  # ECS task metadata
acl ssrf_metadata dst fd00:ec2::254/128  # AWS IPv6 metadata

# === Whitelist configurable (lo que el admin permite) ===
acl allowed_sites dstdomain "/etc/squid/allowed_domains.txt"
acl allowed_sites_regex url_regex -i "^https?://[a-z0-9.-]+\.example\.com/"

# === Reglas de acceso ===
# 1. Deny metadata services (CRÍTICO)
http_access deny ssrf_metadata

# 2. Deny rangos privados
http_access deny local_dst
http_access deny linklocal
http_access deny multicast
http_access deny ssrf_rfc1918

# 3. Allow whitelist explícita
http_access allow allowed_sites
http_access allow allowed_sites_regex

# 4. Deny todo lo demás (default deny)
http_access deny all

# === Logging estructurado (formato que podemos parsear) ===
logformat gratia_squid %ts.%03tu %6tr %>a %Ss/%03>Hs %<st %rm %ru %rp %shim %<A "%{User-Agent}>h" %mt
access_log stdio:/var/log/squid/access.log gratia_squid
cache_log stdio:/var/log/squid/cache.log
logfile_daemon /usr/lib/squid/logfile-daemon
pid_filename /var/run/squid.pid

# === Seguridad ===
forwarded_for transparent  # NO reescribe X-Forwarded-For (lo controlamos en Go)
via off
reply_header_access Via deny all
reply_header_access X-Cache deny all
reply_header_access X-Cache-Lookup deny all
```

### 17.3 Whitelist configurable (`/etc/squid/allowed_domains.txt`)

Un fichero de texto plano, una entry por línea. Lo monta el operador via ConfigMap (K8s) o bind mount (Compose):

```
# Allowed domains for SSRF proxy
# Format: one domain per line. Comments start with #.

# LLM provider APIs
api.openai.com
api.anthropic.com
generativelanguage.googleapis.com

# Knowledge sources (admin-configured)
docs.acme-corp.com
wiki.acme-corp.com

# Knowledge public (Dify-style)
en.wikipedia.org
*.wikipedia.org
```

### 17.4 Integración con Go (cliente Squid)

```go
// internal/sandbox/squid_client.go
import (
    "net/http"
    "net/url"
)

func NewSquidAwareClient(squidURL string) *http.Client {
    proxyURL, _ := url.Parse(squidURL) // http://squid:3128
    transport := &http.Transport{
        Proxy: http.ProxyURL(proxyURL),
        // timeouts cortos para evitar que el sandbox cuelgue
        ResponseHeaderTimeout: 30 * time.Second,
        IdleConnTimeout:       10 * time.Second,
    }
    return &http.Client{Transport: transport}
}

// Uso:
client := sandbox.NewSquidAwareClient("http://squid:3128")
req, _ := http.NewRequest("GET", "https://api.openai.com/v1/models", nil)
resp, err := client.Do(req)
```

### 17.5 Docker Compose (dev)

```yaml
# docker-compose.yml (añadir)
services:
  squid:
    image: ubuntu/squid:5.5-24.04
    container_name: gratia-squid
    restart: unless-stopped
    ports:
      - "3128:3128"   # NO expuesto fuera de la red Docker en prod
    volumes:
      - ./.docker-volumes/squid/squid.conf:/etc/squid/squid.conf:ro
      - ./.docker-volumes/squid/allowed_domains.txt:/etc/squid/allowed_domains.txt:ro
      - ./.docker-volumes/squid/logs:/var/log/squid
    healthcheck:
      test: ["CMD", "squid", "-k", "check"]
      interval: 30s
      timeout: 10s
      retries: 3
```

### 17.6 Plan de implementación

| Semana | Tarea |
|--------|-------|
| 1 | Crear `docker/squid/squid.conf` + `allowed_domains.txt` (ambos con valores por defecto sensatos) |
| 1 | Añadir servicio `squid` a `docker-compose.yml` + `make squid-restart` target |
| 2 | `internal/sandbox/squid_client.go` con timeout + retry logic |
| 2 | Tests: `requests.get("http://localhost:5432")` bloqueado, `https://api.openai.com` permitido |
| 2 | Métrica `gratia_squid_blocked_total{reason=...}` en Prometheus |
| 3 | Auditoría: log cada request con `tool_id`, `user_id`, `sandbox_id`, URL destino (allow/deny) |
| 3 | UI admin: `/admin/squid` con métricas + log de los últimos bloqueos + allowlist editor |

### 17.7 Riesgos y mitigaciones

| Riesgo | Mitigación |
|--------|-----------|
| **Falso positivo**: el sandbox no puede hacer un GET legítimo a `api.openai.com` | Whitelist editable + log permite auditar y ajustar |
| **Performance**: Squid añade ~5-20ms latencia | Conexión on-demand (no persistente), HTTP/2 keep-alive |
| **Squid se cae**: tools no pueden hacer outbound | Healthcheck + retry; degraded mode: log error y seguir (no fallar el tool) |
| **Operador pone whitelist demasiado permisiva** | Documentación + default seguro + audit log de cambios al fichero |
| **Bypass via DNS rebinding** (user pasa `attacker.com` que resuelve a `127.0.0.1`) | Squid debe resolver el dominio en el momento de la request (no antes) — opción `dns_defendants on` + usar `dns_v4_first on` |

### 17.8 Anti-patrones explícitos

- **NO usar Squid como sidecar global** (afecta a Bifrost, Tika, SeaweedFS sin necesidad). Activar solo on-demand.
- **NO usar `acl all src all` con `http_access allow all`** (bypass total).
- **NO deshabilitar el logging** (sin audit, el Squid no sirve para nada).
- **NO usar la misma imagen `ubuntu/squid` para dev y prod** con la misma config. Dev puede ser permisivo, prod debe ser estricta.

