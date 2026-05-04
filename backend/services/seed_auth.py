"""
Seed de usuarios por defecto cuando la tabla `users` está vacía.

Crea usuario root/root (Root). Sin variables de entorno; tras el primer arranque,
usar Settings → Users o import JSON para gestionar usuarios.
"""

from __future__ import annotations

import logfire
from sqlalchemy.orm import Session

from backend.models.user import User
from backend.services.user_api_key import generate_user_api_key
from backend.services.passwords import hash_password


def seed_default_users(db: Session) -> None:
    """
    Crea el usuario administrador inicial (root/root) si la tabla users está vacía.
    No sobrescribe usuarios existentes.
    """
    if db.query(User).count() > 0:
        return

    salt_b64, hash_b64 = hash_password("root")
    primary = User(
        username="root",
        full_name="Root",
        password_salt=salt_b64,
        password_hash=hash_b64,
        is_admin=True,
        enabled=True,
        api_key=generate_user_api_key(),
    )
    db.add(primary)
    db.commit()
    logfire.info("Seed default auth user created (root)")
