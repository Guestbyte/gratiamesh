"""
Cifrado en reposo para secretos en SQLite (Fernet con clave derivada).

Clave: env SOFIA_APP_SECRET_KEY (fallback SOFIA_LIGHT_SECRET_KEY), o generada y persistida en system_config.
"""

from __future__ import annotations

import base64
import hashlib

from cryptography.fernet import Fernet, InvalidToken

_fernet_instance: Fernet | None = None


def _fernet() -> Fernet:
    global _fernet_instance
    if _fernet_instance is not None:
        return _fernet_instance

    from backend.core.secret_key import get_or_create_secret_key

    raw = get_or_create_secret_key().encode("utf-8")
    key = base64.urlsafe_b64encode(hashlib.sha256(raw).digest())
    _fernet_instance = Fernet(key)
    return _fernet_instance


def encrypt_secret(plain: str) -> str:
    if not plain:
        return ""
    return _fernet().encrypt(plain.encode("utf-8")).decode("ascii")


def decrypt_secret(token: str) -> str:
    if not token:
        return ""
    try:
        return _fernet().decrypt(token.encode("ascii")).decode("utf-8")
    except InvalidToken:
        return ""

