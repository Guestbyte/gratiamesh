# PLAN_FIRST_RUN_WIZARD.md — Wizard de primer arranque

> **Estado:** propuesta. No hay cambio de runtime hasta que se acepte.
> **Relación:** [`PLAN_ADOPTION_ONE_COMMAND.md`](PLAN_ADOPTION_ONE_COMMAND.md) (F4), [`PLATFORM_ASSISTANT.md`](PLATFORM_ASSISTANT.md), [`CONFIG_IMPORT_EXPORT_PLAN.md`](CONFIG_IMPORT_EXPORT_PLAN.md).
> **Secretos de arranque:** `JWT_SECRET`, `GRATIA_DATA_KEY`, `AI_MEMORY_TOKEN_PEPPER`, `AI_MEMORY_ROOT_TOKEN` y `GRATIA_MCP_PUBLISH_KEY` siguen fuera de este wizard. Viven en el secreto de plataforma (Compose y Kubernetes con los mismos nombres). Una propuesta hermana los detalla; este documento no los mueve a la UI.

## 1. Veredicto

El asistente **sí puede conducir** al admin hasta la configuración mínima de uso, y **no puede conducir** la puerta que lo enciende.

`platformassist.Ensure` crea `gratia-assistant` en cada arranque. Si no hay ningún LLM, `llm_id` queda vacío y el agente no tiene modelo con el que hablar. Pedirle que pida la contraseña, la API key o el probe es un círculo: esas tres cosas son las que le dan voz.

La primera visita de un superadmin en una base nueva tiene dos tramos:

1. **Puerta determinista** (formulario en `/v2/setup`). Contraseña de la sesión y proveedor + modelo de chat con probe correcto. Al terminar, el formulario asigna ese LLM a `gratia-assistant`.
2. **Entrevista** (el propio asistente, con `confirm=true` en cada escritura). Pregunta para qué se va a usar Gratia y aplica solo lo opcional que ya tiene tools.

Quien postpone el modelo entra en la consola con el asistente mudo y un aviso. La entrevista espera a que el probe tenga éxito.

## 2. Qué pide cada tramo

| Paso | Quién | Obligatorio | Superficie que ya existe |
|------|--------|-------------|--------------------------|
| Cambiar la contraseña de quien ha entrado (`root` en una instalación nueva) | Formulario | Sí. No se puede cerrar sin hacerla | `PATCH /api/v1/users/me` (`handlers.PatchCurrentUser`). `root` ya es `superadmin` (migración `00071`) |
| Crear otro superadmin | Formulario, bloque opcional, o más tarde el asistente | No | `POST /api/v1/users`. El asistente: `gm_create_user` + `confirm=true` |
| Borrar el usuario semilla `root` | Nadie en este wizard | No ocurre | `gm_delete_user` rechaza `root` sin `force=true`. Forzarlo aquí deja la instancia sin la cuenta con la que se entró |
| Proveedor + API key | Formulario, campo de contraseña | Sí para encender al asistente. Se puede aplazar, y entonces el asistente no habla | Alta de `llm_providers`. La key se sella en la base como el resto de credenciales de proveedor. El probe ya no acepta `api_key` en el body (`LLMTestConnectionRequest`) |
| Modelo de chat + probe | Formulario | Sí para encender al asistente | `POST /api/v1/llm/test-connection` y `POST /api/v1/llm/providers/{id}/test` (`ProbeLLM` vía Bifrost). Permiso `llms.update` |
| Asignar ese LLM a `gratia-assistant` | El formulario, al probe OK | Sí, es el acto que enciende la entrevista | Update del agente por `indicator`. `Ensure` no pisa un `llm_id` ya puesto |
| Idioma, primer uso, si habrá más gente, si hace falta una colección vacía | Asistente | No. Guion fijo, no inventado en cada respuesta | Preferencias `locale` (`en`/`es`) en el mismo PATCH de perfil. Knowledge: `gm_create_knowledge` + `confirm=true` |
| Activar la memoria de agentes (URL e interruptor) | Formulario opcional, en la puerta | No | `PATCH` de settings de memoria. Hoy no hay tool `gm_*` de `memory_config`, así que el asistente no puede pulsar ese interruptor |
| Importar un dataset o lanzar un eval | Asistente señala la UI; lanza run solo si ya hay suite | No | `gm_start_eval_suite_run` + `confirm=true` cuando la suite existe |
| `JWT_SECRET`, `GRATIA_DATA_KEY`, pepper, token raíz de ai-memory, `GRATIA_MCP_PUBLISH_KEY`, TLS, cookie secure, dominio público | Instalador | Fuera del wizard | Secreto de plataforma y Caddy/Compose. El paso 3 de F4 en el plan de adopción, que metía `JWT_SECRET` en `/v2/setup`, queda retirado |

La API key no viaja en un mensaje de chat. El transcript del asistente no es un almacén de secretos.

## 3. Por qué el asistente llega tarde y aun así conduce

Sin modelo, las tools `gm_*` no tienen quién las llame. Con modelo, el asistente ya es un agente normal con `gratia-platform-read` y `gratia-platform-write`. Las escrituras exigen sesión admin y `confirm=true`. Eso encaja con la entrevista: el admin confirma cada alta en el diálogo de la app (`gmConfirm`), y el asistente no aplica configuración a ciegas.

Guion de la primera conversación, añadido al prompt solo mientras `setup_completed_at` es nulo y el probe ya pasó:

1. Idioma de la consola (`es` o `en`).
2. Primer uso: chat con documentos, evaluar agentes, o recorrer la consola.
3. Si otras personas van a entrar. Si sí, ofrece un usuario con rol y no toca `root`.
4. Si quiere una colección de knowledge vacía ahora.
5. Si eligió eval, enlace a importar dataset y, si ya hay suite, ofrece el run de ejemplo.

Lo que el asistente aplica en ese guion es la configuración mínima **deseada**. La configuración mínima **para que Gratia responda** (contraseña distinta de `root` y un chat model que Bifrost alcanza) ya quedó hecha en la puerta.

Hueco real: no existe una action de probe de LLM ni una action de `memory_config`. Meter el probe en una tool obligaría a pasar la API key por el modelo, o a probar un proveedor ya guardado después de que el asistente ya habla. La puerta cubre el primer probe. Una tool de probe posterior puede esperar. El interruptor de memoria, si se quiere en la entrevista y no en el formulario, es una action nueva (`memory.settings.update`, admin + `confirm=true`) que solo escribe `enabled` y `backend_url`. El token y el pepper no entran en esa action.

## 4. Cuándo aparece

Columna nueva en el singleton `gratia.app_settings`:

- `setup_completed_at timestamptz` nulo = wizard pendiente.
- `setup_intent jsonb` con el resultado de la entrevista (`locale`, `goal`, `more_users`, `knowledge`). Vacío hasta que el asistente termina o el admin dice que ya está.

La migración `00108` **no** rellena la columna en una base nueva. La rellena con `now()` solo si la base ya estaba en uso, para que el VPS y cualquier instalación actual no caigan en el wizard al actualizar:

- el hash de `root` ya no es el de la semilla `00001`, o
- existe alguna fila en `gratia.llm_providers` o `gratia.llms`, o
- existe algún usuario con email distinto de `root`.

Una base recién migrada, con solo `root` / `root` y cero modelos, deja el timestamp nulo.

En cada request de consola, con sesión de superadmin y timestamp nulo, la UI va a `/v2/setup`. Otra sesión no ve el wizard. `Ensure` sigue creando el asistente mudo; no marca el setup como hecho.

`APP_ENV=production|prod` sigue abortando el arranque si la contraseña de `root` sigue siendo `root` (`server.go`, `auth.DefaultAdminPasswordStillSet`). El wizard corre mientras el proceso puede arrancar (try y dev, `APP_ENV` vacío o `development`). El orden queda: puerta en el primer login, después se puede pasar a `production`. Cambiar el `FATAL` para “arrancar igual y redirigir” dejaría `root`/`root` servido en producción hasta que alguien envíe el formulario. Este plan no toca ese fatal.

Try hoy entra con `root`/`root` porque no pone `APP_ENV=production`. El wizard es lo que cierra esa puerta en la primera visita, sin exigir el fatal de producción.

Aplazar el modelo guarda `setup_deferred_at` y abre la consola. `setup_completed_at` se escribe cuando la contraseña ya no es `root` y, o el probe asignó el LLM, o el admin aplazó el modelo a propósito. Con aplazamiento, un aviso en la consola sigue hasta el primer probe correcto. La entrevista no empieza antes.

## 5. Docker, Kubernetes, backup

El estado del wizard es una fila de Postgres. Compose y el chart no ganan una variable `GRATIA_SETUP_DONE`. Los dos entornos leen la misma columna.

| Qué | ¿Viaja al otro entorno? |
|-----|-------------------------|
| `setup_completed_at`, `setup_intent` | Sí, como configuración de producto, dentro del bundle |
| Nombre del modelo y del proveedor | Sí, modo A o C del bundle |
| API key del proveedor | Modo A la omite. Modo C la lleva cifrada con la passphrase de export, no con la data key de arranque |
| Contraseñas de usuario | No. El bundle de definiciones no lleva usuarios |
| JWT, data key, pepper, token raíz, MCP publish key | No. Van con el secreto de plataforma y, el pepper y el token, con el volumen de ai-memory |

Restaurar un clon de desastre es secreto de plataforma de la misma generación + dump + volumen de ai-memory + Seaweed. El wizard no se repite si `setup_completed_at` viene en el dump. Una base vacía en otro sitio vuelve a mostrar el wizard y genera su propio secreto de plataforma en el instalador.

## 6. Corte si se acepta

No se implementa en este documento.

| Ítem | Complejidad | Cambio | Riesgo | Superficie | Verificación |
|------|-------------|--------|--------|------------|--------------|
| Columna `setup_completed_at` + `setup_intent` y backfill de bases ya usadas | S | ~40 LOC SQL | bajo | `migrations/00108_*.sql` | migración arriba/abajo; base con LLM no muestra wizard; base semilla sí |
| `GET/PATCH /api/v1/setup` (estado, aplazar, marcar completo) | M | ~200 LOC | medio | `handlers/`, `routes` | test del backfill y de “password sigue siendo root” |
| Página `/v2/setup`: contraseña, proveedor, modelo, probe, asignar `gratia-assistant` | L | ~500 LOC frontend | medio | `gratia-frontend/src/pages/v2/setup`, `make frontend-embed` | E2E `e2e/setup-wizard.spec.ts`: root/root → password → probe mock → asistente con `llm_id` |
| Aviso de modelo aplazado y guion de primera conversación | M | ~150 LOC | bajo | prompt del asistente solo con setup abierto | el asistente no aparece en el transcript antes del probe |
| Action `memory.settings.update` (enabled + URL) | S | ~80 LOC | bajo | `internal/tools/platform/` | unit: rechaza token y pepper; exige `confirm` |
| Retirar `JWT_SECRET` del paso 3 de F4 | S | docs | bajo | `PLAN_ADOPTION_ONE_COMMAND.md` | el plan de adopción ya apunta aquí |

Fuera de este corte: rotar secretos de plataforma, tool de probe que reciba una API key, borrar `root`, preguntar TLS o dominio.

## 7. Decisión

Aceptar este corte es aceptar tres límites:

1. La contraseña y el primer probe son un formulario. El asistente empieza después.
2. El wizard no recoge secretos de arranque.
3. Las bases que ya tienen modelos, más usuarios, o la contraseña de `root` cambiada, no ven el wizard.

Rechazarlo deja F4 como estaba, con `JWT_SECRET` dentro de `/v2/setup`, y el asistente mudo hasta que alguien cree un LLM a mano en Settings.
