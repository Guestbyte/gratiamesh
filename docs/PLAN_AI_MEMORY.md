# PLAN_AI_MEMORY — Memoria persistente entre agentes vía `ai-memory` (akitaonrails)

> **Estado:** propuesta (2026-10-05) — pendiente de aprobación PO. No hay tarjetas en TODO.md todavía.
> **Origen:** petición directa del PO: evaluar `github.com/akitaonrails/ai-memory` como capa de
> memoria persistida entre agentes de GratiaMesh, compartida o aislada por agente.

---

## 1. Qué es ai-memory (investigación)

| | |
|---|---|
| **Proyecto** | [`akitaonrails/ai-memory`](https://github.com/akitaonrails/ai-memory) — Fábio Akita (akitaonrails) |
| **Licencia** | MIT · **Lenguaje:** Rust (binario único) · **Madurez:** beta/alpha activa (8.8k★, iteración semanal, v1.27→v1.30 en una semana) |
| **Qué resuelve** | Memoria de largo plazo para agentes: captura automática de sesiones vía lifecycle hooks, consolida en un **wiki markdown versionado en git** (fuente de verdad legible), y entrega **handoffs** ("where you left off") al siguiente agente. Inspirado en el "LLM Wiki" de Karpathy. |
| **Superficie** | Servidor MCP + HTTP (axum): 19 herramientas MCP (`memory_query`, `memory_write_page`, `memory_handoff_accept`, …), API JSON read-only `/api/v1`, UI web `/web`, lifecycle hooks para ~20 harnesses (Claude Code, Codex, Cursor, Gemini CLI, …). **Hermes Agent:** soporte de hooks reconocido + plugin comunitario (`MrLuciano/ai-memory-hermes-plugin`). |
| **Retrieval** | SQLite (FTS5) + RRF multi-stream: full-text, entidades, grafo de vecinos, y **vector RRF opcional** (embeddings vía OpenAI/Voyage/Gemini u endpoints OpenAI-compatibles: Ollama, vLLM). Autoridad-balanceada (favorece `_rules/`, `decisions/`, `procedures/`, `gotchas/`). |
| **Aislamiento** | Por construcción: `wiki_root/<workspace_id>/<project_id>/…` con UUIDs estables. Marker file `.ai-memory.toml` para override. Scopes: proyecto, `_global` (preferencias del operador), y **slots por operador** (`per_user=true`, aislamiento de contexto inyectado, **no RBAC por página**). |
| **Despliegue** | Imagen Docker oficial `akitaonrails/ai-memory` (linux/amd64+arm64), un binario + un data dir. Auth por bearer token (`generate-auth-token`), multi-usuarios opcionales (`ai-memory user add`, token pepper, `/admin/*` pasa a root-only), TLS vía reverse proxy o Cloudflare Tunnel (composes de ejemplo en `docker/`). |

### Encaje conceptual con GratiaMesh
GratiaMesh ya tiene el plano de **agentes + tools MCP + sandboxes**; lo que no tiene es memoria
persistida entre sesiones/runs de un agente, ni memoria compartida entre agentes de un equipo.
`ai-memory` aporta exactamente esa pieza **como un MCP server self-hostable**, sin acoplarse al
runtime Go: los agentes lo consumen como cualquier tool MCP. Nota honesta: es un producto
pensado para *coding agents* (handoffs entre harnesses); en GratiaMesh lo usaríamos como
*memoria de negocio/proyecto* para agentes generales, lo cual es un uso soportado (las 19
tools MCP son genéricas: query/write/handoff sobre wiki de markdown) pero menos "de serie"
que el flujo hook-driven de los coding CLIs.

---

## 2. ¿Beneficio real para GratiaMesh?

**Sí, con matices.** Beneficio alto en estos escenarios:

1. **Continuidad de agentes de producto:** un agente de soporte/operaciones recuerda
   decisiones, incidentes y procedimientos entre sesiones (hoy cada run arranca frío; el
   contexto solo existe dentro del run o en knowledge docs estáticos).
2. **Memoria compartida entre agentes de un equipo/tenant:** agente A aprende algo del
   entorno y el agente B lo recupera (wiki compartida por proyecto). Diferenciador frente a
   plataformas de agentes genéricas.
3. **Aislamiento por agente (requisito del PO):** mapea bien — un `workspace` (o `project`)
   por agente da memoria aislada; un workspace compartido da memoria de equipo. Configurable
   por agente sin cambios de infraestructura.
4. **Auditoría legible:** la memoria es markdown en git (diff-able, revisable), alineado con
   el espíritu de auditoría que ya tiene GratiaMesh (audit_events).

**Limitaciones a aceptar (o compensar):**
- Aislamiento es *context-injection*, no RBAC: si dos agentes comparten servidor, un agente
  con tool de search podría leer páginas de otro proyecto (los scopes se aplican en queries,
  no como ACL). Para aislamiento fuerte → un data dir/instancia por agente, o aceptar el
  modelo de scopes.
- Proyecto beta: API y comportamiento pueden cambiar rápido → pin por tag/digest.
- Captura automática rica requiere lifecycle hooks (coding CLIs); para agentes GratiaMesh la
  captura será vía **tools MCP explícitas** (el agente decide qué recordar) — más controlado,
  menos mágico.
- SQLite = single-node (WAL). Para HA real no sirve (aceptable: nuestro uso es dev/self-host
  monovm; backup vía volumen).

---

## 3. Arquitectura de integración propuesta

```
┌─ GratiaMesh ─────────────────────────────────────────────┐
│  api/worker (Go)          agentes (leaf/chain/supervisor) │
│       │                          │ tools MCP             │
│       │                          ▼                        │
│       │                 ┌─────────────────┐               │
│       │                 │  ai-memory       │               │
│       │                 │  (Rust, MCP+HTTP)│               │
│       │                 │  port 49374      │               │
│       │                 └───────┬──────────┘               │
│       ▼                         ▼                          │
│  Bifrost (LLMs)          volumen: wiki/ + db/ (SQLite)     │
│  (embeddings para        git opcional como backup          │
│   vector RRF)                                             │
└───────────────────────────────────────────────────────────┘
```

- **Mapeo de scopes:** `workspace = tenant/agente` según modo:
  - *Memoria compartida por agente (por defecto):* un workspace por agente
    (`workspace=agent-<id>`); aislamiento por construcción.
  - *Memoria de equipo:* workspace `team-<tenant>` compartido; cada agente usa un
    `project` distinto o el mismo (decisión por configuración del agente).
- **Auth:** bearer token por agente (o por usuario si multi-operador). El secret MCP
  compartido existente de GratiaMesh protege el tool registration.
- **Embeddings vector RRF (opcional):** reutilizar el OPENROUTER_API_KEY/endpoint
  OpenAI-compatible ya configurado en Bifrost.

---

## 4. Despliegue

### 4.1 Docker compose (bare — camino corto)
1. Añadir servicio en `deploy/bare/docker-compose.deps.yml` (o un perfil `memory`):
   ```yaml
   ai-memory:
     image: akitaonrails/ai-memory:1.30.0   # pin por tag, nunca :latest
     command: serve --transport http --bind 0.0.0.0:49374 --enable-web
     volumes: [ "bare_ai_memory:/data" ]
     restart: unless-stopped
   ```
2. Token: `docker run --rm akitaonrails/ai-memory:1.30.0 generate-auth-token` → secret en
   `deploy/bare/.env` (gitignored).
3. Volumen `bare_ai_memory` con `wiki/` y `db/`; backup = `docker run --rm -v … tar czf`.
4. (Opcional) exposición TLS `memory.gratiamesh.local` vía Caddy ya existente.

### 4.2 k3s + Helm (camino producto)
1. Deployment 1 réplica + PVC (RWO suficiente) + Service ClusterIP; secret para el token.
2. Opciones: (a) añadirlo al chart `deploy/k3s-dev/` con `--set memory.enabled=true`
   (alineado con el patrón "Prom/Grafana = deps opt-in"), o (b) chart externo no existe →
   template propio mínimo (~60 líneas).
3. Ingress estándar del chart → `memory.gratiamesh.local` con mkcert/Let's Encrypt.
4. No usar StatefulSet específico: es stateless + PVC; `recalculate` de replica=1 vía
   autoscaler existente si algún día aplica.

---

## 5. Plan de fases propuesto

| Fase | Contenido | Verificación | Complejidad |
|------|-----------|--------------|-------------|
| **F0 — PoC (decidir)** | Levantar contenedor ai-memory en bare compose; registrar como MCP server en GratiaMesh vía API/UI; agente demo con tools memory; probar ciclo: escribir página → nueva sesión → `memory_query` recupera → handoff aceptado. | El agente demo recuerda un hecho "aprendido" en una sesión anterior; handoff consumido en la segunda sesión. | `S` / ~½ día |
| **F1 — Integración bare formal** | Servicio en `docker-compose.deps.yml` (perfil `memory`), token en secret, README/`deploy/bare/README.md`, modo de scopes por agente documentado. | Compose up desde cero levanta ai-memory; agente demo funciona tras recreate. | `S–M` |
| **F2 — k3s/Helm + TLS** | Chart opt-in `memory.enabled`, PVC, secret, ingress. | `make dev` con memory on → agente recuerda; TLS ok. | `M` |
| **F3 — Producto** | UI: gestión de la memoria por agente (ver wiki, estado, quotas), toggle por agente (`memory_backend: ai-memory`), métricas Prometheus (`gratiamesh_memory_*`), docs de aislamiento compartido vs por-agente. | E2E UI + docs. | `L` |
| **F4 — Opcional interno** | Plugin Hermes comunitario para que el propio agente PO use la misma memoria. | Revisión de seguridad del plugin de terceros antes. | `S` |

**Criterio de decisión tras F0:** si el PoC demuestra el ciclo completo de memoria con
latencia y tamaño de contexto razonables, se aprueba F1+; si no, se archiva en TODO_DEFERRED.

---

## 6. Riesgos

| Riesgo | Impacto | Mitigación |
|--------|---------|------------|
| Proyecto beta, API inestable (iteración semanal) | Medio | Pin por tag exacto; actualización manual y testeada; aislar detrás de la abstracción MCP de GratiaMesh (ya existe) |
| Sin RBAC por página (scopes = aislamiento de inyección, no ACL) | Medio si multi-tenant | Modo por-agente = instancia/workspace dedicado; para multi-tenant real, revisar v0.8+ multi-user antes de prometer RBAC |
| Secrets/contenido sensible en la wiki (captura) | Alto si se filtra | `capture_exclusions` + sanitización; bearer token obligatorio; servidor solo en red interna; sin exposición pública inicial |
| SQLite single-node | Bajo (dev/self-host) | Volumen + backup; documentar que no es HA |
| Coste de embeddings (vector RRF opcional) | Bajo | Off por defecto; FTS5+entidades+grafo cubren el 90% |
| Dependencia de un tercero (bus factor de Akita) | Medio | MIT, wiki es markdown portable en git — migrable; fallback alternativo: el wiki queda legible aunque el proyecto muera |
| Concurrencia de escritura de múltiples agentes | Bajo | Servidor serializa vía SQLite WAL; carga esperada baja |

---

## 7. Tareas propuestas para TODO.md (SOLO propuesta — no aplicadas)

> Se crearán como tarjetas kanban + entradas de backlog SOLO tras tu aprobación.

- [ ] **M0 (F0) — PoC ai-memory en GratiaMesh** (`S`): contenedor + MCP server registration + agente demo + ciclo escribir/recordar/handoff. Gate de decisión.
- [ ] **M1 (F1) — Integración docker compose bare** (`S–M`): perfil `memory`, token secret, docs, scopes por agente.
- [ ] **M2 (F2) — Chart Helm k3s opt-in** (`M`): deployment + PVC + secret + ingress + make targets.
- [ ] **M3 (F3) — Producto: UI y gobierno de memoria** (`L`): toggle por agente, visor de wiki, métricas, docs de modos (compartida vs aislada).
- [ ] **M4 (F4, opcional) — Plugin Hermes para el agente PO** (`S`): previa revisión de seguridad.

Orden sugerido en el roadmap: **excepción interleavable** (igual que bare-metal P0), sin
desplazar tsvector RRF: M0 puede correr en paralelo a la wave tsvector por tocar superficies
distintas (deploy vs código Go de retrieval).

---

## 8. Decisión solicitada al PO

1. ¿Aprobar F0 (PoC)? — *recomendación: sí; barato y resuelve la duda de beneficio.*
2. Modo de memoria a priorizar tras F0: **aislada por agente** (recomendado como default)
   con opción compartida por equipo.
3. ¿Exposición TLS externa desde el principio o solo red interna? — *recomendación: solo
   red interna hasta F3.*
