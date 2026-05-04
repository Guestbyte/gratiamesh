"""
Prueba de conectividad con la API pública de Langfuse (Basic Auth: public key / secret key).

Documentación: GET {host}/api/public/projects con usuario=public key, password=secret key.
"""

from __future__ import annotations

import logfire
from sqlalchemy.orm import Session

from backend.schemas.app_settings import (
    LangfuseTestConnectionRequest,
    LangfuseTestConnectionResponse,
)
from backend.services.app_settings_service import get_app_settings


def _merge_langfuse_credentials(
    db: Session,
    body: LangfuseTestConnectionRequest,
) -> tuple[str, str, str] | None:
    row = get_app_settings(db)
    host_raw = (
        body.langfuse_host if body.langfuse_host is not None else row.langfuse_host
    )
    host = (host_raw or "").strip() or "http://localhost:3000"
    host = host.rstrip("/")

    pk_src = (
        body.langfuse_public_key
        if body.langfuse_public_key is not None
        else row.langfuse_public_key
    )
    pk = (pk_src or "").strip()

    sk_src = (
        body.langfuse_secret_key
        if body.langfuse_secret_key is not None
        else row.langfuse_secret_key
    )
    sk = (sk_src or "").strip()

    if not pk or not sk:
        return None
    return host, pk, sk


async def test_langfuse_connection(
    db: Session,
    body: LangfuseTestConnectionRequest,
) -> LangfuseTestConnectionResponse:
    merged = _merge_langfuse_credentials(db, body)
    if merged is None:
        return LangfuseTestConnectionResponse(
            success=False,
            error="Faltan public key o secret key (rellena el formulario o guarda credenciales antes).",
        )
    host, public_key, secret_key = merged
    url = f"{host}/api/public/projects"

    import httpx

    try:
        async with httpx.AsyncClient(timeout=15.0, follow_redirects=True) as client:
            response = await client.get(url, auth=(public_key, secret_key))
    except httpx.TimeoutException:
        logfire.warning("Langfuse test connection: timeout", host=host)
        return LangfuseTestConnectionResponse(
            success=False,
            error="Tiempo de espera agotado al contactar Langfuse.",
        )
    except httpx.RequestError as e:
        logfire.warning("Langfuse test connection: request error", error=str(e))
        return LangfuseTestConnectionResponse(
            success=False,
            error=f"No se pudo conectar con Langfuse: {e!s}",
        )

    if response.status_code == 401:
        return LangfuseTestConnectionResponse(
            success=False,
            error="Langfuse rechazó las claves (HTTP 401). Revisa public key y secret key.",
        )
    if response.status_code >= 400:
        snippet = (response.text or "")[:200]
        return LangfuseTestConnectionResponse(
            success=False,
            error=f"Langfuse respondió HTTP {response.status_code}. {snippet}".strip(),
        )

    return LangfuseTestConnectionResponse(
        success=True,
        error=None,
    )
