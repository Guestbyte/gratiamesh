"""
Cache persistente con diskcache para producción.

- Persistente: sobrevive reinicios
- TTL: expire evita datos obsoletos
- Compartido: múltiples workers usan el mismo cache
- Sin Redis: file-based, sin servidor externo
"""

import os
from pathlib import Path

from diskcache import Cache

# Directorio del cache (env o default para Docker)
CACHE_DIR = os.getenv("CACHE_DIR", "/tmp/sofia-app-cache")

# Instancia global (lazy init)
_cache: Cache | None = None


def get_cache() -> Cache:
    """Obtiene la instancia de cache. Thread/process safe."""
    global _cache
    if _cache is None:
        Path(CACHE_DIR).mkdir(parents=True, exist_ok=True)
        _cache = Cache(CACHE_DIR)
    return _cache


def close_cache() -> None:
    """Cierra el cache en shutdown."""
    global _cache
    if _cache is not None:
        _cache.close()
        _cache = None
