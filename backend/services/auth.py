"""
Servicio de autenticación (sesiones persistidas + verificación de password).
"""

from __future__ import annotations

import os
from datetime import datetime, timedelta
from uuid import uuid4

from backend.core.utc_now import utc_now_naive

import logfire
from fastapi import HTTPException
from sqlalchemy.orm import Session

from backend.models.user import Session as SessionModel, User
from backend.services.passwords import verify_password


COOKIE_NAME = os.getenv("AUTH_COOKIE_NAME", "sofia_session")


def get_session_ttl_hours(db: Session) -> int:
    """TTL de sesión en horas desde app_settings."""
    from backend.services.app_settings_service import get_app_settings

    row = get_app_settings(db)
    return max(1, min(row.auth_session_ttl_hours or 24, 720))


@logfire.instrument("verify_user_password")
def verify_user_password(user: User, password: str) -> bool:
    return verify_password(
        password,
        salt_b64=user.password_salt,
        expected_hash_b64=user.password_hash,
    )


@logfire.instrument("create_session")
def create_session_for_user(db: Session, user: User) -> tuple[str, datetime]:
    session_id = uuid4().hex
    expires_at = utc_now_naive() + timedelta(hours=get_session_ttl_hours(db))
    sess = SessionModel(session_id=session_id, user_id=user.id, expires_at=expires_at)
    db.add(sess)
    db.commit()
    return session_id, expires_at


@logfire.instrument("get_user_from_session")
def get_user_from_session(db: Session, session_id: str) -> User | None:
    if not session_id:
        return None
    sess = (
        db.query(SessionModel)
        .filter(SessionModel.session_id == session_id)
        .first()
    )
    if not sess:
        return None
    if sess.expires_at and sess.expires_at < utc_now_naive():
        # Expirada: limpiar para no acumular.
        db.delete(sess)
        db.commit()
        return None
    return db.query(User).filter(User.id == sess.user_id).first()


@logfire.instrument("delete_session")
def delete_session(db: Session, session_id: str) -> bool:
    sess = db.query(SessionModel).filter(SessionModel.session_id == session_id).first()
    if not sess:
        return False
    db.delete(sess)
    db.commit()
    return True

