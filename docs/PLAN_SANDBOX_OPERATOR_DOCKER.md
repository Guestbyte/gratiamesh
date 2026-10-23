# Plan: operator Docker para sandboxes MCP (Compose)

Diseño de implementación para `GRATIA_SANDBOX_OPERATOR=docker` en el stack de [`deploy/compose`](../deploy/compose/docker-compose.yml). Sustituye el perfil **operator-docker** descrito y no implementado en [`SANDBOX_PLAN.md`](SANDBOX_PLAN.md) §12.4.

Hoy el operator real es solo Kubernetes (`internal/sandbox/operator/k8s.go`). Con la variable vacía, Deploy/Stop/Logs responden 501 y el admin usa **Remote MCP URL**. Este plan añade un tercer modo sin montar el socket de Docker en la API.

**Regla de producto:** en modo Docker la consola solo muestra controles que el operator aplica de verdad. Lo que Docker no puede imponer se oculta en la UI y la API lo rechaza (`400`), no lo guarda “para más adelante”.

Ítem — `L` / ~1.2–1.8k LOC (Go operator + contrato + UI + compose) / riesgo medio / `sandbox/operator`, `handlers`, `deploy/compose`, `sandboxes.astro` + `sandboxes.js` / tests del contrato + smoke Compose (publish → deploy → probe → invoke).

---

## 1. Qué se conserva

| Flujo | Comportamiento |
|--------|----------------|
| Comandos, validación `script_policy`, publish | Igual. El runner sigue haciendo poll de `GET /api/v1/sandboxes/by-name/{name}/published`. Un cambio de código **no** exige redeploy. |
| Tools `tool_type=mcp` y el grafo del agente | Igual. Invoke sale de la API hacia `mcp_servers.url`. |
| Modo Kubernetes | Sin recorte de controles. Sigue con réplicas, requests, NetworkPolicy, autoscaler. |
| Modo sin operator | Remote MCP URL + Probe. Deploy deshabilitado. |

`script_policy` se queda en los tres modos: lo aplica la API al guardar y al publicar, no el runtime del contenedor.

---

## 2. Arquitectura

```text
navegador → api (distroless, sin docker.sock)
              │  HTTP interno + token
              ▼
        sandbox-operator (único con /var/run/docker.sock)
              │  Docker Engine API
              ▼
        contenedor gratiamesh-mcp-<slug>
              │  solo red mcp_isolated  o  solo red mcp_web
              │  poll snapshot
              ▼
        api:8080  (la API está en ambas redes mcp)
```

| Decisión | Elección |
|----------|----------|
| Quién habla con el socket | Servicio `sandbox-operator`. La API no monta `docker.sock`. |
| Cómo llama la API | Cliente HTTP del interface `operator.Operator` cuando `GRATIA_SANDBOX_OPERATOR=docker`. El sidecar implementa Deploy, Stop, Scale, Restart, Undeploy, Logs, RuntimeStats. |
| Estado | La API sigue siendo la dueña de Postgres. El operator no abre la base: recibe `DeployInput` y devuelve la URL MCP. |
| Redes | Las declara Compose, no el admin ni un `docker network create` ad hoc. El operator solo **adjunta** el contenedor a una red que ya existe. |
| Nombre DNS | `gratiamesh-mcp-<slug>` derivado del nombre del sandbox. No editable. |
| URL que ve el agente | La escribe Deploy: `http://gratiamesh-mcp-<slug>:8080/mcp`. |
| Clave de plataforma | Al hacer Deploy de un runner propio, el `mcp_servers` ligado recibe `config.auth_type=gratia_key`. Un sandbox remoto no recibe esa clave (misma política que `internal/tools/mcp_auth.go`). |
| Snapshot | `GRATIA_API_INTERNAL_BASE_URL=http://api:8080` en API y operator. |
| Imagen Go | `GRATIA_MCP_GO_IMAGE` en el operator (tag publicado). El admin no elige imagen. |
| Ciclo de vida | Contenedores con label `gratiamesh.sandbox=1`. `docker compose down` no los borra; Undeploy o el apagado del operator sí. |

El sidecar usa el mismo módulo Go, `GRATIA_ROLE=sandbox-operator`, imagen Debian slim (no distroless: necesita el cliente Docker). Token compartido `GRATIA_SANDBOX_OPERATOR_TOKEN` en la red `app`. Sin token, el sidecar responde 401.

---

## 3. Matriz de controles

`enforcement` es lo que el operator Docker hace. Si no hay fila de enforcement, el control no existe en ese modo.

| Control (hoy en UI o en `sandboxes.config`) | Kubernetes | Docker | Sin operator |
|-----------------------------------------------|------------|--------|----------------|
| Nombre, runtime (python / nodejs / go) | Editable. Redeploy si cambia el runtime. | Igual. | Editable. |
| Comandos, `script_policy`, Publish, Probe de tools | Editable. | Igual. | Igual. |
| Egress `internal` | NetworkPolicy: DNS + API. | Red `mcp_isolated` (`internal: true`): sin ruta a internet; sí a la API. | No aplica. |
| Egress `web` | NetworkPolicy: lo anterior + TCP/443 a cualquier destino. | Red `mcp_web`: **internet completo**, sin filtro de puerto. El copy no dice “solo 443”. | No aplica. |
| `network_policy` bool | Aplica. | **Oculto. API 400 si viene en el JSON.** | Oculto. |
| `egress_hosts` / allowlist | Aplazado (no existe). | Igual: no se muestra. | Igual. |
| Réplicas 0–10 | Aplica (`Scale`). | **Fijas en 1.** Stop para el contenedor. API 400 si `replicas` ≠ 0 y ≠ 1; el 0 solo lo escribe Stop. | No aplica. |
| CPU/mem **limit** | Aplica. | Aplica (`HostConfig` NanoCPUs / Memory). Se acepta notación Kubernetes (`500m`, `256Mi`) y el operator la traduce. | Oculto. |
| CPU/mem **request** | Aplica al scheduler. | **Oculto. API 400.** Docker no reserva requests. | Oculto. |
| Autoscaling de sandbox | Aplica si el operator implementa `Scale`. | **Oculto. API 400** en `config.autoscaling`. Una sola réplica en un solo host. | Oculto. |
| `image` libre | Permitido (override). | **Oculto. API 400** si difiere de la imagen del runtime. | Oculto. |
| `k8s_name` | Override permitido. | **Solo lectura** (nombre de contenedor derivado). API 400 si el cliente envía otro. | No se muestra. |
| Remote MCP URL | Vacío = gestionado. | **Oculto.** API 400 si el cliente envía `internal_base_url` distinto del que escribió Deploy. | **Único** camino de URL. |
| `snapshot_ttl_sec` | Env del runner. | Igual, default 30, campo avanzado del diálogo Deploy (el operator sí lo inyecta). | No aplica. |
| Logs | `kubectl logs`. | `docker logs`. Título de diálogo: “Container logs”. | Acción deshabilitada. |
| Load % | metrics-server. | `docker stats` contra el límite. Si el engine no da stats, la columna queda vacía (no un 0 falso). | Oculto. |
| gVisor / Kata | Fuera de este plan. | Fuera. | Fuera. |

Redes del runner: **exactamente una**. Nunca `data` (ahí están Postgres, Bifrost y SeaweedFS) y nunca `app` (Caddy). La API se une a `app`, `data`, `mcp_isolated` y `mcp_web`.

---

## 4. Contrato que alimenta la UI

`GET /api/v1/sandboxes/runtime` (sesión admin, mismo permiso que listar sandboxes). La página de sandboxes lo pide al cargar. Si falla, la UI asume **kubernetes** para no romper k3s-dev.

Ejemplo en Compose con el perfil sandbox:

```json
{
  "mode": "docker",
  "enabled": true,
  "controls": {
    "runtimeLanguage": "editable",
    "scriptPolicy": "editable",
    "commands": "editable",
    "publish": "editable",
    "egress": {
      "state": "editable",
      "modes": ["internal", "web"],
      "enforcement": "docker-network"
    },
    "replicas": { "state": "fixed", "value": 1 },
    "remoteUrl": "hidden",
    "k8sName": "readonly",
    "image": "hidden",
    "networkPolicy": "hidden",
    "cpuRequest": "hidden",
    "memoryRequest": "hidden",
    "cpuLimit": "editable",
    "memoryLimit": "editable",
    "autoscale": "hidden",
    "snapshotTtl": "editable",
    "logs": "editable",
    "runtimeStats": "editable"
  }
}
```

Modo `kubernetes`: los controles actuales siguen `editable` (réplicas, requests, autoscale, remote URL).  
Modo `none`: `enabled: false`, `remoteUrl: editable`, deploy/stop/logs/restart `hidden`.

La misma tabla vive en el servidor: `operator.SanitizeSandboxConfig(mode, config)` en create, update y deploy.

- Campo `hidden` presente en el body → `400` con el nombre del campo (`replicas`, `image`, `autoscaling`, `network_policy`, `resources.requests`, `k8s_name`, `internal_base_url`).
- No se reescribe en silencio. El admin ve el error si un cliente antiguo manda el JSON de Kubernetes.
- Campos ajenos al deploy (probe, notas) se conservan.

---

## 5. Flujo de UI

Una sola página (`/v2/build/sandboxes`). Los textos salen de `controls` + i18n. No hay una segunda consola “Compose”.

### 5.1 Lista

| Modo | Subtítulo | Columna de runtime | Acciones de fila |
|------|-----------|--------------------|------------------|
| docker | “Un contenedor MCP por sandbox. Publish actualiza el código sin redeploy.” | Nombre de contenedor en solo lectura. Sin “N replicas”. | Deploy, Stop, Restart, Logs, comandos, borrar |
| kubernetes | El actual (pods, load %). | `k8s_name` + réplicas. | Las actuales |
| none | “Este entorno no despliega runners. Registra una Remote MCP URL.” | URL o “sin runner”. | Sin Deploy/Stop/Logs. Probe sí. |

Stop en Docker: “Stop container” (para el contenedor, no lo borra). Confirmación `gmConfirm`. No “Scale to 0 replicas”.

### 5.2 Crear / editar (modo docker)

Campos visibles:

1. Name
2. Runtime (Python, Node.js, Go). Hint: “Cambia la imagen del runner. Hay que volver a Deploy.”
3. Script policy (open / standard / strict)
4. Egress
   - Internal — sin internet; el runner solo habla con la API
   - Web — internet de salida, sin filtro de puerto (a diferencia de Kubernetes)

Campos que no se renderizan: réplicas, Remote MCP URL, imagen, NetworkPolicy, requests, autoscaling, `k8s_name`.

Help (`openHelp('form')`): intros y hints de Kubernetes no se muestran cuando `mode=docker`.

### 5.3 Comandos y Publish

Sin cambios de flujo: editor, validar, guardar, Publish. Tras Publish, texto fijo: “El runner en marcha recoge el snapshot solo (TTL). No hace falta Deploy.”

### 5.4 Deploy (modo docker)

Diálogo corto, no el formulario de réplicas de Kubernetes.

- Resumen de solo lectura: nombre, runtime, egress, contenedor `gratiamesh-mcp-…`
- Avanzado, colapsado: CPU limit, memory limit, snapshot TTL
- Botón primario: “Deploy” si no hay contenedor; “Update runner” si ya existe (recrea solo si cambiaron runtime, egress, límites o TTL)
- Sin checkbox de autoscaling ni inputs de request

Errores del operator se muestran en el diálogo (`red mcp_isolated no existe`, imagen Go no descargada, token inválido).

### 5.5 Después del Deploy

La fila pasa a `running`. La URL MCP no es un input. Probe sigue disponible contra la URL que guardó el operator. El asistente de tools MCP no cambia.

Borrar sandbox: Undeploy (borra contenedor) y luego la fila. Si el operator no responde, el borrado de la fila pide confirmación extra y deja el contenedor etiquetado para limpieza.

### 5.6 Sandboxes ya remotos

Si en la base hay `internal_base_url` que no escribió este operator, la fila se trata como **externa** también en modo docker: sin Deploy, con Probe, badge “Remote”. No se pisa la URL al guardar el formulario.

---

## 6. Compose

Perfil nuevo `sandbox` (opt-in; el quickstart actual no arranca runners).

| Pieza | Detalle |
|--------|---------|
| Servicio `sandbox-operator` | Imagen `sandbox-operator`, socket solo ahí, `no-new-privileges` no aplica al acceso al socket: el riesgo queda acotado a ese servicio. Límites de CPU/RAM propios. |
| Redes `mcp_isolated` (`internal: true`) y `mcp_web` | Definidas en el YAML. La API se une a las dos en el mismo cambio, para no recrear la topología después. |
| API | `GRATIA_SANDBOX_OPERATOR=docker`, `GRATIA_SANDBOX_OPERATOR_URL=http://sandbox-operator:8090`, token, `GRATIA_API_INTERNAL_BASE_URL=http://api:8080`. Solo cuando el perfil está activo; si no, la variable sigue vacía. |
| Variables que el admin del host pone en `.env` | `GRATIA_SANDBOX_OPERATOR_TOKEN`, `GRATIA_MCP_PUBLISH_KEY` (ya existe), `GRATIA_MCP_GO_IMAGE` con default al tag publicado. |
| Imágenes de runner | `python:3.12-alpine`, `node:22-alpine`, imagen Go publicada en el mismo flujo que `api` / `worker` (sin tag de SHA). |

El operator rechaza el deploy si la red destino no está creada, con un error que la UI puede mostrar. No crea redes.

Límites por defecto del contenedor runner (si el diálogo no los cambia): los de `RunnerFor` (Python/Node 500m / 256Mi, Go 1 CPU / 1Gi), más `PidsLimit` y `no-new-privileges`. En un host de 4 GiB el tope de sandboxes en running es operativo, no un campo de la UI: documentar “pocos runners a la vez”.

---

## 7. Implementación por capas

Cada capa es entregable y testeable. No hace falta el socket para cerrar la 1.

| Capa | Qué | Verificación |
|------|-----|----------------|
| 1. Contrato | `GET /sandboxes/runtime`. `SanitizeSandboxConfig` en create/update/deploy. UI de sandboxes condicionada a `controls`. Copy i18n docker vs k8s vs none. | Tests de handler: docker rechaza réplicas, image, requests, autoscaling, `k8s_name`, URL remota. k8s acepta el JSON actual. Playwright de sandboxes con runtime mockeado a docker: el diálogo Deploy no contiene réplicas ni autoscale. |
| 2. Sidecar | `dockerOperator` detrás de HTTP. Cliente en la API. Compose perfil `sandbox`, redes, token. | Test con cliente Docker falso: crea contenedor en una sola red, nombre derivado, env de snapshot, límites. No abre red `data`. |
| 3. Ciclo real | Deploy / Stop / Restart / Logs / stats / Undeploy. `auth_type=gratia_key` solo en el MCP del deploy. | Smoke: sandbox Python, comando `add`, publish, deploy, probe, invoke de tool. Stop y logs. |
| 4. Imagen Go | Publicar runner en el workflow de imágenes. | Deploy de un sandbox `go` en Compose contra ese tag. |

Fuera de este plan: operator creando redes, réplicas > 1, autoscaler de sandbox en Docker, filtro TCP/443, `docker.sock` en la API, gVisor.

---

## 8. Riesgos

| Riesgo | Mitigación |
|--------|------------|
| El socket equivale a root en el host | Un solo servicio, sin montarlo en `api` ni en runners. El sidecar no sirve tráfico público. |
| Copy de Kubernetes promete un firewall que Docker no tiene | Egress `web` descrito como internet abierto. `network_policy` no se persiste. |
| Clientes o scripts mandan el JSON de k3s | `400` con el campo. La UI nueva no lo envía. |
| Runners alcanzan Postgres | Operator fija una sola red mcp. Test de regresión. |
| API recreada al añadir redes | Las redes mcp van en el mismo cambio de Compose; documentar el `up -d` que recrea `api`. |
| Contenedores huérfanos tras `compose down` | Label `gratiamesh.sandbox=1` y nota en el README. Undeploy al borrar el sandbox. |
| Imagen Go ausente en el VPS | Tag publicado y error explícito en Deploy. |

---

## 9. Documentos a tocar al implementar

- Este plan (estado de cada capa).
- [`SANDBOX_ADMIN.md`](SANDBOX_ADMIN.md): modos `none` / `docker` / `kubernetes` y la matriz corta.
- [`deploy/compose/README.md`](../deploy/compose/README.md): perfil `sandbox` y qué no se puede configurar.
- [`SANDBOX_PLAN.md`](SANDBOX_PLAN.md) §12.4: dejar de marcar operator-docker como diseño futuro sin enlace.
