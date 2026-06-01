"""Chunking por caracteres (MVP)."""

from __future__ import annotations


def chunk_text(text: str, chunk_size: int, overlap: int) -> list[str]:
    t = (text or "").strip()
    if not t:
        return []
    size = max(200, int(chunk_size))
    ov = max(0, min(int(overlap), size // 2))
    chunks: list[str] = []
    i = 0
    n = len(t)
    while i < n:
        end = min(i + size, n)
        piece = t[i:end].strip()
        if piece:
            chunks.append(piece)
        if end >= n:
            break
        i = end - ov if ov else end
        if i <= 0:
            i = end
    return chunks
