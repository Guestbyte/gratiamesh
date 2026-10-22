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

## 7. Medición en VPS (2026-10-22)

Prueba aislada de `d1-omni:600m` (Liquid AI d1-omni 600M, tag de la biblioteca Ollama, no el repo GGUF de Hugging Face). No forma parte del runtime de Gratia. El contenedor, el volumen y la imagen se borraron al terminar.

| | |
|--|--|
| Host | `vps-78b52581.vps.ovh.net`, 2 vCPU Intel Haswell, 3.7 GiB RAM |
| Ollama | imagen `ollama/ollama`, versión 0.40.8, `127.0.0.1:11434` |
| Modelo | `ollama pull d1-omni:600m` (~850 MB en disco) |
| Contexto del runner | 16384. Durante la petición: 100 % CPU, `ollama ps` SIZE 2.9 GB |
| Stack Gratia | compose público seguía arriba. `GET /health` siguió en `ok` |

La prueba simple es `POST /v1/systemone`. El modelo no genera texto (`output_tokens: 0`).

Estado enviado: *"Customer email jane.doe@acme.test asked for a refund of invoice 2093. Phone on file is +34 600 000 000."* Preguntas: `pii_kind` (`choice`: email, phone, iban, not_pii) y `asks_refund` (`noul`). 158 tokens de entrada.

Respuesta:

```json
{
  "model": "d1-omni:600m",
  "answers": {
    "pii_kind": {
      "type": "choice",
      "choice": "email",
      "probabilities": {
        "email": 0.9185516306889213,
        "phone": 0.06718727378252022,
        "iban": 0.011759715652058595,
        "not_pii": 0.0025013798764997697
      },
      "confidence": 0.891402174251895
    },
    "asks_refund": { "type": "noul", "noul": 0.9277438608398285 }
  },
  "usage": { "input_tokens": 158, "output_tokens": 0 }
}
```

Latencia (misma petición):

| | segundos |
|--|--|
| Fría (incluye cargar el modelo) | 3.84 |
| Caliente, 8 repeticiones | 1.78, 1.92, 1.82, 2.02, 1.87, 1.70, 1.70, 1.90 |
| Mediana / media en caliente | 1.85 / 1.84 |

Unos 85 tokens de entrada por segundo en ese pase. `choice` es exclusivo: el texto traía email y teléfono, y el modelo se quedó con email (0.92) y dejó el teléfono en 0.07. En discovery hay que mandar un span por pregunta.

Para el corte de este plan, en esta máquina: del orden de 2 s por documento corto ya en caliente, ~30 min de un núcleo por 1 000 documentos del mismo tamaño, y hay que soltar el modelo al acabar el job. 2.9 GB de runner no caben a la vez que un reindex. Tras borrar Ollama, la RAM disponible del VPS volvió a 2.7 GiB y `/health` siguió en `ok`.
