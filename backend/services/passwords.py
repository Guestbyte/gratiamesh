"""
Utilidades para hashear/verificar contraseñas (sin dependencias externas).
"""

from __future__ import annotations

import base64
import hashlib
import hmac
import os


def _b64encode(raw: bytes) -> str:
    return base64.b64encode(raw).decode("ascii")


def _b64decode(raw: str) -> bytes:
    return base64.b64decode(raw.encode("ascii"))


def hash_password(
    password: str, *, salt_b64: str | None = None, iterations: int = 210_000
) -> tuple[str, str]:
    """
    Devuelve (salt_b64, hash_b64) usando PBKDF2-HMAC-SHA256.
    """
    if salt_b64 is None:
        salt = os.urandom(16)
        salt_b64 = _b64encode(salt)
    else:
        salt = _b64decode(salt_b64)

    dk = hashlib.pbkdf2_hmac("sha256", password.encode("utf-8"), salt, iterations)
    return salt_b64, _b64encode(dk)


def verify_password(
    password: str, *, salt_b64: str, expected_hash_b64: str, iterations: int = 210_000
) -> bool:
    """
    Verifica password contra (salt, hash). Usa compare_digest para evitar timing leaks.
    """
    _salt_b64, expected = hash_password(
        password, salt_b64=salt_b64, iterations=iterations
    )
    return hmac.compare_digest(expected, expected_hash_b64)
