"""Tests de /api/v1/version y /api/v1/ready."""

from fastapi.testclient import TestClient


def test_version_returns_version_and_service(client: TestClient) -> None:
    """GET /api/v1/version retorna version y service."""
    r = client.get("/api/v1/version")
    assert r.status_code == 200
    data = r.json()
    assert "version" in data
    assert "service" in data
    assert data["service"] == "sofia"


def test_ready_returns_200_when_db_ok(client: TestClient) -> None:
    """GET /api/v1/ready retorna 200 con checks si las BD responden."""
    r = client.get("/api/v1/ready")
    assert r.status_code == 200
    data = r.json()
    assert data["status"] == "ready"
    assert "checks" in data
    assert data["checks"]["app_database"] is True
    assert data["checks"]["catalog_database"] is True
    assert data["checks"].get("postgresql") in (None, True)
