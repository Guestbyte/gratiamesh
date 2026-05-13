# Plan Definitivo: Delegación Máxima a Bifrost + Eliminación Providers

## TL;DR

> **Objetivo**: Migrar de LiteLLM a Bifrost open-source con delegación MÁXIMA, eliminando providers específicos y centralizando todo routing LLM bajo Bifrost.
>
> **Estrategia**: POC → Coexistencia (1-2 meses evaluación) → BIG-BANG
> **Estimación**: XL (6-8 sprints)
> **Archivos**: ~30-40 archivos
> **Waves**: 6 + verificación final

---

## Contexto Completo

### Qué Descubrimos (Investigación)
- GratiaMesh NO usa SDK Python de LiteLLM (solo proxy HTTP)
- Bifrost: Go compilado, API OpenAI, Docker `maximhq/bifrost:alpine`
- Bifrost jerarquía: Organization → Customer → Virtual Key → Provider
- Open-source cubre: gateway, virtual keys, auto-route, retry, rate limits, budgets, circuit breaker, dashboards, request tracing

### Decisiones Confirmadas
1. **Delegación máxima**: Usar TODO lo posible de Bifrost open-source (NO Enterprise)
2. **Eliminar providers**: Google, Anthropic, OpenAI, Azure, Groq, Bedrock, XAI → todos pasan por Bifrost
3. **Unificar arquitectura**: [Usuario] → [GratiaMesh] → [Bifrost] → [Providers]
4. **Nuevo menú**: AI Gateway con Overview, Virtual Keys, Providers, Models, Rate Limits, Budgets, Analytics
5. **Big-bang post-evaluación**: Fases 1-2, luego migrar TODO
6. **Coexistencia funcional**: LiteLLM + Bifrost activos simultáneamente durante evaluación

### Arquitectura Final
```
┌─────────────────────────────────────────┐
│ GratiaMesh (Python + Astro)             │
│ ┌─────────────────────────────────────┐ │
│ │ Frontend: Gestión                   │ │
│ │ - Dashboard, Agents, Knowledge     │ │
│ │ - Datasources, AI Gateway          │ │
│ │ - Settings, Users, Audit           │ │
│ └─────────────────────────────────────┘ │
│ ┌─────────────────────────────────────┐ │
│ │ Backend: API REST                   │ │
│ │ - Auth, Agents, Knowledge          │ │
│ │ - Datasources, Audit, Dashboard      │ │
│ │ - Proxy a Bifrost API              │ │
│ │ - /raw/v1/* → Bifrost              │ │
│ └─────────────────────────────────────┘ │
│ ┌─────────────────────────────────────┐ │
│ │ Core (MANTENER)                    │ │
│ │ - Auth & Users                     │ │
│ │ - Agents & Knowledge (LangGraph)   │ │
│ │ - Datasources                      │ │
│ │ - Audit Trail                      │ │
│ │ - Dashboard KPIs                   │ │
│ └─────────────────────────────────────┘ │
└─────────────────────────────────────────┘
                    │
                    │ HTTP OpenAI-compatible
                    ▼
┌─────────────────────────────────────────┐
│ Bifrost (Go) - Gateway Unificado      │
│ ┌─────────────────────────────────────┐ │
│ │ Core Gateway                        │ │
│ │ - Virtual Keys                      │ │
│ │ - Auto-route + Retry               │ │
│ │ - Rate Limiting (VK, Customer)     │ │
│ │ - Budgets 4-tier                   │ │
│ │ - Circuit Breaker                  │ │
│ │ - Cost Tracking + Dashboards       │ │
│ │ - Request Tracing                  │ │
│ └─────────────────────────────────────┘ │
│ ┌─────────────────────────────────────┐ │
│ │ Providers configurados:            │ │
│ │ - OpenAI, Anthropic, Google        │ │
│ │ - Azure, Groq, Ollama              │ │
│ │ - Bedrock, XAI                     │ │
│ └─────────────────────────────────────┘ │
└─────────────────────────────────────────┘
```

### Menú Nuevo
```
Dashboard
├── Home (KPIs)
├── Analytics (datos Bifrost)
└── Audit Trail

AI Management
├── Agents
├── Knowledge
└── Datasources

AI Gateway (NUEVO)
├── Overview (Dashboard Bifrost)
├── Virtual Keys
├── Providers (config)
├── Models (catálogo)
├── Rate Limits
├── Budgets
└── Usage Analytics

Settings
├── Users
├── Application
├── Branding
└── AI Gateway Config
```

### Coexistencia Durante Evaluación
```
[Usuario] → [GratiaMesh]
              │
              ├──→ [LiteLLM] ──→ Providers (existente)
              │      Rutas /litellm/*
              │      Rate limit: SlowAPI
              │      Budget: token_budget.py
              │
              └──→ [Bifrost] ──→ Providers (nuevo)
                     Rutas /bifrost/*
                     Rate limit: nativo VK
                     Budget: nativo 4-tier
                     Fallback: auto-route
```

---

## Objetivos

### Must Have
1. Todos los LLMs pasan por Bifrost (incluyendo Ollama local)
2. Sección "AI Gateway" en menú
3. Virtual Keys gestionables desde GratiaMesh
4. Budgets, rate limits, circuit breaker en Bifrost
5. Dashboard de analytics con datos de Bifrost
6. Eliminación de `backend/domain/llm_providers/`
7. Eliminación de implementaciones específicas de providers
8. Tests pasan
9. Docker compose con Bifrost
10. Documentación completa

### Must NOT Have (Guardrails)
1. ❌ NO usar features Enterprise de Bifrost
2. ❌ NO eliminar auth/users de GratiaMesh
3. ❌ NO eliminar agent management
4. ❌ NO eliminar knowledge/datasources
5. ❌ NO eliminar audit trail
6. ❌ NO hardcodear API keys
7. ❌ NO romper datos existentes sin migración
8. ❌ NO big-bang sin evaluación previa
9. ❌ NO eliminar tests sin reemplazarlos
10. ❌ NO usar cloud (on-prem)

---

## Estrategia de Ejecución

### Waves

```
Wave 1: Investigación + Validación
├── T1: Validación API Bifrost
├── T2: Análisis comparativo detallado
├── T3: Documento arquitectura unificada
├── T4: Plan eliminación componentes
└── T5: Prototipo config Bifrost

Wave 2: Eliminación Providers Backend
├── T6: Eliminar backend/domain/llm_providers/
├── T7: Eliminar models/schemas/routes LiteLLM
├── T8: Eliminar services sync/CRUD
└── T9: Simplificar backend/core

Wave 3: Restructuración Backend
├── T10: Crear modelo Bifrost unificado
├── T11: Crear servicio proxy a Bifrost API
├── T12: Actualizar /raw/v1/* para Bifrost
└── T13: Actualizar auth para Virtual Keys

Wave 4: Restructuración Frontend + Menú
├── T14: Eliminar sección "LLM Providers"
├── T15: Crear sección "AI Gateway"
├── T16: Crear páginas AI Gateway
├── T17: Actualizar Settings
└── T18: Actualizar Dashboard

Wave 5: Infra + Tests
├── T19: Actualizar Docker Compose
├── T20: Crear bifrost_config.json
├── T21: Actualizar .env.example
├── T22: Tests backend
├── T23: Tests frontend
└── T24: Tests E2E

Wave 6: Documentación + Cleanup
├── T25: Documentación
├── T26: Cleanup archivos obsoletos
└── T27: Validación final end-to-end

Wave FINAL: Verificación
├── F1: Plan Compliance Audit (oracle)
├── F2: Code Quality Review
├── F3: Real Manual QA
└── F4: Scope Fidelity Check
```

### Ruta Crítica
T1 → T6 → T10 → T14 → T19 → T25 → F1-F4

---

## TODOs

### Wave 1: Investigación + Validación

- [ ] **T1. Validación API Bifrost**
  - Ejecutar Bifrost localmente (Docker)
  - Probar `GET /v1/models` (formato OpenAI)
  - Probar `POST /v1/chat/completions` (stream + non-stream)
  - Probar `GET /health`
  - Verificar autenticación Bearer
  - Documentar formato respuesta
  - **AC**: Bifrost responde correctamente a todos los endpoints

- [ ] **T2. Análisis Comparativo Detallado**
  - Tabla comparativa: Bifrost OSS vs Enterprise vs LiteLLM
  - Features open-source disponibles
  - Identificar features Enterprise y descartar
  - Pricing on-prem detallado
  - Gap analysis
  - **AC**: Documento Markdown completo con decisiones claras

- [ ] **T3. Documento Arquitectura Unificada**
  - Diagrama arquitectura (Mermaid)
  - Flujo de datos: auth, chat, sync, analytics
  - Mapeo responsabilidades GratiaMesh vs Bifrost
  - API contract entre ambos
  - **AC**: Documento con diagramas y decisiones de diseño

- [ ] **T4. Plan Eliminación Componentes**
  - Listar TODOS archivos/componentes a eliminar
  - Clasificar por criticidad y dependencias
  - Documentar impacto por eliminación
  - Estrategia migración datos existentes
  - Plan rollback
  - **AC**: Lista completa con análisis de impacto

- [ ] **T5. Prototipo Configuración Bifrost**
  - Crear `bifrost_config.json` con providers:
    - OpenAI, Anthropic, Google, Azure, Groq, Ollama, Bedrock, XAI
  - Usar env vars para API keys
  - Configurar virtual keys iniciales
  - Documentar diferencias con litellm_config.yaml
  - **AC**: Config válida, funciona con Docker Bifrost

### Wave 2: Eliminación Providers Backend

- [ ] **T6. Eliminar `backend/domain/llm_providers/`**
  - Eliminar directorio completo:
    - `constants.py` (PROVIDER_*, aliases)
    - `catalog.py` (catálogo)
    - `config_policy.py` (validación)
    - `normalize.py` (normalización)
  - Actualizar imports en backend
  - Eliminar referencias a providers específicos
  - Documentar funcionalidad perdida y cómo Bifrost la cubre
  - **AC**: Directorio eliminado, no hay imports rotos, backend levanta

- [ ] **T7. Eliminar Models/Schemas/Routes LiteLLM**
  - Eliminar `backend/models/litellm_instance.py`
  - Eliminar `backend/schemas/litellm_instance.py`
  - Eliminar `backend/api/litellm_routes.py`
  - Actualizar `backend/models/__init__.py`
  - Actualizar `backend/api/__init__.py`
  - Migrar datos tabla `litellm_instances`
  - **AC**: Archivos eliminados, DB funciona, tests actualizados

- [ ] **T8. Eliminar Services Sync y CRUD**
  - Eliminar `backend/services/litellm_sync.py`
  - Eliminar `backend/services/litellm_instances_crud.py`
  - Eliminar `backend/services/litellm_sync_task.py`
  - Actualizar `scheduled_task_control.py`, `scheduled_tasks.py`, `scheduled_task_run.py`
  - Actualizar `backend/main.py` (imports)
  - **AC**: Archivos eliminados, tasks actualizados, backend levanta

- [ ] **T9. Simplificar Backend/Core**
  - Eliminar `backend/core/token_budget.py`
  - Simplificar rate limiting SlowAPI (gateway level)
  - Eliminar fallback manual entre LLMs
  - Eliminar circuit breaker propio
  - Eliminar cost tracking manual
  - Simplificar `backend/core/concurrency.py`
  - **AC**: Componentes simplificados, no hay lógica duplicada

### Wave 3: Restructuración Backend

- [ ] **T10. Crear Modelo Bifrost Unificado**
  - Crear `backend/models/bifrost_config.py`
  - Crear `backend/schemas/bifrost_config.py`
  - Crear `backend/api/bifrost_routes.py` (proxy a API Bifrost)
  - Campos: base_url, api_key, virtual_keys, providers_config
  - Documentar: GratiaMesh solo tiene provider `bifrost_proxy`
  - **AC**: Modelo creado, endpoints funcionan, tests pasan

- [ ] **T11. Crear Servicio Proxy a Bifrost API**
  - Crear `backend/services/bifrost_proxy.py`
  - Funciones: `get_models()`, `create_virtual_key()`, `get_usage()`
  - Auth: usar API key GratiaMesh para llamar Bifrost
  - Manejar errores (timeouts, 5xx)
  - Cache de respuestas
  - **AC**: Servicio funciona, llamadas a Bifrost exitosas

- [ ] **T12. Actualizar `/raw/v1/*` para Bifrost**
  - Actualizar `backend/api/raw_routes.py`
  - Cambiar chat completions para ir a Bifrost
  - Mantener compatibilidad OpenAI en interfaz
  - Actualizar `backend/core/chat.py`
  - Asegurar streaming funciona
  - **AC**: Chat completions funcionan vía Bifrost, streaming OK

- [ ] **T13. Actualizar Auth para Virtual Keys**
  - Integrar Virtual Keys de Bifrost con auth GratiaMesh
  - Crear VK en Bifrost al crear usuario en GratiaMesh
  - Mapeo: user_id (GratiaMesh) → virtual_key (Bifrost)
  - Documentar flujo auth
  - **AC**: Crear usuario → crear VK, auth funciona

### Wave 4: Restructuración Frontend + Menú

- [ ] **T14. Eliminar Sección "LLM Providers"**
  - Eliminar/deprecar páginas gestión providers específicos
  - Actualizar `AppTopNav.astro`
  - Redirigir URLs viejas
  - Documentar cambio
  - **AC**: Menú actualizado, no hay links rotos

- [ ] **T15. Crear Sección "AI Gateway"**
  - Crear `frontend/src/pages/gateway.astro`
  - Diseñar estructura navegación:
    - Overview, Virtual Keys, Providers, Models, Rate Limits, Budgets, Analytics
  - Implementar layout y routing
  - **AC**: Sección creada, navegación funciona

- [ ] **T16. Crear Páginas AI Gateway**
  - `gateway/overview.astro` - Dashboard KPIs Bifrost
  - `gateway/virtual-keys.astro` - CRUD Virtual Keys
  - `gateway/providers.astro` - Lista providers configurados
  - `gateway/models.astro` - Catálogo modelos
  - `gateway/rate-limits.astro` - Config rate limits
  - `gateway/budgets.astro` - Presupuestos y alertas
  - `gateway/analytics.astro` - Gráficos uso, costos, latencia
  - Cada página consume API GratiaMesh que proxy a Bifrost
  - **AC**: Todas las páginas creadas, CRUD funciona, datos reales

- [ ] **T17. Actualizar Settings**
  - Eliminar sección "LiteLLM" de settings.astro
  - Añadir "AI Gateway Config" (configuración Bifrost)
  - Campos: base_url, API key, config global
  - Añadir "Providers" (configuración en Bifrost)
  - Simplificar settings generales
  - **AC**: Settings actualizados, config Bifrost editable

- [ ] **T18. Actualizar Dashboard**
  - Añadir widgets Bifrost al dashboard principal:
    - Requests por minuto
    - Costos acumulados
    - Modelos más usados
    - Providers con más fallos
    - Virtual Keys activas
    - Alertas budgets
  - Consumir API analytics de Bifrost
  - **AC**: Widgets añadidos, datos visibles, responsive

### Wave 5: Infra + Tests

- [ ] **T19. Actualizar Docker Compose**
  - Reemplazar servicio `litellm` con `bifrost`:
    - Imagen: `maximhq/bifrost:alpine`
    - Puerto: 8080:8080
    - Volumen: `./bifrost_config.json:/app/data/config.json`
    - Health check: `GET /health`
    - Variables: `OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, etc.
  - Eliminar `litellm_config.yaml`
  - Actualizar redes y dependencias
  - **AC**: Docker compose levanta, Bifrost responde health check

- [ ] **T20. Crear `bifrost_config.json`**
  - Configurar TODOS providers con env vars
  - Incluir: OpenAI, Anthropic, Google, Azure, Groq, Ollama, Bedrock, XAI
  - Documentar cada provider
  - **AC**: Config JSON válido, todos providers configurados

- [ ] **T21. Actualizar `.env.example`**
  - Añadir variables cada provider
  - Añadir variables Bifrost: `BIFROST_BASE_URL`, `BIFROST_API_KEY`, `BIFROST_PORT`
  - Documentar variables
  - **AC**: Variables añadidas y documentadas

- [ ] **T22. Tests Backend**
  - Actualizar tests existentes (quitar tests providers)
  - Crear `test_bifrost_proxy.py`
  - Crear `test_bifrost_routes.py`
  - Crear `test_virtual_keys.py`
  - Verificar tests pasan con Bifrost
  - **AC**: Tests pasan, cobertura > 80%

- [ ] **T23. Tests Frontend**
  - Actualizar tests Vitest
  - Crear tests nuevas páginas AI Gateway
  - Verificar componentes renderizan
  - **AC**: Tests pasan

- [ ] **T24. Tests E2E**
  - Actualizar tests Playwright
  - Crear specs AI Gateway:
    - Navegar a sección
    - Crear Virtual Key
    - Ver providers, models
    - Configurar rate limits
  - Verificar chat completions con Bifrost
  - Verificar streaming
  - **AC**: Tests E2E pasan, flujos críticos cubiertos

### Wave 6: Documentación + Cleanup

- [ ] **T25. Documentación**
  - `docs/BIFROST_MIGRATION.md`:
    - Resumen cambios
    - Arquitectura unificada
    - Pasos migración
    - Troubleshooting
    - FAQ
    - Rollback procedure
  - `docs/BIFROST_CONFIG.md`:
    - Configurar providers
    - Virtual Keys
    - Rate Limits
    - Budgets
  - `docs/BIFROST_API.md`:
    - Endpoints GratiaMesh proxy a Bifrost
    - Ejemplos uso
  - Actualizar `README.md`
  - Actualizar `AGENTS.md`
  - **AC**: Documentación completa, ejemplos funcionales

- [ ] **T26. Cleanup**
  - Eliminar archivos obsoletos:
    - `backend/domain/llm_providers/`
    - `backend/services/litellm_*`
    - `backend/models/litellm_*`
    - `backend/schemas/litellm_*`
    - `backend/api/litellm_*`
    - `litellm_config.yaml`
    - Referencias LiteLLM en código
    - Tests obsoletos
  - Verificar no quedan imports rotos
  - Verificar no quedan referencias en docs
  - Commit final limpieza
  - **AC**: Archivos eliminados, no hay imports rotos

- [ ] **T27. Validación Final End-to-End**
  - Ejecutar flujo completo:
    1. `make dev` (docker compose up)
    2. Verificar Bifrost levanta
    3. Verificar GratiaMesh levanta
    4. Crear Virtual Key
    5. Ejecutar chat completion
    6. Verificar streaming
    7. Verificar dashboard analytics
    8. Ejecutar tests:
       - `make test-backend`
       - `make test-front`
       - `make test-e2e`
  - Capturar evidencia
  - Documentar resultados
  - **AC**: Todo funciona, tests pasan, evidencia capturada

---

## Wave FINAL: Verificación

> 4 agentes en PARALELO. Todos deben APROBAR.

- [ ] **F1. Plan Compliance Audit** — `oracle`
  - Leer plan end-to-end
  - Verificar cada "Must Have" existe
  - Verificar "Must NOT Have" ausente
  - Buscar patrones prohibidos
  - Output: `Must Have [N/N] | Must NOT Have [N/N] | VERDICT`

- [ ] **F2. Code Quality Review** — `unspecified-high`
  - `pytest` + `ruff check`
  - Revisar archivos cambiados
  - Buscar: `as any`, empty catches, `console.log`, código comentado
  - Output: `Build [PASS/FAIL] | Lint [PASS/FAIL] | Tests [N/N] | VERDICT`

- [ ] **F3. Real Manual QA** — `unspecified-high` (+ playwright skill)
  - Ejecutar CADA escenario QA de CADA tarea
  - Test integración cruzada
  - Edge cases: vacío, inválido, rápido
  - Guardar en `.sisyphus/evidence/final-qa/`
  - Output: `Scenarios [N/N] | Integration [N/N] | VERDICT`

- [ ] **F4. Scope Fidelity Check** — `deep`
  - Para cada tarea: leer "What to do", leer diff real
  - Verificar 1:1 - todo en spec fue construido
  - Detectar contaminación cruzada
  - Output: `Tasks [N/N] | Contamination [CLEAN/N] | VERDICT`

---

## Commit Strategy

- Wave 1: `docs: analisis comparativo Bifrost vs LiteLLM`
- Wave 2: `refactor(backend): eliminar providers especificos y LiteLLM`
- Wave 3: `feat(backend): integrar Bifrost como gateway unificado`
- Wave 4: `feat(frontend): nuevo menu AI Gateway y dashboards`
- Wave 5: `chore(infra): docker compose con Bifrost y tests`
- Wave 6: `docs: documentacion migracion Bifrost y cleanup`
- Wave FINAL: `chore: validacion final y ajustes`

---

## Success Criteria

### Commands
```bash
make test-backend
make test-front
make test-e2e
make dev
curl http://localhost:8080/health
curl -X POST http://localhost:8000/raw/v1/chat/completions \
  -H "Authorization: Bearer $API_KEY" \
  -d '{"model": "gpt-4o", "messages": [{"role": "user", "content": "Hello"}]}'
```

### Checklist
- [ ] Todos LLMs pasan por Bifrost
- [ ] Menú "AI Gateway" visible
- [ ] Virtual Keys gestionables
- [ ] Budgets, rate limits funcionando
- [ ] Dashboard muestra analytics
- [ ] `backend/domain/llm_providers/` eliminado
- [ ] Tests pasan
- [ ] Docker compose levanta
- [ ] Documentación completa
- [ ] Usuario confirmó "okay"
