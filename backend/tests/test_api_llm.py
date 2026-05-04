"""Tests CRUD de llm (SQLite)."""

from fastapi.testclient import TestClient


PAYLOAD = {
    "name": "llm-gpt",
    "provider": "openai",
    "model_name": "gpt-4o",
    "base_url": None,
    "api_key": "sk-test",
    "enabled": True,
    "max_input_tokens": None,
    "max_output_tokens": None,
    "temperature": None,
    "extra": {},
}


def test_list_llm_for_embeddings_filters(client: TestClient) -> None:
    """GET /llm?for_embeddings=true solo incluye modelos de embeddings."""
    client.post(
        "/api/v1/llm",
        json={
            "name": "llm-chat-filter",
            "provider": "openai",
            "model_name": "gpt-4o-mini",
            "api_key": "sk-test",
            "enabled": True,
            "extra": {"sofia": {"type": "llm"}},
        },
    )
    client.post(
        "/api/v1/llm",
        json={
            "name": "llm-embed-filter",
            "provider": "openai",
            "model_name": "text-embedding-3-small",
            "api_key": "sk-test",
            "enabled": True,
            "extra": {"sofia": {"type": "embeddings"}},
        },
    )
    r = client.get("/api/v1/llm?for_embeddings=true&limit=200")
    assert r.status_code == 200
    names = {x["name"] for x in r.json()}
    assert "llm-embed-filter" in names
    assert "llm-chat-filter" not in names


def test_create_llm(client: TestClient) -> None:
    """POST /api/v1/llm crea un LLM."""
    r = client.post("/api/v1/llm", json=PAYLOAD)
    assert r.status_code == 201
    data = r.json()
    assert data["name"] == PAYLOAD["name"]
    assert data["provider"] == PAYLOAD["provider"]
    assert data["model_name"] == PAYLOAD["model_name"]
    assert data["enabled"] is True
    assert "created_at" in data
    assert "updated_at" in data


def test_llm_name_unique_conflict(client: TestClient) -> None:
    """Nombre de llm debe ser único → 409 Conflict."""
    client.post("/api/v1/llm", json=PAYLOAD)
    r = client.post("/api/v1/llm", json=PAYLOAD)
    assert r.status_code == 409
    assert "already exists" in r.json()["detail"].lower()


SOFIA_EXPORT = {
    "_metadata": {"version": "2.0", "entity_counts": {"models": 2}},
    "models": [
        {
            "type": "llm",
            "name": "sofia-import-a",
            "provider": "openai",
            "model": "gpt-4o-mini",
            "api_key": "sk-test-import",
            "base_url": None,
            "extra_config": {},
            "roles": ["technology"],
            "enabled": True,
            "default_temperature": 0.7,
            "id": "00000000-0000-0000-0000-000000000001",
        },
        {
            "type": "stt",
            "name": "sofia-stt-skip",
            "provider": "openai",
            "model": "whisper-1",
            "api_key": "k",
            "base_url": None,
            "extra_config": {},
            "enabled": True,
            "id": "00000000-0000-0000-0000-000000000002",
        },
    ],
}


def test_llm_import_sofia_json(client: TestClient) -> None:
    """POST /api/v1/llm/import-sofia importa llm y omite stt."""
    r = client.post("/api/v1/llm/import-sofia", json=SOFIA_EXPORT)
    assert r.status_code == 200
    data = r.json()
    assert data["created"] == 1
    assert "sofia-import-a" in [x["name"] for x in client.get("/api/v1/llm").json()]
    assert len(data["skipped_unsupported"]) == 1
    assert "stt" in data["skipped_unsupported"][0].lower()

    r2 = client.post("/api/v1/llm/import-sofia", json=SOFIA_EXPORT)
    assert r2.status_code == 200
    data2 = r2.json()
    assert data2["created"] == 0
    assert "sofia-import-a" in data2["skipped_duplicate_names"]


def test_llm_import_sofia_invalid_body(client: TestClient) -> None:
    r = client.post("/api/v1/llm/import-sofia", json={"foo": 1})
    assert r.status_code == 400


def test_create_llm_rejects_unknown_provider(client: TestClient) -> None:
    bad = {**PAYLOAD, "provider": "vertex"}
    r = client.post("/api/v1/llm", json=bad)
    assert r.status_code == 422


def test_create_llm_azure_requires_api_version_in_extra(client: TestClient) -> None:
    r = client.post(
        "/api/v1/llm",
        json={
            **PAYLOAD,
            "name": "az-1",
            "provider": "azure",
            "base_url": "https://x.openai.azure.com/",
            "extra": {},
        },
    )
    assert r.status_code == 422


def test_llm_topology_lists_linked_agents(client: TestClient) -> None:
    """GET /api/v1/llm/{id}/topology devuelve agentes con ese llm_id."""
    r = client.post("/api/v1/llm", json=PAYLOAD)
    assert r.status_code == 201
    llm_id = r.json()["id"]
    assert client.get(f"/api/v1/llm/{llm_id}/topology").json() == {
        "llm_id": llm_id,
        "llm_name": PAYLOAD["name"],
        "agents": [],
    }
    client.post(
        "/api/v1/agents",
        json={
            "indicator": "topo-a",
            "description": "",
            "agent_type": "agent",
            "llm_id": llm_id,
            "enabled": True,
        },
    )
    topo = client.get(f"/api/v1/llm/{llm_id}/topology").json()
    assert topo["llm_id"] == llm_id
    assert len(topo["agents"]) == 1
    assert topo["agents"][0]["indicator"] == "topo-a"
    assert topo["agents"][0]["enabled"] is True


def test_llm_topology_404_unknown_id(client: TestClient) -> None:
    r = client.get("/api/v1/llm/99999/topology")
    assert r.status_code == 404


def test_create_llm_normalizes_litellm_alias(client: TestClient) -> None:
    r = client.post(
        "/api/v1/llm",
        json={
            **PAYLOAD,
            "name": "lt-alias",
            "provider": "litellm",
            "base_url": "http://localhost:4000/v1",
            "extra": {"real_provider": "openai"},
        },
    )
    assert r.status_code == 201
    assert r.json()["provider"] == "litellm_proxy"

