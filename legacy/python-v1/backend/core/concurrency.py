"""
Pools de concurrencia hacia upstream (ARS test 20):

- **chat**: completions OpenAI-compat (`LangGraph`/raw/knowledge inference).
- **worker**: embeddings y sync LiteLLM (no agravan cola de inferencia).

`app_settings`: `max_concurrent_upstream` (chat) y `max_concurrent_upstream_embedding` (worker).
"""

from __future__ import annotations

import asyncio
from contextlib import asynccontextmanager

UPSTREAM_CONCURRENCY_MAX = 10_000
DEFAULT_MAX_CONCURRENT_UPSTREAM = 200
DEFAULT_MAX_CONCURRENT_UPSTREAM_EMBED = 80

_chat_limit = DEFAULT_MAX_CONCURRENT_UPSTREAM
_worker_limit = DEFAULT_MAX_CONCURRENT_UPSTREAM_EMBED
_chat_sem: asyncio.Semaphore | None = None
_worker_sem: asyncio.Semaphore | None = None


def clamp_upstream_limit(n: int) -> int:
    return max(1, min(int(n), UPSTREAM_CONCURRENCY_MAX))


def configure_upstream_pools(chat_limit: int, worker_limit: int) -> None:
    global _chat_sem, _worker_sem, _chat_limit, _worker_limit
    _chat_limit = clamp_upstream_limit(chat_limit)
    _worker_limit = clamp_upstream_limit(worker_limit)
    _chat_sem = asyncio.Semaphore(_chat_limit)
    _worker_sem = asyncio.Semaphore(_worker_limit)
    try:
        from backend.core.sofia_metrics import set_upstream_pool_limits_and_gauges_max

        set_upstream_pool_limits_and_gauges_max(chat=_chat_limit, worker=_worker_limit)
    except Exception:
        pass


def configure_upstream_concurrency(limit: int) -> None:
    """Compat: solo reposiciona pool chat."""
    configure_upstream_pools(limit, DEFAULT_MAX_CONCURRENT_UPSTREAM_EMBED)


def get_upstream_limit() -> int:
    return _chat_limit


def get_upstream_worker_limit() -> int:
    return _worker_limit


def _ensure_chat_sem() -> asyncio.Semaphore:
    global _chat_sem
    if _chat_sem is None:
        configure_upstream_pools(
            DEFAULT_MAX_CONCURRENT_UPSTREAM, DEFAULT_MAX_CONCURRENT_UPSTREAM_EMBED
        )
    assert _chat_sem is not None
    return _chat_sem


def _ensure_worker_sem() -> asyncio.Semaphore:
    global _worker_sem
    if _worker_sem is None:
        configure_upstream_pools(
            DEFAULT_MAX_CONCURRENT_UPSTREAM, DEFAULT_MAX_CONCURRENT_UPSTREAM_EMBED
        )
    assert _worker_sem is not None
    return _worker_sem


@asynccontextmanager
async def acquire_upstream_slot_chat():
    sem = _ensure_chat_sem()
    from backend.core.sofia_metrics import (
        upstream_slot_enter_chat,
        upstream_slot_exit_chat,
    )

    await sem.acquire()
    upstream_slot_enter_chat()
    try:
        yield
    finally:
        upstream_slot_exit_chat()
        sem.release()


@asynccontextmanager
async def acquire_upstream_slot_worker():
    sem = _ensure_worker_sem()
    from backend.core.sofia_metrics import (
        upstream_slot_enter_worker,
        upstream_slot_exit_worker,
    )

    await sem.acquire()
    upstream_slot_enter_worker()
    try:
        yield
    finally:
        upstream_slot_exit_worker()
        sem.release()


acquire_upstream_slot = acquire_upstream_slot_chat


def upstream_httpx_limits():
    """Límite httpx alineado con pool chat."""
    import httpx

    n = max(1, get_upstream_limit())
    keep = min(n, 50)
    return httpx.Limits(max_connections=n, max_keepalive_connections=keep)
