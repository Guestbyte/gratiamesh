# Guión de prueba manual — UI GratiaMesh

> **Viajes de valor (GTM):** para casos de uso por persona, de simple a complejo (agente+tool, RAG, supervisor, eval, educación, UC-01/07), usa [`UAT_GTM_USE_CASES.md`](UAT_GTM_USE_CASES.md). Este archivo se centra en **pantallas y controles**; el otro en **simulación de adopción y wedges comerciales**.

Entorno de esta pasada: **https://gratiamesh.com** (alias TLS: `https://vps-78b52581.vps.ovh.net`)

| | |
|---|---|
| Login consola | https://gratiamesh.com/admin/login |
| Chat de producto | https://gratiamesh.com/app/ |
| Usuario | `root` / `root` (solo este entorno de prueba) |
| Seed | `fixtures/seed/dev-baseline.json` vía `scripts/seed-import.sh` |

Build que sirve esa URL (comprobado al escribir este guión): versión `0.2.0-unknown`, fecha `2026-10-18`, migraciones hasta `00101`. En **Manage → Settings** de esa build no están los controles de HNSW, retención de chat/usage/audit ni sello de datos. Si no ves un control que este guión nombra, anótalo como `AUSENTE` y sigue.

## Cómo devolver el feedback

Una línea por paso que ejecutes. No hace falta repetir los que no tocaste.

```text
1.1 OK
1.2 FALLO — el error de contraseña no aparece; entra igual
3.1 BLOQUEADO — la tabla de modelos está vacía
9.4 OK — probe: connected
```

Usa solo estas marcas:

| Marca | Cuándo |
|---|---|
| `OK` | La pantalla hace lo que dice «Esperado». |
| `FALLO` | La pantalla se rompe, se queda colgada, o el dato no está y este guión dice que sí debe estar. |
| `BLOQUEADO` | El paso depende de una clave de modelo y el proveedor OpenRouter no tiene credencial. |
| `AUSENTE` | El control no existe en esta build. |

No borres filas del seed, no pulses **Delete**, y no guardes **Settings**. Si un diálogo pide confirmar, cancela con **Cancel**.

## Estado comprobado en el VPS

Pasada de seed del 2026-10-19 contra `https://vps-78b52581.vps.ovh.net`, sin `OPENROUTER_API_KEY`:

| Recurso | Resultado |
|---|---|
| Proveedor `openrouter` y modelos | No creados. Los pasos 3, 7.4 y 11.5 salen `BLOQUEADO` hasta que exista la clave y se vuelva a lanzar `make seed`. |
| Knowledge `seed-gratia-*` | No creada (depende del modelo de embeddings). Paso 8.2 = `BLOQUEADO`. |
| Agentes de producto (`Chat Assistant`, `PoC Echo`, …) | No creados. En Agents solo está el que ya había: `GratiaMesh Assistant`, más filas `mem-read-*` / `mem-write-*` de pruebas anteriores. |
| MCP | `poc-python`, `poc-nodejs`, `poc-go`, `murcia-tourism` |
| Sandboxes | Los cuatro, publicados, con sus comandos |
| Tools | `add`, `fetch_post`, `murcia_events` y el resto MCP del fixture, más las `gm_*` |
| `seed-gratia-postgres` | Creado. Probe: `unsafe host: blocked IP 127.0.1.1` porque el hostname del VPS resuelve a loopback en la propia máquina. Eso es el control SSRF. |
| `seed-public-git` | Creado. Probe: `connected` |

## Inventario que debe estar sembrado

Sin credencial en el proveedor `openrouter` los modelos, el knowledge y los agentes que dependen de ellos no se crean. El resto sí. Si el proveedor ya tiene clave, o `OPENROUTER_API_KEY` está en `.env`, un `make seed` crea también los modelos y los agentes de producto.

| Qué | Nombre que debes encontrar | Dónde |
|---|---|---|
| Agente de plataforma | `GratiaMesh Assistant` (`gratia-assistant`) | Build → Agents |
| Agentes de seed | `PoC Echo`, `PoC Echo Node.js`, `PoC Echo Go`, `Chat Assistant`, `Code Assistant`, `Support RAG`, `Security Guard`, `Support Supervisor`, `Murcia Tourism` | Build → Agents. Solo si hay modelos. Si faltan, es `BLOQUEADO`, no un fallo de la lista. |
| Modelos | `deepseek-v4-flash`, `gemini-2.5-flash-lite`, embeddings `text-embedding-3-small` | Build → Models. Requieren un proveedor `openrouter` con clave (la de la UI, o `OPENROUTER_API_KEY` en el seed). |
| Tools de plataforma | `gm_create_agent`, `gm_list_agents` (hay muchas `gm_*`) | Build → Tools |
| Tools MCP | `add`, `fetch_post`, `murcia_events` | Build → Tools |
| Sandboxes | `poc-python`, `poc-nodejs`, `poc-go`, `murcia-tourism` | Build → Sandboxes |
| Knowledge | `seed-gratia-product`, `seed-gratia-dev-playbook` | Discover → Knowledge. Requieren el modelo de embeddings. |
| Datasource SQL | `seed-gratia-postgres` (kind `postgres`, database `gratiamesh`, user `gratiamesh`) | Discover → Datasources |
| Datasource Git | `seed-public-git` (kind `git`, repo `github.com/git/git`) | Discover → Datasources |

El host de `seed-gratia-postgres` en este VPS es `vps-78b52581.vps.ovh.net` (override `SEED_POSTGRES_HOST`). En un compose local el default es `postgres`. La contraseña de desarrollo no se muestra al reabrir la ficha.

Agentes de pruebas de memoria (`mem-read-*`, `mem-write-*`) pueden seguir en la lista. No son del seed de producto; ignóralos salvo que rompan un filtro.

---

## 0. Arranque

| # | Acción | Esperado |
|---|---|---|
| 0.1 | Abre https://vps-78b52581.vps.ovh.net/admin/login | Formulario con email y contraseña. La página no queda en blanco. |
| 0.2 | Si ya hay sesión, abre el menú de la inicial (arriba a la derecha) → **Log out** y vuelve al login | Vuelves a `/admin/login`. |

## 1. Acceso

| # | Acción | Esperado |
|---|---|---|
| 1.1 | Email `root`, contraseña `no-es-la-clave`, **Sign in** | Mensaje de error en el formulario. No entras a la consola. |
| 1.2 | Email `root`, contraseña `root`, **Sign in** | Entras a `/admin/`. Arriba a la derecha se ve el nombre del usuario `root`. |
| 1.3 | Recarga `/admin/` | Sigues dentro. No te devuelve al login. |

## 2. Home

| # | Acción | Esperado |
|---|---|---|
| 2.1 | En `/admin/` mira las tarjetas y los accesos (Agents, Datasources, Jobs) | La home pinta números o ceros, sin error rojo de carga. |
| 2.2 | Pulsa el acceso **Agents** | URL `/admin/build/agents`. El rail izquierdo es **Build**. |

## 3. Modelos

| # | Acción | Esperado |
|---|---|---|
| 3.1 | Build → **Models** | Tabla o estado vacío. La página termina de cargar. |
| 3.2 | En el buscador escribe `deepseek` | Si el seed tuvo clave: fila `deepseek-v4-flash`, provider `openrouter`. Si la tabla está vacía: `BLOQUEADO` y salta a **5**. |
| 3.3 | Pestaña **Providers** | Fila `openrouter`. Con clave real, el indicador de API key está presente. Sin clave, la pestaña puede estar vacía: `BLOQUEADO`. |
| 3.4 | Vuelve a **Models**, abre el lápiz de un modelo y cierra sin guardar | El formulario enseña nombre, provider y model name. No aparece la clave en claro. |

## 4. Agentes

| # | Acción | Esperado |
|---|---|---|
| 4.1 | Build → **Agents** | Ves `GratiaMesh Assistant`. Si el seed de modelos corrió, también `Chat Assistant`, `PoC Echo` y `Support Supervisor`. |
| 4.2 | Busca `support` | `Support RAG` y `Support Supervisor`, o cero filas si no hubo modelos (`BLOQUEADO`). |
| 4.3 | KPI o filtro **supervisor** | Solo supervisores. `Support Supervisor` si existe. Al quitar el filtro vuelven las hojas. |
| 4.4 | Abre `Chat Assistant` o, si no está, `GratiaMesh Assistant` | Editor en `/admin/build/agents/edit?id=…` con nombre y system prompt. **Back** vuelve a la lista sin pedir guardar si no cambiaste nada. |
| 4.5 | En la lista, pulsa ▶ (Run in Playground) de `PoC Echo` o de `GratiaMesh Assistant` | Abre `/admin/build/playground` con ese agente elegido. |

## 5. Tools

| # | Acción | Esperado |
|---|---|---|
| 5.1 | Build → **Tools** | La tabla carga. El contador es mayor que cero (en este entorno hay tools `gm_*`). |
| 5.2 | Busca `gm_create_agent` | Una fila, tipo platform, enabled. |
| 5.3 | Busca `add` | Fila MCP `add` ligada a `poc-python`, si el seed de tools terminó. Si no está: `FALLO`. |
| 5.4 | Busca `fetch_post` | Fila MCP `fetch_post`. |
| 5.5 | Filtro de tipo `mcp` y luego limpia el filtro | La lista se reduce y luego vuelve al total. |

## 6. Sandboxes

| # | Acción | Esperado |
|---|---|---|
| 6.1 | Build → **Sandboxes** | Ves `poc-python`, `poc-nodejs`, `poc-go` y `murcia-tourism`. |
| 6.2 | Abre `poc-python` | Se ven comandos `add` y `fetch_post` (u otros comandos del fixture). No pulses Deploy. |
| 6.3 | Vuelve a la lista | Las cuatro filas siguen. |

## 7. Playground

| # | Acción | Esperado |
|---|---|---|
| 7.1 | Build → **Playground** | Selector de agente o modelo. No hay error de carga permanente. |
| 7.2 | Elige `Chat Assistant` si existe; si no, `GratiaMesh Assistant`. **New** | Aparece una conversación vacía y el cuadro de texto. |
| 7.3 | Escribe `Di hola en una palabra` y envía | El mensaje sale en el hilo. Hay respuesta, o un error de proveedor/clave. Spinner que no termina en un minuto: `FALLO`. |
| 7.4 | Lee el resultado | Respuesta breve: `OK`. Error de API key, provider o 401/402 del modelo: `BLOQUEADO`. Pantalla en blanco o mensaje sin texto y sin error: `FALLO`. |

## 8. Knowledge

| # | Acción | Esperado |
|---|---|---|
| 8.1 | Discover → **Knowledge** | La página carga. |
| 8.2 | Busca `seed-gratia` | `seed-gratia-product` y `seed-gratia-dev-playbook` si hubo modelo de embeddings. Si no hay ninguna: `BLOQUEADO`. |
| 8.3 | Si hay una colección, ábrela | Se ve al menos un documento markdown. No lances reindex. |

## 9. Datasources

| # | Acción | Esperado |
|---|---|---|
| 9.1 | Discover → **Datasources** | Están `seed-gratia-postgres` y `seed-public-git`. |
| 9.2 | Filtro de kind **Postgres** | Solo `seed-gratia-postgres`. Al volver a **All kinds** regresan las dos. |
| 9.3 | Busca `git` | Queda `seed-public-git`. |
| 9.4 | Abre `seed-gratia-postgres` | Kind postgres. Host relleno, database `gratiamesh`, user `gratiamesh`. El password está vacío (no se reexpone). Cierra sin guardar. |
| 9.5 | Pulsa el probe (enchufe) de `seed-gratia-postgres` | Termina en unos segundos con un mensaje visible. En este VPS el esperado es un error de host no seguro (`blocked IP` / `unsafe host`): el nombre del VPS resuelve a loopback y el probe no debe abrir esa conexión. Si el mensaje se ve, es `OK`. Si se queda en probing o la página da un 500 mudo: `FALLO`. |
| 9.6 | Probe de `seed-public-git` | Termina en `connected` (el repo público `git/git` responde). Otro mensaje legible de red también vale como `OK`. Un 500 sin texto: `FALLO`. |

## 10. Ajustes, usuarios y sesión

| # | Acción | Esperado |
|---|---|---|
| 10.1 | Manage → **Settings** | Carga el nombre de la aplicación. No pulses **Save**. |
| 10.2 | Manage → **Sign-in** | La página de proveedores de acceso carga (lista vacía es válido). |
| 10.3 | Manage → **Users** | Hay una fila `root`. |
| 10.4 | Abre `root` y cierra sin guardar ni borrar | Ficha de usuario visible. |
| 10.5 | Menú de la inicial → **Log out** | Vuelves al login. |
| 10.6 | Con la sesión cerrada, abre https://vps-78b52581.vps.ovh.net/admin/build/agents | Te manda a `/admin/login`. No se ve la tabla de agentes. |
| 10.7 | Entra otra vez con `root` / `root` | Consuela de nuevo. |

## 11. Jobs y chat de producto

| # | Acción | Esperado |
|---|---|---|
| 11.1 | Operate → **Jobs** | Tabla o vacío, sin error de carga. |
| 11.2 | Filtro de estado **failed** | La página sigue usable (cero filas es válido). Quita el filtro. |
| 11.3 | Operate → **Agent runs** | La página carga. |
| 11.4 | Product → **Chat** (o abre `/app/`) | Composer de chat. Si pide login, usa `root` / `root`. |
| 11.5 | Elige un agente si hay selector y envía `Hola` | Misma regla que 7.4: respuesta `OK`, error de clave `BLOQUEADO`, UI rota `FALLO`. |
| 11.6 | Product → **My Documents** | La página carga (vacía es válido). No subas un fichero salvo que quieras probarlo; si lo haces, anota 11.6 con el resultado. |

## 12. Cierre

| # | Acción | Esperado |
|---|---|---|
| 12.1 | Abre https://gratiamesh.com/api/v1/version | JSON con `version` y `build_date`. Copia esos dos campos en el feedback. |

## 13. Responsive móvil (portrait)

Prueba en **teléfono real** o emulador (ancho ~390px). Tras el fix de shell v2 + `/app`, la página **no** debe hacer scroll horizontal en el documento; las tablas anchas pueden desplazarse **dentro** de su contenedor.

| # | Acción | Esperado |
|---|---|---|
| 13.1 | Abre https://gratiamesh.com/admin/login en portrait | Formulario legible; sin barras de scroll horizontal en la página. |
| 13.2 | Tras login, ve a `/admin/build/agents` | No aparece la fila de secciones (Home, Build, …) del banner; sí el botón **☰** (menú). |
| 13.3 | Pulsa **☰** | Se abre la paleta de búsqueda/navegación (campo de búsqueda visible). Ciérrala con Esc o clic fuera. |
| 13.4 | En la misma página, mira debajo del banner | El rail de **Build** es una **franja horizontal** deslizable (Models, Agents, …), no una columna fija a la izquierda. |
| 13.5 | Abre https://gratiamesh.com/app/ | Barra superior con **☰** y título; el chat ocupa el ancho útil (sidebar oculto por defecto). |
| 13.6 | Pulsa **☰** en `/app/` | Se abre el panel de conversaciones; tap fuera o tras elegir un chat, el panel se cierra y el composer sigue usable. |
| 13.7 | En `/app/`, envía un mensaje corto (misma regla 11.5: `OK` / `BLOQUEADO` / `FALLO`) | El área de texto y el botón enviar no quedan cortados ni fuera de pantalla. |
| 13.8 | Vuelve a consola → **Build → Models** (o Agents con tabla) | Si la tabla es ancha, scroll **solo dentro** de la tabla; el resto de la UI no se desborda en horizontal. |
| 13.9 | **Manage → Settings** (o Users): abre un modal (editar usuario / pestaña) | El diálogo ocupa el ancho útil; botones del footer no se salen de pantalla; campos en una columna. |
| 13.10 | **Build → Sandboxes** o **Operate → Jobs** con filtros | Toolbar y filtros en columna o wrap; sin scroll horizontal de página. |

Si algo falla solo en Safari iOS o solo en Chrome Android, indícalo en la línea del paso.

## Plantilla de respuesta

```text
0.1
0.2
1.1
1.2
1.3
2.1
2.2
3.1
3.2
3.3
3.4
4.1
4.2
4.3
4.4
4.5
5.1
5.2
5.3
5.4
5.5
6.1
6.2
6.3
7.1
7.2
7.3
7.4
8.1
8.2
8.3
9.1
9.2
9.3
9.4
9.5
9.6
10.1
10.2
10.3
10.4
10.5
10.6
10.7
11.1
11.2
11.3
11.4
11.5
11.6
12.1
13.1
13.2
13.3
13.4
13.5
13.6
13.7
13.8
13.9
13.10
```

## Volver a sembrar

Desde un checkout con la API alcanzable:

```bash
# Modelos y agentes de producto (opcional; sin esta variable el seed los omite):
# export OPENROUTER_API_KEY=...
export SEED_POSTGRES_HOST=vps-78b52581.vps.ovh.net
export GRATIA_URL=https://gratiamesh.com
make seed
```

En local con compose, omite `SEED_POSTGRES_HOST` (default `postgres`) y usa `GRATIA_URL=https://gratiamesh.local`.
