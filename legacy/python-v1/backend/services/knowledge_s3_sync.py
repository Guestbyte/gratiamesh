"""Sincroniza objetos de un datasource tipo `s3` hacia documentos Knowledge (indexación RAG)."""

from __future__ import annotations

import logging
from typing import Any

from sqlalchemy import select
from sqlalchemy.orm import Session

from backend.domain.datasource_types import S3_TYPE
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


def source_uri_for_s3_object(datasource_id: int, object_key: str) -> str:
    return f"s3-datasource:{int(datasource_id)}:{object_key}"


def _s3_client_from_config(cfg: dict[str, Any]):
    try:
        import boto3  # noqa: PLC0415
    except ImportError as e:
        raise ValueError("boto3 is not installed") from e

    kwargs: dict[str, Any] = dict(
        aws_access_key_id=cfg.get("aws_access_key_id"),
        aws_secret_access_key=cfg.get("aws_secret_access_key"),
        region_name=(cfg.get("aws_region") or "").strip() or "us-east-1",
    )
    eu = (cfg.get("endpoint_url") or "").strip()
    if eu:
        kwargs["endpoint_url"] = eu
    return boto3.client("s3", **kwargs)


def _content_type_from_key(key: str) -> str | None:
    kl = key.lower()
    if kl.endswith(".pdf"):
        return "application/pdf"
    if kl.endswith(".json"):
        return "application/json"
    if kl.endswith((".md", ".markdown")):
        return "text/markdown"
    if kl.endswith(".txt"):
        return "text/plain"
    return None


def _filename_for_doc(key: str) -> str:
    if len(key) <= 500:
        return key
    return "…" + key[-496:]


async def sync_knowledge_from_s3_datasource(
    db: Session,
    *,
    knowledge_id: int,
    datasource_id: int,
    path_prefix: str | None = None,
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
    if ds.type != S3_TYPE:
        raise ValueError("Datasource must be type s3")
    cfg = ds.config if isinstance(ds.config, dict) else {}
    bucket = cfg.get("bucket_name")
    if not bucket:
        raise ValueError("Datasource S3 missing bucket_name in config")

    if path_prefix is not None:
        p = path_prefix.strip().strip("/")
        prefix = (p + "/") if p else ""
    else:
        p = (cfg.get("path_prefix") or "").strip().strip("/")
        prefix = (p + "/") if p else ""

    client = _s3_client_from_config(cfg)
    paginator = client.get_paginator("list_objects_v2")

    synced = 0
    skipped = 0
    errors: list[str] = []
    keys_out: list[str] = []

    try:
        for page in paginator.paginate(Bucket=bucket, Prefix=prefix):
            if synced >= max_objects:
                break
            for obj in page.get("Contents") or []:
                if synced >= max_objects:
                    break
                key = obj.get("Key") or ""
                if not key or key.endswith("/"):
                    skipped += 1
                    continue
                if not key.lower().endswith(_SYNCABLE_SUFFIXES):
                    skipped += 1
                    continue

                uri = source_uri_for_s3_object(datasource_id, key)
                size = int(obj.get("Size") or 0)
                if size > max_bytes_per_object:
                    errors.append(
                        f"{key}: object too large ({size} bytes, max {max_bytes_per_object})"
                    )
                    skipped += 1
                    continue

                try:
                    go = client.get_object(Bucket=bucket, Key=key)
                    raw = go["Body"].read()
                    if len(raw) > max_bytes_per_object:
                        errors.append(
                            f"{key}: downloaded size exceeds max_bytes_per_object"
                        )
                        skipped += 1
                        continue
                    ct_raw = go.get("ContentType")
                except Exception as e:
                    logger.warning("S3 get_object failed for %s: %s", key, e)
                    errors.append(f"{key}: {e}")
                    skipped += 1
                    continue

                ct_in = ct_raw if isinstance(ct_raw, str) else ""
                ct = (
                    (ct_in.split(";")[0].strip())
                    if ct_in.strip()
                    else (_content_type_from_key(key))
                )

                fn = _filename_for_doc(key)
                try:
                    extract_text_from_document(raw, ct, fn)
                except ValueError as e:
                    skipped += 1
                    errors.append(f"{key}: {e}")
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
                    errors.append(f"{key}: persist failed — {e}")
                    skipped += 1
                    continue

                db.refresh(doc)
                try:
                    await ingest_knowledge_document(db, doc.id)
                    db.refresh(doc)
                    if doc.status == "ready":
                        synced += 1
                        keys_out.append(key)
                    else:
                        errm = doc.error_message or doc.status or "unknown"
                        errors.append(f"{key}: ingest incomplete — {errm}")
                        skipped += 1
                except Exception as e:
                    logger.warning("ingest failed for %s doc %s: %s", key, doc.id, e)
                    errors.append(f"{key}: index error — {e}")
                    skipped += 1

    except Exception as e:
        logger.warning("sync_s3_datasource FAILED: %s", e, exc_info=True)
        raise ValueError(f"S3 listing or IO failed: {e}") from e

    return {
        "synced": synced,
        "skipped": skipped,
        "errors": errors[:64],
        "keys": keys_out,
        "bucket": str(bucket),
        "datasource_id": datasource_id,
    }
