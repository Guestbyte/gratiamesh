# Plan de reestructuración del menú superior (Admin UI)

> **Fecha:** 2026-05-07  
> **Estado:** APROBADO (pendiente implementación)  
> **Última actualización:** 2026-05-07

---

## 1. Resumen ejecutivo

El objetivo es reorganizar el menú superior del admin UI para mejorar la **comprensión de la estructura de funcionalidades** según su uso y subordinación. El criterio principal es separar lo que un admin usa frecuentemente como herramienta operativa (ej. gestionar usuarios, revisar logs) de lo que configura raramente (ej. branding, conexiones S3, TTL de sesión).

---

## 2. Estado actual (análisis)

### Menú superior actual

```
GratiaMesh ← link a /
Home  Chat  Agents  LLMs  Knowledge  Datasources  Subscriptions  [Admin ▼]  [User ▼]

Dropdown "Admin" (13 items con 6 headings)
├── All settings
├── Identity & access
│   └── Users
├── Data plane
│   ├── Storage (S3 / MinIO)
│   ├── Database cluster
│   └── Vector stores
├── Automation & data movement
│   ├── Scheduled tasks
│   └── Import / Export
├── API & audit
│   ├── API Explorer
│   ├── Audit log
│   └── Audit log retention
├── App & delivery
│   ├── Application
│   └── Alerts
└── Integrations
    ├── Observability
    ├── LLM provider defaults
    └── LiteLLM
```

### Problemas detectados

| # | Problema | Impacto |
|---|----------|---------|
| 1 | **Users está enterrado** en un acordeón dentro de `/settings`, junto con "logo app" y "conexión S3" | Le quita importancia. Un admin lo usa diariamente para onboarding, modificar permisos, desactivar cuentas. |
| 2 | **Dropdown "Admin" tiene 13+ items** con 6 headings | Menú muy denso y profundo. Difícil escanear. |
| 3 | **Audit log y Scheduled tasks** son herramientas operativas activas, no configuraciones set-and-forget | El admin las revisa constantemente. Compartir URL es difícil (`/settings?panel=audit`). |
| 4 | **Todo apunta a `/settings`** con acordeones | Scroll largo, no hay URLs limpias para sharing. |
| 5 | **"/api-explorer" es un redirect** | Pierde su identidad como herramienta dedicada. |
| 6 | **"Home" es redundante** | El logo/brand ya redirige a `/`. |

---

## 3. Propuesta final

### 3.1 Menú superior (topnav)

```
GratiaMesh  ← link a / (reemplaza "Home")

Chat  Agents  LLMs  Knowledge  Datasources  Subscriptions  Users  [System ▼]  [Settings ▼]  [User ▼]
```

**Cambios:**
- **Quitar** link "Home" → el logo/brand ya redirige a `/`
- **Añadir** link directo **Users** → nueva página `/admin/users`
- **Renombrar/split** dropdown "Admin" → **[System]** y **[Settings]**

### 3.2 Dropdown "System" (operativo, revisión frecuente)

| Item | Ruta | Estado |
|------|------|--------|
| Audit Log | `/admin/audit` | **Nueva página separada** |
| Scheduled Tasks | `/admin/scheduled` | **Nueva página separada** |
| API Explorer | `/api-explorer` | **Convertir a página directa** (antes redirect) |

> **Audit log retention** se mueve a sub-sección dentro de `/admin/audit` (es config subordinada del audit).

### 3.3 Dropdown "Settings" (configuración, toque ocasional)

| Item | Ruta | Nota |
|------|------|------|
| All settings | `/settings` | Página central con acordeones |
| Application | `/settings?panel=application` | Acordeón |
| Storage (S3 / MinIO) | `/settings?panel=storage` | Acordeón |
| Database Cluster | `/settings?panel=database` | Acordeón |
| Vector Stores | `/settings?panel=vector-stores` | Acordeón |
| Import / Export | `/settings?panel=import-export` | Acordeón |
| Alerts | `/settings?panel=alerts` | Acordeón |
| Observability | `/settings?panel=observability` | Acordeón |
| LLM Provider Defaults | `/settings?panel=llm-provider-defaults` | Acordeón |
| LiteLLM | `/settings?panel=litellm` | Acordeón |

> El acordeón sigue teniendo sentido aquí: estas configs son formularios compactos que el admin revisa puntualmente.

---

## 4. Tabla de impacto

| Funcionalidad | Estado actual | Propuesta |
|---------------|--------------|-----------|
| **Users** | Acordeón en `/settings` | **Página separada** `/admin/users` |
| **Audit Log** | Acordeón en `/settings` | **Página separada** `/admin/audit` (con retention incluido) |
| **Scheduled Tasks** | Acordeón en `/settings` | **Página separada** `/admin/scheduled` |
| **API Explorer** | Redirect legacy | **Página directa** `/api-explorer` |
| **Application, Storage, DB, Vectors, Alerts, Observability, LPD, LiteLLM** | Acordeones en `/settings` | **Mantener como acordeones** |
| **Home** | Link directo en nav | **Eliminar** (logo ya cubre) |

---

## 5. Cambios de archivos

### Archivos a crear

| Página | Basada en | Notas |
|--------|-----------|-------|
| `/admin/users` | Extraer de `settings.astro` acordeón `settings-users-accordion` | Tabla CRUD usuarios + modal |
| `/admin/audit` | Extraer de `settings.astro` acordeón `settings-audit-accordion` | Tabla audit + filtros + retention |
| `/admin/scheduled` | Extraer de `settings.astro` acordeón `settings-scheduled-accordion` | Tabla tareas + estado |

### Archivos a modificar

| Archivo | Cambio |
|---------|--------|
| `frontend/src/components/layout/AppTopNav.astro` | Reestructurar menú: quitar Home, añadir Users directo, split Admin → System + Settings |
| `frontend/src/pages/settings.astro` | Eliminar acordeones migrados (Users, Audit, Scheduled) |
| `frontend/src/pages/api-explorer.astro` | Convertir de redirect a página dedicada |
| `frontend/src/pages/admin/users.astro` | Dejar de ser redirect; convertir a página real |

---

## 6. Decisiones de diseño

### ¿Por qué Users como link directo?
- Es la funcionalidad admin más usada
- Establece jerarquía visual: tan importante como Agents o LLMs
- Se comporta como página CRUD real (tabla, filtros, modal)
- URL compartible directamente

### ¿Por qué System como nombre del dropdown operativo?
- El usuario prefiere mantener `/admin/*` como URLs
- "System" es un término universal para herramientas de monitoreo y operación
- Alternativas consideradas: "Monitor" (demasiado pasivo), "Operations" (puede confundir con tareas Ops tradicionales)

### ¿Por qué mantener acordeones en Settings?
- Son configuraciones set-and-forget
- Formularios compactos que no requieren pantalla completa
- Agruparlas reduce la sensación de "demasiadas páginas"

---

## 7. Notas de implementación

### Para el desarrollador

1. **Extracción de páginas**: El HTML y JS de cada funcionalidad está actualmente embebido en `settings.astro`. Para crear las nuevas páginas:
   - Copiar el `<details>` correspondiente como cuerpo de la página
   - Extraer el `<script>` que maneja esa sección
   - Adaptar los IDs si hay colisiones con otros scripts de settings
   - Usar `BaseLayout` + `PageShell` + `PageHeader` como estructura

2. **AppTopNav**: Modificar los `isSettingsPanelActive` para detectar las nuevas páginas `/admin/*` y marcar activos los dropdowns correspondientes

3. **Redirects legacy**: Las URLs `/settings?panel=users` y similares deben seguir funcionando (abrir el acordeón correspondiente en la nueva settings si se accede directamente), pero los links del menú deben apuntar a las nuevas páginas

4. **API Explorer**: El script del explorer está en `settings.astro` y usa IDs con prefijo `settings-explorer-`. Al convertir a página real, renombrar los IDs a `api-explorer-*` o similares.

---

## 8. Validación post-implementación

- [ ] El logo/brand de GratiaMesh redirige correctamente a `/`
- [ ] No hay link "Home" en la topnav
- [ ] Link "Users" aparece en la topnav y apunta a `/admin/users`
- [ ] Dropdown "System" contiene: Audit Log, Scheduled Tasks, API Explorer
- [ ] Dropdown "Settings" contiene: All settings, Application, Storage, Database, Vector Stores, Import/Export, Alerts, Observability, LLM Provider Defaults, LiteLLM
- [ ] `/admin/users` carga correctamente la tabla de usuarios
- [ ] `/admin/audit` carga correctamente la tabla de audit log + filtros
- [ ] `/admin/scheduled` carga correctamente la tabla de tareas programadas
- [ ] `/api-explorer` carga correctamente la herramienta de exploración API (no redirect)
- [ ] `/settings` ya no contiene los acordeones de Users, Audit, Scheduled
- [ ] Las URL legacy `/settings?panel=users`, `/settings?panel=audit`, `/settings?panel=scheduled` redirigen a las nuevas páginas
- [ ] Los links activos en topnav funcionan correctamente para todas las rutas
