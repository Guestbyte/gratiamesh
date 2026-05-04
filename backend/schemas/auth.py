"""
Esquemas Pydantic para autenticación con cookies.
"""

from __future__ import annotations

from pydantic import BaseModel


class LoginRequest(BaseModel):
    username: str
    password: str


class LogoutResponse(BaseModel):
    status: str = "ok"


class UserMe(BaseModel):
    id: int
    username: str
    full_name: str
    isAdmin: bool
    enabled: bool

