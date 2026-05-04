"""
CRUD de usuarios + hasheo de password.
"""

from __future__ import annotations

import logfire
from sqlalchemy.exc import IntegrityError
from sqlalchemy.orm import Session

from backend.models.user import User
from backend.schemas.user import UserCreate, UserUpdate
from backend.services.passwords import hash_password
from backend.services.user_api_key import generate_user_api_key


@logfire.instrument("list_users")
def list_users(db: Session, skip: int = 0, limit: int = 100) -> list[User]:
    return db.query(User).offset(skip).limit(limit).all()


@logfire.instrument("get_user")
def get_user(db: Session, user_id: int) -> User | None:
    return db.query(User).filter(User.id == user_id).first()


@logfire.instrument("get_user_by_username")
def get_user_by_username(db: Session, username: str) -> User | None:
    return db.query(User).filter(User.username == username).first()


@logfire.instrument("create_user")
def create_user(db: Session, user_in: UserCreate) -> User:
    salt_b64, hash_b64 = hash_password(user_in.password)
    api_key = generate_user_api_key()
    user = User(
        username=user_in.username,
        full_name=user_in.full_name,
        password_salt=salt_b64,
        password_hash=hash_b64,
        is_admin=user_in.isAdmin,
        enabled=user_in.enabled,
        api_key=api_key,
    )
    db.add(user)
    db.commit()
    db.refresh(user)
    return user


@logfire.instrument("update_user")
def update_user(db: Session, user_id: int, user_in: UserUpdate) -> User | None:
    user = get_user(db, user_id)
    if not user:
        return None

    data = user_in.model_dump(exclude_unset=True)
    # Password opcional: si viene, re-hashear.
    if "password" in data and data["password"] is not None:
        salt_b64, hash_b64 = hash_password(data["password"])
        user.password_salt = salt_b64
        user.password_hash = hash_b64
        data.pop("password", None)

    # Mapear isAdmin->is_admin (pydantic usa isAdmin en el schema).
    if "isAdmin" in data:
        user.is_admin = data.pop("isAdmin")
    if "enabled" in data:
        user.enabled = data["enabled"]
    if "full_name" in data:
        user.full_name = data["full_name"]

    db.commit()
    db.refresh(user)
    return user


@logfire.instrument("delete_user")
def delete_user(db: Session, user_id: int) -> bool:
    user = get_user(db, user_id)
    if not user:
        return False
    db.delete(user)
    db.commit()
    return True

