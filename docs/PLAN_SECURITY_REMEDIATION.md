# Plan de implementación: remediación de seguridad

> **Estado:** ola 1 y W4 data plane tranche 2 implementadas; follow-up W4 revisado independientemente y verificado localmente. No se desplegaron cambios en Helm/producción. Véanse §§10–12.
>
> **Auditoría base:** revisión de seguridad de GratiaMesh del 2026-10-07, junto con hallazgos abiertos de `docs/audits/security-audit-2026-07-16.md` y del backlog P0. Los hallazgos que quedaron parciales o dependientes de configuración siguen sujetos a confirmación antes de las siguientes olas.
>
> **Prioridad:** el PO autorizó ejecutar una primera ola de seguridad. Esta ola no cambia el orden general del roadmap ni desplaza por sí sola la wave bare-metal.

## 1. Objetivo

Cerrar los caminos de escalada de privilegios y de exposición de secretos más probables en una instalación multiusuario, sin cambiar los límites de producto que ya aprobó `docs/PLAN_RBAC_AND_KEYCLOAK.md`.

Criterios superiores de diseño:

1. La API y el ejecutor de herramientas son los puntos de aplicación de políticas (PEP); el frontend, el prompt del agente, la lista de acciones y un parámetro `confirm=true` no son controles de autorización.
2. `ui.admin_access` controla exclusivamente el shell `/v2`. Se conserva para `developer`, `analyst` y `readonly` cuando la matriz de roles así lo determine; no equivale a permiso de escritura.
3. `platform_assistant.use` abre el widget. El permiso de la acción del agente debe coincidir con el de la operación HTTP equivalente. El asistente no administra roles, permisos ni grupos.
4. `chat.execute` es obligatorio en toda operación que inicia una ejecución de agente/LLM. Lecturas y archivos continúan sujetos a permisos de historial y propiedad.
5. Sin autorización o política egress explícita, la decisión es denegar. Las restricciones de alcance por recurso/tenant fuera del modelo actual no se inventan en esta wave.
6. No se incorporan secretos reales a Git, logs, fixtures o respuestas del modelo. No se imprime contenido de Secret/ConfigMap durante pruebas o diagnósticos.

## 2. Alcance y clasificación

### Incluido en la propuesta

- Autorización inconsistente al ejecutar agentes y herramientas de plataforma (AUTH-01).
- Secretos JWT/configuraciones Helm y exposición de servicios internos (INFRA-01/02).
- Permisos Kubernetes que convierten compromiso del API en escalada de namespace/nodo (INFRA-03/04/05/11).
- Inyección de parámetros en DSN PostgreSQL y retención de credenciales al cambiar destino (INJ-01/02).
- XSS en el Markdown del asistente, Toasts y contenido de usuario servido inline (WEB-01/03/04/05).
- Vulnerabilidades de dependencias con trazas ejecutables y advisories del frontend, después de confirmar versión/ruta afectada.
- Firma/replay de webhooks y confianza en `X-Forwarded-For`.
- Controles pendientes del P0 previo que se solapan o siguen abiertos: M3 sesiones/revocación, M4 XSS, M7 rehash Argon2id, M9 DuckDB, limits de datasources y escaneo de dependencias en CI.
- Riesgos de DoS/aislamiento de ficheros detectados en Tika y config bundles; quedan sujetos a confirmación del límite actual y de su superficie real.

### No incluido sin una decisión posterior

- Rediseñar RBAC completo, grupos, OIDC/Keycloak, multi-tenant o ACL por ID de recurso. El alcance de autorización es corregir la conformidad con el plan RBAC ya aprobado.
- Cambiar contratos de API externos no necesarios para cerrar un hallazgo.
- Hacer públicos findings explotables en documentación de usuario. Este documento es de ingeniería en el repositorio privado.
- Rotar credenciales de un entorno activo sin verificar primero si está usando el valor afectado y coordinar el rollout.
- Tratar las alertas de gosec/Trivy como bugs confirmados solo por su severidad automática.

## 3. Evidencia y puertas de confirmación

| Finding / grupo | Estado de evidencia | Tratamiento en implementación |
|---|---|---|
| AUTH-01: asistente/agente puede eludir permisos por acción | Confirmado por registro de rutas, carga de tools y helpers `requireAdmin`; verificar de nuevo contra las tools ligadas al seed vigente. | P0. Añadir regresiones de ruta y de invocación de tool antes de cambiar autorización. |
| INFRA-01: valores JWT de ejemplo pasan la validación | Confirmado en `jwt.go`, Compose y Helm. | P0. Fail-closed en validación, chart y Compose; prueba de render/startup. |
| INFRA-02: Ingress de servicios internos/credenciales Helm | Confirmado en `values-prod.yaml`; exposición efectiva depende de qué values instala el operador y de la red/Ingress. | P0. Eliminar valores peligrosos por defecto y verificar manifests renderizados; inventariar despliegues existentes antes de rotar. |
| INFRA-03/04/05/11: RBAC K8s y hardening | Confirmado estáticamente en chart; riesgo de host depende de runtime/admission/node config. | P1. Pruebas Helm y prueba negativa de permisos/admission en clúster de staging. |
| INJ-01/02: DSN y merge de secretos | Confirmado por construcción `fmt.Sprintf` y merge; repetir repro aislado como test sin conexión a un host no controlado. | P1. Test parser/URI offline; no hacer probes a destinos reales. |
| WEB-01: enlaces `javascript:` del widget | Confirmado en el renderer y el sink `x-html`; requiere que el usuario active el enlace. | P1. Regresión unitaria para esquemas/normalizaciones y browser test. |
| WEB-03/04/05: archivos inline/Toast | Confirmado en handlers/sink; alcance depende de quién puede ver/abrir el recurso. | P1. Tests de MIME, `Content-Disposition`, `nosniff` y XSS. |
| INJ-04: firma inbound/replay | El HMAC cubre body y no timestamp/idempotency; verificar contrato de clientes y dedupe persistido antes de cambiar formato. | P1/P2. Versionar firma y aceptar transición compatible con ventana acotada. |
| `X-Forwarded-For` | Middleware toma IP reenviada; riesgo depende del proxy trust chain. | P1/P2. Enumerar proxies desplegados; no aceptar XFF arbitrario desde clientes directos. |
| OTLP/RAG/sandbox egress y reportes parciales | Evidencia parcial; riesgo depende de flags, configuración del agente y scopes. | Primero cerrar una tarjeta de revalidación de solo lectura; separar las correcciones confirmadas. |
| Gitleaks historial Git | Escaneo de árbol detectó fixtures/local state; análisis completo de historial quedó incompleto. | No afirmar historial limpio. Completar escaneo histórico antes del sign-off; revocar solo una credencial real expuesta. |

## 4. Diseño técnico por workstream

## W0 — Reproducción, contrato y baseline

Antes de editar runtime:

1. Fijar el commit base y guardar outputs redactados de `govulncheck`, `npm audit`, Trivy, gosec, Staticcheck y Gitleaks. Nunca persistir tokens/valores de secretos en los informes.
2. Exportar el catálogo efectivo de roles/permisos y herramientas del agente `gratia-assistant` desde seed/código; no copiar datos de producción.
3. Añadir pruebas de autorización que reproduzcan el comportamiento actual antes de cambiarlo. Una prueba debe fallar por permiso incorrecto, no por DB ausente o configuración global.
4. Registrar baseline de `go test ./...`, frontend build y Helm lint/template. Cualquier fallo ambiental preexistente queda separado de regresiones.
5. Mantener un inventario de clientes egress: PostgreSQL/S3/Git/RSS/SharePoint/Drive, Tika, HTTP tools, provider `base_url`, MCP/probes, webhooks, avatar/image fetch y observability endpoints. Por cada cliente indicar input, credencial enviada, política SSRF, redirecciones y timeout.

**Salida W0:** reproducciones offline de AUTH-01, DSN injection y los sinks XSS; matriz de permisos y manifiestos pre-fix almacenados en scratch, con secretos redactados.

## W1 — AUTH-01: autorización server-side de chat, agentes y platform tools (P0)

### Archivos principales

- `gratia-backend/internal/server/routes_agents.go`
- `gratia-backend/internal/server/routes_providers.go`
- `gratia-backend/internal/server/routes_chat.go`
- `gratia-backend/internal/server/deps.go`
- `gratia-backend/internal/rbac/service.go`
- `gratia-backend/internal/tools/platform/platform.go`
- `gratia-backend/internal/tools/platform/manage_*.go`
- `gratia-backend/internal/agentrun/tools.go`
- `gratia-backend/internal/platformassist/`
- `gratia-backend/migrations/00071_rbac_permissions_roles.sql` (solo si la matriz aprobada necesita corrección de grants)

### Cambios propuestos

1. **Rutas de ejecución:** aplicar `RequirePermission(chat.execute)` antes de handlers que ejecutan un agente/LLM: `POST /api/v1/agents/{id}/run`, `POST /v1/chat/completions`, `POST /v1/responses` y cualquier endpoint equivalente que empiece un run. Mantener autenticación por cookie/JWT y API key donde el contrato lo permita, pero resolver el mismo principal y cargar permisos efectivos desde RBAC. No autorizar por claim `role` del JWT.
2. **Lecturas/mutaciones de conversación:** no dar `chat.execute` por el hecho de poder leer. Mantener `chat.view_own_history` / `chat.view_all_history` y propiedad del owner en GET/DELETE de respuestas, conversaciones, sesiones, mensajes y archivos. Un ID UUID conocido no es autorización.
3. **Agente destino:** no resolver solamente “existe y está enabled”. A la autorización general de ejecución añadir el criterio de disponibilidad definido por la matriz actual: `chat.execute` + acceso al agente según permisos de catálogo ya implementados. No introducir ACL individual nueva; documentar la limitación global de recurso si sigue existiendo.
4. **Tool permission registry:** convertir el mapeo acción→permiso en un catálogo explícito y único. Actualmente `KnownActionsForUser` sirve para discovery, pero no debe ser el enforcement. En `PlatformTool.Run`, antes de llamar `fn`, comprobar el permiso efectivo requerido para `cfg.Action` usando el principal del contexto. La misma función alimenta discovery y ejecución; permiso desconocido/inexistente = deny.
5. **Cobertura exhaustiva:** el test recorre todas las acciones registradas por `init/register` y exige una política no vacía. Acciones de lectura y escritura deben mapear a permisos de dominio (`users.read/manage`, `settings.read/manage`, `tools.read/update`, `agents.read/update`, `sandboxes.read/deploy/update`, `eval.read/manage`, `audit.read`, `metrics.view`, etc.). Acciones sensibles compuestas exigen todos los permisos necesarios, no cualquiera de ellos.
6. **Handlers legacy:** sustituir checks genéricos `requireAdmin` en acciones de dominio por `requirePerm` específico. El wrapper da defensa central; el check cercano al efecto protege llamadas directas/tests y previene futuras rutas alternativas. La escritura debe volver a comprobar permisos justo antes de mutar.
7. **Platform assistant:** exigir `platform_assistant.use` para abrir/ejecutar el widget, pero no usarlo como sustituto del permiso de la tool. El agente no recibe acciones RBAC; confirmar que acciones no ligadas por el admin no aparecen ni en el prompt ni en el catálogo expandible.
8. **Respuesta de secretos:** acciones `mcp.get`, datasources, providers/LLMs, tool HTTP keys y settings no devuelven config cruda con credenciales. DTOs con `has_secret`/`configured` y cambios parciales, sin valores. Auditar logs y `tool_invocations` para no almacenar valores sensibles.
9. **`confirm=true`:** tratarlo como parámetro de negocio y no como permiso ni HITL humano. Operaciones de riesgo que requieran aprobación interactiva se dejan al plan de Tool HITL; no afirmar que la confirmación enviada por el propio modelo neutraliza prompt injection.
10. **Roles:** preservar la decisión de que analistas/readonly puedan tener `ui.admin_access` para shell de lectura. Verificar que no reciben `users.manage`, `settings.manage`, `tools.update`, `providers.manage`, `rbac.assign` ni equivalente salvo grant explícito previsto por matriz. No renombrar ni retirar el gate UI en esta remediación.

### Pruebas de aceptación

- `readonly` y `analyst` mantienen acceso visual autorizado a `/v2`, pero POST/PUT/DELETE de escritura responde 403 sin permiso específico.
- Sin `chat.execute`, los runs vía cookie, JWT y API key fallan antes de llamar al agente/LLM.
- Usuario con `chat.execute` solo puede leer y borrar sesiones/respuestas según su scope; otro owner recibe 403/404 indistinguible conforme contrato.
- Un agente con `gm_users_create`, `gm_settings_update` o `gm_mcp_create` ligado no elude permisos del usuario en ejecución, aun si se invoca por tool discovery/expansión o bajo prompt injection de fixture.
- `KnownActionsForUser` y tool runtime dan la misma decisión para toda acción registrada.
- No se rompe la compatibilidad de usuario final `/app` ni de la key `sl_*` permitida por política.

## W2 — Secretos de producción, JWT, Ingress y exposición de dependencias (P0)

### Archivos principales

- `gratia-backend/internal/auth/jwt.go`
- `deploy/bare/docker-compose.api.yml`, overlays prod y `deploy/bare/env.dev.example`
- `deploy/k3s-dev/helm/gratiamesh/values.yaml`, `values-prod*.yaml`
- `deploy/k3s-dev/helm/gratiamesh/templates/api-secret.yaml`, `api-configmap.yaml`, `api-ingress.yaml`, Ingress de Bifrost/SeaweedFS/Tika
- `deploy/bare/docker-compose.deps.yml`, `Caddyfile*`
- `.dockerignore`, `.gitignore`

### Cambios propuestos

1. **JWT validator:** mantener el fail-closed existente y ampliar rechazo de placeholders conocidos (valores de desarrollo, `change-me`, `changeme`, `prod-local`, `example` y equivalentes). En `APP_ENV=production`, vacío, longitud insuficiente o placeholder causa error antes de abrir el listener. No intentar inferir entropía por unicidad de caracteres; generar clave con CSPRNG y documentar generación fuera de Git.
2. **Compose:** quitar fallback funcional de `JWT_SECRET` y otras credenciales de los perfiles prod-like; usar variable requerida (`:?`) o `env_file` local ignorado. Los ejemplos muestran nombres y placeholders inequívocos que la aplicación rechaza en producción.
3. **Helm:** los archivos `values-prod*.yaml` no contienen contraseñas/token utilizables. Añadir referencias a `existingSecret` con nombres/keys configurables para JWT, Postgres, Bifrost encryption/DB password, S3, MCP publish key y claves de proveedor. El render de prod falla si no se proporciona Secret y no contiene literal placeholder. Mantener secretos fuera de ConfigMaps.
4. **Ingress:** retirar hosts públicos de Bifrost, SeaweedFS/S3 y Tika de values de producción. Por defecto `ClusterIP`; administración excepcional por port-forward/VPN o middleware autenticado/IP allowlist. No habilitar una ruta pública “temporal”.
5. **Compose local:** puertos de dependencias ligados a `127.0.0.1` o eliminados cuando solo se consumen en la red Docker. Caddy publica solo UI/API; vhosts de Bifrost/storage/Tika/Grafana deshabilitados o con auth explícita. `admin off` en Caddy global si no se requiere API, no host networking por defecto.
6. **Docker build context:** añadir secretos, `.env*`, `.secrets`, `certs`, `.bare-migrate`, `bin` a `.dockerignore`; conservar solo `*.example`. Ampliar `.gitignore` para `.env.*`, claves/certs/kubeconfig y state de Playwright. No basarse en el `.dockerignore` del subdirectorio si el build context es raíz.
7. **Rotación operativa:** antes de rollout, comprobar de forma redactada qué Secret y URL están cargados en cada despliegue. Si se usó un valor público, crear Secret nuevo, desplegar, verificar autentificación, revocar anterior y revisar logs. No copiar valor secreto en tickets/changelog.

### Aceptación

- `NewTokenService` tests rechazan vacío, default anterior, placeholders de charts/Compose y claves cortas; acepta una clave aleatoria válida.
- `helm lint` y `helm template` prod: fail ante Secrets ausentes/placeholders; render sin hosts internos; ningún valor secreto renderizado en stdout/artefactos CI.
- `docker compose config` validado por pruebas/parseo redactado, sin publicar servicios internos por `0.0.0.0`.
- Prueba de build verifica que `.env`, `.bare-migrate` y `certs` no entran en context/image layers.

## W3 — K8s RBAC y hardening de pods (P1)

### Archivos principales

- `deploy/k3s-dev/helm/gratiamesh/templates/api-sandbox-rbac.yaml`
- `templates/*deployment*.yaml`, StatefulSets/Deployments de Postgres, SeaweedFS, Bifrost, Tika y observability
- `templates/worker-networkpolicy.yaml` y NetworkPolicies por servicio
- `internal/sandbox/operator/k8s.go`, namespace/config del operator
- `deploy/k3s-dev/import-image-job.yaml`

### Cambios propuestos

1. **Aislar sandbox namespace:** preferido frente a permitir que el API cree pods arbitrarios junto a secretos de aplicación. ServiceAccount del API administra solo recursos/labels del namespace sandbox. Si la separación queda fuera del alcance, una ValidatingAdmissionPolicy/alternativa soportada por la versión K8s limita imágenes, serviceAccount, volumes, host namespaces, capabilities y labels que el API puede solicitar.
2. **Reducir RBAC del API:** retirar `get/list` innecesarios y `update/patch/delete` globales; limitar deployment mutability a los recursos que realmente reconcilia el operator. El API no obtiene `secrets` verbs. Verificar `pods/log`, NetworkPolicy y ConfigMap verbs por flujo.
3. **Reducir RBAC del worker:** actualizar exclusivamente el Deployment worker necesario; no poder modificar el API deployment. Si la escala requiere más, separar controller con service account dedicado.
4. **Pod Security:** `runAsNonRoot`, `seccompProfile: RuntimeDefault`, `allowPrivilegeEscalation: false`, `capabilities.drop: [ALL]`, rootfs readonly donde el servicio soporte, `/tmp` en `emptyDir` con límites. No aplicar settings incompatibles a Postgres/SeaweedFS sin probar volúmenes.
5. **ServiceAccount:** `automountServiceAccountToken: false` para Postgres, Bifrost, Tika, storage y otros pods sin llamadas Kubernetes. Mantener token solo en API/operator que lo necesiten; rotar/limitar audiencias donde sea viable.
6. **NetworkPolicies:** default deny de ingress; permitir api/worker→dependencias requeridas, Bifrost→DB propia, Tika solo desde API/worker. Egress por destino/puerto; sustituir `0.0.0.0/0:443` cuando se defina egress real (GitHub/proxy/DNS/API-server). No cortar DNS, repos de módulos ni proveedor LLM sin prueba de staging.
7. **Postgres:** separar usuario de runtime de superuser de migración; roles de aplicación y Bifrost con privilegio mínimo y schemas separados. Migración con GRANT/REVOKE idempotente y pruebas de autorización SQL.
8. **Imágenes/manifiestos:** pin de digest/versión en releases, evitar `latest`; alinear Bifrost Helm/Compose; actualizar imágenes obsoletas con SBOM/scan. Revisar manifests demo y job privilegiado separadamente; son tooling dev, no excepciones implícitas de producción.

### Aceptación

- Tests de chart validan ServiceAccount verbs y la ausencia de permiso para mutar API desde worker.
- Renderizado de todos los values de producción no contiene pods privilegiados, rootfs writable no aprobado ni Ingress de servicios internos.
- Prueba de staging demuestra que API crea/deja de crear solo sandboxes válidos y no puede leer secretos de aplicación ni hostPath/hostPID.
- E2E de sandbox, ingest, Bifrost, backups y upgrade Postgres conserva comportamiento funcional.

## W4 — Datasources, SSRF, secretos y límites de parsing (P1)

### Archivos principales

- `gratia-backend/internal/datasources/probe.go`
- `internal/datasources/config_secrets.go`
- `internal/handlers/datasources.go`
- `internal/ssrf/`
- `internal/knowledgesvc/` clients Git/RSS/S3/Drive/SharePoint/Tika
- `internal/extraction/tika.go`
- `internal/configbundle/pack.go` y handlers de import
- `internal/dataagent/` y DuckDB backend

### Cambios propuestos

1. **DSN PostgreSQL estructurado:** eliminar `fmt.Sprintf("host=... user=... password=...")`. Crear configuración pgx estructurada o URL `postgres://` con `url.UserPassword`, host/puerto/dbname/query correctamente escapados. Una entrada de user/password/dbname nunca puede parsearse como otra opción de conexión.
2. **Destino validado:** resolver la identidad de destino de forma canónica una sola vez; validar host/protocolo/puerto con política SSRF antes de abrir socket. Si se permite hostname, controlar resolución/dial para bloquear loopback, link-local, RFC1918/ULA y metadata, salvo allowlist explícita. No seguir redirects en clientes que envían credenciales; si se permiten, volver a validar cada salto y nunca reenviar Authorization/cookies a otro host.
3. **`MergeSecrets`:** preservar un secreto omitido solo si identidad del destino no cambia (tipo, hostname/URL, puerto, database/repo path y usuario, según conector). Si cambia host/repo/tenant, limpiar secretos y requerir nueva credencial. Mantener PUT parcial same-destination compatible y añadir respuesta `has_secret`.
4. **Probe y extract-schema:** aplicar transaction read-only, `statement_timeout`, límite de filas/columnas y tiempo total conforme al item pendiente de TODO. No aceptar multi-statements ni ejecutar mutaciones provenientes del datasource. Diferenciar probe de ejecución de datos.
5. **Tabla de egress:** cada conector declara explícitamente guard SSRF y comportamiento de redirect. Bloquear o configurar con allowlist base URL de LLM, Prometheus, Tika, OIDC, SMTP, HTTP tools, MCP server y avatar fetch; permisos de escritura no conceden egress irrestricto.
6. **Tika:** `io.LimitReader`/límite configurable para response body, timeout total/idle y máximo de archivo/páginas; borrar temporales en todos los errores. Probar response chunked ilimitada y PDF/Office anormalmente grandes.
7. **Config bundle:** límites independientes para bytes comprimidos, bytes expandidos, cantidad de entradas y tamaño por entrada; rechazar rutas absolutas, `..`, symlinks y duplicados antes de extraer; aplicar limite de CPU/time. Import valida permisos y valores igual que CRUD; no puede crear MCP a host interno ni sobreescribir secret store.
8. **DuckDB (M9):** `enable_external_access=false`, desactivar extensiones/install/load y bloquear `ATTACH`, `COPY`, `read_*`/URL/file access que el producto no necesite; file path dentro de un root temporal por ejecución, sin symlink escape. Statement/read timeout y límite de resultados. Validar en DuckDB real, no solo string matching.

### Aceptación

- Prueba DSN offline demuestra host original no cambia ante delimitadores/espacios/opciones en ningún campo; host inseguro denegado.
- Cambio de host borra password/PAT; el mismo host con credencial omitida conserva el secreto si contrato lo requiere.
- Pruebas de todos los conectores cubren RFC1918/loopback/link-local/IPv6/DNS rebinding/redirect externo y allowlist configurable.
- Tika y config bundle permanecen dentro de límites ante input que expande o responde ilimitadamente.
- Query SQL no puede acceder a filesystem, red, extensiones o rutas fuera del workspace; consulta de solo lectura válida conserva funcionalidad.

## W5 — Frontend, contenido no confiable y archivos (P1)

### Archivos principales

- `gratia-frontend/public/lib/v2/assistant-widget.js`
- `public/lib/ui/` y `src/components/ui/Toast.astro`
- `src/layouts/V2Layout.astro`, `src/layouts/AppLayout.astro`
- `public/lib/app/chat.js` y `src/pages/app/index.astro`
- `gratia-backend/internal/handlers/chat_attachments.go`
- `internal/handlers/chat_my_documents.go`
- `internal/middleware/security_headers.go`

### Cambios propuestos

1. **Markdown:** compartir o alinear renderer de `/app` y widget. Escapar texto y atributos (incluido apóstrofe); allowlist solo `https:`, `http:`, `mailto:` y rutas relativas seguras. Rechazar normalizaciones/entidades que se conviertan a `javascript:`, `data:`, `vbscript:` o esquema con whitespace/control chars. `rel="noopener noreferrer nofollow"` en externos. Preferir sanitizer probado con URI policy sobre regex ad hoc.
2. **Pruebas renderer:** `javascript:`, casing mixto, URL percent-encoded, entidades HTML, `data:text/html`, `vbscript:`, `//host`, comillas/atributo y contenido normal Markdown. Verificar que string output no puede disparar script al conectarse a `x-html`.
3. **Toast:** construir DOM con elementos constantes e `textContent` para mensaje; HTML enriquecido solo mediante API separada que admita fragmentos estáticos y no valores arbitrarios. Tests con error de servidor, nombre de fichero y LLM output.
4. **Uploads:** imponer `MaxBytesReader` antes de `ParseMultipartForm`, validar MIME por magic bytes y allowlist en servidor. Rechazar HTML/SVG; al descargar, `X-Content-Type-Options: nosniff`; `Content-Disposition: attachment` salvo tipos raster/PDF explícitamente seguros; respuesta de contenido con `Content-Security-Policy: sandbox; default-src 'none'`. Para riesgo residual, servir ficheros en origen separado.
5. **Personal documents:** no usar content-type inferido por usuario para una vista inline. PDF/raster permitidos bajo política; Office/HTML/SVG como attachment. Verificar ACL de owner de previews, downloads y rutas firmadas.
6. **CSP:** primera etapa `Report-Only` y report sink con redacción; inventariar scripts inline, Alpine estándar/`unsafe-eval`, CDN Monaco/Cytoscape y conexiones reales. Después política enforce con `object-src 'none'`, `base-uri 'self'`, `form-action 'self'`, `frame-ancestors 'none'`, allowlists mínimas. No copiar política genérica sin validar login, widget, SSE, uploads y editor. Plan largo: self-host deps y eliminar `unsafe-inline`/`unsafe-eval` si framework lo permite.
7. **CDN:** self-host Monaco, Cytoscape y fuentes preferido; si se conservan URLs, pin inmutable + SRI donde la carga dinámica/AMD lo permita. Escaneo de CI bloquea versión mutable sin aprobación.
8. **Caché/headers:** `Cache-Control: no-store` en respuestas de API autenticadas y ficheros personales; `private, no-store` en contenido por usuario. Mantener cookies `HttpOnly`, `Secure` bajo HTTPS y `SameSite=Strict`; `Vary` coherente con el método de auth. No habilitar CORS por reflejo.
9. **Dependencias frontend:** subir Astro a versión corregida (Trivy reportó corregido desde 7.2.8; npm audit debe volver a resolver advisory tras lockfile update), revisar compatibilidad de `@astrojs/alpinejs`/plugins, reconstruir estático y repetir Playwright. Separar runtime deps de build-only al interpretar riesgo.

### Aceptación

- Tests de unidad/build y Playwright confirman no ejecución de HTML/JS del modelo, documentos o errores.
- Upload abusivo excede el límite y recibe 413/400 sin memoria no acotada ni almacenamiento parcial.
- Headers comprobados para `/v2`, `/app`, API, SSE, login y file responses; CSP no rompe flujos aprobados.
- `npm audit --omit=dev` sin Critical/High sin excepción documentada; lockfile reproducible.

## W6 — Firma de webhooks y confianza de proxy (P1/P2)

### Archivos principales

- `gratia-backend/internal/webhooks/hmac.go`
- `internal/handlers/hooks_inbound.go`
- middleware de IP/Chi en `internal/server/` y `internal/middleware/`

### Cambios propuestos

1. Definir payload canónico, por ejemplo `timestamp + "." + idempotency-key + "." + raw-body`, con encoding/normalización versionada. Comparar MAC en constant-time.
2. Añadir header/version de firma nuevo; durante migración aceptar formato legado solo hasta fecha/ventana operativa acordada, marcado en métricas. Nunca hacer downgrade silencioso si llega firma v2 inválida.
3. Validar timestamp dentro de skew y guardar idempotency key única por trigger con TTL/retención; mismo body con clave distinta sigue sujeto a política de replay si el contrato requiere entrega única. Limitar tamaño de body y rate limit antes de operaciones costosas.
4. Resolver client IP desde `RemoteAddr` por defecto; procesar forwarded headers solo cuando conexión inmediata pertenece a `TRUSTED_PROXIES` configurados, con cadena de hops conocida. La app no confía en `X-Forwarded-For` arbitrario desde Internet.

### Aceptación

- Tests mutan por separado body/timestamp/key y deben invalidar MAC.
- Replay idéntico devuelve idempotent result; clave nueva dentro del skew no vuelve a ejecutar una acción no idempotente cuando la política diga once-only.
- Probar requests directos con XFF falso y proxy confiable con una/varias IPs.

## W7 — Sesiones, contraseñas, telemetría y controles previos (P1/P2)

1. **M3 sesiones:** revalidar flujo actual login/refresh/logout/password change. Definir rotación de refresh token y revocación server-side por `jti`/family; invalidar sesiones ante logout, cambio/reset de password y reuse de refresh. No aceptar API key para endpoint de cambio de contraseña si permite tomar control de cuenta; exigir prueba de identidad según UX aprobada. Cookies limpias con mismos flags.
2. **M7 Argon2id:** acordar parámetros de producción probados en la máquina objetivo; persistir PHC con parámetros, verificar antiguos y rehash al login si debajo del target. Nunca cortar login de usuarios con hash válido; métricas sin hash ni contraseña.
3. **Trazas/tool invocations:** campo opt-in/explicit consent para exportar prompts, mensajes, tool args y resultados a Langfuse/LangSmith. Redactar credenciales/tokens/headers y PII; limitar acceso y retención de `tool_invocations`; permitir desactivar body capture manteniendo métricas estructurales. Confirmar tests para tool MCP/API.
4. **Prompt injection/RAG:** delimitar documento, crawl, RSS, tool output y chat adjunto como datos no confiables; no convertir contenido recuperado en instrucción de sistema privilegiada. Prompt hardening es defensa secundaria: la autorización per-tool de W1 sigue siendo obligatoria. Añadir corpus adversarial de prompt injection como regression/eval, sin conceder acciones reales en la prueba.
5. **Sandbox:** confirmar entorno/uid/env del runner; pasar allowlist de variables, no heredar secretos de proceso no requeridos. Revalidar bypasses del validator y lectura de snapshot por nombre. Un sandbox solo obtiene un secreto que necesite, con scope/duración acotados; no añadir el platform key a variables globales de subprocess. Reusar controles PSS/NetworkPolicy por sandbox.
6. **Carried-over M9:** se implementa en W4, no como fix independiente que deje una ruta DuckDB sin guard.

## W8 — Dependencias y CI de seguridad (P1)

### Baseline del 2026-10-07

- `govulncheck`: 23 findings con trazas a código llamado; destacan go-git (traversal/symlinks/redirect credential leak), go-billy, Chi (spoofing `X-Forwarded-For`), gRPC, x/crypto/ssh, CIRCL y OTLP HTTP.
- Mínimos de fix reportados por govulncheck: `github.com/go-git/go-git/v5 >= v5.19.2`, `github.com/go-git/go-billy/v5 >= v5.9.0`, `github.com/go-chi/chi/v5 >= v5.3.0`, `google.golang.org/grpc >= v1.83.1`, `golang.org/x/crypto >= v0.56.0`, `github.com/cloudflare/circl >= v1.6.3`, `go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp >= v1.45.0`. Confirmar advisories/fixes con la base actual y compatibilidad antes de editar `go.mod`.
- `npm audit --omit=dev`: 11 paquetes/avisos agrupados (1 crítico, 9 altos, 1 bajo); Astro es dependencia directa. `Trivy` informó además advisories transitivos/dev y un kin-openapi crítico que no se confirmó reachable. No mezclar hallazgos de reachability con lista estática.
- `gosec` produjo 195 findings, muchos de conversión G115; triage por flujo/input, no arreglar masivamente sin análisis.

### Implementación

1. Actualizar dependencias por familias pequeñas: Go direct/runtime primero (go-git/Chi/gRPC/crypto/otel); frontend Astro/plugin/lockfile después. Evitar `go get -u ./...` sin control.
2. Para cada bump, revisar changelog/API, `go mod tidy` solo si hace falta, diff de go.mod/go.sum y pruebas del paquete consumidor; ejecutar `govulncheck ./...` y guardar baseline.
3. Añadir CI least-privilege para build/test, `govulncheck`, npm audit prod, Gitleaks tree/history y Trivy filesystem/image. Pin de actions por SHA o mecanismo central aprobable; scanners con threshold explícito HIGH/CRITICAL y excepción fechada, no `--exit-code 0` en gate.
4. Corregir el target `trivy-container` para escanear imágenes que produce hoy el Makefile (`gratiamesh-api`, worker, MCP runner), no nombre obsoleto. No afirmar contenedores limpios si target no existe.
5. Publicar `SHA256SUMS`, SBOM/provenance para releases en subtask aparte si Release Engineering aprueba; no bloquea los fixes de explotación.
6. Escaneo de secretos: árbol, ramas/tags e historial Git. Para una clave genuina, identificar todos los consumidores, revocar/rotar y revisar logs; borrar del tip no invalida copias históricas.

### Aceptación

- `govulncheck ./...` no reporta advisories alcanzables sin ticket/excepción justificada.
- `npm audit --omit=dev` sin Critical/High no aceptadas; Astro y runtime deps versionados y build/e2e correctos.
- CI bloquea un fixture de secret de prueba controlado, no filtra valores y permite falsos positivos documentados por fingerprint/path con owner/expiry.
- Cada imagen release generada tiene resultado de scan asociado a digest real.

## 5. Secuencia y dependencias de implementación

| Wave | Work packages | Prerrequisitos | Criterio para avanzar |
|---|---|---|---|
| 0 | Repros, matriz RBAC, inventario de egress/config | Aprobación de prioridad; no requiere migración | Tests rojos deterministas y baseline capturado |
| 1 | W1 authz; W2 JWT/Ingress/Secret fail-closed | W0; inventario de roles/values y rollback de acceso admin | Matriz de autorización verde; render de producción fail-closed |
| 2 | W4 DSN/secret merge; W5 XSS/adjuntos; dependencias Go/frontend | W0; W1 para controlar actores que pueden configurar conectores | Regression suites y scanner de reachability limpios o excepciones aprobadas |
| 3 | W3 K8s/Compose, W6 webhooks, W7 sesiones/DuckDB/telemetría | W1; compatibilidad operator y decisión de contrato webhook | Staging upgrade/rollback, e2e de sandbox/ingest y pruebas replay |
| 4 | W8 CI, Gitleaks historia, QA independiente | Implementaciones anteriores y branch actualizado | QA frío aprueba diff, suite, manifests, secretos egress |

Las fases 1 y 2 pueden organizarse como tarjetas paralelas si cada una tiene QA separado; ninguna modifica la matriz RBAC sin coordinar dependencias. W1 bloquea despliegue multiusuario expuesto hasta cerrar el bypass.

## 6. Estrategia de pruebas y verificación

### Go/backend

- Unit: `internal/rbac`, `internal/tools/platform`, `internal/auth`, `internal/datasources`, `internal/webhooks`, `internal/ssrf`, `internal/configbundle`, `internal/extraction`, `internal/dataagent`.
- Handler/server: pruebas con usuario/permiso realista para `internal/handlers` y `internal/server`; no sustituir `RequirePermission` por `ContextWithUserID` solamente.
- Tests de parser DSN no abren sockets; SSRF usa resolver/transport falso; Tika y webhook usan `httptest` limitado; DuckDB corre en tempdir aislado.
- Integración: `make test` con Postgres de test y `search_path=gratia,public`; revisar y aislar pruebas no herméticas conocidas de background jobs/autoscaling. Ejecutar `make test-all` como gate final donde E2E/runtime estén disponibles.
- `go test -race` en authz/tool registry/secret merge/session invalidation cuando el paquete lo permita.

### Frontend/browser

- Vitest/unit para URL policy/renderer/Toast; Playwright para `/v2` shell, tool UI y archivos como usuario admin, analyst y readonly.
- Probar notificación de CSP Report-Only sin recoger cuerpos/secretos; transición a enforce solo tras revisar reports.
- `npm ci`, audit prod, build Astro, tests E2E del flujo login/logout/chat/upload/editor.

### Infraestructura

- `helm lint` y `helm template` para values dev, prod, HA, API-only/worker-only; validar por script políticas de Ingress, secrets, podSecurityContext, SA y network policies sin hacer dump de valores.
- Compose config/render parseado con redactado; comprobar `docker inspect` de puertos, usuario, mounts y capabilities en staging.
- Staging k3s: service-account can-i, intento bloqueado de montar Secret/hostPath, runner válido, Postgres migration/runtime permissions, DNS/egress mínimo.
- Rollback: helm rollback previo probado; aplicación compatible con migración expand-contract; no ejecutar migración destructiva junto con cambio de rol sin backups verificados.

### Security gates

- Repetir `govulncheck ./...`, `npm audit --omit=dev`, Gitleaks árbol e historial, Trivy fs+imágenes, gosec y Staticcheck.
- Clasificar cada finding: confirmado reachable, no reachable, false positive, compensating control. Guardar evidencia y versión DB del scanner.
- No aceptar salida `exit 0` de Trivy si el target inspeccionado es inexistente o vacío.

## 7. Rollout, compatibilidad y rollback

1. Desplegar primero a staging con copia de datos redactada y Secret nuevo; validar `/health`, login de admin, shell analyst/readonly, chat operator, conectores, sandbox, uploads y webhooks.
2. Migraciones solo aditivas primero. Para el catálogo RBAC, usar permiso efectivo por el service existente; backfill idempotente y auditar conteos antes/después. No eliminar grants legacy ni columna `users.role` en esta wave.
3. Habilitar logs métricos de denegación sin registrar bodies, tokens ni config. Revisar falsos denies durante período de observación acordado; no abrir permisos globales como rollback.
4. En rollout de Secret: validar secret nuevo, reiniciar consumidores que leen env al crear container/pod, verificar uso del nuevo y revocar anterior. Mantener procedimiento de acceso break-glass fuera de Git.
5. En CSP y firma webhook, usar modo report-only/versionado compatible con ventana finita. No mantener formatos inseguros sin expiry.
6. Criterios de rollback: bloqueo de acceso de superadmin, pérdida de ingest/chat esencial, sandbox no puede cumplir aislamiento, webhook v2 rechaza clientes válidos o política egress corta dependencias necesarias. Rollback solo al último artifact conocido, conservando bloqueo de exposición severa cuando sea posible.

## 8. Checklist de cierre

- [ ] W1 parcial: gates `chat.execute` y permiso por acción implementados; faltan pruebas integrales con roles analyst/readonly y revisión ACL owner/recurso.
- [ ] W2 pendiente: contrato `existingSecret`, rechazo de todos los placeholders y ausencia de secretos en values/ConfigMaps; no validar todavía un install productivo.
- [ ] W3 pendiente: RBAC least-privilege API/worker, aislamiento de sandbox, SecurityContext/PSA y NetworkPolicies.
- [ ] W4 parcial: tranche 1 y tranche 2 implementadas y publicadas; faltan matriz egress completa y cierre de residuos DuckDB/stores descritos en §12; sin rollout.
- [ ] W5 parcial: renderer Markdown y Toast mitigados; adjuntos/archivos, CSP, CDN/SRI y caché sensible no-store pendientes.
- [ ] W6 pendiente: firma vinculada a timestamp/key/body; pruebas replay e IP spoof.
- [ ] W7 pendiente: decisiones y compatibilidad para M3/M7/M9 y telemetría.
- [ ] W8 pendiente: advisories alcanzables, CI escaneando artefactos correctos y Gitleaks de historia completo.
- [ ] QA independiente global del alcance completo y todas las suites herméticas; actualmente las revisiones W4 tranche 1–2 pasaron sin bloqueos, con exclusiones anotadas.
- [x] Para W4 tranche 2: documentación, seguimiento, revisión independiente, verificaciones disponibles y commit/push actualizados.

## 9. Decisiones que el PO debe confirmar antes del código

1. **Cerrado para la ola 1:** el PO autorizó iniciar remediación de seguridad local. Antes de desplazar el bare-metal del roadmap, confirmar el orden de ejecución de las próximas olas.
2. ¿Mantener el alcance en hallazgos confirmados P0/P1 y tratar M3/M7/M9 como tarjetas separadas ya presentes en TODO, o cerrar también esos carryovers en la misma wave?
3. Para Ingress de administración, mantener el patrón recomendado: servicios internos sin host público; cualquier acceso excepcional exige auth/IP allowlist y revisión de red.
4. Para webhooks, ¿aceptar versión de firma v2 con período de transición finito y fecha de retirada v1?

La autorización del PO cubre la ola 1 de código/config local descrita en §10. No autoriza rotar credenciales de un entorno productivo ni aplicar charts en producción.

## 10. Ejecución — ola 1 (2026-10-07)

### Cambios implementados en el árbol local

- **AUTH-01, mitigación central:** se exige `chat.execute` en agent run, playground/chat session run, `/v1/chat/completions` y `POST /v1/responses`. `PlatformTool.Run` comprueba el permiso efectivo asignado a la acción antes de ejecutar; el catálogo contiene política para las 161 acciones registradas y una acción desconocida queda denegada. Se dejó `ui.admin_access` solo como gate de shell, sin usarlo como policy de herramienta. Algunas acciones de gestión sin permiso dedicado usan conservadoramente `users.manage`.
- **Exposición de config MCP:** los resúmenes de platform tools ya no devuelven `mcp_servers.config`.
- **JWT y Compose:** `NewTokenService` rechaza marcadores de valores de desarrollo/placeholder además de secretos cortos; Compose dev/prod requiere `JWT_SECRET`. `make bare-env` ahora genera 32 bytes CSPRNG si falta o es débil, preserva el secreto válido en `.env` local y aplica modo `0600`. Se rotó el JWT local ignorado por Git; API/worker se recrearon y `/health` volvió a 200. Esto invalida sesiones previas del entorno local.
- **Ingress prod:** `values-prod.yaml` ya no enruta Bifrost, SeaweedFS ni Tika; permanece solo el host principal de GratiaMesh.
- **XSS frontend:** el renderer del asistente valida esquemas y deniega URL ejecutables/ambiguas antes de `x-html`; el Toast construye nodos y asigna mensajes con `textContent`, y limita el tipo a variantes conocidas.
- Se ejecutó `make frontend-embed` para sincronizar la UI al `go:embed`; el API local se reinició durante Air y se verificó health después de recrear el contenedor.

### Verificación de la ola 1

- `go test -count=1 ./internal/auth ./internal/tools/platform ./internal/server ./internal/rbac` pasó. Un full `go test -count=1 ./...` anterior pasó; el rerun final tuvo un único fallo ambiental en `internal/autoscaling/TestReconcileWorkerDryRunWritesEvent` (`desired=4 want 2`) con 12 jobs `pending` en la DB compartida; todos los demás paquetes pasaron. Repetir el full suite con background jobs quiescentes.
- Pruebas del generador de `.env`: 3/3 pasaron; pruebas frontend de esquema seguro y Toast: 5/5 pasaron.
- `npm run build` pasó (52 páginas Astro); `docker compose config --quiet` pasó para overlays dev y prod.
- `helm lint` pasó y el render del Ingress de `values-prod.yaml` contiene solo `gratiamesh.prod.local`.
- API local: `/health` respondió HTTP 200 tras recrear el contenedor con el JWT fuerte.

### Pendiente después de la ola 1

- **W1 parcial:** falta una prueba integral con roles analyst/readonly a través de auth real; revisar autorización owner/recurso en lecturas y compactación de sesiones.
- **W2 parcial:** values prod aún tienen placeholders; falta contrato `existingSecret` y validación Helm que bloquee defaults inseguros. No se desplegó Helm prod ni se rotaron credenciales externas.
- **W3 pendiente:** RBAC Kubernetes least-privilege API/worker, aislamiento de sandbox namespace, SecurityContext/PSA y NetworkPolicies.
- **W4 parcial, tranche 1 y 2 publicadas:** queda completar la matriz de egress y, al incorporarse, aplicar el hardening read-only a `extract-schema` (hoy no existe ese job/route). Follow-up en curso separa DuckDB bootstrap/query y hace obligatorio `GetLimited` para todos los stores; aún requiere review/commit. No se hizo rollout.
- **W5 residual:** adjuntos/documentos inline, CSP, CDN/SRI y `no-store`.
- **W6–W8:** firma/replay y trusted proxies; sesiones M3/Argon2 M7/telemetría; upgrades de dependencias/CI y escaneo completo de historial Git.
- Las mitigaciones locales están committeadas en `main`; la producción y credenciales reales requieren coordinación y verificación operativa, no se modifican automáticamente.

## 11. Ejecución — ola 2 W4 tranche 1, commit `2e9c4364` (2026-10-07)

### Cambios verificados y publicados

- `internal/datasources/probe.go`: el DSN PostgreSQL se construye como URI `postgres://` usando `url.UserPassword`, `url.PathEscape`, `net.JoinHostPort` y query encoding; campos `user`, `password`, `database` ya no pueden inyectar `host`, `port` o `sslmode`.
- `internal/datasources/config_secrets.go`: `MergeSecrets` conserva credenciales solo si la identidad de destino coincide. Compara endpoint/host/database/repository/site/tenant/client anidados; incluye `endpoint_url` y bucket S3; al cambiar o no poder comprobar identidad, descarta secretos heredados. La regla también afecta import de config bundle.
- `internal/extraction/tika.go`: lectura del response limitada a 64 MiB por defecto; `LimitReader` corta salida mayor y devuelve error sin procesarla.
- `internal/configbundle/pack.go`: límites de 64 MiB comprimido, 128 MiB del stream tar expandido (incluye headers/PAX/GNU metadata), 256 entradas visibles y 32 MiB por archivo, conservando validación de paths.
- `internal/tools/platform`: las comprobaciones legacy `requireAdmin` dentro de acciones revalidan el permiso HTTP-equivalente establecido por `PlatformTool.Run`; invocación directa mantiene fallback `ui.admin_access`.

**Revisiones independientes:** se corrigieron el `endpoint_url` S3 ausente del identificador de destino, el bypass PAX/GNU y el permiso cross-agent que heredaba `tools.read`. Las revisiones posteriores no encontraron bloqueos; el control cross-agent usa `requirePerm(..., ui.admin_access)` explícito. El test añadido cubre la selección del permiso, no el flujo completo con un usuario/DB real.

### Verificación

- RED→GREEN: parser DSN offline demuestra que opciones metidas en user/password/database no cambian host/port; merge conserva secretos en el mismo destino y los descarta al cambiar host/client identity o endpoint S3.
- RED→GREEN: tests Tika para response en el límite y sobre el límite; tests configbundle para bytes comprimidos, expansión total, número de entradas y PAX metadata.
- `go test ./internal/datasources ./internal/configbundle ./internal/extraction ./internal/tools/platform` pasó.
- El full suite sin filtros volvió a fallar únicamente en `internal/autoscaling/TestReconcileWorkerDryRunWritesEvent` (`desired=4 want 2`); la DB compartida tenía 12 jobs `pending`, ruido conocido por estado global. Un rerun `go test -count=1 -skip '^TestReconcileWorkerDryRunWritesEvent$' ./...` pasó en todos los paquetes; el test omitido no fue cambiado.

### Pendiente identificado al cerrar tranche 1

Inventario egress/SSRF, cuerpo multipart antes de bufferizar, read-only/timeout y DuckDB M9 quedaron para la tranche 2. Los cambios verificados se detallan a continuación; ningún endpoint de producción se probó ni se cambió.

## 12. Ejecución — ola 2 W4 tranche 2 (2026-10-07, sin rollout productivo)

### Cambios implementados y verificados (commit en main; sin rollout)

- PostgreSQL probe: conexión `pgx` construida desde URL; `default_transaction_read_only=on`, `statement_timeout=5000ms`, context timeout de conexión 10s y `ssrf.SafeDialContext` que resuelve/pinea la IP pública al conectar.
- Imports multipart y S3-key: body total multipart capado a 65 MiB antes de parsear; file parts van a disco (`maxMemory=0`), con reserva Go de hasta 10 MiB para non-file fields; artifact cap 64 MiB. El contrato `storage.Store` exige `GetLimited`; S3 lee como máximo `limit+1` y devuelve 413 antes de parsear. Tests verifican límite, selección de API y 413.
- SSRF: `SafeHTTPClient` no usa proxy ambiental, revisa redirects y fija DNS; allowlist privada exacta `host:port` (puerto obligatorio) disponible solo para excepciones operativas. Inline S3 recibe dicho client safe. MCP invoke/probe usa fetch safe, bloquea URL userinfo y redirects, bloquea destinos privados no autorizados, limita respuesta MCP a 4 MiB y probe a 1 MiB. `GRATIA_MCP_ALLOWED_PRIVATE_HOSTS` se expone en Compose y Helm API como excepción vacía por defecto; runners del operator `:8080` se permiten por su forma exacta.
- DuckDB (solo build tag `duckdb`): `DUCKDB_ENABLE_EXTERNAL_ACCESS` habilita una conexión bootstrap corta para CSV/Parquet bajo `DUCKDB_SOURCE_PATH`; tras materializar y cerrar, el backend reabre la base con external access desactivado para consultas. Si el path configurado es `:memory:`, usa un archivo temporal y lo elimina al cerrar. SQL sigue validándose en `Query` (solo tabla `data`, sin subqueries ni funciones file/network); Helm mantiene source desactivado por defecto y permite un PVC opcional `readOnly` con `sourcePath == mountPath`. Tests tagged comprueban estado false tras bootstrap y cleanup del archivo temporal.

**Revisión independiente de tranche 2 y follow-up:** PASS, sin hallazgos bloqueantes. Esta follow-up añade límite obligatorio `GetLimited` a cada `storage.Store`, cobertura handler 413, bootstrap DuckDB separado del query runtime y lifecycle del timeout de `Rows`.

### Verificación

- RED→GREEN: DSN PostgreSQL `pgx.ParseConfig` confirma opciones read-only/timeout y el dialer SSRF-safe; body multipart oversize se rechaza antes de parsear y sus temporales se limpian; S3-key import lee como máximo `limit+1` y rechaza artefactos >64 MiB antes de parsearlos.
- RED→GREEN: allowlist SSRF bloquea IP privadas por defecto, solo acepta endpoints exactos autorizados; pruebas MCP cubren bloqueo, excepción, probe y redirects.
- RED→GREEN: pruebas DuckDB con `CGO_ENABLED=1 go test -tags duckdb ./internal/dataagent -run '^TestDuckDBBackend_' -skip '^TestDuckDBBackend_E2E_ClusterSmoke$'` pasaron. El E2E cluster smoke no se ejecutó por el schema de PG local sin `llms.api_key`; no es una prueba de producción.
- Suite Go: `go test -count=1 -skip '^(TestReconcileWorkerDryRunWritesEvent|TestClaimPriorityOrder)$' ./...` pasó en todos los paquetes; `./internal/jobs` pasó en una ejecución aislada sin omitir pruebas. Ambos casos omitidos son sensibles al estado/contención de la BD compartida; `TestReconcileWorkerDryRunWritesEvent` ya estaba documentado como no hermético.
- E2E dirigido `e2e/console/import-export.spec.ts`: 2/2 pasó. La suite amplia `make test-e2e-bare` superó el límite de ejecución del entorno; no se reporta como pasada.
- `helm lint` pasó; se renderizaron 26 objetos con parser que rechaza claves duplicadas y se comprobó unicidad de `env`; el PVC opcional sale `readOnly` y mismatch `sourcePath`/mount hace fallar el render. Compose bare dev/prod `config --quiet` pasó.
- API local `/health`: HTTP 200; sin despliegue/rollout.

### Riesgos residuales W4

- `DUCKDB_ENABLE_EXTERNAL_ACCESS=true` habilita acceso externo solo en la conexión bootstrap durante la carga CSV/Parquet; el query connection posterior reabre con el flag false. El riesgo residual es la exposición del worker durante esa fase de carga, reducida por root allowlist y montaje read-only; no habilitar sources no confiables.
- Revisar la matriz completa de egress del proceso frente a la topología del despliegue (destinos operator-configured como Bifrost/Tika/Prometheus/Langfuse/TextGraph usan DNS privado deliberadamente). MCP privados exigen excepción exacta; no habilitar rangos.
- El contrato `storage.Store` ya exige `GetLimited`; S3 implementa límite durante streaming. Implementaciones en memoria validan tamaño sobre el objeto existente, sin lectura de red adicional.
- `SchemaExtractJob` / `extract-schema` no aparece implementado en el repositorio actual; el probe está protegido. Repetir auditoría y usar sesión read-only/timeout en cuanto se incorpore el extractor.
- No se validó el contrato completo de External Secrets/Helm ni se rotaron secretos productivos.

## 13. Decisiones posteriores


1. External Secret contract para Helm (`existingSecret` y claves requeridas) antes de habilitar un install prod usable; hasta entonces la protección es parcial.
2. Si M3/M7/M9 se cierran dentro de una misma wave o siguen tarjetas P0 independientes.
3. Protocolo de transición versionado para la firma webhook v2 y fecha de retirada v1.
4. Alcance del escaneo Gitleaks histórico (ramas, tags y mirrors) y política de revocación ante secreto real.

La documentación y los cambios locales de las olas 1–2 no aplican cambios a un despliegue productivo.
