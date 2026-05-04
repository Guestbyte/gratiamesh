"""
Esquemas Pydantic para CRUD de usuarios.
"""

from __future__ import annotations

from pydantic import BaseModel, ConfigDict, Field

from backend.schemas.user_api_key import UserApiKeyRevealed


class UserCreate(BaseModel):
    username: str = Field(..., min_length=1)
    full_name: str = Field(..., min_length=1)
    password: str = Field(..., min_length=1)
    isAdmin: bool = False
    enabled: bool = True


class UserUpdate(BaseModel):
    full_name: str | None = None
    password: str | None = None
    isAdmin: bool | None = None
    enabled: bool | None = None


class UserResponse(BaseModel):
    id: int
    username: str
    full_name: str
    isAdmin: bool = Field(validation_alias="is_admin")
    enabled: bool

    model_config = ConfigDict(from_attributes=True, populate_by_name=True)


class UserCreateResponse(UserResponse, UserApiKeyRevealed):
    """Respuesta al crear usuario: incluye api_key (solo se muestra una vez)."""

