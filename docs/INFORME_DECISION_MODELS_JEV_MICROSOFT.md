# Informe: modelos de decisión (Jev y Microsoft-Decision-1) en GratiaMesh

> **Fecha:** 2026-10-21  
> **Tipo:** investigación de categoría y oportunidades de producto  
> **Estado:** informe; no hay implementación  
> **Relacionado:** [`PLAN_AGENT_EVALUATION.md`](PLAN_AGENT_EVALUATION.md) · [`PLAN_ISING_PANEL_JUDGES.md`](PLAN_ISING_PANEL_JUDGES.md) · [`PLAN_GUARDRAILS_IMPLEMENTATION.md`](PLAN_GUARDRAILS_IMPLEMENTATION.md) · [`PLAN_TOOL_HITL_GATES.md`](PLAN_TOOL_HITL_GATES.md) · [`PLAN_CONTEXT_POLICY.md`](PLAN_CONTEXT_POLICY.md) · [`PLAN_RERANKER_WIRING.md`](PLAN_RERANKER_WIRING.md)

---

## 0. Alcance

**Qué es:** qué son los modelos de decisión de tipo System One (Jev de TypeSafe y Microsoft-Decision-1), en qué se parecen, qué dice la evidencia pública, y dónde tendrían impacto real dentro de GratiaMesh.

**Qué no es:** un plan de implementación, un benchmark propio, ni una recomendación de sustituir el LLM de chat, el wizard de primer arranque o los gates HITL deterministas.

---

## 1. Resumen ejecutivo

Jev y Microsoft-Decision-1 no generan texto. Leen un **estado** (texto o JSON) y responden **preguntas cerradas** con una probabilidad por opción. Sirven para clasificar, enrutar, puntuar en una escala y filtrar. No sirven para redactar, citar, razonar en voz alta ni explicar un veredicto.

El contrato es el mismo en los dos: `state` + `questions` de tipo `noul` (sí/no), `choice` (una etiqueta) o `score` (escala ordenada). Microsoft publica el endpoint Foundry como `/providers/microsoft/v1/systemone` y declara el mismo cuerpo que Jev (`POST https://api.typesafe.ai/v1/systemone`). Esa forma es el punto de portabilidad; los pesos no lo son.

En GratiaMesh el encaje más claro es **juez barato de criterios binarios o checklist** en Eval Suite, y **compuertas de runtime** (inyección, promesa indebida, “¿hace falta un modelo grande?”) **delante** del LLM, con umbral calibrado en datos propios y escalado a un juez LLM o a una persona cuando la confianza es baja. El impacto esperado es de **coste y latencia**, no de una precisión nueva. La literatura pública es explícita: en rúbricas ordinales estos modelos se equivocan **en los mismos sitios** que los LLM-as-judge baratos, así que una cascada ahorra dinero y apenas sube el acuerdo con humanos.

No deben ser el decisor único de acciones sobre personas, ni reemplazar la clasificación **determinista** de tools mutating/dangerous ([`PLAN_TOOL_HITL_GATES.md`](PLAN_TOOL_HITL_GATES.md)). Los pesos no se pueden self-host: un adaptador tiene que ser **opt-in**, fuera del compose por defecto.

---

## 2. Qué es un modelo de decisión

La categoría (TypeSafe la llama System One, por el juicio rápido de Kahneman) separa dos trabajos que hoy hace el mismo LLM:

| Trabajo | Quién | Salida |
|---------|--------|--------|
| Decidir entre opciones ya escritas | Modelo de decisión | JSON tipado + probabilidades |
| Redactar, resumir, citar, usar tools | LLM generativo | Texto o tool calls |

Propiedades que importan a una plataforma:

- **Una pasada.** Varias preguntas sobre el mismo estado van en una sola petición.
- **Salida cerrada.** No hay que parsear prosa ni `json_schema` frágil.
- **Probabilidad usable como umbral.** Permite abstenerse (`cannot tell`) o escalar.
- **Sin racional.** El operador no ve *por qué*. Si la UI de eval hoy muestra la razón del juez, hay que conservarla en otro sitio (juez LLM solo en los casos dudosos, o plantilla fija).
- **Sensible al wording y al orden de opciones.** Un cambio de rúbrica mueve el score. Hay que fijar la redacción y medirla.
- **Texto solo.** Sin imagen, audio ni vídeo. El wizard de modelo base (visión, tools, probe generativo) queda fuera.

Microsoft documenta tres primitivas ([Learn](https://learn.microsoft.com/en-us/azure/foundry/foundry-models/how-to/use-foundry-models-microsoft-decision)):

| Tipo | Pregunta | Resultado |
|------|----------|-----------|
| `noul` | ¿Es cierto? | Probabilidad 0–1 |
| `choice` | ¿Cuál de estas etiquetas? | Etiqueta ganadora + distribución |
| `score` | ¿En qué nivel de esta escala? | Valor (puede caer entre niveles) + distribución |

---

## 3. Jev y Microsoft-Decision-1

| | **Jev** (TypeSafe) | **Microsoft-Decision-1** |
|--|--------------------|---------------------------|
| Anuncio / madurez | Servicio alojado; versiones pin (`jev-1.13.0`, `jev-latest`) | Preview en Foundry, anunciado 2026-10-09 ([Command Line](https://commandline.microsoft.com/microsoft-decision-1-model-foundry/)) |
| Base | No publicada | Post-entrenamiento de Qwen3.5-9B; Microsoft dice que rebasará a MAI y OpenAI |
| Pesos | Cerrados | Cerrados |
| Endpoint | `POST https://api.typesafe.ai/v1/systemone` (Bearer) | `POST {foundry}/providers/microsoft/v1/systemone` (Entra o `api-key`). El campo `model` es el **nombre del deployment**, no el id de catálogo |
| Contexto publicado | ~64k tokens (estado + preguntas) en docs de terceros del API | 32 768 tokens (catálogo Foundry) |
| Salida | Probabilidades; `choice` y `score` incluyen `confidence` | Igual familia; **sin** explicación escrita |
| Precio citado por terceros | 0,042 USD / 1M tokens de entrada; salida no se cobra ([comparativa Laya](https://laya-ai.com/microsoft-decision-1), 2026-10-12) | El mismo artículo atribuye el mismo precio en Foundry. **No está en la página Learn** revisada para este informe; confirmar en la factura del deployment antes de usarlo en FinOps |
| Dónde corre | API TypeSafe | Foundry (`GlobalStandard` o `DataZoneStandard`) y, según el blog de Microsoft, OpenRouter |
| Fuera de alcance explícito (Microsoft) | — | Generación, QA abierta, traducción, resumen, conocimiento que no esté en el input, decisión única sobre crédito, empleo, vivienda, seguros, educación, salud o derechos |

Vecinos de la misma categoría (no evaluados aquí, sí relevantes para no casar el código con un vendor): API de decisiones de OpenAI, Cloudflare Clef, Perplexity Decider, Laya (abierto). El adaptador de GratiaMesh debería hablar **systemone** (`state` / `questions` / `answers`) y tratar el vendor como configuración.

### 3.1 Evidencia pública (y sus límites)

Ningún número de esta sección sale de un benchmark de GratiaMesh.

- **Microsoft (claim de vendor, 2026-10-09).** En una comparación interna de 36 benchmarks (~150 000 preguntas, ciegas al entrenamiento) Microsoft-Decision-1 queda primero en accuracy entre modelos de decisión, 4,5× más rápido que Quyet-1.0-Large y 35× más rápido que GPT-6 Sol usado como juez. No hay dataset público ni protocolo reproducible en el blog.
- **Jev como juez con cascada** ([arXiv:2609.26550](https://arxiv.org/abs/2609.26550)). A ≤3 puntos de un LLM juez fuerte en preferencia ordinaria y factualidad anclada a evidencia, a ~0,36 % del coste de ese comparador. La brecha se concentra en baja confianza, en comprobar una derivación y en resistir una respuesta incorrecta bien escrita. Una cascada congelada (aceptar lo confiado, escalar lo dudoso) retiene ~99 % de la accuracy del comparador.
- **Jev frente a jueces LLM de rúbrica** ([arXiv:2609.29769](https://arxiv.org/abs/2609.29769)). En paneles con juicio humano, Jev (y un Decider abierto) puede sustituir a jueces flash en muchos criterios **binarios**. En criterios **ordinales** todos —LLM y decisión— se apartan de los humanos juntos y puntúan más bajo. En los errores más confiados de Jev, ~96 % de los veredictos LLM repiten la misma respuesta. Las cascadas hacia un flash **ahorran coste y suman como mucho ~2,7 puntos** incluso con umbral oráculo, porque el fallback se equivoca en el mismo sitio.
- **Auditoría temprana de modelos tipados** ([arXiv:2609.32160](https://arxiv.org/html/2609.32160)). El readout tipado no ha mostrado, por sí solo, ventaja de accuracy frente a leer probabilidades de etiqueta. La ganancia clara es latencia y coste. La calibración **no viaja** de un workload a otro: el umbral se valida en un held-out local.
- **Moderación, alucinación, NLI, prompt-injection** (informe técnico, [Zenodo 10.5281/zenodo.22885290](https://doi.org/10.5281/zenodo.22885290), modelo `typesafe/jev-1.13`). En seis tareas binarias públicas, Jev supera en AUROC a un tier barato de LLM y empata o pierde frente a Sonnet en NLI difícil y alucinación de diálogo. Los autores avisan de posible contaminación de benchmarks públicos y de que es una caja negra de un solo vendor.

Lectura para producto: usarlos donde la pregunta ya es binaria o de etiquetas fijas y el coste del juez LLM duele. No esperar que una cascada “decision → mismo estilo de LLM” corrija los fallos ordinales. Si se quiere subir acuerdo con humanos, el segundo juez tiene que **errar en otro sitio** (persona, métrica determinista, o un modelo de otra familia), que es la misma moraleja que [`PLAN_ISING_PANEL_JUDGES.md`](PLAN_ISING_PANEL_JUDGES.md) saca de los paneles LLM correlacionados.

---

## 4. Dónde encaja en GratiaMesh

Hoy el LLM-as-judge vive en Eval Suite (`exact_match`, `contains`, `similarity`, `llm_adherence`, `llm_relevance`, `llm_custom` en `gratia-backend/internal/eval/suite.go`). El runtime ya corta por cuota, citas RAG y presupuesto de run ([`PLAN_GUARDRAILS_IMPLEMENTATION.md`](PLAN_GUARDRAILS_IMPLEMENTATION.md)) y puede pausar tools mutating/dangerous ([`PLAN_TOOL_HITL_GATES.md`](PLAN_TOOL_HITL_GATES.md)). Esas piezas siguen siendo la autoridad. Un modelo de decisión es un **clasificador opcional** delante o al lado, no un reemplazo del grafo del agente.

### 4.1 Mapa de oportunidades

| # | Superficie | Primitiva | Qué decidiría | Impacto | Encaje |
|---|------------|-----------|----------------|---------|--------|
| 1 | Eval Suite, criterios checklist | `noul` / `choice` | ¿La respuesta cumple este criterio? ¿Está anclada al contexto recuperado? ¿El tool call coincide con el esperado? | Alto en **coste de juez** en runs largos. Bajo en accuracy ordinal (`score` 1–5 de `llm_adherence`) | El mejor primer corte. El juez actual ya es batch y offline |
| 2 | Cascada de eval | umbral de `confidence` | Aceptar el veredicto barato o repetir el caso con `llm_adherence` / `llm_custom` | Ahorro si la banda confiada es ancha. Poca ganancia de calidad si el LLM de fallback es de la misma familia de error | Compatible con el agregador de [`PLAN_ISING_PANEL_JUDGES.md`](PLAN_ISING_PANEL_JUDGES.md): un voto `decision` cuenta como **un** juez, no como panel independiente del LLM |
| 3 | Guardrail pre-LLM | `noul` | ¿El mensaje de usuario parece inyección? ¿Pide al modelo ignorar instrucciones? | Alto si el falso negativo se trata como **señal**, no como bloqueo único. Latencia extra en el turno de chat | Opt-in. Escalar a HITL o a un LLM de seguridad en la banda dudosa. Microsoft avisa de que como filtro de seguridad falla en contenido sutil y marca contenido benigno |
| 4 | Guardrail post-respuesta | `noul` | ¿La respuesta promete una acción que el agente no puede cumplir (reembolso, borrado, acceso)? ¿Cita cuando `require_rag_citation` está activo? | Complementa la regla determinista de citas (que mira forma) con un juicio de contenido | La regla determinista sigue. El `noul` no la sustituye |
| 5 | Selección de agente, modelo o grupo de tools | `choice` | Dado el turno, ¿qué agente o qué `tool_group`? | Ahorra el modelo grande en rutas fáciles. Mal encaje si las etiquetas cambian cada release | Mejor como política de plataforma (pocas etiquetas estables) que como Tool RAG por turno. El Tool RAG actual es léxico ([`PLAN_CONTEXT_POLICY.md`](PLAN_CONTEXT_POLICY.md) F2) |
| 6 | Cola Operate (alertas, jobs fallidos) | `choice` + `score` | ¿Equipo / causa? ¿Severidad? | Prioriza la cola humana. No cierra el job | Texto de error ya está en `background_jobs`. Útil cuando el volumen de fallos deja de caber en la UI |
| 7 | Ingesta de knowledge | `choice` + `noul` | Tipo de documento; ¿hay PII que deba ir a revisión? | Apoya `pii_registry`, no lo reemplaza. El handling sigue siendo `allow \| mask \| redact \| block` | El estado es el extracto, no el binario. Texto solo |
| 8 | Rerank RAG | `score` por chunk | ¿Este pasaje responde a la pregunta? | Dudoso frente a un reranker de embeddings (Cohere ya stubbed, sin wirear: [`PLAN_RERANKER_WIRING.md`](PLAN_RERANKER_WIRING.md)) | Un score por chunk multiplica peticiones o infla el estado. No es el primer uso |
| 9 | Wizard y probe de modelo | — | — | Ninguno | El probe exige generación, visión y tools. Un decision model no puede ocuparlo |
| 10 | Chat de usuario y `gratia-assistant` | — | — | Negativo si se usa para responder | Fuera de alcance del propio modelo |

### 4.2 Impacto por dimensión

**Coste.** Si el precio de terceros se confirma (~0,042 USD / 1M tokens de entrada, salida gratis), un juez que hoy gasta razonamiento de un modelo flash baja uno o dos órdenes de magnitud **en la parte de juicio**. El coste del agente evaluado no cambia. Hay que registrarlo en `usage_log` con un `source` distinto de `eval` de chat, porque Bifrost no tarifica este endpoint como `chat/completions`.

**Latencia.** Una pasada y sin cadena de razonamiento visible. En eval batch importa el throughput. En el camino de chat, un hop de red extra solo se justifica en compuertas que evitan un LLM más caro o un efecto lateral. No ponerlo en el bucle de cada tool call.

**Calidad.** Gana en preguntas binarias con la evidencia dentro del `state`. Pierde cuando hay que seguir una derivación, cuando la escala es ordinal fina, o cuando la respuesta incorrecta está bien escrita. Sin racional, un fallo de eval es más difícil de depurar: el informe de run debería guardar `probabilities` y la redacción exacta de `instructions` / `criteria` (versionadas con la suite).

**Gobierno.** Microsoft prohíbe usarlo como único decisor en materias consecuentes sobre personas. En GratiaMesh eso refuerza L2: mutating/dangerous sigue yendo a HITL ([`PLAN_TOOL_HITL_GATES.md`](PLAN_TOOL_HITL_GATES.md)). Un `noul` puede **proponer** “esto parece peligroso” y abrir la pausa; no puede **autorizar** el side effect saltándose la pausa.

**Producto OSS.** Compose y el VPS público no llevan clave de TypeSafe ni de Azure. El adaptador es un proveedor opcional, como hoy lo es un LLM externo. Self-host de estos dos modelos no existe. Si más adelante hay un Decider o Laya con pesos, el mismo contrato systemone los absorbe sin tocar las suites.

**Riesgo de correlación.** Sumar Jev o Microsoft-Decision-1 a un panel de jueces LLM y contar mayoría **infla** el acuerdo. El paper de rúbricas muestra que comparten errores. El plan Ising sigue siendo la forma de no contar dos veces el mismo fallo; un voto de decisión no es una evidencia independiente “porque la arquitectura es distinta”.

---

## 5. Forma de integración (si se hace)

Un cliente HTTP pequeño, fuera de `internal/agents/` (el boundary de agentes no habla con Postgres; este cliente tampoco necesita DB). Lo consumen `internal/eval` y, más tarde, `internal/guardrails`.

Contrato interno, independiente del vendor:

```text
Decide(ctx, state, questions[]) -> answers[] + usage
  question: noul | choice | score
  answer:   label | probability | distribution | confidence
```

Configuración al estilo de un provider LLM, no como modelo de chat de Bifrost: el gateway Bifrost habla completions. Este endpoint no. Meterlo por `/v1/chat/completions` obligaría a fingir un mensaje y perder las probabilidades.

En Eval Suite, un kind nuevo (por ejemplo `decision`) con `config.questions` o una plantilla que rellena `state` con pregunta, contexto, respuesta y `expected_behavior`. Los jueces deterministas no se tocan. `llm_adherence` sigue disponible como primario cuando haga falta un racional o una escala 1–5.

Umbrales: no hardcodear 0,8. Guardar el umbral en la suite y exigir un dataset etiquetado (golden o filas con `expected_answer`) antes de marcar el juez como `required`. La calibración no se hereda del paper.

Escalado: si `confidence` (o el margen entre las dos opciones) cae bajo el umbral, el runner llama al juez LLM ya existente para **ese** caso. El resumen del run separa “resueltos por decisión” y “escalados”.

---

## 6. Qué no hacer

- No sustituir el LLM de respuesta, el asistente de plataforma ni el probe del wizard.
- No autorizar tools mutating/dangerous solo con un `noul`.
- No usar el `score` como nota absoluta de calidad sin held-out propio. Microsoft pide tratar el score como orden relativo.
- No entrenar ni afinar estos modelos dentro de GratiaMesh: no hay pesos.
- No bloquear el chat en seco por un filtro de inyección sin banda de abstención y sin métrica de falsos positivos en tráfico real.
- No prometer en la UI un “porqué” que el modelo no devuelve.

---

## 7. Corte recomendado

Ordenado por lo que el código ya tiene, no por calendario.

| Corte | Qué | Complejidad | ~LOC | Riesgo | Superficie | Verificación |
|-------|-----|-------------|------|--------|------------|--------------|
| 0 | Cliente systemone + test de contrato con fixture JSON (sin red) | S | ~200 | bajo | `internal/decision/` | `go test` del decode de `noul` / `choice` / `score` |
| 1 | Judge `decision` en una suite, no primario, sobre un dataset golden ya etiquetado. Comparar acuerdo y coste con `llm_adherence` | M | ~400 | medio | `internal/eval`, suite JSON | Mismo dataset, dos runs, delta en `CompareSummaries` |
| 2 | Cascada: baja confianza → juez LLM existente. Informe de banda escalada | M | ~200 | medio | eval runner | Los casos escalados coinciden con los desacuerdos del corte 1 |
| 3 | Guardrail `noul` opt-in (inyección o promesa indebida) que **abre** HITL, no que ejecuta | L | ~500 | alto en el camino de chat | `internal/guardrails`, agentrun | Falsos positivos medidos; tools dangerous siguen en pausa determinista |

El corte 0–1 cabe como experimento de eval sin tocar producción. El corte 3 espera a tener umbral medido en el corte 1. Rerank, routing de tools por turno y triaje de jobs quedan detrás: el beneficio no está demostrado frente a lo que ya existe (léxico, Cohere, filtros SQL).

---

## 8. Fuentes

- Microsoft Learn, *Deploy and use Microsoft-Decision-1* — primitivas, endpoint, límites, usos. https://learn.microsoft.com/en-us/azure/foundry/foundry-models/how-to/use-foundry-models-microsoft-decision
- Catálogo Foundry, ficha Microsoft-Decision-1 — contexto 32 768, preview, texto→JSON, fuera de alcance. https://ai.azure.com/catalog/models/Microsoft-Decision-1
- Microsoft Command Line, 2026-10-09 — anuncio y cifras internas de latency/accuracy. https://commandline.microsoft.com/microsoft-decision-1-model-foundry/
- TypeSafe API — `noul`, `choice`, `score`, `https://api.typesafe.ai/v1/systemone`. https://docs.typesafe.ai/api
- arXiv:2609.26550 — Jev-as-a-judge y cascada por confianza.
- arXiv:2609.29769 — rúbricas; errores compartidos con LLM judges; cascadas que casi no suben accuracy.
- arXiv:2609.32160 — auditoría: la ventaja publicada es coste y latencia, no el readout tipado en sí.
- Zenodo 10.5281/zenodo.22885290 — binarios de moderación, alucinación, NLI e inyección; limitaciones de contaminación y caja negra.
- Laya, 2026-10-12 — precio atribuido (0,042 USD / 1M input) no contrastado en Learn. https://laya-ai.com/microsoft-decision-1
