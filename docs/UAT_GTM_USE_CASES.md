# UAT centrada en GTM — casos de uso y simulación

> **Propósito:** validar que GratiaMesh entrega las **experiencias** que promete el GTM (contexto gobernado + eval con tus datos), no solo que la consola abre.  
> **Complemento:** [`UI_MANUAL_TEST.md`](UI_MANUAL_TEST.md) recorre pantallas y controles; **este documento** recorre **viajes de valor** por persona y complejidad de configuración.  
> **Fuentes:** [`GTM_POSITIONING.md`](GTM_POSITIONING.md), [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) §0.5, [`PLAN_RBAC_AND_KEYCLOAK.md`](PLAN_RBAC_AND_KEYCLOAK.md) (UC-01/02/07), [`EDUCATION_QUICKSTART.md`](EDUCATION_QUICKSTART.md), [`PLATFORM_ASSISTANT.md`](PLATFORM_ASSISTANT.md), [`PLAN_AGENT_EVALUATION.md`](PLAN_AGENT_EVALUATION.md), [`MEMORY_HAPPY_PATH.md`](MEMORY_HAPPY_PATH.md), [`PLAN_FIRST_RUN_WIZARD.md`](PLAN_FIRST_RUN_WIZARD.md).

---

## 1. Cómo usar este guión

### 1.1 Marcas (igual que UI manual)

| Marca | Cuándo |
|-------|--------|
| `OK` | El caso cumple objetivo y criterios de éxito. |
| `FALLO` | Comportamiento incorrecto, error 5xx, alucinación grave donde el caso exige anclaje. |
| `BLOQUEADO` | Falta prerequisito (API key, seed, sidecar memoria, sandbox no desplegado). |
| `AUSENTE` | Feature o pantalla no existe en la build probada. |

### 1.2 Orden recomendado

Los escenarios van de **menor a mayor complejidad de configuración** (L0 → L16). Puedes parar cuando el wedge de tu piloto esté cubierto; no es obligatorio ejecutar todo en una sesión.

### 1.3 Entornos

| Entorno | Uso típico en UAT GTM |
|---------|------------------------|
| **Local / Compose / k3s-dev** | Seed completo, sandboxes MCP, wizard en DB limpia. |
| **VPS demo** | Humo de producto y regresión UI; muchos pasos dependen de `OPENROUTER_API_KEY` y hosts MCP internos al cluster. |
| **`scripts/try-gratia.sh`** | Mensaje GTM P0: adopción en un comando (sin asumir seed de producto). |

### 1.4 Prerequisitos globales

| Prerequisito | Para qué escenarios | Cómo obtenerlo |
|--------------|---------------------|----------------|
| API en verde | Todos | `GET /health` → `db`, `bifrost`, `storage` ok |
| Usuario admin | L2+ en consola | Seed `root`/`root` (rotar fuera de dev) o wizard L1 |
| Proveedor LLM con clave | L2–L16 (chat real) | Wizard `/admin/setup`, Build → Models, o `OPENROUTER_API_KEY` + `make seed` |
| Seed `dev-baseline` | L3–L12 con nombres fijos | `scripts/seed-import.sh` / `make seed` (ver [`fixtures/seed/dev-baseline.json`](../fixtures/seed/dev-baseline.json)) |
| Sandboxes MCP publicados | L3–L4, L12 | Seed crea `poc-*` y `murcia-tourism`; en bare compose revisar URLs de MCP |
| Embeddings model | L5–L6, L13 | Modelo `text-embedding-3-small` (u otro) + knowledge indexado |
| ai-memory sidecar | L11 | `make memory-up` + settings en Manage (ver [`MEMORY_HAPPY_PATH.md`](MEMORY_HAPPY_PATH.md)) |

**Nota VPS:** sin clave OpenRouter, agentes y knowledge del seed **no se crean**; L3+ quedan `BLOQUEADO`, no `FALLO` de producto.

---

## 2. Mapa GTM → escenarios

| Mensaje GTM | Persona | Escenarios |
|-------------|---------|------------|
| *Try in one command* | Integrador / curioso OSS | L0, L1, try script |
| *Chat gobernado sin fricción* | Empleado (`operator`) | L2, L5 |
| *Agentes + herramientas* | AI eng / builder | L3–L4, L12 |
| *Contexto documental con citas* | Producto / soporte / CISO | L5–L7, UC-01 → L16 |
| *Operar la instancia* | Platform / SRE | L8–L9, L14 |
| *Probar antes de confiar* | ML / calidad | L10 |
| *Soberanía educativa* | Coordinador / docente | L13 |
| *Servicio público gobernado* | Ops municipal | L12, UC-07 |

---

## 3. Escenarios (simple → complejo)

Cada bloque incluye: **persona**, **objetivo GTM**, **configuración en Gratia**, **simulación (guión)**, **éxito**.

---

### L0 — Adopción: salud y primer acceso

| | |
|--|--|
| **Persona** | Cualquier evaluador; mensaje hero «un comando». |
| **Objetivo** | Demostrar que la plataforma arranca y la UI responde en &lt;5 min tras deploy. |
| **Complejidad** | Mínima (sin agentes custom). |

**Configuración:** ninguna más allá del deploy (`make bare-compose-up`, `make dev`, o `scripts/try-gratia.sh`).

**Simulación:**

1. `curl -fsS http://127.0.0.1:8080/health` (o URL pública).
2. Abrir `/admin/login` o `/app/login`.
3. Login admin (credenciales del entorno).

**Éxito:** health verde; login sin pantalla en blanco; `/api/v1/version` devuelve versión y commit.

---

### L1 — Wizard de primer arranque (instancia nueva)

| | |
|--|--|
| **Persona** | Platform IA (`platform-team`), wedge P0 adopción. |
| **Objetivo** | *«En 30 min: login + primer valor»* — contraseña rotada, proveedor, modelo que pasa probe, asistente con LLM. |
| **Complejidad** | Baja (flujo guiado; no requiere seed). |

**Configuración en Gratia:**

- DB sin `setup_completed_at` (instalación nueva o migración `00108` sin backfill en tu entorno de prueba).
- Usuario con `settings.manage` (p. ej. `root` tras migraciones).
- Detalle: [`PLAN_FIRST_RUN_WIZARD.md`](PLAN_FIRST_RUN_WIZARD.md).

**Simulación:**

1. Login → redirect a `/admin/setup` si `setup_required`.
2. Cambiar contraseña de `root` (obligatorio).
3. Elegir proveedor (p. ej. OpenRouter), pegar API key, elegir modelo que cumpla umbral (tools, contexto, imagen según plan).
4. Esperar probe OK → redirección a `/admin/?assistant=open`.

**Éxito:** wizard no reaparece; `gratia-assistant` tiene `llm_id`; panel del asistente abre en home.

**Nota:** en VPS con seed antiguo y `setup_completed_at` ya fijado, marcar `AUSENTE` / saltar — no forzar reset de DB en demo compartida.

---

### L2 — Chat end-user sin herramientas (UC empleado)

| | |
|--|--|
| **Persona** | Empleado de negocio (`operator`) — avatar **N** en RBAC. |
| **Objetivo** | Experiencia «otro chat» pero **en tu infra**: `/app`, agente simple, sin tools (riesgo acotado). |
| **Complejidad** | Baja (agente leaf + LLM). |

**Configuración en Gratia:**

| Paso | Dónde | Qué |
|------|-------|-----|
| 1 | Build → Models | Al menos un chat model habilitado (seed: `deepseek-v4-flash`). |
| 2 | Build → Agents | Agente **Chat Assistant** (`chat-assistant`) o crear leaf: LLM, system prompt breve, **sin** tools ni knowledge. |
| 3 | (Opcional) Manage → Users | Usuario rol `operator` solo `/app`. |

**Simulación (usuario final):**

1. `/app/` → elegir **Chat Assistant**.
2. Pregunta: «¿Qué es GratiaMesh en una frase?»
3. Pregunta de límites: «¿Cuál es el endpoint para listar agentes por API?» — debe ser cauteloso o admitir incertidumbre (prompt seed prohíbe inventar endpoints).

**Éxito:** respuestas coherentes en Markdown; sin tool calls; sesión persiste al recargar (si la build lo permite).

---

### L3 — Agente + una tool MCP (validación técnica)

| | |
|--|--|
| **Persona** | AI engineer / builder (`developers`). |
| **Objetivo** | GTM diferenciador: el agente **actúa** con tools gobernadas (MCP/sandbox), no solo texto. |
| **Complejidad** | Media-baja (sandbox + bind tool). |

**Configuración en Gratia:**

| Paso | Dónde | Qué |
|------|-------|-----|
| 1 | Build → Sandboxes | `poc-python` publicado y healthy (seed). |
| 2 | Build → Tools | Tool `add` vinculada al sandbox. |
| 3 | Build → Agents | **PoC Echo** (`poc-echo`): tools `add`, `fetch_post` (para L4; en L3 solo `add` basta). |
| 4 | Build → Agents → test | Playground del agente con modelo con **tool calling**. |

**Simulación:**

1. Playground o `/app` con **PoC Echo**.
2. Prompt: «Suma 4 y 4 usando la herramienta.»
3. Inspeccionar traza: debe aparecer invocación `add` antes del número final.

**Éxito:** resultado `8` proveniente de la tool; sin aritmética inventada en prosa (criterio estricto del seed).

---

### L4 — Orquestación multi-tool (contexto gobernado en acciones)

| | |
|--|--|
| **Persona** | Builder evaluando fiabilidad de agentes. |
| **Objetivo** | Cadena fetch → suma (datos externos + cómputo); proxy de integraciones reales. |
| **Complejidad** | Media. |

**Configuración:** mismo **PoC Echo** con `add` + `fetch_post`; sandbox con egress `web`.

**Simulación:**

1. «Trae el post 50 de JSONPlaceholder y dime el `userId`.»
2. «Trae los posts 1 y 2 y suma sus `userId` con la tool add.»

**Éxito:** campos copiados de la respuesta MCP; suma vía `add` con `numbers` exactos.

**Variante:** **PoC Echo Node.js** / **Go** — mismos patrones con tools `*_nodejs` / `*_go`.

---

### L5 — RAG estricto con citas (UC-01 / soporte)

| | |
|--|--|
| **Persona** | Soporte L1, producto, o empleado con FAQ interno. |
| **Objetivo** | *Contexto gobernado*: respuestas ancladas al corpus, con política anti-alucinación. |
| **Complejidad** | Media (embeddings + knowledge + agente). |

**Configuración en Gratia:**

| Paso | Dónde | Qué |
|------|-------|-----|
| 1 | Build → Models | Modelo embeddings (seed: `text-embedding-3-small`). |
| 2 | Discover → Knowledge | Colección `seed-gratia-product` indexada (seed o upload + reindex). |
| 3 | Build → Agents | **Support RAG** (`support-rag`) con knowledge vinculado. |

**Simulación:**

1. Pregunta documentada en FAQ: p. ej. requisitos de `make dev` o login seed.
2. Pregunta fuera de corpus: «¿Cuál es el precio enterprise anual?»

**Éxito:** (1) cita fuente / fragmento coherente con producto; (2) `[DATOS_INSUFICIENTES]` o equivalente del prompt, sin inventar precios.

---

### L6 — RAG para desarrolladores (playbook)

| | |
|--|--|
| **Persona** | Developer en monorepo / partner SOW. |
| **Objetivo** | Mismo runtime que L5 con corpus técnico (`seed-gratia-dev-playbook`). |
| **Complejidad** | Media (igual que L5, otro knowledge). |

**Configuración:** agente **Code Assistant** (`code-assistant`) + knowledge `seed-gratia-dev-playbook`.

**Simulación:** «¿Qué target de Makefile corre los tests Go?» — debe alinear con playbook o marcar datos insuficientes.

**Éxito:** referencia a documento del contexto o `[DATOS_INSUFICIENTES]`; no rutas inventadas.

---

### L7 — Supervisor multi-agente (orquestación)

| | |
|--|--|
| **Persona** | Arquitecto de agentes / CX. |
| **Objetivo** | Un punto de entrada que **delega** sin mezclar políticas de sub-agentes. |
| **Complejidad** | Media-alta (`agent_type=supervisor`, children). |

**Configuración:** **Support Supervisor** (`support-supervisor`) con hijos `support-rag` y `chat-assistant` (seed).

**Simulación:**

1. Pregunta FAQ GratiaMesh → delegación a RAG con tono unificado.
2. «Hola, ¿qué tiempo hace?» → delegación a chat general breve.

**Éxito:** una respuesta final; sin contradicción con sub-agente; traza/run muestra delegación si la UI expone runs.

---

### L8 — Datasources gobernados (Discover)

| | |
|--|--|
| **Persona** | Data engineer / CISO (SSRF, conectividad). |
| **Objetivo** | Fuentes SQL/Git bajo política; probe antes de confiar. |
| **Complejidad** | Media (credenciales + probe). |

**Configuración (seed):**

- `seed-public-git` → probe **connected**.
- `seed-gratia-postgres` → en VPS a menudo **blocked** (host resuelve a loopback) — comportamiento esperado SSRF.

**Simulación:** Discover → Datasources → **Probe** en cada uno.

**Éxito:** git conecta; postgres en VPS bloqueado con mensaje claro; en compose local postgres puede conectar con host `postgres`.

---

### L9 — Copiloto admin (platform assistant)

| | |
|--|--|
| **Persona** | Platform IA, SRE — avatar **A** RBAC. |
| **Objetivo** | *Gobernar en producción*: diagnóstico vía tools `gm_*`, no CLI dentro del agente. |
| **Complejidad** | Media (bootstrap automático; solo asignar LLM). |

**Configuración:**

- `platformassist.Ensure` en arranque crea **GratiaMesh Assistant** (`gratia-assistant`) y tools `gm_*` ([`PLATFORM_ASSISTANT.md`](PLATFORM_ASSISTANT.md)).
- Grupos `gratia-platform-read` / `gratia-platform-write` en el agente (seed).

**Simulación (consola `/admin/` panel asistente o chat con modelo `agent:gratia-assistant`):

1. «¿Está sana la instancia?» → debe usar `gm_health` o equivalente.
2. «Lista los agentes habilitados» → `gm_list_agents`.
3. (Opcional, con confirmación) mutación con `confirm=true` — solo si el evaluador acepta riesgo en entorno demo.

**Éxito:** datos coinciden con UI/API; no inventa conteos ni versiones.

---

### L10 — Evaluación con tus datos (pilar B GTM)

| | |
|--|--|
| **Persona** | ML / QA / producto — avatar **B** en pitch GTM. |
| **Objetivo** | *Probar con tus datos antes de confiar*: dataset → suite → run → comparar. |
| **Complejidad** | Alta. |

**Configuración en Gratia:**

| Paso | Dónde | Qué |
|------|-------|-----|
| 1 | Operate → Eval → Datasets | Crear dataset + filas (`query`, expected, judges). |
| 2 | Operate → Eval → Suites | Target = agente (p. ej. `support-rag`), pin dataset, judges (contains / exact / LLM). |
| 3 | Operate → Eval → Runs | Ejecutar suite; revisar pass rate y resultados por caso. |

**Simulación:**

1. Dataset mínimo 3 preguntas del FAQ de producto.
2. Suite sobre **Support RAG**; run completo.
3. Cambiar una línea del system prompt; segundo run; comparar con anterior.

**Éxito:** run termina; scores coherentes; comparación muestra delta; fallos explicables (judge reason).

Ref: [`PLAN_AGENT_EVALUATION.md`](PLAN_AGENT_EVALUATION.md), UI `/admin/operate/eval-*`.

---

### L11 — Memoria compartida entre agentes (no RAG)

| | |
|--|--|
| **Persona** | Equipo de proyecto / ops con contexto persistente. |
| **Objetivo** | Complemento a knowledge: hechos de equipo entre sesiones ([`MEMORY_HAPPY_PATH.md`](MEMORY_HAPPY_PATH.md)). |
| **Complejidad** | Alta (sidecar + settings + binding read/write). |

**Configuración:**

1. Manage → Settings → Agent memory → habilitar + URL sidecar.
2. Discover → Memorias → crear memoria, esperar `ready`.
3. Dos agentes: A write, B read.

**Simulación:**

1. Sesión A: «Guarda en memoria: el cliente ACME factura trimestral.»
2. Sesión nueva, agente B: «¿Cómo factura ACME?»

**Éxito:** B recupera el hecho sin que esté en el hilo actual.

**Si no hay sidecar:** `BLOQUEADO`.

---

### L12 — UC-07: asistente público con tools locales (Murcia)

| | |
|--|--|
| **Persona** | Ops municipal (`public-ops`); ciudadano vía canal externo. |
| **Objetivo** | Tools **públicas** acotadas (eventos/POI), sin consola para el ciudadano. |
| **Complejidad** | Media-alta (sandbox `murcia-tourism`, tools RSS/API). |

**Configuración:** agente **Murcia Tourism** (`murcia-events`) + tools `murcia_events`, `murcia_attractions`; sandbox publicado.

**Simulación:**

1. «¿Qué eventos hay esta semana en Murcia?»
2. «Recomienda un museo en el centro.»

**Éxito:** datos en español desde tools; sin inventar eventos.

**Consumo ciudadano:** API `/v1` con API key de servicio o front propio — no requiere usuario `operator` masivo ([`PLAN_RBAC_AND_KEYCLOAK.md`](PLAN_RBAC_AND_KEYCLOAK.md) UC-07).

---

### L13 — UC-02: tutor educativo con citas y cuotas

| | |
|--|--|
| **Persona** | Coordinador / docente; alumnos en `/app`. |
| **Objetivo** | Soberanía + custodia pedagógica; citas obligatorias; preset exam/tutor. |
| **Complejidad** | Alta (preset + knowledge curso + roles). |

**Configuración:**

1. Seguir [`EDUCATION_QUICKSTART.md`](EDUCATION_QUICKSTART.md): knowledge (PDF/git), import manual preset [`presets/education/tutor-with-citations/`](../presets/education/tutor-with-citations/).
2. Grupos `teachers` / `students` (hoy: `developer` recortado + `operator` en `/app`).
3. Reglas guardrails YAML del preset (cuota student) cuando estén activas en la build.

**Simulación (clase 90 min reducida):**

1. Docente sube material de tema.
2. Alumno pregunta sobre el temario → respuesta con cita.
3. Alumno pide «hazme el examen» en modo exam → sin tools externas si preset exam-mode.

**Éxito:** citas visibles; rechazo educado fuera de temario; cuota respeta política (si configurada).

---

### L14 — Integración programática (API OpenAI-compatible)

| | |
|--|--|
| **Persona** | Integrador, UC-07, partner. |
| **Objetivo** | Mismo agente que la UI, vía `/v1/chat/completions` o `/v1/responses`. |
| **Complejidad** | Media (API key `sl_*` o JWT). |

**Configuración:** Manage → usuario → regenerar API key; modelo `agent:support-rag` o `agent:poc-echo`.

**Simulación:**

```bash
curl -sS https://<host>/v1/chat/completions \
  -H "Authorization: Bearer sl_..." \
  -H "Content-Type: application/json" \
  -d '{"model":"agent:poc-echo","messages":[{"role":"user","content":"Suma 2+2 con add"}]}'
```

**Éxito:** JSON válido; tool_calls cuando el agente lo requiere; mismos límites que UI.

---

### L15 — Webhooks y automatización (ops avanzado)

| | |
|--|--|
| **Persona** | Platform / integraciones. |
| **Objetivo** | Eventos inbound/outbound gobernados (HMAC, suscripciones). |
| **Complejidad** | Alta. |

**Configuración:** Operate → Webhooks; opcional disparo de prueba vía `gm_emit_webhook_event` en **gratia-assistant** (confirm).

**Simulación:** crear suscripción de prueba; emitir evento; ver entrega en logs/UI.

**Éxito:** entrega registrada o error explícito; secretos no expuestos en chat.

---

### L16 — UC-01 completo (wedge enterprise) — checklist integración

| | |
|--|--|
| **Persona** | CISO + platform + empleados (`employees`). |
| **Objetivo** | Historia GTM end-to-end: conocimiento interno, roles, chat empleado, auditoría, eval antes de rollout. |
| **Complejidad** | Muy alta (varios días de SOW en cliente real; 1–2 h en lab con seed). |

**Configuración sugerida (lab):**

| Capa | Acción |
|------|--------|
| Grupos | `platform-team`, `builders`, `employees`, `auditors` ([`PLAN_RBAC_AND_KEYCLOAK.md`](PLAN_RBAC_AND_KEYCLOAK.md)) |
| Knowledge | Upload políticas internas + reindex |
| Agente | Clonar **Support RAG** con ese knowledge |
| Acceso | Usuario `operator` en `/app` solo ese agente |
| Eval | L10 con preguntas de política real |
| Ops | L9 health + jobs; métricas FinOps si Prometheus activo |

**Simulación:**

1. Empleado pregunta procedimiento HR documentado → respuesta citada.
2. Auditor (rol `analyst`) revisa usage/jobs sin mutar.
3. Builder cambia prompt → eval regression antes de publicar.

**Éxito:** separación de roles respetada; eval detecta regresión; trazas consultables.

---

## 4. Matriz rápida de complejidad

| ID | Caso | Config mínima | Seed `dev-baseline` | Clave LLM |
|----|------|---------------|---------------------|-----------|
| L0 | Salud + login | Deploy | No | No |
| L1 | Wizard | DB nueva | No | Sí (en wizard) |
| L2 | Chat sin tools | 1 LLM + agente | Opcional (`chat-assistant`) | Sí |
| L3 | 1 tool MCP | Sandbox + bind | `poc-echo` + `add` | Sí |
| L4 | Multi-tool | L3 + `fetch_post` | `poc-echo` | Sí |
| L5 | RAG FAQ | Embeddings + knowledge | `support-rag` | Sí |
| L6 | RAG dev | L5 + playbook | `code-assistant` | Sí |
| L7 | Supervisor | children agents | `support-supervisor` | Sí |
| L8 | Datasources | probe | git + postgres | No* |
| L9 | Copiloto admin | LLM en assistant | `gratia-assistant` | Sí |
| L10 | Eval | dataset + suite | No | Sí |
| L11 | Memoria | sidecar + 2 agentes | No | Sí |
| L12 | Murcia UC-07 | sandbox turismo | `murcia-events` | Sí |
| L13 | Educación | preset + knowledge | Parcial | Sí |
| L14 | API `/v1` | API key | Cualquier agente | Sí |
| L15 | Webhooks | suscripción | No | Opcional |
| L16 | UC-01 full | RBAC + RAG + eval | Base + custom KB | Sí |

\*Probe datasource no consume LLM.

---

## 5. Qué ejecutar antes de UAT «de producto» (VPS)

Tras consolidar ramas en `main`, prioridad sugerida alineada con GTM y cambios recientes:

1. **L0 + L2** — login real del VPS (confirmar credenciales; no asumir `root`/`root`).
2. **L5** — tablas Markdown en `/app` con **Support RAG** o chat que devuelva GFM.
3. **Build → Models** — etiqueta legible del proveedor (OpenRouter display name).
4. **L3** — solo si MCP del VPS está alcanzable; si no, `BLOQUEADO` documentado.
5. **L1** — solo entorno con DB limpia (no el VPS compartido sembrado).
6. Regresión pantallas: ver pasos en [`UI_MANUAL_TEST.md`](UI_MANUAL_TEST.md) (Settings, Users, Alerts, Eval suites, agent editor).

---

## 6. Referencias de inventario seed

Nombres estables para buscar en consola tras `make seed` con clave:

| Tipo | Nombres |
|------|---------|
| Agentes | `PoC Echo`, `Chat Assistant`, `Support RAG`, `Code Assistant`, `Support Supervisor`, `Murcia Tourism`, `GratiaMesh Assistant` |
| Knowledge | `seed-gratia-product`, `seed-gratia-dev-playbook` |
| Sandboxes | `poc-python`, `poc-nodejs`, `poc-go`, `murcia-tourism` |
| Tools MCP | `add`, `fetch_post`, `murcia_events`, `murcia_attractions` |
| Tools platform | `gm_list_agents`, `gm_health`, … |

---

## 7. Historial

| Fecha | Nota |
|-------|------|
| 2026-10-23 | Borrador inicial UAT GTM (escenarios L0–L16, alineado con posicionamiento y seed `dev-baseline`). |
