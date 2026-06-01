"""Tests CRUD de subscriptions."""

from fastapi.testclient import TestClient

PAYLOAD = {
    "name": "sub-hourly",
    "url": "https://example.com/webhook",
    "cron": "0 * * * *",
    "user_ids": ["user1", "user2"],
    "roles": ["admin", "reader"],
}


def test_list_subscriptions_empty(client: TestClient) -> None:
    """GET /api/v1/subscriptions retorna lista vacía."""
    r = client.get("/api/v1/subscriptions")
    assert r.status_code == 200
    assert r.json() == []


def test_create_subscription(client: TestClient) -> None:
    """POST /api/v1/subscriptions crea una suscripción."""
    r = client.post("/api/v1/subscriptions", json=PAYLOAD)
    assert r.status_code == 201
    data = r.json()
    assert data["id"] == 1
    assert data["name"] == PAYLOAD["name"]
    assert data["url"] == PAYLOAD["url"]
    assert data["cron"] == PAYLOAD["cron"]
    assert data["user_ids"] == PAYLOAD["user_ids"]
    assert data["roles"] == PAYLOAD["roles"]
    assert data.get("enabled") is True
    assert data["last_execution"] is None
    assert "created_at" in data
    assert "updated_at" in data


def test_create_subscription_invalid_cron(client: TestClient) -> None:
    """POST rechaza expresión cron inválida."""
    bad = {**PAYLOAD, "cron": "invalid cron"}
    r = client.post("/api/v1/subscriptions", json=bad)
    assert r.status_code == 422


def test_get_subscription(client: TestClient) -> None:
    """GET /api/v1/subscriptions/{id} retorna la suscripción."""
    client.post("/api/v1/subscriptions", json=PAYLOAD)
    r = client.get("/api/v1/subscriptions/1")
    assert r.status_code == 200
    assert r.json()["name"] == PAYLOAD["name"]


def test_get_subscription_404(client: TestClient) -> None:
    """GET /api/v1/subscriptions/{id} retorna 404 si no existe."""
    r = client.get("/api/v1/subscriptions/999")
    assert r.status_code == 404


def test_update_subscription(client: TestClient) -> None:
    """PUT /api/v1/subscriptions/{id} actualiza."""
    client.post("/api/v1/subscriptions", json=PAYLOAD)
    r = client.put(
        "/api/v1/subscriptions/1",
        json={"name": "updated-name", "url": "https://other.com"},
    )
    assert r.status_code == 200
    assert r.json()["name"] == "updated-name"
    assert r.json()["url"] == "https://other.com"
    assert r.json()["cron"] == PAYLOAD["cron"]


def test_update_subscription_404(client: TestClient) -> None:
    """PUT retorna 404 si no existe."""
    r = client.put("/api/v1/subscriptions/999", json={"name": "x"})
    assert r.status_code == 404


def test_update_subscription_enabled_pause_resume(client: TestClient) -> None:
    """PUT puede pausar/reanudar con enabled."""
    client.post("/api/v1/subscriptions", json=PAYLOAD)
    r = client.put("/api/v1/subscriptions/1", json={"enabled": False})
    assert r.status_code == 200
    assert r.json()["enabled"] is False
    r2 = client.put("/api/v1/subscriptions/1", json={"enabled": True})
    assert r2.status_code == 200
    assert r2.json()["enabled"] is True


def test_delete_subscription(client: TestClient) -> None:
    """DELETE /api/v1/subscriptions/delete/{id} elimina."""
    client.post("/api/v1/subscriptions", json=PAYLOAD)
    r = client.delete("/api/v1/subscriptions/delete/1")
    assert r.status_code == 204
    r2 = client.get("/api/v1/subscriptions/1")
    assert r2.status_code == 404


def test_delete_subscription_404(client: TestClient) -> None:
    """DELETE retorna 404 si no existe."""
    r = client.delete("/api/v1/subscriptions/delete/999")
    assert r.status_code == 404


def test_subscription_name_unique(client: TestClient) -> None:
    """Nombre de suscripción debe ser único → 409 Conflict."""
    client.post("/api/v1/subscriptions", json=PAYLOAD)
    r = client.post("/api/v1/subscriptions", json=PAYLOAD)
    assert r.status_code == 409
    assert "already exists" in r.json()["detail"].lower()
