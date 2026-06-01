"""
Middlewares: security headers, rate limit, request ID.

Observabilidad: Logfire (instrument_fastapi) — tracing, latency, validation errors.
Orden: CORS → RateLimit → SecurityHeaders → RequestID
"""
