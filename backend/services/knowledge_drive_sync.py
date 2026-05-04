"""Sincroniza ficheros desde un datasource tipo `drive` hacia documentos Knowledge (indexación RAG)."""

from __future__ import annotations

import logging
from io import BytesIO
from typing import Any

from sqlalchemy import select
from sqlalchemy.orm import Session

from backend.domain.datasource_types import DRIVE_TYPE
from backend.models.datasource import Datasource
from backend.models.knowledge import Knowledge, KnowledgeDocument
from backend.services.knowledge_crud import delete_document
from backend.services.knowledge_ingest import ingest_knowledge_document
from backend.services.knowledge_storage import (
    normalize_file_storage_preference,
    persist_uploaded_bytes,
)
from backend.services.knowledge_text import extract_text_from_document

logger = logging.getLogger(__name__)

_SYNCABLE_SUFFIXES = (".txt", ".md", ".markdown", ".pdf", ".json")

_GOOGLE_EXPORT: dict[str, tuple[str, str]] = {
    "application/vnd.google-apps.document": ("text/plain", ".txt"),
    "application/vnd.google-apps.spreadsheet": ("text/csv", ".csv"),
}

_SYNCABLE_MIMES = frozenset(
    {
        "application/pdf",
        "text/plain",
        "application/json",
        "text/markdown",
        "text/x-markdown",
        "application/vnd.google-apps.document",
        "application/vnd.google-apps.spreadsheet",
    }
)


def source_uri_for_drive_file(datasource_id: int, file_id: str) -> str:
    return f"drive-datasource:{int(datasource_id)}:{file_id}"


def _drive_service_from_config(cfg: dict[str, Any]) -> Any:
    try:
        from google.oauth2.service_account import Credentials
        from googleapiclient.discovery import build
    except ImportError as e:
        raise ValueError(
            "google-api-python-client / google-auth is not installed"
        ) from e

    info = cfg.get("service_account_json")
    if not isinstance(info, dict):
        raise ValueError("Drive datasource missing service_account_json in config")
    scopes = ["https://www.googleapis.com/auth/drive.readonly"]
    credentials = Credentials.from_service_account_info(info, scopes=scopes)
    return build("drive", "v3", credentials=credentials, cache_discovery=False)


def _is_candidate(meta: dict[str, Any]) -> bool:
    mt = (meta.get("mimeType") or "").strip()
    name = (meta.get("name") or "").strip()
    if mt in _GOOGLE_EXPORT:
        return True
    if mt in _SYNCABLE_MIMES:
        return True
    nl = name.lower()
    return any(nl.endswith(s) for s in _SYNCABLE_SUFFIXES)


def _content_type_for(meta: dict[str, Any], exported_mime: str | None) -> str | None:
    if exported_mime:
        return exported_mime
    mt = (meta.get("mimeType") or "").strip()
    if mt:
        return mt
    name = (meta.get("name") or "").lower()
    if name.endswith(".pdf"):
        return "application/pdf"
    if name.endswith(".json"):
        return "application/json"
    if name.endswith((".md", ".markdown")):
        return "text/markdown"
    if name.endswith(".txt"):
        return "text/plain"
    return None


def _filename_for_doc(meta: dict[str, Any], export_suffix: str | None) -> str:
    name = (meta.get("name") or meta.get("id") or "file").strip()
    if export_suffix and not name.lower().endswith(export_suffix.lower()):
        base = name.rsplit(".", 1)[0] if "." in name else name
        name = f"{base}{export_suffix}"
    if len(name) <= 500:
        return name
    ext = ""
    if "." in name:
        ext = name[name.rfind(".") :][:20]
        name = name[: 500 - len(ext)] + ext
    return name if len(name) <= 500 else name[:497] + "…"


def _download_file_bytes(
    service: Any, meta: dict[str, Any], max_bytes: int
) -> tuple[bytes, str | None, str]:
    fid = meta.get("id") or ""
    if not fid:
        raise ValueError("missing file id")
    mime = (meta.get("mimeType") or "").strip()

    try:
        from googleapiclient.http import MediaIoBaseDownload
    except ImportError as e:
        raise ValueError("google-api-python-client is not installed") from e

    export_pair = _GOOGLE_EXPORT.get(mime)
    if export_pair:
        export_mime, suf = export_pair
        req = service.files().export_media(fileId=fid, mimeType=export_mime)
        out_mime = export_mime
        fn = _filename_for_doc(meta, suf)
    else:
        req = service.files().get_media(fileId=fid)
        out_mime = _content_type_for(meta, None)
        fn = _filename_for_doc(meta, None)

    fh = BytesIO()
    downloader = MediaIoBaseDownload(fh, req, chunksize=2 * 1024 * 1024)
    done = False
    while not done:
        _status, done = downloader.next_chunk()
        if fh.tell() > max_bytes:
            raise ValueError(f"download exceeds max_bytes ({max_bytes})")

    raw = fh.getvalue()
    if len(raw) > max_bytes:
        raise ValueError(f"download exceeds max_bytes ({max_bytes})")

    return raw, out_mime, fn


def _drive_list_query(folder_id: str | None) -> str:
    parts = ["trashed = false", "mimeType != 'application/vnd.google-apps.folder'"]
    if folder_id and folder_id.strip():
        parts.append(f"'{folder_id.strip()}' in parents")
    return " and ".join(parts)


def _int_size(meta: dict[str, Any]) -> int | None:
    s = meta.get("size")
    if s is None:
        return None
    try:
        return int(s)
    except (TypeError, ValueError):
        return None


async def sync_knowledge_from_drive_datasource(
    db: Session,
    *,
    knowledge_id: int,
    datasource_id: int,
    folder_id: str | None = None,
    max_objects: int = 30,
    max_bytes_per_object: int = 8 * 1024 * 1024,
) -> dict[str, Any]:
    if max_objects < 1 or max_objects > 500:
        raise ValueError("max_objects must be between 1 and 500")
    if max_bytes_per_object < 1024:
        raise ValueError("max_bytes_per_object too small")

    k = db.get(Knowledge, knowledge_id)
    if not k:
        raise ValueError("Knowledge not found")
    ds = db.get(Datasource, datasource_id)
    if not ds:
        raise ValueError("Datasource not found")
    if not ds.enabled:
        raise ValueError("Datasource is disabled")
    if ds.type != DRIVE_TYPE:
        raise ValueError("Datasource must be type drive")
    cfg = ds.config if isinstance(ds.config, dict) else {}

    service = _drive_service_from_config(cfg)

    synced = 0
    skipped = 0
    errors: list[str] = []
    ids_out: list[str] = []

    list_q = _drive_list_query(folder_id)
    page_token: str | None = None

    try:
        while synced < max_objects:
            kwargs: dict[str, Any] = {
                "pageSize": min(100, max(1, (max_objects - synced) * 3)),
                "fields": "nextPageToken, files(id, name, mimeType, size)",
                "q": list_q,
                "supportsAllDrives": True,
                "includeItemsFromAllDrives": True,
            }
            if page_token:
                kwargs["pageToken"] = page_token
            page_res = service.files().list(**kwargs).execute()

            rows = page_res.get("files") or []
            if not rows:
                break

            for meta in rows:
                if synced >= max_objects:
                    break
                fid = meta.get("id") or ""
                label = fid or meta.get("name") or "?"
                if not _is_candidate(meta):
                    skipped += 1
                    continue
                if not fid:
                    skipped += 1
                    continue
                sz_hint = _int_size(meta)
                if sz_hint is not None and sz_hint > max_bytes_per_object:
                    errors.append(
                        f"{label}: Drive metadata size too large ({sz_hint}, max {max_bytes_per_object})",
                    )
                    skipped += 1
                    continue

                uri = source_uri_for_drive_file(datasource_id, fid)
                mime = (meta.get("mimeType") or "").strip()
                fn_preview = meta.get("name") or fid

                try:
                    raw, ct, fn = _download_file_bytes(
                        service, meta, max_bytes=max_bytes_per_object
                    )
                except Exception as e:
                    logger.warning("Drive download failed for %s: %s", fid, e)
                    errors.append(f"{fn_preview}: {e}")
                    skipped += 1
                    continue

                if not ct:
                    ct = (
                        _content_type_for(
                            meta, mime if mime in _GOOGLE_EXPORT else None
                        )
                        or "application/octet-stream"
                    )

                try:
                    extract_text_from_document(raw, ct, fn)
                except ValueError as e:
                    skipped += 1
                    errors.append(f"{fn}: {e}")
                    continue

                existing = db.execute(
                    select(KnowledgeDocument).where(
                        KnowledgeDocument.knowledge_id == knowledge_id,
                        KnowledgeDocument.source_uri == uri,
                    )
                ).scalar_one_or_none()
                if existing:
                    delete_document(db, knowledge_id, int(existing.id))

                doc = KnowledgeDocument(
                    knowledge_id=knowledge_id,
                    filename=fn,
                    content_type=ct,
                    body=raw,
                    status="pending",
                    source_uri=uri,
                )
                db.add(doc)
                storage_pref = normalize_file_storage_preference(
                    getattr(k, "document_file_storage", None)
                )
                try:
                    db.flush()
                    persist_uploaded_bytes(db, doc, raw, preference=storage_pref)
                    db.commit()
                except ValueError as e:
                    db.rollback()
                    errors.append(f"{fn}: persist failed — {e}")
                    skipped += 1
                    continue

                db.refresh(doc)
                try:
                    await ingest_knowledge_document(db, doc.id)
                    db.refresh(doc)
                    if doc.status == "ready":
                        synced += 1
                        ids_out.append(fid)
                    else:
                        errm = doc.error_message or doc.status or "unknown"
                        errors.append(f"{fn}: ingest incomplete — {errm}")
                        skipped += 1
                except Exception as e:
                    logger.warning(
                        "ingest failed for drive file %s doc %s: %s", fid, doc.id, e
                    )
                    errors.append(f"{fn}: index error — {e}")
                    skipped += 1

            page_token = page_res.get("nextPageToken")
            if not page_token:
                break

    except ValueError:
        raise
    except Exception as e:
        logger.warning("sync_drive_datasource FAILED: %s", e, exc_info=True)
        raise ValueError(f"Drive listing or IO failed: {e}") from e

    return {
        "synced": synced,
        "skipped": skipped,
        "errors": errors[:64],
        "file_ids": ids_out,
        "datasource_id": datasource_id,
    }
