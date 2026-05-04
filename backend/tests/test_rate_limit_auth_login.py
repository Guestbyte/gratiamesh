from fastapi.testclient import TestClient


def test_auth_login_is_rate_limited() -> None:
    """
    El endpoint de login debe estar rate-limited (SlowAPI) para mitigar brute force.
    """
    from backend.main import app

    c = TestClient(app)
    payload = {"username": "root", "password": "wrong"}
    statuses: list[int] = []
    for _ in range(12):
        r = c.post("/api/v1/auth/login", json=payload)
        statuses.append(r.status_code)

    assert 429 in statuses, f"Expected at least one 429, got {statuses}"

