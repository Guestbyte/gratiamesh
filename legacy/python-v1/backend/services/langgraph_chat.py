"""
Orquestación mínima con LangGraph: un nodo async que llama al SDK OpenAI.

La respuesta se serializa con `model_dump(mode="json")` para JSON estable.
Soporta streaming SSE cuando stream=True.
"""

from __future__ import annotations

import inspect
import json
from typing import Any, AsyncIterator, Callable, TypedDict

import logfire
from langgraph.graph import END, START, StateGraph

from backend.core.concurrency import acquire_upstream_slot_chat
from backend.services.chat_guardrails import upstream_timeout_seconds
from backend.services.chat_tracing_openai import build_chat_tracing_openai_client
from backend.services.langfuse_tracing import LangfuseChatConfig
from backend.services.langsmith_tracing import LangSmithChatConfig


class ChatCompletionState(TypedDict, total=False):
    messages: list[dict[str, Any]]
    api_key: str
    base_url: str
    model_name: str
    temperature: float | None
    max_tokens: int | None
    create_extras: dict[str, Any]
    result: dict[str, Any] | None
    langfuse: LangfuseChatConfig | None
    langsmith: LangSmithChatConfig | None
    upstream_timeout_seconds: float | None


def _make_sse_line(data: str) -> bytes:
    """Formato SSE: data: <json>\n\n"""
    return f"data: {data}\n\n".encode("utf-8")


@logfire.instrument("langgraph_call_openai")
async def call_openai(state: ChatCompletionState) -> dict[str, Any]:
    kwargs: dict[str, Any] = {}
    if state.get("temperature") is not None:
        kwargs["temperature"] = state["temperature"]
    if state.get("max_tokens") is not None:
        kwargs["max_tokens"] = state["max_tokens"]
    extras = state.get("create_extras") or {}
    if isinstance(extras, dict):
        kwargs.update(extras)

    lf = state.get("langfuse")
    ls = state.get("langsmith")
    lf_c = lf if isinstance(lf, LangfuseChatConfig) else None
    ls_c = ls if isinstance(ls, LangSmithChatConfig) else None
    tout = state.get("upstream_timeout_seconds")
    async with acquire_upstream_slot_chat():
        client, trace_extras = build_chat_tracing_openai_client(
            api_key=state["api_key"],
            base_url=state["base_url"],
            langfuse=lf_c,
            langsmith=ls_c,
            timeout_seconds=float(tout) if tout is not None else None,
        )
        resp = await client.chat.completions.create(
            model=state["model_name"],
            messages=state["messages"],
            **kwargs,
            **trace_extras,
        )
    return {"result": resp.model_dump(mode="json")}


def build_chat_completion_graph():
    g = StateGraph(ChatCompletionState)
    g.add_node("call_openai", call_openai)
    g.add_edge(START, "call_openai")
    g.add_edge("call_openai", END)
    return g.compile()


_chat_graph = None


def get_chat_completion_graph():
    global _chat_graph
    if _chat_graph is None:
        _chat_graph = build_chat_completion_graph()
    return _chat_graph


async def run_chat_completion(
    *,
    messages: list[dict[str, Any]],
    api_key: str,
    base_url: str,
    model_name: str,
    temperature: float | None,
    max_tokens: int | None,
    create_extras: dict[str, Any] | None = None,
    langfuse: LangfuseChatConfig | None = None,
    langsmith: LangSmithChatConfig | None = None,
) -> dict[str, Any]:
    """Ejecuta el grafo y devuelve el dict de chat completion (forma OpenAI)."""
    state: ChatCompletionState = {
        "messages": messages,
        "api_key": api_key,
        "base_url": base_url,
        "model_name": model_name,
        "temperature": temperature,
        "max_tokens": max_tokens,
        "create_extras": create_extras or {},
        "langfuse": langfuse,
        "langsmith": langsmith,
        "upstream_timeout_seconds": upstream_timeout_seconds(),
    }
    graph = get_chat_completion_graph()
    final = await graph.ainvoke(state)
    out = final.get("result")
    if not isinstance(out, dict):
        raise RuntimeError("LangGraph did not produce a result dict")
    return out


@logfire.instrument("langgraph_stream_chat_completion", allow_generator=True)
async def stream_chat_completion(
    *,
    messages: list[dict[str, Any]],
    api_key: str,
    base_url: str,
    model_name: str,
    temperature: float | None,
    max_tokens: int | None,
    create_extras: dict[str, Any] | None = None,
    langfuse: LangfuseChatConfig | None = None,
    langsmith: LangSmithChatConfig | None = None,
    on_usage_recorded: Callable[[dict[str, Any]], Any] | None = None,
) -> AsyncIterator[bytes]:
    """
    Llama a OpenAI con stream=True y produce chunks SSE (formato OpenAI).
    Yield bytes para StreamingResponse.
    Tras cerrar la conexión, opcionalmente `on_usage_recorded(dict usage)` cuando el proveedor incluye uso.
    """
    kwargs: dict[str, Any] = {}
    if temperature is not None:
        kwargs["temperature"] = temperature
    if max_tokens is not None:
        kwargs["max_tokens"] = max_tokens
    if create_extras:
        kwargs.update(create_extras)

    if langfuse is not None or langsmith is not None:
        so = kwargs.get("stream_options")
        if isinstance(so, dict):
            merged = {**so, "include_usage": True}
        else:
            merged = {"include_usage": True}
        kwargs["stream_options"] = merged

    usage_holder: dict[str, Any] = {}

    async def _body() -> AsyncIterator[bytes]:
        async with acquire_upstream_slot_chat():
            client, trace_extras = build_chat_tracing_openai_client(
                api_key=api_key,
                base_url=base_url,
                langfuse=langfuse,
                langsmith=langsmith,
                timeout_seconds=upstream_timeout_seconds(),
            )
            stream = await client.chat.completions.create(
                model=model_name,
                messages=messages,
                stream=True,
                **kwargs,
                **trace_extras,
            )

            async for chunk in stream:
                data = chunk.model_dump(mode="json")
                if isinstance(data.get("usage"), dict):
                    usage_holder["usage"] = data["usage"]
                u_obj = getattr(chunk, "usage", None)
                if u_obj is not None and hasattr(u_obj, "model_dump"):
                    usage_holder["usage"] = u_obj.model_dump(mode="json")
                yield _make_sse_line(json.dumps(data))

            yield _make_sse_line("[DONE]")

    async for chunk_b in _body():
        yield chunk_b

    ud = usage_holder.get("usage")
    if ud and callable(on_usage_recorded):
        r = on_usage_recorded(ud)
        if inspect.isawaitable(r):
            await r
