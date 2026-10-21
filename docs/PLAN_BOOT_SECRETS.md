# PLAN_BOOT_SECRETS.md — Secretos de arranque, UI y restauración

> **Estado:** propuesta. No hay cambio de runtime hasta que se acepte.
> **Relación:** [CONFIG_IMPORT_EXPORT_PLAN.md](CONFIG_IMPORT_EXPORT_PLAN.md) (bundle de definiciones, modos A/C), `internal/cryptoenvelope` (WSE1/WSE2), chart `deploy/k3s-dev/helm/gratiamesh/templates/api-secret.yaml`, `deploy/compose/`.

## 1. Veredicto

No pasar `JWT_SECRET`, `GRATIA_DATA_KEY`, `AI_MEMORY_TOKEN_PEPPER` ni `GRATIA_MCP_PUBLISH_KEY` a la UI como fuente de verdad.

Esos valores tienen que seguir fuera de Postgres, en un secreto de plataforma con los mismos nombres en Docker Compose y en Kubernetes. La UI administra la configuración de producto. No administra la clave que abre la base ni la que firma la sesión.

Una instalación compose limpia puede generar ese secreto una vez, en el instalador, y montarlo igual en los dos entornos. La persona que instala no rellena un `.env` a mano. El proceso tampoco inventa claves distintas en cada arranque: dos instalaciones reproducibles salen del mismo material, no de un `openssl` dentro del contenedor.

## 2. Por qué la variante «todo en Postgres y en la UI» es peor

| Idea | Qué rompe |
|------|-----------|
| Guardar el JWT solo en `app_settings` | Quien restaura un dump sin la clave que lo descifra no puede iniciar sesión. Tampoco puede abrir la UI para arreglarlo. |
| Cifrar el JWT con una clave que también está en Postgres | El dump contiene la clave y el sobre. Cualquier copia de la base firma sesiones y abre el resto de secretos. |
| Dejar que Settings escriba el token de ai-memory | Hoy el entorno gana sobre la fila (`RootToken` en `internal/agentmemory/root_token.go`). La UI puede guardar otro token y el sidecar sigue aceptando el antiguo. |
| Rotar el pepper desde la UI | El binario ai-memory no lee Postgres. El pepper es material de arranque de su volumen SQLite. Cambiarlo invalida las API keys ya emitidas y deja el volumen inservible si no coincide. |
| Generar la clave de datos en el primer boot, dentro del volumen, distinta en cada sitio | Docker y Kubernetes dejan de ser el mismo despliegue. Un backup de Postgres no abre en el otro sitio. GitOps no puede repetir el entorno. |

`GRATIA_DATA_KEY` ya existe para que el JWT deje de ser la clave de cifrado. Un sobre WSE2 se abre con esa clave. Un sobre WSE1 antiguo se abre con `GRATIA_DATA_KEY`, `WEBHOOK_SECRET_KEY` o `JWT_SECRET`. Por eso rotar el JWT hoy puede dejar ilegibles secretos viejos si nunca se fijó `GRATIA_DATA_KEY`.

## 3. Inventario

| Secreto | Quién lo crea hoy | Quién lo consume | ¿Puede ser solo una fila de PG? | UI |
|---------|-------------------|------------------|----------------------------------|----|
| `GRATIA_DATA_KEY` | Vacío en el chart (`apiConfig.dataKey: ""`). Try no lo define. | `cryptoenvelope` al sellar SMTP, token de memoria, conectores. | No. Es la clave que abre esas filas. | No debe editarla. |
| `JWT_SECRET` | `prepare_env.py` (aleatorio de 32 bytes) o el chart (`dev-secret-change-in-prod`, valor débil que `auth.NewTokenService` rechaza por contener `dev-secret`). | Firma de la cookie. También descifra sobres WSE1. | No como única copia. | Solo lectura: huella y fecha. Rotar cierra sesiones y es un procedimiento de operador. |
| `GRATIA_MCP_PUBLISH_KEY` | Literal `dev-mcp-key` en `env.dev.example` y en el Secret del chart. | Cabecera `X-Gratia-MCP-Key` entre api y runners MCP. | El api podría leerla de PG, pero el pod del runner igual necesita el valor en su entorno. | No un campo de texto. Rotación = publicar de nuevo los sandboxes. |
| `AI_MEMORY_ROOT_TOKEN` | `memory-secrets.sh`. En el chart, `aiMemory.rootToken` obligatorio si el sidecar está activo. | Proceso ai-memory (`AI_MEMORY_AUTH_TOKEN`) y el cliente admin de Gratia. | Copia cifrada sí (`memory_config.root_token_enc`). El proceso sidecar no la consulta. | URL, interruptor y modo de provisión sí. El token, no, mientras el entorno esté definido. |
| `AI_MEMORY_TOKEN_PEPPER` | `openssl rand` en `memory-secrets.sh`. En el chart, obligatorio con el sidecar. | Solo ai-memory (`AI_MEMORY_AUTH__TOKEN_PEPPER`). Gratia no lo lee. | No. Va con el PVC de ai-memory. | No. Un botón de rotación sería destructivo. |

La contraseña de Postgres, las claves S3 y las de proveedores no son este plan. Las de producto que ya se sellan en la base siguen el bundle de import/export.

## 4. Contrato igual en Docker y Kubernetes

Un despliegue reproducible comparte nombres y significado, no el fichero donde se guardan.

| Clave | Compose | Helm |
|-------|---------|------|
| `GRATIA_DATA_KEY` | secreto de plataforma, inyectado a api y worker | `api-secret`, misma clave |
| `JWT_SECRET` | igual | igual |
| `GRATIA_MCP_PUBLISH_KEY` | api, worker y runners | `secretKeyRef` en api y en los pods MCP |
| `AI_MEMORY_ROOT_TOKEN` | solo si el sidecar está activo; el contenedor lo recibe como `AI_MEMORY_AUTH_TOKEN` | igual, Secret de api referenciado por el Deployment de ai-memory |
| `AI_MEMORY_TOKEN_PEPPER` | sidecar como `AI_MEMORY_AUTH__TOKEN_PEPPER` | igual |

Lo que no es secreto (imagen, réplicas, URL interna `http://ai-memory:49374` o el Service DNS del chart, perfil memory) vive en Compose y en values. No se copia desde la UI de un entorno al otro.

Generar el material en el primer boot del contenedor rompe ese contrato: el segundo réplica, un pod nuevo o un `helm upgrade` no ven la misma clave si el volumen aún no existe o no es el mismo.

## 5. Backup, migración e import/export

Hay cuatro artefactos distintos. Mezclarlos es lo que hace irrecuperable un entorno.

| Artefacto | Qué contiene | Qué no contiene |
|-----------|----------------|-----------------|
| Secreto de plataforma | Las cinco claves de la tabla anterior | Agentes, chunks, ficheros |
| Dump de Postgres | Filas, incluidos sobres WSE1/WSE2 | La clave que los abre. Usuarios y sesiones firmadas con el JWT de origen |
| Volumen ai-memory | SQLite y backups internos del sidecar | El pepper, si no se guardó junto al volumen |
| SeaweedFS | Objetos de conocimiento y branding | |
| Bundle de configuración (modo A o C) | Definiciones. Modo C lleva secretos de producto bajo una passphrase elegida en esa exportación | JWT, data key, pepper, clave MCP. Usuarios. Vectores. Ver [CONFIG_IMPORT_EXPORT_PLAN.md](CONFIG_IMPORT_EXPORT_PLAN.md) |

### Restaurar el mismo entorno (disaster recovery)

Hace falta el secreto de plataforma **y** el dump **y** el volumen de ai-memory **y** Seaweed, de la misma generación. Con otra `GRATIA_DATA_KEY`, los sobres no abren. Con otro pepper, el volumen de memoria no encaja. Con otro JWT, las cookies viejas mueren; el login con usuario y contraseña de la base sigue funcionando, que es lo correcto.

### Pasar configuración a otro entorno (dev → prod, Docker → Kubernetes)

Usar el bundle. Modo A deja los secretos del destino. Modo C los lleva cifrados con una passphrase que no es `GRATIA_DATA_KEY`. El destino conserva su propio secreto de plataforma. No se copia el JWT ni el pepper. Después del import, el admin rellena en Settings lo que el modo A omitió (claves de proveedor, conectores).

Copiar el dump de Postgres encima de un destino que ya tiene otra data key deja los secretos sellados ilegibles. No es una migración de configuración; es un clon, y solo funciona si el secreto de plataforma viaja con el dump.

### Lo que este plan no mete en el bundle

`JWT_SECRET`, `GRATIA_DATA_KEY`, `AI_MEMORY_TOKEN_PEPPER`, `GRATIA_MCP_PUBLISH_KEY`, `AI_MEMORY_ROOT_TOKEN`. Si hiciera falta clonar el trust root a propósito (un DR), se restaura el secreto de plataforma por el canal del orquestador (Secret de Kubernetes o fichero de Compose), no por Import/Export.

## 6. Qué puede hacer la UI admin

| Control | Seguro | Motivo |
|---------|--------|--------|
| Branding, cuotas, modelos, URL de ai-memory, activar memoria | Sí | Ya está en `app_settings`. No abre la base ni firma sesiones. |
| Claves de proveedor y conectores | Sí | Se sellan con `GRATIA_DATA_KEY` y el bundle ya sabe omitirlas o llevarlas en modo C. |
| Ver «hay token de memoria» | Sí | No muestra el valor. |
| Escribir otro root token si el entorno ya trae `AI_MEMORY_ROOT_TOKEN` | No | Crea dos verdades. El código actual deja ganar al entorno. |
| Editar pepper, data key o JWT | No | Destruye sesiones, sobres o el volumen de memoria. El api no debe tener permiso de escribir el Secret de Kubernetes: una sesión admin comprometida rotaría la raíz. |
| Rotar la clave MCP | Solo como operación que republica runners | El valor nuevo tiene que llegar a pods que ya existen. Un campo en Settings no lo hace. |

## 7. Plan de implementación, si se acepta

No se ejecuta con este documento.

1. **Secreto de plataforma único.** Un fichero o Secret con las cinco claves, nombres idénticos en Compose y Helm. Try y el chart dejan de arrancar en producción con `dev-mcp-key` o con un JWT que contenga `dev-secret`. Instalación nueva: el instalador genera el material una vez y lo monta. No hay generación silenciosa dentro del proceso.
2. **`GRATIA_DATA_KEY` obligatoria en instalaciones nuevas.** Los sobres nuevos salen en WSE2. El JWT solo firma sesiones. Los sobres WSE1 siguen abriéndose con la clave vieja durante la vida de esos datos.
3. **Settings no escribe el root token cuando el entorno ya lo define.** La pantalla muestra que lo gestiona el secreto de plataforma. La URL y el interruptor siguen siendo editables.
4. **Runbook de tres restores** en la documentación de operaciones: DR completo, migración de definiciones (bundle A/C), y el fallo «dump sin data key».
5. **Fuera de este corte:** rotación automática desde la UI, meter el pepper en Postgres, un init container que lea el token sellado para arrancar ai-memory.

Complejidad del corte 1–4: `M`. Superficie: `deploy/compose/`, `deploy/bare`, chart Helm, Settings de memoria, `docs/OPERATIONS.md`. Riesgo: medio en el arranque (un entorno que hoy depende del JWT débil del chart deja de subir hasta tener un Secret real). Verificación: `deploy/compose` en Docker y un render del chart con el mismo conjunto de claves; un dump restaurado con la data key abre un sobre; el mismo dump con otra data key falla cerrado; import modo A no trae JWT ni pepper.

## 8. Decisión que hace falta

Aceptar este corte (secreto de plataforma mínimo, UI solo para configuración de producto) o rechazarlo y mantener el `.env` actual, incluidos los valores débiles del chart y del ejemplo.
