# Plan: clasificador de decisión sobre hallazgos PII (discovery)

> **Estado:** propuesta · **Fecha:** 2026-10-22  
> **Informe de fondo:** [`INFORME_DECISION_MODELS_JEV_MICROSOFT.md`](INFORME_DECISION_MODELS_JEV_MICROSOFT.md)  
> **Discovery actual:** [`PLAN_KNOWLEDGE_DISCOVERY.md`](PLAN_KNOWLEDGE_DISCOVERY.md) · `gratia-backend/internal/discovery/`  
> **Contrato de datos:** [`PLAN_DATA_CONTRACTS.md`](PLAN_DATA_CONTRACTS.md)

## 1. Decisión

El primer uso de un modelo de decisión (Jev, Microsoft-Decision-1, o un systemone local como `d1-omni:600m`) en la capa de datos es **clasificar los hallazgos PII que el regex ya propone**. No se añade un pipeline de ingesta, no se escribe glosario, no se promociona a `pii_registry` sin el admin.

El regex sigue encontrando el span. El modelo solo responde preguntas cerradas sobre ese span. Si no hay endpoint configurado, discovery se comporta como hoy.

## 2. Por qué este corte

| Alternativa | Por qué queda fuera |
|-------------|---------------------|
| Triage de tipo de documento en la ingesta | MIME y extensión ya enrutan. El ahorro de jobs es menor que el ruido de PII en la bandeja. |
| Glosario, kind de data product, aristas del grafo | El golden ya los saca con headers y headings. El modelo no redacta la definición. |
| Gate semántico antes de `production` | `quality_rules` no existen. Promote sigue siendo un claim. |
| Auto-redactar chunks | `pii_registry.handling` no enmascara el chunk guardado. |
| Juez de Eval Suite en el mismo cambio | Mismo contrato HTTP, otro consumidor. No bloquea este corte. |

El dolor concreto es el falso positivo: una columna o un párrafo que el regex marca y el admin descarta a mano.

## 3. Comportamiento

Activación por knowledge, no global. Un flag (o el perfil Deep) enciende el paso. Off y Light no llaman al modelo.

Por documento con candidatos `pii`, una petición systemone. El `state` es el nombre de fichero, la columna si es CSV, y el snippet. Preguntas:

| Id | Tipo | Opciones |
|----|------|----------|
| `pii_kind` | `choice` | `email`, `phone`, `iban`, `tax_id`, `not_pii` |
| `handling` | `noul` | ¿el default debería ser `block` (dato sensible) frente a `mask`? |

Resultado:

- Confianza alta y `not_pii` → el finding no entra en la bandeja (o queda marcado para descarte). No se borra la evidencia del regex del log del run.
- Confianza alta y un tipo → se guarda `detected_by=decision`, `confidence` y la distribución en `evidence`. Sigue en `suggested`.
- Confianza baja → se queda el finding del regex, sin etiquetar como decisión firme.
- Nunca `validated` ni fila en `pii_registry` por esta vía. El admin certifica.

Sin API key o con el endpoint caído: se persisten los candidatos del regex y el run anota que el clasificador no corrió.

## 4. Contrato

Cliente HTTP mínimo, vendor-neutral, fuera de `internal/agents/`:

```text
POST {base}/v1/systemone
{ "model", "state", "questions": { noul | choice | score } }
→ answers + usage
```

| Backend | Base |
|---------|------|
| TypeSafe Jev | `https://api.typesafe.ai` |
| Microsoft-Decision-1 | `{foundry}/providers/microsoft` (el `model` es el deployment) |
| Ollama local | `http://127.0.0.1:11434` con `d1-omni:600m` |

La elección de backend es configuración de la instancia, no un LLM de chat de Bifrost. Este endpoint no es `/v1/chat/completions`.

## 5. Verificación

Corpus: `fixtures/golden/domain-acme` y `pii-inventory.md`. Dos discovery del mismo knowledge, con el clasificador apagado y encendido. Tres números:

1. Cuántos findings PII llegan a la bandeja.
2. Cuántos de los que el inventario marca como PII real siguen apareciendo.
3. Cuántos el clasificador etiqueta `not_pii` y el inventario confirma que sobraban.

Si no bajan los falsos positivos sin perder verdaderos, el flag se deja apagado. No se sigue a glosario ni a promote.

## 6. Corte

`Clasificador PII post-regex — M / ~400 LOC / medio / internal/discovery + worker discover / golden domain-acme con y sin flag`

Fuera de este corte: ingest triage, glosario, grafo, quality gate, eval judge, redacción de definiciones.
