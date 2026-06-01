"""
Clasificación de filas `llms` para la UI y reglas de Knowledge (embedding_llm_id).
"""

from __future__ import annotations

from backend.models.llm import LLM


def llm_uses_embedding_endpoint_for_test(
    *, model_name: str, extra: object | None
) -> bool:
    """
    True si la prueba de conexión (Settings → LLM) debe usar /embeddings, no chat.

    Misma lógica que `llm_is_embedding_candidate` listado: tipo SofIA o heurística por nombre.
    """
    if isinstance(extra, dict):
        sofia = extra.get("sofia")
        if isinstance(sofia, dict):
            t = sofia.get("type")
            if t == "embeddings":
                return True
            if t == "llm":
                return False
    mn = (model_name or "").lower()
    return "embed" in mn


def llm_is_embedding_candidate(llm: LLM) -> bool:
    """
    True si el modelo debe ofrecerse como LLM de embeddings en Knowledge.

    - Import SofIA Admin: `extra.sofia.type == "embeddings"`.
    - Chat explícito: `extra.sofia.type == "llm"` → False.
    - Sin marca: heurística por `model_name` (p. ej. text-embedding-*) para LLMs creados a mano.
    """
    return llm_uses_embedding_endpoint_for_test(
        model_name=llm.model_name or "",
        extra=getattr(llm, "extra", None),
    )
