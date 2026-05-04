"""Extracción de texto desde bytes según tipo MIME."""

from __future__ import annotations


def extract_text_from_document(
    body: bytes, content_type: str | None, filename: str
) -> str:
    ct = (content_type or "").split(";")[0].strip().lower()
    fn = (filename or "").lower()

    if ct in {
        "text/plain",
        "text/markdown",
        "text/x-markdown",
        "text/csv",
    } or fn.endswith(
        (".txt", ".md", ".markdown", ".csv"),
    ):
        return body.decode("utf-8", errors="replace")

    if ct == "application/json" or ct == "text/json" or fn.endswith(".json"):
        return body.decode("utf-8", errors="replace")

    if ct == "application/pdf" or fn.endswith(".pdf"):
        try:
            from io import BytesIO

            from pypdf import PdfReader  # type: ignore
        except Exception as e:
            raise ValueError("PDF support requires pypdf") from e
        reader = PdfReader(BytesIO(body))
        parts: list[str] = []
        for page in reader.pages:
            t = page.extract_text() or ""
            if t.strip():
                parts.append(t)
        return "\n\n".join(parts).strip() or ""

    # Heurística por extensión si el MIME es genérico
    if fn.endswith((".txt", ".md")):
        return body.decode("utf-8", errors="replace")

    raise ValueError(f"Unsupported document type: {content_type or 'unknown'}")
