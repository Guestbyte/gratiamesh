# Evaluación Rust en GratiaMesh (vs Go)

> **Fecha:** 2026-07-17  
> **Estado:** decisión vigente — **no migrar** la plataforma Go a Rust  
> **Alcance:** evaluación estratégica (migración, greenfield, híbrido, sidecar agents)

Este documento cierra formalmente la pregunta «¿merece la pena reescribir GratiaMesh en Rust?». No estima duración; usa la matriz del repo (Complejidad / ~LOC / riesgo / superficie / verificación). Ver [`AGENTS.md`](../AGENTS.md) §14.

---

## 1. TL;DR / veredicto

**No migrar la plataforma Go a Rust.**

GratiaMesh está alineado con su diferenciador de producto: monorepo Go con pods api/worker, UI Astro embebida en api, Bifrost + PostgreSQL + orquestación Eino. Una reescritura sería **Complejidad XL / ~40–60k+ LOC / riesgo alto**, sin evidencia de que el cuello de botella sea el runtime Go. El coste dominante es LLM, I/O a PostgreSQL/S3/Tika y red.

**Rust como complemento (híbrido):** solo si profiling demuestra hot paths CPU-bound (p. ej. chunking masivo, parsers, helpers DuckDB en el worker). No como reemplazo del API ni del agent runtime.

| Escenario | Decisión |
|-----------|----------|
| A — Reescritura total Go → Rust | **Rechazar** |
| B — Greenfield Rust paralelo | **Rechazar** |
| C — Híbrido Go + crate Rust en hot path medido | **Aceptable tácticamente** (condicionado) |
| D — Sidecar Rust solo para agents | **Rechazar** (salvo experimento no-prod) |

---

## 2. Baseline Go

| Dimensión | Estado |
|-----------|--------|
| Backend | Plataforma Go 1.25.8+ (monorepo, roles api/worker), Chi, sqlc + pgx, Goose |
| Orquestación IA | `cloudwego/eino` (ADK, graphs leaf/chain/supervisor, streaming) |
| LLM | Bifrost OSS (proceso separado; cliente HTTP en `internal/llmgateway`) |
| Datastore | PostgreSQL 17 + pgvector + `background_jobs` |
| UI | Astro embebida (`go:embed` → distroless) |
| Roles | `api` (~62 MB, `CGO=0`) vs `worker` (~150–180 MB, CGO + DuckDB) |
| LOC estimada (2026-07) | ~39k prod + ~12k tests + ~10k sqlc generado |
| Posicionamiento OSS | [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md): Open Core sobre **binario Go**; Python archivado en `legacy/python-v1/` |

Paquetes más caros de portar: `handlers` (~15k), `knowledgesvc` (~9k), `llmgateway`, `agentrun` / `agents`, `jobs`, `dataagent`.

```mermaid
flowchart LR
  subgraph keep [Mantener sin reescribir]
    UI[Astro embed]
    API[Go API Chi]
    Worker[Go Worker jobs]
    Eino[Eino agents]
    Bifrost[Bifrost sidecar]
    PG[(PostgreSQL)]
  end
  subgraph rustMaybe [Rust solo si profiling lo justifica]
    Hot[Hot path crate]
  end
  UI --> API
  API --> Eino
  API --> Bifrost
  Worker --> PG
  API --> PG
  Worker -.->|FFI o subprocess opcional| Hot
```

### Dependencias críticas (bloqueo de port)

| Dependencia | Rol | Impacto en Rust |
|-------------|-----|-----------------|
| **`cloudwego/eino`** | DAGs de agentes, ADK, ReAct, streaming, tools | **Blocker** — sin equivalente drop-in; reescritura semántica completa |
| **Bifrost** (HTTP) | Proxy multi-provider, embeddings, ConfigStore en PG | Mantener sidecar; reimplementar cliente es viable |
| **pgx + sqlc + Goose** | CRUD tipado, migraciones embebidas, vector codec | Ecosistema Rust maduro; no justifica migración |
| **DuckDB (worker CGO)** | Data agents SQL | Ya rompe static-pure; `duckdb-rs` no elimina FFI |

---

## 3. Beneficios potenciales vs realidad del workload

| Beneficio | Relevancia en GratiaMesh | Nota |
|-----------|--------------------------|------|
| Memoria / sin pausas de GC | Baja–media | Workload I/O + LLM-bound; el GC de Go no es el pain actual |
| Safety en compile-time | Media | Go ya es memory-safe; Rust aporta ownership, no “más seguridad de producto” automática |
| Binario estático pequeño | Baja | Ya se cumple con `CGO_ENABLED=0` + distroless (~25–62 MB api) |
| Concurrencia sin data races | Media | Go + `make test-race` cubre el modelo; Rust lo fuerza en compile |
| Ecosistema vector nativo (Qdrant, LanceDB) | Baja | GratiaMesh apuesta a **pgvector in-PG**; ver [`PLAN_VECTOR_STORE_PROVIDERS.md`](PLAN_VECTOR_STORE_PROVIDERS.md) |
| “Cool factor” OSS | Baja–media | Puede atraer un nicho; fragmenta stack y curva de contribución |

**Lo que Rust no arregla:** latencia de chat, calidad RAG, coste de tokens, madurez de Bifrost, ni el roadmap de gobierno (RBAC / OIDC / OWL). Esas son las palancas de producto en [`TODO.md`](../PUBLIC_ROADMAP.md) y `PRODUCT_STRATEGY.md` (privado).

---

## 4. Riesgos y blockers

1. **Bloqueo Eino.** No hay equivalente drop-in de `cloudwego/eino` con la API/semántica usada en `agentrun` / `agents`. Alternativas Rust (`adk-rs`, `echo-agent`, `juncture`, etc.) son tempranas o de distinto modelo: implica reescribir orquestación + regresiones en SSE / tool-calling / multimodal.
2. **Segunda reescritura de lenguaje.** El producto ya migró de Python (`legacy/python-v1/`) a Go. Otra migración de runtime consume roadmap sin valor de usuario medible.
3. **Pérdida de velocity.** ~40k LOC + migraciones Goose + E2E Playwright acoplados al binario Go. Toolchain (Air, sqlc, Makefile, reglas `go-*.mdc`) está optimizada para Go.
4. **Producto / OSS.** GTM y docs venden monolito Go; dos lenguajes en el core complican contribuciones y releases.
5. **Worker CGO / DuckDB.** El worker ya rompe el ideal “static pure”; Rust no elimina esa complejidad (bindings siguen siendo FFI).
6. **Paridad de protocolo.** `/v1/chat/completions` tiene edge cases documentados (Roo Code, `attempt_completion`, usage en SSE, multimodal). Reescribirlos es alto riesgo de regresión.

---

## 5. Matriz componente a componente

| Componente GratiaMesh | Equivalente Rust plausible | Dificultad | Recomendación |
|----------------------|----------------------------|------------|---------------|
| Chi HTTP + middleware | axum / tower | S | No portar |
| sqlc + pgx | sqlx / SeaORM + tokio-postgres | M | No portar |
| Goose migrations | refinery / sqlx migrate | S | Schema SQL reutilizable; runtime irrelevante |
| Auth Argon2id + JWT | `argon2` + `jsonwebtoken` | S | Paridad fácil si hiciera falta |
| S3 / SeaweedFS | aws-sdk-rust | S | No portar |
| Bifrost HTTP client | reqwest + SSE | M | Mantener cliente en Go |
| **Eino agent graphs** | adk-rs / echo-agent / custom | **XL** | **Mantener Go** |
| SSE chat proxy | axum SSE | L | Mantener Go (edge cases) |
| `background_jobs` SKIP LOCKED | sqlx + tokio | M | Mantener Go |
| `vectorrepo` RRF CTE | SQL idéntico | S | SQL portable; runtime irrelevante |
| `knowledgesvc` (Tika, Drive, Git, …) | reqwest + git2 + Google APIs | L | Mantener Go |
| DuckDB data agents | duckdb-rs | M | Candidato híbrido futuro (tras profiling) |
| `go:embed` UI | `include_dir!` / rust-embed | S | Irrelevante |
| OpenAPI runtime desde router | utoipa | M | Mantener Go |
| OTel / Sentry / Prometheus | crates maduros | S | No portar |
| CLI (`gratiamesh-cli`) | clap | M | Mantener Go (mismo lenguaje que la API) |

---

## 6. Escenarios evaluados

### A — Reescritura total Go → Rust

| Dimensión | Valor |
|-----------|-------|
| Complejidad | XL |
| ~LOC | 40–80k (incl. tests y paridad) |
| Riesgo | alto |
| Superficie | todo `gratia-backend/` + Docker/Makefile/CI |
| Verificación | suite Go actual + E2E Playwright + harness de paridad chat/RAG |

**Decisión: rechazar.** Coste de oportunidad frente a features P0 (gobierno, calidad RAG, compliance).

### B — Greenfield Rust (producto paralelo)

Misma conclusión que A, peor: dos codebases, dos release trains, drift de schema y de protocolo OpenAI-compatible.

**Decisión: rechazar.**

### C — Híbrido: Go core + crates Rust en hot paths

Patrón: subprocess o C-ABI (`cdylib`) invocado desde worker/api.

Candidatos **solo tras benchmark** (`pprof` / flamegraph que muestre CPU en código propio):

- parsing / chunking CPU-bound a escala
- helpers DuckDB / transformación Parquet
- futuros conectores vector externos (si el plan de providers lo exige)

| Dimensión | Valor |
|-----------|-------|
| Complejidad | M–L por crate |
| ~LOC | ~200–2k por crate acotado |
| Riesgo | medio (FFI, builds duales, debug) |
| Superficie | worker o librería aislada; **no** `agents/` / `agentrun` en la primera iteración |
| Verificación | tests de paridad + `make test` / smoke worker |

**Decisión: aceptable como opción táctica, no estratégica.**

### D — Sidecar Rust solo para agents

Sustituir Eino por un framework Rust vía gRPC/HTTP. Duplica runtime, rompe el modelo “un binario”, añade latencia y superficie operativa.

**Decisión: rechazar**, salvo experimento aislado no-prod sin compromiso de producto.

---

## 7. Criterios de reapertura

Reconsiderar Rust (solo escenario **C**, o en extremo A) **si y solo si** se cumplen todos:

1. **Evidencia de profiling:** flamegraph / `pprof` muestra ≥ umbral significativo de CPU en código propio (no en espera de LLM/red/PG).
2. **Alcance acotado:** crate con API estable, sin tocar `internal/agents` ni `internal/agentrun` en la primera entrega.
3. **Paridad:** tests de golden / property que demuestren equivalencia funcional con la ruta Go.
4. **Operativa:** target Makefile + imagen worker documentados; sin degradar el story distroless del rol `api`.
5. **Producto:** justificación escrita en issue/PR enlazando a este documento y a métricas de usuario (p95, coste, precision@k), no a preferencia de lenguaje.

Sin esos criterios, issues/PRs de “port to Rust” del core se consideran **fuera de alcance**.

---

## 8. Recomendaciones accionables

1. **Lenguaje del core OSS = Go.** No abrir trabajo de rewrite sin caso de negocio medido (este documento es la referencia).
2. **Invertir en producto, no en lenguaje.** P0 de [`TODO.md`](../PUBLIC_ROADMAP.md) rinden más que cualquier ganancia teórica de Rust.
3. **Medir lo que importa:** latencia p95 chat (LLM + RAG), precision@k, coste de tokens, tamaño de imagen `api` — no microbenchmarks de frameworks HTTP.
4. **Si se propone un crate Rust:** aplicar la checklist de §7 antes de diseñar FFI.

---

## 9. Referencias

| Recurso | Uso |
|---------|-----|
| [`AGENTS.md`](../AGENTS.md) | Stack, convenciones, matriz de estimación |
| [`STATUS.md`](../STATUS.md) | Estado de features (chat, RAG, ADK, graph) |
| [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) | Open Core sobre binario Go |
| PRODUCT_STRATEGY.md (privado) | Priorización de producto |
| [`gratia-backend/go.mod`](../gratia-backend/go.mod) | Dependencias (Eino, pgx, Chi, …) |
| [`.cursor/rules/go-build.mdc`](../.cursor/rules/go-build.mdc) | Binario estático, distroless, flags de release |
| [`PLAN_VECTOR_STORE_PROVIDERS.md`](PLAN_VECTOR_STORE_PROVIDERS.md) | Menciones a stores Rust (Qdrant/LanceDB) como proveedores externos, no como rewrite del monolito |
