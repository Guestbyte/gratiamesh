# Plan: Fuzzing / property-based testing como palanca de verificación

> **Inspiración:** Dan Luu — *"Agentic test processes, LLM benchmarks and other notes on agentic coding"* ([danluu.com/ai-coding](http://danluu.com/ai-coding/)) y *"How well do agents use verification techniques?"* ([danluu.com/agentic-testing](https://danluu.com/agentic-testing/)).
> **Estado:** 📋 propuesto · **Prioridad:** alta (brecha detectada en análisis de planificación) · **Fecha:** 2026-09-17
> **Refs:** [`PLAN_AGENT_EVALUATION.md`](PLAN_AGENT_EVALUATION.md) · [`PLAN_GOLDEN_DATASETS.md`](PLAN_GOLDEN_DATASETS.md) · [`PLAN_RETRIEVAL_TESTING_TOOL.md`](PLAN_RETRIEVAL_TESTING_TOOL.md) · [`PLAN_ARS_PRODUCT.md`](PLAN_ARS_PRODUCT.md) · [`PLAN_RUNTIME_CONFORMANCE.md`](PLAN_RUNTIME_CONFORMANCE.md) · [`PLAN_PROMPT_AUTO_IMPROVE.md`](PLAN_PROMPT_AUTO_IMPROVE.md)

---

## 1. Problema

El análisis del artículo de Dan Luu frente a GratiaMesh marcó un **hueco concreto**: la plataforma **no tiene fuzzing ni property-based testing en ninguna capa**:

```bash
$ rg -l "func Fuzz|fuzz" gratia-backend --type go          # → (vacío)
$ rg -l "gopter|rapid" gratia-backend --type go            # → (vacío)
$ rg -c "property-based" gratia-backend --type go          # → (vacío)
$ make fuzz                                                   # → no existe el target
```

El único test "tipo tabla" es `static_not_found_test.go` (casos fijos, no generados). Los **LLMs son malos testeando** ("Write tests" → tests que "solo sirven para pasar un code review", según Luu), y **buenos generando fuzzers** — pero solo bajo dirección experta y con **feedback externo** que cierre gaps del propio fuzzer.

La tesis del artículo: en lugar de pedir al LLM *"encuentra bugs"* (falsos positivos, solo errores superficiales), pídele que **escriba generadores aleatorios de casos** y ejecútalos dentro de un arnés determinista que no dependa de la palabra del agente.

**Este plan convierte esa brecha en la tercera palanca de verificación del producto**, junto a Eval Suite (calidad e2e según dataset) y ARS (readiness de plataforma).

---

## 2. Objetivo

1. **F1 — Infraestructura stdlib pura** (`testing/quickcheck`) para property-testing de componentes internos, **sin dependencias nuevas** (go.mod queda igual; Go 1.26.8 lo trae como stdlib).
2. **F2 — Fuzzer de la propia plataforma** para los puntos de deserialización/parseo más sensibles (chat protocol, MIME/Tika, jobs).
3. **F3 — `fuzz` judge** en el catálogo Eval: fuzzers **generados por LLM por agente**, ejecutados contra el arnés real `agentrun`/tools, con `Shrink()` para aislar el caso mínimo.
4. **F4 — Feedback loop "regresión permanente"**: el caso mínimo que pilla un bug se promueve automáticamente a fila del dataset Eval (el "si un test encontraba un bug, se quedaba para siempre" de Centaur).
5. **F5 — Orchestrator de fuzzing** (nativo a GratiaMesh): target local, LLM-generated, o CI gate; reparación dirigida por el LLM (Luu: "el generador necesita feedback para cerrar gaps").

> **Fuera de alcance v1:** fuzzing de red/HTTP (es infra ajena), guiado por cobertura de instrumentación (no hay substrate para ello), fuzzing continuo en producción (requiere F1–F3 estables), "software factories" autónomos sin humano.

---

## 3. Modelo conceptual

### 3.1 Por qué esto ya encaja en GratiaMesh (y la arquitectura lo confirma)

El plan **no** inventa base nueva: reutiliza los tres pilares existentes:

| Pilar actual | Uso para fuzzing | Dónde |
|---|---|---|
| Eval Runner (`internal/eval/`, `jobs/worker_eval_run.go`) | Ejecuta casos contra arnés real, mide, persiste | **F3/F4** |
| Jueces deterministas (`internal/eval/judges.go`) | `RunDeterministicJudges` ya puntúa y persiste; añadir `fuzz` = 1 caso más del `switch` | **F3** |
| `judges JSONB` en `eval_suites` + `JudgeSpec` | Schema abierto a un `kind` nuevo, sin migración de forma | **F3** |
| Golden corpus (`fixtures/golden/`) | Provee gramática/semillas para generar casos de *dominio* | F2–F3 |
| `promptimprove/` (ciclo LLM con revert) | Patrón a copiar para el "reparador" del fuzzer (F5) | F5 |

Y una **diferencia crítica con los planes LLM-judge previos**: el veredicto del fuzz **no es un LLM** → **cero coste por caso, cero flakiness**. Es el oráculo determinista que Luu exige como "única forma de escalar".

### 3.2 La palanca que falta hoy vs. la que el artículo pide

| | Fuzzing (lo que falta) | Eval Suite (lo que hay) |
|---|---|---|
| Entradas | **Millones generadas aleatoriamente** | Dataset curado a mano (≤5000) |
| Oráculo | **Invariantes/propiedades** que deben cumplirse siempre | `expected_answer` / `expected_behavior` por fila |
| Regresión | Todo fallo encontrado queda en la suite para siempre | Solo si un humano lo promueve al dataset |
| Coste LLM | 0 por caso | Jueces LLM por caso |

---

## 4. Infraestructura F1: property-testing stdlib puro

### 4.1 Disponibilidad del generador

Go 1.26.8 (pin en `go.mod`: `go 1.26.8`) trae **property-based testing en la stdlib**: `quickcheck` / `gopter`-like capabilities en `testing/quickcheck`. De este modo **no se toca `go.mod` ni `go.sum`** (crítico: el repo exige pin exacto de deps, `.cursor/rules/go-modules.mdc`).

**Plan B (si la stdlib no basta):** `github.com/golang/quick` pinned por hash, o `gopter` — pero como dependencia nueva justificada y con `go mod tidy` obligatorio (regla `go-modules.mdc`). Este `make fuzz` debe poder correr **sin copiar arquitectura de TAV/TLA+**: el objetivo es cubrir invariantes de funciones/paquetes internos, **no** probar specs formales de todo el sistema.

### 4.2 Targets iniciales (mejor ratio bug/esfuerzo)

| Target | Fuente | Propiedades |
|---|---|---|
| `internal/chatprotocol/messages.go` | Actual LSP / codec serialización | Roundtrip `decode(encode(m)) == m`; invariantes UTF-8 |
| `internal/llmutil/type.go` + `openAIContentToMultiParts` (`chat_agent_proxy.go:97`) | Parser de contenido multimodal OpenAI | No panic en input arbitrario; arrays bien formados |
| `internal/eval/judges.go` | `RunDeterministicJudges` | `lexicalSimilarity` en `[0,1]`, simetría, no-NaN, orden estable |
| SQL probe (`internal/datasources/`) | Límites de tipos/identificadores | Idempotencia, límites en `[1,100]` (`top_k`) |
| Parsers Tika (`internal/extraction/`) | Entrada binaria arbitraria | Nunca panic |

### 4.3 API / formato

```
gratia-backend/internal/fuzz/
├── orchestrate.go        # NewOrchestrator; RunTarget, Shrink, Report
├── seed.go               # NewSeedSet (sintaxis determinista)
├── properties.go         # NewProperty; Evaluate (predicado)
├── report.go             # Reportar (mapa de fichero → hallazgos)
└── fuzz_test.go          # smoke: 1000 seeds en 1s, sin network
```

Semillas: para el **dominio** (Acme golden) se extraen del corpus; para **protocolo** se usa una micro-gramática base (tokens OpenAI `content` array, mensajes chat). La **falsa positividad se ataca con `Shrink()`**: el caso mínimo se mueve a un fichero `_regression.go` (testify), cumpliendo el "para siempre".

### 4.4 Verificación F1

- [ ] `make fuzz` corre ≥3s por chequeo, 0 fallos en verde
- [ ] Chequeos con `-race` (concurrencia del código bajo prueba)
- [ ] `go vet ./...` limpio; sin deps nuevas

---

## 5. F2: Fuzzer LLM-generado de la plataforma (offline)

El mapeo directo del artículo: en lugar de pedir al LLM "audita mi código", pedirle un **generador aleatorio para un componente concreto**, ejecutarlo localmente y triar.

### 5.1 Pipeline

```
[target: chatprotocol | extraction | datasource-probe]
        │
        ▼
  LLM blueprint → quickcheck.Property / generador go (Bifrost)
        │
        ▼
  make fuzz · N iteraciones · determinista (seed fija)
        │
        ▼
  Shrink → caso mínimo → testify ⊗ datasets
```

### 5.2 Contrato del blueprint (JSON estricto, como `promptimprove/`)

```json
{
  "target": "chatprotocol",
  "property": "roundtrip_decode_encode",
  "generator": "generar N mensajes con roles/tool-calls/imágenes arbitrarias",
  "seed_source": "fixtures/golden/",
  "timeout_sec": 30
}
```

### 5.3 Verificación F2

- [ ] 2 fuzzers generados funcionando: `chatprotocol` (roundtrip) + `extraction` (no-crash)
- [ ] Cada hallazgo humano/triageado se promueve a suite de regresión (testify existente)

---

## 6. F3: `fuzz` judge en Eval Suite (integración de producto)

### 6.1 `JudgeKind` nuevo

`internal/eval/judges.go` — `RunDeterministicJudges` ya tiene un `switch` por `spec.Kind`; añadir `JudgeFuzz`:

```go
case JudgeFuzz:
    out = append(out, scoreFuzz(spec, in))   // invariantes sobre la respuesta del agente
```

**Diferencia clave vs. jueces actuales** (exact/contains/similarity): el `fuzz` judge **no depende de `expected_answer`** — usa **propiedades**:

| Propiedad | Definición | Detección típica |
|---|---|---|
| `well_formed_json` | La respuesta parsea como JSON válido | JSON rotos, truncados |
| `no_empty_result` | Respuesta no vacía ni placeholder | Respuestas vacías / "no encontré nada" sin motivo |
| `schema_conformance` | Cumple un JSON Schema proveído en `config` del judge | Contract drift agente→schema |
| `no_hallucination_marker` | No contiene marcadores de abort/error interno | Fallos enmascarados |

El objetivo es **oráculo barato y determinista**: el fuzzer (F5) genera variaciones de filas/inputs; el arnés (runner de Eval) ejecuta el agente; el judge `fuzz` verifica las invariantes; **triage humano promueve** los hallazgos a dataset. Sin LLM en el hot path → sin flakiness.

### 6.2 Por qué `fuzz` es "conformance" en vez de "search"

Luu: los fuzzers convierten el *problema abierto* (¿hay bug aquí?) en un *chequeo cerrado* (¿esta invariante se cumple?). La UI Operate → Evaluation ya tiene la maquinaria (runs, comparación vs baseline, soft gate) — el judge `fuzz` solo añade una columna de verificación **sin LLM**, abaratando suites enteras y detectando cosas que ni el dataset ni los jueces LLM ven (p. ej. formateo ilegible o respuestas robadas/truncadas).

### 6.3 Verificación F3

- [ ] Suite con `judges: [{"kind": "fuzz", "config": {"property": "well_formed_json"}}]` corre y puntúa
- [ ] Caso con JSON roto → `Passed=false` sin LLM
- [ ] Zero coste LLM en el judge

---

## 7. F4: Feedback loop "regresión permanente"

El elemento que Luu marca como **el que hace funcionar el modelo Centaur** ("si un test encontraba un bug que luego arreglamos, nos quedábamos con el test para siempre"):

```
hallazgo fuzz (local o LLM-gen)
        │
        ▼
  Shrink → caso mínimo reproducible
        │
        ▼
  CONVERTIR AUTOMÁTICAMENTE EN:
  ├─ testify regression test (paquete del componente)
  └─ fila del dataset Eval (si toca comportamiento de agente)
        │
        ▼
  CI (make test / make fuzz) lo ejecuta en cada PR → el bug NO puede volver
```

- **Migración/residual:** el plan no introduce siempre un schema nuevo en F4 por sí solo; para persistir el **triage humano** de hallazgos se requiere una tabla ligera (ver §9, Fase 5 — opcional si se persiste localmente en fuentes/JSON de fixture).
- **Anti-pattern del repo:** no editar `internal/db/*.go` a mano (sqlc). Si F4 necesita persistencia SQL, migración Goose nueva + `make sqlc-generate`.

### 7.1 Verificación F4

- [ ] Hallazgo promovido → prueba lo enroja → fix → prueba en verde → se queda como regression
- [ ] Mismo hallazgo reintroducido → CI falla (el test no se borra)

---

## 8. F5: Orchestrator de fuzzing

Mapea la fase que Luu dice que "falla de forma divertida en LLMs puros": **el gap entre lo que el fuzzer cubre y lo que no**, y lo cierra con **feedback**:

```
loop:
  ejecutar fuzzer (seed determinista o LLM gen)
  hallazgos → Shrink → triage
  gaps de cobertura detectados (basado en seeds/props sin fallo)
  human/LLM → "reparar" el fuzzer: añadir seeds/props
```

| Fuente | Mecanismo | Dónde |
|---|---|---|
| Local determinista | Seeds/generadores en `internal/fuzz/` | F1–F2 |
| LLM-generated | Blueprint strict (igual que `promptimprove/research.go`) | F2–F3 |
| CI | `make fuzz` como pre-PR | F1–F4 |

**El fuzzer no se auto-mejora solo** (Luu): el humano (o un LLM con `ApplyModes` tipo `propose_only`/`apply_best_on_success`, igual que prompt-improve) decide qué gap cerrar. Al igual que `promptimprove`, **no mutar el agente/componente durante los ciclos** — el feedback externo es indispensable.

---

## 9. Implementación (matriz de fases)

> Sin estimaciones temporales (§14 AGENTS.md). Matriz por ítem, priorizada por ROI.

| Fase | Ítem | Complejidad | ~LOC | Riesgo | Superficie | Depende de | Verificación |
|---|---|---|---|---|---|---|---|
| **1** | `internal/fuzz/` core: orchestrator + seed + property + report (stdlib quickcheck) | `M` | ~400 | bajo | `internal/fuzz/`, `Makefile` | ninguno | `make fuzz` corre en 30s |
| **1** | Fuzzer #1: `chatprotocol` roundtrip decode/encode | `S` | ~120 | bajo | `chatprotocol/` | core F1 | 1 hallazgo mínimo |
| **1** | Fuzzer #2: `llmutil`/`openAIContentToMultiParts` no-crash | `S` | ~120 | bajo | `llmutil/`, `chat_agent_proxy.go` | core F1 | seeds 10k sin panic |
| **1** | `make fuzz` + `make test-all` incluye fuzzing | `S` | ~30 | bajo | `Makefile` | core F1 | CI verde |
| **2** | Fuzzer #3: `internal/eval/judges.go` pure properties | `S` | ~80 | bajo | `eval/` | core F1 | simetría y bounds |
| **2** | Fuzzer LLM-generated offline (Bifrost) con blueprint strict | `M` | ~250 | medio | `fuzz/` + `llmgateway` | F1, patrón `promptimprove` | 2 fuzzers funcionando |
| **2** | Triage + promote → testify regression + dataset Eval | `M` | ~200 | medio | `fuzz/`, `eval/` | F1–F2 | hallazgo → regression |
| **3** | `JudgeKind` `fuzz` en `judges.go` (property `well_formed_json`, `no_empty_result`, `schema_conformance`) | `M` | ~150 | bajo | `eval/` | F2 | JSON roto → `Passed=false` |
| **3** | Ejecutar fuzz en **runtime real** (agentrun reutilizando runner Eval), zero-LLM | `M` | ~250 | medio | `eval/`, `agentrun/` | F3 | agente + fuzz judge en suite |
| **4** | CI gate de regresión (regresión permanente con dataset en CI) | `M` | ~120 | medio | CI + `Makefile` | F4 | PR que rompe invariante → rojo |
| **4** | Integración con `PLAN_RETRIEVAL_TESTING_TOOL` (fuzz de `buildAdHocRetriever` settings) | `M` | ~120 | bajo | `retrieval_test/` | F1–F2, retriever tool | weights bounds |
| **4** | UI Operate → Evaluation: toggle `fuzz judge` + indicador zero-cost | `S` | ~200 | bajo | `eval-*.astro` | F3 | E2E operate-eval |
| **4** | Persistencia de triage (tabla ligera, migración Goose nueva + sqlc) | `M` | ~200 | medio | `migrations/`, `fuzz/` | F4 | `make sqlc-generate` |

---

## 10. Integración con el resto del sistema

| Plan contiguo | Encaje |
|---|---|
| `PLAN_RETRIEVAL_TESTING_TOOL.md` | F2–F3 pueden fuzzear `buildAdHocRetriever` (settings bounds) — sin tocar embeddings |
| `PLAN_RUNTIME_CONFORMANCE.md` | `make conformance` (fuzzing de parser de specs) es la misma familia; comparten patrón "contrato → generador → gates CI" |
| `PLAN_AGENT_EVALUATION.md` | Judge `fuzz` entra sin nueva migración de forma (`judges JSONB`); triage de hallazgos alimenta datasets (F3–F4) |
| `PLAN_GOLDEN_DATASETS.md` | Fuente de gramática para dominios (Acme); los hallazgos regresivos se añaden al corpus (checklist §9 del plan golden) |
| `PLAN_ARS_PRODUCT.md` | ARS-4 (drift/golden) + fuzz → dos veces la misma señal anti-degradación |
| `PLAN_PROMPT_AUTO_IMPROVE.md` | El orchestrator (F5) reutiliza el patrón de ciclos con revert y apply modes |

---

## 11. Riesgos y mitigaciones

| Riesgo | Mitigación |
|---|---|
| **Fuzzers que no encuentran nada → falsa sensación de seguridad** | Los fuzzers no son "buscar bugs", son "probar propiedades"; documentar cobertura alcanzada y gap feedback (F5) |
| **Coste de ejecutar fuzzing largo** | `timeout_sec` por target; semillas deterministas en CI; el grueso es offline local, no en CI en v1 |
| **Hallazgos de fuzz "no reales" (triviales)** | `Shrink()` + triage humano (igual que en Centaur: 1–2 ingenieros de triage) |
| **Fuzzer LLM que genera invariantes vacuas** | Contrato estricto JSON; propiedad debe ser no-trivial; revisión en PR del blueprint antes de ejecutar |
| **No cero-falsos-positivos** | El judge `fuzz` es determinista (0 LLM); los hallazgos requieren shrink + doble-chequeo |

---

## 12. Resultado esperado

```bash
make fuzz          # 30s local, semillas deterministas, 0 deps nuevas
make test          # incluye regresiones promovidas (por defecto)
make test-all      # lint + go test + fuzz + embed + e2e
```

- **Corta distancia a valor:** F1 (stdlib) + 2 fuzzers + `make fuzz` = **primer PR (~550 LOC Go, 0 deps)**.
- **Cierre del hueco del análisis:** convierte a GratiaMesh de "verificación e2e solo con datasets curados" a "verificación e2e + fuzzing determinista + regresión permanente" — exactamente el *eje* que el artículo de Luu identifica como la palanca de escalado de agentes.
- **Sin topicalizar el arnés:** los resultados de fuzzing alimentan los mismos reports/CI/ui que los unit tests y Eval Suite, no crean un flujo paralelo.