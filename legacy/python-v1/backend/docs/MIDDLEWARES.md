# Middlewares y Observabilidad

## Logfire (observabilidad)

Logfire reemplaza el logging tradicional con tracing OpenTelemetry:

- **instrument_fastapi(app)**: spans automáticos por request, argumentos, validation errors, timestamps
- **@logfire.instrument("name")**: spans en funciones críticas (servicios, CRUD)
- **logfire.info()**: logging estructurado
- **Sin LOGFIRE_TOKEN**: output a console. Con token: envía a Pydantic Logfire cloud

```python
# Configurar (main.py)
logfire.configure(send_to_logfire=bool(os.getenv("LOGFIRE_TOKEN")), console=True)
logfire.instrument_fastapi(app)

# Instrumentar función
@logfire.instrument("process_user_request")
def process_user_request(...):
    ...
```

## Orden de middlewares

| Orden | Middleware              | Función                      |
|-------|-------------------------|------------------------------|
| 1     | CORSMiddleware          | OPTIONS preflight, CORS      |
| 2     | SlowAPIMiddleware       | Rate limit global            |
| 3     | SecurityHeadersMiddleware | Headers OWASP              |
| 4     | RequestIDMiddleware     | X-Request-ID para correlación |

## SecurityHeadersMiddleware

X-Frame-Options, X-Content-Type-Options, HSTS, Referrer-Policy, Permissions-Policy.

## RequestIDMiddleware

Añade `X-Request-ID` a las respuestas para correlación cliente-servidor.
