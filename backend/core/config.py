"""
Configuración con lru_cache para instanciar Settings una sola vez.

Patrón: usar lru_cache en getters de configuración/singletons.
- maxsize=1: una única instancia (Settings no tiene parámetros)
- Thread-safe en el contexto del event loop de FastAPI

Versión: `SOFIA_APP_VERSION` (fallback `SOFIA_LIGHT_VERSION`) o fichero `VERSION`
en la raíz del paquete de aplicación.
"""

from __future__ import annotations

import os
from dataclasses import dataclass
from functools import lru_cache
from pathlib import Path


def _default_version_string() -> str:
    """Orden: env SOFIA_APP_VERSION (fallback SOFIA_LIGHT_VERSION) → fichero VERSION → fallback."""
    env = (
        os.getenv("SOFIA_APP_VERSION") or os.getenv("SOFIA_LIGHT_VERSION") or ""
    ).strip()
    if env:
        return env
    # backend/core/config.py → raíz del paquete (VERSION)
    root = Path(__file__).resolve().parents[2]
    vf = root / "VERSION"
    if vf.is_file():
        line = vf.read_text(encoding="utf-8").strip().splitlines()
        if line:
            return line[0].strip()
    return "0.1.0"


@dataclass(frozen=True)
class Settings:
    """Configuración inmutable de la aplicación."""

    app_name: str = "SofIA"
    service_id: str = "sofia"
    version: str = "0.1.0"
    database_url: str = "sqlite:///./data/sofia.db"


@lru_cache(maxsize=1)
def get_settings() -> Settings:
    """
    Obtiene Settings. Resultado cacheado (singleton).
    Usar con FastAPI: Depends(get_settings)
    """
    db_url = os.getenv("DATABASE_URL", "sqlite:///./data/sofia.db")
    return Settings(database_url=db_url, version=_default_version_string())
