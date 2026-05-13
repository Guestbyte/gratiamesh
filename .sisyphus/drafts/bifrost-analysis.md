# Draft: Bifrost vs LiteLLM - Decisiones Actualizadas

## Decisiones Confirmadas (Nuevas)

### 1. Delegación Máxima a Bifrost (Open-Source)
- **Objetivo**: Delegar TODO lo posible a Bifrost open-source
- **Exclusión**: NO usar features Enterprise/pago de Bifrost
- **Enfoque**: GratiaMesh se enfoca en: orquestación, agentes, knowledge, datasources, UX
- **Bifrost gestiona**: gateway, routing, rate limiting, budgets, circuit breaker, fallback, virtual keys, cost tracking, dashboards

### 2. Eliminación de Providers Específicos
- **Eliminar**: Implementaciones específicas de providers (Google, Anthropic, OpenAI, Azure, etc.)
- **Nuevo flujo**: Todos los LLMs pasan por Bifrost (incluyendo Ollama local)
- **GratiaMesh**: Solo gestiona la conexión a Bifrost (1 provider: `bifrost_proxy`)
- **Ventaja**: Unificación total, simplificación masiva del código

### 3. Nueva Estructura de Menú GratiaMesh
- **Menú actual**: tiene sección "LiteLLM" (proxy instances)
- **Nuevo menú**: Integrar gestión de Bifrost dentro del flujo existente
- **Opciones**:
  a) Panel de "Gateway" donde se configura Bifrost (providers, keys, models)
  b) Eliminar sección "LLM Providers" del menú (ya no se gestionan directamente)
  c) Dashboard de Bifrost embebido o link externo
  d) Settings → "AI Gateway" (configuración de Bifrost)

### 4. Plan de Eliminación de Componentes
- **Eliminar completamente**:
  - `backend/domain/llm_providers/` (todo el directorio)
  - `backend/services/litellm_sync.py`
  - `backend/services/litellm_instances_crud.py`
  - `backend/models/litellm_instance.py`
  - `backend/schemas/litellm_instance.py`
  - `backend/api/litellm_routes.py`
  - `token_budget.py` (budget nativo GratiaMesh)
  - Rate limiting SlowAPI (o simplificar)
  - Fallback manual entre providers
  - Circuit breaker propio
  - Cost tracking manual
  - `daily_token_totals` (o simplificar)
  - Frontend: settings.astro sección LLM providers
  - Frontend: llms.astro gestión directa de providers
  
- **Mantener**:
  - User management (GratiaMesh)
  - Auth middleware (GratiaMesh)
  - Audit trail (GratiaMesh)
  - Agent management (GratiaMesh)
  - Datasource management (GratiaMesh)
  - Knowledge management (GratiaMesh)
  - Subscription management (GratiaMesh)
  - Dashboard KPIs (adaptar a datos de Bifrost)

### 5. Arquitectura Unificada Propuesta
```
[Usuario] → [GratiaMesh UI] → [GratiaMesh API] → [Bifrost Gateway] → [Providers]
                 ↓                        ↓
         [Auth, Agents,            [Virtual Keys,
          Knowledge,               Budgets,
          Datasources,              Rate Limits,
          Audit,                   Fallback,
          Dashboard]                Circuit Breaker,
                                    Cost Analytics]
```

### 6. Estrategia de Migración
- FASE 1: Proof of concept (validar Bifrost con 1-2 providers)
- FASE 2: Coexistencia + evaluación (ambos activos, medir métricas)
- FASE 3: BIG-BANG migration completa (evaluación positiva → migrar todo)

### 7. Riesgos Identificados
- Bifrost es joven (14 meses)
- Pérdida de control granular sobre providers individuales
- Dependencia total de Bifrost para gateway
- Curva de aprendizaje de Bifrost
- Migración de datos existentes (LLMs configurados)

### 8. Componentes Bifrost a Usar (Open-Source)
- Gateway unificado
- Virtual Keys
- Auto-route + Retry
- Rate Limiting (por VK)
- Budgets (por VK)
- Circuit Breaker
- Dashboard Web
- Request Tracing
- Configuración dinámica (config.json + API)

### 9. Componentes Bifrost NO usar (requieren Enterprise)
- Semantic Caching ❌
- Prompt Guard ❌
- Advanced Cost Management (algunos features) ❌

### 10. Nuevo Menú GratiaMesh (Propuesta)
```
Dashboard
├── Home (KPIs)
├── Analytics (datos de Bifrost)
├── Audit Trail

AI Management
├── Agents
├── Knowledge
├── Datasources

Gateway (nuevo)
├── Overview (Dashboard Bifrost)
├── Virtual Keys
├── Providers (config en Bifrost)
├── Models (catálogo)
├── Rate Limits
├── Budgets
├── Usage Analytics

Settings
├── Users
├── Application
├── Branding
├── AI Gateway (config Bifrost)
```
