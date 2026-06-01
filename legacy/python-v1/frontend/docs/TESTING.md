# Testing Frontend (Vitest + Playwright)

Tests unitarios (Vitest) y E2E en navegador (Playwright) del frontend Astro en `gratiamesh/frontend/`.

Para ejecutar todo desde la raíz `gratiamesh/`, usar el **Makefile**: `make test-front`, `make test-e2e`, y para el stack antes de E2E `make dev-e2e` (ver también la skill del repo `.cursor/skills/gratiamesh-testing/SKILL.md`).

## Vitest (unitarios)

### Requisitos

```bash
npm install
```

### Ejecución

```bash
# Una pasada (CI / pre-commit)
npm run test

# Watch
npm run test:watch
```

### Estructura

```
frontend/
├── src/lib/
│   ├── api.ts / api.test.ts
│   ├── auth/route-guard.test.ts
│   └── api/
│       ├── llms.test.ts
│       └── user-api-key.test.ts
├── vitest.config.ts
└── docs/TESTING.md
```

### Tests incluidos (Vitest)

| Archivo | Área |
|---------|------|
| `api.test.ts` | `fetchHealth`, URLs y errores HTTP |
| `auth/route-guard.test.ts` | Guardas de rutas / auth |
| `api/llms.test.ts` | Cliente API LLMs |
| `api/user-api-key.test.ts` | API keys de usuario |

`vitest.config.ts` excluye explícitamente `e2e/**` para que los `*.spec.ts` de **Playwright** no se ejecuten con Vitest (ambos usan el sufijo `.spec.ts`).

### Cobertura (opcional)

No está cableada en `package.json`. Para informes de cobertura, añadir `@vitest/coverage-v8`, configurar `test.coverage` en `vitest.config.ts` y un script del estilo `vitest run --coverage`.

---

## Playwright (E2E)

Ubicación: `frontend/e2e/` (`*.spec.ts`, `auth.setup.ts`). Config: `playwright.config.ts`.

### Primera instalación de navegadores

```bash
cd frontend
npm run test:e2e:install   # Chromium
```

### Ejecución

```bash
cd frontend
npm run test:e2e
# o modo UI
npm run test:e2e:ui
```

**Requisitos:** stack con el frontend servido en `http://127.0.0.1:4321` (típico con `make dev` o `make dev-e2e` desde `gratiamesh/`). Otra origen: `E2E_BASE_URL`.

**Credenciales:** por defecto usuario `root` / contraseña `root`. Variables: `E2E_ADMIN_USER`, `E2E_ADMIN_PASSWORD`.

### Inventario actual de specs E2E

| Spec | Qué cubre (resumen) |
|------|---------------------|
| `auth.setup.ts` | Login y persistencia de sesión (`playwright/.auth/user.json`) |
| `navigation.spec.ts` | Navegación principal: Home, Chat, Knowledge, Subscriptions, LLMs, Agents, Datasources, Settings |
| `login.spec.ts` | Flujo de login explícito (proyecto separado al final de la suite) |
| `llms-crud.spec.ts` | CRUD de LLMs en UI |
| `agents-crud.spec.ts` | Crea LLM + agente (avatar, prompt), borrado |
| `datasources.spec.ts` | Cabecera Datasources y apertura del modal “New datasource” (sin flujo completo SQLite) |
| `settings.spec.ts` | Sección Users en Settings (reintentos ante carga/API) |
| `settings-llm-defaults.spec.ts` | Defaults de proveedor LLM (UI + comprobación vía API) |
| `knowledge.spec.ts` | LLM embeddings + Knowledge CRUD, subida `.txt`, PDF de una página (`e2e/fixtures/knowledge-one-page.pdf`), **Ask** semántico y limpieza |
| `chat.spec.ts` | Página Chat: LLM de chat, envío de mensaje; acepta respuesta del asistente **o** mensaje de error de API (clave inválida), limpieza |

### Fallos frecuentes (E2E)

| Síntoma | Qué hacer |
|--------|-----------|
| `EACCES` / `permission denied` en `test-results/.last-run.json` | Algún proceso creó `test-results/` como root (p. ej. Docker). Opciones: `sudo chown -R "$USER" test-results` y borrar `.last-run.json`, o usar la salida por defecto en **`playwright-results/`** (config `outputDir` en `playwright.config.ts`; variable `PLAYWRIGHT_OUTPUT_DIR` para otra ruta). |
| `Executable doesn't exist` / Chromium | `cd frontend && npm run test:e2e:install` (o `npx playwright install chromium`). |
| `net::ERR_CONNECTION_REFUSED` en `127.0.0.1:4321` | Levantar el stack (`make dev` o `make dev-e2e` desde `gratiamesh/`). |
| `429` en la API | Usar `make dev-e2e` o subir límites; la suite usa un solo worker pero acumula muchas peticiones. |
| Knowledge E2E: documento en `error` / Ask sin hits | Normal si la API key del LLM es placeholder; el spec de **`.txt`** acepta `ready` **o** `error` en ingest y Ask con resultado o `#error` visible. El spec de **PDF** exige ingest `ready` y texto recuperable en Ask. |
| `document ingest: PDF support requires pypdf` (E2E o pytest PDF) | El backend debe tener **`pypdf`** instalado (`backend/requirements.txt`). Reinstalar dependencias del entorno que sirve la API (`pip install -r backend/requirements.txt`) o **reconstruir la imagen Docker** si el stack va en contenedor. |

### Comportamiento ante rate limit

- Imagen por defecto del backend: cuota del orden de **100/min** por actor (`SOFIA_APP_APPLICATION_RATE_LIMIT`).
- **Docker compose** de desarrollo suele subir el margen en el servicio `backend`.
- Para máxima estabilidad en E2E: **`make dev-e2e`** (`SOFIA_APP_RATE_LIMIT_ENABLED=false`).
- Playwright: **un worker**, specs autenticadas antes que `login.spec.ts`, reintentos en CI (`CI=true`) y en código donde aplica (p. ej. Settings → Users).

### Huecos y mejoras razonables (no bloquean lo existente)

- **Flujo datasource completo:** crear SQLite `:memory:` (o fichero), **probe**, borrar — pendiente descrito en `gratiamesh/TODO.md`; hoy `datasources.spec.ts` solo valida la entrada al modal.
- **Áreas sin E2E:** páginas o flujos que existan en la app pero no tengan spec (p. ej. alertas, branding, almacenamiento, cluster DB, chat raw, etc., según evolucione el producto). Añadir specs cuando un flujo sea crítico para regresión. Knowledge/Chat admin ya tienen `knowledge.spec.ts` y `chat.spec.ts`.
- **CI:** con `GITHUB_ACTIONS` el reporter es `github` y hay `retries` si `CI` está definido; hace falta un job que levante el stack y ejecute `make test-e2e` si se quiere cobertura continua.

### Artefactos locales

- Informes: `playwright-report/` (gitignored).
- Estado auth: `playwright/.auth/` (gitignored).
