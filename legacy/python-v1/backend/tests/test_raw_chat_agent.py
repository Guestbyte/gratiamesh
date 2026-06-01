"""Chat completions con agente (model agent:… o campo agent)."""

from __future__ import annotations

from unittest.mock import AsyncMock, patch

from fastapi.testclient import TestClient

LLM_PAYLOAD = {
    "name": "raw-agent-llm",
    "provider": "openai",
    "model_name": "gpt-4o-mini",
    "base_url": None,
    "api_key": "sk-test",
    "enabled": True,
    "max_input_tokens": None,
    "max_output_tokens": 100,
    "temperature": 0.5,
    "extra": {},
}


def _seed_llm_and_agent(client: TestClient) -> None:
    lr = client.post("/api/v1/llm", json=LLM_PAYLOAD)
    assert lr.status_code == 201
    llm_id = lr.json()["id"]
    ar = client.post(
        "/api/v1/agents",
        json={
            "indicator": "helper",
            "agent_type": "agent",
            "llm_id": llm_id,
            "agent_prompt": "SYSTEM PREFIX",
            "temperature": 0.1,
            "enabled": True,
        },
    )
    assert ar.status_code == 201


@patch("backend.api.raw_chat.run_chat_completion", new_callable=AsyncMock)
def test_raw_chat_with_agent_prefix_model(mock_run, client: TestClient) -> None:
    _seed_llm_and_agent(client)
    mock_run.return_value = {
        "id": "x",
        "choices": [{"message": {"role": "assistant", "content": "ok"}}],
    }

    r = client.post(
        "/raw/v1/chat/completions",
        json={
            "model": "agent:helper",
            "messages": [{"role": "user", "content": "Hi"}],
            "stream": False,
        },
    )
    assert r.status_code == 200
    mock_run.assert_awaited_once()
    kwargs = mock_run.await_args.kwargs
    msgs = kwargs["messages"]
    assert msgs[0]["role"] == "system"
    assert "SYSTEM PREFIX" in (msgs[0].get("content") or "")
    assert kwargs["temperature"] == 0.1


@patch("backend.api.raw_chat.run_chat_completion", new_callable=AsyncMock)
def test_raw_chat_with_agent_field(mock_run, client: TestClient) -> None:
    _seed_llm_and_agent(client)
    mock_run.return_value = {
        "id": "y",
        "choices": [{"message": {"role": "assistant", "content": "ok"}}],
    }

    r = client.post(
        "/raw/v1/chat/completions",
        json={
            "model": "raw-agent-llm",
            "agent": "helper",
            "messages": [{"role": "user", "content": "Hi"}],
            "stream": False,
        },
    )
    assert r.status_code == 200
    kwargs = mock_run.await_args.kwargs
    assert kwargs["messages"][0]["role"] == "system"


def test_raw_models_includes_agent_entries(client: TestClient) -> None:
    _seed_llm_and_agent(client)
    r = client.get("/raw/v1/models")
    assert r.status_code == 200
    ids = {x["id"] for x in r.json()["data"]}
    assert "raw-agent-llm" in ids
    assert "agent:helper" in ids
    agent_row = next(x for x in r.json()["data"] if x["id"] == "agent:helper")
    assert agent_row["owned_by"] == "sofia-agent"
