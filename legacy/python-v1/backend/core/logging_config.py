"""
Nivel de registro de aplicación (INFO producción vs DEBUG desarrollo).

- **INFO (recomendado en producción):** eventos relevantes (peticiones, errores, tareas); sin SQL detallado;
  librerías HTTP/S3 en WARNING para reducir ruido.
- **DEBUG:** más detalle en `backend.*`, uvicorn/fastapi; consultas SQL vía `sqlalchemy.engine` (INFO);
  Logfire `min_level` / consola en debug; clientes HTTP más verbosos.

La preferencia persistida vive en `app_settings.application_log_level`. Variables opcionales de arranque
(sin BD aún): `SOFIA_APP_LOG_LEVEL` o `SOFIA_LIGHT_LOG_LEVEL` con valores `INFO` o `DEBUG`.
"""

from __future__ import annotations

import logging
import os
from typing import Literal

LevelName = Literal["INFO", "DEBUG"]

_ALLOWED: frozenset[str] = frozenset({"INFO", "DEBUG"})


def normalize_application_log_level(value: str | None) -> LevelName:
    u = (value or "").strip().upper()
    if u in _ALLOWED:
        return u  # type: ignore[return-value]
    return "INFO"


def initial_log_level_from_env() -> LevelName:
    raw = (
        (os.getenv("SOFIA_APP_LOG_LEVEL") or os.getenv("SOFIA_LIGHT_LOG_LEVEL") or "")
        .strip()
        .upper()
    )
    return normalize_application_log_level(raw)


def apply_application_log_level(level: str | None) -> None:
    """Aplica nivel a loggers estándar, SQLAlchemy y Logfire (reconfiguración segura post-inicio)."""
    lv = normalize_application_log_level(level)
    is_debug = lv == "DEBUG"
    numeric = logging.DEBUG if is_debug else logging.INFO

    logging.getLogger("backend").setLevel(numeric)
    for name in ("uvicorn", "uvicorn.error", "uvicorn.access", "fastapi", "starlette"):
        logging.getLogger(name).setLevel(numeric)

    # SQL: en DEBUG se emiten sentencias (nivel INFO en el logger del engine).
    logging.getLogger("sqlalchemy.engine").setLevel(
        logging.INFO if is_debug else logging.WARNING
    )
    logging.getLogger("sqlalchemy.pool").setLevel(logging.WARNING)
    logging.getLogger("sqlalchemy.orm").setLevel(
        logging.INFO if is_debug else logging.WARNING
    )

    for name in ("httpx", "httpcore", "urllib3", "boto3", "botocore", "s3transfer"):
        logging.getLogger(name).setLevel(logging.DEBUG if is_debug else logging.WARNING)

    lf_level: Literal["info", "debug"] = "debug" if is_debug else "info"
    _configure_logfire_level(lf_level)


def _configure_logfire_level(lf_level: Literal["info", "debug"]) -> None:
    import logfire

    send = bool(os.getenv("LOGFIRE_TOKEN"))
    try:
        logfire.configure(
            send_to_logfire=send,
            console=logfire.ConsoleOptions(min_log_level=lf_level),
            min_level=lf_level,
        )
    except TypeError:
        # Logfire antiguo sin min_level / ConsoleOptions.min_log_level
        logfire.configure(send_to_logfire=send, console=logfire.ConsoleOptions())
