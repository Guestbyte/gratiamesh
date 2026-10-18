# Coexistencia Funcional: LiteLLM + Bifrost (FASE 2)

## Arquitectura Durante Coexistencia

```
[Usuario] 
  ↓
[GratiaMesh Frontend]
  ↓ (API call)
[GratiaMesh Backend]
  ↓ (decisión por usuario/config)
  ├─→ [LiteLLM Proxy] ──→ [Providers actuales]
  │     (rutas /litellm/*)
  │     (sincronización de modelos)
  │     (rate limiting SlowAPI + LiteLLM)
  │     (budget tracking propio)
  │
  └─→ [Bifrost Gateway] ──→ [Providers nuevos]
        (rutas /bifrost/*)
        (auto-route, retry, circuit breaker)
        (virtual keys, rate limits, budgets nativos)
```

## Cómo Funciona en la Práctica

### 1. **Rutas API Duales**

Durante la Fase 2, el backend de GratiaMesh expone AMBOS sistemas:

```python
# Rutas LiteLLM existentes (mantener funcionando)
GET  /api/v1/litellm-instances      # CRUD de instancias LiteLLM
POST /api/v1/litellm-instances/{id}/sync  # Sincronizar modelos
GET  /raw/v1/chat/completions       # Chat completions por LiteLLM

# Rutas Bifrost nuevas (evaluar)
GET  /api/v1/bifrost-instances      # CRUD de instancias Bifrost
POST /api/v1/bifrost-instances/{id}/sync  # Sincronizar modelos
GET  /raw/bifrost/v1/chat/completions   # Chat completions por Bifrost

# O mejor: detección automática por provider
POST /raw/v1/chat/completions
  Body: {"model": "gpt-4o", "provider": "litellm"}   # Va a LiteLLM
  Body: {"model": "gpt-4o", "provider": "bifrost"}   # Va a Bifrost
```

### 2. **Tablas en Base de Datos**

Ambas tablas coexisten:

```sql
-- Tabla LiteLLM (existente - no tocar)
CREATE TABLE litellm_instances (
  id INTEGER PRIMARY KEY,
  base_url VARCHAR,
  api_key_encrypted VARCHAR,
  import_enabled BOOLEAN,
  include_model_ids_csv VARCHAR,
  exclude_model_ids_csv VARCHAR,
  created_at TIMESTAMP
);

-- Tabla Bifrost (nueva)
CREATE TABLE bifrost_instances (
  id INTEGER PRIMARY KEY,
  base_url VARCHAR DEFAULT 'http://bifrost:8080',
  api_key_encrypted VARCHAR,
  config_json TEXT,        -- Config específica de esta instancia
  import_enabled BOOLEAN DEFAULT true,
  created_at TIMESTAMP
);

-- Tabla LLMs (compartida - se añade provider "bifrost_proxy")
CREATE TABLE llms (
  id INTEGER PRIMARY KEY,
  name VARCHAR,
  provider VARCHAR CHECK (provider IN ('litellm_proxy', 'bifrost_proxy', ...)),
  model_name VARCHAR,
  base_url VARCHAR,
  api_key VARCHAR,
  extra JSON              -- {litellm_instance_id: X} o {bifrost_instance_id: Y}
);
```

### 3. **Flujo de Chat Completions (Dual)**

```python
# En el backend, el router decide a dónde enviar:

async def chat_completion(request):
    provider = request.provider  # "litellm" o "bifrost"
    
    if provider == "litellm":
        # Ruta A: Pasar por LiteLLM (comportamiento actual)
        response = await litellm_client.chat.completions.create(
            model=request.model,
            messages=request.messages
        )
        # Rate limiting: SlowAPI
        # Budget: token_budget.py (propio)
        
    elif provider == "bifrost":
        # Ruta B: Pasar por Bifrost (nuevo)
        response = await bifrost_client.chat.completions.create(
            model=request.model,
            messages=request.messages,
            # Bifrost maneja:
            # - Rate limiting (por virtual key)
            # - Budget (por virtual key)
            # - Fallback (auto-route entre providers)
            # - Retry + backoff
            # - Circuit breaker
        )
    
    return response
```

### 4. **Sincronización de Modelos**

Ambos sistemas sincronizan modelos INDEPENDIENTEMENTE:

```python
# Sync loop cada 300s (configurable)

async def sync_all_instances():
    # Sync LiteLLM (existente)
    for instance in db.query(LiteLLMInstance).filter(enabled=True):
        models = await fetch_litellm_models(instance.base_url)
        await update_llms_table(models, provider="litellm_proxy")
    
    # Sync Bifrost (nuevo)
    for instance in db.query(BifrostInstance).filter(enabled=True):
        models = await fetch_bifrost_models(instance.base_url)
        await update_llms_table(models, provider="bifrost_proxy")
```

Los modelos aparecen en la UI con tag:
- "gpt-4o" → [LiteLLM]
- "claude-3.5" → [Bifrost]

### 5. **Virtual Keys vs API Keys Actuales**

Durante coexistencia, hay DOS sistemas de keys:

```
Sistema A: API Keys de GratiaMesh (actual)
- Usuario crea API key en GratiaMesh Settings
- GratiaMesh valida key contra su DB
- Rate limiting por SlowAPI
- Budget por token_budget.py

Sistema B: Virtual Keys de Bifrost (nuevo)
- Usuario crea Virtual Key en página "AI Gateway"
- Bifrost valida key contra su propia DB
- Rate limiting nativo de Bifrost
- Budget nativo de Bifrost
```

### 6. **Frontend Durante Coexistencia**

```
Menú GratiaMesh (durante FASE 2):

Dashboard
├── Home (KPIs)
├── Analytics (mezcla: datos de LiteLLM + Bifrost)
└── Audit Trail

AI Management
├── Agents
│   └── Al crear/editar agente: elegir provider (LiteLLM o Bifrost)
├── Knowledge
└── Datasources

LLM Gateway (renombrado de "LiteLLM")
├── LiteLLM Instances    # (sección actual, se mantiene)
│   ├── List instances
│   ├── Add/Edit instance
│   └── Sync models
└── Bifrost Gateway      # (nueva sección de evaluación)
    ├── Overview (dashboard)
    ├── Virtual Keys     # (nuevo)
    ├── Providers        # (configuración)
    ├── Models           # (catálogo sincronizado)
    ├── Rate Limits      # (nativo Bifrost)
    ├── Budgets          # (nativo Bifrost)
    └── Usage Analytics  # (nuevo)

Settings
├── Users
├── Application
├── Branding
└── AI Gateway Config    # (config general: elegir gateway por defecto)
```

### 7. **Configuración de Docker Compose (Dual)**

```yaml
# docker-compose.yml durante FASE 2

services:
  gratia-backend:
    # ... config actual
    environment:
      - LITELLM_ENABLED=true
      - BIFROST_ENABLED=true
      - DEFAULT_GATEWAY=bifrost  # o "litellm" durante evaluación

  # Servicio LiteLLM (mantener)
  litellm:
    image: ghcr.io/berriai/litellm:v1.82.3-stable
    ports:
      - "4000:4000"
    volumes:
      - ./litellm_config.yaml:/app/config.yaml:ro
    environment:
      - OPENAI_API_KEY=${OPENAI_API_KEY}
    healthcheck:
      test: ["CMD", "curl", "-f", "http://localhost:4000/health"]

  # Servicio Bifrost (nuevo)
  bifrost:
    image: maximhq/bifrost:alpine
    ports:
      - "8080:8080"
    volumes:
      - ./bifrost_config.json:/app/data/config.json:ro
    environment:
      - OPENAI_API_KEY=${OPENAI_API_KEY}
      - ANTHROPIC_API_KEY=${ANTHROPIC_API_KEY}
    healthcheck:
      test: ["CMD", "curl", "-f", "http://localhost:8080/health"]
```

### 8. **Evaluación: Qué Medir**

Durante la FASE 2 (1-2 meses), medir:

```python
# Métricas por gateway
metrics = {
    "litellm": {
        "requests_per_minute": X,
        "avg_latency_ms": Y,
        "error_rate": Z,
        "cost_per_1k_tokens": W,
        "availability": 99.X%
    },
    "bifrost": {
        "requests_per_minute": X2,
        "avg_latency_ms": Y2,
        "error_rate": Z2,
        "cost_per_1k_tokens": W2,
        "availability": 99.X2%,
        # Extras de Bifrost:
        "fallback_success_rate": 99.Y%,
        "circuit_breaker_activations": N,
        "retry_success_rate": 99.Z%,
        "virtual_keys_active": M
    }
}
```

### 9. **Transición a BIG-BANG**

Cuando la evaluación sea positiva:

```python
# Paso 1: Migrar datos
# Todos los LLMs con provider="litellm_proxy" → cambiar a "bifrost_proxy"
migration_sql = """
UPDATE llms 
SET provider = 'bifrost_proxy', 
    extra = json_remove(extra, '$.litellm_instance_id')
WHERE provider IN ('litellm_proxy', 'litellm');
"""

# Paso 2: Actualizar docker-compose
# Eliminar servicio litellm
# Actualizar DEFAULT_GATEWAY=bifrost

# Paso 3: Eliminar código
# Eliminar rutas /litellm/* de backend
# Eliminar módulos litellm_* de services
# Eliminar tablas litellm_instances (después de backup)
# Eliminar sección "LiteLLM Instances" del frontend
```

## Datos Críticos a Considerar

1. **No hay migración de datos compleja**: Los LLMs son solo filas en DB. Cambiar el provider string es trivial.
2. **No hay downtime**: Los endpoints /raw/* simplemente cambian de destino (LiteLLM → Bifrost).
3. **Usuarios no notan cambio**: El frontend mantiene la misma interfaz, solo cambia el backend.
4. **Rollback instantáneo**: Si algo falla, cambiar DEFAULT_GATEWAY=litellm y reiniciar.

## Resumen Visual

```
┌────────────────────────────────────────────────────────────┐
│  USUARIO                                                  │
│  ┌─────────────────┐    ┌──────────────────────────────┐ │
│  │ "Creo un agente"│    │ Elegir provider:              │ │
│  └────────┬────────┘    │ ⚪ LiteLLM (actual)           │ │
│           │              │ 🔵 Bifrost (nuevo)            │ │
│           │              └──────────────────────────────┘ │
│           │                           │                    │
│           └───────────────────────────┤                    │
│                                       ▼                    │
│  ┌──────────────────────────────────────────────┐         │
│  │  GratiaMesh levanta, sin saber diferencia    │         │
│  │  Internamente, envía a LiteLLM o Bifrost     │         │
│  └──────────────────────────────────────────────┘         │
└────────────────────────────────────────────────────────────┘
```
