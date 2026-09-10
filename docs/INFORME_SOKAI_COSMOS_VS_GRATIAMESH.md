# Informe: Sokai + COSMOS → inspiración para GratiaMesh

> **Fecha:** 2026-08-27 · **Rev.:** 2026-08-28 (TODO media + planes UX + avatar E)  
> **Tipo:** investigación de inspiración de producto / soluciones  
> **Fuentes (solo lectura):** `/home/fortiz/Projects/SofIA/sofia/sokai`, `/home/fortiz/Projects/SofIA/sofia/cosmos-core`  
> **Avatares GTM:** [`docs/private/docs/informe-go-to-market-gratiamesh-paridad-sofia.md`](private/docs/informe-go-to-market-gratiamesh-paridad-sofia.md) · [`PRODUCT_STRATEGY.md`](private/docs/PRODUCT_STRATEGY.md) · [`PLAN_USE_CASES.md`](private/docs/PLAN_USE_CASES.md)  
> **Relacionado:** [`arquitectura-hermes-v3.md`](arquitectura-hermes-v3.md) · [`SANDBOX_PLAN.md`](SANDBOX_PLAN.md) · [`PLAN_RESPONSES_API.md`](PLAN_RESPONSES_API.md) · [`PLAN_AGENT_EVALUATION.md`](PLAN_AGENT_EVALUATION.md) · [`GUARDRAILS_RULES.md`](GUARDRAILS_RULES.md)

---

## 0. Alcance de este informe

**Qué es:** extraer *funcionalidades*, *patrones de diseño* y *soluciones a problemas* de Sokai y COSMOS para **implementarlos dentro de GratiaMesh** (monolito Go, Postgres, Bifrost, sandboxes, agentes Eino).

**Qué no es:** propuesta de desplegar Sokai o COSMOS junto a GratiaMesh, ni de convertir GM en un orquestador de esos productos. Los repos hermanos son **referencias**, no dependencias runtime.

---

## 1. Resumen ejecutivo

| Producto | Qué hace (wedge) | Valor como inspiración para GM |
|----------|------------------|--------------------------------|
| **Sokai** | Automatización visual (Autokai) + **browser tools DOM** (~47) | Vocabulario de tools de página, gates mutating/dangerous, “mismo tool con o sin LLM”, flow-node-as-tool |
| **COSMOS** | Pod por empleado + **Hermes** long-lived + Agent Vault + skills/software declarativos | Hermes como worker **efímero** (ya en diseño GM), egress de credenciales, apply idempotente de skills, specs/conformance |
| **GratiaMesh** | Plataforma de **contexto gobernado** + agentes (OSS) | Destino de la incorporación |

**Veredicto**

1. Incorporar en GM lo que refuerza **contexto gobernado, L1→L2, UC activos** (UC-01, UC-02, UC-07) y los avatares ya definidos.
2. **No** incorporar el modelo COSMOS “digital twin por empleado” como default: choca con el ICP y con densidad/FinOps del monolito.
3. Browser automation a lo Sokai: sí como **tool group gobernado** (sandbox + allowlist + audit), no como producto RPA/extensión ni como autonomía L4 (UC-05 diferido).
4. Respecto a Foundry: Responses/eval ya en planes GM; CUA/computer-use out-of-scope — Sokai sugiere alternativa más barata (snapshot estructurado + IDs, no visión continua).

```mermaid
flowchart LR
  Sokai[Sokai patrones]
  Cosmos[COSMOS patrones]
  Gratia[GratiaMesh producto]
  Sokai -->|inspirar browser tools FlowTools gates| Gratia
  Cosmos -->|inspirar Hermes worker Vault skills specs| Gratia
```

---

## 2. Sokai — qué estudiar

### 2.1 Propósito (contexto)

Aplicación de automatización de tareas; unidad = **Autokai** (grafo). Modos: extensión, standalone (`sokai.js`), server Node. Stack: TypeScript, React Flow, Express, Vercel AI SDK; persistencia files/browser (**sin Postgres de producto**).

Útil para entender el problema que resuelven; **no** para copiar el stack ni el editor visual como producto GM (anti-patrón “factory low-code” en [`PRODUCT_STRATEGY.md`](private/docs/PRODUCT_STRATEGY.md)).

### 2.2 Patrones a incorporar en Gratia

| Patrón Sokai | Problema que resuelve | Traducción a GM |
|--------------|----------------------|-----------------|
| ~47 **browser tools** (`readPageSnapshot` → `el_N` → click/type/…) | Agente necesita operar UI HTML sin CUA vision-heavy | Tool group `browser` sobre sandbox Chromium/Playwright headless; schemas en Go; policy deny por defecto en tools peligrosos |
| **BrowserToolNode** = mismos tools sin LLM | Paso determinista + paso agentic con un solo vocabulario | Misma firma tool: callable por agente Eino **y** por workflow/job futuro |
| `MUTATING_TOOLS` / `DANGEROUS_TOOLS` + confirmación | Evitar `evaluateJS` / inject / download sin gate | Guardrails + HITL L2 ([`GUARDRAILS_RULES.md`](GUARDRAILS_RULES.md) `tool_denylist`) |
| **Flow Tools** (nodo → tool LLM) | Reutilizar pasos de proceso como tools | Cuando workflows lineales existan ([`SANDBOX_PLAN.md`](SANDBOX_PLAN.md) §5): cada paso = tool con contrato de resultado |
| Categorías de tools (`internal`, `apiRest`, `mcp`, …) | Catálogo mental para el agente | Ya cercano a `tool_type` / `tool_groups`; añadir categoría `browser` |

Playwright en Sokai = **E2E / gen de tests**, no el runtime de RPA. En GM, Chromium headless sería el **ejecutor** del tool group, no “Playwright como producto”.

### 2.3 Inventario browser tools (referencia)

47 tools en `TOOL_SCHEMAS` — ver Apéndice A. Categorías: lectura, interacción, forms, DOM/inyección, captura, monitor, a11y/media.

### 2.4 Qué no traer de Sokai

- Persistencia sin Postgres.
- Extensión Chrome / `sokai.js` embebido en Astro.
- Editor React Flow como superficie principal.
- MCP stub de Sokai (GM ya va por delante con sandboxes MCP).

---

## 3. COSMOS — qué estudiar

### 3.1 Propósito (contexto)

Plataforma K8s: **runtime por usuario**, Router OIDC, Operator (`CosmosRuntime`), dashboard Discover, Agent Vault (Infisical MITM), contrato `cosmosd` (`/cosmos/*`). Hermes = primer agente (upstream `nousresearch/hermes-agent` + WebUI), long-lived en pod multi-contenedor.

Útil como catálogo de *problemas resueltos* al operar agentes con secrets, skills org y aislamiento; **no** como plantilla de topología a clonar en GM.

### 3.2 Hermes — lecciones para el diseño GM

GratiaMesh ya fija Hermes como **brazo efímero** ([`arquitectura-hermes-v3.md`](arquitectura-hermes-v3.md)): cerebro = Go/Eino, LLM = Bifrost, Hermes = Job/binario de última milla.

| Lección COSMOS | Problema | Incorporación en GM |
|----------------|----------|---------------------|
| Capa fina sobre upstream (`FROM` + entrypoint) | No forkar Hermes | Imagen/Job adapter fino; pin de versión |
| Skills org + `apply` idempotente | Skills empresa sin pisar estado local | Mount/apply de skills en Job; no overwrite ciego |
| Agent Vault / proxy MITM; secretos fuera del FS del agente | Credenciales filtradas en home/logs | Egress proxy o inyección efímera en sandbox/Hermes worker; LLM en bypass |
| Sandbox Hermes **limpia env** → hace falta `env_passthrough` | Tools fallan sin CA/proxy | Documentar y testear allowlist de env en runner |
| Tools también corren en contenedor WebUI | “Arreglé el agent, la UI sigue sin vault” | En GM: un solo proceso/Job ejecutor; no duplicar runtimes de tools |
| Playwright browsers en imagen Hermes | Solo packaging upstream | No confundir con browser-tool product layer (eso viene de Sokai) |

**Tensión a mantener:** COSMOS = twin long-lived; GM = worker efímero. Incorporar *mecanismos*, no el ciclo de vida.

### 3.3 Otros patrones COSMOS → GM

| Patrón | Incorporación |
|--------|----------------|
| Admin “bulletin” skills/software versionado + reconcile | Catálogo org de skills/paquetes aplicado a sandboxes/agents sin mutar live a mano |
| `specs/` + conformance antes de código | Contratos versionados para browser runner / Hermes Job / egress |
| Identidad firmada router→dashboard | Solo si hace falta hop interno; GM ya tiene JWT/cookie — no duplicar Router |

### 3.4 Qué no traer de COSMOS

- Pod privado por empleado como default multi-tenant.
- Hermes WebUI como UI de producto (GM = Astro + `/app` + Responses).
- Router OIDC paralelo a Traefik+auth actuales.
- Dependencia runtime de Infisical como requisito core (el *patrón* vault sí; el vendor puede ser adapter).

---

## 4. Encaje con GratiaMesh (producto, no ensamblaje)

### 4.1 Dimensiones

| Dimensión | Hoy en GM | Inspiración útil |
|-----------|-----------|------------------|
| Agentes | Eino leaf/supervisor + platform assistant | Hermes Job efímero; browser tools como tools |
| LLM | Bifrost | — (no cambiar) |
| RAG | pgvector / knowledge | — (Sokai/COSMOS no aportan) |
| Ejecución aislada | Sandboxes MCP ([`SANDBOX_PLAN.md`](SANDBOX_PLAN.md)) | Extender a browser headless; vault egress |
| Gobernanza | usage, quotas, guardrails, tool_groups | Gates mutating/dangerous; skills bulletin |
| Paridad Foundry | Responses + eval plans | Browser tools ≈ alternativa a CUA |

### 4.2 Casos de uso ([`PLAN_USE_CASES.md`](private/docs/PLAN_USE_CASES.md))

| UC | ¿Gana con estas inspiraciones? | Notas |
|----|-------------------------------|--------|
| **UC-01** conocimiento interno | Hermes worker (SharePoint/SMB/S3 última milla); vault egress | Browser tools solo si el proceso exige rellenar portal legacy — no como wedge |
| **UC-02** tutor / educación | Poco | Evitar browser autonomy en aula |
| **UC público** (asistente sector público gobernado; Murcia = ref.) | Sandbox + audit; vault; HITL; bulletin catálogo aprobado | Ver avatar **E** §5 |
| UC-03 soporte | Browser tools posibles (portales ITSM) | Tras UC-01; gobernado |
| **UC-05** agente multi-tool autónomo | **Conflicto** — diferido a propósito | No usar Sokai/Hermes para reabrir UC-05 |

### 4.3 Funcionalidades clave (qué son y para qué sirven)

#### Credential vault / egress proxy

**Problema:** tools HTTP/MCP/Hermes necesitan API keys; guardarlas en env o en el home del sandbox filtra a logs, dumps y backups.

**Solución:** el runtime solo tiene un **token de agente**; el tráfico saliente HTTP(S) pasa por un **proxy** que inyecta la credencial desde una bóveda. Las llamadas al LLM (Bifrost) van por **NO_PROXY**.

**UX admin:** wizard “Depositar credencial” (se ve una sola vez) → asignar a sandbox/agente/Job → rotar/revocar sin redeploy de código.

**Plan:** [`PLAN_CREDENTIAL_EGRESS_VAULT.md`](PLAN_CREDENTIAL_EGRESS_VAULT.md) · **TODO:** [`docs/private/TODO.md`](private/TODO.md) § *Credential egress proxy*.

#### Gates mutating/dangerous + HITL

**Problema:** no todas las tools tienen el mismo riesgo (leer página ≠ click ≠ `evaluateJS`).

**Solución (Sokai):** tiers **read** / **mutating** / **dangerous**; antes de ejecutar mutating/dangerous el run **pausa** y un humano **aprueba o rechaza** (L2 / HITL).

**UX operador:** tarjeta en chat/admin con resumen legible (*“Click en #enviar en https://…”*), botones Aprobar/Rechazar, audit de la decisión.

**Plan:** [`PLAN_TOOL_HITL_GATES.md`](PLAN_TOOL_HITL_GATES.md) · **TODO:** [`docs/private/TODO.md`](private/TODO.md) § *Tool gates*.

#### Org skills / software bulletin + apply

**Problema:** repartir skills/paquetes aprobados por la org sin “llave maestra” remota ni pisar config local del operador.

**Solución (COSMOS):** admin **publica** estado deseado en un bulletin versionado; el runtime **reconcilia** con `apply` idempotente (org/ vs local/, sin restart obligatorio).

**UX admin:** catálogo org (skills, snapshots sandbox) → “Apply now” → toast con drift si el operador customizó local.

**Plan:** [`PLAN_ORG_SKILLS_BULLETIN.md`](PLAN_ORG_SKILLS_BULLETIN.md) · **TODO:** [`docs/private/TODO.md`](private/TODO.md) § *Org skills bulletin*.

#### Specs + conformance

**Problema:** runtime nuevo (browser, Hermes Job, vault) regresa en silencio si no hay contrato verificable.

**Solución (COSMOS):** `specs/` versionados + suite `make conformance` en CI (schemas, idempotency, policy).

**UX:** desarrollador/integrador — evidencia en release; sector público — anexo técnico para pliego/ENS.

**Plan:** [`PLAN_RUNTIME_CONFORMANCE.md`](PLAN_RUNTIME_CONFORMANCE.md) · **TODO:** [`docs/private/TODO.md`](private/TODO.md) § *Runtime specs*.

---

## 5. Encaje con avatares GTM

Avatares de referencia ([informe GTM §1](private/docs/informe-go-to-market-gratiamesh-paridad-sofia.md), [mensajes](private/docs/PRODUCT_STRATEGY.md)):

| Avatar | Rol |
|--------|-----|
| **Platform IA** (primario) | Throughline prototipo→prod; API `/v1`; L2 con evidencia |
| **CISO / GRC** (B) | Audit, ACL, freno Shadow AI, soberanía |
| **FinOps** (C) | Tokens/$, cuotas, kill-switch, no bucles invisibles |
| **Educación / ONG / PYME** (D) | Soberanía, cuotas pedagógicas, discernimiento |
| **Integrador** | Repetir piloto N clientes; ARS; packs SOW |
| **DevEx / ADP owner** | No sustituir IDP; plano knowledge+FinOps vía `/v1` |
| **Negocio / ops (UC-01)** | Outcome: citas, resolución, no “nº de chats” |
| **Sector público (E)** | Asistente ciudadano gobernado; transparencia; catálogo tools aprobado; audit; soberanía |

**Avatar E — Sector público** (formalizar en GTM; Murcia es **una instancia**, no el avatar):

- **Nombre operativo:** Responsable de innovación / datos / servicio digital (ayuntamiento, diputación, administración).
- **Dream outcome:** *“Exponer IA al ciudadano con tools acotadas, trazabilidad y rotación de credenciales sin tocar código publicado.”*
- **KPIs típicos:** auditoría de invocaciones; cuotas por agente público; catálogo aprobado; HITL en acciones sensibles.
- **Relación con planes:** vault egress + HITL + bulletin + conformance son **core** para este avatar; browser tools solo read-only y muy acotado.

### 5.1 Matriz oportunidad × avatar

Leyenda: **Suma** = refuerza el mensaje del avatar · **Neutro** · **Tensión** = hay que acotar el framing · **Conflicto** = choca con ICP/estrategia si se vende sin límites.

| Oportunidad (incorporar en GM) | Platform IA | CISO | FinOps | Educación D | Integrador | DevEx/ADP | Negocio UC-01 | **Sector público E** |
|--------------------------------|:-----------:|:----:|:------:|:-----------:|:----------:|:---------:|:-------------:|:--------------------:|
| Browser tool suite gobernada (Sokai) | Suma* | Suma (audit/allowlist) | Tensión (tokens+egress) | Tensión | Suma (pack SOW) | Neutro | Neutro / Suma si portal legacy | Tensión (solo read) |
| Gates mutating/dangerous + HITL | Suma (L2) | Suma | Suma | Suma | Suma | Neutro | Suma | **Suma fuerte** |
| Hermes worker efímero + skills (COSMOS→v3) | Suma | Suma (menos secretos en agente) | Neutro | Neutro | Suma | Neutro | Suma (ingesta última milla) | Suma (ingesta fuentes) |
| Credential vault / egress proxy | Suma | **Suma fuerte** | Neutro | Suma (custodia) | Suma | Neutro | Neutro | **Suma fuerte** |
| Skills/software bulletin + apply | Suma | Suma (inventario) | Neutro | Neutro | **Suma fuerte** | Neutro | Neutro | **Suma** (catálogo aprobado) |
| Flow/step-as-tool (workflows) | Suma | Neutro | Tensión si loops | Neutro | Suma | Neutro | Suma (proceso) | Neutro |
| Specs + conformance | Suma | Suma | Neutro | Neutro | Suma | Suma | Neutro | **Suma** (pliego/ENS) |
| Pod-per-user / digital twin (COSMOS tal cual) | **Conflicto** | Tensión | **Conflicto** (densidad $) | Conflicto w/ shared aula | Neutro | Conflicto w/ IDP story | Conflicto | Conflicto |

\*Platform IA: suma **solo** si se vende como “tool gobernado en el mesh”, no como “RPA autónomo / Copilot de escritorio”.

### 5.2 ¿Conflicto con avatares existentes?

| Riesgo | Avatar afectado | Mitigación en producto/mensaje |
|--------|-----------------|--------------------------------|
| Browser tools leídos como **autonomía L4 / UC-05** | Platform IA, FinOps, CISO | Default deny dangerous; allowlist hosts; HITL; KPI = evidencia L2, no “tareas sin humano” |
| Hermes long-lived tipo COSMOS | FinOps, Platform IA | Mantener Job efímero ([`arquitectura-hermes-v3.md`](arquitectura-hermes-v3.md)); no WebUI persistente por usuario |
| “Personal digital twin” | Todos los avatares core + DevEx | **No adoptar** como capacidad Core; fuera de ICP (cerca del wedge COSMOS, no del mesh) |
| Editor visual tipo Sokai | Platform IA (anti low-code factory) | No productoizar React Flow; workflows lineales admin-grade si acaso |
| Coste Chromium por sesión | FinOps | Scale-to-zero / pool sandbox; techos; no browser por defecto en agentes RAG |

Ninguna oportunidad P0–P2 **obliga** a cambiar el avatar primario ni el dream outcome (“capacidad de negocio repetible, gobernada y medible”).

### 5.3 Avatares: qué sumar y qué no

| Candidato | Decisión | Motivo |
|-----------|----------|--------|
| **Sector público (E)** | **Sí — formalizar** | Comprador/influenciador distinto (pliego, ENS, ciudadano); Murcia = caso de referencia, no el avatar |
| **Operador RPA / automatización web** | **No** como avatar Core | Capacidad bajo Platform IA + SOW Integrador |
| **Empleado con agente personal (twin)** | **No** | Wedge COSMOS; ICP negativo mesh |
| **Owner de secretos / IAM** | **No** | Subconjunto CISO; vault refuerza B |

**Conclusión avatares:** añadir **Avatar E (sector público)** al GTM; usar las seis capacidades para subir scorecard CISO / Integrador / E (vault, HITL, bulletin, conformance).

---

## 6. Backlog e implementación (prioridad media)

Las oportunidades están en [`docs/private/TODO.md`](private/docs/TODO.md) § **Sokai / COSMOS inspiration (medium priority)**, cada una con plan detallado y sección **Experiencia funcional (UX)**.

| # | Capacidad | Plan | Depende de |
|---|-----------|------|------------|
| 1 | Runtime specs + conformance | [`PLAN_RUNTIME_CONFORMANCE.md`](PLAN_RUNTIME_CONFORMANCE.md) | — (paralelo) |
| 2 | Gates mutating/dangerous + HITL | [`PLAN_TOOL_HITL_GATES.md`](PLAN_TOOL_HITL_GATES.md) | guardrails #1 |
| 3 | Org bulletin + apply | [`PLAN_ORG_SKILLS_BULLETIN.md`](PLAN_ORG_SKILLS_BULLETIN.md) | — |
| 4 | Credential egress proxy | [`PLAN_CREDENTIAL_EGRESS_VAULT.md`](PLAN_CREDENTIAL_EGRESS_VAULT.md) | sandbox #5 |
| 5 | Browser tool suite | [`PLAN_BROWSER_TOOLS.md`](PLAN_BROWSER_TOOLS.md) | #2, #4, sandbox |
| 6 | Hermes worker efímero | [`PLAN_HERMES_WORKER.md`](PLAN_HERMES_WORKER.md) | #3, #4, [`arquitectura-hermes-v3.md`](arquitectura-hermes-v3.md) |

**Prioridad:** media — intercalable tras #4/#5 estables; no sustituye roadmap #1–#14.

### Explicitamente fuera (no implementar en Core)

- Pod-per-user / Hermes WebUI persistente.
- Dependencia runtime de Sokai o COSMOS.
- Marketplace de 100 browser agents (UC-06).

---

## 7. Anti-inspiraciones

| No hacer | Por qué |
|----------|---------|
| Ensamblar Sokai/COSMOS con GM | Fuera de alcance; diluye el binario OSS y el mensaje de plataforma |
| Postgres-less / storage browser | Rompe datastore único |
| Hermes long-lived por usuario | Conflicto FinOps + avatar Platform IA |
| Playwright-as-SKU / CUA vision por defecto | Caro; Sokai demuestra snapshot+IDs |
| React Flow / extensión en Astro | Anti low-code factory; sin React cliente |
| Nuevo avatar “RPA” o “digital twin” | Desvía ICP; ver §5.3 |

---

## 8. Recomendación

1. **Tratar Sokai y COSMOS como bibliotecas de ideas**, no como piezas del deployment Gratia.
2. **Ejecutar vía TODO media** ([`docs/private/TODO.md`](private/docs/TODO.md) § *Sokai/COSMOS inspiration*) y planes con UX documentada.
3. **Formalizar Avatar E (sector público)** en GTM; Murcia y futuros ayuntamientos = casos bajo ese wedge, no avatares sueltos.
4. **Mensaje:** contexto gobernado + evidencia L2 + secretos fuera del agente — no “más autonomía”.
5. RPA visual rico o twin personal → SOW / otro producto, no Core disfrazado.

---

## 9. Referencias

### Fuentes de inspiración (absolutas)

| Recurso | Path |
|---------|------|
| Sokai | `/home/fortiz/Projects/SofIA/sofia/sokai` |
| Browser tools | `…/sokai/src/core/ai/browser-tools/` |
| BrowserToolNode | `…/sokai/src/core/components/nodes/custom-nodes/BrowserToolNode/` |
| Flow tools | `…/sokai/docs/nodes/flow-tools.md` |
| COSMOS | `/home/fortiz/Projects/SofIA/sofia/cosmos-core` |
| Arquitectura COSMOS | `…/cosmos-core/docs/architecture/cosmos-architecture.md` |
| Hermes images | `…/cosmos-core/images/hermes/` |
| Credentials contract | `…/cosmos-core/specs/runtime-contract/runtime-credentials-v1alpha1.md` |

### Docs GratiaMesh

| Doc | Uso |
|-----|-----|
| [`arquitectura-hermes-v3.md`](arquitectura-hermes-v3.md) | Hermes efímero |
| [`SANDBOX_PLAN.md`](SANDBOX_PLAN.md) · [`SANDBOX_ADMIN.md`](SANDBOX_ADMIN.md) | Ejecución aislada |
| [`PLAN_RESPONSES_API.md`](PLAN_RESPONSES_API.md) · [`PLAN_AGENT_EVALUATION.md`](PLAN_AGENT_EVALUATION.md) | Paridad Foundry |
| [`GUARDRAILS_RULES.md`](GUARDRAILS_RULES.md) · [`PLATFORM_ASSISTANT.md`](PLATFORM_ASSISTANT.md) | Policy / tool_groups |
| [`private/docs/PRODUCT_STRATEGY.md`](private/docs/PRODUCT_STRATEGY.md) | Avatares / ICP |
| [`private/docs/informe-go-to-market-gratiamesh-paridad-sofia.md`](private/docs/informe-go-to-market-gratiamesh-paridad-sofia.md) | Scorecard por avatar |
| [`PLAN_BROWSER_TOOLS.md`](PLAN_BROWSER_TOOLS.md) | Browser tools |
| [`PLAN_TOOL_HITL_GATES.md`](PLAN_TOOL_HITL_GATES.md) | HITL gates |
| [`PLAN_HERMES_WORKER.md`](PLAN_HERMES_WORKER.md) | Hermes Job |
| [`PLAN_ORG_SKILLS_BULLETIN.md`](PLAN_ORG_SKILLS_BULLETIN.md) | Org bulletin |
| [`PLAN_CREDENTIAL_EGRESS_VAULT.md`](PLAN_CREDENTIAL_EGRESS_VAULT.md) | Vault egress |
| [`PLAN_RUNTIME_CONFORMANCE.md`](PLAN_RUNTIME_CONFORMANCE.md) | Conformance |
| [`private/TODO.md`](private/TODO.md) | Backlog prioridad media |
| [`private/docs/PLAN_USE_CASES.md`](private/docs/PLAN_USE_CASES.md) | UC-01/02 / sector público / anti UC-05 |

### Upstream Hermes (citado por COSMOS)

- `nousresearch/hermes-agent` · `ghcr.io/nesquena/hermes-webui`

---

## Apéndice A — Browser tools Sokai (`TOOL_SCHEMAS`)

`readPageSnapshot`, `getElement`, `click`, `typeText`, `pressKey`, `scroll`, `selectOption`, `hover`, `wait`, `readSelectedText`, `insertText`, `navigate`, `getPageInfo`, `fillForm`, `submitForm`, `getFormData`, `toggleCheckbox`, `getComputedStyles`, `getElementBounds`, `querySelectorAll`, `getTable`, `getLinks`, `getImages`, `readStorage`, `dragAndDrop`, `focusElement`, `blurElement`, `setElementAttribute`, `setElementStyle`, `dispatchEvent`, `injectHTML`, `removeElement`, `injectCSS`, `evaluateJS`, `screenshot`, `copyToClipboard`, `readClipboard`, `downloadFile`, `saveAsHTML`, `observeChanges`, `watchNetwork`, `evaluateExpression`, `getConsoleOutput`, `controlMedia`, `getMediaState`, `getAccessibilityTree`, `checkContrast` — **47 tools**.

---

## Apéndice B — Criterio de cierre

- [x] Inspiración orientada a **incorporar en Gratia**, no a ensamblar productos.
- [x] Sokai / COSMOS / Hermes / browser automation documentados como patrones.
- [x] Cuatro funcionalidades clave explicadas (§4.3) + planes con UX.
- [x] **Avatar E (sector público)** formalizado; Murcia = caso de referencia.
- [x] Seis ítems en [`docs/private/TODO.md`](private/TODO.md) prioridad media + planes `PLAN_*`.
- [x] Alineación con UC activos y anti UC-05.
