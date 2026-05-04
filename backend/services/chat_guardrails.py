"""
Guardrails por defecto en el borde de chat upstream (ARS test 9): tope de salida y tiempo HTTP LLM.

Configuración vía entorno:
- ``SOFIA_APP_CHAT_PLATFORM_MAX_OUTPUT_TOKENS`` (default 8192): techo aplicado después de límites del LLM.
- ``SOFIA_APP_CHAT_UPSTREAM_TIMEOUT_SECONDS`` (default 120): timeout HTTP del cliente AsyncOpenAI (lectura incluso streaming).

No sustituye presupuesto por usuario/agente (se puede ampliar después).
"""

from __future__ import annotations

import os


def platform_max_output_tokens_cap() -> int:
    raw = (
        os.getenv("SOFIA_APP_CHAT_PLATFORM_MAX_OUTPUT_TOKENS")
        or os.getenv("SOFIA_LIGHT_CHAT_PLATFORM_MAX_OUTPUT_TOKENS")
        or ""
    ).strip()
    if not raw:
        return 8192
    try:
        n = int(raw)
        return max(256, min(int(n), 128_000))
    except ValueError:
        return 8192


def upstream_timeout_seconds() -> float:
    raw = (
        os.getenv("SOFIA_APP_CHAT_UPSTREAM_TIMEOUT_SECONDS")
        or os.getenv("SOFIA_LIGHT_CHAT_UPSTREAM_TIMEOUT_SECONDS")
        or ""
    ).strip()
    if not raw:
        return 120.0
    try:
        sec = float(raw)
        return max(5.0, min(sec, 600.0))
    except ValueError:
        return 120.0


def clamp_max_output_tokens(
    *, llm_max_output: int | None, requested: int | None
) -> int:
    """
    Resuelve tokens de salida con techo global de plataforma y techo opcional por fila LLM.

    Cuando ``requested`` es None se usa como base ``llm_max_output`` si existe; si no, sólo ``platform_cap``.
    """
    plat = platform_max_output_tokens_cap()
    if requested is not None:
        base = requested
        if llm_max_output is not None:
            base = min(int(requested), int(llm_max_output))
        return max(1, min(int(base), plat))
    if llm_max_output is not None:
        return max(1, min(int(llm_max_output), plat))
    return max(1, plat)
