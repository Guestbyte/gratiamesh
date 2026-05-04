# Patrón de cache para FastAPI

Estrategia híbrida para producción:

| Tipo | Herramienta | Uso | Cuándo |
|------|-------------|-----|--------|
| **Config/Singletons** | `lru_cache` | get_settings() | Inmutable, sin TTL, máximo rendimiento |
| **Datos / Lookups** | diskcache | funciones con `@cache.memoize` | TTL, persistencia, compartido entre workers |

## Comparativa: lru_cache vs diskcache

| Criterio | lru_cache | diskcache |
|----------|-----------|-----------|
| Persistencia | No (perdido al reiniciar) | Sí (sobrevive reinicios) |
| TTL/expiración | No | Sí (`expire=N` segundos) |
| Múltiples workers | Cada worker su copia | Compartido entre workers |
| Velocidad | RAM (más rápido) | Disco (ligeramente más lento) |
| Dependencias | stdlib | pip install diskcache |
| Invalidación | Manual o restart | Automática por TTL |
| Concurrencia | Por proceso | Thread/process safe |

## 1. lru_cache (config/singletons)

```python
# backend/core/config.py
from functools import lru_cache

@lru_cache(maxsize=1)
def get_settings() -> Settings:
    return Settings()
```

**Usar para:** Configuración, singletons inmutables. No necesita TTL ni persistencia.

## 2. diskcache (datos, lookups)

```python
# backend/services/mi_entidad.py
from backend.core.cache import get_cache

cache = get_cache()

@cache.memoize(expire=3600)  # 1 hora
def get_mi_entidad_data(entidad_id: int) -> dict:
    # Query DB, API, etc.
    return {"id": entidad_id, "data": "..."}
```

**Usar para:** Lookups de datos que pueden cambiar (DB, APIs). TTL evita stale data. Compartido entre workers. Persiste reinicios.

## Configuración

- **CACHE_DIR**: Directorio del cache (default: `/tmp/sofia-app-cache` en Docker)
- **expire**: TTL en segundos según volatilidad de los datos

## Buenas prácticas

1. **Settings**: lru_cache siempre (inmutable)
2. **Datos que cambian**: diskcache con TTL apropiado (5–60 min según caso)
3. **Argumentos**: Solo tipos hashables (int, str, tuple) para diskcache memoize
4. **Shutdown**: `close_cache()` en lifespan para liberar recursos
