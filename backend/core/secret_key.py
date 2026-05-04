"""
Clave secreta para Fernet: env SOFIA_APP_SECRET_KEY (fallback SOFIA_LIGHT_SECRET_KEY) o BD.
"""

from __future__ import annotations

import os
import secrets


def get_or_create_secret_key() -> str:
    """
    Devuelve la clave raw para derivar Fernet.
    Prioridad: env SOFIA_APP_SECRET_KEY → tabla system_config (key='secret_key').
    Si no existe, genera una nueva y la persiste.
    """
    raw = (
        os.getenv("SOFIA_APP_SECRET_KEY") or os.getenv("SOFIA_LIGHT_SECRET_KEY") or ""
    ).strip()
    if raw:
        return raw

    from backend.core.database import get_catalog_session_local
    from backend.models.catalog import SystemConfig

    SessionLocal = get_catalog_session_local()
    db = SessionLocal()
    try:
        row = db.query(SystemConfig).filter(SystemConfig.key == "secret_key").first()
        if row and row.value:
            return row.value
        new_raw = secrets.token_urlsafe(32)
        db.merge(SystemConfig(key="secret_key", value=new_raw))
        db.commit()
        return new_raw
    finally:
        db.close()
