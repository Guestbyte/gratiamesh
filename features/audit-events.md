# Auditoría (SofIA Light)

## Tabla `audit_events`

| Campo | Uso |
|-------|-----|
| `created_at` | Momento UTC del evento |
| `actor_user_id` / `actor_username` | Usuario autenticado (si aplica); username duplicado por si se borra el usuario |
| `event_kind` | `http` · `auth` · `data` · `system` · `raw` |
| `action` | Resumen: `POST /api/v1/llm`, etc. |
| `method` / `path` / `status_code` | Petición HTTP y resultado |
| `resource_type` / `resource_id` | Heurística por ruta (`user`, `llm`, `subscription`, `raw_chat`, …) |
| `ip` / `user_agent` | Cliente (UA truncado) |
| `detail_json` | JSON acotado (p. ej. `request_id`); sin secretos |

## Qué se registra (v1)

1. **HTTP (middleware)**  
   - `POST` / `PUT` / `PATCH` / `DELETE` sobre `/api/v1/*`, excepto `health`, `ready`, `version` y el propio listado `audit-events` (evita ruido).  
   - `GET` en `/api/v1/auth/*` y `/api/v1/dashboard/*` (accesos sensibles).  
   - No se registran listados masivos GET (`/llm`, `/subscriptions`, …) para no llenar la BD.

2. **Raw**  
   - `POST /raw/v1/chat/completions` — `event_kind=raw`.

3. **No incluido en v1** (ampliación futura)  
   - Eventos `data` explícitos con diff antes/después en CRUD.  
   - Login fallido con detalle (solo status vía HTTP si se amplía GET auth).  
   - Export/import snapshot: las peticiones HTTP ya generan filas si usan POST/PUT a endpoints cubiertos.

## API

- `GET /api/v1/audit-events` — admin; query: `skip`, `limit`, `event_kind`, `action_contains`, `path_contains`, `resource_type`, `resource_id`, `actor_username_contains`, `status_code`, `from_ts`, `to_ts`.

## Retención

- Tabla **`audit_settings`** (fila `id=1`): **`retention_days`** (por defecto **7**).
- **`PATCH /api/v1/audit-settings`** actualiza los días y **lanza una purga inmediata** con ese valor.
- **`POST /api/v1/audit-settings/purge`** ejecuta purga manual según la retención guardada.
- **Tarea en segundo plano** (`run_audit_prune_loop` en el *lifespan* de FastAPI): primera purga al arrancar, luego cada **`AUDIT_PRUNE_INTERVAL_SECONDS`** (por defecto **3600**). En tests se desactiva con **`DISABLE_AUDIT_PRUNE_LOOP=1`**.
- Los endpoints **`/api/v1/audit-settings*`** no generan filas HTTP en el middleware de auditoría (evita ruido y dependencias circulares).

## UI

Settings → acordeón **Auditoría**: filtros, tabla paginada y sub-acordeón **Retención de registros** (días, guardar, purgar ahora).
