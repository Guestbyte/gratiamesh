# KPIs del panel de inicio (Home)

Endpoint: `GET /api/v1/dashboard/stats` (requiere sesión **admin**).

| KPI | Origen en BD / lógica | Utilidad |
|-----|----------------------|----------|
| **Usuarios (total)** | `COUNT(users)` | Tamaño del directorio de cuentas |
| **Usuarios habilitados** | `COUNT` con `enabled=true` | Cuentas que pueden iniciar sesión |
| **Administradores** | `COUNT` con `is_admin=true` | Supervisión de roles |
| **LLMs (total)** | `COUNT(llms)` | Tamaño del catálogo de modelos |
| **LLMs activos** | `COUNT` con `enabled=true` | Modelos disponibles para uso |
| **Proveedores distintos** | `COUNT(DISTINCT provider)` | Diversidad de backends (OpenAI, etc.) |
| **Agents (total)** | `COUNT(agents)` | Catálogo de agentes / copilots Light |
| **Agents habilitados** | `COUNT` con `enabled=true` | Expuestos como `agent:{indicator}` |
| **Datasources (total)** | `COUNT(datasources)` | Fuentes SQL, Git, S3, SharePoint, Drive, SMB, Graph |
| **Datasources habilitados** | `COUNT` con `enabled=true` | Entradas activas del catálogo |
| **Suscripciones** | `COUNT(subscriptions)` | Automatizaciones programadas (cron) |
| **Suscripciones con ejecución** | `last_execution IS NOT NULL` | Cuántas han corrido al menos una vez |
| **Sesiones activas** | sesiones no expiradas en `sessions` | Aproximación de concurrencia / uso |
| **Tamaño fichero BD** | `stat()` del fichero SQLite (`DATABASE_URL`) | Uso de disco del almacén local; `0` con `:memory:` |
| **Lag event loop (último)** | Tarea de fondo: `asyncio.sleep(50ms)` vs tiempo real | Si sube mucho, el bucle asyncio va retrasado (CPU en hilo, bloqueos, o demasiada carga concurrente) |
| **Lag event loop (pico ~3s)** | Máximo en ventana deslizante (~60 muestras) | Detecta picos puntuales aunque el último valor ya haya bajado |
| **Versión** | `Settings.version` (env / `VERSION` / Docker) | Trazabilidad del despliegue |

Los dos campos de lag se exponen como `event_loop_lag_ms_last` y `event_loop_lag_ms_window_max` en JSON. Con **varios workers** de uvicorn, cada proceso mide su propio loop; el valor corresponde al worker que atendió el request.

Con **BD vacía** (salvo seed mínimo) los contadores numéricos son **0** o los valores del seed; la UI muestra los mismos bloques con ceros.

**No cubierto aún (ideas futuras):** métricas de uso de `/raw/v1/chat/completions`, latencias de red agregadas, o ejecuciones por suscripción (requeriría tablas de telemetría nuevas).
