# Investigación: Admin Dashboard Go + HTMX (vs Astro actual)

> **Estado:** investigación cerrada (2026-09-08) — **no adoptar migración completa**.  
> **Naturaleza:** evaluación de propuesta de UI server-driven (Go templates/Templ + HTMX + Alpine) para Gratia Console.  
> **Relacionado:** [`gratia-frontend/docs/UI_PLAN.md`](../gratia-frontend/docs/UI_PLAN.md) · [`PLAN_END_USER_CHAT.md`](PLAN_END_USER_CHAT.md) · [`PLAN_BARE_METAL_DEPLOY.md`](PLAN_BARE_METAL_DEPLOY.md) · [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) · [`AGENTS.md`](../AGENTS.md) §14

---

## TL;DR

La fricción DX del `make frontend-embed` es **real**, pero la propuesta **sobreestima** el problema del stack actual y **subestima** el coste de reescritura + el choque con el contrato **API-first** del producto.

| Pregunta | Respuesta |
|----------|-----------|
| ¿Vale la pena migrar Console (`/admin`) a Go+HTMX? | **No** (migración completa). Coste XL, riesgo alto, beneficio DX marginal frente a backlog P0. |
| ¿Hay bloqueos técnicos duros? | Ninguno *imposible*; sí **bloqueos de producto/arquitectura** (API dual, chat SSE, toolchain Tailwind/i18n). |
| ¿Qué sí hacer? | Mejorar DX del embed / hot-reload; opcionalmente **islands HTMX** en 1–2 tablas CRUD si se demuestra ganancia. |

**Veredicto en una línea:** el stack actual ya es MPA estático + Alpine (no React SPA); HTMX no elimina Node del build de diseño ni duplica menos lógica — **mueve** la UI a Go y **duplica** JSON+HTML mientras existan CLI, OpenAPI y `/v1`.

---

## 1. Propuesta evaluada (resumen)

| Pieza | Propuesta |
|-------|-----------|
| Rendering | Go `html/template` o **Templ** |
| Interactividad remota | **HTMX** (CRUD, tablas, filtros, modales) |
| Interactividad local | Alpine (menús, toggles, confirms) |
| Gráficos | Chart.js / ApexCharts + `htmx:afterSettle` |
| DX | Un solo proceso (Air); “cero build JS” |

Motivación declarada: fricción Astro↔Go, doble mantenimiento modelos/rutas, panel admin 30+ páginas CRUD.

---

## 2. Estado real del frontend Gratia (evidencia 2026-09-08)

### 2.1 Superficie

| Métrica | Valor aproximado |
|---------|------------------|
| Archivos bajo `gratia-frontend/src` | ~72 |
| Páginas Console `/admin/*` | ~32 |
| Specs Playwright | ~35 |
| LOC Astro/JS/TS en `src` (wc) | ~26k |
| Definiciones `Alpine.data` | ~38 |
| Llamadas `fetch(` (fuera e2e) | ~300 |
| Scripts JS pesados (`public/lib/admin/`) | p.ej. `knowledge.js` ~1.7k, `sandboxes.js` ~1.5k, `models.js` ~0.9k |

Páginas densas (no “CRUD de una tabla”): `agents`, `knowledge`, `sandboxes`, `settings`, `webhooks`, `alerts`, `eval-*`, `import-export`, playground, `/app` chat (~1.6k LOC).

### 2.2 Qué es *realmente* el stack hoy

- **Astro prerender estático** + **Alpine** + `fetch` a `/api/v1/*` (principio explícito en `UI_PLAN.md`: API-first, sin React).
- Binario Go embebe `internal/static/web/dist` (`go:embed`); producción = un artefacto.
- Superficies distintas: **Console** `/admin/*`, **end-user chat** `/app/*`, APIs **`/api/v1`** + **`/v1`** (OpenAI-compatible), CLI, OpenAPI runtime.

Esto **no** es una SPA pesada tipo React/Next con estado cliente gigante. La fricción principal es el **paso de sync embed**, no el modelo mental “SPA vs servidor”.

### 2.3 Fricción DX actual (válida)

| Dolor | Efecto |
|-------|--------|
| Tras cambiar `gratia-frontend/src` o `public/` → obligatorio `make frontend-embed` | Olvido = UI vieja en binario/k3s |
| Node ≥ 22.12 en toolchain de build | Dependencia de Node en CI/Docker stage frontend |
| Dos árboles (`gratia-frontend` + handlers JSON) | Tipos/contratos no compartidos (Go structs ↔ JSON ad-hoc en JS) |

**No observado como dolor dominante:** CORS en prod (mismo origen), ni necesidad de Vite en runtime (solo build).

---

## 3. Beneficios prometidos vs realidad en Gratia

| Beneficio prometido | Evaluación en este repo |
|---------------------|-------------------------|
| Un solo proceso en dev | **Parcial.** Air ya recarga Go; UI hoy necesita embed. Se puede acercar con watch/sidecar **sin** reescribir 26k LOC. |
| Cero build JS | **Falso en la práctica.** Tailwind v4 hoy va por Vite; Templ es codegen; Chart.js sigue siendo JS; i18n client-side habría que reubicarlo. |
| Sin redundancia modelos/rutas | **Engañoso.** Producto **debe** seguir exponiendo JSON (`/api/v1`, CLI, SDKs, widget, `/v1`). HTMX añade **segunda** capa de render (HTML fragments) encima de la API, no la sustituye. |
| Latencia ms por templates Go | **Irrelevante** frente a LLM/RAG/DB. Bottleneck no es Astro estático. |
| CRUD/tablas más simples | **Cierto en abstracto** para listados tontos; **falso** para sandboxes/knowledge/eval/playground/chat. |

---

## 4. Bloqueos y riesgos

### 4.1 Bloqueos de producto / arquitectura (duros)

1. **API-first es identidad de plataforma**  
   Consola es un cliente más. Migrar admin a solo HTML acopla ops UI al servidor y **no** elimina el mantenimiento JSON para CLI/OpenAPI/integradores. Riesgo: dos UIs mentales (handlers JSON + handlers HTML) peor que Astro+fetch.

2. **Chat y Playground (SSE / streaming / adjuntos)**  
   HTMX no es el modelo natural para streams token-a-token, tool panels, ni historial rico. Habría que mantener islas JS grandes → híbrido peor que el actual.

3. **Dos productos UI**  
   `/admin` + `/app` (+ branding white-label). Migrar “solo admin” deja Astro/Node igual; migrar ambos = reescritura total.

4. **Prioridad roadmap**  
   P0 activo: bare-metal (`PLAN_BARE_METAL_DEPLOY.md`). RBAC, L2, tools/MCP, sandboxes. Una migración UI XL **compite** directamente con entrega OSS.

### 4.2 Bloqueos técnicos (superables, caros)

| Tema | Impacto |
|------|---------|
| **Templ** | Codegen + tooling; no es “solo Go”. `html/template` escala mal en partials tipados. |
| **Tailwind / design system** `--g2-*` | O se mantiene Node (Tailwind CLI), o se pierde el sistema visual actual. |
| **i18n** (`i18n-en.json` / `i18n-es.json`) | Hoy cliente; en SSR hay que decidir locale server-side + cache fragments. |
| **Confirmaciones** (`gmConfirm`) | Reescribibles; no bloqueo. |
| **E2E Playwright** | ~35 specs acopladas a DOM Alpine; reescritura casi total. |
| **Gráficos** | Contrato HTMX↔Chart.js viable; coste de lifecycle (destroy/recreate) medio. |
| **Auth cookie** | Compatible con HTMX; cuidado con CSRF si se pasa de JSON same-origin a form posts (hoy mayormente `fetch` + cookie). |
| **Distroless / embed** | HTML embebido o servido desde FS sigue siendo viable; no es ventaja diferencial vs Astro embed. |

### 4.3 Anti-patrones si se forzara la migración

- Handlers que a veces devuelven JSON y a veces HTML sin capa clara (`HX-Request` ad-hoc en 100+ rutas).
- Duplicar lógica de list/filter en template Go *y* en queries ya usadas por API.
- Dejar `/app` en Astro y `/admin` en Templ → dos toolchains + dos estilos de test.
- “Probar HTMX” reescribiendo `sandboxes` o `knowledge` primero (peor ROI).

---

## 5. Complejidad (matriz AGENTS.md §14)

Estimaciones **sin duración temporal**.

| Ítem | Complejidad | ~LOC | Riesgo | Superficie | Verificación |
|------|-------------|------|--------|------------|--------------|
| Spike: 1 página CRUD list+filter en Templ+HTMX | `M` | ~300–600 (BE+templates+CSS mínimo) | medio | `handlers/` + `internal/ui/` nuevo | smoke manual + 1 e2e |
| Islands HTMX en tabla existente (p.ej. jobs) sin quitar Astro | `M` | ~200–400 | bajo–medio | 1 página + fragment endpoint | e2e operate-jobs |
| Migración completa Console `/admin` | `XL` | ~15k–30k+ (reescritura) | **alto** | casi todo FE + muchos handlers + e2e | `make test-e2e` + regresión ops |
| Incluir `/app` + playground en la migración | `XL` | +5k–10k | **alto** | chat SSE, attachments | parity chat + e2e app |
| Mejorar DX embed (watch / auto-sync / sidecar Astro en k3s-dev) | `S`–`M` | ~50–300 (Makefile/scripts/Helm) | **bajo** | `Makefile`, `deploy/k3s-dev` | cambio UI visible sin embed manual |

**Conclusión de complejidad:** el spike es asequible; la migración completa es del orden de **reescribir el frontend entero** con peor encaje en chat y sin retirar la API JSON.

---

## 6. Motor de plantillas (investigación pedida)

| Criterio | `html/template` | Templ |
|----------|-----------------|-------|
| Tipado | Débil | Fuerte (Go) |
| DX partials/layouts | Verbose, fácil romper en runtime | Mejor composición |
| Toolchain | Stdlib | Generador + watch |
| Ecosistema HTMX | Manual | Comunidades con ejemplos |
| Alineación “cero build” | Mejor | Peor (codegen) |

**Recomendación *si* hubiera greenfield admin-only:** Templ.  
**Recomendación *en Gratia ahora*:** no introducir ni uno ni otro a escala; el problema no es el motor.

Patrón HTMX `HX-Request` → full page vs fragment: **bien conocido y viable**; el coste está en **N fragmentos × N pantallas**, no en el header.

Gráficos: contrato razonable = fragment con `<canvas data-chart='…'>` + listener `htmx:afterSettle` que `Chart.getChart(el)?.destroy()` y re-crea. No es bloqueo; tampoco justifica migración.

Air + reload de `.templ`/`.html`: viable; **no** elimina necesidad de assets CSS/JS versionados.

---

## 7. ¿Vale la pena?

### No (migración completa), porque:

1. Coste **XL** sobre UI ya madura (~26k LOC, 35 e2e, Console reciente).
2. No elimina Node si se quiere preservar Tailwind/design system.
3. No elimina dualidad de contratos: la plataforma **sigue** siendo API JSON.
4. Empeora superficies críticas (chat, playground, sandboxes) o deja un híbrido peor.
5. Desvía capacidad del P0 bare-metal y del resto del roadmap público.

### Sí tendría sentido *en otro contexto*:

- Greenfield admin **sin** API pública estable, sin CLI, sin chat embebido.
- Equipo que solo escribe Go y acepta HTML-first como producto.
- CRUD interno de 5–10 pantallas tontas.

GratiaMesh no es ese contexto.

### ROI relativo

```text
Mejorar DX embed / hot-reload     ████████░░  alto ROI, bajo riesgo
HTMX island en 1 tabla CRUD       ████░░░░░░  ROI dudoso (aprendizaje)
Migración total Go+HTMX           █░░░░░░░░░  ROI negativo hoy
```

---

## 8. Plan de acción recomendado

### Decisión

**D1 (2026-09-08):** No planificar migración completa Astro→Go+HTMX para Console ni `/app`.

**D2:** Tratar la fricción como problema de **toolchain de desarrollo**, no de arquitectura de UI.

**D3:** Mantener API JSON como fuente de verdad; UI = cliente embebido (Astro/Alpine) + CLI + integradores.

### Fase A — DX (hacer)

1. Documentar en onboarding el flujo único: editar FE → `make frontend-embed` (ya en reglas Cursor); opcional target `frontend-watch` (entr/`watchexec` → embed).
2. Evaluar en `deploy/k3s-dev` un **sidecar o job de sync** que detecte cambios en `gratia-frontend` y dispare embed+air touch (sin cambiar arquitectura).
3. Opcional: en bare-metal docs, dejar claro que Node es **solo build-time** (multi-stage), no runtime — alinea con narrativa binario único.

### Fase B — Spike opcional (solo si se insiste en evidencia)

1. Elegir página **CRUD simple** (p.ej. fragmento de jobs list o alert firings), **no** sandboxes/knowledge/chat.
2. Añadir `GET` fragment HTML detrás de flag/dev route + HTMX swap; medir LOC y DX subjetiva.
3. Criterio de éxito del spike: menos código *y* sin duplicar lógica de negocio ya en JSON handlers. Si hay que forkingar queries/DTOs → **abortar**.

### Fase C — Explicitamente fuera de alcance

- Reescribir Console completa en Templ/HTMX.
- Sustituir `/api/v1` por HTML para admin.
- Mezclar Fiber u otro router “por la UI” (Chi se mantiene).

### Si en el futuro se reabre

Requisitos mínimos para reabrir el debate:

- Consola reducida a CRUD dominante **y** chat/playground externalizados.
- O decisión de producto de **abandonar** clientes JSON para admin (rompe CLI/OpenAPI story).
- O greenfield módulo admin aislado sin paridad con UI actual.

Ninguno aplica hoy.

---

## 9. Respuestas a las 4 tareas de investigación de la propuesta

| # | Tarea | Conclusión |
|---|-------|------------|
| 1 | `html/template` vs Templ | Templ preferible en greenfield; **no introducir** a escala en Gratia ahora. |
| 2 | Patrón fragmentos `HX-Request` | Patrón sólido; el coste es N pantallas + dual JSON/HTML. |
| 3 | Estrategia gráficos | Viable vía `htmx:afterSettle`; no es diferenciador. |
| 4 | Air live-reload templates | Viable; no resuelve Tailwind/i18n/chat ni justifica migración. |

---

## 10. Referencias internas usadas

- Inventario páginas: `gratia-frontend/src/pages/admin/**`, `app/**`
- Principios UI: `gratia-frontend/docs/UI_PLAN.md` (API-first, no React)
- Chat end-user: `docs/PLAN_END_USER_CHAT.md`
- Embed: `gratia-backend/internal/static/embed.go`, `Makefile` `frontend-embed`
- Roadmap P0: `PUBLIC_ROADMAP.md`, `docs/PLAN_BARE_METAL_DEPLOY.md`
- Posicionamiento API/binario: `docs/OPEN_SOURCE_STRATEGY.md`, `AGENTS.md`

---

## Changelog

| Fecha | Cambio |
|-------|--------|
| 2026-09-08 | Investigación inicial; veredicto **no migrar**; plan DX + spike opcional |
