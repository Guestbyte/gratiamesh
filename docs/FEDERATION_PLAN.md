# FEDERATION_PLAN.md — Topología distribuida Padre/Edge para GratiaMesh

> **Estado:** Análisis previo (sin código). Investigación a instancias de Fernando (2026-07-02).
> **Trigger:** Idea — "instalación Edge subordinada a una instalación padre, con sync, autonomía local, y tools/datos distribuidos".
> **Alcance del análisis:** los 3 vectores motivacionales equilibradamente (soberanía de datos, latencia/disponibilidad, tenancy jerárquico multi-organización).

---

## TL;DR — Recomendación

**Sí, la idea tiene cabida en la arquitectura, pero el orden de construcción importa muchísimo y la mayoría de los proyectos de este tipo fracasan por hacer el paso 1 antes que el 0.**

**Veredicto:** la topología distribuida de GratiaMesh **es viable y hasta cierto punto inevitable** si el producto quiere llegar a (a) empresas con sucursales/regiones, (b) administraciones públicas con ENS/soberanía, (c) SaaS multi-cliente. Pero **el orden correcto NO es empezar por el edge**.

**Orden propuesto:**

1. **Fase 0 — Tenant único con identidad organizacional.** Lo que el plan RBAC+OIDC ya prevé con `tenant_id` en el modelo. Sin esto, no se puede hablar de edge porque no se puede hablar de "este dato es de este cliente". Esta fase es el `PLAN_RBAC_AND_KEYCLOAK.md` ya en P2. **No es investigación nueva: es ejecutarlo primero.**

2. **Fase 1 — Replicación de solo-lectura del catálogo declarativo.** Los `agents`, `llms`, `guardrails`, `app_settings` se vuelven replicables entre instancias, con un nodo "autoritativo" (el padre) y N nodos "consumidores" (edges) que pull-ean cambios vía el GitOps de `GITOPS_PLAN.md` (Fase 2 de ese plan). **NO se replica el estado runtime** (chats, usage, runs). Esto es el 80% del valor percibido de "distribuido" con el 10% del riesgo.

3. **Fase 2 — Knowledge local con catálogo global.** Cada edge tiene su propio knowledge (los datos sensibles no salen). El padre mantiene un catálogo de "qué knowledge está disponible en qué edge" para que un agente en un edge pueda opcionalmente federar una búsqueda a otro edge **si el agente lo permite explícitamente y el dato no tiene restricción regional**. Esto es la pieza que cubre soberanía (A) y tenancy jerárquico (C).

4. **Fase 3 — Identidad federada y métricas agregadas.** El padre autentica usuarios vía OIDC; los edges validan tokens emitidos por el padre (JWKS, sin round-trip por request). Métricas de uso agregadas al padre vía push periódico. Esto es lo que completa latencia (B) y multi-organización (C).

5. **Fase 4 (opcional, nunca por defecto) — Reconciliación bidireccional con resolución de conflictos.** Si dos admins editan el mismo agente en padre y edge simultáneamente, definir quién gana. **CRL, vector clocks, o last-write-wins con audit log. Construir solo si Fase 1-3 demuestran conflictos reales.**

**Por qué no empezar por el edge:**
- El proyecto está maduro (29 migraciones) pero **NO tiene multi-tenancy**. El binario actual es single-tenant por construcción. Cualquier edge construido sobre esta base sería un edge con un único tenant hardcodeado, no un edge "subordinado a un padre".
- El **dogma monolítico** (DIFY analysis §3) es explícito: 1 binario, 4 contenedores, PG como única fuente de verdad. La federación introduce múltiples fuentes de verdad (padre + N edges) con sync eventual. Esto contradice el dogma directamente. **La contradicción no es irresoluble pero hay que abordarla conscientemente**, no por accidente.
- Construir el edge antes que el tenant es construir un castillo sobre arena. Multi-tenant es prerequisito lógico, no solo de producto.
- El `PLAN_RBAC_AND_KEYCLOAK.md` ya tiene `tenant_id` en el modelo. Reusar ese campo en lugar de inventar otro es eficiencia.

**Lo que SÍ está maduro y reduce el coste:**
- El **GITOPS_PLAN** (Fase 1/2) ya define el formato de bundle para sincronizar config declarativa entre instancias. La federación reutiliza eso como mecanismo de sync de padre → edge.
- El **reconciliador de Bifrost** (L2 inference) ya implementa un patrón "desired state vs actual state". La federación de `llms` puede ser Bifrost puro — el padre reconcilia Bifrost, los edges reconcilian contra el padre.
- El **stack de jobs River** (BACKGROUND_JOBS_QUEUE_PLAN.md) ya tiene `SKIP LOCKED` para evitar que un job se ejecute dos veces. La Federación Fase 1 puede usar el mismo patrón: el job de sync está en el padre, los workers se ejecutan en cada edge con lease.
- El **patrón de git sync en knowledge** (migración 00018) es la prueba de concepto más cercana a "sincronizar config desde un origen remoto". Replicar el patrón a `agents`/`llms`/`app_settings` es trabajo de plomería, no de arquitectura nueva.
- El **modo multi-instancia de River** (`riverschema.Configure`, mencionado en DEPLOY.md §HA) ya documenta que múltiples instancias de GratiaMesh pueden compartir PostgreSQL con aislamiento por schema. **Eso es la pieza base de un edge**: otra instancia del mismo binario, con su propio schema o su propio row-level-isolation.

**Lo que NO está maduro (conseguirlo cuesta mucho):**
- Resolución de conflictos en escenarios offline (edge sin conexión al padre durante horas/días).
- Federación de embeddings: un chunk indexado en el edge A no es el mismo chunk en el edge B si los modelos de embedding difieren. Solución: pinning de modelo + tenant_id en el chunk_id.
- Federación de chat en tiempo real entre padre e edge (mensaje que cruza instancias). Esto es un sistema de mensajería distribuido, no es lo que pide la idea.
- Compliance declarativo inter-instancia (que un agente del edge no pueda invocar un tool que existe solo en el padre sin pasar por la política del padre).

---

## 1. Contexto y motivación

### 1.1. La idea (literal)

> "Que gratiamesh pueda tener una instalación 'Edge' ejecutada e instalada en cluster limitado en la borda de una región, y que esa instalación 'limitada' sea subordinada a una instalación 'padre', como en una estructura federada, donde la responsabilidad de las instalaciones Edge o sucursales es de responder rapidamente las peticiones, cachear vectores y DB, y haciendo sync con el 'padre' de configs y auth, etc. Es decir que exista forma de que gratiamesh exista de forma distribuida. Los edges (proponer otro nombre si necesario) pueda ejecutar/gobernar/etc. agentes locales y remotos con sus datos distribuidos o locales, las herramientas locales y/o remotos dependiendo del agente y config."

### 1.2. Estado actual en GratiaMesh (2026-07-02)

| Componente | Estado | Implicación para federación |
|---|---|---|
| Binario Go monolítico | ✅ 1 binario, ~25 MB, distroless | **Misma imagen** corre en padre y edge. No hay binarios separados que mantener. |
| PostgreSQL como única fuente de verdad | ✅ dogma monolítico | El edge con su propio PG = romper el dogma. Decisión consciente. |
| Multi-tenancy en código | ❌ no existe | `tenant_id` solo en PLAN_RBAC_AND_KEYCLOAK (P2, no implementado) |
| Reconciler de Bifrost | ✅ L2 inference | Patrón "desired state vs actual state" listo para reusar |
| River jobs con SKIP LOCKED | ✅ BACKGROUND_JOBS_QUEUE | Lease-based execution multi-instancia ya es el patrón |
| Git sync de knowledge | ✅ migración 00018 | El knowledge puede venir de un repo git. Eso es "config distribuida" parcial. |
| GitOps bundle | ⬜ GITOPS_PLAN (investigación) | Reusable como mecanismo de sync padre→edge |
| Multi-cluster / Helm | ⬜ TODO_DEFERRED §6 | Sin chart Helm; el deploy hoy es docker-compose. |
| Multi-instancia (HA) | 🟡 documentado en DEPLOY.md | "River workers en modo `riverschema.Configure`" — escala horizontal, no es federación |
| Bifrost reconciler con LLM providers | ✅ llmgateway/ | Patrón "el sistema quiere X, el gateway tiene Y" — reusa para "el padre quiere X, los edges tienen Y" |
| Chat sessions cross-instance | ❌ no existe | Una sesión es 1 instancia. Cross-instance chat = nuevo sistema de messaging. |
| Replicación read-only | ❌ no existe | PG streaming replication sí, pero es 1 DB en HA, no es la idea |

**Conclusión:** el proyecto está **a 1 paso de la Fase 0** (multi-tenant via RBAC+OIDC) y **a 2 pasos de la Fase 1** (replicación de catálogo via GitOps bundle). El edge completo es Fase 3+.

### 1.3. Los 3 vectores motivacionales (cubrir los 3)

| Vector | Pregunta que responde | Qué sacrifica | Sincronía requerida |
|---|---|---|---|
| **A — Soberanía de datos** (ENS, RGPD, datos sanitarios) | ¿Los datos sensibles pueden quedarse locales y solo metadatos/resultados no-sensibles viajan al padre? | Visión global inmediata; agregaciones cross-tenant | Días/horas OK |
| **B — Latencia y disponibilidad** | ¿Un usuario en una región lejana puede tener respuesta <100ms incluso si el padre está caído? | Consistencia inmediata; funcionalidades centralizadas | Segundos; offline-first |
| **C — Tenancy jerárquico multi-organización** | ¿Puede GratiaMesh venderse como SaaS gestionado con N clientes/ayuntamientos, cada uno con su admin, su knowledge y su cuota? | Simplicidad del binario único; debug unificado | Minutos para config; horas para usage |

**Decisión de diseño equilibrada:** la topología debe servir los 3 sin sacrificar ninguno en exceso. La forma natural es **3 dimensiones configurables en cada edge**:
- `data_residency`: `strict` (nada sale, Vector A) | `loose` (metadatos sí, datos no, Vector C) | `none` (sin restricción, fallback a B)
- `offline_tolerance`: `none` (edge sin padre no sirve) | `degraded` (sirve con config cacheada, sin sync) | `full` (sirve indefinidamente con config cacheada)
- `replication_role`: `child` (pull del padre) | `peer` (sincroniza con otros edges) | `autonomous` (no tiene padre, es raíz)

Esto da 27 combinaciones pero **3 perfiles canónicos** que cubren los vectores:

| Perfil | data_residency | offline_tolerance | replication_role | Vector que sirve | Caso de uso |
|---|---|---|---|---|---|
| **`sovereign-edge`** | strict | full | child | A | Sucursal con datos sanitarios. Funciona sin internet 3 días. Sincroniza config cuando vuelve. |
| **`branch-edge`** | loose | degraded | child | A + C | Sucursal de ayuntamiento. Datos locales, auth centralizada, conocimiento replicado. |
| **`regional-cache`** | none | full | peer | B | CDN-style. Réplica del padre para latencia. Sin datos locales sensibles. |

**Nombre de la topología:** propongo "**topología federada**" (en vez de edge/padre, que suena jerárquico estricto). El padre se llama "**nodo autoritativo**" o "**hub**", y los nodos subordinados son "**spokes**" (rayos, en el sentido de la rueda). El proyecto se llama "GratiaMesh" precisamente porque es una malla. Una topología hub-and-spoke es una vista particular de la malla.

**Por qué no "edge":** edge tiene connotación geográfica/red (CDN, IoT, 5G MEC). Aquí el concepto es "nodo subordinado con autonomía local" — eso es spoke. Edge se queda como adjetivo informal pero el término formal es spoke.

---

## 2. Por qué encaja con los planes actuales

### 2.1. Coherencia con la estrategia

`docs/PRODUCT_STRATEGY.md` §1 dice: "Tus datos, tus reglas, tu presupuesto". La federación **es la única forma** de cumplir "tus datos" cuando los datos están en 5 jurisdicciones y la empresa es una.

`docs/OPEN_SOURCE_STRATEGY.md` L2 ya menciona "políticas por región/soberanía de modelo" en Enterprise. La topología federada es el **mecanismo** de esas políticas.

`docs/PLAN_USE_CASES.md` UC-01 ("asistente conocimiento interno") se vuelve trivial de vender a un grupo empresarial con 20 sedes si el deployment es un hub + 20 spokes. Sin federación, es 21 deployments manuales.

### 2.2. Coherencia con planes ya escritos

| Plan existente | Conexión con federación |
|---|---|
| `GITOPS_PLAN.md` (investigación) | El bundle de export/import es **el mecanismo de sync** hub→spoke. Sin GitOps, no hay forma declarativa de sincronizar config entre instancias. **Construir GitOps es prerequisito de Fase 1 de federación.** |
| `PLAN_RBAC_AND_KEYCLOAK.md` (P2) | `tenant_id` en el modelo de datos es **el prerequisito de Fase 0**. Sin tenant, no hay forma de saber "este agente es de este cliente". |
| `BACKGROUND_JOBS_QUEUE_PLAN.md` | River con `SKIP LOCKED` ya da el patrón de lease. La Fase 1 de federación (sync de config) puede implementarse como un job de River con lease en cada spoke. |
| `DIFY_VS_GRATIAMESH_ANALYSIS.md` | Dify tiene multi-tenant en Cloud. La diferenciación de GratiaMesh es: multi-tenant con soberanía. Eso es Federación. |
| `KNOWLEDGE_SOURCES_PLAN.md` | El knowledge local de un spoke es exactamente lo que ya haces, solo que vive en otro PG. La diferencia es operativa (un admin distinto), no técnica. |
| `WORKFLOWS_SANDBOX_IMPLEMENTATION_PLAN.md` | Cuando llegue el sandbox, los spokes pueden tener su propio sandbox local. El hub no necesita correr sandboxes. **Es la primera vez que "federación" ahorra trabajo, no añade.** |
| `DEPLOY.md` §HA | "River workers en `riverschema.Configure`" ya es la pieza de HA. Llevarlo a "spokes que se registran ante un hub" es extensión directa. |
| `PARITY_REPORT.md` (si existe) | pendiente revisar para gaps en multi-tenant |

---

## 3. Las 3 variantes técnicas (de menos a más ambicioso)

### 3.1. Variante 1 — Hub-and-spoke declarativo (Fase 0+1)

**Qué es:** un hub central (padre) tiene la fuente de verdad de `agents`, `llms`, `guardrails`, `app_settings`. Los spokes (hijos) **pull-ean** un bundle de config vía el GitOps bundle y lo aplican localmente. **No hay escritura del spoke al hub.** Si un admin local quiere modificar un agente, lo hace en el hub, se versiona, y se propaga.

**Cuándo sirve:** empresas con configuración centralizada (IT corporativa) y poca autonomía local. Cobertura: vector C (multi-organización). Cobertura parcial: vector A (datos locales en cada spoke) pero no replicación de vuelta.

**Por qué es la primera variante a construir:**
- Reutiliza el 100% de GitOps_Fase1 (export/import).
- No requiere resolución de conflictos (es unidireccional).
- Es la más fácil de explicar: "tu config vive en un sitio, los deployments la consumen".
- Demuestra la topología sin meter offline-first (que es lo más caro).

**Lo que NO cubre:**
- Spoke offline-first con config cacheada que sigue sirviendo sin hub (requiere reconciler bidireccional).
- Resolución de conflictos.
- Métricas agregadas al hub.

**LOC estimado:** 200-400 LOC extra sobre GitOps_Fase1. Total combinado: ~1200-1500 LOC. 1-2 semanas adicionales.

### 3.2. Variante 2 — Federación con autonomía local (Variante 1 + conocimiento + identidad)

**Qué es:** Variante 1 + cada spoke tiene su propio knowledge (datos locales que no salen) + identidad federada (JWT emitidos por hub, validados localmente por JWKS) + catálogo de knowledge cross-spoke para búsquedas federadas opcionales.

**Cuándo sirve:** empresas con 5+ sedes, datos que no pueden salir de la jurisdicción, uso de SSO corporativo. Cobertura: vector A (datos locales), C (multi-organización), parcial B (latencia mejorada por proximidad).

**Lo que añade sobre Variante 1:**
- `spoke_knowledge` flag por knowledge: local vs replicable. Si replicable, sync del hub a N spokes.
- Catálogo cross-spoke: `SELECT * FROM knowledge WHERE spoke='hub' AND classification != 'sensitive'`.
- Búsqueda federada: un agente en un spoke puede opcionalmente federar a otro spoke. Esto requiere **gRPC o HTTP/2 streaming** entre instancias, no REST.
- Tokens emitidos por el hub, validados por JWKS público. **Cero round-trip por request** (el JWKS se cachea 1h).

**Riesgo principal:** la búsqueda federada introduce latencia variable. Si un agente en un spoke A llama a search en spoke B, y B está a 200ms, y la búsqueda es N round-trips... el SLA de respuesta "<1s" se rompe. **Mitigación:** la búsqueda federada es opt-in por agente, no por defecto.

**LOC estimado:** 800-1500 LOC extra sobre Variante 1. 2-4 semanas.

### 3.3. Variante 3 — Malla mesh con reconciliación bidireccional (Variante 2 + sync de vuelta)

**Qué es:** Variante 2 + los spokes pueden tener admins locales que modifican agentes, knowledge, y la modificación se replica al hub con resolución de conflictos.

**Cuándo sirve:** SaaS gestionado donde cada cliente tiene autonomía y GratiaMesh (el operador) tiene visibilidad agregada. Cobertura: vector A + B + C, completa.

**Riesgo principal:** resolución de conflictos. Si admin A en hub edita un agente a las 14:00 y admin B en spoke lo edita a las 14:01, ¿quién gana? Las opciones:
- **Last-write-wins** (simple, injusto).
- **Operational Transform** (complejo, requiere versiones lógicas).
- **CRDT** (Counter, Set, OR-Set, etc. — GratiaMesh no encaja natural en CRDT porque la config no es counter ni set).
- **Locking optimista** (el admin hace checkout → modifica → merge; estilo git PR).

**Recomendación:** si alguna vez se llega aquí, **locking optimista estilo git PR**. Es el patrón que el equipo (1 persona) ya entiende porque gratia mismo es git. Cada spoke tiene una rama `spoke/{name}`, hace PR al `main` del hub, el hub tiene un approver (admin corporativo) que revisa y mergea. Es lento pero justo y audit-able.

**LOC estimado:** 1500-3000 LOC extra sobre Variante 2. 4-8 semanas. **Solo si el negocio lo justifica.** En 2026-07 es francamente especulativo.

---

## 4. Comparativa honesta

| Criterio | Variante 1 (Hub declarativo) | Variante 2 (Federación autonomía) | Variante 3 (Mesh bidireccional) |
|---|---|---|---|
| LOC backend nuevo | 200-400 | 1.000-1.900 | 2.500-5.200 |
| Tiempo a valor | 1-2 sem | 1-2 sem V1 + 2-4 sem V2 | + 4-8 sem V3 |
| Cubre vector A (soberanía) | Parcial (config sync) | ✅ completo (datos locales) | ✅ completo |
| Cubre vector B (latencia/disponibilidad) | ❌ (spoke depende del hub para config) | 🟡 (cache local, sin reconciliación) | ✅ completo (mesh) |
| Cubre vector C (multi-organización) | ✅ | ✅ | ✅ |
| Resolución de conflictos | No (unidireccional) | No (lectura cross-spoke es opt-in) | Sí (CRDT/PR/locking) |
| Offline-first | ❌ | 🟡 (parcial, según perfil) | ✅ (si locking optimista) |
| Multi-tenancy requerido | Sí (Fase 0 previa) | Sí (Fase 0 previa) | Sí (Fase 0 previa) |
| Prerequisito | GitOps_Fase1 | V1 + tenant_id implementado | V2 + admin tooling |
| Complejidad operacional | Baja (1 hub + N spokes read-only) | Media (N spokes con identidad propia) | Alta (mesh con PRs y approvals) |
| Testing burden | Bajo (roundtrip bundle) | Medio (gRPC + JWKS + auth) | Alto (CRDT/PR/merge cases) |
| "Wow factor" para enterprise | Bajo (es "más de lo mismo") | Medio (despliegues reales replicables) | Alto (SaaS gestionado nativo) |
| Justificación de negocio 2026-07 | 🟡 no clara todavía | 🟡 si UC-01 llega a multi-sede | ❌ especulativa |

**Veredicto:** **Variante 1 es lo que tiene sentido construir cuando llegue el momento. Variante 2 como horizonte a 6-12 meses si la tracción lo pide. Variante 3 NO por defecto.**

---

## 5. Diseño de la Fase 0 (prerequisito: multi-tenant)

> Ya está documentado en `PLAN_RBAC_AND_KEYCLOAK.md` §3. Aquí lo refino para que la Federación encaje.

### 5.1. Tablas nuevas (migration 00030, en lugar del `bundle_imports` que proponía GitOps)

Reubicación: GitOps pasa a la migration 00031 para no chocar.

```sql
-- Migration 00030_tenants.sql

CREATE TABLE gratia.tenants (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug            TEXT NOT NULL UNIQUE,  -- "acme-corp", "ayto-murcia", "edu-uni-zgz"
    name            TEXT NOT NULL,
    kind            TEXT NOT NULL CHECK (kind IN ('hub', 'spoke', 'standalone')),
    parent_id       UUID REFERENCES gratia.tenants(id),  -- NULL si es hub
    region          TEXT,  -- "eu-west-1", "us-east-1", "madrid-dc1", "on-prem-acme"
    data_residency  TEXT NOT NULL DEFAULT 'none'
                    CHECK (data_residency IN ('strict', 'loose', 'none')),
    offline_tolerance TEXT NOT NULL DEFAULT 'none'
                    CHECK (offline_tolerance IN ('none', 'degraded', 'full')),
    enabled         BOOLEAN NOT NULL DEFAULT true,
    metadata        JSONB NOT NULL DEFAULT '{}',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX ON gratia.tenants (parent_id);
CREATE INDEX ON gratia.tenants (kind);

-- Añadir tenant_id a las tablas existentes que lo necesiten
ALTER TABLE gratia.users        ADD COLUMN tenant_id UUID REFERENCES gratia.tenants(id) ON DELETE RESTRICT;
ALTER TABLE gratia.agents       ADD COLUMN tenant_id UUID REFERENCES gratia.tenants(id) ON DELETE RESTRICT;
ALTER TABLE gratia.knowledge    ADD COLUMN tenant_id UUID REFERENCES gratia.tenants(id) ON DELETE RESTRICT;
ALTER TABLE gratia.llms         ADD COLUMN tenant_id UUID REFERENCES gratia.tenants(id) ON DELETE RESTRICT;
ALTER TABLE gratia.app_settings ADD COLUMN tenant_id UUID REFERENCES gratia.tenants(id) ON DELETE RESTRICT;
ALTER TABLE gratia.chat_sessions ADD COLUMN tenant_id UUID REFERENCES gratia.tenants(id) ON DELETE RESTRICT;
ALTER TABLE gratia.usage_log    ADD COLUMN tenant_id UUID REFERENCES gratia.tenants(id) ON DELETE RESTRICT;

-- RLS: row-level security por tenant (Postgres nativo)
ALTER TABLE gratia.agents ENABLE ROW LEVEL SECURITY;
CREATE POLICY agents_tenant_isolation ON gratia.agents
    USING (tenant_id = current_setting('app.current_tenant')::uuid);
-- Repetir para cada tabla con tenant_id
```

**Decisión sobre RLS:** Postgres tiene row-level security nativa. Eso evita que cada query tenga `WHERE tenant_id = $1`忘记. Pero tiene coste: el código de queries sqlc tiene que hacer `SET app.current_tenant = 'xxx'` en cada transacción, y los tests E2E tienen que recordar settearlo. **Decisión por defecto: empezar sin RLS, con `WHERE tenant_id = ?` explícito en cada query. Migrar a RLS cuando la base de queries esté madura.** RLS es el futuro pero introduce complejidad operacional que no necesitamos en V1.

**Singleton app_settings:** hoy `app_settings` es un singleton con `INSERT DEFAULT VALUES`. Con multi-tenant, deja de ser singleton y pasa a ser `UNIQUE(tenant_id)`. Cada tenant tiene su app_settings. **Esto es un cambio breaking** en el código de la migración. Hay que auditar todos los queries que asumen singleton.

### 5.2. Tenant context propagation

```go
// internal/tenant/context.go
type ctxKey string
const tenantKey ctxKey = "tenant"

func WithTenant(ctx context.Context, t *Tenant) context.Context {
    return context.WithValue(ctx, tenantKey, t)
}

func FromContext(ctx context.Context) (*Tenant, bool) {
    t, ok := ctx.Value(tenantKey).(*Tenant)
    return t, ok
}

// Uso en middleware
func TenantResolver(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        // Resolver tenant del subdominio, del header X-Tenant, del JWT claim, o del path prefix
        tenant, err := resolveTenant(r)
        if err != nil {
            httpx.WriteError(w, 401, "tenant unresolved")
            return
        }
        ctx := WithTenant(r.Context(), tenant)
        next.ServeHTTP(w, r.WithContext(ctx))
    })
}
```

**Resolución del tenant** (en orden de prioridad):
1. Header `X-Tenant` (para API programática).
2. Subdominio (`acme.gratia.example.com` → tenant `acme`).
3. Claim `tenant` en el JWT (después de OIDC_Fase 1).
4. Default tenant (configurado via env var `GRATIA_DEFAULT_TENANT`).

**Decisión:** empezar con header + claim JWT. Subdominio es nice-to-have pero introduce certs wildcard y complejidad DNS que no necesitamos en V1.

### 5.3. Seed inicial

```sql
-- Tenant root
INSERT INTO gratia.tenants (id, slug, name, kind) VALUES
    ('00000000-0000-0000-0000-000000000001', 'root', 'GratiaMesh Root', 'hub');

-- Migrar admin existente
UPDATE gratia.users SET tenant_id = '00000000-0000-0000-0000-000000000001'
    WHERE email = 'root';

-- Migrar datos existentes (los actuales son del tenant root)
UPDATE gratia.agents       SET tenant_id = '00000000-0000-0000-0000-000000000001' WHERE tenant_id IS NULL;
UPDATE gratia.knowledge    SET tenant_id = '00000000-0000-0000-0000-000000000001' WHERE tenant_id IS NULL;
UPDATE gratia.llms         SET tenant_id = '00000000-0000-0000-0000-000000000001' WHERE tenant_id IS NULL;
UPDATE gratia.app_settings SET tenant_id = '00000000-0000-0000-0000-000000000001' WHERE tenant_id IS NULL;
-- Repetir para todas las tablas con tenant_id
```

### 5.4. Lo que NO se hace en Fase 0

- ❌ Spokes reales (eso es Variante 1+).
- ❌ Sync entre instancias (es GitOps_Fase1, que ya tiene su propia migration).
- ❌ Cross-tenant queries.
- ❌ Tenant switching en la UI (la UI sigue mostrando "tu tenant", un solo tenant activo por sesión).

---

## 6. Diseño de la Variante 1 (cuando llegue el momento)

> **No es código.** Es la secuencia de tareas. **Confirmar antes de empezar.** Requiere que Fase 0 esté terminada y que GitOps_Fase1 esté operativa.

### 6.1. Modelo de topología

```sql
-- Migration 00032_federation_topology.sql

CREATE TABLE gratia.federation_topology (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hub_tenant_id   UUID NOT NULL REFERENCES gratia.tenants(id) ON DELETE CASCADE,
    spoke_tenant_id UUID NOT NULL REFERENCES gratia.tenants(id) ON DELETE CASCADE,
    spoke_role      TEXT NOT NULL CHECK (spoke_role IN (
        'sovereign-edge',  -- data_residency=strict, offline_tolerance=full
        'branch-edge',     -- data_residency=loose, offline_tolerance=degraded
        'regional-cache'   -- data_residency=none, offline_tolerance=full
    )),
    sync_interval   TEXT NOT NULL DEFAULT '15m',  -- '2m', '15m', '1h', '6h', '24h'
    last_sync_at    TIMESTAMPTZ,
    last_sync_sha   TEXT,
    sync_status     TEXT NOT NULL DEFAULT 'pending'
                    CHECK (sync_status IN ('pending', 'synced', 'degraded', 'failed')),
    last_error      TEXT,
    enabled         BOOLEAN NOT NULL DEFAULT true,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (hub_tenant_id, spoke_tenant_id)
);
```

### 6.2. Sync de bundle del hub al spoke

Reutiliza el bundle de GitOps_Fase1. El spoke tiene un `background_job` de tipo `federation_pull` que:

1. Se despierta cada `sync_interval` (configurado en `federation_topology`).
2. Hace `GET /api/v1/export?scope=agents,llms,guardrails,app_settings&format=yaml` al hub (autenticado como spoke con su API key de spoke).
3. Calcula el sha256 del bundle y lo compara con `last_sync_sha`. Si son iguales, skip.
4. Aplica el bundle con `POST /api/v1/import?strategy=merge&dry_run=true` para validar.
5. Si dry_run ok → aplica con `dry_run=false`.
6. Loguea en `bundle_imports` con `source='federation:hub_id'`.
7. Actualiza `last_sync_at`, `last_sync_sha`, `sync_status`.

**Lease pattern:** River ya da `SKIP LOCKED`. Si dos spokes se despiertan a la vez y tiran del mismo bundle, solo uno ejecuta. Los demás ven el mismo sha y skip.

### 6.3. Lo que SÍ se sincroniza en Variante 1

- `agents` (config, NO runs)
- `llms` (config, con `api_key: ${ENV}` resuelto en el spoke)
- `guardrails` (cuando motor exista)
- `app_settings` (con merge: settings locales del spoke ganan sobre las del hub para campos como `branding_name`, `log_level`)

### 6.4. Lo que NO se sincroniza en Variante 1

- `users` (cada spoke tiene sus propios usuarios, identificados por email; el hub puede tener user "globales" via OIDC)
- `knowledge` (cada spoke tiene su knowledge local; el sync de knowledge es Variante 2)
- `chat_sessions`, `chat_messages`, `agent_runs`, `usage_log` (es estado de runtime, no config)
- `datasources` (los datasources de M365/git/etc son locales al spoke)
- `api_keys` (cada spoke emite las suyas)

### 6.5. Conflictos: cómo se resuelven en Variante 1

**No hay conflictos** porque el sync es unidireccional (hub → spoke). Si un admin de spoke quiere modificar un agente, lo hace en el hub. El spoke no tiene permisos de escritura sobre su propio `agents` (solo lectura + import via job).

**Excepción:** el spoke puede tener agentes "locales" que NO están en el hub. Esto se modela con un flag `local_only` en el agente del spoke, y el import del hub respeta ese flag (no los borra).

### 6.6. API de gestión (spoke admin)

```http
GET  /api/v1/admin/federation/status        # estado actual de sync
GET  /api/v1/admin/federation/diff          # qué hay en hub que no en spoke
POST /api/v1/admin/federation/sync          # force sync ahora
POST /api/v1/admin/federation/pause         # pausar sync automático
POST /api/v1/admin/federation/resume        # reanudar
GET  /api/v1/admin/federation/log           # historial de syncs
```

### 6.7. Perfiles canónicos y su mapping

```yaml
# Preset de topología (un manifest aparte del bundle de GitOps)
# Un hub configura topología para sus spokes vía este preset.
apiVersion: gratia/federation/v1
kind: FederationTopology
metadata:
  hub: acme-corp
  spokes:
    - spoke: madrid-dc1
      role: branch-edge
      data_residency: loose
      offline_tolerance: degraded
      sync_interval: 15m
    - spoke: barcelona-dc1
      role: sovereign-edge
      data_residency: strict
      offline_tolerance: full
      sync_interval: 1h  # menos frecuente porque asume menos cambios
    - spoke: cdn-eu-west-1
      role: regional-cache
      data_residency: none
      offline_tolerance: full
      sync_interval: 5m
```

Esto es un **nuevo tipo de bundle** distinto al de GitOps. Es la "config de topología", separada de la "config de agentes".

### 6.8. UI (cuando llegue)

Un `/admin/federation` que muestra:
- Mapa de spokes (lista con su rol, último sync, status).
- Botón "Force sync".
- Gráfico de "cuándo se sincronizó cada spoke".
- Diff entre bundle del hub y estado actual del spoke.

### 6.9. Tests críticos de Variante 1

1. **Spoke nuevo se sincroniza correctamente** la primera vez: bundle entero, sha guardado.
2. **Sync idempotente**: ejecutar el mismo sync 3 veces → segundo y tercero son no-op.
3. **Spoke offline**: el job de sync falla, `sync_status=failed`, no rompe nada. Al volver, el siguiente sync reintenta y se recupera.
4. **Spoke con agente local**: el sync del hub no borra el agente local.
5. **Conflict por timestamp**: si el hub tiene un agente más nuevo que el spoke, el del hub gana (last-write-wins por timestamp del bundle).
6. **Dry-run**: `POST /api/v1/admin/federation/sync?dry_run=true` calcula el plan sin aplicar.
7. **Audit completo**: cada sync queda en `bundle_imports` con `source='federation:{hub_id}'`.
8. **Token expiry**: si el API key del spoke expira, el sync falla con error claro, no 500 críptico.

---

## 7. Diseño de la Variante 2 (horizonte)

### 7.1. Knowledge local con sync opcional

```sql
ALTER TABLE gratia.knowledge ADD COLUMN replication_scope TEXT NOT NULL DEFAULT 'local';
-- 'local' = solo vive en su spoke
-- 'shared' = replicable a otros spokes vía hub
-- 'global' = el hub lo define y se replica a todos
```

El sync de knowledge no es via bundle (los chunks son binarios, no caben en un bundle declarativo). Es un **endpoint dedicado**:

```http
GET  /api/v1/federation/knowledge/catalog      # qué knowledge está disponible en qué spoke
GET  /api/v1/federation/knowledge/{id}/stream  # descarga los chunks de un knowledge
POST /api/v1/federation/knowledge/sync         # pull de knowledge desde un spoke peer
```

### 7.2. Identidad federada (JWT con JWKS del hub)

- Hub emite tokens JWT firmados con clave RSA.
- Hub expone `.well-known/jwks.json` con la clave pública.
- Spokes cachean la JWKS por 1h, validan localmente.
- Cero round-trip por request.

**Esquema del JWT:**
```json
{
  "sub": "user-uuid",
  "email": "user@acme.com",
  "tenant": "acme-corp",
  "spoke": "madrid-dc1",
  "roles": ["developer"],
  "iat": 1719988800,
  "exp": 1719992400
}
```

> Nota: el claim `spoke` puede valer `"any"` cuando el user es global del tenant y puede autenticarse en cualquier spoke.

El claim `spoke` limita a qué spokes puede ir el user. Si el user tiene `spoke="any"`, puede autenticarse en cualquier spoke del tenant.

### 7.3. Búsqueda federada

Solo para agentes con `federation_search_enabled=true`. Cuando un agente en spoke A hace search:

```go
if agent.FederationSearchEnabled {
    peers := federation.PeersForKnowledge(knowledge_id)
    for _, peer := range peers {
        go federation.RemoteSearch(peer, query, topK)  // gRPC streaming
    }
    // RRF merge local + remoto
}
```

**Limitaciones:** topK tiene que ser bajo (<10) y el SLA de latencia tiene que aceptar 200-500ms extra. Si no, el agente no debe tener `federation_search_enabled`.

---

## 8. Riesgos y mitigaciones

| Riesgo | Probabilidad | Impacto | Mitigación |
|---|---|---|---|
| **Spoke queda desincronizado durante días** y al volver aplica un bundle de hace 1 semana con breaking changes | Media | Alto | Dry-run antes de aplicar; phased rollout (1% de spokes primero); bundle lleva `gratia_version` con semver, el spoke rechaza bundles incompatibles con su versión |
| **El hub se cae y los spokes quedan mudos** (Variante 1 sin offline) | Media (single point of failure) | Alto | Variante 2 introduce cache local de bundle. El spoke con `offline_tolerance=full` sigue sirviendo con la última config. |
| **RLS de Postgres introduce bugs sutiles** (queries que olvidan el tenant) | Alta | Medio | Sin RLS en V1. `WHERE tenant_id = ?` explícito en cada query. Code review checklist incluye "tenant filter?" |
| **Replicación de embeddings introduce coste 2x** (chunk en hub + chunk en N spokes) | Alta (si Variante 2) | Alto | Solo knowledge con `replication_scope=shared` se replica. El resto es local. Coste acotado por configuration. |
| **Búsqueda federada degrada latencia del agente** | Alta (si se usa masivamente) | Alto | Feature flag por agente. Default OFF. Métricas para detectar overuse. |
| **El admin de un spoke no entiende la topología** y modifica agentes que el hub va a sobreescribir | Alta | Medio | El spoke recibe 403 al intentar modificar agentes que vienen del hub. UI muestra "este agente es managed by hub X". |
| **Cumplimiento normativo del spoke**: el admin de un spoke que opera en una jurisdicción con requisitos distintos al hub | Media | Alto | El `data_residency=strict` flag impide que el spoke envíe nada al hub. Validar en código (no en confianza del admin). |
| **Spoke sin LLMs disponibles** (el hub tiene keys, el spoke no) | Media | Alto | El bundle de `llms` lleva `api_key: ${ENV_VAR}`. El spoke valida que la env var exista ANTES de aplicar. Si no, el sync falla con error claro. |
| **Tests E2E requieren 2 instancias de GratiaMesh levantadas** | Alta | Bajo | docker-compose con `gratia-hub` + `gratia-spoke` + `pg-hub` + `pg-spoke` + red aislada. CI matrix. |

---

## 9. Out of scope explícito

- **Multi-tenant SaaS con billing/metering por tenant.** Eso es P3 (TODO_DEFERRED §5 "Multitenant System"). Federación es multi-tenant técnico; billing es otra cosa.
- **Replicación de embeddings entre instancias con modelos distintos.** Si hub usa OpenAI text-embedding-3-large y spoke usa local sentence-transformers, los embeddings no son comparables. **Decisión: el bundle de `llms` fija el modelo por tenant.** No se federan embeddings entre tenants con modelos distintos.
- **Chat federado en tiempo real** (un usuario en spoke A inicia chat que se enruta a spoke B). Eso es messaging distribuido, no es lo que pide la idea.
- **DR cross-region con failover automático.** Eso es HA clásico, no federación. Cubierto por DEPLOY.md §HA.
- **Cross-tenant queries** (un admin de hub ve los datos de todos los spokes). Esto **es** una feature que se puede querer (compliance, debugging), pero introduce problemas de privacidad serios. **Decisión por defecto: NO cross-tenant queries. Solo el admin de su propio spoke ve sus datos.** El admin de hub puede ver la topología y los sync logs, no los datos.
- **Compliance declarativo inter-instancia** (que un agente del spoke no pueda invocar un tool del hub sin pasar por la policy del hub). Eso es Fase 4+, no Variante 1.
- **Federación de River jobs** (jobs que se ejecutan en un spoke y reportan a un job de hub). Variante 3.
- **Migración de instancias existentes a multi-tenant** sin downtime. La migration 00030_tenants hace el camino happy. Downtime es aceptable en V1 (es un single binary, restart limpio).

---

## 10. Plan de implementación (NO empezar antes de Fase 0)

> Esto es la secuencia, no es código. Cada paso es un OpenSpec separado.

### Paso previo (PREREQUISITO, ya en P2)
- **P_RBAC_OIDC:** ejecutar `PLAN_RBAC_AND_KEYCLOAK.md`. Introduce `tenant_id` en users, roles, permissions. NO introduce tenant_id en agents/knowledge/llms todavía.

### Paso 0 — Multi-tenant core (~3 semanas)
- T0.1: Migration 00030 con `gratia.tenants` + `tenant_id` en agents/knowledge/llms/app_settings/chat_sessions/usage_log.
- T0.2: `internal/tenant/` paquete: `ctx`, middleware `TenantResolver`, helper `FromContext`.
- T0.3: Modificar todos los queries sqlc para incluir `tenant_id = $X` y crear/actualizar con `tenant_id`.
- T0.4: Seed inicial: crear tenant root, migrar admin, migrar datos existentes.
- T0.5: Tests: aislamiento de tenant, queries cross-tenant prohibidas, RLS bypass explícito para admin root.
- T0.6: E2E: dos tenants en el mismo binario, cada uno con sus agentes, no se ven entre sí.

### Paso 1 — Bundle GitOps (REQUISITO de Federación Fase 1)
- Ejecutar `GITOPS_PLAN.md` Fase 1 (export/import discreto). Migration 00031 = `bundle_imports`.
- Sin este paso, Federación Variante 1 no tiene cómo sincronizar config.

### Paso 2 — Federación Variante 1 (Hub declarativo, ~2-3 semanas)
- T2.1: Migration 00032 con `gratia.federation_topology`.
- T2.2: `internal/federation/` paquete: `Hub`, `Spoke`, `SyncJob`, `LeaseLock`.
- T2.3: Job River `federation_pull` con `SKIP LOCKED` (patrón ya conocido).
- T2.4: Endpoints admin de spoke (`/api/v1/admin/federation/*`).
- T2.5: Preset de topología (YAML nuevo, distinto al bundle de GitOps).
- T2.6: UI `/admin/federation` (mapa, status, force sync).
- T2.7: Tests E2E: docker-compose con hub + spoke + pg-hub + pg-spoke.
- T2.8: Docs `docs/FEDERATION_OPERATIONS.md` (cómo añadir un spoke, cómo diagnosticar sync fallido).

### Paso 3 — Federación Variante 2 (Autonomía local, ~4-6 semanas, OPCIONAL)
- Solo si Paso 2 demuestra tracción real (mínimo 3 spokes en producción de 1+ cliente).
- Identidad federada con JWKS.
- Knowledge con replication_scope.
- Búsqueda federada opt-in.
- UI: configuración de topología visual (mapa con drag-and-drop de "este knowledge va a este spoke").

### Paso 4 — Federación Variante 3 (Mesh, ~6-8 semanas, NUNCA por defecto)
- Solo si Paso 3 demuestra conflictos reales.
- Locking optimista estilo git PR.
- Replicación bidireccional de agentes con merge.
- UI de PR approval.

---

## 11. Lo que falta decidir antes de Fase 0

> Estas son preguntas que se responden en OpenSpec, no en este doc. Pero conviene que las tengas en mente.

1. **Slug de tenant: ¿case-sensitive? ¿Unicode? ¿max length?** Detalles operacionales que bloquean la migration.
2. **¿Qué pasa si un usuario tiene cuenta en dos tenants?** ¿Email con sufijo de tenant? ¿Email global + claim de tenant en el JWT? Esto es OIDC+RBAC, pero condiciona el modelo de datos.
3. **¿El admin de hub puede ver datos de spokes?** Decisión por defecto: NO. Pero el ICP de SaaS gestionado pide que SÍ. ¿Se hace configurable?
4. **¿Un spoke puede ser spoke de dos hubs?** Mi instinto: NO, complica el modelo. Pero un grupo empresarial con dos holdings querría esto. Documentar como "no soportado en V1".
5. **¿El bundle federado respeta `locked` por recurso?** Sí, debería. El sync de Variante 1 NO debe pisar un agente que el admin de spoke marcó como `locked`.
6. **¿Qué pasa si un spoke y un hub tienen versiones distintas de GratiaMesh?** El bundle lleva `gratia_version`. El spoke rechaza bundles incompatibles. ¿Cuál es la matriz de compatibilidad? Decisión: minor version compatible, major incompatible.
7. **¿El sync de Variante 1 es pull-only o también push?** Por defecto pull. Push es Variante 3.
8. **¿El bundle federado incluye usuarios?** NO en V1. Los usuarios son locales a cada instancia, identificados por email. El SSO/OIDC los unifica (cuando llegue).

---

## 12. Veredicto final (1 línea)

**Construir Federación Variante 1 (Hub declarativo) DESPUÉS de tener Fase 0 (multi-tenant) y GitOps_Fase1 operativos. NO antes. NO Variante 2 ni 3 por defecto — son horizontes a 6-12 meses si la tracción lo pide.**

---

## Anexo A — Mapeo estado actual → fase de federación

| Componente | Hoy | Después de Fase 0 | Después de Variante 1 | Después de Variante 2 |
|---|---|---|---|---|
| `gratia.users` | sin tenant_id | tenant_id (nullable para admin root) | igual | igual + OIDC con claim tenant |
| `gratia.agents` | sin tenant_id | tenant_id | igual + sync unidireccional desde hub | igual + sync bidireccional opcional |
| `gratia.knowledge` | sin tenant_id | tenant_id | igual + solo local en spoke | + replication_scope=shared\|global + sync opcional |
| `gratia.llms` | sin tenant_id | tenant_id | igual + sync desde hub | igual |
| `gratia.app_settings` | singleton | UNIQUE(tenant_id) | igual + sync con merge selectivo | igual |
| `gratia.chat_sessions` | sin tenant_id | tenant_id | local en spoke (no sync) | local |
| `gratia.usage_log` | sin tenant_id | tenant_id | local en spoke (no sync) | local + push periódico al hub para agregación |
| `gratia.tenants` (nuevo) | — | creado | + `kind`, `parent_id`, `data_residency`, `offline_tolerance` | igual |
| `gratia.federation_topology` (nuevo) | — | — | creado | igual |
| `gratia.bundle_imports` | — | — | creado (migration 00031 de GitOps) | igual |
| `gratia.oidc_*` (nuevo) | — | — | — | creado (PLAN_RBAC_AND_KEYCLOAK) |

## Anexo B — Patrones de la industria consultados (mentalmente)

- **Kubernetes multi-cluster (kubefed, Cluster API, ArgoCD ApplicationSet):** el patrón hub-and-spoke con pull reconciler. Misma idea, dominio distinto. La lección: **kube-admins prefieren pull (ArgoCD) sobre push** porque es más fácil de razonar y debuggear.
- **GitOps bundle (Helmfile, Kustomize):** ya cubierto por `GITOPS_PLAN.md`. Federación es esencialmente "GitOps aplicado entre instancias en vez de entre git y una instancia".
- **CRDT y Operational Transform:** los dos patrones de resolución de conflictos distribuidos. GratiaMesh no encaja en CRDT natural (config no es counter ni set). OT es overkill para 1 admin por tenant. Locking optimista es el sweet spot.
- **Service mesh (Istio, Linkerd):** la topología federada es conceptualmente un service mesh para LLM apps. Istio tiene "control plane" + "data plane" que es exactamente hub + spoke. **Diferencia:** Istio no mueve estado de aplicación, solo config. Federación sí mueve config.
| **CDN (Cloudflare, Fastly):** el "regional-cache" perfil es literalmente un CDN. Sin estado de aplicación, solo config replicada. Si GratiaMesh se vendiera como "tu config en el edge del usuario", ese perfil es el patrón. |
| **Multi-tenant SaaS (Auth0, Stripe):** el patrón de tenant + row-level isolation + RBAC + audit es lo que ya hace Auth0. Pero Auth0 es **centralizado** (1 cluster, muchos tenants). Federación es Auth0 si Auth0 corriera en 20 regiones con 20 admins cada uno. |
| **CockroachDB / YugabyteDB (distributed SQL):** hacen replicación geográfica con consenso. Inspiración para el "el hub es la fuente de verdad, los spokes son read replicas con escritura offline". **Diferencia:** CockroachDB resuelve conflictos automáticamente. GratiaMesh no puede (config es semántica, no se puede hacer CRDT). |
| **Apache Kafka + Kafka Connect:** el patrón de "hub publica eventos, spokes consumen" es la forma natural de propagar cambios de config. Variante 2+ podría usar Kafka interno, pero introduce una dependencia enorme. **Decisión: NO Kafka. El bundle + `gratia.background_jobs` (custom queue, no River) es suficiente para Variante 1.** |

---

## 13. Flujo funcional detallado (vínculo spoke → hub)

> **Audiencia:** cuando se implemente Variante 1, esta sección es la **especificación funcional** que escribe el comportamiento. No es código. Es lo que la UI muestra, lo que la API expone, y cómo el sistema responde.

> **Corrección al plan original:** el sync de Federación NO usa River (River nunca entró al binario — confirmado en `BACKGROUND_JOBS_QUEUE_PLAN.md` §1). Usa la cola custom `gratia.background_jobs` con kind nuevo `FederationPullJob` y `FederationUsagePushJob`. La UI admin de jobs ya existe (`/admin/background-jobs`) y la pausa por kind (`background_job_kind_policy`) ya está implementada — el admin de hub puede pausar sync de un spoke sin tocar el spoke.

### 13.1. Conceptos del modelo funcional

| Concepto | Qué es | Dónde vive | Quién lo crea |
|---|---|---|---|
| **Hub** | Nodo autoritativo de un tenant con `kind='hub'` | `gratia.tenants` | El operador al instalar |
| **Spoke** | Nodo subordinado con `kind='spoke'`, `parent_id` apunta al hub | `gratia.tenants` | El admin del spoke en su propia instalación |
| **Pairing request** | Petición de vínculo iniciada por el spoke | `gratia.federation_pairings` (nueva) | El admin del spoke |
| **Link** | Vínculo aceptado entre hub y spoke con perfil concreto | `gratia.federation_topology` | El admin del hub al aceptar |
| **Profile** | Configuración del vínculo (rol, residencia, offline, sync_interval, auth_mode) | `gratia.federation_topology` + subtabla | El admin del hub al aceptar o reconfigurar |
| **Pairing token** | Token de un solo uso que el spoke entrega al hub para probar identidad | Generado en el hub al aprobar; el spoke lo introduce | El admin del hub |
| **Spoke API key** | Credencial de larga duración que el spoke usa para llamar al hub | `gratia.api_keys` con scope nuevo | El admin del hub tras aceptar |
| **FederationPullJob** | Job que encola el hub para que un spoke se sincronice | `gratia.background_jobs` con `kind='FederationPullJob'` | El hub periódicamente (push) o el spoke on-demand (pull) |
| **FederationUsagePushJob** | Job que encola el spoke para subir usage al hub | `gratia.background_jobs` con `kind='FederationUsagePushJob'` | El spoke periódicamente |

### 13.2. Estado del vínculo: máquina de estados

```
                  POST /api/v1/federation/pairings
                  (spoke → su propio endpoint, NO al hub)
   spoke_init ──────────────────────────────► pairing_pending
        ▲                                          │
        │                                          │ spoke notifica al hub
        │                                          │ con pairing_request_id
        │                                          ▼
        │                                    pairing_notified
        │                                          │
        │       admin hub rechaza                │ admin hub acepta + elige perfil
        │              │                          │
        │              ▼                          ▼
        └────── pairing_rejected            link_active
                                                 │
                                                 │ admin hub reconfigura
                                                 ▼
                                            link_reconfiguring
                                                 │
                                                 │ admin spoke o hub rompe vínculo
                                                 ▼
                                            link_revoked
```

**Tabla de transiciones:**

| De | A | Trigger | Quién | Efecto |
|---|---|---|---|---|
| `spoke_init` | `pairing_pending` | Spoke admin: `POST /api/v1/federation/pairings` con `{hub_url, pairing_label, public_key}` | spoke | Crea fila en `federation_pairings` con `state=pairing_pending`, genera `pairing_secret` (que el admin del spoke NO ve — el hub lo verá al notificar) |
| `pairing_pending` | `pairing_notified` | Spoke hace `POST {hub_url}/api/v1/federation/pairings/notify` con `{pairing_request_id, spoke_endpoint, spoke_public_key}` | spoke (background job) | El hub marca la notificación como recibida. El admin del hub ve el request en su UI. |
| `pairing_notified` | `link_active` | Hub admin: `POST /api/v1/federation/pairings/{id}/approve` con `{profile, spoke_name, spoke_slug, auth_mode, ...}` | hub | Crea `federation_topology` con el perfil elegido. Emite un `pairing_token` que el spoke usa para completar el handshake. |
| `link_active` | `link_active` (update) | Hub admin: `PATCH /api/v1/federation/links/{id}` con cambios de perfil | hub | Actualiza `federation_topology` (sync_interval, role, data_residency, offline_tolerance, auth_mode). El próximo sync del spoke recoge el cambio. |
| `link_active` | `link_revoked` | Hub admin: `POST /api/v1/federation/links/{id}/revoke` con `{reason}` | hub | Marca topology `enabled=false`, revoca la spoke_api_key, encola un job de limpieza. |
| `link_active` | `link_revoked` | Spoke admin: `POST /api/v1/federation/link/revoke` con `{reason}` | spoke | Similar, pero desde el lado del spoke. El hub se entera en el próximo intento de sync. |
| `pairing_notified` | `pairing_rejected` | Hub admin: `POST /api/v1/federation/pairings/{id}/reject` con `{reason}` | hub | Marca la petición como rechazada. El spoke recibe la respuesta en su próximo polling. |
| cualquier estado | `pairing_pending` | Hub admin: `POST /api/v1/federation/pairings/invite` con `{spoke_endpoint, ...}` | hub | El hub inicia el vínculo (caso inverso: hub invita a un spoke). Genera `invitation_token` que el spoke introduce. |

### 13.3. Flujo paso a paso: spoke pide vínculo (caso normal)

**Premisa:** ambos nodos (hub y spoke) están en sus tenants respectivos. Ambos tienen admin `admin@hub.example` y `admin@spoke.example`. La multi-tenancy (Fase 0) ya está activa en ambos.

**Paso 1 — Admin del spoke ve la opción en su UI**

El admin del spoke entra a `/admin/federation` y ve un panel "Link to a hub" con campos:
- Hub URL: `https://hub.acme.com`
- Label (opcional): "Producción Acme"
- Spoke public key: se genera automáticamente al cargar la página (RSA 2048, el spoke guarda la clave privada en `app_settings` cifrada con `GRATIA_SECRET`)

**Paso 2 — Spoke crea pairing request (en su propia DB)**

```
POST /api/v1/federation/pairings
{
  "hub_url": "https://hub.acme.com",
  "label": "Producción Acme",
  "spoke_public_key": "-----BEGIN PUBLIC KEY-----...",
  "spoke_metadata": {
    "region": "eu-west-1",
    "version": "2.0.0",
    "capabilities": ["sync_pull", "usage_push", "offline_tolerance"]
  }
}

→ 201 Created
{
  "pairing_request_id": "uuid",
  "state": "pairing_pending",
  "next_action": "Spoke will notify hub in <60s. Check back or wait for confirmation."
}
```

**Lo que pasa internamente:**
- Se crea fila en `federation_pairings` con `state=pairing_pending`, `hub_url`, `spoke_public_key`, `spoke_metadata`.
- Se encola `FederationPairingNotifyJob` con priority=5, scheduled_at=now+1s.
- La respuesta NO incluye secretos — el `pairing_secret` se queda en el hub, no en el spoke.

**Paso 3 — Spoke notifica al hub (job background, no bloquea al admin)**

El job `FederationPairingNotifyJob` se ejecuta en el spoke (con su API key interna) y hace:

```
POST {hub_url}/api/v1/federation/pairings/notify
Authorization: Bearer {spoke_internal_jwt}
{
  "pairing_request_id": "{uuid}",  // el ID que generó el spoke
  "spoke_endpoint": "https://spoke-mad.acme.com",
  "spoke_public_key": "-----BEGIN PUBLIC KEY-----...",
  "spoke_metadata": { ... },
  "timestamp": 1719988800,
  "nonce": "random-32-bytes"
}
```

El hub valida:
- `pairing_request_id` existe y está en `pairing_pending` (o crea uno nuevo si el hub no lo conoce — caso "hub invita al spoke").
- La firma con `spoke_public_key` de `{pairing_request_id, spoke_endpoint, timestamp, nonce}` es válida.
- El timestamp está dentro de ±5min (anti-replay).
- El nonce no se ha usado (tabla `federation_nonces` con TTL 10min).

Si todo OK, el hub crea fila en `federation_pairings_hub` (vista del hub) con `state=pairing_notified`.

**Paso 4 — Admin del hub ve el request en su UI**

El admin del hub entra a `/admin/federation/requests` y ve:
- Lista de pairing requests pendientes con: spoke_endpoint, label, spoke_metadata, fecha, spoke_public_key fingerprint.
- Para cada uno: botones **Approve**, **Reject**, **View details**.

Al hacer click en **Approve**, se abre un formulario con:
- **Spoke name** (slug que identifica al spoke en el hub, único): `madrid-dc1`
- **Spoke display name** (humano): `Madrid DC1`
- **Profile preset** (dropdown):
  - `sovereign-edge` (datos estrictos, offline-first)
  - `branch-edge` (datos locales + auth central)
  - `regional-cache` (réplica pura)
  - `custom` (manual)
- Si `custom`, los 3 campos:
  - `data_residency`: strict | loose | none
  - `offline_tolerance`: none | degraded | full
  - `replication_role`: child (en V1, solo child)
- **`auth_mode`** (decisión crítica, ver §13.5):
  - `hub_managed` (usuarios del hub; el spoke valida tokens del hub)
  - `spoke_managed` (usuarios del spoke; el hub no sabe nada; el spoke sincroniza con el hub solo configs)
  - `hybrid` (usuarios locales + delegación OIDC al hub para SSO corporativo)
- **`sync_interval`**: `2m`, `15m`, `1h`, `6h`, `24h` (default `15m`)
- **`enabled`**: bool (default true)
- Notas (textarea libre, queda en audit)

**Paso 5 — Hub admin aprueba**

```
POST /api/v1/federation/pairings/{id}/approve
{
  "spoke_name": "madrid-dc1",
  "spoke_display_name": "Madrid DC1",
  "profile": "branch-edge",
  "auth_mode": "hub_managed",
  "sync_interval": "15m",
  "enabled": true,
  "notes": "Producción Madrid. Aprobado por JMC."
}

→ 200 OK
{
  "link_id": "uuid",
  "spoke_name": "madrid-dc1",
  "pairing_token": "single-use-jwt-with-15min-ttl",
  "next_action": "Provide pairing_token to spoke admin to complete handshake."
}
```

**Lo que pasa internamente:**
- Se crea fila en `federation_topology` con todos los campos.
- Se genera `pairing_token` (JWT firmado por el hub, TTL 15min, claims: `link_id`, `spoke_name`, `hub_tenant_id`, `iat`, `exp`).
- Se encola `FederationLinkActivatedJob` para que el hub prepare el bundle inicial.
- Se emite audit event `federation.link.approved` con `actor_user_id`, `link_id`, `profile`, `auth_mode`, `notes`.

**Paso 6 — Admin del hub entrega el pairing_token al admin del spoke**

Esto es **fuera de banda**: email, Slack, llamada, el método que sea. El pairing_token es de un solo uso y有效期 15 min, así que el admin del hub tiene que dárselo al admin del spoke relativamente rápido.

**Paso 7 — Admin del spoke completa el handshake**

En `/admin/federation` del spoke, el admin ve el request en estado `pairing_notified` (el hub ya respondió), y un campo para introducir el `pairing_token`.

```
POST /api/v1/federation/pairings/{id}/complete
{
  "pairing_token": "eyJhbGciOi..."
}

→ 200 OK
{
  "link_id": "uuid",
  "hub_tenant": "acme-corp",
  "spoke_api_key": "gratia_spoke_...long-secret...",
  "spoke_endpoint": "https://spoke-mad.acme.com",
  "next_action": "Spoke will perform initial sync within 60s."
}
```

**Lo que pasa internamente:**
- El spoke valida el `pairing_token` con la `hub_public_key` (que ya tenía cacheada del paso 3).
- El spoke extrae `link_id` y `spoke_name` del token.
- El hub emite una `spoke_api_key` de larga duración (rotable) con scope `federation:sync`.
- Se encola `FederationPullJob` con priority=10 (alta, primera vez), `kind=FederationPullJob`, `link_id=uuid`, `is_initial=true`.

**Paso 8 — Spoke hace el primer sync (background, async)**

El job `FederationPullJob` se ejecuta en el spoke (NO en el hub — el spoke hace pull):

1. Llama `GET {hub_url}/api/v1/federation/links/{link_id}/bundle?scope=agents,llms,guardrails,app_settings` con `Authorization: Bearer {spoke_api_key}`.
2. Hub valida la API key, scope, y que el link está activo.
3. Hub genera el bundle (mismo formato que `GITOPS_PLAN` Fase 1) con la config del tenant del hub.
4. Hub **firma el bundle** con la `hub_signing_key` (RSA, el spoke cachea la pública).
5. Hub responde con el bundle + firma + `gratia_version` + `manifest_sha256`.
6. Spoke valida la firma.
7. Spoke aplica el bundle con `?strategy=merge&dry_run=true` localmente (en su propia DB).
8. Si dry-run OK, aplica con `dry_run=false`.
9. Spoke guarda en `bundle_imports` con `source='federation:{link_id}'`.
10. Spoke actualiza `federation_topology.last_sync_at`, `last_sync_sha`, `sync_status='synced'`.

**Errores y recuperación:**

| Error | Comportamiento |
|---|---|
| Hub inalcanzable (timeout, DNS) | `sync_status='failed'`, `last_error="connection refused"`. El job se reintenta con backoff exponencial (1m, 5m, 15m, 1h, 6h, 24h). |
| Hub responde 401 (api_key inválida) | `sync_status='failed'`, `last_error="auth: invalid spoke_api_key"`. NO se reintenta automáticamente. El admin del spoke ve el error y tiene que regenerar la api_key con el hub. |
| Hub responde 403 (link deshabilitado) | `sync_status='degraded'`. Reintento cada `sync_interval`. |
| Bundle con `gratia_version` incompatible | `sync_status='failed'`, no se aplica. El admin del spoke ve "hub version X.Y incompatible con mi versión A.B". |
| Dry-run falla (ej. API key `${ENV}` no existe en spoke) | `sync_status='failed'`, `last_error="import dry-run: missing env var OPENROUTER_API_KEY"`. NO se aplica. El admin del spoke configura la env var y force-sync manual. |
| Aplicación parcial falla (un recurso falla mid-import) | Transacción por recurso (atómico). Recursos exitosos quedan aplicados. `sync_status='degraded'`, `last_error` lista los que fallaron. Próximo sync aplica los que faltan. |

### 13.4. Flujo: hub reconfigura el perfil de un spoke activo

El admin del hub quiere cambiar `sync_interval` de `15m` a `5m` para un spoke específico.

```
PATCH /api/v1/federation/links/{link_id}
{
  "sync_interval": "5m",
  "notes": "Subir frecuencia por evento de Q4"
}
```

**Lo que pasa:**
- Hub actualiza `federation_topology.sync_interval='5m'`.
- Hub encola un `FederationForcePullJob` con `link_id`, `reason='config_change'`.
- Cuando el spoke hace su próximo sync (o el hub le notifica vía un job push opcional), recoge la nueva config.
- El `sync_interval` se aplica en el spoke, no en el hub: el spoke decide cuándo hacer pull.

**Decisión:** ¿el hub puede forzar un sync inmediato? **Sí**, vía un endpoint `POST /api/v1/federation/links/{link_id}/force_pull` que encola `FederationForcePullJob` con `scheduled_at=now`. El spoke lo recoge en su próximo poll (típicamente <60s, configurable).

### 13.5. Decisión de auth: hub_managed vs spoke_managed vs hybrid

Este es el punto más delicado de la configuración del perfil. El admin del hub decide al aprobar, pero **puede cambiarlo después** (reconfigurando el link).

**`auth_mode='hub_managed'` (recomendado por defecto)**
- El hub es la fuente de verdad de usuarios.
- Cuando un usuario hace login en el spoke, el spoke **redirige al hub** (vía OIDC) o **valida un JWT emitido por el hub** (vía JWKS público).
- El spoke no tiene su propia tabla de passwords; solo cachea sesiones (opcional).
- Costo: depende del hub, latencia añadida si el hub está lejos.
- Ventaja: SSO corporativo funciona; un usuario creado en el hub existe en todos los spokes.
- Implementación: requiere que `PLAN_RBAC_AND_KEYCLOAK.md` esté implementado (OIDC). Si no, el spoke puede usar JWT con JWKS solo para usuarios admin; los usuarios finales son locales.

**`auth_mode='spoke_managed'`**
- El spoke tiene sus propios usuarios, completamente independiente del hub.
- El hub no sabe qué usuarios existen en cada spoke; solo ve "este spoke tiene N usuarios".
- Los usuarios del spoke **no pueden** hacer SSO corporativo.
- Costo: bajo, simple.
- Ventaja: el spoke puede operar 100% offline; no necesita al hub para nada operacional.
- Desventaja: GTM/compliance pierde visibilidad (un "empleado despedido" sigue teniendo cuenta en el spoke hasta que el admin local lo borre).

**`auth_mode='hybrid'`**
- El spoke tiene sus propios usuarios locales (los que crea su admin).
- Adicionalmente, el hub puede **delegar identidades** al spoke vía OIDC: si el usuario hace "Sign in with Hub SSO", el hub autentica, devuelve un JWT, y el spoke crea un user local con `auth_source='hub_oidc'`.
- Los usuarios `hub_oidc` se revocan automáticamente cuando el hub los deshabilita (el spoke lo detecta en el próximo sync o por evento de invalidación de token).
- Costo: medio, requiere OIDC en el hub.
- Ventaja: combina autonomía local con SSO cuando hace falta.
- Caso de uso típico: ayuntamiento con usuarios locales (funcionarios) + empleados de la empresa matriz que vienen por SSO corporativo.

**Restricciones por perfil canónico:**

| Perfil | auth_mode permitido | Por qué |
|---|---|---|
| `sovereign-edge` | `spoke_managed` o `hybrid` | Si los datos son estrictos, el hub no debería poder emitir identidades que operen sobre ellos. |
| `branch-edge` | los tres | Caso normal de sucursal: a veces SSO, a veces local. |
| `regional-cache` | `hub_managed` | Si es solo caché, no tiene sentido que tenga usuarios propios. |

**Decisión por defecto:** `hub_managed` para `branch-edge`, `spoke_managed` para `sovereign-edge`, `hub_managed` para `regional-cache`. El admin del hub puede override.

### 13.6. Flujo: spoke sube usage al hub (la otra dirección)

El hub quiere ver cuántos tokens consume cada spoke para FinOps agregado. Esto es independiente del sync de config.

**Periodicidad:** configurable por link, default `5m`.

**Job:** `FederationUsagePushJob`, encolado en el spoke cada `usage_push_interval`.

**Lo que se sube (NO datos de usuario, solo agregados):**

```json
{
  "link_id": "uuid",
  "window_start": 1719988800,
  "window_end": 1719989100,
  "metrics": {
    "chat_sessions": 142,
    "chat_messages": 1203,
    "tokens_in": 1847291,
    "tokens_out": 412837,
    "agent_runs": 87,
    "errors": 3,
    "unique_users": 18
  },
  "by_agent": [
    { "agent_indicator": "code-assistant", "tokens_in": 892341, "tokens_out": 198234, "runs": 41 },
    { "agent_indicator": "edu-tutor", "tokens_in": 512000, "tokens_out": 120000, "runs": 23 }
  ],
  "by_llm": [
    { "llm_name": "openrouter-gemini-flash", "tokens_in": 1200000, "tokens_out": 300000 },
    { "llm_name": "openrouter-llama-3.3-70b", "tokens_in": 400000, "tokens_out": 80000 }
  ]
}
```

**Lo que NO se sube:**
- Contenido de mensajes (privacidad).
- Embeddings o chunks.
- Nombres de usuarios (solo `count(unique_users)`).
- Errores con stack traces (solo `count`).

**Endpoint del hub:** `POST /api/v1/federation/links/{link_id}/usage` con la spoke_api_key.

**Lo que hace el hub:**
- Valida autenticación.
- Inserta en `federation_usage_rollup` (tabla nueva, agregados por tenant + spoke + ventana de tiempo).
- Trigger interno: `usage_quota` global del tenant ahora descuenta de TODOS los spokes.

**Si el hub está offline:** el spoke acumula localmente en `federation_usage_buffer` (tabla nueva) y sube cuando vuelve. Buffer tiene TTL de 7 días; si pasa eso sin subir, se dropea con warning (preferible a falsear métricas).

### 13.7. Flujo: hub reconfigura agentes/skills/conocimientos del spoke

El admin del hub quiere crear un nuevo agente que esté disponible en todos los spokes.

**Lo que pasa:**

1. Admin del hub crea el agente vía `POST /api/v1/agents` (con `tenant_id=hub_tenant`). Esto ya existe, sin cambios.
2. Hub marca el agente con `replication_scope='shared'` (campo nuevo en `agents`).
3. Próximo sync de cada spoke (en su `sync_interval`):
   - El bundle del hub ahora incluye ese agente.
   - El spoke lo aplica con `strategy=merge` → crea fila local con `tenant_id=spoke_tenant` y `source='federation:{link_id}'`.
4. El agente queda **readonly** en el spoke (no se puede modificar vía UI; cualquier intento recibe 403 "managed by hub").
5. Si el hub edita el agente, próximo sync → spoke aplica update.
6. Si el hub borra el agente:
   - Con `strategy=merge`: el spoke lo conserva (no se borra).
   - Con `strategy=replace` (config por link): el spoke lo borra.
   - **Decisión por defecto:** `merge` para Variante 1. Borrar desde hub es opt-in.

**Knowledge con `replication_scope='shared'`:**
- Igual que agentes, pero el contenido (chunks, embeddings) se replica vía endpoint dedicado `GET /api/v1/federation/links/{link_id}/knowledge/{id}/stream` (streaming HTTP/2 para archivos grandes).
- El spoke guarda los chunks localmente y los indexa con el `embedding_llm_id` que el bundle del hub define.

**Lo que NO se replica de un agente:**
- `agent_runs` (es runtime, local al spoke).
- `chat_sessions`, `chat_messages` (es runtime).
- `usage_log` (se sube agregado, ver §13.6).

### 13.8. Flujo: diagnóstico cuando algo va mal

El admin del spoke ve `sync_status='failed'` en su UI. Quiere saber qué pasa.

**UI `/admin/federation` del spoke muestra:**
- Estado del link: `active | degraded | failed | revoked`
- Perfil y configuración efectiva (sync_interval, role, data_residency, etc.)
- Último sync: timestamp, sha, duración
- Error del último sync: texto completo
- Historial de syncs (últimos 50): estado, duración, plan aplicado (cuántos creates/updates/skips)
- Botón "Force sync now"
- Botón "Pause automatic sync"
- Botón "View bundle diff" (qué cambiaría si aplicara ahora)
- Botón "Revoke link" (con confirmación y campo de motivo)

**UI `/admin/federation/links/{id}` del hub muestra:**
- Estado del spoke: misma info que el spoke ve
- Además: histórico de usage agregado del spoke, link al dashboard FinOps global
- Botón "Reconfigure profile" (cambia sync_interval, role, etc.)
- Botón "Rotate spoke_api_key" (genera nueva, la anterior sigue válida 24h para transición)
- Botón "Revoke link"

**Logs estructurados (cada sync emite):**

```json
{
  "timestamp": 1719988800,
  "link_id": "uuid",
  "spoke_name": "madrid-dc1",
  "kind": "FederationPullJob",
  "duration_ms": 1234,
  "bundle_sha": "abc123...",
  "plan": { "create": 2, "update": 5, "skip": 18, "errors": 0 },
  "result": "synced",
  "actor": "system:federation_pull"
}
```

Va al log JSON de la app + a `auth_events` (con `event_type='federation_sync'`).

### 13.9. Comportamientos de seguridad y aislamiento

| Aspecto | Comportamiento |
|---|---|
| **Spoke NO puede modificar config del hub** | El endpoint `POST /api/v1/import` del hub requiere role `admin` del hub. La `spoke_api_key` tiene scope `federation:sync` (solo GET bundle, POST usage), no `federation:write`. |
| **Hub NO puede ver datos de chat del spoke** | El hub solo recibe agregados de usage. El bundle que el hub exporta NO incluye `chat_*`, `agent_runs`, `usage_log`. La firma del bundle cubre ese scope. |
| **Spoke aplica bundle con dry-run primero** | Si dry-run falla, no se aplica. Previene "el hub me envió un bundle roto y mi producción está rota". |
| **Spoke puede pausar sync automático** | `POST /api/v1/federation/link/pause` en el spoke. El admin local siempre tiene la última palabra sobre su DB. |
| **Spoke puede revocar el link unilateralmente** | `POST /api/v1/federation/link/revoke` en el spoke. El hub se entera en el próximo intento de sync (devuelve 410 Gone). |
| **Spoke puede tener agentes `local_only` que el hub no ve** | Campo `local_only bool` en `agents`. El sync del hub los respeta y no los borra. |
| **Hub no puede enumerar spokes de un tenant distinto al suyo** | Cada tenant tiene sus propios spokes. El endpoint `/api/v1/federation/links` del hub solo lista los del tenant del hub. |
| **Cert pinning** | El spoke cachea la `hub_public_key` (firma de bundles) y opcionalmente el cert TLS del hub. Si el cert rota, el spoke requiere confirmación manual. |
| **Rate limiting** | El hub rate-limita a los spokes (ej: max 1 sync cada 1min, 1000 usage_push/hora) configurable por link. |

### 13.10. Tablas nuevas necesarias (resumen)

```sql
-- 00033_federation_pairings.sql
CREATE TABLE gratia.federation_pairings (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES gratia.tenants(id),  -- el del spoke
    hub_url         TEXT NOT NULL,
    label           TEXT,
    spoke_endpoint  TEXT,  -- el spoke lo rellena al notificar
    spoke_public_key TEXT,  -- RSA PEM, el spoke lo genera
    spoke_metadata  JSONB NOT NULL DEFAULT '{}',
    state           TEXT NOT NULL CHECK (state IN (
        'pairing_pending', 'pairing_notified',
        'link_active', 'link_rejected', 'link_revoked'
    )),
    last_error      TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolved_at     TIMESTAMPTZ
);

-- El hub tiene su propia vista en federation_pairings_hub (mismo schema,
-- filtrado por tenant del hub) — vista SQL, no tabla nueva.

-- 00034_federation_topology.sql  (migration separada)
CREATE TABLE gratia.federation_topology (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hub_tenant_id        UUID NOT NULL REFERENCES gratia.tenants(id),
    spoke_tenant_id      UUID NOT NULL REFERENCES gratia.tenants(id),
    spoke_name           TEXT NOT NULL,  -- slug único por hub_tenant
    spoke_display_name   TEXT,
    pairing_id           UUID REFERENCES gratia.federation_pairings(id),
    spoke_role           TEXT NOT NULL CHECK (spoke_role IN (
        'sovereign-edge', 'branch-edge', 'regional-cache'
    )),
    data_residency       TEXT NOT NULL CHECK (data_residency IN ('strict', 'loose', 'none')),
    offline_tolerance    TEXT NOT NULL CHECK (offline_tolerance IN ('none', 'degraded', 'full')),
    auth_mode            TEXT NOT NULL CHECK (auth_mode IN ('hub_managed', 'spoke_managed', 'hybrid')),
    sync_interval        TEXT NOT NULL DEFAULT '15m',
    usage_push_interval  TEXT NOT NULL DEFAULT '5m',
    last_sync_at         TIMESTAMPTZ,
    last_sync_sha        TEXT,
    sync_status          TEXT NOT NULL DEFAULT 'pending'
                         CHECK (sync_status IN ('pending', 'synced', 'degraded', 'failed', 'revoked')),
    last_error           TEXT,
    enabled              BOOLEAN NOT NULL DEFAULT TRUE,
    notes                TEXT,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked_at           TIMESTAMPTZ,
    revoked_reason       TEXT,
    UNIQUE (hub_tenant_id, spoke_name)
);

CREATE TABLE gratia.federation_spoke_keys (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    link_id         UUID NOT NULL REFERENCES gratia.federation_topology(id) ON DELETE CASCADE,
    key_hash        TEXT NOT NULL,  -- hash, no el valor
    key_prefix      TEXT NOT NULL,  -- para mostrar en UI
    scopes          TEXT[] NOT NULL DEFAULT ARRAY['federation:sync', 'federation:usage_push'],
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at      TIMESTAMPTZ,
    last_used_at    TIMESTAMPTZ,
    revoked_at      TIMESTAMPTZ
);

CREATE TABLE gratia.federation_usage_rollup (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    link_id         UUID NOT NULL REFERENCES gratia.federation_topology(id) ON DELETE CASCADE,
    window_start    TIMESTAMPTZ NOT NULL,
    window_end      TIMESTAMPTZ NOT NULL,
    metrics         JSONB NOT NULL,
    by_agent        JSONB,
    by_llm          JSONB,
    received_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ON gratia.federation_usage_rollup (link_id, window_start DESC);

CREATE TABLE gratia.federation_usage_buffer (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    spoke_tenant_id UUID NOT NULL REFERENCES gratia.tenants(id),
    window_start    TIMESTAMPTZ NOT NULL,
    window_end      TIMESTAMPTZ NOT NULL,
    metrics         JSONB NOT NULL,
    attempts        INT NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_error      TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE gratia.federation_nonces (
    nonce       TEXT PRIMARY KEY,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ON gratia.federation_nonces (created_at);  -- para reaper TTL 10min

-- Background job kinds nuevos
INSERT INTO gratia.background_job_kind_policy (kind, paused, max_concurrent, notes) VALUES
    ('FederationPullJob', false, 1, 'Sync config bundle from hub to spoke'),
    ('FederationUsagePushJob', false, 2, 'Push usage rollup from spoke to hub'),
    ('FederationPairingNotifyJob', false, 1, 'Initial notification from spoke to hub'),
    ('FederationForcePullJob', false, 1, 'Hub-initiated immediate sync trigger')
ON CONFLICT (kind) DO NOTHING;
```

### 13.11. Decisiones que aún quedan abiertas

> Estas son las decisiones que se confirman **al implementar**, no en este doc. Anotadas para que no se olviden.

1. **¿El admin del hub puede invitar a un spoke, o solo el spoke puede pedir?** Mi propuesta actual soporta ambos (hub invita con `POST /federation/pairings/invite`). Confirmar al implementar.
2. **¿El spoke puede tener 2 hubs?** Mi propuesta actual: **NO** (UNIQUE en `hub_tenant_id` para el spoke). Si surge el caso "grupo empresarial con 2 holdings", es Variante 2.
3. **¿El `pairing_token` puede re-emitirse si expira antes de que el admin del spoke lo use?** Sí, vía `POST /federation/pairings/{id}/reissue_token` con TTL 15min otra vez. Sin límite de re-emisiones pero cada una se loguea.
4. **¿Rotación de `spoke_api_key` transparente?** Sí: el hub emite nueva, vieja sigue válida 24h, spoke la reemplaza en su próximo sync (vía `X-Spoke-Key-Rotation` header en la respuesta del bundle).
5. **¿Qué pasa si el hub se elimina?** Todos los spokes quedan `sync_status='failed'`, los admins ven "hub no responde". Decisión: NO failover automático a otro hub. Manual.
6. **¿El spoke puede tener `data_residency='strict'` y `auth_mode='hub_managed'`?** Mi instinto: NO (inconsistente — el hub no debería poder emitir identidades sobre datos estrictos). Documentar como restricción en la UI del hub.
7. **¿El bundle incluye `branding_name` y `branding_logo_url`?** Sí, con merge: el del hub es default, el del spoke gana si está definido localmente. El admin local quiere su marca.
8. **¿Qué incluye exactamente el bundle?** La lista de §6.3 del plan: agents, llms, guardrails, app_settings. NO users, NO knowledge (eso es API dedicada), NO datasources, NO secrets de api_key (van como `${ENV}`).

### 13.12. Resumen del flujo end-to-end

```
SPOKE                                            HUB
  │                                                │
  │ 1. Admin spoke:                                │
  │    POST /federation/pairings                   │
  │    { hub_url, public_key }                     │
  │ ─────────────────────────────────────────────► │ (en su propia DB, no va al hub)
  │                                                │
  │ 2. Job background:                             │
  │    POST {hub}/federation/pairings/notify       │
  │ ─────────────────────────────────────────────► │
  │                                                │ 3. Admin hub ve en UI
  │                                                │    POST /pairings/{id}/approve
  │                                                │    { profile, auth_mode, ... }
  │                                                │    → genera pairing_token
  │                                                │
  │ 4. Admin hub da pairing_token                  │
  │    al admin spoke (fuera de banda)             │
  │                                                │
  │ 5. Admin spoke:                                │
  │    POST /federation/pairings/{id}/complete     │
  │    { pairing_token }                           │
  │ ─────────────────────────────────────────────► │ valida, emite spoke_api_key
  │ ◄───────────────────────────────────────────── │
  │ { link_id, spoke_api_key }                     │
  │                                                │
  │ 6. Job background (cada sync_interval):        │
  │    GET /federation/links/{id}/bundle           │
  │ ─────────────────────────────────────────────► │
  │ ◄───────────────────────────────────────────── │ bundle firmado
  │                                                │
  │ 7. Spoke valida firma, dry-run, aplica,        │
  │    loguea en bundle_imports                    │
  │                                                │
  │ 8. Job background (cada usage_push_interval):  │
  │    POST /federation/links/{id}/usage           │
  │    { métricas agregadas }                      │
  │ ─────────────────────────────────────────────► │
```

**Un ciclo de operación estable = pasos 6-8 corriendo. Los pasos 1-5 son la handshake, una sola vez. Los pasos 4-7 del plan original (reconfigurar perfil, diagnóstico, etc.) son operacionales continuos.**

---

## 14. Decisiones consolidadas del flujo funcional (2026-07-02, segundo round)

> Iteración sobre §13 a instancias de Fernando. Esta sección consolida las decisiones tomadas en el hilo, las opciones descartadas, y los KPIs de FinOps federado. **Reemplaza y completa §13 en los puntos que menciona.**

### 14.1. Decisiones cerradas

| # | Decisión | Resolución | Justificación |
|---|---|---|---|
| 1 | ¿Hub puede invitar a spoke? | **Ambos** (spoke pide, hub puede invitar) | Flexibilidad operativa, ambos patrones se usan en la industria (Auth0) |
| 2 | ¿Spoke con 2 hubs? | **NO en V1** (UNIQUE en `hub_tenant_id` para el spoke) | Modelo simple. Variante 2 si surge el caso |
| 3 | ¿`pairing_token` re-emitible? | **Sí** vía `POST /pairings/{id}/reissue_token` (TTL 15min, sin límite pero logueado) | UX: si el admin del spoke está de viaje y no lo puede usar, no perdemos 10 min de trabajo |
| 4 | ¿Rotación transparente de `spoke_api_key`? | **Sí** con grace de 24h, header `X-Spoke-Key-Rotation` en la respuesta del bundle | Rotación de secrets sin downtime |
| 5 | ¿Hub se elimina? | **Spokes quedan `sync_status='failed'`, NO failover automático** | Failover entre hubs es Variante 2. Manual |
| 6 | ¿`data_residency=strict` con `auth_mode=hub_managed`? | **NO** (inconsistente). Restricción enforced en la UI del hub | El hub no debería poder emitir identidades sobre datos estrictos |
| 7 | ¿`branding_*` en bundle? | **Sí, con merge**: spoke gana sobre hub para esos campos | El admin local quiere su marca |
| 8 | ¿Qué incluye el bundle por spoke? | **8c (híbrido)**: `federation_tags` en recursos + `selector_include_tags` / `selector_exclude_tags` por link, con override explícito por link opcional | Máximo control. El hub puede decir "tag X va a todos" o "este recurso específico va a este spoke" |

**8c — detalle del bundle configurable por spoke:**

```sql
-- Migration 00035_federation_selectors.sql
ALTER TABLE gratia.agents      ADD COLUMN federation_tags TEXT[] NOT NULL DEFAULT '{}';
ALTER TABLE gratia.llms        ADD COLUMN federation_tags TEXT[] NOT NULL DEFAULT '{}';
ALTER TABLE gratia.knowledge   ADD COLUMN federation_tags TEXT[] NOT NULL DEFAULT '{}';
ALTER TABLE gratia.app_settings ADD COLUMN federation_tags TEXT[] NOT NULL DEFAULT '{}';

ALTER TABLE gratia.federation_topology
    ADD COLUMN selector_include_tags TEXT[] NOT NULL DEFAULT '{}',
    ADD COLUMN selector_exclude_tags TEXT[] NOT NULL DEFAULT '{}';

-- Override explícito por link (opcional, complemento a los tags)
CREATE TABLE gratia.federation_link_resources (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    link_id         UUID NOT NULL REFERENCES gratia.federation_topology(id) ON DELETE CASCADE,
    resource_type   TEXT NOT NULL CHECK (resource_type IN ('agent', 'llm', 'knowledge', 'app_settings')),
    resource_id     UUID NOT NULL,  -- el id del recurso
    include         BOOLEAN NOT NULL DEFAULT TRUE,  -- FALSE = exclude explícito
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (link_id, resource_type, resource_id)
);
```

**Lógica de filtrado del bundle (en el hub al generar el bundle para un spoke específico):**

```python
# Pseudocódigo del export por link
def should_include(resource, link):
    # 1. Override explícito gana
    explicit = link_resources.get((link.id, resource.type, resource.id))
    if explicit is not None:
        return explicit.include

    # 2. Si no hay override, mirar tags
    resource_tags = set(resource.federation_tags or [])
    include = set(link.selector_include_tags or [])
    exclude = set(link.selector_exclude_tags or [])

    if resource_tags & exclude:
        return False
    if include:  # si hay include_tags, exigir intersección
        return bool(resource_tags & include)
    return True  # sin include_tags = todo pasa el filtro
```

**Ejemplo:**

```yaml
# En el hub, etiquetas de recursos:
agents:
  - indicator: code-assistant
    federation_tags: [tier-1, dev-tools, all-spokes]
  - indicator: edu-tutor
    federation_tags: [tier-2, education]
  - indicator: hr-onboarding
    federation_tags: [tier-1, hr]
  - indicator: admin-bot
    federation_tags: [hub-only]

# En el link de spoke Madrid:
selector_include_tags: [tier-1, tier-2, hr]
selector_exclude_tags: [dev-tools]
# + override explícito:
#   federation_link_resources: (link, "agent", admin-bot.id, include=false) ← redundante con tag, pero documenta
#   federation_link_resources: (link, "agent", code-assistant.id, include=true) ← override: SÍ pasa aunque tiene dev-tools

# Resultado para Madrid:
#   code-assistant: SÍ (override=true aunque tag dev-tools)
#   edu-tutor: SÍ (tag tier-2 en include)
#   hr-onboarding: SÍ (tag tier-1 en include)
#   admin-bot: NO (tag hub-only, no intersecta con include)
```

### 14.2. Ejecución de LLMs en Federación: **SOLO L1 (spoke local)**

**Decisión:** eliminar L2 (hub proxy) y L3 (directo proveedor) del modelo. Solo L1.

**Justificación (Fernando):** "si hay un entorno spoke es porque se tiene que procesar desde ahí las peticiones de llm/agentes usando el bifrost del spoke". La federación asume que **cada nodo es capaz de ejecutar todo lo que el bundle le entrega**. Si un llm requiere api_key que el spoke no tiene, el problema es de distribución de secrets, no de routing.

**Implicaciones:**

- **Bundle de `llms`:** cada llm lleva `api_key: ${ENV_VAR}`. El dry-run del spoke valida que `ENV_VAR` exista en su entorno. Si no, sync falla con error claro ("missing env var OPENROUTER_API_KEY, contact your hub admin").
- **No hay `execution_mode` en `llms`** (descartado el campo propuesto en la primera iteración).
- **Bifrost en cada nodo:** cada spoke corre su propio Bifrost (mismo docker-compose que ya tienes, replicado). El bundle le da la config, Bifrost local enruta.
- **Si el admin del hub quiere un LLM "solo del hub"**: lo marca con `federation_tags: [hub-only]` o no le pone tags. El selector del spoke lo excluye. El LLM solo existe donde el bundle lo entrega.
- **No hay requests spoke→hub para chat:** el LLM se ejecuta donde está la request del usuario. Esto simplifica el modelo de cuotas (no hay doble logging de usage) y elimina la latencia del round-trip extra.
- **Si el hub está offline:** los spokes siguen funcionando con su último bundle aplicado. `offline_tolerance=full` significa "el bundle cacheado es suficiente para operar".

**Lo que SÍ se queda del modelo anterior:**

- L1 implica que el spoke tiene las api_keys. **Esto es un compromiso de seguridad**: si el spoke es comprometido, las api_keys están ahí. **Mitigación:** el hub puede marcar LLMs con `federation_tags` que el spoke solo recibe si el admin del spoke lo aprueba explícitamente en el pairing (`spoke_resources_approval_required=true` por link, fuera de V1).
- El cache de Bifrost (`ristretto.go`) sigue siendo por-nodo. Cada spoke cachea sus propios responses.
- El rate limit (`dynamic_ratelimit.go`) sigue siendo per-nodo. Cada spoke aplica el suyo.

**Lo que se quita del modelo anterior:**

- ❌ Campo `execution_mode` en `gratia.llms`. No existe.
- ❌ Endpoint `POST /api/v1/federation/links/{id}/chat/completions` en el hub. No existe.
- ❌ Header `X-Original-Spoke` en requests de chat. No existe.
- ❌ Streaming SSE pasante hub→spoke. No existe.
- ❌ Latencia de "round-trip al hub para LLM". No existe.
- ❌ `spoke_api_key` con scope `federation:chat_proxy`. No existe (queda solo `federation:sync`).

**Lo que se mantiene del modelo anterior (sigue siendo útil):**

- ✅ `spoke_api_key` con scope `federation:sync` (sync de bundle + auth en endpoints de sync)
- ✅ `spoke_api_key` con scope `federation:usage_push` (push de usage agregado al hub)
- ✅ `federation:usage_push` endpoint en el hub
- ✅ `FederationUsagePushJob` (sigue subiendo agregados al hub, pero ahora sin L2 como source)
- ✅ El `source` del `usage_log` se mantiene (`raw`, `session`, `agent`); simplemente no se añade `hub_proxy`

### 14.3. Costos y límites — solo L1

**Decisión:** todas las cuotas se evalúan **en el spoke donde se ejecuta el LLM**. El hub solo recibe agregados vía `FederationUsagePushJob` y los muestra, pero no los enforza (en V1).

**Esto simplifica enormemente el modelo:**

- **No hay race condition** entre push y pull de usage (el spoke tiene la verdad localmente).
- **No hay señal quota del hub al spoke** (no hay "el hub me dice que pare"). El spoke enforce local.
- **El hub puede hacer recomendaciones** ("estás al 80% de tu cuota mensual") en su dashboard, pero la decisión final la tiene el spoke.

**Cuotas implementadas (reutilizando `PLAN_GUARDRAILS_IMPLEMENTATION.md` G1.1-G1.5):**

| Cuota | Ámbito | Quién enforza | Cuándo se activa |
|---|---|---|---|
| `users.daily_token_limit` | Per-user, per-spoke | Spoke (Guardrails G1.2) | Ya planificado en P0 |
| `rate_limit_per_minute` | Global, per-spoke | Spoke (`dynamic_ratelimit.go`) | Ya implementado |
| `spoke_token_quota_per_day` | Per-spoke (opcional, configurable en `federation_topology`) | Spoke | **NUEVO** en Federación Fase 1 |

**Cuota nueva para Federación:**

```sql
-- Migration 00036_federation_spoke_quotas.sql
ALTER TABLE gratia.federation_topology
    ADD COLUMN daily_token_limit_spoke INT,  -- NULL = sin límite (default)
    ADD COLUMN daily_token_limit_user  INT;  -- NULL = hereda de users.daily_token_limit
```

**Lógica de enforcement (en el spoke):**

```python
# Pseudocódigo en el handler de chat/agent
def pre_request_check(user, link, request):
    # 1. Rate limit per-minute (existente)
    if not rate_limiter.allow(user, link.spoke_daily_limit_per_minute):
        return 429 "rate limit"

    # 2. Daily user limit (P0 Guardrails G1.1-G1.2, ya planificado)
    if user.daily_token_limit:
        used_today = sum_usage_today(user.id, 'chat' + 'agent')
        if used_today >= user.daily_token_limit:
            return 403 "user daily quota exceeded"

    # 3. Daily spoke limit (NUEVO, solo si link.daily_token_limit_spoke)
    if link.daily_token_limit_spoke:
        used_today = sum_usage_today_spoke(link.spoke_tenant_id, 'all_users')
        if used_today >= link.daily_token_limit_spoke:
            return 503 "spoke daily quota exceeded; contact hub admin"

    return OK
```

**El hub recibe los agregados vía `FederationUsagePushJob` y:**

1. Los muestra en el dashboard FinOps del hub (desagregado por spoke, por LLM, por agente).
2. Emite alerta si un spoke supera el 80% de su cuota.
3. **NO** enforza (en V1). El enforcement lo hace el spoke.

**Comportamiento del `FederationUsagePushJob`:**

```json
{
  "link_id": "uuid",
  "window_start": 1719988800,
  "window_end": 1719989100,
  "metrics": {
    "chat_sessions": 142,
    "chat_messages": 1203,
    "agent_runs": 87,
    "tokens_in": 1847291,
    "tokens_out": 412837,
    "errors": 3,
    "unique_users": 18
  },
  "by_agent": [
    { "agent_indicator": "code-assistant", "tokens_in": 892341, "tokens_out": 198234, "runs": 41 },
    { "agent_indicator": "edu-tutor", "tokens_in": 512000, "tokens_out": 120000, "runs": 23 }
  ],
  "by_llm": [
    { "llm_name": "openrouter-gemini-flash", "tokens_in": 1200000, "tokens_out": 300000 },
    { "llm_name": "openrouter-llama-3.3-70b", "tokens_in": 400000, "tokens_out": 80000 }
  ],
  "by_user_top_n": [
    { "user_id_hash": "sha256-hash-of-uuid", "tokens_in": 500000, "tokens_out": 100000 }
  ]
}
```

> **Nota de privacidad:** el `user_id_hash` es un hash del UUID, NO el email ni el nombre. El hub ve "el usuario X (anónimo) consumió Y", no sabe quién es.

### 14.4. Knowledge: solo caso 1 (spoke mantiene sus propios vectores)

**Decisión:** la búsqueda federada de knowledge entre spokes (§4.3 de la versión anterior) **NO EXISTE** en V1 ni en Variante 2. Se elimina del plan.

**Lo que SÍ existe:**

- **Caso 1 — Knowledge local en el spoke:** un knowledge vive y muere en el spoke. Chunks + embeddings son locales. El agente del spoke hace search local, sin round-trip.
- **Herencia del bundle:** el bundle del hub **declara** la existencia de un knowledge (`knowledge_id`, `name`, `description`, `source_type`, `source_config`, `embedding_llm_id`, `federation_tags`) pero **NO** streamea los chunks. El spoke, al recibir la declaración, decide si lo quiere localmente.
  - Si sí: lo descarga de la `source` original (git, web, s3, etc) usando las mismas herramientas que ya existen para crear knowledge. **El spoke controla la construcción de su vector local.**
  - Si no: lo ignora (no aplica a su selector).
- **Re-indexación independiente:** cada spoke decide cuándo re-indexar su knowledge. El `embedding_llm_id` del spoke puede ser distinto al del hub. Los embeddings no son comparables entre instancias (precisamente porque cada spoke construye los suyos).
- **El hub no ve los chunks del spoke.** Solo ve agregados de uso por `knowledge_id` (en el `FederationUsagePushJob`, añadir `by_knowledge: [{knowledge_id, queries, hits, misses}]`).

**Implicaciones importantes:**

- **El `embedding_llm_id` es por-spoke, no compartido.** Esto rompe la asunción de la primera versión (E1/E2/E3). Aquí no hay sincronización de embeddings. **Cada spoke puede usar el modelo que quiera.** Cuesta más (cada spoke re-embedea) pero da soberanía total y permite que cada spoke optimice para su hardware (uno usa local-bge, otro usa OpenAI).
- **El sync de knowledge NO es via `FederationPullJob`** (que es para config declarativa). Es via el flujo de creación de knowledge existente (`POST /api/v1/knowledge` con `source_type=git` + `git_connection_mode=external_datasource` apuntando al repo del hub).
- **El bundle del hub lleva una "declaración" de knowledge**, no el contenido. Esto es conceptualmente similar a un `package.json` que dice "este software existe" pero no incluye el binario.

**Esquema del bundle para knowledge:**

```yaml
# En el manifest del bundle del hub:
knowledge:
  - name: company-policies
    description: Políticas corporativas globales
    source_type: git
    source_config:
      repo_url: https://github.com/acme/policies.git
      branch: main
    embedding_llm_id: openai-text-embedding-3-large
    replication_scope: shared
    federation_tags: [tier-1, all-spokes]
  - name: uc01-internal-help-madrid
    description: Solo para sede Madrid
    source_type: files
    replication_scope: shared
    federation_tags: [madrid-only]
```

**Lo que hace el spoke al recibir esta declaración:**

1. Verifica que el selector del link incluye este knowledge (tags + override).
2. Si no, lo ignora silenciosamente.
3. Si sí, dispara el flujo de creación de knowledge local:
   - `POST /api/v1/knowledge` con `source_type=git`, `source_config.git_connection_mode=external_datasource`, `git_inline_config=...` apuntando al repo.
   - El spoke hace su propio git clone, su propia extracción Tika, su propio chunking, su propio embedding con su `embedding_llm_id` local (que puede ser distinto al del hub).
4. Loguea: "knowledge {name} replicado localmente, {n} chunks, embedding_model={mi_modelo}".

**Re-sync de knowledge:**

- Cuando el bundle del hub cambia (nueva versión de un knowledge), el spoke recibe el cambio.
- El spoke compara `last_commit_sha` o `updated_at` del knowledge con su versión local.
- Si difiere, re-crea el knowledge local (drop + recreate, o incremental si es git).
- El ciclo es **idéntico al reindex de knowledge normal**, solo disparado por el sync del bundle.

**Lo que se elimina del modelo anterior:**

- ❌ Endpoint `GET /api/v1/federation/links/{link_id}/knowledge/{id}/stream` (no hay stream de chunks).
- ❌ Campo `replication_scope='global'` con stream de embeddings.
- ❌ E1/E2/E3 (hibridación de embeddings). No existe.
- ❌ Búsqueda federada gRPC entre spokes (§4.3 anterior). Eliminada completamente.
- ❌ Tabla de `knowledge_federation_index` o similar.
- ❌ `data_residency` en knowledge (ahora se modela con `federation_tags`).

**Lo que se mantiene:**

- ✅ `federation_tags` en knowledge (mismo concepto que en agents/llms).
- ✅ El spoke decide su `embedding_llm_id` local (soberanía).
- ✅ El hub no ve contenido del knowledge, solo metadatos declarativos + agregados de uso.

### 14.5. KPIs y dashboard FinOps federado

**Lo que ya existe en el proyecto (reutilizar, no duplicar):**

| KPI | Fuente | Plan/STATUS |
|---|---|---|
| `rag_retrieval_requests_total`, `rag_retrieval_errors_total`, `rag_reranker_*` | Prometheus `/metrics` | `internal/metrics/rag.go`, ya implementado |
| `usage_log` con desglose por `llm_id`, `user_id`, `source` | sqlc queries | `queries/usage_log.sql`, ya implementado |
| `UsageStatsByLLM`, `UsageStatsByUser` | sqlc queries | ya implementado |
| Recent Activity en dashboard | `ListRecentUsageLog` | ya implementado (dashboard) |
| "OLAP" cards en dashboard Segmento D (FinOps) | idea en backlog | `DUCKDB_OPPORTUNITIES.md` §179 |
| `token_quota` enforced per-user | plan | `PLAN_GUARDRAILS_IMPLEMENTATION.md` G1.1-G1.5, P0 (NO implementado) |
| Drift detection (semana actual vs media móvil 4 sem) | idea en backlog | `DUCKDB_OPPORTUNITIES.md` §179 |

**KPIs NUEVOS que la Federación añade al hub dashboard (FinOps federado):**

Estos NO existen todavía. Son lo que la Federación Fase 1 aporta al hub admin.

| KPI | Descripción | Visualización | Datos |
|---|---|---|---|
| **Tokens por spoke** | `sum(usage_log.tokens_in + tokens_out)` agrupado por `link_id` y ventana de tiempo | Gráfico de barras por spoke, 1 línea por LLM | `federation_usage_rollup` (tabla nueva) |
| **Coste estimado por spoke** | `tokens * cost_per_1k` por LLM, agrupado por spoke | Tabla con coste total y % del total del tenant | `federation_usage_rollup` + tabla de precios |
| **Latencia p50/p95/p99 por spoke** | `percentile(latency_ms)` de requests chat, por spoke | Heatmap spoke × percentil | requiere que el spoke envíe `latency_ms` agregado |
| **Tasa de error por spoke** | `count(status != 200) / count(*)` por spoke | Gráfico de líneas en el tiempo | `federation_usage_rollup` |
| **Usuarios activos únicos por spoke** | `count(distinct user_id_hash)` por ventana | Número + sparkline | `federation_usage_rollup` |
| **Top N agentes por consumo (cross-spoke)** | `sum(tokens)` por `agent_indicator` agregado de todos los spokes | Tabla con ranking | `federation_usage_rollup` |
| **Top N usuarios por consumo (cross-spoke, anónimos)** | `sum(tokens)` por `user_id_hash` agregado | Tabla con ranking (hash of user_id, no email) | `federation_usage_rollup` |
| **Drift detection federado** | "este spoke consumió 2x su media móvil 4 semanas" | Alerta + tooltip en el dashboard | requiere `federation_usage_history` con ventana |
| **Spokes offline / degraded** | `count(link where sync_status != 'synced')` agrupado por status | Lista con tiempo desde último sync | `federation_topology` |
| **Cuota usage por spoke** | `used / limit` para `daily_token_limit_spoke` | Gauge/barra de progreso | requiere que el hub también calcule el limit |
| **Cuota usage por user (cross-spoke)** | `sum(used) / limit` para `users.daily_token_limit` agrupado por user | Tabla | el spoke envía usage por user, el hub agrega |

**KPIs que ya están en el spoke dashboard (sin cambios, no son nuevos):**

- Lo que ya tiene el dashboard actual del spoke: tokens por user local, por agente local, por LLM local, por knowledge local. La Federación NO añade nada al dashboard del spoke (más allá de la sección `/admin/federation` con el estado del link).

**Tablas nuevas para los KPIs del hub:**

```sql
-- Migration 00037_federation_rollup.sql
CREATE TABLE gratia.federation_usage_rollup (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    link_id         UUID NOT NULL REFERENCES gratia.federation_topology(id) ON DELETE CASCADE,
    window_start    TIMESTAMPTZ NOT NULL,
    window_end      TIMESTAMPTZ NOT NULL,
    metrics         JSONB NOT NULL,  -- {tokens_in, tokens_out, ...}
    by_agent        JSONB,
    by_llm          JSONB,
    by_knowledge    JSONB,
    by_user_top_n   JSONB,  -- solo top N, hasheado
    received_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ON gratia.federation_usage_rollup (link_id, window_start DESC);
CREATE INDEX ON gratia.federation_usage_rollup (window_end DESC);

-- Histórico para drift detection (ventanas diarias agregadas)
CREATE TABLE gratia.federation_usage_daily (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    link_id         UUID NOT NULL REFERENCES gratia.federation_topology(id) ON DELETE CASCADE,
    day             DATE NOT NULL,
    tokens_in       BIGINT NOT NULL DEFAULT 0,
    tokens_out      BIGINT NOT NULL DEFAULT 0,
    chat_sessions   INT NOT NULL DEFAULT 0,
    chat_messages   INT NOT NULL DEFAULT 0,
    agent_runs      INT NOT NULL DEFAULT 0,
    errors          INT NOT NULL DEFAULT 0,
    unique_users    INT NOT NULL DEFAULT 0,
    cost_estimate_cents INT NOT NULL DEFAULT 0,  -- calculado con tabla de precios
    UNIQUE (link_id, day)
);
CREATE INDEX ON gratia.federation_usage_daily (link_id, day DESC);

-- Tabla de precios por LLM (config del hub, usada para coste estimado)
CREATE TABLE gratia.llm_pricing (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    llm_id         UUID NOT NULL REFERENCES gratia.llms(id) ON DELETE CASCADE,
    cost_per_1k_input_cents   NUMERIC(10, 4) NOT NULL,
    cost_per_1k_output_cents  NUMERIC(10, 4) NOT NULL,
    effective_from  DATE NOT NULL DEFAULT CURRENT_DATE,
    effective_to    DATE,  -- NULL = vigente
    notes           TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ON gratia.llm_pricing (llm_id, effective_from DESC);
```

**Nota:** la tabla de precios es **del hub**, no del spoke. El hub sabe el coste que paga con su proveedor. El spoke no necesariamente lo sabe (puede estar en una región con pricing distinto). El cálculo de `cost_estimate_cents` se hace en el hub al recibir el push de usage.

**Drift detection (idea de `DUCKDB_OPPORTUNITIES.md` aplicada a Federación):**

El hub calcula cada noche:
```sql
-- Por cada link, comparar consumo de hoy con media móvil de 4 semanas
WITH daily AS (
    SELECT link_id, day, tokens_in + tokens_out AS total
    FROM gratia.federation_usage_daily
    WHERE day >= CURRENT_DATE - INTERVAL '28 days'
),
moving_avg AS (
    SELECT link_id, AVG(total) AS avg_28d, STDDEV(total) AS stddev_28d
    FROM daily WHERE day < CURRENT_DATE
    GROUP BY link_id
),
today AS (
    SELECT link_id, total AS today_total FROM daily WHERE day = CURRENT_DATE
)
SELECT
    t.link_id, t.today_total, m.avg_28d, m.stddev_28d,
    (t.today_total - m.avg_28d) / NULLIF(m.stddev_28d, 0) AS z_score
FROM today t
JOIN moving_avg m USING (link_id)
WHERE t.today_total > m.avg_28d + 2 * m.stddev_28d
ORDER BY z_score DESC;
```

Esto genera alertas para `federation_drift_alerts` (no se ha diseñado, pero la query es el esqueleto).

**Endpoint del hub para el dashboard:**

```http
GET /api/v1/admin/federation/finops
  ?window=24h|7d|30d
  ?spoke_id=uuid   # opcional, filtra por un spoke
  ?group_by=spoke|llm|agent|user

→ 200 {
    "window": "24h",
    "total_tokens_in": 1847291,
    "total_tokens_out": 412837,
    "total_cost_cents": 23000,
    "by_spoke": [
      { "spoke_name": "madrid-dc1", "tokens_in": 1200000, "tokens_out": 300000, "cost_cents": 15000, "unique_users": 18, "errors": 1 },
      { "spoke_name": "barcelona", "tokens_in": 400000, "tokens_out": 100000, "cost_cents": 5000, "unique_users": 8, "errors": 0 }
    ],
    "by_llm": [...],
    "by_agent": [...],
    "by_user_top_n": [...],
    "alerts": [
      { "spoke_name": "madrid-dc1", "type": "drift", "z_score": 3.2, "today_tokens": 500000, "avg_28d": 200000 }
    ]
  }
```

### 14.6. Resumen del modelo final

```
                    HUB                              SPOKE
                    ───                              ─────
                    tenants (root)                    tenants (con parent_id)
                    federation_topology ◄──────────► federation_topology (mismo link, vista por nodo)
                    federation_quotas (info)         federation_quotas (enforce)

                    bundle: declarativo              bundle: aplicado
                    ├── agents (con tags)             ├── agents (tenant=spoke, source=federation)
                    ├── llms (con tags)               ├── llms (con api_key resuelta local)
                    ├── knowledge (declaración)       ├── knowledge (local, embeddings propios)
                    ├── guardrails                    ├── guardrails
                    └── app_settings                  └── app_settings (merge: spoke gana en branding)

                    recibe usage agregado ──────────► ejecuta LLM (L1 only)
                    muestra dashboard FinOps          enforza cuotas locales
                    NO ejecuta LLMs                   NO enrutra al hub
                    NO recibe contenido de chats      NO comparte knowledge con peers
                    NO fuerza sync a spoke            puede pausar/revocar link unilateral
```

**Principio fundamental:** **el spoke es soberano en su ejecución**. El hub coordina config y agrega métricas, pero no enruta ni ejecuta. Esto invierte el modelo mental de "hub como cerebro, spokes como apéndices" — el modelo real es **"hub como cerebro de config, spokes como cerebros de ejecución"**.

---

**FIN del análisis.** Próximo paso: si la dirección encaja, abrir `openspec/changes/federation-investigation/` para empezar a diseñar la Fase 0 (multi-tenant) que es el prerequisito. Sin código hasta entonces. Si la dirección no encaja, este doc queda como referencia para cuando vuelva a surgir la idea.
