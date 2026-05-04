"""Tests GET/PATCH /api/v1/scheduled-tasks (tareas internas, no subscriptions)."""

from fastapi.testclient import TestClient


def test_scheduled_tasks_lists_core_tasks(client: TestClient) -> None:
    """Devuelve las tareas internas conocidas (purga, réplica, LiteLLM sync)."""
    r = client.get("/api/v1/scheduled-tasks")
    assert r.status_code == 200
    data = r.json()
    assert isinstance(data, list) and len(data) >= 3
    ids = {x["id"] for x in data}
    assert "audit_log_retention_prune" in ids
    assert "db_sqlite_postgres_replication" in ids
    assert "litellm_model_sync" in ids
    t = next(x for x in data if x["id"] == "audit_log_retention_prune")
    assert t["name"]
    assert t["schedule_kind"] == "interval"
    assert isinstance(t["interval_seconds"], int) and t["interval_seconds"] >= 60
    assert "interval_label" in t
    assert "enabled" in t
    assert "paused" in t
    assert "last_run_ok" in t
    assert "last_error" in t
    # Prune loop enabled by default from audit_settings
    assert t["enabled"] is True
    assert t["paused"] is False


def test_scheduled_tasks_pause_and_resume(client: TestClient) -> None:
    """PATCH pausa y reanuda una tarea."""
    tid = "audit_log_retention_prune"
    r = client.patch(f"/api/v1/scheduled-tasks/{tid}", json={"paused": True})
    assert r.status_code == 200
    body = r.json()
    assert body["id"] == tid
    assert body["paused"] is True

    r2 = client.get("/api/v1/scheduled-tasks")
    assert r2.status_code == 200
    t = next(x for x in r2.json() if x["id"] == tid)
    assert t["paused"] is True

    r3 = client.patch(f"/api/v1/scheduled-tasks/{tid}", json={"paused": False})
    assert r3.status_code == 200
    assert r3.json()["paused"] is False


def test_scheduled_tasks_patch_unknown_id(client: TestClient) -> None:
    r = client.patch("/api/v1/scheduled-tasks/not-a-real-task", json={"paused": True})
    assert r.status_code == 404


def test_scheduled_tasks_run_now_audit(client: TestClient) -> None:
    """POST /run ejecuta la purga de auditoría y devuelve el estado actualizado."""
    tid = "audit_log_retention_prune"
    r = client.post(f"/api/v1/scheduled-tasks/{tid}/run")
    assert r.status_code == 200
    body = r.json()
    assert body["id"] == tid


def test_scheduled_tasks_run_now_unknown(client: TestClient) -> None:
    r = client.post("/api/v1/scheduled-tasks/unknown-task/run")
    assert r.status_code == 404


def test_scheduled_tasks_requires_auth() -> None:
    """Sin cookie de sesión devuelve 401."""
    from backend.main import app
    from fastapi.testclient import TestClient

    with TestClient(app) as c:
        r = c.get("/api/v1/scheduled-tasks")
        assert r.status_code == 401
