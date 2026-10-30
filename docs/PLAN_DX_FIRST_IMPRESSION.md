# Plan — Ajuste DX “primera impresión” (crítica externa 2026-10)

> Respuesta estructurada a la revisión **desde fuera**: desarrollador nuevo, sin contexto de equipo, que lee docs + código + intenta levantar la plataforma.
> **No sustituye** [`PLAN_ADOPTION_ONE_COMMAND.md`](PLAN_ADOPTION_ONE_COMMAND.md) ni [`PUBLIC_ROADMAP.md`](../PUBLIC_ROADMAP.md); **complementa** con acciones concretas por punto de fricción.
> **Formato de esfuerzo:** complejidad · ~LOC · riesgo · superficie · verificación (sin estimaciones temporales).

---

## Resumen ejecutivo

| # | Punto de crítica | Palanca principal | Prioridad |
|---|------------------|-------------------|-----------|
| 1 | Entrada fragmentada / docs contradictorios | **Un onboarding canónico** + banner en docs obsoletos | **P0** |
| 2 | Superficie de producto abrumadora | **Mapa “core vs optional”** + Console simplificada por rol | **P0** |
| 3 | Coste operativo alto | **Perfil Compose “minimal”** documentado + wizard | **P0** (parcial ✅ Compose) |
| 4 | Sorpresa `frontend-embed` | **DX embed / hot-reload** (ver [`PLAN_ADMIN_GO_HTMX.md`](PLAN_ADMIN_GO_HTMX.md) Fase A) | **P1** |
| 5 | Acoplamiento eino/Bifrost | **Guía “extender agentes”** + diagrama de boundaries | **P1** |
| 6 | Seguridad / gobernanza OSS | **Matriz “dev vs prod”** + checklist setup wizard | **P1** |
| 7 | Fricción contribuir / testear | **`make dev-lite`** + CONTRIBUTING reordenado | **P1** |
| 8 | Deuda documental / legado | **Archivar o marcar stale** + índice único de docs | **P2** |
| 9 | Veredicto (ratio complejidad/claridad) | **Medir** con script de smoke + encuesta interna | **P2** |

---

## 1. No sé por dónde entrar (docs inconsistentes)

### Objetivo

En **5 minutos** un visitante sabe: (a) camino **usuario/evaluador** (Compose, sin clone), (b) camino **contribuidor** (clone + bare o k3s advanced), (c) **fuente de verdad** del estado del producto.

### Ajustes

| ID | Acción | Complejidad / ~LOC / riesgo / superficie / verificación |
|----|--------|--------------------------------------------------------|
| 1.1 | Crear **`docs/ONBOARDING.md`** (≤300 líneas): tabla de caminos, prereqs, URLs, “qué ignorar al principio”, enlace a Swagger/OpenAPI | `S` / ~250 docs / bajo / `docs/` / revisión por par externo |
| 1.2 | En **`README.md`**: bloque único “Start here” → `ONBOARDING.md`; Compose = default; k3s = “Contributors (advanced)” | `S` / ~40 / bajo / `README.md` / diff legible |
| 1.3 | **`ARCHITECTURE.md`**: banner superior *“Snapshot histórico — ver `STATUS.md` + `PUBLIC_ROADMAP.md`”*; opcional: mover contenido obsoleto a `docs/archive/` o regenerar TL;DR desde STATUS | `M` / ~200 docs / bajo / `ARCHITECTURE.md` / sin afirmaciones falsas sobre RAG |
| 1.4 | **`CONTRIBUTING.md`**: primer párrafo = “Si solo quieres probar → ONBOARDING §Evaluador”; segundo = entorno contribuidor | `S` / ~30 / bajo / `docs/CONTRIBUTING.md` |
| 1.5 | Regla CI/docs (opcional): script que falla si `ARCHITECTURE.md` menciona “T9 pendiente” sin marker de archivo | `S` / ~80 / bajo / `scripts/` / `make lint-docs` dry-run |

### No hacer (YAGNI)

- Unificar los 65 `PLAN_*.md` en un solo doc (mantener planes; **indexar**).

### Dependencias

- Ninguna bloqueante; alinear mensajes con [`PLAN_ADOPTION_ONE_COMMAND.md`](PLAN_ADOPTION_ONE_COMMAND.md) §2.

---

## 2. Superficie de producto enorme

### Objetivo

Responder en una página: **“GratiaMesh Core”** (auth, agents, knowledge RAG, chat API, jobs) vs **módulos opcionales** (eval, sandboxes MCP, autoscaling interno, ai-memory, observability stack).

### Ajustes

| ID | Acción | Complejidad / ~LOC / riesgo / superficie / verificación |
|----|--------|--------------------------------------------------------|
| 2.1 | **`docs/PRODUCT_MAP.md`**: diagrama C4 simplificado + tabla módulo → despliegue requerido → doc canónico | `M` / ~400 docs / bajo / `docs/` / nuevo dev nombra 3 features core |
| 2.2 | **`PUBLIC_ROADMAP.md`**: sección “Core OSS hoy” (5 bullets) separada de “Experimental / planificado” | `S` / ~50 / bajo / raíz / |
| 2.3 | Console: **modo “Essentials”** (flag `app_settings` o query `?view=essentials`) oculta nav Operate avanzado (eval, autoscale) hasta activar — *opcional si UI costosa* | `L` / ~400 FE+BE / medio / `gratia-frontend`, settings / E2E smoke nav |
| 2.4 | **`docs/PLANS_INDEX.md`**: índice categorizado (Deploy, Security, Knowledge, Eval, …) con 1 línea cada uno | `S` / ~150 / bajo / `docs/` | grep `PLAN_` desde README |

### No hacer

- Eliminar features del binario para “simplificar” la narrativa.

### Dependencias

- 2.1 alimenta 1.1 (ONBOARDING enlaza PRODUCT_MAP).

---

## 3. Coste operativo alto

### Objetivo

Un evaluador puede levantar **solo lo necesario** para chat + un documento RAG, con lista explícita de servicios y RAM orientativa.

### Ajustes

| ID | Acción | Complejidad / ~LOC / riesgo / superficie / verificación |
|----|--------|--------------------------------------------------------|
| 3.1 | Documentar perfil **`minimal`** en Compose (sin ai-memory, sin observability, Tika off si `extraction_mode=internal`) — puede ser `--profile` nuevo o tabla en compose README | `M` / ~150 compose+docs / medio / `deploy/compose/` / `docker compose config` + health |
| 3.2 | **`docs/DEPLOY_PROFILES.md`**: matriz servicio × perfil (minimal / memory / full / k3s-dev) × RAM aproximada | `S` / ~120 / bajo / `docs/` | |
| 3.3 | Wizard P1 ([`PLAN_ADOPTION_ONE_COMMAND.md`](PLAN_ADOPTION_ONE_COMMAND.md)): paso “¿Solo chat+RAG?” desactiva perfiles pesados | `L` / ya planificado / medio / compose+UI / happy path E2E |
| 3.4 | README: quitar impresión de que k3s es el camino corto; **Compose first** ya iniciado — reforzar | `S` / ~20 / bajo / `README.md` | |

### Dependencias

- 3.1 puede requerir validar worker con `tika.enabled=false` (ya documentado en STATUS).

---

## 4. Sorpresa del `frontend-embed`

### Objetivo

Contribuidor que edita UI **ve cambios** sin recordar manualmente `make frontend-embed` en el loop habitual.

### Ajustes

| ID | Acción | Complejidad / ~LOC / riesgo / superficie / verificación |
|----|--------|--------------------------------------------------------|
| 4.1 | **`docs/ONBOARDING.md` §Contribuidor UI**: explicar embed en 10 líneas + enlace regla `.cursor/rules/frontend-embed.mdc` | `S` / incl. en 1.1 / bajo | |
| 4.2 | Implementar **Fase A** de [`PLAN_ADMIN_GO_HTMX.md`](PLAN_ADMIN_GO_HTMX.md): watch `gratia-frontend` → sync `internal/static/web/dist` (Make target o sidecar en bare/k3s-dev) | `M` / ~200 / bajo / `Makefile`, `deploy/` | editar CSS → refresh browser |
| 4.3 | **`make frontend-dev`**: Astro dev proxy a API `:8080` para Console sin rebuild Go (documentado como alternativa) | `M` / ~100 / bajo / `Makefile`, `gratia-frontend/` | |
| 4.4 | Mensaje en **`gratia-frontend/README.md`** (crear si falta): “Production UI = embed only” | `S` / ~40 / bajo | |

### Dependencias

- 4.2 independiente de migración HTMX (veredicto “no migrar” del plan HTMX).

---

## 5. Acoplamiento eino / Bifrost

### Objetivo

Desarrollador que extiende agentes entiende **dónde tocar** sin leer medio monorepo.

### Ajustes

| ID | Acción | Complejidad / ~LOC / riesgo / superficie / verificación |
|----|--------|--------------------------------------------------------|
| 5.1 | **`docs/EXTENDING_AGENTS.md`**: flujo request → handler → agentrun → eino graph → Bifrost; lista paquetes; boundary test | `M` / ~350 docs / bajo / `docs/` | |
| 5.2 | En **`docs/CONTRIBUTING.md`**: enlace + “primer PR sugerido” (p.ej. tool custom, prompt tweak vía API) | `S` / ~30 / bajo | |
| 5.3 | Diagrama en **`docs/FLOWS.md`** o PRODUCT_MAP: punto de extensión (Retriever interface, ChatModel) | `S` / ~80 / bajo | |
| 5.4 | **No** abstraer otra capa sobre eino (YAGNI); documentar adapters existentes en `internal/retrieval`, `internal/llmgateway` | — | |

### Dependencias

- Copiar convenciones de `AGENTS.md` §7 boundaries.

---

## 6. Seguridad y gobernanza OSS

### Objetivo

Mensaje claro: **dev seed aceptable**; **prod exige** rotación, `APP_ENV=production`, RBAC roadmap honesto.

### Ajustes

| ID | Acción | Complejidad / ~LOC / riesgo / superficie / verificación |
|----|--------|--------------------------------------------------------|
| 6.1 | **`docs/SECURITY_POSTURE.md`** (corto): tabla entorno × controles × gaps conocidos (RBAC pausado, egress parcial) | `M` / ~200 / bajo / `docs/` | alineado con `PLAN_SECURITY_REMEDIATION.md` |
| 6.2 | Compose wizard / first login: **banner obligatorio** “Change root password” (si no existe) + enlace checklist | `M` / ~150 FE / bajo / login UI | E2E login |
| 6.3 | **`ONBOARDING.md`**: subsección “Production checklist” (10 ítems) enlazando `DEPLOY.md`, `SECURITY.md` | `S` / ~80 / bajo | |
| 6.4 | Reducir repetición de `root/root` en ejemplos: usar placeholder `ADMIN_EMAIL` en docs nuevos | `S` / docs / bajo | |

### Dependencias

- 6.2 puede solaparse con wizard F4 bare-metal.

---

## 7. Fricción contribuir y testear

### Objetivo

Contribuidor ejecuta **tests relevantes** con el mínimo de infra documentado en una página.

### Ajustes

| ID | Acción | Complejidad / ~LOC / riesgo / superficie / verificación |
|----|--------|--------------------------------------------------------|
| 7.1 | **`make dev-lite`**: bare-compose-up + port hints + `DATABASE_URL` export en mensaje final | `M` / ~80 Makefile / bajo / `Makefile` | nuevo dev corre `make test` subset |
| 7.2 | **`docs/TESTING.md`**: matriz target Make × prereqs (PG, API, OPENROUTER, Playwright) | `M` / ~250 / bajo / `docs/` | |
| 7.3 | **`CONTRIBUTING.md`**: “PR mínimo viable” = `make lint` + `go test ./internal/handlers/...` sin E2E | `S` / ~40 / bajo | |
| 7.4 | CI badge o doc: qué corre en GitHub vs local (si aplica) | `S` / docs / bajo | |

### Dependencias

- Cloud/bare-compose ya documentado en `AGENTS.md` Cursor Cloud section — referenciar en TESTING.

---

## 8. Deuda documental y legado

### Objetivo

Menos ruido en búsqueda; docs stale **marcados**, no borrados sin revisión.

### Ajustes

| ID | Acción | Complejidad / ~LOC / riesgo / superficie / verificación |
|----|--------|--------------------------------------------------------|
| 8.1 | **`legacy/python-v1/README`**: banner “Archived — do not develop” + enlace historia; opcional `docs/archive/README.md` | `S` / ~30 / bajo | |
| 8.2 | **`STATUS.md`**: mover bloques “Avance reciente” antiguos (>90 días) a `docs/CHANGELOG_ARCHIVE.md` trimestral | `M` / ~500 move / bajo / docs | STATUS TL;DR ≤80 líneas |
| 8.3 | **`docs/README.md`** índice maestro (ONBOARDING, PRODUCT_MAP, TESTING, PLANS_INDEX) | `S` / ~100 / bajo | |
| 8.4 | Política: **`PLAN_*.md`** al cerrar MVP → una línea en `docs/TODO_DONE.md` + estado ✅ en índice | `S` / proceso / bajo | |

### Dependencias

- 8.2 requiere criterio de fecha acordado en equipo.

---

## 9. Veredicto (medir mejora)

### Objetivo

Saber si el plan funcionó sin anécdotas.

### Ajustes

| ID | Acción | Complejidad / ~LOC / riesgo / superficie / verificación |
|----|--------|--------------------------------------------------------|
| 9.1 | **`scripts/onboarding-smoke.sh`**: curl health, login, GET `/api/v1/version`, opcional list agents — usado en CI opcional | `M` / ~120 / bajo / `scripts/` | verde en compose minimal |
| 9.2 | Checklist **“First hour”** en ONBOARDING (copiable); pedir feedback en issues etiqueta `dx` | `S` / docs / bajo | |
| 9.3 | Tras P0 (1+2+3 docs): **repetir** revisión externa (misma persona o par) y anotar delta | proceso | |

---

## Secuencia recomendada (olas)

```text
Ola P0 (narrativa + entrada)
  1.1 → 1.2 → 1.4 → 2.1 → 2.2 → 3.2 → 3.4 → 1.3

Ola P1 (contribuidor + seguridad honesta)
  7.1 → 7.2 → 4.2 → 5.1 → 6.1 → 6.3

Ola P2 (higiene + medición)
  8.2 → 8.3 → 2.4 → 9.1 → 1.5

Paralelo producto (ya en roadmap)
  3.3 wizard · 6.2 first-login · 2.3 Console essentials (si hay capacidad UI)
```

---

## Trazabilidad crítica → acción

| Crítica original | IDs de ajuste |
|------------------|---------------|
| Entrada fragmentada | 1.1–1.5, 3.4 |
| Superficie abrumadora | 2.1–2.4 |
| Ops pesado | 3.1–3.3, 3.2 |
| Embed sorpresa | 4.1–4.4 |
| eino/Bifrost opaco | 5.1–5.3 |
| Seguridad / prod | 6.1–6.4 |
| Tests difíciles | 7.1–7.4 |
| Docs stale / legacy | 8.1–8.4 |
| Sin métrica de mejora | 9.1–9.3 |

---

## Referencias

- [`PLAN_ADOPTION_ONE_COMMAND.md`](PLAN_ADOPTION_ONE_COMMAND.md) — Compose + wizard
- [`PLAN_ADMIN_GO_HTMX.md`](PLAN_ADMIN_GO_HTMX.md) — Fase A DX embed (no migrar Console)
- [`PLAN_BARE_METAL_DEPLOY.md`](PLAN_BARE_METAL_DEPLOY.md) — binarios sin k8s
- [`GTM_POSITIONING.md`](GTM_POSITIONING.md) — mensaje adoption ≠ fluency
- [`AGENTS.md`](../AGENTS.md) — fuente operativa para agentes/IDE

---

| Campo | Valor |
|-------|--------|
| Origen | Crítica “desarrollador primera vez” (2026-10-30) |
| Estado | **Propuesto** — pendiente ejecución por olas |
| Dueño sugerido | Docs + DX (Makefile/compose) + opcional UI Essentials |
