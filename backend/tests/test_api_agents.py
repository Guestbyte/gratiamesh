"""Tests CRUD /api/v1/agents y avatar."""

from __future__ import annotations

import tempfile

from fastapi.testclient import TestClient

from backend.tests.test_api_knowledge import _make_embed_llm
from backend.tests.test_api_llm import SOFIA_EXPORT

LLM_PAYLOAD = {
    "name": "agent-test-llm",
    "provider": "openai",
    "model_name": "gpt-4o-mini",
    "base_url": None,
    "api_key": "sk-test",
    "enabled": True,
    "max_input_tokens": None,
    "max_output_tokens": None,
    "temperature": None,
    "extra": {},
}

MINI_PNG = (
    b"\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x02\x00\x00\x00\x90wS\xde"
    b"\x00\x00\x00\x0cIDATx\x9cc\xfa\xcf\x00\x00\x02\x07\x01\x02\x9a'\xdb_\x00\x00\x00\x00IEND\xaeB`\x82"
)


def _create_llm(client: TestClient) -> int:
    r = client.post("/api/v1/llm", json=LLM_PAYLOAD)
    assert r.status_code == 201
    return r.json()["id"]


def test_create_list_agent(client: TestClient) -> None:
    llm_id = _create_llm(client)
    body = {
        "indicator": "e2e-agent-1",
        "description": "d1",
        "agent_type": "agent",
        "llm_id": llm_id,
        "agent_prompt": "Be concise.",
        "tool_ids": [],
        "roles": ["admin"],
        "temperature": 0.2,
        "enabled": True,
        "extra": None,
    }
    r = client.post("/api/v1/agents", json=body)
    assert r.status_code == 201
    data = r.json()
    assert data["indicator"] == "e2e-agent-1"
    assert data["llm_id"] == llm_id
    assert data["llm_name"] == "agent-test-llm"
    assert data["agent_prompt"] == "Be concise."
    assert data["avatar_url"] is None

    lst = client.get("/api/v1/agents")
    assert lst.status_code == 200
    assert len(lst.json()) == 1


def test_agent_indicator_unique(client: TestClient) -> None:
    llm_id = _create_llm(client)
    body = {
        "indicator": "dup",
        "description": "",
        "agent_type": "agent",
        "llm_id": llm_id,
        "enabled": True,
    }
    assert client.post("/api/v1/agents", json=body).status_code == 201
    r2 = client.post("/api/v1/agents", json=body)
    assert r2.status_code == 409


def test_external_agent_requires_api_config(client: TestClient) -> None:
    r = client.post(
        "/api/v1/agents",
        json={
            "indicator": "ext1",
            "agent_type": "external_agent",
            "enabled": True,
            "extra": {},
        },
    )
    assert r.status_code == 422


def test_agent_topology_linked_llm(client: TestClient) -> None:
    """GET /api/v1/agents/{id}/topology incluye LLM vinculado."""
    llm_id = _create_llm(client)
    cr = client.post(
        "/api/v1/agents",
        json={
            "indicator": "topo-agent",
            "agent_type": "agent",
            "llm_id": llm_id,
            "enabled": True,
        },
    )
    assert cr.status_code == 201
    aid = cr.json()["id"]
    r = client.get(f"/api/v1/agents/{aid}/topology")
    assert r.status_code == 200
    d = r.json()
    assert d["agent_id"] == aid
    assert d["llm_id"] == llm_id
    assert d["llm_name"] == LLM_PAYLOAD["name"]
    assert d["indicator"] == "topo-agent"


def test_agent_topology_no_llm(client: TestClient) -> None:
    cr = client.post(
        "/api/v1/agents",
        json={
            "indicator": "no-llm-topo",
            "agent_type": "agent",
            "enabled": True,
        },
    )
    assert cr.status_code == 201
    aid = cr.json()["id"]
    d = client.get(f"/api/v1/agents/{aid}/topology").json()
    assert d["llm_id"] is None
    assert d["llm_name"] is None


def test_agent_topology_404(client: TestClient) -> None:
    assert client.get("/api/v1/agents/99999/topology").status_code == 404


def test_delete_llm_blocked_when_agent_refs(client: TestClient) -> None:
    llm_id = _create_llm(client)
    client.post(
        "/api/v1/agents",
        json={
            "indicator": "guard",
            "agent_type": "agent",
            "llm_id": llm_id,
            "enabled": True,
        },
    )
    r = client.delete(f"/api/v1/llm/{llm_id}")
    assert r.status_code == 409
    assert "agent" in r.json()["detail"].lower()


def test_agent_avatar_public_get(client: TestClient) -> None:
    llm_id = _create_llm(client)
    cr = client.post(
        "/api/v1/agents",
        json={
            "indicator": "av1",
            "agent_type": "agent",
            "llm_id": llm_id,
            "enabled": True,
        },
    )
    aid = cr.json()["id"]
    up = client.post(
        f"/api/v1/agents/{aid}/avatar",
        files={"file": ("a.png", MINI_PNG, "image/png")},
    )
    assert up.status_code == 200
    assert "/avatar" in (up.json().get("avatar_url") or "")

    client.cookies.clear()
    g = client.get(f"/api/v1/agents/{aid}/avatar")
    assert g.status_code == 200
    assert g.headers.get("content-type", "").startswith("image/")


def test_patch_agent_enabled(client: TestClient) -> None:
    llm_id = _create_llm(client)
    cr = client.post(
        "/api/v1/agents",
        json={
            "indicator": "tog",
            "agent_type": "agent",
            "llm_id": llm_id,
            "enabled": True,
        },
    )
    aid = cr.json()["id"]
    r = client.patch(f"/api/v1/agents/{aid}/enabled", json={"enabled": False})
    assert r.status_code == 200
    assert r.json()["enabled"] is False


def test_agent_import_sofia_invalid_body(client: TestClient) -> None:
    r = client.post("/api/v1/agents/import-sofia", json={"foo": 1})
    assert r.status_code == 400


def test_agent_import_sofia_resolves_llm_and_skips_duplicate(
    client: TestClient,
) -> None:
    ir = client.post("/api/v1/llm/import-sofia", json=SOFIA_EXPORT)
    assert ir.status_code == 200
    assert ir.json()["created"] == 1

    llm_uuid = "00000000-0000-0000-0000-000000000001"
    body = {
        "copilots": [
            {
                "name": "sofia-cp-imported",
                "type": "agent",
                "description": "from export",
                "llm_id": llm_uuid,
                "tool_ids": [],
                "roles": ["admin"],
                "enabled": True,
            }
        ],
        "models": SOFIA_EXPORT["models"],
    }
    r = client.post("/api/v1/agents/import-sofia", json=body)
    assert r.status_code == 200
    data = r.json()
    assert data["created"] == 1
    assert data["skipped_duplicate_indicators"] == []
    assert data["failed"] == []

    lst = client.get("/api/v1/agents").json()
    assert any(a["indicator"] == "sofia-cp-imported" for a in lst)
    imported = next(a for a in lst if a["indicator"] == "sofia-cp-imported")
    assert imported["llm_name"] == "sofia-import-a"

    r2 = client.post("/api/v1/agents/import-sofia", json=body)
    assert r2.status_code == 200
    assert r2.json()["created"] == 0
    assert "sofia-cp-imported" in r2.json()["skipped_duplicate_indicators"]


def test_agent_import_sofia_fails_when_llm_unknown(client: TestClient) -> None:
    body = {
        "copilots": [
            {
                "name": "orphan-cp",
                "type": "agent",
                "llm_id": "99999999-9999-9999-9999-999999999999",
                "tool_ids": [],
                "roles": ["admin"],
            }
        ],
        "models": [],
    }
    r = client.post("/api/v1/agents/import-sofia", json=body)
    assert r.status_code == 200
    data = r.json()
    assert data["created"] == 0
    assert len(data["failed"]) == 1
    assert "orphan-cp" in data["failed"][0]


def test_agent_import_sofia_rejects_bad_type(client: TestClient) -> None:
    r = client.post(
        "/api/v1/agents/import-sofia",
        json={
            "copilots": [
                {
                    "name": "bad-type",
                    "type": "wizard",
                    "llm_id": None,
                    "tool_ids": [],
                    "roles": ["admin"],
                }
            ]
        },
    )
    assert r.status_code == 200
    assert r.json()["created"] == 0
    assert any("unsupported type" in x for x in r.json()["failed"])


def test_agent_import_sofia_resolves_llm_by_sofia_source_id(client: TestClient) -> None:
    """Si los LLMs se importaron antes, se puede resolver llm_id sin repetir `models` en el JSON."""
    ir = client.post("/api/v1/llm/import-sofia", json=SOFIA_EXPORT)
    assert ir.status_code == 200
    llm_uuid = "00000000-0000-0000-0000-000000000001"
    r = client.post(
        "/api/v1/agents/import-sofia",
        json={
            "copilots": [
                {
                    "name": "cp-by-source-id",
                    "type": "agent",
                    "llm_id": llm_uuid,
                    "tool_ids": [],
                    "roles": ["admin"],
                }
            ]
        },
    )
    assert r.status_code == 200
    assert r.json()["created"] == 1
    assert r.json()["failed"] == []


def test_agent_import_sofia_external_agent(client: TestClient) -> None:
    r = client.post(
        "/api/v1/agents/import-sofia",
        json={
            "copilots": [
                {
                    "name": "ext-imported",
                    "type": "external_agent",
                    "description": "x",
                    "api_config": {"base_url": "http://example.invalid"},
                    "roles": ["admin"],
                    "enabled": True,
                }
            ]
        },
    )
    assert r.status_code == 200
    assert r.json()["created"] == 1
    row = client.get("/api/v1/agents").json()
    ext = next(x for x in row if x["indicator"] == "ext-imported")
    assert ext["agent_type"] == "external_agent"
    assert ext["llm_id"] is None
    assert ext["extra"] and "api_config" in ext["extra"]


def test_agent_knowledge_ids_roundtrip(client: TestClient) -> None:
    chroma_tmp = tempfile.mkdtemp(prefix="sofia-agent-kid-")
    embed_id = _make_embed_llm(client)
    kr = client.post(
        "/api/v1/knowledge",
        json={
            "name": "kb-for-agent-binding",
            "embedding_llm_id": embed_id,
            "vector_backend": "chroma_local",
            "connection": {"persist_path": chroma_tmp},
        },
    )
    assert kr.status_code == 201
    kid = kr.json()["id"]
    llm_id = _create_llm(client)
    ar = client.post(
        "/api/v1/agents",
        json={
            "indicator": "agent-with-kb",
            "agent_type": "agent",
            "llm_id": llm_id,
            "enabled": True,
            "knowledge_ids": [kid],
        },
    )
    assert ar.status_code == 201, ar.text
    data = ar.json()
    assert data["knowledge_ids"] == [kid]
    g = client.get(f"/api/v1/agents/{data['id']}").json()
    assert g["knowledge_ids"] == [kid]
