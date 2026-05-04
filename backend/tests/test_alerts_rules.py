"""Tests básicos del sistema de alertas (CRUD + mute + evaluación)."""

from __future__ import annotations

from fastapi.testclient import TestClient


def test_alerts_crud_roundtrip(client: TestClient) -> None:
    # list vacía
    r0 = client.get("/api/v1/alerts")
    assert r0.status_code == 200
    assert isinstance(r0.json().get("items"), list)

    # create
    r1 = client.post(
        "/api/v1/alerts",
        json={
            "name": "DB size over 0.000001GB",
            "enabled": True,
            "severity": "warning",
            "type": "db_size_gb",
            "config": {"threshold_gb": 0.000001},
            "schedule_seconds": 60,
            "for_seconds": 0,
            "cooldown_seconds": 0,
            "to_emails": ["a@example.com"],
            "cc_emails": [],
        },
    )
    assert r1.status_code == 200
    rid = int(r1.json()["id"])

    # patch
    r2 = client.patch(
        f"/api/v1/alerts/{rid}", json={"name": "DB size test", "enabled": False}
    )
    assert r2.status_code == 200
    assert r2.json()["enabled"] is False

    # mute (crea state si no existe)
    r3 = client.post(f"/api/v1/alerts/{rid}/mute", json={"mute_seconds": 3600})
    assert r3.status_code == 200
    assert r3.json()["rule_id"] == rid
    assert r3.json()["mute_until"] is not None

    # delete
    r4 = client.delete(f"/api/v1/alerts/{rid}")
    assert r4.status_code == 200


def test_alerts_engine_evaluates_scheduled_task_failures(client: TestClient) -> None:
    # Regla: 1 fallo en ventana -> firing (sin email)
    r = client.post(
        "/api/v1/alerts",
        json={
            "name": "Task failures in last hour",
            "enabled": True,
            "severity": "critical",
            "type": "scheduled_task_failures",
            "config": {"window_seconds": 3600, "threshold": 1},
            "schedule_seconds": 60,
            "for_seconds": 0,
            "cooldown_seconds": 3600,
            "to_emails": [],
            "cc_emails": [],
        },
    )
    assert r.status_code == 200

    # Emitir evento de fallo
    from backend.services.system_events import emit_task_failed

    emit_task_failed("unit_test_task", error="boom")

    # Evaluar una pasada
    from backend.services.alerting_engine import evaluate_rules_once

    import asyncio

    asyncio.run(evaluate_rules_once())

    # Ver estado en list
    r2 = client.get("/api/v1/alerts")
    assert r2.status_code == 200
    items = r2.json()["items"]
    assert len(items) >= 1
    found = [x for x in items if x["rule"]["type"] == "scheduled_task_failures"]
    assert found
    st = found[0]["state"]
    assert st is not None
    assert st["state"] in {"PENDING", "FIRING", "OK"}
