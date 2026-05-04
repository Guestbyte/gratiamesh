"""
Registro de Langfuse para POST /raw/.../chat/completions (OpenAI SDK instrumentado).

Tracing desactivado (nop de terceros)
-------------------------------------
Si no hay configuración Langfuse válida, :func:`make_async_openai_client` devuelve **solo**
``openai.AsyncOpenAI`` sin importar ni registrar Langfuse. Sin wrappers = sin overhead de
instrumentación en ese request (más allá del coste normal de ``get_app_settings`` en la ruta raw).

Langfuse + LangSmith a la vez (cuando exista Smith)
---------------------------------------------------
Si ambos estuvieran activos sobre la misma llamada:

- **Doble trabajo:** cada proveedor puede enganchar la misma API (hooks, spans, envíos HTTP),
  con más CPU, latencia y puntos de fallo.
- **Doble almacenamiento / coste:** mismas ejecuciones en dos productos.
- **Wrappers anidados:** el orden importa; combinaciones mal definidas pueden duplicar eventos,
  romper streaming o dar errores sutiles según versiones del SDK.
- **Operación:** dos UIs y dos conjuntos de credenciales que mantener alineados.

Recomendación de producto: **exclusión mutua** (solo uno habilitado) o una política explícita
de prioridad documentada; no encadenar dos wrappers sin pruebas fuertes.

Este módulo solo implementa Langfuse hoy; al añadir LangSmith, el contrato deseado es:
``langfuse is None and langsmith is None`` → rama temprana con OpenAI nativo (nop de tracing).
"""

from __future__ import annotations

from dataclasses import dataclass
from typing import Any

from backend.models.app_settings import AppSettings


@dataclass(frozen=True)
class LangfuseChatConfig:
    public_key: str
    secret_key: str
    host: str


def langfuse_config_from_app_row(row: AppSettings) -> LangfuseChatConfig | None:
    """Solo si está activado y hay claves; si no, el chat usa OpenAI sin Langfuse."""
    if getattr(row, "langsmith_enabled", False):
        return None
    if not getattr(row, "langfuse_enabled", False):
        return None
    pk = (getattr(row, "langfuse_public_key", None) or "").strip()
    sk = (getattr(row, "langfuse_secret_key", None) or "").strip()
    host = (
        getattr(row, "langfuse_host", None) or ""
    ).strip() or "http://localhost:3000"
    if not pk or not sk:
        return None
    return LangfuseChatConfig(public_key=pk, secret_key=sk, host=host)


def ensure_langfuse_registered(cfg: LangfuseChatConfig) -> None:
    """Registra el cliente Langfuse (singleton por public_key) para el wrapper OpenAI."""
    from langfuse import Langfuse

    Langfuse(public_key=cfg.public_key, secret_key=cfg.secret_key, host=cfg.host)


def make_async_openai_client(
    *,
    api_key: str,
    base_url: str,
    langfuse: LangfuseChatConfig | None,
    timeout: float | None = None,
):
    """
    Sin Langfuse (y en el futuro sin LangSmith): cliente OpenAI estándar únicamente.

    No se importa ``langfuse`` en esta rama, para que el path sea un nop respecto al tracing.
    """
    if langfuse is None:
        from openai import AsyncOpenAI

        kw: dict = {"api_key": api_key, "base_url": base_url or None}
        if timeout is not None:
            kw["timeout"] = float(timeout)
        return AsyncOpenAI(**kw)
    ensure_langfuse_registered(langfuse)
    from langfuse.openai import AsyncOpenAI

    kw2: dict = {"api_key": api_key, "base_url": base_url or None}
    if timeout is not None:
        kw2["timeout"] = float(timeout)
    return AsyncOpenAI(**kw2)


def langfuse_create_extras(langfuse: LangfuseChatConfig | None) -> dict[str, Any]:
    """Sin Langfuse: dict vacío (no se añaden kwargs extra a ``chat.completions.create``)."""
    if langfuse is None:
        return {}
    return {
        "langfuse_public_key": langfuse.public_key,
        "name": "gratiamesh-chat",
    }
