"""
HTTP RED-style: contadores por método + plantilla de ruta + clase de status, histograma de duración.
No registra GET /metrics (evita ruido en scrapes).
"""

from __future__ import annotations

import time

from starlette.middleware.base import BaseHTTPMiddleware
from starlette.requests import Request
from starlette.responses import Response
from starlette.routing import Mount

from backend.core.sofia_metrics import (
    record_http_request,
    record_raw_chat_if_applicable,
)


def _route_label(request: Request) -> str:
    route = request.scope.get("route")
    if route is None:
        return request.url.path.split("?", 1)[0] or "/"
    if isinstance(route, Mount):
        return "static"
    p = getattr(route, "path", None)
    if isinstance(p, str) and p:
        return p
    return request.url.path.split("?", 1)[0] or "/"


class PrometheusHTTPMiddleware(BaseHTTPMiddleware):
    async def dispatch(self, request: Request, call_next) -> Response:
        path = request.url.path.split("?", 1)[0]
        if path == "/metrics":
            return await call_next(request)

        method = request.method
        t0 = time.perf_counter()
        response = await call_next(request)
        dt = time.perf_counter() - t0
        route = _route_label(request)
        record_http_request(
            method=method,
            route=route,
            status_code=response.status_code,
            duration_sec=dt,
        )
        record_raw_chat_if_applicable(
            path=path,
            method=method,
            status_code=response.status_code,
            duration_sec=dt,
        )
        return response
