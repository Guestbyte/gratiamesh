# Testing Backend (pytest)

Tests de la API FastAPI bajo `gratiamesh/backend/`.

## Requisitos

```bash
pip install -r requirements.txt
```

Dependencias de testing: `pytest>=9.0.0`, `pytest-asyncio>=0.24.0`, `httpx>=0.28.0`.

## Ejecución

Desde la raíz **`gratiamesh/`** (recomendado):

```bash
make test-backend
```

Desde **`backend/`**:

```bash
pytest
pytest -v

# Un fichero o patrón
pytest tests/test_api_subscriptions.py -v
pytest -k "llm" -v
```

## Cobertura (opcional)

```bash
pip install pytest-cov
pytest --cov=. --cov-report=term-missing
```

(Ajusta el paquete en `--cov=` si quieres limitar el informe a módulos concretos.)

## Estructura

```
backend/
├── conftest.py           # Fixtures globales (p. ej. client + SQLite en memoria)
├── tests/                # test_*.py (API, auth, audit, alerts, storage, datasources, …)
└── docs/
    └── TESTING.md
```

La lista de ficheros evoluciona; para ver suites cargadas:

```bash
cd backend && pytest --collect-only -q
```

## Configuración

- **Base de datos en tests:** SQLite en memoria (`sqlite:///:memory:`) según fixtures en `conftest.py` / overrides de `DATABASE_URL`.
- **Config pytest:** `pyproject.toml` (`testpaths`, `pythonpath`, `asyncio_mode`).

## Fixture `client`

```python
def test_example(client: TestClient) -> None:
    r = client.get("/api/v1/health")
    assert r.status_code == 200
```

`client` es un `TestClient` de FastAPI con entorno de test aislado; el detalle depende de `conftest.py`.

## Relación con E2E

Los E2E del frontend (Playwright) ejercitan el stack real vía Docker Compose; no sustituyen estos tests. Ver `gratiamesh/frontend/docs/TESTING.md` y `.cursor/skills/gratiamesh-testing/SKILL.md`.
