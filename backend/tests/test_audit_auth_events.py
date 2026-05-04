from fastapi.testclient import TestClient


def _login(client: TestClient, username: str, password: str) -> int:
    r = client.post(
        "/api/v1/auth/login", json={"username": username, "password": password}
    )
    return r.status_code


def test_audit_records_login_failed_and_success(client: TestClient) -> None:
    """
    Además del audit HTTP genérico, deben existir eventos explícitos de auth.
    """
    # Cliente anidado sin cerrar deja estado (p. ej. SQLite :memory: / pool) que rompe tests posteriores.
    with TestClient(client.app) as c:
        assert _login(c, "root", "wrong") == 401
        assert _login(c, "root", "root") == 200

    # Con sesión admin ya puesta por fixture `client`, podemos listar auditoría
    r = client.get("/api/v1/audit-events?limit=50")
    assert r.status_code == 200
    data = r.json()
    actions = [x["action"] for x in data["items"]]
    assert any(a == "login_failed" for a in actions)
    assert any(a == "login_success" for a in actions)


def test_audit_records_logout(client: TestClient) -> None:
    r = client.post("/api/v1/auth/logout")
    assert r.status_code == 200
    # Tras logout perdemos la cookie de sesión, así que debemos consultar la tabla directamente.
    from backend.core.database import get_session_local
    from backend.models.audit_event import AuditEvent

    db = get_session_local()()
    try:
        actions = [r.action for r in db.query(AuditEvent).all()]
        assert any(a == "logout" for a in actions)
    finally:
        db.close()
