"""Tests API catálogo de conexiones vectoriales."""

from __future__ import annotations

from fastapi.testclient import TestClient


def test_vector_endpoints_crud(client: TestClient) -> None:
    r = client.get("/api/v1/vector-endpoints")
    assert r.status_code == 200
    assert r.json() == []

    cr = client.post(
        "/api/v1/vector-endpoints",
        json={
            "name": "qd-eu",
            "kind": "qdrant",
            "connection": {"url": "http://127.0.0.1:6333"},
        },
    )
    assert cr.status_code == 201
    assert cr.json()["name"] == "qd-eu"
    assert cr.json()["vector_backend"] == "qdrant_external"
    eid = cr.json()["id"]

    lr = client.get("/api/v1/vector-endpoints")
    assert lr.status_code == 200
    assert len(lr.json()) == 1

    dr = client.delete(f"/api/v1/vector-endpoints/{eid}")
    assert dr.status_code == 204


def test_vector_endpoint_delete_blocked_when_used_by_knowledge(
    client: TestClient,
) -> None:
    cr = client.post(
        "/api/v1/vector-endpoints",
        json={
            "name": "qd-prod",
            "kind": "qdrant",
            "connection": {"url": "http://127.0.0.1:6333"},
        },
    )
    assert cr.status_code == 201
    eid = cr.json()["id"]

    lr = client.post(
        "/api/v1/llm",
        json={
            "name": "embed-ve",
            "provider": "openai",
            "model_name": "text-embedding-3-small",
            "api_key": "sk-test",
            "enabled": True,
        },
    )
    assert lr.status_code == 201
    e_llm = lr.json()["id"]

    kb = client.post(
        "/api/v1/knowledge",
        json={
            "name": "kb-catalog",
            "embedding_llm_id": e_llm,
            "vector_endpoint_id": eid,
        },
    )
    assert kb.status_code == 201
    assert kb.json().get("vector_endpoint_id") == eid

    xf = client.delete(f"/api/v1/vector-endpoints/{eid}")
    assert xf.status_code == 409
