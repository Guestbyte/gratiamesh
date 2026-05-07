"""Tests CRUD de webhooks."""

from fastapi.testclient import TestClient

BASE = "/api/v1/webhooks"

PAYLOAD = {
    "name": "wh-test",
    "url": "https://example.com/webhook",
    "event_types": ["alert.created", "alert.resolved"],
    "enabled": True,
    "auth_type": "none",
    "auth_secret": "",
    "custom_headers": {},
}


def test_list_webhooks_empty(client: TestClient) -> None:
    """GET /api/v1/webhooks/webhooks returns empty list initially."""
    r = client.get(BASE)
    assert r.status_code == 200
    assert r.json() == []


def test_create_webhook(client: TestClient) -> None:
    """POST /api/v1/webhooks/webhooks creates a webhook, returns 201."""
    r = client.post(BASE, json=PAYLOAD)
    assert r.status_code == 201
    data = r.json()
    assert data["id"] == 1
    assert data["name"] == PAYLOAD["name"]
    assert data["url"] == PAYLOAD["url"]
    assert data["event_types"] == PAYLOAD["event_types"]
    assert data["enabled"] is True
    assert data["auth_type"] == "none"
    assert data["custom_headers"] == {}
    assert "created_at" in data
    assert "updated_at" in data


def test_get_webhook(client: TestClient) -> None:
    """GET /api/v1/webhooks/webhooks/{id} returns created webhook."""
    client.post(BASE, json=PAYLOAD)
    r = client.get(f"{BASE}/1")
    assert r.status_code == 200
    data = r.json()
    assert data["id"] == 1
    assert data["name"] == PAYLOAD["name"]


def test_update_webhook(client: TestClient) -> None:
    """PUT /api/v1/webhooks/webhooks/{id} updates webhook."""
    client.post(BASE, json=PAYLOAD)
    r = client.put(
        f"{BASE}/1",
        json={"name": "wh-updated", "url": "https://other.com/hook"},
    )
    assert r.status_code == 200
    data = r.json()
    assert data["name"] == "wh-updated"
    assert data["url"] == "https://other.com/hook"
    # Unchanged fields preserved
    assert data["event_types"] == PAYLOAD["event_types"]


def test_delete_webhook(client: TestClient) -> None:
    """DELETE /api/v1/webhooks/webhooks/{id} returns 204."""
    client.post(BASE, json=PAYLOAD)
    r = client.delete(f"{BASE}/1")
    assert r.status_code == 204
    # Confirm deletion
    r2 = client.get(f"{BASE}/1")
    assert r2.status_code == 404


def test_webhook_auth_validation(client: TestClient) -> None:
    """POST with invalid auth_type returns 422."""
    bad = {**PAYLOAD, "auth_type": "oauth2"}
    r = client.post(BASE, json=bad)
    assert r.status_code == 422


def test_webhook_url_validation(client: TestClient) -> None:
    """POST with invalid URL returns 422."""
    bad = {**PAYLOAD, "url": "ftp://bad.example.com"}
    r = client.post(BASE, json=bad)
    assert r.status_code == 422


def test_list_webhooks_paginated(client: TestClient) -> None:
    """GET with skip/limit works."""
    # Create 3 webhooks with unique names
    for i in range(3):
        client.post(BASE, json={**PAYLOAD, "name": f"wh-page-{i}"})

    # Page with limit=2, skip=0
    r = client.get(BASE, params={"skip": 0, "limit": 2})
    assert r.status_code == 200
    assert len(r.json()) == 2

    # Page with skip=2
    r2 = client.get(BASE, params={"skip": 2, "limit": 2})
    assert r2.status_code == 200
    assert len(r2.json()) == 1


def test_get_webhook_404(client: TestClient) -> None:
    """GET /api/v1/webhooks/webhooks/{id} returns 404 if not exists."""
    r = client.get(f"{BASE}/999")
    assert r.status_code == 404


def test_update_webhook_404(client: TestClient) -> None:
    """PUT returns 404 if webhook does not exist."""
    r = client.put(f"{BASE}/999", json={"name": "x"})
    assert r.status_code == 404


def test_delete_webhook_404(client: TestClient) -> None:
    """DELETE returns 404 if webhook does not exist."""
    r = client.delete(f"{BASE}/999")
    assert r.status_code == 404
