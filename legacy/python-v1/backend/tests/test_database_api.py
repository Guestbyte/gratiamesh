"""Tests API de catálogo PostgreSQL y topología."""

from fastapi.testclient import TestClient


def test_builtin_catalog_connection_listed_first(client: TestClient) -> None:
    r = client.get("/api/v1/database/connections")
    assert r.status_code == 200
    rows = r.json()
    assert len(rows) >= 1
    assert rows[0]["id"] == 0
    assert rows[0]["is_builtin"] is True
    assert rows[0]["kind"] == "sqlite"


def test_cannot_delete_builtin_connection(client: TestClient) -> None:
    r = client.delete("/api/v1/database/connections/0")
    assert r.status_code == 403


def test_cannot_put_builtin_connection(client: TestClient) -> None:
    r = client.put(
        "/api/v1/database/connections/0",
        json={"name": "x"},
    )
    assert r.status_code == 403


def test_test_connection_builtin_catalog(client: TestClient) -> None:
    r = client.post(
        "/api/v1/database/test-connection",
        json={"connection_id": 0},
    )
    assert r.status_code == 200
    body = r.json()
    assert "ok" in body
    assert "message" in body


def test_get_topology_default(client: TestClient) -> None:
    r = client.get("/api/v1/database/topology")
    assert r.status_code == 200
    d = r.json()
    assert d["primary_kind"] == "sqlite"
    assert d["replication_enabled"] is False


def test_create_connection(client: TestClient) -> None:
    r = client.post(
        "/api/v1/database/connections",
        json={
            "name": "pg-test",
            "host": "localhost",
            "port": 5432,
            "db_user": "u",
            "password": "p",
            "database": "db",
            "sslmode": "disable",
        },
    )
    assert r.status_code == 201
    assert r.json()["name"] == "pg-test"


def test_create_connection_empty_password_allowed_for_import_snapshot(
    client: TestClient,
) -> None:
    r = client.post(
        "/api/v1/database/connections",
        json={
            "name": "pg-empty-pwd",
            "host": "localhost",
            "port": 5432,
            "db_user": "u",
            "password": "",
            "database": "db",
            "sslmode": "disable",
        },
    )
    assert r.status_code == 201
    assert r.json()["name"] == "pg-empty-pwd"


def test_replication_run_returns_message_without_pg(client: TestClient) -> None:
    r = client.post("/api/v1/database/replication/run")
    assert r.status_code == 200
    body = r.json()
    assert body["ok"] is False
    assert "rows_copied" in body
