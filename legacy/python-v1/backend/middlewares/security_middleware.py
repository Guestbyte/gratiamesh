"""
Middleware de security headers (OWASP recomendados).

Headers precomputados para evitar overhead por request.
"""

from starlette.middleware.base import BaseHTTPMiddleware

# Headers precomputados (evitar creación por request)
_CSP_DEFAULT = (
    "default-src 'self'; "
    "base-uri 'self'; "
    "object-src 'none'; "
    "frame-ancestors 'none'; "
    "img-src 'self' data:; "
    "font-src 'self' data:; "
    "connect-src 'self'; "
    "script-src 'self' 'unsafe-inline'; "
    "style-src 'self' 'unsafe-inline'"
)

# Swagger UI de FastAPI (por defecto) carga assets desde CDN y favicon remoto.
# Mantener CSP estricto en el resto de rutas; ampliar sólo en /docs*/openapi.
_CSP_DOCS = (
    "default-src 'self'; "
    "base-uri 'self'; "
    "object-src 'none'; "
    "frame-ancestors 'none'; "
    "img-src 'self' data: https://fastapi.tiangolo.com; "
    "font-src 'self' data:; "
    "connect-src 'self'; "
    "script-src 'self' 'unsafe-inline' https://cdn.jsdelivr.net; "
    "style-src 'self' 'unsafe-inline' https://cdn.jsdelivr.net"
)

_SECURITY_HEADERS_BASE = {
    "X-Frame-Options": "DENY",
    "X-Content-Type-Options": "nosniff",
    "X-XSS-Protection": "1; mode=block",
    "Referrer-Policy": "strict-origin-when-cross-origin",
    "Permissions-Policy": "geolocation=(), microphone=(), camera=()",
    # CSP compatible con Astro estático actual (usa scripts/styles inline).
    # Endurecer a hashes/nonces cuando el frontend deje de depender de inline scripts.
    "Content-Security-Policy": _CSP_DEFAULT,
    # HSTS: 2 años, incluir subdominios (solo efectivo en HTTPS)
    "Strict-Transport-Security": "max-age=63072000; includeSubDomains; preload",
}


class SecurityHeadersMiddleware(BaseHTTPMiddleware):
    """Añade security headers a todas las respuestas."""

    async def dispatch(self, request, call_next):
        response = await call_next(request)
        headers = _SECURITY_HEADERS_BASE
        path = request.url.path or ""
        if (
            path == "/openapi.json"
            or path.startswith("/docs")
            or path.startswith("/redoc")
        ):
            for name, value in headers.items():
                response.headers[name] = value
            response.headers["Content-Security-Policy"] = _CSP_DOCS
            return response

        for name, value in headers.items():
            response.headers[name] = value
        return response
