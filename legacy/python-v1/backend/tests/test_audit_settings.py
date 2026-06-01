"""Tests de retención y purga de auditoría."""

from datetime import timedelta

from fastapi.testclient import TestClient

from backend.core.utc_now import utc_now_naive
from backend.models.audit_event import AuditEvent


def test_get_audit_settings_default(client: TestClient) -> None:
    r = client.get("/api/v1/audit-settings")
    assert r.status_code == 200
    data = r.json()
    assert data["retention_days"] == 7


def test_patch_retention(client: TestClient) -> None:
    pr = client.patch("/api/v1/audit-settings", json={"retention_days": 30})
    assert pr.status_code == 200
    assert pr.json()["retention_days"] == 30


def test_post_purge_removes_stale_event(client: TestClient) -> None:
    from backend.core.database import get_session_local

    SessionLocal = get_session_local()
    db = SessionLocal()
    try:
        old = utc_now_naive() - timedelta(days=100)
        e = AuditEvent(
            event_kind="http",
            action="POST /x",
            created_at=old,
        )
        db.add(e)
        db.commit()
    finally:
        db.close()

    pur = client.post("/api/v1/audit-settings/purge")
    assert pur.status_code == 200
    assert pur.json()["deleted_count"] >= 1

    lr = client.get("/api/v1/audit-events?limit=100")
    assert lr.status_code == 200
    assert lr.json()["total"] == 0


def test_audit_settings_requires_auth() -> None:
    from backend.main import app
    from fastapi.testclient import TestClient

    with TestClient(app) as c:
        assert c.get("/api/v1/audit-settings").status_code == 401
