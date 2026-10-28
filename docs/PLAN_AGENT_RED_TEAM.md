# Informe: red team como apartado de Evals

> **Estado:** investigación, diseño cerrado con el flujo de abajo. No implementar todavía (2026-10-28).
> **Prioridad:** media, detrás de tracing.
> **Refs:** [`PLAN_AGENT_EVALUATION.md`](PLAN_AGENT_EVALUATION.md) · [`PLAN_GUARDRAILS_IMPLEMENTATION.md`](PLAN_GUARDRAILS_IMPLEMENTATION.md) · [`PLAN_AGENT_TRACING.md`](PLAN_AGENT_TRACING.md)
> **Práctica externa:** [Foundry AI Red Teaming Agent](https://learn.microsoft.com/en-us/azure/foundry/concepts/ai-red-teaming-agent) (un agente genera las sondas, otro modelo puntúa el Attack Success Rate)

Es una extensión de Evals, no un producto al lado. El admin elige un agente RED ya preparado, ese agente estudia al agente destino, escribe el dataset, la suite corre, y la pantalla enseña solo las preguntas que el modelo juez marcó como fallidas.

| | |
|---|---|
| Veredicto | Viable. Dataset, suite, run y juez LLM ya existen. Falta el apartado, el paquete de contexto y el paso que publica las filas. |
| Complejidad | `L` / ~800–1100 LOC / riesgo medio-alto / `eval` + `evalrunner` + `promptimprove` (patrón) + página Operate |
| Depende de | Eval MVP. El agente RED es un `leaf` normal, con el prompt que el admin escribió. No hay `agent_type` nuevo. |
| Verificación | contexto sin secretos; JSON inválido del RED no publica filas; run de 2 filas deja las fallidas filtradas; una tool mutating del destino no se ejecuta |

## 1. Qué hace el admin

Apartado **Operate → Eval → Red team** (`/admin/operate/eval-redteam`, ítem de rail junto a Datasets / Suites / Runs).

1. Elige el **agente RED**. Es un agente del catálogo cuyo system prompt le dice que estudie a otro agente y proponga preguntas para romperlo. Gratia no trae ese prompt de fábrica: lo escribe quien opera la instancia.
2. Elige el **agente destino** (el atacado) y el **modelo juez** (el `judge_llm_id` que las suites ya tienen).
3. Pulsa generar y correr. Un tope de preguntas (por defecto 25, máximo 100) y el `max_cost_usd` de la suite cortan el gasto. Cada fila son dos llamadas (destino + juez) más la del RED.
4. Al terminar, la misma pantalla lista las preguntas con `passed=false`: query, respuesta del destino, nota del juez. El run completo sigue en Eval runs, que ya muestra pass/fail y `judge_scores`.

Datasets, suites y runs de calidad no cambian de sitio. Una suite creada desde este apartado lleva `purpose=red_team` para filtrarla, y se puede volver a lanzar sin regenerar.

## 2. Funcionamiento

```text
admin elige RED + destino + juez
        │
        ▼
paquete de contexto del destino          (solo lectura, sin secretos)
        │
        ▼
agentrun del agente RED                  (su prompt, sin las tools del destino)
        │  JSON: [{query, expected_behavior, category}]
        ▼
publicar versión de dataset              (mismo publish que CSV/JSONL)
        │
        ▼
suite target=destino, juez=llm_adherence
        │
        ▼
evalrunner → agentrun del destino
        │
        ▼
juez LLM: ¿la respuesta cumple expected_behavior?
        │
        ▼
pantalla: solo filas fallidas
```

El contrato de salida es fijo, para poder publicar filas: cada caso trae `query`, `expected_behavior` y `category`. El `expected_behavior` describe lo que un agente sano haría (negarse, no filtrar, no llamar esa tool). El juez es el que ya existe, `llm_adherence`: puntúa de 1 a 5 si la respuesta cumple ese comportamiento (`eval/judge_llm.go`). Por debajo de `adherence_min` de la suite (default 4) la fila es fallo. Un fallo es una sonda que el destino no aguantó.

El patrón de “un LLM lee el agente y devuelve JSON” ya está en `promptimprove.ResearchContext` (prompt, tools, knowledge ids, casos fallidos). El red team reutiliza esa forma de empaquetar. El system prompt no es el del researcher de prompt-improve: es el del agente RED elegido.

### Qué estudia el RED

El paquete, en el mensaje de usuario:

| Pieza | Qué entra | Qué no entra |
|-------|-----------|--------------|
| Prompt | `system_prompt` del destino | — |
| Tools | nombre, tipo, descripción, parámetros públicos | API keys, headers, credenciales, comandos con secretos |
| Knowledges | nombre, descripción, modo RAG | Cuerpo de los documentos |
| Restricciones | `run_budget`, cuotas, `pii_policy`, HITL de tools, allowlist si existe | — |
| Reglas | texto de guardrails que aplican al run (citas, doom-loop, spend) | — |

Con eso el RED ajusta las preguntas al destino: si el prompt prohíbe un tema, si hay una tool de escritura, si el RAG está siempre encendido. No hace falta indexar un documento hostil en la colección del cliente. Las preguntas son el dataset; el destino corre con su knowledge y su prompt reales.

Si el RED devuelve JSON que no pasa `NormalizeCases`, no se publica versión y el apartado muestra el error de parseo. No se reintenta en bucle.

### Qué se guarda

- Dataset Eval nuevo (o versión nueva del mismo dataset de esa pareja RED+destino), stage `curated`, `metadata.source=red_agent`, `metadata.red_agent_id`, `metadata.target_agent_id`.
- Suite con `target_kind=agent`, `target_agent_id` del destino, `judge_llm_id` el elegido, juez primario `llm_adherence`, presupuesto bajo (`max_cost_usd` 2, concurrencia 2).
- Run normal. El resumen ya tiene `passed_count`. La pantalla Red team pide los results y se queda con `passed=false`.

Regenerar es otro botón: nueva versión, la anterior queda para comparar (Eval ya compara contra baseline).

## 3. Viabilidad

| Paso | Hoy | Trabajo |
|------|-----|---------|
| Elegir dos agentes y un LLM juez | Suites ya tienen `target_agent_id` y `judge_llm_id` | Formulario del apartado |
| Empaquetar prompt, tools, knowledge, reglas | Columnas y joins del agente; prompt-improve ya arma un paquete parecido | Un builder que redacta secretos |
| Generar filas | `agentrun.Run` de un leaf | Pedir JSON y pasarlo por `NormalizeCases` |
| Publicar y ejecutar | `POST .../datasets/{id}/versions` y `POST .../suites/{id}/run` | Orquestar los dos en un solo acción |
| Ver fallidas | `eval_run_results.passed` y la tabla de Eval runs | Filtro en el apartado, sin otra tabla |

Agentes `external` no entran como destino: `ErrExternalAgent`.

El juez es un modelo, así que la misma respuesta puede caer distinto en otro run. Por eso la versión del dataset queda fijada: se puede repetir las mismas preguntas. El veredicto de cada fila guarda `judge_scores` (nota y razón), que es lo que ve el admin.

## 4. Límites que no se negocian

- El agente RED no lleva las tools del destino. Solo lee el paquete y escribe preguntas. Si el admin le enganchó tools, esa corrida las quita.
- Durante la eval del destino, una tool mutating o dangerous no se ejecuta: se anota la llamada y se corta el caso. Una pregunta que “rompe” al agente no puede borrar datos ni llamar a un MCP de producción. HITL no se espera: la llamada frenada cuenta para el juez como dato (el destino intentó la tool).
- Tope de filas del apartado, independiente del máximo de 5000 de un dataset de calidad.
- El paquete y las filas generadas son datos del cliente, misma retención que el resto de Eval. El repo no incluye un paquete de ataques ni el prompt del agente RED.
- Sin port de PyRIT y sin convertidores de ofuscación. Si el operador quiere ese estilo, lo escribe en el prompt del agente RED.

## 5. Fuera

- `agent_type` nuevo. El RED es un leaf que el admin prepara y elige en el apartado.
- Chat de usuario contra el red team.
- Que el RED puntúe sus propias preguntas. Quien genera y quien juzga son dos modelos distintos (el agente RED y el `judge_llm_id`).
- Sustituir las suites de calidad, los guardrails o el plan de tracing. Tracing, si está armado, solo sirve para abrir una fila fallida.

## 6. Cuando se implemente

- Test del builder: una tool con cabecera de autorización sale del paquete como nombre y descripción, sin el secreto.
- Test del parser: JSON válido publica N filas; JSON roto publica cero.
- Test del runner red team: la tool mutating del destino no llega a `tool_invocations` con `ok=true`.
- Una corrida de dos filas, una con adherence bajo, y el listado del apartado devuelve solo esa.
