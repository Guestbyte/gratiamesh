"""Tests CRUD /api/v1/data-retrievers."""

from __future__ import annotations

import pytest
from fastapi.testclient import TestClient


def _make_embed_llm(client: TestClient) -> int:
    r = client.post(
        "/api/v1/llm",
        json={
            "name": "embed-dr-test",
            "provider": "openai",
            "model_name": "text-embedding-3-small",
            "api_key": "sk-test",
            "enabled": True,
        },
    )
    assert r.status_code == 201, r.text
    return r.json()["id"]


@pytest.fixture
def knowledge_id(client: TestClient) -> int:
    llm_id = _make_embed_llm(client)
    r = client.post(
        "/api/v1/knowledge",
        json={
            "name": "test-knowledge-dr",
            "description": "for dr tests",
            "embedding_llm_id": llm_id,
            "vector_backend": "chroma_local",
        },
    )
    assert r.status_code == 201, r.text
    return r.json()["id"]


@pytest.fixture
def datasource_sql_id(client: TestClient) -> int:
    r = client.post(
        "/api/v1/datasources",
        json={
            "name": "test-sql-ds-dr",
            "type": "sql",
            "config": {"database_dialect": "sqlite", "database_path": ":memory:"},
            "enabled": True,
        },
    )
    assert r.status_code == 201, r.text
    return r.json()["id"]


@pytest.fixture
def datasource_git_id(client: TestClient) -> int:
    r = client.post(
        "/api/v1/datasources",
        json={
            "name": "test-git-ds-dr",
            "type": "git",
            "config": {"repo_url": "x.git", "user_name": "a", "user_pat": "b"},
            "enabled": True,
        },
    )
    assert r.status_code == 201, r.text
    return r.json()["id"]


def test_create_data_retriever_sql(client: TestClient, knowledge_id: int, datasource_sql_id: int) -> None:
    r = client.post("/api/v1/data-retrievers", json={
        "name": "test-dr-sql",
        "type": "sql",
        "datasource_id": datasource_sql_id,
        "knowledge_id": knowledge_id,
        "sql_query": "SELECT 1 AS col",
        "incremental": False,
        "enabled": True,
    })
    assert r.status_code == 201
    data = r.json()
    assert data["name"] == "test-dr-sql"
    assert data["type"] == "sql"


def test_list_data_retrievers(client: TestClient, knowledge_id: int, datasource_sql_id: int) -> None:
    client.post("/api/v1/data-retrievers", json={
        "name": "test-dr-sql",
        "type": "sql",
        "datasource_id": datasource_sql_id,
        "knowledge_id": knowledge_id,
        "sql_query": "SELECT 1",
        "enabled": True,
    })
    lst = client.get("/api/v1/data-retrievers").json()
    assert len(lst) == 1
    assert lst[0]["name"] == "test-dr-sql"


def test_list_filter_by_knowledge(client: TestClient, knowledge_id: int, datasource_sql_id: int) -> None:
    client.post("/api/v1/data-retrievers", json={
        "name": "test-dr-sql",
        "type": "sql",
        "datasource_id": datasource_sql_id,
        "knowledge_id": knowledge_id,
        "sql_query": "SELECT 1",
        "enabled": True,
    })
    lst = client.get(f"/api/v1/data-retrievers?knowledge_id={knowledge_id}").json()
    assert len(lst) == 1
    lst2 = client.get("/api/v1/data-retrievers?knowledge_id=99999").json()
    assert len(lst2) == 0


def test_get_data_retriever(client: TestClient, knowledge_id: int, datasource_sql_id: int) -> None:
    created = client.post("/api/v1/data-retrievers", json={
        "name": "test-dr-get",
        "type": "sql",
        "datasource_id": datasource_sql_id,
        "knowledge_id": knowledge_id,
        "sql_query": "SELECT 1",
        "enabled": True,
    }).json()
    rid = created["id"]
    r = client.get(f"/api/v1/data-retrievers/{rid}")
    assert r.status_code == 200
    assert r.json()["id"] == rid


def test_update_data_retriever(client: TestClient, knowledge_id: int, datasource_sql_id: int) -> None:
    created = client.post("/api/v1/data-retrievers", json={
        "name": "test-dr-upd",
        "type": "sql",
        "datasource_id": datasource_sql_id,
        "knowledge_id": knowledge_id,
        "sql_query": "SELECT 1",
        "enabled": True,
    }).json()
    rid = created["id"]
    r = client.put(f"/api/v1/data-retrievers/{rid}", json={"name": "updated", "enabled": False})
    assert r.status_code == 200
    data = r.json()
    assert data["name"] == "updated"
    assert data["enabled"] is False


def test_update_reject_type_change(client: TestClient, knowledge_id: int, datasource_sql_id: int) -> None:
    created = client.post("/api/v1/data-retrievers", json={
        "name": "test-dr-type",
        "type": "sql",
        "datasource_id": datasource_sql_id,
        "knowledge_id": knowledge_id,
        "sql_query": "SELECT 1",
        "enabled": True,
    }).json()
    rid = created["id"]
    # DataRetrieverUpdate schema does not include "type", so FastAPI strips it entirely.
    r = client.put(f"/api/v1/data-retrievers/{rid}", json={"type": "file", "name": "updated-name"})
    assert r.status_code == 200
    data = r.json()
    # type was ignored by schema, name was accepted
    assert data["type"] == "sql"
    assert data["name"] == "updated-name"


def test_delete_data_retriever(client: TestClient, knowledge_id: int, datasource_sql_id: int, datasource_git_id: int) -> None:
    client.post("/api/v1/data-retrievers", json={
        "name": "first",
        "type": "sql",
        "datasource_id": datasource_sql_id,
        "knowledge_id": knowledge_id,
        "sql_query": "SELECT 1",
        "enabled": True,
    })
    created2 = client.post("/api/v1/data-retrievers", json={
        "name": "second",
        "type": "file",
        "datasource_id": datasource_git_id,
        "knowledge_id": knowledge_id,
        "folder_path": "/docs",
        "enabled": True,
    }).json()
    rid = created2["id"]
    r = client.delete(f"/api/v1/data-retrievers/{rid}")
    assert r.status_code == 204
    assert client.get(f"/api/v1/data-retrievers/{rid}").status_code == 404


def test_delete_last_blocked(client: TestClient, knowledge_id: int, datasource_sql_id: int) -> None:
    created = client.post("/api/v1/data-retrievers", json={
        "name": "only-one",
        "type": "sql",
        "datasource_id": datasource_sql_id,
        "knowledge_id": knowledge_id,
        "sql_query": "SELECT 1",
        "enabled": True,
    }).json()
    rid = created["id"]
    r = client.delete(f"/api/v1/data-retrievers/{rid}")
    assert r.status_code == 409


def test_sync_data_retriever_manual(client: TestClient, knowledge_id: int, datasource_sql_id: int) -> None:
    created = client.post("/api/v1/data-retrievers", json={
        "name": "test-dr-sync",
        "type": "sql",
        "datasource_id": datasource_sql_id,
        "knowledge_id": knowledge_id,
        "sql_query": "SELECT 1 AS col",
        "enabled": True,
    }).json()
    rid = created["id"]
    r = client.post(f"/api/v1/data-retrievers/{rid}/sync")
    # Sync may succeed or return error depending on ingest availability
    assert r.status_code == 200
    data = r.json()
    assert "ok" in data
    assert "documents_created" in data
