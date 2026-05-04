"""Tests CRUD /api/v1/datasources, probe e import SofIA."""

from __future__ import annotations

from unittest.mock import patch

from fastapi.testclient import TestClient

SQLITE_BODY = {
    "name": "probe-sqlite-mem",
    "type": "sql",
    "config": {
        "database_dialect": "sqlite",
        "database_path": ":memory:",
    },
    "enabled": True,
}

SOFIA_DS_EXPORT = {
    "_metadata": {"version": "2.0", "entity_counts": {"datasources": 2}},
    "datasources": [
        {
            "id": "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa",
            "name": "imported-sqlite",
            "type": "sql",
            "database_dialect": "sqlite",
            "database_path": ":memory:",
        },
        {
            "id": "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb",
            "name": "imported-git",
            "type": "git",
            "repo_url": "example.com/demo.git",
            "user_name": "u",
            "user_pat": "p",
        },
    ],
}


def test_datasource_types_list(client: TestClient) -> None:
    r = client.get("/api/v1/datasources/types")
    assert r.status_code == 200
    types = r.json()
    assert "sql" in types and "git" in types and "s3" in types
    assert "sharepoint-graph" in types


def test_create_list_sqlite_datasource(client: TestClient) -> None:
    r = client.post("/api/v1/datasources", json=SQLITE_BODY)
    assert r.status_code == 201
    data = r.json()
    assert data["name"] == SQLITE_BODY["name"]
    assert data["type"] == "sql"
    assert data["config"]["database_dialect"] == "sqlite"

    lst = client.get("/api/v1/datasources").json()
    assert len(lst) == 1


def test_datasource_duplicate_name_409(client: TestClient) -> None:
    client.post("/api/v1/datasources", json=SQLITE_BODY)
    r2 = client.post("/api/v1/datasources", json=SQLITE_BODY)
    assert r2.status_code == 409


def test_probe_sql_sqlite_ok(client: TestClient) -> None:
    r = client.post(
        "/api/v1/datasources/probe",
        json={
            "type": "sql",
            "config": {"database_dialect": "sqlite", "database_path": ":memory:"},
        },
    )
    assert r.status_code == 200
    body = r.json()
    assert body["ok"] is True
    assert body.get("sample") is not None


@patch("backend.api.datasource_routes.probe_datasource")
def test_probe_git_delegates(mock_probe, client: TestClient) -> None:
    """El endpoint delega en probe_datasource (mock: sin red)."""
    mock_probe.return_value = (True, None, {"reachable": True})
    r = client.post(
        "/api/v1/datasources/probe",
        json={
            "type": "git",
            "config": {"repo_url": "x.git", "user_name": "a", "user_pat": "b"},
        },
    )
    assert r.status_code == 200
    assert r.json()["ok"] is True
    mock_probe.assert_called_once()


def test_import_sofia_datasources(client: TestClient) -> None:
    r = client.post("/api/v1/datasources/import-sofia", json=SOFIA_DS_EXPORT)
    assert r.status_code == 200
    data = r.json()
    assert data["created"] == 2
    assert data["failed"] == []

    rows = {x["name"]: x for x in client.get("/api/v1/datasources").json()}
    assert (
        rows["imported-sqlite"]["sofia_source_id"]
        == "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
    )
    assert rows["imported-git"]["type"] == "git"

    r2 = client.post("/api/v1/datasources/import-sofia", json=SOFIA_DS_EXPORT)
    assert r2.status_code == 200
    d2 = r2.json()
    assert d2["created"] == 0
    assert len(d2["skipped_duplicate_sofia_ids"]) == 2


def test_import_sofia_invalid_body(client: TestClient) -> None:
    r = client.post("/api/v1/datasources/import-sofia", json={"foo": 1})
    assert r.status_code == 400


def test_create_drive_requires_full_service_account_json(client: TestClient) -> None:
    """Paridad SofIA Admin: todos los campos de la cuenta de servicio deben enviarse en service_account_json."""
    r = client.post(
        "/api/v1/datasources",
        json={
            "name": "drive-incomplete-sa",
            "type": "drive",
            "config": {"service_account_json": {"type": "service_account"}},
        },
    )
    assert r.status_code == 422
    assert "service_account_json" in (r.json().get("detail") or "").lower()


def test_delete_datasource(client: TestClient) -> None:
    rid = client.post("/api/v1/datasources", json=SQLITE_BODY).json()["id"]
    assert client.delete(f"/api/v1/datasources/{rid}").status_code == 204
    assert client.get(f"/api/v1/datasources/{rid}").status_code == 404
