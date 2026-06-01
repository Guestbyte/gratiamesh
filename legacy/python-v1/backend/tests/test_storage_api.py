"""Tests API de almacenamiento S3 (fuentes y bindings)."""

from fastapi.testclient import TestClient


def test_list_sources_empty(client: TestClient) -> None:
    r = client.get("/api/v1/storage/sources")
    assert r.status_code == 200
    assert r.json() == []


def test_create_source_metadata_only_snapshot_import(client: TestClient) -> None:
    """Import desde snapshot: el GET no exporta claves; POST debe aceptar solo metadatos."""
    cr = client.post(
        "/api/v1/storage/sources",
        json={
            "name": "minio-meta",
            "endpoint_url": "http://minio:9000",
            "region": "us-east-1",
            "use_ssl": False,
            "addressing_style": "path",
        },
    )
    assert cr.status_code == 201
    assert cr.json()["has_credentials"] is False
    assert cr.json()["name"] == "minio-meta"


def test_create_list_update_delete_source(client: TestClient) -> None:
    payload = {
        "name": "minio-local",
        "endpoint_url": "http://localhost:9000",
        "region": "us-east-1",
        "use_ssl": False,
        "addressing_style": "path",
        "access_key": "minioadmin",
        "secret_key": "minioadmin",
    }
    cr = client.post("/api/v1/storage/sources", json=payload)
    assert cr.status_code == 201
    data = cr.json()
    assert data["name"] == "minio-local"
    assert data["has_credentials"] is True
    sid = data["id"]

    lr = client.get("/api/v1/storage/sources")
    assert lr.status_code == 200
    assert len(lr.json()) == 1

    ur = client.put(
        f"/api/v1/storage/sources/{sid}",
        json={"name": "minio-renamed"},
    )
    assert ur.status_code == 200
    assert ur.json()["name"] == "minio-renamed"

    dr = client.delete(f"/api/v1/storage/sources/{sid}")
    assert dr.status_code == 204


def test_bindings_roundtrip(client: TestClient) -> None:
    r1 = client.post(
        "/api/v1/storage/sources",
        json={
            "name": "s-a",
            "endpoint_url": "http://a:9000",
            "region": "us-east-1",
            "use_ssl": False,
            "addressing_style": "path",
            "access_key": "k",
            "secret_key": "s",
        },
    )
    r2 = client.post(
        "/api/v1/storage/sources",
        json={
            "name": "s-b",
            "endpoint_url": "http://b:9000",
            "region": "us-east-1",
            "use_ssl": False,
            "addressing_style": "path",
            "access_key": "k2",
            "secret_key": "s2",
        },
    )
    id_a = r1.json()["id"]
    id_b = r2.json()["id"]

    br = client.put(
        "/api/v1/storage/bindings",
        json={
            "bindings": [
                {
                    "purpose": "avatars",
                    "storage_source_id": id_a,
                    "bucket_name": "avatars-bucket",
                    "object_prefix": "prefix/a",
                },
                {
                    "purpose": "scripts",
                    "storage_source_id": id_b,
                    "bucket_name": "scripts-bucket",
                    "object_prefix": "",
                },
            ]
        },
    )
    assert br.status_code == 200
    rows = br.json()
    assert len(rows) == 2
    purposes = {x["purpose"] for x in rows}
    assert purposes == {"avatars", "scripts"}

    gr = client.get("/api/v1/storage/bindings")
    assert gr.status_code == 200
    assert len(gr.json()) == 2


def test_bindings_invalid_source(client: TestClient) -> None:
    r = client.put(
        "/api/v1/storage/bindings",
        json={
            "bindings": [
                {
                    "purpose": "knowledge",
                    "storage_source_id": 99999,
                    "bucket_name": "x",
                    "object_prefix": "",
                }
            ]
        },
    )
    assert r.status_code == 400
    assert "not found" in r.json()["detail"].lower()


def test_test_connection_requires_fields(client: TestClient) -> None:
    r = client.post(
        "/api/v1/storage/test-connection",
        json={
            "endpoint_url": "http://localhost:9000",
            "access_key": "x",
            "secret_key": "y",
            "region": "us-east-1",
            "use_ssl": False,
            "addressing_style": "path",
        },
    )
    assert r.status_code == 200
    body = r.json()
    assert "ok" in body
    assert isinstance(body["ok"], bool)
