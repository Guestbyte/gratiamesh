"""Auth: /api/v1/auth/me sin cookie debe devolver 401 JSON (no 500 por HTTPException en middleware)."""

from fastapi.testclient import TestClient

from backend.main import app


def test_auth_me_without_cookie_returns_401_json() -> None:
    """BaseHTTPMiddleware no debe usar HTTPException (Starlette no la mapea bien → 500)."""
    c = TestClient(app)
    r = c.get("/api/v1/auth/me")
    assert r.status_code == 401
    assert r.json() == {"detail": "Not authenticated"}
