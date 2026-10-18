# Plan de Trabajo: Análisis y Migración Bifrost vs LiteLLM en GratiaMesh

## TL;DR

> **Objetivo**: Evaluar y ejecutar la migración de LiteLLM a Bifrost como gateway LLM unificado en GratiaMesh, con versión on-prem/local, análisis comparativo integral (gobierno, costos, usuarios), y reemplazo completo de la integración LiteLLM existente.
>
> **Archivos afectados**: ~22+ archivos (backend, frontend, infraestructura, tests)
> **Riesgo principal**: Incompatibilidad API `/v1/models` (formato respuesta, `include_metadata=true`)
>
> **Entregables**:
> - [ ] Análisis comparativo documentado (features, pricing, API compatibility matrix)
> - [ ] Backend migrado (models, schemas, routes, services, domain)
> - [ ] Frontend adaptado (settings, llms, navigation)
> - [ ] Infraestructura Docker actualizada (compose, config)
> - [ ] Tests actualizados y nuevos (unit, integration, E2E)
> - [ ] Documentación de migración y rollback
>
> **Esfuerzo estimado**: Large (3-4 sprints)
> **Ejecución paralela**: YES - 4-6 waves

---

## Contexto

### Solicitud Original
El usuario descubrió Bifrost como sustituto de LiteLLM y quiere evaluarlo integralmente para GratiaMesh. Dimensiones clave:
- **Gobierno**: gestión de modelos, providers, usuarios, budgets, rate limiting
- **Costos**: pricing on-prem (free vs pago), feature matrix por tier
- **Usuarios**: impacto en experiencia de usuario, administración
- **On-prem local**: NO cloud, análisis de costos reales

### Decisiones Confirmadas
1. Reemplazo COMPLETO de LiteLLM por Bifrost (no híbrido)
2. Migración por FASES: backend → frontend → tests/infra → cleanup
3. MANTENER capa de abstracción propia de GratiaMesh (adaptar, no eliminar)
4. Versión on-prem local (no cloud)

### Hallazgos Clave de Investigación
**Descubrimiento crítico**: GratiaMesh NO usa el SDK Python de LiteLLM. Solo trata a LiteLLM como servicio proxy externo (HTTP `GET /v1/models`). El routing de chat va por SDK OpenAI directo.

**Bifrost - Datos confirmados**:
- API compatible OpenAI (`/v1/models`, `/v1/chat/completions`, `/health`)
- Docker image estable: `maximhq/bifrost:alpine`
- Autenticación: Bearer token o API key
- Config: `config.json`
- Pricing on-prem: Community (gratis) / Enterprise (pago)

---

## Objetivos de Trabajo

### Must Have
1. Capacidad de sincronización de modelos desde Bifrost
2. CRUD de instancias Bifrost
3. Backend renombrado (`litellm_*` → `bifrost_*`)
4. Frontend adaptado con sección Bifrost
5. Docker compose con Bifrost
6. Tests actualizados
7. Documentación de migración

### Must NOT Have (Guardrails)
1. NO cambiar gestión de usuarios de GratiaMesh
2. NO cambiar sistema de budgets/token tracking
3. NO reemplazar rate limiting SlowAPI
4. NO cambiar proveedores directos (OpenAI, Anthropic, etc.)
5. NO eliminar tabla `llms`
6. NO migrar datos destructivamente
7. NO refactorizar capa de inferencia `/raw`
8. NO usar features cloud-only

---

## Estrategia de Verificación

- **Tests automáticos**: YES (tests-after implementation)
- **Framework**: pytest (backend), vitest (frontend), playwright (E2E)
- **QA**: Cada tarea incluye escenarios de QA ejecutados por agentes

---

## Estrategia de Ejecución

### Waves Paralelas

```
Wave 1 (Investigación):
├── T1: Validación API Bifrost
├── T2: Análisis comparativo documentado
├── T3: Documento de impacto y riesgos
└── T4: Prototipo config Bifrost

Wave 2 (Backend Foundation):
├── T5: Backend models/schemas
├── T6: Backend domain providers
├── T7: Backend routes
└── T8: Backend services

Wave 3 (Backend Services + Frontend):
├── T9: Backend sync engine
├── T10: Frontend settings
├── T11: Frontend LLMs page
└── T12: Frontend navigation

Wave 4 (Infra + Tests):
├── T13: Infra Docker
├── T14: Tests backend
└── T15: Tests frontend + E2E

Wave 5 (Documentación + Cleanup):
├── T16: Documentación
└── T17: Cleanup + Validación final

Wave FINAL (Verificación):
├── F1-F4: 4 agentes de verificación
```

## Ruta Crítica
T1 → T5 → T9 → T13 → T16 → F1-F4

---

## TODOs

### Wave 1: Investigación y Validación

- [ ] **1. Validación API Bifrost**

  **What to do**:
  - Ejecutar Bifrost localmente y probar `GET /v1/models`
  - Verificar formato respuesta OpenAI
  - Probar autenticación Bearer vs API key
  - Documentar comportamiento

  **Acceptance Criteria**:
  - [ ] `GET /v1/models` devuelve formato compatible OpenAI
  - [ ] Auth funciona
  - [ ] Documento de validación guardado

- [ ] **2. Análisis Comparativo Documentado**

  **What to do**:
  - Tabla comparativa features Bifrost vs LiteLLM
  - Pricing on-prem documentado
  - API compatibility matrix
  - Gap analysis

  **Acceptance Criteria**:
  - [ ] Documento Markdown completo

- [ ] **3. Documento de Impacto y Riesgos**

  **What to do**:
  - Matriz de riesgos con mitigación
  - Estrategia de rollback
  - Criterios Go/No-Go

  **Acceptance Criteria**:
  - [ ] Documento accionable

- [ ] **4. Prototipo Configuración Bifrost**

  **What to do**:
  - Crear `bifrost_config.json` mínimo
  - Replicar capacidades `litellm_config.yaml`
  - Usar env vars para API keys

  **Acceptance Criteria**:
  - [ ] Config funciona con Docker

### Wave 2: Backend Foundation

- [ ] **5. Backend Models y Schemas**

  **What to do**:
  - Renombrar `litellm_instance.py` → `bifrost_instance.py`
  - Actualizar imports
  - Mantener dual compatibilidad

  **Acceptance Criteria**:
  - [ ] Tests pasan

- [ ] **6. Backend Domain Providers**

  **What to do**:
  - Actualizar constants, catalog, config_policy, normalize
  - Agregar `bifrost_proxy`

  **Acceptance Criteria**:
  - [ ] Provider en catálogo

- [ ] **7. Backend Routes**

  **What to do**:
  - Renombrar endpoints
  - Mantener funcionalidad CRUD

  **Acceptance Criteria**:
  - [ ] Endpoints funcionan

- [ ] **8. Backend Services**

  **What to do**:
  - Renombrar CRUD, sync, tasks
  - Actualizar imports en main.py

  **Acceptance Criteria**:
  - [ ] Servicios funcionan

### Wave 3: Backend Services + Frontend

- [ ] **9. Backend Sync Engine**

  **What to do**:
  - Implementar `fetch_bifrost_models()`
  - Adaptar lógica de sync
  - Manejar metadata

  **Acceptance Criteria**:
  - [ ] Sync funciona

- [ ] **10. Frontend Settings**

  **What to do**:
  - Renombrar sección LiteLLM → Bifrost
  - Actualizar API calls
  - Mantener funcionalidad

  **Acceptance Criteria**:
  - [ ] UI funciona

- [ ] **11. Frontend LLMs Page**

  **What to do**:
  - Actualizar filtros
  - Actualizar provider mapping
  - Actualizar metadata display

  **Acceptance Criteria**:
  - [ ] Página funciona

- [ ] **12. Frontend Navigation**

  **What to do**:
  - Actualizar enlace
  - Renombrar referencias

  **Acceptance Criteria**:
  - [ ] Navegación correcta

### Wave 4: Infra + Tests

- [ ] **13. Infra Docker**

  **What to do**:
  - Actualizar docker-compose.yml
  - Reemplazar servicio litellm
  - Crear bifrost_config.json

  **Acceptance Criteria**:
  - [ ] Docker compose funciona

- [ ] **14. Tests Backend**

  **What to do**:
  - Actualizar tests unitarios
  - Actualizar tests de API
  - Crear tests de sync

  **Acceptance Criteria**:
  - [ ] Tests pasan

- [ ] **15. Tests Frontend + E2E**

  **What to do**:
  - Actualizar tests Vitest
  - Actualizar tests E2E

  **Acceptance Criteria**:
  - [ ] Tests pasan

### Wave 5: Documentación + Cleanup

- [ ] **16. Documentación**

  **What to do**:
  - Crear guía de migración
  - Crear troubleshooting
  - Crear FAQ

  **Acceptance Criteria**:
  - [ ] Documentación completa

- [ ] **17. Cleanup + Validación Final**

  **What to do**:
  - Eliminar archivos LiteLLM obsoletos
  - Validar end-to-end

  **Acceptance Criteria**:
  - [ ] Todo funciona

---

## Final Verification Wave

> 4 agentes en PARALELO. Todos deben APROBAR.

- [ ] **F1. Plan Compliance Audit**
- [ ] **F2. Code Quality Review**
- [ ] **F3. Real Manual QA**
- [ ] **F4. Scope Fidelity Check**

---

## Success Criteria

### Verification Commands
```bash
make test-backend
make test-front
make test-e2e
make dev
curl http://localhost:8080/health
```

### Final Checklist
- [ ] Todos los Must Have presentes
- [ ] Ningún Must NOT Have violado
- [ ] Todos los tests pasan
- [ ] E2E tests pasan
- [ ] Docker compose funciona
- [ ] Documentación completa
