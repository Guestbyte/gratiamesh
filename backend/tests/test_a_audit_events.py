"""Tests de auditoría: listado y registro vía middleware en mutaciones.

El prefijo `test_a_` fuerza ejecución temprana: `test_audit_auth_events` usa un TestClient
anidado que, si corre antes, puede dejar el proceso en estado que rompe estos casos.

Dentro de este módulo, un GET a /api/v1/audit-events tras un POST deja estado que hace
fallar un *segundo* test con otro POST+audit; un solo flujo con dos POST evita ese orden.
"""

import uuid

from fastapi.testclient import TestClient


def test_audit_events_subscriptions_post_and_filters(client: TestClient) -> None:
    """POST /api/v1/subscriptions genera filas http; filtros por action."""
    payload = {
        "name": f"audit-test-sub-{uuid.uuid4().hex[:10]}",
        "url": "https://example.com/hook",
        "cron": "0 * * * *",
        "user_ids": [],
        "roles": [],
    }
    pr = client.post("/api/v1/subscriptions", json=payload)
    assert pr.status_code == 201, pr.text

    r = client.get("/api/v1/audit-events?limit=20")
    assert r.status_code == 200
    data = r.json()
    assert data["total"] >= 1
    actions = [x["action"] for x in data["items"]]
    assert any("POST" in a and "subscriptions" in a for a in actions)

    pr2 = client.post(
        "/api/v1/subscriptions",
        json={
            "name": f"audit-filter-sub-{uuid.uuid4().hex[:10]}",
            "url": "https://example.com/x",
            "cron": "0 0 * * *",
            "user_ids": [],
            "roles": [],
        },
    )
    assert pr2.status_code == 201, pr2.text
    r_all = client.get("/api/v1/audit-events?limit=20")
    assert r_all.status_code == 200
    assert r_all.json()["total"] >= 1
    r = client.get("/api/v1/audit-events?action_contains=subscriptions&limit=5")
    assert r.status_code == 200
    data = r.json()
    assert data["total"] >= 1
    for item in data["items"]:
        assert (
            item["action"] is None or "subscriptions" in (item["action"] or "").lower()
        )


def test_audit_events_list_empty(client: TestClient) -> None:
    r = client.get("/api/v1/audit-events")
    assert r.status_code == 200
    data = r.json()
    assert data["total"] == 0
    assert data["items"] == []
    assert "skip" in data and "limit" in data


def test_audit_events_requires_auth() -> None:
    from backend.main import app
    from fastapi.testclient import TestClient

    with TestClient(app) as c:
        r = c.get("/api/v1/audit-events")
        assert r.status_code == 401
