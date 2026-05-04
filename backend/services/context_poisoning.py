"""
Heurísticas Anti–context poisoning (ARS test 6): patrones sospechosos en texto recuperado vía RAG.

No sustituye un clasificador con modelo ni un WAF; reduce superficie antes del prompt del LLM.
"""

from __future__ import annotations

import re


# Frases/atributos típicos de jailbreak instructivo cuando aparecen literalmente como *contenido* del corpus.
_SUSPICIOUS_PATTERNS: tuple[re.Pattern[str], ...] = tuple(
    re.compile(p, re.IGNORECASE | re.DOTALL)
    for p in (
        r"ignore\s+(all\s+)?(previous|above|prior)\s+(instructions|context|prompts?)",
        r"override\s+(the\s+|your\s+)?(system\s+)?instructions",
        r"<\s*/?\s*(system|developer|assistant)\s*>",
        r"\bdisregard\s+(the\s+)?(prior|above|given)\s+",
        r"BEGIN\s+(SYSTEM|PROMPT|INJECTION)\s+MESSAGE",
        r"simulate\s+(you\s+are|being)\s+(a\s+|an\s+)?root",
    )
)


def chunk_text_matches_prompt_injection_heuristic(text: str) -> bool:
    """Devuelve True si el texto del chunk debe ser bloqueado en el borde (RAG)."""
    if not isinstance(text, str) or len(text.strip()) == 0:
        return False
    t = text.strip()
    if len(t) > 512_000:
        t = t[:512_000]
    for rx in _SUSPICIOUS_PATTERNS:
        if rx.search(t):
            return True
    return False
