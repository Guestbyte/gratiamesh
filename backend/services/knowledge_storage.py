"""
Persistencia de binarios de documentos Knowledge: disco local (junto al SQLite) o S3
si existe binding con purpose `knowledge`.
"""

from __future__ import annotations

import logging
import re
from pathlib import Path

from sqlalchemy.orm import Session

from backend.core.config import get_settings
from backend.models.knowledge import KnowledgeDocument
from backend.services.storage_crud import resolve_purpose
from backend.services.storage_files import (
    delete_object_for_purpose,
    get_bytes_for_purpose,
    put_bytes_for_purpose,
)

logger = logging.getLogger(__name__)

STORAGE_PURPOSE = "knowledge"

# Preferencia persistencia binarios por documento (ver también Knowledge.document_file_storage).
FILE_STORAGE_AUTO = "auto"
FILE_STORAGE_S3 = "s3"
FILE_STORAGE_LOCAL = "local"
_VALID_FILE_STORAGE = frozenset(
    {FILE_STORAGE_AUTO, FILE_STORAGE_S3, FILE_STORAGE_LOCAL}
)


def normalize_file_storage_preference(pref: str | None) -> str:
    """auto | s3 | local (default auto)."""
    s = (pref or FILE_STORAGE_AUTO).strip().lower()
    return s if s in _VALID_FILE_STORAGE else FILE_STORAGE_AUTO


def _data_root_dir() -> Path:
    """Directorio `data/` junto al fichero SQLite o `./data` si la BD es :memory:."""
    url = get_settings().database_url
    if url.startswith("sqlite:///"):
        raw = url.replace("sqlite:///", "").split("?")[0]
        if raw == ":memory:":
            return Path("./data").resolve()
        p = Path(raw).resolve()
        return p.parent
    return Path("./data").resolve()


def _safe_filename(name: str, max_len: int = 160) -> str:
    base = Path(name or "file").name
    base = re.sub(r"[^\w.\-]", "_", base)
    if len(base) > max_len:
        stem = Path(base).stem[: max_len - 8]
        suf = Path(base).suffix[:8]
        base = f"{stem}{suf}"
    return base or "file"


def persist_uploaded_bytes(
    db: Session, doc: KnowledgeDocument, body: bytes, *, preference: str | None = None
) -> None:
    """
    Tras crear la fila con id, escribe bytes en S3 o en disco según `preference`:
    - auto: intenta S3 si hay binding con purpose knowledge; si falla o no hay binding, disco local.
    - s3: solo almacenamiento de objetos (falla si no hay binding o el subida falla).
    - local: solo disco junto al catálogo (no usa S3 aunque esté configurado).
    """
    pref = normalize_file_storage_preference(preference)
    kid = int(doc.knowledge_id)
    did = int(doc.id)
    safe = _safe_filename(doc.filename)
    s3_rel = f"knowledge/{kid}/documents/{did}_{safe}"

    try_s3 = pref in (FILE_STORAGE_AUTO, FILE_STORAGE_S3)
    used_s3 = False
    binding = resolve_purpose(db, STORAGE_PURPOSE)
    if try_s3:
        if not binding:
            if pref == FILE_STORAGE_S3:
                raise ValueError(
                    "No hay binding de Storage con propósito «knowledge». Configura una fuente S3 y asígnala en Settings."
                )
        elif binding:
            ok, err = put_bytes_for_purpose(
                db, STORAGE_PURPOSE, s3_rel, body, doc.content_type
            )
            if ok:
                used_s3 = True
            elif pref == FILE_STORAGE_S3:
                raise ValueError(
                    f"No se pudo guardar el fichero en S3: {err or 'sin detalle'}"
                )
            elif err:
                logger.warning("knowledge S3 upload failed, using local disk: %s", err)

    if used_s3:
        doc.storage_kind = "s3"
        doc.storage_ref = s3_rel
        doc.body = b""
        return

    root = _data_root_dir()
    rel = f"knowledge_files/{kid}/{did}_{safe}"
    full = (root / rel).resolve()
    root_r = root.resolve()
    if not str(full).startswith(str(root_r)):
        raise ValueError("Invalid knowledge file path")
    full.parent.mkdir(parents=True, exist_ok=True)
    full.write_bytes(body)
    doc.storage_kind = "local"
    doc.storage_ref = rel.replace("\\", "/")
    doc.body = b""


def load_document_bytes(db: Session, doc: KnowledgeDocument) -> bytes:
    """Carga el binario desde inline, disco o S3."""
    kind = (doc.storage_kind or "inline").strip().lower()
    if kind == "inline" or not (doc.storage_ref or "").strip():
        return doc.body if doc.body is not None else b""

    if kind == "s3":
        ref = (doc.storage_ref or "").strip()
        got = get_bytes_for_purpose(db, STORAGE_PURPOSE, ref)
        if not got:
            raise ValueError(
                "Knowledge document not found in object storage (missing binding or object)"
            )
        return got[0]

    if kind == "local":
        ref = (doc.storage_ref or "").strip().lstrip("/")
        root = _data_root_dir()
        full = (root / ref).resolve()
        root_r = root.resolve()
        if not str(full).startswith(str(root_r)):
            raise ValueError("Invalid storage path")
        if not full.is_file():
            raise FileNotFoundError(f"Knowledge file missing: {ref}")
        return full.read_bytes()

    return doc.body if doc.body is not None else b""


def delete_document_storage(db: Session, doc: KnowledgeDocument) -> None:
    kind = (doc.storage_kind or "inline").strip().lower()
    ref = (doc.storage_ref or "").strip()
    if kind == "s3" and ref:
        delete_object_for_purpose(db, STORAGE_PURPOSE, ref)
    elif kind == "local" and ref:
        root = _data_root_dir()
        full = (root / ref.lstrip("/")).resolve()
        root_r = root.resolve()
        if str(full).startswith(str(root_r)) and full.is_file():
            try:
                full.unlink()
            except OSError as e:
                logger.warning("Could not delete local knowledge file %s: %s", full, e)
