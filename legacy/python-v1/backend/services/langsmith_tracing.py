"""LangSmith: trazas para POST /raw/.../chat/completions vía ``wrap_openai`` (exclusivo con Langfuse)."""

from __future__ import annotations

from dataclasses import dataclass

from backend.models.app_settings import AppSettings


@dataclass(frozen=True)
class LangSmithChatConfig:
    api_key: str
    api_url: str
    project: str
    workspace_id: str | None


def langsmith_config_from_app_row(row: AppSettings) -> LangSmithChatConfig | None:
    if getattr(row, "langfuse_enabled", False):
        return None
    if not getattr(row, "langsmith_enabled", False):
        return None
    key = (getattr(row, "langsmith_api_key", None) or "").strip()
    if not key:
        return None
    url = (
        getattr(row, "langsmith_api_url", None) or ""
    ).strip() or "https://api.smith.langchain.com"
    proj = (getattr(row, "langsmith_project", None) or "").strip() or "default"
    ws = getattr(row, "langsmith_workspace_id", None)
    ws = (str(ws).strip() if ws else None) or None
    return LangSmithChatConfig(
        api_key=key, api_url=url.rstrip("/"), project=proj, workspace_id=ws
    )


def make_langsmith_async_openai_client(
    *,
    api_key: str,
    base_url: str,
    config: LangSmithChatConfig,
    timeout: float | None = None,
):
    """
    Cliente AsyncOpenAI envuelto por LangSmith. Requiere paquete ``langsmith``.
    """
    from openai import AsyncOpenAI
    from langsmith import Client
    from langsmith.wrappers import wrap_openai

    bkw: dict = {"api_key": api_key, "base_url": base_url or None}
    if timeout is not None:
        bkw["timeout"] = float(timeout)
    base = AsyncOpenAI(**bkw)
    client_kw: dict = {"api_key": config.api_key, "api_url": config.api_url}
    if config.workspace_id:
        client_kw["workspace_id"] = config.workspace_id
    ls_client = Client(**client_kw)
    tracing_extra: dict = {"client": ls_client}
    meta: dict[str, str] = {"project_name": config.project}
    tracing_extra["metadata"] = meta
    return wrap_openai(base, tracing_extra=tracing_extra, chat_name="gratiamesh-chat")
