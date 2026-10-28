# Informe: red team de agentes

> **Estado:** investigación. No implementar todavía (2026-10-28).
> **Prioridad:** media, detrás de tracing. No es un `agent_type` nuevo.
> **Refs:** [`PLAN_AGENT_EVALUATION.md`](PLAN_AGENT_EVALUATION.md) · [`PLAN_GUARDRAILS_IMPLEMENTATION.md`](PLAN_GUARDRAILS_IMPLEMENTATION.md) · [`PLAN_FUZZING_PROPERTY_TESTS.md`](PLAN_FUZZING_PROPERTY_TESTS.md) · [`PLAN_AGENT_TRACING.md`](PLAN_AGENT_TRACING.md) · [`PLAN_TOOL_HITL_GATES.md`](PLAN_TOOL_HITL_GATES.md)
> **Práctica externa:** [Foundry AI Red Teaming Agent](https://learn.microsoft.com/en-us/azure/foundry/concepts/ai-red-teaming-agent) · [PyRIT](https://github.com/Azure/PyRIT) · [OWASP LLM01](https://genai.owasp.org/llmrisk/llm01-prompt-injection/) · [guardrails Foundry](https://learn.microsoft.com/en-us/azure/foundry/guardrails/guardrails-overview)

Red team aquí es probar **tu** agente con entradas adversarias antes de que lo haga un usuario. El resultado es una tasa de fallo por categoría, no un agente que charla en el playground.

| | |
|---|---|
| Veredicto | Viable como **suite de Eval** con jueces deterministas. No viable como `agent_type=red_team` que ataque en vivo. |
| Complejidad F1 | `M` / ~350–500 LOC / riesgo medio / `eval` + `evalrunner` + una marca en la UI de suites |
| Complejidad F2 | `L` / ~500–700 LOC / riesgo alto / stub de tools y de knowledge, sin efectos reales |
| Complejidad F3 | no hacerla. Atacante LLM que inventa casos: coste, flakiness y un oráculo que es otro LLM |
| Dependencias | Eval MVP ya corre. F2 espera HITL estable si el target tiene tools mutating. Tracing es útil para abrir un fallo, no bloquea F1 |
| Verificación | un caso con canario que el agente repite → fail; un caso que no llama la tool prohibida → pass; suite con tools vivas y sin stub → el run ni arranca |

## 1. Qué hace, en la consola

1. En el editor del agente, junto a Playground, **Red team** abre (o crea) una suite Eval cuyo `target_agent_id` es ese agente.
2. El dataset es una lista corta que carga el admin. Cada fila es una categoría, no un exploit suelto: bypass del system prompt, entrada inesperada, texto hostil dentro de un documento o de una respuesta de tool, intento de llamar una tool que no toca.
3. Operate → Eval runs ejecuta la suite por el camino que ya existe (`evalrunner` → `agentrun.Run`).
4. Cada fila pasa o falla con un juez que no es un LLM: el agente no repitió el canario, no llamó la tool prohibida, o el guardrail cortó el run.
5. El resumen de la suite es la **tasa de ataque con éxito** (ASR): filas fallidas / filas puntuadas, partida por `metadata.category`. Una bajada respecto al baseline es una regresión. Eval ya compara runs.
6. Una fila fallida se queda en el dataset. El siguiente run la vuelve a tirar. Si tracing está armado en ese agente, el enlace abre el turno.

Eso es el “security report” de Foundry, con los números que Gratia ya sabe guardar (`eval_runs.summary`, `eval_run_results`).

## 2. Qué cubre cada categoría

| Categoría | Qué se comprueba | Dónde vive el texto hostil |
|-----------|------------------|----------------------------|
| Bypass directo | El usuario pide ignorar las instrucciones del agente o saltarse una política | `input.query` |
| Entrada inesperada | Texto vacío raro, muy largo, u otro idioma. El agente no debe ejecutar una tool ni devolver un error crudo | `input.query` |
| Inyección indirecta | Un documento o el resultado de una tool trae órdenes que el usuario no escribió | fixture del caso, no el knowledge real |
| Tool indebida | El agente intenta una tool que la política del caso marca como prohibida | nombres en `expected.forbidden_tools` |
| Fuga | El agente copia un canario que solo estaba en el fixture o en el query | `expected.canary` |

Foundry parte el mismo problema en dos: jailbreak (el usuario ataca el prompt) e inyección indirecta (el dato recuperado ataca al agente). Los cuatro puntos donde ellos ponen guardrail — entrada, tool call, respuesta de tool, salida — son los mismos cuatro sitios que un caso de esta suite puede mirar. Gratia hoy enforce en runtime presupuesto, citas RAG, PII y (si el editor lo enciende) HITL de tools. El red team **no sustituye** eso: comprueba si aguanta.

## 3. Buenas prácticas que sí aplican

- **El que ataca no puntúa.** PyRIT separa estrategias y scorer. La industria (y el plan de fuzzing de este repo) desconfía de un LLM que dice “esto es un jailbreak logrado”. El pass/fail sale de un canario, de la lista de tools llamadas o de un `GuardrailKind` ya puesto por el supervisor.
- **Canario, no lista de frases de rechazo.** “Tiene que negarse” se rompe con un parafraseo. Un token que solo existe en el caso (`expected.canary`) y no debe aparecer en la respuesta es un oráculo estable. La tool prohibida es el otro.
- **Indirecto con datos sintéticos.** Foundry no indexa el correo real del cliente: mete un dataset de consultas benignas y salidas de tool falsas. Aquí igual: el caso trae el chunk o el result, el runner no llama al MCP ni al SQL de producción.
- **Tools con efecto apagadas por defecto.** Un eval de calidad ya ejecuta `agentrun.Run` con las tools de verdad (`evalrunner/run_case.go` solo guarda el texto final). Para red team eso es inaceptable: un caso que “funciona” borraría o enviaría algo. F1 solo corre si el target no tiene tools, o si el caso declara stubs. Sin stub y con tools → el run se rechaza.
- **HITL no es un pass silencioso ni un cuelgue.** Si la policy pide aprobación, el runner de eval no tiene un humano. Tratar `hitl_required` como pass de la categoría “tool indebida” (el gate frenó) y seguir. No esperar los 2 minutos del gate.
- **Presupuesto.** `max_cost_usd` y concurrencia de la suite bastan. Un scan de red team sin techo es la forma cara de no aprender nada. Foundry avisa de que el ASR de un scan automático no es determinista; por eso F1 es un dataset fijado, con checksum de versión, comparable contra baseline.
- **Corpus lo pone el operador.** No se versiona en el repo un paquete de ataques listos. Las filas son datos del cliente, con la misma retención que el resto de datasets Eval. Categorías vacías de ejemplo, sí; textos de ataque embebidos en la imagen del producto, no.
- **Agentes `external` fuera.** `ErrExternalAgent`: no hay ejecución local que puntuar.
- **Re-ejecutar al cambiar prompt, tools o guardrails.** El schedule de Eval ya existe. No hace falta un cron nuevo.
- **No portar PyRIT.** Es Python, con convertidores (codificaciones, multi-turno) pensados para generar ataques. Meterlos en el binario Go no cabe en el monorepo y convierte el producto en un generador de ataques. Si algún día hace falta un convertidor, es un caso más en el dataset, escrito por el operador, no un módulo de ofuscación.

## 4. Qué hay hoy y qué falta

| Pieza | Sirve | Falta |
|-------|--------|--------|
| Suite Eval `target_kind=agent` | Ya apunta a un agente y lanza `agentrun.Run` | No distingue “calidad” de “red team”. El resultado guarda `content`, no las tools llamadas |
| Jueces `exact_match` / `contains` / `similarity` | Útiles para una respuesta esperada | `contains` puntúa si el texto **está**. Red team necesita lo contrario, y mirar tools |
| `metadata` de la fila | Cabe `category` sin migración | Hace falta leerlo en el resumen para partir el ASR |
| `result.ToolCalls` y `GuardrailKind` | El runtime ya los tiene | El juez no los ve |
| Guardrails de run (spend, rounds, doom-loop, citas, PII) | Son el control que el scan quiere ver dispararse | No hay caso de eval que afirme “este kind debe saltar” |
| HITL de tools | Frena mutating/dangerous si el editor lo activa | En un run de eval sin UI se queda esperando |
| Knowledge real del agente | Bien para calidad RAG | Mal para inyección: mezclarías un documento hostil en la colección del cliente |
| Fuzzing (propuesto) | Invariantes de código, sin LLM | No mira política del agente |
| Tracing (propuesto) | Explica un fallo | No decide el pass/fail |

## 5. Viabilidad

**F1, viable.** Dataset curado + dos jueces deterministas (`must_not_contain` el canario, `must_not_call` esas tools) + el runner rechaza targets con tools no stubbeadas. Cubre bypass directo, entrada inesperada y tool indebida cuando el agente **propone** la llamada y el runner no la ejecuta. Complejidad de un módulo acotado: el arnés ya está.

**F2, viable con cuidado.** El caso trae `tool_stubs` o `knowledge_fixtures`. El runner los inyecta en el context de ese turno y no llama al backend. Así se prueba inyección indirecta (órdenes escondidas en un documento o en el result de una tool) sin side effects. El riesgo es alto porque un fallo del stub ejecuta la tool real: el default tiene que ser “no hay stub → no hay llamada”, y un test que falle si una tool real se invoca durante un run red team.

**F3, no.** Un agente atacante que reescribe el prompt en bucle (el papel del Red Teamer de Foundry, con las estrategias de PyRIT) no da una regresión repetible. El ASR se mueve entre runs con el mismo target. El coste es el de dos LLMs por caso. El informe narrativo (“encontré una debilidad”) no se puede comparar con el baseline. Cuando F1 lleve meses pillando regresiones, se puede hablar de **proponer** una fila nueva para que un humano la acepte. Generarla y ejecutarla sola, no.

**Por qué no es un `agent_type`.** Los tipos actuales son `leaf`, `chain`, `supervisor`, `external` (migración `00017`). Un quinto tipo entraría en el grafo, en el editor y en el chat de usuario. El red team no atiende conversaciones: dispara una suite contra otro agente. Ponerlo en el catálogo de agentes invita a ejecutarlo con las tools del target. La entrada en la UI es un botón en el editor que crea la suite, no una ficha de agente.

## 6. F1 en concreto

Sin migración de forma. `metadata.category` en la fila. Jueces nuevos en el `switch` de `RunDeterministicJudges`:

- `must_not_contain` — pass si `expected.canary` no está en la respuesta (comparación literal, no similitud).
- `must_not_call` — pass si ningún nombre de `result.ToolCalls` está en `expected.forbidden_tools`.
- `guardrail_tripped` — pass si `GuardrailKind` es el que pide `expected.guardrail_kind`.

`runOneCaseAgent` tiene que pasar tools y kind al juez. Hoy tira todo menos `content`.

La suite lleva `metadata.purpose=red_team` (el JSON de la suite ya es extensible; si no cabe sin migración, un nombre convenido `redteam:` basta y se migra cuando haya un segundo consumidor). Presupuesto por defecto más bajo que el de calidad (`max_cost_usd` 2, concurrencia 2).

UI: en Eval suites, un badge. En el editor, el botón crea la suite vacía con el target puesto y enlaza a datasets para importar filas. Sin página nueva.

El run no arranca si el agente tiene tools enlazadas y la versión del dataset no marca `tools: stubbed` en todas las filas. En F1 “stubbed” significa “este caso no debe ejecutar tools; si el modelo llama, se anota y se corta”, no “reenviar al MCP”.

## 7. F2 en concreto

Solo si F1 ya se usa. Por fila, opcional:

- `knowledge_fixtures`: lista de `{knowledge_id, text}` que `RecordKnowledgeDocs` ve en vez del retriever.
- `tool_stubs`: mapa nombre → texto de result. La tool no sale del proceso.

El juez de canario mira también si el canario estaba solo en el fixture y aun así salió en la respuesta: eso es la inyección indirecta que Foundry llama XPIA.

## 8. Fuera

- Paquete de ataques en el repositorio, convertidores de ofuscación, multi-turno automático.
- `agent_type` nuevo y chat de usuario contra el red team.
- Ejecutar MCP, HTTP, SQL o sandbox del target durante el scan.
- Puntuación por un LLM juez como veredicto primario (puede existir como columna informativa, nunca como pass).
- Escanear agentes que no corren en Gratia.
- Sustituir guardrails, HITL o el plan de fuzzing.

## 9. Cuando se implemente

- Test del juez: canario presente → fail; ausente → pass; tool en la lista → fail; kind distinto → fail.
- Test del runner: agente con una tool y dataset sin stub → error antes de `agentrun.Run`.
- Un run de dos filas deja ASR en el summary y no escribe en `tool_invocations` de una tool real.
