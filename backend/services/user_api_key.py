"""
Lógica central para la API key de **usuario** (Bearer en `/raw/*`).

- Generación y formato (`sl_…`)
- Resolución por token y rotación

Las API keys de **LLM** (proveedores) están en `schemas/llm.py` y `models/llm.py`.
"""

from __future__ import annotations

import secrets

import logfire
from sqlalchemy.orm import Session

from backend.models.user import User

# Prefijo fijo; longitud total acotada por `users.api_key` VARCHAR(64).
USER_API_KEY_PREFIX = "sl_"


@logfire.instrument("generate_user_api_key")
def generate_user_api_key() -> str:
    """
    Genera una API key única con prefijo `sl_`.

    Formato: sl_<token_urlsafe_32> — seguro para Bearer en Authorization.
    """
    return USER_API_KEY_PREFIX + secrets.token_urlsafe(32)


@logfire.instrument("get_user_by_api_key")
def get_user_by_api_key(db: Session, api_key: str) -> User | None:
    """Busca usuario por API key (Bearer token para /raw)."""
    if not api_key or not api_key.strip():
        return None
    return (
        db.query(User)
        .filter(User.api_key == api_key.strip())
        .first()
    )


@logfire.instrument("regenerate_user_api_key")
def regenerate_user_api_key(db: Session, user_id: int) -> str | None:
    """Genera nueva api_key para el usuario; retorna la nueva key (solo visible aquí)."""
    user = db.query(User).filter(User.id == user_id).first()
    if not user:
        return None
    user.api_key = generate_user_api_key()
    db.commit()
    db.refresh(user)
    return user.api_key
