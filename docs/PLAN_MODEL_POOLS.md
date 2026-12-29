# Gratia Mesh — Plan de Fase 1: Pools de Modelos

Diseño basado en la lectura de `/workspace/gratiamesh` (`main`, `fe5e4a55`, versión 0.38.0). Solo propuesta: no se modificó el repositorio. Las rutas de backend son relativas a `gratia-backend/`.

## 1. Qué es un Pool de Modelos en Fase 1

Un **Pool de Modelos** es un modelo virtual que agrupa varios modelos reales equivalentes. Si uno falla, Gratia prueba automáticamente el siguiente. El usuario, el agente y la API ven un único nombre.

Ejemplo: `pool-prod-chat` contiene, en este orden, Azure → OpenAI → OpenRouter. Azure devuelve `503`; Gratia envía la misma petición a OpenAI y el cliente recibe la respuesta de `pool-prod-chat`.

**Cómo se guarda**
- Una fila normal en `gratia.llms`, con `provider = 'gratia'`, tipo `extra.gm.type = 'llm'` y `model_name` igual al nombre del pool.
- La configuración vive en `extra.gm.route`. No hace falta migración ni cambiar claves foráneas: `agents.llm_id` sigue apuntando a `gratia.llms`.
- Aparece en `/v1/models` y en los selectores existentes. `ListModels` (`internal/handlers/models.go`) ya publica todas las filas habilitadas con su nombre y proveedor.
- Reservar el nombre de proveedor `gratia` para pools e impedir crear o renombrar un proveedor real con ese nombre. Comprobar antes de implementar que no exista ya en la instancia.
- No permitir convertir un modelo real en pool ni al revés.

**Recorrido de cada llamada**
1. Comprobar cuotas del usuario, del agente, del presupuesto de ejecución y del propio pool.
2. Descartar miembros deshabilitados, pausados, fuera de región, sin las capacidades necesarias, sin cuota o temporalmente apartados por fallos.
3. Ordenar los restantes según la estrategia.
4. Llamar a uno. Si falla por un error recuperable, probar el siguiente, volviendo a comprobar los filtros.
5. Registrar el consumo y el coste en el modelo real.

**Objetivo:** disponibilidad y continuidad ante caídas, límites `429` y lentitud, conservando FinOps, permisos y streaming.

**Fuera de Fase 1:** elegir modelo según el contenido o la dificultad de la pregunta, modelo Sistema 1, clasificación semántica, bandits, modo shadow, peticiones duplicadas en paralelo, pools anidados, pools de embeddings y comprobaciones activas periódicas de salud.

## 2. Parámetros configurables

### Básicos

| Parámetro | Por defecto | Descripción |
|---|---|---|
| Nombre público (`name`) | Obligatorio | Nombre único, p. ej. `pool-prod-chat`. Es el que usan agentes y API. Rechazar nombres que coincidan con el `model_name` de otro LLM o con un agente, porque la resolución actual prueba nombre, `model_name` y después agente. |
| Descripción (`description`) | Vacía | Texto para administradores. Se guarda dentro de `extra.gm.route`, ya que `gratia.llms` no tiene columna de descripción. |
| Habilitado (`enabled`) | Sí | Si se deshabilita, el pool rechaza todas las llamadas. |
| Miembros (`members`) | Mínimo 2 | Modelos reales de chat distintos. No se admiten otros pools, embeddings ni `decisions`. |
| Prioridad de cada miembro | Orden de la lista | El orden de la lista es la prioridad. No se guarda un número aparte. En las demás estrategias sirve para desempatar. |
| Miembro activo/en pausa (`enabled`) | Activo | Un miembro en pausa no recibe llamadas. Debe quedar al menos uno activo al guardar. |
| Estrategia (`strategy`) | `priority` | Ver tabla siguiente. |
| Peso (`weight`) | `1` | Solo visible con `weighted`. Entero mayor que 0. La UI muestra el porcentaje resultante; no hace falta que los pesos sumen 100. |

| Estrategia | Cómo elige |
|---|---|
| `priority` — **recomendada** | Usa siempre el primero disponible de la lista. Si falla, pasa al siguiente. |
| `weighted` | Reparte las llamadas según los pesos. Si el elegido falla, reparte entre los restantes con sus pesos. |
| `fastest` | Elige el más rápido entre los disponibles. Usa una media reciente de latencia que da más importancia a los picos (Peak EWMA), multiplicada por las peticiones en curso + 1. Los modelos sin datos reciben un valor neutro y se prueban con tráfico normal. |
| `cost` | Estima el coste con `app_settings.model_prices`, sumando entrada y salida prevista. Un modelo sin precio va al final, nunca se considera gratis. Si ningún miembro activo tiene precio, no se puede guardar esta estrategia. |

### Avanzados (plegados en la consola)

| Parámetro | Por defecto | Descripción |
|---|---|---|
| `max_attempts` | `3` | Máximo de modelos distintos que se prueban en una llamada. Efectivo: `min(max_attempts, nº de miembros)`. Rango 1–10. Saltar un modelo descartado no consume intento. |
| `attempt_timeout_ms` | `45000` (45 s) | Tiempo máximo de un intento. En streaming incremental limita la espera hasta el primer contenido; después sigue el límite total. |
| `total_timeout_ms` | `120000` (120 s) | Tiempo máximo de toda la llamada, sumando intentos. Nunca supera el plazo que ya traiga la petición. El tiempo por intento no puede ser mayor que el total. |
| `retry_on` | **Fijo, no editable** | Cambia de modelo ante `429`, `408`, `5xx`, timeouts y errores de red. No cambia ante `400`/`422` genéricos, filtros de contenido, cancelación del cliente, guardrails ni cuota de usuario/agente agotada. |
| Circuit breaker por modelo real | `3` fallos consecutivos; `30 s` de espera | Tras 3 fallos, el modelo queda apartado 30 s. Después se permite una sola llamada de prueba. Valores fijos compartidos por todos los pools, porque un mismo modelo puede estar en varios. |
| Espera por `429` del proveedor | `Retry-After`; si falta, `30 s` | Independiente del circuit breaker. Acepta segundos o fecha HTTP. No acortar una espera indicada por el proveedor. |
| `require_capabilities` | Ninguna adicional | Capacidades obligatorias del pool: `tools`, `vision`, `reasoning`. Además, cada petición añade automáticamente las que necesite (herramientas, imágenes, razonamiento solicitado) y comprueba el tamaño de contexto y de salida. |
| `allowed_regions` | `[]` (sin restricción) | Por ejemplo `["eu"]`. Si tiene valores, solo se usan modelos cuya región declarada esté en la lista. |
| `sticky_per_run` | `true` | Dentro de una ejecución de agente se mantiene el mismo modelo mientras siga siendo válido. Si falla, el sustituto pasa a ser el modelo de esa ejecución. La siguiente ejecución vuelve a elegir desde cero. |
| Cuota del pool (`token_quota`) | Hereda la cuota por defecto de LLM | Reutiliza la cuota existente. Suma el consumo de todas las llamadas hechas a través del pool. |
| `pinned_llm_id` | Ninguno | Fijación administrativa. Usa **solo** ese miembro, para depurar o ante una emergencia. Si no está disponible o no cumple los filtros, devuelve `503`; no cambia a otro. Se quita con «Volver a automático». |
| `mode` | Siempre activo | **No implementar `shadow` en Fase 1.** La simulación de «Probar pool» cubre la comprobación previa sin añadir otro modo de ejecución. |

Los tiempos son propuestas iniciales. Los modelos de razonamiento pueden necesitar más de 45 s; la consola debe permitirlo y mostrar un aviso si el pool exige `reasoning`.

### Datos nuevos en cada modelo real

Hoy el catálogo (`internal/llmcatalog/`) infiere capacidades sobre todo para la interfaz, y no hay un campo de región. Para que los filtros sean fiables, añadir al editor de cada modelo real una sección plegada **«Capacidades y región»**:

- `extra.gm.capabilities`: `tools`, `vision`, `reasoning`. El catálogo puede sugerir valores, pero el administrador los confirma.
- `extra.gm.region`: región declarada por el administrador, p. ej. `eu`. Es una declaración administrativa; Gratia no verifica físicamente dónde procesa el proveedor.
- Contexto y salida: reutilizar `max_input_tokens` y `max_output_tokens`. Si están definidos y la petición los supera, se excluye el modelo.

Si una petición o un pool exige una capacidad o región y el dato del modelo es desconocido, ese modelo se excluye. El editor del pool muestra qué miembros quedarían excluidos y por qué. Un pool sin restricciones, usado para texto simple, funciona sin rellenar estos datos.

### Ejemplo de configuración

```json
{
  "gm": {
    "type": "llm",
    "route": {
      "description": "Chat de producción con respaldo",
      "strategy": "priority",
      "members": [
        { "llm_id": "<uuid-azure>", "enabled": true },
        { "llm_id": "<uuid-openai>", "enabled": true },
        { "llm_id": "<uuid-openrouter>", "enabled": true }
      ],
      "allowed_regions": [],
      "require_capabilities": ["tools"],
      "sticky_per_run": true
    }
  }
}
```

Los campos avanzados omitidos toman el valor por defecto.

## 3. UX / UI en la consola `/admin`

### Build → Models

Pantalla actual: `gratia-frontend/src/pages/admin/build/models.astro`, con pestañas **Models**, **Discover** y **Providers**. La lógica está en `gratia-frontend/public/lib/admin/models/models-main.js`.

**Listado**
- Mantener los pools en la misma tabla. En la columna Type, mostrar la insignia **Pool · 3 modelos**; en Provider, **Gratia**.
- En Status, además de activo/inactivo:
  - 🟢 **3/3 sanos**
  - 🟡 **2/3 degradado**
  - 🔴 **0/3 caído**
- Si está fijado, añadir **Fijado: azure-gpt**.
- Añadir la opción «Pools» al filtro de tipo existente.
- La salud se basa en el tráfico reciente, sin llamadas extra a proveedores. Un modelo que aún no recibió tráfico cuenta como disponible y en el detalle aparece «sin tráfico reciente». Como API y worker son procesos separados, indicar que el estado corresponde al proceso que responde.
- Actualizar el estado al abrir la página y cada 15–30 s solo mientras la página o el diálogo estén visibles.

**Crear y editar**
1. Añadir el botón secundario **+ Nuevo Pool** junto a **+ New model**. Editar o duplicar un pool abre el mismo diálogo de pool.
2. El diálogo pide nombre, descripción, estrategia y miembros. No muestra proveedor, URL base ni credenciales.
3. El selector de miembros solo ofrece modelos reales de chat. Cada fila muestra proveedor, capacidades, región y precio si existe.
4. Reordenar con botones **Subir / Bajar**, que funcionan con teclado y en móvil. No hace falta añadir arrastrar y soltar.
5. El peso solo aparece si la estrategia es **Reparto por porcentaje**.
6. Mostrar un aviso no bloqueante si todos los miembros usan el mismo proveedor: «Todos los modelos dependen del mismo proveedor; una caída de ese proveedor afectaría a todo el pool».
7. Sección **Avanzado**, cerrada por defecto.

La consola actual exige credenciales del proveedor al guardar (`save()` en `models-main.js`) y el backend también (`CreateLLM`). Ambos deben omitir esa comprobación únicamente para pools.

**Estado y pruebas dentro del diálogo**
- Tabla por miembro: **Disponible**, **Apartado por fallos (quedan 18 s)**, **Limitado por 429 (quedan 40 s)**, **En prueba**, **Pausado**, **Deshabilitado** o **Sin cuota**.
- **Probar pool:** simulación sin coste. Permite indicar si la petición usa herramientas o imágenes y marcar miembros como «simular fallo». Muestra el orden resultante y por qué se descartó cada modelo. No modifica el estado real del pool.
- Para una prueba real, reutilizar el panel **Try** existente (`models-try.js`), avisando de que consume tokens, y mostrar en la consola qué modelo respondió.

**API:** reutilizar `/api/v1/llm`. Para el listado, incluir un resumen de salud por pool y por miembro en la respuesta de `GET /api/v1/llm`, evitando una petición por fila. Añadir solo `POST /api/v1/llm/{id}/pool-test` (`llms.update`) para la simulación.

Al mostrar el estado, leer `CircuitBreaker.State()`; no llamar a `Allow()`, porque esa función reserva la única llamada de prueba cuando el circuito está recuperándose.

### Build → Agents

- En `agents/edit.astro`, el desplegable **LLM** muestra hoy `nombre — proveedor`. Mantener el mismo desplegable y mostrar `pool-prod-chat — Pool · 3 modelos`, agrupando con dos `<optgroup>`: **Pools** y **Modelos**.
- El agente guarda el mismo `llmId`; no cambia nada más en su configuración.
- En la estimación de coste por ejecución, mostrar «Depende del modelo que responda», en lugar de un coste vacío.
- Ocultar los pools de los selectores donde no se admiten: embeddings de conocimiento, extracción y jueces de evaluación.

### Operate → Runs

En el diálogo de detalle (`RunTraceDialog.astro`), añadir una sección **Modelos** después de **Overview**:

> `pool-prod-chat` → `openai-gpt` · 2 intentos  
> 1. `azure-gpt` — 503 — 0,4 s  
> 2. `openai-gpt` — correcto — 2,1 s

- Mostrar pool solicitado, modelo real, intentos, motivo de cada salto (`429`, `503`, `timeout`, red, cuota del modelo) y modelos omitidos antes de llamar.
- Los datos salen de `usage_log`, enlazado por `run_id`, y se añaden a `GET /api/v1/agent-runs/{id}/trace`.
- Para llamadas directas a la API, mostrar lo mismo en **Recent API requests** del diálogo de edición del pool, consultando por `metadata.route_id`.

### Operate → Metrics

- Mantener **Costs (USD)** y **Top LLMs** imputados al modelo real.
- Añadir una tabla **Pools** debajo de Costs, ampliando `GET /api/v1/metrics/costs` con una dimensión `by_pool`: pool, llamadas, llamadas con cambio de modelo, tasa de fallback, llamadas fallidas, tokens y coste real.
- **Tasa de fallback** = llamadas en las que se omitió o falló un candidato por disponibilidad y se usó otro ÷ llamadas totales del pool. Contar llamadas lógicas, no filas de consumo.
- Conservar la indicación actual de peticiones sin precio.

### Borrado y deshabilitado

Hoy `DeleteLLM` bloquea con `409` si el modelo lo usan agentes o colecciones de conocimiento. `GET /api/v1/llm/{id}/references` alimenta esa información.

- **Borrar un modelo miembro:** bloquear siempre con `409`, aunque queden otros miembros, porque la referencia está en JSON y quedaría rota. Mensaje: «No se puede borrar: lo usan los pools pool-prod-chat y pool-eu. Quítalo primero de esos pools». Incluir también pools deshabilitados.
- **Borrar un pool:** aplicar el bloqueo existente si lo usan agentes.
- **Deshabilitar un miembro:** mostrar confirmación con `window.gmConfirm`: «Este modelo pertenece a pool-prod-chat». Si es el último disponible: «pool-prod-chat dejará de responder». Permitir continuar, porque deshabilitar es una medida útil durante un incidente. Aplicarlo tanto al interruptor del listado como al formulario de edición.
- Aplicar el mismo aviso al deshabilitar un proveedor completo en **Providers**.
- Impedir cambiar el tipo de un modelo miembro para que deje de ser un modelo de chat.
- Extender `/references`, `can_delete` del listado y el borrado múltiple. La UI actual de borrado (`doDelete()`) no muestra el error del servidor; mostrar el mensaje `409`.
- Cubrir también las herramientas de plataforma (`internal/tools/platform/manage_llms.go`): su borrado admite `force=true`. Para miembros de un pool, ni siquiera `force` debe permitir el borrado.

## 4. Seguridad y gobernanza

**Permisos y auditoría**
- Usar los permisos actuales: `llms.read`, `llms.create`, `llms.update` y `llms.delete`. Fijar y desfijar requiere `llms.update`.
- Según la migración `00071`, estos permisos de escritura los tienen `superadmin`, `admin` y `developer`; `analyst` y `readonly` solo leen. Por tanto, «solo admin» significa aquí quien pueda editar LLMs.
- Registrar en `gratia.audit_events` (el nombre real de la tabla) mediante `audit.Record`, con el antes y el después en `Detail`: creación, edición, activación/desactivación, borrado, fijación, desfijación e importación. Incluir también los cambios de región y capacidades de los modelos reales.
- Hoy `SetLLMEnabled` no registra auditoría; añadirla al menos para pools y sus miembros.

**Filtros obligatorios**
- Se aplican al elegir y **otra vez antes de cada intento**. Ningún fallback, afinidad ni fijación puede saltárselos.
- Si no queda ningún modelo válido: `503` con código `pool_unavailable` y mensaje «No hay ningún modelo disponible para este pool». No usar un modelo fuera del pool.
- Pool deshabilitado: mantener el error actual de modelo deshabilitado.
- Si falla la lectura de configuración o de cuotas en PostgreSQL, detener la llamada; no continuar sin comprobar.

**Permisos de uso**
- Mantener los controles actuales de acceso a agentes y las restricciones de canales (`enforceChannelAgentModel`): una clave de canal no puede llamar directamente a un pool.
- No encontré una ACL individual por LLM; el acceso directo se resuelve en `resolveChatTarget`. Quien crea el pool autoriza el uso de sus miembros a través de ese pool. Si en el futuro se añaden permisos por modelo, deberán filtrar también cada candidato.
- Rechazar en peticiones a pools los campos del cliente que puedan cambiar el destino, como `fallbacks`, `models` o `provider`. Bifrost admite `fallbacks` en la petición, y los proxies actuales reenvían el cuerpo recibido. Revisar también que los proveedores del pool no tengan fallbacks configurados en Bifrost que salten los filtros de Gratia.

**Cuotas**
- Cuota de usuario, de agente, presupuesto de la ejecución o cuota global del propio pool agotada → **detener inmediatamente, sin fallback**.
- Cuota de un modelo candidato agotada → omitir ese candidato y probar el siguiente.
- **Diferencia con el código actual:** las cuotas internas de Gratia devuelven hoy **HTTP 403** con `token_quota_exceeded` (`internal/handlers/token_quota.go`). Recomiendo conservar ese 403 para no romper clientes existentes. Lo esencial es que nunca provoque un cambio de modelo. El `429` queda para los límites que devuelven los proveedores.
- La cuota del pool debe sumar `usage_log` por `metadata.route_id`, porque el consumo se guarda en los modelos reales. De lo contrario, el pool siempre parecería tener consumo cero, incluso con la cuota por defecto de LLM.
- Antes de cada intento adicional, volver a comprobar las cuotas del usuario y del agente.

**Validación**
- Validar en el servidor: mínimo 2 miembros, sin duplicados, miembros existentes, solo chat, sin pools dentro de pools (incluido él mismo), estrategia conocida, pesos positivos, tiempos válidos y fijación a un miembro activo.
- Rechazar campos desconocidos dentro de `route`, para detectar errores de escritura.
- Evitar carreras entre crear un pool y borrar uno de sus miembros bloqueando las filas implicadas en una transacción.

**Privacidad**
- En `/v1/chat/completions` y `/v1/responses`, devolver el nombre del pool en `model`, tanto en JSON como en cada evento de streaming. Reutilizar `rewriteCompletionModelID` y `newUpstreamModelRewriter` de `chat_agent_tools_passthrough.go`; para Responses hay que reescribir también `response.model`.
- El reescritor SSE actual envía sin cambios un evento de más de 256 KiB. Para pools, cerrar con error en ese caso en lugar de reenviar el contenido original.
- No copiar todas las cabeceras del proveedor, como hacen hoy varios proxies: devolver solo `Content-Type` y las cabeceras necesarias. Sanitizar también errores y campos como `provider` o `system_fingerprint` si identifican el despliegue.
- Guardar el detalle interno en `usage_log` y trazas. No añadir cabeceras de depuración a la API pública.
- La traza de una ejecución la puede leer su propio usuario. Mostrar el modelo real y los intentos solo a quien tenga `llms.read`; al resto, únicamente el pool y si hubo un cambio.
- Esto oculta la elección del pool. Los modelos reales habilitados siguen apareciendo por separado en `/v1/models`, como hasta ahora.

**Sin secretos**
- Un pool no guarda claves API ni URL base; rechazar esos campos al crearlo. Cada miembro usa las credenciales de su proveedor.
- Exportar miembros por nombre lógico, nunca por UUID.

## 5. Buenas prácticas técnicas y riesgos del código actual

### Circuit breaker compartido
- `internal/llmgateway/bifrost.go` usa un único `sharedBreaker` para Bifrost (5 fallos, 30 s). Cualquier `5xx` cuenta como fallo. Si Azure falla cinco veces, Gratia puede bloquear también a OpenAI aunque OpenAI esté sano, y el respaldo del pool fallaría.
- Crear un breaker por **modelo real**, compartido entre los pools que lo usan. Reservar el breaker global para fallos de conexión con el propio Bifrost.
- Aplicar esta separación también a las llamadas directas a modelos normales a través de Bifrost; si no, ese tráfico puede seguir abriendo el breaker global. Es el cambio con más impacto sobre el comportamiento existente y debe tener sus propios tests.
- Los proveedores directos, como OpenRouter, ya usan un breaker deshabilitado; con pools pasan a tener su breaker por modelo.
- Una cancelación del cliente no cuenta como fallo. Un `429` activa solo su propia espera.
- Estado en memoria por proceso, protegido con mutex. Es suficiente para empezar y no requiere Redis. Documentarlo como límite si se despliegan varias réplicas.

### Tiempos y reintentos
- `executeHTTP` reintenta errores de transporte con un máximo de 90 s. En llamadas de pool, hacer **un solo intento por candidato** y dejar que el pool decida el siguiente. Mantener el comportamiento actual para modelos normales.
- El límite total debe incluir la espera del semáforo global de concurrencia. Si se agota la capacidad global de Gratia, no marcar como caído al modelo.
- Recomendar `max_retries: 0` en los proveedores de Bifrost usados por pools (es su valor por defecto en v2.1.1), para no acumular reintentos.

### Errores tipados
- `BifrostClient.ChatCompletions` convierte los errores HTTP en texto con `fmt.Errorf`. Añadir un error con `StatusCode` y `RetryAfter`, conservando el mensaje y permitiendo `errors.As`.
- Clasificar por tipo, nunca buscando texto en el mensaje. Hacer lo mismo en los proxies de los handlers.

### Streaming
- Solo cambiar de modelo **antes de enviar contenido al cliente**. Retener los eventos iniciales (rol, keep-alive, `response.created`) con un límite pequeño, por ejemplo 64 KiB. Si antes del primer contenido llega un error recuperable, descartar ese inicio y probar otro modelo.
- Una vez enviado texto, razonamiento o una llamada a herramienta, si se corta: emitir un evento de error y cerrar. No mezclar respuestas de dos modelos.
- El cambio de modelo ocurre dentro de una sola llamada al LLM. No repetir herramientas del agente que ya se ejecutaron.
- Registrar el consumo parcial conocido aunque el cliente cancele, usando un contexto que no se cancele, como ya hace `agentrun/usage.go`.
- Situación actual desigual:
  - `BifrostClient.ChatCompletions` lee toda la respuesta antes de devolverla, también para agentes.
  - `/v1/chat/completions` directo también almacena el stream completo.
  - `/v1/responses` y el streaming de agentes con herramientas sí reenvían progresivamente.
  - No es necesario rediseñar todo esto en Fase 1; aplicar la misma regla en cada camino. Medir `fastest` con la latencia total en los caminos que almacenan la respuesta.

### Contexto y cancelación en proxies
- `bifrostAPI` (`internal/handlers/bifrost_client.go`) crea la petición con `http.NewRequest`, sin el contexto del cliente. Para pools, usar una variante con contexto y timeout, de modo que cancelar o agotar el tiempo corte la llamada.

### FinOps
- `usage_log.llm_id` = **modelo real**. `RecordUsageLog` calcula el coste con ese modelo; si está vacío, usa el LLM del agente (`GetUsagePricingContext`).
- Guardar en `metadata`: `route_id`, `requested_model`, `resolved_model`, `route_reason`, `call_id` e `attempts`. Conservar también `model_requested` en los caminos donde ya se escribe.
- `UsageAccumulator` solo suma tokens de toda la ejecución. Añadirle una lista de llamadas por modelo real y dividir el registro final en varias filas cuando intervenga un pool. Proteger esa lista para subagentes concurrentes.
- Cubrir todos los escritores afectados: `handlers/usage_log.go`, `handlers/responses_usage.go`, `handlers/chat_session_run.go` y `agentrun/usage.go`.
- No duplicar consumo: sustituir el registro agregado solo en las ejecuciones que usaron pools.
- Si un intento fallido informa tokens, registrarlos en ese modelo. Si no informa nada, guardar el intento en la metadata y marcar el consumo como desconocido; no inventar un coste.
- Registrar también las llamadas que terminan fallando tras varios intentos, para que las métricas de errores sean correctas. Hoy algunos caminos retornan antes de escribir el consumo.
- Persistir el consumo de agentes incluso si la ejecución falla después de haber consumido tokens.

### Puntos de entrada

| Entrada | Acción en Fase 1 |
|---|---|
| Agentes (`internal/agentrun/chatmodel.go`) | Crear el modelo de pool desde `BuildChatModelWithReasoning`. Conservar su estado al copiar el modelo con `WithTools`, que hoy construye una copia campo por campo. |
| `/v1/chat/completions` | Adaptar streaming y no streaming. Omitir la comprobación de clave del propio pool. |
| Agentes con herramientas en passthrough (`chat_agent_tools_passthrough.go`) | Adaptar ambos modos. El streaming actual siempre llama a Bifrost; para pools usar la resolución que también admite proveedores directos. |
| `/v1/responses` | Adaptar JSON y streaming. Hoy siempre reenvía a Bifrost: excluir miembros directos en este endpoint y mostrarlo en la simulación. |
| Panel Try / playground (`chat_session_run.go`) | Adaptar esta llamada y su registro de consumo. No usar para pools su llamada directa adicional de imágenes, que saltaría los filtros. |
| Embeddings | Rechazar. Ya se exige tipo embeddings en `internal/embedding/resolve.go`; mantener un mensaje claro. |
| Jueces de evaluación | Rechazar pools, para que las evaluaciones sean reproducibles. `ResolveJudgeChatModel` hoy devuelve `nil` ante error; añadir validación al guardar la configuración del juez. |
| Otros: extracción, OCR, jobs, sandboxes | Rechazar con error claro en Fase 1. |

**Fallo seguro por defecto:** `ResolveLLMUpstreamRoute` envía a Bifrost cualquier LLM cuyo proveedor no exista en `llm_providers`. Hacer que ese resolvedor devuelva un error explícito si recibe un pool. Solo los puntos de entrada adaptados resolverán pools antes de llegar ahí. Así ningún consumidor olvidado enviará `gratia/<pool>` a Bifrost.

**Responses con estado:** `previous_response_id` depende del proveedor que guardó la respuesta, y `GET /v1/responses/{id}` devuelve la respuesta almacenada del proveedor. En Fase 1, admitir en pools solo peticiones Responses sin estado: rechazar `previous_response_id` y `conversation` con `400`, y enviar `store: false`. El cliente puede reenviar el historial completo. Esto evita cambiar de proveedor a mitad de una conversación almacenada y evita filtrar el modelo real al recuperar la respuesta.

**Compatibilidad entre modelos:** recomendar agrupar modelos equivalentes. Algunos proveedores adjuntan datos propios de razonamiento o firmas a las llamadas de herramientas. La afinidad por ejecución reduce el problema; incluir en las pruebas un cambio de modelo después de una llamada a herramienta.

### Sincronización y edición
- `providerSpecFromLLM` ya excluye `gm` y el antiguo `sofia` de lo que envía a Bifrost. Eso protege los metadatos, pero **no** impide sincronizar la fila completa.
- Excluir los pools de `Sync`, `AfterUpdate` y `AfterDelete` en `syncer.go`, de `SyncLLM` y de la sincronización por lotes (`llm_sync_batch.go`), que usa el worker de reconciliación. Excluirlos también del estado de sincronización y de la prueba de conexión.
- `buildLLMExtraJSON` conserva `extra` si la edición no lo envía, como hace la consola actual. Pero la fusión es superficial: si una petición envía un `gm` sin `route`, se pierde la configuración del pool. Hacer fusión de segundo nivel para `gm` o preservar explícitamente `route`, y validar el resultado final. Aplicar lo mismo a `buildPlatformLLMExtra`.
- Para reducir alcance, las herramientas de plataforma pueden rechazar la creación o edición de pools con el mensaje «Gestiona los pools desde Build → Models o /api/v1/llm», manteniendo la protección de borrado.

### Rollback
- Una versión anterior de Gratia no entiende los pools. Antes de volver a una versión anterior, reasignar los agentes que usen pools a modelos reales y deshabilitar los pools.

## 6. Plan de implementación mínimo (Ponytail)

Sin dependencias nuevas, sin tablas nuevas y sin cambios obligatorios en Bifrost.

1. **Backend core**
   - Definir y validar `extra.gm.route`; adaptar CRUD, sincronización, borrado y auditoría.
   - Implementar filtros, cuatro estrategias, breakers por modelo, esperas por `429` y errores tipados.
   - Tests: validación, filtros, estrategias, recuperación del breaker y exclusión de sincronización.
2. **Integración en puntos de entrada y consumo**
   - Conectar agentes, Chat Completions, passthrough de herramientas, Responses y playground.
   - Cuotas del pool, streaming y registro de consumo por modelo real.
   - Rechazo explícito en los consumidores no admitidos.
   - Tests con proveedores simulados: `429`/`503`/timeout, sin fallback tras iniciar el stream, cuota de usuario, región y coste correcto cuando un agente cambia de modelo.
3. **UI + observabilidad**
   - Diálogo y listado en Models, capacidades y región del modelo real, selector de agentes, avisos de borrado, Runs y Metrics.
   - Reconstruir la UI embebida con `make frontend-embed`.
4. **Import/Export + verificación final**
   - Adaptar `internal/configbundle/` como se describe abajo.
   - Ejecutar `make test`, `make test-race` y `make lint`, más una prueba E2E de creación, uso y simulación de fallo.
   - Publicar como versión minor con CHANGELOG. Desplegar solo cuando se apruebe; empezar asignando el pool a un agente de prueba.

### Cambios exactos en import/export

- **`export.go` → `loadLLMs`:** hoy copia `extra` tal cual. Para pools, sustituir cada `members[].llm_id` por `members[].llm` con el nombre del modelo. No exportar la fijación administrativa ni el estado de salud.
- **`scope.go` → `expandDependencies`:** después de añadir los LLM de agentes y conocimiento, recorrer los pools seleccionados y añadir sus miembros. Así, exportar un agente incluye su pool y los modelos del pool. Si el usuario exporta sin dependencias, respetar esa elección; la importación exigirá que los miembros existan en destino.
- **`apply_llm.go`:** importar primero todos los modelos reales y después los pools, en la misma función. Resolver nombres con `GetLLMByName` y guardar los UUID de destino.
- **`plan.go`:** validar también en `dry_run`, considerando tanto los modelos del bundle como los existentes en destino. Si falta un miembro o es incompatible, **bloquear la importación antes de escribir**. No omitir miembros silenciosamente.
- Reutilizar la misma validación que la API, incluida la prohibición de convertir un modelo real en pool o viceversa, y comprobar que cambiar el tipo de un modelo importado no invalide pools existentes.
- Al actualizar un pool existente, conservar la fijación del destino solo si ese miembro sigue en el pool; si no, quitarla y avisar.
- Rechazar secretos dentro de la configuración del pool en cualquier modo de exportación/importación.
- Las capacidades y regiones de los modelos reales viajan dentro de su `extra`.
- Auditar la importación de pools.

Ejemplo exportado:

```yaml
name: pool-prod-chat
provider: gratia
model_name: pool-prod-chat
enabled: true
extra:
  gm:
    type: llm
    route:
      strategy: priority
      members:
        - llm: azure-gpt
          enabled: true
        - llm: openai-gpt
          enabled: true
```

## TODO — Fase 2 (no implementar ahora)

- [ ] Estrategia `llm_router`: un modelo rápido Sistema 1 elige entre los miembros que ya superaron los filtros, con timeout corto y vuelta a `priority` si falla.
- [ ] Alternativa o complemento: clasificación semántica con reglas o embeddings en pgvector.
- [ ] Evaluaciones offline con `evalrunner`, comparando calidad, coste y latencia frente a la Fase 1.
- [ ] Valorar entonces un modo shadow.
- [ ] Añadirlo sobre el mismo objeto `extra.gm.route`, sin migrar los pools existentes. Los pools de Fase 1 siguen funcionando igual.


## Implementación Fase 1 (v0.39.0) — Detalles adicionales cerrados

### Mismo modelo con distintos `reasoning_effort`
- Cada miembro en `extra.gm.route.members[]` acepta `reasoning_effort` opcional (`""` hereda, o `none`, `minimal`, `low`, `medium`, `high`, `xhigh`).
- Unicidad por par `(llm_id, reasoning_effort)`: permite repetir el mismo `llm_id` con niveles distintos (p. ej. `gpt-5` en `none` y `gpt-5` en `high`), bloqueando duplicados exactos.
- Circuit breaker y cooldown `429 Retry-After` se rastrean por `llm_id` real (un 429/503 afecta al despliegue subyacente), mientras la latencia Peak EWMA se rastrea por `(llm_id, reasoning_effort)` para que `fastest` distinga perfiles rápidos vs razonadores del mismo modelo.
- Cuando un miembro aplica override de `reasoning_effort`, se registra en `usage_log.metadata.reasoning_effort`.

### Auditoría de OCR y LLMs de ingesta
- **OCR de documentos e imágenes (`knowledgesvc/extract.go`, `extraction/ocr_bifrost.go`):** cuando `extraction_ocr_llm_id` apunta a un Model Pool, las llamadas multimodales se ejecutan vía `llmgateway.ExecutePoolChatRequest` exigiendo automáticamente la capacidad `vision` y registrando el `llm_id` real en `usage_log`.
- **Knowledge DI / descubrimiento y extracción de entidades (`jobs/llm_route_client.go`, `jobs/entity_extraction_model.go`):** `LLMClientForUUID` ejecuta pools con failover y logging FinOps del modelo real; `resolveEntityExtractionModel` resuelve el mejor miembro sano del pool y omite pools en el escaneo de fallback hacia Bifrost plano.
- **FinOps de OCR e ingesta (0.39.2):** `usage_log` registra `user_id` (usuario de la llamada, propietario del conocimiento o administrador habilitado), `operation=chat`, `source=raw` y `status_code=200`; `metadata.source` distingue `ocr` y `knowledge_di`.
- **Rutas no-chat bloqueadas explícitamente:** embeddings (`embedder_route.go`), jueces de evaluación (`eval/judge_llm.go`) y modelos `decisions` (`decisions.go`) rechazan Model Pools de forma explícita.


---

## Fase 2 — Estrategia `auto` (Enrutado inteligente ligero / Sistema 1)

Implementada en **v0.48.0** sin migraciones de base de datos, ampliando `extra.gm.route`.

### Configuración
- `strategy: "auto"`: añade un enrutador ligero por consulta sobre los miembros del pool.
- `selector_llm_id`: UUID de un LLM rápido/económico ya registrado (nunca un pool, ni embeddings, ni `decisions`, ni el propio pool). En `configbundle` se exporta/importa de forma portable como `selector_llm` (nombre lógico) y se incluye automáticamente en la expansión de dependencias.
- `selector_timeout_ms`: timeout estricto en milisegundos (por defecto `800`, rango `100..10000`).
- `members[].description`: etiqueta/descripción corta (hasta 200 caracteres) que explica para qué sirve cada miembro (p. ej. *"Preguntas simples y FAQs"* vs *"SQL complejo, análisis y código"*).

### Orden de ejecución y resiliencia
1. **Filtros duros primero (código, fail-closed):** habilitado, pin de admin, región permitida, capacidades requeridas (`tools`, `vision`, `reasoning`), límites de tokens, salud/circuit breaker y cuota del modelo. Las cuotas de usuario/agente nunca disparan fallback.
2. **Cortocircuito:** si solo queda 1 candidato válido (o si aplica `sticky_per_run` dentro del mismo run de agente), **no se llama al selector**.
3. **Llamada al selector (Sistema 1):** reutiliza `ResolveLLMUpstreamRoute` y el cliente LLM existente. Solo recibe el último mensaje de usuario truncado a 500 caracteres (sin prompts de sistema, herramientas ni secretos) y la lista numerada de candidatos elegibles con sus descripciones.
4. **Fallback sin frenar al usuario:** si el selector vence el timeout (800 ms por defecto), devuelve error o responde fuera de rango/JSON inválido, se cae inmediatamente al orden de prioridad y sigue aplicando el failover normal del pool entre los restantes candidatos.

### Trazabilidad y FinOps
- La decisión del selector (`chosen_llm_id`, `chosen_model`, `reason`, `latency_ms`, `fallback`, `fallback_reason`, tokens del selector) se adjunta en `usage_log.metadata.route_selector` de la respuesta principal.
- La respuesta principal sigue registrando su `llm_id` y coste en el **modelo real** que respondió.
- El coste propio de la llamada al selector se registra en una fila independiente de `usage_log` con el `llm_id` del selector (`operation = 'chat'`, `source = 'raw'`, `metadata.role = 'pool_selector'`), sin contaminar el contador de tokens de la respuesta principal.

### Consola y prueba en vivo
- En **Build → Models**, el editor de Model Pool ofrece la estrategia `auto`, selector de LLM, timeout en ms y descripción por miembro.
- El panel **Probar pool** (`POST /api/v1/llm/{id}/pool/simulate`) acepta una pregunta de prueba (`query`) y muestra qué modelo eligió el selector, el motivo breve, la latencia y si hubo fallback.

### Medición con Evals: comparar un pool `auto` frente a un modelo fijo
1. Crea un Model Pool con `strategy: "auto"` (p. ej. `pool-auto-chat` con un modelo ligero y uno potente, más un selector rápido).
2. En **Operate → Eval Suites**, crea dos suites sobre el **mismo dataset y versión fijada** (`pinned_dataset_version_id`) y con el **mismo juez fijo** (los jueces no pueden ser pools; la API y la UI los rechazan):
   - **Suite A (baseline fijo):** `target_kind: "agent"` (o `"llm"`) apuntando al modelo fijo (p. ej. `gpt-5-mini` o `gpt-5`).
   - **Suite B (pool `auto`):** mismo agente con **Model / Pool override** (`target_overrides.llm_id`) apuntando a `pool-auto-chat` (o `target_kind: "llm"` con `target_llm_id` = `pool-auto-chat`).
3. Ejecuta ambas suites y compara en los resultados de eval y en FinOps (`usage_log`):
   - **Calidad:** tasa de aprobados (`pass_rate`) y adherencia media.
   - **Coste real:** suma de `cost_estimate` del modelo real + filas `metadata->>'role' = 'pool_selector'`.
   - **Latencia y distribución:** `latency_ms` y reparto de `resolved_model` / `route_selector.fallback` en `usage_log.metadata`.
