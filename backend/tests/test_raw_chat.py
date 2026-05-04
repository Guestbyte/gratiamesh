"""Tests POST /raw/v1/chat/completions (mock OpenAI + LangGraph)."""

from __future__ import annotations

from types import SimpleNamespace
from unittest.mock import AsyncMock, patch

from fastapi.testclient import TestClient

LLM_PAYLOAD = {
    "name": "my-openai",
    "provider": "openai",
    "model_name": "gpt-4o-mini",
    "base_url": None,
    "api_key": "sk-test",
    "enabled": True,
    "max_input_tokens": None,
    "max_output_tokens": 100,
    "temperature": None,
    "extra": {},
}

CHAT_BODY = {
    "model": "my-openai",
    "messages": [{"role": "user", "content": "Hola"}],
    "stream": False,
}


def test_raw_health_public(client: TestClient) -> None:
    r = client.get("/raw/health")
    assert r.status_code == 200
    assert r.json()["status"] == "ok"


def test_raw_root_public(client: TestClient) -> None:
    r = client.get("/raw")
    assert r.status_code == 200
    data = r.json()
    assert data.get("raw") is True
    assert "chat_completions" in data
    assert data.get("models") == "/raw/v1/models"
    assert data.get("endpoints", {}).get("models") == "/raw/v1/models"


def test_raw_models_empty(client: TestClient) -> None:
    r = client.get("/raw/v1/models")
    assert r.status_code == 200
    assert r.json() == {"data": []}
    r2 = client.get("/raw/models")
    assert r2.status_code == 200
    assert r2.json() == {"data": []}
    r3 = client.get("/api/v1/models")
    assert r3.status_code == 200
    assert r3.json() == {"data": []}


def test_raw_models_lists_enabled_llm(client: TestClient) -> None:
    client.post("/api/v1/llm", json=LLM_PAYLOAD)
    for path in ("/raw/v1/models", "/raw/models", "/api/v1/models"):
        r = client.get(path)
        assert r.status_code == 200
        data = r.json()["data"]
        assert len(data) == 1
        assert data[0]["id"] == "my-openai"
        assert data[0]["object"] == "model"
        assert data[0]["created"] is None
        assert data[0]["owned_by"] == "sofia"
        assert data[0]["provider"] == "sofia-raw"


def test_api_v1_models_matches_raw_v1_models(client: TestClient) -> None:
    """GET /api/v1/models debe coincidir con GET /raw/v1/models (mismo JSON)."""
    client.post("/api/v1/llm", json=LLM_PAYLOAD)
    r_raw = client.get("/raw/v1/models")
    r_api = client.get("/api/v1/models")
    assert r_raw.status_code == 200
    assert r_api.status_code == 200
    assert r_raw.json() == r_api.json()


def test_raw_models_excludes_disabled(client: TestClient) -> None:
    client.post(
        "/api/v1/llm",
        json={**LLM_PAYLOAD, "name": "off", "enabled": False},
    )
    r = client.get("/raw/v1/models")
    assert r.status_code == 200
    assert r.json()["data"] == []


def test_raw_models_requires_auth(client: TestClient) -> None:
    client.cookies.clear()
    r = client.get("/raw/v1/models")
    assert r.status_code == 401


def test_raw_chat_model_not_found(client: TestClient) -> None:
    r = client.post(
        "/raw/v1/chat/completions",
        json=CHAT_BODY,
    )
    assert r.status_code == 404
    assert "not found" in r.json()["detail"].lower()


def test_raw_chat_stream_supported(client: TestClient) -> None:
    """stream=true devuelve SSE 200."""
    client.post("/api/v1/llm", json=LLM_PAYLOAD)

    async def fake_stream():
        yield b"data: {\"id\":\"x\",\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\n"
        yield b"data: [DONE]\n\n"

    with patch("backend.api.raw_chat.stream_chat_completion") as mock_stream:
        mock_stream.return_value = fake_stream()
        r = client.post(
            "/raw/v1/chat/completions",
            json={**CHAT_BODY, "stream": True},
        )
    assert r.status_code == 200
    assert "text/event-stream" in r.headers.get("content-type", "")


def test_raw_chat_stream_openai_root_base_url_gets_v1_suffix(client: TestClient) -> None:
    """Compat: backends OpenAI-like en raíz (p. ej. Chat4All) requieren /v1 (cualquier proveedor)."""
    client.post(
        "/api/v1/llm",
        json={**LLM_PAYLOAD, "name": "chat4all", "base_url": "http://127.0.0.1:4891"},
    )

    async def fake_stream():
        yield b"data: [DONE]\n\n"

    with patch("backend.api.raw_chat.stream_chat_completion") as mock_stream:
        mock_stream.return_value = fake_stream()
        r = client.post(
            "/raw/v1/chat/completions",
            json={**CHAT_BODY, "model": "chat4all", "stream": True},
        )
    assert r.status_code == 200
    kwargs = mock_stream.call_args.kwargs
    assert kwargs["base_url"] == "http://127.0.0.1:4891/v1"


def test_raw_chat_stream_groq_root_base_url_gets_v1_suffix(client: TestClient) -> None:
    """Mismo ajuste /v1 si el LLM usa otro proveedor del catálogo pero apunta a un proxy local."""
    client.post(
        "/api/v1/llm",
        json={
            **LLM_PAYLOAD,
            "name": "local-groq-label",
            "provider": "groq",
            "base_url": "http://127.0.0.1:4891",
        },
    )

    async def fake_stream():
        yield b"data: [DONE]\n\n"

    with patch("backend.api.raw_chat.stream_chat_completion") as mock_stream:
        mock_stream.return_value = fake_stream()
        r = client.post(
            "/raw/v1/chat/completions",
            json={**CHAT_BODY, "model": "local-groq-label", "stream": True},
        )
    assert r.status_code == 200
    assert mock_stream.call_args.kwargs["base_url"] == "http://127.0.0.1:4891/v1"


def test_raw_chat_unknown_provider_not_storable(client: TestClient) -> None:
    p = {**LLM_PAYLOAD, "name": "bad", "provider": "vertex"}
    r = client.post("/api/v1/llm", json=p)
    assert r.status_code == 422


def test_raw_chat_azure_with_policy_fields(client: TestClient) -> None:
    p = {
        **LLM_PAYLOAD,
        "name": "az-chat",
        "provider": "azure",
        "base_url": "https://example.openai.azure.com/openai/deployments/d1",
        "api_key": "sk-test",
        "extra": {"api_version": "2024-02-15-preview"},
    }
    client.post("/api/v1/llm", json=p)
    fake = _fake_openai_response()
    mock_create = AsyncMock(return_value=fake)
    with patch("openai.AsyncOpenAI") as mock_cls:
        mock_inst = mock_cls.return_value
        mock_inst.chat.completions.create = mock_create
        r = client.post(
            "/raw/v1/chat/completions",
            json={**CHAT_BODY, "model": "az-chat"},
        )
    assert r.status_code == 200
    assert r.json()["choices"][0]["message"]["content"] == "ok"


def test_raw_chat_disabled_llm(client: TestClient) -> None:
    client.post(
        "/api/v1/llm",
        json={**LLM_PAYLOAD, "name": "off", "enabled": False},
    )
    r = client.post(
        "/raw/v1/chat/completions",
        json={**CHAT_BODY, "model": "off"},
    )
    assert r.status_code == 403


def test_raw_chat_disabled_agent_403_and_metrics(client: TestClient) -> None:
    """Kill-switch ARS test 21: enabled=false ⇒ 403 y métrica Prometheus."""
    secret = "test-ks-metrics"
    client.patch("/api/v1/app-settings", json={"metrics_token": secret})
    lr = client.post("/api/v1/llm", json=LLM_PAYLOAD)
    assert lr.status_code == 201
    llm_id = lr.json()["id"]
    cr = client.post(
        "/api/v1/agents",
        json={
            "indicator": "ks-switch-off",
            "agent_type": "agent",
            "llm_id": llm_id,
            "enabled": True,
        },
    )
    assert cr.status_code == 201
    aid = cr.json()["id"]
    pr = client.patch(f"/api/v1/agents/{aid}/enabled", json={"enabled": False})
    assert pr.status_code == 200

    r = client.post(
        "/raw/v1/chat/completions",
        json={
            "model": "agent:ks-switch-off",
            "messages": [{"role": "user", "content": "hi"}],
            "stream": False,
        },
    )
    assert r.status_code == 403
    assert "disabled" in (r.json().get("detail") or "").lower()

    mr = client.get("/metrics", headers={"X-Sofia-Metrics-Token": secret})
    assert mr.status_code == 200
    assert "gratiamesh_agent_kill_switch_blocks_total" in mr.text
    assert '{route="raw_chat"}' in mr.text


def _fake_openai_response() -> SimpleNamespace:
    data = {
        "id": "chatcmpl-test",
        "object": "chat.completion",
        "created": 1,
        "model": "gpt-4o-mini",
        "choices": [
            {
                "index": 0,
                "message": {"role": "assistant", "content": "ok"},
                "finish_reason": "stop",
            }
        ],
        "usage": {
            "prompt_tokens": 1,
            "completion_tokens": 1,
            "total_tokens": 2,
        },
    }

    def dump(mode: str = "json"):
        return data

    return SimpleNamespace(model_dump=dump)


def test_raw_chat_success_mock_openai(client: TestClient) -> None:
    client.post("/api/v1/llm", json=LLM_PAYLOAD)
    fake = _fake_openai_response()
    mock_create = AsyncMock(return_value=fake)
    with patch("openai.AsyncOpenAI") as mock_cls:
        mock_inst = mock_cls.return_value
        mock_inst.chat.completions.create = mock_create
        r = client.post("/raw/v1/chat/completions", json=CHAT_BODY)
    assert r.status_code == 200
    body = r.json()
    assert body["object"] == "chat.completion"
    assert body["choices"][0]["message"]["content"] == "ok"
    mock_create.assert_awaited_once()


def test_raw_chat_resolves_model_by_provider_model_name(client: TestClient) -> None:
    """`model` puede ser llms.model_name (p. ej. gpt-4o-mini), no solo llms.name."""
    client.post("/api/v1/llm", json=LLM_PAYLOAD)
    fake = _fake_openai_response()
    mock_create = AsyncMock(return_value=fake)
    with patch("openai.AsyncOpenAI") as mock_cls:
        mock_inst = mock_cls.return_value
        mock_inst.chat.completions.create = mock_create
        r = client.post(
            "/raw/v1/chat/completions",
            json={
                "model": "gpt-4o-mini",
                "messages": [{"role": "user", "content": "Hola"}],
                "stream": False,
            },
        )
    assert r.status_code == 200
    assert r.json()["choices"][0]["message"]["content"] == "ok"
    mock_create.assert_awaited_once()


def test_raw_chat_bearer_with_user_api_key(client: TestClient) -> None:
    """Bearer con api_key del usuario (creado vía API) permite acceso a /raw sin cookie."""
    # Crear usuario y obtener su api_key
    create_resp = client.post(
        "/api/v1/users",
        json={
            "username": "rawuser",
            "full_name": "Raw User",
            "password": "pass123",
            "isAdmin": False,
            "enabled": True,
        },
    )
    assert create_resp.status_code == 201
    api_key = create_resp.json().get("api_key")
    assert api_key, "Create user response must include api_key"

    client.post("/api/v1/llm", json=LLM_PAYLOAD)
    fake = _fake_openai_response()
    mock_create = AsyncMock(return_value=fake)

    # Sin cookie ni Bearer -> 401
    client.cookies.clear()
    r_fail = client.post("/raw/v1/chat/completions", json=CHAT_BODY)
    assert r_fail.status_code == 401

    # Con Bearer api_key del usuario -> 200
    with patch("openai.AsyncOpenAI") as mock_cls:
        mock_cls.return_value.chat.completions.create = mock_create
        r = client.post(
            "/raw/v1/chat/completions",
            json=CHAT_BODY,
            headers={"Authorization": "Bearer " + api_key},
        )
    assert r.status_code == 200
    assert r.json()["id"] == "chatcmpl-test"


def test_raw_chat_bearer_disabled_user_403(client: TestClient) -> None:
    """Usuario deshabilitado con api_key válida recibe 403."""
    create_resp = client.post(
        "/api/v1/users",
        json={
            "username": "disabledraw",
            "full_name": "Disabled",
            "password": "pass123",
            "isAdmin": False,
            "enabled": False,
        },
    )
    assert create_resp.status_code == 201
    api_key = create_resp.json().get("api_key")
    assert api_key

    client.post("/api/v1/llm", json=LLM_PAYLOAD)
    client.cookies.clear()
    r = client.post(
        "/raw/v1/chat/completions",
        json=CHAT_BODY,
        headers={"Authorization": "Bearer " + api_key},
    )
    assert r.status_code == 403
    assert "disabled" in r.json().get("detail", "").lower()
