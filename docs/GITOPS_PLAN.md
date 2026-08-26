# GITOPS_PLAN.md — Backup declarativo + Sync remoto para GratiaMesh

> **Estado:** Análisis previo (sin código). **MVP de producto actualizado en**
> [`CONFIG_IMPORT_EXPORT_PLAN.md`](CONFIG_IMPORT_EXPORT_PLAN.md) (2026-08-26):
> UI selectiva, S3, schedule, secretos **A (omit) \| C (passphrase)** para
> replicar entornos/marcas. Este doc sigue siendo referencia para GitOps Fase 2+;
> no usar la política “solo `${ENV}`” del §4.1 como decisión de MVP.
>
> **Fecha:** 2026-07-02 (anexo schema ~00029; ver plan nuevo para catálogo ~00052+).
> **Autor (sesión):** Hermes · análisis técnico, no implementación.
> **Inspiración:** ArgoCD / Helmfile / Kustomize / Config Sync.
> **Trigger:** Idea de Fernando — "que el sistema vuelque su config a un repo git y pueda hacer pull/sync tipo ArgoCD".

---

## TL;DR — Recomendación

**Construir la opción C (híbrido) en dos fases:**

1. **Fase 1 (~2 semanas): Export/Import discreto estilo Helmfile.** `GET /api/v1/export?scope=...` vuelca el estado como bundle versionado (JSON+YAML) + `POST /api/v1/import` aplica un manifest con dry-run, idempotencia y plan de cambios. Resuelve el item P2 de TODO.md y desbloquea la importación real de los `presets/*/manifest.yaml` que ya existen pero se aplican a mano. Es el 80% del valor con el 20% del riesgo.
2. **Fase 2 (~3-4 semanas, opcional y diferida): Reconciliación continua estilo ArgoCD.** Polling/webhook de un repo "desired state" + diff contra DB + sync con prune, drift detection y locks. **Solo si la Fase 1 demuestra tracción** (usuarios reales usándolo).

**Por qué NO empezar por A (GitOps completo):**
- GratiaMesh es un monolito single-tenant con 1 operador humano (tú) por despliegue. ArgoCD se justifica cuando hay N clusters/Multi-tenant/N ingenieros haciendo cambios concurrentes. Aquí el conflicto "git vs DB" es 1 persona editando cosas distintas en momentos distintos — un snapshot discreto lo resuelve.
- Reconciliación continua introduce problemas reales que no tienes: race conditions UI↔git, decisiones de "quién gana" cuando ambos divergen, partial sync, locks distribuidos, undo de operaciones peligrosas. **Es el camino a tener un ArgoCD interno de 3000 LOC que solo tú entiendes.** Tu yo del futuro te lo agradecerá si evitas esto en Fase 1.
- El proyecto está maduro (29 migraciones, 1.28 MB knowledge graph, ~1.6k nodos analizados) — meter un reconciler antes de que el import/export esté validado por uso real es añadir una capa de indirección sobre cimientos que aún no se han usado.

**Por qué NO quedarse solo en B (export/import sin git):**
- Pierde el "versionado externo" que hace el patrón útil. Sin git, es backup+restore manual, no GitOps.
- El acoplamiento git puede meterse tarde sin romper la API: `bundle://path/to/export.tar.gz` y `git://repo@ref#path` son ambos casos del mismo `POST /import`. **Diseñar Fase 1 con ese union type desde el día 1.**

**Lo que SÍ está maduro ya y reduce el coste:**
- `presets/education/tutor-with-citations/manifest.yaml` ya define la forma del bundle (componentes tipados: agents, guardrails, skills, knowledge). No partimos de cero — **el contrato del bundle ya está medio decidido por los presets**, solo hay que formalizarlo.
- `knowledgesvc` ya hace `git clone + sync` (migración 00018, `gitconfig.go`, `gitsync.go`). El patrón de "git remoto como fuente de contenido" ya existe — la idea de Fernando es **extender ese mismo patrón a la configuración**, no inventar infraestructura nueva.
- `fixtures/seed/dev-baseline.json` es prácticamente un export/import implícito (12 KB, schema_version 1, incluye LLMs y agentes). La idea es **promocionar ese formato de "test fixture" a "production bundle"**.

---

## 1. Contexto y motivación

### 1.1. La idea (literal)

> "Que el sistema pueda generar un backup o dump de sus configuraciones en formato JSON (o otro formato que convenga) y que persista en un git remoto. Y que pueda usar ese 'estado' remoto para hacer sync con lo que tiene en el sistema actual. Como en ArgoCD, que lee en remoto como debe de estar configurado el sistema y que haga actualizaciones remotas y/o locales del estado (agentes, skills, usuarios, knowledges, etc.)."

### 1.2. Estado actual en GratiaMesh (2026-07-02)

| Componente | Persistencia | Ya es "declarativo"? | Comentario |
|---|---|---|---|
| `gratia.users` | DB (sqlc) | ❌ imperativo (argon2id hash) | Out of scope del bundle (secrets) |
| `gratia.api_keys` | DB | ❌ secretos | Out of scope |
| `gratia.app_settings` (singleton) | DB | ✅ schema_version existe | **Incluir** — config global del sistema |
| `gratia.llm_providers` | DB | ✅ reconciler ya existe (Bifrost) | **NO incluir** — ciclo de vida atado al reconciler Bifrost (ver Anexo A) |
| `gratia.llms` | DB | ✅ schema_version existe | **Incluir** — modelos concretos con env-var refs para api_key |
| `gratia.agents` | DB | ✅ schema_version existe | **Incluir** — núcleo del bundle |
| `gratia.knowledge` (config) | DB | 🟡 parcial (source_type, git_*) | **Incluir** — config, NO chunks ni embeddings |
| `gratia.knowledge_chunks` | DB | ❌ derivado (Tika+embed) | **NO incluir** — se regenera |
| `gratia.chunk_embeddings` | DB | ❌ derivado | **NO incluir** — vector store |
| Guardrails (P0 motor) | DB (nuevo) | 🟡 schema en YAML | **Incluir cuando motor esté listo** |
| `presets/*/skills.*.md` | filesystem | ✅ archivos `.md` | **Incluir** — referenciados por path o inline |
| `presets/*/agent.*.yaml` | filesystem | ✅ YAML | **Incluir** — base del bundle |
| `presets/*/manifest.yaml` | filesystem | ✅ schema v1 | **Incluir** — la "root" del bundle |
| `fixtures/seed/dev-baseline.json` | filesystem | ✅ schema_version 1 | **Reutilizar formato** |

**Conclusión:** el 80% de lo importante ya es declarativo o se vuelve declarativo trivialmente. El bundle natural cubre: `app_settings`, `llms` (con env-var refs para api_key), `agents`, `knowledge` (config, sin chunks/embeddings), `guardrails` (cuando el motor exista), `skills` (markdown files), `manifest.yaml` (raíz).

**Lo que queda fuera del bundle (intencional):** users, api_keys, passwords, chunks de texto, embeddings, `usage_log`, `chat_*` (runtime state), `agent_runs` (histórico). Estas cosas o son secretos, o son derivados que se regeneran, o son runtime efímero.

### 1.3. Por qué encaja con la estrategia del proyecto

- `docs/OPEN_SOURCE_STRATEGY.md`: "core vs enterprise" — el bundle es la **interfaz de configuración** del core. Un partner puede forkear el repo, modificar el `manifest.yaml` de su preset, hacer PR, y la review es diff de YAML, no de SQL.
- `PLAN_USE_CASES.md`: UC-01 (internal help) y UC-02 (educación) necesitan **compartir/replicar** configuraciones entre despliegues (un aula de Madrid, otra de Murcia, piloto de cliente). Sin bundle, es "clonar DB y limpiar usuarios" — frágil e inseguro.
- `TODO.md` P2: `Import/Export catálogo JSON/YAML` está en backlog desde hace tiempo. Esta es la implementación.

---

## 2. Las 3 opciones técnicas

### 2.1. Opción A — GitOps completo (ArgoCD-style)

**Qué es:** El sistema hace polling (o recibe webhook) de un repo git "desired state", calcula el diff contra el estado actual de DB, y aplica los cambios. Loop continuo. Auto-sync con prune (elimina lo que no está en git). Drift detection (alerta si la DB diverge del repo).

**Loop:**
```
git pull origin main → checkout branch → read manifests
        ↓
compute desired_state from manifests
        ↓
read current_state from DB
        ↓
diff(desired, current) → plan
        ↓
apply plan (in transaction)
        ↓
report status (Synced / OutOfSync / Degraded)
        ↓
sleep poll_interval
```

**Stack técnico:**
- Worker background (`jobqueue/`) con `background_jobs.kind='gitops_sync'`
- Reconciler periódico (e.g. cada 60s configurable, o webhook-driven)
- Locker distribuido (`SKIP LOCKED` en `background_jobs` ya lo da — el patrón del `GraphMutationJob` puede reutilizarse)
- Interfaz nueva "declarative vs imperative": o禁, no se puede editar un agente en UI Y en el bundle a la vez sin reglas
- API: `GET /api/v1/admin/gitops/status`, `GET /api/v1/admin/gitops/diff`, `POST /api/v1/admin/gitops/sync?prune=true`
- CLI: `gratiamesh gitops diff`, `gitops sync`, `gitops set-repo URL`

**LOC estimado:** ~2.500-3.500 LOC nuevo (reconciler + diff engine + lock manager + status reporting + tests). 3-4 semanas con verificación E2E.

**Por qué NO hacerlo primero:**
1. **Reconciliación continua es una licencia para matar producción.** Si el reconciler decide "prune" y borra 30 agentes que un admin estaba probando vía UI, se pierde trabajo. ArgoCD funciona porque k8s tiene `kubectl apply` idempotente y los objetos son infraestructura. En GratiaMesh los "agentes" son contenido vivo — gente iterando con system prompts.
2. **El conflicto UI↔git es irresoluble sin reglas pesadas.** ¿Qué pasa si el usuario edita un agente en la UI mientras el reconciler está aplicando cambios del repo? ¿Bloqueas la UI? ¿Alertas? ¿Gana el último? Cada respuesta añade complejidad. Con import manual (B/C), el humano decide cuándo sincronizar.
3. **La métrica "Synced" en ArgoCD no aplica directamente.** ArgoCD sabe el "Synced" porque el dominio es cerrado (k8s objects). Aquí "Synced" necesita una heurística — ¿`updated_at` del agente vs SHA del commit que lo creó? — y siempre será aproximada.
4. **El multi-cluster no es el problema.** Tienes 1 cluster, 1 operador. ArgoCD es útil cuando hay 5+ clusters o N devs haciendo PRs a manifests. Aquí: el "repo" puede ser un backup y el restore es manual cuando toca.
5. **El trabajo útil (export/import) es el mismo.** El 80% del código (serializar, deserializar, validar, aplicar) es idéntico entre A y B. Construir A es construir B + 1500 LOC de reconciliación. Si construyes B primero, A sale gratis en Fase 2 con un motor ya validado.

**Cuándo SÍ tiene sentido A:** si GratiaMesh se vuelve multi-tenant SaaS (P3 diferido en TODO.md) o si se usa como backend de una plataforma donde varios operadores tocan configs concurrentemente. **En 2026-07 ninguno de esos es real.**

### 2.2. Opción B — Export/Import discreto (Helmfile/Kustomize)

**Qué es:** Dos endpoints `GET /api/v1/export` y `POST /api/v1/import` que vuelcan o aplican un bundle. Sin loop, sin polling. El usuario decide cuándo. Idempotente. Plan + apply.

**API sketch:**
```http
GET /api/v1/export?scope=agents,knowledge,guardrails,skills,llms,app_settings&format=yaml
→ 200 application/gzip
   Content-Disposition: attachment; filename="gratia-export-2026-07-02.tar.gz"
   bundle:
     manifest.yaml
     agents/
       code-assistant.yaml
       edu-tutor.yaml
     knowledge/
       uc01-internal-help.yaml
     guardrails/
       require-citations.yaml
     skills/
       disclaimer-es.md
     llms/
       openrouter.yaml   # SIN api_key — referencia a env var
     app_settings.yaml

POST /api/v1/import
Content-Type: application/gzip
Body: bundle.tar.gz (mismo formato)

Query params:
  ?dry_run=true        # devuelve plan, no aplica
  ?strategy=           # "merge" (default), "replace", "fail-on-conflict"
  ?scope=...           # mismo que export

Response:
  {
    "plan": {
      "create":  ["agent:edu-tutor-v2", "knowledge:uc01-faq"],
      "update":  ["agent:code-assistant", "llm_provider:openrouter"],
      "delete":  [],   # solo si strategy=replace
      "skip":    ["agent:legacy-agent-1"]  # ya estaba, no cambia
    },
    "applied": true,
    "diff": [...]   # unified diff de los YAML afectados
  }
```

**Stack técnico:**
- Paquete nuevo: `internal/gitops/` (o `internal/configbundle/`)
- Tipos Go para el bundle: `Bundle`, `Manifest`, `AgentDef`, `KnowledgeDef`, `GuardrailDef`, `SkillDef`, `LLMProviderDef`, `AppSettingsDef`
- Validación con `go-playground/validator` (mismo que ya usas) o JSON Schema
- Tests: golden file diff, idempotencia, dry-run, conflict detection
- Handlers: `ExportHandler`, `ImportHandler` con auth `admin` only
- CLI: `gratiamesh export --out=./backup.tgz`, `gratiamesh import --in=./preset.tgz --dry-run`

**LOC estimado:** ~800-1.200 LOC nuevo. 1-2 semanas.

**Por qué es mejor que A para empezar:**
- **Snapshot, no loop.** El humano dispara el sync. La UI nunca se ve "ganada" por un reconciler.
- **Idempotencia natural.** `POST /import` con el mismo bundle dos veces → mismo resultado. Fácil de testear.
- **Idéntico formato a `presets/*/manifest.yaml`.** El preset `tutor-with-citations` se puede importar tal cual con `POST /api/v1/import` + scope=education.
- **Compatible con git desde día 1** (el usuario puede commitear el `.tar.gz` o los YAML sueltos manualmente). La integración "deep git" (clone+push) puede llegar como un wrapper CLI en Fase 2 sin tocar el backend.
- **Reversible.** Antes de aplicar, `?dry_run=true` muestra el plan. Si el plan asusta, el humano aborta. No hay "undo" necesario.
- **Componible con el fixture `dev-baseline.json` actual.** El seed puede reescribirse para generar/consumir el mismo bundle.

**Limitaciones reconocidas:**
- No detecta drift: si alguien edita un agente en la UI y el bundle dice otra cosa, el bundle gana SOLO en el próximo import. No hay alerta continua.
- No escala a multi-tenant con N editores concurrentes.
- El "versionado" depende de que el usuario haga commit del bundle externamente (git manual, no automático).

**Mitigación de las limitaciones:** un `GET /api/v1/gitops/diff?bundle=URL` opcional (en Fase 2) que muestra "tu DB vs este bundle" sin aplicar. Eso cubre el 80% del "drift detection" sin ser un reconciler continuo.

### 2.3. Opción C — Híbrido (B ahora, A como Fase 2 opcional)

**Qué es:** Construir B (export/import) con un diseño de tipos que **deje la puerta abierta** a A. La diferencia con A: en lugar de un reconciler continuo, tienes un job on-demand `POST /api/v1/admin/gitops/sync` que es esencialmente `import` con `strategy=merge` + `?source=git://repo@ref`. Sin loop, sin auto-apply. Es "B + integración git + plan on-demand".

**Stack técnico:** B + un mini-cliente git (clona repo, lee archivos, llama al import). El cliente git es la parte de A que se queda: el reconciler NO.

**Fase 1 (B):** export/import, bundle en `internal/gitops/`. Sin git.
**Fase 2 (A-lite):** comando `gitops pull <repo_url> <ref>` que clona + lee manifest + llama al import. Opcionalmente un wrapper en el dashboard `POST /api/v1/admin/gitops/sync`. Sin loop continuo.
**Fase 3 (A real, solo si hace falta):** worker background con polling. Esto requiere justificación de uso real, no se construye por defecto.

**LOC estimado:** Fase 1: ~1.000 LOC. Fase 2: ~300 LOC extra. Fase 3: ~1.500 LOC (si algún día).

**Por qué C > B:** B es válido pero deja "git" como ejercicio del usuario. C lo automatiza, pero solo bajo demanda humana. La diferencia con A es que A decide por ti cada N segundos; C espera a que tú pulses el botón.
**Por qué C < A:** A gana cuando tienes multi-cluster o N devs con PRs. C es el sweet spot para 1 operador y 1 cluster.

---

## 3. Comparativa honesta

| Criterio | A (GitOps completo) | B (Export/Import) | C (Híbrido) |
|---|---|---|---|
| LOC backend nuevo | 2.500-3.500 | 800-1.200 | 1.000 (F1) + 300 (F2) |
| Tiempo a valor | 3-4 semanas | 1-2 semanas | 1-2 sem F1, +1 sem F2 |
| Riesgo de producción | **Alto** (prune accidental) | Bajo (humano decide) | Bajo |
| Idempotente | Sí (reconciler) | Sí (POST /import) | Sí |
| Drift detection | ✅ continuo | ❌ manual | ❌ on-demand (Fase 2) |
| Auto-sync | ✅ | ❌ | ❌ (manual o trigger) |
| Compatible con presets actuales | Necesita refactor | ✅ directo | ✅ directo |
| Compatible con git desde día 1 | Sí | Sí (manual) | Sí (wrapper CLI) |
| Multi-tenant ready | ✅ | ❌ | ❌ |
| Multi-cluster ready | ✅ | ❌ | ❌ |
| Complejidad operacional | Alta (reconciler + locks) | Baja (2 endpoints) | Media (F1 baja, F2 media) |
| Necesita worker background | Sí (obligatorio) | No (opcional) | No en F1 |
| "Undo" de un sync | Complejo (Git revert + reconciler) | Trivial (re-aplicar bundle anterior) | Trivial |
| Testing burden | Alto (race conditions, partial sync) | Bajo (golden files) | Bajo (F1), medio (F2) |
| Cumple la idea de Fernando al 100% | ✅ | 🟡 (git es manual) | ✅✅ (auto-pull opcional) |
| Cumple la idea al 80% con 20% esfuerzo | ❌ | ✅ | ✅ |

**Veredicto:** **C**.

---

## 4. Diseño de la Fase 1 (lo que sí construiría)

> Esta sección es el esqueleto de implementación por si decides pasar a OpenSpec. NO es código todavía.

### 4.1. Formato del bundle (estándar)

**Decisión clave:** YAML para los componentes individuales (humano-legible, diff-friendly), `manifest.yaml` como raíz, `.tar.gz` para empaquetar, `application/yaml` o `application/gzip` para transport.

**Layout del bundle:**
```
gratia-bundle-v1/
├── manifest.yaml              # raíz — schema v1, lista componentes
├── meta.yaml                  # generado: sha256, exported_at, source_url
├── app_settings.yaml
├── llms/
│   └── openrouter-gemini-flash.yaml   # api_key: "${OPENROUTER_API_KEY}" (referencia, no valor)
├── agents/
│   ├── code-assistant.yaml
│   └── edu-tutor.yaml
├── knowledge/
│   └── uc01-internal-help.yaml
├── guardrails/                # cuando motor esté listo
│   └── require-citations.yaml
└── skills/
    └── disclaimer-es.md       # los skills siguen siendo .md
```

**`manifest.yaml`:**
```yaml
version: "1"
gratia_version: ">=2.0.0"
name: uc01-internal-help
description: Asistente conocimiento interno enterprise
tags: [enterprise, uc-01, rag, citations]

components:
  app_settings: app_settings.yaml
  llms:
    - llms/openrouter-gemini-flash.yaml
  agents:
    - agents/code-assistant.yaml
    - agents/edu-tutor.yaml
  knowledge:
    - knowledge/uc01-internal-help.yaml
  guardrails:
    - guardrails/require-citations.yaml
  skills:
    - skills/disclaimer-es.md

import_defaults:
  strategy: merge              # merge | replace | fail-on-conflict
  on_unknown_id: keep          # keep | delete (solo con strategy=replace)
  dry_run: false
```

**Decisión sobre IDs:** los componentes se identifican por su `id` lógico (`indicator` para agents, `name` para llms, `id` para guardrails, etc.) — **NO por UUID de DB**. El importer resuelve el UUID via lookup. Esto hace el bundle portable entre despliegues (el UUID cambia, el indicator no).

**Decisión sobre secrets:** API keys y passwords **nunca** van en el bundle. Solo referencias: `api_key: "${OPENROUTER_API_KEY}"`. El importer valida que la env var exista en el destino. Si no, falla el import (no aplica parcialmente).

### 4.2. Endpoints (Fase 1)

| Endpoint | Método | Auth | Body | Descripción |
|---|---|---|---|---|
| `/api/v1/export` | GET | admin | - | Query: `scope=`, `format=yaml\|json`. Devuelve `.tar.gz` o `.zip` |
| `/api/v1/export/manifest` | GET | admin | - | Solo el `manifest.yaml`, sin el bundle. Útil para diff rápido |
| `/api/v1/import` | POST | admin | bundle | Query: `?dry_run=`, `?strategy=`. Devuelve plan + resultado |
| `/api/v1/import/preview` | POST | admin | bundle | Alias de `?dry_run=true` |
| `/api/v1/import/template/{preset_name}` | GET | user | - | Devuelve un bundle vacío con la estructura de `presets/education/{name}/` para que el usuario lo rellene |

### 4.3. Storage del bundle (Fase 1)

Tres opciones, **sin tocar git todavía**:

- **In-memory** (el más simple): el handler arma el bundle en RAM, lo gzipea, lo devuelve. No se persiste en el servidor.
- **Filesystem efímero**: el handler guarda el bundle en `/tmp/gratia-exports/{uuid}.tgz` con TTL 24h, devuelve URL firmada. Útil para bundles grandes.
- **S3/MinIO** (ya tienes SeaweedFS en el stack): persistir exports en el bucket existente. URL pre-firmada para descarga. Esto es lo que tiene sentido para auditoría (cuándo se exportó qué).

**Recomendación:** empezar con in-memory, añadir S3/MinIO cuando alguien pida "dame los exports de los últimos 30 días" (que es justo el caso de uso que justifica el git remoto).

### 4.4. Plan de cambios (dry-run)

```go
type Plan struct {
    Create  []Change  `json:"create"`
    Update  []Change  `json:"update"`
    Delete  []Change  `json:"delete"`
    Skip    []Change  `json:"skip"`
    Errors  []string  `json:"errors"`
    Warnings []string `json:"warnings"`
}

type Change struct {
    ResourceType string `json:"resource_type"`  // "agent" | "knowledge" | ...
    ResourceID   string `json:"resource_id"`    // indicador / name / id
    Diff         string `json:"diff"`           // unified diff, opcional
    Reason       string `json:"reason"`         // "new in bundle" | "sha changed" | "manual edit"
}
```

**Reglas de resolución de conflictos:**

1. **Resource no existe en DB, sí en bundle** → `create`.
2. **Resource existe en DB, no en bundle** → `skip` (default) o `delete` (con `strategy=replace` + `on_unknown_id=delete`).
3. **Resource existe en ambos, mismo contenido (sha256)** → `skip` (idempotencia).
4. **Resource existe en ambos, distinto contenido** → `update` con diff.
5. **Resource existe en ambos, `bundle.locked=true`** → `error` (no se actualiza).

**`locked` flag:** decisión de diseño. ¿Permitimos marcar un agente como "no actualizable por import"? Caso: un agente `code-assistant` que el admin local tunea a mano y no quiere que un import lo pise. **SÍ, añadir flag `locked` opcional en el manifest.** Implementación: columna `locked BOOLEAN DEFAULT false` en cada tabla afectable (migration 00030). Default false para no romper nada.

### 4.5. Idempotencia y sha256

- Cada componente lleva `sha256: <hex>` calculado al exportar.
- El import compara el sha actual en DB vs el del bundle. Si son iguales → skip.
- El `updated_at` no se usa como proxy (cambia por cualquier UPDATE, no solo por import).
- Si el bundle no tiene `sha256`, el importer lo calcula al import (más lento pero funcional).

### 4.6. Validación al import

1. Schema del bundle (manifest válido, todos los componentes referenciados existen en el tar).
2. Versión: `gratia_version` del bundle ≤ versión del servidor (semver con override flag).
3. Referencias: si `agent.knowledge_ids` apunta a knowledge que no está en DB ni en el bundle → error.
4. Referencias a secrets: `api_key: "${ENV_VAR}"` — la env var debe existir en el destino.
5. Cycles: si agent A referencia guardrail B que referencia agent A → error (improbable pero finite).
6. Locked: si un componente del bundle está `locked=true` en DB → warning, no error (la import puede sobreescribir el `locked` explícitamente si el manifest lo dice).

### 4.7. Auditoría

**Decisión: nueva tabla `bundle_imports` (migration 00030).**

```sql
CREATE TABLE gratia.bundle_imports (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    actor_user_id   UUID REFERENCES gratia.users(id),
    bundle_sha256   TEXT NOT NULL,
    source          TEXT,        -- "api" | "cli" | "preset:tutor-with-citations" | "git:..."
    strategy        TEXT NOT NULL,
    dry_run         BOOLEAN NOT NULL DEFAULT false,
    plan_json       JSONB NOT NULL,
    applied         BOOLEAN NOT NULL,
    error           TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX ON gratia.bundle_imports (created_at DESC);
CREATE INDEX ON gratia.bundle_imports (actor_user_id, created_at DESC);
```

Esto da historial de "quién importó qué cuándo" + un undo manual (volver a importar el bundle anterior).

### 4.8. CLI (Fase 1, parte del todo)

`gratiamesh` ya existe como `gratiamesh-cli/`. Comandos nuevos:

```
gratiamesh export --scope=agents,knowledge,guardrails --out=./backup.tgz
gratiamesh export --format=yaml --out=./bundle/
gratiamesh import --in=./backup.tgz --dry-run
gratiamesh import --in=./presets/education/tutor-with-citations/ --strategy=merge
gratiamesh bundle template tutor-with-citations --out=./my-preset/
```

**Decisión:** el comando `import` debe poder leer tanto un `.tar.gz` como un directorio suelto (los `presets/education/tutor-with-citations/` ya están en formato directorio). Esto conecta directamente con el P2 de TODO.md.

### 4.9. Lo que NO se hace en Fase 1

- ❌ Polling continuo contra un repo git.
- ❌ Webhook receiver.
- ❌ Reconciliación con prune automático.
- ❌ Drift detection continuo.
- ❌ Multi-cluster.
- ❌ Multi-tenant.
- ❌ UI para diseñar bundles (se hace en YAML, hay syntax highlight del editor del usuario).
- ❌ Versionado semántico automático del bundle (la versión es manual, en `manifest.yaml`).
- ❌ Compresión diferencial (segundo export vs primero — fuera de scope, son .tar.gz pequeños).

### 4.10. Tests críticos de Fase 1

1. **Idempotencia:** importar el mismo bundle 2 veces → segunda vez todo `skip`.
2. **Dry-run:** `?dry_run=true` no toca DB, devuelve plan correcto.
3. **Conflicto:** bundle con agent que tiene mismo indicator pero distinto contenido → `update` con diff visible.
4. **Falta secret:** bundle con `api_key: "${MISSING_ENV_VAR}"` → import falla, no aplica parcialmente.
5. **Ref rota:** agent con `knowledge_ids` apuntando a knowledge inexistente → error claro.
6. **Roundtrip:** export → import → export produce bundle con mismo sha256 (excepto `meta.yaml`).
7. **Locked:** componente con `locked=true` en DB → import no lo pisa, warning en plan.
8. **Strategy replace:** con `strategy=replace` + `on_unknown_id=delete`, el import borra lo que no está en bundle.
9. **Permisos:** un user `role=user` no puede importar (403), solo admin.
10. **Bundle malformado:** manifest con `version: 999` → error con mensaje útil, no 500.

---

## 5. Diseño de la Fase 2 (opcional, solo si Fase 1 tiene tracción)

### 5.1. Wrapper git (C-light, ~300 LOC)

Un sub-comando CLI que automatiza el "commit+push" después de un export, y el "clone+import" antes de un import. **No toca el backend**, es un script Go en `gratiamesh-cli/`:

```bash
# Push del estado actual a un repo git
gratiamesh gitops push --repo=git@github.com:acme/gratia-config.git --branch=main

# Pull y apply
gratiamesh gitops pull --repo=git@github.com:acme/gratia-config.git --ref=main --strategy=merge

# Diff contra el repo
gratiamesh gitops diff --repo=git@github.com:acme/gratia-config.git --ref=main
```

Esto ya da el 80% de "GitOps" para 1 operador. La DB sigue siendo el source of truth; git es la fuente de "desired state" versionada que se aplica manualmente.

### 5.2. Webhook receiver (opcional)

Si GratiaMesh vive detrás de un ingress con webhook público, se puede añadir `POST /api/v1/admin/gitops/webhook` que recibe eventos de GitHub/GitLab push y dispara un import en background. **Pero esto es Fase 3 si llega.**

### 5.3. UI mínima (opcional)

Un `GET /admin/gitops` que muestra: último import, último export, diff contra último export, botón "Export now", botón "Import from repo". **Pero el CLI ya cubre esto. La UI es nice-to-have, no core.**

---

## 6. Riesgos y mitigaciones

| Riesgo | Probabilidad | Impacto | Mitigación |
|---|---|---|---|
| Import pisa trabajo manual de un admin | Alta (sin `locked`) | Alto | Flag `locked` por recurso. Default false, pero el admin puede activarlo. |
| Bundle se vuelve incompatible entre versiones de GratiaMesh | Media | Alto | Campo `gratia_version` en manifest + validación semver al import. |
| Secrets se filtran al commit del bundle | Media | Crítico | API keys NUNCA en bundle. Solo refs a env vars. Linter en el export que detecta patrones `sk-...` / `Bearer ...`. |
| Import masivo corrompe la DB | Baja | Crítico | Transacción por recurso. Si falla uno, el resto aplica. Pero el import completo se reporta en `bundle_imports` con `applied=false`. Botón "rollback" = re-importar el bundle anterior. |
| Performance con bundle de 1000+ agentes | Baja | Medio | Paginación en export. Streaming gzip. Skip chunks/embeddings (no van al bundle). |
| Conflicto git merge si N personas editan el bundle | N/A en Fase 1 | - | Sin git en Fase 1. En Fase 2: convention es "1 editor a la vez", como en ArgoCD. |
| El bundle se usa para "mover datos" en vez de "config" | Media | Medio | Documentación clara: "este bundle NO contiene data, contiene config". Test que verifica que `usage_log`, `chat_messages`, etc. NO aparecen en el export. |

---

## 7. Plan de implementación Fase 1 (si decides seguir)

> **No es código.** Es la secuencia de tareas que ejecutaría. **Confirmar antes de empezar.**

### Semana 1 (3-4 días)
- T1: Migración 00030 — `bundle_imports` table + `locked` column en `agents`, `llms`, `knowledge`, `app_settings`, `guardrails` (cuando exista). **Reversible**: `ALTER TABLE ... DROP COLUMN locked` en down.
- T2: Paquete `internal/configbundle/` con tipos Go para el bundle (`Bundle`, `Manifest`, `AgentDef`, etc.) + serialización YAML.
- T3: `ExportBuilder` que arma el bundle desde DB. Tests con golden file.

### Semana 2 (3-4 días)
- T4: `ImportApplier` con dry-run, plan, apply. Transacción por recurso.
- T5: Handlers `GET /api/v1/export`, `POST /api/v1/import`. Auth admin. Validación.
- T6: CLI commands en `gratiamesh-cli/`: `export`, `import`, `bundle template`.
- T7: Tests de los 10 escenarios críticos (sección 4.10).
- T8: E2E manual: `make dev` → crear agentes vía UI → export → reset DB → import → verificar que los agentes vuelven con mismo sha.

### Semana 2.5 (opcional, 1-2 días)
- T9: Documentar en `docs/GITOPS_USAGE.md` con ejemplos de los 4 flujos principales:
  1. Backup antes de una migración arriesgada.
  2. Replicar UC-01 a un segundo despliegue.
  3. Aplicar un preset de `presets/education/` real (no manual).
  4. Diff entre bundle local y un repo git.

### Después (Fase 2, separado)
- Wrapper git en CLI.
- Decidir si se construye UI mínima.
- Evaluar si vale la pena Fase 3 (reconciler continuo).

---

## 8. Lo que NO se hace (out of scope explícito)

- **No se mueven los presets a un repo separado.** Siguen en `presets/` del repo principal, versionados con el código. Un preset es código, no config de despliegue.
- **No se sincronizan los embeddings ni los chunks.** El bundle es config pura. Los datos derivados se regeneran al reindexar (ya funciona así).
- **No se introduce git como dependencia runtime.** Un bundle puede vivir en filesystem, S3, o git. Git es una opción, no el default.
- **No se reemplaza el seed `fixtures/seed/dev-baseline.json`.** El seed se reescribe para generar el bundle, o se queda como un bundle de un tipo especial. Decisión en OpenSpec, no ahora.
- **No se hace multi-tenant ni RBAC granular.** Esa es P2/P3 (PLAN_RBAC_AND_KEYCLOAK.md). El bundle respeta el rol del que lo importa (admin only en Fase 1).
- **No se cambia el sistema de migraciones Goose.** Las migraciones del bundle son las mismas del proyecto. El bundle no es código de migración, es config.

---

## 9. Preguntas abiertas (para resolver en OpenSpec si decides seguir)

1. **¿El bundle incluye `users` no-admin?** Mi instinto dice NO (son cuentas, no config; y replicar entre despliegues es raro). Pero el caso "equipo de soporte en multi-entorno" podría justificarlo. **Decisión por defecto: NO.**
2. **¿El bundle incluye el `app_settings` global (singleton)?** Mi instinto dice SÍ — es la config que más varía entre dev/staging/prod y la que más dolor da migrar a mano. Pero hay riesgo de pisar branding local. **Decisión por defecto: SÍ, con campo `locked` opcional.**
3. **¿Cómo se manejan los `knowledge_chunks` que se referencian desde un agent pero NO están en el bundle?** Mi instinto: error al import (ref rota), opción `--ignore-missing-refs` para modo "best effort". **Decisión por defecto: error.**
4. **¿El bundle se firma criptográficamente (cosign, age)?** Fase 1 NO. Es overkill para 1 operador. Si se vuelve multi-tenant o compliance lo exige, Fase 3.
5. **¿Se expone el export en el dashboard Astro o solo en API/CLI?** Dashboard es nice-to-have. **Por defecto: API + CLI en Fase 1, dashboard en backlog.**
6. **¿Se admite JSON como formato alternativo a YAML?** Sí — el import debe aceptar ambos (auto-detect por magic bytes / extension). El export puede elegir con `?format=`. **Decisión: dual YAML+JSON desde el día 1.**

---

## 10. Veredicto final (1 línea)

**Construir C — Fase 1 export/import discreto + Fase 2 wrapper git — y NO Fase 3 (reconciler continuo) hasta que el uso real lo pida.** Es el 80% del valor de la idea de Fernando con el 20% del riesgo de un ArgoCD interno.

---

## Anexo A — Mapeo bundle ↔ DB

> Verificado contra migraciones 00001-00029 y `queries/*.sql`. `llm_provider_id` (00001) quedó legacy: el campo que se usa en queries y handlers es `llm_id` (introducido en 00002). El bundle habla de `llms`, no de `llm_providers` (esa es la capa Bifrost/infra).

| Componente en bundle | Tabla(s) DB | Resolución de identidad | Campos en bundle | Campos NO en bundle |
|---|---|---|---|---|
| `agent.*.yaml` | `gratia.agents` | `indicator` (UNIQUE) | indicator, name, **agent_type ∈ {leaf, chain, supervisor, external}** (migración 00017), description (00007), system_prompt, temperature (00007), enabled, avatar_url, knowledge_ids, llm_id (ref a `gratia.llms.name`), chat_memory_limit, orchestration_config (00017), rag_mode ∈ {always, tool_only, auto} (00028) | id (UUID), created_at, updated_at |
| `knowledge.*.yaml` | `gratia.knowledge` | `name` (sin UNIQUE — usar `id` lógico nuevo o `name`+source_type como compuesto) | name, description, content_type, source_type ∈ {files, s3, drive, git} (00018), git_connection_mode, git_inline_config, git_path_prefix, git_branch, sync_schedule, embedding_llm_id (ref a `gratia.llms.name`, 00029) | id (UUID), file_name, file_size, extracted_text, status, metadata, error_count, last_error (todos son **estado de runtime** que se regenera al reindexar) |
| `llms/*.yaml` | `gratia.llms` (NO `llm_providers` — esa es la capa Bifrost) | `name` (UNIQUE) | name, provider, model_name, base_url, **api_key: "${ENV_VAR_NAME}"** (referencia, nunca valor), enabled, max_input_tokens, max_output_tokens, temperature, extra (JSONB) | id (UUID), created_at, updated_at |
| `app_settings.yaml` | `gratia.app_settings` (singleton con `INSERT DEFAULT VALUES`) | implícito | current_embedding_model, pending_embedding_model, log_level, max_concurrent_upstream, default_chunk_size, default_chunk_overlap, hnsw_m, hnsw_ef_construction, hnsw_ef_search, rate_limit_enabled, rate_limit_per_minute, branding_name, branding_logo_url, llm_provider_defaults | id, updated_at, branding_avatar_data (binario — out of scope) |
| `guardrails/*.yaml` | (motor P0 pendiente — ver `docs/PLAN_GUARDRAILS_IMPLEMENTATION.md`) | `id` lógico | id, kind, attach_to, attach_id, enabled, spec, metadata | (a definir cuando el motor exista) |
| `skills/*.md` | filesystem (actualmente `presets/*/skills.*.md`; el bundle los lleva inline) | filename (slug) | filename, title, scope, content | - |
| `manifest.yaml` | - | - | version, gratia_version, name, components, import_defaults | - |
| `meta.yaml` (generado) | - | - | bundle_sha256, exported_at, source_url, generator_version | - |

**Nota sobre `llm_providers` vs `llms`:** la tabla `gratia.llm_providers` (00001) representa el "intent declarativo reconciliado a Bifrost" según el comentario de la propia migración. La tabla `gratia.llms` (00002) es la fuente de verdad de modelos concretos (con api_key, base_url). Los agents referencian a `llms` vía `llm_id`. **`llm_providers` queda fuera del bundle** por ahora: su ciclo de vida está atado al reconciler de Bifrost, y exportar/importar la config de Bifrost desde el bundle es mezclar dos concerns. Si el reconciler de Bifrost algún día se rompe y queremos replicar, eso es un comando distinto (`gratiamesh bifrost export`), no parte del bundle general.

## Anexo B — Bibliografía de patrones consultados (mentalmente)

- **Helmfile / Kustomize:** snapshot discreto + apply con dry-run + plan visible. Patrón de `Plan` viene de aquí.
- **ArgoCD:** el modelo de "desired state vs actual state" es inspiración para Fase 3, no para Fase 1. La decisión de "qué gana cuando divergen" se evita en Fase 1 (humano decide).
- **Terraform:** `terraform plan` + `terraform apply` con lock opcional. Idempotencia via sha. **Pero Terraform tiene state file; nosotros tenemos DB y eso es más simple.**
- **Flux / Config Sync (k8s):** reconciliación continua es el patrón. Mismas advertencias que ArgoCD: requiere reglas claras de "quién gana".
- **Django fixtures / Rails db/seeds.rb:** la idea de "JSON versionado = seed reproducible" es lo que ya tienes en `fixtures/seed/dev-baseline.json`. **El bundle es la generalización production-grade de ese patrón.**
- **Ansible playbooks:** `check_mode` (dry-run) + `diff` + `handlers` (rollback). La idea de "si esto cambia, ejecuta este handler" es overkill para Fase 1.
- **Litestream / pgbackrest:** esto es backup de DB binario, no del bundle. No es lo que pide la idea de Fernando. Mencionar para distinguir.

---

**FIN del análisis.** Próximo paso sugerido: si la dirección C te encaja, abrimos `openspec/changes/gitops-fase1-export-import/` con T1-T8 en tareas discretas. Si prefieres discutir trade-offs, lo hacemos en `openspec/changes/gitops-discussion/`. Sin código hasta entonces.
