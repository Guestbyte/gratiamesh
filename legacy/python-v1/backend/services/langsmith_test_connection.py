"""Prueba de API LangSmith (SDK Client) sin persistir."""

from __future__ import annotations

import logfire
from sqlalchemy.orm import Session

from backend.schemas.app_settings import (
    LangSmithTestConnectionRequest,
    LangSmithTestConnectionResponse,
)
from backend.services.app_settings_service import get_app_settings


def _merge_langsmith_credentials(
    db: Session,
    body: LangSmithTestConnectionRequest,
) -> tuple[str, str, str | None] | None:
    row = get_app_settings(db)
    url_src = (
        body.langsmith_api_url
        if body.langsmith_api_url is not None
        else row.langsmith_api_url
    )
    url = (url_src or "").strip() or "https://api.smith.langchain.com"
    url = url.rstrip("/")

    key_src = (
        body.langsmith_api_key
        if body.langsmith_api_key is not None
        else row.langsmith_api_key
    )
    key = (key_src or "").strip()
    if not key:
        return None

    ws_src = (
        body.langsmith_workspace_id
        if body.langsmith_workspace_id is not None
        else getattr(row, "langsmith_workspace_id", None)
    )
    ws = (str(ws_src).strip() if ws_src else None) or None
    return url, key, ws


def verify_langsmith_connection(
    db: Session,
    body: LangSmithTestConnectionRequest,
) -> LangSmithTestConnectionResponse:
    merged = _merge_langsmith_credentials(db, body)
    if merged is None:
        return LangSmithTestConnectionResponse(
            success=False,
            error="Falta API key (rellena el formulario o guarda credenciales antes).",
        )
    api_url, api_key, workspace_id = merged
    try:
        from langsmith import Client

        kw: dict = {"api_key": api_key, "api_url": api_url}
        if workspace_id:
            kw["workspace_id"] = workspace_id
        client = Client(**kw)
        next(client.list_projects(limit=1), None)
    except Exception as e:
        logfire.warning("LangSmith test connection failed", error=str(e))
        return LangSmithTestConnectionResponse(success=False, error=str(e))
    return LangSmithTestConnectionResponse(success=True, error=None)
