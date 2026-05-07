"""
Mock LLM client para tests de carga sin consumir tokens.

Simula openai.AsyncOpenAI.chat.completions.create para:
- non-streaming: respuesta fija con model_dump(mode="json")
- streaming: async generator de chunks SSE con model_dump(mode="json")

Activación: SOFIA_LOAD_TEST_MOCK_LLM=1 en el entorno.
"""

from __future__ import annotations

import random
from typing import Any, AsyncIterator


class _MockResponse:
    """Objeto respuesta con model_dump(mode='json')."""

    def __init__(self, data: dict[str, Any]):
        self._data = data

    def model_dump(self, *, mode: str = "json") -> dict[str, Any]:
        return self._data


class MockAsyncOpenAI:
    """Cliente OpenAI fake: nunca hace llamadas de red."""

    def __init__(self, *args: Any, **kwargs: Any) -> None:
        pass

    @property
    def chat(self) -> MockAsyncOpenAI:
        return self

    @property
    def completions(self) -> MockAsyncOpenAI:
        return self

    async def create(self, *args: Any, **kwargs: Any) -> Any:
        model = kwargs.get("model", "mock-model")
        stream = kwargs.get("stream", False)
        if stream:
            # Devolver un async generator que produce chunks
            return self._stream_chunks(model)

        # Non-streaming: respuesta completa
        data = {
            "id": f"chatcmpl-mock-{random.randint(1000, 9999)}",
            "object": "chat.completion",
            "created": 1,
            "model": model,
            "choices": [
                {
                    "index": 0,
                    "message": {
                        "role": "assistant",
                        "content": "Esta es una respuesta mock para test de carga. No consume tokens.",
                    },
                    "finish_reason": "stop",
                }
            ],
            "usage": {
                "prompt_tokens": 10,
                "completion_tokens": 14,
                "total_tokens": 24,
            },
        }
        return _MockResponse(data)

    async def _stream_chunks(self, model: str) -> AsyncIterator[Any]:
        """Streaming: yield chunks tipo OpenAI."""
        words = [
            "Esta", "es", "una", "respuesta", "mock",
            "para", "test", "de", "carga.", "No", "consume", "tokens.",
        ]
        for i, word in enumerate(words):
            chunk_data = {
                "id": f"chatcmpl-mock-{random.randint(1000, 9999)}",
                "object": "chat.completion.chunk",
                "created": 1,
                "model": model,
                "choices": [
                    {
                        "index": 0,
                        "delta": {"content": word + " "},
                        "finish_reason": None,
                    }
                ],
            }
            yield _MockResponse(chunk_data)

        # Chunk final con finish_reason
        final = {
            "id": f"chatcmpl-mock-{random.randint(1000, 9999)}",
            "object": "chat.completion.chunk",
            "created": 1,
            "model": model,
            "choices": [
                {"index": 0, "delta": {}, "finish_reason": "stop"}
            ],
        }
        yield _MockResponse(final)
